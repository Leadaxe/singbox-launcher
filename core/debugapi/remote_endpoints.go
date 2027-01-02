// Package debugapi — SPEC 100 remote-machines endpoint group.
//
// Обёртка Debug API над реестром удалённых машин (services.RemoteRegistry) и
// их gRPC-транспортами. Каждый вызов адресует машину явно по {id} — API не
// наследует UI-концепцию «активной машины» (remote-override): stateless-адрес
// в пути надёжнее модального состояния, которое агент забыл переключить.
package debugapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/lxdclient"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// RemoteAPI — зависимости remote-группы. Конкретные типы, а не интерфейс:
// services не импортирует debugapi (цикла нет), а реестр — файловый и
// прекрасно живёт в тестах на temp-каталоге.
type RemoteAPI struct {
	Registry *services.RemoteRegistry
	Pool     *services.TransportPool
	// DataDir — корень данных лаунчера; от него считаются пути профилей машин
	// (bin/wizard_states/remote/<id>/…).
	DataDir paths.DataDir

	// UI-override (SPEC 100 §3.8) — то, что в UI делают кнопки
	// Connect/Disconnect вкладки Remote: перевести вкладку Servers лаунчера
	// на машину. Опциональные: nil (или ErrUIUnavailable из замыкания) =
	// headless-запуск или UI ещё не создан → 503.
	//
	// Отдельно от stateless-адресации: обычные /remote/machines/{id}/*
	// вызовы НЕ трогают выбор в UI — это единственные ручки, которые его
	// меняют.
	UIConnect    func(id string) error
	UIDisconnect func() error
	UIState      func() (id, name string, active bool, err error)

	// CoreOutdated — ядро running старее требуемого лаунчером
	// (constants.RequiredCoreVersion) по правилам core.CompareCoreVersion;
	// неразборчивая версия — false. Замыкание, потому что debugapi не
	// импортирует core (цикл). nil — core_outdated всегда false.
	CoreOutdated func(running string) bool

	// AutoDeployRun — SPEC 164 §4.4: рассмотреть машину авто-деплоем сейчас
	// (обновить подписки профиля, пересобрать, при изменении только узлов —
	// задеплоить). force — фетчить все подписки, не только устаревшие.
	// nil — endpoint отвечает 503.
	AutoDeployRun func(d services.RemoteDaemon, force bool) services.MachineAutoDeployOutcome
	// RebuildConfig — сборка config.json машины из её профиля тем же шагом,
	// что Save Мастера (AppController.MachineConfigRebuildFunc). Путь файла
	// непуст и при ошибке, если файл записан, но ядро бандла его отвергло.
	// ErrBuilderUnavailable (или nil-поле) — 503.
	RebuildConfig func(id string) (string, error)
}

// ErrBuilderUnavailable — сборщика конфига машины нет: он живёт в презентере
// Мастера и ставится UI при старте. Мапится в 503.
var ErrBuilderUnavailable = errors.New("config builder is unavailable: launcher is headless or the UI is not initialized yet")

// ErrUIUnavailable — UI-override недоступен: лаунчер работает headless или
// окно ещё не создано. Мапится в 503 (временное состояние, не ошибка запроса).
var ErrUIUnavailable = errors.New("UI override is unavailable: launcher is headless or the UI is not initialized yet")

