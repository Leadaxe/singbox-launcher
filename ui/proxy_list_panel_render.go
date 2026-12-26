package ui

import (
	"errors"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/api"
	"singbox-launcher/core"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/linkmap"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	copyLinkNotSupportedText = "This outbound cannot be turned into a share link (e.g. selector, direct-out, or fields not supported by the URI encoder)."
)

// effectiveNodeConfigPath — config.json, описывающий ядро области scope.
// Для Remote с подключённой машиной это ЕЁ собранный конфиг
// (wizard_states/remote/<id>/config.json): локальный bin/config.json описывает
// другое ядро, и поиск удалённого узла в нём давал «not present in config.json»
// на живой ноде роутера. Без машины (и для Local) — локальный путь.
func effectiveNodeConfigPath(ac *core.AppController, scope services.ProxyScope) string {
	if ac == nil || ac.FileService == nil {
		return ""
	}
	if scope == services.ScopeRemote {
		if id, _, active := GetLxdRemoteOverride(); active && id != "" {
			return platform.GetRemoteConfigPathFor(ac.FileService.Layout.Data, id)
		}
	}
	return ac.FileService.ConfigPath
}

// effectiveNodeStatePath — state.json той же области, что и
// effectiveNodeConfigPath (SPEC 131 §6).
//
// Пара с ним обязательна: предупреждения узла живут в СОСТОЯНИИ, а тег, по
// которому строка их ищет, — в конфиге. Взять конфиг удалённой машины и
// состояние локальной значило бы показать чужие деградации на её узлах —
// ровно та ошибка, которую уже ловили на remote-override (память
// `remote-override-is-global`).
func effectiveNodeStatePath(ac *core.AppController, scope services.ProxyScope) string {
	if ac == nil || ac.FileService == nil {
		return ""
	}
	if scope == services.ScopeRemote {
		if id, _, active := GetLxdRemoteOverride(); active && id != "" {
			return platform.GetWizardStatePathFor(
				ac.FileService.Layout.Data, constants.ConfigTargetRemote, id)
		}
	}
	return platform.GetWizardStatePath(ac.FileService.Layout.Data)
}

// nodeWarningsFor — предупреждения узла с финальным тегом tag в области scope.
func nodeWarningsFor(ac *core.AppController, tag string, scope services.ProxyScope) []state.NodeWarning {
	return wizardbusiness.LoadNodeWarnings(effectiveNodeStatePath(ac, scope)).Lookup(tag)
}

// proxyRowData — всё, от чего зависит вид строки списка. Строка рисуется из
// него же, поэтому сравнение с показанным не пропускает перемен.
type proxyRowData struct {
	info api.ProxyInfo
	// modeMark — знак режима группы (icons.Mark…); "" — это сервер.
	modeMark string
	// details — куски строки подробностей.
	details []string
	warns   []state.NodeWarning
	// pinging — идёт замер этой строки; pingError — причина прошлой ошибки.
	pinging   bool
	pingError string
	// endpointWord / endpointOff — состояние WG/AWG-узла.
	endpointWord string
	endpointOff  bool
	// ocSuffix / ocPending — вход openconnect.
	ocSuffix  string
	ocPending bool
	ocError   bool
	noExit    bool
	active    bool
	selected  bool
	// manySelected — выделено несколько строк.
	manySelected bool
	// networks / networksWord / networksTone — строка NETWORKS.
	networks     bool
	networksWord string
	networksTone networksTone
}

// shownProxyRow — что показывает переиспользуемая строка списка.
type shownProxyRow struct {
	id   int
	data proxyRowData
}

