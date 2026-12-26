package stateedit

// Одна запись DNS: список, чтение, изменить, включить и выключить, передвинуть,
// удалить. Остальные записи секции не меняются.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// Переменные состояния, в которых живут DNS-скаляры (core/build/sync_dns.go).
const (
	varDNSFinal    = "dns_final"
	varDNSResolver = "dns_default_domain_resolver"
)

// ── Серверы ──────────────────────────────────────────────────────

// DNSServerView — строка списка DNS-серверов.
type DNSServerView struct {
	// Tag — тег сервера; у сервера пресета — `<пресет>:<тег>`, как в конфиге.
	Tag   string              `json:"tag"`
	Index int                 `json:"index"`
	Kind  state.DNSServerKind `json:"kind"`
	// Enabled — на деле: у сервера пресета включено и правило, которое его даёт.
	Enabled bool `json:"enabled"`
	// OffBy — что выключено: server, source (правило-пресет, которое его даёт) или
	// both.
	OffBy string `json:"off_by,omitempty"`
	// Required — сервер нужен шаблону: не выключается и не удаляется.
	Required bool     `json:"required,omitempty"`
	UsedBy   []UsedBy `json:"used_by"`
	// TurnOffNeedsTarget — выключить можно только с заменой.
	TurnOffNeedsTarget bool            `json:"turn_off_needs_target"`
	Record             state.DNSServer `json:"record"`
}

// DNSEditor — правка записей DNS одного состояния; Template и Decls — nil без
// шаблона.
type DNSEditor struct {
	State    *state.State
	Template *template.TemplateData
	Decls    *state.RecordVarDecls
}

// NewDNSEditor готовит состояние к правке DNS: досевает записи каталога
// шаблона, которых в нём ещё нет, — без записи сервер шаблона не адресовать.
func NewDNSEditor(st *state.State, td *template.TemplateData, decls *state.RecordVarDecls) *DNSEditor {
	state.ApplyRecordVars(st, decls)
	return &DNSEditor{State: st, Template: td, Decls: decls}
}

// materializeScalars записывает в состояние final и резолвер, взятые из
// умолчаний шаблона: иначе ссылку на них ни увидеть, ни перевести. Возвращает
// откат — запись остаётся, только если перевод их сменил.
func (e *DNSEditor) materializeScalars() (restore func()) {
	st := e.State
	if e.Template == nil {
		return func() {}
	}
	added := map[string]string{}
	for name, field := range map[string]string{varDNSFinal: st.DNS.Final, varDNSResolver: st.DNS.DefaultDomainResolver} {
		set := field != ""
		for _, v := range st.Vars {
			set = set || v.Name == name
		}
		if v, ok := template.VarByName(e.Template.Vars, name); ok && !set {
			if def := v.DefaultValue.ForTarget(build.TargetSpecFromState(st)); def != "" {
				added[name] = def
			}
		}
	}
	for _, name := range []string{varDNSFinal, varDNSResolver} {
		if def := added[name]; def != "" {
			st.Vars = append(st.Vars, state.SettingVar{Name: name, Value: def})
		}
	}
	return func() {
		kept := st.Vars[:0:0]
		for _, v := range st.Vars {
			if def, ok := added[v.Name]; !ok || v.Value != def {
				kept = append(kept, v)
			}
		}
		if len(kept) != len(st.Vars) {
			st.Vars = kept
		}
	}
}

