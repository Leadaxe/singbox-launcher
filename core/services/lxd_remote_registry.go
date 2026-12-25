package services

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/lxdclient"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// Реестр УДАЛЁННЫХ демонов `sing-box lxd` (SPEC 097).
//
// Отличие от локального сопряжения (core/daemon_manager_darwin.go): там ровно
// один демон, которым лаунчер сам управляет на этой машине, и его адрес/пин
// лежат в settings.json единственным набором полей. Здесь машин может быть
// несколько (роутер, VPS, домашний mac), они переживают перезапуск и
// выбираются пользователем — поэтому отдельный файл-реестр и своя папка
// клиентских ключей.
//
// Никакой платформенной специфики: лаунчер на Windows управляет
// linux-роутером. Демонный ДВИЖОК (запуск своего демона) остаётся macOS-only —
// это про другое.

// RemoteDaemon — сохранённое подключение к удалённой машине.
type RemoteDaemon struct {
	// ID — стабильный идентификатор записи (slug имени + суффикс при
	// коллизии). Он же — имя папки с клиентской парой.
	ID string `json:"id"`
	// Name — человекочитаемое имя («Роутер RouteRich»).
	Name string `json:"name"`
	// Addr — host:port управляющего канала демона.
	Addr string `json:"addr"`
	// ServerFingerprint — SHA-256 пин серверного сертификата (lowercase hex).
	// Пусто = plain h2c (dev-демон на loopback); для сети обязателен.
	ServerFingerprint string `json:"server_fingerprint,omitempty"`
	// Secret — Bearer-секрет; нужен только plain-h2c демону. При mTLS
	// мандатом служит клиентский сертификат.
	Secret string `json:"secret,omitempty"`
	// GOOS/GOARCH — платформа и архитектура МАШИНЫ (SPEC 098 §2.4).
	//
	// Живут здесь, а не в состоянии визарда, потому что это свойство самой
	// машины, а не одной из её настроек: строка списка показывает их, визард
	// читает их, генерация собирает из них TargetSpec. Один источник правды —
	// иначе остаётся способ разъехаться: собрать конфиг под архитектуру,
	// отличную от той, что показана в списке.
	//
	// Пустые значения трактуются как linux/amd64 (см. TargetSpec): самый
	// частый случай для роутера и VPS.
	GOOS   string `json:"goos,omitempty"`
	GOARCH string `json:"goarch,omitempty"`
	// StateDir — АБСОЛЮТНЫЙ state-каталог демона на его машине; кешируется из
	// `GET /admin/info` при каждом успешном соединении (SPEC 063).
	//
	// Нужен генерации: путь `<StateDir>/resources/<name>` уезжает в
	// rule_set[].path, и резолвит его ядро НА ТОЙ СТОРОНЕ. Кешируем, чтобы
	// config build не требовала живой сети — Configure должен работать и с
	// выключенным роутером.
	StateDir string `json:"state_dir,omitempty"`
	// ResourcesDir — АБСОЛЮТНЫЙ каталог ресурсов демона (`resources_dir`
	// паспорта, ядро lx.53+: `resources.dir` в daemon.json можно перенести).
	// Пусто — ядро старше или не сообщало: каталог `<StateDir>/resources`.
	// Кешируется вместе с StateDir и по той же причине.
	ResourcesDir string `json:"resources_dir,omitempty"`
	// AddedAt — когда сопряглись (RFC3339, для UI-списка).
	AddedAt string `json:"added_at,omitempty"`
	// Order — место машины в списке, заданное вручную окном «Machine order»
	// (решение владельца 12.12.2026): 1, 2, 3… Ноль — порядка нет: такие
	// машины идут после упорядоченных в порядке добавления (AddedAt) —
	// «не по алфавиту а по порядку добавления», новая машина всегда в конце.
	Order int `json:"order,omitempty"`
	// SSH — ssh-цель для команд обслуживания (user@host[:port], SPEC 161);
	// пусто — DefaultSSHTarget(Addr).
	SSH string `json:"ssh,omitempty"`
	// InitSystem — init-система машины: выбор в окне Service ("" — дефолт
	// по архитектуре | "systemd" | "procd") либо значение из паспорта демона
	// lx.16+ (SPEC 127/162: ещё "openrc" | "launchd" | "scm"), которое
	// перекрывает выбор при каждом здоровом ответе.
	InitSystem string `json:"init_system,omitempty"`
	// CoreWarnAck — версия ядра машины, для которой пользователь отключил
	// предупреждение Deploy «ядро старее требуемого». Другая версия —
	// предупреждение возвращается.
	CoreWarnAck string `json:"core_warn_ack,omitempty"`
	// Passport — последний паспорт демона (/admin/info): пути для рецептов
	// окна Service видны и когда демон лёг. state_dir не дублируется — он
	// в StateDir.
	Passport *RemotePassport `json:"passport,omitempty"`
	// AutoDeploySubscriptions — SPEC 164: лаунчер сам обновляет подписки
	// профиля этой машины по часовому heartbeat и деплоит конфиг, когда
	// изменились только узлы. Флаг — согласие на фоновые сетевые вызовы к
	// машине; по умолчанию выключен.
	AutoDeploySubscriptions bool `json:"auto_deploy_subscriptions,omitempty"`
	// LastAutoDeploy — итог последнего рассмотрения машины обходом
	// авто-деплоя (SPEC 164 §4.3). Перезаписывается каждым обходом, где
	// машина рассматривалась; nil — ещё не рассматривалась.
	LastAutoDeploy *AutoDeployRecord `json:"last_auto_deploy,omitempty"`
	// AutoDeployProgress — что обход авто-деплоя уже довёл до машины; nil —
	// обход её ещё не собирал.
	AutoDeployProgress *AutoDeployProgress `json:"auto_deploy_progress,omitempty"`
	// LeftOut — правила, которые последняя сборка конфига машины сняла; nil —
	// не сняла ни одного.
	LeftOut *MachineLeftOut `json:"left_out,omitempty"`
	// Built — из каких настроек собран конфиг машины; nil — неизвестно.
	Built *MachineBuild `json:"built,omitempty"`
}

