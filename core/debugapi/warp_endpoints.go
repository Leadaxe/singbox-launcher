// File warp_endpoints.go — WARP как из окна «Get WARP»: быстрый старт
// (/warp/quick, вкладка Auto) и один сервер по своим параметрам (/warp, вкладка
// Manual). Ход работы — core/warp, общий с окном; здесь — запрос, ответ и запись
// в состояние. Пути, поля и исходы — как у L×Box.
//
// Работа идёт с этого компьютера и для профиля машины: и регистрация, и проба
// временным ядром. Одновременно — одна на всё приложение: ключ аккаунта один, а
// сервер держит на ключ одну сессию, и две пробы выбивали бы друг друга.
package debugapi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/warp"
	"singbox-launcher/internal/platform"
)

const (
	// maxWarpWait — сколько POST /warp/quick ждёт итога, как у L×Box; дольше
	// прогон идёт сам, итог — в GET.
	maxWarpWait = 180 * time.Second
	// warpStopWait — сколько остановка ждёт конца прогона.
	warpStopWait = 20 * time.Second
)

// WarpAPI — то, что для WARP умеет только приложение.
type WarpAPI struct {
	// Probe проверяет узел по ссылке временным ядром, как окно.
	Probe func(ctx context.Context, uri string) (time.Duration, error)
	// Trace — страна на выходе узлов, которые идут друг через друга, тем же ядром.
	Trace warp.TraceFunc
	// NoHandshake — ядро, которым проверяют, не умеет открывать WARP через другой сервер.
	NoHandshake func() bool
	// HandshakeUDP — умеет, и по UDP того сервера тоже.
	HandshakeUDP func() bool
}

// EnableWarp подключает получение WARP.
func (s *Server) EnableWarp(a WarpAPI) {
	s.warp.mu.Lock()
	defer s.warp.mu.Unlock()
	s.warp.api = a
}

// warpWork — что идёт сейчас и чем кончились прогоны.
type warpWork struct {
	mu   sync.Mutex
	api  WarpAPI
	busy bool
	// runs — последний прогон, folders — папка последнего удачного: по цели, ""
	// — этот компьютер.
	runs    map[string]*warpRun
	folders map[string]string
}

// warpRun — один прогон быстрого старта. Поля под mu пишет он сам.
type warpRun struct {
	q    *warp.QuickStart
	done chan struct{}

	mu     sync.Mutex
	folder *stateedit.FolderView
	added  []stateedit.AddedServer
	// result — чем кончилась запись: changed, config_rebuilt, diff_summary.
	result map[string]any
}

func (s *Server) warpRows() []struct {
	method, path, class, summary string
	handle                       stateHandler
} {
	return []struct {
		method, path, class, summary string
		handle                       stateHandler
	}{
		{"POST", "/warp", ClassChange, "Get one WARP server with your own parameters (WireGuard or MASQUE)", s.warpManual},
		{"GET", "/warp/servers", ClassRead, "Servers, NAT64 gateways and ports a WARP server may use", s.warpServers},
		{"GET", "/warp/quick", ClassRead, "The last WARP quick start: progress or result", s.warpQuickGet},
		{"POST", "/warp/quick", ClassChange, "WARP quick start: register, test, keep what answers (?wait=)", s.warpQuickRun},
		{"POST", "/warp/quick/stop", ClassChange, "Stop the WARP quick start, nothing is added", s.warpQuickStop},
	}
}

func (s *Server) warpEndpoints() []apiEndpoint {
	eps := []apiEndpoint{{"GET", "/warp/last-attempt", ClassRead, true, "The last WARP registration, host by host", handleWarpLastAttempt}}
	for _, row := range s.warpRows() {
		handle := row.handle
		eps = append(eps, apiEndpoint{row.method, row.path, row.class, true, row.summary,
			func(w http.ResponseWriter, r *http.Request) { handle(w, r, s.localStateAccess(r)) }})
	}
	return eps
}

func (s *Server) remoteWarpEndpoints() []apiEndpoint {
	var eps []apiEndpoint
	for _, row := range s.warpRows() {
		handle, class := row.handle, row.class
		if class == ClassChange {
			class = ClassDangerous
		}
		eps = append(eps, apiEndpoint{row.method, remoteMachinePrefix + row.path, class, true, "Machine: " + row.summary,
			func(w http.ResponseWriter, r *http.Request) {
				if id, ok := s.remoteMachineID(w, r); ok {
					handle(w, r, s.machineStateAccess(id))
				}
			}})
	}
	return eps
}

