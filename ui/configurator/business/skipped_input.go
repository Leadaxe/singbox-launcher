package business

import (
	"encoding/json"
	"strings"

	"singbox-launcher/core/config/subscription"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/usererr"
)

// SkippedInput — часть вставленного, которая не легла, и причина.
type SkippedInput struct {
	// Line — номер строки ввода с 1; 0 — строка одна или это запись из JSON.
	Line int
	// Name — имя записи JSON.
	Name string
	// Scheme — начало ссылки: сама она человеку не нужна, он её вставил.
	Scheme string
	Err    error
}

// text — «Строка 3: причина» на языке окна.
func (s SkippedInput) text() string {
	why := locale.ErrText(s.Err)
	switch {
	case s.Name != "":
		return locale.Tf("%q: %s", s.Name, why)
	case s.Line == 0:
		return why
	case s.Scheme != "" && !strings.Contains(why, s.Scheme):
		return locale.Tf("Line %d (%s): %s", s.Line, s.Scheme, why)
	}
	return locale.Tf("Line %d: %s", s.Line, why)
}

// maxSkippedShown — сколько причин показать; остальные названы числом.
const maxSkippedShown = 10

// SkippedText — причины по строке на каждую.
func SkippedText(items []SkippedInput) string {
	var out []string
	for i, s := range items {
		if i == maxSkippedShown {
			out = append(out, locale.Tf("…and %d more", len(items)-i))
			break
		}
		out = append(out, s.text())
	}
	return strings.Join(out, "\n")
}

// linkScheme — «vless» у «vless://…»; "" — не ссылка.
func linkScheme(line string) string {
	scheme, _, ok := strings.Cut(line, "://")
	if !ok || strings.ContainsAny(scheme, " \t") || len(scheme) > 32 {
		return ""
	}
	return strings.ToLower(scheme)
}

// unrecognized — почему строка line не взята: ни ссылка, ни подписка.
func unrecognized(line string) error {
	if linkScheme(line) != "" {
		if _, err := subscription.ParseNode(line, nil); err != nil {
			return err
		}
	}
	return usererr.Userf("this is not a link to a server or a subscription")
}

// nothingToAdd — отказ вводу, который не разобрать по строкам.
func nothingToAdd(input string) error {
	var doc interface{}
	if err := json.Unmarshal([]byte(input), &doc); looksLikeJSON(input) && err != nil {
		return usererr.Userf("the input is not valid JSON: %s", err)
	}
	return usererr.Userf("no valid URLs to add")
}

func looksLikeJSON(input string) bool {
	t := strings.TrimSpace(input)
	return t != "" && (t[0] == '{' || t[0] == '[' && !strings.HasPrefix(strings.ToLower(t), "[interface]"))
}
