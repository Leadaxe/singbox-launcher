package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"fyne.io/fyne/v2"

	"singbox-launcher/api"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/events"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// debugAPIFacade adapts *AppController to debugapi.ControllerFacade.
// Kept in the core package (where the concrete types live) rather than in
// debugapi to avoid an import cycle.
type debugAPIFacade struct {
	ac *AppController
}

func (f *debugAPIFacade) IsRunning() bool {
	return f.ac.RunningState != nil && f.ac.RunningState.IsRunning()
}

// Узлы, активный узел и группа читаются из области своего ядра, а не активной
// вкладки: при открытой вкладке Remote вызовы /state и /proxies отдавали бы
// узлы чужой машины, у которой есть свои /remote/machines/{id}/….
func (f *debugAPIFacade) GetProxiesList() []api.ProxyInfo {
	return f.ac.APIService.ProxiesListIn(services.ScopeLocal)
}

func (f *debugAPIFacade) GetActiveProxyName() string {
	return f.ac.APIService.ActiveProxyNameIn(services.ScopeLocal)
}

func (f *debugAPIFacade) GetSelectedClashGroup() string {
	if f.ac.APIService == nil {
		return ""
	}
	return f.ac.APIService.SelectedClashGroupIn(services.ScopeLocal)
}

func (f *debugAPIFacade) ConfigStale() bool {
	return f.ac.StateService != nil && f.ac.StateService.IsConfigStale()
}

func (f *debugAPIFacade) GetSingboxVersion() string {
	v, err := f.ac.GetInstalledCoreVersion()
	if err != nil {
		return ""
	}
	return v
}

func (f *debugAPIFacade) GetConfigPath() string {
	if f.ac.FileService == nil {
		return ""
	}
	return f.ac.FileService.ConfigPath
}

func (f *debugAPIFacade) GetLayout() paths.Layout {
	if f.ac.FileService == nil {
		return paths.Layout{}
	}
	return f.ac.FileService.Layout
}

func (f *debugAPIFacade) GetPathsInfo() paths.PathsInfo {
	return f.ac.PathsInfo()
}

func (f *debugAPIFacade) GetLauncherVersion() string {
	return constants.AppVersion
}

func (f *debugAPIFacade) GetLastUpdateSucceededAt() time.Time {
	if f.ac.StateService == nil {
		return time.Time{}
	}
	f.ac.StateService.LastUpdateMutex.RLock()
	defer f.ac.StateService.LastUpdateMutex.RUnlock()
	return f.ac.StateService.LastUpdateSucceededAt
}

// Сроки, за которые Debug API ждёт исход действия в классическом режиме.
const (
	debugAPIStartTimeout = 60 * time.Second
	// debugAPIStartSettle — сколько ядро должно проработать, чтобы старт
	// считался состоявшимся: отвергнутый на старте конфиг роняет его сразу.
	debugAPIStartSettle = 2 * time.Second
)

// StartSingBox в классическом режиме ждёт исхода: nil — ядро работает. В
// режиме службы запуск уходит в фон.
func (f *debugAPIFacade) StartSingBox() error {
	if f.ac.BackendMode() != BackendClassic || f.ac.ProcessService == nil {
		_, err := f.ac.startCore()
		return err
	}
	err := f.ac.StartCoreWait(debugAPIStartTimeout)
	if errors.Is(err, errCoreWaitTimeout) {
		return fmt.Errorf("the start has not finished in %d s and goes on (a password prompt or a question may be open)", int(debugAPIStartTimeout/time.Second))
	}
	return err
}

func (f *debugAPIFacade) StartCoreWait(wait time.Duration) error { return f.ac.StartCoreWait(wait) }

func (f *debugAPIFacade) ReconnectCore(wait time.Duration) error { return f.ac.ReconnectCore(wait) }

func (f *debugAPIFacade) StopCore(limit time.Duration) (bool, error) { return f.ac.StopCore(limit) }

func (f *debugAPIFacade) CoreState() string { return f.ac.coreState() }

func (f *debugAPIFacade) Snapshots() ([]debugapi.SnapshotInfo, error) { return f.ac.Snapshots() }

func (f *debugAPIFacade) TakeSnapshot(name string) error { return f.ac.TakeSnapshot(name) }

func (f *debugAPIFacade) RestoreSnapshot(name string) (bool, string, error) {
	return f.ac.RestoreSnapshot(name)
}

func (f *debugAPIFacade) DeleteSnapshot(name string) error { return f.ac.DeleteSnapshot(name) }

