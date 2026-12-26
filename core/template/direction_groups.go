// Package template: direction_groups.go — секция `group_templates` шаблона
// (SPEC 104).
//
// Во что материализуется Направление — описывает ШАБЛОН, а не код: и
// лаунчер, и LxBox читают одно описание, поэтому одинаково настроенные
// направления дают одинаковые группы на обеих платформах.
//
// Исторические имена ключей (`channel`, `magic_nodes`) сохранены: язык
// шаблона общий с LxBox (contract/docs/TEMPLATE_LANG.md §8.4), и
// переименование ключа сломало бы чужие шаблоны ради косметики.
package template

import (
	"encoding/json"
	"strings"
)

// DirectionGroupTemplates — секция `group_templates`.
type DirectionGroupTemplates struct {
	// MagicNodes — служебные опции, которые направление может включить в
	// селектор: auto (парная urltest-группа), direct, block.
	MagicNodes map[string]MagicNode `json:"magic_nodes,omitempty"`

	// Direction — описание группы самого направления (обычно selector).
	// Ключ в JSON исторический — `channel`.
	Direction DirectionGroupSpec `json:"channel"`

	// Auto — описание парной urltest-группы.
	Auto DirectionGroupSpec `json:"auto"`
}

// MagicNode — служебная опция селектора.
type MagicNode struct {
	Title string `json:"title,omitempty"`
	// Source: "generate" — тег строится по шаблону Tpl; "preset" — берётся
	// готовый Tag.
	Source string `json:"source,omitempty"`
	Tag    string `json:"tag,omitempty"`
	Tpl    string `json:"tpl,omitempty"`
}

// ResolveTag возвращает тег опции для направления с данным тегом.
func (m MagicNode) ResolveTag(parentTag string) string {
	switch m.Source {
	case "generate":
		if m.Tpl == "" {
			return ""
		}
		return strings.ReplaceAll(m.Tpl, "{parent_tag}", parentTag)
	default:
		return m.Tag
	}
}

// DirectionGroupSpec — описание группы (selector или urltest).
type DirectionGroupSpec struct {
	Type string `json:"type,omitempty"`
	// Include — какие служебные опции входят в группу по умолчанию.
	Include []string `json:"include,omitempty"`
	// Options — поля группы как они уедут в конфиг. Значения могут быть
	// ссылками на переменные шаблона ("@urltest_url"): подстановка — задача
	// движка шаблонов, и делать её здесь значило бы завести её вторую
	// реализацию.
	Options map[string]json.RawMessage `json:"options,omitempty"`
}

// DirectionGroups читает секцию `group_templates`.
//
// Отсутствие секции — не ошибка: шаблон без неё просто не даёт умолчаний, и
// направления собираются из того, что задал пользователь.
func (td *TemplateData) DirectionGroups() (DirectionGroupTemplates, bool) {
	var out DirectionGroupTemplates
	if td == nil || len(td.RawTemplate) == 0 {
		return out, false
	}
	var probe struct {
		GroupTemplates *DirectionGroupTemplates `json:"group_templates"`
	}
	if err := json.Unmarshal(td.RawTemplate, &probe); err != nil || probe.GroupTemplates == nil {
		return out, false
	}
	return *probe.GroupTemplates, true
}

// DirectionTwinOptions — опции парной urltest-группы как
// map[string]interface{}, пригодный для передачи в генератор.
//
// Отдельный метод, потому что зовущая сторона (core/config) о шаблонных
// типах не знает: ей нужен готовый словарь, а не структура.
func (td *TemplateData) DirectionTwinOptions() map[string]interface{} {
	groups, ok := td.DirectionGroups()
	if !ok || len(groups.Auto.Options) == 0 {
		return nil
	}
	out := make(map[string]interface{}, len(groups.Auto.Options))
	for k, raw := range groups.Auto.Options {
		var v interface{}
		if err := json.Unmarshal(raw, &v); err != nil {
			continue
		}
		out[k] = v
	}
	return out
}

