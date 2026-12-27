package locale

import (
	"errors"
	"strings"

	"singbox-launcher/internal/usererr"
)

// ErrText — текст ошибки на языке окна: части из usererr переводятся вместе с
// причинами внутри, остальное — как есть.
func ErrText(err error) string {
	if err == nil {
		return ""
	}
	if e, ok := err.(*usererr.Error); ok {
		key, args := e.Message()
		if key == "" {
			en, ru := e.Texts()
			if ru != "" && GetLang() == "ru" {
				return ru
			}
			return en
		}
		shown := make([]any, len(args))
		for i, a := range args {
			if inner, ok := a.(error); ok {
				a = ErrText(inner)
			}
			shown[i] = a
		}
		return Tf(key, shown...)
	}
	text := err.Error()
	// Обёртка (%w, отказ с кодом) несёт текст причины внутри своего.
	if inner := errors.Unwrap(err); inner != nil {
		if in := inner.Error(); in != "" {
			if at := strings.LastIndex(text, in); at >= 0 {
				return text[:at] + ErrText(inner) + text[at+len(in):]
			}
		}
	}
	return text
}

// localErr — ошибка с текстом на языке окна; причина остаётся в цепочке.
type localErr struct {
	text string
	err  error
}

func (e localErr) Error() string { return e.text }
func (e localErr) Unwrap() error { return e.err }

// LocalErr — err с текстом ErrText: для показа там, где берут Error.
func LocalErr(err error) error {
	if err == nil {
		return nil
	}
	text := ErrText(err)
	if text == err.Error() {
		return err
	}
	return localErr{text: text, err: err}
}
