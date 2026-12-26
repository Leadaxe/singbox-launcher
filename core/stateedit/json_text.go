package stateedit

// Отказы разбора JSON словами: какое поле и какой вид значения нужен. Текст
// разборщика Go («cannot unmarshal string into Go value of type…») человеку и
// помощнице ничего не говорит.

import (
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
)

// JSONError — ошибка разбора с понятным текстом; исходная — под Unwrap.
type JSONError struct {
	Text string
	Err  error
}

func (e *JSONError) Error() string { return e.Text }

func (e *JSONError) Unwrap() error { return e.Err }

// PlainJSON — err понятными словами; ошибка не о разборе остаётся как есть.
func PlainJSON(err error) error {
	var typed *json.UnmarshalTypeError
	var syntax *json.SyntaxError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &typed):
		text := "must be " + jsonKind(typed.Type) + ", got " + sentKind(typed.Value)
		if typed.Field != "" {
			text = typed.Field + " " + text
		}
		return &JSONError{Text: text, Err: err}
	case errors.As(err, &syntax), errors.Is(err, io.ErrUnexpectedEOF):
		return &JSONError{Text: "not valid JSON: " + strings.TrimPrefix(err.Error(), "json: "), Err: err}
	}
	return err
}

// got — «, got a string» для отказа поля, чей нужный вид уже назван; у вложенного
// поля — его имя и вид.
func got(err error) string {
	var typed *json.UnmarshalTypeError
	if errors.As(err, &typed) && typed.Field == "" {
		return ", got " + sentKind(typed.Value)
	}
	return ": " + PlainJSON(err).Error()
}

func jsonKind(t reflect.Type) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.String:
		return "a string"
	case reflect.Bool:
		return "true or false"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "a whole number"
	case reflect.Float32, reflect.Float64:
		return "a number"
	case reflect.Slice, reflect.Array:
		return "a list"
	}
	return "an object"
}

// sentKind — вид присланного: у числа разборщик дописывает и само число.
func sentKind(v string) string {
	switch {
	case v == "bool":
		return "true or false"
	case v == "array":
		return "a list"
	case v == "object":
		return "an object"
	case strings.HasPrefix(v, "number "):
		return strings.TrimPrefix(v, "number ")
	}
	return "a " + v
}
