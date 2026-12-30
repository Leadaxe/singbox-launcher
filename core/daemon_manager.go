//go:build darwin || (windows && !386)

package core

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/lxdclient"
	"singbox-launcher/internal/platform"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	// Подсказка вместо команды install/copy, пока ядро лаунчера не умеет
	// root-owned копию (serviceCoreGate).
	// Кнопка ядра на вкладке Local: «Download v…», когда ядра нет, и
	// «Reinstall v…», когда стоит другая версия (core_dashboard_tab_status.go).
	daemonServiceCoreTooOldText  = "The launcher core (%s) is older than %s and cannot install a root-owned service. Update the core to v%s first: Local tab → Core, then install or update the service."
	daemonServiceCoreUnknownText = "The launcher core (%s) is not a numbered sing-box-lx release, so the launcher cannot confirm it installs a root-owned service. Update the core to v%s first: Local tab → Core, then install or update the service."
)

// Менеджер службы демона `sing-box lxd`, общая часть: снимок состояния для
// UI и Debug API, сопряжение, подготовка конфига к доставке демону, сборка
// команд службы и диалог после обновления ядра. Платформенное — в
// daemon_manager_<os>.go: определение службы у менеджера служб ОС, рендер
// команды для исполнения с правами и открытие терминала.
//
// Модель владения: демон полностью самодостаточен в своём state-dir —
// daemon.json (listen/tls/secret), ключи, доверенные клиенты, last-good.
// Лаунчер НЕ генерирует и НЕ хранит секрет демона; у него остаётся только
// собственная клиентская пара (bin/daemon/).

const (
	// daemonDefaultListen — отображаемый дефолт адреса управляющего канала
	// (install сканирует свободный порт с 19091; фактический адрес приезжает
	// в приглашении и сохраняется при сопряжении).
	daemonDefaultListen = "127.0.0.1:19091"
	// daemonLegacySecretFileName — файл Bearer-секрета старой модели (до
	// ревизии владения). Больше не создаётся; UnpairDaemon подчищает остатки.
	daemonLegacySecretFileName = "secret"
)

// prepareConfigForDaemon готовит config.json перед отправкой демону:
//  1. cache_file.path → абсолютный в runtimeDir — каталоге, которым владеет
//     демон (state_dir из /admin/info). До ядра lx.53 демон работал из "/",
//     и относительный путь уходил в read-only корень и валил старт. С lx.53
//     относительный путь лёг бы в core_dir (`<state_dir>/core`), но путь
//     остаётся прежним: переезд cache.db один раз сбросил бы выбор узлов в
//     группах и кеш наборов правил;
//  2. experimental.clash_api УДАЛЯЕТСЯ — в daemon-режиме управление и ноды
//     идут по gRPC (GetGroups/SelectOutbound/URLTestOutbound), а трафик — по
//     gRPC SubscribeConnections. Clash API демону не нужен вовсе: убираем его,
//     чтобы не занимать порт и не плодить второй управляющий канал. Classic
//     этой функции не проходит — там Clash остаётся (см. развилку
//     ProxyTransport: classic=Clash HTTP, daemon=gRPC).
//
// Шаги (3)–(4) — платформенные (prepareConfigForDaemonWith).
//
// Конфиг — JSONC (с комментариями): стрипим их (jsonc.ToJSON), правим map,
// сериализуем чистым JSON (демон толерантен к обоим). Возвращает исходный
// конфиг без изменений, если править нечего.
func prepareConfigForDaemon(config []byte, runtimeDir string) ([]byte, error) {
	out, _, err := prepareConfigForDaemonWith(config, runtimeDir, daemonPrepOptions{})
	return out, err
}

// daemonPrepOptions — платформенные шаги подготовки конфига (SPEC 141 §7).
type daemonPrepOptions struct {
	// launcherSetsProxy — шаг (3), Windows: системный прокси ставит лаунчер
	// в профиле пользователя, демону каждый set_system_proxy: true уходит
	// как false, адрес первого возвращается вызывающему.
	launcherSetsProxy bool
	// tailscaleLocalRoot — шаг (4): state_directory и taildrop_directory
	// узлов tailscale, которые сборка поставила под этим корнем (DataDir),
	// демону не уходят; "" — шага нет.
	tailscaleLocalRoot string
}

// daemonPlatformPrepOptions — шаги (3)–(4) этой платформы.
func daemonPlatformPrepOptions() daemonPrepOptions {
	return daemonPrepOptions{launcherSetsProxy: daemonLauncherSetsSystemProxy, tailscaleLocalRoot: daemonTailscaleLocalRoot()}
}

