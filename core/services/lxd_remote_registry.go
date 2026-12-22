package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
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
	// Note — одна строка причины (журнал, не локализуется).
	Note string `json:"note,omitempty"`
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
}

// Record — запись журнала по исходу (отметка времени — сейчас).
func (o MachineAutoDeployOutcome) Record(now time.Time) AutoDeployRecord {
	rec := AutoDeployRecord{At: now.UTC().Format(time.RFC3339), Result: o.Result, Note: o.Note}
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

const (
	// identityRepairMark — папка с новой парой, пока идёт пересопряжение:
	// `<id>.repair-*`. Точки в ID не бывает (slugifyRemote).
	identityRepairMark = ".repair-"
	// identityRepairMaxAge — старше — остаток прерванного пересопряжения.
	identityRepairMaxAge = 10 * time.Minute
	// identityPrevSuffix — прежняя пара, пока новая запись не легла в реестр.
	identityPrevSuffix = ".prev"
)

// recoverIdentityDirs доводит до конца пересопряжения, оборванные вместе с
// программой: в брошенных папках лежат приватные ключи. Прежняя пара
// возвращается, только если новая не успела встать на место; встала — значит,
// демон её уже принял, и рабочая именно она.
func (r *RemoteRegistry) recoverIdentityDirs() {
	root := filepath.Dir(r.identityDir("x"))
	entries, err := os.ReadDir(root)
	if err != nil {
		return // машин ещё не было
	}
	remove := func(path string) {
		if err := os.RemoveAll(path); err != nil {
			debuglog.WarnLog("remote registry: remove leftover %s: %v", path, err)
		}
	}
	for _, e := range entries {
		path := filepath.Join(root, e.Name())
		if strings.Contains(e.Name(), identityRepairMark) {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > identityRepairMaxAge {
				remove(path)
			}
			continue
		}
		dir := strings.TrimSuffix(path, identityPrevSuffix)
		if dir == path {
			continue
		}
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			if err := os.Rename(path, dir); err != nil {
				debuglog.WarnLog("remote registry: restore client keys %s: %v", dir, err)
			}
			continue
		}
		remove(path)
	}
}

// swapIdentityDir ставит папку ключей fresh на место dir целиком: пара никогда
// не бывает составлена из старого сертификата и нового ключа. Прежняя пара
// ждёт рядом: commit убирает её, rollback возвращает. Звать под mu.
func swapIdentityDir(fresh, dir string) (commit, rollback func(), err error) {
	prev := dir + identityPrevSuffix
	if err := os.RemoveAll(prev); err != nil {
		return nil, nil, err
	}
	hadPrev := true
	if err := os.Rename(dir, prev); os.IsNotExist(err) {
		hadPrev = false
	} else if err != nil {
		return nil, nil, err
	}
	rollback = func() {
		if err := os.RemoveAll(dir); err != nil {
			debuglog.ErrorLog("remote registry: drop new client keys %s: %v", dir, err)
			return
		}
		if hadPrev {
			if err := os.Rename(prev, dir); err != nil {
				debuglog.ErrorLog("remote registry: restore client keys %s: %v", dir, err)
			}
		}
	}
	if err := os.Rename(fresh, dir); err != nil {
		rollback()
		return nil, nil, err
	}
	return func() {
		if err := os.RemoveAll(prev); err != nil {
			debuglog.WarnLog("remote registry: remove old client keys %s: %v", prev, err)
		}
	}, rollback, nil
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

// Pair сопрягается с удалённым демоном по приглашению `адрес#отпечаток#код`
// и сохраняет подключение под именем name.
//
// Код приглашения одноразовый и сгорает после первого enroll, поэтому запись
// в реестр делается ТОЛЬКО после успешного enroll: иначе при ошибке сети мы
// сохранили бы подключение, которым уже нельзя воспользоваться повторно.
func (r *RemoteRegistry) Pair(inviteRaw, name, secret string) (RemoteDaemon, error) {
	return r.PairWithAddr(inviteRaw, name, "", secret)
}

// PairWithAddr — сопряжение с явным адресом подключения (SPEC 097).
//
// Демон печатает в приглашении СВОЙ listen-адрес. При listen 0.0.0.0 оттуда
// приезжает нерабочее значение, а при listen на LAN-интерфейсе — адрес,
// по которому мы можем быть недоступны. Пользователь указывает адрес, по
// которому реально достучится; пустой addr = взять из приглашения.
//
// Enroll всё равно идёт на АДРЕС ПОЛЬЗОВАТЕЛЯ: сопрягаться по одному адресу,
// а работать по другому — верный способ получить «сопряглись, но не
// подключается».
func (r *RemoteRegistry) PairWithAddr(inviteRaw, name, addr, secret string) (RemoteDaemon, error) {
	invite, err := lxdclient.ParseInvite(inviteRaw)
	if err != nil {
		return RemoteDaemon{}, err
	}
	if a := strings.TrimSpace(addr); a != "" {
		if _, _, splitErr := net.SplitHostPort(a); splitErr != nil {
			return RemoteDaemon{}, fmt.Errorf("address %q is not a valid host:port: %w", a, splitErr)
		}
		invite.Addr = a
	}

	// Enroll — без блокировки реестра; ID на это время занят.
	id, release, err := r.reserveID(name, invite.Addr)
	if err != nil {
		return RemoteDaemon{}, err
	}
	defer release()

	identity, err := lxdclient.LoadOrCreateIdentity(r.identityDir(id))
	if err != nil {
		return RemoteDaemon{}, fmt.Errorf("remote pair: identity: %w", err)
	}
	client := lxdclient.New(lxdclient.Config{
		Addr:              invite.Addr,
		ServerFingerprint: invite.ServerFingerprint,
		Identity:          identity,
		Secret:            secret,
	})
	if err := client.Enroll(invite.Code, "singbox-launcher"); err != nil {
		// Ключи оставляем: повторная попытка с новым кодом переиспользует их,
		// и на демоне не появится второй мусорный клиентский сертификат.
		return RemoteDaemon{}, fmt.Errorf("remote pair: enroll at %s: %w", invite.Addr, err)
	}

	entry := RemoteDaemon{
		ID:                id,
		Name:              strings.TrimSpace(name),
		Addr:              invite.Addr,
		ServerFingerprint: invite.ServerFingerprint,
		Secret:            secret,
		AddedAt:           time.Now().UTC().Format(time.RFC3339),
	}
	if entry.Name == "" {
		entry.Name = invite.Addr
	}
	// Список перечитывается: за время enroll его могли поменять.
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return RemoteDaemon{}, err
	}
	if err := r.saveLocked(append(list, entry)); err != nil {
		return RemoteDaemon{}, err
	}
	debuglog.InfoLog("remote pair: enrolled %q at %s", entry.Name, entry.Addr)
	return entry, nil
}

