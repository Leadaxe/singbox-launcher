package backup

// Файл правил и ссылка lxbox://rules/ (BACKUP.md §12, контракт 1.1.241;
// SPEC 220). Записи файла — те же, что в бэкапе: правило читается путём
// записи бэкапа (readRuleBody, decode10Rule), а не своим разбором.

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/url"
	"reflect"
	"strings"

	"singbox-launcher/core/lxboxlink"
	"singbox-launcher/core/state"
)

const (
	// RulesFileApp, RulesFileKind — марка файла правил, одна у обеих сторон.
	RulesFileApp  = "lxbox"
	RulesFileKind = "rules"
	// RulesFileFormat — версия формата, которую сторона пишет и читает.
	RulesFileFormat = 2
	// RuleLinkMaxLen — предел длины ссылки при её создании (одно сообщение
	// Telegram). Читается ссылка любой длины.
	RuleLinkMaxLen = 4000
	// RulesFileMaxBytes — предел файла по адресу и распакованных данных ссылки.
	RulesFileMaxBytes = 5 << 20

	// RuleLinkPrefix — начало ссылки, которую пишет сторона (BACKUP.md §13).
	RuleLinkPrefix = lxboxlink.Scheme + "://" + lxboxlink.ActionRules + "/"
)

// Тексты ошибок — общие с LxBox (BACKUP.md §12); UI пропускает их через
// locale.T.
const (
	RuleLinkTextDamaged     = "This link has no rules or is damaged"           // l10n-key
	RuleLinkTextUnsupported = "This link is not supported by this app version" // l10n-key
	RuleLinkTextOnlyHTTPS   = "Only https addresses are allowed"               // l10n-key
	RuleLinkTextTooLarge    = "The file is too large"                          // l10n-key
	RuleLinkTextDownload    = "Could not download rules: %s"                   // l10n-key

	rulesFileTextNotJSON   = "Not a valid JSON file. Make sure you picked a LxBox rules file."               // l10n-key
	rulesFileTextRoot      = "Rules file root must be a JSON object."                                        // l10n-key
	rulesFileTextBackup    = "This is a backup file, not a rules file. Restore it from the backup settings." // l10n-key
	rulesFileTextNotRules  = "Not a LxBox rules file (missing or invalid app/kind markers)."                 // l10n-key
	rulesFileTextNoFormat  = "Rules file has no valid format version."                                       // l10n-key
	rulesFileTextNewer     = "Rules file is from a newer app version. Update the launcher and retry."        // l10n-key
	rulesFileTextOldFormat = "This rules file is from an older L×Box version. Export the rules again."       // l10n-key
	rulesFileTextNoRules   = "Rules file contains no rules."                                                 // l10n-key
)

// RuleLinkError — ошибка ссылки или файла правил с текстом для человека.
type RuleLinkError struct {
	Text string
	Arg  string
}

func (e *RuleLinkError) Error() string {
	if e.Arg != "" {
		return strings.Replace(e.Text, "%s", e.Arg, 1)
	}
	return e.Text
}

func ruleLinkErr(text string) error { return &RuleLinkError{Text: text} }

// RulesFile — файл правил (BACKUP.md §12). Записи держатся сырыми: битая
// запись не роняет файл, её отбраковывает план импорта.
type RulesFile struct {
	App              string            `json:"app"`
	Kind             string            `json:"kind"`
	Format           int               `json:"format"`
	SourceAppVersion string            `json:"source_app_version,omitempty"`
	CreatedAt        string            `json:"created_at,omitempty"`
	Rules            []json.RawMessage `json:"rules"`
	DNSServers       []json.RawMessage `json:"dns_servers,omitempty"`
	DNSRules         []json.RawMessage `json:"dns_rules,omitempty"`
}

// RuleLinkTarget — что лежит в ссылке: сами данные файла либо адрес файла.
type RuleLinkTarget struct {
	Data []byte
	URL  string
}

