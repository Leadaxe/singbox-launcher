package warp

// quickrun.go — ход быстрого старта (SPEC 191): регистрации, проверка
// кандидатов, добавление узлов. Один на вкладку Auto окна «Get WARP» и на Debug
// API: окно рисует шаги, API отдаёт их ответом. Исхода «ничего не произошло»
// нет: каждый сорвавшийся шаг назван.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"singbox-launcher/internal/debuglog"
)

// QuickStartTimeout — срок всего прогона.
const QuickStartTimeout = 9 * time.Minute

// Шаги прогона; имена общие с L×Box.
const (
	StepRegisterWG     = "registerWireguard"
	StepRegisterMasque = "registerMasque"
	StepTest           = "testCandidates"
	StepNat64          = "testNat64"
	StepAdd            = "addServers"
)

// Состояния шага.
const (
	StepPending = "pending"
	StepRunning = "running"
	StepDone    = "done"
	StepFailed  = "failed"
	StepSkipped = "skipped"
)

// Исходы прогона; имена общие с L×Box, stopped — остановил человек.
const (
	OutcomeReady            = "ready"
	OutcomePartlyReady      = "partly_ready"
	OutcomeNoWorkingServer  = "no_working_server"
	OutcomeCheckNotStarted  = "check_not_started" // пробное ядро не запустилось ни разу
	OutcomeCouldNotRegister = "could_not_register"
	OutcomeVPNRunning       = "vpn_running"
	OutcomeFailed           = "failed"
	OutcomeStopped          = "stopped"
)

// QuickStep — один шаг.
type QuickStep struct {
	ID    string
	State string
	// Saved — регистрация взята сохранённая.
	Saved bool
	// Report — попытки регистрации по хостам.
	Report RegReport
	// Err — причина сбоя; ссылок и ключей в ней нет.
	Err string
}

// QuickTransport — один транспорт: что пробовали и что осталось.
type QuickTransport struct {
	Transport  Transport
	Registered bool
	Tested     []ProbeResult
	Kept       *ProbeResult
	Tag        string // имя оставленного в папке
}

// QuickState — снимок прогона.
type QuickState struct {
	Running    bool
	Steps      []QuickStep
	Transports []QuickTransport // AWG, MASQUE
	// Nat64 — серверы через шлюз: добавленные и почему нет остальных.
	Nat64   []QuickNat64
	Outcome string // пусто, пока прогон идёт
	Added   bool
	Stopped bool
	// Missing — транспорты без узла: их чинит повтор.
	Missing map[Transport]bool
	// VPNRunning, NotRegistered — почему до проверки не дошло; остановка их не
	// перекрывает, в отличие от Outcome. Blocked — сеть режет саму регистрацию.
	VPNRunning, NotRegistered, Blocked bool
	// CoreErr — почему не запустилось пробное ядро; есть только у
	// OutcomeCheckNotStarted.
	CoreErr error
}

// QuickDeps — всё, что у окна и у API своё.
type QuickDeps struct {
	Accounts Accounts
	// VPNRunning — включён ли VPN: тогда проба ушла бы в его туннель.
	VPNRunning func() bool
	Probe      func(ctx context.Context, uri string) (time.Duration, error)
	// Trace — страна и узел Cloudflare на выходе узлов, которые идут друг через
	// друга; nil — серверов через шлюз NAT64 в прогоне нет.
	Trace TraceFunc
	// OldCore — MissOldCore или MissOldMachine: ядро этого компьютера или машины, для
	// которой собирают, не умеет открывать туннель через другой сервер
	// (handshake_detour); "" или nil — умеют.
	OldCore func() QuickMiss
	// HandshakeUDP — то же ядро открывает его и по UDP того сервера; nil — нет.
	HandshakeUDP func() bool
	// Add кладёт узлы, все сразу, и отдаёт их имена в папке по порядку; "" — узел не
	// лёг: того, через кого он идёт, в папке уже нет.
	Add func(nodes []QuickNode) ([]string, error)
	// Placed — лежит ли ещё в папке прошлого прогона узел с таким именем.
	Placed func(tag string) bool
	// Previous — прошлый прогон, который этот повторяет: его серверы нужны тем, что
	// идут через них.
	Previous *QuickStart
	// OnStep — шаг изменился; звать из неё методы QuickStart нельзя. Может быть nil.
	OnStep func(QuickStep, QuickState)
}

// QuickStart — один прогон.
type QuickStart struct {
	deps       QuickDeps
	transports map[Transport]bool

	// emit держит порядок событий: два транспорта проверяются параллельно.
	emit   sync.Mutex
	mu     sync.Mutex
	state  QuickState
	cancel context.CancelFunc
	// built — работающие серверы, которые лежат в папке: этого прогона и прошлого.
	built map[QuickServer]*quickBuilt
}

