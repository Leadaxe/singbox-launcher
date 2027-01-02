package registry

// Загрузка: файлы реестра, секции, подстановка ссылок `ref`.

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"singbox-launcher/contract"
)

// protocolFiles — схемы протоколов реестра. Список явный: embed.FS читается
// и через ReadDir, но порядок обхода должен быть предсказуем, а появление
// нового файла — осознанным (линтер реестра держит тот же список).
var protocolFiles = []string{
	"anytls", "chain", "http", "hysteria", "hysteria2", "masque", "masque-client",
	"naive", "openconnect", "openvpn-client", "shadowsocks", "socks", "ssh", "tailscale",
	"trojan", "trusttunnel", "tuic", "vless", "vmess", "wireguard",
}

// Load читает реестр из вшитых файлов контракта и разрешает ссылки.
func Load() (*Registry, error) {
	subs := map[string]*section{}
	for _, name := range []string{"tls", "transports", "multiplex", "dialer"} {
		f, err := readFile(name + ".json")
		if err != nil {
			return nil, err
		}
		if f.Body == nil {
			return nil, fmt.Errorf("registry: %s.json: нет секции body", name)
		}
		markWildcards(f.Body.Fields)
		for _, v := range f.Body.Variants {
			// Wildcard внутри полей варианта (headers у ws/httpupgrade,
			// контракт 1.1.123) помечается так же, как в обычной секции.
			if v != nil {
				markWildcards(v.Fields)
			}
		}
		subs[name] = f.Body
		if f.Common != nil {
			markWildcards(f.Common.Fields)
			subs[name+".common"] = f.Common
		}
	}

	reg := &Registry{
		bodies:        make(map[string]*BodySchema, len(protocolFiles)),
		warnings:      map[string]*WarningEntry{},
		limits:        map[string]Limit{},
		lists:         map[string][]string{},
		singboxTypes:  map[string]string{},
		internalTypes: map[string]bool{},
		schemeByType:  map[string]string{},
		kinds:         map[string]string{},
		sources:       map[string][]string{},
	}

	for _, name := range protocolFiles {
		f, err := readFile("protocols/" + name + ".json")
		if err != nil {
			return nil, err
		}
		if f.Body == nil {
			return nil, fmt.Errorf("registry: protocols/%s.json: нет секции body", name)
		}
		// Схема зовётся так, как объявлено ВНУТРИ файла, а не как назван
		// файл: shadowsocks.json несёт scheme "ss", и раздача по имени файла
		// оставляла бы половину лаунчера без правил (ss, socks5, wg, awg —
		// живые схемы парсеров). Алиасы ведут на ту же схему тела.
		scheme := strings.TrimSpace(schemeNameOf(f.Raw))
		if scheme == "" {
			scheme = name
		}
		body, err := resolveSection(scheme, f.Body, subs)
		if err != nil {
			return nil, err
		}
		reg.bodies[scheme] = body
		reg.schemes = append(reg.schemes, scheme)
		reg.kinds[scheme] = strings.TrimSpace(rawString(f.Raw, "kind"))
		reg.sources[scheme] = rawStringSlice(f.Raw, "sources")
		for _, t := range rawStringSlice(f.Raw, "internal_types") {
			reg.internalTypes[t] = true
		}
		sbType := strings.TrimSpace(rawString(f.Raw, "singbox_type"))
		if sbType != "" && !strings.Contains(sbType, "|") {
			reg.singboxTypes[scheme] = sbType
			reg.schemeByType[sbType] = scheme
		}
		// Имя файла и singbox_type тоже ведут на схему: реестр адресуют и по
		// схеме лаунчера ("ss"), и по типу ядра ("shadowsocks").
		aliases := append([]string{name, sbType}, rawStringSlice(f.Raw, "aliases")...)
		for _, alias := range aliases {
			alias = strings.TrimSpace(alias)
			if alias == "" || alias == scheme {
				continue
			}
			if _, taken := reg.bodies[alias]; taken {
				continue
			}
			reg.bodies[alias] = body
			reg.kinds[alias] = reg.kinds[scheme]
			reg.sources[alias] = reg.sources[scheme]
			if sbType != "" {
				reg.singboxTypes[alias] = sbType
			}
		}
	}

	if err := readJSON("warnings.json", &struct {
		Warnings *map[string]*WarningEntry `json:"warnings"`
	}{Warnings: &reg.warnings}); err != nil {
		return nil, err
	}
	if err := readJSON("limits.json", &struct {
		Limits *map[string]Limit `json:"limits"`
	}{Limits: &reg.limits}); err != nil {
		return nil, err
	}
	if err := readJSON("core_config.json", &struct {
		Fields *map[string]CoreConfigField `json:"fields"`
	}{Fields: &reg.coreConfig}); err != nil {
		return nil, err
	}
	var lists struct {
		Allowlists map[string]struct {
			Values []string `json:"values"`
			Note   string   `json:"note"`
		} `json:"allowlists"`
	}
	if err := readJSON("allowlists.json", &lists); err != nil {
		return nil, err
	}
	for name, l := range lists.Allowlists {
		reg.lists[name] = l.Values
	}
	if err := reg.loadRuleConditions(); err != nil {
		return nil, err
	}
	return reg, nil
}

