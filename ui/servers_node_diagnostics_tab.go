// File servers_node_diagnostics_tab.go — вкладка Diagnostics окна узла, по
// образцу LxBox (SPEC 192): адрес — комбобокс (свой адрес, готовые проверки,
// недавние); через узел параллельно идут проверка соединения ядра (дерево
// этапов) и GET с ответом сервера (статус, редиректы, заголовки, тело); у
// цепочки сверху — замер по позициям (addChainSection).
//
// Запрос идёт через узел работающего ядра (gRPC GetURLViaOutbound: локальный
// демон или удалённая машина); активный selector не переключается. В classic
// у Clash API такого запроса нет — вкладка говорит об этом одной строкой.
// Результаты не сохраняются: живут, пока открыто окно.
package ui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	neturl "net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/api"
	"singbox-launcher/core"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// diagnosticChecks — готовые адреса URL check (core/services/assets/diagnostics_targets.json).
var diagnosticChecks = services.DiagnosticsURLChecks

// diagnosticsDivider — строка-разделитель между готовыми проверками и
// недавними адресами; выбор её ничего не меняет.
const diagnosticsDivider = "────────────"

// diagnosticsRecentMax — сколько недавних адресов помнит список.
const diagnosticsRecentMax = 10

// diagnosticsRecent — недавние адреса, новые сверху; живут до выхода из
// приложения и общие для всех окон узлов.
var (
	diagnosticsRecentMu sync.Mutex
	diagnosticsRecent   []string
)

func rememberDiagnosticsURL(u string) {
	diagnosticsRecentMu.Lock()
	defer diagnosticsRecentMu.Unlock()
	out := []string{u}
	for _, r := range diagnosticsRecent {
		if r != u && len(out) < diagnosticsRecentMax {
			out = append(out, r)
		}
	}
	diagnosticsRecent = out
}

func diagnosticsOptions() []string {
	diagnosticsRecentMu.Lock()
	defer diagnosticsRecentMu.Unlock()
	opts := make([]string, 0, len(diagnosticChecks)+1+len(diagnosticsRecent))
	for _, c := range diagnosticChecks {
		opts = append(opts, c.Label)
	}
	if len(diagnosticsRecent) > 0 {
		opts = append(opts, diagnosticsDivider)
		opts = append(opts, diagnosticsRecent...)
	}
	return opts
}

// normalizeDiagnosticsURL — адрес из поля: без схемы получает https://;
// пустой, без хоста или не http(s) — ошибка ввода (ok=false).
func normalizeDiagnosticsURL(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := neturl.Parse(s)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false
	}
	return s, true
}

// urlViaOutboundSourceFor — источник запроса через узел для ядра окна;
// ok=false в classic, у машины без gRPC и у машины, которая больше не выбрана.
func urlViaOutboundSourceFor(ac *core.AppController, target core.CoreTarget) (services.URLViaOutboundSource, bool) {
	if ac == nil {
		return nil, false
	}
	tr, ok := proxyTransportFor(ac, target)
	if !ok {
		return nil, false
	}
	src, ok := tr.(services.URLViaOutboundSource)
	return src, ok
}

// nodeDiagnosticsTab — содержимое вкладки Diagnostics.
func nodeDiagnosticsTab(ac *core.AppController, target core.CoreTarget, bound bool, win fyne.Window, proxy api.ProxyInfo, node *wizardbusiness.ConfigNode, scope services.ProxyScope) fyne.CanvasObject {
	body, root := fynewidget.NewSections()
	wheel := components.NewWheelThrough()

	// Цепочка: позиции и послойный замер — только там, где ядро отвечает по
	// gRPC (см. addChainSection).
	if bound && node.Type == configtypes.ChainOutboundType {
		addChainSection(ac, target, body, win, proxy.Name)
	}
	// Tailnet: путь пиров и предупреждения ядра по запросу (SPEC 158) —
	// показывается и у узла без выхода: именно там и ищут причину.
	if bound && node.Type == configtypes.SchemeTailscale {
		addTailnetSection(ac, target, body, win, proxy.Name)
	}

	note := func(text string, imp widget.Importance) {
		l := fynewidget.NewLabel(text)
		l.Wrapping = fyne.TextWrapWord
		l.Importance = imp
		body.Add(l)
	}

	switch {
	case !bound:
		note(locale.T("Diagnostics needs the daemon mode or a remote machine."), widget.LowImportance)
	case tailscaleHasNoExit(ac, scope, proxy):
		note(locale.T("This node has no exit. Check devices on the Network tab."), widget.WarningImportance)
	default:
		if _, ok := urlViaOutboundSourceFor(ac, target); !ok {
			note(locale.T("Diagnostics needs the daemon mode or a remote machine."), widget.LowImportance)
		} else {
			// Группа (авто и ручная) проверяется через свой тег: соединение
			// идёт через её текущий выбор (SPEC 200).
			group := node.IsGroup()
			buildDiagnosticsCheck(ac, target, body, wheel, proxy.Name, group, nil, nil)
			buildNodeSTUNCheck(ac, target, body, wheel, proxy.Name, group)
		}
	}
	return wheelScrollGutter(root, wheel)
}

