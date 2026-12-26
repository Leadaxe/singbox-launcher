package stateedit

// Правка подписки и папки: меняются только присланные поля, null возвращает
// умолчание. Здесь — разбор и проверка полей; то, что тянет за собой смена
// имён (ссылки на свёртку, цели правил, имена серверов), делает вызывающий —
// тем же кодом, что окно источника.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"singbox-launcher/core/config/importrules"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// Поля правки.
var (
	FolderPatchFields       = []string{"name", "tag_prefix", "tag_postfix", "replace", "detour"}
	SubscriptionPatchFields = append([]string{"url", "update_interval_hours", "identity", "relays_in_directions",
		"import_rules", "import_rules_enabled"}, FolderPatchFields...)
)

// Fields — присланные поля правки как есть.
type Fields map[string]json.RawMessage

// has — поле прислано.
func (f Fields) has(name string) bool {
	_, ok := f[name]
	return ok
}

// read разбирает поле в out; null оставляет out как есть (умолчание).
func (f Fields) read(name string, out any, want string) error {
	raw := f[name]
	if isNull(raw) {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return fieldErr(name, "%s must be %s or null%s", name, want, got(err))
	}
	return nil
}

// Text — поле-строка без пробелов по краям; null — пустая.
func (f Fields) Text(name string) (string, error) {
	var v string
	err := f.read(name, &v, "a string")
	return strings.TrimSpace(v), err
}

// Flag — поле-выключатель; null — nil.
func (f Fields) Flag(name string) (*bool, error) {
	var v *bool
	err := f.read(name, &v, "true, false")
	return v, err
}

// ContainerFrom — что нужно проверке: состояние, шаблон и индекс записи.
type ContainerFrom struct {
	State    *state.State
	Template *template.TemplateData
	At       int
	// DefaultFoldTag — тег новой свёртки, если его не прислали: тот же, что
	// подставляет окно.
	DefaultFoldTag func(src *state.Source, at int) string
}

// PatchContainer меняет поля папки или подписки src (запись at состояния).
// Возвращает предупреждения: сохранено, но подействует не так, как просили.
func PatchContainer(from ContainerFrom, src *state.Source, f Fields) ([]string, error) {
	sub := src.Kind == state.SourceKindSubscription
	var warnings []string
	f = f.changedOnly(containerValues(src), "replace")
	if f.has("name") {
		if err := patchName(from, src, f, sub); err != nil {
			return nil, err
		}
	}
	if sub {
		w, err := patchSubscription(from, src, f)
		if err != nil {
			return nil, err
		}
		warnings = w
	}
	if f.has("tag_prefix") || f.has("tag_postfix") {
		policy := state.TagPolicy{}
		if src.TagPolicy != nil {
			policy = *src.TagPolicy
		}
		var err error
		if f.has("tag_prefix") {
			if policy.Prefix, err = f.Text("tag_prefix"); err != nil {
				return nil, err
			}
		}
		if f.has("tag_postfix") {
			if policy.Postfix, err = f.Text("tag_postfix"); err != nil {
				return nil, err
			}
		}
		if src.TagPolicy = &policy; policy.IsZero() {
			src.TagPolicy = nil
		}
	}
	if f.has("replace") {
		if err := patchFold(from, src, f["replace"]); err != nil {
			return nil, err
		}
	}
	if f.has("detour") {
		var ref *struct {
			Tag      string `json:"tag"`
			Folder   string `json:"folder"`
			FolderID string `json:"folder_id"` // имя из записи
		}
		if err := f.read("detour", &ref, `{"tag":…, "folder"?:…}`); err != nil {
			return nil, err
		}
		if ref != nil && ref.Folder == "" {
			ref.Folder = ref.FolderID
		}
		if src.Detour = nil; ref != nil {
			blockTag := template.DefaultDirectionBlockTag
			if from.Template != nil {
				blockTag = from.Template.DirectionBlockTag()
			}
			link, err := resolveDetour(from.State, KnownRuleTargets(from.State, from.Template), blockTag, DetourRef{Tag: ref.Tag, Folder: ref.Folder})
			if err != nil {
				return nil, err
			}
			src.Detour = link
		}
	}
	return warnings, nil
}