func readFile(name string) (*file, error) {
	data, err := contract.ReadRegistry(name)
	if err != nil {
		return nil, fmt.Errorf("registry: %s: %w", name, err)
	}
	f := &file{}
	if err := json.Unmarshal(data, f); err != nil {
		return nil, fmt.Errorf("registry: %s: %w", name, err)
	}
	return f, nil
}

func readJSON(name string, dst interface{}) error {
	data, err := contract.ReadRegistry(name)
	if err != nil {
		return fmt.Errorf("registry: %s: %w", name, err)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("registry: %s: %w", name, err)
	}
	return nil
}

// inlineRule снимает и возвращает правило, записанное на имя inline-ссылки
// (`__dialer`): оно относится к каждому полю её суб-схемы.
func (s *Successor) inlineRule(name string) *SuccessorField {
	if s == nil || s.Fields[name] == nil {
		return nil
	}
	rule := s.Fields[name]
	delete(s.Fields, name)
	return rule
}

// resolveSection разрешает ссылки схемы протокола: `ref` подставляется
// содержимым суб-схемы, inline-ссылка (`__dialer`) вливается плоско в конец
// order, вариантная суб-схема (транспорты) едет как Variants.
func resolveSection(scheme string, sec *section, subs map[string]*section) (*BodySchema, error) {
	out := &BodySchema{
		Scheme:    scheme,
		Core:      sec.Core,
		Order:     make([]string, 0, len(sec.Order)),
		Fields:    make(map[string]*Field, len(sec.Fields)),
		Relations: sec.Relations,

		MinCore:           sec.MinCore,
		BuildTag:          sec.BuildTag,
		OnCoreUnsupported: sec.OnCoreUnsupported,
		OffInSubscription: sec.OffInSubscription,
		Levels:            sec.Levels,
		Form:              sec.Form,
		ExitCapableWhen:   sec.ExitCapableWhen,
		Successor:         sec.Successor,
		KeyBlocks:         sec.KeyBlocks,
	}
	markWildcards(sec.Fields)
	for _, name := range sec.Order {
		src := sec.Fields[name]
		if src == nil {
			return nil, fmt.Errorf("registry: %s: order упоминает %q, которого нет в fields", scheme, name)
		}
		if src.Wildcard {
			// Запись "*" — не поле: её позиция в order — слот эмиссии
			// сквозных ключей, сама запись едет как есть.
			out.Wildcard = true
			out.Order = append(out.Order, name)
			out.Fields[name] = src
			continue
		}
		if src.Type != "ref" {
			out.Order = append(out.Order, name)
			out.Fields[name] = src
			continue
		}
		sub := subs[sectionOfRef(src.Ref)]
		if sub == nil {
			return nil, fmt.Errorf("registry: %s.%s: неизвестный ref %q", scheme, name, src.Ref)
		}
		if src.Inline {
			// Поля суб-схемы вливаются в тело плоско, без обёртки.
			inherited := sec.Successor.inlineRule(name)
			for _, inner := range sub.Order {
				f := sub.Fields[inner]
				if f == nil || inner == WildcardKey {
					// "*" суб-схемы в тело протокола не вливается: wildcard
					// не наследуется и у каждого объекта свой.
					continue
				}
				if inherited != nil && sec.Successor.Fields[inner] == nil {
					sec.Successor.Fields[inner] = inherited
				}
				if _, dup := out.Fields[inner]; dup {
					continue
				}
				out.Order = append(out.Order, inner)
				out.Fields[inner] = f
			}
			continue
		}
		if sub.Variants == nil && len(sub.Fields) > 0 && strings.Contains(src.Ref, ".") {
			f := resolveNamedRef(name, src, sub)
			if f == nil {
				return nil, fmt.Errorf("registry: %s.%s: в суб-схеме %q нет подходящего поля", scheme, name, src.Ref)
			}
			out.Order = append(out.Order, name)
			out.Fields[name] = mergeRefAttrs(src, f)
			continue
		}
		resolved, err := refAsObject(src, sub)
		if err != nil {
			return nil, fmt.Errorf("registry: %s.%s: %w", scheme, name, err)
		}
		out.Order = append(out.Order, name)
		out.Fields[name] = resolved
	}
	return out, nil
}