// remoteEndpoints — таблица группы. Регистрируется из Server.endpoints()
// только при включённой группе, поэтому в /help она видна ровно тогда, когда
// реально доступна.
func (s *Server) remoteEndpoints() []apiEndpoint {
	return []apiEndpoint{
		// Реестр машин.
		{"GET", "/remote/machines", ClassRead, true, "List machines", s.handleRemoteMachines},
		{"POST", "/remote/machines", ClassDangerous, true, "Pair a new machine (invite)", s.handleRemoteMachines},
		{"POST", "/remote/machines/reorder", ClassDangerous, true, "Set the order of the machines", s.handleRemoteReorder},
		{"POST", "/remote/machines/import", ClassDangerous, true, "Take machines with their keys and settings from the data folder of another copy of the launcher", s.handleRemoteImport},
		{"GET", "/remote/machines/{id}", ClassRead, true, "Get a machine", s.handleRemoteMachineByID},
		{"PATCH", "/remote/machines/{id}", ClassDangerous, true, "Update a machine: name, address, secret, platform, ssh, auto-deploy", s.handleRemoteMachineByID},
		{"DELETE", "/remote/machines/{id}", ClassDangerous, true, "Remove a machine from the launcher", s.handleRemoteMachineByID},
		{"POST", "/remote/machines/{id}/repair", ClassDangerous, true, "Re-pair with a fresh invite (new client key)", s.handleRemoteRepair},
		{"POST", "/remote/machines/{id}/profile/copy-from", ClassDangerous, true, "Copy wizard profile from another machine", s.handleRemoteProfileCopyFrom},

		// Здоровье, ядро, конфиг, деплой.
		{"GET", "/remote/machines/{id}/health", ClassRead, true, "Reachability + core status + config SHAs", s.handleRemoteHealth},
		{"POST", "/remote/machines/{id}/core/start", ClassDangerous, true, "Start the machine's core", s.handleRemoteCoreStart},
		{"POST", "/remote/machines/{id}/core/stop", ClassDangerous, true, "Stop the machine's core (drops its VPN)", s.handleRemoteCoreStop},
		{"POST", "/remote/machines/{id}/core/rollback", ClassDangerous, true, "Roll back to last-good config", s.handleRemoteCoreRollback},
		{"GET", "/remote/machines/{id}/config/active", ClassRead, true, "Running config fetched from the machine", s.handleRemoteConfigActive},
		{"GET", "/remote/machines/{id}/config/built", ClassRead, true, "Locally built config of the machine", s.handleRemoteConfigBuilt},
		{"POST", "/remote/machines/{id}/config/rebuild", ClassDangerous, true, "Build the machine's config from its profile like wizard Save (?deploy=1 deploys it)", s.handleRemoteConfigRebuild},
		{"POST", "/remote/machines/{id}/deploy", ClassDangerous, true, "Deploy resources + config to the machine", s.handleRemoteDeploy},
		{"POST", "/remote/machines/{id}/auto-deploy/run", ClassDangerous, true, "Refresh the machine's subscriptions, rebuild and deploy if only nodes changed (?force_refresh=1)", s.handleRemoteAutoDeployRun},

		// Профиль машины (wizard state) — зеркала /state/*.
		{"GET", "/remote/machines/{id}/state/full", ClassRead, true, "Machine's full wizard state JSON", s.handleRemoteStateFull},
		{"GET", "/remote/machines/{id}/state/rules", ClassRead, true, "Machine: routing rules", s.handleRemoteStateRules},
		{"PATCH", "/remote/machines/{id}/state/rules", ClassDangerous, true, "Machine: replace the whole rule list, or append to it", s.handleRemoteStateRules},
		{"POST", "/remote/machines/{id}/state/rules", ClassDangerous, true, "Machine: add one rule", s.handleRemoteStateRules},
		{"DELETE", "/remote/machines/{id}/state/rules", ClassDangerous, true, "Machine: delete one rule (?num=|name=|ref=)", s.handleRemoteStateRules},
		{"GET", "/remote/machines/{id}/state/dns", ClassRead, true, "Machine: the dns section: servers, rules, final", s.handleRemoteStateDNS},
		{"PATCH", "/remote/machines/{id}/state/dns", ClassDangerous, true, "Machine: replace the whole dns section (both servers and rules required)", s.handleRemoteStateDNS},
		{"POST", "/remote/machines/{id}/state/dns/servers", ClassDangerous, true, "Machine: add a user DNS server", s.handleRemoteStateDNSServers},
		{"DELETE", "/remote/machines/{id}/state/dns/servers", ClassDangerous, true, "Machine: delete a user DNS server (?tag=&target=)", s.handleRemoteStateDNSServers},
		{"GET", "/remote/machines/{id}/state/dns/rules", ClassRead, true, "Machine: DNS rules: the user's as text, all with their keys", s.handleRemoteStateDNSRules},
		{"PATCH", "/remote/machines/{id}/state/dns/rules", ClassDangerous, true, "Machine: replace all USER dns rules (text)", s.handleRemoteStateDNSRules},
		{"POST", "/remote/machines/{id}/state/dns/rules", ClassDangerous, true, "Machine: add one user DNS rule", s.handleRemoteStateDNSRules},
		{"DELETE", "/remote/machines/{id}/state/dns/rules", ClassDangerous, true, "Machine: delete one user DNS rule (?key=|index=)", s.handleRemoteStateDNSRules},
		{"GET", "/remote/machines/{id}/state/servers", ClassRead, true, "Machine: list servers: root ones and folder members", s.handleRemoteStateServers},
		{"POST", "/remote/machines/{id}/state/servers", ClassDangerous, true, "Machine: add servers from links, .conf, .ovpn, vpn://, JSON (detour optional)", s.handleRemoteStateServers},
		{"PATCH", "/remote/machines/{id}/state/servers", ClassDangerous, true, "Machine: rename one server, set or clear detour or handshake_detour of one server (?tag=&folder=, {\"detour\":{…}|null})", s.handleRemoteStateServers},
		{"DELETE", "/remote/machines/{id}/state/servers", ClassDangerous, true, "Machine: delete one server (?tag=&folder=)", s.handleRemoteStateServers},
		{"GET", "/remote/machines/{id}/state/folders", ClassRead, true, "Machine: list folders", s.handleRemoteStateFolders},
		{"POST", "/remote/machines/{id}/state/folders", ClassDangerous, true, "Machine: create an empty folder", s.handleRemoteStateFolders},
		{"DELETE", "/remote/machines/{id}/state/folders", ClassDangerous, true, "Machine: delete one folder (?folder=&with_nodes=1|keep_servers=1)", s.handleRemoteStateFolders},
		{"GET", "/remote/machines/{id}/state/outbounds/resolved", ClassRead, true, "Machine's resolved outbounds", s.handleRemoteStateOutboundsResolved},
		{"GET", "/remote/machines/{id}/backup/export", ClassRead, true, "Export the machine's settings as an LX Backup file", s.handleRemoteBackupExport},
		{"POST", "/remote/machines/{id}/backup/import", ClassDangerous, true, "Import an LX Backup file into the machine's profile", s.handleRemoteBackupImport},

		// Наблюдаемость (gRPC StartedService + admin REST хоста).
		{"GET", "/remote/machines/{id}/groups", ClassRead, true, "Selector group tags of the machine's core", s.handleRemoteGroups},
		{"GET", "/remote/machines/{id}/proxies", ClassRead, true, "Proxies of a group (?group=)", s.handleRemoteProxies},
		{"POST", "/remote/machines/{id}/proxies/switch", ClassDangerous, true, "Select outbound in a group", s.handleRemoteProxySwitch},
		{"POST", "/remote/machines/{id}/proxies/delay", ClassRead, true, "URL-test one outbound on the machine", s.handleRemoteProxyDelay},
		{"GET", "/remote/machines/{id}/pool", ClassRead, true, "Balancer pool of a urltest group (?group=)", s.handleRemotePool},
		{"GET", "/remote/machines/{id}/rules", ClassRead, true, "Routing rules table of the machine's core", s.handleRemoteRulesList},
		{"GET", "/remote/machines/{id}/outbounds", ClassRead, true, "Outbound tags of the machine's core", s.handleRemoteOutbounds},
		{"GET", "/remote/machines/{id}/status", ClassRead, true, "Core status snapshot + uptime", s.handleRemoteStatus},
		{"GET", "/remote/machines/{id}/connections", ClassRead, true, "Live connections snapshot", s.handleRemoteConnections},
		{"DELETE", "/remote/machines/{id}/connections", ClassDangerous, true, "Close all connections of the machine", s.handleRemoteConnections},
		{"DELETE", "/remote/machines/{id}/connections/{conn_id}", ClassDangerous, true, "Close one connection", s.handleRemoteConnectionByID},
		{"GET", "/remote/machines/{id}/dns/queries", ClassRead, true, "DNS queries window (?duration=&max=)", s.handleRemoteDNSQueries},
		{"GET", "/remote/machines/{id}/logs", ClassRead, true, "Core log window (?duration=&max=)", s.handleRemoteLogs},
		{"GET", "/remote/machines/{id}/host", ClassRead, true, "Host telemetry (CPU, memory, disks)", s.handleRemoteHost},
		{"GET", "/remote/machines/{id}/host/interfaces", ClassRead, true, "Host network interfaces + counters", s.handleRemoteHostInterfaces},
		{"GET", "/remote/machines/{id}/clients", ClassRead, true, "LAN clients directory of the machine", s.handleRemoteClients},
		{"PUT", "/remote/machines/{id}/clients/{key}/label", ClassDangerous, true, "Set a client label", s.handleRemoteClientLabel},
		{"DELETE", "/remote/machines/{id}/clients/{key}/label", ClassDangerous, true, "Delete a client label", s.handleRemoteClientLabel},

		// Ресурс-стор машины.
		{"GET", "/remote/machines/{id}/resources", ClassRead, true, "Resource overview: local vs machine", s.handleRemoteResources},
		{"POST", "/remote/machines/{id}/resources/sync", ClassDangerous, true, "Sync built-config resources to the machine", s.handleRemoteResourcesSync},
		{"GET", "/remote/machines/{id}/resources/{name}", ClassRead, true, "Fetch one resource", s.handleRemoteResourceByName},
		{"PUT", "/remote/machines/{id}/resources/{name}", ClassDangerous, true, "Upload one resource (the local file of the machine)", s.handleRemoteResourceByName},
		{"DELETE", "/remote/machines/{id}/resources/{name}", ClassDangerous, true, "Delete one resource on the machine", s.handleRemoteResourceByName},
		{"POST", "/remote/machines/{id}/resources/{name}/download", ClassChange, true, "Download resource into the machine's local dir", s.handleRemoteResourceDownload},

		// Произвольные вызовы (passthrough) — туннель к сопряжённому демону.
		{"POST", "/remote/machines/{id}/raw/rest", ClassDangerous, true, "Raw admin-REST call to the machine's daemon", s.handleRemoteRawREST},
		{"POST", "/remote/machines/{id}/raw/grpc", ClassDangerous, true, "Raw daemon.* gRPC call to the machine", s.handleRemoteRawGRPC},

		// UI-override: перевод вкладки Servers лаунчера на машину (SPEC 100
		// §3.8) — то же, что кнопки Connect/Disconnect вкладки Remote.
		{"GET", "/remote/ui", ClassRead, true, "Which machine the launcher UI is connected to", s.handleRemoteUIState},
		{"POST", "/remote/machines/{id}/ui/connect", ClassChange, true, "Point the launcher UI (Servers tab) at this machine", s.handleRemoteUIConnect},
		{"POST", "/remote/ui/disconnect", ClassChange, true, "Return the launcher UI to the local core", s.handleRemoteUIDisconnect},
	}
}

