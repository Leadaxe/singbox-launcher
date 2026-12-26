package build

import (
	"encoding/json"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
)

// DirectionServerCount — сколько серверов собралось бы в Направлении tag: члены
// группы после последнего рубежа без опций Направления, двойника `-auto` и
// служебных заглушек. Судит та же генерация состава, что у сборки. ok=false —
// она не удалась, судить не по чему. st не меняется.
func DirectionServerCount(st *state.State, td *template.TemplateData, tag string) (int, bool) {
	if st == nil || td == nil || len(st.Sources) == 0 {
		return 0, false
	}
	pc, opts := probeInput(st, td)
	notServer := map[string]bool{opts.BlockTag: true, opts.DirectTag: true}
	found := false
	for _, d := range pc.ParserConfig.Outbounds {
		if d.Tag != tag || d.Disabled {
			continue
		}
		found = true
		notServer[d.AutoTag()] = true
		for _, t := range d.AddOutbounds {
			notServer[strings.TrimSpace(t)] = true
		}
	}
	if !found {
		return 0, false
	}
	for _, t := range opts.SystemTags {
		notServer[t] = true
	}
	res, err := config.GenerateOutboundsFromParserConfig(pc, map[string]int{}, nil, opts)
	if err != nil || res == nil {
		return 0, false
	}
	members, ok := GroupMembersAfterSanitize(res.OutboundsJSON, res.EndpointsJSON, opts.SystemTags, tag)
	if !ok {
		return 0, true // группы в итоге нет — в Направлении нет ничего
	}
	n := 0
	for _, m := range members {
		if m != "" && !notServer[m] {
			n++
		}
	}
	return n, true
}

// FoldServerCount — сколько серверов останется после сборки в группе tag — свёртке
// папки или подписки. twin — вторая группа той же свёртки, сервером не считается.
func FoldServerCount(st *state.State, td *template.TemplateData, tag, twin string) int {
	pc, opts := probeInput(st, td)
	res, err := config.GenerateOutboundsFromParserConfig(pc, map[string]int{}, nil, opts)
	if err != nil || res == nil {
		return 0
	}
	members, _ := GroupMembersAfterSanitize(res.OutboundsJSON, res.EndpointsJSON, opts.SystemTags, tag)
	n := 0
	for _, m := range members {
		if m != "" && m != twin {
			n++
		}
	}
	return n
}

// probeInput — вход генератора для пробы: состояние не меняется, на диск ничего не
// идёт.
func probeInput(st *state.State, td *template.TemplateData) (*configtypes.ParserConfig, config.DirectionBuildOptions) {
	target := TargetSpecFromState(st)
	pc := generatorInput(st, td, target, false)
	if target.IsRemote() {
		pc.BuildTarget = &configtypes.BuildTarget{GOOS: target.GOOS}
		if CoreVersionForTarget != nil {
			pc.BuildTarget.CoreVersion = CoreVersionForTarget(target)
		}
	}
	settings := make(map[string]string, len(st.Vars))
	for _, v := range st.Vars {
		settings[v.Name] = v.Value
	}
	opts := config.NewDirectionBuildOptions(td, settings, target)
	opts.DryRun = true
	return pc, opts
}

// DirectionIssues — настройки включённых Направлений состояния, которые сборка не
// выполнит (config.DirectionIssues), по тегу. st не меняется.
func DirectionIssues(st *state.State, td *template.TemplateData) map[string][]config.DirectionIssue {
	if st == nil || td == nil || len(st.Sources) == 0 {
		return nil
	}
	pc, opts := probeInput(st, td)
	res, err := config.GenerateOutboundsFromParserConfig(pc, map[string]int{}, nil, opts)
	if err != nil || res == nil {
		return nil
	}
	out := map[string][]config.DirectionIssue{}
	for _, issue := range res.DirectionIssues {
		out[issue.Tag] = append(out[issue.Tag], issue)
	}
	for _, g := range leftOutOf(res, opts.SystemTags) {
		for i := range st.Directions {
			if d := &st.Directions[i]; g.Group == d.Tag || g.Group == d.AutoTag() {
				out[d.Tag] = append(out[d.Tag], config.DirectionIssue{Tag: d.Tag, Kind: config.DirectionLeftOut, LeftOut: g})
			}
		}
	}
	return out
}

// GroupMembersAfterSanitize — состав группы tag, каким он уйдёт в
// config.json: сгенерированные outbounds/endpoints проходят финальный рубеж
// (sanitizeOutboundGraph — призраки, пустые группы, кольца), как в
// BuildConfig. systemTags — теги шаблона и активных пресетов (direct-out,
// block-out…): законные цели ссылок. ok=false — группы в итоге нет.
//
// Нужна проверке сохранения detour на главное Направление (контракт
// 1.1.221): судить «останется ли в нём сервер» надо по итоговому составу, а
// не по выходу генератора — кольцо через двойник `-auto` рвёт именно рубеж.
// Перезапись detour цепочкой (правило 7) не учитывается: она зависит от
// версии ядра цели и состав Направлений не меняет.
func GroupMembersAfterSanitize(outbounds, endpoints, systemTags []string, tag string) ([]string, bool) {
	sanitized, _ := sanitizeGenerated(outbounds, endpoints, systemTags, debuglog.WarnLog)
	if sanitized == nil {
		return nil, false
	}
	for _, raw := range sanitized.Outbounds {
		_, jsonPart := splitEntryComment(string(raw))
		var ob struct {
			Tag       string   `json:"tag"`
			Outbounds []string `json:"outbounds"`
		}
		if json.Unmarshal([]byte(strings.TrimRight(strings.TrimSpace(jsonPart), ",")), &ob) != nil || ob.Tag != tag {
			continue
		}
		return ob.Outbounds, true
	}
	return nil, false
}

// sanitizeGenerated — выход генератора после последнего рубежа и его потери.
func sanitizeGenerated(outbounds, endpoints, systemTags []string, warn warnFunc) (*ParsedCache, graphLosses) {
	cache := &ParsedCache{}
	for _, list := range []struct {
		in  []string
		out *[]json.RawMessage
	}{{outbounds, &cache.Outbounds}, {endpoints, &cache.Endpoints}} {
		for _, s := range list.in {
			cleaned := strings.TrimSpace(strings.TrimRight(s, ",\n\r\t "))
			if cleaned != "" {
				*list.out = append(*list.out, json.RawMessage(cleaned))
			}
		}
	}
	finalTags := collectAllFinalOutboundTags(BuildContext{Cache: cache}, nil)
	for _, t := range systemTags {
		finalTags[t] = true
	}
	return sanitizeGraph(cache, finalTags, nil, false, warn)
}
