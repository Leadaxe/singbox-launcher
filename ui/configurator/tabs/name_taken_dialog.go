package tabs

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	"singbox-launcher/ui/configurator/treepick"
)

// showNameTakenDialog — имя сервера уже носит другой свой узел: окно предлагает
// свободное (вид утверждён владельцем 19.12.2026). Занятое и пустое имя
// сохранить нельзя; «Cancel», Esc и крестик возвращают к правке сервера.
func showNameTakenDialog(win fyne.Window, names *wizardbusiness.ServerNames, raw string, holder wizardbusiness.NameHolder, onSave func(name string)) {
	text := widget.NewLabel(nameTakenText(holder) + "\n" + locale.T("Every server needs its own name."))
	text.Wrapping = fyne.TextWrapWord

	entry := newEscEntry()
	entry.SetText(names.Suggest(raw))

	var m *treepick.Modal
	saveBtn := widget.NewButton(locale.T("Save"), nil)
	saveBtn.Importance = widget.HighImportance
	submit := func() {
		if saveBtn.Disabled() {
			return
		}
		saveBtn.Disable() // второй Enter до закрытия окна не сохраняет дважды
		m.Hide()
		onSave(strings.TrimSpace(entry.Text))
	}
	saveBtn.OnTapped = submit
	entry.OnChanged = func(s string) {
		if _, taken := names.Holder(s); taken || strings.TrimSpace(s) == "" {
			saveBtn.Disable()
		} else {
			saveBtn.Enable()
		}
	}
	content := container.NewVBox(
		text,
		container.NewBorder(nil, nil, widget.NewLabel(locale.T("New name:")), nil, entry),
		container.NewHBox(layout.NewSpacer(),
			widget.NewButton(locale.T("Cancel"), func() { m.Hide() }), saveBtn),
	)
	m = treepick.ShowPanel(win.Canvas(), locale.T("Name already taken"), content, 440, 0)
	entry.OnSubmitted = func(string) { submit() }
	entry.onEsc = m.Hide
	win.Canvas().Focus(entry)
}

func nameTakenText(h wizardbusiness.NameHolder) string {
	switch {
	case h.InFolder:
		return locale.Tf("“%s” is already in the folder “%s”.", h.Name, h.Folder)
	case h.Server:
		return locale.Tf("“%s” is already the name of a server outside folders.", h.Name)
	}
	return locale.Tf("“%s” is already the name of a Direction, chain or group.", h.Name)
}
