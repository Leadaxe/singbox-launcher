package core

// config_service_context.go — входы сборки config.json из файла состояния.

import (
	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// stateBuildInputs — входы сборки из состояния: Save и Start этого компьютера,
// план загрузки наборов правил. Парный переходник окна —
// business.modelBuildInputs; что из входов выводится, считает build.Inputs.
func stateBuildInputs(s *state.State, nodes *build.ParsedCache, td *template.TemplateData, dataDir paths.DataDir) build.Inputs {
	target := build.TargetSpecFromState(s)
	// SPEC 186: пресеты — под ОС цели; нормы записей читают их же.
	td = td.ForTarget(target)

	// SPEC 129: значения переменных записи — по нормам (перенос корневых
	// `dns_<tag>_<var>` в записи серверов, Н2–Н4) на КОПИИ состояния, в
	// памяти: файл не переписывается, и config.json до первого сохранения
	// собирается тот же. Без переноса состояние, записанное до SPEC 129,
	// потеряло бы маршрут DNS: объявлений `dns_<tag>_<var>` у шаблона больше
	// нет, и сборка взяла бы умолчание сервера.
	s = stateWithRecordVars(s, td)

	vars := make(map[string]string, len(s.Vars))
	for _, v := range s.Vars {
		vars[v.Name] = v.Value
	}
	dnsFinal, dnsStrategy := dnsScalarsOfState(s, template.VarValuesFor(td.Vars, vars, td.RawTemplate, target))
	return build.Inputs{
		Template:    td,
		Target:      target,
		Vars:        vars,
		Nodes:       nodes,
		Rules:       lateSeededRules(s, td),
		DNS:         s.DNS,
		DNSFinal:    dnsFinal,
		DNSStrategy: dnsStrategy,
		Directions:  s.Directions,
		DataDir:     dataDir,
	}
}

// stateWithRecordVars — копия состояния, приведённая к нормам SPEC 129, для
// сборки в памяти. Копируются только срезы, которые нормализация меняет
// (vars, DNS-серверы, правила); остальное делится с оригиналом и читается.
func stateWithRecordVars(s *state.State, td *template.TemplateData) *state.State {
	if s == nil || td == nil {
		return s
	}
	values := make(map[string]string, len(s.Vars))
	for _, v := range s.Vars {
		values[v.Name] = v.Value
	}
	decls := template.RecordVarDeclsFor(td, values, build.TargetSpecFromState(s))
	cp := *s
	cp.Vars = append([]state.SettingVar(nil), s.Vars...)
	cp.DNS.Servers = nil
	for _, srv := range s.DNS.Servers {
		cp.DNS.Servers = append(cp.DNS.Servers, state.CloneDNSServer(srv))
	}
	cp.Rules = nil
	for _, r := range s.Rules {
		cp.Rules = append(cp.Rules, state.CloneRule(r))
	}
	state.ApplyRecordVars(&cp, decls)
	return &cp
}

// dnsScalarsOfState — dns.final и dns.strategy из состояния. Серверы и правила
// DNS идут отдельным входом: у файлов v2–v5 их, вместе со скалярами, переносит
// в s.DNS загрузка (state.deriveV6FromLegacy).
//
// dns_* из state.Vars[] побеждают (SPEC 056-R-N: единый KV-store для всех
// переменных визарда). dns_final, не заданный нигде, — умолчание шаблона
// (values), как в Конфигураторе: MergeDNSSection при пустом Final стирает
// `final` шаблона.
func dnsScalarsOfState(s *state.State, values map[string]string) (final, strategy string) {
	final, strategy = s.DNS.Final, s.DNS.Strategy
	finalSet := final != ""
	for _, v := range s.Vars {
		switch v.Name {
		case "dns_final":
			final, finalSet = v.Value, true
		case "dns_strategy":
			strategy = v.Value
		}
	}
	if !finalSet {
		final = values["dns_final"]
	}
	return final, strategy
}

// lateSeededRules — правила состояния с разовым засевом поздних дефолтных
// пресетов (LxBox §578) — в памяти, для сборки. Отметку о засеве сохраняет
// визард (restorePresetRefs → CreateStateFromModel): до первого сохранения
// сборка сеет пресет каждый раз, после — только если отметки нет.
func lateSeededRules(s *state.State, td *template.TemplateData) []state.Rule {
	rules, _ := state.SeedLateDefaultRules(s.Rules, template.RuleOrderSpecs(td.Presets), s.LatePresetsSeeded)
	return rules
}
