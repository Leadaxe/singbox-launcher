package stateedit

import (
	"encoding/json"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// AddDNSServer добавляет пользовательский DNS-сервер (kind=user).
//
// Тег — метаданные записи: он берётся из srv.Tag, а при пустом — из
// body.tag, и из тела снимается. Тег обязан быть свободен среди
// dns.servers и серверов шаблона; `body.detour`, если задан, — известное
// цель правила (RuleTargets). template/preset так не заводятся:
// шаблонный сервер включается в секции dns целиком, пресетный приходит со
// своим правилом.
func AddDNSServer(st *state.State, td *template.TemplateData, srv state.DNSServer) error {
	switch srv.Kind {
	case "", state.DNSServerKindUser:
		srv.Kind = state.DNSServerKindUser
	default:
		return fieldErr("kind", "only kind=user servers can be added; a template server is switched on with PATCH /state/dns/servers/enabled, a deleted one comes back with POST /state/dns/servers/template; preset servers follow their preset rule")
	}
	if len(srv.Body) == 0 {
		return fieldErr("body", "body is required: a sing-box DNS server")
	}
	if srv.Ref != "" {
		return fieldErr("ref", "ref is allowed only on kind=preset")
	}
	if len(srv.Vars) > 0 {
		return fieldErr("vars", "vars are allowed only on kind=template")
	}
	srv.Body = mergeBody(srv.Body, nil) // тело запроса не правится
	tag := strings.TrimSpace(srv.Tag)
	if bodyTag, ok := srv.Body["tag"].(string); ok {
		bodyTag = strings.TrimSpace(bodyTag)
		if tag != "" && bodyTag != "" && bodyTag != tag {
			return fieldErr("body.tag", "body.tag %q differs from tag %q", bodyTag, tag)
		}
		if tag == "" {
			tag = bodyTag
		}
		delete(srv.Body, "tag")
	}
	if tag == "" {
		return fieldErr("tag", "tag is required")
	}
	if st.DNS.FindServerByTag(tag) >= 0 || templateDNSTags(td)[tag] {
		return fieldErr("tag", "dns server tag %q is taken", tag)
	}
	if detour, _ := srv.Body["detour"].(string); detour != "" {
		if !RuleTargets(st, td)[detour] {
			return fieldErr("body.detour", "unknown detour %q", detour)
		}
	}
	srv.Tag = tag
	st.DNS.Servers = append(st.DNS.Servers, srv)
	return nil
}

// AddDNSRule дописывает одно пользовательское DNS-правило sing-box в конец
// dns.rules и возвращает его индекс (тот, что видит GET /state/dns).
func AddDNSRule(st *state.State, rule map[string]interface{}) (int, error) {
	if len(rule) == 0 {
		return 0, fieldErr("rule", "rule is required: one sing-box DNS rule object")
	}
	if err := checkDNSRuleBody("rule", rule); err != nil {
		return 0, err
	}
	st.DNS.Rules = append(st.DNS.Rules, state.DNSRule{Kind: state.DNSRuleKindUser, Enabled: true, Body: rule})
	return len(st.DNS.Rules) - 1, nil
}

// templateDNSTags — теги DNS-серверов шаблона (dns_options.servers[].tag).
func templateDNSTags(td *template.TemplateData) map[string]bool {
	out := map[string]bool{}
	if td == nil || len(td.DNSOptionsRaw) == 0 {
		return out
	}
	var opts struct {
		Servers []struct {
			Tag string `json:"tag"`
		} `json:"servers"`
	}
	if err := json.Unmarshal(td.DNSOptionsRaw, &opts); err != nil {
		return out
	}
	for _, s := range opts.Servers {
		if s.Tag != "" {
			out[s.Tag] = true
		}
	}
	return out
}
