package backup

// Правило чтения пары пресетов с разными id у двух сторон (контракт 1.1.204,
// registry/presets.json, поле read_as): лаунчер #171 — у L×Box пресет
// локальной сети зовётся `private-ip` с переменной `outbound`, у лаунчера —
// `private-ips` с `out`. Без правила ссылка из бэкапа L×Box приезжала
// выключенной («пресет не найден»), и трафик в локальную сеть уходил в прокси.
//
// Таблица — из реестра, не из кода: имён пресетов здесь нет.

import (
	"encoding/json"
	"strings"
	"sync"

	"singbox-launcher/contract"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
)

// presetReadAs — запись read_as реестра: под каким id и с какими именами
// переменных читать ссылку на пресет, если своего id у читателя нет.
type presetReadAs struct {
	Ref  string            `json:"ref"`
	Vars map[string]string `json:"vars"`
}

var (
	presetReadAsOnce  sync.Once
	presetReadAsTable map[string]presetReadAs
)

// presetReadAsRules — id пресета в файле → правило чтения; один раз из
// вшитого реестра.
func presetReadAsRules() map[string]presetReadAs {
	presetReadAsOnce.Do(func() {
		presetReadAsTable = map[string]presetReadAs{}
		raw, err := contract.Registry.ReadFile("registry/presets.json")
		if err != nil {
			debuglog.WarnLog("backup: presets registry: %v", err)
			return
		}
		var reg struct {
			Presets map[string]struct {
				ReadAs *presetReadAs `json:"read_as"`
			} `json:"presets"`
		}
		if err := json.Unmarshal(raw, &reg); err != nil {
			debuglog.WarnLog("backup: presets registry: %v", err)
			return
		}
		for id, p := range reg.Presets {
			if p.ReadAs != nil && p.ReadAs.Ref != "" {
				presetReadAsTable[id] = *p.ReadAs
			}
		}
	})
	return presetReadAsTable
}

// applyPresetReadAs переводит ссылку на пресет чужой стороны в свою: только
// когда id из файла у читателя нет, а id из read_as есть. Переменные
// переименовываются по той же записи; своё имя, уже заданное в файле, не
// перетирается.
func applyPresetReadAs(r *state.Rule, presets tagSet, decls *state.RecordVarDecls) {
	if r.Kind != state.RuleKindPreset || presets.empty() || presets.has(r.Ref) {
		return
	}
	ra, ok := presetReadAsRules()[r.Ref]
	if !ok || !presets.has(ra.Ref) {
		return
	}
	r.Ref = ra.Ref
	if len(r.Vars) == 0 {
		return
	}
	vars := make(map[string]string, len(r.Vars))
	for k, v := range r.Vars {
		vars[k] = v
	}
	for from, to := range ra.Vars {
		v, ok := vars[from]
		if !ok {
			continue
		}
		delete(vars, from)
		if _, taken := vars[to]; !taken {
			vars[to] = v
		}
	}
	// Списки значений у сторон разные: чужое значение enum снимается, действует
	// умолчание. Иначе `dns_ip: off` L×Box стало бы адресом сервера.
	if decls != nil {
		for _, d := range decls.Presets[ra.Ref] {
			if v, ok := vars[d.Name]; ok && len(d.Options) > 0 && !newTagSet(d.Options).has(strings.TrimSpace(v)) {
				delete(vars, d.Name)
			}
		}
	}
	r.Vars = vars
}

// presetRefNames — полное имя `<id>:<тег>` пресета из файла → имя того же
// сервера или набора у пресета-пары приёмника. Только теги, которые пара
// объявляет: остальные ссылки остаются как в файле.
type presetRefNames struct {
	presets, servers, sets map[string]string
}

func presetRefNamesFor(presets tagSet, decls *state.RecordVarDecls) presetRefNames {
	n := presetRefNames{presets: map[string]string{}, servers: map[string]string{}, sets: map[string]string{}}
	if presets.empty() || decls == nil {
		return n
	}
	for id, ra := range presetReadAsRules() {
		if presets.has(id) || !presets.has(ra.Ref) {
			continue
		}
		n.presets[id] = ra.Ref
		tags := decls.PresetTags[ra.Ref]
		for _, t := range tags.DNSServers {
			n.servers[id+":"+t] = ra.Ref + ":" + t
		}
		for _, t := range tags.RuleSets {
			n.sets[id+":"+t] = ra.Ref + ":" + t
		}
	}
	return n
}

