// File diagnostics_tools.go — инструменты вкладки Diagnostics: окна STUN [UDP]
// и URL check (решение владельца 30.11.2026: две кнопки-инструмента, все
// настройки внутри окон).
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

const alwaysOnlineSTUNURL = "https://github.com/pradt2/always-online-stun?tab=readme-ov-file#always-online-stun-servers"

// localToolTransport — транспорт своего ядра для инструментов; ok=false,
// если он не умеет нужное (classic).
func localToolTransport(ac *core.AppController) (services.ProxyTransport, bool) {
	if ac == nil {
		return nil, false
	}
	return proxyTransportFor(ac, core.CoreIn(services.ScopeLocal))
}

// openURLCheckWindow — окно URL check.
func openURLCheckWindow(ac *core.AppController) {
	win := ac.UIService.Application.NewWindow(locale.T("URL check"))
	body := container.NewVBox()
	tr, ok := localToolTransport(ac)
	_, canTest := tr.(services.ConnectionTestSource)
	if !ok || !canTest || ac.BackendMode() != core.BackendDaemon {
		l := widget.NewLabel(locale.T("URL check needs the daemon mode."))
		l.Wrapping = fyne.TextWrapWord
		body.Add(l)
	} else {
		buildDiagnosticsCheck(ac, core.CoreIn(services.ScopeLocal), body, "")
	}
	win.SetContent(withScrollGutter(body))
	win.Resize(fyne.NewSize(620, 640))
	fynewidget.CenterOnScreen(win)
	win.Show()
}

// openSTUNWindow — окно STUN [UDP].
func openSTUNWindow(ac *core.AppController) {
	win := ac.UIService.Application.NewWindow(locale.T("STUN [UDP]"))

	serverEntry := widget.NewEntry()
	serverEntry.SetPlaceHolder(constants.DefaultSTUNServer)
	serverEntry.SetText(stunServerAddr)
	helpBtn := widget.NewButtonWithIcon("", theme.HelpIcon(), func() {
		if err := platform.OpenURL(alwaysOnlineSTUNURL); err != nil {
			debuglog.ErrorLog("stun window: open STUN list: %v", err)
		}
	})
	helpBtn.Importance = widget.LowImportance

	tr, _ := localToolTransport(ac)
	coreSrc, viaCore := tr.(services.STUNTestSource)
	viaCore = viaCore && ac.BackendMode() == core.BackendDaemon

	// Путь: по умолчанию — прежняя проверка лаунчера с этого компьютера (она
	// работает в любом режиме); в daemon-режиме ещё — ядром через исходящий
	// по умолчанию или узел (тогда же и тип NAT).
	directPath := locale.T("This computer (without the core)")
	defaultPath := locale.T("Core: default outbound")
	opts := []string{directPath}
	if viaCore {
		opts = append(opts, defaultPath)
		if ac.APIService != nil {
			for _, p := range ac.APIService.ProxiesListIn(services.ScopeLocal) {
				opts = append(opts, p.Name)
			}
		}
	}
	pathSel := widget.NewSelect(opts, nil)
	pathSel.SetSelected(directPath)
	rows := []fyne.CanvasObject{
		container.NewBorder(nil, nil, infoKeyCell(locale.T("Server")), helpBtn, serverEntry),
		container.NewBorder(nil, nil, infoKeyCell(locale.T("Through")), nil, pathSel),
	}
	var socksCheck *widget.Check
	if runtime.GOOS == "darwin" {
		socksCheck = widget.NewCheck(locale.T("Use system SOCKS5 proxy"), func(on bool) { stunUseSOCKS5OnMac = on })
		socksCheck.SetChecked(stunUseSOCKS5OnMac)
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
	errL := newChainErrLabel()
	var run *widget.Button
	run = widget.NewButtonWithIcon(locale.T("Run"), theme.MediaPlayIcon(), func() {
		server := strings.TrimSpace(serverEntry.Text)
		if server == "" {
			server = constants.DefaultSTUNServer
		}
		stunServerAddr = server
		errL.Hide()
		result.Objects = nil
		result.Refresh()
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
					fyne.Do(func() { fillSTUNResult(result, p) })
				})
				fyne.Do(func() {
					done()
					if err == nil && res.Error != "" {
						err = errors.New(res.Error)
					}
					if err != nil {
						debuglog.WarnLog("stun window: %s: %v", through, err)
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
	body.Add(result)
	win.SetContent(withScrollGutter(body))
	win.Resize(fyne.NewSize(520, 380))
	fynewidget.CenterOnScreen(win)
	win.Show()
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