// remoteMachineID достаёт {id} и проверяет, что машина есть в реестре.
// Отвечает 404/500 сам; второй результат false = ответ уже написан.
func (s *Server) remoteMachineID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := strings.TrimSpace(pathParam(r, "id"))
	if id == "" {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "machine id is empty"})
		return "", false
	}
	_, ok, err := s.remote.Registry.Get(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return "", false
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": fmt.Sprintf("unknown machine %q", id)})
		return "", false
	}
	return id, true
}

// remoteCallStatus классифицирует ошибку похода к машине.
//
//	422 — демон отклонил конфиг валидацией (ApplyError.Rejected)
//	409 — ресурс занят живой ссылкой (ResourceError.InUse)
//	404 — built-конфига ещё нет (ErrBuiltConfigMissing)
//	504 — таймаут вызова
//	502 — машина недоступна (сеть/пин/отказ канала)
//	500 — всё остальное
func remoteCallStatus(err error) int {
	var applyErr *lxdclient.ApplyError
	if errors.As(err, &applyErr) && applyErr.Rejected() {
		return http.StatusUnprocessableEntity
	}
	var resErr *lxdclient.ResourceError
	if errors.As(err, &resErr) && resErr.InUse() {
		return http.StatusConflict
	}
	if errors.Is(err, services.ErrBuiltConfigMissing) {
		return http.StatusNotFound
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return http.StatusGatewayTimeout
	}
	if st, ok := status.FromError(err); ok {
		switch st.Code() {
		case codes.Unavailable:
			return http.StatusBadGateway
		case codes.DeadlineExceeded:
			return http.StatusGatewayTimeout
		}
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		if netErr.Timeout() {
			return http.StatusGatewayTimeout
		}
		return http.StatusBadGateway
	}
	var urlErr *url.Error
	var opErr *net.OpError
	if errors.As(err, &urlErr) || errors.As(err, &opErr) {
		return http.StatusBadGateway
	}
	return http.StatusInternalServerError
}

