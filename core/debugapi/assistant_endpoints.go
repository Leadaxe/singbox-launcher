// File assistant_endpoints.go — команды, которых не хватало AI-помощнице
// (SPEC 223): журналы, переключение выхода, проверка адреса и выхода, сводка.
//
// Имена и форма ответов — как у Debug API L×Box, чтобы памятки сервера чата
// подходили обоим приложениям. Проверки делает работающее ядро. У
// ядра-службы это вызовы вкладки URL check окна Diagnostics. В классическом
// режиме их нет: адрес меряется через Clash API (clash_url_check.go), а страну
// выхода узнать нечем — check-exit отвечает 501. Те же команды для другой
// машины — remote_assistant_endpoints.go: проверка общая, ядро другое.
package debugapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"singbox-launcher/api"
	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
)

// assistantEndpoints — таблица группы.
func (s *Server) assistantEndpoints() []apiEndpoint {
	return []apiEndpoint{
		{"GET", "/logs", ClassRead, true, "Launcher, core and API logs, newest first (?source=&level=&tail=&q=)", s.handleLogs},
		{"POST", "/proxies/switch", ClassChange, true, "Select an exit in a group of the local core: {\"group\", \"name\"}", s.handleProxySwitch},
		{"POST", "/assistant/check-url", ClassRead, true, "Does an address open: {\"url\", \"outbound\"?}", s.handleCheckURL},
		{"POST", "/assistant/check-exit", ClassRead, true, "Address and country an exit really has: {\"outbound\"}", s.handleCheckExit},
		{"GET", "/assistant/overview", ClassRead, true, "Summary: versions, core, exits, counts, last build problems", s.handleAssistantOverview},
	}
}

// Исход проверки — значения L×Box.
const (
	outcomeOK      = "ok"
	outcomeFailed  = "failed"
	outcomeVPNOff  = "vpn_off"
	outcomeBusy    = "busy"
	outcomeTimeout = "timeout"
)

// coreNotRunningText — ответ там, где без работающего ядра делать нечего.
const coreNotRunningText = "The VPN is off. Start it first."

// checkNeedsServiceText — проверки нет: ядро запущено процессом лаунчера, а
// Clash API отдаёт только время ответа, не его содержимое.
const checkNeedsServiceText = "the address and country of an exit cannot be found out in the classic engine: the core reports only how long an answer took, not what it says. Run the core as a service (daemon engine) for this check. POST /assistant/check-url works in both engines and tells whether a site opens through an exit"

// exitTraceURL — страница, которая отвечает адресом и страной того, кто её
// открыл; та же, что у L×Box и первой в списке URL check.
const exitTraceURL = "https://1.1.1.1/cdn-cgi/trace"

// ── /proxies/switch ──────────────────────────────────────────────

