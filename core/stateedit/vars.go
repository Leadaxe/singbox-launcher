package stateedit

// Переменные шаблона — поля вкладок Settings, Target и DNS Конфигуратора:
// прочитать и изменить несколько сразу. Показано ли поле, доступно ли оно и
// годится ли значение, решают те же функции, что у окна (core/template,
// core/build).

import (
	"encoding/json"
	"fmt"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
)

// VarsField — поле запроса с переменными; поле отказа — vars.<имя>.
const VarsField = "vars"

const varTUN = "tun"

const noInboundWarningText = "No inbound is enabled — sing-box will start, but won't accept any traffic. Turn on Enable TUN above, or Enable Proxy-in below."

// NoInboundWarning — предупреждение вкладки Settings, когда выключены и TUN, и
// proxy-in: на языке окна (localized) или по-английски.
func NoInboundWarning(localized bool) string {
	if localized {
		return locale.T(noInboundWarningText)
	}
	return noInboundWarningText
}

// Вкладка Конфигуратора, на которой стоит поле.
const (
	varTabSettings = "Settings"
	varTabTarget   = "Target"
	varTabDNS      = "DNS"
)

// dnsTabVars — переменные, которые рисует вкладка DNS (в шаблоне — wizard_ui fix).
var dnsTabVars = map[string]bool{
	varDNSStrategy: true, varDNSFinal: true, varDNSResolver: true, "dns_resolver_no_stale": true,
	build.VarDNSCacheCapacity: true, build.VarDNSOptimistic: true, build.VarDNSStoreCache: true,
}

// VarOption — вариант выбора; Title — подпись, если она не само значение.
type VarOption struct {
	Value string `json:"value"`
	Title string `json:"title,omitempty"`
}

// VarView — одна переменная глазами окна.
type VarView struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Section string `json:"section,omitempty"`
	// Tab — где поле стоит на экране; пусто — для этой цели его нет.
	Tab  string `json:"tab,omitempty"`
	Type string `json:"type"`
	// Value — сохранённый выбор; null — его нет, действует умолчание.
	Value *string `json:"value"`
	// Effective — с чем собирается конфиг.
	Effective string `json:"effective"`
	// Default — умолчание для этой цели; у секрета его нет: он придумывается.
	Default *string     `json:"default,omitempty"`
	Options []VarOption `json:"options,omitempty"`
	// OtherValues — годится и значение вне Options.
	OtherValues bool `json:"other_values_allowed,omitempty"`
	// Visible — есть ли поле в окне для этой цели и платформы; Enabled — можно
	// ли его сейчас менять. Why — почему нет.
	Visible bool   `json:"visible"`
	Enabled bool   `json:"enabled"`
	Why     string `json:"why,omitempty"`
	Tooltip string `json:"tooltip,omitempty"`
}

// VarsEditor — чтение и правка переменных одного состояния.
type VarsEditor struct {
	st     *state.State
	td     *template.TemplateData
	decls  *state.RecordVarDecls
	target template.TargetSpec
	index  map[string]template.TemplateVar
}

// NewVarsEditor — переменные состояния st, как их видит окно цели target.
func NewVarsEditor(st *state.State, td *template.TemplateData, decls *state.RecordVarDecls, target template.TargetSpec) *VarsEditor {
	return &VarsEditor{st: st, td: td, decls: decls, target: target.Normalized(), index: template.VarIndex(td.Vars)}
}

// varValues — значения переменных: сохранённые, показанные окном и те, с
// которыми собирается конфиг.
type varValues struct {
	saved         map[string]string
	shown, config map[string]template.ResolvedVar
}

func (e *VarsEditor) resolve(saved map[string]string) map[string]template.ResolvedVar {
	return template.ResolveTemplateVarsFor(e.td.Vars, saved, e.td.RawTemplate, e.target)
}

func (e *VarsEditor) valuesOf(saved map[string]string) varValues {
	return varValues{saved: saved, shown: e.resolve(saved), config: e.resolve(build.VarsForConfig(e.td, saved, e.target))}
}