// RePair переcопрягает СУЩЕСТВУЮЩУЮ запись реестра по свежему приглашению.
//
// Зачем отдельно от Pair: сопряжение рвётся на ровном месте — демон
// переустановили, его state-каталог вычистили, клиента отозвали
// (`sing-box lxd client remove`) или у демона сменился серверный сертификат и
// пин перестал сходиться. Через Pair это лечилось «удалить машину и завести
// заново», а вместе с записью уходило ВСЁ её имущество: состояние визарда,
// снапшоты, собранный конфиг, .srs и тела подписок (Remove сносит
// GetRemoteMachineDir целиком). Пере-сопряжение — это про канал, а не про
// настройки, и терять настройки ради него незачем.
//
// Что меняется: пин сервера, клиентская пара и (если задан) адрес с секретом.
// Что остаётся: ID, а значит папка машины со всем содержимым, имя и платформа.
//
// Ключ ПЕРЕВЫПУСКАЕТСЯ, а не переиспользуется. Прежний мог быть отозван на той
// стороне — тогда enroll со старым сертификатом прошёл бы, а работа по mTLS
// всё равно упиралась бы в отзыв, и пользователь получил бы «сопряглись, но не
// подключается». Новая пара снимает этот класс отказа целиком; старая на
// демоне остаётся мусором, убрать её может только он сам.
//
// Блокирующий сетевой вызов — звать из горутины.
func (r *RemoteRegistry) RePair(id, inviteRaw, addr, secret string) (RemoteDaemon, error) {
	invite, err := lxdclient.ParseInvite(inviteRaw)
	if err != nil {
		return RemoteDaemon{}, err
	}
	if a := strings.TrimSpace(addr); a != "" {
		if _, _, splitErr := net.SplitHostPort(a); splitErr != nil {
			return RemoteDaemon{}, fmt.Errorf("address %q is not a valid host:port: %w", a, splitErr)
		}
		invite.Addr = a
	}

	if _, ok, err := r.Get(id); err != nil {
		return RemoteDaemon{}, err
	} else if !ok {
		return RemoteDaemon{}, fmt.Errorf("remote registry: unknown id %q", id)
	}

	// Новая пара рождается в своей папке и встаёт на место прежней только
	// после enroll: неудачная попытка не должна стоить живого сопряжения.
	dir := r.identityDir(id)
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return RemoteDaemon{}, fmt.Errorf("remote repair: identity: %w", err)
	}
	fresh, err := os.MkdirTemp(filepath.Dir(dir), filepath.Base(dir)+identityRepairMark+"*")
	if err != nil {
		return RemoteDaemon{}, fmt.Errorf("remote repair: identity: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(fresh); err != nil {
			debuglog.WarnLog("remote repair: remove %s: %v", fresh, err)
		}
	}()
	identity, err := lxdclient.LoadOrCreateIdentity(fresh)
	if err != nil {
		return RemoteDaemon{}, fmt.Errorf("remote repair: identity: %w", err)
	}
	client := lxdclient.New(lxdclient.Config{
		Addr:              invite.Addr,
		ServerFingerprint: invite.ServerFingerprint,
		Identity:          identity,
		Secret:            secret,
	})
	if err := client.Enroll(invite.Code, "singbox-launcher"); err != nil {
		// Реестр не трогаем: код приглашения сгорел, но прежняя запись
		// (со старым пином и ключами) остаётся ровно такой, какой была. Перезаписать её
		// сейчас значило бы сломать ещё и то сопряжение, которое, может быть,
		// живо — а не отвечает, скажем, сама сеть.
		return RemoteDaemon{}, fmt.Errorf("remote repair: enroll at %s: %w", invite.Addr, err)
	}

	// Список читается после enroll: за это время его могли поменять, а саму
	// машину — удалить.
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return RemoteDaemon{}, err
	}
	idx := -1
	for i := range list {
		if list[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return RemoteDaemon{}, fmt.Errorf("remote registry: unknown id %q", id)
	}
	commit, rollback, err := swapIdentityDir(fresh, dir)
	if err != nil {
		return RemoteDaemon{}, fmt.Errorf("remote repair: identity: %w", err)
	}

	list[idx].Addr = invite.Addr
	list[idx].ServerFingerprint = invite.ServerFingerprint
	list[idx].Secret = secret
	// StateDir — свойство ТОЙ стороны, и после переустановки демона он мог
	// переехать. Забываем: следующий Health перечитает его из /admin/info.
	// Оставить прежний значило бы собирать конфиг с путями к ресурс-стору,
	// которого на машине больше нет.
	list[idx].StateDir = ""
	list[idx].ResourcesDir = ""
	if err := r.saveLocked(list); err != nil {
		rollback()
		return RemoteDaemon{}, err
	}
	commit()
	debuglog.InfoLog("remote repair: %q re-enrolled at %s (new client key)", list[idx].Name, list[idx].Addr)
	return list[idx], nil
}

