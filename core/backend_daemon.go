//go:build darwin || (windows && !386)

package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	emptypb "google.golang.org/protobuf/types/known/emptypb"

	"singbox-launcher/api"
	coreconfig "singbox-launcher/core/config"
	"singbox-launcher/core/services"
	daemonpb "singbox-launcher/internal/daemonpb"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/lxdclient"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
	tprof "singbox-launcher/internal/traffic"
)

// DaemonBackend — движок daemon-режима: ядро живёт внутри долгоживущего
// `sing-box lxd` (служба ОС; на macOS — launchd), лаунчер управляет им по admin REST
// (apply/start/stop) и наблюдает по gRPC daemon.StartedService (протокол
// Android-линии). Смена конфига — in-process подмена инстанса в демоне:
// без убийства процесса, без пароля, с валидацией и автооткатом на
// last-good на стороне демона.
type DaemonBackend struct {
	ac    *AppController
	admin *lxdclient.Client

	ctx    context.Context
	cancel context.CancelFunc

	connMu sync.Mutex
	conn   *grpc.ClientConn

	// transport — этот backend's gRPC proxy-транспорт (установлен в
	// APIService.transportOverride). Хранится, чтобы Close снимал ТОЛЬКО
	// свой override, а setBackend мог переустановить его после Close чужого.
	transport *daemonProxyTransport

	// applyMu сериализует Start/Restart/Stop от дребезга кнопок.
	applyMu sync.Mutex
	// starts — сколько запусков сейчас выполняется: Start, Restart и повтор
	// после FATAL (beginStart).
	starts atomic.Int32
	// stopGen растёт на каждом Stop; startGen — его значение у последнего
	// начатого запуска. Разошлись — запуск отменён (startPhase).
	stopGen  atomic.Uint64
	startGen atomic.Uint64

	// rejectTries — сколько узлов выключено за текущий заход Start/Restart
	// по второму источнику сигнала (422 / FATAL). Сбрасывается при STARTED.
	rejectTries int32
	// tailscaleTouchLoop — 1, когда суточный touch каталогов tailscale
	// запущен (SPEC 207).
	tailscaleTouchLoop int32

	// Кольцевой буфер логов ядра из gRPC SubscribeLog: в daemon-режиме
	// stdout/stderr ядра принадлежат службе (файл в root-каталоге 0700),
	// поэтому вьюер логов читает отсюда.
	logMu    sync.Mutex
	logLines []string

	// connTracker — накопительный снимок соединений из SubscribeConnections
	// (traffic-график по gRPC вместо Clash /connections).
	connTracker *tprof.ConnTracker

	// tailscale — кеш последнего снимка SubscribeTailscaleStatus (SPEC 130);
	// стрим держит superviseTailscale.
	tailscale services.TailscaleStatusCache

	// openconnect — кеш последнего снимка SubscribeOpenConnectStatus
	// (SPEC 167); стрим держит superviseOpenConnect.
	openconnect services.OpenConnectStatusCache

	// link — состояние канала к демону для индикатора у «Core Status».
	// Считается по кадрам статус-стрима: отдельного heartbeat нет, чтобы не
	// добавлять трафик ради кружка.
	linkMu sync.Mutex
	link   DaemonLinkState

	// coreUp — работает ли ядро, по тому же стриму: им живут остальные подписки.
	coreUp coreGate

	// appliedProxy — строка системного прокси последнего успешного apply
	// (string; "" — прокси не просили). Windows: лаунчер ставит его сам
	// (SPEC 141 §7) и возвращает, когда ядро снова started.
	appliedProxy atomic.Value

	// sentConfig — последний отправленный службе конфиг: по нему ищется узел,
	// названный в отказе.
	sentConfig atomic.Pointer[[]byte]
}

// daemonLogMaxLines зеркалит кольцевой буфер демона (lxd logMaxLines).
const daemonLogMaxLines = 3000

// daemonLinkFailThreshold — сколько промахов подряд превращают «моргнуло»
// (жёлтый) в «не отвечает» (красный). Зеркалит heartbeatFailThreshold у
// маркеров удалённых машин, чтобы индикаторы читались одинаково.
const daemonLinkFailThreshold = 2

// LinkState отдаёт снимок состояния канала (AppController.DaemonLink).
func (b *DaemonBackend) LinkState() DaemonLinkState {
	b.linkMu.Lock()
	defer b.linkMu.Unlock()
	return b.link
}

// noteLinkOK отмечает пришедший кадр статуса; возвращает true, если состояние
// маркера изменилось и UI надо перерисовать (первый кадр, возврат после
// промахов, смена fatal-состояния ядра).
func (b *DaemonBackend) noteLinkOK(coreFatal bool, fatalErr string) bool {
	b.linkMu.Lock()
	defer b.linkMu.Unlock()
	changed := !b.link.EverConnected || b.link.FailStreak > 0 || b.link.CoreFatal != coreFatal
	b.link.EverConnected = true
	b.link.FailStreak = 0
	b.link.LastErr = ""
	b.link.LastOK = time.Now()
	b.link.CoreFatal = coreFatal
	b.link.FatalErr = fatalErr
	return changed
}

// noteLinkFail отмечает промах канала. Перерисовку просим только на смене
// цвета маркера (первый промах — жёлтый, порог — красный), как в heartbeat
// удалённых машин.
func (b *DaemonBackend) noteLinkFail(err error) bool {
	b.linkMu.Lock()
	defer b.linkMu.Unlock()
	b.link.FailStreak++
	if err != nil {
		b.link.LastErr = err.Error()
	}
	return b.link.FailStreak == 1 || b.link.FailStreak == daemonLinkFailThreshold
}

// DaemonIdentityDir — каталог клиентской пары сопряжения (bin/daemon).
func DaemonIdentityDir(dataDir paths.DataDir) string {
	return platform.GetDaemonIdentityDir(dataDir)
}

// DaemonConfigFromSettings строит конфиг клиента демона из settings.json.
// Ошибка — если daemon-режим не сконфигурирован (нет адреса) или не удалось
// поднять клиентскую пару при включённом TLS.
func DaemonConfigFromSettings(ac *AppController) (lxdclient.Config, error) {
	binDir := ac.FileService.Layout.Data.Bin()
	st := locale.LoadSettings(binDir)
	if st.DaemonAddress == "" {
		return lxdclient.Config{}, fmt.Errorf("daemon is not configured: install the service or pair via invite")
	}
	cfg := lxdclient.Config{
		Addr:              st.DaemonAddress,
		ServerFingerprint: st.DaemonServerFingerprint,
		Secret:            st.DaemonSecret,
	}
	if cfg.TLSEnabled() {
		ident, err := lxdclient.LoadOrCreateIdentity(DaemonIdentityDir(ac.FileService.Layout.Data))
		if err != nil {
			return lxdclient.Config{}, err
		}
		cfg.Identity = ident
	}
	return cfg, nil
}

