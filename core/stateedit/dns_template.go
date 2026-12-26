package stateedit

// Каталог DNS-серверов шаблона: «Add from template» и «Add all defaults»
// вкладки DNS. Удалённый сервер возвращается записью шаблона, тот, что уже в
// списке, — копией своим сервером.

import (
	"encoding/json"
	"fmt"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// DNSCatalogRow — сервер каталога шаблона.
type DNSCatalogRow struct {
	Tag   string `json:"tag"`
	Title string `json:"title"`
	// Listed — сервер с таким тегом уже в списке.
	Listed bool `json:"listed"`
}

// TemplateCatalog — каталог в порядке шаблона.
func (e *DNSEditor) TemplateCatalog() []DNSCatalogRow {
	out := []DNSCatalogRow{}
	if e.Template == nil {
		return out
	}
	var opts struct {
		Servers []struct {
			Tag         string `json:"tag"`
			Description string `json:"description"`
		} `json:"servers"`
	}
	if json.Unmarshal(e.Template.DNSOptionsRaw, &opts) != nil {
		return out
	}
	seen := map[string]bool{}
	for _, s := range opts.Servers {
		tag, title := strings.TrimSpace(s.Tag), strings.TrimSpace(s.Description)
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		if title == "" {
			title = tag
		}
		out = append(out, DNSCatalogRow{Tag: tag, Title: title, Listed: e.State.DNS.FindServerByTag(tag) >= 0})
	}
	return out
}

// AddTemplateServers возвращает удалённые серверы шаблона tags, а all — все,
// каких нет в списке. Сервер, который в списке уже есть, — отказ, а с asCopy —
// его копия своим сервером. Возвращает добавленные.
func (e *DNSEditor) AddTemplateServers(tags []string, all, asCopy bool) ([]DNSServerView, error) {
	catalog := map[string]bool{} // тег → в списке ли
	for _, row := range e.TemplateCatalog() {
		catalog[row.Tag] = row.Listed
		if all && !row.Listed {
			tags = append(tags, row.Tag)
		}
	}
	var added []string
	for i, tag := range tags {
		tag = strings.TrimSpace(tag)
		field := fmt.Sprintf("tags[%d]", i)
		listed, known := catalog[tag]
		switch {
		case !known:
			return nil, refuseRule(field, "the template has no dns server %q: take the tag from GET /state/dns/servers/template", tag)
		case !listed:
			if !state.RestoreDNSTemplateServer(&e.State.DNS, e.Decls, tag) {
				return nil, refuseRule(field, "dns server %q cannot be taken from the template", tag)
			}
			catalog[tag] = true
		case !asCopy:
			return nil, refuseRule(field, "dns server %q is already in the list: send copy true for your own copy of it", tag)
		default:
			srv, err := e.templateCopy(tag)
			if err != nil {
				return nil, err
			}
			e.State.DNS.Servers = append(e.State.DNS.Servers, srv)
			tag = srv.Tag
		}
		added = append(added, tag)
	}
	out := make([]DNSServerView, 0, len(added))
	for _, tag := range added {
		out = append(out, e.serverView(e.mustFind(tag)))
	}
	return out, nil
}

func (e *DNSEditor) templateCopy(tag string) (state.DNSServer, error) {
	taken := map[string]bool{}
	for _, srv := range e.State.DNS.Servers {
		taken[dnsServerTag(srv)] = true
	}
	var vars map[string]string
	if i := e.State.DNS.FindTemplateServer(tag); i >= 0 {
		vars = e.State.DNS.Servers[i].Vars
	}
	target := build.TargetSpecFromState(e.State)
	newTag, body, ok := DNSTemplateCopy(e.Template, tag, vars, templateValues(e.State, e.Template), target, taken)
	if !ok {
		return state.DNSServer{}, refuseRule("tags", "dns server %q cannot be copied", tag)
	}
	return state.DNSServer{Kind: state.DNSServerKindUser, Tag: newTag, Enabled: true, Body: body}, nil
}

// templateValues — значения переменных шаблона при этом состоянии.
func templateValues(st *state.State, td *template.TemplateData) map[string]string {
	saved := make(map[string]string, len(st.Vars))
	for _, v := range st.Vars {
		saved[v.Name] = v.Value
	}
	return template.VarValuesFor(td.Vars, saved, td.RawTemplate, build.TargetSpecFromState(st))
}

// DNSTemplateCopy — тело и тег копии сервера каталога tag. Тело — то, что
// сервер эмитит сейчас: переменные vars подставлены (build.ResolveDNS — тот же
// резолвер, что у сборки), служебных полей шаблона нет, тега в нём нет. Тег —
// `<tag>_2`, `<tag>_3`…, свободный среди taken и каталога.
func DNSTemplateCopy(td *template.TemplateData, tag string, vars, globals map[string]string, target template.TargetSpec, taken map[string]bool) (string, map[string]interface{}, bool) {
	st := &state.State{DNS: state.DNSOptions{Servers: []state.DNSServer{{
		Kind: state.DNSServerKindTemplate, Tag: tag, Enabled: true, Vars: vars,
	}}}}
	for _, srv := range build.ResolveDNS(st, td, globals, target).Servers {
		if srv.Source != build.DNSSourceTemplate || srv.Tag != tag || srv.Body == nil {
			continue
		}
		body := make(map[string]interface{}, len(srv.Body))
		for k, v := range srv.Body {
			if k != "vars" && k != "tag" && k != "enabled" {
				body[k] = v
			}
		}
		catalog := templateDNSTags(td)
		for n := 2; ; n++ {
			if name := fmt.Sprintf("%s_%d", tag, n); !taken[name] && !catalog[name] {
				return name, body, true
			}
		}
	}
	return "", nil, false
}