// handleProxySwitch — POST /proxies/switch {group, name}.
func (s *Server) handleProxySwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	var req struct {
		Group string `json:"group"`
		Name  string `json:"name"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	if strings.TrimSpace(req.Group) == "" || strings.TrimSpace(req.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "group and name are required"})
		return
	}
	if !s.facade.IsRunning() {
		writeJSON(w, http.StatusConflict, map[string]any{"error": coreNotRunningText})
		return
	}
	// Состав группы — до переключения: ядро на чужое имя отвечает общей
	// ошибкой, а помощнице надо знать, что именно не нашлось.
	members, previous, err := s.facade.LocalTransport().GroupProxies(req.Group)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	if proxyByName(members, req.Name) == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "no " + strconv.Quote(req.Name) + " in group " + strconv.Quote(req.Group)})
		return
	}
	if previous != req.Name {
		if err := s.facade.SwitchProxy(req.Group, req.Name); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "group": req.Group, "name": req.Name,
		"previous": previous, "changed": previous != req.Name,
	})
}

func proxyByName(list []api.ProxyInfo, name string) *api.ProxyInfo {
	for i := range list {
		if list[i].Name == name {
			return &list[i]
		}
	}
	return nil
}

type groupLookup = func(group string) ([]api.ProxyInfo, string, error)

// exitOf — узел, на который группа tag ведёт сейчас, через вложенные группы
// (Направление → автовыбор → узел), и её участники. Не группа или ядро не
// ответило — ошибка.
func exitOf(lookup groupLookup, tag string) (members []api.ProxyInfo, exit string, err error) {
	list, selected, err := lookup(tag)
	if err != nil {
		return nil, "", err
	}
	members = list
	seen := map[string]bool{tag: true}
	for selected != "" && !seen[selected] {
		seen[selected] = true
		// Своё «выбрано» есть только у вложенной группы: у узла спуск окончен.
		row := proxyByName(list, selected)
		if row == nil || row.Now == "" {
			break
		}
		next, nextSelected, err := lookup(selected)
		if err != nil || nextSelected == "" {
			break
		}
		list, selected = next, nextSelected
	}
	return members, selected, nil
}

// checkedCore — ядро, через которое идёт проверка: этого компьютера или другой
// машины.
type checkedCore struct {
	transport services.ProxyTransport
	running   bool
	// offText и offAdvice — ошибка и совет, когда ядро не запущено.
	offText   string
	offAdvice string
	// name — чьё ядро, для журнала лаунчера.
	name string
}

// coreResolver находит ядро, когда запрос уже разобран: у другой машины это
// поход по сети. false — ответ уже написан.
type coreResolver = func() (checkedCore, bool)

func (s *Server) localCore() (checkedCore, bool) {
	return checkedCore{
		transport: s.facade.LocalTransport(), running: s.facade.IsRunning(),
		offText: coreNotRunningText, offAdvice: "The VPN is off. Start it and repeat the check.",
		name: "this computer",
	}, true
}

// ── /assistant/check-url ─────────────────────────────────────────

type urlRouteView struct {
	Direction string `json:"direction"`
	Exit      string `json:"exit"`
	Direct    bool   `json:"direct"`
	Blocked   bool   `json:"blocked"`
}

type urlReportView struct {
	Method      string       `json:"method,omitempty"`
	Outcome     string       `json:"outcome"`
	FailedStage string       `json:"failed_stage"`
	Error       string       `json:"error"`
	HTTPStatus  int          `json:"http_status"`
	ElapsedMs   int64        `json:"elapsed_ms"`
	Route       urlRouteView `json:"route"`
	Findings    []string     `json:"findings"`
	Advice      string       `json:"advice"`
}

// checkableURL — адрес для проверки: без схемы — https; "" — не http(s).
func checkableURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return raw
}

// handleCheckURL — POST /assistant/check-url {url, outbound?}: без outbound —
// по правилам маршрутизации, как пошёл бы обычный трафик.
func (s *Server) handleCheckURL(w http.ResponseWriter, r *http.Request) {
	s.checkURLOn(w, r, s.localCore)
}

func (s *Server) checkURLOn(w http.ResponseWriter, r *http.Request, resolve coreResolver) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	var req struct {
		URL      string `json:"url"`
		Outbound string `json:"outbound"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	link := checkableURL(req.URL)
	if link == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "url must be an http or https address"})
		return
	}
	core, ok := resolve()
	if !ok {
		return
	}
	if !core.running {
		writeJSON(w, http.StatusOK, urlReportView{Outcome: outcomeVPNOff, Findings: []string{}, Advice: core.offAdvice})
		return
	}
	outbound := strings.TrimSpace(req.Outbound)
	transport := core.transport
	if clash, ok := transport.(services.ClashTransport); ok {
		s.checkURLByDelay(w, r, clash, link, outbound)
		return
	}
	src, ok := transport.(services.ConnectionTestSource)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"error": services.ErrConnectionTestUnsupported.Error()})
		return
	}

	// Этапы приходят из горутины вызова; повторное событие с тем же ID — его
	// завершение, порядок — по первому появлению.
	var mu sync.Mutex
	stages := map[uint32]services.ConnectionTestStage{}
	var order []uint32
	res, err := src.ConnectionTest(r.Context(), outbound, link, nil, func(st services.ConnectionTestStage) {
		mu.Lock()
		defer mu.Unlock()
		if _, seen := stages[st.ID]; !seen {
			order = append(order, st.ID)
		}
		stages[st.ID] = st
	})
	mu.Lock()
	defer mu.Unlock()
	if errors.Is(err, services.ErrConnectionTestUnsupported) {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"error": err.Error()})
		return
	}
	list := make([]services.ConnectionTestStage, 0, len(order))
	for _, id := range order {
		list = append(list, stages[id])
	}
	rep := urlReportView{Outcome: outcomeOK, Route: urlRouteOf(list, outbound)}
	dnsServer := ""
	switch {
	case err != nil:
		rep.Outcome, rep.Error = outcomeFailed, err.Error()
		if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "deadline exceeded") {
			rep.Outcome = outcomeTimeout
		}
	case res.Error == "busy":
		rep = urlReportView{Outcome: outcomeBusy}
	default:
		rep.HTTPStatus = res.Status
		rep.ElapsedMs = res.Elapsed.Milliseconds()
		for _, f := range res.Findings {
			rep.Findings = append(rep.Findings, f.Code)
		}
		if res.Error != "" {
			rep.Outcome, rep.Error = outcomeFailed, res.Error
		} else if res.RootCause != 0 {
			rep.Outcome, rep.Error = outcomeFailed, stages[res.RootCause].Error
			rep.FailedStage, dnsServer = failedStageOf(stages, res.RootCause)
		}
	}
	debuglog.DebugLog("debugapi: check-url %s via %q on %s: %s %s", link, outbound, core.name, rep.Outcome, rep.Error)
	writeJSON(w, http.StatusOK, finishURLReport(rep, dnsServer))
}

