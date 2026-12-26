package dialogs

// warp_quickstart.go — вкладка Auto мастера «Get WARP» (SPEC 191): без полей,
// одно нажатие — регистрация WireGuard и MASQUE, по 10 кандидатов на транспорт,
// от каждого транспорта остаётся первый ответивший узел; узлы ложатся в новую
// папку WARP с видом Auto. Исхода «ничего не произошло» нет: каждый сорвавшийся
// шаг назван, у регистрации — строки по хостам со стадией.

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
	"singbox-launcher/core/warp"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	warpTermsText          = "By using WARP you agree to the Cloudflare terms."
	warpQuickIntroText     = "One press: registers free WARP, checks addresses and keeps one working AmneziaWG and one MASQUE server in a WARP folder with automatic selection."
	warpRegBlockedText     = "Registration is blocked on this network. WARP itself may still work — add a WARP server from another device."
	warpNoServerHintText   = "Try another network, or add your own servers."
	warpStopConfirmText    = "Checking stops and nothing is added. Accounts already registered stay saved."
	warpNotReadyNoServer   = "Not ready: no working WARP server on this network"
	warpNotReadyRegister   = "Not ready: couldn't register with Cloudflare"
	warpSaveHintText       = "Save the configuration to use the new servers."
	warpTurnOffVPNHintText = "Turn off the VPN to check WARP servers."
)

// WarpQuickStartAddFunc кладёт узлы в папку WARP (folderID "" — новая папка) и
// возвращает её ID. Вызывается в главном потоке Fyne.
type WarpQuickStartAddFunc func(folderID string, uris []string) (string, error)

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
	detail *fynewidget.Label
	box    *fyne.Container
}

func newWarpStepRow(title string) *warpStepRow {
	r := &warpStepRow{
		icon:   fynewidget.NewIcon(theme.RadioButtonIcon()),
		title:  widget.NewLabel(title),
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

	regWG, regMasque, testing, adding *warpStepRow
	awgLine, masqueLine               *widget.Label
	result, hint                      *widget.Label
	startBtn, retryBtn, okBtn         *widget.Button
	content                           fyne.CanvasObject
	// win — окно WARP: родитель вопроса об остановке.
	win fyne.Window

	mu       sync.Mutex
	running  bool
	folderID string
	// cancel обрывает текущий прогон; stopped — его оборвал пользователь;
	// closeAfter — после остановки закрыть окно (остановка с крестика).
	cancel     context.CancelFunc
	stopped    bool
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
		adding:     newWarpStepRow(locale.T("Adding servers")),
		awgLine:    widget.NewLabel(""),
		masqueLine: widget.NewLabel(""),
		result:     widget.NewLabel(""),
		hint:       widget.NewLabel(""),
	}
	for _, l := range []*widget.Label{t.awgLine, t.masqueLine, t.hint} {
		l.Wrapping = fyne.TextWrapWord
		l.Hide()
	}
	t.result.TextStyle = uitheme.Heading
	t.result.Wrapping = fyne.TextWrapWord
	t.result.Hide()

	intro := widget.NewLabel(locale.T(warpQuickIntroText))
	intro.Wrapping = fyne.TextWrapWord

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

	t.content = container.NewVBox(
		warpTermsLine(),
		intro,
		widget.NewSeparator(),
		t.regWG.box, t.regMasque.box, t.testing.box, t.adding.box,
		t.awgLine, t.masqueLine,
		widget.NewSeparator(),
		t.result, t.hint,
		container.NewHBox(t.startBtn, t.retryBtn, t.okBtn),
	)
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
	t.adding.set("", "", widget.LowImportance)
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
	t.stopped = false
	t.closeAfter = false
	t.mu.Unlock()

	t.startBtn.Hide()
	t.retryBtn.Hide()
	t.okBtn.Hide()
	t.resetView(transports)
	if t.onBusy != nil {
		t.onBusy(true)
	}
	go t.work(transports)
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
	t.stopped = true
	if closeAfter {
		t.closeAfter = true
	}
	cancel := t.cancel
	t.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (t *warpQuickStartTab) isStopped() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.stopped
}

