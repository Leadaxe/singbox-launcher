package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/color"
	"sort"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	fynetooltip "github.com/dweymouth/fyne-tooltip"

	"singbox-launcher/api"
	"singbox-launcher/core"
	coreconfig "singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/nodewarn"
	"singbox-launcher/internal/uitheme"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// SPEC 095 I1–I4 — окно «Info»: всё, что известно об узле.
//
// Открывается из контекстного меню строки. Отдельной кнопки в строке нет:
// она и так плотная, а Info нужен изредка.
//
// Окно отдельное (Application.NewWindow), а не модальный диалог: форма
// высокая, и Fyne раздувает такой попап на весь экран.

// showNodeInfoWindow открывает окно с полной информацией об узле.
//
// cfgPath — config.json той области, из которой открыли строку (см.
// effectiveNodeConfigPath): для узла удалённой машины это её собранный
// конфиг, локальный описывает другое ядро.
func showNodeInfoWindow(ac *core.AppController, proxy api.ProxyInfo, cfgPath string, scope services.ProxyScope) {
	if ac == nil || ac.FileService == nil || ac.UIService == nil {
		return
	}

	nodes := wizardbusiness.LoadConfigNodes(cfgPath)
	node := nodes.Lookup(proxy.Name)
	// Ядро окна фиксируется при открытии: Local — своё, Remote — машина,
	// выбранная сейчас. Смена вкладки или машины окно не переводит. Remote
	// без машины (bound=false) ни к какому ядру не привязан — живых секций
	// (пул, цепочка, WireGuard) у такого окна нет.
	target, bound := nodeWindowTarget(scope)

	win := fyne.CurrentApp().NewWindow(
		locale.Tf("Node: %s", proxy.DisplayOrName()))

	body, root := fynewidget.NewSections()

	// Шапка: то, что видно в списке.
	body.Add(sectionHeader(locale.T("General")))
	body.Add(infoRow(locale.T("Tag"), proxy.Name))
	if display := proxy.DisplayOrName(); display != proxy.Name {
		body.Add(infoRow(locale.T("Display name"), display))
	}
	if tailscaleHasNoExit(ac, scope, proxy) {
		// SPEC 148 §8: замер через узел без выхода неприменим.
		l := widget.NewLabel(locale.T("This node has no exit. Check devices on the Network tab."))
		l.Wrapping = fyne.TextWrapWord
		l.Importance = widget.WarningImportance
		body.Add(l)
	} else {
		body.Add(infoRow(locale.T("Last delay"), formatLastDelay(proxy)))
	}

	// Раздел «Уведомления» — ВНИЗУ окна, под всеми полями узла (дизайн
	// владельца 18.09.2026). До этого он стоял сразу под шапкой и отодвигал
	// состав узла, ради которого окно открывают чаще; теперь список кодов
	// свёрнут в аккордеон и занимает несколько строк, так что скроллить до
	// него недалеко.
	//
	// Данные берутся ЗДЕСЬ, а не у места отрисовки: коды живут в СОСТОЯНИИ, а
	// не в конфиге, и узел, которого в config.json ещё нет (гонка
	// перегенерации), свои деградации имеет ровно так же — ветка `node == nil`
	// ниже обязана показать их наравне с остальными.
	warnings := nodeWarningsFor(ac, proxy.Name, scope)
	warnSection := nodewarn.Section(warnings)
	// addWarnSection — раздел за разделителем; нет уведомлений — нет раздела.
	addWarnSection := func() {
		if warnSection == nil {
			return
		}
		body.Add(widget.NewSeparator())
		body.Add(warnSection)
	}

	if node == nil {
		// Узла нет в конфиге: гонка перегенерации либо служебный outbound.
		body.Add(widget.NewLabel(locale.T("This node is not present in the current config.json.")))
		addWarnSection()
		finishNodeInfoWindow(win, root)
		return
	}

	// Вид узла одной строкой: тип, секция, транспорт, защита.
	kind := []string{configtypes.BodyProtocolDisplay(node.Type, node.Raw), node.Kind}
	if node.Transport != "" {
		kind = append(kind, node.Transport)
	}
	if node.Security != "" {
		kind = append(kind, node.Security)
	}
	body.Add(infoRow(locale.T("Type"), strings.Join(kind, " · ")))

	if node.Server != "" {
		body.Add(infoRow(locale.T("Server"),
			configtypes.AddressText(node.Server, node.ServerPort)))
	}
	if node.Detour != "" {
		body.Add(infoRow(locale.T("Detour"), node.Detour))
	}

	// Группа: состав и параметры проверки.
	if node.IsGroup() {
		body.Add(widget.NewSeparator())
		body.Add(sectionHeader(locale.Tf("Group members (%d)", len(node.GroupMembers))))

		for _, row := range groupModeRows(node) {
			body.Add(row)
		}
		if url, ok := node.Raw["url"].(string); ok && url != "" {
			body.Add(infoRow(locale.T("Test URL"), url))
		}
		if interval, ok := node.Raw["interval"].(string); ok && interval != "" {
			body.Add(infoRow(locale.T("Test interval"), interval))
		}
		// Состояние проверки авто-группы (GetGroup): строки скрыты, пока ядро
		// его не отдало — Clash-транспорт, ядро старше lx.51, селектор.
		lastCheckRow, lastCheckLbl := infoRowLabel(locale.T("Last check"), "")
		nextCheckRow, nextCheckLbl, nextCheckSpin := nextCheckRowWithSpinner(locale.T("Next check"))
		lastCheckRow.Hide()
		nextCheckRow.Hide()
		body.Add(lastCheckRow)
		body.Add(nextCheckRow)
		if def, ok := node.Raw["default"].(string); ok && def != "" {
			body.Add(infoRow(locale.T("Default"), def))
		}
		// SPEC 097: активный участник группы помечается маркером — без него
		// окно показывало N равнозначных строк, и понять, через кого реально
		// идёт трафик, было нельзя.
		//
		// Выбор спрашиваем у ядра ОТДЕЛЬНЫМ запросом по тегу ЭТОЙ группы:
		// ProxyInfo.Now заполнен только у той группы, которую грузит вкладка,
		// а окно открывают для любой, в том числе вложенной. Запрос уходит в
		// горутину — сеть, и для удалённой машины это RTT до роутера.
		memberRows := make(map[string]*widget.Label, len(node.GroupMembers))
		memberDelays := make(map[string]*fynewidget.Label, len(node.GroupMembers))
		memberPenalties := make(map[string]*fynewidget.IconLabel, len(node.GroupMembers))
		for _, member := range node.GroupMembers {
			row, missing := memberRow(member, nodes)
			memberRows[member] = row
			// Задержка участника — своей меткой справа: в текст строки её
			// класть нельзя, маркер выбора переписывает этот текст целиком
			// (markSelected работает подстановкой), и число бы затиралось.
			delay := fynewidget.NewLabel(formatDelay(0))
			delay.Alignment = fyne.TextAlignTrailing
			memberDelays[member] = delay
			// Штрафы участника (GetGroup, только fastest / hold) — между
			// именем и задержкой; пусто, пока их нет.
			var line fyne.CanvasObject = row
			if missing {
				// Висячая ссылка: ядро такую группу не поднимет.
				line = fynewidget.NewTextLine(row, fynewidget.RowIcon(icons.Warning))
			}
			penalties := fynewidget.NewIconLabel(nil, "")
			penalties.Hide()
			memberPenalties[member] = penalties
			body.Add(container.NewBorder(nil, nil, nil,
				container.NewHBox(penalties, delay), line))
		}

		// Последние известные задержки участников — из того же списка, что
		// рисует вкладка «Серверы»: ядро отдаёт их в GroupProxies, второго
		// замера ради показа не заводим (участников бывают сотни, и веер
		// проб по открытию окна ударил бы по сетевому стеку — правило
		// [[subscription_scale_fanout]]).
		applyMemberDelays := func(list []api.ProxyInfo) {
			for i := range list {
				lbl, ok := memberDelays[list[i].Name]
				if !ok {
					continue
				}
				lbl.SetText(formatProxyDelay(list[i]))
			}
		}
		applyMemberDelays(ac.APIService.ProxiesListIn(scope))
		fetchMemberDelays := func() {
			tr, ok := proxyTransportFor(ac, target)
			if !ok {
				return
			}
			list, _, err := tr.GroupProxies(proxy.Name)
			if err != nil || len(list) == 0 {
				return
			}
			fyne.Do(func() { applyMemberDelays(list) })
		}
		go fetchMemberDelays()
		// Задержки участников ядро меряет само и в любой момент: окно
		// перечитывает их по его событию, а не только при открытии.
		var onClosed []func()
		// Авто-группу на gRPC-транспорте с GetGroup ведёт опрос состояния
		// проверки (ниже): задержки пишет он один, кадры подписки не нужны.
		pollCheck := false
		if node.Type == "urltest" && bound {
			if tr, ok := proxyTransportFor(ac, target); ok {
				_, pollCheck = tr.(services.GroupDetailSource)
			}
		}
		if tr, ok := proxyTransportFor(ac, target); ok && !pollCheck {
			if src, ok := tr.(groupsChangeSource); ok {
				trigger, stop := fynewidget.NewThrottled(coreDelaysRefreshMinGap, fetchMemberDelays)
				if cancel, err := src.SubscribeGroupsChanged(trigger); err == nil {
					onClosed = append(onClosed, cancel, stop)
				} else {
					debuglog.WarnLog("node info: subscribe groups: %v", err)
				}
			}
		}
		// Состояние проверки и штрафы: GetGroup раз в groupCheckPollEvery с,
		// время тикает раз в секунду, пока окно открыто.
		if pollCheck {
			detailSource := func() (services.GroupDetailSource, bool) {
				tr, ok := proxyTransportFor(ac, target)
				if !ok {
					return nil, false
				}
				src, ok := tr.(services.GroupDetailSource)
				return src, ok
			}
			{
				stop := startGroupCheckPoll(detailSource, proxy.Name, groupCheckWidgets{
					lastRow:   lastCheckRow,
					lastLbl:   lastCheckLbl,
					nextRow:   nextCheckRow,
					nextLbl:   nextCheckLbl,
					nextSpin:  nextCheckSpin,
					rows:      memberRows,
					delays:    memberDelays,
					penalties: memberPenalties,
				})
				// Анимация индикатора живёт своим тикером — окно закрыто,
				// крутить нечего.
				onClosed = append(onClosed, stop, nextCheckSpin.Stop)
			}
		}
		win.SetOnClosed(func() {
			for _, f := range onClosed {
				f()
			}
		})
		// Перерисовка метки: снимаем её со старого участника и ставим новому.
		// Идемпотентна — приходит на каждый кадр подписки, включая повтор
		// того же значения.
		markSelected := func(selected string) {
			for tag, row := range memberRows {
				want := tag == selected
				has := strings.Contains(row.Text, "   ● ")
				if want == has {
					continue
				}
				if want {
					row.SetText(strings.Replace(row.Text, "   · ", "   ● ", 1))
					row.TextStyle = uitheme.Heading
				} else {
					row.SetText(strings.Replace(row.Text, "   ● ", "   · ", 1))
					row.TextStyle = fyne.TextStyle{}
				}
				row.Refresh()
			}
		}

		// Живая подписка: ядро пушит смену выбора по событию, поэтому окно
		// отражает перевыбор само. Разовый снимок «замёрз» бы — у least_test
		// перевыбор случается по результатам url-теста в любой момент.
		windowTransport, _ := proxyTransportFor(ac, target)
		if sub, ok := windowTransport.(groupSelectionSource); ok {
			if cancel, err := sub.SubscribeGroupSelection(proxy.Name, func(selected string) {
				fyne.Do(func() { markSelected(selected) })
			}); err == nil {
				onClosed = append(onClosed, cancel) // иначе стрим и горутина переживут окно
			} else {
				debuglog.WarnLog("node info: subscribe group selection: %v", err)
			}
		} else {
			// Транспорт без подписки (Clash HTTP) — разовый снимок.
			go func(group string) {
				tr, ok := proxyTransportFor(ac, target)
				if !ok {
					return
				}
				_, now, err := tr.GroupProxies(group)
				if err != nil || strings.TrimSpace(now) == "" {
					return
				}
				fyne.Do(func() { markSelected(now) })
			}(proxy.Name)
		}

		// Живой пул балансировщика — только urltest-группы и только в
		// daemon-режиме (lx-RPC GetPool доступен по gRPC-каналу). Секция
		// наполняется асинхронно после показа окна: statics выше — из
		// конфига, а тут — текущее состояние работающего ядра.
		// Секция пула показывается ТОЛЬКО если у группы он реально есть.
		//
		// Режим (least_test | round_robin) по gRPC не отдаётся: в Group его
		// нет, type у обоих "urltest". Из локального config.json читать
		// нельзя — для удалённой машины он описывает чужое ядро. Поэтому
		// различаем по контракту ядра: непустые слоты GetPool = round_robin,
		// пустые = у группы нет балансировщика.
		//
		// Отсюда порядок: сперва спрашиваем пул, и лишь при непустом ответе
		// СОЗДАЁМ секцию. Пустой ответ (в т.ч. Unimplemented без
		// with_lx_command) не рисует ничего — про пул не говорим там, где
		// балансировки нет.
		if node.Type == "urltest" && bound && ac.DaemonPoolAvailable(target) {
			active := strings.TrimSpace(proxy.Now)
			if active == "" {
				active, _ = node.Raw["now"].(string)
			}
			body.Add(nodeInfoPoolSection(ac, target, proxy.Name, active))
		}
	}

	// Tailnet: состояние, вход, устройства, exit node — отдельной вкладкой
	// Network (SPEC 148; прежде секция SPEC 130). Только у tailscale-endpoint'а
	// и только там, где ядро отдаёт статус по gRPC.
	var networkTab fyne.CanvasObject
	if node.Type == configtypes.SchemeTailscale && ac.TailscaleAvailable(core.TailscaleIn(scope)) {
		networkTab = tailscaleNetworkTab(ac, win, proxy.Name, cfgPath, scope)
	}
	// OpenConnect: состояние подключения к шлюзу (SPEC 194 §3) — та же
	// вкладка Network, где ядро отдаёт статус по gRPC (daemon, машина).
	if node.Type == openConnectNodeType && ac.OpenConnectAvailable(core.CoreIn(scope)) {
		networkTab = openConnectNetworkTab(ac, win, proxy.Name, scope)
	}

	// WG/AWG: состояние в ядре и выключатель. Секция сама решает, рисоваться
	// ли, — по ответу ядра (addWireGuardSection).
	if bound && !node.IsGroup() {
		if node.Type == "masque-client" || node.Type == "masque" {
			addMasqueSection(ac, target, body, win, proxy.Name, coreconfig.HandshakeTag(node.Raw))
		} else {
			addWireGuardSection(ac, target, body, win, proxy.Name)
		}
	}

	// TLS-подробности отдельной секцией: их много и они длинные.
	if tlsRows := tlsInfoRows(node); len(tlsRows) > 0 {
		body.Add(widget.NewSeparator())
		body.Add(sectionHeader(locale.T("TLS")))
		for _, row := range tlsRows {
			body.Add(row)
		}
	}

	// Транспорт с параметрами (path/host/service_name).
	if trRows := transportInfoRows(node); len(trRows) > 0 {
		body.Add(widget.NewSeparator())
		body.Add(sectionHeader(locale.T("Transport")))
		for _, row := range trRows {
			body.Add(row)
		}
	}

	// Раздел «Уведомления» — ПОСЛЕДНИМ блоком вкладки «Подробности», под
	// всеми полями узла (дизайн владельца).
	addWarnSection()

	// JSON — отдельной вкладкой: он длинный и на общей странице оттеснял бы
	// разобранные поля вниз, ради которых окно и открывают.
	// fynewidget.NewJSONView: подсветка, номера строк, свёртка и выделение
	// мышью в свежих сборках; на Win7 — прежний Entry. Кнопка «Copy JSON»
	// забирает тело целиком без выделения.
	jsonTab := nodeInfoJSONTab(ac, target, bound, proxy.Name, prettyNodeJSON(node.Raw))

	tabs := container.NewAppTabs(
		container.NewTabItem(locale.T("Details"), withScrollGutter(root)),
	)
	if networkTab != nil {
		tabs.Append(container.NewTabItem(locale.T("Network"), networkTab))
	}
	// Diagnostics: проверка через узел и замер цепочки по позициям. Точка на
	// ярлыке — красная при ошибках узла, жёлтая при предупреждениях (LxBox).
	diagTab := container.NewTabItem(locale.T("Diagnostics"), nodeDiagnosticsTab(ac, target, bound, win, proxy, node, scope))
	switch nodewarn.TopSeverity(warnings) {
	case nodewarn.SeverityError:
		diagTab.Icon = theme.NewColoredResource(theme.RadioButtonCheckedIcon(), theme.ColorNameError)
	case nodewarn.SeverityWarning:
		diagTab.Icon = theme.NewColoredResource(theme.RadioButtonCheckedIcon(), theme.ColorNameWarning)
	}
	tabs.Append(diagTab)
	tabs.Append(container.NewTabItem(locale.T("Outbound JSON"), jsonTab))

	win.SetContent(fynetooltip.AddWindowToolTipLayer(tabs, win.Canvas()))
	win.Resize(fyne.NewSize(620, 680))
	fynewidget.CenterOnScreen(win)
	win.Show()
}

