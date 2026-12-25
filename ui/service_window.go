package ui

import (
	"runtime"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	fynetooltip "github.com/dweymouth/fyne-tooltip"

	"singbox-launcher/core"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/lxdclient"
	"singbox-launcher/ui/components"
)

// Окно Service (SPEC 161 §5, SPEC 162 §4.2–§4.4): пульт и раннбук
// обслуживания демона. Шапка — диагноз (платформа, версия ядра, отвечает ли
// демон) и строка команд демона; под ней Troubleshooting — аккордеон по
// случаю: Not running, Core, Pairing, Reference, Suggested commands
// (+ Uninstall у локальной службы). Раскрыта одна секция — та, что выбрал
// диагноз; диагноз чистый — всё свёрнуто, и окно короткое. Тело окна
// (buildServiceView) встраивает и панель Local окна подключения.
//
// Окно обновляется само: источник зовёт onUpdate, окно сравнивает снапшот с
// прежним и перестраивает шапку и содержимое вкладок только при изменении.
// Виджеты с вводом и состоянием (приглашение, секрет, скачивание ядра,
// раскрытые секции, строки локальной службы) создаются один раз — иначе тик
// стирал бы введённое.

const (
	serviceWindowWidth  = 640
	serviceWindowHeight = 560
)

var (
	serviceWindowsMu sync.Mutex
	serviceWindows   = map[string]*serviceWindowEntry{}
)

type serviceWindowEntry struct {
	win  fyne.Window
	view *serviceView
}

// OpenServiceWindow открывает окно Service источника src на вкладке tab
// (serviceTabAuto — по диагнозу). Одно окно на src.Key(): повторный вызов
// поднимает открытое и переключает вкладку, если она задана явно.
func OpenServiceWindow(ac *core.AppController, src serviceSource, tab serviceTab) {
	if ac == nil || ac.UIService == nil || ac.UIService.Application == nil {
		return
	}
	key := src.Key()
	serviceWindowsMu.Lock()
	if e, ok := serviceWindows[key]; ok {
		serviceWindowsMu.Unlock()
		if tab != serviceTabAuto {
			e.view.selectTab(tab)
		}
		e.win.Show()
		e.win.RequestFocus()
		return
	}
	serviceWindowsMu.Unlock()

	win := ac.UIService.Application.NewWindow(locale.Tf("Service — %s", src.Snapshot().Title))
	view := newServiceView(ac, win, src, tab)
	win.SetContent(fynetooltip.AddWindowToolTipLayer(container.NewPadded(view.root), win.Canvas()))
	win.SetOnClosed(func() {
		view.dispose()
		fynetooltip.DestroyWindowToolTipLayer(win.Canvas())
		serviceWindowsMu.Lock()
		delete(serviceWindows, key)
		serviceWindowsMu.Unlock()
	})
	win.Resize(fyne.NewSize(serviceWindowWidth, serviceWindowHeight))
	fynewidget.CenterOnScreen(win)

	serviceWindowsMu.Lock()
	serviceWindows[key] = &serviceWindowEntry{win: win, view: view}
	serviceWindowsMu.Unlock()
	win.Show()
}

// serviceWindowOpen — открыто ли окно Service с этим ключом (heartbeat
// читает список команд машины только для открытого окна, SPEC 162 PLAN §5.7).
// Любой поток.
func serviceWindowOpen(key string) bool {
	serviceWindowsMu.Lock()
	defer serviceWindowsMu.Unlock()
	_, ok := serviceWindows[key]
	return ok
}

// CloseServiceWindow закрывает окно Service по ключу (машину удалили).
// UI-поток.
func CloseServiceWindow(key string) {
	serviceWindowsMu.Lock()
	e, ok := serviceWindows[key]
	serviceWindowsMu.Unlock()
	if ok {
		e.win.Close()
	}
}

