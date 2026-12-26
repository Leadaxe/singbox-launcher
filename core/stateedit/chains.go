package stateedit

// Цепочки: создать и изменить, как окно цепочки Конфигуратора. Что цепочка не
// соберётся или пойдёт не тем путём, говорят одни функции окну и Debug API:
// `sing-box check` ошибок старта цепочки не ловит, а ядро из-за одной такой
// отвергает весь конфиг.

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/locale"
)

// HopsField, RewriteField — поля запроса с позициями и переопределениями.
const (
	HopsField    = "hops"
	RewriteField = "rewrite"
)

// ── Предупреждения, общие с окном ────────────────────────────────

const (
	chainNestedText        = "A nested chain (%s) is only allowed at the first position — move it to the top or remove it."
	chainForwardRefText    = "Chains %s are declared below this one in the sources list — a chain may only reference chains above it. Drag them higher, or this chain will not build."
	chainTagTakenText      = "The name “%s” is already taken by another node, Direction or chain — two outbounds with one tag cannot coexist, this chain will be dropped at build."
	chainRenameText        = "Chain %s is used as a position by: %s. After renaming, their position will point nowhere — fix those too."
	chainDetourEntryText   = "The first position (%s) dials through its own detour — the real path is longer than shown: one more hop precedes it that is not in this list."
	chainDetourIgnoredText = "Positions %s have their own detour — it does not apply inside a chain: a link always dials through the previous position. The path is exactly as shown."
	chainMissingText       = "These positions are no longer among the available targets: %s. A chain with such a reference will not reach the config."
)

// ChainHop — позиция цепочки глазами проверок.
type ChainHop struct {
	Tag      string // имя в конфиге
	Chain    bool   // другая цепочка
	Below    bool   // цепочка, которая стоит в списке источников ниже этой
	Detoured bool   // у узла свой detour
	Missing  bool   // цели нет или она выключена
}

// ChainDraft — цепочка до сохранения. WasTag — имя до правки, UsedIn — цепочки,
// которые называют её прежним именем и сами за новым не пойдут.
type ChainDraft struct {
	Tag, WasTag string
	Hops        []ChainHop
	TagTaken    bool
	UsedIn      []string
}

// Warnings — что в цепочке не так, но сохранить её можно: по-английски (Debug
// API) или на языке окна.
func (d ChainDraft) Warnings(localized bool) []string {
	linkText := fmt.Sprintf
	if localized {
		linkText = locale.Tf
	}
	tags := func(from int, is func(h ChainHop) bool) string {
		var out []string
		for i, h := range d.Hops {
			if i >= from && is(h) {
				out = append(out, h.Tag)
			}
		}
		return strings.Join(out, ", ")
	}
	var out []string
	// Звено — «узел через предыдущую позицию», а цепочка не узел.
	if nested := tags(1, func(h ChainHop) bool { return h.Chain }); nested != "" {
		out = append(out, linkText(chainNestedText, nested))
	}
	// Сборка ссылается только на цепочку выше по списку: так круги между
	// цепочками невозможны по построению.
	if below := tags(0, func(h ChainHop) bool { return h.Below }); below != "" {
		out = append(out, linkText(chainForwardRefText, below))
	}
	if renamed := d.Tag != "" && d.Tag != d.WasTag; renamed {
		if d.TagTaken {
			out = append(out, linkText(chainTagTakenText, d.Tag))
		}
		if len(d.UsedIn) > 0 {
			out = append(out, linkText(chainRenameText, d.WasTag, strings.Join(d.UsedIn, ", ")))
		}
	}
	// Свой detour узла значит разное: на первой позиции узел идёт как есть и
	// путь длиннее показанного, а на остальных ядро заменяет detour позицией
	// ниже, и настройка узла просто не действует.
	if len(d.Hops) > 0 && d.Hops[0].Detoured {
		out = append(out, linkText(chainDetourEntryText, d.Hops[0].Tag))
	}
	if ignored := tags(1, func(h ChainHop) bool { return h.Detoured }); ignored != "" {
		out = append(out, linkText(chainDetourIgnoredText, ignored))
	}
	if missing := tags(0, func(h ChainHop) bool { return h.Missing }); missing != "" {
		out = append(out, linkText(chainMissingText, missing))
	}
	return out
}