// nodeInfoJSONTab — вкладка JSON узла (SPEC 189). По умолчанию — узел, как он
// работает в ядре (`effective` из GetOutboundConfig, SPEC 165 ядра: после
// перехвата цепочкой, rewrite и выравнивания MTU); переключатель — на
// `original`, как узел написан в конфиге; ниже — что ядро поменяло. Ядро не
// отвечает (classic, ядро старше rc2, узла нет в работающем конфиге) — JSON
// из конфига лаунчера с подписью об этом.
func nodeInfoJSONTab(ac *core.AppController, target core.CoreTarget, bound bool, tag, launcherJSON string) fyne.CanvasObject {
	current := launcherJSON
	view := fynewidget.NewJSONView(current)
	source := fynewidget.NewLabel(locale.T("From the launcher config"))
	source.Importance = widget.LowImportance
	source.Wrapping = fyne.TextWrapWord
	changes := container.NewVBox()
	mode := widget.NewRadioGroup([]string{locale.T("Effective"), locale.T("Original")}, nil)
	mode.Horizontal = true
	mode.Hide()
	copyBtn := widget.NewButton(locale.T("Copy JSON"), func() { setClipboard(current) })

	top := container.NewBorder(nil, nil, mode, nil)
	tab, showChanges := nodeInfoJSONLayout(top, view.Object(), changes, source, copyBtn)

	if !bound {
		return tab
	}
	go func() {
		cfg, err := ac.NodeOutboundConfig(target, tag)
		fyne.Do(func() {
			if err != nil {
				debuglog.DebugLog("node info: outbound config %s: %v", tag, err)
				source.SetText(locale.T("From the launcher config: the core does not report this node"))
				return
			}
			effective, original := nodeJSONText(cfg.Effective), nodeJSONText(cfg.Original)
			show := func(text string) {
				current = text
				view.SetText(text)
			}
			show(effective)
			source.SetText(locale.T("From the running core"))
			if len(cfg.Original) > 0 {
				mode.OnChanged = func(sel string) {
					if sel == locale.T("Original") {
						show(original)
					} else {
						show(effective)
					}
				}
				mode.SetSelected(locale.T("Effective"))
				mode.Show()
			}
			if len(cfg.Changes) > 0 {
				changes.Add(sectionHeader(locale.Tf("Changes by the core (%d)", len(cfg.Changes))))
				for _, ch := range cfg.Changes {
					row := widget.NewLabel("  " + nodeConfigChangeText(ch))
					row.Wrapping = fyne.TextWrapWord
					changes.Add(row)
				}
			}
			if len(changes.Objects) > 0 {
				showChanges()
			}
		})
	}()
	return tab
}