// CopyProfileFrom переносит НАСТРОЙКИ одной машины на другую (SPEC 098 §2.3).
//
// Настройки — это состояние визарда: источники, правила, DNS, переменные.
// Ровно то, что человек собирал руками и не хочет повторять на второй машине.
//
// Сопряжение при этом НЕ копируется, и это не упущение: клиентский ключ и пин
// сервера — мандат на КОНКРЕТНУЮ машину, общий ключ на две означал бы, что
// отзыв доступа на одном роутере отзывает его и на другом. Канал у каждой
// машины остаётся своим.
//
// Не копируются также собранный config.json, .srs и тела подписок: конфиг
// собран под платформу и ресурс-стор ИСХОДНОЙ машины, а .srs с телами
// подписок — производные, которые Save и Deploy восстановят у приёмника сами,
// уже под её пути. Копировать их значило бы разложить в папке машины файлы,
// про которые она не знает, откуда они.
//
// Целевое state.json перезаписывается — вызывающий обязан спросить
// подтверждение, если оно существует (StateExists).
func (r *RemoteRegistry) CopyProfileFrom(srcID, dstID string) error {
	if srcID == dstID {
		return fmt.Errorf("remote profile copy: source and target are the same machine")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return err
	}
	var dst *RemoteDaemon
	srcFound := false
	for i := range list {
		switch list[i].ID {
		case srcID:
			srcFound = true
		case dstID:
			dst = &list[i]
		}
	}
	if !srcFound {
		return fmt.Errorf("remote registry: unknown id %q", srcID)
	}
	if dst == nil {
		return fmt.Errorf("remote registry: unknown id %q", dstID)
	}

	srcPath := platform.GetWizardStatePathFor(r.dataDir, constants.ConfigTargetRemote, srcID)
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("machine %q has nothing to copy yet — configure it first", srcID)
		}
		return fmt.Errorf("remote profile copy: read %s: %w", srcPath, err)
	}

	// Платформа приёмника остаётся ЕГО собственной: state несёт
	// meta.target_platform/arch исходной машины, и копия «как есть» собрала бы
	// на mips-роутере конфиг под amd64 — молча, потому что визард читает
	// платформу как раз отсюда. Правим на месте, до записи.
	patched, err := retargetStateJSON(raw, dst.Target().GOOS, dst.Target().GOARCH)
	if err != nil {
		return fmt.Errorf("remote profile copy: %w", err)
	}

	dstPath := platform.GetWizardStatePathFor(r.dataDir, constants.ConfigTargetRemote, dstID)
	if err := state.WriteFile(dstPath, patched); err != nil {
		return fmt.Errorf("remote profile copy: %w", err)
	}
	debuglog.InfoLog("remote profile copy: %q → %q (%d bytes, retargeted to %s/%s)",
		srcID, dstID, len(patched), dst.Target().GOOS, dst.Target().GOARCH)
	return nil
}

