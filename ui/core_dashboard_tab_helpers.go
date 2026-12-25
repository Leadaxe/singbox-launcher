package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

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

// offer ставит кнопку с подписью text; "" — ставить нечего.
func (c *downloadControl) offer(text string) {
	if text != "" && c.button.Text != text {
		c.button.SetText(text)
	}
	setVisible(c.barBox, false)
	setVisible(c.button, text != "")
}

// progress показывает ход скачивания, 0…1.
func (c *downloadControl) progress(done float64) {
	setVisible(c.button, false)
	c.bar.SetValue(done)
	setVisible(c.barBox, true)
}
