package debugapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// TestStateFull — GET /state/full отдаёт состояние в форме файла
// (SPEC 118 Т10; с SPEC 127 это state v8).
//
// Проверяется именно ФОРМА, а не «поля доехали»: ответ обязан быть той же
// сериализацией, что лежит в файле — плоский корень
// meta/sources/directions/rules/dns. Раньше здесь марашлилась Go-
// структура State (json-тегов у неё нет), и наружу текли PascalCase-ключи
// вместе с мёртвыми полями загрузчика; совпадение по `Rules`/`Directions`
// было случайным — имена полей и ключей просто сошлись.
func TestStateFull(t *testing.T) {
	st := state.New()
	st.Sources = []state.Source{{
		ID:   "01SUB0000000000000000000",
		Node: state.Node{Kind: state.SourceKindSubscription, Enabled: true},
		URL:  "https://example-1.com/sub",
		Nodes: []state.Node{
			{Kind: state.SourceKindServer, Tag: "NL-1", Enabled: true},
		},
	}}
	st.Rules = []state.Rule{
		presetRule("ru-direct", nil, true),
	}
	st.DNS = state.DNSOptions{
		Final: "google_doh",
		Servers: []state.DNSServer{
			{Kind: state.DNSServerKindTemplate, Tag: "google_doh", Enabled: true},
		},
	}
	st.Directions = []configtypes.Direction{
		{Tag: "proxy-out", Ref: configtypes.RefTemplate},
	}
	ff := &fakeFacade{stateValue: st}
	base, _ := newTestServer(t, ff)

	resp, err := http.DefaultClient.Do(authedReq(t, "GET", base+"/state/full", nil))
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	// Ответ обязан читаться тем же парсером, что и файл: это и есть «одна
	// сериализация». Расхождение всплывёт ошибкой разбора, а не молчанием.
	got, err := state.Parse(raw)
	if err != nil {
		t.Fatalf("ответ /state/full не разбирается парсером состояния: %v\n%s", err, raw)
	}
	if got.Version != state.SchemaVersion {
		t.Errorf("meta.version = %d, want %d", got.Version, state.SchemaVersion)
	}
	if len(got.Sources) != 1 || got.Sources[0].Kind != state.SourceKindSubscription {
		t.Fatalf("sources[] потеряны: %+v", got.Sources)
	}
	// Материализованные узлы — сердце формы с v7: ответ обязан их нести.
	if len(got.Sources[0].Nodes) != 1 || got.Sources[0].Nodes[0].Tag != "NL-1" {
		t.Errorf("nodes[] потеряны: %+v", got.Sources[0].Nodes)
	}
	if len(got.Rules) != 1 || got.Rules[0].Ref != "ru-direct" {
		t.Errorf("rules lost: %+v", got.Rules)
	}
	if got.DNS.Final != "google_doh" || len(got.DNS.Servers) != 1 {
		t.Errorf("dns lost: %+v", got.DNS)
	}
	if len(got.Directions) != 1 || got.Directions[0].Ref != configtypes.RefTemplate {
		t.Errorf("directions lost: %+v", got.Directions)
	}

	// Легаси-ключи и внутренности загрузчика наружу не текут: ответ — это
	// состояние, а не дамп Go-структуры.
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatalf("unmarshal keys: %v", err)
	}
	for _, dead := range []string{
		"Defaults", "SelectableRuleStates", "RulesLibraryMerged",
		"ParserConfig", "CustomRules", "DNSOptions", "Migration", "Version",
	} {
		if _, ok := keys[dead]; ok {
			t.Errorf("наружу течёт поле Go-структуры %q — форма ответа не файловая", dead)
		}
	}
	for _, want := range []string{"meta", "sources", "directions", "rules", "dns"} {
		if _, ok := keys[want]; !ok {
			t.Errorf("в ответе нет корневого ключа state v8 %q", want)
		}
	}
	// Переименованные в v8 корневые ключи наружу не текут.
	for _, gone := range []string{"dns_options", "warp_accounts"} {
		if _, ok := keys[gone]; ok {
			t.Errorf("в ответе остался ключ v7 %q — форма ответа не v8", gone)
		}
	}
}

// TestStateFullNotFound — fresh install (state.ErrNotFound) → 404.
func TestStateFullNotFound(t *testing.T) {
	ff := &fakeFacade{stateLoadErr: state.ErrNotFound}
	base, _ := newTestServer(t, ff)
	resp, err := http.DefaultClient.Do(authedReq(t, "GET", base+"/state/full", nil))
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Errorf("status: want 404, got %d", resp.StatusCode)
	}
}