// prepareConfigForDaemonWith — шаги (1)–(2) и платформенные (3)–(4).
// proxyServer — строка сервера системного прокси (`http://<addr>:<port>`,
// как её строит ядро) первого inbound с set_system_proxy: true; "" — нет
// или шаг (3) выключен. config.json на диске не меняется.
func prepareConfigForDaemonWith(config []byte, runtimeDir string, opts daemonPrepOptions) (out []byte, proxyServer string, err error) {
	clean := jsonc.ToJSON(config)
	var root map[string]json.RawMessage
	if err := json.Unmarshal(clean, &root); err != nil {
		return nil, "", fmt.Errorf("parse config: %w", err)
	}
	changed := false

	if expRaw, ok := root["experimental"]; ok {
		var exp map[string]json.RawMessage
		if err := json.Unmarshal(expRaw, &exp); err != nil {
			return nil, "", fmt.Errorf("parse experimental: %w", err)
		}
		expChanged := false

		// (1) cache_file.path → абсолютный.
		if cfRaw, ok := exp["cache_file"]; ok {
			var cf map[string]json.RawMessage
			if err := json.Unmarshal(cfRaw, &cf); err != nil {
				return nil, "", fmt.Errorf("parse cache_file: %w", err)
			}
			var pathStr string
			if p, ok := cf["path"]; ok {
				_ = json.Unmarshal(p, &pathStr)
			}
			if pathStr == "" {
				pathStr = "cache.db"
			}
			if !filepath.IsAbs(pathStr) {
				abs := filepath.Join(runtimeDir, filepath.Base(pathStr))
				cf["path"], _ = json.Marshal(abs)
				exp["cache_file"], _ = json.Marshal(cf)
				expChanged = true
				debuglog.InfoLog("daemon: cache_file path %q → %q", pathStr, abs)
			}
		}

		// (2) clash_api — удаляем целиком (daemon работает по gRPC).
		if _, ok := exp["clash_api"]; ok {
			delete(exp, "clash_api")
			expChanged = true
			debuglog.InfoLog("daemon: removed clash_api (daemon uses gRPC)")
		}
		if expChanged {
			root["experimental"], _ = json.Marshal(exp)
			changed = true
		}
	}

	// (3) set_system_proxy → false, адрес первого — лаунчеру.
	if raw, ok := root["inbounds"]; ok && opts.launcherSetsProxy {
		updated, server, inChanged, err := daemonInboundsWithoutSystemProxy(raw)
		if err != nil {
			return nil, "", err
		}
		proxyServer = server
		if inChanged {
			root["inbounds"] = updated
			changed = true
		}
	}

	// (4) пути tailscale, поставленные сборкой, снимаются: путь узла
	// подставляет демон (SPEC 207 §4, ядро lx.51).
	if raw, ok := root["endpoints"]; ok && opts.tailscaleLocalRoot != "" {
		updated, epChanged, err := daemonEndpointsWithoutTailscalePaths(raw, opts.tailscaleLocalRoot)
		if err != nil {
			return nil, "", err
		}
		if epChanged {
			root["endpoints"] = updated
			changed = true
		}
	}

	if !changed {
		return config, proxyServer, nil
	}
	out, err = json.Marshal(root)
	if err != nil {
		return nil, "", fmt.Errorf("marshal config: %w", err)
	}
	return out, proxyServer, nil
}

// daemonInboundsWithoutSystemProxy — шаг (3): каждый inbound с
// set_system_proxy: true получает false; адрес первого — так, как его
// строит ядро (common/listener: пустой или неуказанный listen →
// 127.0.0.1, порт — listen_port); второй и следующие — WARN (у WinINet один
// прокси).
func daemonInboundsWithoutSystemProxy(raw json.RawMessage) (json.RawMessage, string, bool, error) {
	var inbounds []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &inbounds); err != nil {
		return nil, "", false, fmt.Errorf("parse inbounds: %w", err)
	}
	server := ""
	changed := false
	for _, in := range inbounds {
		var on bool
		if v, ok := in["set_system_proxy"]; !ok || json.Unmarshal(v, &on) != nil || !on {
			continue
		}
		in["set_system_proxy"] = json.RawMessage("false")
		changed = true
		var tag, listen string
		var port int
		_ = json.Unmarshal(in["tag"], &tag)
		_ = json.Unmarshal(in["listen"], &listen)
		_ = json.Unmarshal(in["listen_port"], &port)
		if server != "" {
			debuglog.WarnLog("daemon: inbound %q also asks for the system proxy; Windows has one — keeping %s", tag, server)
			continue
		}
		host := strings.TrimSpace(listen)
		if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
			host = "127.0.0.1"
		}
		server = "http://" + net.JoinHostPort(host, strconv.Itoa(port))
		debuglog.InfoLog("daemon: inbound %q: set_system_proxy is set by the launcher (%s), the daemon gets false", tag, server)
	}
	if !changed {
		return raw, "", false, nil
	}
	out, err := json.Marshal(inbounds)
	if err != nil {
		return nil, "", false, fmt.Errorf("marshal inbounds: %w", err)
	}
	return out, server, true, nil
}

// daemonEndpointsWithoutTailscalePaths — шаг (4): state_directory узла
// tailscale под корнем DataDir лаунчера (его поставила сборка) и
// taildrop_directory внутри него снимаются — путь подставляет демон
// (SPEC 207 §4, ядро lx.51). Явный каталог пользователя вне корня не
// трогается.
func daemonEndpointsWithoutTailscalePaths(raw json.RawMessage, localRoot string) (json.RawMessage, bool, error) {
	var endpoints []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &endpoints); err != nil {
		return nil, false, fmt.Errorf("parse endpoints: %w", err)
	}
	within := func(base, p string) bool {
		rel, err := filepath.Rel(base, p)
		return err == nil && rel != "." && rel != ".." && !filepath.IsAbs(rel) &&
			!strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	changed := false
	for _, ep := range endpoints {
		var typ, tag, stateDir string
		_ = json.Unmarshal(ep["type"], &typ)
		if typ != "tailscale" {
			continue
		}
		_ = json.Unmarshal(ep["tag"], &tag)
		_ = json.Unmarshal(ep["state_directory"], &stateDir)
		if stateDir == "" || !within(localRoot, stateDir) {
			continue
		}
		delete(ep, "state_directory")
		var taildrop string
		if json.Unmarshal(ep["taildrop_directory"], &taildrop) == nil && taildrop != "" && within(stateDir, taildrop) {
			delete(ep, "taildrop_directory")
		}
		changed = true
		debuglog.DebugLog("daemon: tailscale %q: the daemon sets the state path", tag)
	}
	if !changed {
		return raw, false, nil
	}
	out, err := json.Marshal(endpoints)
	if err != nil {
		return nil, false, fmt.Errorf("marshal endpoints: %w", err)
	}
	return out, true, nil
}