// refs — кто держит сервер tag; groups — считать ли состав групп.
func (e *DNSEditor) refs(tag string, groups bool) []UsedBy {
	defer e.materializeScalars()()
	keys := dnsRuleKeys(e.State.DNS.Rules)
	out := []UsedBy{}
	seen := map[UsedBy]bool{}
	for _, ref := range state.DNSServerRefs(e.State, e.Decls, groups) {
		if ref.Tag != tag || ref.UsedBy == "required" {
			continue
		}
		u := UsedBy{Kind: ref.UsedBy}
		if i := strings.Index(ref.UsedBy, ":"); i >= 0 {
			u = UsedBy{Kind: ref.UsedBy[:i], Name: ref.UsedBy[i+1:]}
		}
		if ref.Rule >= 0 {
			u.Name = keys[ref.Rule]
		}
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	return out
}

func dnsServerTag(srv state.DNSServer) string {
	if srv.Kind == state.DNSServerKindPreset {
		return srv.Ref
	}
	return srv.Tag
}

func (e *DNSEditor) required(srv state.DNSServer) bool {
	return srv.Kind != state.DNSServerKindPreset && e.Decls != nil && e.Decls.DNSServerRequired[srv.Tag]
}

func (e *DNSEditor) serverView(i int) DNSServerView {
	srv := e.State.DNS.Servers[i]
	tag := dnsServerTag(srv)
	off := offBy(!srv.Enabled, srv.Kind == state.DNSServerKindPreset && !presetRuleOn(e.State, srv.Ref))
	return DNSServerView{
		Tag: tag, Index: i, Kind: srv.Kind, Enabled: off == "", OffBy: off, Required: e.required(srv),
		UsedBy: e.refs(tag, true), TurnOffNeedsTarget: srv.Enabled && len(e.refs(tag, false)) > 0, Record: srv,
	}
}

// presetRuleOn — включено ли правило-пресет, которое даёт сервер ref
// (`<пресет>:<тег>`).
func presetRuleOn(st *state.State, ref string) bool {
	id, _, _ := strings.Cut(ref, ":")
	for i := range st.Rules {
		if r := &st.Rules[i]; r.Kind == state.RuleKindPreset && r.Ref == id && r.Enabled {
			return true
		}
	}
	return false
}

// Servers — DNS-серверы в порядке состояния.
func (e *DNSEditor) Servers() []DNSServerView {
	out := make([]DNSServerView, 0, len(e.State.DNS.Servers))
	for i := range e.State.DNS.Servers {
		out = append(out, e.serverView(i))
	}
	return out
}

func (e *DNSEditor) findServer(tag string) (int, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return -1, fieldErr("tag", "tag is required")
	}
	for i, srv := range e.State.DNS.Servers {
		if dnsServerTag(srv) == tag {
			return i, nil
		}
	}
	return -1, fmt.Errorf("dns server %q: %w", tag, ErrNotFound)
}

// Server — один DNS-сервер.
func (e *DNSEditor) Server(tag string) (DNSServerView, error) {
	i, err := e.findServer(tag)
	if err != nil {
		return DNSServerView{}, err
	}
	return e.serverView(i), nil
}

// release освобождает сервер tag от ссылок перед выключением (groups false) или
// удалением (true): без ссылок — ничего, без target — *ConflictError с
// перечнем, с target — переводит все на него. Возвращает переведённое.
func (e *DNSEditor) release(tag, target string, groups bool) (*Moved, error) {
	held := e.refs(tag, groups)
	target = strings.TrimSpace(target)
	if target != "" {
		i, err := e.findServer(target)
		if err != nil || target == tag {
			return nil, fieldErr("target", "target must be another DNS server of the list, got %q", target)
		}
		if !e.State.DNS.Servers[i].Enabled {
			return nil, fieldErr("target", "dns server %q is switched off", target)
		}
	}
	if len(held) == 0 {
		return nil, nil
	}
	if target == "" {
		return nil, &ConflictError{
			Msg:    fmt.Sprintf("dns server %q is in use: pass target=<tag of another DNS server> to move everything that uses it", tag),
			UsedBy: held,
		}
	}
	restore := e.materializeScalars()
	state.MoveDNSServerRefs(e.State, e.Decls, state.DNSRefMove{From: tag, To: target, Groups: groups})
	restore()
	if left := e.refs(tag, groups); len(left) > 0 {
		return nil, &ConflictError{Msg: e.stuckText(tag, target, left), UsedBy: left}
	}
	if srv := e.State.DNS.Servers[e.mustFind(target)]; groups && srv.Kind == state.DNSServerKindUser &&
		srv.Body["type"] == "group" && len(state.DNSGroupHosts(srv.Body["servers"])) == 0 {
		return nil, fieldErr("target", "dns group %q would be left without servers", target)
	}
	moved := &Moved{Target: target, Refs: make([]string, 0, len(held))}
	for _, u := range held {
		moved.Refs = append(moved.Refs, strings.TrimSuffix(u.Kind+":"+u.Name, ":"))
	}
	return moved, nil
}

