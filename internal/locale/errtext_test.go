package locale

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"singbox-launcher/internal/usererr"
)

// Отказ с причинами внутри: Error — английский при любом языке окна, ErrText — на
// языке окна целиком, вместе с причиной под обёртками; errors.Is держится.
func TestErrTextFollowsTheInterface(t *testing.T) {
	was := GetLang()
	defer SetLang(was)
	LoadExternalLocales(filepath.Join("..", "..", "bin", "locale"))
	cause := usererr.Userf("the link has no user part (the text before @)")
	err := fmt.Errorf("add: %w", usererr.Userf("invalid %s URI: %s", "vless", fmt.Errorf("x %w", cause)))
	pair := usererr.Pair("en text", "русский текст")
	const en = "add: invalid vless URI: x the link has no user part (the text before @)"
	for _, tc := range []struct{ lang, want, pair string }{
		{"en", en, "en text"},
		{"ru", "add: ссылка vless не читается: x в ссылке нет учётных данных (текста до @)", "русский текст"},
	} {
		SetLang(tc.lang)
		if got := ErrText(err); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.lang, got, tc.want)
		}
		if got := ErrText(pair); got != tc.pair || pair.Error() != "en text" {
			t.Errorf("%s: pair %q", tc.lang, got)
		}
		if err.Error() != en {
			t.Errorf("%s: Error() = %q", tc.lang, err)
		}
		if local := LocalErr(err); local.Error() != tc.want || !errors.Is(local, cause) {
			t.Errorf("%s: LocalErr = %q", tc.lang, local)
		}
	}
}
