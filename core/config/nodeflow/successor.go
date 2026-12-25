package nodeflow

import (
	"bytes"
	"encoding/json"
	"net/netip"
	"net/url"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"singbox-launcher/core/config/registry"
)

// Новая форма узла (`successor` тела протокола, контракт 1.1.253): другой тип
// и другая секция конфига для ядра не младше порога. Запись пользователя
// остаётся старой, форму меняет последний шаг сборки. Узел, который таблицей
// не выразить, в конфиг такого ядра не попадает: старого типа оно не знает и
// отвергло бы конфиг целиком. Его снимает узловой гейт (NodeCoreRefusal) до
// сборки групп и ссылок, а здесь — последний рубеж.

// SuccessorDrop — узел, не попавший в конфиг.
type SuccessorDrop struct{ Tag, Reason string }

// SuccessorNote — поле, которого у новой формы нет: узел переведён без него.
// Code — код реестра.
type SuccessorNote struct{ Tag, Path, Code string }

// PromoteNodes переводит узлы в новую форму под ядро версии version.
//
// keep — записи, оставшиеся в своей секции, moved — переведённые, для
// endpoints[], dropped — снятые, с причиной, notes — поля, без которых узел
// переведён. Общий срок, который новая форма
// берёт только из конфига, дописывается в root; endpoints — узлы, которые уже
// стоят в endpoints[], их этот срок тоже коснулся бы. Версия младше порога или
// неизвестна — ничего не меняется.
func PromoteNodes(root map[string]json.RawMessage, outbounds, endpoints []json.RawMessage, version string) (keep, moved []json.RawMessage, dropped []SuccessorDrop, notes []SuccessorNote) {
	version = strings.TrimSpace(version)
	reg, err := registry.Get()
	if err != nil || version == "" {
		return outbounds, nil, nil, nil
	}
	bodies := make([]map[string]interface{}, len(outbounds))
	rules := make([]*registry.Successor, len(outbounds))
	news := make([]json.RawMessage, len(outbounds))
	reasons := make([]string, len(outbounds))
	groups := map[*registry.Successor][]int{}
	for i, raw := range outbounds {
		var probe struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &probe) != nil {
			continue
		}
		scheme, ok := reg.NodeSchemeForSingboxType(probe.Type)
		if !ok {
			continue
		}
		schema, ok := reg.Body(scheme)
		if !ok || schema.Successor == nil || schema.Successor.Kind != "endpoint" ||
			!CoreAtLeast(version, schema.Successor.MinCore) {
			continue
		}
		body, ok := decodeObject(raw)
		if !ok {
			continue
		}
		s := schema.Successor
		bodies[i], rules[i] = body, s
		out, lost, reason := promote(s, body)
		if reason == "" {
			if news[i], err = json.Marshal(out); err != nil {
				reason = "not encoded"
			}
		}
		if reason == "" {
			tag, _ := body["tag"].(string)
			for _, n := range lost {
				n.Tag = tag
				notes = append(notes, n)
			}
		}
		reasons[i] = reason
		groups[s] = append(groups[s], i)
	}
	if len(groups) == 0 {
		return outbounds, nil, nil, nil
	}

	for s, idx := range groups {
		from, path := configRule(s)
		if path == "" {
			continue
		}
		list := make([]map[string]interface{}, 0, len(idx))
		for _, i := range idx {
			if reasons[i] == "" { // снятый узел на общий срок не влияет
				list = append(list, bodies[i])
			}
		}
		if hasType(outbounds, s.Type) || hasType(endpoints, s.Type) || hasType(rawList(root["endpoints"]), s.Type) {
			// Узел, вписанный сразу в новой форме, своего срока не имеет:
			// срок, выведенный из чужих узлов, усыпил бы и его.
			list = nil
		}
		shareDuration(root, path, from, list)
	}

	for i, raw := range outbounds {
		if rules[i] == nil {
			keep = append(keep, raw)
			continue
		}
		if reasons[i] == "" {
			moved = append(moved, news[i])
			continue
		}
		tag, _ := bodies[i]["tag"].(string)
		dropped = append(dropped, SuccessorDrop{Tag: tag, Reason: reasons[i]})
	}
	return keep, moved, dropped, notes
}

