// File diagnostics_tools.go — окно «Diagnostics» одного ядра (своё или
// удалённой машины): вкладки URL check, STUN и Network quality (SPEC 198,
// ui/diagnostics_network_quality.go). Открывается кнопкой рядом с
// профайлером — под Start/Stop на Local и у машины на Remote (решения
// владельца 30.11.2026: инструменты проверяют конкретное ядро, настройки — внутри).
//
// URL check — проверка соединения работающего ядра к адресу по его правилам
// маршрутизации: дерево этапов (правило, группа, узел, соединение, TLS, HTTP)
// и ответ сервера. STUN — внешний адрес, задержка и тип NAT: в daemon-режиме
// меряет ядро (StartSTUNTest) через исходящий по умолчанию или выбранный узел,
// в classic — прежний запрос лаунчера (напрямую или через системный SOCKS5).
package ui

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	"singbox-launcher/ui/components"
)

// stunServers — готовые STUN-серверы поля Server
// (core/services/assets/diagnostics_targets.json), как адреса у URL check:
// выбор подписи ставит в поле адрес.
var stunServers = services.STUNServers

// stunRecent — недавние адреса STUN, новые сверху; живут до выхода из
// приложения и общие для всех окон Diagnostics.
var (
	stunRecentMu sync.Mutex
	stunRecent   []string
)

func rememberSTUNServer(addr string) {
	stunRecentMu.Lock()
	defer stunRecentMu.Unlock()
	out := []string{addr}
	for _, r := range stunRecent {
		if r != addr && len(out) < diagnosticsRecentMax {
			out = append(out, r)
		}
	}
	stunRecent = out
}

func stunServerOptions() []string {
	stunRecentMu.Lock()
	defer stunRecentMu.Unlock()
	opts := make([]string, 0, len(stunServers)+1+len(stunRecent))
	for _, c := range stunServers {
		opts = append(opts, c.Label)
	}
	if len(stunRecent) > 0 {
		opts = append(opts, diagnosticsDivider)
		opts = append(opts, stunRecent...)
	}
	return opts
}

const alwaysOnlineSTUNURL = "https://github.com/pradt2/always-online-stun?tab=readme-ov-file#always-online-stun-servers"

// openCoreDiagnosticsWindow — окно Diagnostics ядра target; subject — имя в
// заголовке («This computer» или имя машины).
func openCoreDiagnosticsWindow(ac *core.AppController, target core.CoreTarget, subject string) {
	win := ac.UIService.Application.NewWindow(locale.T("Diagnostics") + " — " + subject)
	nq, stopNQ := networkQualityContent(ac, target)
	tabs := container.NewAppTabs(
		container.NewTabItem(locale.T("URL check"), urlCheckContent(ac, target)),
		container.NewTabItem(locale.T("STUN [UDP]"), stunContent(ac, target)),
		container.NewTabItem(locale.T("Network Quality"), nq),
	)
	win.SetOnClosed(func() {
		stopNQ()
		fynewidget.DestroyWindowToolTipLayer(win)
	})
	fynewidget.SetWindowContent(win, tabs)
	win.Resize(fyne.NewSize(620, 640))
	fynewidget.CenterOnScreen(win)
	win.Show()
}

// coreToolsAvailable — ядро target отвечает по gRPC (daemon или машина).
func coreToolsAvailable(ac *core.AppController, target core.CoreTarget) (services.ProxyTransport, bool) {
	tr, ok := proxyTransportFor(ac, target)
	if !ok {
		return nil, false
	}
	if target.Scope == services.ScopeLocal && ac.BackendMode() != core.BackendDaemon {
		return nil, false
	}
	return tr, true
}

// urlCheckContent — вкладка URL check: проверка ядра по его правилам.
func urlCheckContent(ac *core.AppController, target core.CoreTarget) fyne.CanvasObject {
	body := container.NewVBox()
	tr, ok := coreToolsAvailable(ac, target)
	if _, canTest := tr.(services.ConnectionTestSource); !ok || !canTest {
		l := widget.NewLabel(locale.T("URL check needs the daemon mode."))
		l.Wrapping = fyne.TextWrapWord
		body.Add(l)
	} else {
		var scroll *container.Scroll
		wheel := components.NewWheelThrough()
		buildDiagnosticsCheck(ac, target, body, wheel, "", false, diagHistoryFor(diagHistoryURL, target), func() {
			if scroll != nil {
				scroll.ScrollToTop()
			}
		})
		scroll = wheelScrollGutter(body, wheel)
		return scroll
	}
	return withScrollGutter(body)
}