// writeRemoteError — единый ответ об ошибке похода к машине.
func writeRemoteError(w http.ResponseWriter, err error) {
	writeJSON(w, remoteCallStatus(err), map[string]any{"error": err.Error()})
}

// remoteTransport берёт транспорт машины из пула. false = ответ уже написан.
func (s *Server) remoteTransport(w http.ResponseWriter, id string) (*services.LxdRemoteTransport, bool) {
	t, err := s.remote.Pool.Get(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return nil, false
	}
	return t, true
}

// machineView — проекция записи реестра для JSON-ответов.
//
// Секреты не маскируются: API loopback-only, локальная машина — trust-boundary
// (та же позиция, что у /state/full и /debug/snapshot).
type machineView struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Addr              string `json:"addr"`
	ServerFingerprint string `json:"server_fingerprint,omitempty"`
	Secret            string `json:"secret,omitempty"`
	GOOS              string `json:"goos,omitempty"`
	GOARCH            string `json:"goarch,omitempty"`
	StateDir          string `json:"state_dir,omitempty"`
	AddedAt           string `json:"added_at,omitempty"`
	// SPEC 161 (окно Service): ssh-цель команд обслуживания (пусто —
	// root@<хост addr>), init-система Linux ("" — дефолт по архитектуре),
	// версия ядра, для которой Deploy не предупреждает, и кэш паспорта.
	SSH         string                   `json:"ssh,omitempty"`
	InitSystem  string                   `json:"init_system,omitempty"`
	CoreWarnAck string                   `json:"core_warn_ack,omitempty"`
	Passport    *services.RemotePassport `json:"passport,omitempty"`
	// SPEC 164: флаг авто-деплоя обновлений подписок и журнал последнего
	// рассмотрения машины обходом.
	AutoDeploySubscriptions bool                       `json:"auto_deploy_subscriptions"`
	LastAutoDeploy          *services.AutoDeployRecord `json:"last_auto_deploy,omitempty"`
}

func machineViewOf(d services.RemoteDaemon) machineView {
	return machineView{
		ID: d.ID, Name: d.Name, Addr: d.Addr,
		ServerFingerprint: d.ServerFingerprint, Secret: d.Secret,
		GOOS: d.GOOS, GOARCH: d.GOARCH,
		StateDir: d.StateDir, AddedAt: d.AddedAt,
		SSH: d.SSH, InitSystem: d.InitSystem, CoreWarnAck: d.CoreWarnAck,
		Passport:                d.Passport,
		AutoDeploySubscriptions: d.AutoDeploySubscriptions,
		LastAutoDeploy:          d.LastAutoDeploy,
	}
}