// buildServiceView — тело окна Service для встраивания (панель Local окна
// подключения). dispose останавливает опрос источника; звать при закрытии
// окна-хозяина.
func buildServiceView(ac *core.AppController, win fyne.Window, src serviceSource, tab serviceTab) (fyne.CanvasObject, func()) { //nolint:unused // вызывается только из connection_local_daemon.go (//go:build darwin || windows)
	v := newServiceView(ac, win, src, tab)
	return v.root, v.dispose
}

// serviceView — состояние одного окна (или встроенного вида) Service.
type serviceView struct {
	ac  *core.AppController
	win fyne.Window
	src serviceSource

	snap     serviceSnapshot
	rendered bool
	disposed bool
	// wantTab — секция из вызова; autoSelected — стартовая секция уже
	// раскрыта (дальше раскрывает пользователь, тик её не угоняет).
	wantTab      serviceTab
	autoSelected bool

	root   *fyne.Container
	header *fyne.Container
	// acc — Troubleshooting. Секции (AccordionItem) создаются один раз, их
	// флаг Open живёт в самих элементах и переживает Refresh: перестройка
	// меняет только Title и содержимое прокрутки секции.
	acc   *widget.Accordion
	order []serviceTab
	items map[serviceTab]*widget.AccordionItem
	// bodies — содержимое секций. Своей прокрутки у секции нет: она растёт на
	// полную высоту, а прокручивается окно целиком.
	bodies map[serviceTab]*fyne.Container

	// Создаются один раз и переживают перестройку секций.
	rows       localServiceRows
	initSelect *widget.Select
	// stateLabel — строка состояния демона; во время ожидания update
	// строка команд пишет в неё «reconnecting… N s» каждую секунду.
	stateLabel *fynewidget.IconLabel
	cmdBar     *serviceCommandBar
	sections   map[string]*widget.Accordion
	pairForm   *servicePairForm
	secret     *widget.Entry
	// wheel — колесо над полями секций двигает окно.
	wheel    *components.WheelThrough
	download *targetCoreDownload
}

func newServiceView(ac *core.AppController, win fyne.Window, src serviceSource, tab serviceTab) *serviceView {
	v := &serviceView{
		ac: ac, win: win, src: src, wantTab: tab,
		items:    make(map[serviceTab]*widget.AccordionItem),
		bodies:   make(map[serviceTab]*fyne.Container),
		sections: make(map[string]*widget.Accordion),
		wheel:    components.NewWheelThrough(),
	}
	v.rows = src.LocalRows(win)
	for _, row := range []*fyne.CanvasObject{&v.rows.Install, &v.rows.Bootstrap, &v.rows.Restart,
		&v.rows.FreshInvite, &v.rows.Pair, &v.rows.Address, &v.rows.Secret, &v.rows.Uninstall} {
		if *row != nil {
			*row = v.wheel.Wrap(*row)
		}
	}
	v.order = []serviceTab{serviceTabNotRunning, serviceTabCore, serviceTabPairing, serviceTabReference, serviceTabSuggested}
	if v.rows.Uninstall != nil {
		v.order = append(v.order, serviceTabUninstall)
	}
	v.acc = widget.NewAccordion()
	v.acc.MultiOpen = false
	for _, t := range v.order {
		body := container.NewStack()
		if t == serviceTabUninstall {
			// Uninstall — готовая панель локального источника, не зависит от
			// снапшота и не перестраивается.
			body.Add(v.rows.Uninstall)
		}
		item := widget.NewAccordionItem(serviceTabName(t), fynewidget.NewFramedPanel(body))
		v.items[t], v.bodies[t] = item, body
		v.acc.Items = append(v.acc.Items, item)
	}
	v.initSelect = widget.NewSelect(serviceInitOptions(), nil)
	v.stateLabel = fynewidget.NewLevelLabel("", widget.MediumImportance)
	v.cmdBar = newServiceCommandBar(v)
	v.header = container.NewVBox()
	// Одна прокрутка на всё окно, место под её полосу — колонкой справа.
	scroll := container.NewVScroll(container.NewBorder(nil, nil, nil, components.NewScrollGutter(),
		container.NewVBox(v.header, v.acc)))
	v.wheel.SetScroll(scroll)
	v.root = container.NewStack(scroll)

	v.update(true)
	src.Poll(func() { v.update(false) })
	return v
}

