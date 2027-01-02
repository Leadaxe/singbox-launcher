package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http/httptrace"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	coreconfig "singbox-launcher/core/config"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/lxdclient"
	"singbox-launcher/internal/platform"
)

// Deploy-цепочка машины, вынесенная из ui/machine_list_panel.go (SPEC 100):
// UI и Debug API зовут одну и ту же функцию, поэтому «через API деплоится не
// так, как кнопкой» невозможно по построению — тот же урок, что SPEC 098
// зафиксировал для пары «Настроить/Deploy».

// ErrBuiltConfigMissing — конфиг машины ещё не собирали (Configure → Save не
// выполнялся). Вызывающий отличает это от сетевых ошибок: API отвечает 404 с
// подсказкой, UI показывает «настройте машину», а не сырую ошибку чтения.
var ErrBuiltConfigMissing = errors.New("built config for this machine does not exist yet — run Configure first")

// deployInfoTimeout — срок вопроса о версии ядра перед отправкой конфига (в тесте короче).
var deployInfoTimeout = 10 * time.Second

// DeployResult — что реально уехало на машину.
type DeployResult struct {
	// ResourcesUploaded — сколько файлов залито в ресурс-стор (совпавшие по
	// хешу пропускаются и сюда не входят).
	ResourcesUploaded int
	// ConfigSHA — sha256 отправленного конфига (lowercase hex). Сверяется с
	// Health().ActiveSHA — единственная честная проверка «доехало».
	ConfigSHA string
	// ResourcesKept — наборы, которые у нас изменились, но на машине остались
	// прежней версии: демон отказал 409, потому что на имя ссылается её
	// активный или last-good конфиг. Прежняя копия согласована с этими
	// конфигами, поэтому Deploy не обрывается, а называет их здесь.
	ResourcesKept []string
	// ResourcesRejected — наборы, содержимое которых демон не принял (422):
	// файл не загружается ядром или работающее ядро отказалось его
	// перечитать. На машине остаётся прежний файл; запись — «имя: причина».
	ResourcesRejected []string
	// Refused — настройки, которые служба машины выключила: их не разрешил её
	// администратор. Конфиг применён.
	Refused []lxdclient.RefusedSetting
}

// Deploy отправляет машине конфиг вместе с ресурсами, на которые он
// ссылается. config == nil означает «её собственный собранный config.json»
// (ErrBuiltConfigMissing, если его ещё нет).
//
// Порядок обязателен: сначала ресурсы, потом конфиг — конфиг ссылается на
// `<state_dir>/resources/<name>`, и без файлов ядро на той стороне не
// поднимется. Перезаписать файл, на имя которого ссылается активный ИЛИ
// сохранённый last-good конфиг машины, демон не даёт (409 на PUT) — и при
// остановленном ядре тоже: last-good лежит на диске. Такой набор остаётся на
// машине прежней версии (ResourcesKept), остальное заливается и конфиг
// применяется.
//
// Блокирующие сетевые вызовы — звать из горутины.
func (r *RemoteRegistry) Deploy(id string, config []byte) (DeployResult, error) {
	if config == nil {
		path := platform.GetRemoteConfigPathFor(r.dataDir, id)
		raw, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				return DeployResult{}, ErrBuiltConfigMissing
			}
			return DeployResult{}, fmt.Errorf("deploy: read %s: %w", path, err)
		}
		config = raw
	}

	step, end := TrackDeploy(id)
	defer end()
	step(DeployProgress{Stage: DeployRuleSets})

	// SPEC 185 §2.3: перед заливкой наборы машины обновляются (отсутствующие
	// и с истёкшим периодом) — изменившиеся уедут ниже по сравнению SHA-256.
	if PreDeployFunc != nil {
		PreDeployFunc(id)
	}

	resourceDir := ""
	if d, found, _ := r.Get(id); found {
		resourceDir = d.ResourceDir()
	}
	resources, err := CollectDeployResources(r.dataDir, id, resourceDir, config)
	if err != nil {
		return DeployResult{}, err
	}
	uploaded, kept, rejected, err := r.syncResourcesCounted(id, resources, func(n, total int) {
		step(DeployProgress{Stage: DeploySending, Done: n, Total: total})
	})
	if err != nil {
		return DeployResult{}, err
	}
	step(DeployProgress{Stage: DeployApplying})
	built := config
	config, stripped, err := r.confirmConfigForMachine(id, config)
	var refused []lxdclient.RefusedSetting
	if err == nil {
		refused, err = r.ApplyConfig(id, config)
	}
	if err != nil {
		return DeployResult{ResourcesUploaded: uploaded, ResourcesKept: kept, ResourcesRejected: rejected}, err
	}
	if stripped {
		r.keepDeployedConfig(id, built, config)
	}
	sum := sha256.Sum256(config)
	res := DeployResult{
		ResourcesUploaded: uploaded,
		ConfigSHA:         hex.EncodeToString(sum[:]),
		ResourcesKept:     kept,
		ResourcesRejected: rejected,
		Refused:           refused,
	}
	debuglog.InfoLog("remote deploy: %q done (%d resource(s), %d kept, config %s…)", id, res.ResourcesUploaded, len(kept), res.ConfigSHA[:12])
	// SPEC 207: каталоги tailscale удалённых узлов и продление остальных.
	go r.syncRemoteTailscaleState(id)
	return res, nil
}