// newDaemonBackend конструирует daemon-движок из settings.json и запускает
// supervisor статуса. Вызывается из initBackendFromSettings/SwitchBackendMode.
// Платформа без готового слоя службы (daemonEngineAvailable) — отказ, и
// лаунчер остаётся на classic.
func newDaemonBackend(ac *AppController) (CoreBackend, error) {
	if err := daemonEngineAvailable(); err != nil {
		return nil, err
	}
	cfg, err := DaemonConfigFromSettings(ac)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	b := &DaemonBackend{
		ac:     ac,
		admin:  lxdclient.New(cfg),
		ctx:    ctx,
		cancel: cancel,
	}
	b.transport = &daemonProxyTransport{b: b}
	b.connTracker = tprof.NewConnTracker()
	if ac.APIService != nil {
		ac.APIService.SetTransport(b.transport)
	}
	go b.superviseStatus()
	go b.superviseLogs()
	go b.superviseConnections()
	go b.superviseTailscale()
	go b.superviseOpenConnect()
	b.startTailscaleTouchLoop()
	return b, nil
}

// reinstallTransport переустанавливает свой transport-override в APIService.
// Вызывается setBackend после Close предыдущего backend'а (тот мог снять
// общий override в nil). Идемпотентно.
func (b *DaemonBackend) reinstallTransport() {
	if b.ac.APIService != nil && b.transport != nil {
		b.ac.APIService.SetTransport(b.transport)
	}
}

// ownProxyTransport — gRPC-транспорт этого бэкенда, тот же, что ставит
// reinstallTransport. Читается напрямую, а не из APIService: там может стоять
// транспорт удалённой машины (см. AppController.LocalProxyTransport).
func (b *DaemonBackend) ownProxyTransport() services.ProxyTransport {
	if b.transport == nil {
		return nil
	}
	return b.transport
}

// diagnoseReachError превращает сырую ошибку связи с демоном в понятный
// пользователю совет (английский) и реализует «лаунчер следует за демоном»:
// режимом канала владеет демон (tls в его daemon.json), клиент лишь
// обнаруживает смену (lxdclient.DetectChannel) и подстраивается — на
// loopback сброс пина автоматический, по сети только совет (авто-даунгрейд
// в сетевом сценарии открывал бы MITM'у downgrade-атаку). Обратный переход
// (демон стал TLS) автоматике недоступен принципиально: пин нельзя
// выдумать, доверие приезжает только с приглашением.
func (b *DaemonBackend) diagnoseReachError(err error) string {
	s := err.Error()
	addr := b.admin.AddrString()
	const requiresMTLS = ". Pair with a fresh invite (mint one with `sudo sing-box lxd client add` on its host), then try again."
	switch kind := ClassifyDaemonReachError(s); kind {
	case ReachChannelMismatch, ReachConnReset:
		// Режим канала разошёлся (или демон рвёт запросы — вероятно, по той
		// же причине): какой он у демона теперь, решает проба.
		switch lxdclient.DetectChannel(addr) {
		case lxdclient.ChannelPlain:
			if kind != ReachChannelMismatch {
				break
			}
			// Профиль лаунчера — TLS (пин установлен), а на адресе живёт
			// plain-демон: демон перевели на tls:false.
			if lxdclient.IsLoopbackAddr(addr) {
				b.ac.followDaemonPlainChannel()
				return "Daemon at " + addr + " switched to plain (secret) mode — the launcher followed automatically. " +
					"If the daemon uses a secret, set it in the connection window (Servers tab, gear button), then try again."
			}
			return "Daemon at " + addr + " now runs in plain (secret) mode. " +
				"Unpair in the connection window to follow it (automatic follow over the network is disabled: it would enable downgrade attacks)."
		case lxdclient.ChannelTLS:
			// Профиль лаунчера — plain, а демон отвечает TLS: его вернули
			// на tls:true.
			return "Daemon at " + addr + " now requires mTLS" + requiresMTLS
		}
		return "Cannot reach the daemon: " + s
	case ReachDown:
		return "Daemon is not reachable at " + addr +
			". Install the service and pair (Servers tab, gear button, Local), then try again."
	case ReachCertChanged, ReachNotTrusted:
		return "Daemon certificate changed (the service was reinstalled). " +
			"Re-pair with a fresh invite (Servers tab, gear button, Local), then try again."
	}
	return "Cannot reach the daemon: " + s
}

// isActive сообщает, является ли этот backend всё ещё активным в контроллере.
// Мёртвый backend (вытеснен setBackend) не должен трогать общее состояние
// (RunningState, UI): его стримы/apply могли пережить Close.
func (b *DaemonBackend) isActive() bool {
	return b.ac.Backend() == CoreBackend(b)
}

// Mode implements CoreBackend.
func (b *DaemonBackend) Mode() BackendMode { return BackendDaemon }

// Admin возвращает REST-клиент admin-плоскости (для секции настроек).
func (b *DaemonBackend) Admin() *lxdclient.Client { return b.admin }

// StartVPN implements CoreBackend: пересборка config.json (как classic) и
// доставка его демону через POST /admin/apply. Apply валидирует конфиг
// сабпроцессом и поднимает ядро; провал старта откатывается на last-good.
func (b *DaemonBackend) StartVPN(skipRunningCheck ...bool) {
	ac := b.ac
	if ac.RunningState.IsRunning() {
		if ac.UIService != nil && ac.UIService.Application != nil && ac.UIService.MainWindow != nil {
			dialogs.ShowAutoHideInfo(ac.UIService.Application, ac.UIService.MainWindow, locale.TN(1, "Info"), locale.T("Sing-Box already running (according to internal state)."))
		}
		return
	}
	b.applyInBackground("StartVPN", false)
}

// applyInBackground — Start и Restart: запуск занимается сразу, а не в
// горутине, чтобы Stop, нажатый следом, его отменил.
func (b *DaemonBackend) applyInBackground(caller string, forced bool) {
	gen, ok := b.beginStart(caller)
	if !ok {
		return
	}
	go func() {
		defer b.endStart()
		b.ac.notifyStartPhase()
		b.applyCurrentConfig(caller, forced, gen)
	}()
}

// beginStart отмечает запуск (startPhase, CoreRunningOrStarting). false — идёт
// переезд данных. Флаг переезда сверяется после отметки, а SwitchPortable
// сверяет отметку после флага: одна из сторон заметит другую. За true следует
// endStart.
func (b *DaemonBackend) beginStart(caller string) (gen uint64, ok bool) {
	gen = b.stopGen.Load()
	b.startGen.Store(gen)
	b.starts.Add(1)
	if b.ac.IsStorageSwitching() {
		b.starts.Add(-1)
		debuglog.WarnLog("daemon.%s: refused, data move in progress", caller)
		return 0, false
	}
	return gen, true
}