func (t *warpQuickStartTab) work(transports map[warp.Transport]bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	t.mu.Lock()
	t.cancel = cancel
	stoppedEarly := t.stopped
	t.mu.Unlock()
	if stoppedEarly {
		cancel()
	}

	if t.ac != nil && t.ac.RunningState != nil && t.ac.RunningState.IsRunning() {
		t.finish(transports, transports, nil, false, false, locale.T(warpTurnOffVPNHintText))
		return
	}

	var wgAcc *warp.Account
	var mqAcc *warp.MasqueAccount
	wgFailed, mqFailed := false, false
	var wgRep, mqRep warp.RegReport

	// Этап 1 — регистрации (кэш переиспользуется, P20).
	if transports[warp.TransportAWG] {
		t.ui(func() { t.regWG.set("running", "", widget.LowImportance) })
		if acc := cachedWG(t.presenter, false); acc != nil {
			wgAcc = acc
			t.ui(func() { t.regWG.set("done", locale.T("(saved account)"), widget.LowImportance) })
		} else {
			var err error
			wgRep, err = warp.RegisterViaHosts(ctx, nil, func(ctx context.Context, c *warp.Client) error {
				acc, rerr := c.Register(ctx, warp.RegisterOptions{Obfuscate: true, Quic: warp.DefaultQuicParams()})
				if rerr == nil {
					wgAcc = acc
				}
				return rerr
			})
			logRegReport("wireguard", wgRep, err)
			if err != nil || wgAcc == nil {
				wgFailed = true
				lines := regLines(wgRep)
				t.ui(func() { t.regWG.set("failed", lines, widget.DangerImportance) })
			} else {
				storeWG(t.presenter, wgAcc)
				detail := ""
				if wgRep.Bypassed {
					detail = locale.T("Bypassed a network restriction.")
				}
				t.ui(func() { t.regWG.set("done", detail, widget.LowImportance) })
			}
		}
	}
	if transports[warp.TransportMasque] {
		t.ui(func() { t.regMasque.set("running", "", widget.LowImportance) })
		if acc := cachedMasque(t.presenter, false); acc != nil {
			mqAcc = acc
			t.ui(func() { t.regMasque.set("done", locale.T("(saved account)"), widget.LowImportance) })
		} else {
			var err error
			mqRep, err = warp.RegisterViaHosts(ctx, nil, func(ctx context.Context, c *warp.Client) error {
				acc, rerr := c.RegisterMasque(ctx, time.Now().UTC(), "auto", "")
				if rerr == nil {
					mqAcc = acc
				}
				return rerr
			})
			logRegReport("masque", mqRep, err)
			if err != nil || mqAcc == nil {
				mqFailed = true
				lines := regLines(mqRep)
				t.ui(func() { t.regMasque.set("failed", lines, widget.DangerImportance) })
			} else {
				storeMasque(t.presenter, mqAcc)
				detail := ""
				if mqRep.Bypassed {
					detail = locale.T("Bypassed a network restriction.")
				}
				t.ui(func() { t.regMasque.set("done", detail, widget.LowImportance) })
			}
		}
	}

	if wgAcc == nil && mqAcc == nil {
		blocked := (wgFailed && wgRep.AllTLS || !wgFailed) && (mqFailed && mqRep.AllTLS || !mqFailed)
		t.ui(func() {
			t.testing.set("skipped", "", widget.LowImportance)
			t.adding.set("skipped", "", widget.LowImportance)
		})
		hint := ""
		if blocked {
			hint = locale.T(warpRegBlockedText)
		}
		t.finish(transports, map[warp.Transport]bool{warp.TransportAWG: wgFailed, warp.TransportMasque: mqFailed},
			nil, false, true, hint)
		return
	}

	// Этап 2 — кандидаты.
	t.ui(func() { t.testing.set("running", "", widget.LowImportance) })
	var awgCands, mqCands []warp.Candidate
	if wgAcc != nil {
		awgCands, _ = warp.AWGCandidates(wgAcc, nil)
	}
	if mqAcc != nil {
		mqCands, _ = warp.MasqueCandidates(mqAcc, nil)
	}
	var progressMu sync.Mutex
	progress := map[warp.Transport]string{}
	probe := func(ctx context.Context, uri string) (time.Duration, error) {
		return t.ac.ProbeWARPCandidate(ctx, uri)
	}
	awgWin, mqWin, awgAll, mqAll := warp.ParallelFind(ctx, awgCands, mqCands, probe, func(tr warp.Transport, r warp.ProbeResult) {
		if r.Err != nil {
			debuglog.InfoLog("warp quick start: %s #%d %s %s: %v", tr, r.Candidate.Index, r.Candidate.Addr, r.Candidate.Domain, r.Err)
		} else {
			debuglog.InfoLog("warp quick start: %s #%d %s %s: %d ms", tr, r.Candidate.Index, r.Candidate.Addr, r.Candidate.Domain, r.Delay.Milliseconds())
		}
		progressMu.Lock()
		progress[tr] = fmt.Sprintf("%s: #%d", tr, r.Candidate.Index)
		var parts []string
		for _, k := range []warp.Transport{warp.TransportAWG, warp.TransportMasque} {
			if s := progress[k]; s != "" {
				parts = append(parts, s)
			}
		}
		line := strings.Join(parts, " · ")
		progressMu.Unlock()
		t.ui(func() { t.testing.set("running", line, widget.LowImportance) })
	})
	t.ui(func() {
		t.testing.set("done", "", widget.LowImportance)
		if wgAcc != nil {
			t.awgLine.SetText(warpSummaryLine(warp.TransportAWG, awgWin, awgAll))
			t.awgLine.Show()
		}
		if mqAcc != nil {
			t.masqueLine.SetText(warpSummaryLine(warp.TransportMasque, mqWin, mqAll))
			t.masqueLine.Show()
		}
	})

	// Этап 3 — добавление оставленных узлов.
	var uris []string
	if awgWin != nil {
		uris = append(uris, awgWin.Candidate.URI)
	}
	if mqWin != nil {
		uris = append(uris, mqWin.Candidate.URI)
	}
	added := false
	if t.isStopped() {
		uris = nil // остановлено: найденное не добавляется
	}
	if len(uris) > 0 {
		done := make(chan error, 1)
		t.ui(func() {
			t.adding.set("running", "", widget.LowImportance)
			t.mu.Lock()
			fid := t.folderID
			t.mu.Unlock()
			id, err := t.onAdd(fid, uris)
			if err == nil {
				t.mu.Lock()
				t.folderID = id
				t.mu.Unlock()
				t.adding.set("done", "", widget.LowImportance)
			} else {
				t.adding.set("failed", err.Error(), widget.DangerImportance)
			}
			done <- err
		})
		added = <-done == nil
	} else {
		t.ui(func() { t.adding.set("skipped", "", widget.LowImportance) })
	}

	missing := map[warp.Transport]bool{}
	if transports[warp.TransportAWG] && (awgWin == nil || !added) {
		missing[warp.TransportAWG] = true
	}
	if transports[warp.TransportMasque] && (mqWin == nil || !added) {
		missing[warp.TransportMasque] = true
	}
	hint := ""
	if !added {
		hint = locale.T(warpNoServerHintText)
	}
	t.finish(transports, missing, uris, added, false, hint)
}

