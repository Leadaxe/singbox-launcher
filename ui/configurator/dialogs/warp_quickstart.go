package dialogs

// warp_quickstart.go — вкладка Auto мастера «Get WARP» (SPEC 191): без полей,
// одно нажатие — регистрация WireGuard и MASQUE, до 15 кандидатов на транспорт,
// от каждого транспорта остаётся первый ответивший узел; узлы ложатся в новую
// папку WARP; к ним — до трёх серверов через шлюз NAT64. Исхода «ничего не произошло» нет: каждый сорвавшийся
// шаг назван, у регистрации — строки по хостам со стадией. Сам ход —
// warp.QuickStart, общий с Debug API; здесь только его вид.

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/warp"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	warpTermsText          = "By using WARP you agree to the Cloudflare terms."
	warpQuickIntroText     = "One press: registers free WARP, checks addresses and keeps one working AmneziaWG and one MASQUE server in a WARP folder with automatic selection, plus up to three servers with another exit country."
	warpRegBlockedText     = "Registration is blocked on this network. WARP itself may still work — add a WARP server from another device."
	warpNoServerHintText   = "Try another network, or add your own servers."
	warpStopConfirmText    = "Checking stops and nothing is added. Accounts already registered stay saved."
	warpNotReadyNoServer   = "Not ready: no working WARP server on this network"
	warpNotReadyNotStarted = "Not ready: the check did not start"
	warpNotReadyRegister   = "Not ready: couldn't register with Cloudflare"
	warpSaveHintText       = "Save the configuration to use the new servers."
	warpTurnOffVPNHintText = "Turn off the VPN to check WARP servers."
)

// WarpQuickStartAddFunc кладёт узлы в папку WARP (folderID "" — новая папка) и
// возвращает её ID и имена узлов в ней по порядку. Вызывается в главном потоке Fyne.
type WarpQuickStartAddFunc func(folderID string, nodes []warp.QuickNode) (id string, tags []string, err error)

// warpTermsLine — строка про условия Cloudflare со ссылкой, одной строкой.
func warpTermsLine() fyne.CanvasObject {
	u, _ := url.Parse(warp.TermsURL)
	link := widget.NewHyperlink(locale.T(warpTermsText), u)
	link.Truncation = fyne.TextTruncateEllipsis
	return link
}

type warpStepRow struct {
	icon *fynewidget.Icon
	// spin — крутилка на месте значка, пока шаг идёт: проверка адресов
	// длится десятки секунд, и неподвижный значок выглядел как зависание
	// (владелец 21.12.2026: «тут прелоадер нужен»).
	spin   *widget.Activity
	title  *widget.Label
	name   string
	detail *fynewidget.Label
	box    *fyne.Container
}

func newWarpStepRow(title string) *warpStepRow {
	r := &warpStepRow{
		icon:   fynewidget.NewIcon(theme.RadioButtonIcon()),
		title:  widget.NewLabel(title),
		name:   title,
		detail: fynewidget.NewLabel(""),
		spin:   widget.NewActivity(),
	}
	r.spin.Hide()
	r.detail.Wrapping = fyne.TextWrapWord
	r.detail.Importance = widget.LowImportance
	r.detail.Hide()
	r.box = container.NewVBox(container.NewBorder(nil, nil, container.NewStack(r.icon, r.spin), nil, r.title), r.detail)
	return r
}

func (r *warpStepRow) set(state string, detail string, imp widget.Importance) {
	if state == "running" {
		r.icon.Hide()
		r.spin.Show()
		r.spin.Start()
	} else {
		r.spin.Stop()
		r.spin.Hide()
		r.icon.Show()
	}
	switch state {
	case "running":
	case "done":
		r.icon.SetResource(theme.ConfirmIcon())
	case "failed":
		r.icon.SetResource(theme.ErrorIcon())
	case "skipped":
		r.icon.SetResource(theme.ContentRemoveIcon())
	default:
		r.icon.SetResource(theme.RadioButtonIcon())
	}
	// Короткая пометка сделанного шага стоит в его строке: место нужно итогу.
	r.title.SetText(r.name)
	if state == warp.StepDone && detail != "" {
		r.title.SetText(r.name + " " + detail)
		detail = ""
	}
	if detail == "" {
		r.detail.Hide()
	} else {
		r.detail.SetText(detail)
		r.detail.Importance = imp
		r.detail.Show()
		r.detail.Refresh()
	}
}