// Классы упавшего этапа — как у L×Box.
const (
	stageDNS     = "dns"
	stageRoute   = "route"
	stageTunnel  = "tunnel"
	stageConnect = "connect"
	stageTLS     = "tls"
	stageHTTP    = "http"
)

// stageClassOf — вид этапа ядра (SPEC 139 sing-box-lx) → класс. tls, quic и
// reality ядро пишет для соединения с сервером узла, TLS сайта — target_tls.
func stageClassOf(kind string) string {
	switch kind {
	case "app_dns", "lookup", "dns", "dns_member", "dns_rules":
		return stageDNS
	case "route", "group":
		return stageRoute
	case "detour", "chain", "node", "wake", "wg_handshake", "auth", "quic", "masque",
		"transport", "transport_response", "xhttp", "reality", "tls", "proxy_header":
		return stageTunnel
	case "target_tls":
		return stageTLS
	case "first_byte", "http":
		return stageHTTP
	}
	return stageConnect
}

// failedStageOf — класс этапа-первопричины. Сбой внутри DNS-этапа (соединение
// с DNS-сервером) — это DNS, а не выход: тогда второй ответ — тег сервера.
func failedStageOf(stages map[uint32]services.ConnectionTestStage, root uint32) (class, dnsServer string) {
	st, ok := stages[root]
	if !ok {
		return stageConnect, ""
	}
	seen := map[uint32]bool{}
	for cur, ok := st, true; ok && !seen[cur.ID]; cur, ok = stages[cur.Parent] {
		seen[cur.ID] = true
		if stageClassOf(cur.Kind) == stageDNS {
			if cur.Kind == "dns" {
				dnsServer = cur.Subject
			}
			return stageDNS, dnsServer
		}
	}
	return stageClassOf(st.Kind), ""
}

// urlRouteOf — куда пошло соединение: решение правил (корневой этап route) или
// заданный outbound, дальше — выбор вложенных групп.
func urlRouteOf(stages []services.ConnectionTestStage, outbound string) urlRouteView {
	direction := outbound
	if direction == "" {
		var route *services.ConnectionTestStage
		for i := range stages {
			if stages[i].Kind != "route" {
				continue
			}
			// Вложенные route — соединения detour и DNS по пути, не итог.
			if stages[i].Parent == 0 || stages[i].Parent == stages[i].ID {
				route = &stages[i]
				break
			}
			if route == nil {
				route = &stages[i]
			}
		}
		if route == nil {
			return urlRouteView{}
		}
		direction = route.Attrs["outbound"]
		blocked := strings.HasPrefix(route.Attrs["action"], "reject") || route.Attrs["outbound_type"] == "block"
		direct := !blocked && (route.Attrs["outbound_type"] == "direct" || direction == "direct-out")
		if blocked || direct || direction == "" {
			return urlRouteView{Direct: direct, Blocked: blocked}
		}
	}
	exit := direction
	seen := map[string]bool{}
	for !seen[exit] {
		seen[exit] = true
		for _, st := range stages {
			if st.Kind == "group" && st.Subject == exit && st.Attrs["selected"] != "" {
				exit = st.Attrs["selected"]
				break
			}
		}
	}
	if exit == direction {
		// Групп по пути нет: выход называет первый этап dial.
		for _, st := range stages {
			if st.Kind == "dial" && st.Subject != "" {
				exit = st.Subject
				break
			}
		}
	}
	if exit == direction {
		exit = ""
	}
	return urlRouteView{Direction: direction, Exit: exit}
}