var quickRuns int32

// QuickStartRunning — идёт ли хоть один прогон. Два сразу мешают друг другу:
// ключ аккаунта один, а сервер держит на ключ одну сессию.
func QuickStartRunning() bool { return atomic.LoadInt32(&quickRuns) > 0 }

// NewQuickStart — прогон по выбранным транспортам.
func NewQuickStart(transports map[Transport]bool, deps QuickDeps) *QuickStart {
	reg := func(t Transport) string {
		if transports[t] {
			return StepPending
		}
		return StepSkipped
	}
	built := map[QuickServer]*quickBuilt{}
	if deps.Previous != nil {
		for s, b := range deps.Previous.built {
			built[s] = b
		}
	}
	return &QuickStart{deps: deps, transports: transports, built: built, state: QuickState{
		Running: true,
		Steps: []QuickStep{
			{ID: StepRegisterWG, State: reg(TransportAWG)},
			{ID: StepRegisterMasque, State: reg(TransportMasque)},
			{ID: StepTest, State: StepPending},
			{ID: StepNat64, State: StepPending},
			{ID: StepAdd, State: StepPending},
		},
		Transports: []QuickTransport{{Transport: TransportAWG}, {Transport: TransportMasque}},
	}}
}

// State — снимок прогона.
func (q *QuickStart) State() QuickState {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.snapshot()
}

// snapshot — копия под mu; Tested только растёт, поэтому копии хватает среза.
func (q *QuickStart) snapshot() QuickState {
	st := q.state
	st.Steps = append([]QuickStep(nil), st.Steps...)
	st.Transports = append([]QuickTransport(nil), st.Transports...)
	st.Nat64 = append([]QuickNat64(nil), st.Nat64...)
	return st
}

// Stop обрывает прогон: найденное к этому моменту не добавляется, новые
// регистрации остаются. false — он уже закончился.
func (q *QuickStart) Stop() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.state.Running {
		return false
	}
	q.state.Stopped = true
	if q.cancel != nil {
		q.cancel()
	}
	return true
}

// change правит снимок и сообщает о шаге id.
func (q *QuickStart) change(id string, edit func(step *QuickStep, st *QuickState)) {
	q.emit.Lock()
	defer q.emit.Unlock()
	q.mu.Lock()
	var step QuickStep
	for i := range q.state.Steps {
		if s := &q.state.Steps[i]; s.ID == id {
			edit(s, &q.state)
			step = *s
		}
	}
	st := q.snapshot()
	q.mu.Unlock()
	if q.deps.OnStep != nil {
		q.deps.OnStep(step, st)
	}
}

func (q *QuickStart) set(id, state string) {
	q.change(id, func(s *QuickStep, _ *QuickState) { s.State = state })
}

func (q *QuickStart) transport(st *QuickState, t Transport) *QuickTransport {
	for i := range st.Transports {
		if st.Transports[i].Transport == t {
			return &st.Transports[i]
		}
	}
	return nil
}