func (f *debugAPIFacade) PingAllProxies() error {
	// The pingAllProxies implementation is a closure inside proxy_list_panel.go
	// — we expose it via the same UIService hook the power-resume path uses.
	if f.ac.UIService == nil || f.ac.UIService.AutoPingAfterConnectFunc == nil {
		return nil
	}
	f.ac.UIService.AutoPingAfterConnectFunc()
	return nil
}

func (f *debugAPIFacade) RebuildConfigIfDirty() error {
	return f.ac.RebuildConfigIfDirty()
}

// LoadState reads state.json from the canonical wizard path. Returns
// state.ErrNotFound if the file isn't present yet (fresh install).
func (f *debugAPIFacade) LoadState() (*state.State, error) {
	if f.ac.FileService == nil {
		return nil, errors.New("FileService not initialized")
	}
	return state.Load(platform.GetWizardStatePath(f.ac.FileService.Layout.Data))
}

// UpdateState правит state.json через state.Update и поднимает dirty-маркеры:
// следующие RebuildConfigIfDirty и Restart увидят правку.
func (f *debugAPIFacade) UpdateState(create bool, mutate func(*state.State) error) error {
	if f.ac.FileService == nil {
		return errors.New("FileService not initialized")
	}
	path := platform.GetWizardStatePath(f.ac.FileService.Layout.Data)
	update := state.Update
	if create {
		update = state.UpdateOrCreate
	}
	written := false
	err := update(path, func(s *state.State) error {
		err := mutate(s)
		written = err == nil
		return err
	})
	if err != nil || !written {
		return err
	}
	if f.ac.StateService != nil {
		// SPEC 050 invariant 3: any external mutation flips both dirty
		// markers (better-safe — we don't classify rules-vs-template
		// changes at the API boundary). Each Mark publishes a
		// StateChanged event via the bus internally.
		f.ac.StateService.MarkCacheStale()
		f.ac.StateService.MarkConfigStale()
	}
	return nil
}

// LoadTemplate proxies to the canonical loader so /state/outbounds/resolved
// can resolve referenced bodies.
func (f *debugAPIFacade) LoadTemplate() (*template.TemplateData, error) {
	if f.ac.FileService == nil {
		return nil, errors.New("FileService not initialized")
	}
	return template.LoadTemplateData(f.ac.FileService.Layout)
}

func (f *debugAPIFacade) TunOffRefusal() string { return f.ac.TunOffRefusal(false) }

func (f *debugAPIFacade) RemoveTunLeftovers(experimental json.RawMessage) error {
	return f.ac.RemoveTunLeftovers(experimental)
}

// ApplyLogLevelAndReload — proxy to core.ApplyLogLevelAndReloadCore (the
// helper extracted from ui/traffic_verbose.go in this SPEC). Resets active
// connections.
func (f *debugAPIFacade) ApplyLogLevelAndReload(level string) error {
	return ApplyLogLevelAndReloadCore(f.ac, level)
}

// ReadCurrentLogLevel — proxy to core.ReadCurrentLogLevelFromState.
func (f *debugAPIFacade) ReadCurrentLogLevel() (string, bool, error) {
	return ReadCurrentLogLevelFromState(f.ac)
}

// SendNotification — тестовое уведомление debug API: тот же путь, что у
// уведомлений лаунчера (taildropNotify).
func (f *debugAPIFacade) SendNotification(title, body string) string {
	if platform.SendNotification(title, body) {
		return "system"
	}
	if app := fyne.CurrentApp(); app != nil {
		app.SendNotification(&fyne.Notification{Title: title, Content: body})
	}
	return "fyne"
}

// NotifyStateChanged — SPEC 160 §E: a state write through the debug API
// succeeded; tell subscribers (an open Configurator window of that target)
// so they can offer to reload instead of silently overwriting on next Save.
func (f *debugAPIFacade) NotifyStateChanged(target, machineID string) {
	if f.ac.EventBus == nil {
		return
	}
	f.ac.EventBus.Publish(events.Event{
		Kind: events.StateChanged,
		Payload: events.StateChangedPayload{
			Changed:   []string{"external"},
			Source:    events.StateSourceDebugAPI,
			Target:    target,
			MachineID: machineID,
		},
	})
}

// NotifyProfileCopied — то же событие, что у кнопки копирования настроек.
func (f *debugAPIFacade) NotifyProfileCopied(machineID string) {
	f.ac.publishStateWritten(events.StateSourceProfileCopy, []string{"external"}, constants.ConfigTargetRemote, machineID)
}

