// File record_clone.go — копии записей состояния: узлов и источников, правил
// и DNS.
package state

import (
	"encoding/json"
)

// Clone — полная копия узла: общих с оригиналом указателей, карт и срезов
// нет. nil остаётся nil, пустой список — пустым: от этого зависят байты
// state.json. Новое ссылочное поле добавлять сюда — забытое ловит
// TestCloneSharesNothing.
func (n Node) Clone() Node {
	n.Origin = clonePtr(n.Origin)
	n.Body = cloneSlice(n.Body)
	n.Detour = clonePtr(n.Detour)
	n.HandshakeDetour = clonePtr(n.HandshakeDetour)
	n.Hops = cloneSlice(n.Hops)
	if n.Group != nil {
		g := *n.Group
		g.Default = clonePtr(g.Default)
		g.Members = cloneSlice(g.Members)
		g.Strategy = *g.Strategy.Clone()
		n.Group = &g
	}
	n.TaildropDoubleCopy = clonePtr(n.TaildropDoubleCopy)
	n.WarpProfile = clonePtr(n.WarpProfile)
	n.Warnings = cloneSlice(n.Warnings)
	for i := range n.Warnings {
		w := &n.Warnings[i]
		w.Params = cloneMap(w.Params)
		w.Applied = clonePtr(w.Applied)
	}
	n.RuleChanges = cloneSlice(n.RuleChanges)
	return n
}

// Clone — полная копия источника вместе с его узлами, на тех же условиях, что
// Node.Clone.
func (s Source) Clone() Source {
	s.Node = s.Node.Clone()
	s.TagPolicy = clonePtr(s.TagPolicy)
	s.Nodes = cloneSlice(s.Nodes)
	for i := range s.Nodes {
		s.Nodes[i] = s.Nodes[i].Clone()
	}
	if s.Replace != nil {
		r := *s.Replace
		r.Strategy = r.Strategy.Clone()
		s.Replace = &r
	}
	s.Identity = s.Identity.Clone()
	s.Skip = cloneSlice(s.Skip)
	for i := range s.Skip {
		s.Skip[i] = cloneMap(s.Skip[i])
	}
	s.ImportRules = cloneSlice(s.ImportRules)
	for i := range s.ImportRules {
		s.ImportRules[i] = s.ImportRules[i].Clone()
	}
	s.ImportRulesEnabled = clonePtr(s.ImportRulesEnabled)
	if s.Update != nil {
		u := *s.Update
		u.AutoRefresh = clonePtr(u.AutoRefresh)
		s.Update = &u
	}
	if s.Meta != nil {
		m := *s.Meta
		m.UserInfo = clonePtr(m.UserInfo)
		m.ProviderAnnounce = clonePtr(m.ProviderAnnounce)
		s.Meta = &m
	}
	if s.UpdateStatus != nil {
		us := *s.UpdateStatus
		us.Warnings = cloneSlice(us.Warnings)
		for i := range us.Warnings {
			us.Warnings[i].Params = cloneMap(us.Warnings[i].Params)
		}
		s.UpdateStatus = &us
	}
	s.PendingDisabled = cloneSlice(s.PendingDisabled)
	return s
}

// clonePtr — свой экземпляр значения без вложенных ссылок.
func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneSlice[S ~[]T, T any](in S) S {
	if in == nil {
		return nil
	}
	return append(make(S, 0, len(in)), in...)
}

func cloneMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// CloneRule / CloneDNSServer / CloneDNSRule — копии записей для тех, кто
// уносит их за пределы состояния (экспорт бэкапа 1.0 пишет в файл СНИМОК
// момента, и общий с состоянием указатель сделал бы файл окном в живые
// данные).
//
// Публичные обёртки, а не переименование внутренних: внутри пакета копии
// зовутся десятком мест, и смена имени была бы шумом без смысла.
func CloneRule(r Rule) Rule { return cloneRule(r) }

func CloneDNSServer(s DNSServer) DNSServer {
	out := s
	out.Vars = cloneStringMap(s.Vars)
	out.Body = cloneJSONMap(s.Body)
	return out
}

// cloneStringMap — копия карты значений переменных записи; nil и пустая
// дают nil (пустой объект не пишется, SPEC 129 Н1).
func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func CloneDNSRule(r DNSRule) DNSRule {
	out := r
	out.Body = cloneJSONMap(r.Body)
	return out
}

// cloneRule — копия записи правила с отдельным телом.
func cloneRule(r Rule) Rule {
	out := r
	if r.Num != nil {
		v := *r.Num
		out.Num = &v
	}
	// Ссылки записи — старая форма (до v9): после NormalizeRuleRecord пусты,
	// но входы до нормализации (бэкап) обязаны донести их до неё.
	if len(r.Refs) > 0 {
		out.Refs = append([]string(nil), r.Refs...)
	}
	if len(r.Vars) > 0 {
		vars := make(map[string]string, len(r.Vars))
		for k, v := range r.Vars {
			vars[k] = v
		}
		out.Vars = vars
	}
	if r.UpdateIntervalHours != nil {
		v := *r.UpdateIntervalHours
		out.UpdateIntervalHours = &v
	}
	out.DNS = CloneRuleDNS(r.DNS)
	if len(r.Body) > 0 {
		out.Body = append(json.RawMessage(nil), r.Body...)
	}
	return out
}

// cloneJSONMap — поверхностно-глубокая копия карты тела (значения приезжают из
// JSON и переиспользуются только на чтение; копируется верхний уровень).
func cloneJSONMap(in map[string]interface{}) map[string]interface{} {
	if in == nil {
		return nil
	}
	out := make(map[string]interface{}, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
