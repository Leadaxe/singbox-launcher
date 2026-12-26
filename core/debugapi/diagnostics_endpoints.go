// File diagnostics_endpoints.go — инструменты сети и ключей (POST /diagnostics/*):
// те же проверки, что на экране Diagnostics. Имена полей общие с L×Box, расчёт —
// в core/nettools. Все только читают: ни настройки, ни выбор сервера не меняются.
//
// Проваленная проверка — не ошибка запроса: ответ 200, причина в outcome и error.
package debugapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"singbox-launcher/core/config"
	"singbox-launcher/core/nettools"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
)

// keysPath — ответ этой команды в журнал не пишется, см. logMutations.
const keysPath = "/diagnostics/keys"

func (s *Server) diagnosticsEndpoints() []apiEndpoint {
	return []apiEndpoint{
		{"GET", "/diagnostics/time", ClassRead, true, "Is the clock of this computer right (?server=)", s.handleDiagTime},
		{"POST", keysPath, ClassRead, true, "Make a WireGuard key pair or a UUID: {\"kind\", \"private_key\"?}", s.handleDiagKeys},
		{"POST", "/diagnostics/rule-sets", ClassRead, true, "Which rule sets a domain or an IP is in: {\"target\"}", s.handleDiagRuleSets},
		{"POST", "/diagnostics/dns", ClassRead, true, "DNS records by the system, the core and a server, side by side: {\"name\", \"types\"?, \"server\"?, \"system\"?}", s.handleDiagDNS},
		{"POST", "/diagnostics/whois", ClassRead, true, "Who owns a domain or an IP: {\"target\"}", s.handleDiagWhois},
		{"POST", "/diagnostics/route", ClassRead, true, "Where an address goes, without opening it: {\"url\", \"app\"?, \"source_ip\"?, \"udp\"?}", s.handleDiagRoute},
		{"POST", "/diagnostics/exits", ClassRead, true, "Through which servers a site opens: {\"url\", \"direction\"?, \"exits\"?, \"limit\"?, \"wait\"?, \"direct\"?}", s.handleDiagExits},
	}
}

// remoteDiagnosticsEndpoints — те же проверки с ядром другой машины. Времени,
// ключей и WHOIS нет: они от машины не зависят.
func (s *Server) remoteDiagnosticsEndpoints() []apiEndpoint {
	return []apiEndpoint{
		{"POST", "/remote/machines/{id}/diagnostics/rule-sets", ClassRead, true, "Which rule sets of the machine a domain or an IP is in: {\"target\"}", s.handleRemoteDiagRuleSets},
		{"POST", "/remote/machines/{id}/diagnostics/dns", ClassRead, true, "DNS records by the core of the machine and by a server asked from it: {\"name\", \"types\"?, \"server\"?}", s.handleRemoteDiagDNS},
		{"POST", "/remote/machines/{id}/diagnostics/route", ClassRead, true, "Where an address goes on the machine: {\"url\", \"app\"?, \"source_ip\"?, \"udp\"?}", s.handleRemoteDiagRoute},
		{"POST", "/remote/machines/{id}/diagnostics/exits", ClassRead, true, "Through which servers of the machine a site opens: {\"url\", \"direction\"?, \"exits\"?, \"limit\"?, \"wait\"?, \"direct\"?}", s.handleRemoteDiagExits},
	}
}

// RuleSetFinder — поиск адреса в наборах настроек; machineID пуст — этого
// компьютера.
type RuleSetFinder func(ctx context.Context, machineID string, target nettools.Target, resolve nettools.Resolver) (nettools.RuleSetAnswer, error)

// EnableRuleSets подключает поиск по наборам: файлы наборов и ядро, которое их
// читает, знает core.
func (s *Server) EnableRuleSets(find RuleSetFinder) { s.ruleSets = find }

func (s *Server) handleDiagTime(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET required"})
		return
	}
	writeJSON(w, http.StatusOK, nettools.ClockCheck{Server: r.URL.Query().Get("server")}.Run(r.Context()))
}

// diagBody разбирает тело проверки; false — ответ уже написан.
func diagBody(w http.ResponseWriter, r *http.Request, req any) bool {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return false
	}
	if err := decodeJSONBody(r, req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return false
	}
	return true
}

// handleDiagKeys — ключи никуда не пишутся, в журнал тоже: и готовые, и присланный.
func (s *Server) handleDiagKeys(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind       string `json:"kind"`
		PrivateKey string `json:"private_key"`
	}
	if !diagBody(w, r, &req) {
		return
	}
	var keys nettools.Keys
	var err error
	switch {
	case req.Kind == nettools.KeyWireGuard && req.PrivateKey != "":
		keys.Kind = nettools.KeyWireGuard
		if keys.PublicKey, err = nettools.WireGuardPublicKey(req.PrivateKey); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
	case req.Kind == nettools.KeyWireGuard:
		keys, err = nettools.NewWireGuardKeys()
	case req.Kind == nettools.KeyUUID && req.PrivateKey == "":
		keys, err = nettools.NewUUID()
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "kind must be wireguard or uuid; private_key goes with wireguard"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, keys)
}