// warpQuickStartTab — состояние вкладки Auto одного окна.
type warpQuickStartTab struct {
	presenter *wizardpresentation.WizardPresenter
	ac        *core.AppController
	onAdd     WarpQuickStartAddFunc
	// onBusy — блокировка вкладок и закрытия окна на время прогона.
	onBusy func(bool)
	onOK   func()

	regWG, regMasque, testing, gateways, adding *warpStepRow
	awgLine, masqueLine, nat64Line              *widget.Label
	intro                                       *widget.Label
	result, hint                                *widget.Label
	startBtn, retryBtn, okBtn                   *widget.Button
	content                                     fyne.CanvasObject
	// win — окно WARP: родитель вопроса об остановке.
	win fyne.Window

	mu       sync.Mutex
	running  bool
	folderID string
	// current — текущий прогон; closeAfter — после остановки закрыть окно
	// (остановка с крестика).
	current    *warp.QuickStart
	closeAfter bool
	// missing — транспорты без узла после прогона: их чинит Try again.
	missing map[warp.Transport]bool
}

func newWarpQuickStartTab(presenter *wizardpresentation.WizardPresenter, onAdd WarpQuickStartAddFunc, onBusy func(bool), onOK func()) *warpQuickStartTab {
	t := &warpQuickStartTab{
		presenter:  presenter,
		ac:         presenter.Controller(),
		onAdd:      onAdd,
		onBusy:     onBusy,
		onOK:       onOK,
		regWG:      newWarpStepRow(locale.T("Registering WireGuard account")),
		regMasque:  newWarpStepRow(locale.T("Registering MASQUE account")),
		testing:    newWarpStepRow(locale.T("Testing candidates")),
		gateways:   newWarpStepRow(locale.T("Testing NAT64 gateways")),
		adding:     newWarpStepRow(locale.T("Adding servers")),
		awgLine:    widget.NewLabel(""),
		masqueLine: widget.NewLabel(""),
		nat64Line:  widget.NewLabel(""),
		result:     widget.NewLabel(""),
		hint:       widget.NewLabel(""),
	}
	for _, l := range []*widget.Label{t.awgLine, t.masqueLine, t.nat64Line, t.hint} {
		l.Wrapping = fyne.TextWrapWord
		l.Hide()
	}
	t.result.TextStyle = uitheme.Heading
	t.result.Wrapping = fyne.TextWrapWord
	t.result.Hide()

	t.intro = widget.NewLabel(locale.T(warpQuickIntroText))
	t.intro.Wrapping = fyne.TextWrapWord

	t.startBtn = widget.NewButtonWithIcon(locale.T("Get WARP"), theme.MediaPlayIcon(), func() {
		t.run(map[warp.Transport]bool{warp.TransportAWG: true, warp.TransportMasque: true})
	})
	t.startBtn.Importance = widget.HighImportance
	t.retryBtn = widget.NewButtonWithIcon(locale.T("Try again"), theme.ViewRefreshIcon(), func() {
		t.mu.Lock()
		missing := t.missing
		t.mu.Unlock()
		t.run(missing)
	})
	t.retryBtn.Hide()
	t.okBtn = widget.NewButton(locale.T("OK"), func() {
		if t.onOK != nil {
			t.onOK()
		}
	})
	t.okBtn.Hide()

	steps := container.NewVBox(
		warpTermsLine(),
		t.intro,
		widget.NewSeparator(),
		t.regWG.box, t.regMasque.box, t.testing.box, t.gateways.box, t.adding.box,
		t.awgLine, t.masqueLine, t.nat64Line,
	)
	// Итог и кнопки под прокруткой: при длинном списке они видны сразу.
	bottom := container.NewVBox(widget.NewSeparator(), t.result, t.hint, container.NewHBox(t.startBtn, t.retryBtn, t.okBtn))
	t.content = container.NewBorder(nil, bottom, nil, nil,
		container.NewVScroll(container.NewBorder(nil, nil, nil, components.NewScrollGutter(), steps)))
	return t
}

