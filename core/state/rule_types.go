// File rule_types.go — Rule, RuleKind, виды тела и конструкторы (SPEC 127,
// SPEC 188, state v9).
//
// # Одно пространство имён (SPEC 127 §2, contract/docs/ONE_NAMESPACE.md §1)
//
// Запись правила = метаданные приложения + `body` = правило sing-box КАК ЕСТЬ
// (простое или дерево `logical`); ссылки на наборы — ключ `refs` простого
// правила внутри тела (контракт 1.1.179, rule_tree.go):
//
//	{ "kind": "inline", "name": "4pda", "enabled": true, "num": 1000,
//	  "body": { "domain_suffix": ["4pda.to"], "outbound": "proxy-out" } }
//	{ "kind": "srs", "name": "…", "enabled": true, "num": 1010,
//	  "body": { "refs": ["https://…/a.srs"], "port": [443], "outbound": "proxy-out" } }
//	{ "kind": "preset", "ref": "block-ads", "enabled": true, "num": 960,
//	  "vars": { "outbound": "reject" } }
//
// До v8 тело было разобрано на части (`body{name,match,outbound}`,
// `body{name,srs_url,srs_urls,outbound}`, `body{vars}`), а номер звался
// `order_num`. Миграция по сырому документу — `migration_v7_to_v8.go`. До v9
// `refs` было полем записи; его переносит в тело NormalizeRuleRecord на
// каждом входе (чтение состояния, бэкап, Debug API).
//
// # Читатель один, писателей — пять
//
// Тело читает ТОЛЬКО DecodeBody (возвращает ВИД — PresetBody/InlineBody/
// SrsBody, собранный из полей записи и body); ссылки наборов — RuleRefs.
// Пишут тело ТОЛЬКО NewPresetRule / NewInlineRule / NewSrsRule / NewTreeRule /
// (*Rule).SetOutbound. Ручной
// `json.Marshal(state.XBody{…})` вне этого файла — ошибка: асимметрия
// «один читатель, дюжина писателей» уже дала два бага (srs-правило узла
// эмитило один набор из трёх; бэкап канонизировал URL в обход DecodeBody).
package state

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"strings"

	"singbox-launcher/internal/outboundutil"
)

// RuleKind — дискриминатор типа правила в state.rules[].
type RuleKind string

const (
	// RuleKindPreset — тонкая ссылка на template.presets[].
	// Тела нет: match-поля живут в template, свои значения переменных — в Vars.
	RuleKindPreset RuleKind = "preset"

	// RuleKindInline — user-defined inline rule.
	// Body: правило sing-box целиком (матчеры + outbound|action).
	RuleKindInline RuleKind = "inline"

	// RuleKindSrs — user-defined rule with rule sets: `refs` в дереве тела
	// (вид выводится из дерева, NormalizeRuleRecord); `rule_set` по ссылкам
	// вписывает сборка.
	RuleKindSrs RuleKind = "srs"
)