// Run выполняет прогон и возвращает его итог.
func (q *QuickStart) Run(ctx context.Context) QuickState {
	atomic.AddInt32(&quickRuns, 1)
	defer atomic.AddInt32(&quickRuns, -1)
	ctx, cancel := context.WithTimeout(ctx, QuickStartTimeout)
	defer cancel()
	q.mu.Lock()
	q.cancel = cancel
	stopped := q.state.Stopped
	q.mu.Unlock()
	if stopped {
		cancel()
	}

	if q.deps.VPNRunning() {
		return q.finish(OutcomeVPNRunning, q.transports, false)
	}

	// Этап 1 — регистрации (сохранённые переиспользуются, P20).
	var wg *Account
	var masque *MasqueAccount
	wgFailed, wgBlocked := q.register(StepRegisterWG, TransportAWG, func() (RegReport, bool, error) {
		if wg = q.deps.Accounts.WG(); wg != nil {
			return RegReport{}, true, nil
		}
		acc, rep, err := registerWG(ctx, RegisterOptions{Obfuscate: true, Quic: DefaultQuicParams()})
		if err == nil {
			err = q.deps.Accounts.SaveWG(acc)
		}
		if err == nil {
			wg = acc
		}
		return rep, false, err
	})
	masqueFailed, masqueBlocked := q.register(StepRegisterMasque, TransportMasque, func() (RegReport, bool, error) {
		if masque = q.deps.Accounts.Masque(); masque != nil {
			return RegReport{}, true, nil
		}
		acc, rep, err := registerMasque(ctx, "auto", "")
		if err == nil {
			err = q.deps.Accounts.SaveMasque(acc)
		}
		if err == nil {
			masque = acc
		}
		return rep, false, err
	})
	if wg == nil && masque == nil {
		q.set(StepTest, StepSkipped)
		q.set(StepNat64, StepSkipped)
		q.set(StepAdd, StepSkipped)
		return q.finish(OutcomeCouldNotRegister,
			map[Transport]bool{TransportAWG: wgFailed, TransportMasque: masqueFailed},
			(wgBlocked || !wgFailed) && (masqueBlocked || !masqueFailed))
	}

	// Этап 2 — кандидаты.
	q.set(StepTest, StepRunning)
	var awgCands, masqueCands []Candidate
	if wg != nil {
		awgCands, _ = AWGCandidates(wg, nil)
	}
	if masque != nil {
		masqueCands, _ = MasqueCandidates(masque, nil)
	}
	awgWin, masqueWin, _, _ := ParallelFind(ctx, awgCands, masqueCands, q.deps.Probe, func(t Transport, r ProbeResult) {
		if r.Err != nil {
			debuglog.InfoLog("warp quick start: %s #%d %s %s: %v", t, r.Candidate.Index, r.Candidate.Addr, r.Candidate.Domain, r.Err)
		} else {
			debuglog.InfoLog("warp quick start: %s #%d %s %s: %d ms", t, r.Candidate.Index, r.Candidate.Addr, r.Candidate.Domain, r.Delay.Milliseconds())
		}
		q.change(StepTest, func(_ *QuickStep, st *QuickState) {
			tr := q.transport(st, t)
			tr.Tested = append(tr.Tested, r)
		})
	})
	q.change(StepTest, func(s *QuickStep, st *QuickState) {
		s.State = StepDone
		q.transport(st, TransportAWG).Kept = awgWin
		q.transport(st, TransportMasque).Kept = masqueWin
	})

	// Этап 3 — серверы через шлюз: без них первые два — всё равно успех.
	adding := map[QuickServer]*quickBuilt{}
	for t, win := range map[Transport]*ProbeResult{TransportAWG: awgWin, TransportMasque: masqueWin} {
		if win != nil {
			server, uri := directServer(t), win.Candidate.URI
			adding[server] = &quickBuilt{server: server, uri: func(name string) (string, error) { return renamed(uri, name) }}
		}
	}
	q.findNat64(ctx, adding, masqueWin)

	// Этап 4 — добавление; остановлено — не добавляется ничего.
	if q.State().Stopped {
		adding = nil
	}
	added, outcome := false, OutcomeNoWorkingServer
	var tested []ProbeResult
	for _, tr := range q.State().Transports {
		tested = append(tested, tr.Tested...)
	}
	if err := ProbesNotStarted(tested); err != nil {
		outcome = OutcomeCheckNotStarted
		q.mu.Lock()
		q.state.CoreErr = err
		q.mu.Unlock()
	}
	if len(adding) == 0 {
		q.set(StepAdd, StepSkipped)
	} else {
		q.set(StepAdd, StepRunning)
		if err := q.add(adding); err != nil {
			outcome = OutcomeFailed
			q.change(StepAdd, func(s *QuickStep, _ *QuickState) { s.State, s.Err = StepFailed, err.Error() })
		} else {
			added = true
			q.change(StepAdd, func(s *QuickStep, st *QuickState) { s.State, st.Added = StepDone, true })
		}
	}
	missing := map[Transport]bool{
		TransportAWG:    q.transports[TransportAWG] && (awgWin == nil || !added),
		TransportMasque: q.transports[TransportMasque] && (masqueWin == nil || !added),
	}
	if added {
		outcome = OutcomeReady
		if missing[TransportAWG] || missing[TransportMasque] {
			outcome = OutcomePartlyReady
		}
	}
	return q.finish(outcome, missing, false)
}

// register — один шаг регистрации; failed — она нужна была и не вышла, blocked —
// сеть режет именно её.
func (q *QuickStart) register(id string, t Transport, get func() (rep RegReport, saved bool, err error)) (failed, blocked bool) {
	if !q.transports[t] {
		return false, false
	}
	q.set(id, StepRunning)
	rep, saved, err := get()
	q.change(id, func(s *QuickStep, st *QuickState) {
		s.State, s.Saved, s.Report = StepDone, saved, rep
		if err != nil {
			s.State, s.Err = StepFailed, err.Error()
			return
		}
		q.transport(st, t).Registered = true
	})
	return err != nil, err != nil && rep.AllTLS
}