func (e *VarsEditor) values() varValues {
	cp := *e.st
	cp.Vars = append([]state.SettingVar(nil), e.st.Vars...)
	state.PromoteDNSScalars(&cp)
	saved := make(map[string]string, len(cp.Vars))
	for _, v := range cp.Vars {
		saved[v.Name] = v.Value
	}
	return e.valuesOf(saved)
}

func varText(v template.TemplateVar, resolved map[string]template.ResolvedVar) string {
	r := resolved[v.Name]
	if v.Type == "text_list" {
		return strings.Join(r.List, "\n")
	}
	if isSecretVar(v) && template.SecretUnresolved(r.Scalar) {
		return ""
	}
	return r.Scalar
}

func isSecretVar(v template.TemplateVar) bool {
	return strings.EqualFold(strings.TrimSpace(v.Type), "secret")
}

func (e *VarsEditor) targetName() string {
	if e.target.IsRemote() {
		return "a connected machine with " + e.target.GOOS
	}
	return "this computer with " + e.target.GOOS
}

// place — вкладка поля; пусто — поля в окне этой цели нет, why — почему.
func (e *VarsEditor) place(v template.TemplateVar, vals varValues) (tab, why string) {
	ui := strings.ToLower(strings.TrimSpace(v.WizardUI))
	switch {
	case !template.VarAppliesOnGOOS(v.Platforms, e.target.GOOS):
		return "", "there is no such setting for " + e.targetName()
	case v.Name == "route_final":
		return "", "it is the default Direction and is chosen with the routing rules, not here"
	case ui == "fix" && dnsTabVars[v.Name]:
		return varTabDNS, ""
	case ui == template.WizardUITarget && e.target.IsRemote():
		return varTabTarget, ""
	case !template.SettingsVarVisible(v, e.target.GOOS, e.target.IsRemote()):
		return "", "the launcher sets it by itself, the settings have no field for it"
	case template.VarConditionIsTargetOnly(v) && !template.VarUISatisfiedFor(v, e.index, vals.shown, e.target):
		return "", "there is no such setting for " + e.targetName()
	}
	return varTabSettings, ""
}

// enabled — можно ли менять поле при значениях vals; why — от чего зависит.
func (e *VarsEditor) enabled(v template.TemplateVar, tab string, vals varValues) (on bool, why string) {
	if tab == varTabDNS { // строки вкладки DNS не гаснут
		return true, ""
	}
	gate := template.VarUISatisfiedFor(v, e.index, vals.shown, e.target)
	if v.Type == "interface" && gate && !template.InterfaceRowEnabled(gate, vals.shown) {
		return false, fmt.Sprintf("%s is on: the core picks the interface itself", template.AutoDetectInterfaceVar)
	}
	if gate {
		return true, ""
	}
	var deps []string
	for _, name := range v.GateDeps() {
		now := ""
		switch name {
		case "runtime.platform":
			now = e.target.GOOS
		case "runtime.arch":
			now = e.target.GOARCH
		case "runtime.target":
			now = e.target.TargetOrLocal()
		default:
			now = varText(e.index[name], vals.shown)
		}
		deps = append(deps, fmt.Sprintf("%s (now %s)", strings.TrimPrefix(name, "runtime."), now))
	}
	return false, "it depends on " + strings.Join(deps, ", ")
}

// goStack — строка «TUN stack» у ядра 1.15+: выбор другой, а хранится имя,
// понятное обеим линиям ядра.
func (e *VarsEditor) goStack(v template.TemplateVar) bool {
	return v.Name == build.TunStackVar && build.TunStackIsGo(e.target)
}

// choices — закрытый или подсказанный список значений переменной.
func (e *VarsEditor) choices(v template.TemplateVar) template.TemplateVar {
	if e.goStack(v) {
		v.Options, v.OptionTitles = build.TunStackGoOptions()
	}
	return v
}