// ── Позиции в состоянии ──────────────────────────────────────────

// chainTargets — на что цепочка может сослаться в этом состоянии.
type chainTargets struct {
	*memberTargets
	td     *template.TemplateData
	finals map[string]string // адрес узла контейнера → имя в конфиге
}

func newChainTargets(st *state.State, td *template.TemplateData) *chainTargets {
	return &chainTargets{memberTargets: newMemberTargets(st, td), td: td}
}

func hopKey(l state.NodeLink) string { return l.FolderID + "\x00" + l.Tag }

func (t *chainTargets) finalTag(l state.NodeLink) string {
	if l.FolderID == "" {
		return l.Tag
	}
	if t.finals == nil {
		t.finals = map[string]string{}
		for _, f := range FinalNodeTags(t.st, false, t.td.SystemOutboundTags()) {
			key := hopKey(state.NodeLink{FolderID: t.st.Sources[f.Source].ID, Tag: f.Raw})
			if _, dup := t.finals[key]; !dup {
				t.finals[key] = f.Tag
			}
		}
	}
	if tag := t.finals[hopKey(l)]; tag != "" {
		return tag
	}
	return l.Tag
}

// problem — почему ссылка позицией не станет; пусто — цель есть. Вида у позиции
// нет: Направление и сервер корня различает само имя.
func (t *chainTargets) problem(l state.NodeLink) string {
	if _, isDirection := t.directions[l.Tag]; l.FolderID == "" && isDirection {
		l.Type = configtypes.LinkTypeDirection
	}
	if why := t.memberTargets.problem(l); why != "" || l.FolderID == "" {
		return why
	}
	src, n := state.FindNodeByLink(t.st.Sources, l)
	switch {
	case src == nil || n == nil:
		return ""
	case n.Kind == state.SourceKindChain:
		return fmt.Sprintf("%q is a chain inside a folder: only a chain outside folders can be a hop", l.Tag)
	case src.Replace != nil && strings.TrimSpace(src.Replace.Tag) != "":
		return fmt.Sprintf("%s is shown as one group: send that group, {\"tag\": %q}", quoted(src.Kind, containerName(src)), strings.TrimSpace(src.Replace.Tag))
	}
	return ""
}

// hop — позиция l цепочки, которая стоит в источнике at; why — чем плоха цель.
func (t *chainTargets) hop(l state.NodeLink, at int) (h ChainHop, why string) {
	why = t.problem(l)
	h = ChainHop{Tag: t.finalTag(l), Missing: why != ""}
	src, n := state.FindNodeByLink(t.st.Sources, l)
	if n == nil || h.Missing {
		return h, why
	}
	if n.Kind == state.SourceKindChain {
		h.Chain = true
		for i := at + 1; i < len(t.st.Sources); i++ {
			h.Below = h.Below || src == &t.st.Sources[i]
		}
		return h, why
	}
	detour := n.Detour
	if detour == nil && l.FolderID != "" && n.Kind == state.SourceKindServer {
		detour = src.Detour
	}
	if detour != nil && t.problem(*detour) == "" {
		_, to := state.FindNodeByLink(t.st.Sources, *detour)
		h.Detoured = to == nil || to.Kind != state.SourceKindChain // через цепочку сервер не ходит
	}
	return h, why
}

func (t *chainTargets) hops(n *state.Node, at int) []ChainHop {
	out := make([]ChainHop, 0, len(n.Hops))
	for _, l := range n.Hops {
		h, _ := t.hop(l, at)
		out = append(out, h)
	}
	return out
}

func hopTags(hops []ChainHop) []string {
	out := make([]string, 0, len(hops))
	for _, h := range hops {
		out = append(out, h.Tag)
	}
	return out
}

// ── Чтение ───────────────────────────────────────────────────────

