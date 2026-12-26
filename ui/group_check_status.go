package ui

import (
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/services"
	daemonpb "singbox-launcher/internal/daemonpb"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
)

// Состояние проверки авто-группы в окне узла (ядро lx.51, SPEC 168 §6.1;
// паритет с L×Box, функция «Group check status» фичи 006): «Last check»,
// «Next check», штрафы участника. Данные — GroupDetail (GetGroup), опросом,
// пока окно открыто: ядро не шлёт кадров на старт и конец проверки.

// groupCheckPollEvery — раз во сколько секунд окно спрашивает GetGroup.
const groupCheckPollEvery = 2

// groupCheckOverdueSeconds — опоздание плановой проверки, после которого
// «Next check» пишет «Overdue» вместо «in 0 s».
const groupCheckOverdueSeconds = 30

// badNodePenalties — с какого числа штрафов узел плохой (SPEC 168 §2).
const badNodePenalties = 3

// groupHasCheckStatus — ядро отдало состояние проверки (urltest на lx.51;
// у селектора, Clash-транспорта и ядра старше lx.51 его нет).
func groupHasCheckStatus(g *daemonpb.Group) bool {
	return g != nil && g.GetIntervalSeconds() > 0
}

// groupLastCheck — конец последней проверки группы. В hold ядро (lx.51)
// двигает last_check_time только на срочном переключении: плановая проверка
// удерживаемого узла, который ответил, видна лишь в его url_test_time.
// Поэтому в hold — позднее из двух.
func groupLastCheck(g *daemonpb.Group) int64 {
	last := g.GetLastCheckTime()
	if !g.GetHold() {
		return last
	}
	for _, item := range g.GetItems() {
		if item.GetTag() == g.GetSelected() && item.GetUrlTestTime() > last {
			last = item.GetUrlTestTime()
		}
	}
	return last
}

// lastCheckText — «Never» до первой проверки; «just now» до 5 с; «N s ago» до
// минуты; «N min ago» до часа; «Nh ago». Время в будущем (часы удалённого
// демона впереди) — «just now».
func lastCheckText(now int64, g *daemonpb.Group) string {
	last := groupLastCheck(g)
	if last <= 0 {
		return locale.T("Never")
	}
	ago := now - last
	switch {
	case ago < 5:
		return locale.T("just now")
	case ago < 60:
		return locale.Tf("%d s ago", ago)
	case ago < 3600:
		return locale.Tf("%d min ago", ago/60)
	default:
		return locale.Tf("%dh ago", ago/3600)
	}
}

// nextCheckText — "" (строку не показывать), пока проверки не было и она не
// идёт; «Checking…» с пометкой forced / urgent switch во время проверки;
// «in N s» / «in N min»; срок прошёл не больше groupCheckOverdueSeconds
// назад — «in 0 s»; дальше — «Overdue» без срока: когда придёт проверка,
// лаунчер не знает (простой группы без трафика, тик, пропущенный после
// срочной проверки, группа вне пути) — решение владельца 11.12.2026,
// паритет с L×Box.
func nextCheckText(now int64, g *daemonpb.Group) string {
	if g.GetCheckRunning() {
		switch {
		case g.GetCheckUrgent():
			return locale.T("Checking… · urgent switch")
		case g.GetCheckForced():
			return locale.T("Checking… · forced")
		default:
			return locale.T("Checking…")
		}
	}
	last := groupLastCheck(g)
	if last <= 0 {
		return ""
	}
	left := last + g.GetIntervalSeconds() - now
	if left < -groupCheckOverdueSeconds {
		return locale.T("Overdue")
	}
	if left < 0 {
		left = 0
	}
	if left < 60 {
		return locale.Tf("in %d s", left)
	}
	// округление вверх: «in 1 min» до последней секунды минуты
	return locale.Tf("in %d min", (left+59)/60)
}

// penaltiesText — "" при 0; «1 penalty» / «N penalties»; с badNodePenalties —
// «⚠ » перед числом.
func penaltiesText(n int32) string {
	if n <= 0 {
		return ""
	}
	text := locale.T("1 penalty")
	if n != 1 {
		text = locale.Tf("%d penalties", n)
	}
	if n >= badNodePenalties {
		return "⚠ " + text
	}
	return text
}

// memberDelayText — задержка участника из замера ядра в формате окна
// (formatDelay): «N ms»; «Error», если ядро мерило и ответа не было; «—»,
// если не мерило.
func memberDelayText(item *daemonpb.GroupItem) string {
	switch {
	case item.GetUrlTestTime() <= 0:
		return formatDelay(0)
	case item.GetUrlTestDelay() > 0:
		return formatDelay(int64(item.GetUrlTestDelay()))
	default:
		return formatDelay(-1)
	}
}

// staleTest — замер старше двух интервалов (в hold мерится только
// удерживаемый узел).
func staleTest(now, urlTestTime, intervalSeconds int64) bool {
	return urlTestTime > 0 && intervalSeconds > 0 && now-urlTestTime > 2*intervalSeconds
}