// MachineBuild — запись о последней сборке конфига машины.
type MachineBuild struct {
	// ConfigSHA — sha256 собранного конфига: о файле с другим sha запись не
	// говорит ничего.
	ConfigSHA string `json:"config_sha"`
	// StatePrint — отпечаток настроек (state.SettingsPrint).
	StatePrint string `json:"state_print"`
}

// MachineLeftOut — снятые сборкой правила машины. Пишет её любая сборка: окно
// Конфигуратора, авто-деплой, Debug API.
type MachineLeftOut struct {
	// ConfigSHA — sha256 собранного конфига: у файла с другим sha список чужой.
	ConfigSHA string        `json:"config_sha"`
	Rules     []LeftOutRule `json:"rules"`
}

// LeftOutRule — снятое правило: код реестра warnings.json, имя и цель. Текст
// собирается по коду при показе.
type LeftOutRule struct {
	Code   string `json:"code"`
	Rule   string `json:"rule"`
	Target string `json:"target"`
}

// AutoDeployProgress — точка, на которой остановился обход авто-деплоя. Узлы
// подписок попадают в файл состояния и мимо обхода (повтор, частичный сбой), и
// «пора пересобирать» решается сравнением с ней, а не итогом текущей загрузки.
type AutoDeployProgress struct {
	// NodesSHA — отпечаток узлов подписок, по которым решение уже принято:
	// отправлены, собраны или не изменили конфиг.
	NodesSHA string `json:"nodes_sha,omitempty"`
	// BuiltSHA и BaseSHA — конфиг, который обход собрал поверх работающего на
	// машине BaseSHA, но не отправил: машина была не готова. Следующий тик
	// вправе отправить его — это не ручная сборка пользователя.
	BuiltSHA string `json:"built_sha,omitempty"`
	BaseSHA  string `json:"base_sha,omitempty"`
}

// AutoDeployRecord — одна запись журнала авто-деплоя машины (SPEC 164 §4.3).
type AutoDeployRecord struct {
	// At — когда машина рассматривалась (RFC3339 UTC).
	At string `json:"at"`
	// Result — AutoDeployApplied | AutoDeploySkipped | AutoDeployFailed |
	// AutoDeployBuildFailed | AutoDeployUnreachable | AutoDeployNotConfigured.
	Result string `json:"result"`
	// SHA — sha256 отправленного конфига (только при applied).
	SHA string `json:"sha,omitempty"`
	// Note — одна строка причины (журнал, не локализуется; перевод — при показе).
	Note string `json:"note,omitempty"`
	// Code — причина, которую сравнивают и переводят (AutoDeployCode…).
	Code string `json:"code,omitempty"`
}