// ChainDetail — цепочка для ответа: те же поля, что принимает запись.
type ChainDetail struct {
	NodeDetail
	Interrupt bool                   `json:"interrupt_exist_connections"`
	Rewrite   map[string]interface{} `json:"rewrite,omitempty"`
	Warnings  []string               `json:"warnings,omitempty"`
}

func (t *chainTargets) detail(n *state.Node, at int) ChainDetail {
	src := &t.st.Sources[at]
	if n == &src.Node {
		src = nil
	}
	c := configtypes.ChainFromBody(n.Body, nil)
	d := ChainDetail{NodeDetail: nodeDetail(t.st, n, src), Interrupt: c.InterruptExistConnections, Rewrite: c.Rewrite}
	draft := ChainDraft{Tag: n.Tag, Hops: t.hops(n, at)}
	// Имя цепочки папки проверяется в папке, а в конфиге оно одно со всеми.
	draft.TagTaken = src != nil && KnownRuleTargets(t.st, t.td)[n.Tag]
	c.Hops = hopTags(draft.Hops)
	if why := config.ChainEmitError(n.Tag, c); why != "" {
		d.Warnings = append(d.Warnings, "This chain will not get into the config: "+why+".")
	}
	d.Warnings = append(d.Warnings, draft.Warnings(false)...)
	return d
}

// eachChain — цепочки корня и папок в порядке состояния.
func eachChain(st *state.State, visit func(n *state.Node, at int)) {
	for i := range st.Sources {
		src := &st.Sources[i]
		if src.Kind == state.SourceKindChain {
			visit(&src.Node, i)
		}
		if src.Kind != state.SourceKindFolder {
			continue
		}
		for k := range src.Nodes {
			if src.Nodes[k].Kind == state.SourceKindChain {
				visit(&src.Nodes[k], i)
			}
		}
	}
}

// ListChains — все цепочки в порядке состояния.
func ListChains(st *state.State, td *template.TemplateData) []ChainDetail {
	t, out := newChainTargets(st, td), []ChainDetail{}
	eachChain(st, func(n *state.Node, at int) { out = append(out, t.detail(n, at)) })
	return out
}

// GetChain — одна цепочка и её запись, как она лежит в состоянии.
func GetChain(st *state.State, td *template.TemplateData, tag, folder string) (ChainDetail, state.Node, error) {
	n, at, err := findChain(st, tag, folder)
	if err != nil {
		return ChainDetail{}, state.Node{}, err
	}
	return newChainTargets(st, td).detail(n, at), *n, nil
}

// findChain — цепочка и индекс её источника: её самой или её папки.
func findChain(st *state.State, tag, folder string) (*state.Node, int, error) {
	n, src, err := findNode(st, state.SourceKindChain, tag, folder)
	if err != nil {
		return nil, -1, err
	}
	for i := range st.Sources {
		if s := &st.Sources[i]; s == src || &s.Node == n {
			return n, i, nil
		}
	}
	return nil, -1, fmt.Errorf("chain %q: %w", tag, ErrNotFound)
}

// ── Создать и изменить ───────────────────────────────────────────

// ChainRequest — тело POST и PATCH /state/chains; nil — поле не прислано. Hops и
// Rewrite заменяются целиком: null внутри rewrite — не сброс, а «убрать опцию».
type ChainRequest struct {
	Tag       *string
	Enabled   *bool
	Hops      *[]state.NodeLink
	Interrupt *bool
	Rewrite   *map[string]interface{}
}

