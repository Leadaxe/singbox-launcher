package tabs

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/locale"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// showFolderNameDialog — окошко имени папки: при создании («New folder»,
// кнопка Create) и при переименовании («Rename folder», кнопка Save).
//
// Раньше «Add folder» молча создавал «Folder 1», а имя менялось только через
// карандаш → вкладку Settings → Save (жалоба владельца 11.12.2026: «при
// создании название не ввести»). Образец — окно имени папки в L×Box: поле с
// уже выделенным именем, Enter подтверждает, Esc и Cancel отменяют.
//
// onOK получает непустое имя без пробелов по краям; стёртое поле значит
// прежнее имя (initial).
func showFolderNameDialog(win fyne.Window, title, okLabel, initial string, onOK func(name string)) {
	if win == nil || onOK == nil {
		return
	}
	entry := newEscEntry()
	entry.SetText(initial)

	var d dialog.Dialog
	done := false
	submit := func() {
		if done {
			return
		}
		name := strings.TrimSpace(entry.Text)
		if name == "" {
			name = strings.TrimSpace(initial) // стёртое поле — прежнее имя
		}
		if name == "" {
			return
		}
		done = true
		d.Hide()
		onOK(name)
	}
	form := container.NewVBox(widget.NewLabel(locale.T("Folder name")), entry)
	cd := dialog.NewCustomConfirm(title, okLabel, locale.T("Cancel"), form, func(ok bool) {
		if ok {
			submit()
		}
	}, win)
	d = cd
	entry.OnSubmitted = func(string) { submit() }
	entry.onEsc = cd.Hide
	cd.Resize(fyne.NewSize(420, cd.MinSize().Height))
	cd.Show()
	win.Canvas().Focus(entry)
	// Имя выделено целиком: печать сразу заменяет его, Enter оставляет.
	entry.TypedShortcut(&fyne.ShortcutSelectAll{})
}

// escEntry — поле, у которого Esc закрывает окошко: фокус стоит в поле, и
// без этого Esc до диалога не доходит.
type escEntry struct {
	widget.Entry
	onEsc func()
}

func newEscEntry() *escEntry {
	e := &escEntry{}
	e.ExtendBaseWidget(e)
	return e
}

func (e *escEntry) TypedKey(k *fyne.KeyEvent) {
	if k.Name == fyne.KeyEscape && e.onEsc != nil {
		e.onEsc()
		return
	}
	e.Entry.TypedKey(k)
}

// renameFolder — новое имя папки по её ID. Имя ни на что не ссылается (ссылки
// идут по ULID папки), поэтому ничего не переписывается — только имя.
func renameFolder(presenter *wizardpresentation.WizardPresenter, guiState *wizardpresentation.GUIState, folderID, name string) {
	if presenter == nil {
		return
	}
	presenter.MergeGUIToModel()
	m := presenter.Model()
	if m == nil {
		return
	}
	for i := range m.Sources {
		if m.Sources[i].ID == folderID && m.Sources[i].Kind == corestate.SourceKindFolder {
			if m.Sources[i].Name == name {
				return
			}
			m.Sources[i].Name = name
			applySourceMutation(presenter, guiState)
			return
		}
	}
}