// finishURLReport дописывает способ, совет и пустой список находок вместо null.
func finishURLReport(rep urlReportView, dnsServer string) urlReportView {
	rep.Method = checkMethodCore
	if rep.Findings == nil {
		rep.Findings = []string{}
	}
	rep.Advice = urlAdvice(rep, dnsServer)
	return rep
}

// urlAdvice — «что сделать», таблица L×Box.
func urlAdvice(rep urlReportView, dnsServer string) string {
	switch rep.Outcome {
	case outcomeBusy:
		return "Another check is running. Repeat the check in a few seconds."
	case outcomeTimeout:
		return "The check did not finish in time. Repeat it; if it times out again, switch to another exit."
	}
	if rep.Route.Blocked {
		return "A routing rule blocks this address."
	}
	if rep.Outcome == outcomeOK {
		if rep.HTTPStatus >= 400 {
			return "The site answered with an error itself; the network path works."
		}
		return "The address opens through this route."
	}
	found := func(match func(string) bool) bool {
		for _, f := range rep.Findings {
			if match(f) {
				return true
			}
		}
		return false
	}
	is := func(code string) func(string) bool { return func(f string) bool { return f == code } }
	direct := rep.Route.Direct
	switch rep.FailedStage {
	case stageDNS:
		switch {
		case found(func(f string) bool { return strings.HasPrefix(f, "fakeip_") }):
			return "Cached DNS answers do not match. Restart the VPN and repeat the check."
		case dnsServer != "":
			return "The DNS server " + strconv.Quote(dnsServer) + " does not respond. Check the DNS servers in the Configurator."
		}
		return "The name does not resolve. Check the DNS servers in the Configurator or try another exit."
	case stageRoute:
		return "Routing failed for this address. Check the routing rules in the Configurator."
	case stageTunnel, stageConnect:
		switch {
		case found(is("reality_not_recognized")):
			return "The exit server does not accept the connection settings. Update the subscription or switch to another exit."
		case found(is("quic_rejected")):
			return "The network blocks QUIC to the exit server. Switch to an exit with another protocol."
		case direct:
			return "The site does not accept connections on the direct route. Check the address or route it through a VPN exit."
		}
		return "The exit server does not respond. Switch to another exit."
	case stageTLS:
		if direct {
			return "The site refuses the secure connection. Check the address or route it through a VPN exit."
		}
		return "The site refuses the secure connection through this exit. Try another exit or a direct route."
	case stageHTTP:
		if direct {
			return "The site accepted the connection but did not answer. Try again later or route it through a VPN exit."
		}
		return "The site accepted the connection but did not answer. Try again later or switch to another exit."
	}
	return "The check failed. Repeat it or switch to another exit."
}

// ── /assistant/check-exit ────────────────────────────────────────

// handleCheckExit — POST /assistant/check-exit {outbound}. direction — имя
// того же поля у L×Box.
func (s *Server) handleCheckExit(w http.ResponseWriter, r *http.Request) {
	s.checkExitOn(w, r, s.localCore)
}

