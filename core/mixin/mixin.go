// Package mixin — миксины: хранимые правки собранного конфига ядра. Запись —
// путь к цели, действие и JSON-значение; применяются последним шагом сборки.
//
// Формат записи, язык пути, действия и тексты ошибок общие с L×Box
// (docs/MIXINS.md).
package mixin

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/muhammadmuzzammil1998/jsonc"
)

// Действия миксина.
const (
	OpAppend  = "append"
	OpPrepend = "prepend"
	OpBefore  = "before"
	OpAfter   = "after"
	OpSet     = "set"
	OpMerge   = "merge"
	OpRemove  = "remove"
)

// Ops — действия в порядке списка формы.
var Ops = []string{OpAppend, OpPrepend, OpBefore, OpAfter, OpSet, OpMerge, OpRemove}

// Mixin — одна операция над одним путём.
type Mixin struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	// Target — путь; пустой — корень конфига.
	Target string `json:"target"`
	// Op — строкой: неизвестное действие доживает до сборки и называется там.
	Op string `json:"op"`
	// Value — любой JSON; у remove — true или список ключей.
	Value json.RawMessage `json:"value"`
}

// UnmarshalJSON читает терпимо: поле чужого типа — умолчание, а не отказ
// всего файла настроек. Без `enabled` миксин включён.
func (m *Mixin) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(data, &raw)
	*m = Mixin{Enabled: true, Value: json.RawMessage("null")}
	for key, dst := range map[string]*string{"id": &m.ID, "name": &m.Name, "target": &m.Target, "op": &m.Op} {
		_ = json.Unmarshal(raw[key], dst)
	}
	_ = json.Unmarshal(raw["enabled"], &m.Enabled)
	if v := raw["value"]; len(v) > 0 {
		m.Value = append(json.RawMessage(nil), v...)
	}
	return nil
}

// DisplayName — имя для списка и сообщений.
func (m Mixin) DisplayName() string {
	if m.Name != "" {
		return m.Name
	}
	return m.Summary()
}

// Summary — «цель → действие».
func (m Mixin) Summary() string { return targetText(m.Target) + " → " + m.Op }

func targetText(t string) string {
	if t == "" {
		return "(root)"
	}
	return t
}

// SameBody — та же цель, действие и значение: при импорте это тот же миксин.
func (m Mixin) SameBody(o Mixin) bool {
	if m.Target != o.Target || m.Op != o.Op {
		return false
	}
	a, errA := decode(m.Value)
	b, errB := decode(o.Value)
	return errA == nil && errB == nil && equal(a, b)
}

// Validate проверяет запись без конфига: синтаксис пути, действие, значение.
// Совпадение проверяет только сборка: цель может добавить другой миксин.
func (m Mixin) Validate() error {
	if _, err := ParsePath(m.Target); err != nil {
		return fmt.Errorf("target: syntax: %s", err.Message)
	}
	known := false
	for _, op := range Ops {
		known = known || op == m.Op
	}
	if !known {
		return fmt.Errorf("op must be one of %s, got %q", strings.Join(Ops, "|"), m.Op)
	}
	v, err := decode(m.Value)
	if err != nil {
		return fmt.Errorf("value: %w", err)
	}
	if m.Op == OpRemove {
		if _, ok := removeKeys(v); v != true && !ok {
			return fmt.Errorf(reasonRemoveValue)
		}
	}
	return nil
}

// ParseValue — значение из поля формы: JSON, комментарии и висячие запятые
// допустимы.
func ParseValue(text string) (json.RawMessage, error) {
	data := jsonc.ToJSON([]byte(text))
	v, err := decode(dropTrailingCommas(data))
	if err != nil {
		return nil, err
	}
	return compact(v), nil
}

// dropTrailingCommas убирает запятую перед закрывающей скобкой вне строк.
func dropTrailingCommas(in []byte) []byte {
	out := make([]byte, 0, len(in))
	comma, inString := -1, false
	for i := 0; i < len(in); i++ {
		c := in[i]
		switch {
		case inString:
			if c == '\\' && i+1 < len(in) {
				out = append(out, c)
				i++
				c = in[i]
			} else if c == '"' {
				inString = false
			}
		case c == '"':
			inString, comma = true, -1
		case c == ',':
			comma = len(out)
		case c == '}' || c == ']':
			if comma >= 0 {
				out = append(out[:comma], out[comma+1:]...)
			}
			comma = -1
		case c != ' ' && c != '\t' && c != '\n' && c != '\r':
			comma = -1
		}
		out = append(out, c)
	}
	return out
}

// AnyEnabled — есть ли что применять.
func AnyEnabled(list []Mixin) bool {
	for i := range list {
		if list[i].Enabled {
			return true
		}
	}
	return false
}

// Clone — копия списка.
func Clone(list []Mixin) []Mixin {
	if list == nil {
		return nil
	}
	out := append([]Mixin{}, list...)
	for i := range out {
		out[i].Value = append(json.RawMessage(nil), out[i].Value...)
	}
	return out
}