// Rule — единица в state.rules[].
//
// Сериализация (порядок полей = порядок ключей в файле):
//
//	{
//	  "kind":    "preset" | "inline" | "srs",
//	  "id":      "…",              // необязательные метаданные; лаунчер не генерирует, провозит
//	  "ref":     "<preset_id>",    // только preset
//	  "name":    "…",              // inline|srs; источник StableRuleID
//	  "enabled": true,
//	  "num":     1000,             // позиция на оси; nil = не размечено
//	  "refs":    ["https://…"],    // старая форма (до v9): читается, не пишется
//	  "vars":    {"outbound":"direct"}, // preset; у inline из частей — только outbound (1.1.216)
//	  "srs_mode": "remote", "update_interval_hours": 24, "download_detour": "…", // srs|preset, SPEC 185
//	  "body":    { … },            // inline|srs: правило sing-box как есть
//	  "dns":     { … }             // inline|srs: DNS-зеркало, RuleDNS
//	}
type Rule struct {
	// Kind — discriminator. Required.
	Kind RuleKind `json:"kind"`

	// ID — необязательные метаданные другой стороны (ONE_NAMESPACE §1).
	// Лаунчер его не генерирует и не читает — только провозит без потерь.
	ID string `json:"id,omitempty"`

	// Ref — ссылка на template.presets[].id. Required для kind=preset, иначе пуст.
	Ref string `json:"ref,omitempty"`

	// Name — отображаемое имя (inline|srs). Источник StableRuleID: строка та
	// же, что до v8 лежала в body.name.
	Name string `json:"name,omitempty"`

	// Enabled — общий toggle.
	Enabled bool `json:"enabled"`

	// Num — позиция на разреженной оси порядка (SPEC 106, D-051; до v8 —
	// `order_num`).
	//
	// Авторитетный источник приоритета правила: правила сортируются по
	// возрастанию Num, при равенстве сохраняется взаимный порядок в списке.
	// Позиция в самом слайсе `state.Rules[]` перестаёт быть приоритетом —
	// она лишь тай-брейк.
	//
	// nil = правило ещё не размечено: разметка происходит при первой же
	// загрузке (MarkRuleOrder), отдельного шага миграции нет.
	Num *int `json:"num,omitempty"`

	// Refs — СТАРАЯ форма (state v8, lx_backup 2): URL наборов полем записи.
	// Читается всеми входами и переносится в тело (`body.refs` простого
	// правила) NormalizeRuleRecord; после нормализации пуст и не пишется.
	// Поле остаётся в структуре ради чтения (и ключа записи бэкапа,
	// file_keys_10.go). Ссылки правила спрашивать только у RuleRefs.
	Refs []string `json:"refs,omitempty"`

	// Vars — значения переменных пресета (до v8 — body.vars). Только diff от
	// template-дефолтов: пустая карта = всё дефолтное.
	Vars map[string]string `json:"vars,omitempty"`

	// SrsMode, UpdateIntervalHours, DownloadDetour — настройки наборов правила
	// (srs|preset; SPEC 185, BACKUP.md таблица rules[]). Пустое значение = взять
	// общее (переменные шаблона srs_mode / srs_update_interval_hours /
	// srs_download_detour). Читать и писать — через RuleSetOptions /
	// SetRuleSetOptions.
	SrsMode             string `json:"srs_mode,omitempty"`
	UpdateIntervalHours *int   `json:"update_interval_hours,omitempty"`
	DownloadDetour      string `json:"download_detour,omitempty"`

	// Body — правило sing-box КАК ЕСТЬ (inline|srs); у preset тела нет.
	//
	// RawMessage, а не карта: порядок ключей тела в файле сохраняется
	// побайтно (SubstituteSelf работает по сырому JSON ради того же).
	Body json.RawMessage `json:"body,omitempty"`

	// DNS — DNS-зеркало правила (inline|srs; контракт 1.1.130, D-137,
	// TEMPLATE_LANG §6.11): зеркало и глушилку AAAA выводит сборка, в
	// dns.rules состояния они не пишутся. nil — опций нет.
	DNS *RuleDNS `json:"dns,omitempty"`
}

// RuleDNS — поле записи правила `dns`, форма LxBox (ключи camelCase —
// исключение контракта ради уже записанных данных, BACKUP.md таблица rules[]).
type RuleDNS struct {
	// Enabled — DNS-запросы под правило отвечает сервер ServerTag.
	Enabled bool `json:"enabled"`
	// ServerTag — тег DNS-сервера; хранится и при Enabled == false.
	ServerTag string `json:"serverTag"`
	// ForceIPv4 — AAAA-запросы под правило получают пустой ответ.
	ForceIPv4 bool `json:"forceIpv4,omitempty"`
	// BlockHTTPS — HTTPS/SVCB-запросы (тип 65/64) под правило получают
	// пустой ответ (контракт 1.1.173, TEMPLATE_LANG §6.11): клиент не узнаёт
	// ECH-конфиг и шлёт открытый SNI, по которому правило и срабатывает.
	// Эмитится у srs и у inline с доменным условием, независимо от
	// Enabled/ServerTag и в режиме Fixed IP.
	BlockHTTPS bool `json:"blockHttps,omitempty"`
	// FixedIPs — локальный ответ (контракт 1.1.139, TEMPLATE_LANG §6.11):
	// DNS-запросы под правило получают эти адреса, IPv4/IPv6 строками как
	// введены. Режим действует, когда хоть одна строка разбирается как IP
	// (FixedActive); тогда Enabled/ServerTag и ForceIPv4 не эмитятся, но
	// хранятся. Флага режима нет — пустой список и есть «выключено».
	FixedIPs []string `json:"fixedIps,omitempty"`
	// Strategy — IP version of the rule (SPEC 210): "" not set, otherwise
	// prefer_ipv4 / prefer_ipv6 / ipv4_only / ipv6_only. Lives in memory
	// next to the other DNS options; on disk and in a backup it is the
	// record field `resolve.strategy` (the L×Box form, see Rule.MarshalJSON).
	// A saved ForceIPv4 without it reads as ipv4_only (RuleIPStrategy).
	Strategy string `json:"-"`
}

