package registry

import (
	"strings"
	"testing"
)

// TestWarningTextsHaveNoPlaceholders — ни один текст реестра не показывает {имя}:
// ни когда у записи есть только путь и значение, ни когда нет ничего.
func TestWarningTextsHaveNoPlaceholders(t *testing.T) {
	reg := MustGet()
	for code := range reg.warnings {
		for _, lang := range []string{"en", "ru"} {
			for _, params := range []map[string]string{nil, reg.TextParams(code, "some.path", "zzz", nil)} {
				title, text, _ := reg.WarningText(code, lang, params)
				if textPlaceholder.MatchString(title + text) {
					t.Errorf("%s (%s): %q, %q", code, lang, title, text)
				}
			}
		}
	}
	title, _, _ := reg.WarningText("ss_method_invalid", "en", reg.TextParams("ss_method_invalid", "method", "zzz", nil))
	if !strings.HasSuffix(title, " zzz") {
		t.Errorf("the value is not in the text: %q", title)
	}
}