// TestStateRulesGet — focused read of /state/rules.
func TestStateRulesGet(t *testing.T) {
	st := state.New()
	st.Rules = []state.Rule{
		{Kind: state.RuleKindInline, Enabled: true, Body: json.RawMessage(`{"name":"x","match":{"port":[443]},"outbound":"direct-out"}`)},
	}
	ff := &fakeFacade{stateValue: st}
	base, _ := newTestServer(t, ff)
	var got struct {
		Rules []state.Rule `json:"rules"`
	}
	status, _ := doJSON(t, authedReq(t, "GET", base+"/state/rules", nil), &got)
	if status != 200 || len(got.Rules) != 1 {
		t.Fatalf("status=%d rules=%+v", status, got.Rules)
	}
}

// TestStateRulesPatch — table-driven mode switching + validation.
func TestStateRulesPatch(t *testing.T) {
	cases := []struct {
		name       string
		mode       string
		rules      []state.Rule
		wantStatus int
		wantCount  int
		wantInBody string
	}{
		{
			name:       "replace_empty",
			mode:       "replace",
			rules:      []state.Rule{},
			wantStatus: 200,
			wantCount:  0,
		},
		{
			name: "replace_one_preset",
			mode: "replace",
			rules: []state.Rule{
				presetRule("ru-direct", nil, true),
			},
			wantStatus: 200,
			wantCount:  1,
		},
		{
			name: "append_inline",
			mode: "append",
			rules: []state.Rule{
				inlineRule("a", map[string]interface{}{"port": []interface{}{443}}, "direct-out"),
			},
			wantStatus: 200,
			wantCount:  2, // initial state has 1 below
		},
		{
			name:       "bad_mode",
			mode:       "merge",
			rules:      nil,
			wantStatus: 400,
		},
		{
			name: "bad_rule_kind",
			mode: "replace",
			rules: []state.Rule{
				{Kind: "wat", Body: json.RawMessage(`{}`)},
			},
			wantStatus: 422,
			wantInBody: "unknown rule kind",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Seed initial state with 1 rule so append can verify the
			// 2 = 1 + 1 outcome.
			init := state.New()
			init.Rules = []state.Rule{
				inlineRule("existing", map[string]interface{}{"port": []interface{}{443}}, "direct-out"),
			}
			ff := &fakeFacade{stateValue: init}
			base, _ := newTestServer(t, ff)

			body, _ := json.Marshal(patchRulesReq{Mode: tc.mode, Rules: tc.rules})
			status, raw := doJSON(t, authedReq(t, "PATCH", base+"/state/rules", body), nil)
			if status != tc.wantStatus {
				t.Fatalf("status: want %d, got %d body=%s", tc.wantStatus, status, raw)
			}
			if tc.wantInBody != "" && !strings.Contains(string(raw), tc.wantInBody) {
				t.Errorf("body: want substring %q, got %s", tc.wantInBody, raw)
			}
			if tc.wantStatus == 200 {
				if ff.savedState == nil {
					t.Fatalf("savedState: nil after successful PATCH")
				}
				if len(ff.savedState.Rules) != tc.wantCount {
					t.Errorf("rule count: want %d, got %d", tc.wantCount, len(ff.savedState.Rules))
				}
			}
		})
	}
}

// TestStateDNSGet — read DNS section.
func TestStateDNSGet(t *testing.T) {
	st := state.New()
	st.DNS = state.DNSOptions{
		Final: "google_doh",
		Servers: []state.DNSServer{
			{Kind: state.DNSServerKindUser, Tag: "pihole", Enabled: true, Body: map[string]interface{}{"type": "udp", "server": "192.168.1.5"}},
		},
	}
	ff := &fakeFacade{stateValue: st}
	base, _ := newTestServer(t, ff)
	var got state.DNSOptions
	status, _ := doJSON(t, authedReq(t, "GET", base+"/state/dns", nil), &got)
	if status != 200 {
		t.Fatalf("status: %d", status)
	}
	if got.Final != "google_doh" || len(got.Servers) != 1 {
		t.Errorf("dns: %+v", got)
	}
}

