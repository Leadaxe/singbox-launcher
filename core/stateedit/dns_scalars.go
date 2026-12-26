package stateedit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

const varDNSStrategy = "dns_strategy"

// DNSScalars — final, strategy и default_domain_resolver, с которыми соберётся
// конфиг: выбор человека, а без него — умолчание шаблона.
func DNSScalars(st *state.State, td *template.TemplateData) build.DNSScalars {
	cp := *st
	cp.Vars = append([]state.SettingVar(nil), st.Vars...)
	state.PromoteDNSScalars(&cp)
	values := make(map[string]string, len(cp.Vars))
	for _, v := range cp.Vars {
		values[v.Name] = v.Value
	}
	if td != nil {
		values = template.VarValuesFor(td.Vars, values, td.RawTemplate, build.TargetSpecFromState(st))
	}
	return build.ResolveDNSScalars(&cp, values)
}

// DNSScalarsPatch — новые значения скаляров; nil — остаётся как было, пустая
// строка — выбор снят (у strategy — «не задана»).
type DNSScalarsPatch struct {
	Final, Strategy, DefaultDomainResolver *string
}

// ReplaceDNS ставит секцию DNS целиком. Скаляры живут переменными состояния: их пишет
// окно и читает сборка, поле секции — только копия. Значение, с которым конфиг
// собирается и сейчас, ничего не меняет и не проверяется. false — секция та же.
func ReplaceDNS(st *state.State, td *template.TemplateData, decls *state.RecordVarDecls, next state.DNSOptions, p DNSScalarsPatch) (bool, error) {
	was, err := dnsPrint(st)
	if err != nil {
		return false, err
	}
	e := NewDNSEditor(st, td, decls)
	if err := e.checkSentVars(next.Servers); err != nil {
		return false, err
	}
	now := DNSScalars(st, td)
	next.Final, next.Strategy, next.DefaultDomainResolver = st.DNS.Final, st.DNS.Strategy, st.DNS.DefaultDomainResolver
	st.DNS = next
	state.PromoteDNSScalars(st)
	NewDNSEditor(st, td, decls) // без template_catalog серверы шаблона возвращаются
	for _, sc := range []struct {
		name, sent, now string
		field           *string
		value           *string
	}{
		{varDNSFinal, "final", now.Final, &st.DNS.Final, p.Final},
		{varDNSStrategy, "strategy", now.Strategy, &st.DNS.Strategy, p.Strategy},
		{varDNSResolver, "default_domain_resolver", now.DefaultDomainResolver, &st.DNS.DefaultDomainResolver, p.DefaultDomainResolver},
	} {
		if sc.value == nil {
			continue
		}
		value := strings.TrimSpace(*sc.value)
		if value == sc.now {
			continue
		}
		if err := e.checkScalar(sc.name, sc.sent, value); err != nil {
			return false, err
		}
		*sc.field = value
		kept := make([]state.SettingVar, 0, len(st.Vars)+1)
		for _, v := range st.Vars {
			if v.Name != sc.name {
				kept = append(kept, v)
			}
		}
		// «Не задана» у стратегии — отдельный выбор, его пишет и окно.
		if value != "" || sc.name == varDNSStrategy {
			kept = append(kept, state.SettingVar{Name: sc.name, Value: value})
		}
		st.Vars = kept
	}
	after, err := dnsPrint(st)
	return !bytes.Equal(was, after), err
}

// dnsPrint — всё, что меняет ReplaceDNS.
func dnsPrint(st *state.State) ([]byte, error) {
	return json.Marshal([]interface{}{st.DNS, append([]state.SettingVar{}, st.Vars...)})
}

// SetDNSRules ставит список DNS-правил; false — он тот же.
func SetDNSRules(st *state.State, rules []state.DNSRule) (bool, error) {
	was, err := dnsPrint(st)
	if err != nil {
		return false, err
	}
	st.DNS.Rules = rules
	now, err := dnsPrint(st)
	return !bytes.Equal(was, now), err
}

// checkScalar — значение скаляра из тех, что предлагает окно; пустое законно.
func (e *DNSEditor) checkScalar(name, field, value string) error {
	if value == "" {
		return nil
	}
	if name == varDNSStrategy {
		if e.Template == nil {
			return nil
		}
		v, ok := template.VarByName(e.Template.Vars, name)
		if !ok || len(v.Options) == 0 || v.OptionsOpen || hasTag(v.Options, value) {
			return nil
		}
		return refuseRule(field, "strategy: %q is not among its values: %s", value, strings.Join(quotedAll(v.Options), ", "))
	}
	var on []string
	for _, srv := range e.Servers() {
		if srv.Tag == value && srv.Enabled {
			return nil
		}
		if srv.Tag == value {
			return refuseRule(field, "%s: dns server %q is switched off: switch it on or choose another one", field, value)
		}
		if srv.Enabled {
			on = append(on, srv.Tag)
		}
	}
	return refuseRule(field, "%s: there is no dns server %q: send one of %s, or an empty string for the default of the template", field, value, strings.Join(on, ", "))
}

func hasTag(list []string, tag string) bool {
	for _, t := range list {
		if t == tag {
			return true
		}
	}
	return false
}

func quotedAll(list []string) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = fmt.Sprintf("%q", s)
	}
	return out
}

// checkSentVars — переменные серверов шаблона в присланном списке: новое значение
// проверяется, прежнее остаётся.
func (e *DNSEditor) checkSentVars(servers []state.DNSServer) error {
	for i, srv := range servers {
		var old map[string]string
		if at := e.State.DNS.FindTemplateServer(srv.Tag); at >= 0 {
			old = e.State.DNS.Servers[at].Vars
		}
		for name, value := range srv.Vars {
			value = strings.TrimSpace(value)
			decl, ok := e.Decls.DNSServerVarDecl(srv.Tag, name)
			if !ok || value == "" || value == decl.Default || value == old[name] {
				continue
			}
			if _, err := e.checkVar(srv.Tag, name, value); err != nil {
				if fe, ok := err.(*FieldError); ok {
					fe.Field = fmt.Sprintf("dns.servers[%d].%s", i, fe.Field)
				}
				return err
			}
		}
	}
	return nil
}