// picks — теги, из которых выбирают поле с Направлением или DNS-сервером.
func (e *VarsEditor) picks(v template.TemplateVar) (tags []string, isPick bool) {
	switch {
	case v.Type == "outbound" && v.Name == state.VarSrsDownloadDetour:
		return RootTargets(e.st, e.td), true
	case v.Type == "outbound":
		tags = RootTargets(e.st, e.td)
		inFolders := map[string]bool{}
		for tag := range state.FolderTargets(e.st.Sources) {
			inFolders[tag] = true
		}
		tags = append(tags, sortedSet(inFolders)...)
		return tags, true
	case v.Type == "dns_server", v.Name == varDNSFinal, v.Name == varDNSResolver:
		for _, srv := range NewDNSEditor(e.st, e.td, e.decls).Servers() {
			if srv.Enabled && srv.Tag != "" {
				tags = append(tags, srv.Tag)
			}
		}
		return tags, true
	}
	return nil, false
}

func (e *VarsEditor) view(v template.TemplateVar, vals varValues) VarView {
	out := VarView{Name: v.Name, Title: strings.TrimSpace(v.Title), Type: v.Type, Effective: varText(v, vals.config), OtherValues: v.OptionsOpen}
	if out.Title == "" {
		out.Title = v.Name
	}
	for _, sec := range e.td.Sections {
		if sec.ID == v.Section {
			out.Section = sec.Name
		}
	}
	v = e.choices(v)
	for i, value := range v.Options {
		o := VarOption{Value: value}
		if i < len(v.OptionTitles) && v.OptionTitles[i] != value {
			o.Title = v.OptionTitles[i]
		}
		out.Options = append(out.Options, o)
	}
	saved, isSaved := vals.saved[v.Name]
	if isSaved {
		if e.goStack(v) {
			saved = build.TunStackStored(saved)
		}
		out.Value = &saved
	}
	if !isSecretVar(v) {
		def := varText(v, vals.shown)
		if isSaved {
			rest := make(map[string]string, len(vals.saved))
			for k, x := range vals.saved {
				if k != v.Name {
					rest[k] = x
				}
			}
			def = varText(v, e.resolve(rest))
		}
		if e.goStack(v) {
			def = build.TunStackOwn
		}
		out.Default = &def
	}
	if out.Tab, out.Why = e.place(v, vals); out.Tab != "" {
		out.Visible = true
		out.Enabled, out.Why = e.enabled(v, out.Tab, vals)
	}
	return out
}

func (e *VarsEditor) warning(vals varValues) string {
	if template.NoInboundConfigured(vals.shown) {
		return NoInboundWarning(false)
	}
	return ""
}

// List — все переменные шаблона по порядку и предупреждение вкладки Settings.
func (e *VarsEditor) List() (list []VarView, warning string) {
	vals := e.values()
	list = []VarView{}
	for _, v := range e.td.Vars {
		if !v.Separator {
			list = append(list, e.view(v, vals))
		}
	}
	return list, e.warning(vals)
}

// Get — одна переменная: с подсказкой и тегами, из которых её выбирают.
func (e *VarsEditor) Get(name string) (VarView, error) {
	v, ok := e.index[strings.TrimSpace(name)]
	if !ok {
		return VarView{}, fmt.Errorf("setting %q: %w", name, ErrNotFound)
	}
	out := e.view(v, e.values())
	out.Tooltip = strings.TrimSpace(v.Tooltip)
	if tags, isPick := e.picks(v); isPick {
		for _, t := range tags {
			out.Options = append(out.Options, VarOption{Value: t})
		}
	}
	return out, nil
}

