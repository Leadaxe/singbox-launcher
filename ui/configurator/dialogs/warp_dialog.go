// Package dialogs — диалоги визарда конфигурации.
//
// Файл warp_dialog.go: WARP-конфигуратор (SPEC 084.1/084.2) — генератор Cloudflare
// WARP с полным набором полей AmneziaWG-обфускации, пресетами и режимом MASQUE.
// Регистрирует аккаунт через Cloudflare API (ключ генерится на устройстве),
// собирает узел и отдаёт готовый URI в onURI-колбэк, который прогоняет его через
// тот же путь Add, что и ручная вставка ссылки. Структура повторяет мобильный
// warp_wizard_screen (LxBox): выбор транспорта WireGuard/MASQUE, obfuscate +
// Advanced со всеми полями, кубик 🎲 для random endpoint/SNI/domain.
package dialogs

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/core/config/registry"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/warp"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/components"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	warpJunkNoteText    = "jc/jmin/jmax add standalone junk packets (safe with WARP). Packet padding (s1–s4) and magic headers (h1–h4) are fixed to WARP-compatible values — a plain-WireGuard WARP server drops any other padding, breaking the handshake."
	warpNewKeysNoteText = "By default the node reuses the registration you already have, so H2 and H3 share one key. Tick this if you need a new account — the old one is replaced."
)

// ShowAddWarpDialog открывает мастер «Get WARP» с вкладками Auto (SPEC 191,
// быстрый старт без полей) и Manual (WARP-конфигуратор со всеми полями).
// onURI получает готовый URI ручной вкладки (wireguard:// или masque://) в
// главном потоке Fyne — обычно applyAddedSources.
//
// owner — окно, которому принадлежит диалог; nil означает главное окно
// визарда. Параметр появился в SPEC 116 W6: наполнение папки зовёт эту же
// форму из ОТДЕЛЬНОГО окна источника (app.NewWindow), и диалог, прибитый к
// главному окну, всплыл бы за спиной у пользователя — он нажал бы «Add WARP»
// и не увидел ничего.
//
// onQuick — куда быстрый старт кладёт узлы (новая папка WARP); nil — вкладки
// Auto нет (окно папки: быстрый старт заводит свою папку, а не наполняет
// открытую). autoRun — сразу запустить Auto (кнопки пустого списка).
func ShowAddWarpDialog(presenter *wizardpresentation.WizardPresenter, owner fyne.Window, onURI func(string), onQuick WarpQuickStartAddFunc, autoRun bool) {
	guiState := presenter.GUIState()
	if guiState == nil || guiState.Window == nil || onURI == nil {
		return
	}
	win := guiState.Window
	if owner != nil {
		win = owner
	}
	controller := presenter.Controller()
	if controller == nil || controller.UIService == nil {
		return
	}
	warpWindow := controller.UIService.Application.NewWindow(locale.T("Get WARP"))

	manual := buildWarpManualTab(presenter, win, onURI, func() { warpWindow.Close() })

	var body fyne.CanvasObject = manual
	var quick *warpQuickStartTab
	busy := false
	if onQuick != nil {
		var tabs *container.AppTabs
		quick = newWarpQuickStartTab(presenter, onQuick, func(b bool) {
			busy = b
			// Переключить вкладку во время прогона нельзя.
			if b {
				tabs.DisableIndex(1)
			} else {
				tabs.EnableIndex(1)
			}
		}, func() { warpWindow.Close() })
		quick.win = warpWindow
		quickScroll := container.NewVScroll(container.NewBorder(nil, nil, nil, components.NewScrollGutter(), quick.content))
		tabs = container.NewAppTabs(
			container.NewTabItem(locale.T("Auto"), quickScroll),
			container.NewTabItem(locale.T("Manual"), manual),
		)
		tabs.SelectIndex(0)
		body = tabs
	}

	warpWindow.Resize(fyne.NewSize(600, 640))
	fynewidget.CenterOnScreen(warpWindow)
	fynewidget.SetWindowContent(warpWindow, body)
	warpWindow.SetCloseIntercept(func() {
		// Крестик во время прогона спрашивает «остановить?» и закрывает окно
		// после остановки (владелец 21.12.2026). Узлы ложатся целиком или
		// никак: остановленный прогон ничего не добавляет.
		if busy && quick != nil && quick.isRunning() {
			quick.confirmStop(true)
			return
		}
		warpWindow.Close()
	})
	presenter.HoldCloseWhileOpen(warpWindow)
	warpWindow.Show()
	if quick != nil && autoRun {
		quick.run(map[warp.Transport]bool{warp.TransportAWG: true, warp.TransportMasque: true})
	}
}