// newSTUNServerField — поле Server: свой адрес вписывается, ▾ даёт готовые
// серверы по имени и недавние адреса.
func newSTUNServerField() *widget.SelectEntry {
	serverEntry := widget.NewSelectEntry(stunServerOptions())
	serverEntry.SetPlaceHolder(constants.DefaultSTUNServer)
	serverEntry.SetText(stunServerAddr)
	lastServer := serverEntry.Text
	serverEntry.OnChanged = func(text string) {
		if text == diagnosticsDivider {
			serverEntry.SetText(lastServer)
			return
		}
		for _, c := range stunServers {
			if text == c.Label {
				serverEntry.SetText(c.Value)
				return
			}
		}
		lastServer = text
	}
	return serverEntry
}

// takeSTUNServer — адрес из поля (пустое = по умолчанию); запоминается как
// текущий и в недавних, список поля обновляется.
func takeSTUNServer(serverEntry *widget.SelectEntry) string {
	server := strings.TrimSpace(serverEntry.Text)
	if server == "" {
		server = constants.DefaultSTUNServer
	}
	stunServerAddr = server
	rememberSTUNServer(server)
	serverEntry.SetOptions(stunServerOptions())
	return server
}

// buildNodeSTUNCheck — секция STUN [UDP] вкладки Diagnostics узла: ядро шлёт
// STUN через этот узел — внешний адрес, задержка и тип NAT. Без поддержки
// STUN у ядра секции нет.
//
// group — tag это группа: ядро не отдаёт этапов STUN через тег, поэтому над
// итогом — выбор группы на старте прогона (SPEC 200).
func buildNodeSTUNCheck(ac *core.AppController, target core.CoreTarget, body *fyne.Container, wheel *components.WheelThrough, tag string, group bool) {
	tr, ok := coreToolsAvailable(ac, target)
	if !ok {
		return
	}
	coreSrc, ok := tr.(services.STUNTestSource)
	if !ok {
		return
	}
	serverEntry := newSTUNServerField()
	result := container.NewVBox()
	errL := newChainErrLabel()
	viaL := newGroupMemberLabel()
	var run *widget.Button
	run = widget.NewButtonWithIcon(locale.T("Run"), theme.MediaPlayIcon(), func() {
		server := takeSTUNServer(serverEntry)
		errL.Hide()
		viaL.Hide()
		result.Objects = nil
		result.Refresh()
		run.Disable()
		run.SetText(locale.T("Running…"))
		go func() {
			if group {
				if atStart := groupSelectionAtStart(ac, target, tag); atStart != "" {
					text := locale.Tf("Selected at start: %s", atStart)
					fyne.Do(func() { showGroupMember(viaL, text) })
				}
			}
			res, err := coreSrc.STUNTest(context.Background(), server, tag, func(p services.STUNProgress) {
				fyne.Do(func() { fillSTUNResult(result, p) })
			})
			fyne.Do(func() {
				run.SetText(locale.T("Run"))
				run.Enable()
				if err == nil && res.Error != "" {
					err = errors.New(res.Error)
				}
				if err != nil {
					debuglog.WarnLog("stun: node %s: %v", tag, err)
					errL.SetText(locale.Tf("The core could not run the STUN test through %s: %v", tag, err))
					errL.Show()
					return
				}
				fillSTUNResult(result, res)
			})
		}()
	})
	run.Importance = widget.HighImportance

	body.Add(widget.NewSeparator())
	stunCaption := locale.T("UDP request is sent through this node")
	if group {
		stunCaption = locale.T("UDP request is sent through the group's current selection")
	}
	body.Add(diagnosticsHeader(locale.T("STUN [UDP]"), stunCaption))
	body.Add(wheel.Wrap(container.NewBorder(nil, nil, infoKeyCell(locale.T("Server")), run, serverEntry)))
	body.Add(errL)
	body.Add(viaL)
	body.Add(result)
}