// Исходы авто-деплоя (SPEC 164 §4.2).
const (
	AutoDeployApplied       = "applied"
	AutoDeploySkipped       = "skipped"
	AutoDeployFailed        = "failed"
	AutoDeployBuildFailed   = "build_failed"
	AutoDeployUnreachable   = "unreachable"
	AutoDeployNotConfigured = "not_configured"
)

const (
	// AutoDeployCodeCoreRejected — своё ядро отвергло новый конфиг машины.
	AutoDeployCodeCoreRejected = "core_rejected"
	// AutoDeployCoreRejectedNote — начало Note при этом коде и ключ перевода;
	// дальше через пробел — слова ядра.
	AutoDeployCoreRejectedNote = "The core rejected the new config, the machine keeps the previous one."
)

// AutoDeployNoteText — причина из журнала на языке интерфейса. В журнале лежит
// ключ перевода; строка без перевода показывается как есть.
func AutoDeployNoteText(code, note string) string {
	if code == AutoDeployCodeCoreRejected {
		return locale.T(AutoDeployCoreRejectedNote) + strings.TrimPrefix(note, AutoDeployCoreRejectedNote)
	}
	return locale.T(note)
}

// MachineAutoDeployOutcome — результат одного рассмотрения машины
// авто-деплоем (SPEC 164 §4.4): то, что отдаёт Debug API и что ложится в
// LastAutoDeploy. Живёт в services, а не в core, чтобы debugapi мог
// сериализовать его без импорта core (цикл).
type MachineAutoDeployOutcome struct {
	Result    string `json:"result"`
	SHABefore string `json:"sha_before,omitempty"`
	SHAAfter  string `json:"sha_after,omitempty"`
	Deployed  bool   `json:"deployed"`
	Note      string `json:"note,omitempty"`
	Code      string `json:"code,omitempty"`
}

// Record — запись журнала по исходу (отметка времени — сейчас).
func (o MachineAutoDeployOutcome) Record(now time.Time) AutoDeployRecord {
	rec := AutoDeployRecord{At: now.UTC().Format(time.RFC3339), Result: o.Result, Note: o.Note, Code: o.Code}
	if o.Deployed {
		rec.SHA = o.SHAAfter
	}
	return rec
}

// RemotePassport — кэш паспорта демона машины (SPEC 161 §7).
type RemotePassport struct {
	Version    string `json:"version,omitempty"`
	Executable string `json:"executable,omitempty"`
	LogPath    string `json:"log_path,omitempty"`
	Listen     string `json:"listen,omitempty"`
	TLS        *bool  `json:"tls,omitempty"`
	// Паспорт платформы (lx.16+, SPEC 127/162): GOOS/GOARCH процесса демона,
	// Platform — суффикс релизного ассета, InitSystem — под чем работает
	// служба, Service — работает ли демон под init-системой (nil — ядро
	// поле не сообщило). У старых ядер всё пусто.
	GOOS       string `json:"goos,omitempty"`
	GOARCH     string `json:"goarch,omitempty"`
	Platform   string `json:"platform,omitempty"`
	InitSystem string `json:"init_system,omitempty"`
	Service    *bool  `json:"service,omitempty"`
	// Packed — работающий бинарь сжат UPX (lx.21+): Download core берёт
	// .upx.tar.gz-копию релиза.
	Packed bool `json:"packed,omitempty"`
	// Каталоги демона (lx.53+): рабочий каталог ядра, ресурсы, зона
	// Tailscale, входящие Taildrop. У ядер старше пусто.
	CoreDir      string `json:"core_dir,omitempty"`
	ResourcesDir string `json:"resources_dir,omitempty"`
	TailscaleDir string `json:"tailscale_dir,omitempty"`
	TaildropDir  string `json:"taildrop_dir,omitempty"`
	// SeenAt — когда демон сообщил паспорт (RFC3339).
	SeenAt string `json:"seen_at,omitempty"`
}

// passportSeenRefresh — как часто перезаписывать SeenAt неизменного
// паспорта: heartbeat зовёт SetPassport каждые 5 с, и писать файл реестра
// на каждый тик ради одной метки времени незачем.
const passportSeenRefresh = 10 * time.Minute