// buildDiagnosticsCheck — секции Check, Stages и Response.
//
// Адрес — комбобокс: свой адрес вписывается, ▾ даёт готовые проверки по
// имени и недавние адреса. Run запускает два запроса через узел параллельно:
// проверку соединения ядра (дерево этапов) и GET с ответом сервера как есть.
//
// history (окно Diagnostics, tag "") — история прогонов (SPEC 199): блок
// History внизу, нажатие показывает сохранённый результат; scrollTop
// поднимает вкладку к результату. У вкладки узла history nil.
//
// group — tag это группа: над этапами строка, через какой участник прошёл
// запрос (SPEC 200).
func buildDiagnosticsCheck(ac *core.AppController, target core.CoreTarget, body *fyne.Container, wheel *components.WheelThrough, tag string, group bool, history *diagHistory, scrollTop func()) {
	runErr := newChainErrLabel()
	viaL := newGroupMemberLabel()
	stagesBox := container.NewVBox()
	response := container.NewVBox()
	savedL := diagnosticsCaption("")
	savedL.Hide()

	clearResults := func() {
		stagesBox.Objects = nil
		stagesBox.Refresh()
		response.Objects = nil
		response.Refresh()
		runErr.Hide()
		savedL.Hide()
		viaL.Hide()
	}

	// Заголовки запроса: свёрнуты в «Headers (N)», по строке «Имя: значение».
	// Выбор готовой записи ставит её заголовки; свой адрес их не сбрасывает —
	// вписанное уходит с любым адресом. Правки живут до закрытия окна.
	headersField := widget.NewMultiLineEntry()
	headersField.SetPlaceHolder("Origin: https://example.com") // l10n-exempt: sample header
	headersField.SetMinRowsVisible(3)
	headersField.SetText(formatHeaders(diagnosticChecks[0].Headers))
	headersField.Hide()
	var headersToggle *widget.Button
	headersTitle := func() string {
		hs, _ := parseRequestHeaders(headersField.Text)
		return locale.Tf("Headers (%d)", len(hs))
	}
	headersToggle = widget.NewButtonWithIcon(headersTitle(), theme.MenuExpandIcon(), func() {
		if headersField.Visible() {
			headersField.Hide()
			headersToggle.SetIcon(theme.MenuExpandIcon())
		} else {
			headersField.Show()
			headersToggle.SetIcon(theme.MenuDropDownIcon())
		}
	})
	headersToggle.Importance = widget.LowImportance
	headersToggle.Alignment = widget.ButtonAlignLeading
	headersField.OnChanged = func(string) { headersToggle.SetText(headersTitle()) }

	urlField := widget.NewSelectEntry(diagnosticsOptions())
	urlField.SetPlaceHolder("example.com") // l10n-exempt: sample host
	urlField.SetText(diagnosticChecks[0].Value)
	lastText := urlField.Text
	urlField.OnChanged = func(text string) {
		if text == diagnosticsDivider {
			urlField.SetText(lastText)
			return
		}
		for _, c := range diagnosticChecks {
			if text == c.Label {
				headersField.SetText(formatHeaders(c.Headers))
				urlField.SetText(c.Value)
				return
			}
		}
		if text != lastText {
			lastText = text
			// Ответ и этапы относятся к прошлому адресу.
			clearResults()
		}
	}

	var historyBlock *diagHistoryBlock
	if history != nil {
		historyBlock = newDiagHistoryBlock(history, func(e *diagHistoryEntry) {
			saved, ok := e.Payload.(urlCheckSaved)
			if !ok {
				return
			}
			urlField.SetText(saved.URL)
			headersField.SetText(saved.Headers)
			clearResults()
			if saved.ErrText != "" {
				fillDiagnosticsStagesError(stagesBox, saved.ErrText)
			} else {
				fillDiagnosticsStages(stagesBox, saved.Stages, saved.Res)
				if saved.Res != nil {
					fillDiagnosticsResponse(response, connTestReply(*saved.Res), true, false)
				}
			}
			savedL.SetText(diagSavedCaption(e))
			savedL.Show()
			if scrollTop != nil {
				scrollTop()
			}
		})
	}

	var run *widget.Button
	running := false
	run = widget.NewButtonWithIcon(locale.T("Run"), theme.MediaPlayIcon(), nil)
	run.Importance = widget.HighImportance
	run.OnTapped = func() {
		if running {
			return
		}
		url, ok := normalizeDiagnosticsURL(urlField.Text)
		if !ok {
			runErr.SetText(locale.T("Enter an http or https address."))
			runErr.Show()
			return
		}
		headers, hok := parseRequestHeaders(headersField.Text)
		if !hok {
			runErr.SetText(locale.T("Each header line is Name: value."))
			runErr.Show()
			return
		}
		src, ok := urlViaOutboundSourceFor(ac, target)
		if !ok {
			runErr.SetText(errEndpointSourceGone.Error())
			runErr.Show()
			return
		}
		if url != urlField.Text {
			urlField.SetText(url)
		}
		rememberDiagnosticsURL(url)
		urlField.SetOptions(diagnosticsOptions())

		clearResults()
		running = true
		run.Disable()
		urlField.Disable()
		headersField.Disable()
		run.SetText(locale.T("Running…"))
		if historyBlock != nil {
			historyBlock.setEnabled(false)
		}
		headersText := headersField.Text

		var wg sync.WaitGroup
		if tag == "" {
			// Через маршрутизацию отдельного запроса нет: ответ сервера
			// приходит в итоге проверки соединения.
			wg.Add(1)
			go func() {
				defer wg.Done()
				res, stages, errText := runDiagnosticsStages(ac, target, stagesBox, tag, url, headers)
				fyne.Do(func() {
					if res != nil {
						fillDiagnosticsResponse(response, connTestReply(*res), true, false)
					}
					if historyBlock != nil {
						result, level := urlCheckResultText(res, stages, errText)
						historyBlock.add(&diagHistoryEntry{
							At: time.Now(), Title: url, Result: result, Level: level,
							Payload: urlCheckSaved{URL: url, Headers: headersText, Stages: stages, Res: res, ErrText: errText},
						})
					}
				})
			}()
		} else {
			wg.Add(2)
			go func() {
				defer wg.Done()
				var atStart string
				if group {
					atStart = groupSelectionAtStart(ac, target, tag)
					if atStart != "" {
						text := locale.Tf("Selected at start: %s", atStart)
						fyne.Do(func() { showGroupMember(viaL, text) })
					}
				}
				_, stages, _ := runDiagnosticsStages(ac, target, stagesBox, tag, url, headers)
				if group {
					if m, failed := groupStageMember(stages, tag); m != "" {
						text := locale.Tf("Went through: %s", m)
						if failed != "" {
							text = locale.Tf("Went through: %s — after %s failed", m, failed)
						}
						fyne.Do(func() { showGroupMember(viaL, text) })
					}
				}
			}()
		}
		go func() {
			if tag == "" {
				return
			}
			defer wg.Done()
			res, err := src.GetURLViaOutbound(tag, url, headers)
			if err != nil {
				debuglog.WarnLog("node diagnostics: %s via %s: %v", url, tag, err)
			}
			fyne.Do(func() {
				if err != nil {
					runErr.SetText(err.Error())
					runErr.Show()
					return
				}
				fillDiagnosticsResponse(response, res, false, group)
			})
		}()
		go func() {
			wg.Wait()
			fyne.Do(func() {
				running = false
				run.SetText(locale.T("Run"))
				run.Enable()
				urlField.Enable()
				headersField.Enable()
				if historyBlock != nil {
					historyBlock.setEnabled(true)
				}
			})
		}()
	}

	body.Add(widget.NewSeparator())
	checkCaption := locale.T("Request is sent through this node")
	if group {
		checkCaption = locale.T("Request is sent through the group's current selection")
	}
	if tag == "" {
		checkCaption = locale.T("Request goes by the routing rules of the running core")
	}
	body.Add(diagnosticsHeader(locale.T("Check"), checkCaption))
	body.Add(wheel.Wrap(container.NewBorder(nil, nil, infoKeyCell(locale.T("Address")), run, urlField)))
	headersRow, _ := wheel.WrapMultiline(container.NewBorder(nil, nil, infoKeyCell(""), nil, container.NewVBox(headersToggle, headersField)), headersField)
	body.Add(headersRow)
	body.Add(runErr)
	body.Add(savedL)
	body.Add(viaL)
	body.Add(stagesBox)
	body.Add(response)
	if historyBlock != nil {
		body.Add(historyBlock.box)
	}
}

