package stateedit

// Состояние узла для чтения: в работе ли он и попал ли в собранный конфиг.

import (
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
)

// FinalNodeTags — финальные теги узлов состояния; allSources — как если бы
// выключенные источники были включены.
func FinalNodeTags(s *state.State, allSources bool, systemTags []string) []config.FinalNodeTag {
	nodes, _ := config.FinalNodeTags(namingConfig(s, allSources), systemTags)
	return nodes
}

func namingConfig(s *state.State, allSources bool) *config.ParserConfig {
	pc := &config.ParserConfig{}
	pc.ParserConfig.Outbounds = append([]configtypes.Direction(nil), s.Directions...)
	for i := range s.Sources {
		ps := s.Sources[i].ToProxySourceV4()
		if allSources && ps.Canonical != nil {
			ps.Disabled = false
		}
		pc.ParserConfig.Proxies = append(pc.ParserConfig.Proxies, ps)
	}
	return pc
}

// BuiltConfig — последний собранный конфиг глазами настроек.
type BuiltConfig struct {
	// Tags — теги конфига; nil — конфига нет.
	Tags map[string]bool
	// Stale — настройки новее конфига; nil — неизвестно.
	Stale *bool
	// Dropped — почему узел не вошёл, по финальному тегу; Reported — отчёт этой
	// сборки ещё есть (он живёт в памяти лаунчера).
	Dropped  map[string]string
	Reported bool
}

// InConfig — попал ли узел в собранный конфиг.
type InConfig struct {
	// InConfig — о последней сборке, даже если настройки новее её; nil —
	// собранного конфига нет.
	InConfig *bool `json:"in_config"`
	// ConfigTag — имя узла в конфиге, если оно не равно его тегу.
	ConfigTag string `json:"config_tag,omitempty"`
	// Because — почему включённый узел не вошёл.
	Because []string `json:"not_in_config_because,omitempty"`
}

// NodeState — строка узла и его место в конфиге.
type NodeState struct {
	ServerView
	InConfig
	// Source — индекс источника.
	Source int `json:"-"`
}

// Причина, когда назвать её нечем.
const (
	whyStale    = "the settings were changed after the last build: the server may have been added or switched on since, rebuild the config"
	whyUnknown  = "the reason is not known: the last build did not name it"
	whyNoReport = "the reason is not known: the report of the build is gone, rebuild the config to get it"
)

// NodeStates — все узлы состояния по порядку: корневые, члены папок и подписок,
// любого вида. Имена в конфиге раздаёт та же эмиссия, что и у сборки.
func NodeStates(st *state.State, systemTags []string, built BuiltConfig) []NodeState {
	type key struct {
		source int
		raw    string
	}
	tagsOf := func(all bool) (map[key][]string, map[string]bool) {
		out, taken := map[key][]string{}, map[string]bool{}
		for _, t := range FinalNodeTags(st, all, systemTags) {
			k := key{t.Source, t.Raw}
			out[k] = append(out[k], t.Tag)
			taken[t.Tag] = true
		}
		return out, taken
	}
	tags, taken := tagsOf(false)
	var offTags map[key][]string
	for i := range st.Sources {
		if !st.Sources[i].Enabled {
			offTags, _ = tagsOf(true)
			break
		}
	}
	broken := map[int]map[string]string{}
	fresh := built.Stale != nil && !*built.Stale

	place := func(n *state.Node, i int, on bool) InConfig {
		no := false
		var p InConfig
		if built.Tags == nil {
			return p
		}
		p.InConfig = &no
		final := ""
		if n.Kind == state.SourceKindChain { // имя цепочки не меняется
			final = strings.TrimSpace(n.Tag)
		} else {
			names := tags
			if !st.Sources[i].Enabled {
				names = offTags
			}
			k := key{i, n.Tag}
			if list := names[k]; len(list) > 0 {
				final, names[k] = list[0], list[1:] // тёзки идут в порядке списка
			}
			if !st.Sources[i].Enabled && taken[final] {
				final = "" // имя отдано включённому узлу
			}
		}
		if !on && fresh {
			return p
		}
		if final != "" && built.Tags[final] {
			yes := true
			p.InConfig = &yes
			if final != n.Tag {
				p.ConfigTag = final
			}
			return p
		}
		if !on {
			return p
		}
		because := whyUnknown
		switch {
		case n.IsUnsupported() && n.Reason != "":
			because = n.Reason
		case final == "":
			if _, known := broken[i]; !known {
				broken[i] = brokenNodes(st, i)
			}
			if why := broken[i][n.Tag]; why != "" {
				because = "its record cannot be turned into a server: " + why
			}
		case built.Dropped[final] != "":
			because = built.Dropped[final]
		case built.Stale != nil && *built.Stale:
			because = whyStale
		case !built.Reported:
			because = whyNoReport
		}
		p.Because = []string{because}
		return p
	}

	out := []NodeState{}
	for i := range st.Sources {
		src := &st.Sources[i]
		if src.Kind != state.SourceKindFolder && src.Kind != state.SourceKindSubscription {
			v := serverView(&src.Node, nil)
			out = append(out, NodeState{v, place(&src.Node, i, v.Enabled), i})
			continue
		}
		for k := range src.Nodes {
			v := serverView(&src.Nodes[k], src)
			if src.Kind == state.SourceKindSubscription {
				v.Folder = SubscriptionName(src)
			}
			out = append(out, NodeState{v, place(&src.Nodes[k], i, v.Enabled), i})
		}
	}
	return out
}

// brokenNodes — узлы источника, из записи которых outbound не собрать: тег →
// почему.
func brokenNodes(st *state.State, source int) map[string]string {
	ps := st.Sources[source].ToProxySourceV4()
	if ps.Canonical == nil {
		return map[string]string{st.Sources[source].Tag: "it is empty"}
	}
	return config.EmitCanonicalSource(ps, source, map[string]int{}).Broken
}