// stuckText — почему ссылки left остались на tag и что с этим делать.
func (e *DNSEditor) stuckText(tag, target string, left []UsedBy) string {
	var fixed, self []string
	onlyGroups := true
	for _, u := range left {
		onlyGroups = onlyGroups && u.Kind == "group"
		switch {
		case (u.Kind == "group" || u.Kind == "server") && u.Name == target:
			self = append(self, u.Kind+" "+strconv.Quote(u.Name))
		default:
			fixed = append(fixed, u.Kind+" "+strconv.Quote(u.Name))
		}
	}
	text := fmt.Sprintf("dns server %q is still in use", tag)
	if len(self) > 0 {
		text += fmt.Sprintf(": %q itself asks %q for the address of its server, so it cannot take its place: choose another target", target, tag)
	}
	if len(fixed) > 0 {
		text += fmt.Sprintf(": %s names it in the template itself, and that part cannot be changed, whatever the target is: ", strings.Join(fixed, ", "))
		if onlyGroups {
			text += fmt.Sprintf("switch %q off instead (PATCH /state/dns/servers/enabled), a group skips a server that is off", tag)
		} else {
			text += "switch off or delete what names it first"
		}
	}
	return text + nothingChanged
}

// mustFind — индекс сервера, который уже находили.
func (e *DNSEditor) mustFind(tag string) int {
	i, _ := e.findServer(tag) // найден вызывающим
	return i
}

// DNSServerChange — исход правки сервера.
type DNSServerChange struct {
	Server DNSServerView
	Moved  *Moved
	// AlsoEnabled — участники, включённые вместе с группой.
	AlsoEnabled []string
	Changed     bool
}

// SetServerEnabled включает или выключает DNS-сервер. Правила — галки вкладки
// DNS (SPEC 173, SPEC 212): `required` не выключается; занятый выключается
// только с target; членство в группе выключению не мешает; вместе с группой
// включаются её участники — без них её в конфиге нет.
func (e *DNSEditor) SetServerEnabled(tag string, enabled bool, target string) (*DNSServerChange, error) {
	i, err := e.findServer(tag)
	if err != nil {
		return nil, err
	}
	if enabled && strings.TrimSpace(target) != "" {
		return nil, fieldErr("target", "target applies only when the server is switched off")
	}
	srv := &e.State.DNS.Servers[i]
	res := &DNSServerChange{Changed: srv.Enabled != enabled}
	switch {
	case !res.Changed:
	case enabled:
		srv.Enabled = true
		res.AlsoEnabled = e.enableGroupMembers(*srv)
	case e.required(*srv):
		return nil, conflictErr("dns server %q is required by the template: it cannot be switched off", tag)
	default:
		if res.Moved, err = e.release(dnsServerTag(*srv), target, false); err != nil {
			return nil, err
		}
		srv.Enabled = false
	}
	res.Server = e.serverView(i)
	return res, nil
}

func (e *DNSEditor) enableGroupMembers(group state.DNSServer) []string {
	want := map[string]bool{}
	// Состав группы виден как ссылки, которые держит она: и у своей, и у
	// шаблонной с составом из переменной.
	for _, ref := range state.DNSServerRefs(e.State, e.Decls, true) {
		if ref.UsedBy == "group:"+group.Tag {
			want[ref.Tag] = true
		}
	}
	var out []string
	for i := range e.State.DNS.Servers {
		if s := &e.State.DNS.Servers[i]; s.Kind != state.DNSServerKindPreset && want[s.Tag] && !s.Enabled {
			s.Enabled = true
			out = append(out, s.Tag)
		}
	}
	return out
}