// stunContent — вкладка STUN. Первый путь — ядром по правилам маршрутизации,
// дальше узлы и группы (тогда же тип NAT); для своего компьютера последним —
// проверка лаунчера без ядра (работает в любом режиме).
func stunContent(ac *core.AppController, target core.CoreTarget) fyne.CanvasObject {
	local := target.Scope == services.ScopeLocal

	serverEntry := newSTUNServerField()
	helpBtn := fynewidget.NewIconButton(theme.HelpIcon(), locale.T("Help"), func() {
		if err := platform.OpenURL(alwaysOnlineSTUNURL); err != nil {
			debuglog.ErrorLog("stun: open STUN list: %v", err)
		}
	})
	helpBtn.Importance = widget.LowImportance

	tr, coreOK := coreToolsAvailable(ac, target)
	coreSrc, viaCore := tr.(services.STUNTestSource)
	viaCore = viaCore && coreOK

	directPath := locale.T("This computer (without the core)")
	defaultPath := locale.T("Core: routing rules")
	// Путь без ядра — редкий, последним (решение владельца 01.12.2026);
	// первым и по умолчанию — по правилам ядра.
	var opts []string
	if viaCore {
		opts = append(opts, defaultPath)
		if ac.APIService != nil {
			for _, p := range ac.APIService.ProxiesListIn(target.Scope) {
				opts = append(opts, p.Name)
			}
		}
	}
	if local {
		opts = append(opts, directPath)
	}
	if len(opts) == 0 {
		l := widget.NewLabel(locale.T("The machine's core does not answer."))
		l.Wrapping = fyne.TextWrapWord
		return container.NewVBox(l)
	}
	pathSel := widget.NewSelect(opts, nil)
	pathSel.SetSelected(opts[0])
	wheel := components.NewWheelThrough()
	rows := []fyne.CanvasObject{
		wheel.Wrap(container.NewBorder(nil, nil, infoKeyCell(locale.T("Server")), helpBtn, serverEntry)),
		container.NewBorder(nil, nil, infoKeyCell(locale.T("Through")), nil, pathSel),
	}
	if local && runtime.GOOS == "darwin" {
		socksCheck := widget.NewCheck(locale.T("Use system SOCKS5 proxy"), func(on bool) { stunUseSOCKS5OnMac = on })
		socksCheck.SetChecked(stunUseSOCKS5OnMac)
		if pathSel.Selected != directPath {
			socksCheck.Hide()
		}
		rows = append(rows, socksCheck)
		pathSel.OnChanged = func(sel string) {
			if sel == directPath {
				socksCheck.Show()
			} else {
				socksCheck.Hide()
			}
		}
	}

	result := container.NewVBox()
	// Этапы route/group/dial теста по правилам (ядро с lx.42-rc.1) — тем же
	// деревом, что у URL check; у старого ядра и у явного узла их нет.
	stagesBox := container.NewVBox()
	errL := newChainErrLabel()
	savedL := diagnosticsCaption("")
	savedL.Hide()
	clearResults := func() {
		errL.Hide()
		savedL.Hide()
		result.Objects = nil
		result.Refresh()
		stagesBox.Objects = nil
		stagesBox.Refresh()
	}
	var scroll *container.Scroll
	// История прогонов (SPEC 199): нажатие показывает сохранённый результат.
	history := newDiagHistoryBlock(diagHistoryFor(diagHistorySTUN, target), func(e *diagHistoryEntry) {
		saved, ok := e.Payload.(stunSaved)
		if !ok {
			return
		}
		serverEntry.SetText(saved.Server)
		for _, o := range pathSel.Options {
			if o == saved.Path {
				pathSel.SetSelected(o)
				break
			}
		}
		clearResults()
		if len(saved.Stages) > 0 {
			fillDiagnosticsStages(stagesBox, saved.Stages, &services.ConnectionTestResult{
				RootCause:       saved.Res.RootCause,
				StagesTruncated: saved.Res.StagesTruncated,
			})
		}
		switch {
		case saved.ErrText != "":
			errL.SetText(saved.ErrText)
			errL.Show()
		case saved.Direct:
			fillSTUNDirectResult(result, saved.IP, saved.How)
		default:
			fillSTUNResult(result, saved.Res)
		}
		savedL.SetText(diagSavedCaption(e))
		savedL.Show()
		if scroll != nil {
			scroll.ScrollToTop()
		}
	})
	var run *widget.Button
	run = widget.NewButtonWithIcon(locale.T("Run"), theme.MediaPlayIcon(), func() {
		server := takeSTUNServer(serverEntry)
		clearResults()
		stages := map[uint32]services.ConnectionTestStage{}
		run.Disable()
		run.SetText(locale.T("Running…"))
		history.setEnabled(false)
		path := pathSel.Selected
		record := func(saved stunSaved) {
			text, level := stunResultText(saved)
			history.add(&diagHistoryEntry{
				At: time.Now(), Title: server + " · " + path, Result: text, Level: level, Payload: saved,
			})
		}
		done := func() {
			run.SetText(locale.T("Run"))
			run.Enable()
			history.setEnabled(true)
		}
		if pathSel.Selected != directPath {
			tag := ""
			if pathSel.Selected != defaultPath {
				tag = pathSel.Selected
			}
			through := pathSel.Selected
			go func() {
				res, err := coreSrc.STUNTest(context.Background(), server, tag, func(p services.STUNProgress) {
					fyne.Do(func() {
						if p.Stage != nil {
							stages[p.Stage.ID] = *p.Stage
							fillDiagnosticsStages(stagesBox, stages, nil)
						}
						fillSTUNResult(result, p)
					})
				})
				fyne.Do(func() {
					done()
					if len(stages) > 0 {
						fillDiagnosticsStages(stagesBox, stages, &services.ConnectionTestResult{
							RootCause:       res.RootCause,
							StagesTruncated: res.StagesTruncated,
						})
					}
					if err == nil && res.Error != "" {
						err = errors.New(res.Error)
					}
					saved := stunSaved{Server: server, Path: path, Res: res, Stages: stages}
					if err != nil {
						debuglog.WarnLog("stun: %s: %v", through, err)
						errL.SetText(locale.Tf("The core could not run the STUN test through %s: %v", through, err))
						errL.Show()
						saved.ErrText = errL.Text
						record(saved)
						return
					}
					fillSTUNResult(result, res)
					record(saved)
				})
			}()
			return
		}
		go func() {
			ip, usedProxy, err := checkSTUN(server, stunUseSOCKS5OnMac)
			fyne.Do(func() {
				done()
				if err != nil {
					errL.SetText(err.Error())
					errL.Show()
					record(stunSaved{Server: server, Path: path, Direct: true, ErrText: err.Error()})
					return
				}
				how := locale.T("direct connection")
				if usedProxy {
					how = locale.T("through the system SOCKS5 proxy")
				}
				fillSTUNDirectResult(result, ip, how)
				record(stunSaved{Server: server, Path: path, Direct: true, IP: ip, How: how})
			})
		}()
	})
	run.Importance = widget.HighImportance

	body := container.NewVBox(rows...)
	body.Add(container.NewBorder(nil, nil, nil, run))
	body.Add(errL)
	body.Add(savedL)
	body.Add(stagesBox)
	body.Add(result)
	body.Add(history.box)
	scroll = wheelScrollGutter(body, wheel)
	return scroll
}