// RuleResolve — record field `resolve` (L×Box form, contract 1.1.219): the
// IP version of the rule. Only `strategy` is read and written here; the
// other keys of the L×Box object are its own.
type RuleResolve struct {
	Strategy string `json:"strategy,omitempty"`
}

// RuleIPStrategies — the values of RuleDNS.Strategy besides "".
var RuleIPStrategies = []string{"ipv4_only", "ipv6_only", "prefer_ipv4", "prefer_ipv6"}

func validRuleIPStrategy(s string) bool {
	for _, v := range RuleIPStrategies {
		if v == s {
			return true
		}
	}
	return false
}

// RuleIPStrategy — the IP version of the rule: Strategy, or ipv4_only for a
// saved ForceIPv4 (the checkbox it replaced); "" — not set.
func RuleIPStrategy(d *RuleDNS) string {
	switch {
	case d == nil:
		return ""
	case d.Strategy != "":
		return d.Strategy
	case d.ForceIPv4:
		return "ipv4_only"
	}
	return ""
}

// ruleJSON — the on-disk form of Rule: its fields plus `resolve`.
type ruleJSON struct {
	rulePlain
	Resolve *RuleResolve `json:"resolve,omitempty"`
}

type rulePlain Rule

// MarshalJSON writes the IP version as `resolve.strategy`; ipv4_only also
// keeps `dns.forceIpv4`, so builds that only know the checkbox do the same.
func (r Rule) MarshalJSON() ([]byte, error) {
	out := ruleJSON{rulePlain: rulePlain(r)}
	if r.DNS != nil && r.DNS.Strategy != "" {
		d := *r.DNS
		out.Resolve = &RuleResolve{Strategy: d.Strategy}
		d.ForceIPv4 = d.Strategy == "ipv4_only"
		d.Strategy = ""
		out.DNS = CloneRuleDNS(&d)
	}
	return json.Marshal(out)
}

// UnmarshalJSON reads `resolve.strategy` into DNS.Strategy; an unknown
// value is dropped (the rule keeps its other options).
func (r *Rule) UnmarshalJSON(b []byte) error {
	var in ruleJSON
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	*r = Rule(in.rulePlain)
	if in.Resolve != nil && validRuleIPStrategy(in.Resolve.Strategy) {
		if r.DNS == nil {
			r.DNS = &RuleDNS{}
		}
		r.DNS.Strategy = in.Resolve.Strategy
	}
	return nil
}

// IsZero — ни одна опция не включена, тег и адреса пусты: объект можно не
// писать.
func (d *RuleDNS) IsZero() bool {
	return d == nil || (!d.Enabled && !d.ForceIPv4 && !d.BlockHTTPS && d.ServerTag == "" && len(d.FixedIPs) == 0 && d.Strategy == "")
}

// FixedAddrs — адреса локального ответа по семействам, в порядке записи;
// строки, не разбираемые как IP, пропускаются.
func (d *RuleDNS) FixedAddrs() (v4, v6 []string) {
	if d == nil {
		return nil, nil
	}
	for _, raw := range d.FixedIPs {
		s := strings.TrimSpace(raw)
		ip := net.ParseIP(s)
		switch {
		case ip == nil:
		case ip.To4() != nil:
			v4 = append(v4, s)
		default:
			v6 = append(v6, s)
		}
	}
	return v4, v6
}

// FixedActive — режим локального ответа действует: хоть один адрес.
func (d *RuleDNS) FixedActive() bool {
	v4, v6 := d.FixedAddrs()
	return len(v4) > 0 || len(v6) > 0
}

// CloneRuleDNS — копия поля; пустое (IsZero) даёт nil.
func CloneRuleDNS(d *RuleDNS) *RuleDNS {
	if d.IsZero() {
		return nil
	}
	v := *d
	v.FixedIPs = append([]string(nil), d.FixedIPs...)
	return &v
}

