package ui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	fynetooltip "github.com/dweymouth/fyne-tooltip"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
	"singbox-launcher/ui/components"
)

// Окно управления ресурсами машины — файлами, на которые ссылается её конфиг
// (SPEC 063: `.srs` rule-set'ы, geo-базы).
//
// Зачем отдельный экран: до него состояние ресурсов было невидимым. Deploy
// заливает недостающее молча, а расхождение содержимого не всплывает вовсе —
// конфиг ссылается на ИМЯ, и что под этим именем лежит на той стороне, знает
// только демон. Здесь обе стороны показаны рядом, с хешами.

// OpenMachineResourcesWindow открывает окно ресурсов машины.
func OpenMachineResourcesWindow(ac *core.AppController, d services.RemoteDaemon) {
	if ac == nil || ac.UIService == nil || ac.UIService.Application == nil {
		return
	}
	win := ac.UIService.Application.NewWindow(locale.Tf("%s — resources", d.Name))
	registry := services.NewRemoteRegistry(ac.FileService.Layout.Data)

	list := container.NewVBox()
	summary := widget.NewLabel("")
	// Путь стора на машине: именно он уезжает в rule_set[].path, и при разборе
	// «почему ядро не нашло набор» это первое, что нужно увидеть.
	pathLabel := widget.NewLabel(d.ResourceDir())

	var reload func()
	reload = func() {
		list.RemoveAll()
		list.Add(widget.NewLabel(locale.T("Reading the machine's resource store…")))
		list.Refresh()
		go func() {
			entries, err := registry.ResourceOverview(d.ID)
			fyne.Do(func() {
				list.RemoveAll()
				if err != nil {
					debuglog.WarnLog("resources: overview %q: %v", d.ID, err)
					msg := widget.NewLabel(locale.Tf("Could not read the resource store: %v", err))
					msg.Wrapping = fyne.TextWrapWord
					list.Add(msg)
					list.Refresh()
					return
				}
				if len(entries) == 0 {
					hint := widget.NewLabel(locale.T("No resources: nothing stored on the machine and no rule-set files in this machine's profile."))
					hint.Wrapping = fyne.TextWrapWord
					list.Add(hint)
					list.Refresh()
					summary.SetText("")
					return
				}
				var nLocal, nServer, nOrphan int
				for _, e := range entries {
					if e.LocalSHA != "" {
						nLocal++
					}
					if e.ServerSHA != "" {
						nServer++
					}
					if e.State == services.ResourceOrphan {
						nOrphan++
					}
					list.Add(resourceRow(win, registry, d, e, reload))
				}
				summary.SetText(locale.Tf("%d local · %d on server · %d orphan", nLocal, nServer, nOrphan))
				list.Refresh()
			})
		}()
	}

	refreshBtn := widget.NewButtonWithIcon(locale.T("Refresh"), theme.ViewRefreshIcon(), reload)

	// Залить всё недостающее одной кнопкой: типичный случай после настройки
	// нового правила — несколько наборов сразу, и жать по одному незачем.
	uploadAllBtn := widget.NewButton(locale.T("Upload all missing"), func() {
		go func() {
			entries, err := registry.ResourceOverview(d.ID)
			if err != nil {
				fyne.Do(func() { dialog.ShowError(err, win) })
				return
			}
			var failed error
			for _, e := range entries {
				if e.State != services.ResourceMissing && e.State != services.ResourceDiffers {
					continue
				}
				if err := registry.UploadResource(d.ID, e.Name); err != nil {
					failed = err
					break
				}
			}
			fyne.Do(func() {
				if failed != nil {
					dialog.ShowError(failed, win)
				}
				reload()
			})
		}()
	})
	uploadAllBtn.Importance = widget.HighImportance

	closeBtn := widget.NewButton(locale.T("Close"), func() { win.Close() })

	header := container.NewBorder(nil, nil, pathLabel, refreshBtn)
	footer := container.NewBorder(nil, nil, summary,
		container.NewHBox(uploadAllBtn, closeBtn))

	body := container.NewBorder(
		container.NewVBox(header, widget.NewSeparator()),
		container.NewVBox(widget.NewSeparator(), footer),
		nil, nil,
		components.WrapInScrollWithGutter(list),
	)
	win.SetContent(fynetooltip.AddWindowToolTipLayer(container.NewPadded(body), win.Canvas()))
	win.Resize(fyne.NewSize(680, 480))
	fynewidget.CenterOnScreen(win)
	win.Show()
	reload()
}

