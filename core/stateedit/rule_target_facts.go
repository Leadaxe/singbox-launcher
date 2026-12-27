package stateedit

// Папка и подписка как цель правила — словами API (SPEC 205 §14): имя, которое
// ставится в outbound, или готовый вызов, после которого оно появится. Поля те же,
// что у L×Box (задача 790).

import (
	"net/url"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// APICall — готовый вызов API.
type APICall struct {
	Method string         `json:"method"`
	Path   string         `json:"path"`
	Body   map[string]any `json:"body"`
}

// SourceTarget — папка или подписка целиком как цель.
type SourceTarget struct {
	// RuleTarget — имя её группы; nil — сейчас она не цель.
	RuleTarget *string `json:"rule_target"`
	// MakeGroup — чем сделать её группой; имя в нём свободно, и правило на него
	// ставится той же пачкой. nil — нечем: источник выключен, в нём нет включённых
	// серверов или имя его группы занято.
	MakeGroup *APICall `json:"make_group,omitempty"`
}

// SourceTargets — цели всех папок и подписок состояния по id.
func SourceTargets(st *state.State, td *template.TemplateData, api string) map[string]*SourceTarget {
	out := map[string]*SourceTarget{}
	built := builtFolds(st, td)
	var taken func(name string) bool
	for i := range st.Sources {
		s := &st.Sources[i]
		if s.Kind != state.SourceKindFolder && s.Kind != state.SourceKindSubscription {
			continue
		}
		v := &SourceTarget{}
		out[s.ID] = v
		if !s.Enabled || FoldServers(s) == 0 {
			continue
		}
		if tag, ok := built[i]; ok {
			v.RuleTarget = &tag
			continue
		}
		if len(FoldTags(s)) > 0 {
			continue
		}
		if taken == nil {
			taken = groupNamesTaken(st, td)
		}
		title := strings.TrimSpace(s.DisplayName())
		if title == "" {
			title = "Group"
		}
		v.MakeGroup = &APICall{
			Method: "PATCH", Path: api + containerPath(string(s.Kind)) + url.QueryEscape(s.ID),
			Body: map[string]any{FoldField: map[string]any{"mode": state.FolderReplaceAuto, "tag": state.FreeName(title, taken)}},
		}
	}
	return out
}

// builtFolds — имена групп, которые построит сборка, по индексу источника. Спор за
// имя группа проигрывает Направлению, выходу шаблона и группе источника выше
// (PrepareFolderReplaces).
func builtFolds(st *state.State, td *template.TemplateData) map[int]string {
	taken := nameSet{directOutTag: true}
	for _, d := range build.ResolveDirections(st.Directions, td, build.TargetSpecFromState(st)) {
		d := d
		taken.addDirection(&d)
	}
	taken.add(td.SystemOutboundTags()...)
	out := map[int]string{}
	for i := range st.Sources {
		s := &st.Sources[i]
		tags := FoldTags(s)
		if !s.Enabled || len(tags) == 0 {
			continue
		}
		busy := false
		for _, tag := range tags {
			busy = busy || taken[strings.TrimSpace(tag)]
		}
		if busy {
			continue
		}
		taken.add(tags...)
		out[i] = strings.TrimSpace(tags[0])
	}
	return out
}

// groupNamesTaken — занято ли имя для новой группы: корневым именем, целью правила
// или узлом, которому группа сменила бы имя. Названное имя занимает: два источника
// с одним именем получают разные.
func groupNamesTaken(st *state.State, td *template.TemplateData) func(name string) bool {
	names := nameSet{"reject": true, "drop": true}
	for tag := range KnownRuleTargets(st, td) {
		names.add(tag)
	}
	for i := range st.Sources {
		s := &st.Sources[i]
		for j := range s.Nodes {
			if tag, ok := state.NodeLinkFinalTag(s.TagPolicy, s.Nodes[j].Tag); ok {
				names.add(tag)
			}
		}
	}
	return func(name string) bool {
		if names[name] || AutoNameRefusal(st.Directions, name, "tag") != nil {
			return true
		}
		names.add(name)
		return false
	}
}