// samePassportFields — паспорта совпадают во всём, кроме SeenAt.
func samePassportFields(a, b RemotePassport) bool {
	if a.Version != b.Version || a.Executable != b.Executable || a.LogPath != b.LogPath || a.Listen != b.Listen {
		return false
	}
	if a.GOOS != b.GOOS || a.GOARCH != b.GOARCH || a.Platform != b.Platform || a.InitSystem != b.InitSystem || a.Packed != b.Packed {
		return false
	}
	if a.CoreDir != b.CoreDir || a.ResourcesDir != b.ResourcesDir || a.TailscaleDir != b.TailscaleDir || a.TaildropDir != b.TaildropDir {
		return false
	}
	return sameBoolPtr(a.TLS, b.TLS) && sameBoolPtr(a.Service, b.Service)
}

func sameBoolPtr(a, b *bool) bool {
	if (a == nil) != (b == nil) {
		return false
	}
	return a == nil || *a == *b
}

// PassportPlatformKnown — паспорт демона сообщил платформу машины (lx.16+):
// селекторы платформы в Edit неактивны, сверка с /admin/host не нужна.
func PassportPlatformKnown(d RemoteDaemon) bool {
	return d.Passport != nil && d.Passport.GOOS != "" && d.Passport.GOARCH != ""
}

// knownInitSystem — init-системы, которые сообщает демон (SPEC 127) и
// понимает окно Service. Зеркалит core.ParseInitSystem: core импортирует
// этот пакет, обратный импорт дал бы цикл.
func knownInitSystem(s string) bool {
	switch s {
	case "procd", "systemd", "openrc", "launchd", "scm":
		return true
	}
	return false
}

// remoteRegistryFile — <bin>/remote-daemons.json.
const remoteRegistryFile = "remote-daemons.json"

// RemoteRegistry — файловый реестр удалённых демонов.
//
// Файл читается/пишется целиком: записей единицы, а атомарная перезапись
// проще и надёжнее частичных апдейтов.
type RemoteRegistry struct {
	dataDir paths.DataDir
	*registryFile
}

// registryFile — общее для всех экземпляров RemoteRegistry одного файла:
// экземпляр создаёт каждое окно и каждая фоновая работа, а «прочитать —
// поменять — записать» обязано идти по одному. Под mu не ходят в сеть: её
// ждали бы все чтения реестра.
type registryFile struct {
	mu sync.Mutex
	// pairing — ID, выданные сопряжениям, которые ещё ждут ответа машины: в
	// файле их нет, но папка ключей уже занята.
	pairing map[string]bool
	// recovered — папки ключей приведены в порядок после прерванного запуска.
	recovered sync.Once
}

// registryFiles — путь файла → *registryFile.
var registryFiles sync.Map

// NewRemoteRegistry создаёт реестр, живущий в <DataDir>/bin/.
func NewRemoteRegistry(dataDir paths.DataDir) *RemoteRegistry {
	r := &RemoteRegistry{dataDir: dataDir}
	key := r.path()
	if abs, err := filepath.Abs(key); err == nil {
		key = abs
	}
	shared, _ := registryFiles.LoadOrStore(key, &registryFile{pairing: map[string]bool{}})
	r.registryFile = shared.(*registryFile)
	r.recovered.Do(r.recoverIdentityDirs)
	return r
}

func (r *RemoteRegistry) path() string {
	return filepath.Join(r.dataDir.Bin(), remoteRegistryFile)
}

// identityDir — папка клиентской пары для конкретной удалённой машины.
// У каждой машины своя: сертификат = полный мандат, и общий ключ на все
// устройства означал бы, что отзыв доступа на одном роутере отзывает его
// везде.
func (r *RemoteRegistry) identityDir(id string) string {
	return platform.GetRemoteDaemonIdentityDir(r.dataDir, id)
}

// List возвращает сохранённые подключения, отсортированные по имени.
// Отсутствующий файл — не ошибка (пустой список).
func (r *RemoteRegistry) List() ([]RemoteDaemon, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.listLocked()
}

func (r *RemoteRegistry) listLocked() ([]RemoteDaemon, error) {
	raw, err := os.ReadFile(r.path())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("remote registry: read: %w", err)
	}
	var out []RemoteDaemon
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("remote registry: parse %s: %w", r.path(), err)
	}
	sortRemoteDaemons(out)
	return out, nil
}