func (b *DaemonBackend) endStart() {
	b.starts.Add(-1)
	b.ac.notifyStartPhase()
}

func (b *DaemonBackend) startPhase() StartPhase {
	switch {
	case b.starts.Load() == 0:
		return StartIdle
	case b.startGen.Load() == b.stopGen.Load():
		return StartPending
	default:
		return StartCancelling
	}
}

// RestartVPN implements CoreBackend: тот же apply — демон подменит инстанс
// in-process, канал управления и соединения переживут смену конфига.
//
// forced=true: Restart всегда ПОЛНОСТЬЮ пересобирает config.json, даже если
// dirty-маркеры уже сняты (авто-rebuild мог успеть их сбросить). Иначе
// applyCurrentConfig взял бы старый config.json, и правки пользователя не
// доехали бы до демона — ровно тот баг «новый конфиг не загружается при
// перезапуске». Согласовано с classic-путём кнопки Rebuild (forced=true).
func (b *DaemonBackend) RestartVPN() {
	b.applyInBackground("RestartVPN", true)
}

// applyCurrentConfig — общий путь Start/Restart: rebuild → read → apply.
// forced прокидывается в RebuildConfigIfDirty: Restart форсирует полную
// пересборку, Start — обычный dirty-путь. 422 с именем узла выключает
// узел и повторяет apply в этом же заходе (потолок daemonRejectStartCap).
// gen — из beginStart: Stop, пришедший позже, заход отменяет.
func (b *DaemonBackend) applyCurrentConfig(caller string, forced bool, gen uint64) {
	b.applyMu.Lock()
	defer b.applyMu.Unlock()
	b.applyCurrentConfigLocked(caller, forced, gen)
}

// applyCurrentConfigLocked — то же под уже взятым applyMu.
func (b *DaemonBackend) applyCurrentConfigLocked(caller string, forced bool, gen uint64) {
	// Сброс — только у настоящего нового захода (Start/Restart). Заход
	// "core-reject-fatal" — это повтор apply ВНУТРИ того же цикла FATAL→
	// выключили→apply, счётчик там должен копиться, а не обнуляться, иначе
	// daemonRejectStartCap не защищает от бесконечной пары
	// «применили → FATAL → выключили → применили» (SPEC 132 §5, ловушка 8).
	if caller != "core-reject-fatal" {
		atomic.StoreInt32(&b.rejectTries, 0)
	}
	for {
		if !b.applyOnce(caller, forced, gen) {
			return
		}
		forced = true
	}
}

// applyOnce — один проход rebuild→apply. true = повторить (узел выключен).
func (b *DaemonBackend) applyOnce(caller string, forced bool, gen uint64) bool {
	ac := b.ac

	// Pre-start rebuild — тот же хук, что в classic ProcessService.Start:
	// dirty-маркеры Wizard'а материализуются в config.json перед доставкой.
	// Restart форсирует полную пересборку (forced=true), иначе взяли бы
	// устаревший config.json. Провал пересборки — отказ с диалогом, а не
	// доставка демону старого файла.
	stopped := func() bool { return b.stopGen.Load() != gen }
	// Конфиг собирается под ядро службы: её могли обновить с прошлого запуска.
	if info, err := b.admin.Info(); err == nil {
		NoteDaemonPassport(info)
	}
	err := ac.rebuildConfigBeforeStart(forced, stopped)
	if stopped() {
		debuglog.InfoLog("daemon.%s: cancelled by Stop, config not applied", caller)
		return false
	}
	if err != nil {
		debuglog.ErrorLog("daemon.%s: config rebuild failed, config not applied: %v", caller, err)
		ac.ShowRebuildError(err)
		b.refreshUI()
		return false
	}

	// Синхронизируем APIService с пересобранным config.json. В daemon-режиме
	// Clash API из доставляемой демону копии ВЫРЕЗАН (prepareConfigForDaemon),
	// а proxy-операции идут через gRPC transport-override — но состояние
	// APIService (endpoint, Enabled) должно отражать config.json на диске,
	// чтобы возврат на classic-режим не унёс устаревший endpoint.
	if ac.APIService != nil {
		if err := ac.APIService.ReloadClashAPIConfig(); err != nil {
			debuglog.WarnLog("daemon.%s: reload Clash API config: %v", caller, err)
		}
	}
	if ac.UIService != nil && ac.UIService.ResetAPIStateFunc != nil {
		ac.UIService.ResetAPIStateFunc()
	}

	config, err := os.ReadFile(ac.FileService.ConfigPath)
	if err != nil {
		ac.ShowStartupError(fmt.Errorf("daemon apply: cannot read config.json: %w", err))
		return false
	}

	// Pre-flight: убеждаемся, что демон жив и его сертификат совпадает с
	// закреплённым, ДО отправки конфига — иначе пользователь видит сырой
	// "connection refused" / "fingerprint mismatch" вместо понятного совета.
	if _, err := b.admin.Status(); err != nil {
		msg := b.diagnoseReachError(err)
		ac.ShowStartupError(fmt.Errorf("%s", msg))
		return false
	}

	// Подготовка конфига для демона: (1) абсолютизация cache_file в каталог,
	// которым ВЛАДЕЕТ демон — state_dir из его паспорта (/admin/info); демон
	// работает с cwd="/", относительный путь ушёл бы в read-only корень.
	// Fallback на историческую константу — только если info недоступен
	// (демон старой сборки). (2) Полное удаление clash_api (всё по gRPC).
	// Classic-режим этой подготовки не проходит (cwd=bin/, единственное ядро).
	runtimeDir := daemonFallbackStateDir()
	passport, infoErr := b.admin.Info()
	if infoErr == nil && passport.StateDir != "" {
		runtimeDir = passport.StateDir
	} else if infoErr != nil {
		debuglog.WarnLog("daemon.%s: /admin/info unavailable (%v); using fallback runtime dir", caller, infoErr)
	}
	// SPEC 136: служба не на актуальной root-owned копии — громко в лог, но
	// apply не блокируется (у пользователя работающий VPN, ремонт — одна
	// команда).
	var passportPtr *lxdclient.InfoData
	if infoErr == nil {
		passportPtr = &passport
	}
	if check := ac.daemonServiceCheck(passportPtr, b.admin.AddrString()); check.NeedsInstall() {
		debuglog.WarnLog("daemon.%s: the daemon service is %s (%s) — run the Install or update service command",
			caller, check.State, check.Detail)
	} else if check.State == DaemonServiceCoreTooOld {
		debuglog.WarnLog("daemon.%s: the daemon service is %s (%s)", caller, check.State, check.Detail)
	} else if check.NeedsBootstrap() {
		debuglog.WarnLog("daemon.%s: the daemon service is installed but not running (%s) — run: %s",
			caller, check.Detail, daemonBootstrapCommand())
	}
	var proxyServer string
	prepOpts := daemonPlatformPrepOptions()
	config, proxyServer, err = prepareConfigForDaemonWith(config, runtimeDir, prepOpts)
	if err != nil {
		ac.ShowStartupError(fmt.Errorf("daemon apply: prepare config: %w", err))
		return false
	}

	// Ядро службы — своя копия и может быть старше или новее ядра лаунчера, под
	// которое собран config.json: конфиг приводится к её версии.
	// Паспорт не ответил — версия неизвестна: снимаются ключи мгновенного
	// отказа, узлы новой формы пишутся старой, остальное уходит как собрано.
	if infoErr == nil {
		config = coreconfig.GateConfigJSONForCore(config, passport.Version)
	} else {
		config, _ = coreconfig.ConfirmConfigForCore(config, "")
	}

	debuglog.InfoLog("daemon.%s: applying config.json (%d bytes) to %s", caller, len(config), b.admin.AddrString())
	b.sentConfig.Store(&config)
	refused, err := b.admin.Apply(config)
	if err != nil {
		var applyErr *lxdclient.ApplyError
		if errors.As(err, &applyErr) && applyErr.Rejected() && b.retryCoreReject(applyErr.Message) {
			debuglog.WarnLog("daemon.%s: apply rejected a node — rebuild and retry", caller)
			return true
		}
		debuglog.ErrorLog("daemon.%s: apply failed: %v", caller, err)
		// SPEC 219: Windows не дала туннелю IPv6 — своё окно с выходом.
		if !ac.showIPv6UnavailableIfMatches(err.Error()) {
			if named := ac.startFailureOfNode(err.Error(), config); named != "" {
				if applyErr != nil && applyErr.RolledBack {
					named += "\n\n" + locale.T("The previous config is running again.")
				}
				err = errors.New(named)
			} else {
				err = fmt.Errorf("daemon apply: %w", err)
			}
			ac.ShowStartupError(err)
		}
		// Статус мог смениться (откат/фатал) — supervisor подтянет.
		b.refreshUI()
		return false
	}

	if !b.isActive() {
		// Backend вытеснен (смена адреса/пересопряжение) пока летел apply —
		// не трогаем общее состояние: им владеет новый backend.
		debuglog.InfoLog("daemon.%s: applied but backend is no longer active; skipping state update", caller)
		return false
	}
	atomic.StoreInt32(&b.rejectTries, 0)
	ac.setServiceRefusedSettings(refused)
	// SPEC 141 §7: системный прокси пользователя ставит лаунчер (Windows;
	// на macOS — no-op).
	b.appliedProxy.Store(proxyServer)
	if proxyServer != "" {
		ac.setDaemonSystemProxy(proxyServer)
	} else {
		ac.clearDaemonSystemProxy("the applied config asks for no system proxy")
	}
	ac.RunningState.Set(true) // стрим статусов подтвердит
	ac.noteCoreStarted(true)
	debuglog.InfoLog("daemon.%s: config applied, core is up", caller)
	// SPEC 207: каталоги tailscale удалённых узлов и продление остальных.
	go b.syncTailscaleState()
	b.refreshUI()

	go func() {
		select {
		case <-time.After(2 * time.Second):
		case <-b.ctx.Done():
			return
		}
		ac.AutoLoadProxies()
	}()
	return false
}