// handleRemoteMachines — GET (список) / POST (сопряжение по приглашению).
func (s *Server) handleRemoteMachines(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := s.remote.Registry.List()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		out := make([]machineView, 0, len(list))
		for _, d := range list {
			out = append(out, machineViewOf(d))
		}
		writeJSON(w, http.StatusOK, map[string]any{"machines": out})

	case http.MethodPost:
		var req struct {
			Invite string `json:"invite"`
			Name   string `json:"name"`
			Addr   string `json:"addr"`
			Secret string `json:"secret"`
		}
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
			return
		}
		if strings.TrimSpace(req.Invite) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invite is required (addr#fingerprint#code)"})
			return
		}
		// Форматная ошибка приглашения — вина запроса (400), не машины (5xx).
		// Валидируем до enroll: битый invite не должен считаться «недоступной
		// сетью» и не сжигает одноразовый код.
		if _, perr := lxdclient.ParseInvite(req.Invite); perr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": perr.Error()})
			return
		}
		entry, err := s.remote.Registry.PairWithAddr(req.Invite, req.Name, req.Addr, req.Secret)
		if err != nil {
			// Код приглашения одноразовый: неудача сети означает, что он мог
			// сгореть — предупреждаем, чтобы агент не долбил повторами.
			writeJSON(w, remoteCallStatus(err), map[string]any{
				"error":   err.Error(),
				"warning": "invite codes are single-use; if enroll reached the daemon, request a fresh invite before retrying",
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "machine": machineViewOf(entry)})

	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET or POST required"})
	}
}

// handleRemoteMachineByID — GET / PATCH {name,addr,goos,goarch,ssh,init_system} / DELETE.
func (s *Server) handleRemoteMachineByID(w http.ResponseWriter, r *http.Request) {
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		d, _, err := s.remote.Registry.Get(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, machineViewOf(d))

	case http.MethodPatch:
		var req struct {
			Name   *string `json:"name"`
			Addr   *string `json:"addr"`
			GOOS   *string `json:"goos"`
			GOARCH *string `json:"goarch"`
			// SSH: "" — сброс к root@<хост addr>. InitSystem: "" | systemd | procd.
			SSH        *string `json:"ssh"`
			InitSystem *string `json:"init_system"`
			// SPEC 164: авто-деплой обновлений подписок.
			AutoDeploySubscriptions *bool `json:"auto_deploy_subscriptions"`
			// Secret — секрет службы машины; "" — без секрета.
			Secret *string `json:"secret"`
		}
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
			return
		}
		if req.Name == nil && req.Addr == nil && req.GOOS == nil && req.GOARCH == nil && req.SSH == nil && req.InitSystem == nil && req.AutoDeploySubscriptions == nil && req.Secret == nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nothing to update: pass name, addr, goos, goarch, ssh, init_system, secret and/or auto_deploy_subscriptions"})
			return
		}
		cur, _, err := s.remote.Registry.Get(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		if req.Name != nil || req.Addr != nil {
			name, addr := cur.Name, cur.Addr
			if req.Name != nil {
				name = *req.Name
			}
			if req.Addr != nil {
				addr = *req.Addr
			}
			if err := s.remote.Registry.Update(id, name, addr); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			if req.Addr != nil {
				// Канал сменился — старый транспорт говорит с прежним адресом.
				s.remote.Pool.Invalidate(id)
			}
		}
		if req.Secret != nil {
			if err := s.remote.Registry.SetSecret(id, *req.Secret); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
				return
			}
			// Старый транспорт ходит с прежним секретом.
			s.remote.Pool.Invalidate(id)
		}
		if req.GOOS != nil || req.GOARCH != nil {
			if !guardStateSchema(w, s.machineStateAccess(id)) {
				return
			}
			goos, goarch := cur.GOOS, cur.GOARCH
			if req.GOOS != nil {
				goos = *req.GOOS
			}
			if req.GOARCH != nil {
				goarch = *req.GOARCH
			}
			if err := s.remote.Registry.SetPlatform(id, goos, goarch); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
				return
			}
			if err := s.setProfilePlatform(id, req.GOOS, req.GOARCH); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "the platform is saved in the list of machines, but not in the settings of the machine: " + err.Error()})
				return
			}
		}
		// ssh/init_system валидируют сеттеры реестра: ошибка разбора — вина
		// запроса (400). Запись уже найдена выше, «unknown id» тут не бывает.
		if req.SSH != nil {
			if err := s.remote.Registry.SetSSH(id, *req.SSH); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
		}
		if req.InitSystem != nil {
			if err := s.remote.Registry.SetInitSystem(id, *req.InitSystem); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
		}
		if req.AutoDeploySubscriptions != nil {
			if err := s.remote.Registry.SetAutoDeploySubscriptions(id, *req.AutoDeploySubscriptions); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
				return
			}
		}
		updated, _, err := s.remote.Registry.Get(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "machine": machineViewOf(updated)})

	case http.MethodDelete:
		s.remote.Pool.Invalidate(id)
		if err := s.remote.Registry.Remove(id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true,
			// Честность модели доверия (SPEC 097): мы забыли ключ у себя, но
			// демон по-прежнему доверяет ему.
			"warning": "access is NOT revoked on the daemon side; run `sing-box lxd client remove` there",
		})

	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET, PATCH or DELETE required"})
	}
}