// retargetStateJSON переписывает meta.target_platform/target_arch в снятом
// состоянии визарда.
//
// Через generic map, а не через corestate.Load/Save: сквозной цикл прогнал бы
// чужое состояние через миграцию схемы и обратную сериализацию, и всё, что
// текущая in-memory модель не знает, потерялось бы при копировании. Здесь
// правятся два поля, остальной файл доезжает байт в байт.
func retargetStateJSON(raw []byte, goos, goarch string) ([]byte, error) {
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse source state: %w", err)
	}
	meta, ok := doc["meta"].(map[string]any)
	if !ok {
		// v2-v4: target-полей в файле ещё нет вовсе, и дописывать их в
		// legacy-раскладку нельзя — их читателя там нет. Отдаём как есть,
		// платформу приёмник возьмёт из реестра (RemoteDaemon.Target).
		return raw, nil
	}
	meta["target"] = constants.ConfigTargetRemote
	meta["target_platform"] = goos
	meta["target_arch"] = goarch
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("serialize state: %w", err)
	}
	return out, nil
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

// ImportPairedDaemon добавляет в реестр УЖЕ сопряжённое подключение —
// без enroll (SPEC 097).
//
// Зачем: сопряжение с демоном (адрес + пин + клиентский ключ) до этой спеки
// делалось единственным путём — PairDaemonWithInvite, который пишет в
// settings.json. Если сопрягались с чужой машиной, её данные затирали
// подключение к своему демону: поля-то одни. Импорт разрывает эту связь —
// реестр забирает подключение себе, а settings.json можно вернуть локальному
// демону.
//
// identitySrcDir — папка, откуда скопировать клиентскую пару (для
// импортируемого сопряжения это bin/daemon/). Ключ копируется, а не
// переиспользуется по ссылке: у каждой записи реестра свои ключи, иначе
// отзыв доступа на одной машине отзывал бы его на всех.
func (r *RemoteRegistry) ImportPairedDaemon(name, addr, fingerprint, secret, identitySrcDir string) (RemoteDaemon, error) {
	if strings.TrimSpace(addr) == "" {
		return RemoteDaemon{}, fmt.Errorf("remote import: empty address")
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	list, err := r.listLocked()
	if err != nil {
		return RemoteDaemon{}, err
	}
	// Уже импортировано (тот же адрес) — возвращаем существующую запись,
	// чтобы повторный импорт не плодил дубликаты.
	for _, d := range list {
		if strings.EqualFold(d.Addr, strings.TrimSpace(addr)) {
			return d, nil
		}
	}

	id := r.newIDLocked(name, addr, list)
	if strings.TrimSpace(identitySrcDir) != "" {
		if err := copyIdentity(identitySrcDir, r.identityDir(id)); err != nil {
			return RemoteDaemon{}, fmt.Errorf("remote import: copy identity: %w", err)
		}
	}
	entry := RemoteDaemon{
		ID:                id,
		Name:              strings.TrimSpace(name),
		Addr:              strings.TrimSpace(addr),
		ServerFingerprint: strings.ToLower(strings.TrimSpace(fingerprint)),
		Secret:            secret,
		AddedAt:           time.Now().UTC().Format(time.RFC3339),
	}
	if entry.Name == "" {
		entry.Name = entry.Addr
	}
	if err := r.saveLocked(append(list, entry)); err != nil {
		return RemoteDaemon{}, err
	}
	debuglog.InfoLog("remote import: %q at %s taken into the registry", entry.Name, entry.Addr)
	return entry, nil
}

// copyIdentity копирует клиентскую пару (cert+key) из src в dst.
func copyIdentity(src, dst string) error {
	if err := os.MkdirAll(dst, platform.DefaultDirMode); err != nil {
		return err
	}
	for _, name := range []string{"client_cert.pem", "client_key.pem"} {
		raw, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			return err
		}
		// 0600: приватный ключ клиента = полный мандат на демон.
		if err := os.WriteFile(filepath.Join(dst, name), raw, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// ImportFrom сливает в реестр машины из remote-daemons.json ДРУГОЙ папки
// данных — прежней portable-копии, которую перенос SPEC 135 не видит.
//
// Слияние, не замена: машина с уже известным адресом пропускается, свои
// записи не трогаются. Вместе с записью едут клиентская пара (без неё mTLS не
// пустит, и запись была бы пустышкой) и state.json визарда машины; собранный
// config.json, .srs и тела подписок — нет, их Save и Deploy восстановят сами
// (как в CopyProfileFrom). Не нашлась пара — запись всё равно берём: канал
// чинится Edit → re-pair, который сохраняет запись и её настройки.
//
// Возвращает число добавленных машин.
func (r *RemoteRegistry) ImportFrom(path string) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, fmt.Errorf("remote import: read: %w", err)
	}
	var src []RemoteDaemon
	if err := json.Unmarshal(raw, &src); err != nil {
		return 0, fmt.Errorf("remote import: parse %s: %w", path, err)
	}
	srcBin := filepath.Dir(path)

	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return 0, err
	}
	added := 0
next:
	for _, d := range src {
		d.Addr = strings.TrimSpace(d.Addr)
		if d.Addr == "" {
			continue
		}
		for _, have := range list {
			if strings.EqualFold(have.Addr, d.Addr) {
				continue next
			}
		}
		// ID из чужого файла идёт в пути — берём только чистый slug.
		srcID := d.ID
		if srcID == "" || slugifyRemote(srcID) != srcID {
			srcID = ""
		}
		d.ID = srcID
		for _, have := range list {
			if have.ID == d.ID {
				d.ID = ""
				break
			}
		}
		if r.pairing[d.ID] {
			d.ID = ""
		}
		if d.ID == "" {
			d.ID = r.newIDLocked(d.Name, d.Addr, list)
		}
		if srcID != "" {
			if err := copyIdentity(filepath.Join(srcBin, constants.RemoteDaemonsDirName, srcID), r.identityDir(d.ID)); err != nil {
				debuglog.WarnLog("remote import: %q: client keys not copied: %v", d.Name, err)
			}
			srcState := filepath.Join(srcBin, constants.WizardStatesDirName, constants.ConfigTargetRemote, srcID, constants.WizardStateFileName)
			dstState := platform.GetWizardStatePathFor(r.dataDir, constants.ConfigTargetRemote, d.ID)
			if st, err := os.ReadFile(srcState); err == nil {
				if _, statErr := os.Stat(dstState); os.IsNotExist(statErr) {
					_ = os.MkdirAll(filepath.Dir(dstState), platform.DefaultDirMode)
					if err := os.WriteFile(dstState, st, platform.DefaultFileMode); err != nil {
						debuglog.WarnLog("remote import: %q: state not copied: %v", d.Name, err)
					}
				}
			}
		}
		if strings.TrimSpace(d.Name) == "" {
			d.Name = d.Addr
		}
		list = append(list, d)
		added++
		debuglog.InfoLog("remote import: %q at %s taken from %s", d.Name, d.Addr, path)
	}
	if added == 0 {
		return 0, nil
	}
	if err := r.saveLocked(list); err != nil {
		return 0, err
	}
	return added, nil
}