// nodeInfoJSONLayout — вкладка JSON; showChanges ставит под текст правки ядра. Их
// бывает много (у WARP по MASQUE больше десятка), поэтому у них своя прокрутка и
// половина, которую можно сдвинуть, а источник и кнопка внизу видны всегда.
func nodeInfoJSONLayout(top, view, changes, source, copyBtn fyne.CanvasObject) (tab fyne.CanvasObject, showChanges func()) {
	body := container.NewStack(view)
	return container.NewBorder(top, container.NewVBox(source, copyBtn), nil, nil, body), func() {
		split := container.NewVSplit(view, container.NewVScroll(changes))
		split.SetOffset(0.6)
		body.Objects = []fyne.CanvasObject{split}
		body.Refresh()
	}
}

// nodeJSONText — JSON ядра с отступами; пустое значение — «{}».
func nodeJSONText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "{}"
	}
	var b bytes.Buffer
	if err := json.Indent(&b, raw, "", "  "); err != nil {
		return string(raw)
	}
	return b.String()
}

// nodeConfigChangeText — строка правки ядра: поле, откуда → куда, кто правил.
// Значения — компактным JSON; нет from — поле появилось, нет to — снято.
func nodeConfigChangeText(ch services.OutboundConfigChange) string {
	value := func(raw json.RawMessage) string {
		if len(raw) == 0 {
			return "—"
		}
		var b bytes.Buffer
		if json.Compact(&b, raw) != nil {
			return string(raw)
		}
		return b.String()
	}
	text := ch.Field + "   " + value(ch.From) + " → " + value(ch.To)
	byType, _ := ch.By["type"].(string)
	chain, _ := ch.By["chain"].(string)
	pos := ""
	if p, ok := ch.By["position"].(float64); ok {
		// Ядро считает позиции с нуля, окно Info — с единицы, как в списке
		// позиций цепочки.
		pos = strconv.Itoa(int(p) + 1)
	}
	switch byType {
	case "chain":
		text += "   " + locale.Tf("chain %s, position %s", chain, pos)
	case "chain_rewrite":
		text += "   " + locale.Tf("rewrite of chain %s", chain)
	case "mtu_align":
		text += "   " + locale.T("MTU alignment")
	case "":
	default:
		text += "   " + byType
	}
	return text
}