// handleRemoteRepair — POST {invite, addr?, secret?}: пере-сопряжение с
// перевыпуском клиентской пары; профиль машины сохраняется.
func (s *Server) handleRemoteRepair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	var req struct {
		Invite string `json:"invite"`
		Addr   string `json:"addr"`
		Secret string `json:"secret"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	if strings.TrimSpace(req.Invite) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invite is required (addr#fingerprint#code)"})
		return
	}
	if _, perr := lxdclient.ParseInvite(req.Invite); perr != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": perr.Error()})
		return
	}
	// Старый транспорт держит канал со старым пином/ключом — закрываем до
	// пере-сопряжения, чтобы после него не осталось соединения-призрака.
	s.remote.Pool.Invalidate(id)
	entry, err := s.remote.Registry.RePair(id, req.Invite, req.Addr, req.Secret)
	if err != nil {
		writeJSON(w, remoteCallStatus(err), map[string]any{
			"error":   err.Error(),
			"warning": "invite codes are single-use; if enroll reached the daemon, request a fresh invite before retrying",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "machine": machineViewOf(entry)})
}

// handleRemoteProfileCopyFrom — POST {source_id, overwrite?}.
func (s *Server) handleRemoteProfileCopyFrom(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	var req struct {
		SourceID  string `json:"source_id"`
		Overwrite bool   `json:"overwrite"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	if strings.TrimSpace(req.SourceID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "source_id is required"})
		return
	}
	// Гейт мажора схемы (SPEC 118 Т10, §4.G). Копия — это ПЕРЕНОС состояния
	// между машинами: файл-исходник читается, ретаргетится под платформу
	// приёмника и кладётся приёмнику. Если исходник написан более новой
	// схемой, эта сборка не понимает его форму, и перенос дал бы приёмнику
	// файл, который его визард молча урежет при первой же загрузке. Отказ
	// называет обе версии — видно, какая сторона отстала.
	if err := state.CheckSchemaCompatible(s.machineStatePath(req.SourceID)); err != nil {
		var mism *state.SchemaMismatchError
		switch {
		case errors.Is(err, state.ErrSchemaFileMissing):
			// Нечего копировать — это не расхождение схем; ниже CopyProfileFrom
			// даст свой, более точный текст («configure it first»).
		case errors.As(err, &mism):
			writeJSON(w, http.StatusConflict, map[string]any{
				"error":            mism.Error(),
				"schema_found":     mism.Found,
				"schema_supported": mism.Supported,
			})
			return
		default:
			writeJSON(w, http.StatusConflict, map[string]any{
				"error":            "state schema check failed: " + err.Error(),
				"schema_supported": state.SchemaMajor,
			})
			return
		}
	}

	// Копия перезаписывает state приёмника целиком — UI спрашивает
	// подтверждение, API требует явного overwrite=true (SPEC 100 §3.1).
	dstPath := s.machineStatePath(id)
	if _, err := os.Stat(dstPath); err == nil && !req.Overwrite {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": "target machine already has a wizard state; pass overwrite=true to replace it",
		})
		return
	}
	if err := s.remote.Registry.CopyProfileFrom(req.SourceID, id); err != nil {
		st := http.StatusInternalServerError
		if strings.Contains(err.Error(), "unknown id") {
			st = http.StatusNotFound
		}
		writeJSON(w, st, map[string]any{"error": err.Error()})
		return
	}
	s.facade.NotifyProfileCopied(id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleRemoteHealth — GET: reachability, статус ядра, паспорт, SHA конфигов.
func (s *Server) handleRemoteHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET required"})
		return
	}
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	h := s.remote.Registry.Health(id)
	outdated := s.remote.CoreOutdated != nil && h.Version != "" && s.remote.CoreOutdated(h.Version)
	var tls any
	if h.TLS != nil {
		tls = *h.TLS
	}
	var uptime any
	if h.Reachable && h.TLS != nil {
		uptime = h.UptimeSeconds
	}
	var interrupted any // недоступная машина об этом не сказала
	if h.Reachable {
		interrupted = h.InterruptedApply
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"reachable":         h.Reachable,
		"error":             emptyToNil(h.Err),
		"core_status":       emptyToNil(h.CoreStatus),
		"last_error":        emptyToNil(h.LastError),
		"version":           emptyToNil(h.Version),
		"state_dir":         emptyToNil(h.StateDir),
		"active_sha":        emptyToNil(h.ActiveSHA),
		"last_good_sha":     emptyToNil(h.LastGoodSHA),
		"interrupted_apply": interrupted,
		// SPEC 161: остальной паспорт и вердикт версии ядра — то же, что
		// строка машины и окно Service.
		"executable":     emptyToNil(h.Executable),
		"log_path":       emptyToNil(h.LogPath),
		"listen":         emptyToNil(h.Listen),
		"tls":            tls,
		"uptime_seconds": uptime,
		"core_required":  constants.RequiredCoreVersion,
		"core_outdated":  outdated,
	})
}

func emptyToNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (s *Server) handleRemoteCoreStart(w http.ResponseWriter, r *http.Request) {
	s.remoteCoreAction(w, r, s.remote.Registry.StartCore)
}

func (s *Server) handleRemoteCoreStop(w http.ResponseWriter, r *http.Request) {
	s.remoteCoreAction(w, r, s.remote.Registry.StopCore)
}

func (s *Server) handleRemoteCoreRollback(w http.ResponseWriter, r *http.Request) {
	s.remoteCoreAction(w, r, s.remote.Registry.RollbackCore)
}