// successorRefusal — почему узел не попадёт в конфиг ядра версии version: оно
// знает только новую форму, а таблицей узел не выразить. nil — попадёт.
func successorRefusal(s *registry.Successor, body map[string]interface{}, version string) *CoreRefusal {
	version = strings.TrimSpace(version)
	if s == nil || version == "" || !dropsNode(s.OnUnsupported) || !CoreAtLeast(version, s.MinCore) {
		return nil
	}
	_, _, reason := promote(s, body)
	if reason == "" {
		return nil
	}
	return &CoreRefusal{Code: s.OnUnsupported.Code, Reason: "sing-box core " + version + ": " + reason}
}

// NewFormRefusal — почему узел новой формы, который в старую не вернуть, не по силам
// ядру: оно младше самой формы (или неизвестно) либо поля с `on_core_unsupported`.
// nil — по силам или узел не новой формы.
func NewFormRefusal(body map[string]interface{}, core CoreInfo) *CoreRefusal {
	reg, err := registry.Get()
	if err != nil || body == nil {
		return nil
	}
	t, _ := body["type"].(string)
	for _, scheme := range reg.Schemes() {
		schema, ok := reg.Body(scheme)
		if !ok || schema.Successor == nil || schema.Successor.Type != t {
			continue
		}
		s := schema.Successor
		if v := strings.TrimSpace(core.Version); v == "" || !CoreAtLeast(v, s.MinCore) {
			return &CoreRefusal{Reason: t + " needs sing-box core " + s.MinCore + " or newer"}
		}
		for path, rule := range s.Fields {
			f := schema.Fields[path]
			if f == nil || !dropsNode(f.OnCoreUnsupported) || !reflect.DeepEqual(rule, &registry.SuccessorField{}) {
				continue // судятся поля, которые переходят под тем же именем
			}
			if _, set := body[path]; !set {
				continue
			}
			if reason := core.unmet(f.BuildTag, f.MinCore, t+"."+path); reason != "" {
				return &CoreRefusal{Code: f.OnCoreUnsupported.Code, Path: path, Reason: reason}
			}
		}
		return PairRefusal(scheme, body, core)
	}
	return nil
}

// DemoteNodes возвращает переведённые узлы готового конфига в старую форму,
// если ядро версии version новой не знает или версия неизвестна; true —
// конфиг изменён. Узел, который таблицей не выразить, остаётся как есть.
func DemoteNodes(root map[string]json.RawMessage, version string) bool {
	version = strings.TrimSpace(version)
	reg, err := registry.Get()
	if err != nil {
		return false
	}
	byType := map[string]*registry.Successor{}
	oldType := map[string]string{}
	for _, scheme := range reg.Schemes() {
		schema, ok := reg.Body(scheme)
		if !ok || schema.Successor == nil || schema.Successor.Kind != "endpoint" ||
			(version != "" && CoreAtLeast(version, schema.Successor.MinCore)) {
			continue
		}
		byType[schema.Successor.Type] = schema.Successor
		oldType[schema.Successor.Type] = reg.SingboxType(scheme)
	}
	var endpoints, outbounds []json.RawMessage
	if len(byType) == 0 || json.Unmarshal(root["endpoints"], &endpoints) != nil {
		return false
	}
	if raw := root["outbounds"]; len(raw) > 0 && json.Unmarshal(raw, &outbounds) != nil {
		return false
	}
	left := make([]json.RawMessage, 0, len(endpoints))
	for _, raw := range endpoints {
		if body, ok := decodeObject(raw); ok {
			t, _ := body["type"].(string)
			if s := byType[t]; s != nil {
				if out, ok := demote(s, body); ok {
					out["type"] = oldType[t]
					if enc, err := json.Marshal(out); err == nil {
						outbounds = append(outbounds, enc)
						continue
					}
				}
			}
		}
		left = append(left, raw)
	}
	if len(left) == len(endpoints) {
		return false
	}
	encLeft, err := json.Marshal(left)
	if err != nil {
		return false
	}
	encOut, err := json.Marshal(outbounds)
	if err != nil {
		return false
	}
	root["endpoints"], root["outbounds"] = encLeft, encOut
	return true
}