func (v *serviceView) dispose() {
	if v.disposed {
		return
	}
	v.disposed = true
	v.cmdBar.dispose()
	v.src.StopPoll()
}

// update перечитывает снапшот и перестраивает окно, если он изменился.
func (v *serviceView) update(force bool) {
	if v.disposed {
		return
	}
	s := v.src.Snapshot()
	if !force && v.rendered && serviceSnapshotEqual(v.snap, s) {
		return
	}
	v.snap = s
	v.render()
}

// render перестраивает шапку и секции по v.snap, сохраняя раскрытую секцию
// и позицию прокрутки.
func (v *serviceView) render() {
	if v.disposed {
		return
	}
	v.rendered = true
	s := v.snap
	v.renderHeader()

	ssh, remote := v.src.SSH()
	in := core.ServiceRecipeInput{Platform: s.Platform, Paths: s.Paths, Running: s.Running, LocalGOOS: runtime.GOOS}
	if remote {
		in.SSH = ssh
	}
	if v.download != nil && v.download.matches(s.Platform.GOOS, s.Platform.GOARCH, s.Platform.Packed) {
		in.Uploaded = v.download.path()
	}
	c := &serviceTabCtx{
		v: v, s: s, rec: core.BuildServiceRecipes(in),
		run: &serviceRunner{win: v.win, wheel: v.wheel, remote: remote, ssh: ssh, init: s.Platform.Init, title: s.Title},
	}
	builders := map[serviceTab]func(*serviceTabCtx) fyne.CanvasObject{
		serviceTabNotRunning: buildNotRunningTab,
		serviceTabCore:       buildCoreTab,
		serviceTabPairing:    buildPairingTab,
		serviceTabReference:  buildReferenceTab,
		serviceTabSuggested:  buildSuggestedCommandsTab,
	}
	titles, first := serviceDiagnosis(s)
	for _, t := range v.order {
		if build, ok := builders[t]; ok {
			body := v.bodies[t]
			body.Objects = []fyne.CanvasObject{build(c)}
			body.Refresh()
		}
		title := serviceTabName(t)
		if d := titles[t]; d != "" {
			title = d
		}
		v.items[t].Title = title
	}
	// Refresh не трогает AccordionItem.Open: раскрытая секция остаётся
	// раскрытой (Fyne 2.8 widget/accordion.go — флаг живёт в элементе).
	v.acc.Refresh()

	if !v.autoSelected && s.Loaded {
		v.autoSelected = true
		t := v.wantTab
		if t == serviceTabAuto {
			t = first
		}
		v.selectTab(t)
	}
}

// selectTab раскрывает секцию (serviceTabAuto — по диагнозу,
// serviceTabNone — свернуть все).
func (v *serviceView) selectTab(t serviceTab) {
	if t == serviceTabAuto {
		_, t = serviceDiagnosis(v.snap)
	}
	if t == serviceTabNone {
		v.acc.CloseAll()
		return
	}
	for i, ot := range v.order {
		if ot == t {
			v.acc.Open(i)
			return
		}
	}
}

