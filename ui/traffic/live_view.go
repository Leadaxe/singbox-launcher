package traffic

import (
	"net"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	tprof "singbox-launcher/internal/traffic"
	"singbox-launcher/internal/uitheme"
)

// liveView is the system-wide stream tab. Maintains an in-memory ring of
// the most recent events, plus client-side filters (kind chips + search
// box + per-process filter). All filtering is done on display — the
// profiler streams everything to us.
type liveView struct {
	Content fyne.CanvasObject
	deps    WindowDeps

	mu     sync.Mutex
	events []tprof.TrafficEvent
	// rejected — отказы правил на экране, отдельно от events: это записи,
	// которые обновляются на месте, а не события. cleared — счётчики строк,
	// убранных кнопкой Clear: строка вернётся с новым отказом.
	rejected   []tprof.TrafficEvent
	rejVersion uint64
	rejSupport tprof.RejectedSupport
	cleared    map[string]int64
	rejCheck   *ttwidget.Check
	// shown — events и rejected по времени через фильтр; nil — пересобрать.
	shown   []tprof.TrafficEvent
	filter  liveFilter
	list    *widget.List
	statusL *widget.Label
	unsub   func()
	stopCh  chan struct{}
	// stopRedraw гасит отложенную перерисовку по событиям.
	stopRedraw func()

	// Списки маршрутных фильтров и отпечаток их последнего набора:
	// перезаполнять на каждом тике значило бы схлопывать раскрытый список
	// под курсором.
	clientSel   *widget.Select
	outboundSel *widget.Select
	ruleSel     *widget.Select
	optsSig     string

	// paused — when true, new events from the profiler subscription are
	// dropped instead of appended to v.events. The subscription itself
	// stays open (profiler keeps recording in background); pause just
	// freezes the live-view buffer so the user can read what's on screen
	// without it scrolling away. Set via the Pause/Resume toggle.
	paused bool
}

// liveFilter is the user's current filter state. Defaults: everything on,
// no search.
type liveFilter struct {
	ShowDNS      bool
	ShowDNSFail  bool
	ShowTCP      bool
	ShowTCPClose bool
	ShowUDP      bool
	ShowRejected bool
	Search       string
	Process      string // empty = all processes
	// Три списка из вкладки By client: перечислимое отбирается точным
	// совпадением, а не поиском по подстроке. Пустое значение — «все».
	Client   string
	Outbound string
	Rule     string
	// RejRule — только отказы одного правила: переход с вкладки By rule.
	RejRule rejectedRule
}

func defaultLiveFilter() liveFilter {
	return liveFilter{
		ShowDNS:      true,
		ShowDNSFail:  true,
		ShowTCP:      true,
		ShowTCPClose: true,
		ShowUDP:      true,
		ShowRejected: true,
	}
}

// liveViewRingSize caps the live view's in-memory list. Without a cap a
// chatty target could grow it forever; 5000 fits comfortably in a Fyne
// List and ~10 MB of RAM.
const liveViewRingSize = 5000

// trafficRedrawGap — не чаще чего окно перерисовывается по событиям трафика.
const trafficRedrawGap = 250 * time.Millisecond