// markWildcards помечает записи "*" во всех объектах поддерева (Fields и
// Items): по флагу обходы отличают wildcard от поля.
func markWildcards(fields map[string]*Field) {
	for name, f := range fields {
		if f == nil {
			continue
		}
		if name == WildcardKey {
			f.Wildcard = true
			continue
		}
		markWildcards(f.Fields)
		if f.Items != nil {
			markWildcards(f.Items.Fields)
		}
	}
}

// refAsObject превращает ссылку на суб-схему в поле-объект: обычная секция
// даёт order+fields, вариантная (транспорты) — Variants с дискриминатором.
func refAsObject(src *Field, sub *section) (*Field, error) {
	f := &Field{
		Type: "object",
		// Ref сохраняется: по нему документация узнаёт общую суб-схему и
		// отличает её от одноимённого объекта схемы (у openconnect tls свой).
		Ref:      src.Ref,
		Required: src.Required,
		Code:     src.Code,
		DescEn:   src.DescEn,
		DescRu:   src.DescRu,
		Impl:     src.Impl,
		// `form` ref-поля подключает секцию к форме схемы (контракт
		// 1.1.123): без него поля общей секции в форму схемы не входят.
		Form: src.Form,
		// Условие «секции нет» объявлено один раз, у самой суб-схемы, и
		// переезжает в каждое поле, которое её подключает: tls:{enabled:false}
		// значит «TLS не задан» у любой схемы, а не у той, где не забыли
		// переписать атрибут.
		AbsentWhen: sub.AbsentWhen,
	}
	if len(sub.Variants) == 0 {
		f.Order = sub.Order
		f.Fields = sub.Fields
		return f, nil
	}
	if sub.Discriminator == "" {
		return nil, fmt.Errorf("вариантная суб-схема без discriminator")
	}
	f.Discriminator = sub.Discriminator
	f.Variants = make(map[string]*Field, len(sub.Variants))
	for name, v := range sub.Variants {
		f.Variants[name] = &Field{Type: "object", Order: v.Order, Fields: v.Fields}
	}
	for _, name := range sub.Values {
		if f.Variants[name] != nil {
			f.VariantValues = append(f.VariantValues, name)
		}
	}
	if src.Form != nil {
		f.DiscriminatorField = discriminatorField(f.VariantValues, src.Form)
	}
	return f, nil
}

// discriminatorField — поле-дискриминатор формы: enum из "" и вариантов
// без `exclude_variants` ref-поля, в блоке ref-поля.
func discriminatorField(values []string, form *FieldForm) *Field {
	excluded := make(map[string]bool, len(form.ExcludeVariants))
	for _, v := range form.ExcludeVariants {
		excluded[v] = true
	}
	vals := []interface{}{""}
	for _, v := range values {
		if !excluded[v] {
			vals = append(vals, v)
		}
	}
	return &Field{Type: "enum", Values: vals, Form: &FieldForm{Block: form.Block}}
}