// buildWarpManualTab — вкладка Manual: WARP-конфигуратор со всеми полями и
// строкой условий над кнопкой регистрации.
func buildWarpManualTab(presenter *wizardpresentation.WizardPresenter, win fyne.Window, onURI func(string), closeWindow func()) fyne.CanvasObject {
	wg := newWarpWGSection()
	mq := newWarpMasqueSection()

	// Transport switch: показываем ровно одну секцию.
	transport := widget.NewRadioGroup([]string{
		locale.T("WireGuard"),
		locale.T("MASQUE"),
	}, nil)
	transport.Horizontal = true
	transport.SetSelected(locale.T("WireGuard"))
	transport.OnChanged = func(sel string) {
		if sel == locale.T("MASQUE") {
			wg.container.Hide()
			mq.container.Show()
		} else {
			mq.container.Hide()
			wg.container.Show()
		}
	}
	mq.container.Hide()

	intro := widget.NewLabel(locale.T("Registers a new anonymous WARP account. The key is generated on this device — only the public key is sent to Cloudflare."))
	intro.Wrapping = fyne.TextWrapWord // иначе 120-симв строка задаёт огромный min-width окна

	// Регистрация переиспользуется из кеша (state.warp_accounts): H2 и H3,
	// добавленные подряд, должны сидеть на одном ключе — как в LxBox. Галочка
	// снята по умолчанию; включённая заставляет пойти в Cloudflare за свежей
	// регистрацией и перезаписать кеш. Показываем её только когда кеш реально
	// есть — иначе она обещает выбор, которого нет.
	newKeysRow, newKeys := fynewidget.NewSwitchRow(locale.T("Create new keys (fresh Cloudflare registration)"), locale.T(warpNewKeysNoteText), nil)
	if presenter.Model() == nil || presenter.Model().WarpAccounts == nil {
		newKeysRow.Hide()
	}

	content := fynewidget.NewCards(
		intro,
		fynewidget.NewSettingsBlock("",
			fynewidget.NewSettingsRow(locale.T("Transport"), "", transport),
			newKeysRow,
		),
		wg.container,
		mq.container,
	)

	// Отдельное окно (Application.NewWindow), а НЕ модальный попап. Попап Fyne
	// подтягивает свой размер до Content.MinSize() и игнорирует .Resize() как
	// потолок → форма либо раздувалась на всё окно, либо вылезала без скролла.
	// Окно фиксированного размера с обычным VScroll внутри решает это — тот же
	// паттерн, что add_rule_dialog / preset_ref_edit (Edit Rule).
	scrollInner := container.NewBorder(nil, nil, nil, components.NewScrollGutter(), content)
	scroll := components.WheelScroll(scrollInner, container.NewVScroll)

	cancelButton := widget.NewButton(locale.T("Cancel"), closeWindow)
	createButton := widget.NewButton(locale.T("Create"), func() {
		closeWindow()
		if transport.Selected == locale.T("MASQUE") {
			runMasqueRegistration(win, presenter, onURI, mq.collect(), newKeys.Checked)
		} else {
			runWarpRegistration(win, presenter, onURI, wg.collect(), newKeys.Checked)
		}
	})
	createButton.Importance = widget.HighImportance
	buttons := container.NewVBox(
		warpTermsLine(),
		container.NewHBox(layout.NewSpacer(), cancelButton, createButton),
	)

	return container.NewBorder(nil, buttons, nil, nil, scroll)
}