// finish — итог прогона.
func (t *warpQuickStartTab) finish(transports, missing map[warp.Transport]bool, uris []string, added, regFailedBoth bool, hint string) {
	t.ui(func() {
		t.mu.Lock()
		t.running = false
		t.cancel = nil
		stopped := t.stopped
		closeAfter := t.closeAfter
		t.missing = map[warp.Transport]bool{}
		for k, v := range missing {
			if v {
				t.missing[k] = true
			}
		}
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
		case regFailedBoth:
			res, imp = locale.T(warpNotReadyRegister), widget.DangerImportance
		default:
			res, imp = locale.T(warpNotReadyNoServer), widget.DangerImportance
		}
		if hint == locale.T(warpTurnOffVPNHintText) {
			res, imp = locale.T("Not ready"), widget.DangerImportance
		}
		if stopped {
			res, imp, hint = locale.T("Stopped"), widget.WarningImportance, ""
			for _, r := range []*warpStepRow{t.regWG, t.regMasque, t.testing, t.adding} {
				if r.spin.Visible() {
					r.set("skipped", "", widget.LowImportance)
				}
			}
		}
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
// silent» или «MASQUE: none of 10 answered».
func warpSummaryLine(t warp.Transport, winner *warp.ProbeResult, all []warp.ProbeResult) string {
	if winner == nil {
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

// logRegReport — последняя попытка регистрации WARP в лог: хосты, адреса,
// режим, стадии; без ключей и токенов.
func logRegReport(kind string, rep warp.RegReport, err error) {
	mode := "normal"
	if rep.Bypassed {
		mode = "split"
	}
	debuglog.InfoLog("warp registration (%s): final_mode=%s ok=%v", kind, mode, err == nil)
	for _, a := range rep.Attempts {
		debuglog.InfoLog("warp registration (%s): %s", kind, a.LogLine())
	}
}
