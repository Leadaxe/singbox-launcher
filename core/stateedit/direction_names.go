package stateedit

// Имена, которые знает корень конфига, глазами Направления: занят ли тег, что
// можно предложить опцией, какие ссылки ведёт за собой переименование. Одни у
// окна Направления и у Debug API: окно даёт свою несохранённую модель.

import (
	"fmt"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/locale"
)

// Отказы в опциях: Debug API отдаёт их как есть, окно — переводом (ключ локали —
// английский текст).
const (
	DirectionOptionNodeText    = "node %q cannot be added to a Direction directly — use a filter" // l10n-key
	DirectionOptionUnknownText = "option %q not found"                                            // l10n-key
)

// RootNames — откуда берутся корневые имена.
type RootNames struct {
	Sources []state.Source
	// Directions — телом после слияния с шаблоном и пресетами
	// (build.ResolveDirections): автовыбор записи-ссылки виден только там.
	Directions []configtypes.Direction
	// Presets — группы, которые добавляют включённые пресеты.
	Presets  []string
	Template *template.TemplateData
}

// RootNamesOf — имена состояния.
func RootNamesOf(st *state.State, td *template.TemplateData) RootNames {
	n := RootNames{Sources: st.Sources, Template: td,
		Directions: build.ResolveDirections(st.Directions, td, build.TargetSpecFromState(st))}
	if td == nil {
		return n
	}
	for i := range st.Rules {
		r := &st.Rules[i]
		if r.Kind != state.RuleKindPreset || !r.Enabled {
			continue
		}
		for k := range td.Presets {
			if td.Presets[k].ID == r.Ref {
				n.Presets = append(n.Presets, PresetDirectionTags(&td.Presets[k], r.Vars)...)
			}
		}
	}
	return n
}

// PresetDirectionTags — теги групп, которые пресет добавляет (mode пусто или
// add) при выбранных переменных; остальные переменные — по умолчанию.
func PresetDirectionTags(preset *template.Preset, chosen map[string]string) []string {
	vars := make(map[string]string, len(preset.Vars))
	for _, v := range preset.Vars {
		if val := chosen[v.Name]; val != "" {
			vars[v.Name] = val
		} else {
			vars[v.Name] = v.Default
		}
	}
	var out []string
	for _, ob := range preset.Outbounds {
		if (ob.Mode != "" && ob.Mode != "add") || !template.EvalIf(ob.If, ob.IfOr, vars) {
			continue
		}
		tag := ob.Tag
		if strings.HasPrefix(tag, "@") {
			if val, has := vars[tag[1:]]; has {
				tag = val
			}
		}
		if tag != "" {
			out = append(out, tag)
		}
	}
	return out
}

// AutoSelectOf — Направление, чьему автовыбору принадлежит имя `<тег>-auto`; "" —
// ничьё. Имя занято и при выключенном автовыборе: иначе, включённый потом, он молча
// не появился бы. except — Направление, которое не в счёт.
func AutoSelectOf(dirs []configtypes.Direction, name, except string) string {
	name = strings.TrimSpace(name)
	for i := range dirs {
		if d := &dirs[i]; d.Tag != "" && d.Tag != except && d.AutoTag() == name {
			return d.Tag
		}
	}
	return ""
}

// autoNameText — отказ в имени автовыбора у API и у окна (ключ локали — английский
// текст).
const autoNameText = "tag %q belongs to the auto-select of Direction %q, even while that is off: choose another name" // l10n-key

// AutoNameText — почему имя name взять нельзя: оно принадлежит автовыбору
// Направления. Пусто — можно; except — как у AutoSelectOf.
func AutoNameText(dirs []configtypes.Direction, name, except string, localized bool) string {
	of := AutoSelectOf(dirs, name, except)
	switch {
	case of == "":
		return ""
	case localized:
		return locale.Tf(autoNameText, strings.TrimSpace(name), of)
	}
	return fmt.Sprintf(autoNameText, strings.TrimSpace(name), of) + ". Nothing was changed"
}

// AutoNameRefusal — отказ новому имени name, если оно принадлежит автовыбору; nil —
// можно. field — поле запроса.
func AutoNameRefusal(dirs []configtypes.Direction, name, field string) error {
	if text := AutoNameText(dirs, name, "", false); text != "" {
		return fieldErr(field, "%s", text)
	}
	return nil
}

// Имя группы папки или подписки, которое принадлежит автовыбору Направления: это
// предупреждение, а не запрет (решение владельца 26.09.2026). Ключ локали —
// английский текст.
const (
	foldAutoFreeText = "Tag %[1]q is the name of the auto-select of Direction %[2]q. It is off now; while the group has this name, auto-select cannot be switched on."
	foldAutoHeldText = "Tag %q is already used by a Direction: the swap group will not be built until the tag is free."
)