// sectionOfRef — имя секции суб-схемы в ссылке. Ссылка бывает двух форм:
// "dialer.common" (поле берётся по собственному имени) и
// "dialer.common.network" (поле названо явно) — вторая форма нужна там, где
// имя поля у схемы своё (masque.network_list).
func sectionOfRef(ref string) string {
	parts := strings.Split(ref, ".")
	if len(parts) >= 3 {
		return strings.Join(parts[:2], ".")
	}
	return ref
}

// resolveNamedRef ищет в суб-схеме поле, на которое ссылается ref.
//
// Порядок: явное имя в ссылке ("dialer.common.network") → собственное имя
// поля → единственное поле суб-схемы с тем же desc_en. Последний шаг — мост
// для masque.network_list, где реестр называет поле иначе, чем суб-схема, а
// явной формы ссылки в контракте 1.1.0 ещё нет; совпадение ищется по данным
// (одинаковый desc_en), и неоднозначность считается ошибкой реестра.
func resolveNamedRef(name string, src *Field, sub *section) *Field {
	if parts := strings.Split(src.Ref, "."); len(parts) >= 3 {
		return sub.Fields[strings.Join(parts[2:], ".")]
	}
	if f := sub.Fields[name]; f != nil {
		return f
	}
	if src.DescEn == "" {
		return nil
	}
	var found *Field
	for _, inner := range sub.Order {
		f := sub.Fields[inner]
		if f == nil || f.DescEn != src.DescEn {
			continue
		}
		if found != nil {
			return nil // неоднозначно — реестр обязан назвать поле явно
		}
		found = f
	}
	return found
}

// mergeRefAttrs накладывает атрибуты ссылки на поле суб-схемы: ссылка может
// ужесточить обязательность (naive: tls required), но не подменяет правила.
func mergeRefAttrs(src, target *Field) *Field {
	if !src.Required && src.Code == "" && len(src.ForbiddenFor) == 0 && len(src.AllowedFor) == 0 && len(src.ForbiddenCodes) == 0 && src.Form == nil {
		return target
	}
	cp := *target
	if src.Form != nil {
		// Правила формы — у ref-поля схемы (контракт 1.1.123): server у
		// одной схемы обязателен в форме, у другой его в форме нет вовсе.
		cp.Form = src.Form
	}
	if src.Required {
		cp.Required = true
	}
	if src.Code != "" {
		cp.Code = src.Code
	}
	if len(src.ForbiddenFor) > 0 {
		cp.ForbiddenFor = src.ForbiddenFor
	}
	if len(src.ForbiddenCodes) > 0 {
		cp.ForbiddenCodes = src.ForbiddenCodes
	}
	if len(src.AllowedFor) > 0 {
		cp.AllowedFor = src.AllowedFor
	}
	return &cp
}

// schemeNameOf — имя схемы, объявленное в файле реестра.
func schemeNameOf(raw map[string]json.RawMessage) string {
	return rawString(raw, "scheme")
}

func rawString(raw map[string]json.RawMessage, key string) string {
	b, ok := raw[key]
	if !ok {
		return ""
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return ""
	}
	return s
}

func rawStringSlice(raw map[string]json.RawMessage, key string) []string {
	b, ok := raw[key]
	if !ok {
		return nil
	}
	var out []string
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	return out
}

func collapseRangeForms(order []string, fields map[string]*Field, m map[string]interface{}, tag string) {
	for _, name := range order {
		f := fields[name]
		v, ok := m[name]
		if f == nil || f.Wildcard || !ok {
			continue
		}
		if f.RangeForm != nil && f.RangeForm.BuildTag == tag && IsRangeValue(v) {
			lo, _, _ := strings.Cut(strings.TrimSpace(v.(string)), "-")
			if n, err := strconv.Atoi(strings.TrimSpace(lo)); err == nil && n > 0 {
				m[name] = n
			} else {
				delete(m, name)
			}
			continue
		}
		switch inner := v.(type) {
		case map[string]interface{}:
			if len(f.Fields) > 0 {
				collapseRangeForms(f.Order, f.Fields, inner, tag)
			}
		case []interface{}:
			if f.Items == nil || len(f.Items.Fields) == 0 {
				continue
			}
			for _, it := range inner {
				if im, ok := it.(map[string]interface{}); ok {
					collapseRangeForms(f.Items.Order, f.Items.Fields, im, tag)
				}
			}
		}
	}
}