func buildLiveView(deps WindowDeps) *liveView {
	v := &liveView{deps: deps, filter: defaultLiveFilter(), stopCh: make(chan struct{})}

	v.statusL = widget.NewLabel("")
	updateStatus := func() {
		v.mu.Lock()
		n := len(v.events) + len(v.rejected)
		v.mu.Unlock()
		v.statusL.SetText(locale.Tf("Events in buffer: %d  (newest first)", n))
		v.syncOptions()
	}

	// Backfill from rolling buffer so user sees something immediately.
	snap := deps.Profiler.Snapshot(60 * time.Second)
	v.events = append(v.events, snap...)

	v.list = widget.NewList(
		func() int {
			v.mu.Lock()
			defer v.mu.Unlock()
			return len(v.visible())
		},
		// Строка = текст события слева + колонки outbound/↑/↓ справа.
		// Колонки фиксированной ширины, иначе при пропорциональном шрифте они
		// разъезжались бы от строки к строке.
		func() fyne.CanvasObject {
			return newLiveRow()
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			v.mu.Lock()
			shown := v.visible()
			row := liveRowParts(o.(*fyne.Container))
			if i < 0 || i >= len(shown) {
				v.mu.Unlock()
				// Clear stale text — Fyne's List.Refresh() doesn't reliably
				// re-query length when filter narrows the visible set, so
				// previously-rendered rows can linger with old content.
				// Defensive blank keeps the UI honest.
				row.clear()
				return
			}
			// Newest-first display: reverse the FILTERED list.
			e := shown[len(shown)-1-i]
			v.mu.Unlock()
			line := formatEventRow(e)
			if e.ProcessName != "" {
				line += "   [" + e.ProcessName + "]"
			} else if e.ProcessPath != "" {
				line += "   [" + shortPath(e.ProcessPath) + "]"
			} else if e.SourceAddr != "" {
				// Удалённая машина: процесса нет, зато известен адрес
				// клиента — по нему и различаются устройства в сети.
				line += "   [" + hostOfAddr(e.SourceAddr) + "]"
			}
			setLiveRow(row, line, e)
		},
	)
	// Click row → detail dialog with every field of the event. Same UX
	// as per-process Live sub-tab. Unselect immediately so re-clicking
	// the same row re-fires.
	v.list.OnSelected = func(id widget.ListItemID) {
		v.mu.Lock()
		shown := v.visible()
		var e tprof.TrafficEvent
		ok := id >= 0 && int(id) < len(shown)
		if ok {
			e = shown[len(shown)-1-int(id)]
		}
		v.mu.Unlock()
		v.list.UnselectAll()
		if ok {
			// Карточка устройства и здесь: строка Live несёт адрес клиента,
			// а «кто это» отвечает справочник машины.
			showEventDetailWithDevice(parentWindowOf(deps), e, deviceFor(deps, e.SourceAddr))
		}
	}

	// Filter controls.
	searchEntry := widget.NewEntry()
	searchEntry.SetPlaceHolder(locale.T("Search domain / IP / process…"))
	searchEntry.OnChanged = func(s string) {
		v.mu.Lock()
		v.filter.Search = strings.ToLower(strings.TrimSpace(s))
		v.shown = nil
		v.mu.Unlock()
		v.list.Refresh()
	}

	mkCheck := func(label string, get func(*liveFilter) *bool) *widget.Check {
		c := widget.NewCheck(label, func(b bool) {
			v.mu.Lock()
			*get(&v.filter) = b
			v.shown = nil
			v.mu.Unlock()
			v.list.Refresh()
		})
		c.SetChecked(true)
		return c
	}
	chipDNS := mkCheck("DNS", func(f *liveFilter) *bool { return &f.ShowDNS })
	chipDNSx := mkCheck("DNS×", func(f *liveFilter) *bool { return &f.ShowDNSFail })
	chipTCP := mkCheck("TCP", func(f *liveFilter) *bool { return &f.ShowTCP })
	chipTCPc := mkCheck("TCP·", func(f *liveFilter) *bool { return &f.ShowTCPClose })
	chipUDP := mkCheck("UDP", func(f *liveFilter) *bool { return &f.ShowUDP })

	// Свой чек, а не mkCheck: он гаснет, когда ядро отказов не отдаёт, и
	// объясняет причину подсказкой.
	v.rejCheck = ttwidget.NewCheck(locale.T("Rejected"), func(b bool) {
		v.mu.Lock()
		v.filter.ShowRejected = b
		v.shown = nil
		v.mu.Unlock()
		v.list.Refresh()
	})
	v.rejCheck.Checked = true

	// Pause/Resume — freezes the live-view buffer so the user can read the
	// current snapshot without it scrolling away. The background profiler
	// keeps recording (the rolling buffer + any active session continue);
	// only the in-tab append is gated. Toggle flips on each click.
	pauseBtn := widget.NewButtonWithIcon(locale.T("Pause"), icons.Pause, nil)
	pauseBtn.OnTapped = func() {
		v.mu.Lock()
		v.paused = !v.paused
		paused := v.paused
		v.mu.Unlock()
		if paused {
			pauseBtn.Icon = icons.Start
			pauseBtn.SetText(locale.T("Resume"))
		} else {
			pauseBtn.Icon = icons.Pause
			pauseBtn.SetText(locale.T("Pause"))
		}
	}
	// Clear — drops local view buffer (does NOT touch profiler's rolling
	// buffer or any recording session). Cheap reset for noisy screens.
	clearBtn := widget.NewButtonWithIcon(locale.T("Clear"), icons.Delete, func() {
		v.mu.Lock()
		v.events = v.events[:0]
		v.cleared = make(map[string]int64, len(v.rejected))
		for _, e := range v.deps.Profiler.Rejected().Events {
			v.cleared[e.Rejected.ID] = e.Rejected.Count
		}
		v.rejected = nil
		v.shown = nil
		v.mu.Unlock()
		v.list.Refresh()
		updateStatus()
	})

	filterRow := container.NewHBox(
		chipDNS, chipDNSx, chipTCP, chipTCPc, chipUDP, v.rejCheck,
		layout.NewSpacer(),
		pauseBtn, clearBtn,
	)

	// Три списка из вкладки By client: клиент, outbound, правило. Чипы выше
	// отбирают ВИД события, эти — маршрут, и заменить одно другим нельзя.
	// Имя фильтра — внутри самого списка: подписи над ними стоили целого ряда
	// высоты, а панель фильтров в Live и без того высокая.
	mkSelect := func(placeholder string, set func(string)) *widget.Select {
		s := widget.NewSelect(nil, func(val string) {
			v.mu.Lock()
			set(valueOrEmpty(val))
			v.shown = nil
			v.mu.Unlock()
			v.list.Refresh()
		})
		s.PlaceHolder = placeholder
		return s
	}
	v.clientSel = mkSelect(locale.T("Client"), func(s string) { v.filter.Client = s })
	v.outboundSel = mkSelect(locale.T("Outbound"), func(s string) { v.filter.Outbound = s })
	v.ruleSel = mkSelect(locale.T("Rule"), func(s string) { v.filter.Rule, v.filter.RejRule = s, rejectedRule{} })

	// Клиентов у СВОЕГО ядра нет: трафик идёт от процессов этого компьютера,
	// исходный адрес в соединениях Clash не заполняется вовсе. Список остался
	// бы вечно пустым, поэтому в локальном окне его нет, а место делят
	// оставшиеся два фильтра.
	routeRow := container.NewGridWithColumns(2, v.outboundSel, v.ruleSel)
	if deps.RemoteMachine {
		routeRow = container.NewGridWithColumns(3, v.clientSel, v.outboundSel, v.ruleSel)
	}

	top := container.NewVBox(
		searchEntry,
		routeRow,
		filterRow,
		v.statusL,
		liveHeaderRow(),
		widget.NewSeparator(),
	)

	bannerVBox := container.NewVBox()
	// Зовётся раз в секунду; пересобирается только при смене условий.
	var coreDown, noFindProcess bool
	rebuildBanners := func() {
		down := deps.SingBoxRunning != nil && !deps.SingBoxRunning()
		noFind := deps.FindProcessEnabled != nil && !deps.FindProcessEnabled()
		if down == coreDown && noFind == noFindProcess {
			return
		}
		coreDown, noFindProcess = down, noFind
		bannerVBox.Objects = nil
		if down {
			bannerVBox.Add(buildBanner(locale.T("Sing-box is not running — live events will appear after Start.")))
		}
		if noFind {
			bannerVBox.Add(buildBanner(locale.T("Process detection disabled in template — events will lack process attribution. Enable route.find_process and Save in the wizard.")))
		}
		bannerVBox.Refresh()
	}
	rebuildBanners()

	body := container.NewBorder(
		container.NewVBox(bannerVBox, top),
		nil, nil, nil,
		v.list,
	)
	v.Content = body
	v.syncRejected()
	updateStatus()

	// Отказы: ядро обновляет набор не чаще раза в секунду, опрос версии
	// дешевле подписки и не теряет записей при переполнении канала.
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-v.stopCh:
				return
			case <-t.C:
				fyne.Do(func() {
					rebuildBanners()
					if v.syncRejected() {
						v.list.Refresh()
						updateStatus()
					}
				})
			}
		}
	}()

	// Событие только кладёт данные; список пересобирается по сигналу не чаще
	// trafficRedrawGap — иначе активный трафик занимает весь UI-поток.
	redraw, stopRedraw := fynewidget.NewThrottled(trafficRedrawGap, func() {
		fyne.DoAndWait(func() {
			v.list.Refresh()
			updateStatus()
		})
	})
	v.stopRedraw = stopRedraw

	// Subscribe and pump events.
	// Pause gating: we always drain the channel (otherwise the profiler's
	// subscriber backpressure would build up) but skip the append+refresh
	// when v.paused is true. The profiler's own rolling buffer + any
	// active recording session continue regardless of UI pause state.
	ch, unsub := deps.Profiler.Subscribe()
	v.unsub = unsub
	go func() {
		for e := range ch {
			ee := e
			v.mu.Lock()
			if v.paused {
				v.mu.Unlock()
				continue
			}
			v.events = append(v.events, ee)
			if len(v.events) > liveViewRingSize {
				v.events = v.events[len(v.events)-liveViewRingSize:]
			}
			v.shown = nil
			v.mu.Unlock()
			redraw()
		}
	}()

	return v
}