// withScrollGutter оборачивает содержимое в скролл с отступом под полосу
// прокрутки, чтобы она не наезжала на значения полей.
func withScrollGutter(body fyne.CanvasObject) fyne.CanvasObject {
	gutter := canvas.NewRectangle(color.Transparent)
	gutter.SetMinSize(fyne.NewSize(nodeInfoScrollbarGutter, 0))
	return container.NewScroll(container.NewBorder(nil, nil, nil, gutter, body))
}

// wheelScrollGutter — withScrollGutter для вкладки с полями: колесо над
// полем, обёрнутым wheel, двигает вкладку.
func wheelScrollGutter(body fyne.CanvasObject, wheel *components.WheelThrough) *container.Scroll {
	s := withScrollGutter(body).(*container.Scroll)
	wheel.SetScroll(s)
	return s
}

// finishNodeInfoWindow показывает окно без вкладок — используется, когда узла
// нет в конфиге и показывать в JSON-вкладке нечего.
func finishNodeInfoWindow(win fyne.Window, body fyne.CanvasObject) {
	win.SetContent(fynetooltip.AddWindowToolTipLayer(withScrollGutter(body), win.Canvas()))
	win.Resize(fyne.NewSize(620, 400))
	fynewidget.CenterOnScreen(win)
	win.Show()
}