// FoldAutoNameText — что будет, если группу папки или подписки назвать name: имя
// принадлежит автовыбору. Пусто — не принадлежит. dirs — тела после слияния с
// шаблоном: там виден и автовыбор Направления шаблона.
func FoldAutoNameText(dirs []configtypes.Direction, name string, localized bool) string {
	linkText := fmt.Sprintf
	if localized {
		linkText = locale.Tf
	}
	name = strings.TrimSpace(name)
	for i := range dirs {
		d := &dirs[i]
		if d.Tag == "" || d.AutoTag() != name {
			continue
		}
		if d.Auto != nil {
			return linkText(foldAutoHeldText, name)
		}
		return linkText(foldAutoFreeText, name, d.Tag)
	}
	return ""
}

// autoTakenText — отказ включить автовыбор у API и у окна (ключ локали — английский
// текст).
const autoTakenText = "Auto-select of %[1]q needs the name %[2]q, and it is already taken: rename or delete what is called %[2]q first." // l10n-key

// AutoTakenText — почему автовыбор Направлению tag включить нельзя: его имя носит
// другое Направление, папка или подписка одной группой, сервер, группа или цепочка.
// Пусто — можно. was — имя Направления до правки (пусто — новое): его прежний
// `-auto` уйдёт вместе с ним.
func (n RootNames) AutoTakenText(tag, was string, localized bool) string {
	auto := configtypes.Direction{Tag: strings.TrimSpace(tag)}.AutoTag()
	if auto == "" || !n.owned(auto, was) {
		return ""
	}
	if localized {
		return locale.Tf(autoTakenText, tag, auto)
	}
	return fmt.Sprintf(autoTakenText, tag, auto) + " Nothing was changed"
}

// owned — есть ли у имени носитель, кроме Направления except: Направление, свёртка,
// узел корня, свой сервер в папке, служебная цель.
func (n RootNames) owned(name, except string) bool {
	for i := range n.Directions {
		if n.Directions[i].Tag == name && name != except {
			return true
		}
	}
	for i := range n.Sources {
		for _, tag := range FoldTags(&n.Sources[i]) {
			if strings.TrimSpace(tag) == name {
				return true
			}
		}
	}
	for _, o := range state.OwnServers(n.Sources) {
		if o.Tag == name {
			return true
		}
	}
	return state.RootNameOwned(n.Sources, nil, name)
}

// FoldTags — имена папки или подписки, показанной одним узлом.
func FoldTags(s *state.Source) []string {
	r := s.Replace
	if r == nil || strings.TrimSpace(r.Tag) == "" {
		return nil
	}
	if r.Mode == state.FolderReplaceBoth {
		return []string{r.Tag, r.Tag + "-auto"}
	}
	return []string{r.Tag}
}

// nameSet — множество имён без пробелов по краям и пустых.
type nameSet map[string]bool

func (s nameSet) add(tags ...string) {
	for _, tag := range tags {
		if tag = strings.TrimSpace(tag); tag != "" {
			s[tag] = true
		}
	}
}

func (s nameSet) addDirection(d *configtypes.Direction) {
	if strings.TrimSpace(d.Tag) == "" {
		return
	}
	s.add(d.Tag)
	if d.Auto != nil {
		s.add(d.AutoTag())
	}
}

// Declared — объявленные корневые имена (NODE_LINK.md §8): Направления и их
// `-auto`, свёртки и их `-auto`, группы пресетов, системные и блокирующий теги
// шаблона, его Направления. Выключенные Направления входят: это временно снятое
// своё имя.
func (n RootNames) Declared() map[string]bool {
	names := nameSet{directOutTag: true}
	for i := range n.Directions {
		names.addDirection(&n.Directions[i])
	}
	for i := range n.Sources {
		names.add(FoldTags(&n.Sources[i])...)
	}
	names.add(n.Presets...)
	if td := n.Template; td != nil {
		names.add(td.DirectionBlockTag())
		names.add(td.SystemOutboundTags()...)
		dirs := td.GlobalOutbounds()
		for i := range dirs {
			names.addDirection(&dirs[i])
		}
	}
	return names
}