// Stop unsubscribes the view from the profiler. Called when the window
// closes.
func (v *liveView) Stop() {
	if v.unsub != nil {
		v.unsub()
		v.unsub = nil
		v.stopRedraw()
		close(v.stopCh)
	}
}

// visible — события и отказы (oldest→newest), прошедшие фильтр. The list
// widget reverses for display. Caller must hold v.mu and not modify the result.
//
// Собирается один раз на изменение: список спрашивает её на каждую строку.
// Кто меняет events, rejected или filter, обнуляет shown.
func (v *liveView) visible() []tprof.TrafficEvent {
	if v.shown != nil {
		return v.shown
	}
	out := make([]tprof.TrafficEvent, 0, len(v.events)+len(v.rejected))
	for _, e := range tprof.MergeRejected(v.events, v.rejected) {
		if v.passes(e) {
			out = append(out, e)
		}
	}
	v.shown = out
	return out
}

// syncRejected подтягивает отказы и вид галочки (UI-поток). true — на экране
// что-то сменилось.
func (v *liveView) syncRejected() bool {
	snap := v.deps.Profiler.Rejected()
	v.mu.Lock()
	supportChanged := snap.Support != v.rejSupport
	v.rejSupport = snap.Support
	changed := !v.paused && (supportChanged || snap.Version != v.rejVersion)
	if changed {
		v.rejVersion = snap.Version
		v.rejected = nil
		for _, e := range snap.Events {
			if n, hidden := v.cleared[e.Rejected.ID]; !hidden || e.Rejected.Count > n {
				v.rejected = append(v.rejected, e)
			}
		}
		v.shown = nil
	}
	on := v.filter.ShowRejected
	v.mu.Unlock()

	if supportChanged {
		hint := ""
		switch snap.Support {
		case tprof.RejectedOldCore:
			hint = locale.T("Update the core to see rejected connections.")
		case tprof.RejectedNoStream:
			hint = locale.T("Rejected connections need the daemon mode.")
		}
		v.rejCheck.SetToolTip(hint)
		// Поле, а не SetChecked: он вызвал бы OnChanged и стёр выбор
		// пользователя, к которому чек вернётся с новым ядром.
		v.rejCheck.Checked = on && hint == ""
		if hint == "" {
			v.rejCheck.Enable()
		} else {
			v.rejCheck.Disable()
		}
		v.rejCheck.Refresh()
	}
	return changed
}