// groupModeRows разворачивает параметры отбора и балансировки группы.
//
// Раньше окно показывало только url/interval, и всё, что относится к
// round_robin, оставалось невидимым: режим, окно допуска, липкость сессий.
// Эти поля определяют, как именно расходится трафик, — без них «Info» о
// группе ничего толком не сообщает.
func groupModeRows(node *wizardbusiness.ConfigNode) []*fyne.Container {
	var rows []*fyne.Container

	// mode — расширение форка (SPEC 088). Отсутствие означает умолчание
	// urltest: один самый быстрый узел по замерам.
	if node.Type == "urltest" {
		mode, _ := node.Raw["mode"].(string)
		if strings.TrimSpace(mode) == "" {
			mode = configtypes.CoreGroupModeFastest
		}
		// SPEC 195: «держать до отказа» на ядре lx.40 — fastest +
		// tolerance:false; без пометки строка читалась бы как обычный
		// автовыбор.
		if configtypes.URLTestGroupModeKind(mode, node.Raw["tolerance"]) == configtypes.GroupModeKindHold {
			mode += ", tolerance: false"
		}
		rows = append(rows, infoRow(locale.T("Selection mode"), mode))
	}

	// tolerance — окно, в пределах которого узлы считаются равными по
	// скорости: без него least_test дёргал бы выбор на каждой миллисекунде.
	if tolerance, ok := jsonNumberString(node.Raw["tolerance"]); ok {
		rows = append(rows, infoRow(locale.T("Tolerance"), tolerance+" ms"))
	}
	if idle, ok := node.Raw["idle_timeout"].(string); ok && idle != "" {
		rows = append(rows, infoRow(locale.T("Idle timeout"), idle))
	}

	balancer, ok := node.Raw["balancer"].(map[string]interface{})
	if !ok {
		return rows
	}

	// pool — сколько узлов держать в раздаче; 0 означает «весь состав».
	if pool, ok := jsonNumberString(balancer["pool"]); ok {
		rows = append(rows, infoRow(locale.T("Pool size"), pool))
	}
	if poolTolerance, ok := jsonNumberString(balancer["pool_tolerance"]); ok {
		rows = append(rows, infoRow(locale.T("Pool tolerance"), poolTolerance+" ms"))
	}

	// sticky_hash — по каким признакам соединение закрепляется за узлом.
	// Сентинел ["none"] означает «липкость выключена» (SPEC 210).
	if raw, ok := balancer["sticky_hash"].([]interface{}); ok {
		keys := make([]string, 0, len(raw))
		for _, item := range raw {
			if s, ok := item.(string); ok {
				keys = append(keys, s)
			}
		}
		value := strings.Join(keys, ", ")
		if len(keys) == 1 && keys[0] == "none" {
			value = locale.T("off")
		}
		if value != "" {
			rows = append(rows, infoRow(locale.T("Sticky by"), value))
		}
	}
	if ttl, ok := balancer["sticky_ttl"].(string); ok && ttl != "" {
		rows = append(rows, infoRow(locale.T("Sticky TTL"), ttl))
	}

	return rows
}