// ── наборы правил ────────────────────────────────────────────────

func (s *Server) handleDiagRuleSets(w http.ResponseWriter, r *http.Request) {
	s.diagRuleSetsOn(w, r, "")
}

func (s *Server) handleRemoteDiagRuleSets(w http.ResponseWriter, r *http.Request) {
	if id, ok := s.remoteMachineID(w, r); ok {
		s.diagRuleSetsOn(w, r, id)
	}
}

func (s *Server) diagRuleSetsOn(w http.ResponseWriter, r *http.Request, machineID string) {
	target, ok := diagTarget(w, r)
	if !ok {
		return
	}
	if s.ruleSets == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"error": "rule sets are not available here"})
		return
	}
	// Имя и для машины спрашивает этот компьютер.
	core, _ := s.localCore()
	out, err := s.ruleSets(r.Context(), machineID, target, nettools.AddressesInside(s.pastVPN(core), core.transport))
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, state.ErrNotFound) {
			code = http.StatusNotFound
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func diagTarget(w http.ResponseWriter, r *http.Request) (nettools.Target, bool) {
	var req struct {
		Target string `json:"target"`
	}
	if !diagBody(w, r, &req) {
		return nettools.Target{}, false
	}
	target, err := nettools.ParseTarget(req.Target)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return nettools.Target{}, false
	}
	return target, true
}

// ── DNS и WHOIS ──────────────────────────────────────────────────

func (s *Server) handleDiagDNS(w http.ResponseWriter, r *http.Request) {
	check, server, ok := diagDNSRequest(w, r)
	if !ok {
		return
	}
	defer server.Close()
	check.Server = server
	core, _ := s.localCore()
	past := s.pastVPN(core)
	check.VPNTakesDNS, check.SystemPast = core.running && !past.All, past.SystemDNS
	check.SkipCert = check.SkipSystem && past.All
	check.SkipSystem = check.SkipSystem && past.SystemDNS
	coreDNS(&check, core)
	writeJSON(w, http.StatusOK, check.Run(r.Context()))
}

func (s *Server) handleRemoteDiagDNS(w http.ResponseWriter, r *http.Request) {
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	check, server, ok := diagDNSRequest(w, r)
	if !ok {
		return
	}
	defer server.Close()
	core, ok := s.machineCore(w, id)()
	if !ok {
		return
	}
	check.NoSystem = "the system of another machine cannot be asked"
	coreDNS(&check, core)
	src, probes := core.transport.(services.ConnectionProbeSource)
	switch {
	case !core.running:
		check.Server = nettools.NoDNS(core.offText)
	case !probes:
		check.Server = nettools.NoDNS(services.ErrConnectionTestUnsupported.Error())
	default:
		viaCore, err := nettools.NewCoreDoH(src, server)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		check.Server = viaCore
	}
	writeJSON(w, http.StatusOK, check.Run(r.Context()))
}

func diagDNSRequest(w http.ResponseWriter, r *http.Request) (nettools.DNSCheck, *nettools.DNSServer, bool) {
	var req struct {
		Name   string   `json:"name"`
		Types  []string `json:"types"`
		Server string   `json:"server"`
		System bool     `json:"system"`
	}
	if !diagBody(w, r, &req) {
		return nettools.DNSCheck{}, nil, false
	}
	if strings.TrimSpace(req.Server) == "" {
		req.Server = nettools.DefaultDNSServer
	}
	target, err := nettools.ParseTarget(req.Name)
	var types []string
	if err == nil {
		types, err = nettools.CheckDNSTypes(req.Types)
	}
	var server *nettools.DNSServer
	if err == nil {
		server, err = nettools.ParseDNSServer(req.Server)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return nettools.DNSCheck{}, nil, false
	}
	return nettools.DNSCheck{Target: target, Types: types, ServerText: server.Text, ServerPlain: server.Plain, SkipSystem: !req.System}, server, true
}

// pastVPN — что из запросов самого лаунчера уходит мимо включённого VPN.
func (s *Server) pastVPN(core checkedCore) nettools.PastVPN {
	if !core.running {
		return nettools.PastVPN{}
	}
	tun, err := config.TunTakesTraffic(s.facade.GetConfigPath())
	return nettools.RequestsPastVPN(true, tun && err == nil)
}

// coreDNS — ответ ядра или причина, почему его нет.
func coreDNS(check *nettools.DNSCheck, core checkedCore) {
	src, ok := core.transport.(services.ConnectionProbeSource)
	switch {
	case !core.running:
		check.CoreOutcome, check.CoreError = nettools.OutcomeVPNOff, core.offText
	case !ok:
		check.CoreOutcome, check.CoreError = nettools.OutcomeUnsupported, classicNoAnswer
	default:
		check.Core = nettools.CoreDNS(src)
	}
}