// ── Общее ────────────────────────────────────────────────────────

// claimWarp занимает работу; false — отказ уже написан.
func (s *Server) claimWarp(w http.ResponseWriter) bool {
	s.warp.mu.Lock()
	defer s.warp.mu.Unlock()
	if s.warp.api.Probe == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "getting WARP is unavailable here"})
		return false
	}
	if s.warp.busy || warp.QuickStartRunning() {
		writeJSON(w, http.StatusConflict, map[string]any{"running": true, "error": "WARP is already being set up, by an earlier call or in the Get WARP window: two at once break each other's checks. " +
			"Wait for it (GET /warp/quick shows the progress of a quick start started here) or stop it with POST /warp/quick/stop. Nothing was changed"})
		return false
	}
	s.warp.busy = true
	return true
}

func (s *Server) releaseWarp() {
	s.warp.mu.Lock()
	defer s.warp.mu.Unlock()
	s.warp.busy = false
}

// saveWarp — правка состояния под блокировкой его файла с нормами записи, без
// ответа и без пересборки: прогон пишет и тогда, когда запрос уже отвечен.
func (s *Server) saveWarp(acc stateAccess, edit func(st *state.State) error) error {
	return acc.update(false, func(st *state.State) error {
		if err := edit(st); err != nil {
			return err
		}
		state.ApplyRecordVars(st, s.recordVarDeclsFor(st))
		return nil
	})
}

// warpAccounts — регистрации из состояния; новая сразу пишется в него.
func (s *Server) warpAccounts(acc stateAccess) warp.Accounts {
	saved := func() state.WarpAccountsSection {
		st, err := acc.load()
		if err != nil || st.WarpAccounts == nil {
			return state.WarpAccountsSection{}
		}
		return *st.WarpAccounts
	}
	acc = s.withoutCoreCheck(acc) // регистрация в конфиг не идёт
	save := func(set func(*state.WarpAccountsSection)) error {
		return s.saveWarp(acc, func(st *state.State) error {
			if st.WarpAccounts == nil {
				st.WarpAccounts = &state.WarpAccountsSection{}
			}
			set(st.WarpAccounts)
			return nil
		})
	}
	return warp.Accounts{
		WG:     func() *warp.Account { return warp.WGFromCache(saved().WG) },
		Masque: func() *warp.MasqueAccount { return warp.MasqueFromCache(saved().Masque) },
		SaveWG: func(a *warp.Account) error {
			return save(func(sec *state.WarpAccountsSection) { sec.WG = warp.WGToCache(a) })
		},
		SaveMasque: func(a *warp.MasqueAccount) error {
			return save(func(sec *state.WarpAccountsSection) { sec.Masque = warp.MasqueToCache(a) })
		},
	}
}

// ── /warp ────────────────────────────────────────────────────────

type warpQuicReq struct {
	SNI  *string `json:"sni"`
	IP   *string `json:"ip"`
	IB   *string `json:"ib"`
	JC   *int    `json:"jc"`
	JMin *int    `json:"jmin"`
	JMax *int    `json:"jmax"`
}

type warpManualReq struct {
	Transport  *string      `json:"transport"`
	Folder     *string      `json:"folder"`
	ForceNew   *bool        `json:"forceNew"`
	LicenseKey *string      `json:"licenseKey"`
	Endpoint   *string      `json:"endpoint"`
	Obfuscate  *bool        `json:"obfuscate"`
	Preset     *string      `json:"preset"`
	QuicParams *warpQuicReq `json:"quicParams"`
	VHTTP      *string      `json:"vhttp"`
	SNI        *string      `json:"sni"`
	Idle       *string      `json:"idle_timeout"`
	KeepAlive  *string      `json:"keep_alive_period"`
}