// DemoteNode — старая форма одного узла, записанного в новой: для ссылки и
// прочего, что реестр выражает только старой формой. false — узел не в новой
// форме или таблицей его не выразить.
func DemoteNode(body map[string]interface{}) (map[string]interface{}, bool) {
	reg, err := registry.Get()
	if err != nil || body == nil {
		return nil, false
	}
	t, _ := body["type"].(string)
	for _, scheme := range reg.Schemes() {
		schema, ok := reg.Body(scheme)
		if !ok || schema.Successor == nil || schema.Successor.Type != t {
			continue
		}
		out, ok := demote(schema.Successor, body)
		if !ok {
			return nil, false
		}
		out["type"] = reg.SingboxType(scheme)
		return out, true
	}
	return nil, false
}

// SuccessorTypes — типы sing-box всех новых форм реестра.
func SuccessorTypes() []string {
	reg, err := registry.Get()
	if err != nil {
		return nil
	}
	var out []string
	for _, scheme := range reg.Schemes() {
		if schema, ok := reg.Body(scheme); ok && schema.Successor != nil {
			out = append(out, schema.Successor.Type)
		}
	}
	return out
}

// promote — новое тело, поля, которых в нём нет (с кодом), или причина, по
// которой узел таблицей не выразить.
func promote(s *registry.Successor, body map[string]interface{}) (map[string]interface{}, []SuccessorNote, string) {
	out := map[string]interface{}{"type": s.Type}
	if tag, ok := body["tag"]; ok {
		out["tag"] = tag
	}
	for path, rule := range s.Fields {
		// Незаданное поле — значение "" таблицы values.
		if _, set := lookupPath(body, strings.Split(path, ".")); !set {
			for to, val := range rule.Values[""] {
				putPath(out, to, val)
			}
		}
	}
	var notes []SuccessorNote
	for _, path := range leafPaths(s, body) {
		rule := s.Fields[path]
		if rule == nil {
			return nil, nil, "no counterpart for " + path
		}
		v, _ := lookupPath(body, strings.Split(path, "."))
		unset := valueKey(v) == "" || v == false
		drop := func() {
			if rule.Code != "" && !unset {
				notes = append(notes, SuccessorNote{Path: path, Code: rule.Code})
			}
		}
		name := path
		if rule.AliasOf != "" {
			// Прежнее имя поля: заданное основное сильнее, пустое — не задано.
			main, _ := lookupPath(body, strings.Split(rule.AliasOf, "."))
			if unset || (valueKey(main) != "" && main != false) {
				continue
			}
			name = rule.AliasOf
			if rule = s.Fields[name]; rule == nil {
				return nil, nil, "no counterpart for " + path
			}
		}
		if u := rule.Unless; u != nil {
			if cur, _ := lookupPath(body, strings.Split(u.Path, ".")); valueKey(cur) == u.Value {
				switch {
				case u.Action == "drop":
					drop()
					continue
				case unset:
					continue
				case u.Action == "keep":
					rule = &registry.SuccessorField{}
				default:
					return nil, nil, "no counterpart for " + path + " with " + u.Path + " " + u.Value
				}
			}
		}
		switch {
		case rule.Config != "":
		case rule.URI != nil:
			text, _ := v.(string)
			if text = strings.TrimSpace(text); text == "" || strings.TrimSuffix(text, "/") == rule.URI.Default {
				continue
			}
			host, reqPath, ok := splitURI(text)
			if !ok || !putPath(out, rule.URI.Authority, host) || !putPath(out, rule.URI.Path, reqPath) {
				return nil, nil, "no counterpart for this value of " + path
			}
		case rule.Values != nil:
			set, ok := rule.Values[valueKey(v)]
			if !ok && rule.Drop {
				drop()
				continue
			}
			if !ok {
				return nil, nil, "no counterpart for this value of " + path
			}
			for to, val := range set {
				if !putPath(out, to, val) {
					return nil, nil, path + " conflicts with another field"
				}
			}
		case rule.AppendTo != "":
			text, _ := v.(string)
			if strings.TrimSpace(text) == "" {
				continue
			}
			prefix, err := netip.ParsePrefix(normalize("cidr_prefix", text))
			if err != nil || (prefix.Addr().Is4() != (rule.Family == 4)) {
				return nil, nil, path + " is not an IPv" + strconv.Itoa(rule.Family) + " address"
			}
			list, _ := out[rule.AppendTo].([]interface{})
			out[rule.AppendTo] = append(list, prefix.String())
		case rule.Drop && !rule.Positive:
			drop()
		default:
			if rule.Positive {
				d, ok := parseDuration(v)
				if ok && d < 0 && rule.Drop {
					drop()
					continue
				}
				if !ok || d < 0 {
					return nil, nil, "no counterpart for this value of " + path
				}
				if d == 0 {
					continue // не задано: действует умолчание
				}
			}
			to := rule.To
			if to == "" {
				to = name
			}
			if _, busy := lookupPath(out, strings.Split(to, ".")); busy && valueKey(v) == "" {
				continue // место уже занял прежнее имя поля, а здесь пусто
			}
			// Два имени одного переключателя: включён хотя бы одним.
			if old, busy := lookupPath(out, strings.Split(to, ".")); busy && (old == true && v == false || old == false && v == true) {
				removePath(out, to)
				v = true
			}
			if !putPath(out, to, v) {
				return nil, nil, path + " conflicts with another field"
			}
		}
	}
	if tls, ok := out["tls"].(map[string]interface{}); ok {
		// Пара могла сложиться только здесь, из плоского и вложенного имени.
		dropFragmentPair(tls, "", map[string]bool{})
	}
	for to, val := range s.Set {
		if !putPath(out, to, val) {
			return nil, nil, to + " conflicts with another field"
		}
	}
	for _, need := range s.Require {
		if _, ok := lookupPath(out, strings.Split(need, ".")); !ok {
			return nil, nil, "no " + need
		}
	}
	return out, notes, ""
}

