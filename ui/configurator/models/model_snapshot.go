// File model_snapshot.go — снимок модели для фоновой работы.
package models

import (
	"encoding/json"

	"singbox-launcher/core/config/configtypes"
	corestate "singbox-launcher/core/state"
)

// Snapshot — копия модели, которую фоновая горутина читает и правит, пока
// пользователь работает с окном. Снимать только в UI-потоке.
//
// С моделью снимок делит то, что не правят на месте, а заменяют целиком:
// шаблон и результаты последнего разбора. Пула узлов в снимке нет — это
// производная для окна, сборка его не читает. Новое ссылочное поле модели,
// которое правится на месте, копировать здесь.
func (m *WizardModel) Snapshot() *WizardModel {
	if m == nil {
		return nil
	}
	s := *m
	s.NodePool, s.NodePoolBySource, s.SourceNodeCounts = nil, nil, nil
	s.AvailableOutboundsMemoRev, s.AvailableOutboundsMemoTags = 0, nil
	s.FinalTagHoldersMemoRev, s.FinalTagHoldersMemoSystem, s.FinalTagHoldersMemo = 0, "", nil

	s.Sources = SnapshotSources(m.Sources)
	if m.GlobalOutbounds != nil {
		s.GlobalOutbounds = make([]configtypes.Direction, len(m.GlobalOutbounds))
		for i := range m.GlobalOutbounds {
			s.GlobalOutbounds[i] = snapshotDirection(m.GlobalOutbounds[i])
		}
	}
	if m.WarpAccounts != nil {
		w := *m.WarpAccounts
		if w.WG != nil {
			wg := *w.WG
			w.WG = &wg
		}
		if w.Masque != nil {
			masque := *w.Masque
			w.Masque = &masque
		}
		s.WarpAccounts = &w
	}
	s.LatePresetsSeeded = snapshotSlice(m.LatePresetsSeeded)

	// Замена цели правила узнаёт своё правило по указателю: ссылки ведут на
	// копии.
	copies := make(map[*RuleState]*RuleState, len(m.CustomRules))
	s.SelectableRuleStates = snapshotRules(m.SelectableRuleStates, copies)
	s.CustomRules = snapshotRules(m.CustomRules, copies)
	s.RuleTargetResets = snapshotSlice(m.RuleTargetResets)
	for i := range s.RuleTargetResets {
		s.RuleTargetResets[i].Rule = snapshotRule(s.RuleTargetResets[i].Rule, copies)
	}
	s.PresetRefs = snapshotSlice(m.PresetRefs)
	for i := range s.PresetRefs {
		s.PresetRefs[i] = s.PresetRefs[i].Clone()
	}
	s.RuleOrder = snapshotSlice(m.RuleOrder)

	s.DNSServers = snapshotSlice(m.DNSServers)
	for i := range s.DNSServers {
		s.DNSServers[i] = snapshotSlice(s.DNSServers[i])
	}
	s.DNSUserRules = snapshotSlice(m.DNSUserRules)
	for i := range s.DNSUserRules {
		s.DNSUserRules[i].Body = snapshotJSONMap(s.DNSUserRules[i].Body)
	}
	s.DNSRuleOrder = snapshotSlice(m.DNSRuleOrder)
	s.DNSTemplateOverrides = snapshotMap(m.DNSTemplateOverrides)
	s.DNSTemplateListed = snapshotMap(m.DNSTemplateListed)
	s.DNSTemplateVars = snapshotMap(m.DNSTemplateVars)
	for tag, vars := range s.DNSTemplateVars {
		s.DNSTemplateVars[tag] = snapshotMap(vars)
	}
	s.SettingsVars = snapshotMap(m.SettingsVars)
	return &s
}

// SnapshotSources — копия источников без общих с моделью данных.
func SnapshotSources(in []corestate.Source) []corestate.Source {
	out := snapshotSlice(in)
	for i := range out {
		out[i] = out[i].Clone()
	}
	return out
}

func snapshotDirection(d configtypes.Direction) configtypes.Direction {
	d.Options = snapshotJSONMap(d.Options)
	d.Filters = snapshotJSONMap(d.Filters)
	d.PreferredDefault = snapshotJSONMap(d.PreferredDefault)
	d.AddOutbounds = snapshotSlice(d.AddOutbounds)
	d.Auto = d.Auto.Clone()
	d.Updates = snapshotSlice(d.Updates)
	for i := range d.Updates {
		d.Updates[i].Patch = snapshotJSONMap(d.Updates[i].Patch)
	}
	return d
}

func snapshotRules(in []*RuleState, copies map[*RuleState]*RuleState) []*RuleState {
	out := snapshotSlice(in)
	for i := range out {
		out[i] = snapshotRule(out[i], copies)
	}
	return out
}

func snapshotRule(r *RuleState, copies map[*RuleState]*RuleState) *RuleState {
	if r == nil {
		return nil
	}
	if c := copies[r]; c != nil {
		return c
	}
	c := *r
	c.Rule.Platforms = snapshotSlice(r.Rule.Platforms)
	c.Rule.RuleSets = snapshotSlice(r.Rule.RuleSets)
	for i := range c.Rule.RuleSets {
		c.Rule.RuleSets[i] = snapshotSlice(c.Rule.RuleSets[i])
	}
	c.Rule.Rule = snapshotJSONMap(r.Rule.Rule)
	c.Rule.Rules = snapshotSlice(r.Rule.Rules)
	for i := range c.Rule.Rules {
		c.Rule.Rules[i] = snapshotJSONMap(c.Rule.Rules[i])
	}
	c.Rule.Params = snapshotJSONMap(r.Rule.Params)
	if r.Num != nil {
		n := *r.Num
		c.Num = &n
	}
	if r.DNS != nil {
		dns := *r.DNS
		dns.FixedIPs = snapshotSlice(r.DNS.FixedIPs)
		c.DNS = &dns
	}
	c.SrsOptions = r.SrsOptions.Clone()
	copies[r] = &c
	return &c
}

// nil остаётся nil, пустое — пустым: от этого зависят байты state.json.
func snapshotSlice[S ~[]T, T any](in S) S {
	if in == nil {
		return nil
	}
	return append(make(S, 0, len(in)), in...)
}

func snapshotMap[V any](in map[string]V) map[string]V {
	if in == nil {
		return nil
	}
	out := make(map[string]V, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func snapshotJSONMap(in map[string]interface{}) map[string]interface{} {
	out := snapshotMap(in)
	for k, v := range out {
		out[k] = snapshotJSON(v)
	}
	return out
}

// snapshotJSON копирует вложенные карты и списки тела; типы значений те же.
func snapshotJSON(v interface{}) interface{} {
	switch t := v.(type) {
	case map[string]interface{}:
		return snapshotJSONMap(t)
	case []interface{}:
		out := snapshotSlice(t)
		for i := range out {
			out[i] = snapshotJSON(out[i])
		}
		return out
	case []map[string]interface{}:
		out := snapshotSlice(t)
		for i := range out {
			out[i] = snapshotJSONMap(out[i])
		}
		return out
	case []string:
		return snapshotSlice(t)
	case map[string]string:
		return snapshotMap(t)
	case json.RawMessage:
		return snapshotSlice(t)
	}
	return v
}