// sortRemoteDaemons — ручной порядок (Order > 0) первым, остальные после него
// в порядке добавления (AddedAt, RFC3339 UTC сравнивается строкой; без даты —
// самые старые), при равенстве — по имени. Новая машина встаёт в конец.
func sortRemoteDaemons(list []RemoteDaemon) {
	sort.SliceStable(list, func(i, j int) bool {
		oi, oj := list[i].Order, list[j].Order
		switch {
		case oi > 0 && oj > 0 && oi != oj:
			return oi < oj
		case oi > 0 && oj <= 0:
			return true
		case oi <= 0 && oj > 0:
			return false
		}
		if ai, aj := list[i].AddedAt, list[j].AddedAt; ai != aj {
			return ai < aj
		}
		return list[i].Name < list[j].Name
	})
}

// SetOrder — ручной порядок по списку ID (окно «Machine order»). Машины,
// которых нет в ids, теряют место и идут в конец в порядке добавления.
// Пустой ids — сброс к порядку добавления.
func (r *RemoteRegistry) SetOrder(ids []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return err
	}
	pos := make(map[string]int, len(ids))
	for i, id := range ids {
		pos[id] = i + 1
	}
	for i := range list {
		list[i].Order = pos[list[i].ID]
	}
	sortRemoteDaemons(list)
	return r.saveLocked(list)
}

func (r *RemoteRegistry) saveLocked(list []RemoteDaemon) error {
	binDir := r.dataDir.Bin()
	if err := os.MkdirAll(binDir, platform.DefaultDirMode); err != nil {
		return fmt.Errorf("remote registry: mkdir: %w", err)
	}
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	// Атомарно: tmp + rename, иначе обрыв записи оставит битый JSON и
	// пользователь потеряет ВСЕ сопряжения разом.
	f, err := os.CreateTemp(binDir, remoteRegistryFile+".*.tmp")
	if err != nil {
		return fmt.Errorf("remote registry: create temp: %w", err)
	}
	tmp := f.Name()
	_, err = f.Write(raw)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		// CreateTemp даёт 0600, у реестра права прежние.
		err = os.Chmod(tmp, platform.DefaultFileMode)
	}
	if err == nil {
		err = platform.ReplaceFile(tmp, r.path())
	}
	if err != nil {
		_ = os.Remove(tmp) // best effort: важна ошибка записи
		return fmt.Errorf("remote registry: write: %w", err)
	}
	return nil
}

// newIDLocked — свободный ID новой записи: не занят ни в list, ни
// сопряжением, которое ещё идёт.
func (r *RemoteRegistry) newIDLocked(name, addr string, list []RemoteDaemon) string {
	taken := append([]RemoteDaemon(nil), list...)
	for id := range r.pairing {
		taken = append(taken, RemoteDaemon{ID: id})
	}
	return uniqueRemoteID(name, addr, taken)
}

// reserveID выдаёт ID новой машине и держит его за сопряжением, пока не
// вызван release.
func (r *RemoteRegistry) reserveID(name, addr string) (id string, release func(), err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return "", nil, err
	}
	id = r.newIDLocked(name, addr, list)
	r.pairing[id] = true
	return id, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.pairing, id)
	}, nil
}

// Get возвращает запись по ID.
func (r *RemoteRegistry) Get(id string) (RemoteDaemon, bool, error) {
	list, err := r.List()
	if err != nil {
		return RemoteDaemon{}, false, err
	}
	for _, d := range list {
		if d.ID == id {
			return d, true, nil
		}
	}
	return RemoteDaemon{}, false, nil
}

// Update меняет имя и адрес записи, не трогая ключи и пин.
//
// ID (он же папка ключей) НЕ переименовывается вслед за именем: ключ уже
// доверен демоном, и переезд папки означал бы потерю сопряжения ради
// косметики.
func (r *RemoteRegistry) Update(id, name, addr string) error {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return fmt.Errorf("remote registry: empty address")
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return fmt.Errorf("address %q is not a valid host:port: %w", addr, err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID != id {
			continue
		}
		if n := strings.TrimSpace(name); n != "" {
			list[i].Name = n
		}
		list[i].Addr = addr
		return r.saveLocked(list)
	}
	return fmt.Errorf("remote registry: unknown id %q", id)
}

// SetAddr меняет адрес сохранённого подключения, не трогая ключи.
//
// Нужно, потому что в приглашении стоит listen-адрес демона: у роутера с
// listen 0.0.0.0 приглашение принесёт нерабочий адрес, и пользователь
// правит его на реальный LAN-адрес после сопряжения.
func (r *RemoteRegistry) SetAddr(id, addr string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID != id {
			continue
		}
		list[i].Addr = strings.TrimSpace(addr)
		return r.saveLocked(list)
	}
	return fmt.Errorf("remote registry: unknown id %q", id)
}