// retryCoreReject выключает названный узел, если не исчерпан потолок захода.
func (b *DaemonBackend) retryCoreReject(errText string) bool {
	if b == nil || b.ac == nil {
		return false
	}
	if atomic.LoadInt32(&b.rejectTries) >= int32(daemonRejectStartCap) {
		debuglog.WarnLog("daemon: core-reject start cap of %d reached — stopping", daemonRejectStartCap)
		return false
	}
	var sent []byte
	if p := b.sentConfig.Load(); p != nil {
		sent = *p
	}
	if !b.ac.DisableNodeNamedByCore(errText, sent) {
		return false
	}
	atomic.AddInt32(&b.rejectTries, 1)
	return true
}

// retryAfterCoreFatal — ядро службы не поднялось. Обычно виноват узел: он
// выключается, и конфиг отправляется снова. Но если ядро службы сменили, оно
// отвергло прежний конфиг за форму, а не за узел: никто не выключается, конфиг
// пишется под ядро, которое отвечает.
func (b *DaemonBackend) retryAfterCoreFatal(msg string) {
	gen, ok := b.beginStart("core-reject-fatal")
	if !ok {
		return
	}
	defer b.endStart()
	// Под applyMu: пока ждали, Start мог поднять ядро с новым конфигом, и слова
	// старого отказа указали бы в нём на чужой узел.
	b.applyMu.Lock()
	defer b.applyMu.Unlock()
	if status, err := b.admin.Status(); err == nil && status.Status != "fatal" {
		debuglog.InfoLog("daemon: the refusal is outdated, the core is %s", status.Status)
		return
	}
	if info, err := b.admin.Info(); err == nil {
		NoteDaemonPassport(info)
	}
	if b.ac.configBuiltForOtherCore() {
		debuglog.WarnLog("daemon: the core of the service was changed — the config is written anew, no server is blamed")
	} else if !b.retryCoreReject(msg) {
		return
	}
	b.ac.notifyStartPhase()
	b.applyCurrentConfigLocked("core-reject-fatal", true, gen)
}

// StopVPN implements CoreBackend: ядро гаснет, демон и канал остаются жить.
func (b *DaemonBackend) StopVPN() {
	// Идущий запуск держит applyMu и может стоять на вопросе страховки.
	b.stopGen.Add(1)
	b.ac.rebuildGate.startAbandoned()
	b.ac.notifyStartPhase()
	go func() {
		b.applyMu.Lock()
		defer b.applyMu.Unlock()
		ac := b.ac
		if err := b.admin.Stop(); err != nil {
			debuglog.ErrorLog("daemon.StopVPN: %v", err)
			if ac.hasUI() {
				dialogs.ShowError(ac.UIService.MainWindow, fmt.Errorf("daemon stop: %w", err))
			}
			return
		}
		ac.clearDaemonSystemProxy("VPN stopped")
		ac.RunningState.Set(false)
	}()
}

// OnAppExit implements CoreBackend: по умолчанию выход из лаунчера оставляет
// VPN работать (это и есть смысл daemon-режима); опция DaemonStopVPNOnExit
// возвращает классическое поведение.
func (b *DaemonBackend) OnAppExit() bool {
	binDir := b.ac.FileService.Layout.Data.Bin()
	if !locale.LoadSettings(binDir).DaemonStopVPNOnExit {
		return false
	}
	if err := b.admin.Stop(); err != nil {
		debuglog.WarnLog("daemon.OnAppExit: stop failed: %v", err)
	} else {
		b.ac.clearDaemonSystemProxy("VPN stopped on exit")
	}
	b.ac.RunningState.Set(false)
	return true
}