// renderHeader — шапка (SPEC 161 §5.1, SPEC 162 PLAN §5.1).
func (v *serviceView) renderHeader() {
	s := v.snap
	// Строка команд — первой: по снапшоту она может перейти в ожидание
	// update, и строка состояния ниже должна это уже видеть.
	v.cmdBar.apply(s)
	objs := make([]fyne.CanvasObject, 0, 12)

	platformLine := serviceNoteLabel(locale.Tf("%s · %s/%s · service %s (%s)", serviceOSLabel(s.Platform),
		s.Platform.GOOS, s.Platform.GOARCH, core.ServiceName, string(s.Platform.Init)), widget.MediumImportance)
	if s.Platform.ServiceKnown && !s.Platform.Service {
		// Паспорт: демон запущен не под init-системой (SPEC 162 §4.1).
		platformLine = serviceNoteLabel(locale.Tf("%s · %s/%s · service %s (%s, not installed as a service)", serviceOSLabel(s.Platform),
			s.Platform.GOOS, s.Platform.GOARCH, core.ServiceName, string(s.Platform.Init)), widget.WarningImportance)
	}
	left := container.NewVBox(platformLine)
	if s.InitChoice {
		v.initSelect.OnChanged = nil
		v.initSelect.SetSelected(serviceInitOption(s.Platform.Init))
		v.initSelect.OnChanged = v.onInitChanged
		left.Add(container.NewHBox(widget.NewLabel(locale.T("Init system:")), fynewidget.FitSelect(v.initSelect)))
	}
	guides := serviceGuidesRow(v.win, locale.T("Guides:"), serviceHeaderGuides(s.Platform)...)
	objs = append(objs, container.NewBorder(nil, nil, nil, guides, left))

	objs = append(objs, serviceCoreHeaderLine(s))
	line, importance := serviceStateLine(s)
	if wait := v.cmdBar.reconnectLine(); wait != "" {
		// Ожидание update: обрыв штатный, «✖ Not answering» не пишем.
		line, importance = wait, widget.WarningImportance
	}
	if line != "" {
		v.stateLabel.SetLevel(line, importance)
		objs = append(objs, v.stateLabel)
	}
	if s.InterruptedApply {
		objs = append(objs, serviceNoteLabel(interruptedApplyText(s.CoreCloseTimeout), widget.WarningImportance))
	}
	for _, line := range servicePathProblemLines(s.PathProblems) {
		objs = append(objs, serviceNoteLabel(line, widget.WarningImportance))
	}
	if s.ServiceNote != "" {
		importance := widget.WarningImportance
		if s.ServiceNoteDanger {
			importance = widget.DangerImportance
		}
		objs = append(objs, fynewidget.NewLevelLabel(s.ServiceNote, importance))
	}
	objs = append(objs, widget.NewSeparator(), v.cmdBar.object(), widget.NewSeparator())
	if ssh, remote := v.src.SSH(); remote {
		objs = append(objs, serviceStepTitle(locale.Tf("Troubleshooting · commands run via ssh %s", ssh.String())))
	} else {
		objs = append(objs, serviceStepTitle(locale.T("Troubleshooting · commands run on this computer")))
	}
	v.header.Objects = objs
	v.header.Refresh()
}

func (v *serviceView) onInitChanged(option string) {
	init := serviceInitFromOption(option)
	if init == v.snap.Platform.Init {
		return
	}
	if err := v.src.SetInit(init); err != nil {
		debuglog.WarnLog("service window: set init %q: %v", init, err)
		dialogs.ShowError(v.win, err)
	}
	v.update(true)
}

// serviceCoreHeaderLine — «Core <running> (required <req>)».
func serviceCoreHeaderLine(s serviceSnapshot) fyne.CanvasObject {
	req := constants.RequiredCoreVersion
	switch {
	case s.Running == "":
		return serviceNoteLabel(locale.Tf("Core version unknown (required %s)", req), widget.MediumImportance)
	case serviceCoreVerdict(s) == core.CoreVersionOlder:
		return fynewidget.NewLevelLabel(locale.Tf("Core %s (required %s)", s.Running, req), widget.WarningImportance)
	case serviceCoreVerdict(s) == core.CoreVersionUnknown:
		return serviceNoteLabel(locale.Tf("Core %s (required %s — cannot compare)", s.Running, req), widget.MediumImportance)
	}
	return serviceNoteLabel(locale.Tf("Core %s (required %s)", s.Running, req), widget.MediumImportance)
}