// Remove удаляет подключение, его клиентские ключи и всё её имущество:
// состояние визарда, снапшоты, собранный конфиг, .srs и тела подписок
// (SPEC 098 §3.1.9).
//
// Две директории — ровно потому, что SPEC 098 §5.6 держит всё имущество
// машины под одним корнем. Пока конфиг лежал в общем bin/remote-config.json,
// а .srs в общем bin/rule-sets/, удаление машины было поиском следов по bin/
// с риском задеть чужие файлы.
//
// Регистрация на СТОРОНЕ демона остаётся — снять её может только сам демон
// (`sing-box lxd client remove`). Мы честно забываем ключ у себя, а не
// делаем вид, что отозвали доступ.
func (r *RemoteRegistry) Remove(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return err
	}
	out := make([]RemoteDaemon, 0, len(list))
	found := false
	for _, d := range list {
		if d.ID == id {
			found = true
			continue
		}
		out = append(out, d)
	}
	if !found {
		return fmt.Errorf("remote registry: unknown id %q", id)
	}
	if err := r.saveLocked(out); err != nil {
		return err
	}
	if err := os.RemoveAll(r.identityDir(id)); err != nil {
		debuglog.WarnLog("remote registry: remove identity dir for %q: %v", id, err)
	}
	// Пустой id снёс бы плоскую remote/ со всеми машинами — но пустой id не
	// проходит validation при добавлении, так что сюда он попасть не может.
	// Проверка стоит на случай, если запись попала в реестр правкой файла.
	if strings.TrimSpace(id) != "" {
		if err := os.RemoveAll(platform.GetRemoteMachineDir(r.dataDir, id)); err != nil {
			debuglog.WarnLog("remote registry: remove state dir for %q: %v", id, err)
		}
	}
	// Журнал обмена — про машину, которой больше нет в реестре. Оставить его
	// значило бы отдать историю чужого разговора новой записи, если та займёт
	// освободившийся ID (uniqueRemoteID выдаёт slug имени — совпадение реально).
	lxdclient.DropWireLog(id)
	return nil
}

// SetPlatform фиксирует платформу и архитектуру машины (SPEC 098 §2.4).
//
// Платформа — свойство машины, а не настройка конфига: под неё собирается
// config.json, и она же показывается в строке списка. Держать её в состоянии
// визарда значило бы иметь два источника правды и способ разъехаться —
// собрать под архитектуру, отличную от показанной.
func (r *RemoteRegistry) SetPlatform(id, goos, goarch string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID != id {
			continue
		}
		list[i].GOOS = strings.TrimSpace(goos)
		list[i].GOARCH = strings.TrimSpace(goarch)
		return r.saveLocked(list)
	}
	return fmt.Errorf("remote registry: unknown id %q", id)
}

// SetStateDir кеширует state-каталог демона и его каталог ресурсов,
// полученные из /admin/info. resourcesDir пуст у ядер старше lx.53 — тогда
// каталог ресурсов `<state_dir>/resources`.
//
// Тихо no-op при пустом state-каталоге и при совпадении: зовётся на каждом
// health-опросе, и перезаписывать файл реестра ради того же самого не нужно.
func (r *RemoteRegistry) SetStateDir(id, stateDir, resourcesDir string) error {
	stateDir = strings.TrimSpace(stateDir)
	resourcesDir = strings.TrimSpace(resourcesDir)
	if stateDir == "" {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID != id {
			continue
		}
		if list[i].StateDir == stateDir && list[i].ResourcesDir == resourcesDir {
			return nil
		}
		list[i].StateDir = stateDir
		list[i].ResourcesDir = resourcesDir
		return r.saveLocked(list)
	}
	return fmt.Errorf("remote registry: unknown id %q", id)
}

// mutate — общий ход сеттеров (под r.mu): найти запись id, применить change;
// change возвращает false — изменений нет, файл не пишется.
func (r *RemoteRegistry) mutate(id string, change func(d *RemoteDaemon) bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID != id {
			continue
		}
		if !change(&list[i]) {
			return nil
		}
		return r.saveLocked(list)
	}
	return fmt.Errorf("remote registry: unknown id %q", id)
}