// DaemonUIStatus — снимок состояния демона для секции настроек.
type DaemonUIStatus struct {
	// CoreSupportsLxd — установленное ядро имеет сабкоманду lxd.
	CoreSupportsLxd bool
	// ServiceInstalled — определение системной службы есть (на macOS — plist).
	ServiceInstalled bool
	// Paired — есть клиентская пара и пин сервера (mTLS-сопряжение).
	Paired bool
	// Address — настроенный адрес управляющего канала.
	Address string
	// Reachable — админ-плоскость ответила на /admin/status.
	Reachable bool
	// CoreStatus — idle | started | fatal (пусто, если недостижим).
	CoreStatus string
	// LastError — last_error из статуса демона.
	LastError string
	// InterruptedApply — демон обнаружил, что предыдущий apply был прерван
	// смертью процесса (загрузился last-good). Информационный сигнал.
	InterruptedApply bool
	// CoreCloseTimeout — прошлый процесс демона вышел, потому что старое ядро
	// не закрылось в срок (ядро lx.53+); nil — не было.
	CoreCloseTimeout *lxdclient.CoreCloseTimeout
	// DaemonVersion/StateDir — паспорт демона (/admin/info); пусто, если
	// демон недостижим или собран до появления info-эндпоинта.
	DaemonVersion string
	StateDir      string
	// Service — вердикт классификатора службы (SPEC 136 §4): что запускает
	// launchd, root-owned ли это копия, то ли в ней ядро, что у лаунчера, и
	// из того ли образа работает демон. Заменил сверку путей SPEC 135 §5.1.
	Service DaemonServiceCheck
	// ReachErr — почему /admin/status не ответил (текст ошибки связи; пусто,
	// если ответил или опроса не было — не сопряжено и адреса нет).
	ReachErr string
	// Passport — паспорт демона (/admin/info): пути, listen, tls, uptime для
	// окна Service (SPEC 161). PassportSeenAt — когда получен; нулевой —
	// паспорта не было ни разу за сессию.
	Passport       lxdclient.InfoData
	PassportSeenAt time.Time
	// PassportCached — паспорт из кэша сессии: демон сейчас его не отдал
	// (молчит или старый, без /admin/info).
	PassportCached bool
}

// daemonPassportCache — последний паспорт локального демона за сессию: окну
// Service нужны его пути и тогда, когда демон лёг. В памяти, не на диск:
// после перезапуска лаунчера точные платформенные пути есть и без него
// (DaemonServicePaths).
var daemonPassportCache struct {
	mu   sync.Mutex
	info lxdclient.InfoData
	seen time.Time
}

// rememberDaemonPassport кладёт свежий паспорт в кэш и в снимок.
func rememberDaemonPassport(status *DaemonUIStatus, info lxdclient.InfoData) {
	now := time.Now()
	daemonPassportCache.mu.Lock()
	daemonPassportCache.info, daemonPassportCache.seen = info, now
	daemonPassportCache.mu.Unlock()
	status.Passport, status.PassportSeenAt = info, now
}

// NoteDaemonPassport кладёт паспорт в кэш сессии без снимка (фоновый
// опрос); true — версия демона сменилась.
func NoteDaemonPassport(info lxdclient.InfoData) bool {
	daemonPassportCache.mu.Lock()
	defer daemonPassportCache.mu.Unlock()
	changed := daemonPassportCache.info.Version != info.Version
	daemonPassportCache.info, daemonPassportCache.seen = info, time.Now()
	return changed
}

// DaemonCachedVersion — версия ядра локального демона из кэша паспорта;
// "" — паспорта за сессию не было.
func DaemonCachedVersion() string {
	daemonPassportCache.mu.Lock()
	defer daemonPassportCache.mu.Unlock()
	return daemonPassportCache.info.Version
}

// cachedDaemonPassport подставляет в снимок паспорт из кэша, если он есть.
func cachedDaemonPassport(status *DaemonUIStatus) {
	daemonPassportCache.mu.Lock()
	defer daemonPassportCache.mu.Unlock()
	if daemonPassportCache.seen.IsZero() {
		return
	}
	status.Passport, status.PassportSeenAt = daemonPassportCache.info, daemonPassportCache.seen
	status.PassportCached = true
}

// DaemonStatusSnapshot собирает состояние службы/сопряжения/демона.
// Сетевые вызовы — с REST-таймаутом клиента; зовите из горутины, не из UI.
func (ac *AppController) DaemonStatusSnapshot() DaemonUIStatus {
	binDir := ac.FileService.Layout.Data.Bin()
	st := locale.LoadSettings(binDir)
	status := DaemonUIStatus{
		CoreSupportsLxd: ac.CoreSupportsLxd(),
		Address:         st.DaemonAddress,
	}
	if status.Address == "" {
		status.Address = daemonDefaultListen
	}
	status.Service = ac.daemonServiceCheck(nil, "")
	status.ServiceInstalled = status.Service.State != DaemonServiceNotInstalled
	status.Paired = st.DaemonServerFingerprint != "" && lxdclient.HasIdentity(DaemonIdentityDir(ac.FileService.Layout.Data))
	if !status.Paired && st.DaemonAddress == "" {
		cachedDaemonPassport(&status)
		return status
	}
	cfg, err := DaemonConfigFromSettings(ac)
	if err != nil {
		status.ReachErr = err.Error()
		cachedDaemonPassport(&status)
		return status
	}
	client := lxdclient.New(cfg)
	info, err := client.Status()
	if err != nil {
		debuglog.DebugLog("DaemonStatusSnapshot: status unavailable: %v", err)
		status.ReachErr = err.Error()
		cachedDaemonPassport(&status)
		return status
	}
	status.Reachable = true
	status.CoreStatus = info.Status
	status.LastError = info.LastError
	status.InterruptedApply = info.InterruptedApply
	status.CoreCloseTimeout = info.CoreCloseTimeout
	services.LogDaemonCloseTimeout("local", info.CoreCloseTimeout)
	// Паспорт демона — best-effort: старый демон без /admin/info не делает
	// снапшот ошибочным, поля просто остаются пустыми.
	if passport, infoErr := client.Info(); infoErr == nil {
		status.DaemonVersion = passport.Version
		status.StateDir = passport.StateDir
		services.LogDaemonPathProblems("local", passport.PathProblems)
		rememberDaemonPassport(&status, passport)
		addDaemonProcessVerdict(&status.Service, passport, cfg.Addr)
	} else {
		cachedDaemonPassport(&status)
	}
	if status.Service.NeedsInstall() || status.Service.NeedsBootstrap() || status.Service.State == DaemonServiceCoreTooOld {
		debuglog.DebugLog("DaemonStatusSnapshot: daemon service %s: %s", status.Service.State, status.Service.Detail)
	}
	return status
}