// onEngineLeave — движок daemon сменяется на classic (SwitchBackendMode):
// системный прокси, поставленный лаунчером под демон, снимается (SPEC 141 §7).
func (b *DaemonBackend) onEngineLeave() {
	b.ac.clearDaemonSystemProxy("engine switched to classic")
}

// appliedProxyServer — строка прокси последнего успешного apply.
func (b *DaemonBackend) appliedProxyServer() string {
	s, _ := b.appliedProxy.Load().(string)
	return s
}

// Close implements CoreBackend: гасит supervisor и gRPC-соединение, снимает
// транспорт-override. Ядро в демоне не трогается.
func (b *DaemonBackend) Close() {
	b.cancel()
	// Снимаем override ТОЛЬКО если он всё ещё наш: при daemon→daemon свопе
	// новый backend уже установил свой транспорт до нашего Close, и затирать
	// его в nil нельзя (иначе proxy-операции теряют gRPC-транспорт).
	if b.ac.APIService != nil && b.ac.APIService.TransportOverride() == services.ProxyTransport(b.transport) {
		b.ac.APIService.SetTransport(nil)
	}
	b.connMu.Lock()
	if b.conn != nil {
		_ = b.conn.Close()
		b.conn = nil
	}
	b.connMu.Unlock()
}

// refreshUI дёргает статус-виджеты после операций, которые могли не дать
// перехода RunningState (Set дедуплицирует no-op вызовы).
func (b *DaemonBackend) refreshUI() {
	if b.ac.UIService != nil && b.ac.UIService.UpdateCoreStatusFunc != nil {
		b.ac.UIService.UpdateCoreStatusFunc()
	}
}

// grpcConn лениво создаёт единственное gRPC-соединение (grpc.NewClient сам
// переустанавливает транспорт при обрывах).
func (b *DaemonBackend) grpcConn() (*grpc.ClientConn, error) {
	b.connMu.Lock()
	defer b.connMu.Unlock()
	if b.conn != nil {
		return b.conn, nil
	}
	conn, err := b.admin.DialGRPC()
	if err != nil {
		return nil, err
	}
	b.conn = conn
	return conn, nil
}

// grpcClient возвращает клиента протокола StartedService.
func (b *DaemonBackend) grpcClient() (daemonpb.StartedServiceClient, error) {
	conn, err := b.grpcConn()
	if err != nil {
		return nil, err
	}
	return daemonpb.NewStartedServiceClient(conn), nil
}

// superviseStatus держит подписку SubscribeServiceStatus: демон шлёт текущий
// статус сразу при подписке и каждый переход дальше — один стрим видит всё
// без переподключения. Обрыв → reconnect с экспоненциальным backoff.
//
// Backoff сбрасывается ТОЛЬКО после реально полученного кадра: создание
// стрима у grpc-go ленивое (NewClient не коннектится, Subscribe* возвращает
// stream без ошибки даже при лежащем демоне — ошибка всплывает в первом
// Recv), поэтому сброс «по успешному Subscribe» держал бы reconnect-цикл на
// вечной 1s без роста.
func (b *DaemonBackend) superviseStatus() {
	backoff := time.Second
	for {
		if b.ctx.Err() != nil {
			return
		}
		client, err := b.grpcClient()
		if err == nil {
			var stream grpc.ServerStreamingClient[daemonpb.ServiceStatus]
			stream, err = client.SubscribeServiceStatus(b.ctx, &emptypb.Empty{})
			if err == nil {
				var recvErr error
				var received bool
				received, recvErr = b.consumeStatusStream(stream)
				if received {
					backoff = time.Second
				}
				err = recvErr
			}
		}
		if err != nil {
			debuglog.DebugLog("daemon.supervisor: status stream unavailable: %v", err)
		}
		b.coreUp.set(false) // демон молчит: о ядре ничего не известно
		// Промах канала: стрим не поднялся или оборвался. Закрытие по Close
		// (ctx отменён) промахом не считается — там уже нечего показывать.
		if b.ctx.Err() == nil && b.isActive() && b.noteLinkFail(err) {
			b.refreshUI()
		}
		select {
		case <-b.ctx.Done():
			return
		case <-time.After(backoff):
		}
		// Без этого стрима не видно и того, что служба вернулась: паузы короткие,
		// и своя пауза набора у grpc (до двух минут) не ждётся.
		if backoff < 4*time.Second {
			backoff *= 2
		}
		b.redial()
	}
}

// redial набирает оборванный канал к демону сразу и недолго ждёт итога.
func (b *DaemonBackend) redial() {
	if b.ctx.Err() != nil {
		return
	}
	conn, err := b.grpcConn()
	if err != nil || conn.GetState() != connectivity.TransientFailure {
		return
	}
	conn.ResetConnectBackoff()
	ctx, cancel := context.WithTimeout(b.ctx, time.Second)
	defer cancel()
	conn.WaitForStateChange(ctx, connectivity.TransientFailure)
}

// consumeStatusStream читает стрим до обрыва; первым значением возвращает,
// был ли получен хотя бы один кадр (стрим реально работал, а не умер на первом
// Recv), вторым — ошибку обрыва: supervisor показывает её в маркере канала.
func (b *DaemonBackend) consumeStatusStream(stream grpc.ServerStreamingClient[daemonpb.ServiceStatus]) (bool, error) {
	ac := b.ac
	received := false
	for {
		status, err := stream.Recv()
		if err != nil {
			debuglog.DebugLog("daemon.supervisor: status stream closed: %v", err)
			return received, err
		}
		received = true
		switch status.GetStatus() {
		case daemonpb.ServiceStatus_STARTED, daemonpb.ServiceStatus_STARTING:
			b.coreUp.set(true)
		default:
			b.coreUp.set(false)
		}
		if !b.isActive() {
			// Стрим вытесненного backend'а не должен дёргать общее состояние.
			continue
		}
		// Кадр дошёл — демон на связи. Маркер перерисовываем только на смене
		// состояния, а не на каждом кадре.
		if b.noteLinkOK(status.GetStatus() == daemonpb.ServiceStatus_FATAL, status.GetErrorMessage()) {
			b.refreshUI()
		}
		wasRunning := ac.RunningState.IsRunning()
		var running bool
		switch status.GetStatus() {
		case daemonpb.ServiceStatus_STARTED:
			running = true
			atomic.StoreInt32(&b.rejectTries, 0)
		case daemonpb.ServiceStatus_STARTING, daemonpb.ServiceStatus_STOPPING:
			// In-process reload (apply конфига) проходит STOPPING→STARTING→
			// STARTED без разрыва туннеля. Не мигаем RunningState в false на
			// промежуточных состояниях — держим текущее, чтобы UI не дёргался.
			running = wasRunning
		case daemonpb.ServiceStatus_IDLE:
			running = false
		case daemonpb.ServiceStatus_FATAL:
			running = false
			msg := status.GetErrorMessage()
			debuglog.ErrorLog("daemon.supervisor: core FATAL: %s", msg)
			go b.retryAfterCoreFatal(msg)
		}
		ac.RunningState.Set(running)
		// SPEC 141 §7 (Windows; macOS — no-op): ядро не работает (idle,
		// fatal, откат) — снять свой прокси, в том числе после краша
		// лаунчера: первый кадр сверяет; снова started — вернуть прокси
		// последнего apply.
		switch status.GetStatus() {
		case daemonpb.ServiceStatus_IDLE, daemonpb.ServiceStatus_FATAL:
			ac.clearDaemonSystemProxy("the core is " + strings.ToLower(status.GetStatus().String()))
		case daemonpb.ServiceStatus_STARTED:
			if p := b.appliedProxyServer(); p != "" {
				ac.setDaemonSystemProxy(p)
			}
		}
		if running && !wasRunning {
			// Ядро поднялось (в т.ч. кем-то извне) — подтянуть список нод.
			go func() {
				select {
				case <-time.After(2 * time.Second):
				case <-b.ctx.Done():
					return
				}
				ac.AutoLoadProxies()
			}()
		}
	}
}