// ---- WireGuard / AmneziaWG section ----

type warpWGSection struct {
	container *fyne.Container
	collect   func() warpRegParams
}

func newWarpWGSection() *warpWGSection {
	obfuscateRow, obfuscate := fynewidget.NewSwitchRow(locale.T("AmneziaWG obfuscation (anti-DPI)"), "", nil)

	license := widget.NewEntry()
	license.SetPlaceHolder(locale.T("optional — leave empty for free WARP"))

	endpoint := widget.NewEntry()
	endpoint.SetPlaceHolder("engage.cloudflareclient.com:2408") // l10n-exempt: wire endpoint
	randEndpointBtn := randomButton(func() { endpoint.SetText(warp.RandomEndpoint(nil)) })

	// Obfuscation preset — заполняет поля ниже.
	presetNames := make([]string, 0)
	for _, p := range warp.ObfuscationPresets() {
		presetNames = append(presetNames, p.Name)
	}
	preset := widget.NewSelect(presetNames, nil)
	preset.SetSelectedIndex(0)

	// Masquerade + junk fields (все поля обфускации).
	// Списки значений — enum полей реестра (wireguard.ip/ib, masque.vhttp),
	// своих у диалога нет (SPEC 142 B9).
	ipSel := widget.NewSelect(registryEnum("wireguard", "ip"), nil)
	ipSel.SetSelected("quic")
	idEntry := widget.NewSelectEntry(warp.SNIPool)
	idEntry.SetText("www.microsoft.com") // l10n-exempt: sample host; решение владельца 29.11 — не www.google.com
	randIDBtn := randomButton(func() { idEntry.SetText(warp.RandomSNI(nil)) })
	ibSel := widget.NewSelect(registryEnum("wireguard", "ib"), nil)
	ibSel.SetSelected("chrome")

	jc := numEntry("4")
	jmin := numEntry("40")
	jmax := numEntry("70")
	// s1-s4 (init/response/cookie/transport padding) и h1-h4 (magic headers)
	// НЕ выставляются в UI: Cloudflare WARP — плейн-WireGuard сервер (padding=0,
	// не AmneziaWG). Любой ненулевой s1-s4 сдвигает тип/размер РЕАЛЬНОГО пакета →
	// WARP-сервер не распознаёт handshake и молча дропает (проверено по коду ядра
	// amneziawg-go send.go/receive.go). h1-h4 WARP требует строго 1/2/3/4. Оба
	// набора форсятся в collect() ниже. Против DPI с WARP работают только jc/jmin/
	// jmax (отдельные мусорные датаграммы, сервер их игнорит) + masquerade id/ip/ib.

	applyPreset := func(name string) {
		p := warp.PresetByName(name)
		ipSel.SetSelected(p.IP)
		if p.SNI != "" {
			idEntry.SetText(p.SNI)
		}
		ibSel.SetSelected(p.IB)
		jc.SetText(strconv.Itoa(p.JC))
		jmin.SetText(strconv.Itoa(p.JMin))
		jmax.SetText(strconv.Itoa(p.JMax))
	}
	preset.OnChanged = applyPreset

	// ib действует только при ip=quic; masquerade-блок только при obfuscate.
	ibRow := warpRow(locale.T("Browser (ib)"), ibSel)
	ipSel.OnChanged = func(v string) {
		if v == "quic" {
			ibSel.Enable()
		} else {
			ibSel.Disable()
		}
	}

	randomize := func(field fyne.CanvasObject, random fyne.CanvasObject) fyne.CanvasObject {
		return container.NewBorder(nil, nil, nil, random, field)
	}
	advanced := fynewidget.NewFoldBlock(locale.T("Advanced (all fields)"),
		warpRow(locale.T("WARP+ license"), license),
		warpRow(locale.T("Endpoint"), randomize(endpoint, randEndpointBtn)),
		warpRow(locale.T("Protocol (ip)"), ipSel),
		warpRow(locale.T("Domain (id)"), randomize(idEntry, randIDBtn)),
		ibRow,
		fynewidget.NewSettingsRow("jc", "", fynewidget.FixedWidth(110, jc)),                             // l10n-exempt
		fynewidget.NewSettingsRow("jmin", "", fynewidget.FixedWidth(110, jmin)),                         // l10n-exempt
		fynewidget.NewSettingsRow("jmax", locale.T(warpJunkNoteText), fynewidget.FixedWidth(110, jmax)), // l10n-exempt
	)

	// obfuscate=false → прячем пресет+advanced masquerade (plain WARP).
	presetRow := warpRow(locale.T("Obfuscation preset"), preset)
	main := fynewidget.NewSettingsBlock("", obfuscateRow, presetRow)
	obfuscate.SetChecked(true)
	obfuscate.OnChanged = func(on bool) {
		presetRow.Hidden = !on
		main.Refresh()
		if !on {
			advanced.SetOpen(false)
		}
	}

	box := fynewidget.NewCards(main, advanced.SettingsBlock)

	collect := func() warpRegParams {
		// s1-s4 форсятся в 0, h1-h4 — в 1/2/3/4: WARP-сервер плейн-WG, ненулевой
		// padding ломает handshake, а magic headers должны быть каноничны (см.
		// коммент выше). Юзеру эти поля не даём — только jc/jmin/jmax + masquerade.
		p := warp.QuicParams{
			JC: atoiDef(jc.Text, 4), JMin: atoiDef(jmin.Text, 40), JMax: atoiDef(jmax.Text, 70),
			S1: 0, S2: 0, S3: 0, S4: 0,
			H1: 1, H2: 2, H3: 3, H4: 4,
			IP: ipSel.Selected, SNI: idEntry.Text, IB: ibSel.Selected,
		}
		return warpRegParams{
			obfuscate:      obfuscate.Checked,
			randomEndpoint: obfuscate.Checked && endpoint.Text == "",
			endpoint:       endpoint.Text,
			license:        license.Text,
			quic:           p,
		}
	}
	return &warpWGSection{container: box, collect: collect}
}