// DaemonAdminClient — REST-клиент admin-плоскости локального демона из
// settings.json (тот же, что строит DaemonStatusSnapshot): для команд демона
// в окне Service (SPEC 162). Сам клиент сети не трогает; его вызовы
// блокирующие — звать из горутины.
func (ac *AppController) DaemonAdminClient() (*lxdclient.Client, error) {
	cfg, err := DaemonConfigFromSettings(ac)
	if err != nil {
		return nil, err
	}
	return lxdclient.New(cfg), nil
}

// daemonServiceCheck — полный вердикт службы: файлы (daemonServiceFileCheck),
// состояние у менеджера служб ОС — на macOS launchd (NotRunning, только
// когда файлы в порядке, compareDaemonServiceRunning) и, если
// передан паспорт работающего демона, процесс. Версия ядра лаунчера (её
// кладёт файловый шаг) — для гейта install, показа и запасного вердикта
// ProcessStale.
func (ac *AppController) daemonServiceCheck(passport *lxdclient.InfoData, addr string) DaemonServiceCheck {
	check := ac.daemonServiceFileCheck()
	if check.State == DaemonServiceOK {
		compareDaemonServiceRunning(&check)
	}
	if passport != nil {
		addDaemonProcessVerdict(&check, *passport, addr)
	}
	return check
}

// addDaemonProcessVerdict — сверка с паспортом только для демона на этой
// машине: паспорт чужого адреса о локальной службе ничего не говорит.
// ProcessStale лечится install — гейт по ядру лаунчера и здесь.
func addDaemonProcessVerdict(check *DaemonServiceCheck, passport lxdclient.InfoData, addr string) {
	if !lxdclient.IsLoopbackAddr(addr) {
		return
	}
	compareDaemonServiceProcess(check, passport, daemonServiceCorePath())
	gateServiceInstall(check)
}

// launcherCoreVersion — версия ядра лаунчера для гейта команд службы
// (GetInstalledCoreVersion сам замечает смену файла); "" — ядра нет или версия не прочиталась.
func (ac *AppController) launcherCoreVersion() string {
	version, err := ac.GetInstalledCoreVersion()
	if err != nil {
		debuglog.DebugLog("daemon service: launcher core version: %v", err)
		return ""
	}
	return version
}

// DaemonServiceCoreHint — подсказка вместо команды install/copy, пока ядро
// лаунчера версии version не умеет root-owned копию: обновить ядро кнопкой
// на вкладке Local (закреплённая версия), затем установить службу. Без
// команды.
func DaemonServiceCoreHint(version string) string {
	if _, ok := parseCoreBuild(version); ok {
		return locale.Tf(daemonServiceCoreTooOldText, version, minCoreForRootOwnedService, constants.RequiredCoreVersion)
	}
	if version == "" {
		version = "?"
	}
	return locale.Tf(daemonServiceCoreUnknownText, version, constants.RequiredCoreVersion)
}

// DaemonUnsafeServiceNotice — условие модального предупреждения SPEC 136 §6:
// служба Unsafe и на этой версии лаунчера предупреждения ещё не было.
// Дёшево (plist и Lstat цепочки, без хэшей и сети; версия ядра лаунчера —
// из кэша) — зовётся на старте. servicePath — что запускает служба (или
// причина, если plist не разобрался); command — «Install or update
// service». Ядро лаунчера не умеет root-owned копию — command пуста, а
// coreHint — подсказка сначала обновить ядро.
func (ac *AppController) DaemonUnsafeServiceNotice() (servicePath, command, coreHint string, due bool) {
	check := inspectDaemonServiceDefinition(systemDaemonServiceLayout())
	if check.State != DaemonServiceUnsafe {
		return "", "", "", false
	}
	source, version := ac.serviceInstallSource()
	command, err := daemonInstallCommandFor(source, version)
	if err != nil {
		coreHint = DaemonServiceCoreHint(version)
		debuglog.WarnLog("daemon service is unsafe: %s — %v", check.Detail, err)
	} else {
		debuglog.WarnLog("daemon service is unsafe: %s — run the Install or update service command", check.Detail)
	}
	if locale.LoadSettings(ac.FileService.Layout.Data.Bin()).DaemonUnsafeNoticeVersion == constants.AppVersion {
		return "", "", "", false
	}
	servicePath = check.ServicePath
	if servicePath == "" {
		servicePath = check.Detail
	}
	return servicePath, command, coreHint, true
}

// CoreSupportsLxd проверяет, собрано ли установленное ядро с сабкомандой lxd
// (тег with_lx_command; присутствует в релизах форка как минимум с 1.14.0-lx.19 —
// проверено на darwin-arm64 для lx.19..lx.25-rc.1; релиза lx.23 не существует).
func (ac *AppController) CoreSupportsLxd() bool {
	singbox := ac.FileService.SingboxPath
	if _, err := os.Stat(singbox); err != nil {
		return false
	}
	cmd := exec.Command(singbox, "lxd", "--help")
	platform.PrepareCommand(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false
	}
	// Маркер — --state-dir: фундаментальный флаг демона (его дом), пережил
	// безфлаговую ревизию, в отличие от --listen (удалён — connection-настройки
	// живут в daemon.json, и детект по нему сломался ровно об этот контракт).
	return strings.Contains(string(out), "--state-dir")
}