// DirectionMagicTag возвращает тег служебной опции (direct/block/auto).
//
// Имена не универсальны — в лаунчере это `direct-out` и `block-out`, — и
// зашивать их в код значило бы сломать чужой шаблон.
func (td *TemplateData) DirectionMagicTag(name, parentTag string) string {
	groups, ok := td.DirectionGroups()
	if !ok {
		return ""
	}
	node, ok := groups.MagicNodes[name]
	if !ok {
		return ""
	}
	return node.ResolveTag(parentTag)
}

// DefaultDirectionBlockTag — тег блокировки, когда шаблон его не называет.
const DefaultDirectionBlockTag = "block-out"

// DirectionBlockTag — тег блокировки, который Направление предлагает опцией:
// `magic_nodes.block` шаблона, иначе DefaultDirectionBlockTag. nil-safe.
//
// Один ответ на форму Направления и на экспорт бэкапа: признак
// `include_block` в файле обязан стоять ровно тогда, когда форма показывает
// галку блокировки, — иначе шаблон с другим именем тега терял бы опцию на
// переносе (она уезжала бы в `include` чужим тегом).
func (td *TemplateData) DirectionBlockTag() string {
	if tag := td.DirectionMagicTag("block", ""); tag != "" {
		return tag
	}
	return DefaultDirectionBlockTag
}

// DefaultDirectionDirectTag — тег прямого выхода, когда шаблон его не называет.
const DefaultDirectionDirectTag = "direct-out"

// DirectionDirectTag — тег прямого выхода: `magic_nodes.direct` шаблона, иначе
// DefaultDirectionDirectTag. nil-safe.
func (td *TemplateData) DirectionDirectTag() string {
	if tag := td.DirectionMagicTag("direct", ""); tag != "" {
		return tag
	}
	return DefaultDirectionDirectTag
}

// SystemTerminals — прямые и блокирующие выходы шаблона: тег → "direct" или "block".
// nil-safe; без шаблона — теги по умолчанию.
func (td *TemplateData) SystemTerminals() map[string]string {
	out := map[string]string{DefaultDirectionDirectTag: "direct", DefaultDirectionBlockTag: "block"}
	if td == nil {
		return out
	}
	if tag := td.DirectionMagicTag("direct", ""); tag != "" {
		out[tag] = "direct"
	}
	out[td.DirectionBlockTag()] = "block"
	var items []struct {
		Tag  string `json:"tag"`
		Type string `json:"type"`
	}
	if json.Unmarshal(td.Config["outbounds"], &items) == nil {
		for _, it := range items {
			if it.Type == "direct" || it.Type == "block" {
				out[strings.TrimSpace(it.Tag)] = it.Type
			}
		}
	}
	return out
}

// SystemOutboundTags — теги, которые объявляет САМ шаблон, а не пользователь:
// outbound'ы и endpoint'ы секций `config.outbounds` / `config.endpoints`
// (у лаунчера — `direct-out` и `block-out`) плюс служебные опции
// `magic_nodes.direct` и `magic_nodes.block`. nil-safe; порядок — порядок
// объявления, без повторов.
//
// Это системная часть объявленных корневых имён (NODE_LINK.md §8): вместе с
// тегами Направлений, их `-auto` и тегами свёрток она перечисляет всё, что
// законно стоит опцией Направления и целью ссылки без узла за ним. Узлом ни
// один из этих тегов не является.
func (td *TemplateData) SystemOutboundTags() []string {
	if td == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(tag string) {
		tag = strings.TrimSpace(tag)
		if tag == "" || seen[tag] {
			return
		}
		seen[tag] = true
		out = append(out, tag)
	}
	for _, section := range []string{"outbounds", "endpoints"} {
		raw, ok := td.Config[section]
		if !ok || len(raw) == 0 {
			continue
		}
		var items []struct {
			Tag string `json:"tag"`
		}
		if err := json.Unmarshal(raw, &items); err != nil {
			continue
		}
		for _, it := range items {
			add(it.Tag)
		}
	}
	add(td.DirectionMagicTag("direct", ""))
	add(td.DirectionMagicTag("block", ""))
	return out
}