// ---- MASQUE section ----

type warpMasqueSection struct {
	container *fyne.Container
	collect   func() masqueRegParams
}

func newWarpMasqueSection() *warpMasqueSection {
	// auto — h3 с откатом на h2, когда QUIC-рукопожатие виснет (ядро с
	// lx.27, дефолт ядра с lx.28); фиксированные h3/h2 — для ручного выбора.
	vhttp := widget.NewSelect(registryEnum("masque", "vhttp"), nil)
	vhttp.SetSelected(registryDefault("masque", "vhttp", "auto"))

	// Пустой sni → ядро подставляет consumer-masque.cloudflareclient.com, туннель
	// встаёт, но данные не идут (DPI глушит фирменный SNI). Дефолт обязателен —
	// как у masquerade-домена в WG-секции выше.
	sni := widget.NewSelectEntry(warp.MasqueSNIPool)
	sni.SetText(warp.RandomMasqueSNI(nil))
	randSNIBtn := randomButton(func() { sni.SetText(warp.RandomMasqueSNI(nil)) })

	idle := numEntry("")
	idle.SetPlaceHolder("5")
	keep := numEntry("")
	keep.SetPlaceHolder("30")
	keepRow := fynewidget.NewSettingsRow(locale.T("Keep-alive (sec)"), "", fynewidget.FixedWidth(110, keep))
	vhttp.OnChanged = func(v string) {
		// keep-alive — параметр QUIC-ноги: есть у h3 и у auto (её первая нога).
		if v == "h3" || v == "auto" {
			keepRow.Show()
		} else {
			keepRow.Hide()
		}
	}

	masqueNote := widget.NewLabel(locale.T("MASQUE tunnels over HTTPS/QUIC and masks itself — AmneziaWG obfuscation does not apply. Requires core lx.3+."))
	masqueNote.Wrapping = fyne.TextWrapWord // 108-симв подсказка — без wrap раздувает окно

	box := fynewidget.NewCards(fynewidget.NewSettingsBlock("",
		fynewidget.SettingsContent(masqueNote),
		warpRow(locale.T("Transport"), vhttp),
		warpRow(locale.T("SNI"), container.NewBorder(nil, nil, nil, randSNIBtn, sni)),
		fynewidget.NewSettingsRow(locale.T("Idle timeout (min)"), "", fynewidget.FixedWidth(110, idle)),
		keepRow,
	))
	collect := func() masqueRegParams {
		return masqueRegParams{vhttp: vhttp.Selected, sni: sni.Text}
	}
	return &warpMasqueSection{container: box, collect: collect}
}

