// File source_preview_all.go — окно серверов всех источников и фоновая сборка
// пула узлов.
package tabs

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/textnorm"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// rebuildNodePoolAsync собирает пул узлов в фоне, пишет его в модель и зовёт
// done — оба в UI-потоке. Состав источников сменился по ходу сборки — собирает
// заново: done видит только пул нынешнего состава. Звать из UI-потока.
func rebuildNodePoolAsync(m *wizardmodels.WizardModel, done func(errorCount int, err error)) {
	in, err := wizardbusiness.SnapshotNodePool(m)
	if err != nil {
		done(0, err)
		return
	}
	go func() {
		built := in.Build()
		fyne.Do(func() {
			if !built.Apply(m) {
				rebuildNodePoolAsync(m, done)
				return
			}
			done(built.ErrorCount, nil)
		})
	}()
}

// showSourcePreviewAllWindow opens a window with the combined server list from all sources (uses View window slot).
func showSourcePreviewAllWindow(presenter *wizardpresentation.WizardPresenter) {
	if presenter == nil {
		return
	}
	if w := presenter.OpenOutboundEditWindow(); w != nil {
		w.RequestFocus()
		return
	}
	if w := presenter.OpenViewWindow(); w != nil {
		w.RequestFocus()
		return
	}
	presenter.MergeGUIToModel()

	app := fyne.CurrentApp()
	if app == nil {
		return
	}

	win := app.NewWindow(locale.T("Servers from all sources"))
	presenter.SetViewWindow(win)
	win.SetOnClosed(func() {
		presenter.ClearViewWindow()
		presenter.UpdateChildOverlay()
	})

	var previewNodes []*config.ParsedNode
	previewStatusLabel := widget.NewLabel(locale.T("Click Refresh to load servers from all sources."))
	previewStatusLabel.Wrapping = fyne.TextWrapOff
	previewStatusScroll := container.NewHScroll(previewStatusLabel)
	previewList := widget.NewList(
		func() int { return len(previewNodes) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id int, o fyne.CanvasObject) {
			if id < len(previewNodes) {
				o.(*widget.Label).SetText(nodeDisplayLine(previewNodes[id]))
			}
		},
	)

	refreshPreview := func() {
		m := presenter.Model()
		if len(m.Sources) == 0 {
			previewNodes = nil
			previewList.Refresh()
			previewStatusLabel.SetText(locale.T("No sources. Add URLs and click Refresh."))
			return
		}
		previewStatusLabel.SetText(locale.T("Loading..."))

		rebuildNodePoolAsync(m, func(errorCount int, err error) {
			if err != nil {
				previewNodes = nil
				previewList.Refresh()
				previewStatusLabel.SetText(locale.Tf("Error: %s", err.Error()))
				return
			}
			previewNodes = m.NodePool
			previewList.Refresh()
			sourcesCount := len(m.Sources)
			status := locale.Tf("%d server(s) from %d source(s)", len(previewNodes), sourcesCount)
			if errorCount > 0 {
				status += "  ·  " + locale.Tf("%d error(s)", errorCount)
			}
			previewStatusLabel.SetText(status)
		})
	}

	refreshBtn := widget.NewButtonWithIcon(locale.T("Refresh from sources"), icons.Refresh, refreshPreview)
	closeBtn := widget.NewButton(locale.T("Close"), func() { win.Close() })
	topRow := container.NewBorder(nil, nil, nil, refreshBtn, previewStatusScroll)
	listStrip := components.NewScrollGutter()
	previewScroll := container.NewScroll(previewList)
	previewScroll.Direction = container.ScrollVerticalOnly
	listRow := container.NewBorder(nil, nil, nil, listStrip, previewScroll)
	bottomRow := container.NewHBox(layout.NewSpacer(), closeBtn)

	minList := canvas.NewRectangle(color.Transparent)
	minList.SetMinSize(fyne.NewSize(0, 320))
	listFill := container.NewStack(minList, listRow)

	content := container.NewBorder(
		container.NewVBox(topRow, widget.NewSeparator()),
		bottomRow,
		nil, nil,
		listFill,
	)

	win.SetContent(content)
	win.Resize(fyne.NewSize(560, 520))
	fynewidget.CenterOnScreen(win)
	refreshPreview()
	win.Show()
	presenter.UpdateChildOverlay()
}

// nodeDisplayLine returns a short one-line description for a parsed node (for list display).
// textnorm.NormalizeProxyDisplay repairs UTF-8 and maps ❯/»/› to ASCII " > " for Fyne on macOS.
func nodeDisplayLine(node *config.ParsedNode) string {
	if node == nil {
		return ""
	}
	// Ветки Label здесь нет намеренно: у разобранного узла Tag не бывает
	// пустым — парсер подставляет `scheme-server-port` (generateDefaultTag),
	// когда имени в подписке не оказалось. Фолбэк на Label был недостижим и
	// создавал впечатление, будто это два взаимозаменяемых имени.
	var s string
	switch {
	case node.Tag != "":
		s = node.Tag
	case node.Server != "":
		return configtypes.AddressText(node.Server, node.Port)
	default:
		s = node.Scheme
	}
	return textnorm.NormalizeProxyDisplay(s)
}
