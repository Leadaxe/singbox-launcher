package stateedit

import (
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

// ReplaceDNS ставит секцию DNS целиком. Скаляры живут переменными состояния:
// их пишет окно и читает сборка, поле секции — только копия.
func ReplaceDNS(st *state.State, next state.DNSOptions, p DNSScalarsPatch) {
	next.Final, next.Strategy, next.DefaultDomainResolver = st.DNS.Final, st.DNS.Strategy, st.DNS.DefaultDomainResolver
	st.DNS = next
	state.PromoteDNSScalars(st)
	for _, sc := range []struct {
		name  string
		field *string
		value *string
	}{
		{varDNSFinal, &st.DNS.Final, p.Final},
		{varDNSStrategy, &st.DNS.Strategy, p.Strategy},
		{varDNSResolver, &st.DNS.DefaultDomainResolver, p.DefaultDomainResolver},
	} {
		if sc.value == nil {
			continue
		}
		value := strings.TrimSpace(*sc.value)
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
}