func (q *QuickStart) finish(outcome string, missing map[Transport]bool, blocked bool) QuickState {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.state.VPNRunning, q.state.NotRegistered = outcome == OutcomeVPNRunning, outcome == OutcomeCouldNotRegister
	if q.state.Stopped && !q.state.Added {
		outcome = OutcomeStopped
	}
	q.state.Running, q.cancel = false, nil
	q.state.Outcome, q.state.Blocked = outcome, blocked
	q.state.Missing = map[Transport]bool{}
	for t, no := range missing {
		if no {
			q.state.Missing[t] = true
		}
	}
	return q.snapshot()
}

// renamed — ссылка узла под именем name.
func renamed(uri, name string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil {
		return "", errors.New("warp: the link of the server did not parse") // в ссылке ключ
	}
	return withName(u, name), nil
}

// findNat64 дополняет adding серверами через шлюз.
func (q *QuickStart) findNat64(ctx context.Context, adding map[QuickServer]*quickBuilt, masqueWin *ProbeResult) {
	if q.deps.Trace == nil || len(adding) == 0 || len(nat64.Gateways) == 0 || ctx.Err() != nil {
		q.set(StepNat64, StepSkipped)
		return
	}
	q.set(StepNat64, StepRunning)
	have := map[QuickServer]*quickBuilt{}
	for server, b := range q.built {
		if q.deps.Placed == nil || q.deps.Placed(b.tag) {
			have[server] = b
		}
	}
	for server, b := range adding {
		have[server] = b
	}
	s := &nat64Search{
		wg: q.deps.Accounts.WG(), masque: q.deps.Accounts.Masque(), have: have, trace: q.deps.Trace,
		masqueHost: quickStart.Masque.Host,
		onResult: func(r QuickNat64) {
			said := string(r.Miss)
			if r.Trace != nil {
				said = fmt.Sprintf("%s %s %s, %d ms", r.Gateway, r.Trace.Loc, r.Trace.Colo, r.Trace.Delay.Milliseconds())
			}
			debuglog.InfoLog("warp quick start: %s: %s %s [%s]", r.Server, said, r.Message, strings.Join(r.Tried, "; "))
			q.change(StepNat64, func(_ *QuickStep, st *QuickState) { st.Nat64 = append(st.Nat64, r) })
		},
	}
	if q.deps.OldCore != nil {
		s.oldCore = q.deps.OldCore()
	}
	if first, _ := quickMasqueSNI(); len(first) > 0 {
		s.masqueSNI = first[0]
	}
	if masqueWin != nil {
		s.masqueSNI = masqueWin.Candidate.Domain
		lists := ServerLists{Masque: true, HandshakeUDP: q.deps.HandshakeUDP != nil && q.deps.HandshakeUDP()}
		if host, _, err := splitHostPort(masqueWin.Candidate.Addr); err == nil {
			if works, _ := lists.handshakeWorks(MasqueHTTPOf(host)); works {
				s.masqueHost = host
			}
		}
	}
	for server, b := range s.run(ctx) {
		adding[server] = b
	}
	q.set(StepNat64, StepDone)
}

// add кладёт серверы в папку и запоминает, под какими именами они легли.
func (q *QuickStart) add(adding map[QuickServer]*quickBuilt) error {
	link := func(server QuickServer) string {
		if b := adding[server]; b != nil {
			return b.name()
		}
		if b := q.built[server]; b != nil {
			return b.tag
		}
		return ""
	}
	var list []*quickBuilt
	var nodes []QuickNode
	for _, server := range quickFolderOrder {
		b := adding[server]
		if b == nil {
			continue
		}
		uri, err := b.uri(b.name())
		if err != nil {
			return err
		}
		list = append(list, b)
		nodes = append(nodes, QuickNode{Name: b.name(), URI: uri, Detour: link(b.detour), Handshake: link(b.handshake), InAuto: server.InAuto()})
	}
	tags, err := q.deps.Add(nodes)
	if err != nil {
		return err
	}
	placed := map[QuickServer]string{}
	for i, b := range list {
		if i < len(tags) && tags[i] != "" {
			b.tag = tags[i]
			q.built[b.server] = b
			placed[b.server] = b.tag
		}
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for i := range q.state.Transports {
		q.state.Transports[i].Tag = placed[directServer(q.state.Transports[i].Transport)]
	}
	for i := range q.state.Nat64 {
		if r := &q.state.Nat64[i]; r.Trace != nil {
			if r.Tag = placed[r.Server]; r.Tag == "" {
				r.Trace, r.Miss = nil, MissLink
			}
		}
	}
	return nil
}
