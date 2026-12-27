package warp

// quickrun.go — ход быстрого старта (SPEC 191): регистрации, проверка
// кандидатов, добавление узлов. Один на вкладку Auto окна «Get WARP» и на Debug
// API: окно рисует шаги, API отдаёт их ответом. Исхода «ничего не произошло»
// нет: каждый сорвавшийся шаг назван.

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"singbox-launcher/internal/debuglog"
)

// QuickStartTimeout — срок всего прогона.
const QuickStartTimeout = 6 * time.Minute

// Шаги прогона; имена общие с L×Box.
const (
	StepRegisterWG     = "registerWireguard"
	StepRegisterMasque = "registerMasque"
	StepTest           = "testCandidates"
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
}

// QuickState — снимок прогона.
type QuickState struct {
	Running    bool
	Steps      []QuickStep
	Transports []QuickTransport // AWG, MASQUE
	Outcome    string           // пусто, пока прогон идёт
	Added      bool
	Stopped    bool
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
	// Add кладёт оставленные узлы, все сразу; порядок — как в Transports.
	Add func(uris []string) error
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
	return &QuickStart{deps: deps, transports: transports, state: QuickState{
		Running: true,
		Steps: []QuickStep{
			{ID: StepRegisterWG, State: reg(TransportAWG)},
			{ID: StepRegisterMasque, State: reg(TransportMasque)},
			{ID: StepTest, State: StepPending},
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

	// Этап 3 — добавление оставленных узлов; остановлено — не добавляется ничего.
	var uris []string
	for _, win := range []*ProbeResult{awgWin, masqueWin} {
		if win != nil {
			uris = append(uris, win.Candidate.URI)
		}
	}
	if q.State().Stopped {
		uris = nil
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
	if len(uris) == 0 {
		q.set(StepAdd, StepSkipped)
	} else {
		q.set(StepAdd, StepRunning)
		if err := q.deps.Add(uris); err != nil {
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