// PairDaemonWithInvite выполняет сопряжение по приглашению
// `адрес#отпечаток#код` (поле сопряжения в настройках, либо авто-путь
// установки). secret — Bearer-секрет демона (пусто, если не настроен).
//
// Замечание к адресу: в приглашении стоит listen-адрес демона; для
// удалённого демона с listen 0.0.0.0 пользователь правит адрес в поле
// настроек после сопряжения.
func (ac *AppController) PairDaemonWithInvite(inviteRaw, secret string) error {
	invite, err := lxdclient.ParseInvite(inviteRaw)
	if err != nil {
		return err
	}
	identity, err := lxdclient.LoadOrCreateIdentity(DaemonIdentityDir(ac.FileService.Layout.Data))
	if err != nil {
		return err
	}
	enrollClient := lxdclient.New(lxdclient.Config{
		Addr:              invite.Addr,
		ServerFingerprint: invite.ServerFingerprint,
		Identity:          identity,
	})
	if err := enrollClient.Enroll(invite.Code, "singbox-launcher"); err != nil {
		return err
	}

	// SPEC 097: settings.json держит ОДНО подключение — своего демона. Пока
	// сюда же писалось сопряжение с чужой машиной, pair с роутером затирал
	// адрес и пин локального демона, и лаунчер терял с ним связь (движок
	// продолжал стучаться на роутер). Не-loopback сопряжение уходит в реестр
	// удалённых машин, локальные поля не трогаем.
	if !lxdclient.IsLoopbackAddr(invite.Addr) {
		registry := services.NewRemoteRegistry(ac.FileService.Layout.Data)
		entry, impErr := registry.ImportPairedDaemon(
			invite.Addr, invite.Addr, invite.ServerFingerprint, secret,
			DaemonIdentityDir(ac.FileService.Layout.Data))
		if impErr != nil {
			return fmt.Errorf("pair: register remote daemon: %w", impErr)
		}
		debuglog.InfoLog("PairDaemonWithInvite: %s is a REMOTE daemon — stored in the registry as %q (local daemon settings untouched)",
			invite.Addr, entry.Name)
		return nil
	}

	binDir := ac.FileService.Layout.Data.Bin()
	if err := locale.UpdateSettings(binDir, func(s *locale.Settings) {
		s.DaemonAddress = invite.Addr
		s.DaemonServerFingerprint = invite.ServerFingerprint
		s.DaemonSecret = secret
	}); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	debuglog.InfoLog("PairDaemonWithInvite: enrolled at %s (server %s…)", invite.Addr, invite.ServerFingerprint[:12])

	// Если daemon-режим уже активен — пересоздаём backend с новым пином.
	ac.reloadDaemonBackendIfActive()
	return nil
}

// UnpairDaemon стирает локальное сопряжение: клиентскую пару, пин, секрет и
// адрес. Регистрация на стороне демона (если он жив) остаётся — её снимает
// `sing-box lxd client remove` или полное удаление службы.
func (ac *AppController) UnpairDaemon() error {
	ac.clearDaemonSystemProxy("unpaired")
	if err := lxdclient.RemoveIdentity(DaemonIdentityDir(ac.FileService.Layout.Data)); err != nil {
		return err
	}
	// Файл секрета старой модели (до ревизии владения): больше не создаётся,
	// но у ранних установок мог остаться — подчищаем.
	legacySecretPath := filepath.Join(DaemonIdentityDir(ac.FileService.Layout.Data), daemonLegacySecretFileName)
	if err := os.Remove(legacySecretPath); err != nil && !os.IsNotExist(err) {
		debuglog.WarnLog("UnpairDaemon: remove legacy secret file: %v", err)
	}
	binDir := ac.FileService.Layout.Data.Bin()
	return locale.UpdateSettings(binDir, func(s *locale.Settings) {
		s.DaemonAddress = ""
		s.DaemonServerFingerprint = ""
		s.DaemonSecret = ""
	})
}

// SetDaemonAddress сохраняет откорректированный адрес управляющего канала и
// пересоздаёт активный daemon-backend.
func (ac *AppController) SetDaemonAddress(address string) error {
	binDir := ac.FileService.Layout.Data.Bin()
	if err := locale.UpdateSettings(binDir, func(s *locale.Settings) { s.DaemonAddress = strings.TrimSpace(address) }); err != nil {
		return err
	}
	ac.reloadDaemonBackendIfActive()
	return nil
}

// followDaemonPlainChannel — «лаунчер следует за демоном»: демон перешёл на
// plain-канал (tls:false в его daemon.json), и закреплённый пин стал ложью.
// Сбрасываем ТОЛЬКО пин (адрес, секрет и клиентская пара остаются) и
// пересоздаём backend — следующая попытка пойдёт по plain-HTTP. Вызывается
// исключительно для loopback-адресов: авто-даунгрейд по сети — это подарок
// MITM'у (downgrade-атака), там решение остаётся за пользователем.
func (ac *AppController) followDaemonPlainChannel() {
	binDir := ac.FileService.Layout.Data.Bin()
	debuglog.InfoLog("followDaemonPlainChannel: daemon at %s dropped TLS; clearing the pinned fingerprint to follow",
		locale.LoadSettings(binDir).DaemonAddress)
	if err := locale.UpdateSettings(binDir, func(s *locale.Settings) { s.DaemonServerFingerprint = "" }); err != nil {
		debuglog.WarnLog("followDaemonPlainChannel: save settings: %v", err)
		return
	}
	ac.reloadDaemonBackendIfActive()
}

// SetDaemonSecret сохраняет Bearer-секрет и пересоздаёт активный
// daemon-backend. Нужен только для plain-h2c демона (без TLS): там нет
// сопряжения, и секрет — весь канал аутентификации; для mTLS-демона
// сертификат — полный мандат, а секрет не используется.
func (ac *AppController) SetDaemonSecret(secret string) error {
	binDir := ac.FileService.Layout.Data.Bin()
	if err := locale.UpdateSettings(binDir, func(s *locale.Settings) { s.DaemonSecret = strings.TrimSpace(secret) }); err != nil {
		return err
	}
	ac.reloadDaemonBackendIfActive()
	return nil
}

