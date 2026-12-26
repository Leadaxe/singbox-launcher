package linkmap

// Отказ узла по таблице: код реестра, причина словами, правила
// обязательного и нераспознанного поля.

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/usererr"
)

// Коды ОТКАЗА разбора (PARSING_PRINCIPLES §4, D-088, контракт 1.1.49).
//
// Общие для всех схем: что именно обязательно и какие формы у секции есть,
// объявляет реестр, а движок называет только ВИД отказа. Тот же приём, что у
// санитайзера с `field_missing`/`type_invalid` по умолчанию.
const (
	// CodeFieldMissing — обязательное поле, запись или userinfo не
	// заполнены; параметр `field` — путь тела либо имя записи.
	CodeFieldMissing = "field_missing"
	// CodeFormUnrecognized — текст не прочитан ни одной формой секции:
	// оболочка не распаковалась, пейлоад не JSON/ini, схемы у строки нет.
	// Строке `xxx://` со схемой, которую не ведёт ни одна секция, ставится
	// не он, а `scheme_unsupported` слоя подписки (PARSING_PRINCIPLES §4.1).
	CodeFormUnrecognized = "form_unrecognized"
)

// RejectError — отказ разбора с машинным кодом причины.
//
// Текст остаётся человеческим — он едет в диагностику и в ненормативный
// `reason` отбраковки. Нормативен код: по нему две стороны сверяют, ПОЧЕМУ
// узел отброшен (`dropped[].code`). Пока отказ был голой строкой, отбраковка
// приезжала в результат разбора без кода вовсе (TASKS_LXBOX §32.5).
type RejectError struct {
	Code   string
	Params map[string]string
	Err    error
}

func (e *RejectError) Error() string { return e.Err.Error() }

// Unwrap отдаёт исходную ошибку: цепочка `%w` у вызывающих не рвётся.
func (e *RejectError) Unwrap() error { return e.Err }

// NewReject оборачивает ошибку кодом отказа.
func NewReject(code string, params map[string]string, err error) error {
	return &RejectError{Code: code, Params: params, Err: err}
}

// rejectValueParam — имя параметра кода, в который движок кладёт
// отвергнутое значение: первый параметр, объявленный кодом в warnings.json
// (`params`); у кода без объявленных — неявный `value`.
func rejectValueParam(code string) string {
	if reg, err := registry.Get(); err == nil {
		if w, ok := reg.Warning(code); ok && len(w.Params) > 0 {
			return w.Params[0]
		}
	}
	return "value"
}

// rejectText — диагностический текст отказа селектором. Нормативен код
// (`dropped[].code`), текст — только для лога и ненормативного `reason`, и
// строится одинаково для любого кода: ветка по имени кода в движке знала бы
// частный блок реестра (SPEC 142 B10). Заголовок кода из warnings.json сюда
// не берётся: у transport_unsupported он описывает замену транспорта
// (ветка Dart с fallback), а не отбраковку узла.
func rejectText(code string, params map[string]string) error {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%q", k, params[k]))
	}
	return usererr.Userf("the server is left out: %s (%s)", code, strings.Join(parts, ", "))
}

// RejectCode — код отказа из цепочки ошибок; "" — код не назначен.
func RejectCode(err error) string {
	var r *RejectError
	if errors.As(err, &r) {
		return r.Code
	}
	return ""
}

// rejectMissing — отказ «обязательное не заполнено» с именем поля.
func rejectMissing(field string, err error) error {
	return NewReject(CodeFieldMissing, map[string]string{"field": field}, err)
}

// rejectUnrecognized — отказ «ни одна форма не прочитала текст». Уже
// закодированную ошибку не перекрывает: её код точнее.
func rejectUnrecognized(err error) error {
	if RejectCode(err) != "" {
		return err
	}
	return NewReject(CodeFormUnrecognized, nil, err)
}