func (v *liveView) passes(e tprof.TrafficEvent) bool {
	switch e.Kind {
	case tprof.EventDNSResolve:
		if !v.filter.ShowDNS {
			return false
		}
	case tprof.EventDNSFail:
		if !v.filter.ShowDNSFail {
			return false
		}
	case tprof.EventTCPOpen:
		if !v.filter.ShowTCP {
			return false
		}
	case tprof.EventTCPClose:
		if !v.filter.ShowTCPClose {
			return false
		}
	case tprof.EventUDPOpen, tprof.EventUDPClose:
		if !v.filter.ShowUDP {
			return false
		}
	case tprof.EventRejected:
		if !v.filter.ShowRejected {
			return false
		}
	}
	if v.filter.RejRule.Set && !v.filter.RejRule.matches(e) {
		return false
	}
	if v.filter.Process != "" && e.ProcessPath != v.filter.Process {
		return false
	}
	// Клиент сравнивается без порта: в списке он тоже без порта, а каждое
	// соединение приходит со своим — иначе фильтр не совпал бы никогда.
	if v.filter.Client != "" && hostOfAddr(e.SourceAddr) != v.filter.Client {
		return false
	}
	if v.filter.Outbound != "" && eventOutbound(e) != v.filter.Outbound {
		return false
	}
	if v.filter.Rule != "" && e.Rule != v.filter.Rule {
		return false
	}
	if s := v.filter.Search; s != "" {
		hay := strings.ToLower(e.Domain + " " + e.IP + " " + e.ProcessPath + " " + e.ProcessName)
		if !strings.Contains(hay, s) {
			return false
		}
	}
	return true
}