func (f *debugAPIFacade) EngineMode() string { return string(f.ac.BackendMode()) }

func (f *debugAPIFacade) LocalTransport() services.ProxyTransport {
	return f.ac.LocalProxyTransport()
}

// SwitchProxy — тот же путь, что у вкладки Servers: выбор запоминается, трей
// и список узлов обновляются.
func (f *debugAPIFacade) SwitchProxy(group, name string) error {
	if f.ac.APIService == nil {
		return errors.New("APIService not initialized")
	}
	return f.ac.APIService.SwitchProxyVia(f.ac.LocalProxyTransport(), services.ScopeLocal, group, name)
}

// CoreLogLines — источник тот же, что у вкладки Core окна журналов: буфер
// службы, иначе файл журнала ядра.
func (f *debugAPIFacade) CoreLogLines(max int) ([]string, error) {
	if lines, ok := f.ac.DaemonCoreLogLines(max); ok {
		return lines, nil
	}
	if f.ac.FileService == nil {
		return nil, errors.New("FileService not initialized")
	}
	return services.ReadLastLines(f.ac.CoreLogPath(), max)
}

// UpdateSubscriptions runs synchronously, so the HTTP caller learns the outcome
// of every subscription and of the build in-band.
func (f *debugAPIFacade) UpdateSubscriptions() (debugapi.SubscriptionsUpdate, error) {
	if f.ac.ConfigService == nil {
		return debugapi.SubscriptionsUpdate{}, errors.New("config service not initialized")
	}
	refresh, _, err := f.ac.ConfigService.updateSubscriptions(true)
	out := debugapi.SubscriptionsUpdate{Refreshed: refresh.OK}
	for _, failure := range refresh.Failures {
		out.Failed = append(out.Failed, debugapi.SubscriptionFailure(failure))
	}
	return out, err
}

// Сервер Debug API — один на процесс и живёт до выхода: включение и
// выключение API открывает и закрывает у него порт, а AI-чат (SPEC 223) зовёт
// его обработчики и при выключенном API.
var (
	debugAPIMu     sync.Mutex
	debugAPIServer *debugapi.Server
)

// DebugAPIServer — сервер Debug API; создаётся при первом обращении, без
// порта. Порт открывает только StartDebugAPI.
func (ac *AppController) DebugAPIServer() (*debugapi.Server, error) {
	debugAPIMu.Lock()
	defer debugAPIMu.Unlock()
	if debugAPIServer != nil {
		return debugAPIServer, nil
	}
	s, err := debugapi.NewServer(&debugAPIFacade{ac: ac})
	if err != nil {
		return nil, err
	}
	ac.enableDebugAPIGroups(s)
	debugAPIServer = s
	return s, nil
}