// reloadDaemonBackendIfActive пересоздаёт daemon-backend, если он активен —
// подключение должно подхватить новый адрес/пин/секрет.
func (ac *AppController) reloadDaemonBackendIfActive() {
	if ac.BackendMode() != BackendDaemon {
		return
	}
	b, err := newDaemonBackend(ac)
	if err != nil {
		debuglog.WarnLog("reloadDaemonBackendIfActive: %v", err)
		return
	}
	ac.setBackend(b)
}

// notifyDaemonServiceAfterCoreUpdate — после обновления ядра служба
// продолжает запускать свою root-owned копию (SPEC 136): до неё новое ядро
// доходит только командой install, которая обновляет копию и перезапускает
// службу. Перезапуск (kickstart) поднял бы ту же старую копию. Условие —
// plist есть, в любом движке: службу запускает launchd, и без лаунчера.
// Привилегированных вызовов нет — диалог с готовой sudo-командой.
func (ac *AppController) notifyDaemonServiceAfterCoreUpdate() {
	check := ac.daemonServiceFileCheck()
	command := daemonCoreUpdatedCommand(check, ac.FileService.SingboxPath)
	switch {
	case check.State == DaemonServiceNotInstalled:
		return
	case check.State == DaemonServiceOK:
		// Скачано то же ядро, что уже в копии: обновлять нечего.
		debuglog.InfoLog("notifyDaemonServiceAfterCoreUpdate: the service already runs this core")
		return
	case command == "":
		// CoreTooOld: скачанное ядро копию не умеет — команды нет.
		debuglog.WarnLog("notifyDaemonServiceAfterCoreUpdate: core updated; the daemon service is %s (%s)", check.State, check.Detail)
		return
	}
	debuglog.WarnLog("notifyDaemonServiceAfterCoreUpdate: core updated; the daemon service is %s (%s) until the install command runs",
		check.State, check.Detail)
	if !ac.hasUI() {
		return
	}
	// Диалог сам оборачивается в fyne.Do — зваться из горутины загрузчика можно.
	ac.showDaemonCoreUpdatedDialog(command)
}

// daemonCoreUpdatedCommand — команда диалога после скачивания ядра; "" —
// диалога нет: службы нет, копия уже это ядро (OK) или ядро лаунчера не
// умеет root-owned копию (CoreTooOld).
func daemonCoreUpdatedCommand(check DaemonServiceCheck, launcherCore string) string {
	if !check.NeedsInstall() {
		return ""
	}
	version := check.LauncherVersion
	if check.KeptVersion != "" {
		launcherCore, version = systemDaemonServiceLayout().CorePath, check.KeptVersion
	}
	command, err := daemonInstallCommandFor(launcherCore, version)
	if err != nil {
		return ""
	}
	return command
}

// DaemonBootstrapCommand — команда запуска установленной службы (состояние
// NotRunning, SPEC 136 §4, SPEC 141 §5.1): plist/определение службы и копия
// в порядке, переустанавливать нечего. macOS — `launchctl bootstrap`,
// Windows — `sc.exe start sing-box-lxd` (START у Authenticated Users нет).
func (ac *AppController) DaemonBootstrapCommand() (string, error) {
	return daemonBootstrapCommand(), nil
}

// daemonServiceFileCheck — вердикт по файлам без сети (SPEC 136 §4) для
// системной раскладки и ядра лаунчера.
func (ac *AppController) daemonServiceFileCheck() DaemonServiceCheck {
	return classifyDaemonServiceFiles(systemDaemonServiceLayout(), ac.FileService.SingboxPath,
		ac.launcherCoreVersion(), &daemonServiceHashes)
}

// daemonServiceBinaryFor — бинарь для Uninstall и `lxd client add`: копия
// службы, если plist указывает на неё и цепочка владения цела (она
// переживает удаление данных лаунчера и совпадает с работающей службой);
// иначе — ядро лаунчера, как до SPEC 136.
func daemonServiceBinaryFor(l daemonServiceLayout, launcherCore string) string {
	if inspectDaemonServiceDefinition(l).CopyUsable() {
		return l.CorePath
	}
	return launcherCore
}

// DaemonRepairCommand — sudo-команда пере-сопряжения: `lxd client add` сам
// находит state-dir установленной службы, берёт listen/секрет из её
// daemon.json и печатает свежее одноразовое приглашение — его пользователь
// вставляет в поле сопряжения. Бинарь — копия службы, если она безопасна.
func (ac *AppController) DaemonRepairCommand() string {
	return daemonServiceCommand(daemonServiceBinaryFor(systemDaemonServiceLayout(), ac.FileService.SingboxPath),
		"lxd", "client", "add", "--name", daemonClientName())
}

// DaemonClientListCommand — `lxd client list`: кому демон доверяет (вкладка
// Pairing окна Service). Бинарь — как у DaemonRepairCommand.
func (ac *AppController) DaemonClientListCommand() string {
	return daemonServiceCommand(daemonServiceBinaryFor(systemDaemonServiceLayout(), ac.FileService.SingboxPath),
		"lxd", "client", "list")
}

// DaemonClientRemoveCommand — `lxd client remove <name>`: отзыв клиента
// (имя или отпечаток из client list). Пустое имя — плейсхолдер <name>.
func (ac *AppController) DaemonClientRemoveCommand(name string) string {
	if name = strings.TrimSpace(name); name == "" {
		name = "<name>"
	}
	return daemonServiceCommand(daemonServiceBinaryFor(systemDaemonServiceLayout(), ac.FileService.SingboxPath),
		"lxd", "client", "remove", name)
}

// DaemonServicePaths — точные пути локальной службы (окно Service,
// SPEC 161): платформенная раскладка (daemonServicePathsPlatform) и адрес
// канала из настроек лаунчера. Паспорт демона поверх — MergeServicePaths.
func (ac *AppController) DaemonServicePaths() ServicePaths {
	p := daemonServicePathsPlatform()
	if addr := locale.LoadSettings(ac.FileService.Layout.Data.Bin()).DaemonAddress; addr != "" {
		p.Listen = ServicePath{Value: addr}
	}
	return p
}