// superviseLogs держит подписку SubscribeLog и наполняет кольцевой буфер.
// Тот же reconnect-паттерн, что у superviseStatus (сброс backoff — только
// после реально полученного кадра, см. комментарий там).
func (b *DaemonBackend) superviseLogs() {
	backoff := time.Second
	for {
		if b.ctx.Err() != nil {
			return
		}
		client, err := b.grpcClient()
		if err == nil {
			var stream grpc.ServerStreamingClient[daemonpb.Log]
			stream, err = client.SubscribeLog(b.ctx, &emptypb.Empty{})
			if err == nil && b.consumeLogStream(stream) {
				backoff = time.Second
			}
		}
		if err != nil {
			debuglog.DebugLog("daemon.logs: stream unavailable: %v", err)
		}
		select {
		case <-b.ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 10*time.Second {
			backoff *= 2
		}
	}
}

// consumeLogStream читает стрим до обрыва; true — получен хотя бы один кадр.
func (b *DaemonBackend) consumeLogStream(stream grpc.ServerStreamingClient[daemonpb.Log]) bool {
	received := false
	for {
		batch, err := stream.Recv()
		if err != nil {
			debuglog.DebugLog("daemon.logs: stream closed: %v", err)
			return received
		}
		received = true
		b.logMu.Lock()
		if batch.GetReset_() {
			b.logLines = b.logLines[:0]
		}
		for _, message := range batch.GetMessages() {
			b.logLines = append(b.logLines, services.DaemonLogText(message))
		}
		if overflow := len(b.logLines) - daemonLogMaxLines; overflow > 0 {
			b.logLines = append(b.logLines[:0], b.logLines[overflow:]...)
		}
		b.logMu.Unlock()
	}
}

// CoreLogLines implements coreLogSource: хвост буфера логов ядра.
func (b *DaemonBackend) CoreLogLines(max int) []string {
	b.logMu.Lock()
	defer b.logMu.Unlock()
	start := 0
	if max > 0 && len(b.logLines) > max {
		start = len(b.logLines) - max
	}
	out := make([]string, len(b.logLines)-start)
	copy(out, b.logLines[start:])
	return out
}

// ClashEndpoint implements clashEndpointSource. В daemon-режиме Clash API
// вырезан из конфига (prepareConfigForDaemon), потому что управление, ноды и
// трафик идут по gRPC. Поэтому Clash-эндпоинта нет: возвращаем ok=false, и
// UI-слой Clash (Test API, traffic-поллер по /connections) в daemon-режиме
// не активируется. Метод оставлен как явный сигнал «Clash недоступен», а не
// удалён, чтобы профайлер мог отличить daemon-режим от «Clash просто выключен
// в classic-конфиге».
func (b *DaemonBackend) ClashEndpoint() (baseURL, token string, ok bool) {
	return "", "", false
}

// PoolState implements poolSource через lx-RPC GetPool.
func (b *DaemonBackend) PoolState(group string) (services.PoolState, error) {
	client, err := b.grpcClient()
	if err != nil {
		return services.PoolState{}, err
	}
	ctx, cancel := context.WithTimeout(b.ctx, daemonRPCTimeout)
	defer cancel()
	pool, err := client.GetPool(ctx, &daemonpb.GetPoolRequest{GroupTag: group})
	if err != nil {
		return services.PoolState{}, fmt.Errorf("daemon GetPool: %w", err)
	}
	return services.PoolStateFromPB(pool), nil
}

// ChainStatus implements chainSource через lx-RPC GetChainStatus (SPEC 165 ядра).
func (b *DaemonBackend) ChainStatus(tag string) (ChainInfo, error) {
	client, err := b.grpcClient()
	if err != nil {
		return ChainInfo{}, err
	}
	ctx, cancel := context.WithTimeout(b.ctx, daemonRPCTimeout)
	defer cancel()
	st, err := client.GetChainStatus(ctx, &daemonpb.GetChainStatusRequest{Tag: tag})
	if err != nil {
		return ChainInfo{}, fmt.Errorf("daemon GetChainStatus: %w", err)
	}
	return services.ChainInfoFromPB(st), nil
}

// OutboundConfig implements outboundConfigSource через lx-RPC GetOutboundConfig.
func (b *DaemonBackend) OutboundConfig(tag string) (services.OutboundConfig, error) {
	client, err := b.grpcClient()
	if err != nil {
		return services.OutboundConfig{}, err
	}
	ctx, cancel := context.WithTimeout(b.ctx, daemonRPCTimeout)
	defer cancel()
	resp, err := client.GetOutboundConfig(ctx, &daemonpb.GetOutboundConfigRequest{Tag: tag})
	if err != nil {
		return services.OutboundConfig{}, fmt.Errorf("daemon GetOutboundConfig: %w", err)
	}
	return services.ParseOutboundConfig(resp.GetContent())
}

// EffectiveConfig implements outboundConfigSource через lx-RPC GetEffectiveConfig.
func (b *DaemonBackend) EffectiveConfig() (string, error) {
	client, err := b.grpcClient()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(b.ctx, daemonRPCTimeout)
	defer cancel()
	resp, err := client.GetEffectiveConfig(ctx, &emptypb.Empty{})
	if err != nil {
		return "", fmt.Errorf("daemon GetEffectiveConfig: %w", err)
	}
	return resp.GetContent(), nil
}

// ProbeLayer implements chainSource через тот же URLTestOutbound, что и
// обычный пинг узла: бюджет и эндпоинт общие, иначе цифра слоя была бы
// несопоставима с колонкой Delay в списке.
func (b *DaemonBackend) ProbeLayer(chainTag string, pos int) (int64, string, error) {
	client, err := b.grpcClient()
	if err != nil {
		return 0, "", err
	}
	// Дедлайн вызова с запасом над бюджетом теста: первый режет проба
	// внутри ядра, второй страхует от повисшего RPC.
	ctx, cancel := context.WithTimeout(b.ctx, chainProbeCallTimeout())
	defer cancel()
	resp, err := client.URLTestOutbound(ctx, &daemonpb.URLTestOutboundRequest{
		OutboundTag: chainProbeTag(chainTag, pos),
		Link:        api.GetPingTestURL(),
		Timeout:     uint32(api.GetPingTestTimeoutMs()),
	})
	if err != nil {
		return 0, "", fmt.Errorf("daemon URLTestOutbound: %w", err)
	}
	return int64(resp.GetDelay()), resp.GetError(), nil
}

// SetPositionEnabled implements chainSource через lx-RPC
// SetChainPositionEnabled (SPEC 075 ядра). Звеньев с SPEC 165 нет — ядро
// только пишет флаг.
func (b *DaemonBackend) SetPositionEnabled(chainTag string, pos int, enabled bool) error {
	client, err := b.grpcClient()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(b.ctx, daemonRPCTimeout)
	defer cancel()
	_, err = client.SetChainPositionEnabled(ctx, &daemonpb.SetChainPositionEnabledRequest{
		ChainTag: chainTag,
		Position: int32(pos),
		Enabled:  enabled,
	})
	if err != nil {
		if isUnimplemented(err) {
			return ErrChainToggleUnsupported
		}
		return fmt.Errorf("daemon SetChainPositionEnabled: %w", err)
	}
	return nil
}

// --- gRPC-транспорт proxy-операций (Servers tab, tray, auto-load) --------

// daemonProxyTransport реализует services.ProxyTransport поверх gRPC:
// группы/выбор/URL-тест — те же RPC, что использует Android CommandClient.
type daemonProxyTransport struct {
	b *DaemonBackend
}

const daemonRPCTimeout = 15 * time.Second

func (t *daemonProxyTransport) rpc() (daemonpb.StartedServiceClient, context.Context, context.CancelFunc, error) {
	client, err := t.b.grpcClient()
	if err != nil {
		return nil, nil, nil, err
	}
	ctx, cancel := context.WithTimeout(t.b.ctx, daemonRPCTimeout)
	return client, ctx, cancel, nil
}

// EndpointStatuses implements services.EndpointSource через GetOutbounds.
func (t *daemonProxyTransport) EndpointStatuses() (map[string]services.EndpointStatus, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return nil, err
	}
	defer cancel()
	return services.EndpointStatusesRPC(ctx, client)
}

