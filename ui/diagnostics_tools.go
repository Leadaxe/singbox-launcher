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
	win.SetOnClosed(stopNQ)
	win.SetContent(tabs)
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
		buildDiagnosticsCheck(ac, target, body, "")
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
func buildNodeSTUNCheck(ac *core.AppController, target core.CoreTarget, body *fyne.Container, tag string) {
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
	var run *widget.Button
	run = widget.NewButtonWithIcon(locale.T("Run"), theme.MediaPlayIcon(), func() {
		server := takeSTUNServer(serverEntry)
		errL.Hide()
		result.Objects = nil
		result.Refresh()
		run.Disable()
		run.SetText(locale.T("Running…"))
		go func() {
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
	body.Add(diagnosticsHeader(locale.T("STUN [UDP]"), locale.T("UDP request is sent through this node")))
	body.Add(container.NewBorder(nil, nil, infoKeyCell(locale.T("Server")), run, serverEntry))
	body.Add(errL)
	body.Add(result)
}

// stunContent — вкладка STUN. Первый путь — ядром по правилам маршрутизации,
// дальше узлы и группы (тогда же тип NAT); для своего компьютера последним —
// проверка лаунчера без ядра (работает в любом режиме).
func stunContent(ac *core.AppController, target core.CoreTarget) fyne.CanvasObject {
	local := target.Scope == services.ScopeLocal

	serverEntry := newSTUNServerField()
	helpBtn := widget.NewButtonWithIcon("", theme.HelpIcon(), func() {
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
	rows := []fyne.CanvasObject{
		container.NewBorder(nil, nil, infoKeyCell(locale.T("Server")), helpBtn, serverEntry),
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
	var run *widget.Button
	run = widget.NewButtonWithIcon(locale.T("Run"), theme.MediaPlayIcon(), func() {
		server := takeSTUNServer(serverEntry)
		errL.Hide()
		result.Objects = nil
		result.Refresh()
		stagesBox.Objects = nil
		stagesBox.Refresh()
		stages := map[uint32]services.ConnectionTestStage{}
		run.Disable()
		run.SetText(locale.T("Running…"))
		done := func() {
			run.SetText(locale.T("Run"))
			run.Enable()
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
					if err != nil {
						debuglog.WarnLog("stun: %s: %v", through, err)
						errL.SetText(locale.Tf("The core could not run the STUN test through %s: %v", through, err))
						errL.Show()
						return
					}
					fillSTUNResult(result, res)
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
					return
				}
				how := locale.T("direct connection")
				if usedProxy {
					how = locale.T("through the system SOCKS5 proxy")
				}
				result.Objects = nil
				result.Add(stunRow(locale.T("External address"), ip, true))
				result.Add(diagnosticsCaption(how + " · " + locale.T("NAT type is measured by the core in the daemon mode.")))
				result.Refresh()
			})
		}()
	})
	run.Importance = widget.HighImportance

	body := container.NewVBox(rows...)
	body.Add(container.NewBorder(nil, nil, nil, run))
	body.Add(errL)
	body.Add(stagesBox)
	body.Add(result)
	return withScrollGutter(body)
}

// stunRow — «ключ  значение» с копированием значения.
func stunRow(key, value string, copyable bool) fyne.CanvasObject {
	v := widget.NewLabel(value)
	v.Selectable = true
	var right fyne.CanvasObject
	if copyable && value != "" {
		b := widget.NewButtonWithIcon("", theme.ContentCopyIcon(), func() { setClipboard(value) })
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