// stunSaved — сохранённый прогон STUN для показа из истории (SPEC 199).
type stunSaved struct {
	Server, Path string
	Res          services.STUNProgress
	Stages       map[uint32]services.ConnectionTestStage
	ErrText      string
	// Direct — путь без ядра: только внешний адрес и способ (How).
	Direct  bool
	IP, How string
}

// stunResultText — итог прогона строкой истории: внешний адрес и тип NAT
// (формат общий с LxBox 778). Тип не определён — предупреждение; путь без
// ядра тип NAT не меряет по устройству, там успех.
func stunResultText(s stunSaved) (string, int) {
	switch {
	case s.ErrText != "":
		return s.ErrText, diagLevelError
	case s.Direct:
		return s.IP, diagLevelSuccess
	}
	text := s.Res.ExternalAddr
	if !s.Res.NATTypeSupported {
		return text, diagLevelWarning
	}
	m := s.Res.NATMapping
	switch {
	case m == services.NATMappingEndpointIndependent && s.Res.NATFiltering == services.NATFilteringEndpointIndependent:
		return text + " · " + locale.T("Open NAT"), diagLevelSuccess
	case m == services.NATMappingEndpointIndependent:
		return text + " · " + locale.T("Restricted NAT"), diagLevelSuccess
	case m == services.NATMappingAddressDependent || m == services.NATMappingAddressAndPortDependent:
		return text + " · " + locale.T("Symmetric NAT"), diagLevelWarning
	}
	return text, diagLevelWarning
}