// urlCheckSaved — сохранённый прогон URL check для показа из истории.
type urlCheckSaved struct {
	URL     string
	Headers string
	Stages  map[uint32]services.ConnectionTestStage
	Res     *services.ConnectionTestResult
	ErrText string
}

// urlCheckResultText — итог прогона строкой истории и его уровень.
func urlCheckResultText(res *services.ConnectionTestResult, stages map[uint32]services.ConnectionTestStage, errText string) (string, int) {
	switch {
	case errText != "":
		return errText, diagLevelError
	case res == nil:
		return locale.T("Stopped"), diagLevelStopped
	case res.RootCause != 0:
		st := stages[res.RootCause]
		text := locale.Tf("Failed at %s", st.Kind)
		if st.Error != "" {
			text += ": " + st.Error
		}
		return text, diagLevelError
	case res.Error != "":
		return res.Error, diagLevelError
	}
	ms := fmt.Sprintf("%d ms", res.Elapsed.Milliseconds())
	if res.Status == 0 {
		return ms, diagLevelSuccess
	}
	text := fmt.Sprintf("HTTP %d · %s", res.Status, ms)
	if res.Status >= 400 {
		return text, diagLevelWarning
	}
	return text, diagLevelSuccess
}

// runDiagnosticsStages — проверка соединения ядра через узел: этапы
// появляются по мере стрима, в конце — выводы. Вызывается из горутины.
// Возвращает итог, снимок этапов и текст ошибки (для истории, SPEC 199).
func runDiagnosticsStages(ac *core.AppController, target core.CoreTarget, box *fyne.Container, tag, url string, headers []services.HTTPHeader) (*services.ConnectionTestResult, map[uint32]services.ConnectionTestStage, string) {
	tr, ok := proxyTransportFor(ac, target)
	if !ok {
		return nil, nil, errEndpointSourceGone.Error()
	}
	src, ok := tr.(services.ConnectionTestSource)
	if !ok {
		return nil, nil, locale.T("Update the core to see the check stages.")
	}
	var mu sync.Mutex
	stages := map[uint32]services.ConnectionTestStage{}
	var result *services.ConnectionTestResult

	redraw := func() {
		mu.Lock()
		snapshot := make(map[uint32]services.ConnectionTestStage, len(stages))
		for k, v := range stages {
			snapshot[k] = v
		}
		res := result
		mu.Unlock()
		fyne.Do(func() { fillDiagnosticsStages(box, snapshot, res) })
	}

	res, err := src.ConnectionTest(context.Background(), tag, url, headers, func(st services.ConnectionTestStage) {
		mu.Lock()
		stages[st.ID] = st
		mu.Unlock()
		redraw()
	})
	if err != nil {
		debuglog.WarnLog("node diagnostics: connection test %s via %s: %v", url, tag, err)
		text := err.Error()
		if errors.Is(err, services.ErrConnectionTestUnsupported) {
			text = locale.T("Update the core to see the check stages.")
		}
		fyne.Do(func() { fillDiagnosticsStagesError(box, text) })
		return nil, nil, text
	}
	mu.Lock()
	result = &res
	snapshot := make(map[uint32]services.ConnectionTestStage, len(stages))
	for k, v := range stages {
		snapshot[k] = v
	}
	mu.Unlock()
	redraw()
	return &res, snapshot, ""
}