// check — значение, каким его сохраняет окно, или отказ.
func (e *VarsEditor) check(v template.TemplateVar, value string) (string, error) {
	refuse := func(format string, args ...interface{}) (string, error) {
		return "", fieldErr(VarsField+"."+v.Name, "%s: %s. Nothing was changed.", v.Name, fmt.Sprintf(format, args...))
	}
	if v.Type == "text_list" {
		value = strings.ReplaceAll(value, "\r\n", "\n")
	} else {
		value = strings.TrimSpace(value)
	}
	if e.goStack(v) && value == build.TunStackGo {
		value = build.TunStackOwn
	}
	v = e.choices(v)
	has := func(list []string, s string) bool {
		for _, x := range list {
			if x == s {
				return true
			}
		}
		return false
	}
	if tags, isPick := e.picks(v); isPick {
		if !has(tags, value) {
			return refuse("%q cannot be chosen: send one of %s, or null for the default", value, strings.Join(tags, ", "))
		}
		return value, nil
	}
	closed := len(v.Options) > 0 && !v.OptionsOpen
	switch {
	case v.Type == "bool":
		if value != "true" && value != "false" {
			return refuse("send \"true\", \"false\" or null for the default, not %q", value)
		}
	case closed && v.Type == "text_list":
		var lines []string
		for _, line := range strings.Split(value, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || has(lines, line) {
				continue
			}
			if !has(v.Options, line) {
				return refuse("%q is not among its values: %s", line, strings.Join(v.Options, ", "))
			}
			lines = append(lines, line)
		}
		value = strings.Join(lines, "\n")
	case closed:
		if !has(v.Options, value) {
			quotedOptions := make([]string, len(v.Options))
			for i, o := range v.Options {
				quotedOptions[i] = fmt.Sprintf("%q", o)
			}
			return refuse("%q is not among its values: %s", value, strings.Join(quotedOptions, ", "))
		}
	case v.Name == build.VarDNSCacheCapacity:
		if !build.ValidDNSCacheCapacity(value) {
			return refuse("%q must be a number from %d to %d", value, build.DNSCacheCapacityMin, build.DNSCacheCapacityMax)
		}
	case template.IsIntVarType(v.Type):
		if !template.IntVarValueOK(value) {
			return refuse("%q must be a number", value)
		}
	}
	return value, nil
}

// VarsChange — исход правки переменных.
type VarsChange struct {
	Changed bool
	// Names — что сменилось из присланного.
	Names []string
	// Vars — присланные переменные после правки, AlsoChanged — остальные, чьё
	// значение она сменила: каскад on_change, зависимое умолчание, новый секрет.
	Vars, AlsoChanged []VarView
	// NowEnabled и NowDisabled — поля, которые стали доступны или погасли.
	NowEnabled, NowDisabled []string
	Warning                 string
	// TunOff — правка выключила TUN; Experimental — секция конфига до неё.
	TunOff       bool
	Experimental json.RawMessage
}