// demote — старое тело по той же таблице; false — в новом теле есть то, чего
// таблица не пишет.
func demote(s *registry.Successor, body map[string]interface{}) (map[string]interface{}, bool) {
	rest, ok := copyTree(body).(map[string]interface{})
	if !ok {
		return nil, false
	}
	out := map[string]interface{}{}
	if tag, ok := rest["tag"]; ok {
		out["tag"] = tag
	}
	delete(rest, "tag")
	delete(rest, "type")
	for path, want := range s.Set {
		got, ok := lookupPath(rest, strings.Split(path, "."))
		if !ok || !sameJSON(got, want) {
			return nil, false
		}
		removePath(rest, path)
	}
	paths := make([]string, 0, len(s.Fields))
	for path := range s.Fields {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		rule := s.Fields[path]
		if u := rule.Unless; u != nil && u.Action == "keep" {
			// Поле, перешедшее под тем же именем; с таблицей values — только при
			// условии, которое видно в уже возвращённых полях.
			cur, _ := lookupPath(out, strings.Split(u.Path, "."))
			if rule.Values == nil || valueKey(cur) == u.Value {
				rule = &registry.SuccessorField{}
			}
		}
		switch {
		case rule.AliasOf != "", rule.Config != "", rule.Drop && !rule.Positive && rule.Values == nil:
		case rule.URI != nil:
			host, okHost := lookupPath(rest, strings.Split(rule.URI.Authority, "."))
			reqPath, okPath := lookupPath(rest, strings.Split(rule.URI.Path, "."))
			if !okHost && !okPath {
				continue
			}
			h, isHost := host.(string)
			p, isPath := reqPath.(string)
			if !isHost || !isPath || h == "" || !strings.HasPrefix(p, "/") {
				return nil, false
			}
			out[path] = "https://" + h + p
			removePath(rest, rule.URI.Authority)
			removePath(rest, rule.URI.Path)
		case rule.Values != nil:
			// Запись с большим числом ключей точнее: h3 пишет и версию, и
			// запрет отката.
			values := make([]string, 0, len(rule.Values))
			for value := range rule.Values {
				values = append(values, value)
			}
			sort.Strings(values)
			best, size := "", 0
			for _, value := range values {
				if set := rule.Values[value]; len(set) > size && matches(rest, set) {
					best, size = value, len(set)
				}
			}
			if size == 0 {
				if len(rule.Values[""]) > 0 {
					return nil, false // старая форма без поля значит иное
				}
				continue
			}
			for to := range rule.Values[best] {
				removePath(rest, to)
			}
			if best == "" {
				continue // то же, что поле не задано
			}
			var v interface{} = best
			if best == "true" {
				v = true
			}
			if !putPath(out, path, v) {
				return nil, false
			}
		case rule.AppendTo != "":
			list, _ := rest[rule.AppendTo].([]interface{})
			left := make([]interface{}, 0, len(list))
			for _, item := range list {
				text, _ := item.(string)
				prefix, err := netip.ParsePrefix(text)
				if _, busy := out[path]; err == nil && !busy && prefix.Addr().Is4() == (rule.Family == 4) {
					out[path] = text
					continue
				}
				left = append(left, item)
			}
			if len(left) > 0 {
				rest[rule.AppendTo] = left
			} else {
				delete(rest, rule.AppendTo)
			}
		case rule.To != "":
			// Второе имя поля: возвращается под основным.
		default:
			if v, ok := lookupPath(rest, strings.Split(path, ".")); ok {
				if !putPath(out, path, v) {
					return nil, false
				}
				removePath(rest, path)
			}
		}
	}
	return out, len(leafPaths(s, rest)) == 0
}