// fillSTUNDirectResult — итог пути без ядра: внешний адрес и способ.
func fillSTUNDirectResult(box *fyne.Container, ip, how string) {
	box.Objects = nil
	box.Add(stunRow(locale.T("External address"), ip, true))
	box.Add(diagnosticsCaption(how + " · " + locale.T("NAT type is measured by the core in the daemon mode.")))
	box.Refresh()
}

// stunRow — «ключ  значение» с копированием значения.
func stunRow(key, value string, copyable bool) fyne.CanvasObject {
	v := widget.NewLabel(value)
	v.Selectable = true
	var right fyne.CanvasObject
	if copyable && value != "" {
		b := fynewidget.NewIconButton(theme.ContentCopyIcon(), locale.T("Copy"), func() { setClipboard(value) })
		b.Importance = widget.LowImportance
		right = b
	}
	return container.NewBorder(nil, nil, infoKeyCell(key), right, v)
}

// fillSTUNResult — внешний адрес, задержка, NAT и вывод о звонках и играх.
func fillSTUNResult(box *fyne.Container, p services.STUNProgress) {
	box.Objects = nil
	if p.ExternalAddr != "" {
		box.Add(stunRow(locale.T("External address"), p.ExternalAddr, true))
	}
	if p.Latency > 0 {
		box.Add(stunRow(locale.T("Latency"), fmt.Sprintf("%d ms", p.Latency.Milliseconds()), false))
	}
	if !p.Final {
		phase := locale.T("Checking…")
		switch p.Phase {
		case services.STUNPhaseMapping:
			phase = locale.T("Checking NAT mapping…")
		case services.STUNPhaseFiltering:
			phase = locale.T("Checking NAT filtering…")
		}
		box.Add(diagnosticsCaption(phase))
		box.Refresh()
		return
	}
	if !p.NATTypeSupported {
		box.Add(diagnosticsCaption(locale.T("NAT type was not determined: the server or the path does not support it.")))
		box.Refresh()
		return
	}
	box.Add(stunRow(locale.T("NAT mapping"), natKindText(p.NATMapping, true), false))
	box.Add(stunRow(locale.T("NAT filtering"), natKindText(p.NATFiltering, false), false))
	verdict, imp := natVerdict(p.NATMapping, p.NATFiltering)
	l := widget.NewLabel(verdict)
	l.Wrapping = fyne.TextWrapWord
	l.Importance = imp
	box.Add(l)
	box.Refresh()
}

func natKindText(v int, mapping bool) string {
	ei, ad, apd := services.NATFilteringEndpointIndependent, services.NATFilteringAddressDependent, services.NATFilteringAddressAndPortDependent
	if mapping {
		ei, ad, apd = services.NATMappingEndpointIndependent, services.NATMappingAddressDependent, services.NATMappingAddressAndPortDependent
	}
	switch v {
	case ei:
		return locale.T("endpoint-independent")
	case ad:
		return locale.T("address-dependent")
	case apd:
		return locale.T("address and port dependent")
	}
	return locale.T("unknown")
}

// natVerdict — годится ли NAT для звонков и игр (P2P по UDP).
func natVerdict(mapping, filtering int) (string, widget.Importance) {
	switch {
	case mapping == services.NATMappingEndpointIndependent && filtering == services.NATFilteringEndpointIndependent:
		return locale.T("Open NAT: peer-to-peer calls and games work."), widget.SuccessImportance
	case mapping == services.NATMappingEndpointIndependent:
		return locale.T("Restricted NAT: calls and games usually work."), widget.SuccessImportance
	case mapping == services.NATMappingAddressDependent || mapping == services.NATMappingAddressAndPortDependent:
		return locale.T("Symmetric NAT: peer-to-peer calls and games may fail or go through relays."), widget.WarningImportance
	}
	return locale.T("NAT type is unknown."), widget.MediumImportance
}
