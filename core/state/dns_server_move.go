// File dns_server_move.go — перевод ссылок с одного DNS-сервера на другой:
// замена при выключении и удалении занятого сервера и переименование.
package state

import "strings"

// DNSRefMove — что делать со ссылками на DNS-сервер From.
type DNSRefMove struct {
	From, To string
	// Groups — править ли состав групп: выключенного участника группа
	// пропускает сама, и ссылка остаётся ему.
	Groups bool
	// Rename — To — новое имя того же сервера, а не другой сервер.
	Rename bool
}

// MoveDNSServerRefs переводит ссылки на DNS-сервер. Перечень мест — тот же,
// что у DNSServerRefs; новое место ссылки добавляется в оба обхода.
//
// Не переводится то, что состояние не хранит: ссылка, записанная в теле
// шаблона, и `domain_resolver` самого To (он резолвил бы сам себя). Осталось
// ли что-то, видно по DNSServerRefs после перевода.
//
// Из состава группы, где To уже есть или которая сама и есть To, участник
// уходит без замены; из `hosts` — тоже: там бывают только серверы типа hosts.
func MoveDNSServerRefs(s *State, decls *RecordVarDecls, mv DNSRefMove) {
	is := func(v string) bool { return strings.TrimSpace(v) == mv.From }
	for i := range s.Vars {
		if v := &s.Vars[i]; (v.Name == dnsFinalVar || v.Name == dnsResolverVar) && is(v.Value) {
			v.Value = mv.To
		}
	}
	if is(s.DNS.Final) {
		s.DNS.Final = mv.To
	}
	if is(s.DNS.DefaultDomainResolver) {
		s.DNS.DefaultDomainResolver = mv.To
	}
	for i := range s.DNS.Rules {
		r := &s.DNS.Rules[i]
		if server, _ := r.Body["server"].(string); r.Kind == DNSRuleKindUser && is(server) {
			r.Body = cloneJSONMap(r.Body)
			r.Body["server"] = mv.To
		}
	}
	for i := range s.Rules {
		r := &s.Rules[i]
		if r.DNS != nil && is(r.DNS.ServerTag) {
			r.DNS = CloneRuleDNS(r.DNS)
			r.DNS.ServerTag = mv.To
		}
		if r.Kind != RuleKindPreset || decls == nil {
			continue
		}
		for _, raw := range decls.PresetDNSRuleServers[r.Ref] {
			if name := strings.TrimPrefix(raw, "@"); name != raw && is(presetLinkValue(*r, decls.Presets[r.Ref], raw)) {
				r.Vars = withVar(r.Vars, name, mv.To)
			}
		}
	}
	for i := range s.DNS.Servers {
		srv := &s.DNS.Servers[i]
		switch srv.Kind {
		case DNSServerKindUser:
			mv.userServer(srv)
		case DNSServerKindTemplate:
			mv.templateServer(srv, decls)
		}
	}
}

func (mv DNSRefMove) userServer(srv *DNSServer) {
	set := func(key string, v interface{}) {
		srv.Body = cloneJSONMap(srv.Body)
		if v == nil {
			delete(srv.Body, key)
			return
		}
		srv.Body[key] = v
	}
	if t, _ := srv.Body["type"].(string); t == "group" && mv.Groups {
		if members := DNSGroupHosts(srv.Body["servers"]); containsTag(members, mv.From) {
			set("servers", tagsToJSON(mv.members(members, srv.Tag)))
		}
		if hosts := DNSGroupHosts(srv.Body["hosts"]); containsTag(hosts, mv.From) {
			set("hosts", tagsToJSON(mv.hosts(hosts)))
		}
	}
	if srv.Tag == mv.To || dnsResolverTarget(srv.Body["domain_resolver"]) != mv.From {
		return
	}
	if obj, ok := srv.Body["domain_resolver"].(map[string]interface{}); ok {
		next := cloneJSONMap(obj)
		next["server"] = mv.To
		set("domain_resolver", next)
		return
	}
	set("domain_resolver", mv.To)
}

func (mv DNSRefMove) templateServer(srv *DNSServer, decls *RecordVarDecls) {
	if decls == nil {
		return
	}
	links := decls.DNSServerLinks[srv.Tag]
	edit := func(raw string, next func([]string) []string) {
		name := strings.TrimPrefix(strings.TrimSpace(raw), "@")
		if name == strings.TrimSpace(raw) {
			return // литерал тела шаблона
		}
		if values := decls.dnsServerLinkValues(*srv, raw); containsTag(values, mv.From) {
			srv.Vars = withVar(srv.Vars, name, strings.Join(next(values), "\n"))
		}
	}
	if mv.Groups {
		for _, raw := range links.Group {
			edit(raw, func(v []string) []string { return mv.members(v, srv.Tag) })
		}
	}
	if srv.Tag != mv.To {
		edit(links.DomainResolver, func([]string) []string { return []string{mv.To} })
	}
}

// members — состав группы owner после перевода.
func (mv DNSRefMove) members(list []string, owner string) []string {
	drop := !mv.Rename && (owner == mv.To || containsTag(list, mv.To))
	out := make([]string, 0, len(list))
	for _, tag := range list {
		if tag == mv.From {
			if drop {
				continue
			}
			tag = mv.To
		}
		out = append(out, tag)
	}
	return out
}

func (mv DNSRefMove) hosts(list []string) []string {
	out := make([]string, 0, len(list))
	for _, tag := range list {
		if tag == mv.From {
			if !mv.Rename {
				continue
			}
			tag = mv.To
		}
		out = append(out, tag)
	}
	return out
}

func containsTag(list []string, tag string) bool {
	for _, t := range list {
		if t == tag {
			return true
		}
	}
	return false
}

// tagsToJSON — список тегов в форме разобранного JSON; пустой — nil.
func tagsToJSON(tags []string) interface{} {
	if len(tags) == 0 {
		return nil
	}
	out := make([]interface{}, len(tags))
	for i, t := range tags {
		out[i] = t
	}
	return out
}

// withVar — копия значений переменных записи с одним изменённым.
func withVar(vars map[string]string, name, value string) map[string]string {
	out := make(map[string]string, len(vars)+1)
	for k, v := range vars {
		out[k] = v
	}
	out[name] = value
	return out
}