// shareDuration — общий срок конфига по пути path. Настройка задана — действует
// она; выключена — в root пишется наибольший срок узлов: раньше своего срока ни
// один не уснёт. У узла срока нет или он нулевой — такой узел не гасят, и общего
// срока нет. Свой срок узла, не равный общему, уступает: новая форма его не хранит.
func shareDuration(root map[string]json.RawMessage, path, from string, nodes []map[string]interface{}) {
	section, inner := path, ""
	if i := strings.IndexByte(path, '.'); i > 0 {
		section, inner = path[:i], path[i+1:]
	}
	block, ok := decodeObject(root[section])
	if !ok {
		block = map[string]interface{}{}
	}
	if v, ok := lookupPath(block, strings.Split(inner, ".")); ok {
		if d, ok := parseDuration(v); ok && d > 0 {
			return
		}
		removePath(block, inner)
	}
	var common time.Duration
	var text interface{}
	for _, body := range nodes {
		d, _ := nodeDuration(body, from)
		if d <= 0 {
			return
		}
		if d > common {
			common = d
			text, _ = lookupPath(body, strings.Split(from, "."))
		}
	}
	if common <= 0 || inner == "" || !putPath(block, inner, text) {
		return
	}
	enc, err := json.Marshal(block)
	if err != nil {
		return
	}
	root[section] = enc
}

// configRule — поле, чей срок новая форма берёт из конфига, и путь в нём.
func configRule(s *registry.Successor) (from, path string) {
	for name, rule := range s.Fields {
		if rule.Config != "" {
			return name, rule.Config
		}
	}
	return "", ""
}

// splitURI — authority и путь адреса https вместе с запросом; логин и фрагмент
// новой форме хранить негде.
func splitURI(text string) (authority, path string, ok bool) {
	u, err := url.Parse(text)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return "", "", false
	}
	rest := text[len("https://"):]
	switch i := strings.IndexAny(rest, "/?"); {
	case i < 0:
		return u.Host, "/", true
	case rest[i] == '?':
		return u.Host, "/" + rest[i:], true
	default:
		return u.Host, rest[i:], true
	}
}

// hasType — среди записей есть узел типа t.
func hasType(entries []json.RawMessage, t string) bool {
	for _, raw := range entries {
		var probe struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &probe) == nil && probe.Type == t {
			return true
		}
	}
	return false
}

func rawList(raw json.RawMessage) []json.RawMessage {
	var list []json.RawMessage
	_ = json.Unmarshal(raw, &list)
	return list
}

// nodeDuration — срок узла; false — поля нет, действует общий. Ноль и меньше —
// выключено. Неразобранный срок не равен никакому другому.
func nodeDuration(body map[string]interface{}, path string) (time.Duration, bool) {
	v, ok := lookupPath(body, strings.Split(path, "."))
	if !ok {
		return 0, false
	}
	d, ok := parseDuration(v)
	if !ok {
		return -1, true
	}
	if d < 0 {
		d = 0
	}
	return d, true
}