func (s *Server) remoteCoreAction(w http.ResponseWriter, r *http.Request, action func(string) error) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	// Параметров у этих команд нет, wait тоже: молча его не теряем.
	if _, err := mergeBodyParams(r, nil); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := action(id); err != nil {
		writeRemoteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleRemoteConfigActive — GET: работающий конфиг С машины.
func (s *Server) handleRemoteConfigActive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET required"})
		return
	}
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	raw, err := s.remote.Registry.ActiveConfig(id)
	if err != nil {
		writeRemoteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// handleRemoteConfigBuilt — GET: локально собранный config.json машины.
func (s *Server) handleRemoteConfigBuilt(w http.ResponseWriter, r *http.Request) {
	if !methodAllowed(w, r, http.MethodGet) {
		return
	}
	if id, ok := s.remoteMachineID(w, r); ok {
		writeBuiltConfig(w, platform.GetRemoteConfigPathFor(s.remote.DataDir, id),
			"built config does not exist yet — configure the machine first (wizard Save)")
	}
}

// handleConfigBuilt — GET /config/built: собранный config.json этого компьютера.
func (s *Server) handleConfigBuilt(w http.ResponseWriter, r *http.Request) {
	if methodAllowed(w, r, http.MethodGet) {
		writeBuiltConfig(w, s.facade.GetConfigPath(), "built config does not exist yet — build it with POST /action/rebuild-config")
	}
}

// writeBuiltConfig отдаёт собранный конфиг как есть; missing — ответ, когда его
// нет.
func writeBuiltConfig(w http.ResponseWriter, path, missing string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": missing})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// handleRemoteDeploy — POST: та же цепочка, что кнопка Deploy (ресурсы →
// конфиг). Body опционален: {config: {…}} деплоит произвольный конфиг вместо
// собранного. Собранный устарел — сначала сборка, как у кнопки: прежний файл
// машине не отправляется.
func (s *Server) handleRemoteDeploy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	var config []byte
	if r.ContentLength != 0 {
		var req struct {
			Config json.RawMessage `json:"config"`
		}
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
			return
		}
		if len(req.Config) > 0 && string(req.Config) != "null" {
			config = []byte(req.Config)
		}
	}
	if config == nil && s.remote.Registry.SavedConfigStale(id) {
		if s.remote.RebuildConfig == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": ErrBuilderUnavailable.Error()})
			return
		}
		if _, err := s.remote.RebuildConfig(id); err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "build: " + err.Error()})
			return
		}
	}
	res, err := s.remote.Registry.Deploy(id, config)
	if err != nil {
		writeRemoteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                 true,
		"resources_uploaded": res.ResourcesUploaded,
		"resources_kept":     nonNilStrings(res.ResourcesKept),
		"resources_rejected": nonNilStrings(res.ResourcesRejected),
		"settings_refused":   append([]lxdclient.RefusedSetting{}, res.Refused...),
		"config_sha":         res.ConfigSHA,
	})
}

// handleRemoteConfigRebuild — POST (issue #152): собрать config.json машины из
// её профиля тем же шагом, что Save Мастера, — иначе правки state через API
// не доходили до конфига без Save в UI. ?deploy=1 — следом задеплоить его
// цепочкой кнопки Deploy.
//
// Отказ ядра бандла (файл записан, check не прошёл) — не провал сборки: он
// едет полем check_error, и deploy=1 всё равно деплоит — судья конфигу
// машины её собственное ядро (бандл может быть старше), а отказ демона
// оставляет работающий экземпляр нетронутым.
//
// Мьютекс файла состояния машины не берётся, как и у обхода авто-деплоя:
// сборка читает файл один раз (запись атомарна), а её цикл отказов ядра может
// ждать человека в диалоге предела — взятый мьютекс держал бы на это время
// все правки машины.
func (s *Server) handleRemoteConfigRebuild(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	deploy, err := boolParam(r, "deploy")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if s.remote.RebuildConfig == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": ErrBuilderUnavailable.Error()})
		return
	}
	if _, err := os.Stat(s.machineStatePath(id)); err != nil {
		if os.IsNotExist(err) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "the machine has no profile yet — configure it first (wizard Save, backup/import or profile/copy-from)"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	configPath := platform.GetRemoteConfigPathFor(s.remote.DataDir, id)
	shaBefore := fileSHA256Hex(configPath)
	path, err := s.remote.RebuildConfig(id)
	if err != nil && path == "" {
		if errors.Is(err, ErrBuilderUnavailable) {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "build: " + err.Error()})
		return
	}
	shaAfter := fileSHA256Hex(configPath)
	out := map[string]any{
		"ok":         true,
		"path":       path,
		"config_sha": shaAfter,
		"changed":    shaAfter != shaBefore,
		"deployed":   false,
	}
	if err != nil {
		out["check_error"] = err.Error()
	}
	if !deploy {
		writeJSON(w, http.StatusOK, out)
		return
	}
	res, derr := s.remote.Registry.Deploy(id, nil)
	if derr != nil {
		// Сборка уже на диске: ответ называет её вместе с отказом деплоя.
		out["ok"] = false
		out["error"] = "deploy: " + derr.Error()
		writeJSON(w, remoteCallStatus(derr), out)
		return
	}
	out["deployed"] = true
	out["resources_uploaded"] = res.ResourcesUploaded
	out["resources_kept"] = nonNilStrings(res.ResourcesKept)
	out["resources_rejected"] = nonNilStrings(res.ResourcesRejected)
	out["settings_refused"] = append([]lxdclient.RefusedSetting{}, res.Refused...)
	out["deployed_sha"] = res.ConfigSHA
	writeJSON(w, http.StatusOK, out)
}

