package ui

import (
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/configurator/treepick"
)

// showMachineOrderWindow — окно «Machine order» (решение владельца 12.12.2026:
// «сортировать список удаленных машин … в отдельном попапе», «ручной порядок
// перетаскиванием»). Машины двигаются за ручку ⠿ — так же, как строки
// Sources/Rules/DNS; порядок пишется в реестр сразу, и список панели за окном
// перестраивается на каждом броске. Без ручного порядка — порядок
// добавления; [A–Z] — разовая расстановка по имени. Шапка с крестиком и Esc — как у окон выбора (treepick).
// mark сообщает кнопке, что окно открылось и закрылось.
func (p *machineListPanel) showMachineOrderWindow(mark func(open bool)) {
	if p.ac == nil || p.ac.UIService == nil || p.ac.UIService.MainWindow == nil {
		return
	}
	win := p.ac.UIService.MainWindow
	rowsBox := container.NewVBox()
	var rebuild func()

	save := func(ids []string) {
		if err := p.registry.SetOrder(ids); err != nil {
			dialog.ShowError(err, win)
		}
		p.Reload()
		rebuild()
	}

	rebuild = func() {
		list, err := p.registry.List()
		if err != nil {
			dialog.ShowError(err, win)
			return
		}
		ids := make([]string, len(list))
		for i, d := range list {
			ids[i] = d.ID
		}
		group := fynewidget.NewDragReorderGroup(func(from, to int) {
			if from == to || from < 0 || to < 0 || from >= len(ids) || to >= len(ids) {
				return
			}
			moved := ids[from]
			rest := append(append([]string(nil), ids[:from]...), ids[from+1:]...)
			out := append(append(append([]string(nil), rest[:to]...), moved), rest[to:]...)
			save(out)
		})
		rowsBox.Objects = rowsBox.Objects[:0]
		for i, d := range list {
			rowsBox.Add(machineOrderRow(group, i, d))
		}
		rowsBox.Refresh()
	}
	rebuild()

	// [A–Z] — разовая расстановка по имени: дальше порядок ручной, и новая
	// машина всё равно встаёт в конец.
	az := widget.NewButton(locale.T("A–Z"), func() {
		list, err := p.registry.List()
		if err != nil {
			dialog.ShowError(err, win)
			return
		}
		sort.SliceStable(list, func(i, j int) bool {
			return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
		})
		ids := make([]string, len(list))
		for i, d := range list {
			ids[i] = d.ID
		}
		save(ids)
	})
	az.Importance = widget.LowImportance
	fynewidget.SetToolTipSafe(az, locale.T("Sort by name"))
	content := container.NewBorder(
		container.NewHBox(az), nil, nil, nil,
		container.NewVScroll(rowsBox),
	)
	// Высота — по числу машин (не выше 420): у трёх машин окно на пол-экрана
	// было пустым снизу.
	h := rowsBox.MinSize().Height + az.MinSize().Height + 80
	if h > 420 {
		h = 420
	}
	m := treepick.ShowPanel(win.Canvas(), locale.T("Machine order"), content, 420, h)
	// Esc закрывает окно: фокуса в нём нет, ловим клавишу холста на время показа.
	prev := win.Canvas().OnTypedKey()
	win.Canvas().SetOnTypedKey(func(k *fyne.KeyEvent) {
		if k.Name == fyne.KeyEscape {
			m.Hide()
			win.Canvas().SetOnTypedKey(prev)
			return
		}
		if prev != nil {
			prev(k)
		}
	})
	m.OnHide = func() {
		win.Canvas().SetOnTypedKey(prev)
		mark(false)
	}
	mark(true)
}

// machineOrderRow — строка окна порядка: ручка, имя, адрес.
func machineOrderRow(group *fynewidget.DragReorderGroup, idx int, d services.RemoteDaemon) fyne.CanvasObject {
	name := widget.NewLabel(d.Name)
	name.Truncation = fyne.TextTruncateEllipsis
	addr := fynewidget.NewLabel(d.Addr)
	addr.Importance = widget.LowImportance
	handle := fynewidget.NewDragHandle(group, idx, nil)
	row := container.NewBorder(nil, nil, handle, addr, name)
	group.Register(idx, row)
	return row
}