// AddChain заводит цепочку в конце списка источников — запись та же, что у «Add
// hop chain». Круги проверяет сама.
func AddChain(st *state.State, td *template.TemplateData, req ChainRequest) (ChainDetail, error) {
	if req.Tag == nil {
		return ChainDetail{}, fieldErr("tag", "tag is required")
	}
	if req.Hops == nil {
		return ChainDetail{}, fieldErr(HopsField, "hops is required")
	}
	tag := strings.TrimSpace(*req.Tag)
	if err := chainTagFree(st, td, nil, tag); err != nil {
		return ChainDetail{}, err
	}
	links := watchHops(st, td)
	src := state.NewChainSource(tag, nil)
	src.ID, src.Body = state.MakeULID(), configtypes.ChainBody(&configtypes.SourceChain{})
	src.Enabled = req.Enabled == nil || *req.Enabled
	st.Sources = append(st.Sources, src)
	at := len(st.Sources) - 1
	n := &st.Sources[at].Node
	req.Tag, req.Enabled = nil, nil
	if err := changeChain(st, td, links, n, at, req); err != nil {
		return ChainDetail{}, err
	}
	return newChainTargets(st, td).detail(n, at), nil
}

// PatchChain меняет присланные поля цепочки корня или папки. Круги проверяет сама —
// под прежним именем: переименование новых ссылок не создаёт.
func PatchChain(st *state.State, td *template.TemplateData, tag, folder string, req ChainRequest) (ChainDetail, bool, error) {
	fail := func(err error) (ChainDetail, bool, error) { return ChainDetail{}, false, err }
	n, at, err := findChain(st, tag, folder)
	if err != nil {
		return fail(err)
	}
	if st.Sources[at].Kind == state.SourceKindSubscription {
		return fail(fieldErr("folder", "%q is a subscription: its nodes are managed by the provider, switch this one off instead", folder))
	}
	before, err := json.Marshal(n)
	if err != nil {
		return fail(err)
	}
	if err := changeChain(st, td, watchHops(st, td), n, at, req); err != nil {
		return fail(err)
	}
	after, err := json.Marshal(n)
	if err != nil {
		return fail(err)
	}
	return newChainTargets(st, td).detail(n, at), string(before) != string(after), nil
}

// watchHops — WatchLinks для правки, которая ставит позиции.
func watchHops(st *state.State, td *template.TemplateData) *LinkGuard {
	links := WatchLinks(st, td, DetourField)
	links.field = HopsField
	return links
}

func changeChain(st *state.State, td *template.TemplateData, links *LinkGuard, n *state.Node, at int, req ChainRequest) error {
	from, to := n.Tag, n.Tag
	if req.Tag != nil {
		if to = strings.TrimSpace(*req.Tag); to != from {
			var folder *state.Source
			if n != &st.Sources[at].Node {
				folder = &st.Sources[at]
			}
			if err := chainTagFree(st, td, folder, to); err != nil {
				return err
			}
		}
	}
	if req.Hops != nil {
		sent := make([]state.NodeLink, 0, len(*req.Hops))
		for _, l := range *req.Hops {
			sent = append(sent, state.NodeLink{FolderID: strings.TrimSpace(l.FolderID), Tag: strings.TrimSpace(l.Tag)})
		}
		// Прочитанный список, присланный обратно, — не правка, каким бы он ни был.
		if len(sent) == 0 || !reflect.DeepEqual(sent, n.Hops) {
			if err := checkHops(newChainTargets(st, td), n, at, sent); err != nil {
				return err
			}
			n.Hops = sent
		}
	}
	c := configtypes.ChainFromBody(n.Body, nil)
	if req.Interrupt != nil {
		c.InterruptExistConnections = *req.Interrupt
	}
	if req.Rewrite != nil {
		if err := checkRewrite(*req.Rewrite); err != nil {
			return err
		}
		c.Rewrite = *req.Rewrite
	}
	if req.Interrupt != nil || req.Rewrite != nil {
		n.Body = configtypes.ChainBody(c)
	}
	if req.Enabled != nil && n.Enabled != *req.Enabled {
		n.SetNodeEnabled(*req.Enabled)
	}
	if err := links.Check(st); err != nil {
		return err
	}
	if req.Tag != nil || req.Hops != nil || req.Interrupt != nil || req.Rewrite != nil {
		c.Hops = hopTags(newChainTargets(st, td).hops(n, at))
		graph := build.NewLinkGraph(links.st, td, false).ChainEntries()
		for _, p := range config.ChainEditIssues(graph, from, config.ChainOutboundObject(to, c)) {
			field := HopsField
			switch p.Code {
			case "chain_rewrite_detour":
				field = RewriteField
			case "chain_hop_tag_taken":
				field = "tag"
			}
			return fieldErr(field, "%s", (&LinkRefusal{Chain: &p}).Text(false))
		}
	}
	if to != from {
		renameChain(st, n, at, to)
	}
	return nil
}