func (t *warpQuickStartTab) resetView(transports map[warp.Transport]bool) {
	if transports[warp.TransportAWG] {
		t.regWG.set("", "", widget.LowImportance)
	} else {
		t.regWG.set("skipped", "", widget.LowImportance)
	}
	if transports[warp.TransportMasque] {
		t.regMasque.set("", "", widget.LowImportance)
	} else {
		t.regMasque.set("skipped", "", widget.LowImportance)
	}
	t.testing.set("", "", widget.LowImportance)
	t.gateways.set("", "", widget.LowImportance)
	t.adding.set("", "", widget.LowImportance)
	t.nat64Line.Hide()
	t.result.Hide()
	t.hint.Hide()
	if transports[warp.TransportAWG] {
		t.awgLine.Hide()
	}
	if transports[warp.TransportMasque] {
		t.masqueLine.Hide()
	}
}

// run — прогон по выбранным транспортам (первый запуск — оба, Try again —
// только те, что остались без узла).
func (t *warpQuickStartTab) run(transports map[warp.Transport]bool) {
	t.mu.Lock()
	if t.running || len(transports) == 0 {
		t.mu.Unlock()
		return
	}
	t.running = true
	t.closeAfter = false
	q := t.newRun(transports)
	t.current = q
	t.mu.Unlock()

	t.startBtn.Hide()
	t.intro.Hide() // место — шагам и итогу
	t.retryBtn.Hide()
	t.okBtn.Hide()
	t.resetView(transports)
	if t.onBusy != nil {
		t.onBusy(true)
	}
	go func() { t.finish(q.Run(context.Background())) }()
}

func (t *warpQuickStartTab) ui(f func()) { fyne.Do(f) }

// isRunning — прогон идёт (крестик окна спрашивает, а не закрывает).
func (t *warpQuickStartTab) isRunning() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.running
}

// confirmStop — крестик окна во время прогона: спрашивает «точно
// остановить?» и обрывает прогон; отдельной кнопки нет (владелец 21.12.2026:
// «без кнопки отдельной — крестик!»). Найденные
// к этому моменту адреса не добавляются: узлы ложатся целиком или никак.
// closeAfter — после остановки закрыть окно (вопрос задан крестиком).
func (t *warpQuickStartTab) confirmStop(closeAfter bool) {
	if !t.isRunning() {
		return
	}
	text := widget.NewLabel(locale.T(warpStopConfirmText))
	text.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustomConfirm(locale.T("Stop getting WARP?"), locale.T("Stop"), locale.T("Keep going"), text, func(stop bool) {
		if stop {
			t.stop(closeAfter)
		}
	}, t.win)
	d.Resize(fyne.NewSize(420, 180))
	d.Show()
}

func (t *warpQuickStartTab) stop(closeAfter bool) {
	t.mu.Lock()
	if !t.running {
		t.mu.Unlock()
		return
	}
	if closeAfter {
		t.closeAfter = true
	}
	q := t.current
	t.mu.Unlock()
	q.Stop()
}

// newRun — прогон с тем, что у окна своё: регистрации черновика, проба
// временным ядром, папка черновика.
func (t *warpQuickStartTab) newRun(transports map[warp.Transport]bool) *warp.QuickStart {
	return warp.NewQuickStart(transports, warp.QuickDeps{
		Previous: t.current,
		Trace: func(ctx context.Context, nodes []warp.TraceNode, targets []int) (map[int]warp.Trace, error) {
			return t.ac.TraceWARP(ctx, nodes, targets)
		},
		OldCore: t.oldForHandshake,
		HandshakeUDP: func() bool {
			ok := t.ac.WARPHandshakeOverUDP()
			t.presenter.InUI(func() {
				if m := t.presenter.Model(); m != nil && m.Target.IsRemote() {
					ok = ok && config.HandshakeOverUDP(wizardbusiness.TargetCore(m), config.HandshakeAuto)
				}
			})
			return ok
		},
		Placed: func(tag string) (placed bool) {
			t.mu.Lock()
			fid := t.folderID
			t.mu.Unlock()
			t.presenter.InUI(func() {
				if m := t.presenter.Model(); m != nil {
					placed = stateedit.WarpNodePlaced(m.Sources, fid, tag)
				}
			})
			return placed
		},
		Accounts:   draftWarpAccounts(t.presenter),
		VPNRunning: func() bool { return t.ac != nil && t.ac.RunningState != nil && t.ac.RunningState.IsRunning() },
		Probe: func(ctx context.Context, uri string) (time.Duration, error) {
			return t.ac.ProbeWARPCandidate(ctx, uri)
		},
		Add: func(nodes []warp.QuickNode) ([]string, error) {
			var tags []string
			done := make(chan error, 1)
			t.ui(func() {
				t.mu.Lock()
				fid := t.folderID
				t.mu.Unlock()
				id, names, err := t.onAdd(fid, nodes)
				if err == nil {
					t.mu.Lock()
					t.folderID, tags = id, names
					t.mu.Unlock()
				}
				done <- err
			})
			err := <-done
			return tags, err
		},
		OnStep: func(step warp.QuickStep, st warp.QuickState) {
			t.ui(func() { t.showStep(step, st) })
		},
	})
}