// RemoteHealth — состояние удалённой машины для строки списка (SPEC 097).
//
// Диагностика КАЖДОЙ машины отдельно: до этого окно показывало статус
// локального демона под заголовком «Remote», то есть данные не той машины,
// на которую смотрит пользователь.
type RemoteHealth struct {
	// Reachable — ответила ли машина на /admin/status.
	Reachable bool
	// Err — почему не ответила (для подсказки в UI).
	Err string
	// CoreStatus — idle | started | fatal.
	CoreStatus string
	// LastError — последняя ошибка применения конфига на той стороне.
	LastError string
	// Version / StateDir — паспорт демона (/admin/info); best-effort.
	Version  string
	StateDir string
	// ActiveSHA / LastGoodSHA — хеши работающего и последнего удачного
	// конфигов. По ним видно, действительно ли на машине крутится то, что
	// мы задеплоили: совпадение с хешем нашего файла — единственная честная
	// проверка «доехало».
	ActiveSHA   string
	LastGoodSHA string
	// InterruptedApply — предыдущее применение конфига прервалось (демон
	// упал или его убили в процессе). Ядро при этом работает на last-good.
	InterruptedApply bool
	// CoreCloseTimeout — прошлый процесс демона вышел, потому что старое ядро
	// не закрылось в срок (ядро lx.53+); nil — не было.
	CoreCloseTimeout *lxdclient.CoreCloseTimeout
	// PathProblems — что демон выключил из-за непригодной папки (lx.53+,
	// /admin/info.path_problems); пусто — ничего или паспорт не получен.
	PathProblems []lxdclient.PathProblem
	// Executable / LogPath / Listen / TLS / UptimeSeconds — остальной
	// паспорт (/admin/info) для окна Service (SPEC 161). TLS nil — паспорт
	// не получен. UptimeSeconds меняется каждый тик — сравнивать здоровье
	// без него.
	Executable    string
	LogPath       string
	Listen        string
	TLS           *bool
	UptimeSeconds int
	// GOOS / GOARCH / Platform / InitSystem / Service — паспорт платформы
	// (lx.16+, SPEC 127/162); у старых ядер пусто, Service nil.
	GOOS       string
	GOARCH     string
	Platform   string
	InitSystem string
	Service    *bool
}