func (s *Server) checkExitOn(w http.ResponseWriter, r *http.Request, resolve coreResolver) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	var req struct {
		Outbound  string `json:"outbound"`
		Direction string `json:"direction"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	tag := strings.TrimSpace(req.Outbound)
	if tag == "" {
		tag = strings.TrimSpace(req.Direction)
	}
	if tag == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "outbound is required: the tag of a Direction, a group or a node"})
		return
	}
	core, ok := resolve()
	if !ok {
		return
	}
	reply := func(outcome, country, ip, exit, errText string) {
		debuglog.DebugLog("debugapi: check-exit %q on %s: %s %s %s", tag, core.name, outcome, country, errText)
		writeJSON(w, http.StatusOK, map[string]any{
			"outcome": outcome, "country": country, "ip": ip, "exit": exit, "error": errText,
		})
	}
	if !core.running {
		reply(outcomeVPNOff, "", "", "", core.offText)
		return
	}
	transport := core.transport
	src, ok := transport.(services.URLViaOutboundSource)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"error": checkNeedsServiceText})
		return
	}
	// Имя узла спрашивается вместе с проверкой, а не до неё: ответы друг от
	// друга не зависят.
	node := make(chan string, 1)
	go func() {
		_, name, _ := exitOf(services.GroupLookup(transport), tag)
		node <- name
	}()
	res, err := src.GetURLViaOutbound(tag, exitTraceURL, nil)
	exit := <-node
	if exit == "" {
		exit = tag
	}
	if errors.Is(err, services.ErrURLViaOutboundUnsupported) {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"error": err.Error()})
		return
	}
	if err != nil {
		reply(outcomeFailed, "", "", exit, err.Error())
		return
	}
	if res.Error != "" {
		reply(outcomeFailed, "", "", exit, res.Error)
		return
	}
	ip, country := "", ""
	for _, line := range strings.Split(string(res.Body), "\n") {
		line = strings.TrimSpace(line)
		if v := strings.TrimPrefix(line, "ip="); v != line {
			ip = v
		}
		if v := strings.TrimPrefix(line, "loc="); v != line {
			country = strings.ToUpper(v)
		}
	}
	if ip == "" && country == "" {
		reply(outcomeFailed, "", "", exit, "unexpected answer from the check service (HTTP "+strconv.Itoa(res.Status)+")")
		return
	}
	reply(outcomeOK, country, ip, exit, "")
}

// ── /assistant/overview ──────────────────────────────────────────

type overviewDirection struct {
	Tag     string `json:"tag"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	directionExits
	// CurrentExit — "": ядро не ответило, выбранный выход неизвестен.
	CurrentExit string `json:"current_exit"`
}

type overviewBuildError struct {
	Kind      string `json:"kind"`
	Subject   string `json:"subject"`
	Reason    string `json:"reason,omitempty"`
	Code      string `json:"code,omitempty"`
	NodeCount int    `json:"node_count,omitempty"`
}

// routeFinalVar — переменная состояния с Default direction.
const routeFinalVar = "route_final"

// handleAssistantOverview — GET /assistant/overview.
func (s *Server) handleAssistantOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET required"})
		return
	}
	running := s.facade.IsRunning()
	status := "stopped"
	if running {
		status = "started"
	}
	out := map[string]any{
		"launcher":               s.facade.GetLauncherVersion(),
		"core":                   s.facade.GetSingboxVersion(),
		"engine":                 s.facade.EngineMode(),
		"vpn_status":             status,
		"selected_group":         s.facade.GetSelectedClashGroup(),
		"active_proxy":           s.activeProxy(),
		"subs_last_updated_unix": unixOrNull(s.facade.GetLastUpdateSucceededAt()),
	}

	overviewBuild(out, "")

	acc := s.localStateAccess()
	st, err := acc.load()
	known := err == nil || errors.Is(err, state.ErrNotFound)
	if err != nil {
		// Свежая установка или нечитаемое состояние: остальная сводка верна.
		if !errors.Is(err, state.ErrNotFound) {
			out["state_error"] = err.Error()
		}
		st = state.New()
	}
	var lookup groupLookup
	if running {
		lookup = services.GroupLookup(s.facade.LocalTransport())
	}
	if group := s.facade.GetSelectedClashGroup(); out["active_proxy"] == "" && lookup != nil && group != "" {
		// Вкладка Servers ещё не загрузила список: выбранное знает ядро.
		if _, selected, err := lookup(group); err == nil {
			out["active_proxy"] = selected
		}
	}
	s.overviewState(out, acc, st, known, lookup)
	writeJSON(w, http.StatusOK, out)
}

