// File import_rules.go — правила импорта подписки в модели (SPEC 213): какие
// действуют и применены ли они к нынешним узлам. Сам движок —
// core/config/importrules, применение — core/config/import_rules.go.
package state

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"singbox-launcher/core/config/importrules"
)

// ImportRulesOn — общий тумблер набора правил; не задан — включён.
func (s *Source) ImportRulesOn() bool {
	return s.ImportRulesEnabled == nil || *s.ImportRulesEnabled
}

// SetImportRulesOn пишет тумблер; «включён» — умолчание и ключа не оставляет.
func (s *Source) SetImportRulesOn(on bool) {
	if on {
		s.ImportRulesEnabled = nil
		return
	}
	s.ImportRulesEnabled = &on
}

// ActiveImportRules — правила, которые применит следующее обновление.
func (s *Source) ActiveImportRules() []importrules.Rule {
	if s == nil || s.Kind != SourceKindSubscription || !s.ImportRulesOn() {
		return nil
	}
	return importrules.Active(s.ImportRules)
}

// ImportRulesFingerprint — отпечаток действующих правил; "" — их нет.
func (s *Source) ImportRulesFingerprint() string {
	rules := s.ActiveImportRules()
	if len(rules) == 0 {
		return ""
	}
	raw, err := json.Marshal(rules)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

// ImportRulesStale — узлы получены с другим набором правил: нынешний
// применит только обновление подписки.
func (s *Source) ImportRulesStale() bool {
	if s == nil || s.Kind != SourceKindSubscription || len(s.Nodes) == 0 {
		return false
	}
	applied := ""
	if s.UpdateStatus != nil {
		applied = s.UpdateStatus.ImportRulesApplied
	}
	return applied != s.ImportRulesFingerprint()
}

// NodeEmitTag — имя узла на входе тег-политики: имя от правила импорта (у
// узла подписки), иначе сырой тег.
func (s *Source) NodeEmitTag(n *Node) string {
	if s != nil && s.Kind == SourceKindSubscription && n.RuleTag != "" {
		return n.RuleTag
	}
	return n.Tag
}