// groupCheckWidgets — метки окна узла, которые обновляет опрос.
type groupCheckWidgets struct {
	lastRow, nextRow fyne.CanvasObject
	lastLbl, nextLbl *widget.Label
	// nextSpin — крутящийся индикатор рядом с «Checking…»: виден и крутится,
	// пока проверка идёт, после неё скрыт (решение владельца 11.12.2026,
	// паритет с L×Box). nil — строка без индикатора.
	nextSpin  *widget.Activity
	rows      map[string]*widget.Label // строка участника (имя)
	delays    map[string]*fynewidget.Label
	penalties map[string]*fynewidget.IconLabel
}

// nextCheckRowWithSpinner — строка «Next check»: ключ, текст и за ним
// индикатор проверки размером со строку (inline-иконка темы).
//
// Текст без усечения: индикатор стоит сразу за ним, а Label с усечением в
// HBox сжался бы до «…». Тексты строки короткие («Checking… · urgent
// switch» — самый длинный), окно они не раздувают.
func nextCheckRowWithSpinner(key string) (*fyne.Container, *widget.Label, *widget.Activity) {
	lbl := widget.NewLabel("")
	lbl.Selectable = true
	spin := widget.NewActivity()
	spin.Hide()
	value := container.NewHBox(lbl, container.NewCenter(spin))
	return container.NewBorder(nil, nil, infoKeyCell(key), nil, value), lbl, spin
}

// setCheckSpinner — индикатор крутится и виден только во время проверки.
func (w groupCheckWidgets) setCheckSpinner(running bool) {
	if w.nextSpin == nil {
		return
	}
	if running {
		if !w.nextSpin.Visible() {
			w.nextSpin.Show()
			w.nextSpin.Start()
		}
		return
	}
	if w.nextSpin.Visible() {
		w.nextSpin.Stop()
		w.nextSpin.Hide()
	}
}

// startGroupCheckPoll — опрос GetGroup группы tag раз в groupCheckPollEvery
// секунд и перерисовка раз в секунду. source перечитывается на каждом
// запросе: ядро окна могут перезапустить. Возвращает stop.
func startGroupCheckPoll(source func() (services.GroupDetailSource, bool), tag string, w groupCheckWidgets) func() {
	done := make(chan struct{})
	var (
		mu     sync.Mutex
		latest *daemonpb.Group
	)
	poll := func() {
		var g *daemonpb.Group
		if src, ok := source(); ok {
			if got, err := src.GroupDetail(tag); err == nil {
				g = got
			}
		}
		mu.Lock()
		latest = g
		mu.Unlock()
	}
	render := func() {
		mu.Lock()
		g := latest
		mu.Unlock()
		fyne.Do(func() { w.apply(time.Now().Unix(), g) })
	}
	go func() {
		poll()
		render()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for n := 1; ; n++ {
			select {
			case <-done:
				return
			case <-ticker.C:
			}
			if n%groupCheckPollEvery == 0 {
				poll()
			}
			render()
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(done) }) }
}

// apply — показать состояние g (nil — нет данных: строки скрыты, штрафов нет).
func (w groupCheckWidgets) apply(now int64, g *daemonpb.Group) {
	if !groupHasCheckStatus(g) {
		w.lastRow.Hide()
		w.nextRow.Hide()
		w.setCheckSpinner(false)
		for _, l := range w.penalties {
			l.Hide()
		}
		return
	}
	w.lastLbl.SetText(lastCheckText(now, g))
	w.lastRow.Show()
	if next := nextCheckText(now, g); next != "" {
		w.nextLbl.SetText(next)
		w.nextRow.Show()
		w.setCheckSpinner(g.GetCheckRunning())
	} else {
		w.nextRow.Hide()
		w.setCheckSpinner(false)
	}
	for _, item := range g.GetItems() {
		tag := item.GetTag()
		if d, ok := w.delays[tag]; ok {
			d.SetText(memberDelayText(item))
			if staleTest(now, item.GetUrlTestTime(), g.GetIntervalSeconds()) {
				d.Importance = widget.LowImportance
			} else {
				d.Importance = widget.MediumImportance
			}
			d.Refresh()
		}
		bad := item.GetPenalties() >= badNodePenalties
		if p, ok := w.penalties[tag]; ok {
			if text := penaltiesText(item.GetPenalties()); text != "" {
				p.SetMarked(text)
				if bad {
					p.Label.Importance = widget.DangerImportance
				} else {
					p.Label.Importance = widget.LowImportance
				}
				p.Show()
				p.Refresh()
			} else {
				p.Hide()
			}
		}
		if r, ok := w.rows[tag]; ok {
			want := widget.MediumImportance
			if bad {
				want = widget.DangerImportance
			}
			if r.Importance != want {
				r.Importance = want
				r.Refresh()
			}
		}
	}
}
