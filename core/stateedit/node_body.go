package stateedit

// Содержимое сервера: чтение того, что в нём меняется, и правка тела или
// исходника на месте. Имя, место, detour, флаги и ссылки остаются.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/state"
)

// Поля запроса, к которым относится отказ.
const (
	BodyField = "body"
	RawField  = "raw"
)

// EditableField — поле тела. Path — от корня («tls.reality.public_key»), элемент
// массива — числом («peers.0.port»).
type EditableField struct {
	Path     string        `json:"path"`
	Type     string        `json:"type"`
	Values   []interface{} `json:"values,omitempty"`
	Required bool          `json:"required,omitempty"`
	Min      *float64      `json:"min,omitempty"`
	Max      *float64      `json:"max,omitempty"`
	// When — поле есть только у этого вида объекта: «transport.type = ws».
	When string `json:"when,omitempty"`
}

// Editable — что в сервере меняется.
type Editable struct {
	Fields []EditableField `json:"fields"`
	// Note — чем правка кончится у узла подписки.
	Note string `json:"note,omitempty"`
}

func subscriptionNote(src *state.Source) string {
	return fmt.Sprintf("this server comes from subscription %q: the change lasts until its next update, which replaces it with the provider's version", src.DisplayName())
}

func ownsNode(src *state.Source) bool {
	return src == nil || src.Kind == state.SourceKindFolder
}

// NodeEditable — поля, известные реестру для сервера этого типа: сначала те, что в
// форме окна, затем остальные верхнего уровня. nil — менять нечего: не сервер.
func NodeEditable(st *state.State, tag, folder string) *Editable {
	node, src, err := findNode(st, state.SourceKindServer, tag, folder)
	if err != nil || node.Kind != state.SourceKindServer {
		return nil
	}
	out := &Editable{Fields: []EditableField{}}
	if !ownsNode(src) {
		out.Note = subscriptionNote(src)
	}
	ob, err := NodeBodyMap(node.Body)
	if err != nil {
		return out
	}
	reg, err := registry.Get()
	scheme := SchemeOfBody(ob)
	if err != nil || scheme == "" {
		return out
	}
	top := map[string]bool{}
	for _, ff := range reg.FormFields(scheme) {
		f := EditableField{Path: ff.Path, Type: ff.Field.Type, Values: ff.Field.Values}
		if ff.Field.Form != nil {
			f.Required, f.Min, f.Max = ff.Field.Form.Required, ff.Field.Form.Min, ff.Field.Form.Max
		}
		if ff.Variant != "" {
			f.When = ff.VariantOf + ".type = " + ff.Variant
		}
		out.Fields = append(out.Fields, f)
		top[strings.SplitN(ff.Path, ".", 2)[0]] = true
	}
	for _, name := range reg.Order(scheme) {
		f, ok := reg.Field(scheme, name)
		if !ok || top[name] || f.Managed || f.Wildcard || strings.HasPrefix(name, "__") {
			continue
		}
		typ := f.Type
		if typ == "" {
			typ = "object"
		}
		out.Fields = append(out.Fields, EditableField{Path: name, Type: typ, Values: f.Values, Required: f.Required})
	}
	return out
}

// BodyPatch — правка содержимого сервера: Body либо Raw.
type BodyPatch struct {
	// Body — поля тела поверх нынешних: объект сливается с объектом, список
	// заменяется, null убирает поле. С Replace — тело целиком, как Apply JSON.
	Body    json.RawMessage
	Replace bool
	// Raw — новый исходник: ссылка, .conf, .ovpn или JSON; тело собирается из него.
	Raw *string
	// Force — тип сервера может смениться.
	Force bool
}

// BodyPatchResult — сервер после правки.
type BodyPatchResult struct {
	Server NodeDetail
	// Warnings — что приложение думает о новом теле и чем правка кончится.
	Warnings []string
	// Removed — поля, которых не просили менять, а правила реестра сняли.
	Removed []string
	// ExtrasDropped — часть ввода, которая не относится к серверу, не сохранена.
	ExtrasDropped bool
	Changed       bool
}

const kept = ". Nothing was changed"

