package tabs

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
	"singbox-launcher/ui/configurator/treepick"
)

// showFolderNameDialog — окошко имени папки: при создании («New folder»,
// кнопка Create) и при переименовании («Rename folder», кнопка Save).
//
// Раньше «Add folder» молча создавал «Folder 1», а имя менялось только через
// карандаш → вкладку Settings → Save (жалоба владельца 11.12.2026: «при
// создании название не ввести»). Образец — окно имени папки в L×Box: поле с
// уже выделенным именем, Enter подтверждает, Esc и крестик в шапке отменяют.
//
// onOK получает непустое имя без пробелов по краям; стёртое поле значит
// прежнее имя (initial).
func showFolderNameDialog(win fyne.Window, title, okLabel, initial string, onOK func(name string)) {
	if win == nil || onOK == nil {
		return
	}
	entry := newEscEntry()
	entry.SetText(initial)

	var m *treepick.Modal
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
		m.Hide()
		onOK(name)
	}
	okBtn := widget.NewButton(okLabel, submit)
	okBtn.Importance = widget.HighImportance
	content := container.NewVBox(
		widget.NewLabel(locale.T("Folder name")),
		entry,
		container.NewHBox(layout.NewSpacer(), okBtn),
	)
	// Тот же вид, что у окна выбора: шапка с крестиком, Esc закрывает.
	m = treepick.ShowPanel(win.Canvas(), title, content, 420, 0)
	entry.OnSubmitted = func(string) { submit() }
	entry.onEsc = m.Hide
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
			presenter.SourcesChanged(wizardpresentation.SourcesChange{})
			return
		}
	}
}

// showDuplicateFolderDialog — окно «Duplicate folder»: имя копии и префикс
// тегов её серверов. Префикс подставлен сам (NextFolderCopyPrefix: «X» →
// «X #2», «X #4» → «X #5»; решение владельца 21.12.2026), его можно поправить.
// Вид и клавиши — как у showFolderNameDialog.
func showDuplicateFolderDialog(win fyne.Window, initialName, initialPrefix string, onOK func(name, prefix string)) {
	if win == nil || onOK == nil {
		return
	}
	nameEntry := newEscEntry()
	nameEntry.SetText(initialName)
	prefixEntry := newEscEntry()
	prefixEntry.SetText(initialPrefix)

	var m *treepick.Modal
	done := false
	submit := func() {
		if done {
			return
		}
		name := strings.TrimSpace(nameEntry.Text)
		if name == "" {
			name = strings.TrimSpace(initialName)
		}
		if name == "" {
			return
		}
		done = true
		m.Hide()
		onOK(name, prefixEntry.Text)
	}
	okBtn := widget.NewButton(locale.T("Create"), submit)
	okBtn.Importance = widget.HighImportance
	content := container.NewVBox(
		widget.NewLabel(locale.T("Folder name")),
		nameEntry,
		widget.NewLabel(locale.T("Tag prefix")),
		prefixEntry,
		container.NewHBox(layout.NewSpacer(), okBtn),
	)
	m = treepick.ShowPanel(win.Canvas(), locale.T("Duplicate folder"), content, 420, 0)
	nameEntry.OnSubmitted = func(string) { submit() }
	prefixEntry.OnSubmitted = func(string) { submit() }
	nameEntry.onEsc = m.Hide
	prefixEntry.onEsc = m.Hide
	win.Canvas().Focus(nameEntry)
	nameEntry.TypedShortcut(&fyne.ShortcutSelectAll{})
}

// duplicateFolder — копия папки под оригиналом с префиксом prefix
// (business.DuplicateFolderWithPrefix).
func duplicateFolder(presenter *wizardpresentation.WizardPresenter, guiState *wizardpresentation.GUIState, folderID, name, prefix string) {
	if presenter == nil {
		return
	}
	presenter.MergeGUIToModel()
	m := presenter.Model()
	if m == nil {
		return
	}
	if _, err := wizardbusiness.DuplicateFolderWithPrefix(m, folderID, name, prefix); err != nil {
		if guiState != nil && guiState.Window != nil {
			dialog.ShowError(err, guiState.Window)
		}
		return
	}
	presenter.SourcesChanged(wizardpresentation.SourcesChange{})
}
