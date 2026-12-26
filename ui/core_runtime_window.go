// File core_runtime_window.go — окно «что сейчас живёт в ядре».
//
// Заменило плоский диалог «Selector -> Active Outbound» (строки текста по
// одной на группу). Довод переделки: у ядра есть сущности, которых вкладка
// серверов не показывает вовсе — endpoint без роли выхода (tailscale с
// advertise_exit_node) ни в одну группу не входит, и для вкладки, которая
// умеет смотреть только на группы, его не существует. Узел работает, а
// наблюдать его негде.
//
// Окно — контейнер ВКЛАДОК по сущностям ядра. Вкладка сама знает, откуда
// берёт строки; окно про содержимое не знает ничего. Сегодня две вкладки
// (Направления, Endpoints), завтра — Inbounds или Tailnet, когда ядро
// начнёт отдавать их состояние; ни первые две, ни окно при этом не трогаются.
//
// Каждая строка узла несёт ⓘ → showNodeInfoWindow: это точка расширения.
// Когда форк отдаст статус tailnet (auth / IP / пиры / подтверждён ли анонс),
// он появится ВНУТРИ окна инфо tailscale-узла, а список останется прежним.
package ui

import (
	"errors"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	ttwidget "github.com/dweymouth/fyne-tooltip/widget"
	"singbox-launcher/api"
	"singbox-launcher/core"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/nodewarn"
	"singbox-launcher/internal/textnorm"
	"singbox-launcher/internal/uitheme"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// coreRuntimeDirection — одна строка вкладки Направлений: группа и то, что
// она выбрала прямо сейчас.
type coreRuntimeDirection struct {
	Group string
	// Active — выбранный узел; пусто = группа ничего не выбрала.
	Active api.ProxyInfo
	// Err — ошибка опроса группы; строка тогда показывает её вместо узла.
	Err error
}

// coreRuntimeEndpoint — одна строка вкладки Endpoints.
type coreRuntimeEndpoint struct {
	Node *wizardbusiness.ConfigNode
	// Live — снимок из ядра, если endpoint нашёлся в какой-нибудь группе
	// (тогда у него есть пинг). nil = ядро про него как о члене группы не
	// знает — это норма для tailscale без exit_node.
	Live *api.ProxyInfo
}

// coreRuntimeSnapshot — всё, что окно показывает; собирается в фоне одним
// проходом, чтобы вкладки не дёргали транспорт порознь.
type coreRuntimeSnapshot struct {
	Directions []coreRuntimeDirection
	Endpoints  []coreRuntimeEndpoint
	// Nodes — все узлы, о которых ядро знает как об участниках групп (сами
	// группы и служебные выходы не в счёт), с задержкой, которую намерило
	// ЯДРО. Порядок — первого появления при обходе групп.
	Nodes []api.ProxyInfo
}

// collectCoreRuntimeSnapshot опрашивает ядро и конфиг области scope.
//
// groups — список групп в порядке показа (тот же, что в выпадашке вкладки).
// Одного прохода по группам хватает на обе вкладки: Направления берут «now»,
// Endpoints — пинг тех endpoint'ов, что состоят в группах. Endpoint'ы вне
// групп приходят из config.json (ConfigNodes.Endpoints) — ядро их как
// членов групп не отдаёт.
func collectCoreRuntimeSnapshot(ac *core.AppController, scope services.ProxyScope, transport services.ProxyTransport, groups []string) coreRuntimeSnapshot {
	var snap coreRuntimeSnapshot

	// Живые снимки по тегу: endpoint, состоящий в группе, получит отсюда пинг.
	liveByTag := make(map[string]api.ProxyInfo)

	nodes := wizardbusiness.LoadConfigNodes(effectiveNodeConfigPath(ac, scope))
	// Вложенные группы (urltest внутри selector) в списке groups не значатся,
	// а узлы лежат именно в них — их состав добирается отдельным обходом.
	asked := make(map[string]bool, len(groups))
	var nested []string
	seenNode := make(map[string]bool)
	collect := func(proxies []api.ProxyInfo) {
		for _, p := range proxies {
			liveByTag[p.Name] = p
			cn := nodes.Lookup(p.Name)
			switch {
			case cn.IsGroup() || coreRuntimeIsGroupType(p.ClashType):
				if !asked[p.Name] {
					asked[p.Name] = true
					nested = append(nested, p.Name)
				}
			case cn.IsService() || seenNode[p.Name]:
			default:
				seenNode[p.Name] = true
				snap.Nodes = append(snap.Nodes, p)
			}
		}
	}
	for _, g := range groups {
		asked[g] = true
	}

	// Один запрос на все группы, если транспорт умеет (SPEC 197, волна 2);
	// иначе — по запросу на группу, как раньше.
	groupProxies := services.GroupLookup(transport)
	for _, g := range groups {
		proxies, now, err := groupProxies(g)
		dir := coreRuntimeDirection{Group: g, Err: err}
		if err == nil {
			collect(proxies)
			if now != "" {
				if p, ok := liveByTag[now]; ok {
					dir.Active = p
				} else {
					// Выбран узел, которого нет в списке группы (вложенная
					// группа, direct-out): показываем хотя бы имя.
					dir.Active = api.ProxyInfo{Name: now, DisplayName: textnorm.NormalizeProxyDisplay(now)}
				}
			}
		}
		snap.Directions = append(snap.Directions, dir)
	}
	// nested растёт по ходу обхода: группа в группе в группе тоже дойдёт.
	for i := 0; i < len(nested); i++ {
		if proxies, _, err := groupProxies(nested[i]); err == nil {
			collect(proxies)
		}
	}

	for _, n := range nodes.Endpoints() {
		ep := coreRuntimeEndpoint{Node: n}
		if p, ok := liveByTag[n.Tag]; ok {
			pc := p
			ep.Live = &pc
		}
		snap.Endpoints = append(snap.Endpoints, ep)
	}
	sort.SliceStable(snap.Endpoints, func(i, j int) bool {
		return snap.Endpoints[i].Node.Tag < snap.Endpoints[j].Node.Tag
	})
	return snap
}

// coreRuntimeIsGroupType — тип строки из ядра говорит «это группа». Нужен
// рядом с проверкой по конфигу: у удалённой машины локального конфига может
// не быть, и Lookup тогда ничего не находит.
func coreRuntimeIsGroupType(clashType string) bool {
	switch strings.ToLower(clashType) {
	case "selector", "urltest", "fallback":
		return true
	}
	return false
}

// showCoreRuntimeWindow открывает окно. Опрос идёт в фоне; окно показывается
// сразу с надписью «загрузка», чтобы клик по кнопке не выглядел потерянным.
//
// Application.NewWindow, а не модальный попап: содержимое растёт с числом
// групп и endpoint'ов, и попап Fyne тянулся бы до MinSize контента.
func showCoreRuntimeWindow(ac *core.AppController, scope services.ProxyScope, transport services.ProxyTransport, groups []string) {
	if ac == nil || ac.UIService == nil || ac.UIService.Application == nil {
		return
	}
	win := ac.UIService.Application.NewWindow(locale.T("Core runtime"))
	cfgPath := effectiveNodeConfigPath(ac, scope)

	dirBox := container.NewVBox(widget.NewLabel(locale.T("Loading…")))
	epBox := container.NewVBox(widget.NewLabel(locale.T("Loading…")))

	// Вкладка Nodes: задержки узлов, как их намерило ядро (вкладка Servers
	// показывает свой пинг лаунчера, когда он есть). widget.List, а не VBox:
	// узлов бывают сотни.
	var runtimeNodes []api.ProxyInfo
	nodesList := widget.NewList(
		func() int { return len(runtimeNodes) },
		func() fyne.CanvasObject {
			name := canvas.NewText("", theme.Color(theme.ColorNameForeground))
			name.TextSize = serversNameTextSize
			name.TextStyle.Bold = true
			sub := canvas.NewText("", theme.Color(theme.ColorNamePlaceHolder))
			sub.TextSize = serversSubtitleTextSize
			title := container.New(tightVBoxLayout{gap: serversTitleSubtitleGap}, name, sub)
			delay := widget.NewLabel("")
			delay.Alignment = fyne.TextAlignTrailing
			infoBtn := fynewidget.NewIconButton(theme.InfoIcon(), locale.T("Details"), nil)
			infoBtn.Importance = widget.LowImportance
			return container.NewBorder(nil, nil, nil, container.NewCenter(container.NewHBox(delay, infoBtn)), title)
		},
		func(id widget.ListItemID, o fyne.CanvasObject) {
			if id < 0 || id >= len(runtimeNodes) {
				return
			}
			p := runtimeNodes[id]
			row := o.(*fyne.Container)
			title := row.Objects[0].(*fyne.Container)
			right := row.Objects[1].(*fyne.Container).Objects[0].(*fyne.Container)
			name := title.Objects[0].(*canvas.Text)
			sub := title.Objects[1].(*canvas.Text)
			name.Text = p.DisplayOrName()
			name.Refresh()
			sub.Text = ""
			if node := wizardbusiness.LoadConfigNodes(cfgPath).Lookup(p.Name); node != nil {
				sub.Text = strings.Join(node.SubtitleParts(), "·")
			}
			sub.Refresh()
			right.Objects[0].(*widget.Label).SetText(formatProxyDelay(p))
			right.Objects[1].(*ttwidget.Button).OnTapped = func() { showNodeInfoWindow(ac, withOwnDelay(ac, scope, p), cfgPath, scope) }
		},
	)

	nodesEmpty := fynewidget.NewLabel(locale.T("The core reports no nodes: it is stopped or has no groups."))
	nodesEmpty.Importance = widget.LowImportance
	nodesEmpty.Wrapping = fyne.TextWrapWord
	nodesEmpty.Hide()

	// SPEC 189: весь конфиг, как его исполняет ядро (GetEffectiveConfig,
	// SPEC 165 ядра) — после перехвата цепочками, rewrite и выравнивания MTU.
	// Ядро не отдаёт (classic, ядро старше rc2) — вкладка говорит об этом.
	effText := ""
	effView := fynewidget.NewJSONView("")
	effNote := fynewidget.NewLabel(locale.T("Loading…"))
	effNote.Importance = widget.LowImportance
	effNote.Wrapping = fyne.TextWrapWord
	effCopy := widget.NewButton(locale.T("Copy JSON"), func() { setClipboard(effText) })
	effTab := container.NewBorder(nil, container.NewVBox(effNote, effCopy), nil, nil, effView.Object())

	tabs := container.NewAppTabs(
		container.NewTabItem(locale.T("Directions"), components.WrapInScrollWithGutter(dirBox)),
		container.NewTabItem(locale.T("Nodes"), container.NewStack(nodesList, container.NewVBox(nodesEmpty))),
		container.NewTabItem(locale.T("Endpoints"), components.WrapInScrollWithGutter(epBox)),
		container.NewTabItem(locale.T("Effective config"), effTab),
	)
	target, bound := nodeWindowTarget(scope)

	setNodes := func(nodes []api.ProxyInfo) {
		runtimeNodes = nodes
		setVisible(nodesEmpty, len(nodes) == 0)
		nodesList.Refresh()
	}

	var reload func()
	reloadBtn := fynewidget.NewIconButton(theme.ViewRefreshIcon(), locale.T("Refresh"), func() { reload() })
	reloadBtn.Importance = widget.LowImportance
	closeBtn := widget.NewButton(locale.T("Close"), func() { win.Close() })
	buttons := container.NewHBox(reloadBtn, layout.NewSpacer(), closeBtn)

	reload = func() {
		reloadBtn.Disable()
		go func() {
			snap := collectCoreRuntimeSnapshot(ac, scope, transport, groups)
			eff, effErr := "", error(nil)
			if bound {
				eff, effErr = ac.EffectiveCoreConfig(target)
			} else {
				effErr = errors.New("no machine")
			}
			fyne.Do(func() {
				renderCoreRuntimeDirections(dirBox, ac, snap.Directions, cfgPath, scope)
				renderCoreRuntimeEndpoints(epBox, ac, snap.Endpoints, cfgPath, scope)
				setNodes(snap.Nodes)
				if effErr != nil {
					effText = ""
					effView.SetText("")
					effNote.SetText(locale.T("The core does not report its effective config (classic mode or a core older than 1.14.4-lx.37-rc.2)."))
				} else {
					effText = nodeJSONText([]byte(eff))
					effView.SetText(effText)
					effNote.SetText(locale.T("The config as the core runs it: chains rewritten into detours, MTU aligned."))
				}
				reloadBtn.Enable()
			})
		}()
	}

	// Живое обновление: ядро сообщает о перевыборе узла и о новых задержках
	// своих url-тестов — вкладки с узлами перечитываются по этому сигналу.
	// Effective config сюда не входит: он от задержек не зависит, а
	// перерисовка большого JSON сбивала бы прокрутку.
	reloadLive := func() {
		snap := collectCoreRuntimeSnapshot(ac, scope, transport, groups)
		fyne.Do(func() {
			renderCoreRuntimeDirections(dirBox, ac, snap.Directions, cfgPath, scope)
			renderCoreRuntimeEndpoints(epBox, ac, snap.Endpoints, cfgPath, scope)
			setNodes(snap.Nodes)
		})
	}
	onClosed := func() {}
	if src, ok := transport.(groupsChangeSource); ok {
		trigger, stop := fynewidget.NewThrottled(coreDelaysRefreshMinGap, reloadLive)
		if cancel, err := src.SubscribeGroupsChanged(trigger); err == nil {
			onClosed = func() { cancel(); stop() }
		} else {
			stop()
		}
	}

	win.SetOnClosed(func() {
		onClosed()
		fynewidget.DestroyWindowToolTipLayer(win)
	})
	fynewidget.SetWindowContent(win, container.NewBorder(nil, buttons, nil, nil, tabs))
	win.Resize(fyne.NewSize(560, 480))
	fynewidget.CenterOnScreen(win)
	win.Show()
	reload()
}

// renderCoreRuntimeDirections — вкладка Направлений: имя группы, под ним
// стрелка и активный узел строкой списка. Состав группы НЕ разворачивается:
// он и так на вкладке серверов, здесь нужен ответ «куда идёт трафик».
func renderCoreRuntimeDirections(box *fyne.Container, ac *core.AppController, dirs []coreRuntimeDirection, cfgPath string, scope services.ProxyScope) {
	box.Objects = nil
	if len(dirs) == 0 {
		box.Add(widget.NewLabel(locale.T("No selector groups in the config.")))
		box.Refresh()
		return
	}
	for _, d := range dirs {
		head := widget.NewLabel(d.Group)
		head.TextStyle = uitheme.Heading
		box.Add(head)

		switch {
		case d.Err != nil:
			errLbl := fynewidget.NewLabel(coreRuntimeTreeBranch + locale.Tf("error: %v", d.Err))
			errLbl.Importance = widget.LowImportance
			errLbl.Wrapping = fyne.TextWrapWord
			box.Add(errLbl)
		case d.Active.Name == "":
			none := fynewidget.NewLabel(coreRuntimeTreeBranch + locale.T("(no active outbound)"))
			none.Importance = widget.LowImportance
			box.Add(none)
		default:
			box.Add(coreRuntimeNodeRow(ac, d.Active, cfgPath, scope, coreRuntimeTreeBranch))
		}
	}
	box.Refresh()
}

// renderCoreRuntimeEndpoints — вкладка Endpoints: все endpoint'ы конфига.
//
// Статус по типу: у endpoint'а, состоящего в группе (wireguard как выход),
// есть живой пинг; у остального — только факт присутствия в конфиге. Пинг
// tailscale-узлу без exit_node не рисуется намеренно: /delay через него
// ушёл бы в tailnet и вернул ошибку, а не задержку — число врало бы.
func renderCoreRuntimeEndpoints(box *fyne.Container, ac *core.AppController, eps []coreRuntimeEndpoint, cfgPath string, scope services.ProxyScope) {
	box.Objects = nil
	if len(eps) == 0 {
		box.Add(widget.NewLabel(locale.T("No endpoints in the config.")))
		box.Refresh()
		return
	}
	for _, ep := range eps {
		info := api.ProxyInfo{Name: ep.Node.Tag, DisplayName: textnorm.NormalizeProxyDisplay(ep.Node.Tag), ClashType: ep.Node.Type}
		if ep.Live != nil {
			info = *ep.Live
		}
		row := coreRuntimeNodeRow(ac, info, cfgPath, scope, "  ")
		// У tailscale в колонке вместо пинга — слово состояния из кеша стрима
		// (SPEC 130): «starting», «running», «needs login». Подробности — в ⓘ.
		if ep.Node.Type == configtypes.SchemeTailscale {
			if st, ok := ac.TailscaleStatus(core.TailscaleIn(scope), ep.Node.Tag); ok {
				row = coreRuntimeNodeRowWithStatus(ac, info, cfgPath, scope, "  ", tailscaleStateLabel(st.BackendState))
			}
		}
		box.Add(row)
	}
	box.Refresh()
}

// coreRuntimeTreeBranch — маркер «ветка дерева» перед активным узлом
// Направления, как в дереве файлов. Box-drawing, а не «→»: стрелка в
// шрифте Fyne есть, но с пробелом сразу после неё рисуется плиткой �
// (наблюдение владельца), а ветка под заголовком группы по смыслу и точнее.
const coreRuntimeTreeBranch = "└─ "

// coreRuntimeNodeRow — строка узла: имя с подзаголовком (тип·транспорт)
// слева, пинг и ⓘ справа. Оформление повторяет строку вкладки серверов —
// те же canvas.Text и tightVBoxLayout, — чтобы глаз не переучивался; ⓘ
// открывает то же окно инфо, что и там.
//
// Имя и подзаголовок — ОДИН блок, а не два виджета в VBox: у widget.Label
// свой внутренний отступ, и два Label'а разъезжались в три строки с ⓘ,
// повисшим между ними. prefix — маркер слева (ветка у Направления, отступ у
// Endpoint'а).
func coreRuntimeNodeRow(ac *core.AppController, p api.ProxyInfo, cfgPath string, scope services.ProxyScope, prefix string) fyne.CanvasObject {
	return coreRuntimeNodeRowWithStatus(ac, p, cfgPath, scope, prefix, formatProxyDelay(p))
}

// coreRuntimeNodeRowWithStatus — та же строка, но с ЯВНЫМ текстом колонки
// статуса вместо пинга. Нужна tailscale-узлу: пинг через него врал бы, а
// слово состояния из стрима — нет.
func coreRuntimeNodeRowWithStatus(ac *core.AppController, p api.ProxyInfo, cfgPath string, scope services.ProxyScope, prefix, status string) fyne.CanvasObject {
	// Имя — ЧИСТОЕ, как на вкладке Servers: знак info переехал в подстроку
	// (см. nodewarn/info_icon.go). Ключом узла везде остаётся p.Name.
	warns := nodeWarningsFor(ac, p.Name, scope)
	name := canvas.NewText(prefix+p.DisplayOrName(), theme.Color(theme.ColorNameForeground))
	name.TextSize = serversNameTextSize
	name.TextStyle.Bold = true

	// Подзаголовок — из конфига, как на вкладке: Clash API отдаёт только тип.
	// Пустой всё равно занимает место: строки одной высоты читаются как
	// список, разной — как ошибка вёрстки.
	subText := ""
	if node := wizardbusiness.LoadConfigNodes(cfgPath).Lookup(p.Name); node != nil {
		subText = strings.Join(node.SubtitleParts(), "·")
	}
	// SPEC 131 §6: деградации конвейера вытесняют состав — тот же порядок
	// важности, что на вкладке Servers (serversNodeSubtitle). Строка одна, и
	// «что с узлом не так» в ней главнее «из чего он сделан».
	if warn := nodewarn.Subtitle(warns); warn != "" {
		subText = warn
	}
	sub := canvas.NewText("", theme.Color(theme.ColorNamePlaceHolder))
	sub.TextSize = serversSubtitleTextSize
	// Иконка info — в подстроке. Строки этого окна не переиспользуются
	// (обычный VBox, не widget.List), поэтому место знака выбирается сразу и
	// навсегда — Show/Hide тут не нужен, нужен тот же Update.
	subLine := nodewarn.NewInfoSubtitleLine(sub)
	subLine.SetText(subText, warns)
	title := container.New(tightVBoxLayout{gap: serversTitleSubtitleGap}, name, subLine.Content)

	delay := widget.NewLabel(status)
	delay.Alignment = fyne.TextAlignTrailing

	infoBtn := fynewidget.NewIconButton(theme.InfoIcon(), locale.T("Details"), func() {
		showNodeInfoWindow(ac, withOwnDelay(ac, scope, p), cfgPath, scope)
	})
	infoBtn.Importance = widget.LowImportance

	// Правый кластер центрируется по вертикали относительно двухэтажного
	// заголовка — иначе ⓘ прижимается к верхнему краю строки.
	right := container.NewCenter(container.NewHBox(delay, infoBtn))
	return container.NewBorder(nil, nil, nil, right, title)
}
