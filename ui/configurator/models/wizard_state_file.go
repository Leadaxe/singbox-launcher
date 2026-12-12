// Package models — модель данных визарда конфигурации.
//
// SPEC 052 phase 7 cleanup: вся on-disk-схема state.json живёт в
// core/state (v5). Wizard'овские типы — алиасы на core/state, чтобы
// один формат на проекте, без custom MarshalJSON/UnmarshalJSON.
//
// Старые имена (WizardStateFile, PersistedCustomRule, …) сохранены
// как алиасы — это снижает шум в callsite'ах wizard'а; функционально
// всё через core/state.
package models

import (
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/constants"
)

// WizardStateFile — алиас на корневую модель core/state.
//
// Wizard работает с этим типом в RAM (поля parser_config / connections /
// custom_rules / vars / dns_options); сохранение на диск всегда v5
// через corestate.Save.
type WizardStateFile = corestate.State

// Алиасы на типы корневой модели — чтобы wizardmodels.X-обращения
// сохранили знакомую сигнатуру.
type (
	ConfigParam         = corestate.ConfigParam
	PersistedSettingVar = corestate.SettingVar
	PersistedCustomRule = corestate.CustomRule
	// SPEC 060: PersistedDNSState is v5-legacy DNSOptions shape (with
	// []json.RawMessage Servers/Rules). After collapse, core/state.DNSOptions
	// is the v6 canonical shape — so PersistedDNSState points at the renamed
	// state.LegacyDNSOptionsV5 to preserve callsite expectations.
	PersistedDNSState = corestate.LegacyDNSOptionsV5

	// SPEC 052 phase 7 / SPEC 118 W1: канонические источники v7 в wizard
	// model. ConnectionsSection из алиасов удалена — секция стала приватной
	// формой v6-парсера core/state; модель живёт на плоском корне
	// (Sources/Directions).
	Source          = corestate.Source
	SourceKind      = corestate.SourceKind
	Node            = corestate.Node
	NodeLink        = corestate.NodeLink
	Origin          = corestate.Origin
	AutoGroup       = corestate.AutoGroup
	FolderReplace   = corestate.FolderReplace
	TagPolicy       = corestate.TagPolicy
	FetchWarning    = corestate.FetchWarning
	SubUpdateStatus = corestate.SubUpdateStatus
	SubMeta         = corestate.SubMeta
	UserInfo        = corestate.UserInfo
	UpdateSpec      = corestate.UpdateSpec
)

// Re-export SourceKind constants for UI.
const (
	OriginKindURI     = corestate.OriginKindURI
	OriginKindWGIni   = corestate.OriginKindWGIni
	OriginKindSingbox = corestate.OriginKindSingbox
	OriginKindXray    = corestate.OriginKindXray

	SourceKindServer       = corestate.SourceKindServer
	SourceKindChain        = corestate.SourceKindChain
	SourceKindAuto         = corestate.SourceKindAuto
	SourceKindFolder       = corestate.SourceKindFolder
	SourceKindSubscription = corestate.SourceKindSubscription
	// SourceKindUnsupported — запись тела, которую не удалось разобрать.
	// Живёт только в составе контейнера, но реестр видов окна источника
	// обязан называть её явно: вид, не названный ни одной веткой, достаётся
	// чужой по остаточному принципу (дыра Д3).
	SourceKindUnsupported = corestate.SourceKindUnsupported
)

// WizardStateVersion — для callsite'ов которые используют это для
// инициализации; теперь равно core/state.SchemaVersion (v5).
const WizardStateVersion = corestate.SchemaVersion

// MaxStateIDLength — максимальная длина ID состояния.
const MaxStateIDLength = 50

// StateFileName — имя файла текущего состояния.
const StateFileName = constants.WizardStateFileName