// Patch ставит присланные переменные: всё или ничего. nil — сбросить к
// умолчанию. Значение, которое уже сохранено, ничего не меняет и не проверяется.
func (e *VarsEditor) Patch(patch map[string]*string) (*VarsChange, error) {
	for _, name := range sortedNames(patch) {
		if _, ok := e.index[name]; !ok {
			return nil, fieldErr(VarsField+"."+name, "there is no setting %q: take the names from GET /state/vars. Nothing was changed.", name)
		}
	}
	before := e.values()
	next := make(map[string]string, len(before.saved)+len(patch))
	for k, v := range before.saved {
		next[k] = v
	}
	sent := map[string]bool{}
	res := &VarsChange{}
	for _, v := range e.td.Vars {
		value, ok := patch[v.Name]
		if v.Separator || !ok {
			continue
		}
		old, had := before.saved[v.Name]
		if value == nil && !had || value != nil && had && *value == old {
			continue
		}
		tab, why := e.place(v, before)
		if tab == "" {
			return nil, fieldErr(VarsField+"."+v.Name, "%s cannot be changed: %s. Nothing was changed.", v.Name, why)
		}
		if strings.EqualFold(strings.TrimSpace(v.WizardUI), "view") {
			return nil, fieldErr(VarsField+"."+v.Name, "%s is only shown in the settings and cannot be changed. Nothing was changed.", v.Name)
		}
		if value == nil {
			delete(next, v.Name)
		} else {
			clean, err := e.check(v, *value)
			if err != nil {
				return nil, err
			}
			if had && clean == old {
				continue
			}
			next[v.Name] = clean
		}
		sent[v.Name] = true
		res.Names = append(res.Names, v.Name)
	}
	if res.Changed = len(res.Names) > 0; res.Changed {
		e.cascade(next, res.Names, patch)
		after := e.valuesOf(next)
		// Поле должно быть доступно до правки или после неё: одним запросом
		// можно и включить TUN, и задать его поля.
		for _, name := range res.Names {
			v := e.index[name]
			tab, _ := e.place(v, before)
			if on, _ := e.enabled(v, tab, before); on {
				continue
			}
			if on, why := e.enabled(v, tab, after); !on {
				return nil, fieldErr(VarsField+"."+name, "%s cannot be changed now: %s. Change that first or in the same request. Nothing was changed.", name, why)
			}
		}
		e.fillSecrets(next, after)
		res.TunOff = before.shown[varTUN].Scalar == "true" && after.shown[varTUN].Scalar != "true"
		if res.TunOff {
			res.Experimental = e.experimental(before.saved)
		}
		e.write(before.saved, next)
	}

	after := e.valuesOf(next)
	for _, v := range e.td.Vars {
		if v.Separator {
			continue
		}
		if _, ok := patch[v.Name]; ok {
			res.Vars = append(res.Vars, e.view(v, after))
		}
		tab, _ := e.place(v, after)
		if tab == "" || !res.Changed {
			continue
		}
		if !sent[v.Name] && varText(v, before.config) != varText(v, after.config) {
			res.AlsoChanged = append(res.AlsoChanged, e.view(v, after))
		}
		was, _ := e.enabled(v, tab, before)
		switch now, _ := e.enabled(v, tab, after); {
		case now && !was:
			res.NowEnabled = append(res.NowEnabled, v.Name)
		case was && !now:
			res.NowDisabled = append(res.NowDisabled, v.Name)
		}
	}
	res.Warning = e.warning(after)
	return res, nil
}

func sortedNames(patch map[string]*string) []string {
	set := make(map[string]bool, len(patch))
	for name := range patch {
		set[name] = true
	}
	return sortedSet(set)
}

// cascade — on_change присланных полей, как в окне: сброс его не зовёт, а
// присланное значение каскад не перебивает.
func (e *VarsEditor) cascade(next map[string]string, changed []string, patch map[string]*string) {
	keep := map[string]string{}
	for name := range patch {
		if v, ok := next[name]; ok {
			keep[name] = v
		}
	}
	for _, name := range changed {
		if patch[name] != nil {
			template.ApplyOnChange(name, e.td.Vars, next, e.target)
		}
	}
	for name := range patch {
		if v, ok := keep[name]; ok {
			next[name] = v
		} else {
			delete(next, name)
		}
	}
}

// fillSecrets — доступный секрет без значения получает случайное, как строка
// секрета в окне.
func (e *VarsEditor) fillSecrets(next map[string]string, vals varValues) {
	for _, v := range e.td.Vars {
		if v.Separator || !isSecretVar(v) || !template.SecretUnresolved(vals.shown[v.Name].Scalar) {
			continue
		}
		tab, _ := e.place(v, vals)
		if on, _ := e.enabled(v, tab, vals); tab == "" || !on {
			continue
		}
		value, err := template.GenerateSecret()
		if err != nil {
			debuglog.WarnLog("stateedit: GenerateSecret %q: %v", v.Name, err)
			continue
		}
		next[v.Name] = value
	}
}

func (e *VarsEditor) experimental(saved map[string]string) json.RawMessage {
	cfg, _, err := template.GetEffectiveConfigFor(e.td.RawConfig, e.td.Params, e.td.Vars, saved, e.td.RawTemplate, e.target)
	if err != nil {
		debuglog.WarnLog("stateedit: experimental section: %v", err)
		return nil
	}
	return cfg["experimental"]
}