// TestStateDNSPatchValid — replace entire dns section.
func TestStateDNSPatchValid(t *testing.T) {
	ff := &fakeFacade{stateValue: state.New()}
	base, _ := newTestServer(t, ff)
	// SPEC 160: PATCH замещает секцию целиком и требует ОБА ключа —
	// пустой `rules` здесь явный сброс, а не забытый список.
	body := []byte(`{"final":"cf","servers":[{"kind":"user","tag":"cf","enabled":true,"body":{"type":"udp","server":"1.1.1.1"}}],"rules":[]}`)
	status, raw := doJSON(t, authedReq(t, "PATCH", base+"/state/dns", body), nil)
	if status != 200 {
		t.Fatalf("status: %d body=%s", status, raw)
	}
	if ff.savedState == nil || ff.savedState.DNS.Final != "cf" {
		t.Errorf("save: %+v", ff.savedState)
	}
}

// TestStateDNSPatchBadKind — unknown server kind → 422.
func TestStateDNSPatchBadKind(t *testing.T) {
	ff := &fakeFacade{stateValue: state.New()}
	base, _ := newTestServer(t, ff)
	body := []byte(`{"servers":[{"kind":"weird","tag":"x","enabled":true}],"rules":[]}`)
	status, raw := doJSON(t, authedReq(t, "PATCH", base+"/state/dns", body), nil)
	if status != 422 {
		t.Errorf("status: want 422, got %d body=%s", status, raw)
	}
}

// TestStateDNSRulesGet — returns USER rules as wizard-text {"rules":[...]}.
// PRESET rules are filtered out (they don't have a text representation —
// they're toggle-refs into the template).
func TestStateDNSRulesGet(t *testing.T) {
	st := state.New()
	st.DNS = state.DNSOptions{
		Rules: []state.DNSRule{
			{Kind: state.DNSRuleKindPreset, Ref: "russian", Enabled: true},
			{Kind: state.DNSRuleKindUser, Enabled: true, Body: map[string]interface{}{"domain": "example.com", "server": "cf"}},
			{Kind: state.DNSRuleKindUser, Enabled: true, Body: map[string]interface{}{"domain": "internal.lan", "server": "pihole"}},
		},
	}
	ff := &fakeFacade{stateValue: st}
	base, _ := newTestServer(t, ff)
	var got struct {
		Text string `json:"text"`
	}
	status, _ := doJSON(t, authedReq(t, "GET", base+"/state/dns/rules", nil), &got)
	if status != 200 {
		t.Fatalf("status: %d", status)
	}
	// Sanity: parses back to 2 entries (preset was filtered out).
	var root struct {
		Rules []map[string]interface{} `json:"rules"`
	}
	if err := json.Unmarshal([]byte(got.Text), &root); err != nil {
		t.Fatalf("unmarshal returned text: %v\ntext=%q", err, got.Text)
	}
	if len(root.Rules) != 2 {
		t.Errorf("want 2 user rules in text, got %d: %s", len(root.Rules), got.Text)
	}
}

// TestStateDNSRulesGetEmpty — no rules at all → empty text.
func TestStateDNSRulesGetEmpty(t *testing.T) {
	ff := &fakeFacade{stateValue: state.New()}
	base, _ := newTestServer(t, ff)
	var got struct {
		Text string `json:"text"`
	}
	status, _ := doJSON(t, authedReq(t, "GET", base+"/state/dns/rules", nil), &got)
	if status != 200 || got.Text != "" {
		t.Errorf("status=%d text=%q (want 200 + empty)", status, got.Text)
	}
}

