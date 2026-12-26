// File diagnostics_parts.go — общие части страниц окна Diagnostics: поле адреса,
// строка «имя — значение», итог словом, ячейка, которую страница перерисовывает.
package ui

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/nettools"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
	"singbox-launcher/ui/components"
)

func diagGap(height float32) fyne.CanvasObject {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(0, height))
	return r
}

// diagSlot — место, где содержимое меняется. Пустое высоты не занимает.
type diagSlot struct{ *fyne.Container }

func newDiagSlot() diagSlot { return diagSlot{container.NewVBox()} }

func (s diagSlot) show(objects ...fyne.CanvasObject) {
	s.Objects = objects
	s.Refresh()
}

// diagField — подпись над полем во всю ширину блока.
func diagField(wheel *components.WheelThrough, caption string, field fyne.CanvasObject) fyne.CanvasObject {
	l := fynewidget.NewLabel(caption)
	l.Importance = widget.LowImportance
	l.SizeName = theme.SizeNameCaptionText
	return fynewidget.SettingsContent(container.New(layout.NewCustomPaddedVBoxLayout(-theme.Padding()), l, wheel.Wrap(field)))
}

// diagValueRow — строка блока со значением справа.
func diagValueRow(name, value, note string) *fynewidget.SettingsRow {
	if value == "" {
		return fynewidget.NewSettingsRow(name, note, nil)
	}
	return fynewidget.NewSettingsRow(name, note, diagValue(value, widget.LowImportance))
}

func diagValue(text string, imp widget.Importance) fyne.CanvasObject {
	l := fynewidget.NewLabel(text)
	l.Importance = imp
	return l
}

// diagCopyRow — значение под именем, его выделяют и копируют.
func diagCopyRow(name, value string) *fynewidget.SettingsRow {
	row := fynewidget.NewSettingsRow(name, "", NewCopyButton("Copy", func() (string, bool) { return value, value != "" }))
	row.SetWide(monoLabel(value))
	return row
}

// diagVerdict — итог одной строкой над блоком; его видно первым.
func diagVerdict(text string, imp widget.Importance) fyne.CanvasObject {
	l := widget.NewLabel(text)
	l.TextStyle = uitheme.Heading
	l.Wrapping = fyne.TextWrapWord
	l.Importance = imp
	return l
}

// diagSections — то, что появляется по ходу проверки, в блоках общего стиля.
// Пустое места не занимает.
func diagSections(objects ...fyne.CanvasObject) fyne.CanvasObject {
	body, root := fynewidget.NewSections()
	for i, o := range objects {
		if i > 0 {
			body.Add(widget.NewSeparator())
		}
		body.Add(o)
	}
	return root
}

// setDiagNote — строка, которой может не быть; пустая места не занимает.
func setDiagNote(l *fynewidget.Label, text string) {
	if l.Text == text && l.Hidden == (text == "") {
		return
	}
	l.Hidden = text == ""
	l.SetText(text)
}

func diagErrorLabel() *widget.Label { return newChainErrLabel() }

func setDiagError(l *widget.Label, text string) {
	if text == "" {
		if l.Visible() {
			l.Hide()
		}
		return
	}
	l.SetText(text)
	l.Show()
}

// diagMainButton — синяя кнопка страницы, она на странице одна.
func diagMainButton(text string, tapped func()) *widget.Button {
	b := widget.NewButton(text, tapped) // l10n-exempt: translated by the caller
	b.Importance = widget.HighImportance
	return b
}

// diagPageBody — страница: содержимое с прокруткой, колесо над полями двигает
// страницу, кнопка слева под блоками.
func diagPageBody(wheel *components.WheelThrough, objects ...fyne.CanvasObject) *container.Scroll {
	return wheelScrollGutter(container.New(layout.NewCustomPaddedVBoxLayout(theme.InnerPadding()), objects...), wheel)
}

func diagLeft(o fyne.CanvasObject) fyne.CanvasObject { return container.NewHBox(o) }

// newSiteEntry — поле «сайт или IP»: берёт общий адрес окна и отдаёт свой.
func (w *diagWindow) newSiteEntry(submit func()) (entry *widget.Entry, sync func()) {
	entry = widget.NewEntry()
	entry.SetPlaceHolder("example.com") // l10n-exempt: sample host
	entry.OnChanged = func(text string) { w.site = strings.TrimSpace(text) }
	entry.OnSubmitted = func(string) { submit() }
	return entry, func() {
		if w.site != "" && entry.Text != w.site {
			entry.SetText(w.site)
		}
	}
}

// diagTarget — адрес поля; false — в поле не адрес, причина показана.
func diagTarget(text string, errL *widget.Label) (nettools.Target, bool) {
	target, err := nettools.ParseTarget(text)
	if err != nil {
		setDiagError(errL, locale.T("Enter a site or an IP address"))
		return target, false
	}
	setDiagError(errL, "")
	return target, true
}