// fillDiagnosticsStagesError — секция Stages с текстом ошибки вместо дерева.
func fillDiagnosticsStagesError(box *fyne.Container, text string) {
	box.Objects = nil
	box.Add(widget.NewSeparator())
	box.Add(diagnosticsHeader(locale.T("Stages"), locale.T("connection test of the running core")))
	box.Add(diagnosticsCaption(text))
	box.Refresh()
}

// connTestReply — ответ сервера из итога проверки соединения (режим «через
// маршрутизацию»): редиректов там нет.
func connTestReply(r services.ConnectionTestResult) services.URLViaOutboundResult {
	out := services.URLViaOutboundResult{
		Status:           r.Status,
		Body:             r.Body,
		Truncated:        r.Truncated,
		ContentType:      r.ContentType,
		Elapsed:          r.Elapsed,
		Headers:          r.Headers,
		HeadersTruncated: r.HeadersTruncated,
	}
	if r.Status == 0 {
		out.Error = r.Error
		if out.Error == "" {
			out.Error = locale.T("No response from the server.")
		}
	}
	return out
}

// stageIcon — значок результата этапа.
func stageIcon(result string) fyne.Resource {
	switch result {
	case services.StageOK:
		return icons.OK
	case services.StageFailed:
		return icons.Error
	case services.StageSkipped:
		return icons.Skipped
	case services.StageReused:
		return icons.Reused
	case services.StageNoAck:
		return icons.Help
	case services.StageNotEvaluated:
		return icons.DotIdle
	}
	return icons.Waiting
}