// serviceStateLine — отвечает ли демон: зелёная, красная или нейтральная
// строка шапки.
func serviceStateLine(s serviceSnapshot) (string, widget.Importance) {
	switch {
	case !s.Loaded:
		return locale.T("Checking the daemon…"), widget.MediumImportance
	case !s.Connected && s.Local == nil:
		return locale.T("Not connected — press Connect on the machine's row to check the daemon. The commands below use the last known paths."), widget.MediumImportance
	case !s.Connected:
		return "", widget.MediumImportance
	case s.Reachable:
		line := locale.T("Answers")
		if up := serviceAgeLabel(s.Uptime); up != "" {
			line += " · " + locale.Tf("uptime %s", up)
		}
		if s.CoreStatus != "" {
			line += " · " + locale.Tf("core %s", s.CoreStatus)
		}
		return line, widget.SuccessImportance
	}
	if servicePairingBroken(s.Reach) {
		return locale.Tf("The daemon refuses this launcher: %s", s.Err), widget.DangerImportance
	}
	line := locale.Tf("Not answering: %s", s.Err)
	if since := serviceSinceLabel(s.DownSince); since != "" {
		line = locale.Tf("Not answering for %s: %s", since, s.Err)
	}
	if s.Attempts > 0 {
		line += " " + locale.Tf("(%d failed checks in a row)", s.Attempts)
	}
	return line, widget.DangerImportance
}

func serviceTabName(t serviceTab) string {
	switch t {
	case serviceTabNotRunning:
		return locale.T("Not running")
	case serviceTabCore:
		return locale.T("Core")
	case serviceTabPairing:
		return locale.T("Pairing")
	case serviceTabReference:
		return locale.T("Reference")
	case serviceTabUninstall:
		return locale.T("Uninstall")
	case serviceTabSuggested:
		return locale.T("Suggested commands")
	}
	return ""
}

// Варианты выбора init-системы Linux-машины.
const (
	serviceInitOptionProcd   = "OpenWrt (procd)" // l10n-exempt: product name
	serviceInitOptionSystemd = "systemd"         // l10n-exempt: product name
)

func serviceInitOptions() []string {
	return []string{serviceInitOptionProcd, serviceInitOptionSystemd}
}

func serviceInitOption(init core.ServiceInit) string {
	if init == core.ServiceInitProcd {
		return serviceInitOptionProcd
	}
	return serviceInitOptionSystemd
}

func serviceInitFromOption(option string) core.ServiceInit {
	if option == serviceInitOptionProcd {
		return core.ServiceInitProcd
	}
	return core.ServiceInitSystemd
}

// section — свёрнутая секция (опасное и редкое). Accordion создаётся один
// раз на key: раскрытие переживает перестройку вкладки, меняется только
// содержимое.
func (v *serviceView) section(key, title string, content fyne.CanvasObject) fyne.CanvasObject {
	if acc, ok := v.sections[key]; ok {
		acc.Items[0].Title = title
		acc.Items[0].Detail = content
		acc.Refresh()
		return acc
	}
	acc := widget.NewAccordion(widget.NewAccordionItem(title, content))
	v.sections[key] = acc
	return acc
}

// coreDownload — шаг скачивания ядра под платформу машины (один на окно;
// пересоздаётся, если платформу машины или сжатость её ядра поменяли).
// Суффикс ассета из паспорта приехал позже — подхватывается до следующего
// скачивания.
func (v *serviceView) coreDownload(p core.ServicePlatform) *targetCoreDownload {
	if v.download == nil || !v.download.matches(p.GOOS, p.GOARCH, p.Packed) {
		v.download = newTargetCoreDownload(v.ac, v.win, p.GOOS, p.GOARCH, p.Platform, p.Packed, v.render)
	} else if !v.download.busy {
		v.download.platform = p.Platform
	}
	return v.download
}

// servicePairForm — поля сопряжения машины (вкладка Pairing): приглашение,
// необязательные адрес и секрет, кнопка и статус. Живёт в окне.
type servicePairForm struct {
	invite, addr, secret *widget.Entry
	btn                  *widget.Button
	status               *widget.Label
	advanced             *widget.Accordion
}

