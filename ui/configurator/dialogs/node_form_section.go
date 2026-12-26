// File node_form_section.go — раздел формы узла: блок строк, у
// необязательного раздела сверху строка, которая его раскрывает.
package dialogs

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
)

// nodeFormFieldWidth — поля форм и окна правила одной ширины.
const nodeFormFieldWidth float32 = 300

// nodeFormRow — строка раздела. shown — нужна ли она форме; закрытый раздел
// прячет и нужные.
type nodeFormRow struct {
	object fyne.CanvasObject
	shown  bool
}

type nodeFormSection struct {
	block *fynewidget.SettingsBlock
	rows  []*nodeFormRow
	// header — строка-заголовок раскрывающегося раздела, nil — раздел открыт
	// всегда.
	header *fynewidget.SettingsRow
	arrow  *widget.Icon
	open   bool
}

func (s *nodeFormSection) addHeader(title string, open bool) {
	s.open = open
	s.arrow = widget.NewIcon(icons.ChevronDown)
	s.header = fynewidget.NewSettingsRow(title, "", s.arrow)
	s.header.OnTapped = func() {
		s.open = !s.open
		s.sync()
	}
}

func (s *nodeFormSection) add(object fyne.CanvasObject) *nodeFormRow {
	row := &nodeFormRow{object: object}
	s.rows = append(s.rows, row)
	return row
}

func (s *nodeFormSection) build() {
	var objects []fyne.CanvasObject
	if s.header != nil {
		objects = append(objects, s.header)
	}
	for _, row := range s.rows {
		objects = append(objects, row.object)
	}
	s.block = fynewidget.NewSettingsBlock("", objects...)
}

// sync показывает нужные строки открытого раздела; раздел без единой нужной
// строки прячется.
func (s *nodeFormSection) sync() {
	needed := false
	for _, row := range s.rows {
		visible := row.shown && s.open
		if _, isRow := row.object.(*fynewidget.SettingsRow); isRow && row.shown {
			needed = true
		}
		if visible {
			row.object.Show()
		} else {
			row.object.Hide()
		}
	}
	if s.arrow != nil {
		icon := icons.ChevronDown
		if s.open {
			icon = icons.ChevronUp
		}
		if s.arrow.Resource != icon {
			s.arrow.SetResource(icon)
		}
	}
	s.block.Hidden = !needed
	s.block.Refresh()
}