// stageResultText — подпись результата, кроме очевидных «ok» и «выполняется».
func stageResultText(result string) string {
	switch result {
	case services.StageFailed:
		return locale.T("failed")
	case services.StageSkipped:
		return locale.T("skipped")
	case services.StageReused:
		return locale.T("reused")
	case services.StageNoAck:
		return locale.T("not confirmed")
	case services.StageNotEvaluated:
		return locale.T("not evaluated")
	}
	return ""
}

// fillDiagnosticsStages — дерево этапов (отступ по parent) и выводы ядра.
// res == nil — проверка ещё идёт.
// stagesExpanded — раскрыто ли дерево этапов в блоке box. Блок
// перерисовывается на каждое событие стрима, и без памяти раскрытое дерево
// схлопывалось бы на глазах. Доступ — только из главного потока Fyne.
var stagesExpanded = map[*fyne.Container]bool{}

// fillDiagnosticsStages — этапы проверки ядра: одна строка «Stages (N) · время
// · итог», дерево раскрывается по нажатию (решение владельца 30.11.2026).
// Сбой виден и в свёрнутой строке: этап первопричины и его ошибка.
func fillDiagnosticsStages(box *fyne.Container, stages map[uint32]services.ConnectionTestStage, res *services.ConnectionTestResult) {
	box.Objects = nil
	box.Add(widget.NewSeparator())

	if res != nil && res.Error != "" {
		l := newChainErrLabel()
		l.SetText(res.Error)
		l.Show()
		box.Add(l)
	}

	children := map[uint32][]uint32{}
	for id, st := range stages {
		parent := st.Parent
		if _, ok := stages[parent]; !ok {
			parent = 0
		}
		children[parent] = append(children[parent], id)
	}
	for _, ids := range children {
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	}
	var rootCause uint32
	if res != nil {
		rootCause = res.RootCause
	}
	body := container.NewVBox()
	var walk func(parent uint32, depth int)
	walk = func(parent uint32, depth int) {
		for _, id := range children[parent] {
			st := stages[id]
			parts := []string{st.Kind}
			if st.Subject != "" {
				parts = append(parts, st.Subject)
			}
			if st.Result != services.StageRunning && st.Result != services.StageSkipped {
				parts = append(parts, fmt.Sprintf("%d ms", st.Duration.Milliseconds()))
			}
			if t := stageResultText(st.Result); t != "" {
				parts = append(parts, t)
			}
			row := fynewidget.NewIconLabel(stageIcon(st.Result), strings.Join(parts, " · "))
			l := row.Label
			l.Wrapping = fyne.TextWrapWord
			l.TextStyle = fyne.TextStyle{Monospace: true}
			switch {
			case id == rootCause && rootCause != 0:
				l.Importance = widget.DangerImportance
				l.TextStyle.Bold = true
			case st.Result == services.StageFailed:
				l.Importance = widget.DangerImportance
			case st.Result == services.StageSkipped || st.Result == services.StageNotEvaluated:
				l.Importance = widget.LowImportance
			}
			indent := canvas.NewRectangle(color.Transparent)
			indent.SetMinSize(fyne.NewSize(float32(depth)*2*theme.IconInlineSize(), 0))
			body.Add(container.NewBorder(nil, nil, indent, nil, row))
			if st.Result == services.StageFailed && st.Error != "" {
				e := widget.NewLabel(strings.Repeat("    ", depth+1) + st.Error)
				e.Wrapping = fyne.TextWrapWord
				e.Importance = widget.DangerImportance
				body.Add(e)
			}
			walk(id, depth+1)
		}
	}
	walk(0, 0)

	if res != nil {
		if res.StagesTruncated {
			body.Add(diagnosticsCaption(locale.T("Too many stages — the tree is incomplete.")))
		}
		for _, f := range res.Findings {
			icon := icons.Info
			imp := widget.MediumImportance
			switch f.Level {
			case services.FindingWarning:
				icon, imp = icons.Warning, widget.WarningImportance
			case services.FindingProblem:
				icon, imp = icons.Error, widget.DangerImportance
			}
			l := fynewidget.NewIconLabel(icon, f.Code)
			l.Label.Wrapping = fyne.TextWrapWord
			l.Label.Importance = imp
			body.Add(l)
		}
	}

	// Свёрнутая строка: число этапов, время и итог.
	title := locale.Tf("Stages (%d)", len(stages))
	summary := ""
	imp := widget.MediumImportance
	switch {
	case res == nil:
		summary = locale.T("Checking…")
	case rootCause != 0:
		st := stages[rootCause]
		summary = st.Kind
		if st.Error != "" {
			summary += ": " + st.Error
		}
		imp = widget.DangerImportance
	case res.Error == "":
		imp = widget.SuccessImportance
	}
	if res != nil && res.Elapsed > 0 {
		title += " · " + locale.Tf("%d ms", res.Elapsed.Milliseconds())
	}
	summaryL := fynewidget.NewIconLabel(fynewidget.LevelIcon(imp), summary)
	summaryL.Label.Importance = imp
	summaryL.Label.Truncation = fyne.TextTruncateEllipsis

	expanded := stagesExpanded[box]
	if !expanded {
		body.Hide()
	}
	var toggle *widget.Button
	icon := theme.MenuExpandIcon()
	if expanded {
		icon = theme.MenuDropDownIcon()
	}
	toggle = widget.NewButtonWithIcon(title, icon, func() {
		if body.Visible() {
			body.Hide()
			toggle.SetIcon(theme.MenuExpandIcon())
			stagesExpanded[box] = false
		} else {
			body.Show()
			toggle.SetIcon(theme.MenuDropDownIcon())
			stagesExpanded[box] = true
		}
		box.Refresh()
	})
	toggle.Importance = widget.LowImportance
	toggle.Alignment = widget.ButtonAlignLeading
	box.Add(container.NewBorder(nil, nil, toggle, nil, summaryL))
	box.Add(body)
	box.Refresh()
}

