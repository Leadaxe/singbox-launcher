// File by_rule_view.go — вкладка By rule окна Traffic Profiler (SPEC 193):
// таблица правил работающего ядра со счётчиками срабатываний с момента его
// старта (gRPC GetRules, SPEC 167 sing-box-lx). Route- и DNS-правила
// отдельно, финал списка внизу; несработавшие правила — по галке. Нажатие на
// route-правило открывает Live с фильтром Rule по нему: строка правила в
// соединении и payload GetRules — один и тот же rule.String() ядра. Нажатие
// на правило reject, в том числе DNS, открывает его отказы.
//
// Вкладка есть только там, где есть канал: daemon-режим и удалённая машина.
// В classic её нет (решение владельца 29.11.2026).
package traffic

import (
	"fmt"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
)

// byRulePollInterval — опрос, пока вкладка видна.
const byRulePollInterval = 5 * time.Second

type byRuleView struct {
	Content fyne.CanvasObject

	deps   WindowDeps
	onPick func(r services.RuleStat)

	mu      sync.Mutex
	snap    services.RuleStatsSnapshot
	rows    []services.RuleStat
	showDNS bool
	// showUnused — показывать и правила без срабатываний; по умолчанию
	// видны только сработавшие (решение владельца 30.11.2026).
	showUnused bool

	table  *widget.Table
	status *widget.Label

	stopOnce sync.Once
	stopCh   chan struct{}
	visible  bool
}