func warpText(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

func warpRefuse(field, format string, args ...any) error {
	return &stateedit.FieldError{Field: field, Msg: fmt.Sprintf(format, args...) + ". Nothing was changed"}
}

// warpEnum — v из значений поля реестра; пусто — def.
func warpEnum(field string, v *string, scheme, path, def string) (string, error) {
	s := warpText(v)
	if s == "" {
		return def, nil
	}
	reg, err := registry.Get()
	if err != nil {
		return "", err
	}
	values := reg.FieldStrings(scheme, path)
	if !contains(values, s) {
		return "", warpRefuse(field, "%s %q is unknown: use one of %s", field, s, strings.Join(values, ", "))
	}
	return s, nil
}

// wireguard — параметры узла WireGuard: умолчания нетронутой формы, поверх них
// пресет, поверх него quicParams.
func (req *warpManualReq) wireguard() (warp.RegisterOptions, error) {
	opts := warp.RegisterOptions{
		LicenseKey: warpText(req.LicenseKey), Endpoint: warpText(req.Endpoint),
		Obfuscate: req.Obfuscate == nil || *req.Obfuscate, Quic: warp.ManualQuicParams(),
	}
	for field, sent := range map[string]bool{"vhttp": req.VHTTP != nil, "sni": req.SNI != nil, "idle_timeout": req.Idle != nil, "keep_alive_period": req.KeepAlive != nil} {
		if sent {
			note := ""
			if field == "sni" {
				note = "; the masquerade domain of WireGuard is quicParams.sni"
			}
			return opts, warpRefuse(field, "%s applies only with \"transport\": \"masque\"%s", field, note)
		}
	}
	if opts.Endpoint != "" {
		if _, err := warp.WireguardEndpoint(opts.Endpoint); err != nil {
			return opts, warpRefuse("endpoint", "endpoint must be host or host:port with a port from 1 to 65535, for example 162.159.192.1:2408; without a port it is 2408; a block from GET /warp/servers may stand for the host")
		}
	}
	if !opts.Obfuscate {
		for field, sent := range map[string]bool{"preset": req.Preset != nil, "quicParams": req.QuicParams != nil} {
			if sent {
				return opts, warpRefuse(field, "%s applies only with \"obfuscate\": true", field)
			}
		}
		return opts, nil
	}
	opts.RandomEndpoint = opts.Endpoint == ""
	if name := warpText(req.Preset); name != "" {
		var names []string
		found := false
		for _, p := range warp.ObfuscationPresets() {
			names = append(names, strconv.Quote(p.Name))
			if strings.EqualFold(p.Name, name) {
				opts.Quic, found = p.Params, true
			}
		}
		if !found {
			return opts, warpRefuse("preset", "preset %q is unknown: use one of %s", name, strings.Join(names, ", "))
		}
	}
	q := req.QuicParams
	if q == nil {
		return opts, nil
	}
	var err error
	if opts.Quic.IP, err = warpEnum("quicParams.ip", q.IP, "wireguard", "ip", opts.Quic.IP); err != nil {
		return opts, err
	}
	if opts.Quic.IB, err = warpEnum("quicParams.ib", q.IB, "wireguard", "ib", opts.Quic.IB); err != nil {
		return opts, err
	}
	if q.IB != nil && opts.Quic.IP != "quic" {
		return opts, warpRefuse("quicParams.ib", "quicParams.ib applies only with ip quic")
	}
	if q.SNI != nil {
		// Пусто — случайный из пула, как пустое поле окна.
		if opts.Quic.SNI = warpText(q.SNI); opts.Quic.SNI == "" {
			opts.Quic.SNI = warp.RandomSNI(nil)
		}
	}
	for _, f := range []struct {
		name string
		v    *int
		dst  *int
	}{{"jc", q.JC, &opts.Quic.JC}, {"jmin", q.JMin, &opts.Quic.JMin}, {"jmax", q.JMax, &opts.Quic.JMax}} {
		if f.v == nil {
			continue
		}
		if *f.v < 1 {
			return opts, warpRefuse("quicParams."+f.name, "quicParams.%s must be 1 or more", f.name)
		}
		*f.dst = *f.v
	}
	return opts, nil
}

// masque — параметры узла MASQUE; пустой SNI — первое имя для страны (warp.DefaultMasqueSNI).
func (req *warpManualReq) masque() (opts warp.MasqueOptions, err error) {
	for field, sent := range map[string]bool{
		"licenseKey": req.LicenseKey != nil, "obfuscate": req.Obfuscate != nil,
		"preset": req.Preset != nil, "quicParams": req.QuicParams != nil,
	} {
		if sent {
			return opts, warpRefuse(field, "%s applies only with \"transport\": \"wireguard\"", field)
		}
	}
	opts.SNI, opts.IdleTimeout, opts.KeepAlive = warpText(req.SNI), warpText(req.Idle), warpText(req.KeepAlive)
	opts.Endpoint = warpText(req.Endpoint)
	if _, _, err := warp.MasqueEndpoint(opts.Endpoint); err != nil {
		return opts, warpRefuse("endpoint", "endpoint must be host or host:port with a port from 1 to 65535, for example 162.159.198.2:443; without a port it is 443; a block from GET /warp/servers may stand for the host")
	}
	if opts.VHTTP, err = warpEnum("vhttp", req.VHTTP, "masque", "vhttp", warp.DefaultVHTTP()); err != nil {
		return opts, err
	}
	if opts.IdleTimeout != "" {
		if d, err := time.ParseDuration(opts.IdleTimeout); err != nil || d < 0 {
			return opts, warpRefuse("idle_timeout", "idle_timeout must be a duration such as 5m, or 0s to never put the tunnel to sleep")
		}
	}
	if opts.KeepAlive != "" {
		if opts.VHTTP == "h2" {
			return opts, warpRefuse("keep_alive_period", "keep_alive_period applies only with vhttp auto or h3")
		}
		if d, err := time.ParseDuration(opts.KeepAlive); err != nil || d == 0 {
			return opts, warpRefuse("keep_alive_period", "keep_alive_period must be a duration such as 30s, or -1s to switch it off")
		}
	}
	return opts, nil
}

func (s *Server) warpManual(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	var req warpManualReq
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	var opts warp.RegisterOptions
	var masque warp.MasqueOptions
	var err error
	transport := warpText(req.Transport)
	switch transport {
	case "", "wireguard":
		transport = "wireguard"
		opts, err = req.wireguard()
	case "masque":
		masque, err = req.masque()
	default:
		err = warpRefuse("transport", "transport %q is unknown: use wireguard or masque", transport)
	}
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	if !s.claimWarp(w) {
		return
	}
	defer s.releaseWarp()
	if !guardStateSchema(w, acc) {
		return
	}
	// Папка проверяется до похода в Cloudflare: регистрация ради отказа не нужна.
	st, err := acc.load()
	if err != nil {
		writeJSON(w, stateErrStatus(err), map[string]any{"error": err.Error()})
		return
	}
	folder := warpText(req.Folder)
	if folder != "" {
		at, err := stateedit.FolderPlace(st, folder)
		if err != nil {
			writeStateEditError(w, err)
			return
		}
		folder = st.Sources[at].ID
	}

	accounts := s.warpAccounts(acc)
	// Не контекст запроса: оборванный клиент не должен терять регистрацию,
	// которую Cloudflare уже выдал.
	var node warp.Node
	forceNew := req.ForceNew != nil && *req.ForceNew
	if transport == "masque" {
		node, err = warp.GetMasque(context.Background(), accounts, masque, forceNew)
	} else {
		node, err = warp.GetWireguard(context.Background(), accounts, opts, forceNew)
	}
	out := map[string]any{"action": "warp-add", "transport": transport, "saved_account": node.Saved}
	if !node.Saved {
		out["registration"] = regJSON(node.Report)
	}
	if err != nil {
		out["error"] = "WARP registration failed: " + err.Error()
		if !node.RegFailed {
			out["error"] = err.Error()
		}
		writeJSON(w, http.StatusBadGateway, out)
		return
	}
	if a := node.Account; a != nil {
		out["warp_plus"], out["obfuscated"] = a.WarpPlus, len(a.AWG) > 0
		out["endpoint"], out["address"] = a.Endpoint, a.ClientV4
		if node.LicenseRefused {
			out["warning"] = "Cloudflare did not accept the license key: the server is added with free WARP"
		}
	} else {
		out["endpoint"], out["address"] = net.JoinHostPort(node.Masque.Server, strconv.Itoa(node.Masque.Port)), node.Masque.ClientV4
		out["vhttp"], out["sni"] = node.Masque.VHTTP, node.Masque.SNI
		out["idle_timeout"], out["keep_alive_period"] = node.Masque.IdleTimeout, node.Masque.KeepAlive
	}
	s.changeItem(w, acc, func(st *state.State) (change, error) {
		res, err := stateedit.AddServers(st, s.editTemplate(), stateedit.AddServersRequest{Input: node.URI, Folder: folder})
		if err != nil {
			return change{}, err
		}
		if len(res.Added) != 1 {
			reason := "it was not recognized"
			if len(res.Skipped) > 0 {
				reason = res.Skipped[0].Reason
			}
			if reason == stateedit.SkipDuplicate {
				return change{}, &stateedit.ConflictError{Msg: "the same WARP server is already in the list: change endpoint or quicParams, or send forceNew. No server was added"}
			}
			return change{}, errors.New("the WARP server was not added: " + reason)
		}
		out["server"] = res.Added[0]
		return change{out: out, summary: fmt.Sprintf("servers: +1 WARP %q", res.Added[0].Tag), changed: true, status: http.StatusCreated}, nil
	})
}

// ── /warp/quick ──────────────────────────────────────────────────

func (s *Server) warpQuickRun(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	wait := maxWarpWait
	if r.URL.Query().Has("wait") {
		n, err := strconv.Atoi(r.URL.Query().Get("wait"))
		if err != nil || n < 0 || time.Duration(n)*time.Second > maxWarpWait {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "\"wait\" must be a whole number of seconds, 0..180"})
			return
		}
		wait = time.Duration(n) * time.Second
	}
	var req struct {
		Retry *string `json:"retry"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}
	transports := map[warp.Transport]bool{warp.TransportAWG: true, warp.TransportMasque: true}
	retry := warpText(req.Retry)
	switch retry {
	case "":
	case "awg":
		delete(transports, warp.TransportMasque)
	case "masque":
		delete(transports, warp.TransportAWG)
	default:
		writeStateEditError(w, warpRefuse("retry", "retry must be awg or masque, got %q", retry))
		return
	}
	if !s.claimWarp(w) {
		return
	}
	if !guardStateSchema(w, acc) {
		s.releaseWarp()
		return
	}
	if _, err := acc.load(); err != nil {
		s.releaseWarp()
		writeJSON(w, stateErrStatus(err), map[string]any{"error": err.Error()})
		return
	}
	run := s.startWarpQuick(acc, transports, retry != "")
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-run.done:
		status := http.StatusOK
		if run.q.State().VPNRunning {
			status = http.StatusConflict
		}
		writeJSON(w, status, run.json())
		return
	case <-timer.C:
	case <-r.Context().Done():
	}
	writeJSON(w, http.StatusAccepted, run.json())
}

// startWarpQuick запускает прогон; работу отпускает он сам. Повтор кладёт узел в
// папку прошлого прогона.
func (s *Server) startWarpQuick(acc stateAccess, transports map[warp.Transport]bool, retry bool) *warpRun {
	run := &warpRun{done: make(chan struct{})}
	s.warp.mu.Lock()
	defer s.warp.mu.Unlock()
	folderID := ""
	var previous *warp.QuickStart
	if retry {
		folderID = s.warp.folders[acc.owner]
		if last := s.warp.runs[acc.owner]; last != nil {
			previous = last.q
		}
	}
	noHandshake := s.warp.api.NoHandshake
	wrote := false
	accounts := s.warpAccounts(acc)
	saveWG, saveMasque := accounts.SaveWG, accounts.SaveMasque
	accounts.SaveWG = func(a *warp.Account) error { wrote = true; return saveWG(a) }
	accounts.SaveMasque = func(a *warp.MasqueAccount) error { wrote = true; return saveMasque(a) }
	run.q = warp.NewQuickStart(transports, warp.QuickDeps{
		Accounts:   accounts,
		VPNRunning: s.facade.IsRunning,
		Probe:      s.warp.api.Probe,
		Trace:      s.warp.api.Trace,
		OldCore: func() warp.QuickMiss {
			switch {
			case noHandshake != nil && noHandshake():
				return warp.MissOldCore
			case s.oldForHandshake(acc):
				return warp.MissOldMachine
			}
			return ""
		},
		HandshakeUDP: func() bool {
			if s.warp.api.HandshakeUDP == nil || !s.warp.api.HandshakeUDP() {
				return false
			}
			st, err := acc.load()
			return err == nil && (!build.TargetSpecFromState(st).IsRemote() || config.HandshakeOverUDP(stateedit.TargetCore(st), config.HandshakeAuto))
		},
		Previous: previous,
		Placed: func(tag string) bool {
			st, err := acc.load()
			return err == nil && stateedit.WarpNodePlaced(st.Sources, folderID, tag)
		},
		Add: func(nodes []warp.QuickNode) (tags []string, err error) {
			var folder stateedit.FolderView
			var added []stateedit.AddedServer
			if err := s.saveWarp(acc, func(st *state.State) (err error) {
				folder, added, tags, err = stateedit.AddWarpServers(st, s.editTemplate(), folderID, nodes)
				return err
			}); err != nil {
				return nil, err
			}
			run.mu.Lock()
			defer run.mu.Unlock()
			run.folder, run.added = &folder, added
			return tags, nil
		},
	})
	if s.warp.runs == nil {
		s.warp.runs, s.warp.folders = map[string]*warpRun{}, map[string]string{}
	}
	s.warp.runs[acc.owner] = run
	go func() {
		run.q.Run(context.Background())
		result := map[string]any{"changed": false, "config_rebuilt": false}
		run.mu.Lock()
		folder, added := run.folder, run.added
		run.mu.Unlock()
		if wrote || folder != nil {
			// Новая регистрация тоже запись: состояние изменилось, хотя серверов нет.
			s.finishStateEdit(acc, result)
			result["changed"] = true
			summary := "warp: registration saved"
			if folder != nil {
				summary = fmt.Sprintf("servers: +%d (WARP, folder %q)", len(added), folder.Name)
			}
			result["diff_summary"] = []string{summary}
		}
		run.mu.Lock()
		run.result = result
		run.mu.Unlock()
		s.warp.mu.Lock()
		if folder != nil {
			s.warp.folders[acc.owner] = folder.ID
		}
		s.warp.busy = false
		s.warp.mu.Unlock()
		close(run.done)
	}()
	return run
}

func (s *Server) lastWarpRun(acc stateAccess) *warpRun {
	s.warp.mu.Lock()
	defer s.warp.mu.Unlock()
	return s.warp.runs[acc.owner]
}

func (s *Server) warpQuickGet(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodGet) {
		return
	}
	run := s.lastWarpRun(acc)
	if run == nil {
		writeJSON(w, http.StatusOK, map[string]any{"running": false, "outcome": nil, "steps": []any{}, "transports": []any{}, "nat64": []any{}})
		return
	}
	writeJSON(w, http.StatusOK, run.json())
}

func (s *Server) warpQuickStop(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	run := s.lastWarpRun(acc)
	if run == nil || !run.q.Stop() {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "already_stopped": true})
		return
	}
	timer := time.NewTimer(warpStopWait)
	defer timer.Stop()
	select {
	case <-run.done:
	case <-timer.C:
	}
	out := run.json()
	out["already_stopped"] = false
	writeJSON(w, http.StatusOK, out)
}

// ── Ответы ───────────────────────────────────────────────────────

var warpStepLabels = map[string]string{
	warp.StepRegisterWG:     "Registering WireGuard account",
	warp.StepRegisterMasque: "Registering MASQUE account",
	warp.StepTest:           "Testing candidates",
	warp.StepNat64:          "Testing NAT64 gateways",
	warp.StepAdd:            "Adding servers",
}

var warpOutcomeTexts = map[string]string{
	warp.OutcomeReady:            "Ready",
	warp.OutcomePartlyReady:      "Partly ready: one of the two has no working server, repeat it with retry",
	warp.OutcomeNoWorkingServer:  "Not ready: no working WARP server on this network. No server was added",
	warp.OutcomeCheckNotStarted:  "Not ready: the check did not start, no server was asked, see hint. No server was added",
	warp.OutcomeCouldNotRegister: "Not ready: couldn't register with Cloudflare. Nothing was changed",
	warp.OutcomeVPNRunning:       "Not ready: turn off the VPN to check WARP servers. Nothing was changed",
	warp.OutcomeFailed:           "Not ready: a server was found, but could not be saved, see the failed step",
	warp.OutcomeStopped:          "Stopped: no server was added",
}

const warpBlockedText = "Registration is blocked on this network. WARP itself may still work: add a WARP server from another device."

// json — прогон ответом; ссылок и ключей в нём нет.
func (run *warpRun) json() map[string]any {
	finished := false
	select {
	case <-run.done:
		finished = true
	default:
	}
	st := run.q.State()
	run.mu.Lock()
	defer run.mu.Unlock()

	steps := make([]map[string]any, 0, len(st.Steps))
	bypassed := false
	for _, step := range st.Steps {
		row := map[string]any{"id": step.ID, "label": warpStepLabels[step.ID], "state": step.State}
		if step.Saved {
			row["from_cache"] = true
		}
		if step.Report.Bypassed {
			row["bypassed"], bypassed = true, true
		}
		if step.Err != "" {
			row["error"] = step.Err
		}
		if len(step.Report.Attempts) > 0 {
			row["attempt"] = regJSON(step.Report)
		}
		steps = append(steps, row)
	}
	types := map[string]string{}
	for _, a := range run.added {
		types[a.Tag] = a.Type
	}
	transports := make([]map[string]any, 0, len(st.Transports))
	for _, tr := range st.Transports {
		tested := make([]map[string]any, 0, len(tr.Tested))
		for _, p := range tr.Tested {
			row := map[string]any{"index": p.Candidate.Index, "endpoint": p.Candidate.Addr, "domain": p.Candidate.Domain, "result": "answered"}
			if p.Err != nil {
				row["result"], row["message"] = "silent", p.Err.Error()
			} else {
				row["delay_ms"] = p.Delay.Milliseconds()
			}
			tested = append(tested, row)
		}
		row := map[string]any{"name": strings.ToLower(string(tr.Transport)), "registered": tr.Registered, "tested": tested, "kept": nil}
		if tr.Kept != nil {
			row["kept"] = tr.Kept.Candidate.Index
			if tr.Tag != "" {
				row["kept_tag"], row["kept_type"] = tr.Tag, types[tr.Tag]
			}
		}
		transports = append(transports, row)
	}
	out := map[string]any{
		"ok": !st.VPNRunning, "running": !finished, "steps": steps, "transports": transports, "nat64": nat64JSON(st.Nat64), "outcome": nil,
	}
	if bypassed {
		out["bypassed"] = true
	}
	if !finished {
		return out
	}
	for k, v := range run.result {
		if k != "ok" {
			out[k] = v
		}
	}
	out["outcome"], out["outcome_text"] = st.Outcome, warpOutcomeTexts[st.Outcome]
	if st.Blocked {
		out["hint"] = warpBlockedText
	}
	if st.CoreErr != nil && st.Outcome == warp.OutcomeCheckNotStarted {
		out["hint"] = "The test core did not start: " + st.CoreErr.Error()
	}
	if run.folder != nil {
		out["folder"], out["folder_id"] = run.folder.Name, run.folder.ID
		if run.folder.Replace != "" {
			out["rule_target"] = run.folder.Replace // папка целиком — цель правила
		}
	}
	return out
}

func nat64JSON(list []warp.QuickNat64) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, r := range list {
		row := map[string]any{"name": string(r.Server), "added": r.Tag != ""}
		if r.Tag != "" {
			row["tag"], row["in_auto"] = r.Tag, r.Server.InAuto()
		}
		if t := r.Trace; t != nil {
			row["loc"], row["colo"], row["delay_ms"] = t.Loc, t.Colo, t.Delay.Milliseconds()
			if r.Gateway != "" {
				row["gateway"] = r.Gateway
			}
		}
		if r.Miss != "" {
			row["reason"] = string(r.Miss)
		}
		if r.Message != "" {
			row["message"] = r.Message
		}
		if len(r.Tried) > 0 {
			row["tried"] = r.Tried
		}
		out = append(out, row)
	}
	return out
}

// oldForHandshake — ядро машины, для которой собирают, не умеет открывать WARP через
// другой сервер, или её версия неизвестна.
func (s *Server) oldForHandshake(acc stateAccess) bool {
	st, err := acc.load()
	if err != nil || build.CoreVersionForTarget == nil {
		return false
	}
	target := build.TargetSpecFromState(st)
	return target.IsRemote() && !config.HandshakeKnownToCore(build.CoreVersionForTarget(target))
}

// ── /warp/servers ────────────────────────────────────────────────

func warpOptionJSON(o warp.ServerOption) map[string]any {
	row := map[string]any{"server": o.Host}
	if o.Recommended {
		row["recommended"] = true
	}
	if o.Block {
		row = map[string]any{"block": o.Host}
	}
	if o.IPv6 {
		row["needs_ipv6"] = true
	}
	if o.ZeroTrust {
		row["zero_trust"] = true
	}
	if len(o.HTTP) > 0 {
		row["http"] = o.HTTP
		if !o.ZeroTrust { // с handshake detour не проверяли
			row["handshake_detour"] = o.Handshake
		}
		if o.HandshakeUDPOnly {
			row["handshake_detour_udp_only"] = true
		}
	}
	if g := o.Gateway; g != nil {
		row["nat64"], row["country"], row["needs_ipv6"] = g.Name, g.Country, true
	}
	return row
}

func warpListsJSON(l warp.ServerLists) map[string]any {
	direct, gateways := []map[string]any{}, []map[string]any{}
	for _, o := range l.Direct() {
		direct = append(direct, warpOptionJSON(o))
	}
	nat64Ports := []int{}
	for _, o := range l.Gateways() {
		gateways = append(gateways, warpOptionJSON(o))
		nat64Ports = l.Ports(o.Host)
	}
	out := map[string]any{"direct": direct, "nat64_list": gateways, "ports": l.Ports(""), "nat64_ports": nat64Ports}
	if more := l.FallbackPorts(""); len(more) > 0 {
		out["fallback_ports"] = more
	}
	blocks := []map[string]any{}
	for _, o := range l.Blocks() {
		blocks = append(blocks, warpOptionJSON(o))
	}
	out["blocks"] = blocks
	out["site_names"] = warp.SNIPool
	if l.Masque {
		out["reliable_ports"], out["site_names"] = l.ReliablePorts(""), warp.MasqueSNINames()
	}
	return out
}

// networkHasIPv6 — IPv6 в сети этого компьютера; тест подставляет своё.
var networkHasIPv6 = platform.NetworkHasIPv6

func (s *Server) warpServers(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodGet) {
		return
	}
	st, err := acc.load()
	if err != nil {
		writeJSON(w, stateErrStatus(err), map[string]any{"error": err.Error()})
		return
	}
	// О сети удалённой машины этот компьютер не знает.
	machine := build.TargetSpecFromState(st).IsRemote()
	core := stateedit.TargetCore(st)
	out := map[string]any{"network_ipv6": nil}
	if !machine {
		out["network_ipv6"] = networkHasIPv6()
	}
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	if tag == "" {
		out["wireguard"], out["masque"] = warpListsJSON(warp.ServerLists{}), warpListsJSON(config.WarpServer{Masque: true}.Lists(core))
		writeJSON(w, http.StatusOK, out)
		return
	}
	at, hint, err := stateedit.WarpServerFacts(st, tag, r.URL.Query().Get("folder"), machine, networkHasIPv6)
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	for k, v := range warpListsJSON(at.Lists(core)) {
		out[k] = v
	}
	out["tag"], out["server"], out["port"], out["nat64"] = tag, at.Host, at.Port, nil
	if at.Masque {
		out["vhttp"], out[config.HandshakeModeField] = at.HTTP, at.HandshakeMode
	}
	if g := warp.Nat64Of(at.Host); g != nil {
		out["nat64"] = g.Name
	}
	if text := stateedit.WarpNoIPv6(st, tag, r.URL.Query().Get("folder"), machine, networkHasIPv6); text != "" {
		out["ipv6_warning"] = text
	}
	if hint != nil {
		row := map[string]any{"kind": string(hint.Kind), "text": hint.Text(), "warning": hint.Warning()}
		if hint.Bridge != nil {
			row["use_as_detour"] = hint.Bridge
		}
		out["detour_hint"] = row
	}
	writeJSON(w, http.StatusOK, out)
}

func regJSON(rep warp.RegReport) map[string]any {
	attempts, final := make([]map[string]any, 0, len(rep.Attempts)), ""
	for _, a := range rep.Attempts {
		mode := "normal"
		if a.Split {
			mode = "split"
		}
		row := map[string]any{"host": a.Host, "mode": mode, "ok": a.OK(), "ms": a.Duration.Milliseconds()}
		if a.Addr != "" {
			row["address"] = a.Addr
		}
		if a.OK() {
			final = a.Host
		} else {
			row["stage"], row["error"] = a.Stage, a.Err
		}
		attempts = append(attempts, row)
	}
	return map[string]any{"ok": final != "", "final_host": final, "bypassed": rep.Bypassed, "attempts": attempts}
}

func handleWarpLastAttempt(w http.ResponseWriter, r *http.Request) {
	if !methodAllowed(w, r, http.MethodGet) {
		return
	}
	a := warp.LastAttempt()
	if a == nil {
		writeJSON(w, http.StatusOK, map[string]any{"attempt": nil})
		return
	}
	out := regJSON(a.Report)
	out["kind"] = a.Kind
	out["started_at"], out["finished_at"] = a.StartedAt.UTC().Format(time.RFC3339), a.FinishedAt.UTC().Format(time.RFC3339)
	writeJSON(w, http.StatusOK, map[string]any{"attempt": out})
}