// DNSServerPatch — меняемые поля DNS-сервера; nil — не меняется.
type DNSServerPatch struct {
	// Kind и Ref приходят с прочитанной записью и обязаны совпасть с ней.
	Kind, Ref *string
	Enabled   *bool
	// Tag — новое имя (только user); ссылки идут за ним.
	Tag *string
	// Body — сливается в тело по ключам, null убирает ключ (только user).
	Body map[string]interface{}
	// Vars — значения переменных (только template), nil — к умолчанию.
	Vars map[string]*string
	// Target — замена, когда Enabled выключает занятый сервер.
	Target string
}

// PatchServer меняет одну запись DNS-сервера.
func (e *DNSEditor) PatchServer(tag string, p DNSServerPatch) (*DNSServerChange, error) {
	i, err := e.findServer(tag)
	if err != nil {
		return nil, err
	}
	srv := &e.State.DNS.Servers[i]
	if err := sameRecord("dns server", string(srv.Kind), srv.Ref, p.Kind, p.Ref); err != nil {
		return nil, err
	}
	if p.Tag != nil && strings.TrimSpace(*p.Tag) == srv.Tag {
		p.Tag = nil
	}
	was, err := json.Marshal(srv)
	if err != nil {
		return nil, err
	}
	if srv.Kind != state.DNSServerKindUser && (p.Body != nil || p.Tag != nil) {
		return nil, fieldErr("body", "dns server %q is kind=%s: its body and tag come from the template; add your own server instead", tag, srv.Kind)
	}
	if srv.Kind != state.DNSServerKindTemplate && p.Vars != nil {
		return nil, fieldErr("vars", "vars are allowed only on kind=template")
	}
	if len(p.Body) > 0 {
		if _, has := p.Body["tag"]; has {
			return nil, fieldErr("body.tag", "rename with the tag field, not body.tag")
		}
		if detour, _ := p.Body["detour"].(string); detour != "" && detour != srv.Body["detour"] && !RuleTargets(e.State, e.Template)[detour] {
			return nil, fieldErr("body.detour", "unknown detour %q", detour)
		}
		srv.Body = mergeBody(srv.Body, p.Body)
	}
	if len(p.Vars) > 0 {
		if srv.Vars, err = e.mergeVars(*srv, p.Vars); err != nil {
			return nil, err
		}
	}
	if p.Tag != nil {
		if err := e.renameServer(i, strings.TrimSpace(*p.Tag)); err != nil {
			return nil, err
		}
	}
	res := &DNSServerChange{}
	if p.Enabled != nil {
		if res, err = e.SetServerEnabled(dnsServerTag(*srv), *p.Enabled, p.Target); err != nil {
			return nil, err
		}
	} else if p.Target != "" {
		return nil, fieldErr("target", "target applies only with enabled false")
	}
	now, err := json.Marshal(e.State.DNS.Servers[i])
	if err != nil {
		return nil, err
	}
	res.Changed = !bytes.Equal(was, now) || res.Moved != nil || len(res.AlsoEnabled) > 0
	res.Server = e.serverView(i)
	return res, nil
}

