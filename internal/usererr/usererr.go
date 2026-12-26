// Package usererr — ошибка, которую прочтёт человек: ключ каталога переводов с
// подстановками вместо готовой строки. Error — английский текст: он идёт в журнал,
// состояние и ответы Debug API. На язык окна её переводит locale.ErrText; тот, кто
// отказывает (движок разбора, реестр), языка не знает.
package usererr

import "fmt"

// Error — отказ ключом key и параметрами args либо парой готовых текстов реестра.
type Error struct {
	key    string
	args   []any
	en, ru string
}

// Userf — отказ по ключу. Ключ — английская строка с подстановками, перевод лежит в
// bin/locale. Причина-ошибка подставляется через %s и остаётся в цепочке errors.Is.
func Userf(key string, args ...any) error { return &Error{key: key, args: args} }

// Pair — отказ готовым текстом реестра на двух языках; ru пуст — перевода нет.
func Pair(en, ru string) error { return &Error{en: en, ru: ru} }

func (e *Error) Error() string {
	if e.key == "" {
		return e.en
	}
	return fmt.Sprintf(e.key, e.args...)
}

// Unwrap — причины из параметров.
func (e *Error) Unwrap() []error {
	var out []error
	for _, a := range e.args {
		if err, ok := a.(error); ok {
			out = append(out, err)
		}
	}
	return out
}

// Message — ключ и параметры; у пары ключ пуст.
func (e *Error) Message() (key string, args []any) { return e.key, e.args }

// Texts — пара текстов реестра.
func (e *Error) Texts() (en, ru string) { return e.en, e.ru }