// containerValues — что стоит в полях правки сейчас, под их именами.
func containerValues(src *state.Source) map[string]any {
	now := map[string]any{
		"name": src.Name, "tag_prefix": "", "tag_postfix": "", "replace": src.Replace, "detour": src.Detour,
		"url": src.URL, "update_interval_hours": 0, "identity": src.Identity, "relays_in_directions": src.RelaysInDirections,
		"import_rules": src.ImportRules, "import_rules_enabled": src.ImportRulesOn(),
	}
	if src.TagPolicy != nil {
		now["tag_prefix"], now["tag_postfix"] = src.TagPolicy.Prefix, src.TagPolicy.Postfix
	}
	if src.Update != nil {
		now["update_interval_hours"] = src.Update.IntervalHours
	}
	if r := src.Replace; r != nil && r.Strategy != nil {
		shown := *r
		shown.Strategy = autoView(r.Strategy)
		now["replace"] = &shown
	}
	return now
}

func patchName(from ContainerFrom, src *state.Source, f Fields, sub bool) error {
	name, err := f.Text("name")
	if err != nil {
		return err
	}
	if name == "" && !sub {
		return fieldErr("name", "a folder needs a name")
	}
	if name != "" && name != strings.TrimSpace(src.Name) {
		if err := containerNameFree(from.State, name, from.At); err != nil {
			return err
		}
	}
	src.Name = name
	return nil
}

// containerNameFree — имя не носит другая папка или подписка: API адресует их и
// по имени.
func containerNameFree(st *state.State, name string, except int) error {
	for i := range st.Sources {
		k := st.Sources[i].Kind
		if i != except && (k == state.SourceKindFolder || k == state.SourceKindSubscription) && strings.TrimSpace(st.Sources[i].Name) == name {
			return fieldErr("name", "%q already names a %s", name, k)
		}
	}
	return nil
}

// subscriptionURL — адрес новой или меняемой подписки: один http(s), другой
// подписке не принадлежит.
func subscriptionURL(st *state.State, raw string, except int) (string, error) {
	url := strings.TrimSpace(raw)
	if !subscription.IsSubscriptionURL(url) || strings.ContainsAny(url, " \t\r\n") {
		return "", fieldErr("url", "url must be one http:// or https:// address")
	}
	for i := range st.Sources {
		if src := &st.Sources[i]; i != except && src.Kind == state.SourceKindSubscription && src.URL == url {
			return "", fieldErr("url", "this address is already subscription %q (%s)", SubscriptionName(src), src.ID)
		}
	}
	return url, nil
}

func patchSubscription(from ContainerFrom, src *state.Source, f Fields) ([]string, error) {
	var warnings []string
	if f.has("url") {
		raw, err := f.Text("url")
		if err != nil {
			return nil, err
		}
		if src.URL, err = subscriptionURL(from.State, raw, from.At); err != nil {
			return nil, err
		}
	}
	if f.has("update_interval_hours") {
		hours := 0
		if err := f.read("update_interval_hours", &hours, "a whole number of hours"); err != nil {
			return nil, err
		}
		if hours < 0 {
			return nil, fieldErr("update_interval_hours", "update_interval_hours must not be negative")
		}
		spec := state.UpdateSpec{}
		if src.Update != nil {
			spec = *src.Update
		}
		spec.IntervalHours = hours
		if src.Update = &spec; spec == (state.UpdateSpec{}) {
			src.Update = nil
		}
	}
	if f.has("identity") {
		if err := patchIdentity(src, f["identity"]); err != nil {
			return nil, err
		}
	}
	if f.has("relays_in_directions") {
		on, err := f.Flag("relays_in_directions")
		if err != nil {
			return nil, err
		}
		src.RelaysInDirections = on != nil && *on
	}
	if f.has("import_rules") {
		var rules []importrules.Rule
		if err := f.read("import_rules", &rules, "a list of import rules"); err != nil {
			return nil, err
		}
		src.ImportRules = rules
		for i, r := range rules {
			if p := r.Problem(); p != importrules.ProblemNone {
				warnings = append(warnings, fmt.Sprintf("import_rules[%d] is saved but does nothing: %s", i, p))
			}
		}
	}
	if f.has("import_rules_enabled") {
		on, err := f.Flag("import_rules_enabled")
		if err != nil {
			return nil, err
		}
		src.SetImportRulesOn(on == nil || *on)
	}
	if src.ImportRulesStale() && (f.has("import_rules") || f.has("import_rules_enabled")) {
		warnings = append(warnings, "the import rules begin to act at the next update of the subscription: POST /state/subscriptions/refresh")
	}
	return warnings, nil
}