// showStep — шаг прогона в строках вкладки.
func (t *warpQuickStartTab) showStep(step warp.QuickStep, st warp.QuickState) {
	detail, imp := "", widget.LowImportance
	row := t.adding
	switch step.ID {
	case warp.StepRegisterWG, warp.StepRegisterMasque:
		row = t.regWG
		if step.ID == warp.StepRegisterMasque {
			row = t.regMasque
		}
		switch {
		case step.State == warp.StepFailed:
			detail, imp = regLines(step.Report), widget.DangerImportance
		case step.Saved:
			detail = locale.T("(saved account)")
		case step.Report.Bypassed:
			detail = locale.T("Bypassed a network restriction.")
		}
	case warp.StepTest:
		row = t.testing
		if step.State == warp.StepRunning {
			var parts []string
			for _, tr := range st.Transports {
				if n := len(tr.Tested); n > 0 {
					parts = append(parts, fmt.Sprintf("%s: #%d", tr.Transport, tr.Tested[n-1].Candidate.Index))
				}
			}
			detail = strings.Join(parts, " · ")
		}
	case warp.StepNat64:
		row = t.gateways
	case warp.StepAdd:
		if step.State == warp.StepFailed {
			detail, imp = step.Err, widget.DangerImportance
		}
	}
	row.set(step.State, detail, imp)
	if step.ID == warp.StepNat64 {
		t.showNat64(st.Nat64)
	}
	if step.ID != warp.StepTest || step.State != warp.StepDone {
		return
	}
	for _, tr := range st.Transports {
		if !tr.Registered {
			continue
		}
		line := t.awgLine
		if tr.Transport == warp.TransportMasque {
			line = t.masqueLine
		}
		line.SetText(warpSummaryLine(tr.Transport, tr.Kept, tr.Tested))
		line.Show()
	}
}

// showNat64 — серверы через шлюз: найденные и почему нет остальных.
func (t *warpQuickStartTab) showNat64(list []warp.QuickNat64) {
	var lines []string
	for _, r := range list {
		if r.Trace == nil {
			lines = append(lines, locale.Tf("%s not added: %s", r.Server.Name(""), locale.T(string(r.Miss))))
			continue
		}
		name := r.Tag
		if name == "" {
			name = r.Server.Name(r.Trace.Loc)
		}
		lines = append(lines, locale.Tf("%s: %d ms", name, r.Trace.Delay.Milliseconds()))
	}
	t.nat64Line.SetText(strings.Join(lines, "\n"))
	t.nat64Line.Hidden = len(lines) == 0
	t.nat64Line.Refresh()
}

// oldForHandshake — ядро, которым проверяют, или ядро машины, для которой собирают, не
// умеет открывать WARP через другой сервер.
func (t *warpQuickStartTab) oldForHandshake() (why warp.QuickMiss) {
	if t.ac.NoWARPHandshake() {
		return warp.MissOldCore
	}
	t.presenter.InUI(func() {
		if m := t.presenter.Model(); m != nil && m.Target.IsRemote() && build.CoreVersionForTarget != nil &&
			!config.HandshakeKnownToCore(build.CoreVersionForTarget(m.Target.Normalized())) {
			why = warp.MissOldMachine
		}
	})
	return why
}