// DirectionTagTaken — занят ли тег кем-то, кроме Направления except (пусто —
// новое).
//
// Проверяется всё, на что может сослаться правило, а не только Направления:
// совпади тег с узлом, свёрткой или служебным `direct-out`, сборка склеила бы
// две сущности под одним именем. Двойник `<tag>-auto` проверяется парой: занять
// `x`, когда чужой `x-auto` уже есть, значит завести вторую группу с тем же
// именем, как только Направлению включат автовыбор.
func (n RootNames) DirectionTagTaken(tag, except string) bool {
	tag, except = strings.TrimSpace(tag), strings.TrimSpace(except)
	if tag == "" || tag == except {
		return false // своё же имя не занято
	}
	taken := nameSet{}
	disabled := map[string]bool{}
	for i := range n.Directions {
		d := &n.Directions[i]
		if d.Disabled {
			disabled[d.Tag], disabled[d.AutoTag()] = true, true
		}
		if except == "" || d.Tag != except {
			taken.add(d.Tag, d.AutoTag())
		}
	}
	for i := range n.Sources {
		s := &n.Sources[i]
		taken.add(FoldTags(s)...)
		switch s.Kind {
		case state.SourceKindServer, state.SourceKindChain, state.SourceKindAuto:
			taken.add(s.NodeTagOrLabel())
		}
	}
	// Служебные цели и то, что предлагают включённые Направления. Своё имя,
	// названное опцией соседа, остаётся своим.
	offered := []string{directOutTag, "reject", "drop"}
	declared := n.Declared()
	for i := range n.Directions {
		if n.Directions[i].Disabled {
			continue
		}
		for _, opt := range n.Directions[i].AddOutbounds {
			if name := strings.TrimSpace(opt); declared[name] && !disabled[name] {
				offered = append(offered, name)
			}
		}
	}
	offered = append(append(offered, n.Presets...), n.Template.SystemOutboundTags()...)
	for _, name := range offered {
		if except == "" || (name != except && name != except+"-auto") {
			taken.add(name)
		}
	}
	return taken[tag] || taken[tag+"-auto"]
}

// OptionRefusal — имя, которого в опциях Направления быть не может.
type OptionRefusal struct {
	Option string
	Node   bool // это сервер: в Направление его кладёт фильтр
}

// Text — отказ словами: по-английски (Debug API) или на языке окна.
func (r *OptionRefusal) Text(localized bool) string {
	linkText := fmt.Sprintf
	if localized {
		linkText = locale.Tf
	}
	if r.Node {
		return linkText(DirectionOptionNodeText, r.Option)
	}
	return linkText(DirectionOptionUnknownText, r.Option)
}

// OptionRefusal — первая из options, которую Направление предложить не вправе;
// nil — все годятся. Опции — только объявленные корневые имена (NODE_LINK.md §8,
// решение владельца 15.09.2026): серверы набирает фильтр. dirTag и hasAuto — тег
// и автовыбор самой сохраняемой записи: в списке их ещё может не быть.
func (n RootNames) OptionRefusal(dirTag string, hasAuto bool, options []string) *OptionRefusal {
	declared := nameSet(n.Declared())
	self := configtypes.Direction{Tag: strings.TrimSpace(dirTag)}
	if hasAuto {
		self.Auto = &configtypes.DirectionAuto{}
	}
	declared.addDirection(&self)
	for _, raw := range options {
		if opt := strings.TrimSpace(raw); opt != "" && !declared[opt] {
			return &OptionRefusal{Option: opt, Node: n.isNode(opt)}
		}
	}
	return nil
}

// isNode — имя, под которым человек мог назвать сервер: тег корневого узла,
// сырой или финальный тег члена папки и подписки. Нужно только для текста отказа.
func (n RootNames) isNode(name string) bool {
	for i := range n.Sources {
		s := &n.Sources[i]
		switch s.Kind {
		case state.SourceKindServer, state.SourceKindChain, state.SourceKindAuto:
			if strings.TrimSpace(s.NodeTagOrLabel()) == name {
				return true
			}
		case state.SourceKindFolder, state.SourceKindSubscription:
			for j := range s.Nodes {
				node := &s.Nodes[j]
				if strings.TrimSpace(node.Tag) == name {
					return true
				}
				if final, ok := state.NodeLinkFinalTag(s.TagPolicy, s.NodeEmitTag(node)); ok && final == name {
					return true
				}
			}
		}
	}
	return false
}

// DirectionRenames — имена, которые сменятся вместе с тегом Направления: он сам
// и его `-auto`. Двойник выводится из тега на каждой сборке, и ссылка на прежнее
// имя повисла бы. Чужое `<from>-auto` остаётся при своём владельце.
func DirectionRenames(sources []state.Source, dirs []configtypes.Direction, from, to string) map[string]string {
	renames := map[string]string{from: to}
	var others []configtypes.Direction
	for i := range dirs {
		if dirs[i].Tag != from && dirs[i].Tag != to {
			others = append(others, dirs[i])
		}
	}
	if !state.RootNameOwned(sources, others, from+"-auto") {
		renames[from+"-auto"] = to + "-auto"
	}
	return renames
}