// PresetBody — ВИД записи kind=preset.
//
// Vars хранит ТОЛЬКО diff от template-default'ов. Пустой map = всё дефолтное.
// Bump'нули template → юзер автоматически получает новые дефолты для var'ов
// которые он не трогал.
type PresetBody struct {
	Vars map[string]string `json:"vars"`
}

// InlineBody — ВИД записи kind=inline.
type InlineBody struct {
	// Name — отображаемое имя в UI (поле записи Rule.Name).
	Name string `json:"name"`

	// Match — тело БЕЗ цели: outbound/action/method сняты.
	Match map[string]interface{} `json:"match"`

	// Outbound — outbound tag или зарезервированный литерал "reject" / "drop",
	// вычисленный из тела: action=reject → "reject", +method=drop → "drop".
	Outbound string `json:"outbound"`
}

// SrsBody — ВИД записи kind=srs.
//
// Одно правило может ссылаться на НЕСКОЛЬКО наборов (диалог правила принимает
// список URL, sing-box принимает `rule_set: [..]`). Refs — все ссылки дерева
// тела (RuleRefs: обход pre-order, без повторов); URLs() оставлен алиасом ради
// читателей, написанных до v8.
type SrsBody struct {
	Name     string   `json:"name"`
	Refs     []string `json:"refs"`
	Outbound string   `json:"outbound"` // tag | "reject" | "drop"
}

// URLs — все URL наборов правила в порядке ввода (минимум один у валидной записи).
func (b *SrsBody) URLs() []string {
	if b == nil {
		return nil
	}
	return b.Refs
}

// ── Конструкторы: единственные писатели Body ───────────────────────

// NewPresetRule — запись пресета. Тела нет, переменные — полем записи.
func NewPresetRule(ref string, vars map[string]string) Rule {
	out := Rule{Kind: RuleKindPreset, Ref: ref}
	if len(vars) > 0 {
		cp := make(map[string]string, len(vars))
		for k, v := range vars {
			cp[k] = v
		}
		out.Vars = cp
	}
	return out
}

// NewInlineRule — inline-правило: body = match ∪ цель.
//
// Ключи карты сериализуются json.Marshal'ом (сортировка по алфавиту) — это
// норма для НОВЫХ записей; порядок ключей существующих правил сохраняет
// миграция, которая берёт байты match как есть.
func NewInlineRule(name string, match map[string]interface{}, outbound string) Rule {
	return Rule{Kind: RuleKindInline, Name: name, Body: marshalRuleBody(match, outbound)}
}

// NewTreeRule — правило из тела-дерева (простого или `logical`) и цели: вид
// выводится из дерева (есть `refs` — srs, нет — inline). Ключи — по алфавиту,
// как у NewInlineRule.
func NewTreeRule(name string, body map[string]interface{}, outbound string) Rule {
	r := Rule{Kind: RuleKindInline, Name: name, Body: marshalRuleBody(body, outbound)}
	if len(BodyRefs(body)) > 0 {
		r.Kind = RuleKindSrs
	}
	return r
}

// marshalRuleBody — тело = match без целевых ключей ∪ цель.
func marshalRuleBody(match map[string]interface{}, outbound string) json.RawMessage {
	body := make(map[string]interface{}, len(match)+2)
	for k, v := range match {
		if isTargetKey(k, match) {
			continue
		}
		body[k] = v
	}
	outboundutil.ApplyOutboundToRule(body, outbound)
	raw, err := json.Marshal(body)
	if err != nil {
		raw = json.RawMessage(`{}`)
	}
	return raw
}

// NewSrsRule — srs-правило: body = `refs` (дедуп с сохранением порядка,
// пустые выброшены) первым ключом и цель (форма 1.1.179).
func NewSrsRule(name string, refs []string, outbound string) Rule {
	r := Rule{Kind: RuleKindSrs, Name: name, Body: json.RawMessage(`{}`)}
	if list := dedupNonEmpty(refs); len(list) > 0 {
		refsJSON, err := json.Marshal(list)
		if err == nil {
			r.Body = json.RawMessage(`{"` + ruleKeyRefs + `":` + string(refsJSON) + `}`)
		}
	}
	if err := r.SetOutbound(outbound); err != nil {
		r.Body = json.RawMessage(`{}`)
	}
	return r
}