// PatchServerBody меняет содержимое сервера тем же кодом, что окно: поля — как
// форма, тело целиком — как Apply JSON, исходник — как Regen. У узла подписки
// правка живёт до её обновления, как и в окне.
func PatchServerBody(st *state.State, tag, folder string, p BodyPatch) (*BodyPatchResult, error) {
	node, src, err := findNode(st, state.SourceKindServer, tag, folder)
	if err != nil {
		return nil, err
	}
	if node.Kind != state.SourceKindServer {
		return nil, fieldErr("tag", "%q is not a server (its kind is %s): only a server has a body%s", tag, node.Kind, kept)
	}
	next, own, res := node.Clone(), ownsNode(src), &BodyPatchResult{}
	switch {
	case p.Raw != nil:
		raw := strings.TrimSpace(*p.Raw)
		if err := oneNodeText(raw); err != nil {
			return nil, err
		}
		if next.Origin == nil {
			next.Origin = &state.Origin{}
		}
		if err := RebuildBody(&next, raw); err != nil {
			return nil, fieldErr(RawField, "raw rejected: %s%s", err.Error(), kept)
		}
		res.ExtrasDropped = BodyTextDropsRest(raw)
	case p.Replace:
		if err := ApplyBodyText(&next, string(p.Body), own); err != nil {
			return nil, fieldErr(BodyField, "body rejected: %s%s", err.Error(), kept)
		}
		res.ExtrasDropped = BodyTextDropsRest(string(p.Body))
	default:
		if res.Removed, err = mergeNodeBody(&next, p, own); err != nil {
			return nil, err
		}
	}
	if err := sameType(bodyType(node.Body), bodyType(next.Body), p); err != nil {
		return nil, err
	}
	before, err := json.Marshal(node)
	if err != nil {
		return nil, err
	}
	after, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	res.Changed = !bytes.Equal(before, after)
	for _, w := range next.Warnings {
		text := warningText(w)
		if w.Applied != nil && !*w.Applied {
			text += ": only reported, the server is saved as sent"
		}
		res.Warnings = append(res.Warnings, text)
	}
	if had := node.Origin; res.Changed && had != nil && !had.IsJSON() && had.Raw != "" && next.Origin.IsJSON() {
		res.Warnings = append(res.Warnings, "the link or the .conf the server was made from is no longer kept: its source is now its JSON")
	}
	switch {
	case !res.Changed:
	case !own:
		res.Warnings = append(res.Warnings, subscriptionNote(src))
	case node.Origin != nil && node.Origin.SubURL != "" && (next.Origin == nil || next.Origin.SubURL == ""):
		res.Warnings = append(res.Warnings, "the server no longer follows its subscription: the next fill of the folder will neither overwrite nor remove it")
	}
	*node = next
	res.Server = nodeDetail(st, node, src)
	return res, nil
}

func sameType(was, now string, p BodyPatch) error {
	if p.Force || was == "" || was == now {
		return nil
	}
	field := BodyField
	if p.Raw != nil {
		field = RawField
	}
	return conflictErr("%s changes the node type from %s to %s, the current node is kept; send \"force\": true to replace it", field, was, now)
}

// oneNodeText — во вводе не больше одной ссылки. JSON, .conf и .ovpn судит разбор.
func oneNodeText(raw string) error {
	if raw == "" {
		return fieldErr(RawField, "raw is empty: send a share link, the text of a .conf or .ovpn, or JSON of the server%s", kept)
	}
	if subscription.IsJSONOriginText(raw) || subscription.IsProfileText(raw) || len(subscription.WGConfBlocksOf(raw)) > 0 {
		return nil
	}
	lines := 0
	for _, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) != "" {
			lines++
		}
	}
	if lines > 1 {
		return fieldErr(RawField, "raw rejected: %d lines, expected one link; add other servers with POST /state/servers%s", lines, kept)
	}
	return nil
}