// SetSSH сохраняет ssh-цель машины (SPEC 161). Пустая строка — сброс к
// DefaultSSHTarget(Addr); иначе цель обязана разобраться ParseSSHTarget и
// хранится в нормализованном виде.
func (r *RemoteRegistry) SetSSH(id, target string) error {
	value := strings.TrimSpace(target)
	if value != "" {
		t, err := ParseSSHTarget(value)
		if err != nil {
			return err
		}
		value = t.String()
	}
	return r.mutate(id, func(d *RemoteDaemon) bool {
		if d.SSH == value {
			return false
		}
		d.SSH = value
		return true
	})
}

// SetInitSystem сохраняет init-систему машины: "" | "systemd" | "procd"
// (выбор в окне Service) | "openrc" | "launchd" | "scm" (из паспорта
// демона, SPEC 162).
func (r *RemoteRegistry) SetInitSystem(id, initSystem string) error {
	value := strings.TrimSpace(initSystem)
	if value != "" && !knownInitSystem(value) {
		return fmt.Errorf("remote registry: unknown init system %q (want procd, systemd, openrc, launchd or scm)", value)
	}
	return r.mutate(id, func(d *RemoteDaemon) bool {
		if d.InitSystem == value {
			return false
		}
		d.InitSystem = value
		return true
	})
}

// SetCoreWarnAck запоминает версию ядра, для которой Deploy больше не
// предупреждает о старом ядре; "" — сброс.
func (r *RemoteRegistry) SetCoreWarnAck(id, version string) error {
	value := strings.TrimSpace(version)
	return r.mutate(id, func(d *RemoteDaemon) bool {
		if d.CoreWarnAck == value {
			return false
		}
		d.CoreWarnAck = value
		return true
	})
}

// SetAutoDeploySubscriptions включает/выключает авто-деплой обновлений
// подписок машины (SPEC 164 §4.1).
func (r *RemoteRegistry) SetAutoDeploySubscriptions(id string, on bool) error {
	return r.mutate(id, func(d *RemoteDaemon) bool {
		if d.AutoDeploySubscriptions == on {
			return false
		}
		d.AutoDeploySubscriptions = on
		return true
	})
}

// SetLastAutoDeploy записывает итог рассмотрения машины обходом
// авто-деплоя (SPEC 164 §4.3). Пишется всегда: отметка времени нова.
func (r *RemoteRegistry) SetLastAutoDeploy(id string, rec AutoDeployRecord) error {
	return r.mutate(id, func(d *RemoteDaemon) bool {
		cp := rec
		d.LastAutoDeploy = &cp
		return true
	})
}

// SetAutoDeployProgress записывает точку обхода авто-деплоя.
func (r *RemoteRegistry) SetAutoDeployProgress(id string, p AutoDeployProgress) error {
	return r.mutate(id, func(d *RemoteDaemon) bool {
		if d.AutoDeployProgress != nil && *d.AutoDeployProgress == p {
			return false
		}
		d.AutoDeployProgress = &p
		return true
	})
}

// SetLeftOut записывает правила, снятые сборкой конфига configSHA. Пустой
// список стирает прежний.
func (r *RemoteRegistry) SetLeftOut(id, configSHA string, rules []LeftOutRule) error {
	var next *MachineLeftOut
	if len(rules) > 0 {
		next = &MachineLeftOut{ConfigSHA: configSHA, Rules: rules}
	}
	return r.mutate(id, func(d *RemoteDaemon) bool {
		if reflect.DeepEqual(d.LeftOut, next) {
			return false
		}
		d.LeftOut = next
		return true
	})
}

// SetBuilt записывает, из каких настроек собран конфиг машины.
func (r *RemoteRegistry) SetBuilt(id string, b MachineBuild) error {
	return r.mutate(id, func(d *RemoteDaemon) bool {
		if d.Built != nil && *d.Built == b {
			return false
		}
		d.Built = &b
		return true
	})
}

// SetSecret меняет Bearer-секрет plain-машины (tls:false), не трогая
// ключи и пин (вкладка Pairing окна Service).
func (r *RemoteRegistry) SetSecret(id, secret string) error {
	value := strings.TrimSpace(secret)
	return r.mutate(id, func(d *RemoteDaemon) bool {
		if d.Secret == value {
			return false
		}
		d.Secret = value
		return true
	})
}