// checkHops — присланный список позиций. Позиция, которая уже стоит в цепочке,
// остаётся и без цели: подписка может её вернуть.
func checkHops(t *chainTargets, n *state.Node, at int, sent []state.NodeLink) error {
	refuse := func(i int, why string) error {
		field := fmt.Sprintf("%s[%d]", HopsField, i)
		return fieldErr(field, "%s: %s. Nothing was changed", field, why)
	}
	kept := map[string]bool{}
	for _, l := range n.Hops {
		kept[hopKey(l)] = true
	}
	hops, whys := make([]ChainHop, len(sent)), make([]string, len(sent))
	for i, l := range sent {
		if l.Tag == "" {
			return refuse(i, "tag is required")
		}
		hops[i], whys[i] = t.hop(l, at)
	}
	if why := config.ChainEmitError(n.Tag, &configtypes.SourceChain{Hops: hopTags(hops)}); why != "" {
		return fieldErr(HopsField, "%s: %s. Nothing was changed", HopsField, why)
	}
	for i, l := range sent {
		if whys[i] != "" && !kept[hopKey(l)] {
			return refuse(i, whys[i])
		}
	}
	for i, h := range hops {
		if i > 0 && h.Chain {
			return refuse(i, fmt.Sprintf("%q is a chain, and a chain can only be the first hop: put it first or leave it out", h.Tag))
		}
	}
	return nil
}

func checkRewrite(rewrite map[string]interface{}) error {
	types := make([]string, 0, len(rewrite))
	for typ := range rewrite {
		types = append(types, typ)
	}
	sort.Strings(types)
	for _, typ := range types {
		if strings.TrimSpace(typ) == "" {
			return fieldErr(RewriteField, "rewrite: a server type is empty: use the type from sing-box, for example \"vless\". Nothing was changed")
		}
		field := RewriteField + "." + typ
		options, ok := rewrite[typ].(map[string]interface{})
		if !ok {
			return fieldErr(field, "%s must be an object with the options of this server type. Nothing was changed", field)
		}
		for key := range options {
			if strings.TrimSpace(key) == "" {
				return fieldErr(field, "%s: the name of an option is empty. Nothing was changed", field)
			}
		}
	}
	return nil
}

// chainTagFree — имя, годное новой или переименованной цепочке: в папке folder или
// в корне (nil).
func chainTagFree(st *state.State, td *template.TemplateData, folder *state.Source, tag string) error {
	if tag == "" {
		return fieldErr("tag", "the chain needs a name: Directions and rules reference it. Nothing was changed")
	}
	if folder == nil {
		return freeRootTag(st, td, tag)
	}
	for i := range folder.Nodes {
		if folder.Nodes[i].Tag == tag {
			return fieldErr("tag", "tag %q is already taken in folder %q. Nothing was changed", tag, containerName(folder))
		}
	}
	return nil
}

// renameChain даёт цепочке имя to и ведёт за ней ссылки. Ссылки на имя, которое в
// папке носит ещё кто-то, остаются у него.
func renameChain(st *state.State, n *state.Node, at int, to string) {
	from := n.Tag
	n.Tag = to
	src := &st.Sources[at]
	if n == &src.Node {
		state.RenameRootName(st, from, to)
		return
	}
	for i := range src.Nodes {
		if src.Nodes[i].Tag == from {
			return
		}
	}
	old := state.NodeLink{FolderID: strings.TrimSpace(src.ID), Tag: from}
	state.EditNodeLinks(st.Sources, func(l state.NodeLink, space string) (state.NodeLink, state.LinkAction) {
		if !l.Addresses(space, old) {
			return l, state.LinkKeep
		}
		l.Tag = to
		return l, state.LinkReplace
	})
}
