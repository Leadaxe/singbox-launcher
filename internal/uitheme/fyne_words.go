package uitheme

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/lang"

	"singbox-launcher/internal/debuglog"
)

// AddFyneWords дополняет переводы самого Fyne: подписи пустого выбора нет ни в
// одном из них, и Fyne на каждом созданном Select писал бы в журнал «Translation
// failure». Язык этих слов — системный, а не лаунчера, поэтому подпись остаётся
// английской, как и была.
func AddFyneWords() {
	const words = `{"(Select one)": "(Select one)"}`
	for _, l := range []string{"cs", "de", "el", "es", "fr", "ja", "pl", "pt", "pt_BR", "ru", "sv", "ta", "uk", "zh_Hans"} {
		if err := lang.AddTranslations(fyne.NewStaticResource("base."+l+".json", []byte(words))); err != nil {
			debuglog.WarnLog("uitheme: words of Fyne for %s: %v", l, err)
		}
	}
}