// serversProxyContextMenu is the ПКМ menu for one proxy row: type line + copy link actions.
//
// use — переключиться на этот сервер; nil там, где выбирать нечего.
// retest — принудительный замер этой строки (тот же путь, что клик по числу
// задержки). nil у вызывающих, которым замерять нечем: пункт тогда не
// показывается вовсе, а не стоит мёртвым.
func serversProxyContextMenu(ac *core.AppController, status *widget.Label, win fyne.Window, proxy api.ProxyInfo, scope services.ProxyScope, use, retest func()) *fyne.Menu {
	cfgPath := effectiveNodeConfigPath(ac, scope)
	// Первая строка — ПОДПИСЬ с типом outbound'а, а не действие. Без
	// Disabled она подсвечивалась под курсором и закрывала меню по клику,
	// ничего не сделав: ровно то, что человек читает как «кнопка не
	// работает».
	var nodeBody map[string]interface{}
	if n := wizardbusiness.LoadConfigNodes(cfgPath).Lookup(proxy.Name); n != nil {
		nodeBody = n.Raw
	}
	typeLine := fyne.NewMenuItem(configtypes.BodyProtocolDisplay(proxy.ContextMenuTypeLine(locale.T("Unknown type")), nodeBody), nil)
	typeLine.Disabled = true
	items := []*fyne.MenuItem{typeLine}
	if use != nil {
		items = append(items, fyne.NewMenuItem(locale.T("Use this server"), use))
	}
	// Принудительный замер: у группы urltest он тот же
	// url-тест, что ядро гоняет по интервалу, и человеку нужен именно он,
	// когда результат протух, а ждать следующего цикла незачем.
	if retest != nil {
		items = append(items, fyne.NewMenuItem(locale.T("Re-test now"), retest))
	}
	items = append(items,
		// SPEC 095 — карточка узла: сервер, транспорт, TLS, состав группы и
		// полный JSON. Пунктом меню, а не кнопкой в строке: строка плотная,
		// а Info нужен изредка.
		fyne.NewMenuItem(locale.T("Node info…"), func() {
			showNodeInfoWindow(ac, proxy, cfgPath, scope)
		}),
		fyne.NewMenuItem(locale.T("Copy server link"), func() {
			serversRunCopyShareURIToClipboard(ac, status, win, proxy.Name, cfgPath)
		}),
	)
	if ac != nil && ac.FileService != nil {
		if detourTag, err := config.GetDetourTagForOutboundTag(cfgPath, proxy.Name); err == nil && detourTag != "" {
			items = append(items, fyne.NewMenuItem(locale.T("Copy jump server link"), func() {
				serversRunCopyJumpShareURIToClipboard(ac, status, win, proxy.Name, cfgPath)
			}))
		}
	}
	return fyne.NewMenu("", items...)
}

// copyLinkRefusal — почему из записи не вышло ссылки: своя причина реестра, если
// она есть, иначе общий текст.
func copyLinkRefusal(err error) string {
	var refused *linkmap.EmitRefusedError
	if errors.As(err, &refused) {
		return locale.ErrText(refused)
	}
	return locale.T(copyLinkNotSupportedText)
}

func serversRunCopyShareURIToClipboard(ac *core.AppController, status *widget.Label, win fyne.Window, tag string, cfgPath string) {
	go func() {
		fyne.Do(func() {
			status.SetText(locale.T("Building share URI from outbound…"))
		})
		line, hasKey, err := config.ShareMainURIWithSecretForOutboundTag(cfgPath, tag)
		fyne.Do(func() {
			if err != nil {
				if errors.Is(err, subscription.ErrShareURINotSupported) {
					dialogs.ShowErrorText(win, locale.T("Servers"), copyLinkRefusal(err))
				} else {
					dialogs.ShowError(win, err)
				}
				return
			}
			fynewidget.ConfirmShareURISecret(win, hasKey, func() {
				if app := fyne.CurrentApp(); app != nil && app.Clipboard() != nil {
					app.Clipboard().SetContent(line)
				}
				status.SetText(locale.T("Share URI copied to clipboard"))
			})
		})
	}()
}

func serversRunCopyJumpShareURIToClipboard(ac *core.AppController, status *widget.Label, win fyne.Window, tag string, cfgPath string) {
	go func() {
		fyne.Do(func() {
			status.SetText(locale.T("Building share URI for jump outbound…"))
		})
		line, hasKey, err := config.ShareJumpURIWithSecretForOutboundTag(cfgPath, tag)
		fyne.Do(func() {
			if err != nil {
				if errors.Is(err, subscription.ErrShareURINotSupported) {
					dialogs.ShowErrorText(win, locale.T("Servers"), copyLinkRefusal(err))
				} else {
					dialogs.ShowError(win, err)
				}
				return
			}
			fynewidget.ConfirmShareURISecret(win, hasKey, func() {
				if app := fyne.CurrentApp(); app != nil && app.Clipboard() != nil {
					app.Clipboard().SetContent(line)
				}
				status.SetText(locale.T("Jump share URI copied to clipboard"))
			})
		})
	}()
}
