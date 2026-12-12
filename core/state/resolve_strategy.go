package state

import "strings"

// Стратегия правила resolve живёт в пресете traffic-processing (контракт
// 1.1.217): переменная пресета `strategy` — auto (следует корневой
// `resolve_strategy`, которую ведёт галка ipv6_enabled), none (правило без
// strategy) или одно из значений ядра. Корневая `resolve_strategy` осталась
// скрытой и подставляется только при auto.
const (
	TrafficProcessingPresetID = "traffic-processing"
	ResolveStrategyRootVar    = "resolve_strategy"
	ResolveStrategyPresetVar  = "strategy"
)

// derivedResolveStrategy — значение, которое корневой `resolve_strategy` даёт
// галка ipv6_enabled (on_change шаблона): вкл — prefer_ipv4, выкл — ipv4_only.
func derivedResolveStrategy(vars []SettingVar) string {
	for _, v := range vars {
		if v.Name == "ipv6_enabled" && strings.EqualFold(strings.TrimSpace(v.Value), "true") {
			return "prefer_ipv4"
		}
	}
	return "ipv4_only"
}

// MigrateResolveStrategyToPreset — корневая `resolve_strategy`, выбранная
// руками (не та, что дала бы галка ipv6_enabled), переезжает в
// `vars.strategy` записи пресета traffic-processing; корневая встаёт в
// значение от галки. Конфиг не меняется. Перенос разовый: после него корневая
// равна производной, и повторное чтение ничего не делает. У записи, где
// стратегия уже выбрана, своя сильнее — корневая только сбрасывается.
// Записи пресета нет — ничего не трогается (правила resolve нет и так).
func MigrateResolveStrategyToPreset(s *State) bool {
	if s == nil {
		return false
	}
	idx := -1
	for i, v := range s.Vars {
		if v.Name == ResolveStrategyRootVar {
			idx = i
		}
	}
	if idx < 0 {
		return false
	}
	val := strings.TrimSpace(s.Vars[idx].Value)
	derived := derivedResolveStrategy(s.Vars)
	if val == "" || val == derived {
		return false
	}
	var rec *Rule
	for i := range s.Rules {
		if s.Rules[i].Kind == RuleKindPreset && s.Rules[i].Ref == TrafficProcessingPresetID {
			rec = &s.Rules[i]
			break
		}
	}
	if rec == nil {
		return false
	}
	if strings.TrimSpace(rec.Vars[ResolveStrategyPresetVar]) == "" {
		if rec.Vars == nil {
			rec.Vars = map[string]string{}
		}
		rec.Vars[ResolveStrategyPresetVar] = val
	}
	s.Vars[idx].Value = derived
	return true
}