// confirmConfigForMachine приводит конфиг к ядру, которое его исполнит. Собран
// он по версии из кэша паспорта, а ядро с тех пор могли обновить или откатить
// (или версии в кэше не было вовсе), поэтому версия спрашивается у машины
// заново; не назвала — версия неизвестна, конфиг пишется в старой форме.
//
// Ошибка — только когда соединения с машиной нет вовсе: apply шёл бы тем же
// путём и ждал бы свой срок ещё раз.
func (r *RemoteRegistry) confirmConfigForMachine(id string, config []byte) ([]byte, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), deployInfoTimeout)
	defer cancel()
	var connected atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { connected.Store(true) }})
	version := ""
	info, err := r.InfoCtx(ctx, id)
	switch {
	case err == nil:
		version = info.Version
	case !connected.Load():
		return config, false, fmt.Errorf("remote apply: %w", err)
	default:
		debuglog.WarnLog("remote deploy: %q did not report its core version: %v", id, err)
	}
	config, changed := coreconfig.ConfirmConfigForCore(config, version)
	return config, changed, nil
}

// keepDeployedConfig записывает отправленный конфиг на место собранного: с
// активным на машине сверяется хеш этого файла, и без записи машина вечно
// числилась бы неразвёрнутой. Файл, который уже не равен built (пересобран за
// время Deploy или отправляли не его), не трогается. Сбой записи Deploy не
// отменяет: конфиг на машине уже применён.
func (r *RemoteRegistry) keepDeployedConfig(id string, built, sent []byte) {
	path := platform.GetRemoteConfigPathFor(r.dataDir, id)
	onDisk, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(onDisk, built) {
		return
	}
	tmp := path + ".tmp"
	err = os.WriteFile(tmp, sent, platform.DefaultFileMode)
	if err == nil {
		err = platform.ReplaceFile(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
		debuglog.WarnLog("remote deploy: %q: keep the deployed config: %v", id, err)
		return
	}
	// Настройки те же, сменился только файл: запись о сборке идёт за ним.
	if d, ok, _ := r.Get(id); ok && d.Built != nil && d.Built.ConfigSHA == sumHex(built) {
		if err := r.SetBuilt(id, MachineBuild{ConfigSHA: sumHex(sent), StatePrint: d.Built.StatePrint}); err != nil {
			debuglog.WarnLog("remote deploy: %q: build record: %v", id, err)
		}
	}
}

// syncResourcesCounted — тело SyncResources, возвращающее число залитых
// файлов и имена оставленных (нужно Deploy для ответа API).
//
// 409 «имя занято активным или last-good конфигом» — не ошибка: файл
// остаётся на машине прежней версии (согласованной с её конфигами) и
// попадает в kept. 422 «содержимое не годится» — тоже не обрыв: на машине
// прежний файл, запись «имя: причина» попадает в rejected. Любая другая
// ошибка заливки обрывает цикл.
func (r *RemoteRegistry) syncResourcesCounted(id string, files map[string][]byte, sending func(n, total int)) (int, []string, []string, error) {
	if len(files) == 0 {
		return 0, nil, nil, nil
	}
	client, err := r.adminClient(id)
	if err != nil {
		return 0, nil, nil, err
	}
	remote, err := client.Resources()
	if err != nil {
		return 0, nil, nil, fmt.Errorf("remote resources: list: %w", err)
	}
	have := make(map[string]string, len(remote))
	for _, res := range remote {
		have[res.Name] = strings.ToLower(res.SHA256)
	}

	names := make([]string, 0, len(files))
	for name, body := range files {
		sum := sha256.Sum256(body)
		if have[name] == hex.EncodeToString(sum[:]) {
			continue // на машине уже ровно этот файл
		}
		names = append(names, name)
	}
	sort.Strings(names) // детерминированный порядок — читаемые логи

	uploaded := 0
	var kept, rejected []string
	for i, name := range names {
		body := files[name]
		sending(i+1, len(names))
		if _, putErr := client.PutResource(name, body); putErr != nil {
			var resErr *lxdclient.ResourceError
			if errors.As(putErr, &resErr) && resErr.InUse() {
				debuglog.WarnLog("remote resources: %q on %q kept at the previous version — the machine's active or last-good config references it", name, id)
				kept = append(kept, name)
				continue
			}
			if errors.As(putErr, &resErr) && resErr.Rejected() {
				debuglog.WarnLog("remote resources: %q on %q rejected by the machine, the previous file stays: %s", name, id, resErr.Message)
				rejected = append(rejected, name+": "+resErr.Message)
				continue
			}
			return uploaded, kept, rejected, fmt.Errorf("remote resources: upload %q: %w", name, putErr)
		}
		uploaded++
	}
	if uploaded > 0 {
		debuglog.InfoLog("remote resources: uploaded %d file(s) to %q", uploaded, id)
	}
	return uploaded, kept, rejected, nil
}

// RollbackCore откатывает ядро машины на last-good конфиг (POST /admin/rollback).
// Блокирующий сетевой вызов — звать из горутины.
func (r *RemoteRegistry) RollbackCore(id string) error {
	client, err := r.adminClient(id)
	if err != nil {
		return err
	}
	if err := client.Rollback(); err != nil {
		return fmt.Errorf("remote rollback: %w", err)
	}
	return nil
}

// ActiveConfig возвращает РАБОТАЮЩИЙ конфиг с машины (GET /admin/config) —
// не путать с локально собранным config.json машины.
func (r *RemoteRegistry) ActiveConfig(id string) ([]byte, error) {
	client, err := r.adminClient(id)
	if err != nil {
		return nil, err
	}
	return client.ActiveConfig()
}

// AdminDo — произвольный запрос admin-плоскости машины (raw REST passthrough,
// SPEC 100 §3.7). Канал, пин и мандат берутся из записи реестра: это туннель
// к конкретному сопряжённому демону, а не открытый прокси.
func (r *RemoteRegistry) AdminDo(id, method, path string, body []byte, contentType string) (int, []byte, string, error) {
	client, err := r.adminClient(id)
	if err != nil {
		return 0, nil, "", err
	}
	return client.Do(method, path, body, contentType)
}

// PreDeployFunc — шаг перед Deploy, внедряется контроллером (как
// CreateHTTPClientFunc): обновление файлов наборов машины. nil — шага нет.
var PreDeployFunc func(machineID string)
