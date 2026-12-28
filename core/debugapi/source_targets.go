package debugapi

import (
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
)

// sourceTargets — цели папок и подписок; вызовы в них — той цели, чьё состояние acc.
func (s *Server) sourceTargets(acc stateAccess, st *state.State) map[string]*stateedit.SourceTarget {
	api := ""
	if acc.owner != "" {
		api = "/remote/machines/" + acc.owner
	}
	return stateedit.SourceTargets(st, s.editTemplate(), api)
}

// fillSourceTargets дописывает rule_target и make_group папкам и подпискам готового
// ответа.
func (s *Server) fillSourceTargets(acc stateAccess, st *state.State, out map[string]any) {
	var targets map[string]*stateedit.SourceTarget
	of := func(id string) *stateedit.SourceTarget {
		if targets == nil {
			targets = s.sourceTargets(acc, st)
		}
		return targets[id]
	}
	if v, ok := out["folder"].(stateedit.FolderView); ok {
		v.SourceTarget = of(v.ID)
		out["folder"] = v
	}
	if v, ok := out["subscription"].(stateedit.SubscriptionView); ok {
		v.SourceTarget = of(v.ID)
		out["subscription"] = v
	}
	if list, ok := out["folders"].([]stateedit.FolderView); ok {
		for i := range list {
			list[i].SourceTarget = of(list[i].ID)
		}
	}
	if list, ok := out["subscriptions"].([]stateedit.SubscriptionView); ok {
		for i := range list {
			list[i].SourceTarget = of(list[i].ID)
		}
	}
}

// overviewSource — папка или подписка в сводке, рядом с Направлениями: правило ведут
// и на неё.
type overviewSource struct {
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Enabled bool   `json:"enabled"`
	*stateedit.SourceTarget
}

func (s *Server) overviewSources(acc stateAccess, st *state.State) []overviewSource {
	out := []overviewSource{}
	targets := s.sourceTargets(acc, st)
	for i := range st.Sources {
		src := &st.Sources[i]
		if t := targets[src.ID]; t != nil {
			out = append(out, overviewSource{Kind: string(src.Kind), Title: src.DisplayName(), Enabled: src.Enabled, SourceTarget: t})
		}
	}
	return out
}