func (e *DNSEditor) mergeVars(srv state.DNSServer, patch map[string]*string) (map[string]string, error) {
	out := make(map[string]string, len(srv.Vars)+len(patch))
	for k, v := range srv.Vars {
		out[k] = v
	}
	for name, v := range patch {
		decl, ok := e.Decls.DNSServerVarDecl(srv.Tag, name)
		if !ok {
			return nil, fieldErr("vars."+name, "dns server %q has no variable %q", srv.Tag, name)
		}
		value := ""
		if v != nil {
			value = strings.TrimSpace(*v)
		}
		if value == "" || value == decl.Default { // «следовать шаблону», как в окне
			delete(out, name)
			continue
		}
		if value != srv.Vars[name] {
			clean, err := e.checkVar(srv.Tag, name, value)
			if err != nil {
				return nil, err
			}
			value = clean
		}
		out[name] = value
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// checkVar — значение переменной шаблонного сервера: выход — как у body.detour,
// остальное — как поля вкладок: строки окна сервера строит один с ними код.
func (e *DNSEditor) checkVar(tag, name, value string) (string, error) {
	if e.Template == nil {
		return value, nil
	}
	for _, v := range e.Template.DNSServerVars[tag] {
		if v.Name != name {
			continue
		}
		if v.Type == "outbound" {
			// Как body.detour: reject и drop — действия правила, сервер с ними из
			// конфига выпал бы.
			if known := RuleTargets(e.State, e.Template); !known[value] {
				return "", refuseRule(VarsField+"."+name, "%s.%s: %s", VarsField, name, unknownOutbound("", value, known).Msg)
			}
			return value, nil
		}
		return NewVarsEditor(e.State, e.Template, e.Decls, build.TargetSpecFromState(e.State)).check(v, value)
	}
	return value, nil
}

// sameRecord — вид и ссылка, присланные вместе с прочитанной записью.
func sameRecord(what, kind, ref string, sentKind, sentRef *string) error {
	if sentKind != nil && *sentKind != kind {
		return refuseRule("kind", "the kind of a %s is not changed: this one is %s", what, kind)
	}
	if sentRef != nil && *sentRef != ref {
		return refuseRule("ref", "ref of a %s is not changed: this one has %q", what, ref)
	}
	return nil
}

func (e *DNSEditor) renameServer(i int, next string) error {
	st := e.State
	old := st.DNS.Servers[i].Tag
	if next == old {
		return nil
	}
	if next == "" {
		return fieldErr("tag", "tag must not be empty")
	}
	if st.DNS.FindServerByTag(next) >= 0 || templateDNSTags(e.Template)[next] {
		return fieldErr("tag", "dns server tag %q is taken", next)
	}
	st.DNS.Servers[i].Tag = next
	state.MoveDNSServerRefs(st, e.Decls, state.DNSRefMove{From: old, To: next, Groups: true, Rename: true})
	if left := e.refs(old, true); len(left) > 0 {
		return &ConflictError{Msg: fmt.Sprintf("dns server %q cannot be renamed: these places keep the old name", old), UsedBy: left}
	}
	return nil
}

// DeleteDNSServerResult — исход удаления DNS-сервера.
type DeleteDNSServerResult struct {
	Tag   string `json:"tag"`
	Moved *Moved `json:"moved,omitempty"`
}

// DeleteServer удаляет DNS-сервер, свой или шаблонный: шаблонный возвращается
// RestoreTemplateServers, обязательный не удаляется. Занятый удаляется только с
// target — на него переходят все ссылки (release).
func (e *DNSEditor) DeleteServer(tag, target string) (*DeleteDNSServerResult, error) {
	i, err := e.findServer(tag)
	if err != nil {
		return nil, err
	}
	srv := e.State.DNS.Servers[i]
	switch {
	case srv.Kind == state.DNSServerKindPreset:
		return nil, refuseRule("tag", "dns server %q belongs to a preset rule and comes with it: switch it off with PATCH /state/dns/servers/enabled", tag)
	case e.required(srv):
		return nil, refuseRule("tag", "dns server %q is required by the template: it cannot be deleted", tag)
	}
	moved, err := e.release(srv.Tag, target, true)
	if err != nil {
		return nil, err
	}
	e.State.DNS.Servers = append(e.State.DNS.Servers[:i:i], e.State.DNS.Servers[i+1:]...)
	return &DeleteDNSServerResult{Tag: srv.Tag, Moved: moved}, nil
}

// ── Правила ──────────────────────────────────────────────────────

// DNSRuleView — строка списка DNS-правил.
type DNSRuleView struct {
	// Key — адрес правила: считается от содержимого без `enabled`, поэтому не
	// сдвигается, когда меняются другие правила.
	Key     string            `json:"key"`
	Index   int               `json:"index"`
	Kind    state.DNSRuleKind `json:"kind"`
	Name    string            `json:"name,omitempty"`
	Enabled bool              `json:"enabled"`
	Record  state.DNSRule     `json:"record"`
}

// dnsRuleKeys — ключи правил списка по порядку. Правила с одинаковым
// содержимым различаются номером повтора.
func dnsRuleKeys(rules []state.DNSRule) []string {
	out := make([]string, len(rules))
	seen := map[string]int{}
	for i, r := range rules {
		key := "preset:" + r.Ref
		if r.Kind != state.DNSRuleKindPreset {
			r.Enabled = false
			raw, err := json.Marshal(r)
			if err != nil {
				raw = []byte(fmt.Sprint(r)) // не из JSON не бывает; адрес всё равно нужен
			}
			sum := sha256.Sum256(raw)
			key = "user:" + hex.EncodeToString(sum[:5])
		}
		if seen[key]++; seen[key] > 1 {
			key = fmt.Sprintf("%s~%d", key, seen[key])
		}
		out[i] = key
	}
	return out
}

func dnsRuleView(st *state.State, i int) DNSRuleView {
	r := st.DNS.Rules[i]
	return DNSRuleView{Key: dnsRuleKeys(st.DNS.Rules)[i], Index: i, Kind: r.Kind, Name: r.Name, Enabled: r.Enabled, Record: r}
}

// ListDNSRules — DNS-правила в порядке применения.
func ListDNSRules(st *state.State) []DNSRuleView {
	out := make([]DNSRuleView, 0, len(st.DNS.Rules))
	for i := range st.DNS.Rules {
		out = append(out, dnsRuleView(st, i))
	}
	return out
}

// findDNSRule — правило по ключу, а без совпадения — по имени, если его носит
// одно правило.
func findDNSRule(st *state.State, ref string) (int, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return -1, fieldErr("key", "key is required")
	}
	for i, key := range dnsRuleKeys(st.DNS.Rules) {
		if key == ref {
			return i, nil
		}
	}
	var hits []int
	for i, r := range st.DNS.Rules {
		if r.Name == ref {
			hits = append(hits, i)
		}
	}
	switch len(hits) {
	case 0:
		return -1, fmt.Errorf("dns rule %q: %w", ref, ErrNotFound)
	case 1:
		return hits[0], nil
	}
	return -1, &AmbiguousError{Msg: fmt.Sprintf("%d DNS rules are named %q; repeat with the key", len(hits), ref), Nums: hits}
}

// GetDNSRule — одно DNS-правило.
func GetDNSRule(st *state.State, ref string) (DNSRuleView, error) {
	i, err := findDNSRule(st, ref)
	if err != nil {
		return DNSRuleView{}, err
	}
	return dnsRuleView(st, i), nil
}

// SetDNSRuleEnabled включает или выключает DNS-правило, пресетное тоже: у него
// своя галка на вкладке DNS.
func SetDNSRuleEnabled(st *state.State, ref string, enabled bool) (DNSRuleView, bool, error) {
	i, err := findDNSRule(st, ref)
	if err != nil {
		return DNSRuleView{}, false, err
	}
	changed := st.DNS.Rules[i].Enabled != enabled
	st.DNS.Rules[i].Enabled = enabled
	return dnsRuleView(st, i), changed, nil
}

// DNSRulePatch — меняемые поля DNS-правила; nil — не меняется. Body сливается в
// тело по ключам, null убирает ключ.
type DNSRulePatch struct {
	// Kind, ID и Ref приходят с прочитанной записью и обязаны совпасть с ней.
	Kind, ID, Ref *string
	Enabled       *bool
	Name          *string
	Body          map[string]interface{}
}

// PatchRule меняет одно DNS-правило. Ключ считается от содержимого, поэтому у
// изменённого правила он новый — он в ответе.
func (e *DNSEditor) PatchRule(ref string, p DNSRulePatch) (DNSRuleView, bool, error) {
	st := e.State
	i, err := findDNSRule(st, ref)
	if err != nil {
		return DNSRuleView{}, false, err
	}
	r := &st.DNS.Rules[i]
	if err := sameRecord("dns rule", string(r.Kind), r.Ref, p.Kind, p.Ref); err != nil {
		return DNSRuleView{}, false, err
	}
	if p.ID != nil && *p.ID != r.ID {
		return DNSRuleView{}, false, refuseRule("id", "id of a dns rule is not changed")
	}
	was, err := json.Marshal(r)
	if err != nil {
		return DNSRuleView{}, false, err
	}
	if r.Kind == state.DNSRuleKindPreset && (p.Name != nil || p.Body != nil) {
		return DNSRuleView{}, false, fieldErr("body", "dns rule %q belongs to a preset: it can only be switched on and off", ref)
	}
	if len(p.Body) > 0 {
		if server, _ := p.Body["server"].(string); server != "" && server != r.Body["server"] {
			k, err := e.findServer(server)
			if err != nil {
				return DNSRuleView{}, false, fieldErr("body.server", "unknown dns server %q", server)
			}
			if !st.DNS.Servers[k].Enabled {
				return DNSRuleView{}, false, fieldErr("body.server", "dns server %q is switched off", server)
			}
		}
		body := mergeBody(r.Body, p.Body)
		if err := checkDNSRuleBody("body", body); err != nil {
			return DNSRuleView{}, false, err
		}
		r.Body = body
	}
	if p.Name != nil {
		r.Name = strings.TrimSpace(*p.Name)
	}
	if p.Enabled != nil {
		r.Enabled = *p.Enabled
	}
	now, err := json.Marshal(r)
	if err != nil {
		return DNSRuleView{}, false, err
	}
	return dnsRuleView(st, i), !bytes.Equal(was, now), nil
}

// MoveDNSRule ставит правило сразу после другого; after == nil — первым.
// Возвращает ключи в новом порядке.
func MoveDNSRule(st *state.State, ref string, after *string) ([]string, bool, error) {
	from, err := findDNSRule(st, ref)
	if err != nil {
		return nil, false, err
	}
	at := 0
	if after != nil {
		k, err := findDNSRule(st, *after)
		if err != nil {
			return nil, false, err
		}
		if k == from {
			return nil, false, fieldErr("after", "a rule cannot stand after itself")
		}
		at = k + 1
		if from < k {
			at = k // правило сначала уходит со своего места
		}
	}
	moved := st.DNS.Rules[from]
	rest := append(st.DNS.Rules[:from:from], st.DNS.Rules[from+1:]...)
	next := append(append(append(make([]state.DNSRule, 0, len(st.DNS.Rules)), rest[:at]...), moved), rest[at:]...)
	st.DNS.Rules = next
	return dnsRuleKeys(next), at != from, nil
}

// DeleteDNSRule снимает DNS-правило по ключу или имени.
func DeleteDNSRule(st *state.State, ref string) (state.DNSRule, error) {
	i, err := findDNSRule(st, ref)
	if err != nil {
		return state.DNSRule{}, err
	}
	return DeleteDNSRuleAt(st, i)
}

// DeleteDNSRuleAt снимает DNS-правило по индексу в dns.rules. Правило пресета
// так не снимается: оно следует за своим правилом маршрутизации.
func DeleteDNSRuleAt(st *state.State, index int) (state.DNSRule, error) {
	if index < 0 || index >= len(st.DNS.Rules) {
		return state.DNSRule{}, fmt.Errorf("dns rule #%d: %w", index, ErrNotFound)
	}
	rl := st.DNS.Rules[index]
	if rl.Kind != state.DNSRuleKindUser {
		return state.DNSRule{}, fieldErr("index", "this DNS rule belongs to preset %q and is not deleted: switch it off with PATCH /state/dns/rules/enabled?key=preset:%s", rl.Ref, rl.Ref)
	}
	st.DNS.Rules = append(st.DNS.Rules[:index:index], st.DNS.Rules[index+1:]...)
	return rl, nil
}

func checkDNSRuleBody(field string, rule map[string]interface{}) error {
	server, _ := rule["server"].(string)
	action, _ := rule["action"].(string)
	if strings.TrimSpace(server) == "" && strings.TrimSpace(action) == "" {
		return fieldErr(field, "the rule must carry server or action")
	}
	return nil
}

// mergeBody — копия тела с ключами patch поверх; null убирает ключ.
func mergeBody(body, patch map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(body)+len(patch))
	for k, v := range body {
		out[k] = v
	}
	for k, v := range patch {
		if v == nil {
			delete(out, k)
			continue
		}
		out[k] = v
	}
	return out
}