// Health опрашивает машину: статус ядра + паспорт демона.
//
// Блокирующий вызов по сети — вызывающий обязан звать из горутины, иначе
// недоступный роутер подвесит UI на таймаут REST-клиента.
func (r *RemoteRegistry) Health(id string) RemoteHealth {
	return r.healthCtx(context.Background(), id)
}

// HealthWithin — тот же опрос, но целиком укладывается в отведённый срок.
//
// Отдельный вход по образцу HostInterfacesWithin: у Health два потребителя с
// противоположной ценой ожидания. Ручной Reload/Connect готов ждать столько,
// сколько нужно, а фоновый heartbeat — нет: Status() и Info() идут ПОДРЯД,
// каждый на общем restTimeout (30 с), и на зависшей машине один тик жил до
// минуты, переживая свой же период опроса. Срок здесь общий на оба вызова,
// поэтому паспорт не может продлить ожидание сверх заявленного.
func (r *RemoteRegistry) HealthWithin(id string, timeout time.Duration) RemoteHealth {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return r.healthCtx(ctx, id)
}

func (r *RemoteRegistry) healthCtx(ctx context.Context, id string) RemoteHealth {
	client, err := r.adminClient(id)
	if err != nil {
		return RemoteHealth{Err: err.Error()}
	}
	status, err := client.StatusCtx(ctx)
	if err != nil {
		// Следующий ответ машины — новое подключение: продлить сразу.
		forgetTailscaleTouched(id)
		return RemoteHealth{Err: err.Error()}
	}
	out := RemoteHealth{
		Reachable:        true,
		CoreStatus:       status.Status,
		LastError:        status.LastError,
		ActiveSHA:        status.ActiveSHA,
		LastGoodSHA:      status.LastGoodSHA,
		InterruptedApply: status.InterruptedApply,
		CoreCloseTimeout: status.CoreCloseTimeout,
	}
	logDaemonCloseTimeout("remote "+id, status.CoreCloseTimeout)
	// SPEC 207: продлить каталоги tailscale узлов машины при подключении к
	// ней и раз в сутки, пока она отвечает. Отметка ставится до запуска, чтобы частые проверки
	// здоровья не плодили параллельные вызовы.
	if TailscaleTouchDue(id) {
		markTailscaleTouched(id)
		go r.syncRemoteTailscaleState(id)
	}
	// Паспорт — best-effort: машина уже отвечает, и отсутствие /admin/info
	// (старый демон) не повод считать её недоступной.
	if info, infoErr := client.InfoCtx(ctx); infoErr == nil {
		tls := info.TLS
		out.Version = info.Version
		out.StateDir = info.StateDir
		out.Executable = info.Executable
		out.LogPath = info.LogPath
		out.Listen = info.Listen
		out.TLS = &tls
		out.UptimeSeconds = info.UptimeSeconds
		out.GOOS, out.GOARCH, out.Platform, out.InitSystem = info.GOOS, info.GOARCH, info.Platform, info.InitSystem
		// service у старых ядер отсутствует и читается как false; известен он
		// только вместе с init_system (SPEC 127).
		if info.InitSystem != "" {
			service := info.Service
			out.Service = &service
		}
		// Кешируем в реестр: генерация конфига берёт отсюда путь ресурс-стора
		// и не зависит от того, доступна ли машина в этот момент; окно
		// Service — пути для рецептов, когда демон лёг.
		logDaemonPathProblems("remote "+id, info.PathProblems)
		out.PathProblems = info.PathProblems
		if err := r.SetStateDir(id, info.StateDir, info.ResourcesDir); err != nil {
			debuglog.WarnLog("remote registry: cache state_dir for %q: %v", id, err)
		}
		passport := RemotePassport{Version: info.Version, Executable: info.Executable, LogPath: info.LogPath, Listen: info.Listen, TLS: &tls,
			GOOS: info.GOOS, GOARCH: info.GOARCH, Platform: info.Platform, InitSystem: info.InitSystem, Service: out.Service,
			Packed: info.Packed, CoreDir: info.CoreDir, ResourcesDir: info.ResourcesDir,
			TailscaleDir: info.TailscaleDir, TaildropDir: info.TaildropDir}
		if err := r.SetPassport(id, passport); err != nil {
			debuglog.WarnLog("remote registry: cache passport for %q: %v", id, err)
		}
		if err := r.adoptPassportPlatform(id, info); err != nil {
			debuglog.WarnLog("remote registry: platform from passport for %q: %v", id, err)
		}
	}
	return out
}