// classicNoAnswer — почему классический движок не отвечает на вопрос о пути.
const classicNoAnswer = "the classic engine does not tell this: run the core as a service (daemon engine)"

func (s *Server) handleDiagWhois(w http.ResponseWriter, r *http.Request) {
	if target, ok := diagTarget(w, r); ok {
		writeJSON(w, http.StatusOK, nettools.Whois{}.Run(r.Context(), target))
	}
}

// ── куда пойдёт и через какой сервер ─────────────────────────────

func (s *Server) handleDiagRoute(w http.ResponseWriter, r *http.Request) {
	s.diagRouteOn(w, r, s.localCore, s.facade.GetConfigPath())
}

func (s *Server) handleRemoteDiagRoute(w http.ResponseWriter, r *http.Request) {
	if id, ok := s.remoteMachineID(w, r); ok {
		s.diagRouteOn(w, r, s.machineCore(w, id), s.machineStateAccess(id).configPath)
	}
}

func (s *Server) diagRouteOn(w http.ResponseWriter, r *http.Request, resolve coreResolver, configPath string) {
	var req struct {
		URL      string `json:"url"`
		App      string `json:"app"`
		SourceIP string `json:"source_ip"`
		UDP      bool   `json:"udp"`
	}
	if !diagBody(w, r, &req) {
		return
	}
	link, err := nettools.ParseURL(req.URL)
	if err == nil && req.SourceIP != "" {
		var source nettools.Target
		if source, err = nettools.ParseTarget(req.SourceIP); err == nil && source.Kind() != nettools.KindIP {
			err = errors.New("source_ip must be an IP address")
		}
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	core, ok := resolve()
	if !ok {
		return
	}
	q := nettools.RouteQuery{URL: link, App: strings.TrimSpace(req.App), SourceIP: strings.TrimSpace(req.SourceIP), UDP: req.UDP}
	if !core.running {
		writeJSON(w, http.StatusOK, nettools.RouteWithoutCore(r.Context(), q, nettools.OutcomeVPNOff, core.offText, core.offAdvice))
		return
	}
	// The config of a machine may be built elsewhere: then TUN, the usual way.
	tun, err := config.ConfigHasTun(configPath)
	types, _ := config.OutboundTypes(configPath) // not read — the type is just not named
	decide := nettools.NewRouteDecider(core.transport, tun || err != nil, types)
	if decide == nil {
		writeJSON(w, http.StatusOK, nettools.RouteWithoutCore(r.Context(), q, nettools.OutcomeUnsupported, classicNoAnswer, "Look at the rules: GET /state/rules and POST /diagnostics/rule-sets."))
		return
	}
	writeJSON(w, http.StatusOK, decide(r.Context(), q))
}

// Срок ответа exits, секунды.
const (
	defaultExitsWait = 25
	maxExitsWait     = 60
)

func (s *Server) handleDiagExits(w http.ResponseWriter, r *http.Request) {
	s.diagExitsOn(w, r, s.localCore, func(checkedCore) (string, error) { return s.facade.GetSelectedClashGroup(), nil })
}

func (s *Server) handleRemoteDiagExits(w http.ResponseWriter, r *http.Request) {
	id, ok := s.remoteMachineID(w, r)
	if !ok {
		return
	}
	s.diagExitsOn(w, r, s.machineCore(w, id), func(core checkedCore) (string, error) {
		t, ok := core.transport.(*services.LxdRemoteTransport)
		if !ok {
			return "", nil
		}
		groups, err := t.Groups()
		if err != nil || len(groups) == 0 {
			return "", err
		}
		return groups[0], nil
	})
}

func (s *Server) diagExitsOn(w http.ResponseWriter, r *http.Request, resolve coreResolver, selected func(checkedCore) (string, error)) {
	var req struct {
		URL       string   `json:"url"`
		Direction string   `json:"direction"`
		Exits     []string `json:"exits"`
		Limit     int      `json:"limit"`
		Wait      int      `json:"wait"`
		Direct    bool     `json:"direct"`
	}
	if !diagBody(w, r, &req) {
		return
	}
	link, err := nettools.ParseURL(req.URL)
	switch {
	case err != nil:
	case req.Limit < 0 || req.Limit > nettools.MaxExitsLimit:
		err = errors.New("limit must be from 1 to 100")
	case req.Wait < 0 || req.Wait > maxExitsWait:
		err = errors.New("wait must be from 1 to 60 seconds")
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if req.Wait == 0 {
		req.Wait = defaultExitsWait
	}
	core, ok := resolve()
	if !ok {
		return
	}
	check := nettools.ExitsCheck{URL: link, Direction: strings.TrimSpace(req.Direction), Exits: req.Exits, Limit: req.Limit, SkipDirect: !req.Direct}
	if core.running {
		check.Transport = core.transport
		if check.Direction == "" && len(check.Exits) == 0 {
			if check.Direction, err = selected(core); err != nil {
				writeRemoteError(w, err)
				return
			}
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(req.Wait)*time.Second)
	defer cancel()
	out, err := check.Run(ctx)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, out)
}