// SetOutbound переписывает цель в теле правила, не трогая остальные ключи и
// их порядок (нужен applyRenames и редактору UI).
//
// Работа по сырому JSON, а не через карту: пересортировка ключей матчеров
// сделала бы файл другим на ровном месте, а golden — красным.
func (r *Rule) SetOutbound(outbound string) error {
	if r == nil {
		return fmt.Errorf("state: SetOutbound on nil rule")
	}
	switch r.Kind {
	case RuleKindInline, RuleKindSrs:
	default:
		return fmt.Errorf("state: rule kind=%q has no outbound", string(r.Kind))
	}
	body := r.Body
	if len(bytes.TrimSpace(body)) == 0 {
		body = json.RawMessage(`{}`)
	}
	var keys []string
	var vals map[string]json.RawMessage
	var err error
	if keys, vals, err = decodeObjectOrdered(body); err != nil {
		return fmt.Errorf("state: rule body: %w", err)
	}

	// Целевые ключи снимаем, остальные оставляем на местах: самостоятельный
	// `action` (не `reject`) — эффект правила, а не цель, и переживает смену
	// цели вместе с матчерами.
	bodyMap, _ := decodeRuleBodyMap(body)
	kept := keys[:0]
	for _, k := range keys {
		if isTargetKey(k, bodyMap) {
			continue
		}
		kept = append(kept, k)
	}
	target := map[string]interface{}{}
	outboundutil.ApplyOutboundToRule(target, outbound)

	var buf bytes.Buffer
	buf.WriteByte('{')
	first := true
	writeKV := func(k string, raw json.RawMessage) {
		if !first {
			buf.WriteByte(',')
		}
		first = false
		kb, _ := json.Marshal(k)
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(raw)
	}
	for _, k := range kept {
		writeKV(k, vals[k])
	}
	// Цель дописывается в конец в фиксированном порядке ApplyOutboundToRule.
	for _, k := range []string{"outbound", "action", "method"} {
		v, ok := target[k]
		if !ok {
			continue
		}
		vb, err := json.Marshal(v)
		if err != nil {
			return err
		}
		writeKV(k, vb)
	}
	buf.WriteByte('}')
	r.Body = json.RawMessage(buf.Bytes())
	return nil
}

// decodeObjectOrdered — ключи JSON-объекта в порядке их появления плюс сырые
// значения. Нужен всюду, где порядок ключей тела обязан пережить правку.
func decodeObjectOrdered(raw json.RawMessage) ([]string, map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, nil, fmt.Errorf("expected an object")
	}
	var keys []string
	vals := map[string]json.RawMessage{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		key, ok := kt.(string)
		if !ok {
			return nil, nil, fmt.Errorf("expected an object key")
		}
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, nil, err
		}
		if _, seen := vals[key]; !seen {
			keys = append(keys, key)
		}
		vals[key] = val
	}
	if _, err := dec.Token(); err != nil {
		return nil, nil, err
	}
	return keys, vals, nil
}