// DaemonInstallCommand — «Install or update service» (SPEC 136 §5): одна
// команда для первой установки, старого небезопасного plist и обновления
// после скачивания ядра. Бинарь — всегда ядро лаунчера: ядро lx.12+ копирует
// СЕБЯ в root-owned копию службы и переписывает plist на копию
// (идемпотентно по sha, daemon.json и клиенты сохраняются, служба
// перезапускается). Никаких параметров: install сам выбирает loopback-порт
// (19091+, либо адрес существующей установки), генерирует секрет, включает
// mTLS и печатает приглашение. Адрес лаунчер узнаёт из приглашения при
// сопряжении (PairDaemonWithInvite сохраняет invite.Addr). Ядро ниже
// minCoreForRootOwnedService (или неизвестной версии) — ошибка
// *serviceCoreTooOldError вместо команды: его install записал бы в plist
// файл пользователя.
func (ac *AppController) DaemonInstallCommand() (string, error) {
	return daemonInstallCommandFor(ac.serviceInstallSource())
}

// daemonInstallCommandFor — команда install для ядра лаунчера launcherCore
// версии launcherVersion, через гейт serviceCoreGate.
func daemonInstallCommandFor(launcherCore, launcherVersion string) (string, error) {
	if err := serviceCoreGate(launcherVersion); err != nil {
		return "", err
	}
	return daemonServiceCommand(launcherCore, daemonInstallArgs()...), nil
}

// DaemonUninstallCommand собирает shell-команду удаления службы для терминала.
// purge=true — полное удаление данных демона. Бинарь — копия службы, если
// она безопасна (SPEC 136 §5), иначе ядро лаунчера. `--keep-copy` (lx.11):
// снимаются plist и launchd, root-owned копия и сайдкар остаются — её
// запускает classic-старт с TUN (SPEC 137).
func (ac *AppController) DaemonUninstallCommand(purge bool) string {
	return daemonUninstallCommandFor(daemonServiceBinaryFor(systemDaemonServiceLayout(), ac.FileService.SingboxPath), purge, true)
}

// daemonUninstallCommandFor — команда удаления службы. keepCopy=false —
// копия уходит вместе со службой (подсказка «Remove all data…»: всё,
// что поставил лаунчер, уходит с данными).
func daemonUninstallCommandFor(binary string, purge, keepCopy bool) string {
	args := []string{"lxd", "--service=uninstall"}
	if keepCopy {
		args = append(args, "--keep-copy")
	}
	if purge {
		args = append(args, "--purge")
	}
	return daemonServiceCommand(binary, args...)
}

// --- Операции службы с правами (SPEC 141 §5) ---------------------------
//
// Панель, диалоги ядра (TUN без прав, гейт classic, «Core updated») и Debug
// API зовут одни и те же операции. На Windows операция исполняется через
// runas (ShellExecuteExW, окно UAC) с ожиданием кода выхода, и итог
// возвращается в DaemonRunResult; на macOS команда открывается в Terminal
// (sudo), итог пользователь видит там (DaemonRunResult.InTerminal).
// Платформенный признак — DaemonOpsElevated. Операции блокируют до ответа
// UAC и выхода процесса (до daemonRunWaitTimeout) — звать из горутины, не
// из UI-потока; на время ожидания — строка DaemonRunWaitingText.

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	daemonRunWaitingText      = "Waiting for the administrator command…"
	daemonRunFailedText       = "The command failed (exit code %d). Run it in an elevated terminal to see its output:"
	daemonRunStillRunningText = "The administrator command is still running. Check the status again in a minute."
	daemonRunNoInviteText     = "The service is installed, but no invite was received. Pair it as a separate step:"
	daemonRunPairFailedText   = "The command succeeded, but pairing failed: %s"
	daemonWarnForeignDataText = "The service data folder was readable by another account before this install. Rotate the admin secret in daemon.json and pair again if this computer is shared."
	daemonWarnMovedAsideText  = "The data folder of the service belonged to another account of this computer. It is kept as %s, and a new one was created. This launcher pairs with the service again by itself; other launchers that managed this service have to be paired again."
)

// DaemonCommand — команда службы (SPEC 141 §5.1): исполняется argv
// {Binary, Args}; String — только показ и Copy.
type DaemonCommand struct {
	Binary string
	Args   []string
}

// String — платформенный рендер для показа и Copy (daemonServiceCommand):
// macOS — `sudo '<bin>' args`, Windows — PowerShell `& '<bin>' args`
// (одинарная кавычка удваивается). Пустая команда — "".
func (c DaemonCommand) String() string {
	if c.Binary == "" {
		return ""
	}
	return daemonServiceCommand(c.Binary, c.Args...)
}

// IsZero — команды нет (гейт версии ядра, служба не установлена).
func (c DaemonCommand) IsZero() bool { return c.Binary == "" }

// DaemonServiceOp — операция службы (SPEC 141 §5.1).
type DaemonServiceOp string

const (
	// DaemonOpInstall — «Install or update the service»: install с
	// --invite-out и сопряжение по файлу приглашения (Windows).
	DaemonOpInstall DaemonServiceOp = "install"
	// DaemonOpStart — NotRunning: Windows `sc.exe start sing-box-lxd`,
	// macOS `launchctl bootstrap`.
	DaemonOpStart DaemonServiceOp = "start"
	// DaemonOpFreshInvite — «Need a fresh invite»: `lxd client add` с
	// --invite-out и сопряжение (Windows).
	DaemonOpFreshInvite DaemonServiceOp = "fresh_invite"
	// DaemonOpUninstall — `--service=uninstall [--keep-copy] [--purge]`.
	DaemonOpUninstall DaemonServiceOp = "uninstall"
	// DaemonOpCopy — `--service=copy`: копия для classic с правами, службы
	// нет (SPEC 141 §8).
	DaemonOpCopy DaemonServiceOp = "copy"
	// DaemonOpRestart — перезапуск службы (окно Service, SPEC 161): macOS
	// `launchctl kickstart -k`, Windows `Restart-Service -Force`.
	DaemonOpRestart DaemonServiceOp = "restart"
)