// resourceRow — строка одного ресурса: имя, размеры, состояние и действия.
func resourceRow(win fyne.Window, registry *services.RemoteRegistry,
	d services.RemoteDaemon, e services.ResourceEntry, reload func()) fyne.CanvasObject {
	name := widget.NewLabelWithStyle(e.Name, fyne.TextAlignLeading, uitheme.Heading)

	var stateText string
	var stateIcon fyne.Resource
	switch e.State {
	case services.ResourceMatch:
		stateIcon, stateText = icons.OK, locale.T("match")
	case services.ResourceMissing:
		stateIcon, stateText = icons.Error, locale.T("not on server")
	case services.ResourceDiffers:
		stateIcon, stateText = icons.Warning, locale.T("content differs")
	case services.ResourceOrphan:
		stateIcon, stateText = icons.Warning, locale.T("only on server")
	}
	meta := fynewidget.InlineRow(widget.NewLabel(fmt.Sprintf("%s   %s",
		sizeOrDash(e.LocalSize, e.LocalSHA != ""),
		sizeOrDash(e.ServerSize, e.ServerSHA != ""))),
		fynewidget.NewIconLabel(stateIcon, stateText))
	// Расхождение по содержимому при равном размере читалось как «пометка
	// врёт»: вторая строка называет дату локальной копии и почему файл на
	// машине не заменён. Обрезка, а не перенос: Label без Wrapping раздувал
	// бы окно по самой длинной строке.
	var detail fyne.CanvasObject
	if e.State == services.ResourceDiffers {
		var text string
		if !e.LocalModTime.IsZero() {
			text = locale.Tf("local copy updated %s", e.LocalModTime.Local().Format("2006-01-02 15:04"))
		}
		if e.InUse {
			if text != "" {
				text += " · "
			}
			text += locale.T("in use by the machine's config — the previous version stays there")
		}
		if text != "" {
			l := fynewidget.NewLabel(text)
			l.Truncation = fyne.TextTruncateEllipsis
			l.Importance = widget.LowImportance
			detail = l
		}
	}

	run := func(action func() error) {
		go func() {
			err := action()
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(err, win)
				}
				reload()
			})
		}()
	}

	buttons := container.NewHBox()
	// Залить: когда файла на сервере нет или он другой.
	if e.State == services.ResourceMissing || e.State == services.ResourceDiffers {
		up := widget.NewButtonWithIcon(locale.T("Upload"), theme.MoveUpIcon(), func() {
			run(func() error { return registry.UploadResource(d.ID, e.Name) })
		})
		if e.InUse {
			// Демон откажет 409: на имя ссылается работающий конфиг.
			// Показать нажимаемую кнопку значило бы обещать невозможное.
			up.Disable()
		}
		buttons.Add(up)
	}
	// Скачать: когда файла нет локально или он расходится.
	if e.State == services.ResourceOrphan || e.State == services.ResourceDiffers {
		down := widget.NewButtonWithIcon(locale.T("Download"), theme.MoveDownIcon(), func() {
			run(func() error { return registry.DownloadResource(d.ID, e.Name) })
		})
		buttons.Add(down)
	}
	// Удалить на сервере: всё, что там есть.
	if e.ServerSHA != "" {
		del := ttwidget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
			dialog.ShowConfirm(locale.T("Delete resource"),
				locale.Tf("Delete %s from the machine? The local copy stays.", e.Name),
				func(ok bool) {
					if ok {
						run(func() error { return registry.DeleteRemoteResource(d.ID, e.Name) })
					}
				}, win)
		})
		if e.InUse {
			del.SetToolTip(locale.T("The running config references this file — deploy a config without it first"))
			del.Disable()
		} else {
			del.SetToolTip(locale.T("Delete from the machine"))
		}
		del.Importance = widget.LowImportance
		buttons.Add(del)
	}

	rows := container.NewVBox(container.NewBorder(nil, nil, name, buttons), meta)
	if detail != nil {
		rows.Add(detail)
	}
	rows.Add(widget.NewSeparator())
	return rows
}

// sizeOrDash — размер в человеческом виде либо «—», если стороны нет.
func sizeOrDash(size int64, present bool) string {
	if !present {
		return "—"
	}
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(size)/(1<<10))
	default:
		return fmt.Sprintf("%d B", size)
	}
}