// adoptPassportPlatform — паспорт важнее ввода (SPEC 162 §3.3, §4.1):
// непустые goos/goarch из паспорта перекрывают платформу записи (строка
// списка, визард и Download core видят то, что сообщил демон), распознанный
// init_system — выбор init. Запись — тем же ходом, что SetPlatform и
// SetInitSystem, но одной перезаписью файла; без изменений файл не пишется.
func (r *RemoteRegistry) adoptPassportPlatform(id string, info lxdclient.InfoData) error {
	goos, goarch := strings.TrimSpace(info.GOOS), strings.TrimSpace(info.GOARCH)
	initSystem := strings.ToLower(strings.TrimSpace(info.InitSystem))
	if !knownInitSystem(initSystem) {
		initSystem = ""
	}
	if (goos == "" || goarch == "") && initSystem == "" {
		return nil
	}
	return r.mutate(id, func(d *RemoteDaemon) bool {
		changed := false
		if goos != "" && goarch != "" && (d.GOOS != goos || d.GOARCH != goarch) {
			debuglog.InfoLog("remote registry: %q platform %s/%s → %s/%s (reported by the daemon)", d.Name, d.GOOS, d.GOARCH, goos, goarch)
			d.GOOS, d.GOARCH = goos, goarch
			changed = true
		}
		if initSystem != "" && d.InitSystem != initSystem {
			debuglog.InfoLog("remote registry: %q init system %q → %q (reported by the daemon)", d.Name, d.InitSystem, initSystem)
			d.InitSystem = initSystem
			changed = true
		}
		return changed
	})
}

// Commands — именованные команды демона машины (SPEC 128 форка,
// GET /admin/commands). lxdclient.ErrCommandsUnsupported — ядро без команд
// или ключа "commands" в daemon.json нет.
//
// Блокирующий сетевой вызов — звать из горутины.
func (r *RemoteRegistry) Commands(id string) ([]lxdclient.Command, error) {
	return r.commandsCtx(context.Background(), id)
}

// CommandsWithin — тот же список со своим сроком (для heartbeat, см.
// HealthWithin). Звать из горутины.
func (r *RemoteRegistry) CommandsWithin(id string, timeout time.Duration) ([]lxdclient.Command, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return r.commandsCtx(ctx, id)
}

func (r *RemoteRegistry) commandsCtx(ctx context.Context, id string) ([]lxdclient.Command, error) {
	client, err := r.adminClient(id)
	if err != nil {
		return nil, err
	}
	return client.CommandsCtx(ctx)
}

// Command — одна команда с хвостом лога (GET /admin/commands/{name}).
// lxdclient.ErrCommandNotFound — команду убрали из конфига.
//
// Блокирующий сетевой вызов — звать из горутины.
func (r *RemoteRegistry) Command(id, name string) (lxdclient.Command, error) {
	client, err := r.adminClient(id)
	if err != nil {
		return lxdclient.Command{}, err
	}
	return client.CommandCtx(context.Background(), name)
}

// RunCommand запускает команду по имени, без входных данных
// (POST /admin/commands/{name}). *lxdclient.ErrCommandRunning — уже идёт
// (в ошибке текущий прогон); lxdclient.ErrCommandNotFound — имени нет.
//
// Блокирующий сетевой вызов — звать из горутины.
func (r *RemoteRegistry) RunCommand(id, name string) (lxdclient.Command, error) {
	client, err := r.adminClient(id)
	if err != nil {
		return lxdclient.Command{}, err
	}
	cmd, err := client.RunCommandCtx(context.Background(), name)
	if err == nil {
		debuglog.InfoLog("remote registry: command %q started on %q", name, id)
	}
	return cmd, err
}

// StartCore / StopCore — запуск и остановка ЯДРА на удалённой машине
// (SPEC 097).
//
// Демон переживает обе операции: он держит ядро внутри себя, а управляющий
// канал остаётся. Останов ядра рвёт VPN у всех, кто ходит через эту машину,
// поэтому вызывающий обязан спросить подтверждение.
//
// Блокирующие сетевые вызовы — звать из горутины.
func (r *RemoteRegistry) StartCore(id string) error {
	client, err := r.adminClient(id)
	if err != nil {
		return err
	}
	if err := client.Start(); err != nil {
		return fmt.Errorf("remote start: %w", err)
	}
	return nil
}