// TestStateDNSRulesPatch — table-driven: text replaces USER rules;
// PRESET rules are preserved across the PATCH.
func TestStateDNSRulesPatch(t *testing.T) {
	cases := []struct {
		name           string
		text           string
		wantStatus     int
		wantUserCount  int // expected USER-kind rules after save
		wantPresetKept bool
		wantInBody     string
	}{
		{
			name:           "replace_two_objects",
			text:           `{"rules":[{"domain":"a"},{"domain":"b"}]}`,
			wantStatus:     200,
			wantUserCount:  2,
			wantPresetKept: true,
		},
		{
			name:           "empty_clears_user",
			text:           "",
			wantStatus:     200,
			wantUserCount:  0,
			wantPresetKept: true,
		},
		{
			name:           "legacy_multiline",
			text:           "{\"domain\":\"a\"}\n# comment\n{\"domain\":\"b\"}",
			wantStatus:     200,
			wantUserCount:  2,
			wantPresetKept: true,
		},
		{
			name:           "single_object",
			text:           `{"domain":"only"}`,
			wantStatus:     200,
			wantUserCount:  1,
			wantPresetKept: true,
		},
		{
			name:       "bad_text_not_object",
			text:       `"just a string"`,
			wantStatus: 422,
			wantInBody: "expected JSON object",
		},
		{
			name:       "bad_rules_field_type",
			text:       `{"rules":"oops"}`,
			wantStatus: 422,
			wantInBody: "expected JSON array",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Seed: 1 preset + 1 user. After PATCH, preset should remain.
			init := state.New()
			init.DNS = state.DNSOptions{
				Rules: []state.DNSRule{
					{Kind: state.DNSRuleKindPreset, Ref: "russian", Enabled: true},
					{Kind: state.DNSRuleKindUser, Enabled: true, Body: map[string]interface{}{"domain": "stale"}},
				},
			}
			ff := &fakeFacade{stateValue: init}
			base, _ := newTestServer(t, ff)

			body, _ := json.Marshal(patchDNSRulesReq{Text: tc.text})
			status, raw := doJSON(t, authedReq(t, "PATCH", base+"/state/dns/rules", body), nil)
			if status != tc.wantStatus {
				t.Fatalf("status: want %d, got %d body=%s", tc.wantStatus, status, raw)
			}
			if tc.wantInBody != "" && !strings.Contains(string(raw), tc.wantInBody) {
				t.Errorf("body: want substring %q, got %s", tc.wantInBody, raw)
			}
			if tc.wantStatus != 200 {
				return
			}
			if ff.savedState == nil {
				t.Fatalf("savedState: nil after 200")
			}
			userN := 0
			presetN := 0
			for _, r := range ff.savedState.DNS.Rules {
				switch r.Kind {
				case state.DNSRuleKindUser:
					userN++
				case state.DNSRuleKindPreset:
					presetN++
				}
			}
			if userN != tc.wantUserCount {
				t.Errorf("user count: want %d, got %d", tc.wantUserCount, userN)
			}
			if tc.wantPresetKept && presetN != 1 {
				t.Errorf("preset kept: want 1, got %d", presetN)
			}
		})
	}
}

// TestStateDNSRulesPatchBadJSON — malformed wrapper body (not {text:...}) → 400.
func TestStateDNSRulesPatchBadJSON(t *testing.T) {
	ff := &fakeFacade{stateValue: state.New()}
	base, _ := newTestServer(t, ff)
	status, raw := doJSON(t, authedReq(t, "PATCH", base+"/state/dns/rules", []byte(`{not json`)), nil)
	if status != 400 {
		t.Errorf("status: want 400, got %d body=%s", status, raw)
	}
}

// TestStateOutboundsResolved — direct entry passes through; we don't
// exercise the full template lookup here (the resolver itself has its own
// tests under core/build/), just verify the endpoint shape.
func TestStateOutboundsResolved(t *testing.T) {
	st := state.New()
	st.Directions = []configtypes.Direction{
		{Tag: "my-direct", Type: "direct"},
	}
	ff := &fakeFacade{stateValue: st, templateValue: &template.TemplateData{}}
	base, _ := newTestServer(t, ff)
	var got struct {
		Outbounds []configtypes.Direction `json:"outbounds"`
	}
	status, _ := doJSON(t, authedReq(t, "GET", base+"/state/outbounds/resolved", nil), &got)
	if status != 200 {
		t.Fatalf("status: %d", status)
	}
	if len(got.Outbounds) != 1 || got.Outbounds[0].Tag != "my-direct" {
		t.Errorf("outbounds: %+v", got.Outbounds)
	}
}

// TestStateOutboundsResolvedTemplateErr — propagates template load
// failure as 500.
func TestStateOutboundsResolvedTemplateErr(t *testing.T) {
	ff := &fakeFacade{stateValue: state.New(), templateErr: errors.New("template missing")}
	base, _ := newTestServer(t, ff)
	resp, err := http.DefaultClient.Do(authedReq(t, "GET", base+"/state/outbounds/resolved", nil))
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 500 {
		t.Errorf("status: want 500, got %d", resp.StatusCode)
	}
}

// TestStateAuthGuard — all new state endpoints reject missing bearer.
func TestStateAuthGuard(t *testing.T) {
	base, _ := newTestServer(t, &fakeFacade{stateValue: state.New()})
	for _, p := range []struct{ method, path string }{
		{"GET", "/state/full"},
		{"GET", "/state/rules"},
		{"PATCH", "/state/rules"},
		{"GET", "/state/dns"},
		{"PATCH", "/state/dns"},
		{"GET", "/state/dns/rules"},
		{"PATCH", "/state/dns/rules"},
		{"GET", "/state/outbounds/resolved"},
	} {
		t.Run(p.method+p.path, func(t *testing.T) {
			req, _ := http.NewRequest(p.method, base+p.path, nil)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("Do: %v", err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != 401 {
				t.Errorf("status: %d", resp.StatusCode)
			}
		})
	}
}