// jsonNumberString приводит числовое поле JSON к строке.
//
// После json.Unmarshal целые приезжают как float64 — печатать их «%v» дало бы
// «50» либо «5e+01» в зависимости от величины.
func jsonNumberString(v interface{}) (string, bool) {
	switch x := v.(type) {
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), true
	case int:
		return strconv.Itoa(x), true
	case int64:
		return strconv.FormatInt(x, 10), true
	case json.Number:
		return x.String(), true
	default:
		return "", false
	}
}

// sectionHeader — заголовок секции.
// nodeInfoPoolSection — секция живого пула балансировщика. Пустая, пока не
// пришёл непустой пул: у группы без балансировки (и при недоступном RPC)
// про пул не говорим вовсе. Кнопка ↻ перечитывает пул — состояние
// самовосстановления (карантин, заморозка) меняется, пока окно открыто.
func nodeInfoPoolSection(ac *core.AppController, target core.CoreTarget, group, active string) fyne.CanvasObject {
	box := container.NewVBox()
	var load func(first bool)
	render := func(pool services.PoolState, err error, first bool) {
		if first && (err != nil || len(pool.Slots) == 0) {
			return
		}
		box.RemoveAll()
		refresh := fynewidget.NewIconButton(theme.ViewRefreshIcon(), locale.T("Refresh"), func() { load(false) })
		refresh.Importance = widget.LowImportance
		box.Add(widget.NewSeparator())
		box.Add(container.NewBorder(nil, nil, nil, refresh, sectionHeader(locale.T("Live balancer pool (gRPC)"))))
		if err != nil || len(pool.Slots) == 0 {
			if err != nil {
				debuglog.WarnLog("node info: pool %s: %v", group, err)
			}
			empty := fynewidget.NewLabel("  " + locale.T("The core reports no pool for this group"))
			empty.Importance = widget.LowImportance
			box.Add(empty)
			box.Refresh()
			return
		}
		if line := poolStateLine(pool); line != "" {
			l := widget.NewLabel(line)
			l.Importance = widget.WarningImportance
			l.Wrapping = fyne.TextWrapWord
			box.Add(l)
		}
		for _, slot := range pool.Slots {
			delay := "—"
			if slot.Delay > 0 {
				delay = locale.Tf("%d ms", slot.Delay)
			}
			marker := " "
			if active != "" && slot.Tag == active {
				marker = "●"
			}
			row := fynewidget.NewLabel(fmt.Sprintf("  %s #%d  %s  ·  %s", marker, slot.Slot, slot.Tag, delay))
			row.Truncation = fyne.TextTruncateEllipsis
			if marker == "●" {
				row.TextStyle = uitheme.Heading
			}
			if slot.Quarantined {
				// Задержка карантинного узла — история пробы, а не признак
				// того, что узел в работе: строку гасим.
				row.Importance = widget.LowImportance
			}
			box.Add(row)
			if sub := poolSlotSubline(slot); sub != nil {
				box.Add(sub)
			}
		}
		box.Refresh()
	}
	load = func(first bool) {
		go func() {
			pool, err := ac.DaemonPoolState(target, group)
			fyne.Do(func() { render(pool, err, first) })
		}()
	}
	load(true)
	return box
}

// poolStateLine — строка состояния самовосстановления группы из ненулевых
// частей; пустая, когда всё нулевое (здоровый пул, не round_robin, старое ядро).
func poolStateLine(pool services.PoolState) string {
	var parts []string
	if pool.ShiftedKeys > 0 {
		parts = append(parts, locale.Tf("shifted keys: %d", pool.ShiftedKeys))
	}
	if pool.MarkedKeys > 0 {
		parts = append(parts, locale.Tf("address problems: %d", pool.MarkedKeys))
	}
	if pool.Frozen {
		if pool.FrozenSeconds > 0 {
			parts = append(parts, locale.Tf("frozen for %d s", pool.FrozenSeconds))
		} else {
			parts = append(parts, locale.T("frozen"))
		}
	}
	return strings.Join(parts, " · ")
}