// ParseRuleLink разбирает вставленный текст: `lxbox://rules/<данные>`,
// `lxbox://rules/https://…` или голый `https://…`. Прежние записи
// `lxbox://rules:…` и `lxbox:rules:…` тоже читаются.
func ParseRuleLink(text string) (RuleLinkTarget, error) {
	s := strings.TrimSpace(text)
	if s == "" {
		return RuleLinkTarget{}, ruleLinkErr(RuleLinkTextDamaged)
	}
	if u, ok, err := httpsAddress(s); ok {
		return RuleLinkTarget{URL: u}, err
	}
	action, payload, ok := lxboxlink.Split(s)
	if !ok {
		return RuleLinkTarget{}, ruleLinkErr(RuleLinkTextDamaged)
	}
	if action != lxboxlink.ActionRules {
		return RuleLinkTarget{}, ruleLinkErr(RuleLinkTextUnsupported)
	}
	// Адрес может прийти процент-закодированным (`https%3A%2F%2F…`).
	if hasPrefixFold(payload, "https%3a") || hasPrefixFold(payload, "http%3a") {
		if u, err := url.PathUnescape(payload); err == nil {
			payload = u
		}
	}
	if u, ok, err := httpsAddress(payload); ok {
		return RuleLinkTarget{URL: u}, err
	}
	data, err := DecodeRuleLinkData(payload)
	if err != nil {
		return RuleLinkTarget{}, err
	}
	return RuleLinkTarget{Data: data}, nil
}