func (v *serviceView) pairFormFor() *servicePairForm {
	if v.pairForm != nil {
		return v.pairForm
	}
	f := &servicePairForm{}
	f.invite = widget.NewEntry()
	f.invite.SetPlaceHolder(locale.T("address#fingerprint#code"))
	f.addr = widget.NewEntry()
	f.addr.SetPlaceHolder(locale.T("host:port — leave empty to keep the current address"))
	f.secret = widget.NewPasswordEntry()
	f.secret.SetPlaceHolder(locale.T("only for a plain-h2c daemon; leave empty for mTLS"))
	f.status = widget.NewLabel("")
	f.status.Wrapping = fyne.TextWrapWord
	f.status.Hide()
	f.advanced = widget.NewAccordion(widget.NewAccordionItem(locale.T("Advanced (address, secret)"),
		v.wheel.Wrap(widget.NewForm(
			widget.NewFormItem(locale.T("Address"), f.addr),
			widget.NewFormItem(locale.T("Secret"), f.secret),
		))))
	f.btn = widget.NewButton(locale.T("Pair"), v.onPair)
	f.btn.Importance = widget.HighImportance
	v.pairForm = f
	return f
}

func (v *serviceView) onPair() {
	f := v.pairForm
	invite := strings.TrimSpace(f.invite.Text)
	if invite == "" {
		f.status.SetText(locale.T("Paste the invite printed by the daemon."))
		f.status.Show()
		return
	}
	// Re-pair перевыпускает клиентский ключ — прежний мандат становится
	// мусором на машине; отменить нечем, поэтому спрашиваем.
	dialogs.ShowConfirm(v.win, locale.T("Re-pair machine"), locale.Tf(repairConfirmBodyText, v.snap.Title), func(ok bool) {
		if !ok {
			return
		}
		f.btn.Disable()
		f.status.SetText(locale.T("Re-pairing…"))
		f.status.Show()
		v.src.Pair(invite, f.addr.Text, f.secret.Text, func(err error) {
			f.btn.Enable()
			if err != nil {
				f.status.SetText(locale.Tf("Pairing failed: %v", err))
				return
			}
			f.invite.SetText("")
			f.status.SetText(locale.T("Paired. A new client key was issued; connect again."))
			v.update(true)
		})
	})
}

// secretEntryFor — поле Bearer-секрета plain-режима машины.
func (v *serviceView) secretEntryFor() *widget.Entry {
	if v.secret == nil {
		v.secret = widget.NewPasswordEntry()
		v.secret.SetPlaceHolder(locale.T("Bearer secret (only for a daemon without TLS)"))
	}
	return v.secret
}

// interruptedApplyText — строка шапки окна Service при interrupted_apply.
// Демон lx.53 сообщает core_close_timeout, когда новый конфиг не применён
// потому, что старое ядро не закрылось в срок, а не потому, что новое не
// стартовало: тогда «rolled back» было бы ложью.
func interruptedApplyText(t *lxdclient.CoreCloseTimeout) string {
	if t == nil {
		return locale.T("The last deploy did not start: the core rolled back to the last-good config.")
	}
	return locale.Tf("The old core did not close within %d s (%s); the daemon restarted with the last working config. The new config was not applied.", t.WaitedSeconds, t.Operation)
}

// interruptedApplyTip — то же для подсказки красной точки на Configure.
func interruptedApplyTip(t *lxdclient.CoreCloseTimeout) string {
	if t == nil {
		return locale.T("The last deploy did not start: the core rolled back to the last-good config. Details are in the machine's info.")
	}
	return locale.Tf("The old core did not close within %d s (%s); the daemon restarted with the last working config. The new config was not applied. Details are in the machine's info.", t.WaitedSeconds, t.Operation)
}

// servicePathProblemLines — строки шапки окна Service о выключенном демоном
// (path_problems): «Turned off: <что выключено> — <папка>: <что не так>»,
// тексты демона как есть.
func servicePathProblemLines(problems []lxdclient.PathProblem) []string {
	out := make([]string, 0, len(problems))
	for _, p := range problems {
		out = append(out, locale.Tf("Turned off: %s — %s: %s", p.Off, p.Path, p.Problem))
	}
	return out
}