// overviewBuild — ошибки последней сборки конфига: owner "" — этого компьютера,
// иначе id машины.
func overviewBuild(out map[string]any, owner string) {
	entries, ready := config.BuildReportFor(owner)
	problems := make([]overviewBuildError, 0, len(entries))
	for _, e := range entries {
		problems = append(problems, overviewBuildError{
			Kind: string(e.Kind), Subject: e.Subject, Reason: e.Reason, Code: e.Code, NodeCount: e.NodeCount,
		})
	}
	// Без сборки в этом запуске лаунчера пустой список не значит «ошибок нет».
	out["build_checked"] = ready
	out["build_errors"] = problems
}

// overviewState — часть сводки из настроек. lookup — группы работающего ядра;
// nil — ядро не запущено. known false — настройки не прочитаны: нули и пустой
// список значили бы «ничего нет», поэтому null.
func (s *Server) overviewState(out map[string]any, acc stateAccess, st *state.State, known bool, lookup groupLookup) {
	built, groups := s.builtConfigOf(acc, st)
	out["config_stale"] = built.Stale
	if !known {
		out["default_route"], out["counts"], out["directions"] = nil, nil, nil
		return
	}
	out["default_route"] = s.defaultRoute(st)
	out["counts"] = overviewCounts(st)
	out["directions"] = s.overviewDirections(st, exitsSource{lookup, groups})
}

// defaultRoute — Default direction; не выбирали — умолчание шаблона.
func (s *Server) defaultRoute(st *state.State) string {
	for _, v := range st.Vars {
		if v.Name == routeFinalVar && v.Value != "" {
			return v.Value
		}
	}
	if td := s.editTemplate(); td != nil {
		for _, v := range td.Vars {
			if v.Name == routeFinalVar {
				return v.DefaultValue.ForTarget(build.TargetSpecFromState(st))
			}
		}
	}
	return ""
}

func overviewCounts(st *state.State) map[string]int {
	c := map[string]int{
		"subscriptions": 0, "folders": 0, "servers": 0, "chains": 0, "nodes": 0,
		"servers_enabled": 0, "nodes_enabled": 0,
		"rules": len(st.Rules), "rules_enabled": 0,
		"dns_servers": len(st.DNS.Servers), "dns_rules": len(st.DNS.Rules),
	}
	for i := range st.Sources {
		src := &st.Sources[i]
		on := 0
		for k := range src.Nodes {
			if src.Enabled && src.Nodes[k].Enabled {
				on++
			}
		}
		switch src.Kind {
		case state.SourceKindSubscription:
			c["subscriptions"]++
			c["nodes"] += len(src.Nodes)
			c["nodes_enabled"] += on
		case state.SourceKindFolder:
			c["folders"]++
			c["servers"] += len(src.Nodes)
			c["nodes"] += len(src.Nodes)
			c["servers_enabled"] += on
			c["nodes_enabled"] += on
		case state.SourceKindServer:
			c["servers"]++
			c["nodes"]++
			if src.Enabled {
				c["servers_enabled"]++
				c["nodes_enabled"]++
			}
		case state.SourceKindChain:
			c["chains"]++
		}
	}
	for i := range st.Rules {
		if st.Rules[i].Enabled {
			c["rules_enabled"]++
		}
	}
	return c
}

// overviewDirections — Направления, как их видит сборка, с выбранным сейчас
// выходом работающего ядра. У выключенного выходов нет: в конфиг оно не идёт.
func (s *Server) overviewDirections(st *state.State, exits exitsSource) []overviewDirection {
	dirs := build.ResolveDirections(st.Directions, s.editTemplate(), build.TargetSpecFromState(st))
	out := make([]overviewDirection, 0, len(dirs))
	for _, d := range dirs {
		v := overviewDirection{Tag: d.Tag, Name: d.Tag, Enabled: !d.Disabled}
		if v.Enabled {
			_, v.CurrentExit, v.directionExits = exits.of(d.Tag)
		}
		out = append(out, v)
	}
	return out
}