// ---- registration runners ----

type warpRegParams struct {
	obfuscate      bool
	randomEndpoint bool
	endpoint       string
	license        string
	quic           warp.QuicParams
}

type masqueRegParams struct {
	vhttp string
	sni   string
}

func runWarpRegistration(win fyne.Window, presenter *wizardpresentation.WizardPresenter, onURI func(string), p warpRegParams, forceNew bool) {
	loading := showWarpProgress(win)
	go func() {
		var acc *warp.Account
		var err error

		client := warp.NewClient(nil)
		opts := warp.RegisterOptions{
			LicenseKey:     p.license,
			Endpoint:       p.endpoint,
			Obfuscate:      p.obfuscate,
			Quic:           p.quic,
			RandomEndpoint: p.randomEndpoint,
		}

		if acc = cachedWG(presenter, forceNew); acc != nil {
			// Регистрация из кеша: endpoint и поля обфускации — параметры узла,
			// их UI задаёт заново на каждую сборку (пресет, кубик 🎲).
			client.ApplyNodeOptions(acc, opts)
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			var rep warp.RegReport
			rep, err = warp.RegisterViaHosts(ctx, nil, func(ctx context.Context, c *warp.Client) error {
				a, rerr := c.Register(ctx, opts)
				if rerr == nil {
					acc = a
				}
				return rerr
			})
			logRegReport("wireguard", rep, err)
			if err == nil {
				storeWG(presenter, acc)
			} else {
				err = withRegLines(err, rep)
			}
		}

		var uri string
		if err == nil {
			uri, err = acc.ToWireguardURI()
		}
		fyne.Do(func() { finishWarp(win, loading, onURI, uri, err) })
	}()
}

func runMasqueRegistration(win fyne.Window, presenter *wizardpresentation.WizardPresenter, onURI func(string), p masqueRegParams, forceNew bool) {
	loading := showWarpProgress(win)
	go func() {
		var acc *warp.MasqueAccount
		var err error

		if acc = cachedMasque(presenter, forceNew); acc == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			var rep warp.RegReport
			rep, err = warp.RegisterViaHosts(ctx, nil, func(ctx context.Context, c *warp.Client) error {
				a, rerr := c.RegisterMasque(ctx, time.Now().UTC(), p.vhttp, p.sni)
				if rerr == nil {
					acc = a
				}
				return rerr
			})
			logRegReport("masque", rep, err)
			if err == nil {
				storeMasque(presenter, acc)
			} else {
				err = withRegLines(err, rep)
			}
		}
		if err == nil {
			// Транспорт/SNI/таймауты — параметры узла, не регистрации: именно
			// поэтому H2 и H3 собираются из одной кешированной записи.
			acc.ApplyNodeOptions(p.vhttp, p.sni)
		}

		var uri string
		if err == nil {
			uri, err = acc.ToMasqueURI()
		}
		fyne.Do(func() { finishWarp(win, loading, onURI, uri, err) })
	}()
}

// withRegLines дописывает к ошибке регистрации строки по хостам со стадией
// сбоя (SPEC 191 P23: диагностика во всех путях регистрации).
func withRegLines(err error, rep warp.RegReport) error {
	lines := regLines(rep)
	if rep.AllTLS {
		lines += "\n" + locale.T(warpRegBlockedText)
	}
	if lines == "" {
		return err
	}
	return fmt.Errorf("%w\n%s", err, lines)
}

