package uitheme

import (
	"encoding/json"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/lang"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
)

// AddFyneWords переводит слова самого Fyne — кнопки диалогов и меню поля
// ввода — на язык лаунчера. Fyne берёт язык системы, и в английском лаунчере на
// русской системе кнопки были бы «Да» и «Нет». Поэтому слова записываются в
// каждый язык, который Fyne может выбрать. Звать после locale.SetLang.
//
// Подписи пустого выбора нет ни в одном переводе Fyne: без неё он на каждом
// созданном Select писал бы в журнал «Translation failure».
func AddFyneWords() {
	words, err := json.Marshal(map[string]string{
		"(Select one)": "(Select one)",
		"Cancel":       locale.T("Cancel"),
		"Confirm":      locale.T("Confirm"),
		"Copy":         locale.T("Copy"),
		"Cut":          locale.T("Cut"),
		"Error":        locale.T("Error"),
		"No":           locale.T("No"),
		"OK":           locale.T("OK"),
		"Open":         locale.T("Open"),
		"Paste":        locale.T("Paste"),
		"Quit":         locale.T("Quit"),
		"Redo":         locale.T("Redo"),
		"Save":         locale.T("Save"),
		"Select all":   locale.T("Select all"),
		"Undo":         locale.T("Undo"),
		"Yes":          locale.T("Yes"),
	})
	if err != nil {
		debuglog.WarnLog("uitheme: words of Fyne: %v", err)
		return
	}
	for _, l := range []string{"en", "cs", "de", "el", "es", "fr", "ja", "pl", "pt", "pt_BR", "ru", "sv", "ta", "uk", "zh_Hans"} {
		if err := lang.AddTranslations(fyne.NewStaticResource("base."+l+".json", words)); err != nil {
			debuglog.WarnLog("uitheme: words of Fyne for %s: %v", l, err)
		}
	}
}