// patchIdentity меняет присланные ключи identity; null у ключа и у всего объекта
// — «как в системе».
func patchIdentity(src *state.Source, raw json.RawMessage) error {
	if isNull(raw) {
		src.Identity = nil
		return nil
	}
	var in map[string]json.RawMessage
	if err := json.Unmarshal(raw, &in); err != nil {
		return fieldErr("identity", "identity must be an object or null%s", got(err))
	}
	f := Fields{}
	for k, v := range in {
		f["identity."+k] = v
	}
	src.Identity = src.Identity.Clone()
	for k := range in {
		name := "identity." + k
		switch k {
		case "user_agent", "hwid":
			v, err := f.Text(name)
			if err != nil {
				return err
			}
			if k == "hwid" {
				src.SetIdentityHWID(v)
			} else {
				src.SetIdentityUserAgent(v)
			}
		case "send_hwid", "hash_device_model":
			v, err := f.Flag(name)
			if err != nil {
				return err
			}
			if k == "send_hwid" {
				src.SetIdentitySendHWID(v)
			} else {
				src.SetIdentityHashDeviceModel(v)
			}
		default:
			return fieldErr(name, "unknown field %q: identity takes user_agent, hwid, send_hwid, hash_device_model", k)
		}
	}
	return nil
}

// patchFold — свёртка: {mode, tag, auto}; не присланное остаётся прежним, null
// разворачивает источник.
func patchFold(from ContainerFrom, src *state.Source, raw json.RawMessage) error {
	if isNull(raw) {
		src.Replace = nil
		return nil
	}
	var in struct {
		Mode *string         `json:"mode"`
		Tag  *string         `json:"tag"`
		Auto json.RawMessage `json:"auto"`
	}
	if err := (Fields{"replace": raw}).read("replace", &in, "{mode, tag, auto}"); err != nil {
		return err
	}
	rep := state.FolderReplace{Mode: state.FolderReplaceManual}
	if src.Replace != nil {
		rep = *src.Replace
	}
	if in.Mode != nil {
		rep.Mode = *in.Mode
	}
	switch rep.Mode {
	case state.FolderReplaceManual, state.FolderReplaceAuto, state.FolderReplaceBoth:
	default:
		return fieldErr("replace.mode", "mode must be %s, %s or %s, got %q", state.FolderReplaceManual, state.FolderReplaceAuto, state.FolderReplaceBoth, rep.Mode)
	}
	if in.Tag != nil {
		rep.Tag = strings.TrimSpace(*in.Tag)
	}
	if rep.Tag == "" && from.DefaultFoldTag != nil {
		rep.Tag = from.DefaultFoldTag(src, from.At)
	}
	if len(in.Auto) > 0 {
		def := newAutoSelect("")
		cur := def
		if rep.Strategy != nil && !isNull(in.Auto) {
			cur = *rep.Strategy
		}
		var req AutoSelectRequest
		if err := (Fields{"replace.auto": in.Auto}).read("replace.auto", &req, "an object with the settings of the auto group"); err != nil {
			return err
		}
		next, err := req.merge(from.Template, "replace.auto.", def, cur)
		if err != nil {
			return err
		}
		rep.Strategy = &next
	}
	if rep.Mode == state.FolderReplaceManual {
		rep.Strategy = nil
	} else if rep.Strategy == nil {
		fresh := newAutoSelect("")
		rep.Strategy = &fresh
	}
	src.Replace = &rep
	return nil
}

// ContainerPlace — индекс подписки (sub) или папки по id или имени.
func ContainerPlace(st *state.State, ref string, sub bool) (int, error) {
	if sub {
		return findSubscription(st, ref)
	}
	return FolderPlace(st, ref)
}

// GetFolder — папка и запись состояния без узлов.
func GetFolder(st *state.State, ref string) (FolderView, state.Source, error) {
	i, err := FolderPlace(st, ref)
	if err != nil {
		return FolderView{}, state.Source{}, err
	}
	record := st.Sources[i]
	record.Nodes = nil
	return folderView(&st.Sources[i]), record, nil
}

func isNull(raw json.RawMessage) bool { return string(raw) == "null" }