// nonNilStrings — nil как [] : поле ответа всегда массив, не null.
func nonNilStrings(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// fileSHA256Hex — sha256 файла в hex; "" — файла нет или он не читается.
func fileSHA256Hex(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// handleRemoteAutoDeployRun — POST (SPEC 164 §4.4): рассмотреть машину
// авто-деплоем сейчас, независимо от флага. ?force_refresh=1 — фетчить все
// подписки машины, иначе только устаревшие. Ответ — исход обхода; деплой,
// если он состоялся, уже применён (возможен разрыв трафика машины).
func (s *Server) handleRemoteAutoDeployRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	force, err := boolParam(r, "force_refresh")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if s.remote.AutoDeployRun == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "auto-deploy is not wired in this process"})
		return
	}
	d, _, err := s.remote.Registry.Get(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	out := s.remote.AutoDeployRun(d, force)
	writeJSON(w, http.StatusOK, out)
}

// --- UI-override (SPEC 100 §3.8) -----------------------------------------

// uiOverrideStatus мапит ошибку UI-хука: недоступный UI — 503 (временное
// состояние процесса), остальное — обычная классификация.
func uiOverrideStatus(err error) int {
	if errors.Is(err, ErrUIUnavailable) {
		return http.StatusServiceUnavailable
	}
	return remoteCallStatus(err)
}

// handleRemoteUIState — GET /remote/ui: на какую машину смотрит вкладка
// Servers лаунчера ({connected:false} = локальное ядро).
func (s *Server) handleRemoteUIState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET required"})
		return
	}
	if s.remote.UIState == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": ErrUIUnavailable.Error()})
		return
	}
	id, name, active, err := s.remote.UIState()
	if err != nil {
		writeJSON(w, uiOverrideStatus(err), map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"connected":    active,
		"machine_id":   emptyToNil(id),
		"machine_name": emptyToNil(name),
	})
}

// handleRemoteUIConnect — POST /remote/machines/{id}/ui/connect: перевести
// вкладку Servers на машину (кнопка Connect).
//
// Health-гейт: кнопка UI после переключения крутит до пяти попыток опроса и
// показывает красный маркер; у API вызов один, поэтому доступность
// проверяется ДО переключения — недоступная машина отвечает 502, а override
// остаётся как был. Ядро в idle — не отказ: подключиться к машине с
// остановленным ядром можно и в UI (узлов просто нет до Start).
func (s *Server) handleRemoteUIConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	if s.remote.UIConnect == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": ErrUIUnavailable.Error()})
		return
	}
	h := s.remote.Registry.Health(id)
	if !h.Reachable {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error": fmt.Sprintf("machine is unreachable, UI override not switched: %s", h.Err),
		})
		return
	}
	if err := s.remote.UIConnect(id); err != nil {
		writeJSON(w, uiOverrideStatus(err), map[string]any{"error": err.Error()})
		return
	}
	out := map[string]any{"ok": true, "machine_id": id, "core_status": h.CoreStatus}
	if h.CoreStatus != "started" {
		out["warning"] = "core is not started on the machine — the Servers tab will show no nodes until you start it"
	}
	writeJSON(w, http.StatusOK, out)
}

// handleRemoteUIDisconnect — POST /remote/ui/disconnect: вернуть вкладку
// Servers к локальному ядру (кнопка Disconnect). Идемпотентен: отключать
// нечего — тоже ok.
func (s *Server) handleRemoteUIDisconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	if s.remote.UIDisconnect == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": ErrUIUnavailable.Error()})
		return
	}
	if err := s.remote.UIDisconnect(); err != nil {
		writeJSON(w, uiOverrideStatus(err), map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// windowParams — параметры сборочного окна стримовых endpoint'ов
// (?duration=&max=): стрим собирается в снапшот, SSE сознательно отложен
// (SPEC 100 §7).
func windowParams(r *http.Request) (time.Duration, int, error) {
	duration := 3 * time.Second
	if v := r.URL.Query().Get("duration"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return 0, 0, fmt.Errorf("duration: %w", err)
		}
		if d <= 0 {
			return 0, 0, errors.New("duration must be positive")
		}
		if d > time.Minute {
			d = time.Minute
		}
		duration = d
	}
	maxEvents := 200
	if v := r.URL.Query().Get("max"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return 0, 0, fmt.Errorf("max: %w", err)
		}
		if n <= 0 {
			return 0, 0, errors.New("max must be positive")
		}
		if n > 5000 {
			n = 5000
		}
		maxEvents = n
	}
	return duration, maxEvents, nil
}