// mergeNodeBody кладёт поля поверх тела и пишет его, как форма окна. Значение, которое
// до тела не дошло или подменено правилом, — отказ: ответ «готово» солгал бы.
func mergeNodeBody(node *state.Node, p BodyPatch, own bool) (removed []string, err error) {
	var patch map[string]interface{}
	if err := json.Unmarshal(p.Body, &patch); err != nil || patch == nil {
		return nil, fieldErr(BodyField, "body must be an object with the fields to change, null removes a field%s", kept)
	}
	ob, err := NodeBodyMap(node.Body)
	if err != nil {
		return nil, err
	}
	// Блок handshake ядра — те же настройки, что плоские (контракт 1.1.308).
	nodeflow.UnfoldKeyBlocks(ob)
	patch = nodeflow.UnfoldedKeyBlocksOf(bodyType(node.Body), patch)
	for _, name := range []string{"tag", "detour", "handshake_detour"} {
		if _, has := patch[name]; has {
			return nil, fieldErr(BodyField+"."+name, "%s is not a part of the body: send it as a field of its own, without body%s", name, kept)
		}
	}
	reg, err := registry.Get()
	if err != nil {
		return nil, err
	}
	// Уже бывшие недочёты формы правке другого поля не мешают.
	known := map[string]bool{}
	if fs, ok := reg.FormState(SchemeOfBody(ob), ob); ok {
		for _, path := range fs.Missing {
			known[path] = true
		}
		for _, r := range fs.OutOfRange {
			known[r.Path] = true
		}
	}
	if t, has := patch["type"]; has {
		typ, _ := t.(string)
		if err := sameType(bodyType(node.Body), typ, p); err != nil {
			return nil, err
		}
		ob["type"] = t
	}
	scheme := SchemeOfBody(ob)
	if scheme == "" {
		return nil, fieldErr(BodyField+".type", "servers of type %v are not known to the app%s", ob["type"], kept)
	}
	before, err := json.Marshal(ob)
	if err != nil {
		return nil, err
	}
	mergeForm(reg, scheme, ob, patch)

	var sent []bodyLeaf
	bodyLeaves("", patch, &sent)
	var had []bodyLeaf
	bodyLeaves("", ob, &had)
	if ob["type"] == config.SchemeTailscale {
		if err := mergeRole(ob, patch); err != nil {
			return nil, err
		}
	}
	if merged, err := json.Marshal(ob); err != nil {
		return nil, err
	} else if SameJSON(merged, before) && SameJSON(merged, node.Body) {
		return nil, nil // те же значения: исходник с комментариями остаётся
	}

	asked := map[string]bool{}
	var must []string
	for _, l := range sent {
		asked[l.path] = true
		if _, in := registry.FormValue(ob, l.path); in && l.path != "type" && !meansAbsent(reg, scheme, l) {
			must = append(must, l.path)
		}
	}
	drawn := func(path string) bool { return asked[path] || !known[path] }
	if refusal := JudgeForm(reg, scheme, ob, drawn, must); refusal != nil {
		// Правило о паре полей (jmin ≤ jmax) подписано одним из них.
		for i := 0; refusal.Path != "" && i < len(must); i++ {
			if named := JudgeForm(reg, scheme, ob, drawn, must[i:i+1]); named != nil {
				refusal = named
			}
		}
		return nil, refusedBody(refusal)
	}
	settled := node.Body
	if err := WriteBody(node, scheme, ob, nil); err != nil {
		return nil, refusedBody(err)
	}
	SourceAfterWrite(node, settled, own)

	written, err := NodeBodyMap(node.Body)
	if err != nil {
		return nil, err
	}
	for _, l := range sent {
		if got, in := registry.FormValue(written, l.path); in && !equalJSON(got, l.value) {
			for _, w := range node.Warnings {
				if warnsAt(w.Path, l.path) && !l.objects && replacesValue(reg, w) {
					return nil, refusedBody(&BodyRefusal{Warning: &w})
				}
			}
		}
	}
	for _, l := range had {
		if _, in := registry.FormValue(written, l.path); !in && !asked[l.path] && !meansAbsent(reg, scheme, l) {
			removed = append(removed, l.path)
		}
	}
	return removed, nil
}

func refusedBody(err error) error {
	return fieldErr(BodyField, "body rejected: %s%s", err.Error(), kept)
}

// replacesValue — код о замене значения, а не заметка о нём.
func replacesValue(reg *registry.Registry, w state.NodeWarning) bool {
	entry, ok := reg.Warning(w.Code)
	return !ok || entry.Severity != "info"
}

// mergeForm — слияние с правилами формы: другой вариант объекта (transport.type)
// начинает объект заново, поле с `implies` ставит и снимает своих спутников, а
// постоянные значения формы пишутся всегда. Присланное сильнее спутников.
func mergeForm(reg *registry.Registry, scheme string, ob, patch map[string]interface{}) {
	fields := reg.FormFields(scheme)
	for _, ff := range fields {
		if !ff.Discriminator || !strings.Contains(ff.Path, ".") {
			continue
		}
		if v, sent := sentAt(patch, ff.Path); sent {
			if now, _ := registry.FormValue(ob, ff.Path); v == nil || !equalJSON(now, v) {
				registry.DeleteFormValue(ob, ff.Path[:strings.LastIndexByte(ff.Path, '.')])
			}
		}
	}
	was := map[string]bool{}
	for _, ff := range fields {
		_, was[ff.Path] = registry.FormValue(ob, ff.Path)
	}
	mergeMap(ob, patch)
	for _, ff := range fields {
		if ff.Field.Form == nil || len(ff.Field.Form.Implies) == 0 {
			continue
		}
		if ff.Variant != "" {
			if kind, _ := registry.FormValue(ob, ff.VariantOf+".type"); kind != ff.Variant {
				continue
			}
		}
		if v, sent := sentAt(patch, ff.Path); sent && (v != nil || was[ff.Path]) {
			registry.ApplyFormImplies(ff.Field, ob, v != nil)
		}
	}
	mergeMap(ob, patch)
	reg.ApplyFormFixed(scheme, ob)
}