// poolSlotSubline — вторая строка слота: отметка карантина (цветом ошибки) и
// счётчики. nil, когда узел не в карантине и оба счётчика нулевые.
func poolSlotSubline(slot services.PoolSlot) fyne.CanvasObject {
	if !slot.Quarantined && slot.Connections == 0 && slot.ConfirmedFailures == 0 {
		return nil
	}
	line := container.NewHBox(widget.NewLabel("     "))
	if slot.Quarantined {
		q := widget.NewLabel(locale.T("quarantine"))
		q.Importance = widget.DangerImportance
		line.Add(q)
	}
	counters := fynewidget.NewLabel(locale.Tf("connections %d · failures %d", slot.Connections, slot.ConfirmedFailures))
	counters.Importance = widget.LowImportance
	line.Add(counters)
	return line
}

func sectionHeader(text string) *fynewidget.Label { return fynewidget.SectionHeader(text) }

// nodeInfoKeyColumnWidth — ширина колонки с названиями полей.
//
// Фиксированная: без неё каждая строка сама решает, сколько занять под ключ, и
// колонка значений разъезжается — «Tag» и «REALITY public key» дают разный
// отступ, читать невозможно. Ширина — по самым длинным постоянным названиям в
// текущем языке, но не меньше 110: раньше было ровно 110, и «REALITY public
// key» обрезался при свободном месте справа.
func nodeInfoKeyColumnWidth() float32 {
	w := float32(110)
	for _, key := range []string{locale.T("REALITY public key"), locale.T("Skip cert verify")} {
		if kw := fyne.MeasureText(key, theme.TextSize(), fyne.TextStyle{}).Width + 2*theme.InnerPadding(); kw > w {
			w = kw
		}
	}
	return w
}

// nodeInfoScrollbarGutter — отступ справа под полосу прокрутки.
//
// В проекте принято резервировать место под скроллбар, чтобы он не наезжал на
// содержимое (см. components.ScrollbarGutterWidth).
const nodeInfoScrollbarGutter = 5

// infoRow — строка «ключ  значение» без рамок: ключ серым, значение текстом.
//
// Значение — выделяемый Label: его можно выделить и скопировать. Обрезка
// многоточием обязательна — без неё длинное значение растягивает окно.
func infoRow(key, value string) *fyne.Container {
	row, _ := infoRowLabel(key, value)
	return row
}

// infoRowLabel — infoRow, отдающий значение для последующих обновлений.
func infoRowLabel(key, value string) (*fyne.Container, *widget.Label) {
	valueLabel := widget.NewLabel(value)
	valueLabel.Selectable = true
	valueLabel.Truncation = fyne.TextTruncateEllipsis

	return container.NewBorder(nil, nil, infoKeyCell(key), nil, valueLabel), valueLabel
}

// infoKeyCell — ячейка ключа строки: серый текст в колонке общей ширины.
func infoKeyCell(key string) fyne.CanvasObject {
	keyLabel := fynewidget.NewLabel(key)
	keyLabel.Importance = widget.LowImportance
	keyLabel.Truncation = fyne.TextTruncateEllipsis

	// Распорка задаёт колонке ключей одинаковую ширину во всех строках.
	keySpacer := canvas.NewRectangle(color.Transparent)
	keySpacer.SetMinSize(fyne.NewSize(nodeInfoKeyColumnWidth(), 0))
	return container.NewStack(keySpacer, keyLabel)
}

// memberRow — строка члена группы с его собственным подзаголовком.
// missing — такого узла в конфиге нет.
func memberRow(tag string, nodes *wizardbusiness.ConfigNodes) (row *widget.Label, missing bool) {
	line := "   · " + tag
	member := nodes.Lookup(tag)
	if member != nil {
		if parts := member.SubtitleParts(); len(parts) > 0 {
			line += "  (" + strings.Join(parts, "·") + ")"
		}
	}
	l := widget.NewLabel(line)
	l.Truncation = fyne.TextTruncateEllipsis
	return l, member == nil
}