// Ширины правых колонок Live. Трафик уже, чем в By client: тут краткая
// форма formatBytes, а не humanBytes.
const (
	liveColOutbound = 110
	liveColBytes    = 74
)

// newLiveRow строит каркас строки: растяжимый текст события слева, три
// колонки постоянной ширины справа.
func newLiveRow() fyne.CanvasObject {
	text := fynewidget.NewIconLabel(nil, "")
	text.Label.Truncation = fyne.TextTruncateEllipsis
	ob := widget.NewLabel("")
	ob.Truncation = fyne.TextTruncateEllipsis
	up := widget.NewLabelWithStyle("", fyne.TextAlignTrailing, fyne.TextStyle{})
	down := widget.NewLabelWithStyle("", fyne.TextAlignTrailing, fyne.TextStyle{})
	rule := widget.NewLabel("")
	rule.Truncation = fyne.TextTruncateEllipsis
	// Правило отказа лежит поверх трёх колонок и занимает их ширину: выхода и
	// байтов у отказа нет, а правило в одну колонку не помещается.
	right := container.NewStack(
		container.NewHBox(
			fixedWidth(ob, liveColOutbound),
			fixedWidth(up, liveColBytes),
			fixedWidth(down, liveColBytes),
		),
		rule,
	)
	return container.NewBorder(nil, nil, nil, right, text)
}

// liveHeaderRow — подписи правых колонок.
//
// Собирается тем же newLiveRow, что и строки списка: ширины тогда совпадают
// по построению, а не потому, что их не забыли поправить в двух местах.
// Список Fyne рисует свои строки с отступом, которого нет у шапки, — на него
// и сдвигаем правый блок.
func liveHeaderRow() fyne.CanvasObject {
	row := newLiveRow().(*fyne.Container)
	parts := liveRowParts(row)
	text, ob, up, down := parts.text, parts.outbound, parts.up, parts.down
	bold := uitheme.Heading
	text.Label.TextStyle, ob.TextStyle, up.TextStyle, down.TextStyle = bold, bold, bold, bold
	text.SetText(locale.T("EVENT"))
	ob.SetText(locale.T("OUTBOUND"))
	// Словами, а не стрелками: «↑» одинаково читается и как исходящий, и как
	// «вверх по списку». Ушло = от клиента наружу.
	up.SetText(locale.T("SENT"))
	down.SetText(locale.T("RECV"))
	return container.NewBorder(nil, nil, nil,
		container.NewHBox(row.Objects[1], fixedWidth(widget.NewLabel(""), liveHeaderPad)),
		row.Objects[0])
}

// liveHeaderPad — поправка на внутренний отступ строки списка: без неё
// подписи стоят правее своих колонок на ширину полосы прокрутки.
const liveHeaderPad = 8

// liveRow — виджеты строки ленты.
type liveRow struct {
	text                     *fynewidget.IconLabel
	outbound, up, down, rule *widget.Label
}

// liveRowParts достаёт виджеты из каркаса newLiveRow.
//
// Border кладёт центр первым, правый блок — вторым; порядок задан здесь же,
// и держать его в одном месте с конструктором надёжнее, чем искать по индексам
// в обработчике.
func liveRowParts(row *fyne.Container) *liveRow {
	right := row.Objects[1].(*fyne.Container)
	cols := right.Objects[0].(*fyne.Container)
	unwrap := func(i int) *widget.Label {
		return cols.Objects[i].(*fyne.Container).Objects[0].(*widget.Label)
	}
	return &liveRow{
		text: row.Objects[0].(*fynewidget.IconLabel), rule: right.Objects[1].(*widget.Label),
		outbound: unwrap(0), up: unwrap(1), down: unwrap(2),
	}
}

// eventOutbound — корень цепочки, то есть выбранный outbound. Порядок
// leaf→root, как в types.go.
func eventOutbound(e tprof.TrafficEvent) string {
	if len(e.OutboundChain) == 0 {
		return ""
	}
	return e.OutboundChain[len(e.OutboundChain)-1]
}