// enableDebugAPIGroups подключает к серверу опциональные группы команд.
func (ac *AppController) enableDebugAPIGroups(s *debugapi.Server) {
	// SPEC 100: remote-machines group. Реестр эфемерный (файловый, как у
	// UI-панелей); пул транспортов — общий на процесс, соединения без
	// обращений он закрывает сам.
	if ac.FileService != nil {
		registry := services.NewRemoteRegistry(ac.FileService.Layout.Data)
		s.EnableRemote(&debugapi.RemoteAPI{
			Registry: registry,
			Pool:     services.NewTransportPool(registry),
			DataDir:  ac.FileService.Layout.Data,
			CoreOutdated: func(running string) bool {
				return CompareCoreVersion(running, constants.RequiredCoreVersion) == CoreVersionOlder
			},
			// SPEC 164: ручной прогон авто-деплоя.
			AutoDeployRun: func(d services.RemoteDaemon, force bool) services.MachineAutoDeployOutcome {
				return ac.AutoDeployMachine(d, "api", force)
			},
			// Issue #152: сборка конфига машины шагом Save её Мастера. Хук
			// читается на каждый вызов — UI ставит его позже старта API.
			RebuildConfig: func(id string) (string, error) {
				if ac.MachineConfigRebuildFunc == nil {
					return "", debugapi.ErrBuilderUnavailable
				}
				return ac.RebuildMachineConfig(id)
			},
			// UI-override (SPEC 100 §3.8): хуки читаются на КАЖДЫЙ вызов, а не
			// снимаются здесь — Debug API может стартовать раньше, чем UI
			// зарегистрирует обработчики (RegisterOverrideAPIHooks в NewApp).
			UIConnect: func(id string) error {
				if ac.UIService == nil || ac.UIService.LxdOverrideConnectFunc == nil {
					return debugapi.ErrUIUnavailable
				}
				return ac.UIService.LxdOverrideConnectFunc(id)
			},
			UIDisconnect: func() error {
				if ac.UIService == nil || ac.UIService.LxdOverrideDisconnectFunc == nil {
					return debugapi.ErrUIUnavailable
				}
				ac.UIService.LxdOverrideDisconnectFunc()
				return nil
			},
			UIState: func() (string, string, bool, error) {
				if ac.UIService == nil || ac.UIService.LxdOverrideStateFunc == nil {
					return "", "", false, debugapi.ErrUIUnavailable
				}
				id, name, active := ac.UIService.LxdOverrideStateFunc()
				return id, name, active, nil
			},
		})
	}
	// SPEC 100: local-daemon group — только на платформах с демонным движком
	// (darwin); стаб других платформ возвращает nil.
	if df := ac.debugAPIDaemonFacade(); df != nil {
		s.EnableDaemon(df)
	}
	s.EnableStateCopies(func() debugapi.StateCopies { return ac.StateCopies })
	s.EnableStateEdits(func() debugapi.StateEdits { return ac.StateEdits })
	s.EnableLauncherActions(ac.debugAPILauncherActions())
	s.EnableMixinPreview(ac.configBeforeMixins)
	s.EnableEditCheck(ac.CheckStateEdit)
	s.EnableRuleSets(ac.FindInRuleSets)
	s.EnableCoreChoice(debugapi.CoreChoiceAPI{State: ac.coreChoiceForAPI, Install: func(version string) (bool, error) {
		err := ac.InstallCore(CoreLine(version))
		return errors.Is(err, ErrCoreInstallRunning), err
	}})
	s.EnableWarp(debugapi.WarpAPI{
		Probe: ac.ProbeWARPCandidate, Trace: ac.TraceWARP, NoHandshake: ac.NoWARPHandshake, HandshakeUDP: ac.WARPHandshakeOverUDP,
	})
	// Инспектор окон Fyne: стек overlay-ев и фокус, аварийная очистка
	// overlay-ев — разбор «UI завис при живом процессе» без перезапуска.
	s.EnableUI(fyneUIInspector{})
}

// StartDebugAPI opens the debug-API port on 127.0.0.1:port with the given
// bearer token. Safe to call more than once — subsequent calls restart.
func (ac *AppController) StartDebugAPI(port int, token string) error {
	s, err := ac.DebugAPIServer()
	if err != nil {
		return err
	}
	s.Stop()
	if err := s.Listen(port, token); err != nil {
		return err
	}
	s.Start()
	return nil
}

// StopDebugAPI closes the debug-API port. No-op when it is not open.
func (ac *AppController) StopDebugAPI() {
	if s := currentDebugAPIServer(); s != nil {
		s.Stop()
	}
}

// DebugAPIAddr returns the bound "127.0.0.1:port" string if running,
// otherwise empty. Useful for the UI to show a copyable example URL.
func (ac *AppController) DebugAPIAddr() string {
	if s := currentDebugAPIServer(); s != nil {
		return s.Addr()
	}
	return ""
}

// currentDebugAPIServer — уже созданный сервер или nil: вопрос «открыт ли
// порт» его не заводит.
func currentDebugAPIServer() *debugapi.Server {
	debugAPIMu.Lock()
	defer debugAPIMu.Unlock()
	return debugAPIServer
}

// coreChoiceForAPI — выбор ядра словами Debug API.
func (ac *AppController) coreChoiceForAPI() debugapi.CoreChoice {
	line, install := ac.CoreChoice(), ac.CoreInstallState()
	out := debugapi.CoreChoice{
		Version: string(line), Default: string(CoreLineBase), Preview: string(CoreLinePreview),
		Available: map[string]string{string(CoreLineBase): CoreVersionOf(CoreLineBase), string(CoreLinePreview): CoreVersionOf(CoreLinePreview)},
		Install:   debugapi.CoreInstall{Running: install.Running, Version: install.Version, Progress: install.Progress},
	}
	if version, err := ac.GetInstalledCoreVersion(); err == nil && version != "" {
		out.Installed = &version
		out.UpdateAvailable = CompareCoreVersion(version, CoreVersionOf(line)) == CoreVersionOlder
	}
	if install.Err != nil {
		text := install.Err.Error()
		out.Install.Error = &text
	}
	return out
}
