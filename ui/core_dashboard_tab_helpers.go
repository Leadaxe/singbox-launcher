package ui

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
)

// downloadProgressWidth — ширина полосы хода на месте кнопки.
const downloadProgressWidth = 120

// downloadControl — «?» и на одном месте кнопка установки либо ход скачивания.
type downloadControl struct {
	box    *fyne.Container
	button *widget.Button
	lines  *coreLineSelect // выбор ядра; nil — выбирать нечего (Wintun)
	bar    *widget.ProgressBar
	barBox *fyne.Container
}

func newDownloadControl(help, download func()) *downloadControl {
	c := &downloadControl{
		button: widget.NewButtonWithIcon("", icons.Download, download),
		bar:    widget.NewProgressBar(),
	}
	c.barBox = fynewidget.FixedWidth(downloadProgressWidth, c.bar)
	c.barBox.Hide()
	c.button.Hide()
	helpBtn := fynewidget.NewIconButton(icons.Help, locale.T("Help"), help)
	helpBtn.Importance = widget.LowImportance
	c.box = container.NewHBox(helpBtn, c.button, c.barBox)
	return c
}

// withLines ставит в конец строки выбор ядра.
func (c *downloadControl) withLines(pick func(core.CoreLine)) *downloadControl {
	c.lines = newCoreLineSelect(pick)
	c.box.Add(c.lines.box)
	return c
}

// coreLineSelect — выбор ядра этого компьютера: в строке — коротко, в списке — что
// значит каждая версия.
type coreLineSelect struct {
	widget.Select
	box  *fyne.Container
	pick func(core.CoreLine)
}

func newCoreLineSelect(pick func(core.CoreLine)) *coreLineSelect {
	s := &coreLineSelect{pick: pick}
	s.Options = []string{coreLineLabel(core.CoreLineBase), coreLineLabel(core.CoreLinePreview)}
	s.ExtendBaseWidget(s)
	s.box = fynewidget.FitSelect(&s.Select)
	s.box.Objects = []fyne.CanvasObject{s}
	return s
}

func coreLineLabel(line core.CoreLine) string {
	if line == core.CoreLinePreview {
		return string(line) + " " + locale.T("preview")
	}
	return string(line)
}

func (s *coreLineSelect) show(line core.CoreLine) {
	if text := coreLineLabel(line); s.Selected != text {
		s.Selected = text
		s.Refresh()
	}
}

func (s *coreLineSelect) Tapped(*fyne.PointEvent) {
	item := func(line core.CoreLine, note string) *fyne.MenuItem {
		m := fyne.NewMenuItem(string(line)+"   "+note, func() {
			if s.Selected != coreLineLabel(line) {
				s.pick(line)
			}
		})
		m.Checked = s.Selected == coreLineLabel(line)
		return m
	}
	showMenuUnder(s, fyne.NewMenu("", item(core.CoreLineBase, locale.T("recommended")), item(core.CoreLinePreview, locale.T("preview, at your own risk"))))
}

// TypedKey — с клавиатуры открывается тот же список, что по щелчку.
func (s *coreLineSelect) TypedKey(e *fyne.KeyEvent) {
	switch e.Name {
	case fyne.KeySpace, fyne.KeyUp, fyne.KeyDown:
		s.Tapped(nil)
	}
}

// offer ставит кнопку с подписью text; "" — ставить нечего.
func (c *downloadControl) offer(text string) {
	if text != "" && c.button.Text != text {
		c.button.SetText(text)
	}
	setVisible(c.barBox, false)
	setVisible(c.button, text != "")
	if c.lines != nil {
		setVisible(c.lines.box, true)
	}
}

// progress показывает ход скачивания, 0…1.
func (c *downloadControl) progress(done float64) {
	setVisible(c.button, false)
	c.bar.SetValue(done)
	if c.lines != nil {
		setVisible(c.lines.box, false) // её место занимает ход
	}
	setVisible(c.barBox, true)
}

var shortDayKeys = [...]string{
	"%d Jan", // l10n-key
	"%d Feb", // l10n-key
	"%d Mar", // l10n-key
	"%d Apr", // l10n-key
	"%d May", // l10n-key
	"%d Jun", // l10n-key
	"%d Jul", // l10n-key
	"%d Aug", // l10n-key
	"%d Sep", // l10n-key
	"%d Oct", // l10n-key
	"%d Nov", // l10n-key
	"%d Dec", // l10n-key
}

// dayOfMonth — дата словами: «25 Dec». Год и время — в подсказке рядом.
func dayOfMonth(at time.Time) string {
	return locale.Tf(shortDayKeys[at.Month()-1], at.Day())
}