// stateIDRegex — допустимые символы для ID состояния.
var stateIDRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// WizardStateMetadata — метаданные состояния для списка.
type WizardStateMetadata struct {
	ID        string    `json:"id"`
	Comment   string    `json:"comment,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	IsCurrent bool      `json:"is_current"`
}

// ValidateStateID проверяет валидность ID состояния.
func ValidateStateID(id string) error {
	if id == "" {
		return fmt.Errorf("state ID cannot be empty")
	}
	if len(id) > MaxStateIDLength {
		return fmt.Errorf("state ID exceeds maximum length of %d characters", MaxStateIDLength)
	}
	if !stateIDRegex.MatchString(id) {
		return fmt.Errorf("state ID can only contain letters (a-z, A-Z), numbers (0-9), hyphen (-), and underscore (_)")
	}
	return nil
}

// PersistedCustomRuleToRuleState — конвертер core/state CustomRule → wizard RuleState.
//
// (раньше был метод (*PersistedCustomRule).ToRuleState; после алиаса на
// corestate.CustomRule методы больше не привязать — переносим в free-function.)
func PersistedCustomRuleToRuleState(pcr *PersistedCustomRule) *RuleState {
	if pcr == nil {
		return nil
	}
	rule := pcr.Rule
	if rule == nil {
		rule = make(map[string]interface{})
	}
	ruleType := pcr.Type
	if !isKnownRuleType(ruleType) {
		ruleType = DetermineRuleType(rule)
	}
	tsr := wizardtemplate.TemplateSelectableRule{
		Label:           pcr.Label,
		Description:     pcr.Description,
		Rule:            rule,
		DefaultOutbound: pcr.DefaultOutbound,
		HasOutbound:     pcr.HasOutbound,
		Params:          pcr.Params,
	}
	if ruleType == RuleTypeSRS && len(pcr.RuleSet) > 0 {
		tsr.RuleSets = pcr.RuleSet
	}
	// Правило из нескольких частей (контракт 1.1.215): части едут в модель
	// как есть; выхода, DNS и наборов у него нет.
	if len(pcr.Rules) > 0 {
		tsr.Rules = cloneRuleParts(pcr.Rules)
		// Части с `@outbound` ведут в Направление правила (контракт 1.1.216):
		// у такого правила обычный выбор Direction.
		if corestate.PartsUseOut(tsr.Rules) {
			tsr.HasOutbound = true
			return &RuleState{Rule: tsr, Enabled: pcr.Enabled, SelectedOutbound: pcr.SelectedOutbound}
		}
		tsr.HasOutbound = false
		return &RuleState{Rule: tsr, Enabled: pcr.Enabled}
	}
	return &RuleState{
		Rule:             tsr,
		Enabled:          pcr.Enabled,
		SelectedOutbound: pcr.SelectedOutbound,
		DNS:              corestate.CloneRuleDNS(pcr.DNS),
		SrsOptions:       pcr.SrsOptions.Clone(),
	}
}

// ToPersistedCustomRule — конвертер RuleState (UI) → core/state форма.
func ToPersistedCustomRule(ruleState *RuleState) PersistedCustomRule {
	ruleType := DetermineRuleType(ruleState.Rule.Rule)
	p := PersistedCustomRule{
		Label:            ruleState.Rule.Label,
		Type:             ruleType,
		Enabled:          ruleState.Enabled,
		SelectedOutbound: ruleState.SelectedOutbound,
		Description:      ruleState.Rule.Description,
		Rule:             ruleState.Rule.Rule,
		DefaultOutbound:  ruleState.Rule.DefaultOutbound,
		HasOutbound:      ruleState.Rule.HasOutbound,
		DNS:              corestate.CloneRuleDNS(ruleState.DNS),
		SrsOptions:       ruleState.SrsOptions.Clone(),
	}
	if len(ruleState.Rule.Params) > 0 {
		p.Params = make(map[string]interface{}, len(ruleState.Rule.Params))
		for k, v := range ruleState.Rule.Params {
			p.Params[k] = v
		}
	}
	if ruleType == RuleTypeSRS && len(ruleState.Rule.RuleSets) > 0 {
		p.RuleSet = ruleState.Rule.RuleSets
	}
	if IsMultiPartRule(ruleState) {
		p.Rules = cloneRuleParts(ruleState.Rule.Rules)
		p.SelectedOutbound = ""
		p.HasOutbound = false
		if RulePartsUseOut(ruleState) {
			p.SelectedOutbound = ruleState.SelectedOutbound
			p.HasOutbound = true
		}
		p.DNS = nil
		p.SrsOptions = corestate.RuleSetOptions{}
	}
	return p
}

// IsMultiPartRule — пользовательское правило из нескольких частей (контракт
// 1.1.215): тело — массив правил ядра (Rule.Rules), Direction, DNS-зеркала и
// наборов по ссылке у него нет. Части как есть уходят в state и в конфиг.
func IsMultiPartRule(rs *RuleState) bool {
	return rs != nil && len(rs.Rule.Rules) > 0
}

// RulePartsUseOut — правило из частей, где хоть одна часть ведёт в
// Направление правила (`"outbound": "@outbound"`, контракт 1.1.216): у него
// обычный выбор Direction, значение уходит в vars.outbound записи.
func RulePartsUseOut(rs *RuleState) bool {
	return IsMultiPartRule(rs) && corestate.PartsUseOut(rs.Rule.Rules)
}

// RulePartsOutChoice — выбранное Направление частей с `@outbound`; негодный
// выбор (пусто, reject, drop) — пусто: такое правило не выпускается, а строка
// списка его помечает.
func RulePartsOutChoice(rs *RuleState) string {
	if !RulePartsUseOut(rs) {
		return ""
	}
	if out := GetEffectiveOutbound(rs); corestate.PartsOutUsable(out) {
		return out
	}
	return ""
}

// RulePartsWithOut — копия частей с выбранным Направлением на месте `@outbound`.
func RulePartsWithOut(rs *RuleState) []map[string]interface{} {
	parts := cloneRuleParts(rs.Rule.Rules)
	corestate.SubstitutePartsOut(parts, RulePartsOutChoice(rs))
	return parts
}

// cloneRuleParts — глубокая копия частей (модель и state не делят карты).
func cloneRuleParts(in []map[string]interface{}) []map[string]interface{} {
	if in == nil {
		return nil
	}
	out := make([]map[string]interface{}, 0, len(in))
	for _, p := range in {
		b, err := json.Marshal(p)
		if err != nil {
			out = append(out, p)
			continue
		}
		var c map[string]interface{}
		if json.Unmarshal(b, &c) != nil {
			c = p
		}
		out = append(out, c)
	}
	return out
}

// Известные константы типов правил (мост на corestate.RuleType*).
const (
	RuleTypeIPS       = corestate.RuleTypeIPS
	RuleTypeURLs      = corestate.RuleTypeURLs
	RuleTypeProcesses = corestate.RuleTypeProcesses
	RuleTypeSRS       = corestate.RuleTypeSRS
	RuleTypeRaw       = corestate.RuleTypeRaw
)

func isKnownRuleType(s string) bool { return corestate.IsKnownRuleType(s) }

// DetermineRuleType — legacy-тип правила (поле `type` вида CustomRule state
// v6) по содержимому rule. Форма правила типов больше не знает (SPEC 188: тело
// — стопка условий); тип нужен только переносу legacy-вида: srs-правило
// держит адреса наборов в RuleSet.
func DetermineRuleType(rule map[string]interface{}) string {
	if rule == nil {
		return RuleTypeRaw
	}
	// SPEC 188: ссылки на наборы внутри тела (`refs`) — вид srs.
	if len(corestate.BodyRefs(rule)) > 0 {
		return RuleTypeSRS
	}
	hasIP := hasKey(rule, "ip_cidr")
	hasDomain := hasKey(rule, "domain") || hasKey(rule, "domain_suffix") || hasKey(rule, "domain_keyword") || hasKey(rule, "domain_regex")
	hasProcess := hasKey(rule, "process_name") || hasKey(rule, "process_path_regex")
	hasRuleSet := hasKey(rule, "rule_set")
	if hasIP && !hasDomain && !hasProcess && !hasRuleSet {
		return RuleTypeIPS
	}
	if hasDomain && !hasIP && !hasProcess && !hasRuleSet {
		return RuleTypeURLs
	}
	if hasProcess && !hasIP && !hasDomain && !hasRuleSet {
		return RuleTypeProcesses
	}
	if hasRuleSet && !hasIP && !hasDomain && !hasProcess {
		return RuleTypeSRS
	}
	return RuleTypeRaw
}

func hasKey(m map[string]interface{}, key string) bool {
	_, ok := m[key]
	return ok
}