// httpsAddress: ok — текст это адрес http(s); err — адрес не https.
func httpsAddress(s string) (string, bool, error) {
	switch {
	case hasPrefixFold(s, "https://"):
		return s, true, nil
	case hasPrefixFold(s, "http://"):
		return "", true, ruleLinkErr(RuleLinkTextOnlyHTTPS)
	}
	return "", false, nil
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// DecodeRuleLinkData — данные ссылки → JSON файла правил. Чтение
// снисходительное, порядок — BACKUP.md §12: пробелы и переносы долой, `+/` →
// `-_`, `=` на конце срезаются; затем raw DEFLATE, zlib, сами байты.
func DecodeRuleLinkData(payload string) ([]byte, error) {
	var b strings.Builder
	for _, r := range payload {
		switch r {
		case ' ', '\t', '\r', '\n':
			continue
		case '+':
			b.WriteByte('-')
		case '/':
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	clean := strings.TrimRight(b.String(), "=")
	if clean == "" {
		return nil, ruleLinkErr(RuleLinkTextDamaged)
	}
	raw, err := base64.RawURLEncoding.DecodeString(clean)
	if err != nil || len(raw) == 0 {
		return nil, ruleLinkErr(RuleLinkTextDamaged)
	}
	tooLarge := false
	try := func(r io.Reader, err error) []byte {
		if err != nil {
			return nil
		}
		out, err := io.ReadAll(io.LimitReader(r, RulesFileMaxBytes+1))
		if err != nil {
			return nil
		}
		if len(out) > RulesFileMaxBytes {
			tooLarge = true
			return nil
		}
		if !json.Valid(out) {
			return nil
		}
		return out
	}
	if out := try(flate.NewReader(bytes.NewReader(raw)), nil); out != nil {
		return out, nil
	}
	if out := try(zlib.NewReader(bytes.NewReader(raw))); out != nil {
		return out, nil
	}
	if tooLarge || len(raw) > RulesFileMaxBytes {
		return nil, ruleLinkErr(RuleLinkTextTooLarge)
	}
	if json.Valid(raw) {
		return raw, nil
	}
	return nil, ruleLinkErr(RuleLinkTextDamaged)
}

// ParseRulesFile — JSON → файл правил с проверкой марки и версии.
func ParseRulesFile(data []byte) (*RulesFile, error) {
	var probe interface{}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, ruleLinkErr(rulesFileTextNotJSON)
	}
	if _, ok := probe.(map[string]interface{}); !ok {
		return nil, ruleLinkErr(rulesFileTextRoot)
	}
	var head struct {
		App    interface{} `json:"app"`
		Kind   interface{} `json:"kind"`
		Format interface{} `json:"format"`
	}
	_ = json.Unmarshal(data, &head)
	app, _ := head.App.(string)
	kind, _ := head.Kind.(string)
	if app != RulesFileApp || kind != RulesFileKind {
		if kind == "backup" {
			return nil, ruleLinkErr(rulesFileTextBackup)
		}
		return nil, ruleLinkErr(rulesFileTextNotRules)
	}
	f, ok := head.Format.(float64)
	if !ok || f < 1 || f != float64(int(f)) {
		return nil, ruleLinkErr(rulesFileTextNoFormat)
	}
	switch {
	case int(f) > RulesFileFormat:
		return nil, ruleLinkErr(rulesFileTextNewer)
	case int(f) < RulesFileFormat:
		return nil, ruleLinkErr(rulesFileTextOldFormat)
	}
	var out RulesFile
	if err := json.Unmarshal(data, &out); err != nil {
		// Секция не того типа (rules — не массив и т. п.).
		return nil, ruleLinkErr(rulesFileTextNoRules)
	}
	if len(out.Rules) == 0 && len(out.DNSServers) == 0 && len(out.DNSRules) == 0 {
		return nil, ruleLinkErr(rulesFileTextNoRules)
	}
	return &out, nil
}

// EncodeRuleLink — ссылка с данными файла: без created_at и отступов, raw
// DEFLATE, base64url без `=`. Длину против RuleLinkMaxLen проверяет вызывающий.
func EncodeRuleLink(f RulesFile) (string, error) {
	f.App, f.Kind, f.Format, f.CreatedAt = RulesFileApp, RulesFileKind, RulesFileFormat, ""
	var js bytes.Buffer
	enc := json.NewEncoder(&js)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(f); err != nil {
		return "", err
	}
	var z bytes.Buffer
	w, err := flate.NewWriter(&z, flate.BestCompression)
	if err != nil {
		return "", err
	}
	if _, err := w.Write(bytes.TrimRight(js.Bytes(), "\n")); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return RuleLinkPrefix + base64.RawURLEncoding.EncodeToString(z.Bytes()), nil
}

// RulesFileFor — файл правил из записей получателя: правила (без id и num —
// они местные), DNS-серверы как есть.
func RulesFileFor(rules []state.Rule, dnsServers []state.DNSServer, appVersion string) (RulesFile, error) {
	f := RulesFile{App: RulesFileApp, Kind: RulesFileKind, Format: RulesFileFormat, SourceAppVersion: appVersion}
	for _, r := range rules {
		r = state.CloneRule(r)
		r.ID, r.Num = "", nil
		raw, err := json.Marshal(r)
		if err != nil {
			return RulesFile{}, err
		}
		f.Rules = append(f.Rules, raw)
	}
	for _, s := range dnsServers {
		raw, err := json.Marshal(s)
		if err != nil {
			return RulesFile{}, err
		}
		f.DNSServers = append(f.DNSServers, raw)
	}
	return f, nil
}

// ---------------------------------------------------------------- план импорта

// Причины, по которым запись не переносится (тексты для UI).
const (
	RuleSkipUnreadable = "not readable by this version"                    // l10n-key
	RuleSkipPreset     = "presets are not transferred"                     // l10n-key
	DNSSkipExists      = "already exists"                                  // l10n-key
	DNSSkipManaged     = "template and preset entries are not transferred" // l10n-key
)

// RuleImportWarnKind — вид предупреждения у переносимого правила.
type RuleImportWarnKind int

const (
	// RuleWarnTargetMissing — цели нет: правило выключено, цель — Fallback
	// (или прежняя, если Fallback пуст).
	RuleWarnTargetMissing RuleImportWarnKind = iota
	// RuleWarnDNSServerMissing — сервера DNS-зеркала нет: опция выключена.
	RuleWarnDNSServerMissing
	// RuleWarnTargetAbsent — у правила нет цели вовсе (ни `outbound`, ни
	// `action`, ни `vars.outbound`, или цель — пустая строка): правило
	// выключено, цель — Fallback.
	RuleWarnTargetAbsent
)

// RuleImportWarning — предупреждение у правила.
type RuleImportWarning struct {
	Kind     RuleImportWarnKind
	Tag      string
	Fallback string
}

// RuleImportItem — одна запись rules[] файла.
type RuleImportItem struct {
	Label string
	// NewName — имя, под которым правило приезжает, когда его имя занято
	// (правило получателя или запись файла раньше по порядку): «X» → «X #2»,
	// «X #N» → «X #N+1» (BACKUP.md §12 п. 4). Пусто — имя прежнее.
	NewName  string
	Rule     state.Rule
	OK       bool
	Skip     string
	Warnings []RuleImportWarning
}

// DNSServerImportItem — одна запись dns_servers[].
type DNSServerImportItem struct {
	Label  string
	Server state.DNSServer
	OK     bool
	Skip   string
}

// DNSRuleImportItem — одна запись dns_rules[].
type DNSRuleImportItem struct {
	Label string
	Rule  state.DNSRule
	OK    bool
	Skip  string
}

// RulesImportPlan — что из файла переносится и что нет.
type RulesImportPlan struct {
	Rules      []RuleImportItem
	DNSServers []DNSServerImportItem
	DNSRules   []DNSRuleImportItem
}

// RulesImportEnv — что знает получатель.
type RulesImportEnv struct {
	// RuleIDs — StableRuleID правил получателя.
	RuleIDs map[string]bool
	// Targets — цели правил получателя (Направления, литералы, корневые
	// узлы). Пусто — цели не проверяются.
	Targets map[string]bool
	// Fallback — цель вместо отсутствующей (первое главное Направление).
	Fallback string
	// DNSServerTags — теги DNS-серверов получателя.
	DNSServerTags map[string]bool
	// DNSRules — DNS-правила получателя (для поиска точного дубля).
	DNSRules []state.DNSRule
}

// PlanRulesImport — норма импорта файла правил (BACKUP.md §12).
func PlanRulesImport(f *RulesFile, env RulesImportEnv) RulesImportPlan {
	var plan RulesImportPlan
	dnsTags := map[string]bool{}
	for t := range env.DNSServerTags {
		dnsTags[t] = true
	}
	for _, raw := range f.DNSServers {
		it := planDNSServer(raw, env)
		if it.OK {
			dnsTags[it.Server.Tag] = true
		}
		plan.DNSServers = append(plan.DNSServers, it)
	}
	seen := map[string]bool{}
	for _, raw := range f.Rules {
		it := planRule(raw, env, dnsTags, seen)
		plan.Rules = append(plan.Rules, it)
	}
	var taken []state.DNSRule
	taken = append(taken, env.DNSRules...)
	for _, raw := range f.DNSRules {
		it := planDNSRule(raw, taken)
		if it.OK {
			taken = append(taken, it.Rule)
		}
		plan.DNSRules = append(plan.DNSRules, it)
	}
	return plan
}

func planRule(raw json.RawMessage, env RulesImportEnv, dnsTags, seen map[string]bool) RuleImportItem {
	var r state.Rule
	if err := json.Unmarshal(raw, &r); err != nil {
		return RuleImportItem{Label: rawLabel(raw), Skip: RuleSkipUnreadable}
	}
	label := rule10Label(r)
	switch r.Kind {
	case state.RuleKindPreset:
		return RuleImportItem{Label: label, Skip: RuleSkipPreset}
	case state.RuleKindInline, state.RuleKindSrs:
	default:
		return RuleImportItem{Label: label, Skip: RuleSkipUnreadable}
	}
	if r.Name == "" || !ruleBodyPresent(r) {
		return RuleImportItem{Label: label, Skip: RuleSkipUnreadable}
	}
	r, ok, _ := readRuleBody(r, "rules")
	if !ok {
		return RuleImportItem{Label: label, Skip: RuleSkipUnreadable}
	}
	r, _ = decode10Rule(r, nil, nil)
	if _, err := r.DecodeBody(); err != nil {
		return RuleImportItem{Label: label, Skip: RuleSkipUnreadable}
	}
	r.ID, r.Num = "", nil
	it := RuleImportItem{Label: label, OK: true}
	taken := func(id string) bool { return env.RuleIDs[id] || seen[id] }
	id := state.StableRuleID(r)
	if taken(id) {
		// Занятое имя — следующее свободное по единому правилу имён
		// (решение владельца 21.12.2026). Сравнение — по идентификатору из имени.
		base, n := state.NumberedNameBase(r.Name)
		for ; ; n++ {
			r.Name = state.NumberedName(base, n)
			if id = state.StableRuleID(r); !taken(id) {
				break
			}
		}
		it.NewName = r.Name
	}
	seen[id] = true

	if len(env.Targets) > 0 {
		r = retargetMissing(r, env, &it)
	}
	if r.DNS != nil && r.DNS.ServerTag != "" && !dnsTags[r.DNS.ServerTag] {
		it.Warnings = append(it.Warnings, RuleImportWarning{Kind: RuleWarnDNSServerMissing, Tag: r.DNS.ServerTag})
		d := *r.DNS
		d.Enabled, d.ServerTag = false, ""
		r.DNS = &d
	}
	it.Rule = r
	return it
}

// retargetMissing — цель, которой у получателя нет: правило выключено, цель
// заменена на env.Fallback (BACKUP.md §12 п. 5).
func retargetMissing(r state.Rule, env RulesImportEnv, it *RuleImportItem) state.Rule {
	missing := func(v string) bool {
		v = strings.TrimSpace(v)
		return v != "" && !env.Targets[v]
	}
	warn := func(tag string) {
		it.Warnings = append(it.Warnings, RuleImportWarning{Kind: RuleWarnTargetMissing, Tag: tag, Fallback: env.Fallback})
		r.Enabled = false
	}
	if v := r.Vars["outbound"]; missing(v) {
		warn(v)
		if env.Fallback != "" {
			r.Vars["outbound"] = env.Fallback
		}
	}
	if t := ruleTarget10(r); missing(t) {
		warn(t)
		if env.Fallback != "" {
			if m, err := r.BodyMap(); err == nil {
				if _, has := m["outbound"]; has {
					m["outbound"] = env.Fallback
					if b, err := json.Marshal(m); err == nil {
						r.Body = b
					}
				}
			}
		}
	}
	// Цели нет вовсе: поля `outbound` нет или оно пустое, `action` нет,
	// `vars.outbound` пуст. Тело-массив (правило из частей) не разбирается:
	// цели частей лаунчер не трогает (rule_parts.go).
	if strings.TrimSpace(r.Vars["outbound"]) == "" {
		if m, err := r.BodyMap(); err == nil {
			ob, _ := m["outbound"].(string)
			_, hasAction := m["action"]
			if strings.TrimSpace(ob) == "" && !hasAction {
				it.Warnings = append(it.Warnings, RuleImportWarning{Kind: RuleWarnTargetAbsent, Fallback: env.Fallback})
				r.Enabled = false
				if env.Fallback != "" {
					m["outbound"] = env.Fallback
					if b, err := json.Marshal(m); err == nil {
						r.Body = b
					}
				}
			}
		}
	}
	return r
}

func planDNSServer(raw json.RawMessage, env RulesImportEnv) DNSServerImportItem {
	var s state.DNSServer
	if err := json.Unmarshal(raw, &s); err != nil {
		return DNSServerImportItem{Label: rawLabel(raw), Skip: RuleSkipUnreadable}
	}
	label := s.Tag
	if label == "" {
		label = s.Ref
	}
	switch s.Kind {
	case state.DNSServerKindUser:
	case state.DNSServerKindTemplate, state.DNSServerKindPreset:
		return DNSServerImportItem{Label: label, Skip: DNSSkipManaged}
	default:
		return DNSServerImportItem{Label: label, Skip: RuleSkipUnreadable}
	}
	if s.Tag == "" || len(s.Body) == 0 {
		return DNSServerImportItem{Label: label, Skip: RuleSkipUnreadable}
	}
	if env.DNSServerTags[s.Tag] {
		return DNSServerImportItem{Label: label, Skip: DNSSkipExists}
	}
	return DNSServerImportItem{Label: label, Server: s, OK: true}
}

func planDNSRule(raw json.RawMessage, taken []state.DNSRule) DNSRuleImportItem {
	var r state.DNSRule
	if err := json.Unmarshal(raw, &r); err != nil {
		return DNSRuleImportItem{Label: rawLabel(raw), Skip: RuleSkipUnreadable}
	}
	label := r.Name
	if label == "" {
		label = r.Ref
	}
	switch r.Kind {
	case state.DNSRuleKindUser:
	case state.DNSRuleKindPreset:
		return DNSRuleImportItem{Label: label, Skip: DNSSkipManaged}
	default:
		return DNSRuleImportItem{Label: label, Skip: RuleSkipUnreadable}
	}
	if len(r.Body) == 0 {
		return DNSRuleImportItem{Label: label, Skip: RuleSkipUnreadable}
	}
	if label == "" {
		if b, err := json.Marshal(r.Body); err == nil {
			label = string(b)
		}
	}
	for _, t := range taken {
		if t.Kind == state.DNSRuleKindUser && t.Name == r.Name && t.Enabled == r.Enabled && reflect.DeepEqual(t.Body, r.Body) {
			return DNSRuleImportItem{Label: label, Skip: DNSSkipExists}
		}
	}
	r.ID = ""
	return DNSRuleImportItem{Label: label, Rule: r, OK: true}
}

// rawLabel — имя записи, которую не удалось разобрать целиком.
func rawLabel(raw json.RawMessage) string {
	var m map[string]interface{}
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	for _, k := range []string{"name", "tag", "ref"} {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// Text — предупреждение словами: текст по-английски (он же ключ перевода) и
// имена, которые в него подставить.
func (w RuleImportWarning) Text() (text string, args []interface{}) {
	switch {
	case w.Kind == RuleWarnTargetMissing && w.Fallback != "":
		return "Direction %s does not exist here: set to %s, the rule comes disabled", []interface{}{w.Tag, w.Fallback} // l10n-key
	case w.Kind == RuleWarnTargetMissing:
		return "Direction %s does not exist here: the rule comes disabled", []interface{}{w.Tag} // l10n-key
	case w.Kind == RuleWarnTargetAbsent && w.Fallback != "":
		return "The rule has no direction: set to %s, the rule comes disabled", []interface{}{w.Fallback} // l10n-key
	case w.Kind == RuleWarnTargetAbsent:
		return "The rule has no direction: the rule comes disabled", nil // l10n-key
	}
	return "DNS server %s does not exist here: DNS option turned off", []interface{}{w.Tag} // l10n-key
}

// Pick — записи плана, отмеченные к переносу. Сервер файла, который не отметили,
// не приедет: DNS-зеркало правила на него выключается, как на сервер, которого
// нет (BACKUP.md §12 п. 6). Негодная запись не берётся и отмеченной.
func (p RulesImportPlan) Pick(rules, dnsServers, dnsRules []bool, env RulesImportEnv) ([]state.Rule, []state.DNSServer, []state.DNSRule) {
	var outServers []state.DNSServer
	tags := map[string]bool{}
	for t := range env.DNSServerTags {
		tags[t] = true
	}
	for i, it := range p.DNSServers {
		if dnsServers[i] && it.OK {
			outServers = append(outServers, it.Server)
			tags[it.Server.Tag] = true
		}
	}
	var outRules []state.Rule
	for i, it := range p.Rules {
		if !rules[i] || !it.OK {
			continue
		}
		r := it.Rule
		if d := r.DNS; d != nil && d.ServerTag != "" && !tags[d.ServerTag] {
			off := *d
			off.Enabled, off.ServerTag = false, ""
			r.DNS = &off
		}
		outRules = append(outRules, r)
	}
	var outDNS []state.DNSRule
	for i, it := range p.DNSRules {
		if dnsRules[i] && it.OK {
			outDNS = append(outDNS, it.Rule)
		}
	}
	return outRules, outServers, outDNS
}