// EndpointStatus implements services.EndpointSource через GetWireGuardStatus.
func (t *daemonProxyTransport) EndpointStatus(tag string) (services.EndpointStatus, bool, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return services.EndpointStatus{}, false, err
	}
	defer cancel()
	return services.EndpointStatusRPC(ctx, client, tag)
}

// SetEndpointEnabled implements services.EndpointSource через lx-RPC
// SetEndpointEnabled (SPEC 106 ядра). Бюджет как у пробы: включение будит
// устройство.
func (t *daemonProxyTransport) SetEndpointEnabled(tag string, enabled bool) (string, error) {
	client, err := t.b.grpcClient()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(t.b.ctx, chainProbeCallTimeout())
	defer cancel()
	return services.SetEndpointEnabledRPC(ctx, client, tag, enabled)
}

// RuleStats implements services.RuleStatsSource (GetRules, SPEC 167 ядра).
func (t *daemonProxyTransport) RuleStats() (services.RuleStatsSnapshot, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return services.RuleStatsSnapshot{}, err
	}
	defer cancel()
	return services.RuleStatsRPC(ctx, client)
}

// StartedAt — момент запуска ядра службы; нулевое время — ядро его не отдало.
func (t *daemonProxyTransport) StartedAt() (time.Time, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return time.Time{}, err
	}
	defer cancel()
	resp, err := client.GetStartedAt(ctx, &emptypb.Empty{})
	if err != nil || resp.GetStartedAt() <= 0 {
		return time.Time{}, err
	}
	return time.UnixMilli(resp.GetStartedAt()), nil
}

// GetURLViaOutbound implements services.URLViaOutboundSource.
func (t *daemonProxyTransport) GetURLViaOutbound(tag, url string, headers []services.HTTPHeader) (services.URLViaOutboundResult, error) {
	client, err := t.b.grpcClient()
	if err != nil {
		return services.URLViaOutboundResult{}, err
	}
	ctx, cancel := context.WithTimeout(t.b.ctx, services.URLViaOutboundTimeout+5*time.Second)
	defer cancel()
	return services.GetURLViaOutboundRPC(ctx, client, tag, url, headers)
}

// STUNTest implements services.STUNTestSource.
func (t *daemonProxyTransport) STUNTest(ctx context.Context, server, tag string, onProgress func(services.STUNProgress)) (services.STUNProgress, error) {
	client, err := t.b.grpcClient()
	if err != nil {
		return services.STUNProgress{}, err
	}
	cctx, cancel := context.WithTimeout(ctx, services.STUNTestTimeout)
	defer cancel()
	return services.STUNTestRPC(cctx, client, server, tag, onProgress)
}

// NetworkQualityTest implements services.NetworkQualityTestSource.
func (t *daemonProxyTransport) NetworkQualityTest(ctx context.Context, configURL, tag string, onProgress func(services.NetworkQualityProgress)) (services.NetworkQualityProgress, error) {
	client, err := t.b.grpcClient()
	if err != nil {
		return services.NetworkQualityProgress{}, err
	}
	cctx, cancel := context.WithTimeout(ctx, services.NetworkQualityTestTimeout)
	defer cancel()
	return services.NetworkQualityTestRPC(cctx, client, configURL, tag, onProgress)
}

// ConnectionTest implements services.ConnectionTestSource.
func (t *daemonProxyTransport) ConnectionTest(ctx context.Context, tag, url string, headers []services.HTTPHeader, onStage func(services.ConnectionTestStage)) (services.ConnectionTestResult, error) {
	client, err := t.b.grpcClient()
	if err != nil {
		return services.ConnectionTestResult{}, err
	}
	cctx, cancel := context.WithTimeout(ctx, services.ConnectionTestTimeout+5*time.Second)
	defer cancel()
	return services.ConnectionTestRPC(cctx, client, tag, url, headers, onStage)
}

