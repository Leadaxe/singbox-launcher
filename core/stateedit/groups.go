package stateedit

// Авто-группы, собранные руками (корневой узел kind auto): создать и изменить,
// как окно группы Конфигуратора. Правила состава (ключ члена, что бывает членом,
// фильтр), имена и умолчания — одни с окном: оно зовёт функции этого файла.

import (
	"encoding/json"
	"fmt"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// MembersField — поле запроса с составом группы; к нему относится и отказ из-за
// круга.
const MembersField = "members"

// GroupRequest — тело POST и PATCH /state/groups: все имена полей — здесь.
// nil — поле не прислано.
type GroupRequest struct {
	Tag      *string
	Enabled  *bool
	Members  *[]state.NodeLink
	Strategy *AutoSelectRequest
}

// AutoSelectRequest — присланные поля автовыбора (strategy группы, auto
// Направления): пусто — не меняется, null — умолчание нового автовыбора.
type AutoSelectRequest struct {
	Mode          json.RawMessage `json:"mode"`
	URL           json.RawMessage `json:"url"`
	Interval      json.RawMessage `json:"interval"`
	Tolerance     json.RawMessage `json:"tolerance"`
	IdleTimeout   json.RawMessage `json:"idle_timeout"`
	Interrupt     json.RawMessage `json:"interrupt_exist_connections"`
	Pool          json.RawMessage `json:"pool"`
	PoolTolerance json.RawMessage `json:"pool_tolerance"`
	StickyHash    json.RawMessage `json:"sticky_hash"`
}

// ResetGroupStrategy — `"strategy": null`: все поля к умолчаниям.
func ResetGroupStrategy() *AutoSelectRequest {
	null := json.RawMessage("null")
	return &AutoSelectRequest{null, null, null, null, null, null, null, null, null}
}

// ── Правила состава, общие с окном ───────────────────────────────

// GroupMemberKey — ключ члена для равенства: один и тот же член второй раз в
// группу не встаёт. У члена-контейнера в ключ входит фильтр (контракт
// 1.1.201): один контейнер бывает членом несколько раз с разными фильтрами.
func GroupMemberKey(l state.NodeLink) string {
	key := GroupMemberTargetKey(l)
	if l.IsContainerLink() {
		if body := strings.TrimSpace(l.Filter); body != "" {
			key += "\x02" + body
			if l.Invert {
				key += "\x03"
			}
		}
	}
	return key
}

// GroupMemberTargetKey — ключ ЦЕЛИ члена (без фильтра). Вид входит в ключ только
// у ссылки на весь контейнер: тег у неё пуст, и без вида она совпала бы с
// «никем» в том же контейнере. Узел и Направление в корне делят одно
// пространство имён, их различает сам тег.
func GroupMemberTargetKey(l state.NodeLink) string {
	if l.IsContainerLink() {
		return "\x01" + strings.TrimSpace(l.FolderID)
	}
	return strings.TrimSpace(l.FolderID) + "\x00" + strings.TrimSpace(l.Tag)
}

// GroupMemberFilter — паттерн отбора члена-контейнера, тот же, что у сборки;
// valid == false — регулярка не компилируется, и член выпал бы целиком.
func GroupMemberFilter(l state.NodeLink) (pattern string, valid bool) {
	pattern = config.ContainerMemberPattern(configtypes.NodeLink{Type: l.Type, Filter: l.Filter, Invert: l.Invert})
	return pattern, pattern == "" || configtypes.PatternCompiles(pattern)
}

// GroupContainerType — вид ссылки на источник целиком; пусто — целиком его в
// группу не взять: не папка и не подписка, выключен.
func GroupContainerType(s *state.Source) string {
	if s.ID == "" || !s.Enabled {
		return ""
	}
	switch s.Kind {
	case state.SourceKindFolder:
		return configtypes.LinkTypeFolder
	case state.SourceKindSubscription:
		return configtypes.LinkTypeSubscription
	}
	return ""
}

// GroupDirectionNames — имена, которыми Направление стоит членом: его тег и
// двойник автовыбора. Выключенного в конфиге нет.
func GroupDirectionNames(d *configtypes.Direction) []string {
	if d.Disabled || strings.TrimSpace(d.Tag) == "" {
		return nil
	}
	if d.Auto != nil {
		return []string{d.Tag, d.AutoTag()}
	}
	return []string{d.Tag}
}

// GroupFromForm — запись группы из окна: состав и автовыбор формы. was — группа,
// с которой окно открыто: selector (он бывает только из импорта) остаётся
// selector'ом со своими настройками, автовыбор формы к нему не относится.
func GroupFromForm(was *state.AutoGroup, members []state.NodeLink, strategy *state.AutoStrategy) *state.AutoGroup {
	if was != nil && was.GroupType == "selector" {
		g := *was
		g.Members = append([]state.NodeLink(nil), members...)
		g.Default = heldDefault(g.Default, g.Members)
		return &g
	}
	g := &state.AutoGroup{GroupType: "urltest", Members: append([]state.NodeLink(nil), members...)}
	if strategy != nil {
		g.Strategy = *strategy
	}
	return g
}

// heldDefault — умолчание группы, если оно ещё в составе.
func heldDefault(def *state.NodeLink, members []state.NodeLink) *state.NodeLink {
	if def == nil {
		return nil
	}
	for _, m := range members {
		if m.Addresses("", *def) {
			return def
		}
	}
	return nil
}

// ── Цели членов ──────────────────────────────────────────────────

// memberTargets — на что группа может сослаться в этом состоянии.
type memberTargets struct {
	st         *state.State
	directions map[string]bool // имя Направления → включено ли
	broken     map[int]map[string]string
}

func newMemberTargets(st *state.State, td *template.TemplateData) *memberTargets {
	t := &memberTargets{st: st, directions: map[string]bool{}, broken: map[int]map[string]string{}}
	dirs := build.ResolveDirections(st.Directions, td, build.TargetSpecFromState(st))
	for i := range dirs {
		d := dirs[i]
		off := d.Disabled
		d.Disabled = false
		for _, name := range GroupDirectionNames(&d) {
			t.directions[name] = t.directions[name] || !off
		}
	}
	return t
}

func quoted(kind state.SourceKind, name string) string { return fmt.Sprintf("%s %q", kind, name) }

func containerName(s *state.Source) string {
	return s.DisplayName()
}

// problem — почему ссылка ни на что не указывает и что с этим делать; пусто —
// цель есть. Вид ссылки обязан совпасть с видом цели: иначе сборка её не
// разрешит.
func (t *memberTargets) problem(l state.NodeLink) string {
	const offText = "%s is switched off: switch it on first"
	tag, id := strings.TrimSpace(l.Tag), strings.TrimSpace(l.FolderID)

	at := -1
	for i := range t.st.Sources {
		s := &t.st.Sources[i]
		if id != "" && s.ID == id && (s.Kind == state.SourceKindFolder || s.Kind == state.SourceKindSubscription) {
			at = i
		}
	}
	if id != "" || l.IsContainerLink() {
		if at < 0 {
			return fmt.Sprintf("there is no folder or subscription %q: take folder_id from GET /state/folders or GET /state/subscriptions", id)
		}
		s := &t.st.Sources[at]
		name := quoted(s.Kind, containerName(s))
		if l.IsContainerLink() && l.Type != string(s.Kind) {
			return fmt.Sprintf("%q is a %s: send type %q", containerName(s), s.Kind, s.Kind)
		}
		if !s.Enabled {
			return fmt.Sprintf(offText, name)
		}
		if l.IsContainerLink() {
			return ""
		}
		for k := range s.Nodes {
			if s.Nodes[k].Tag == tag {
				return t.nodeProblem(&s.Nodes[k], at)
			}
		}
		return fmt.Sprintf("there is no server %q in %s", tag, name)
	}

	on, isDirection := t.directions[tag]
	if l.Type == configtypes.LinkTypeDirection {
		switch {
		case !isDirection:
			return fmt.Sprintf("there is no Direction %q: take the tag from GET /state/directions, and for a server send type %q", tag, configtypes.LinkTypeNode)
		case !on:
			return fmt.Sprintf(offText, fmt.Sprintf("Direction %q", tag))
		}
		return ""
	}
	if isDirection {
		return fmt.Sprintf("%q is a Direction: send type %q", tag, configtypes.LinkTypeDirection)
	}
	if tag == directOutTag {
		return ""
	}
	for i := range t.st.Sources {
		s := &t.st.Sources[i]
		switch s.Kind {
		case state.SourceKindFolder, state.SourceKindSubscription:
		default:
			if s.NodeTagOrLabel() == tag {
				return t.nodeProblem(&s.Node, i)
			}
		}
	}
	// Папка или подписка, показанная одним узлом.
	for i := range t.st.Sources {
		s := &t.st.Sources[i]
		if s.Replace == nil || strings.TrimSpace(s.Replace.Tag) == "" {
			continue
		}
		fold := strings.TrimSpace(s.Replace.Tag)
		switch {
		case fold == tag && !s.Enabled:
			return fmt.Sprintf(offText, quoted(s.Kind, containerName(s)))
		case fold == tag:
			return ""
		case s.Replace.Mode == state.FolderReplaceBoth && fold+"-auto" == tag:
			return fmt.Sprintf("%q is the inner part of %q: send %q", tag, fold, fold)
		}
	}
	return fmt.Sprintf("there is no separate server, chain or group %q; for a server of a folder or a subscription send its folder_id too (GET /state/servers?all=1)", tag)
}

func (t *memberTargets) nodeProblem(n *state.Node, source int) string {
	name := n.Tag
	if name == "" {
		name = t.st.Sources[source].NodeTagOrLabel()
	}
	switch {
	case n.IsUnsupported():
		return fmt.Sprintf("%q could not be parsed and is not in the config: %s", name, n.Reason)
	case !n.Enabled:
		return fmt.Sprintf("%q is switched off: switch it on first", name)
	case n.Kind != state.SourceKindServer:
		return ""
	}
	if _, known := t.broken[source]; !known {
		t.broken[source] = brokenNodes(t.st, source)
	}
	if why := t.broken[source][n.Tag]; why != "" {
		return fmt.Sprintf("the record of %q cannot be turned into a server: %s", name, why)
	}
	return ""
}

// BrokenMember — член, которого в конфиге не будет: цели нет, она выключена или
// фильтр не читается. Окно показывает такой с ⚠.
type BrokenMember struct {
	state.NodeLink
	Reason string `json:"reason"`
}

// FillBrokenMembers называет в list членов без цели.
func FillBrokenMembers(st *state.State, td *template.TemplateData, list []NodeDetail) {
	targets := newMemberTargets(st, td)
	leftOut := build.MembersLeftOut(st, td)
	for i := range list {
		for _, m := range list[i].Members {
			why := ""
			if _, valid := GroupMemberFilter(m); !valid {
				why = fmt.Sprintf("filter %q is not a valid regular expression", m.Filter)
			} else {
				at := m
				if at.FolderID == "" && at.AddressesNode() {
					at.FolderID = list[i].FolderID // свой контейнер группы
				}
				why = targets.problem(at)
				if via := leftOut[build.MemberOf{Group: groupLink(&list[i]), Member: configtypes.NodeLink{FolderID: at.FolderID, Tag: at.Tag}}]; why == "" && via != "" && at.AddressesNode() {
					why = fmt.Sprintf("it connects through this group itself (detour %q): choose another detour for it if you need it here", via)
				}
			}
			if why != "" {
				list[i].BrokenMembers = append(list[i].BrokenMembers, BrokenMember{m, why})
			}
		}
	}
}

func groupLink(v *NodeDetail) configtypes.NodeLink {
	return configtypes.NodeLink{FolderID: v.FolderID, Tag: v.Tag}
}

// groupMembers проверяет присланный состав и приводит его к форме записи. Член,
// который уже стоит в группе, остаётся и без цели: подписка может её вернуть.
func groupMembers(st *state.State, td *template.TemplateData, sent, old []state.NodeLink) ([]state.NodeLink, error) {
	if len(sent) == 0 {
		return nil, fieldErr(MembersField, "a group needs at least one member: an empty group is not put into the config. Nothing was changed")
	}
	kept := map[string]string{}
	same := map[state.NodeLink]bool{}
	for _, m := range old {
		kept[GroupMemberKey(m)] = m.Type
		same[m] = true
	}
	targets := newMemberTargets(st, td)
	seen := map[string]int{}
	out := make([]state.NodeLink, 0, len(sent))
	for i, m := range sent {
		refuse := func(format string, args ...interface{}) error {
			field := fmt.Sprintf("%s[%d]", MembersField, i)
			return fieldErr(field, "%s: %s. Nothing was changed", field, fmt.Sprintf(format, args...))
		}
		if _, dup := seen[GroupMemberKey(m)]; same[m] && !dup {
			seen[GroupMemberKey(m)] = i // уже стоит в группе таким же: судится только новое
			out = append(out, m)
			continue
		}
		m.Tag, m.FolderID, m.Filter = strings.TrimSpace(m.Tag), strings.TrimSpace(m.FolderID), strings.TrimSpace(m.Filter)
		switch m.Type {
		case configtypes.LinkTypeNode, configtypes.LinkTypeDirection:
			switch {
			case m.Tag == "":
				return nil, refuse("tag is required for type %q", m.Type)
			case m.Filter != "" || m.Invert:
				return nil, refuse("filter and invert are only for type folder and subscription")
			case m.Type == configtypes.LinkTypeDirection && m.FolderID != "":
				return nil, refuse("a Direction has no folder_id")
			}
		case configtypes.LinkTypeFolder, configtypes.LinkTypeSubscription:
			switch {
			case m.Tag != "":
				return nil, refuse("type %q takes the whole %s and has no tag; for one server of it send type %q with folder_id and tag", m.Type, m.Type, configtypes.LinkTypeNode)
			case m.FolderID == "":
				return nil, refuse("folder_id is required for type %q", m.Type)
			}
			// Форма отбора Направлений `/…/i` принимается: фильтр члена хранится без
			// неё, а `!` впереди — это invert.
			if body, not, wrapped := configtypes.DirectionFilterBody(m.Filter); wrapped {
				m.Filter, m.Invert = body, m.Invert != not
			}
			m.NormalizeFilter()
			if _, valid := GroupMemberFilter(m); !valid {
				return nil, refuse("filter %q is not a valid regular expression", m.Filter)
			}
		default:
			return nil, refuse("type must be node, direction, folder or subscription, got %q", m.Type)
		}
		key := GroupMemberKey(m)
		if first, dup := seen[key]; dup {
			if m.IsContainerLink() {
				return nil, refuse("this folder or subscription is already in the group with the same filter: %s[%d]", MembersField, first)
			}
			return nil, refuse("%q is already in the group: %s[%d]", m.Tag, MembersField, first)
		}
		seen[key] = i
		if typ, was := kept[key]; !was || typ != m.Type {
			if why := targets.problem(m); why != "" {
				return nil, refuse("%s", why)
			}
		}
		out = append(out, m)
	}
	return out, nil
}

// ── Автовыбор ────────────────────────────────────────────────────

// NewGroupMode — режим новой группы: ради своего порядка запасных маршрутов её и
// собирают руками.
const NewGroupMode = configtypes.AutoModeFailover

func newGroupStrategy() state.AutoStrategy { return newAutoSelect(NewGroupMode) }

// newAutoSelect — нетронутая форма автовыбора: проверка из общих настроек.
func newAutoSelect(mode string) state.AutoStrategy {
	return state.AutoStrategy{
		Mode:      mode,
		URL:       "@" + configtypes.AutoVarURL,
		Interval:  "@" + configtypes.AutoVarInterval,
		Tolerance: configtypes.NewTemplateVar(configtypes.AutoVarTolerance),
	}
}

var groupStickyKeys = map[string]bool{
	"process": true, "domain": true, "base_domain": true, "source_ip": true, "dest_ip": true, "dest_port": true,
}

// CheckURLKind — каким бывает адрес проверки серверов: для отказа.
const CheckURLKind = "an http or https address"

// ValidCheckURL — годится ли адрес проверки: у автовыбора, у ping-теста настроек и
// в его окне.
func ValidCheckURL(v string) bool {
	return strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://")
}

// strategyVar — значение-ссылка «@имя»; ok == false — это не ссылка.
func strategyVar(td *template.TemplateData, field, v string) (ok bool, err error) {
	if !strings.HasPrefix(v, "@") {
		return false, nil
	}
	if td != nil {
		for i := range td.Vars {
			if td.Vars[i].Name == v[1:] {
				return true, nil
			}
		}
		return false, fieldErr(field, "%s: there is no setting %q", field, v)
	}
	return true, nil
}

// changedFrom — без полей, которые уже стоят в cur; nil — стоят все.
func (r *AutoSelectRequest) changedFrom(cur *state.AutoStrategy) *AutoSelectRequest {
	sent := map[string]json.RawMessage{}
	for name, raw := range map[string]json.RawMessage{
		"mode": r.Mode, "url": r.URL, "interval": r.Interval, "tolerance": r.Tolerance, "idle_timeout": r.IdleTimeout,
		"interrupt_exist_connections": r.Interrupt, "pool": r.Pool, "pool_tolerance": r.PoolTolerance, "sticky_hash": r.StickyHash,
	} {
		if len(raw) > 0 {
			sent[name] = raw
		}
	}
	all, err := json.Marshal(sent)
	now, nowErr := json.Marshal(autoView(cur))
	if err != nil || nowErr != nil {
		return r
	}
	left := changedKeys(all, now)
	if left == nil {
		return nil
	}
	out := AutoSelectRequest{}
	if json.Unmarshal(left, &out) != nil {
		return r
	}
	return &out
}

// merge — автовыбор с присланными полями поверх cur; def — к чему возвращает
// null, prefix — «strategy.» или «auto.» в именах полей отказа. Поля пула живут только в
// balancer: в других режимах форма их не показывает и не пишет.
func (r *AutoSelectRequest) merge(td *template.TemplateData, prefix string, def, cur state.AutoStrategy) (state.AutoStrategy, error) {
	out := *cur.Clone()
	wasBalancer := configtypes.NormalizeAutoMode(cur.Mode) == configtypes.AutoModeBalancer

	text := func(name string, raw json.RawMessage, to *string, byDefault string, valid func(string) bool, want string) error {
		if len(raw) == 0 {
			return nil
		}
		if isNull(raw) {
			*to = byDefault
			return nil
		}
		var v string
		if json.Unmarshal(raw, &v) != nil {
			return fieldErr(prefix+name, "%s%s must be %s, got %s", prefix, name, want, raw)
		}
		v = strings.TrimSpace(v)
		if ref, err := strategyVar(td, prefix+name, v); err != nil {
			return err
		} else if !ref && !valid(v) {
			return fieldErr(prefix+name, "%s%s must be %s, got %q", prefix, name, want, v)
		}
		*to = v
		return nil
	}
	number := func(name string, raw json.RawMessage, to **configtypes.TemplateInt, byDefault *configtypes.TemplateInt, least int) error {
		if len(raw) == 0 {
			return nil
		}
		if isNull(raw) {
			*to = byDefault
			return nil
		}
		var n int
		if json.Unmarshal(raw, &n) == nil && n >= least && n <= 65535 {
			*to = configtypes.NewTemplateInt(n)
			return nil
		}
		var v string
		if json.Unmarshal(raw, &v) == nil {
			ref, err := strategyVar(td, prefix+name, v)
			if err != nil {
				return err
			}
			if ref {
				*to = configtypes.NewTemplateVar(v)
				return nil
			}
		}
		return fieldErr(prefix+name, "%s%s must be a number of milliseconds from %d to 65535, got %s", prefix, name, least, raw)
	}
	duration := func(v string) bool { return !strings.HasPrefix(v, "-") && nodeflow.ValidDuration(v) }

	if len(r.Mode) > 0 {
		mode := def.Mode
		if !isNull(r.Mode) {
			if json.Unmarshal(r.Mode, &mode) != nil {
				mode = string(r.Mode)
			}
			switch mode {
			case configtypes.AutoModeFastest, configtypes.AutoModeBalancer, configtypes.AutoModeHold, configtypes.AutoModeFailover:
			default:
				return out, fieldErr(prefix+"mode", "%smode must be fastest, balancer, hold or failover, got %q", prefix, mode)
			}
		}
		out.Mode = configtypes.NormalizeAutoMode(mode)
	}
	if err := text("url", r.URL, &out.URL, def.URL, func(v string) bool {
		return ValidCheckURL(v)
	}, CheckURLKind); err != nil {
		return out, err
	}
	const durationText = `a time such as "30s", "5m" or "1h"`
	if err := text("interval", r.Interval, &out.Interval, def.Interval, duration, durationText); err != nil {
		return out, err
	}
	if err := text("idle_timeout", r.IdleTimeout, &out.IdleTimeout, "", duration, durationText); err != nil {
		return out, err
	}
	// 0 ядро читает как «не задано».
	if err := number("tolerance", r.Tolerance, &out.Tolerance, def.Tolerance, 1); err != nil {
		return out, err
	}
	if len(r.Interrupt) > 0 {
		out.InterruptExistConnections = nil
		if !isNull(r.Interrupt) && json.Unmarshal(r.Interrupt, &out.InterruptExistConnections) != nil {
			return out, fieldErr(prefix+"interrupt_exist_connections", "%sinterrupt_exist_connections must be true, false or null, got %s", prefix, r.Interrupt)
		}
	}

	if configtypes.NormalizeAutoMode(out.Mode) != configtypes.AutoModeBalancer {
		for _, f := range []struct {
			name string
			raw  json.RawMessage
		}{{"pool", r.Pool}, {"pool_tolerance", r.PoolTolerance}, {"sticky_hash", r.StickyHash}} {
			if len(f.raw) > 0 && !isNull(f.raw) {
				return out, fieldErr(prefix+f.name, "%s%s works only in mode balancer: send \"mode\": \"balancer\" with it", prefix, f.name)
			}
		}
		out.Pool, out.PoolTolerance, out.StickyHash = 0, nil, nil
		return out, nil
	}
	if len(r.Pool) > 0 && !isNull(r.Pool) {
		if json.Unmarshal(r.Pool, &out.Pool) != nil || out.Pool < 1 || out.Pool > 65535 {
			return out, fieldErr(prefix+"pool", "%spool must be a number from 1, got %s", prefix, r.Pool)
		}
	} else if len(r.Pool) > 0 || out.Pool <= 0 {
		out.Pool = configtypes.DefaultAutoPool
	}
	if err := number("pool_tolerance", r.PoolTolerance, &out.PoolTolerance, nil, 0); err != nil {
		return out, err
	}
	switch {
	case len(r.StickyHash) > 0 && !isNull(r.StickyHash):
		var list []string
		if json.Unmarshal(r.StickyHash, &list) != nil {
			return out, fieldErr(prefix+"sticky_hash", "%ssticky_hash must be a list of strings, got %s", prefix, r.StickyHash)
		}
		if len(list) == 1 && list[0] == "none" {
			list = nil // выключенная липкость хранится пустым списком
		}
		for _, item := range list {
			for _, key := range strings.Split(item, "|") {
				if !groupStickyKeys[key] {
					return out, fieldErr(prefix+"sticky_hash", "%ssticky_hash: unknown %q; use process, domain, base_domain, source_ip, dest_ip, dest_port or several joined with |; [] — off", prefix, item)
				}
			}
		}
		out.StickyHash = append([]string(nil), list...)
	case len(r.StickyHash) > 0 || (!wasBalancer && len(out.StickyHash) == 0):
		out.StickyHash = configtypes.DefaultAutoStickyHash()
	}
	return out, nil
}

// groupStrategyView — strategy для ответа: те же поля, что принимает запись.
func groupStrategyView(g *state.AutoGroup) *state.AutoStrategy {
	if g.GroupType == "selector" {
		return nil
	}
	return autoView(&g.Strategy)
}

// autoView — автовыбор для ответа: режим назван и у fastest, который в записи
// стоит отсутствием ключа.
func autoView(a *state.AutoStrategy) *state.AutoStrategy {
	v := a.Clone()
	if v == nil {
		return nil
	}
	if v.Mode = configtypes.NormalizeAutoMode(v.Mode); v.Mode == "" {
		v.Mode = configtypes.AutoModeFastest
	}
	return v
}

// ── Создать и изменить ───────────────────────────────────────────

// freeRootTag — имя, годное новому или переименованному узлу корня.
func freeRootTag(st *state.State, td *template.TemplateData, tag string) error {
	if tag == "" {
		return fieldErr("tag", "the group needs a name: Directions and other groups reference it")
	}
	if err := AutoNameRefusal(st.Directions, tag, "tag"); err != nil {
		return err
	}
	if tag == "reject" || tag == "drop" || KnownRuleTargets(st, td)[tag] {
		return fieldErr("tag", "tag %q is already taken — directions, nodes and service outbounds share one namespace. Nothing was changed", tag)
	}
	return nil
}

// AddGroup заводит группу в конце списка источников — запись та же, что у
// «Add auto group» с нетронутой формой. Круги проверяет сама.
func AddGroup(st *state.State, td *template.TemplateData, req GroupRequest) (NodeDetail, error) {
	if req.Tag == nil {
		return NodeDetail{}, fieldErr("tag", "tag is required")
	}
	if req.Members == nil {
		return NodeDetail{}, fieldErr(MembersField, "members is required")
	}
	tag := strings.TrimSpace(*req.Tag)
	if err := freeRootTag(st, td, tag); err != nil {
		return NodeDetail{}, err
	}
	links := WatchLinks(st, td, MembersField)
	st.Sources = append(st.Sources, state.Source{ID: state.MakeULID(), Node: state.Node{
		Kind: state.SourceKindAuto, Tag: tag, Enabled: req.Enabled == nil || *req.Enabled,
		Group: &state.AutoGroup{GroupType: "urltest", Strategy: newGroupStrategy()},
	}})
	n := &st.Sources[len(st.Sources)-1].Node
	var err error
	if n.Group.Members, err = groupMembers(st, td, *req.Members, nil); err != nil {
		return NodeDetail{}, err
	}
	if err := sameAsFold(st, n.Group.Members); err != nil {
		return NodeDetail{}, err
	}
	if req.Strategy != nil {
		if n.Group.Strategy, err = req.Strategy.merge(td, "strategy.", newGroupStrategy(), n.Group.Strategy); err != nil {
			return NodeDetail{}, err
		}
	}
	if err := links.Check(st); err != nil {
		return NodeDetail{}, err
	}
	return groupDetail(st, td, n), nil
}

func groupDetail(st *state.State, td *template.TemplateData, n *state.Node) NodeDetail {
	list := []NodeDetail{nodeDetail(st, n, nil)}
	FillBrokenMembers(st, td, list)
	return list[0]
}

// PatchGroup меняет присланные поля группы. Окно правит только корневую группу,
// поэтому и здесь группа папки или подписки не меняется. Круги проверяет сама —
// под прежним именем: переименование новых ссылок не создаёт.
func PatchGroup(st *state.State, td *template.TemplateData, tag, folder string, req GroupRequest) (NodeDetail, bool, error) {
	fail := func(err error) (NodeDetail, bool, error) { return NodeDetail{}, false, err }
	n, src, err := findNode(st, state.SourceKindAuto, tag, folder)
	switch {
	case err != nil:
		return fail(err)
	case src != nil && src.Kind == state.SourceKindSubscription:
		return fail(fieldErr("folder", "%q is a subscription: its nodes are managed by the provider, switch this one off instead", folder))
	case src != nil:
		return fail(fieldErr("folder", "a group inside a folder can only be switched on or off or deleted; add a group of your own with POST /state/groups"))
	case n.Group == nil:
		return fail(fmt.Errorf("group %q: %w", tag, ErrNotFound))
	}
	before, err := json.Marshal(n)
	if err != nil {
		return fail(err)
	}
	if req.Strategy != nil && n.Group.GroupType != "selector" {
		req.Strategy = req.Strategy.changedFrom(&n.Group.Strategy)
	}
	links := WatchLinks(st, td, MembersField)
	// Группа — копией: снимок до правки держит прежнюю.
	group := *n.Group
	n.Group = &group
	if req.Members != nil {
		if group.Members, err = groupMembers(st, td, *req.Members, group.Members); err != nil {
			return fail(err)
		}
		group.Default = heldDefault(group.Default, group.Members)
	}
	if req.Strategy != nil {
		if group.GroupType == "selector" {
			return fail(fieldErr("strategy", "%q is a selector, a server in it is chosen by hand: it has no strategy", n.Tag))
		}
		if group.Strategy, err = req.Strategy.merge(td, "strategy.", newGroupStrategy(), group.Strategy); err != nil {
			return fail(err)
		}
	}
	if req.Enabled != nil && n.Enabled != *req.Enabled {
		n.SetNodeEnabled(*req.Enabled)
	}
	if err := links.Check(st); err != nil {
		return fail(err)
	}
	if req.Tag != nil {
		from, to := n.Tag, strings.TrimSpace(*req.Tag)
		if to != from {
			if err := freeRootTag(st, td, to); err != nil {
				return fail(err)
			}
			n.Tag = to
			state.RenameRootName(st, from, to)
		}
	}
	after, err := json.Marshal(n)
	if err != nil {
		return fail(err)
	}
	return groupDetail(st, td, n), string(before) != string(after), nil
}