// formatHeaders — заголовки строками «Name: value».
func formatHeaders(h []services.HTTPHeader) string {
	lines := make([]string, 0, len(h))
	for _, p := range h {
		lines = append(lines, p.Name+": "+p.Value)
	}
	return strings.Join(lines, "\n")
}

// parseRequestHeaders — заголовки из поля Headers: строка «Имя: значение»,
// пустые строки пропускаются; строка без двоеточия или без имени — ok=false.
func parseRequestHeaders(text string) ([]services.HTTPHeader, bool) {
	var out []services.HTTPHeader
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		i := strings.Index(line, ":")
		if i <= 0 {
			return out, false
		}
		out = append(out, services.HTTPHeader{
			Name:  strings.TrimSpace(line[:i]),
			Value: strings.TrimSpace(line[i+1:]),
		})
	}
	return out, true
}

// monoLabel — выделяемый моноширинный текст с переносом.
func monoLabel(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Selectable = true
	l.Wrapping = fyne.TextWrapBreak
	l.TextStyle = fyne.TextStyle{Monospace: true}
	return l
}

// fillDiagnosticsResponse — секция Response: статус и время, цепочка
// редиректов, свёрнутые заголовки, тело (бинарное не рисуется), обрезка и
// адрес, к которому подключилось ядро.
func fillDiagnosticsResponse(box *fyne.Container, res services.URLViaOutboundResult, viaRouting, group bool) {
	box.Objects = nil
	box.Add(widget.NewSeparator())
	caption := locale.T("through this node in the running core")
	if group {
		caption = locale.T("through this group in the running core")
	}
	if viaRouting {
		caption = locale.T("by the routing rules of the running core")
	}
	box.Add(diagnosticsHeader(locale.T("Response"), caption))

	if res.Error != "" {
		l := newChainErrLabel()
		l.SetText(res.Error)
		l.Show()
		box.Add(l)
		box.Refresh()
		return
	}

	binary := services.IsBinaryBody(res.ContentType, res.Body, res.Truncated)
	text := ""
	if !binary {
		text = diagnosticsBodyText(res.Body)
	}

	// Не-2xx — результат, а не сбой: подсвечиваем иначе, но показываем тело.
	// Статус и время — в одной строке с «Headers (N)» (решение владельца
	// 30.11.2026: компактнее).
	statusLine := widget.NewLabel(fmt.Sprintf("%d · ", res.Status) + locale.Tf("%d ms", res.Elapsed.Milliseconds()))
	statusLine.Importance = widget.SuccessImportance
	if res.Status < 200 || res.Status > 299 {
		statusLine.Importance = widget.WarningImportance
	}
	copyText := fmt.Sprintf("%d\n%s\n\n%s", res.Status, formatHeaders(res.Headers), text)

	// Заголовки свёрнуты в «Headers (N)», раскрываются по нажатию.
	var headersBody *fyne.Container
	if len(res.Headers) > 0 {
		headersBody = container.NewVBox(monoLabel(formatHeaders(res.Headers)))
		if res.HeadersTruncated {
			headersBody.Add(diagnosticsCaption(locale.T("Headers were longer and got cut off.")))
		}
		headersBody.Hide()
		title := locale.Tf("Headers (%d)", len(res.Headers))
		var toggle *widget.Button
		toggle = widget.NewButtonWithIcon(title, theme.MenuExpandIcon(), func() {
			if headersBody.Visible() {
				headersBody.Hide()
				toggle.SetIcon(theme.MenuExpandIcon())
			} else {
				headersBody.Show()
				toggle.SetIcon(theme.MenuDropDownIcon())
			}
		})
		toggle.Importance = widget.LowImportance
		toggle.Alignment = widget.ButtonAlignLeading
		box.Add(container.NewHBox(toggle, statusLine))
	} else {
		box.Add(statusLine)
	}

	// Цепочка редиректов: каждый хоп — статус, адрес → Location.
	for _, r := range res.Redirects {
		l := fynewidget.NewLabel(fmt.Sprintf("%d · %s → %s", r.Status, r.Link, r.Location))
		l.Wrapping = fyne.TextWrapBreak
		l.Importance = widget.LowImportance
		box.Add(l)
	}
	if headersBody != nil {
		box.Add(headersBody)
	}

	// Тело — в рамке, копирование — в её правом верхнем углу.
	copyBtn := fynewidget.NewIconButton(theme.ContentCopyIcon(), locale.T("Copy"), func() { setClipboard(copyText) })
	copyBtn.Importance = widget.LowImportance
	framed := func(content fyne.CanvasObject) fyne.CanvasObject {
		bg := canvas.NewRectangle(theme.Color(uitheme.ColorCard))
		bg.CornerRadius = theme.InputRadiusSize()
		return container.NewStack(bg, content,
			container.NewBorder(container.NewHBox(layout.NewSpacer(), copyBtn), nil, nil, nil))
	}
	switch {
	case binary:
		box.Add(container.NewBorder(nil, nil, nil, copyBtn,
			diagnosticsCaption(locale.Tf("Binary body, %s bytes — not shown.", fmt.Sprint(len(res.Body))))))
	case text == "":
		box.Add(framed(monoLabel(locale.T("(empty response)"))))
	default:
		box.Add(framed(monoLabel(text)))
	}

	if res.Truncated {
		box.Add(diagnosticsCaption(locale.T("Response was longer and got cut off.")))
	}
	if res.RemoteAddr != "" {
		box.Add(diagnosticsCaption(locale.Tf("Connected to %s from inside the tunnel", res.RemoteAddr)))
	}
	box.Refresh()
}