// ChainStatus — хопы цепочки работающего ядра (nettools.ProbeRoute).
func (t *daemonProxyTransport) ChainStatus(tag string) (services.ChainInfo, error) {
	return t.b.ChainStatus(tag)
}

// MatchRoute implements services.RouteMatchSource.
func (t *daemonProxyTransport) MatchRoute(ctx context.Context, q services.RouteMatchQuery) (services.RouteMatch, error) {
	client, err := t.b.grpcClient()
	if err != nil {
		return services.RouteMatch{}, err
	}
	cctx, cancel := context.WithTimeout(ctx, services.ConnectionTestTimeout)
	defer cancel()
	return services.MatchRouteRPC(cctx, client, q)
}

// ConnectionProbe implements services.ConnectionProbeSource.
func (t *daemonProxyTransport) ConnectionProbe(ctx context.Context, probe services.ConnectionProbe, onStage func(services.ConnectionTestStage)) (services.ConnectionTestResult, error) {
	client, err := t.b.grpcClient()
	if err != nil {
		return services.ConnectionTestResult{}, err
	}
	cctx, cancel := context.WithTimeout(ctx, services.ConnectionTestTimeout+5*time.Second)
	defer cancel()
	return services.ConnectionProbeRPC(cctx, client, probe, onStage)
}

// GroupProxies implements services.ProxyTransport через GetGroups.
func (t *daemonProxyTransport) GroupProxies(group string) ([]api.ProxyInfo, string, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return nil, "", err
	}
	defer cancel()
	groups, err := client.GetGroups(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, "", fmt.Errorf("daemon GetGroups: %w", err)
	}
	proxies, selected, ok, err := services.ProxyInfosFromGroups(groups, group, func(tag string) (*daemonpb.Group, error) {
		g, gerr := client.GetGroup(ctx, &daemonpb.GetGroupRequest{Tag: tag})
		if gerr != nil {
			return nil, fmt.Errorf("daemon GetGroup %q: %w", tag, gerr)
		}
		return g, nil
	})
	if err != nil {
		return nil, "", err
	}
	if !ok {
		return nil, "", fmt.Errorf("daemon: group %q not found", group)
	}
	return proxies, selected, nil
}

// GroupDetail implements services.GroupDetailSource: одна группа целиком.
func (t *daemonProxyTransport) GroupDetail(tag string) (*daemonpb.Group, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return nil, err
	}
	defer cancel()
	g, err := services.FetchGroup(ctx, client, tag)
	if err != nil {
		return nil, fmt.Errorf("daemon: %w", err)
	}
	return g, nil
}

// GroupsSnapshot implements services.GroupsSnapshotSource: один GetGroups.
func (t *daemonProxyTransport) GroupsSnapshot() (func(group string) ([]api.ProxyInfo, string, error), error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return nil, err
	}
	defer cancel()
	groups, err := client.GetGroups(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, fmt.Errorf("daemon GetGroups: %w", err)
	}
	return func(group string) ([]api.ProxyInfo, string, error) {
		// Урезанная группа дочитывается своим вызовом: контекст снимка к
		// этому моменту уже закрыт.
		proxies, selected, ok, err := services.ProxyInfosFromGroups(groups, group, t.GroupDetail)
		if err != nil {
			return nil, "", err
		}
		if !ok {
			return nil, "", fmt.Errorf("daemon: group %q not found", group)
		}
		return proxies, selected, nil
	}, nil
}

// SubscribeGroupSelection — подписка на выбранный узел группы у своего
// демона; тот же стрим, что у удалённой машины.
func (t *daemonProxyTransport) SubscribeGroupSelection(group string, onSelected func(string)) (cancel func(), err error) {
	conn, err := t.b.grpcConn()
	if err != nil {
		return nil, err
	}
	return services.SubscribeGroupSelectionOn(conn, group, onSelected), nil
}

// SubscribeGroupsChanged — сигнал «группы или их задержки изменились» от
// своего демона (см. LxdRemoteTransport.SubscribeGroupsChanged).
func (t *daemonProxyTransport) SubscribeGroupsChanged(onChange func()) (cancel func(), err error) {
	conn, err := t.b.grpcConn()
	if err != nil {
		return nil, err
	}
	return services.SubscribeGroupsOn(conn, func(*daemonpb.Groups) { onChange() }), nil
}

// SwitchProxy implements services.ProxyTransport через SelectOutbound.
func (t *daemonProxyTransport) SwitchProxy(group, name string) error {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return err
	}
	defer cancel()
	if _, err := client.SelectOutbound(ctx, &daemonpb.SelectOutboundRequest{GroupTag: group, OutboundTag: name}); err != nil {
		return fmt.Errorf("daemon SelectOutbound: %w", err)
	}
	return nil
}

// Delay implements services.ProxyTransport через lx-RPC URLTestOutbound —
// точечный URL-тест одного узла с granular cancel (SPEC 015 форка).
func (t *daemonProxyTransport) Delay(proxyName string) (int64, error) {
	client, err := t.b.grpcClient()
	if err != nil {
		return 0, err
	}
	// Дедлайн вызова с запасом над бюджетом теста (как у ProbeLayer): при
	// бюджете выше daemonRPCTimeout медленный узел получал бы транспортную
	// «context deadline exceeded» вместо честной цифры.
	callTimeout := daemonRPCTimeout
	if probe := chainProbeCallTimeout(); probe > callTimeout {
		callTimeout = probe
	}
	ctx, cancel := context.WithTimeout(t.b.ctx, callTimeout)
	defer cancel()
	resp, err := client.URLTestOutbound(ctx, &daemonpb.URLTestOutboundRequest{
		OutboundTag: proxyName,
		Link:        api.GetPingTestURL(),
		// Timeout — миллисекунды (uint32), в отличие от Interval у Subscribe*,
		// который в наносекундах (time.Duration).
		// Бюджет настраиваемый и единый во всех трёх транспортах: classic
		// GetDelay шлёт его же в query-параметре timeout.
		Timeout: uint32(api.GetPingTestTimeoutMs()),
	})
	if err != nil {
		return 0, fmt.Errorf("daemon URLTestOutbound: %w", err)
	}
	if resp.GetError() != "" {
		return 0, fmt.Errorf("%s", resp.GetError())
	}
	return int64(resp.GetDelay()), nil
}

// Убедимся на компиляции, что транспорт реализует интерфейс.
var _ services.ProxyTransport = (*daemonProxyTransport)(nil)

// MasqueStatus implements services.MasqueSource через GetMasqueStatus.
func (t *daemonProxyTransport) MasqueStatus(tag string) (services.MasqueStatus, bool, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return services.MasqueStatus{}, false, err
	}
	defer cancel()
	return services.MasqueStatusRPC(ctx, client, tag)
}