// translatePresetRefs переводит в файле ссылки на серверы и наборы пресета,
// который у приёмника зовётся иначе (`read_as`, контракт 1.1.290): DNS-серверы,
// DNS-правила, скаляры секции, правила маршрута, значения переменных и миксины
// (контракт 1.1.310).
func translatePresetRefs(dec *decodedFile, presets tagSet, decls *state.RecordVarDecls) {
	n := presetRefNamesFor(presets, decls)
	if len(n.presets) == 0 {
		return
	}
	server := func(s *string) {
		if now, ok := n.servers[strings.TrimSpace(*s)]; ok {
			*s = now
		}
	}
	values := func(vars map[string]string) map[string]string {
		var out map[string]string
		for k, v := range vars {
			now := v
			if server(&now); now == v {
				continue
			}
			if out == nil {
				out = make(map[string]string, len(vars))
				for k, v := range vars {
					out[k] = v
				}
			}
			out[k] = now
		}
		if out == nil {
			return vars
		}
		return out
	}

	dec.Vars = values(dec.Vars)
	for i := range dec.Mixins {
		m := &dec.Mixins[i]
		m.Target = n.mixinTarget(m.Target)
		m.Value = n.mixinValue(m.Value)
	}
	for i := range dec.Rules {
		r := &dec.Rules[i]
		r.Vars = values(r.Vars)
		if r.DNS != nil {
			d := state.CloneRuleDNS(r.DNS)
			server(&d.ServerTag)
			r.DNS = d
		}
		var body interface{}
		if len(r.Body) > 0 && json.Unmarshal(r.Body, &body) == nil && n.walk(body) {
			if enc, err := json.Marshal(body); err == nil {
				r.Body = enc
			}
		}
	}
	if dec.DNS == nil {
		return
	}
	server(&dec.DNS.Final)
	server(&dec.DNS.DefaultDomainResolver)
	for i := range dec.DNS.Servers {
		srv := &dec.DNS.Servers[i]
		if srv.Kind == state.DNSServerKindPreset {
			server(&srv.Ref)
		}
		srv.Vars = values(srv.Vars)
		n.walk(srv.Body)
	}
	for i := range dec.DNS.Rules {
		r := &dec.DNS.Rules[i]
		if now, ok := n.presets[r.Ref]; ok && r.Kind == state.DNSRuleKindPreset {
			r.Ref = now
		}
		n.walk(r.Body)
	}
}

// walk переводит ссылки в теле на любом уровне: `server`, `domain_resolver`,
// `servers` и `hosts` — DNS-серверы, `rule_set` — наборы. true — тело изменилось.
func (n presetRefNames) walk(v interface{}) bool {
	changed := false
	switch t := v.(type) {
	case map[string]interface{}:
		for k, val := range t {
			var names map[string]string
			switch k {
			case "server", "domain_resolver", "servers", "hosts":
				names = n.servers
			case "rule_set":
				names = n.sets
			}
			switch x := val.(type) {
			case string:
				if now, ok := names[x]; ok {
					t[k], changed = now, true
				}
			case []interface{}:
				for i, item := range x {
					if s, ok := item.(string); ok {
						if now, ok := names[s]; ok {
							x[i], changed = now, true
						}
					} else if n.walk(item) {
						changed = true
					}
				}
			default:
				changed = n.walk(val) || changed
			}
		}
	case []interface{}:
		for _, item := range t {
			changed = n.walk(item) || changed
		}
	}
	return changed
}

// full — имя сервера или набора пары; "" — переводить нечего.
func (n presetRefNames) full(name string) string {
	if now, ok := n.servers[name]; ok {
		return now
	}
	return n.sets[name]
}

// mixinTarget переводит значения условий пути: `dns.rules[server=<id>:<тег>]`.
// Остальной текст пути остаётся как в файле.
func (n presetRefNames) mixinTarget(target string) string {
	var out strings.Builder
	inside := false
	for i := 0; i < len(target); {
		c := target[i]
		out.WriteByte(c)
		i++
		switch {
		case c == '[':
			inside = true
		case c == ']':
			inside = false
		case c == '=' && inside:
			end := strings.IndexAny(target[i:], ",]")
			if end < 0 {
				end = len(target) - i
			}
			value := target[i : i+end]
			if name := strings.TrimSpace(value); name != "" {
				if now := n.full(name); now != "" {
					value = strings.Replace(value, name, now, 1)
				}
			}
			out.WriteString(value)
			i += end
		}
	}
	return out.String()
}

// mixinValue переводит строки значения, равные полному имени целиком, на любом
// уровне; ключи объектов не трогает. Правит текст JSON, а не дерево: порядок
// ключей и запись чисел в миксине сохраняются.
func (n presetRefNames) mixinValue(raw json.RawMessage) json.RawMessage {
	var out []byte
	done := 0
	for i := 0; i < len(raw); i++ {
		if raw[i] != '"' {
			continue
		}
		start := i
		for i++; i < len(raw) && raw[i] != '"'; i++ {
			if raw[i] == '\\' {
				i++
			}
		}
		if i >= len(raw) {
			break
		}
		next := i + 1
		for next < len(raw) && strings.IndexByte(" \t\r\n", raw[next]) >= 0 {
			next++
		}
		if next < len(raw) && raw[next] == ':' {
			continue // ключ объекта
		}
		var s string
		if json.Unmarshal(raw[start:i+1], &s) != nil {
			continue
		}
		now := n.full(s)
		if now == "" {
			continue
		}
		enc, err := json.Marshal(now)
		if err != nil {
			continue
		}
		out = append(append(out, raw[done:start]...), enc...)
		done = i + 1
	}
	if out == nil {
		return raw
	}
	return append(out, raw[done:]...)
}
