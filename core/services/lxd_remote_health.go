package services

// Health машины и паспорт, который он приносит.

import (
	"context"
	"strings"
	"time"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/lxdclient"
)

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
