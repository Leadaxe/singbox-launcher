// File proxy_list_panel_row.go — строка сервера: рисуется целиком из
// proxyRowData, действия получает готовыми.
//
// go1.20-совместимо (Win7-джоба).
package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"

	"singbox-launcher/api"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/nodewarn"
	"singbox-launcher/internal/uitheme"
)

// serverRow — строка списка с кнопкой Use. Сама служит раскладкой своего
// контейнера: widget.List отдаёт назад только объект, а создаёт их и просто
// ради измерения — карта «объект → строка» росла бы с каждой перерисовкой.
type serverRow struct {
	row *fynewidget.ListRow
	use *fynewidget.RowButton
	tag string // чью строку показывает сейчас
}

func newServerRow() fyne.CanvasObject {
	r := &serverRow{row: fynewidget.NewListRow()}
	r.use = r.row.AddAction(locale.T("Use"), icons.Start, locale.T("Use this server"), nil)
	return container.New(r, r.row)
}

func serverRowOf(o fyne.CanvasObject) *serverRow { return o.(*fyne.Container).Layout.(*serverRow) }

// Layout implements fyne.Layout.
func (r *serverRow) Layout(objects []fyne.CanvasObject, size fyne.Size) { objects[0].Resize(size) }

// MinSize implements fyne.Layout.
func (r *serverRow) MinSize(objects []fyne.CanvasObject) fyne.Size { return objects[0].MinSize() }

// serverRowActions — что делает строка.
type serverRowActions struct {
	tapped    func(mods fyne.KeyModifier)
	secondary func(*fyne.PointEvent)
	use       func()
	ping      func()
	info      func()
	signIn    func()
}

func (r *serverRow) draw(d proxyRowData, do serverRowActions) {
	w := r.row
	// Строку отдали другому серверу: мышь над ней была не у него.
	if r.tag != d.info.Name {
		r.tag = d.info.Name
		w.ResetHover()
	}

	mark := ""
	if d.active {
		mark = locale.T("In use")
	}
	name := d.info.DisplayOrName()
	if icon, _ := icons.SplitMark(d.modeMark); icon != nil {
		w.SetName(icon, name, mark)
		w.ToolTip = name + "\n" + icons.MarkTip(d.modeMark)
	} else {
		w.SetServer(name, mark)
	}
	w.Used, w.Selected, w.HoverOnly = d.active, d.selected, d.manySelected
	w.SetDetails(serverRowDetails(d, do)...)
	w.SetValue(serverRowValue(d, do), serversDelayColumnWidth)
	w.OnTapped, w.OnSecondary = do.tapped, do.secondary
	r.use.OnTapped, r.use.Unavailable = do.use, d.active || d.networks
	w.Refresh()
}

// serverRowDetails — строка подробностей: сперва то, что требует внимания.
func serverRowDetails(d proxyRowData, do serverRowActions) []fynewidget.RowPart {
	var parts []fynewidget.RowPart
	info := fynewidget.RowPart{Icon: nodewarn.InfoIcon(), ToolTip: nodewarn.ToolTip(d.warns), Tapped: do.info}
	hasInfo := nodewarn.HasInfo(d.warns)
	if warn := nodewarn.Subtitle(d.warns); warn != "" {
		icon, text := icons.SplitMark(warn)
		color := theme.ColorNameWarning
		if icon == icons.Error {
			color = theme.ColorNameError
		}
		parts = append(parts, fynewidget.RowPart{Text: text, Icon: icon, Color: color,
			ToolTip: nodewarn.ToolTip(d.warns), Tapped: do.info})
	} else if hasInfo {
		parts, hasInfo = append(parts, info), false
	}
	switch {
	case d.ocPending:
		parts = append(parts, fynewidget.RowPart{Text: d.ocSuffix, Color: theme.ColorNameWarning, Tapped: do.signIn})
	case d.ocError:
		parts = append(parts, fynewidget.RowPart{Text: d.ocSuffix, Color: theme.ColorNameError, Tapped: do.info})
	case d.ocSuffix != "":
		parts = append(parts, fynewidget.RowPart{Text: d.ocSuffix, Color: theme.ColorNameWarning})
	}
	for _, text := range d.details {
		parts = append(parts, fynewidget.RowPart{Text: text})
	}
	parts = append(parts, fynewidget.RowPart{Text: d.endpointWord})
	if hasInfo {
		parts = append(parts, info)
	}
	return parts
}

// serverRowValue — место задержки: замер, приглашение к нему или слово о
// состоянии, при котором мерить нечего.
func serverRowValue(d proxyRowData, do serverRowActions) fynewidget.RowPart {
	switch {
	case d.networks:
		return fynewidget.RowPart{Text: d.networksWord, Color: networksToneColor(d.networksTone)}
	case d.ocPending:
		return fynewidget.RowPart{Text: locale.T("sign in"), Color: theme.ColorNameWarning, Tapped: do.signIn}
	case d.noExit:
		return fynewidget.RowPart{Text: locale.T("no exit"), Color: theme.ColorNameWarning}
	case d.pinging:
		return fynewidget.RowPart{Text: serversDelayPendingText, Color: uitheme.ColorMuted}
	case d.endpointOff:
		return fynewidget.RowPart{Text: locale.T("off"), Color: uitheme.ColorMuted, Tapped: do.ping}
	}
	text, color := serversDelayLabel(d.info)
	return fynewidget.RowPart{Text: text, Color: color, ToolTip: d.pingError, Tapped: do.ping}
}

// serversDelayLabel — задержка словом и цветом. Намеренное ядром, а не
// лаунчером, идёт с «~» и приглушено.
func serversDelayLabel(p api.ProxyInfo) (string, fyne.ThemeColorName) {
	if p.DelayFromCore && p.Delay > 0 {
		return serversCoreDelayPrefix + serversDelayText(p.Delay), uitheme.ColorMuted
	}
	return serversDelayText(p.Delay), serversDelayColor(p.Delay)
}