// write сохраняет разницу. Скаляры DNS живут переменными, поле секции — их
// копия, и меняются они вместе, как в ReplaceDNS.
func (e *VarsEditor) write(old, next map[string]string) {
	state.PromoteDNSScalars(e.st)
	kept := make([]state.SettingVar, 0, len(e.st.Vars)+1)
	seen := map[string]bool{}
	for _, v := range e.st.Vars {
		value, ok := next[v.Name]
		if !ok || seen[v.Name] {
			continue
		}
		seen[v.Name] = true
		kept = append(kept, state.SettingVar{Name: v.Name, Value: value})
	}
	for _, v := range e.td.Vars {
		if value, ok := next[v.Name]; ok && !v.Separator && !seen[v.Name] {
			seen[v.Name] = true
			kept = append(kept, state.SettingVar{Name: v.Name, Value: value})
		}
	}
	e.st.Vars = kept
	for name, field := range map[string]*string{
		varDNSFinal: &e.st.DNS.Final, varDNSStrategy: &e.st.DNS.Strategy, varDNSResolver: &e.st.DNS.DefaultDomainResolver,
	} {
		if _, declared := e.index[name]; declared && old[name] != next[name] {
			*field = next[name]
		}
	}
}

// RootTargets — цели, которые окно предлагает полю «Rule-set download via»
// (GetRootTargetOptions Конфигуратора): прямой выход, действия, включённые
// Направления с их опциями, системные выходы шаблона и включённые отдельные
// серверы, цепочки и группы.
func RootTargets(st *state.State, td *template.TemplateData) []string {
	var out []string
	seen := map[string]bool{}
	add := func(tag string) {
		if tag = strings.TrimSpace(tag); tag != "" && !seen[tag] {
			seen[tag] = true
			out = append(out, tag)
		}
	}
	add(directOutTag)
	add("reject")
	add("drop")

	system := td.SystemOutboundTags()
	dirs := build.ResolveDirections(st.Directions, td, build.TargetSpecFromState(st))
	// Опция Направления — цель, только если это имя Направления, свёртки или
	// выхода шаблона: имя узла среди опций протухает от правки префикса.
	declared, off := map[string]bool{}, map[string]bool{}
	for _, tag := range append([]string{td.DirectionBlockTag()}, system...) {
		declared[tag] = true
	}
	for i := range dirs {
		d := &dirs[i]
		declared[d.Tag] = true
		if d.Auto != nil {
			declared[d.AutoTag()] = true
		}
		if d.Disabled {
			off[d.Tag] = true
			if d.Auto != nil {
				off[d.AutoTag()] = true
			}
		}
	}
	for i := range st.Sources {
		if r := st.Sources[i].Replace; r != nil && strings.TrimSpace(r.Tag) != "" {
			declared[r.Tag] = true
			if r.Mode == state.FolderReplaceBoth {
				declared[r.Tag+"-auto"] = true
			}
		}
	}
	for i := range dirs {
		if !dirs[i].Disabled {
			add(dirs[i].Tag)
		}
	}
	for i := range dirs {
		if dirs[i].Disabled {
			continue
		}
		for _, o := range dirs[i].AddOutbounds {
			if name := strings.TrimSpace(o); declared[name] && !off[name] {
				add(name)
			}
		}
	}
	for _, tag := range system {
		add(tag)
	}

	// Имя, которое раньше занял другой узел, сборка пишет с номером: выбрать
	// такой узел по нему нельзя.
	first := map[string]int{}
	for _, t := range FinalNodeTags(st, false, system) {
		if _, taken := first[t.Tag]; !taken {
			first[t.Tag] = t.Source
		}
	}
	for i := range st.Sources {
		s := &st.Sources[i]
		switch s.Kind {
		case state.SourceKindServer, state.SourceKindChain, state.SourceKindAuto:
		default:
			continue
		}
		tag := strings.TrimSpace(s.NodeTagOrLabel())
		if at, taken := first[tag]; !s.Enabled || s.Kind != state.SourceKindChain && taken && at < i {
			continue
		}
		add(tag)
	}
	return out
}
