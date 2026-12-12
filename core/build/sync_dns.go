package build

import (
	"strings"

	"singbox-launcher/core/template"
)

// Имена template-vars, в которые DNS-scalars материализуются из state.
// Зеркалят `ui/wizard/models/dns_vars.go::VarDNS*`; дублируются здесь, чтобы
// core/build не импортировал ui/.
const (
	varDNSStrategy = "dns_strategy"
	// varDNSIndependentCache УДАЛЕНО — sing-box 1.14 deprecation.
	varDNSDefaultDomainResolver = "dns_default_domain_resolver"
	varDNSFinal                 = "dns_final"
)

// DNSScalars — DNS-поля state, которые материализуются в template vars.
//
// Соответствует полям WizardModel.DNS* (`DNSStrategy`, `DNSFinal`,
// `DefaultDomainResolver`, `DefaultDomainResolverUnset`); вызывающий
// слой извлекает их в эту структуру перед передачей в core/build.
// (IndependentCache УДАЛЕНО — sing-box 1.14 deprecation.)
type DNSScalars struct {
	Strategy              string
	Final                 string
	DefaultDomainResolver string

	// DefaultDomainResolverUnset — true, если пользователь намеренно очистил
	// поле (вместо «не задано» с unset=false). Влияет на наличие ключа
	// в final route.default_domain_resolver.
	DefaultDomainResolverUnset bool
}

// ApplyDNSScalarsToVars копирует DNS-scalars из cfg в vars-map, но только
// для тех имён, что объявлены как template-vars (через `template.TemplateData.Vars`).
//
// Семантика 1:1 с `ui/wizard/business/dns_settings_vars.go::SyncDNSModelToSettingsVars`:
//   - если var объявлена в шаблоне И значение пустое (или Unset для resolver) → удаляем ключ;
//   - если var объявлена И значение непустое → ставим (после TrimSpace);
//   - если var НЕ объявлена в шаблоне → не трогаем vars (даже если значение есть).
//
// Pure: единственный side effect — мутация переданного vars map.
//
// nil-tolerant: nil td / nil vars / zero DNSScalars → no-op.
func ApplyDNSScalarsToVars(td *template.TemplateData, cfg DNSScalars, vars map[string]string) {
	if td == nil || vars == nil {
		return
	}

	if templateDeclaresVar(td.Vars, varDNSStrategy) {
		switch v := strings.TrimSpace(cfg.Strategy); {
		case v != "":
			vars[varDNSStrategy] = v
		case templateOffersEmptyOption(td.Vars, varDNSStrategy):
			// "Not set" is a choice of its own (SPEC 210): stored as an
			// explicit "", so neither the dns.strategy duplicate nor a
			// backup import of another value can stand in for it.
			vars[varDNSStrategy] = ""
		default:
			delete(vars, varDNSStrategy)
		}
	}

	// SPEC: varDNSIndependentCache УДАЛЕНО — sing-box 1.14 deprecation.
	// Если в state.Vars осталось dns_independent_cache (legacy state) —
	// игнорируем; defensive cleanup на читателе.
	delete(vars, "dns_independent_cache")

	if templateDeclaresVar(td.Vars, varDNSFinal) {
		if v := strings.TrimSpace(cfg.Final); v != "" {
			vars[varDNSFinal] = v
		} else {
			delete(vars, varDNSFinal)
		}
	}

	if templateDeclaresVar(td.Vars, varDNSDefaultDomainResolver) {
		switch {
		case cfg.DefaultDomainResolverUnset:
			delete(vars, varDNSDefaultDomainResolver)
		case strings.TrimSpace(cfg.DefaultDomainResolver) == "":
			delete(vars, varDNSDefaultDomainResolver)
		default:
			vars[varDNSDefaultDomainResolver] = strings.TrimSpace(cfg.DefaultDomainResolver)
		}
	}
}

// templateDeclaresVar — true, если в td.Vars есть запись с указанным name
// (игнорирует separator-записи).
func templateDeclaresVar(vars []template.TemplateVar, name string) bool {
	for _, v := range vars {
		if v.Separator {
			continue
		}
		if v.Name == name {
			return true
		}
	}
	return false
}

// templateOffersEmptyOption — the template lists "" among the var's options.
func templateOffersEmptyOption(vars []template.TemplateVar, name string) bool {
	v, ok := template.VarByName(vars, name)
	if !ok {
		return false
	}
	for _, o := range v.Options {
		if o == "" {
			return true
		}
	}
	return false
}