// parseDuration — срок в записи ядра: Go-формат и сутки `d`.
func parseDuration(v interface{}) (time.Duration, bool) {
	s, ok := v.(string)
	if !ok {
		return 0, false
	}
	s = strings.TrimSpace(s)
	var days time.Duration
	if i := strings.IndexByte(s, 'd'); i > 0 {
		n, err := strconv.Atoi(s[:i])
		if err != nil || n < 0 {
			return 0, false
		}
		days = time.Duration(n) * 24 * time.Hour
		if s = s[i+1:]; s == "" {
			return days, true
		}
	}
	d, err := time.ParseDuration(s)
	return days + d, err == nil
}

// leafPaths — заданные поля тела, кроме tag и type: объект, у которого есть
// правила для вложенных полей, раскрывается, прочие судятся целиком.
func leafPaths(s *registry.Successor, body map[string]interface{}) []string {
	var out []string
	var walk func(prefix string, m map[string]interface{})
	walk = func(prefix string, m map[string]interface{}) {
		for k, v := range m {
			path := prefix + k
			if prefix == "" && (k == "tag" || k == "type") {
				continue
			}
			if inner, ok := v.(map[string]interface{}); ok && s.Fields[path] == nil && hasNested(s, path) {
				walk(path+".", inner)
				continue
			}
			out = append(out, path)
		}
	}
	walk("", body)
	sort.Strings(out)
	return out
}

func hasNested(s *registry.Successor, path string) bool {
	for p := range s.Fields {
		if strings.HasPrefix(p, path+".") {
			return true
		}
	}
	return false
}

// valueKey — значение поля ключом таблицы values.
func valueKey(v interface{}) string {
	switch x := v.(type) {
	case string:
		return strings.ToLower(strings.TrimSpace(x))
	case bool:
		return strconv.FormatBool(x)
	case nil:
		return ""
	case []interface{}:
		items := make([]string, 0, len(x))
		for _, item := range x {
			items = append(items, valueKey(item))
		}
		sort.Strings(items)
		return strings.Join(items, ",")
	}
	enc, _ := json.Marshal(v)
	return string(enc)
}

func matches(body map[string]interface{}, set map[string]interface{}) bool {
	for path, want := range set {
		got, ok := lookupPath(body, strings.Split(path, "."))
		if !ok || !sameJSON(got, want) {
			return false
		}
	}
	return true
}

// sameJSON сравнивает по записи JSON: число реестра — float64, число тела —
// json.Number.
func sameJSON(a, b interface{}) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && bytes.Equal(x, y)
}

// putPath пишет значение; false — место занято другим значением.
func putPath(root map[string]interface{}, path string, v interface{}) bool {
	keys := strings.Split(path, ".")
	m := root
	for _, k := range keys[:len(keys)-1] {
		next, ok := m[k].(map[string]interface{})
		if !ok {
			if _, busy := m[k]; busy {
				return false
			}
			next = map[string]interface{}{}
			m[k] = next
		}
		m = next
	}
	last := keys[len(keys)-1]
	if old, busy := m[last]; busy && !reflect.DeepEqual(old, v) && !sameJSON(old, v) {
		return false
	}
	m[last] = v
	return true
}

// removePath снимает поле и опустевшие над ним объекты.
func removePath(m map[string]interface{}, path string) {
	i := strings.IndexByte(path, '.')
	if i < 0 {
		delete(m, path)
		return
	}
	inner, ok := m[path[:i]].(map[string]interface{})
	if !ok {
		return
	}
	removePath(inner, path[i+1:])
	if len(inner) == 0 {
		delete(m, path[:i])
	}
}

func decodeObject(raw json.RawMessage) (map[string]interface{}, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]interface{}
	if dec.Decode(&m) != nil || m == nil {
		return nil, false
	}
	return m, true
}

func copyTree(v interface{}) interface{} {
	if m, ok := v.(map[string]interface{}); ok {
		out := make(map[string]interface{}, len(m))
		for k, inner := range m {
			out[k] = copyTree(inner)
		}
		return out
	}
	if list, ok := v.([]interface{}); ok {
		out := make([]interface{}, len(list))
		for i, inner := range list {
			out[i] = copyTree(inner)
		}
		return out
	}
	return v
}