func (r *RemoteRegistry) StopCore(id string) error {
	client, err := r.adminClient(id)
	if err != nil {
		return err
	}
	if err := client.Stop(); err != nil {
		return fmt.Errorf("remote stop: %w", err)
	}
	return nil
}

// SyncResources заливает на машину rule-set'ы, на которые ссылается её
// конфиг (SPEC 063 форка ядра).
//
// Зачем: конфиг ссылается на `<state_dir>/resources/<name>`, и без этого шага
// ядро на той стороне не найдёт файл — apply пройдёт, а инстанс не
// поднимется. Порядок обязателен: сначала ресурсы, потом конфиг.
//
// Гоняет только изменённое: демон отдаёт sha256 каждого имени, и совпадающие
// пропускаются. На больших geo-базах это разница между «моментально» и
// «десятки мегабайт по Wi-Fi на каждый Deploy».
//
// 409 на PUT означает, что имя занято ссылкой из активного или last-good
// конфига, и демон отказался его перезаписывать (last-good лежит на диске,
// так что и при остановленном ядре тоже). Это не ошибка: прежняя копия
// согласована с конфигами машины, имя возвращается в kept и пишется в лог.
// 422 — демон не принял содержимое набора: на машине прежний файл, запись
// «имя: причина» возвращается в rejected.
//
// Блокирующие сетевые вызовы — звать из горутины.
func (r *RemoteRegistry) SyncResources(id string, files map[string][]byte) (kept, rejected []string, err error) {
	_, kept, rejected, err = r.syncResourcesCounted(id, files)
	return kept, rejected, err
}

// ApplyConfig отправляет конфиг на удалённую машину (SPEC 097).
//
// Демон валидирует конфиг сабпроцессом ДО подмены инстанса и откатывается
// на last-good, если новый не стартовал: неудачный деплой не оставит роутер
// без VPN. Ошибка 422 (ApplyError.Rejected) означает, что конфиг забракован
// и работающий инстанс не тронут вовсе.
//
// Блокирующий сетевой вызов — звать из горутины.
func (r *RemoteRegistry) ApplyConfig(id string, config []byte) error {
	client, err := r.adminClient(id)
	if err != nil {
		return err
	}
	if err := client.Apply(config); err != nil {
		return fmt.Errorf("remote apply: %w", err)
	}
	debuglog.InfoLog("remote apply: config delivered to %q (%d bytes)", id, len(config))
	return nil
}

// InfoCtx — паспорт демона машины id (GET /admin/info) со сроком ctx.
func (r *RemoteRegistry) InfoCtx(ctx context.Context, id string) (lxdclient.InfoData, error) {
	client, err := r.adminClient(id)
	if err != nil {
		return lxdclient.InfoData{}, err
	}
	return client.InfoCtx(ctx)
}

// clientConfig собирает подключение к записи реестра (адрес + пин + ключ).
// Запись и ключи читаются под одной блокировкой: пересопряжение меняет их
// вместе.
func (r *RemoteRegistry) clientConfig(id string) (lxdclient.Config, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return lxdclient.Config{}, err
	}
	for _, entry := range list {
		if entry.ID != id {
			continue
		}
		cfg := lxdclient.Config{
			Addr:              entry.Addr,
			ServerFingerprint: entry.ServerFingerprint,
			Secret:            entry.Secret,
			// Журнал обмена ведётся по ID записи: клиент здесь пересоздаётся на
			// каждый вызов, и без общего ключа история разговора с машиной
			// распадалась бы на одноразовые обрывки.
			LogKey: id,
		}
		// Identity нужна только TLS-каналу; plain-h2c демон (dev на loopback)
		// авторизует Bearer-секретом.
		if cfg.TLSEnabled() {
			identity, err := lxdclient.LoadOrCreateIdentity(r.identityDir(id))
			if err != nil {
				return lxdclient.Config{}, fmt.Errorf("remote registry: identity for %q: %w", id, err)
			}
			cfg.Identity = identity
		}
		return cfg, nil
	}
	return lxdclient.Config{}, fmt.Errorf("remote registry: unknown id %q", id)
}

// adminClient — REST-клиент к записи реестра.
func (r *RemoteRegistry) adminClient(id string) (*lxdclient.Client, error) {
	cfg, err := r.clientConfig(id)
	if err != nil {
		return nil, err
	}
	return lxdclient.New(cfg), nil
}

// Transport строит ProxyTransport к сохранённому подключению.
// Вызывающий отвечает за Close, когда транспорт больше не нужен.
func (r *RemoteRegistry) Transport(id string) (*LxdRemoteTransport, error) {
	cfg, err := r.clientConfig(id)
	if err != nil {
		return nil, err
	}
	return NewLxdRemoteTransport(cfg), nil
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