// DaemonServiceWarning — предупреждение install/copy из сайдкара копии
// (`warnings[{code, text}]`, SPEC 141 §3 п. 3, §5.3).
type DaemonServiceWarning struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

// daemonWarnStateDirForeign — каталог данных службы до install был
// читаем чужому SID (SPEC 141 §3 п. 2a).
const daemonWarnStateDirForeign = "state_dir_foreign_before_install"

// daemonWarnStateDirMoved — каталог данных принадлежал другой учётной записи:
// install отодвинул его и создал новый (SPEC 218 ядра). Имя отодвинутого —
// в тексте ядра.
const daemonWarnStateDirMoved = "state_dir_moved_aside"

var movedAsideRe = regexp.MustCompile(`it is moved to (.+?) and a new one is created`)

// DisplayText — текст предупреждения для показа: известный код —
// локализованный текст SPEC 141 §5.3, прочие — text ядра как есть.
func (w DaemonServiceWarning) DisplayText() string {
	if w.Code == daemonWarnStateDirForeign {
		return locale.T(daemonWarnForeignDataText)
	}
	if w.Code == daemonWarnStateDirMoved {
		if m := movedAsideRe.FindStringSubmatch(w.Text); m != nil {
			return locale.Tf(daemonWarnMovedAsideText, m[1])
		}
	}
	if w.Text != "" {
		return w.Text
	}
	return w.Code
}

// DaemonRunResult — итог операции службы (SPEC 141 §5.2–5.3).
type DaemonRunResult struct {
	Op DaemonServiceOp
	// Command — команда операции в виде для показа и Copy (без
	// --invite-out: её выполняют в консоли администратора и видят вывод).
	// При коде ≠ 0 и при ошибке запуска панель показывает её с Copy.
	Command DaemonCommand
	// InTerminal — macOS: команда открыта в Terminal, итог — там; прочие
	// поля пусты (кроме Err, если Terminal не открылся).
	InTerminal bool
	// CoreHint — команды нет: ядро лаунчера не умеет защищённую копию
	// (install, copy; DaemonServiceCoreHint). Command пуста.
	CoreHint string
	// Cancelled — пользователь отказал в UAC (platform.ErrElevationCancelled):
	// строка статуса, диалог остаётся открытым.
	Cancelled bool
	// Err — ошибка запуска (ShellExecuteExW) или, при коде 0, чтения
	// приглашения и сопряжения.
	Err error
	// Exited / ExitCode — процесс завершился, его код выхода.
	Exited   bool
	ExitCode int
	// TimedOut — daemonRunWaitTimeout прошёл, процесс ещё работает; он не
	// убивается.
	TimedOut bool
	// Paired — install / fresh invite: сопряжено по файлу --invite-out.
	Paired bool
	// Warnings — warnings сайдкара после install/copy (показать и в лог).
	Warnings []DaemonServiceWarning
	// StatusChecked / StatusCode — install с кодом 1: код `lxd
	// --service=status` ядра лаунчера (0 OK, 2 MISMATCH/UNSAFE, 3 NOT
	// INSTALLED, 4 COPY ONLY, 5 NOT RUNNING, 1 ошибка).
	StatusChecked bool
	StatusCode    int
	// NoInvite — install с кодом 1, status 0, служба есть, файла
	// приглашения нет: следующий шаг — DaemonOpFreshInvite (второе окно
	// UAC). FreshInvite — его команда для показа и Copy.
	NoInvite    bool
	FreshInvite DaemonCommand
	// Service — вердикт классификатора, пересчитанный после команды.
	Service DaemonServiceCheck
}

// Succeeded — команда отработала с кодом 0 и, для install и fresh invite,
// сопряжение по приглашению прошло.
func (r DaemonRunResult) Succeeded() bool {
	if r.InTerminal || r.CoreHint != "" || r.Cancelled || r.TimedOut || !r.Exited || r.ExitCode != 0 || r.Err != nil {
		return false
	}
	switch r.Op {
	case DaemonOpInstall, DaemonOpFreshInvite:
		return r.Paired
	}
	return true
}

// StatusText — строка статуса для панели и диалогов (SPEC 141 §5.3), с
// предупреждениями сайдкара отдельными строками. "" — показывать нечего
// (macOS: итог в Terminal). Команду для Copy (Command или FreshInvite)
// вызывающий показывает сам.
func (r DaemonRunResult) StatusText() string {
	var head string
	switch {
	case r.InTerminal:
		if r.Err != nil {
			return r.Err.Error()
		}
		return ""
	case r.CoreHint != "":
		return r.CoreHint
	case r.Cancelled:
		head = locale.T("The administrator prompt was cancelled.")
	case r.TimedOut:
		head = locale.T(daemonRunStillRunningText)
	case !r.Exited && r.Err != nil:
		head = locale.Tf("Could not run the command as administrator: %s", r.Err.Error())
	case r.NoInvite:
		head = locale.T(daemonRunNoInviteText)
	case r.Exited && r.ExitCode != 0:
		head = locale.Tf(daemonRunFailedText, r.ExitCode)
	case r.Err != nil:
		head = locale.Tf(daemonRunPairFailedText, r.Err.Error())
	case r.Paired:
		head = locale.T("Paired with the daemon.")
	case r.Op == DaemonOpStart:
		head = locale.T("The service was started.")
	case r.Op == DaemonOpRestart:
		head = locale.T("The service was restarted.")
	case r.Op == DaemonOpUninstall:
		head = locale.T("The service was removed.")
	case r.Op == DaemonOpCopy:
		head = locale.T("The core copy was created or updated.")
	}
	lines := []string{head}
	for _, w := range r.Warnings {
		lines = append(lines, "⚠ "+w.DisplayText())
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// DaemonRunWaitingText — строка статуса на время операции (окно UAC и
// ожидание выхода процесса).
func DaemonRunWaitingText() string { return locale.T(daemonRunWaitingText) }