// cachedWG возвращает кешированную WG-регистрацию или nil (промах кеша либо
// пользователь явно попросил новые ключи).
//
// Зовут из фоновой горутины: модель читается в UI-потоке.
func cachedWG(presenter *wizardpresentation.WizardPresenter, forceNew bool) (acc *warp.Account) {
	if forceNew {
		return nil
	}
	presenter.InUI(func() {
		if m := presenter.Model(); m != nil && m.WarpAccounts != nil {
			acc = warp.WGFromCache(m.WarpAccounts.WG)
		}
	})
	return acc
}

// cachedMasque — то же для MASQUE.
func cachedMasque(presenter *wizardpresentation.WizardPresenter, forceNew bool) (acc *warp.MasqueAccount) {
	if forceNew {
		return nil
	}
	presenter.InUI(func() {
		if m := presenter.Model(); m != nil && m.WarpAccounts != nil {
			acc = warp.MasqueFromCache(m.WarpAccounts.Masque)
		}
	})
	return acc
}

// storeWG кладёт свежую регистрацию в кеш модели; на диск она уедет вместе с
// остальным state при сохранении визарда.
func storeWG(presenter *wizardpresentation.WizardPresenter, acc *warp.Account) {
	m := presenter.Model()
	if m == nil {
		return
	}
	fyne.Do(func() {
		if m.WarpAccounts == nil {
			m.WarpAccounts = &corestate.WarpAccountsSection{}
		}
		m.WarpAccounts.WG = warp.WGToCache(acc)
		presenter.MarkAsChanged()
	})
}

// storeMasque — то же для MASQUE.
func storeMasque(presenter *wizardpresentation.WizardPresenter, acc *warp.MasqueAccount) {
	m := presenter.Model()
	if m == nil {
		return
	}
	fyne.Do(func() {
		if m.WarpAccounts == nil {
			m.WarpAccounts = &corestate.WarpAccountsSection{}
		}
		m.WarpAccounts.Masque = warp.MasqueToCache(acc)
		presenter.MarkAsChanged()
	})
}

// randomButton — кубик рядом с полем: подставить случайное значение.
func randomButton(tapped func()) *ttwidget.Button {
	b := ttwidget.NewButtonWithIcon("", icons.Random, tapped)
	b.SetToolTip(locale.T("Random value"))
	return b
}

func showWarpProgress(win fyne.Window) *dialog.CustomDialog {
	d := dialog.NewCustomWithoutButtons(
		locale.T("Registering WARP…"),
		widget.NewLabel(locale.T("Contacting Cloudflare and generating keys.")),
		win,
	)
	d.Show()
	return d
}

func finishWarp(win fyne.Window, loading *dialog.CustomDialog, onURI func(string), uri string, err error) {
	loading.Hide()
	if err != nil {
		dialog.ShowError(fmt.Errorf("%s: %w", locale.T("WARP registration failed"), err), win)
		return
	}
	onURI(uri)
	dialog.ShowInformation(locale.T("WARP added"), locale.T("The WARP node was added to Sources. Click Add-list / rebuild to use it."), win)
}

// ---- small helpers ----

func numEntry(def string) *widget.Entry {
	e := widget.NewEntry()
	if def != "" {
		e.SetText(def)
	}
	return e
}

// warpRow — строка с полем справа.
func warpRow(name string, field fyne.CanvasObject) *fynewidget.SettingsRow {
	return fynewidget.NewSettingsRow(name, "", fynewidget.FixedWidth(nodeFormFieldWidth, field))
}

func atoiDef(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}

// registryEnum — значения enum поля схемы из реестра (без пустого «не задано»).
func registryEnum(scheme, path string) []string {
	reg, err := registry.Get()
	if err != nil {
		return nil
	}
	return reg.FieldStrings(scheme, path)
}

// registryDefault — строковый дефолт поля схемы из реестра.
func registryDefault(scheme, path, fallback string) string {
	reg, err := registry.Get()
	if err != nil {
		return fallback
	}
	if f, ok := reg.Field(scheme, path); ok {
		if s, ok := f.Default.(string); ok && s != "" {
			return s
		}
	}
	return fallback
}
