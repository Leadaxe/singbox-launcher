// File rule_targets.go — корневые узлы Sources как цель правила маршрута и
// detour DNS-сервера (SPEC 205): одиночный сервер (в том числе Tailscale),
// цепочка и авто-группа. Узлы подписок целью не бывают — их теги плывут при
// обновлении; серверы папок — folder_server_targets.go. Тег корневого узла и
// есть его финальный тег в config.json (политика тегов действует только на
// контейнеры), поэтому сборка пишет выбор как есть.
package business

import (
	"encoding/json"
	"strconv"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/icons"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// RuleTargetServer — корневой узел-цель.
type RuleTargetServer struct {
	Tag    string
	Source *wizardmodels.Source
}

// RuleTargetServers — включённые корневые сервер, цепочка и авто-группа с
// непустым тегом, в порядке Sources. Выключенный узел в конфиг не идёт и
// целью не предлагается (как выключенное Направление). Узел, чей финальный
// тег получил суффикс коллизии (-2… из-за одноимённого узла в другом
// источнике), тоже не предлагается: тег зависит от порядка источников
// (паритет с L×Box, задача 790).
func RuleTargetServers(model *wizardmodels.WizardModel) []RuleTargetServer {
	if model == nil {
		return nil
	}
	var out []RuleTargetServer
	seen := map[string]bool{}
	suffixed := rootTagSuffixed(model)
	for i := range model.Sources {
		s := &model.Sources[i]
		switch s.Kind {
		case corestate.SourceKindServer, corestate.SourceKindChain, corestate.SourceKindAuto:
		default:
			continue
		}
		if !s.Enabled {
			continue
		}
		tag := strings.TrimSpace(s.NodeTagOrLabel())
		if tag == "" || seen[tag] || suffixed(i, tag) {
			continue
		}
		seen[tag] = true
		out = append(out, RuleTargetServer{Tag: tag, Source: s})
	}
	return out
}

// rootTagSuffixed — уникализировала ли сборка тег корневого источника i. Пул
// узлов построен — по нему: узлы у источника есть, а собственного тега среди
// них нет. Не построен — имя раньше заняла свёртка или узел выше; тег цепочки
// не уникализируется.
func rootTagSuffixed(model *wizardmodels.WizardModel) func(i int, tag string) bool {
	if len(model.NodePool) == 0 {
		var holders map[string]config.FinalNodeTag
		return func(i int, tag string) bool {
			if model.Sources[i].Kind == corestate.SourceKindChain {
				return false
			}
			if holders == nil {
				holders = memoTagHolders(model)
			}
			at, held := holders[tag]
			return held && at.Source < i
		}
	}
	tags := map[int]map[string]bool{}
	for _, n := range model.NodePool {
		if n == nil {
			continue
		}
		if tags[n.SourceIndex] == nil {
			tags[n.SourceIndex] = map[string]bool{}
		}
		tags[n.SourceIndex][n.Tag] = true
	}
	return func(i int, tag string) bool { return len(tags[i]) > 0 && !tags[i][tag] }
}

// RuleTargetTag — тег корневого узла (сервер, цепочка, авто-группа) или
// сервера папки, в том числе выключенного: такая уже выбранная цель остаётся выбранной и
// показывается тегом, а не сбрасывается.
func RuleTargetTag(model *wizardmodels.WizardModel, tag string) bool {
	tag = strings.TrimSpace(tag)
	if model == nil || tag == "" {
		return false
	}
	for i := range model.Sources {
		s := &model.Sources[i]
		switch s.Kind {
		case corestate.SourceKindServer, corestate.SourceKindChain, corestate.SourceKindAuto:
			if strings.TrimSpace(s.NodeTagOrLabel()) == tag {
				return true
			}
		}
	}
	return FolderServerTag(model, tag)
}

// GetRuleTargetOptions — цели правила и detour DNS-сервера: корневые
// (GetRootTargetOptions), следом по источникам — группа свёрнутого (§14) и серверы
// папки (§13). route.final этот список не берёт.
func GetRuleTargetOptions(model *wizardmodels.WizardModel) []string {
	folds := map[*wizardmodels.Source]FoldRuleTarget{}
	own := map[string]bool{} // имена групп: место им — у своего источника
	for _, t := range FoldRuleTargets(model) {
		folds[t.Source] = t
		own[t.Tag] = true
		if t.TwinTag != "" {
			own[t.TwinTag] = true
		}
	}
	var opts []string
	have := map[string]bool{}
	add := func(tag string) {
		if !have[tag] {
			have[tag] = true
			opts = append(opts, tag)
		}
	}
	for _, o := range GetRootTargetOptions(model) {
		if !own[o] {
			add(o)
		}
	}
	if model == nil {
		return opts
	}
	servers := map[*wizardmodels.Source][]string{}
	for _, t := range FolderRuleTargets(model) {
		servers[t.Folder] = append(servers[t.Folder], t.Tag)
	}
	for i := range model.Sources {
		s := &model.Sources[i]
		if t, ok := folds[s]; ok {
			add(t.Tag)
		}
		for _, tag := range servers[s] {
			add(tag)
		}
	}
	return opts
}

// GetRootTargetOptions — те же цели, что GetAvailableOutbounds
// (direct/reject/drop, Направления, пресеты), и следом корневые узлы
// (SPEC 205).
func GetRootTargetOptions(model *wizardmodels.WizardModel) []string {
	opts := GetAvailableOutbounds(model)
	have := make(map[string]bool, len(opts))
	for _, o := range opts {
		have[o] = true
	}
	for _, t := range RuleTargetServers(model) {
		if !have[t.Tag] {
			opts = append(opts, t.Tag)
			have[t.Tag] = true
		}
	}
	return opts
}

// RuleTargetSystemTags — системные цели в порядке показа: прямой выход,
// блокировка шаблона, отказ, отказ без ответа (решение владельца 03.12.2026:
// «директ, блок и реджект — как системные»).
var RuleTargetSystemTags = []string{wizardmodels.DefaultOutboundTag, "block-out", wizardmodels.RejectActionName, "drop"}

// RuleTargetChoices — смысл опций для пикера с ветками: корневые узлы — в
// ветке Servers с видом справа, серверы папок — в ветке своей папки, группа свёрнутого источника — сама
// строка ветки, остальное — листья верхнего уровня.
func RuleTargetChoices(model *wizardmodels.WizardModel) map[string]DetourChoice {
	choices := map[string]DetourChoice{}
	for _, tag := range RuleTargetSystemTags {
		choices[tag] = DetourChoice{Label: tag, Display: tag, System: true}
	}
	for _, t := range RuleTargetServers(model) {
		choices[t.Tag] = DetourChoice{Link: &corestate.NodeLink{Tag: t.Tag}, Label: t.Tag,
			Kind: DetourKindServer, Display: t.Tag, Detail: RuleTargetDetail(t.Source)}
	}
	for _, t := range FolderRuleTargets(model) {
		// Имя — финальный тег, как у корневого сервера: в закрытом поле
		// «имя · вид», папку называет её префикс.
		choices[t.Tag] = DetourChoice{Label: t.Tag, Kind: DetourKindFolder, Display: t.Tag,
			Detail: serverBodyDetail(t.Node.Body), Branch: t.Folder.ID, BranchTitle: SourceDisplayName(*t.Folder)}
	}
	for _, t := range FoldRuleTargets(model) {
		// Последней: имя группы сборка раздаёт раньше имён узлов.
		name := foldTargetName(t)
		choices[t.Tag] = DetourChoice{Label: name, Kind: DetourKindFolder, Display: name, Head: true, Subscription: t.Source.Kind == corestate.SourceKindSubscription,
			Detail: foldTargetDetail(t), Branch: t.Source.ID, BranchTitle: SourceDisplayName(*t.Source)}
	}
	return choices
}

// lostRuleTarget — снимет ли сборка правило с этой целью. Отвечает сама сборка
// (build.RuleTargets), если модель с последнего разбора узлов не меняли. Иначе —
// модель, чтобы удалённая или выключенная цель была видна сразу; про имя,
// которое было у модели и тогда, верен последний ответ сборки: она могла его не
// написать (в Направление не попал ни один узел).
func lostRuleTarget(model *wizardmodels.WizardModel, options []string, target string, parts bool) bool {
	if model == nil || target == "" {
		return false
	}
	if last := freshRuleTargets(model); last != nil {
		return last.Drops(target, parts)
	}
	if isNode, good := nodeTarget(model, target); isNode {
		return !good
	}
	if build.RuleTargetLiteral(target) {
		return false
	}
	if !containsString(options, target) && !modelGroupName(model, target) {
		return true
	}
	return model.GeneratedGroupNames[target] && model.GeneratedRuleTargets.Drops(target, parts)
}

// nodeTarget — выпустит ли сборка под именем tag узел (isNode) и оставит ли она
// цель на нём (good): корневой узел, в том числе получивший номер, и сервер
// папки без тёзки — да, узел подписки и прочие узлы папок — нет
// (build.containerNodeTags, state.FolderTargets).
func nodeTarget(model *wizardmodels.WizardModel, tag string) (isNode, good bool) {
	at, raw := -1, ""
	if len(model.NodePool) > 0 {
		for _, n := range model.NodePool {
			if n != nil && n.Tag == tag {
				at, raw = n.SourceIndex, n.CanonicalLink.Tag
				break
			}
		}
	} else if h, held := memoTagHolders(model)[tag]; held {
		at, raw = h.Source, h.Raw // свёртка: -1
	}
	if at < 0 || at >= len(model.Sources) {
		return false, false
	}
	s := &model.Sources[at]
	if s.Kind != corestate.SourceKindSubscription && s.Kind != corestate.SourceKindFolder {
		return s.Enabled, true
	}
	for i := range s.Nodes {
		if n := &s.Nodes[i]; n.Tag == raw && !n.Enabled {
			return false, false // имя занял, в конфиг не идёт
		}
	}
	link, ok := corestate.FolderTargets(model.Sources)[tag]
	return true, ok && link.FolderID == s.ID && link.Tag == raw
}

// freshRuleTargets — ответ сборки о целях, если модель с тех пор не меняли; иначе nil.
func freshRuleTargets(model *wizardmodels.WizardModel) *build.RuleTargets {
	if model.PreviewNeedsParse || model.Revision != model.GeneratedRevision {
		return nil
	}
	return model.GeneratedRuleTargets
}

// modelGroupName — tag носит группа, которую модель велит собрать: включённое
// Направление, его автовыбор (целью не предлагается, но в конфиге есть) или
// свёртка включённого источника.
func modelGroupName(model *wizardmodels.WizardModel, tag string) bool {
	for i := range model.GlobalOutbounds {
		d := &model.GlobalOutbounds[i]
		if !d.Disabled && (d.Tag == tag || d.AutoTag() == tag && directionHasAuto(model, d)) {
			return true
		}
	}
	for i := range model.Sources {
		if s := &model.Sources[i]; s.Enabled && containsString(replaceTagsOf(s), tag) {
			return true
		}
	}
	return false
}

// modelGroupNames — все имена, на которые modelGroupName отвечает «да».
func modelGroupNames(model *wizardmodels.WizardModel) map[string]bool {
	out := map[string]bool{}
	add := func(tag string) {
		if modelGroupName(model, tag) {
			out[tag] = true
		}
	}
	for i := range model.GlobalOutbounds {
		add(model.GlobalOutbounds[i].Tag)
		add(model.GlobalOutbounds[i].AutoTag())
	}
	for i := range model.Sources {
		for _, tag := range replaceTagsOf(&model.Sources[i]) {
			add(tag)
		}
	}
	return out
}

// MarkLostRuleTarget — choices с пометкой «⚠ (missing)» у выбранной цели, если
// правило с ней сборка снимет; иначе choices без изменений.
func MarkLostRuleTarget(model *wizardmodels.WizardModel, options []string, selected string, parts bool, choices map[string]DetourChoice) map[string]DetourChoice {
	if !lostRuleTarget(model, options, selected, parts) {
		return choices
	}
	return withMissing(choices, selected, "")
}

// withMissing — копия choices, где selected помечена негодной; note — текст
// пометки вместо «(missing)».
func withMissing(choices map[string]DetourChoice, selected, note string) map[string]DetourChoice {
	out := make(map[string]DetourChoice, len(choices)+1)
	for k, c := range choices {
		out[k] = c
	}
	c := out[selected]
	if c.Display == "" {
		c.Label, c.Display = selected, selected
	}
	c.Missing, c.MissingNote = true, note
	out[selected] = c
	return out
}

// RuleTargetDetail — вид цели: протокол сервера, «Tailscale», «chain · N»
// или «<знак> <режим> · N» у группы (как в списке серверов); знак в начале
// показывает icons.SplitMark.
func RuleTargetDetail(s *wizardmodels.Source) string {
	if s == nil {
		return ""
	}
	switch s.Kind {
	case corestate.SourceKindChain:
		return "chain · " + strconv.Itoa(len(s.Hops)) // l10n-exempt: kind word, as in the Servers list
	case corestate.SourceKindAuto:
		// Вид группы — её режим, а не общее «auto» (решение владельца
		// 03.12.2026): значок и подпись — как в списке серверов.
		n := 0
		mark, mode := icons.MarkManual, "selector" // l10n-exempt: group type, as in the Servers list
		if s.Group != nil {
			n = len(s.Group.Members)
			if s.Group.GroupType != "selector" {
				mark, mode = autoModeLabel(s.Group.Strategy.Mode)
			}
		}
		return mark + " " + mode + " · " + strconv.Itoa(n)
	case corestate.SourceKindServer:
		return serverBodyDetail(s.Body)
	}
	return ""
}

// serverBodyDetail — вид сервера по его телу.
func serverBodyDetail(raw json.RawMessage) string {
	var body map[string]interface{}
	if len(raw) == 0 || json.Unmarshal(raw, &body) != nil {
		return ""
	}
	typ, _ := body["type"].(string)
	if typ == "tailscale" {
		return "Tailscale" // l10n-exempt: product name
	}
	return configtypes.BodyProtocolDisplay(typ, body)
}

// autoModeLabel — знак и подпись режима авто-группы по имени из
// состояния; те же, что у группы в списке серверов и в Sources
// (groupRowSubtitle): «держать» — fastest с tolerance:false.
func autoModeLabel(mode string) (mark, label string) {
	raw := strings.TrimSpace(mode)
	var tolerance interface{}
	if raw == "hold" {
		raw, tolerance = "fastest", false
	}
	return GroupModeLabel(raw, tolerance)
}