// dedupNonEmpty снимает дубли и пустые строки, сохраняя порядок.
func dedupNonEmpty(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, u := range in {
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, u)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// outboundFromBody — цель правила в форме UI из тела sing-box:
// action=reject без method → "reject", action=reject+method=drop → "drop",
// иначе body.outbound (или "").
func outboundFromBody(body map[string]interface{}) string {
	if body == nil {
		return ""
	}
	if action, _ := body["action"].(string); action == "reject" {
		if method, _ := body["method"].(string); method == "drop" {
			return "drop"
		}
		return "reject"
	}
	out, _ := body["outbound"].(string)
	return out
}

// isTargetKey — ключ тела принадлежит ЦЕЛИ правила, а не матчерам.
//
// `outbound` и `method` — всегда цель. `action` — цель ТОЛЬКО со значением
// `reject`: остальные значения (`sniff`, `hijack-dns`, `resolve`, `route`…) —
// самостоятельный эффект правила sing-box, который обязан доехать до
// config.json и пережить круг «состояние → бэкап → состояние». Снятие такого
// `action` вместе с целью превращало рабочее правило в матчер без эффекта.
func isTargetKey(key string, body map[string]interface{}) bool {
	switch key {
	case "outbound", "method":
		return true
	case "action":
		action, _ := body["action"].(string)
		return action == "reject"
	}
	return false
}

// DecodeBody — единственный читатель тела: возвращает ВИД записи, собранный
// из полей записи и body. Один из {*PresetBody, *InlineBody, *SrsBody,
// *PartsBody}; *PartsBody — inline с телом-массивом (правило из нескольких
// частей, контракт 1.1.215, rule_parts.go).
//
// Валидация по kind:
//
//	preset → r.Ref required
//	inline → r.Ref empty, r.Name required
//	srs    → r.Ref empty, r.Name required, хотя бы одна ссылка (RuleRefs)
//
// Ошибки:
//   - kind=preset без ref → semantic error
//   - kind=inline/srs с ref / без name (srs ещё без refs) → semantic error
//   - kind unknown → error
//   - JSON unmarshal failed → error
func (r *Rule) DecodeBody() (interface{}, error) {
	switch r.Kind {
	case RuleKindPreset:
		if r.Ref == "" {
			return nil, fmt.Errorf("rule kind=preset requires ref")
		}
		vars := make(map[string]string, len(r.Vars))
		for k, v := range r.Vars {
			vars[k] = v
		}
		return &PresetBody{Vars: vars}, nil

	case RuleKindInline:
		if r.Ref != "" {
			return nil, fmt.Errorf("rule kind=inline must not have ref")
		}
		if r.Name == "" {
			return nil, fmt.Errorf("rule kind=inline requires name")
		}
		if RuleBodyIsArray(r.Body) {
			parts, ok := r.RuleParts()
			if !ok || len(parts) == 0 {
				return nil, fmt.Errorf("decode inline body: rule parts must be a non-empty array of JSON objects")
			}
			return &PartsBody{Name: r.Name, Parts: parts, Out: r.PartsOut()}, nil
		}
		body, err := decodeRuleBodyMap(r.Body)
		if err != nil {
			return nil, fmt.Errorf("decode inline body: %w", err)
		}
		match := make(map[string]interface{}, len(body))
		for k, v := range body {
			if isTargetKey(k, body) {
				continue
			}
			match[k] = v
		}
		return &InlineBody{Name: r.Name, Match: match, Outbound: outboundFromBody(body)}, nil

	case RuleKindSrs:
		if r.Ref != "" {
			return nil, fmt.Errorf("rule kind=srs must not have ref")
		}
		if r.Name == "" {
			return nil, fmt.Errorf("rule kind=srs requires name")
		}
		refs := RuleRefs(*r)
		if len(refs) == 0 {
			return nil, fmt.Errorf("rule kind=srs requires refs")
		}
		body, err := decodeRuleBodyMap(r.Body)
		if err != nil {
			return nil, fmt.Errorf("decode srs body: %w", err)
		}
		return &SrsBody{Name: r.Name, Refs: refs, Outbound: outboundFromBody(body)}, nil

	default:
		return nil, fmt.Errorf("unknown rule kind: %q", r.Kind)
	}
}

// BodyMap — тело правила картой: правило sing-box КАК ЕСТЬ, вместе с целью
// (`outbound` | `action`[+`method`]). Нужен сборке и UI там, где тело едет в
// конфиг целиком и разбирать его на матчеры и цель незачем.
//
// Возвращается копия: карта разбирается из сырых байтов на каждый вызов,
// поэтому мутировать её безопасно. Пустое тело — пустая карта.
func (r *Rule) BodyMap() (map[string]interface{}, error) {
	if r == nil {
		return map[string]interface{}{}, nil
	}
	return decodeRuleBodyMap(r.Body)
}

// errRuleBodyParts — тело записи — массив частей, картой его не прочитать.
var errRuleBodyParts = fmt.Errorf("rule body holds several core rules")

// decodeRuleBodyMap — тело правила картой; пустое тело — пустая карта.
// Тело-массив (правило из частей) картой не читается — ошибка: читатель,
// которому нужны части, спрашивает RuleParts.
func decodeRuleBodyMap(raw json.RawMessage) (map[string]interface{}, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return map[string]interface{}{}, nil
	}
	if RuleBodyIsArray(raw) {
		return nil, errRuleBodyParts
	}
	var out map[string]interface{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]interface{}{}
	}
	return out, nil
}