func buildByRuleView(deps WindowDeps, onPick func(r services.RuleStat)) *byRuleView {
	v := &byRuleView{deps: deps, onPick: onPick, stopCh: make(chan struct{})}

	v.status = widget.NewLabel("")
	v.status.Wrapping = fyne.TextWrapWord

	kind := widget.NewRadioGroup([]string{locale.T("Route"), locale.T("DNS")}, nil)
	kind.Horizontal = true
	kind.SetSelected(locale.T("Route"))
	kind.OnChanged = func(s string) {
		v.mu.Lock()
		v.showDNS = s == locale.T("DNS")
		v.mu.Unlock()
		v.rebuildRows()
	}
	unused := widget.NewCheck(locale.T("Show never matched"), func(on bool) {
		v.mu.Lock()
		v.showUnused = on
		v.mu.Unlock()
		v.rebuildRows()
	})

	v.table = widget.NewTable(
		func() (int, int) {
			v.mu.Lock()
			defer v.mu.Unlock()
			return len(v.rows), 5
		},
		func() fyne.CanvasObject {
			l := fynewidget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(id widget.TableCellID, o fyne.CanvasObject) {
			l := o.(*fynewidget.Label)
			v.mu.Lock()
			if id.Row >= len(v.rows) {
				v.mu.Unlock()
				l.SetText("")
				return
			}
			r := v.rows[id.Row]
			v.mu.Unlock()
			l.SetText(byRuleCell(r, id.Col))
			l.Importance = widget.MediumImportance
			if !r.IsFinal() && r.MatchCount == 0 {
				l.Importance = widget.LowImportance
			}
			l.Alignment = fyne.TextAlignLeading
			if id.Col == 3 {
				l.Alignment = fyne.TextAlignTrailing
			}
			l.Refresh()
		},
	)
	v.table.ShowHeaderRow = true
	v.table.CreateHeader = func() fyne.CanvasObject {
		return widget.NewLabelWithStyle("", fyne.TextAlignLeading, uitheme.Heading)
	}
	v.table.UpdateHeader = func(id widget.TableCellID, o fyne.CanvasObject) {
		heads := []string{"#", locale.T("Rule"), locale.T("Action"), locale.T("Matches"), locale.T("Traffic ↑/↓")}
		if id.Col >= 0 && id.Col < len(heads) {
			o.(*widget.Label).SetText(heads[id.Col])
		}
	}
	for col, w := range []float32{44, 300, 120, 76, 150} {
		v.table.SetColumnWidth(col, w)
	}
	v.table.OnSelected = func(id widget.TableCellID) {
		v.table.UnselectAll()
		v.mu.Lock()
		if id.Row < 0 || id.Row >= len(v.rows) {
			v.mu.Unlock()
			return
		}
		r := v.rows[id.Row]
		v.mu.Unlock()
		// Финал в Live не виден; что делать с DNS-правилом, решает onPick: у
		// reject там есть отказы (SPEC 216), у прочих показывать нечего.
		if r.IsFinal() || v.onPick == nil {
			return
		}
		v.onPick(r)
	}

	top := container.NewVBox(
		container.NewBorder(nil, nil, kind, unused),
		v.status,
	)
	v.Content = container.NewBorder(top, nil, nil, nil, v.table)

	go v.loop()
	return v
}

// byRuleCell — текст ячейки.
func byRuleCell(r services.RuleStat, col int) string {
	switch col {
	case 0:
		if r.IsFinal() {
			return "—"
		}
		return fmt.Sprintf("%d", r.Index)
	case 1:
		if r.IsFinal() {
			return locale.T("Everything else (final)")
		}
		return r.Payload
	case 2:
		if r.IsFinal() {
			return r.Payload
		}
		return r.Action
	case 3:
		return fmt.Sprintf("%d", r.MatchCount)
	case 4:
		if r.IsDNS {
			return "—"
		}
		return "↑" + formatBytes(r.Upload) + " ↓" + formatBytes(r.Download)
	}
	return ""
}

// SetVisible — вкладка на экране: опрашиваем только видимую.
func (v *byRuleView) SetVisible(on bool) {
	v.mu.Lock()
	v.visible = on
	v.mu.Unlock()
	if on {
		go v.refresh()
	}
}

func (v *byRuleView) Stop() {
	v.stopOnce.Do(func() { close(v.stopCh) })
}

func (v *byRuleView) loop() {
	t := time.NewTicker(byRulePollInterval)
	defer t.Stop()
	for {
		select {
		case <-v.stopCh:
			return
		case <-t.C:
			v.mu.Lock()
			on := v.visible
			v.mu.Unlock()
			if on {
				v.refresh()
			}
		}
	}
}

// refresh читает счётчики и перерисовывает (вызывается из горутины).
func (v *byRuleView) refresh() {
	if v.deps.SingBoxRunning != nil && !v.deps.SingBoxRunning() {
		fyne.Do(func() {
			v.mu.Lock()
			v.snap = services.RuleStatsSnapshot{}
			v.mu.Unlock()
			v.status.SetText(locale.T("Counts appear while the VPN is on."))
			v.rebuildRows()
		})
		return
	}
	snap, err := v.deps.RuleStats()
	fyne.Do(func() {
		v.mu.Lock()
		v.snap = snap
		v.mu.Unlock()
		switch {
		case err != nil:
			debuglog.DebugLog("traffic by rule: %v", err)
			v.status.SetText(err.Error())
		case snap.Legacy:
			v.status.SetText(locale.T("Update the core to see match counts."))
		default:
			v.status.SetText(byRuleSince(snap.StartedAt))
		}
		v.rebuildRows()
	})
}

// byRuleSince — «Since core start 14:02 (2 h 10 m)».
func byRuleSince(started time.Time) string {
	if started.IsZero() {
		return locale.T("Matches since the core started")
	}
	up := time.Since(started)
	s := locale.Tf("Since core start %s (%s)", started.Format("15:04"), formatUptime(up))
	if up < time.Minute {
		s += " — " + locale.T("just started, zeros mean little yet")
	}
	return s
}

func formatUptime(d time.Duration) string {
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 0 {
		return locale.Tf("%d h %d m", h, m)
	}
	return locale.Tf("%d m", m)
}

// rebuildRows отбирает строки по виду и фильтру (главный поток).
func (v *byRuleView) rebuildRows() {
	v.mu.Lock()
	rows := v.rows[:0:0]
	if !v.snap.Legacy {
		for _, r := range v.snap.Rules {
			if r.IsDNS != v.showDNS {
				continue
			}
			// Финал виден всегда; несработавшие правила — только по галке.
			if !v.showUnused && !r.IsFinal() && r.MatchCount == 0 {
				continue
			}
			rows = append(rows, r)
		}
	}
	v.rows = rows
	v.mu.Unlock()
	v.table.Refresh()
}