// tlsInfoRows разворачивает блок tls в строки.
func tlsInfoRows(node *wizardbusiness.ConfigNode) []*fyne.Container {
	tls, ok := node.Raw["tls"].(map[string]interface{})
	if !ok {
		return nil
	}

	var rows []*fyne.Container
	if sni, ok := tls["server_name"].(string); ok && sni != "" {
		rows = append(rows, infoRow(locale.T("SNI"), sni))
	}
	if alpn, ok := tls["alpn"].([]interface{}); ok && len(alpn) > 0 {
		parts := make([]string, 0, len(alpn))
		for _, a := range alpn {
			if s, ok := a.(string); ok {
				parts = append(parts, s)
			}
		}
		rows = append(rows, infoRow("ALPN", strings.Join(parts, ", ")))
	}
	if insecure, ok := tls["insecure"].(bool); ok && insecure {
		rows = append(rows, infoRow(locale.T("Skip cert verify"), "true"))
	}
	if utls, ok := tls["utls"].(map[string]interface{}); ok {
		if fp, ok := utls["fingerprint"].(string); ok && fp != "" {
			rows = append(rows, infoRow(locale.T("uTLS fingerprint"), fp))
		}
	}
	if reality, ok := tls["reality"].(map[string]interface{}); ok {
		if pk, ok := reality["public_key"].(string); ok && pk != "" {
			rows = append(rows, infoRow(locale.T("REALITY public key"), pk))
		}
		if sid, ok := reality["short_id"].(string); ok && sid != "" {
			rows = append(rows, infoRow(locale.T("REALITY short ID"), sid))
		}
	}
	return rows
}

// transportInfoRows разворачивает блок transport в строки.
func transportInfoRows(node *wizardbusiness.ConfigNode) []*fyne.Container {
	tr, ok := node.Raw["transport"].(map[string]interface{})
	if !ok {
		return nil
	}

	var rows []*fyne.Container
	if path, ok := tr["path"].(string); ok && path != "" {
		rows = append(rows, infoRow(locale.T("Path"), path))
	}
	if headers, ok := tr["headers"].(map[string]interface{}); ok {
		if host, ok := headers["Host"].(string); ok && host != "" {
			rows = append(rows, infoRow("Host", host))
		}
	}
	if sn, ok := tr["service_name"].(string); ok && sn != "" {
		rows = append(rows, infoRow(locale.T("Service name"), sn))
	}
	if med, ok := tr["max_early_data"].(float64); ok && med > 0 {
		rows = append(rows, infoRow(locale.T("Max early data"),
			fmt.Sprintf("%d", int(med))))
	}
	return rows
}

// prettyNodeJSON форматирует объект узла с отсортированными ключами.
func prettyNodeJSON(raw map[string]interface{}) string {
	if raw == nil {
		return "{}"
	}
	// json.MarshalIndent сортирует ключи map сам — порядок стабилен между
	// открытиями окна, и глазу не приходится заново искать поле.
	data, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		// Падать нельзя: окно — диагностический инструмент, и оно обязано
		// открыться даже на странном узле.
		keys := make([]string, 0, len(raw))
		for k := range raw {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return fmt.Sprintf("// %v\n%s", err, strings.Join(keys, "\n"))
	}
	return string(data)
}

// formatLastDelay — строка «Last delay» окна Info: свой пинг лаунчера, а
// замер ядра — в скобках со знаком «~». Своего пинга нет — только замер ядра.
func formatLastDelay(p api.ProxyInfo) string {
	if p.DelayFromCore || p.Delay == 0 {
		return formatProxyDelay(p)
	}
	if p.CoreDelay > 0 {
		return formatDelay(p.Delay) + " (" + serversCoreDelayPrefix + formatDelay(p.CoreDelay) + ")"
	}
	return formatDelay(p.Delay)
}

// withOwnDelay подставляет строке, пришедшей из ядра, свой пинг лаунчера из
// списка серверов области — чтобы окно Info, открытое из Core runtime,
// показывало то же, что открытое из списка.
func withOwnDelay(ac *core.AppController, scope services.ProxyScope, p api.ProxyInfo) api.ProxyInfo {
	for _, own := range ac.APIService.ProxiesListIn(scope) {
		if own.Name == p.Name {
			if own.Delay != 0 && !own.DelayFromCore {
				p.Delay = own.Delay
				p.DelayFromCore = false
			}
			break
		}
	}
	return p
}

// formatProxyDelay — formatDelay с пометкой происхождения: задержка, которую
// намерило ядро, а не лаунчер, идёт со знаком «~», как в списке серверов.
func formatProxyDelay(p api.ProxyInfo) string {
	if p.DelayFromCore && p.Delay > 0 {
		return serversCoreDelayPrefix + formatDelay(p.Delay)
	}
	return formatDelay(p.Delay)
}

// formatDelay человекочитаемо описывает последний замер.
func formatDelay(delay int64) string {
	switch {
	case delay > 0:
		return fmt.Sprintf("%d ms", delay)
	case delay == -1:
		return locale.T("Error")
	default:
		return "—"
	}
}

// groupsChangeSource — транспорт, сообщающий «группы или задержки ядра
// изменились» (кадр gRPC SubscribeGroups). У Clash-транспорта его нет.
type groupsChangeSource interface {
	SubscribeGroupsChanged(onChange func()) (func(), error)
}

// coreDelaysRefreshMinGap — не чаще чего окна перечитывают замеры ядра по его
// событиям: при url-тесте большой группы кадры идут пачкой.
const coreDelaysRefreshMinGap = time.Second

// groupSelectionSource — транспорт, умеющий пушить смену выбранного узла
// группы (gRPC SubscribeGroups). Clash-транспорт его не реализует — там
// остаётся разовый снимок.
type groupSelectionSource interface {
	SubscribeGroupSelection(group string, onSelected func(string)) (func(), error)
}