// diagnosticsBodyText — тело как текст; не-UTF-8 байты заменяются: адрес
// произвольный, валидный UTF-8 не гарантирован.
func diagnosticsBodyText(b []byte) string {
	return strings.ToValidUTF8(string(b), "\uFFFD")
}

func diagnosticsCaption(text string) *fynewidget.Label {
	l := fynewidget.NewLabel(text)
	l.Importance = widget.LowImportance
	l.Wrapping = fyne.TextWrapWord
	return l
}

// diagnosticsHeader — «Заголовок  подпись серым» одной строкой. Подпись
// обрезается многоточием, а не переносится: в строке с заголовком перенос
// схлопнул бы её в столбик.
func diagnosticsHeader(title, caption string) fyne.CanvasObject {
	c := fynewidget.NewLabel(caption)
	c.Importance = widget.LowImportance
	c.Truncation = fyne.TextTruncateEllipsis
	return container.NewBorder(nil, nil, sectionHeader(title), nil, c)
}

// groupChainSep — разделитель цепочки вложенных групп в строке участника.
const groupChainSep = " → "

// newGroupMemberLabel — строка «через какой участник группы» (SPEC 200),
// скрыта, пока не известна.
func newGroupMemberLabel() *widget.Label {
	l := widget.NewLabel("")
	l.Wrapping = fyne.TextWrapWord
	l.Hide()
	return l
}