// finish — итог прогона.
func (t *warpQuickStartTab) finish(st warp.QuickState) {
	added := st.Added
	hint := ""
	switch {
	case st.VPNRunning:
		hint = locale.T(warpTurnOffVPNHintText)
	case st.NotRegistered:
		if st.Blocked {
			hint = locale.T(warpRegBlockedText)
		}
	case st.Outcome == warp.OutcomeCheckNotStarted:
		hint = locale.Tf("The test core did not start: %s", locale.ErrText(st.CoreErr))
	case !added:
		hint = locale.T(warpNoServerHintText)
	}
	t.ui(func() {
		t.mu.Lock()
		t.running = false
		closeAfter := t.closeAfter
		t.missing = st.Missing
		left := len(t.missing)
		hasFolder := t.folderID != ""
		t.mu.Unlock()

		var res string
		var imp widget.Importance
		switch {
		case added && left == 0:
			res, imp = locale.T("Ready"), widget.SuccessImportance
		case added || hasFolder:
			res, imp = locale.T("Partly ready"), widget.WarningImportance
		case st.NotRegistered:
			res, imp = locale.T(warpNotReadyRegister), widget.DangerImportance
		case st.Outcome == warp.OutcomeCheckNotStarted:
			res, imp = locale.T(warpNotReadyNotStarted), widget.DangerImportance
		default:
			res, imp = locale.T(warpNotReadyNoServer), widget.DangerImportance
		}
		if st.VPNRunning {
			res, imp = locale.T("Not ready"), widget.DangerImportance
		}
		if st.Stopped {
			res, imp, hint = locale.T("Stopped"), widget.WarningImportance, ""
			for _, r := range []*warpStepRow{t.regWG, t.regMasque, t.testing, t.gateways, t.adding} {
				if r.spin.Visible() {
					r.set("skipped", "", widget.LowImportance)
				}
			}
		}
		t.showNat64(st.Nat64)
		t.result.SetText(res)
		t.result.Importance = imp
		t.result.Show()
		t.result.Refresh()
		if added {
			if hint != "" {
				hint += "\n"
			}
			hint += locale.T(warpSaveHintText)
		}
		if hint != "" {
			t.hint.SetText(hint)
			t.hint.Show()
		}
		if left > 0 {
			label := locale.T("Try again")
			if left == 1 {
				for k := range t.missing {
					label = locale.Tf("Try again (%s)", string(k))
				}
			}
			t.retryBtn.SetText(label)
			t.retryBtn.Show()
		}
		t.okBtn.Show()
		if t.onBusy != nil {
			t.onBusy(false)
		}
		if closeAfter && t.onOK != nil {
			t.onOK()
		}
	})
}

// warpSummaryLine — строка транспорта: «AWG: #3 answered (120 ms), #1–#2
// silent» или «MASQUE: none of 15 answered».
func warpSummaryLine(t warp.Transport, winner *warp.ProbeResult, all []warp.ProbeResult) string {
	if winner == nil {
		if warp.ProbesNotStarted(all) != nil {
			return locale.Tf("%s: the check did not start", string(t))
		}
		return locale.Tf("%s: none of %d answered", string(t), len(all))
	}
	s := locale.Tf("%s: #%d answered (%d ms)", string(t), winner.Candidate.Index, winner.Delay.Milliseconds())
	switch silent := len(all) - 1; {
	case silent == 1:
		s += ", " + locale.T("#1 silent")
	case silent > 1:
		s += ", " + locale.Tf("#1–#%d silent", silent)
	}
	return s
}

// regLines — строки диагностики регистрации по хостам (без способа обхода).
func regLines(rep warp.RegReport) string {
	var lines []string
	for _, a := range rep.Attempts {
		if a.OK() {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s — %s: %s", a.Host, a.Stage, regReasonText(a.Err)))
	}
	return strings.Join(lines, "\n")
}

// regReasonText — перевод фиксированных причин стадии (warp.describeStageErr);
// прочие (код HTTP, текст ошибки) — как есть.
func regReasonText(reason string) string {
	switch reason {
	case "name did not resolve":
		return locale.T("name did not resolve")
	case "connection timed out":
		return locale.T("connection timed out")
	case "connection refused or reset":
		return locale.T("connection refused or reset")
	case "no answer after ClientHello":
		return locale.T("no answer after ClientHello")
	case "no response":
		return locale.T("no response")
	}
	return reason
}