// SetPassport кеширует паспорт демона. No-op, если поля, кроме SeenAt, не
// изменились и прежняя отметка моложе passportSeenRefresh: зовётся на
// каждом health-опросе. Пустой SeenAt — текущее время.
func (r *RemoteRegistry) SetPassport(id string, p RemotePassport) error {
	now := time.Now()
	if p.SeenAt == "" {
		p.SeenAt = now.UTC().Format(time.RFC3339)
	}
	return r.mutate(id, func(d *RemoteDaemon) bool {
		if prev := d.Passport; prev != nil && samePassportFields(*prev, p) {
			if seen, err := time.Parse(time.RFC3339, prev.SeenAt); err == nil && now.Sub(seen) < passportSeenRefresh {
				return false
			}
		}
		cp := p
		d.Passport = &cp
		return true
	})
}

// ResourceDir — каталог ресурсов машины: `resources_dir` паспорта (lx.53+),
// иначе `<state_dir>/resources` (SPEC 063). Пусто, если state_dir ещё не
// известен (ни одного успешного соединения).
//
// Каталог по умолчанию (`<state_dir>/resources` с любым разделителем)
// остаётся в прежнем написании `<state_dir>/resources`: так путь в конфиге
// машины не меняется побайтно, и обновление ядра не вызывает лишнего Deploy.
func (d RemoteDaemon) ResourceDir() string {
	state := strings.TrimSpace(d.StateDir)
	if s := strings.TrimRight(strings.TrimSpace(d.ResourcesDir), `/\`); s != "" {
		base := strings.TrimRight(state, `/\`)
		if state == "" || (s != base+"/resources" && s != base+`\resources`) {
			return s
		}
	}
	if state != "" {
		return state + "/resources"
	}
	return ""
}

// TailscaleStateDir — корень каталогов состояния tailnet НА ЭТОЙ МАШИНЕ:
// `<state_dir>/tailscale` (SPEC 122).
//
// Парная к ResourceDir и по той же причине: путь резолвит ядро на той
// стороне, и путь лаунчера там не существует. Без этого в конфиг уезжал
// локальный `<DataDir>/bin/tailscale/<тег>` — на роутере ядро создавало его
// от корня, и состояние узла оказывалось в каталоге вида
// `/Applications/…app/Contents/MacOS/bin/tailscale/<тег>`: рабочем, но
// абсурдном и сносимом первой же чисткой overlay.
//
// Разделитель "/" литералом, а не filepath.Join: путь для ЧУЖОЙ машины, и на
// Windows-лаунчере Join дал бы обратные слэши в пути linux-роутера.
//
// Пусто, если state_dir ещё не известен — тогда поле не подставляется вовсе
// и ядро на той стороне берёт свой дефолт.
func (d RemoteDaemon) TailscaleStateDir() string {
	if s := strings.TrimSpace(d.StateDir); s != "" {
		return s + "/tailscale"
	}
	return ""
}

// Target собирает TargetSpec генерации из записи реестра (SPEC 098 §2.4).
// Единственный санкционированный способ узнать, под что собирать конфиг
// машины.
//
// Пустая платформа = linux/amd64, а НЕ платформа хоста: запись без явного
// GOOS осталась от сопряжения до SPEC 098, и удалённая машина в этом проекте —
// почти всегда роутер или VPS. Подставить сюда runtime.GOOS значило бы на
// macOS-лаунчере молча собрать darwin-конфиг для linux-роутера.
func (d RemoteDaemon) Target() wizardtemplate.TargetSpec {
	goos, goarch := strings.TrimSpace(d.GOOS), strings.TrimSpace(d.GOARCH)
	if goos == "" {
		goos = "linux"
	}
	if goarch == "" {
		goarch = "amd64"
	}
	return wizardtemplate.RemoteTarget(goos, goarch)
}

// uniqueRemoteID делает slug из имени (или адреса) и разводит коллизии
// суффиксом. ID — это имя папки с ключами, поэтому только [a-z0-9_-].
func uniqueRemoteID(name, addr string, existing []RemoteDaemon) string {
	base := slugifyRemote(name)
	if base == "" {
		base = slugifyRemote(addr)
	}
	if base == "" {
		base = "remote"
	}
	taken := make(map[string]bool, len(existing))
	for _, d := range existing {
		taken[d.ID] = true
	}
	if !taken[base] {
		return base
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		if !taken[candidate] {
			return candidate
		}
	}
}

func slugifyRemote(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ', r == '.', r == ':':
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-")
}