func showGroupMember(l *widget.Label, text string) {
	l.SetText(text)
	l.Show()
}

// groupStageMember — участник группы из дерева этапов ядра.
//
// Первый источник — selected у последней стадии group (у повтора failover —
// вторая попытка, её attr fallback_for — упавший узел). У вложенной группы стадия стоит на внутренней — тогда
// цепочка «внутренняя → узел». У ручной группы стадии group нет: тогда
// последняя стадия dial, в чьём via_group есть tag (узел — subject, перед
// ним группы из via_group после tag), затем attr inside (только WireGuard).
// "" — ядро участника не назвало.
func groupStageMember(stages map[uint32]services.ConnectionTestStage, tag string) (member, failed string) {
	last := func(ok func(services.ConnectionTestStage) bool) (services.ConnectionTestStage, bool) {
		var out services.ConnectionTestStage
		var outID uint32
		found := false
		for id, st := range stages {
			if ok(st) && (!found || id > outID) {
				out, outID, found = st, id, true
			}
		}
		return out, found
	}
	if g, ok := last(func(st services.ConnectionTestStage) bool {
		return st.Kind == "group" && st.Attrs["selected"] != ""
	}); ok {
		m := g.Attrs["selected"]
		if g.Subject != "" && g.Subject != tag {
			m = g.Subject + groupChainSep + m
		}
		// Повтор failover (SPEC 168 ядра): fallback_for — узел первой попытки.
		return m, g.Attrs["fallback_for"]
	}
	// Selector ядро разворачивает само в стадии dial: subject — реальный
	// узел, via_group — пройденные группы через запятую.
	if d, ok := last(func(st services.ConnectionTestStage) bool {
		return st.Kind == "dial" && st.Subject != "" && st.Subject != tag && viaGroupIndex(st.Attrs["via_group"], tag) >= 0
	}); ok {
		groups := splitViaGroup(d.Attrs["via_group"])
		chain := append([]string(nil), groups[viaGroupIndex(d.Attrs["via_group"], tag)+1:]...)
		return strings.Join(append(chain, d.Subject), groupChainSep), ""
	}
	// inside пишет только WireGuard: соединение внутри туннеля узла.
	if in, ok := last(func(st services.ConnectionTestStage) bool {
		return st.Attrs["inside"] != "" && st.Attrs["inside"] != tag
	}); ok {
		return in.Attrs["inside"], ""
	}
	return "", ""
}

func splitViaGroup(v string) []string {
	var out []string
	for _, g := range strings.Split(v, ",") {
		if g = strings.TrimSpace(g); g != "" {
			out = append(out, g)
		}
	}
	return out
}

// viaGroupIndex — позиция tag в via_group стадии dial; -1 — её там нет.
func viaGroupIndex(v, tag string) int {
	for i, g := range splitViaGroup(v) {
		if g == tag {
			return i
		}
	}
	return -1
}

// groupSelectionAtStart — выбор группы перед прогоном по GetGroups:
// вложенные группы разворачиваются по selected, пока тег — группа (до 8
// шагов). "" — ядро не ответило или группы нет.
func groupSelectionAtStart(ac *core.AppController, target core.CoreTarget, tag string) string {
	tr, ok := proxyTransportFor(ac, target)
	if !ok {
		return ""
	}
	lookup := services.GroupLookup(tr)
	var chain []string
	cur := tag
	for i := 0; i < 8; i++ {
		_, sel, err := lookup(cur)
		if err != nil || sel == "" || sel == cur {
			break
		}
		chain = append(chain, sel)
		cur = sel
	}
	return strings.Join(chain, groupChainSep)
}