// liveOptions собирает варианты трёх списков из буфера событий.
//
// Из буфера, а не из снимка соединений: Live показывает и уже закрытые
// события, и фильтр обязан уметь отобрать то, что видно на экране. Caller
// must hold v.mu.
func (v *liveView) liveOptions() (clients, outbounds, rules []tprof.OptionCount) {
	cm, om, rm := map[string]int{}, map[string]int{}, map[string]int{}
	for _, e := range tprof.MergeRejected(v.events, v.rejected) {
		if h := hostOfAddr(e.SourceAddr); h != "" {
			cm[h]++
		}
		if ob := eventOutbound(e); ob != "" {
			om[ob]++
		}
		if e.Rule != "" {
			rm[e.Rule]++
		}
	}
	return tprof.SortedOptions(cm), tprof.SortedOptions(om), tprof.SortedOptions(rm)
}

// syncOptions перезаполняет списки маршрутных фильтров по буферу событий.
// SetRuleFilter — фильтр Rule по строке правила (переход с вкладки By rule):
// остальные фильтры сбрасываются, чтобы под правилом были видны все его
// соединения.
func (v *liveView) SetRuleFilter(rule string) {
	v.setRuleFilter(rule, rejectedRule{})
}

// SetRejectedFilter показывает отказы одного правила reject и включает чек
// Rejected: со снятым лента была бы пустой.
func (v *liveView) SetRejectedFilter(r services.RuleStat) {
	v.rejCheck.SetChecked(true)
	v.setRuleFilter(r.Payload, rejectedRule{Set: true, IsDNS: r.IsDNS, Index: r.Index})
}

func (v *liveView) setRuleFilter(rule string, rejRule rejectedRule) {
	if v.ruleSel == nil {
		return
	}
	v.mu.Lock()
	v.filter.Client, v.filter.Outbound, v.filter.Rule = "", "", rule
	v.filter.RejRule = rejRule
	v.shown = nil
	clients, outbounds, rules := v.liveOptions()
	v.optsSig = ""
	v.mu.Unlock()
	v.clientSel.ClearSelected()
	v.outboundSel.ClearSelected()
	setOptions(v.clientSel, clients, "")
	setOptions(v.outboundSel, outbounds, "")
	setOptions(v.ruleSel, rules, rule)
	v.list.Refresh()
}

func (v *liveView) syncOptions() {
	if v.clientSel == nil {
		return // ещё строимся
	}
	v.mu.Lock()
	clients, outbounds, rules := v.liveOptions()
	sel := v.filter
	v.mu.Unlock()

	var b strings.Builder
	for _, g := range [][]tprof.OptionCount{clients, outbounds, rules} {
		for _, c := range g {
			b.WriteString(c.Value)
			b.WriteByte('\x00')
		}
		b.WriteByte('\x01')
	}
	if sig := b.String(); sig != v.optsSig {
		v.optsSig = sig
		setOptions(v.clientSel, clients, sel.Client)
		setOptions(v.outboundSel, outbounds, sel.Outbound)
		setOptions(v.ruleSel, rules, sel.Rule)
	}
}

func buildBanner(text string) fyne.CanvasObject {
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	return container.NewVBox(l, widget.NewSeparator())
}

func shortPath(p string) string {
	// trim to basename for display
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	if i := strings.LastIndex(p, "\\"); i >= 0 {
		return p[i+1:]
	}
	return p
}

// hostOfAddr отрезает порт от "ip:port": в списке важен клиент, а порт у
// каждого соединения свой и только зашумляет строку.
func hostOfAddr(addr string) string {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return h
	}
	return addr
}

// ExportSnapshot returns a copy of the live buffer in display order
// (newest first). When onlyFiltered is true, the current filter chips /
// search / route selectors are applied — i.e. exactly the rows on screen.
//
// Копия, а не срез: буфер живёт под v.mu и продолжает расти, пока
// вызывающий сериализует JSON.
func (v *liveView) ExportSnapshot(onlyFiltered bool) []tprof.TrafficEvent {
	v.mu.Lock()
	defer v.mu.Unlock()
	src := v.visible()
	if !onlyFiltered {
		src = tprof.MergeRejected(v.events, v.rejected)
	}
	out := make([]tprof.TrafficEvent, 0, len(src))
	for i := len(src) - 1; i >= 0; i-- {
		out = append(out, src[i])
	}
	return out
}

// FilterActive reports whether the live view currently hides anything —
// решает, предлагать ли выбор «видимое / весь буфер» при экспорте.
func (v *liveView) FilterActive() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.filter != defaultLiveFilter()
}

// rejectedSupported — ядро отдаёт отказы.
func (v *liveView) rejectedSupported() bool {
	return v.deps.Profiler.Rejected().Support == tprof.RejectedSupported
}
