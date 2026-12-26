package main

import (
	"encoding/json"
	"strings"
)

// templateForm — special-форма, которую core/template.DisplayText берёт для
// текстов шаблона (displayTextForm).
const templateForm = "9"

// ScanTemplate считает ключами тексты, которые Конфигуратор показывает из
// шаблона: названия и пояснения разделов, переменных и вариантов выбора — в
// sections и в любом списке vars, пояснения правил библиотеки. Имена правил не
// переводятся: по ним на правило ссылаются.
func ScanTemplate(raw []byte, res *ScanResult) error {
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	use := func(v any) {
		s, _ := v.(string)
		if s = strings.TrimSpace(s); s == "" {
			return
		}
		u := res.Used[s]
		if u == nil {
			u = &Usage{}
			res.Used[s] = u
		}
		u.TFamily, u.Template = true, true
		u.Sites = append(u.Sites, templatePath)
	}
	if sections, ok := doc["sections"].([]any); ok {
		for _, x := range sections {
			if sec, ok := x.(map[string]any); ok {
				use(sec["name"])
				use(sec["description"])
			}
		}
	}
	if presets, ok := doc["presets"].([]any); ok {
		for _, x := range presets {
			if p, ok := x.(map[string]any); ok {
				use(p["description"])
			}
		}
	}
	var walk func(any)
	walk = func(node any) {
		switch n := node.(type) {
		case []any:
			for _, x := range n {
				walk(x)
			}
		case map[string]any:
			vars, _ := n["vars"].([]any)
			for _, x := range vars {
				v, ok := x.(map[string]any)
				if !ok {
					continue
				}
				use(v["title"])
				use(v["tooltip"])
				options, _ := v["options"].([]any)
				for _, o := range options {
					if opt, ok := o.(map[string]any); ok {
						use(opt["title"])
					}
				}
			}
			for _, x := range n {
				walk(x)
			}
		}
	}
	walk(doc)
	return nil
}