// mergeMap — patch поверх dst; объект, который опустел, снимается.
func mergeMap(dst, patch map[string]interface{}) {
	for k, v := range patch {
		if v == nil {
			delete(dst, k)
			continue
		}
		sub, isMap := v.(map[string]interface{})
		if !isMap {
			dst[k] = v
			continue
		}
		cur, _ := dst[k].(map[string]interface{})
		if cur == nil {
			cur = map[string]interface{}{}
		}
		mergeMap(cur, sub)
		if len(cur) == 0 {
			delete(dst, k)
		} else {
			dst[k] = cur
		}
	}
}

// sentAt — значение patch по пути; true и nil — поле прислано как null.
func sentAt(patch map[string]interface{}, path string) (interface{}, bool) {
	parts := strings.Split(path, ".")
	for _, p := range parts[:len(parts)-1] {
		sub, ok := patch[p].(map[string]interface{})
		if !ok {
			return nil, false
		}
		patch = sub
	}
	v, ok := patch[parts[len(parts)-1]]
	return v, ok
}

// mergeRole — роль Tailscale после слияния, теми же правилами, что в окне: анонс
// выхода снимает чужой выход, выключенное поле в теле не лежит.
func mergeRole(ob, patch map[string]interface{}) error {
	touched := false
	for _, k := range tailscaleRoleKeys {
		v, sent := patch[k]
		if !sent {
			continue
		}
		touched = true
		_, isBool := v.(bool)
		_, isText := v.(string)
		if want := "true or false"; v != nil && k != keyExitNode && !isBool || v != nil && k == keyExitNode && !isText {
			if k == keyExitNode {
				want = "a string"
			}
			return fieldErr(BodyField+"."+k, "%s must be %s or null%s", k, want, kept)
		}
	}
	if !touched {
		return nil
	}
	role := TailscaleRoleOf(ob)
	if exit, _ := patch[keyExitNode].(string); role.AdvertiseExit && strings.TrimSpace(exit) != "" {
		return fieldErr(BodyField+"."+keyExitNode, "a server that is an exit node itself cannot use another one: send \"%s\": null with it%s", keyAdvertiseExit, kept)
	}
	role.setIn(ob)
	return nil
}

// bodyLeaf — значение тела; objects — список объектов: его поля идут следом.
type bodyLeaf struct {
	path    string
	value   interface{}
	objects bool
}

func bodyLeaves(prefix string, v interface{}, out *[]bodyLeaf) {
	at := func(name string) string {
		if prefix == "" {
			return name
		}
		return prefix + "." + name
	}
	switch x := v.(type) {
	case nil:
	case map[string]interface{}:
		names := make([]string, 0, len(x))
		for name := range x {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			bodyLeaves(at(name), x[name], out)
		}
	case []interface{}:
		leaf := bodyLeaf{path: prefix, value: x}
		for _, item := range x {
			_, isMap := item.(map[string]interface{})
			leaf.objects = leaf.objects || isMap
		}
		*out = append(*out, leaf)
		for i, item := range x {
			if _, isMap := item.(map[string]interface{}); isMap {
				bodyLeaves(at(strconv.Itoa(i)), item, out)
			}
		}
	default:
		*out = append(*out, bodyLeaf{path: prefix, value: x})
	}
}

// meansAbsent — значение, которое значит «поля нет»: выключенный флаг, пустое,
// ноль, умолчание или слово-выключатель реестра. Его снимают молча и по праву.
func meansAbsent(reg *registry.Registry, scheme string, l bodyLeaf) bool {
	switch x := l.value.(type) {
	case bool:
		if !x {
			return true
		}
	case string:
		if x == "" {
			return true
		}
	case float64:
		if x == 0 {
			return true
		}
	case []interface{}:
		if len(x) == 0 {
			return true
		}
	}
	f, ok := reg.Field(scheme, l.path)
	if !ok {
		return false
	}
	if f.Default != nil && equalJSON(f.Default, l.value) {
		return true
	}
	for _, v := range f.AbsentValues {
		if equalJSON(v, l.value) {
			return true
		}
	}
	return false
}

func equalJSON(a, b interface{}) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && bytes.Equal(x, y)
}
