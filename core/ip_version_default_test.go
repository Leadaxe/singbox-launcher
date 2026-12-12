package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/backup"
	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// SPEC 210 — IP version is not forced by default. One integration test over
// the shipped template: state file on disk → state.Load (one-time migration)
// → the same build path the launcher uses without the wizard.
//
// IP_VERSION_DUMP_DIR=<dir> writes the default configs (FakeIP off / on) for
// a `sing-box check` run outside the test.
func TestIPVersionNotForcedByDefault(t *testing.T) {
	prevVer := config.CoreVersionProbe
	config.CoreVersionProbe = func() string { return "1.14.7-lx.1" }
	t.Cleanup(func() { config.CoreVersionProbe = prevVer })

	tplRaw, err := os.ReadFile(filepath.Join("..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	td, err := template.ParseTemplateData(tplRaw)
	if err != nil {
		t.Fatalf("shipped template: %v", err)
	}
	specs := template.RuleOrderSpecs(td.Presets)
	// Directions of a new profile: the template's parser_config outbounds
	// (proxy-out and the rest), so the built config is one the core accepts.
	var tplHead struct {
		ParserConfig struct {
			Outbounds []configtypes.Direction `json:"outbounds"`
		} `json:"parser_config"`
	}
	if err := json.Unmarshal(tplRaw, &tplHead); err != nil || len(tplHead.ParserConfig.Outbounds) == 0 {
		t.Fatalf("template directions: %v", err)
	}

	// rules — the required presets plus russian / ru-inside / games enabled,
	// as a profile that turned them on.
	rules := func(extra ...state.Rule) []state.Rule {
		rs := state.SeedRequiredRules(nil, specs)
		for _, id := range []string{"russian", "ru-inside", "games"} {
			r := state.NewPresetRule(id, nil)
			r.Enabled = true
			// The core downloads the sets itself: no cached .srs is needed
			// for the preset's remote sets to reach the config.
			r.SrsMode = "remote"
			num := specs[id].Num
			r.Num = &num
			rs = append(rs, r)
		}
		return append(rs, extra...)
	}

	// buildFrom writes data as the state file, loads it and builds config.json.
	buildFrom := func(t *testing.T, data []byte) (map[string]interface{}, []byte, *state.State) {
		t.Helper()
		execDir := t.TempDir()
		binDir := filepath.Join(execDir, "bin")
		if err := os.MkdirAll(filepath.Join(binDir, "wizard_states"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(binDir, "wizard_template.json"), tplRaw, 0o644); err != nil {
			t.Fatal(err)
		}
		layout := paths.Layout{Data: paths.DataDir(execDir)}
		statePath := platform.GetWizardStatePath(layout.Data)
		if err := os.WriteFile(statePath, data, 0o644); err != nil {
			t.Fatal(err)
		}
		loaded, err := state.Load(statePath)
		if err != nil {
			t.Fatalf("state.Load: %v", err)
		}
		ac := &AppController{FileService: &services.FileService{Layout: layout, ConfigPath: filepath.Join(binDir, "config.json")}}
		snap, _, err := buildSnapshotFromState(loaded, layout, nil, td)
		if err != nil {
			t.Fatalf("snapshot: %v", err)
		}
		res, err := build.BuildConfig(ac.buildContextFromState(loaded, snap, td))
		if err != nil {
			t.Fatalf("BuildConfig: %v", err)
		}
		var cfg map[string]interface{}
		if err := json.Unmarshal(res.ConfigJSON, &cfg); err != nil {
			t.Fatalf("config.json: %v\n%s", err, res.ConfigJSON)
		}
		return cfg, res.ConfigJSON, loaded
	}
	saved := func(t *testing.T, s *state.State) []byte {
		t.Helper()
		p := filepath.Join(t.TempDir(), "state.json")
		if err := s.Save(p); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	profile := func(vars []state.SettingVar, extra ...state.Rule) *state.State {
		s := state.New()
		s.Vars = vars
		s.Rules = rules(extra...)
		s.Directions = append([]configtypes.Direction(nil), tplHead.ParserConfig.Outbounds...)
		s.Sources = []state.Source{state.NewServerSource("n1", json.RawMessage(
			`{"type":"vless","tag":"n1","server":"a.example.com","server_port":443,`+
				`"uuid":"11111111-2222-4333-8444-555555555555",`+
				`"tls":{"enabled":true,"server_name":"a.example.com"}}`))}
		return s
	}
	ruRules := func(cfg map[string]interface{}) (route, dns []map[string]interface{}) {
		return rulesWithSets(cfg, "route", "ru-domains"), rulesWithSets(cfg, "dns", "ru-domains")
	}

	// ── 1. New profile, defaults.
	t.Run("defaults", func(t *testing.T) {
		cfg, raw, _ := buildFrom(t, saved(t, profile(nil)))
		addr := tunAddresses(t, cfg)
		if len(addr) != 2 || !strings.Contains(addr[1], ":") {
			t.Errorf("tun address = %v, want IPv4 and IPv6", addr)
		}
		if _, ok := section(cfg, "dns")["strategy"]; ok {
			t.Errorf("dns.strategy present by default: %v", section(cfg, "dns")["strategy"])
		}
		res := commonResolve(t, cfg)
		if _, ok := res["strategy"]; ok {
			t.Errorf("common resolve rule carries strategy by default: %v", res)
		}
		route, dns := ruRules(cfg)
		wantRoute := map[string]interface{}{"rule_set": []interface{}{"russian:ru-domains", "russian:ru-services"}, "action": "resolve", "strategy": "ipv4_only"}
		if len(route) < 2 || !reflect.DeepEqual(route[0], wantRoute) || route[1]["outbound"] == nil {
			t.Errorf("russian route rules = %v, want resolve ipv4_only first, then the preset rule", route)
		}
		if len(dns) < 1 || dns[0]["action"] != "predefined" || dns[0]["ip_version"] != float64(6) || dns[0]["rcode"] != "NOERROR" {
			t.Errorf("russian DNS rules = %v, want the empty IPv6 answer first", dns)
		}
		for _, set := range []string{"ru-inside", "games"} {
			if r := rulesWithSets(cfg, "route", set); len(r) < 2 || r[0]["strategy"] != "ipv4_only" {
				t.Errorf("%s route rules = %v, want resolve ipv4_only first", set, r)
			}
			if d := rulesWithSets(cfg, "dns", set); len(d) != 1 || d[0]["ip_version"] != float64(6) {
				t.Errorf("%s DNS rules = %v, want the empty IPv6 answer", set, d)
			}
		}
		for _, r := range sectionRules(cfg, "route") {
			if sets, _ := r["rule_set"].([]interface{}); r["action"] == "resolve" && containsAny(sets, "russian:geoip-ru") {
				t.Errorf("geoip set in the IPv4 only resolve rule: %v", r)
			}
		}
		dump(t, "default.json", raw)
	})

	// ── 1b. Same with FakeIP on (criterion 6 runs both).
	t.Run("defaults_fakeip", func(t *testing.T) {
		fake := state.NewPresetRule("fakeip", nil)
		fake.Enabled = true
		num := specs["fakeip"].Num
		fake.Num = &num
		_, raw, _ := buildFrom(t, saved(t, profile(nil, fake)))
		dump(t, "default_fakeip.json", raw)
	})

	// ── 2/3. Explicit strategies reach the config; the checkbox does not touch them.
	t.Run("explicit", func(t *testing.T) {
		vars := []state.SettingVar{
			{Name: "dns_strategy", Value: "prefer_ipv6"},
			{Name: "ipv6_enabled", Value: "false"},
		}
		cfg, _, _ := buildFrom(t, saved(t, withResolveStrategy(profile(vars), "ipv4_only")))
		if got := section(cfg, "dns")["strategy"]; got != "prefer_ipv6" {
			t.Errorf("dns.strategy = %v, want prefer_ipv6", got)
		}
		if got := commonResolve(t, cfg)["strategy"]; got != "ipv4_only" {
			t.Errorf("resolve strategy = %v, want ipv4_only", got)
		}
		if addr := tunAddresses(t, cfg); len(addr) != 1 {
			t.Errorf("tun address with IPv6 off = %v, want IPv4 only", addr)
		}
		// Back to "not set": the preset field stores "", the DNS tab drops the key.
		cfg, _, _ = buildFrom(t, saved(t, withResolveStrategy(profile(nil), "")))
		if _, ok := section(cfg, "dns")["strategy"]; ok {
			t.Errorf("dns.strategy present after reset")
		}
		if _, ok := commonResolve(t, cfg)["strategy"]; ok {
			t.Errorf("resolve strategy present after reset to not set")
		}
	})

	// ── 4. IPv4 only off → both preset rules gone.
	t.Run("force_ipv4_off", func(t *testing.T) {
		s := profile(nil)
		for i := range s.Rules {
			if s.Rules[i].Ref == "russian" {
				s.Rules[i].Vars = map[string]string{"force_ipv4": "false"}
			}
		}
		cfg, _, _ := buildFrom(t, saved(t, s))
		route, dns := ruRules(cfg)
		for _, r := range route {
			if r["action"] == "resolve" {
				t.Errorf("resolve rule kept with IPv4 only off: %v", r)
			}
		}
		for _, r := range dns {
			if r["action"] == "predefined" {
				t.Errorf("empty IPv6 answer kept with IPv4 only off: %v", r)
			}
		}
	})

	// ── 5. Existing users: a file written before the change (no meta.migrations).
	legacyFile := func(t *testing.T, vars []state.SettingVar) []byte {
		t.Helper()
		var doc map[string]interface{}
		if err := json.Unmarshal(saved(t, profile(vars)), &doc); err != nil {
			t.Fatal(err)
		}
		delete(doc["meta"].(map[string]interface{}), "migrations")
		b, _ := json.Marshal(doc)
		return b
	}
	t.Run("existing_forced", func(t *testing.T) {
		vars := []state.SettingVar{
			{Name: "ipv6_enabled", Value: "false"},
			{Name: "dns_strategy", Value: "ipv4_only"},
			{Name: "resolve_strategy", Value: "ipv4_only"},
			{Name: "log_level", Value: "warn"},
		}
		cfg, _, loaded := buildFrom(t, legacyFile(t, vars))
		if addr := tunAddresses(t, cfg); len(addr) != 2 {
			t.Errorf("tun address = %v, want IPv4 and IPv6 after the upgrade", addr)
		}
		if _, ok := section(cfg, "dns")["strategy"]; ok {
			t.Errorf("dns.strategy kept after the upgrade")
		}
		if _, ok := commonResolve(t, cfg)["strategy"]; ok {
			t.Errorf("resolve strategy kept after the upgrade")
		}
		want := []state.SettingVar{{Name: "dns_strategy", Value: ""}, {Name: "log_level", Value: "warn"}}
		if !reflect.DeepEqual(loaded.Vars, want) {
			t.Errorf("vars after migration = %v", loaded.Vars)
		}
		// Once: after a save the same values are the user's own.
		cfg, _, _ = buildFrom(t, saved(t, profile(vars)))
		if got := section(cfg, "dns")["strategy"]; got != "ipv4_only" {
			t.Errorf("migration repeated on a migrated file: dns.strategy = %v", got)
		}
	})
	t.Run("existing_manual", func(t *testing.T) {
		vars := []state.SettingVar{
			{Name: "ipv6_enabled", Value: "true"},
			{Name: "dns_strategy", Value: "prefer_ipv6"},
			{Name: "resolve_strategy", Value: "prefer_ipv4"},
		}
		cfg, _, _ := buildFrom(t, legacyFile(t, vars))
		if got := section(cfg, "dns")["strategy"]; got != "prefer_ipv6" {
			t.Errorf("dns.strategy = %v, want the manual prefer_ipv6", got)
		}
		if _, ok := commonResolve(t, cfg)["strategy"]; ok {
			t.Errorf("resolve prefer_ipv4 written by the checkbox kept")
		}
	})

	// prefer_ipv4 without ipv6_enabled (the old default, IPv6 off): not set too.
	t.Run("existing_prefer_ipv4_ipv6_absent", func(t *testing.T) {
		vars := []state.SettingVar{
			{Name: "dns_strategy", Value: "prefer_ipv4"},
			{Name: "resolve_strategy", Value: "prefer_ipv4"},
		}
		cfg, _, loaded := buildFrom(t, legacyFile(t, vars))
		if _, ok := section(cfg, "dns")["strategy"]; ok {
			t.Errorf("dns.strategy prefer_ipv4 kept")
		}
		if _, ok := commonResolve(t, cfg)["strategy"]; ok {
			t.Errorf("resolve prefer_ipv4 kept")
		}
		if addr := tunAddresses(t, cfg); len(addr) != 2 {
			t.Errorf("tun address = %v, want IPv4 and IPv6 (Enable IPv6 on by the template default)", addr)
		}
		if want := []state.SettingVar{{Name: "dns_strategy", Value: ""}}; !reflect.DeepEqual(loaded.Vars, want) {
			t.Errorf("vars after migration = %v, want %v", loaded.Vars, want)
		}
	})
	// A file the first version of the migration already marked: only the
	// prefer_ipv4 step runs; ipv4_only and ipv6_enabled=false set after it stay.
	t.Run("old_migration_mark", func(t *testing.T) {
		vars := []state.SettingVar{
			{Name: "ipv6_enabled", Value: "false"},
			{Name: "dns_strategy", Value: "prefer_ipv4"},
			{Name: "resolve_strategy", Value: "ipv4_only"},
		}
		var doc map[string]interface{}
		if err := json.Unmarshal(saved(t, profile(vars)), &doc); err != nil {
			t.Fatal(err)
		}
		doc["meta"].(map[string]interface{})["migrations"] = []string{state.MigrationIPVersionNotForced}
		b, _ := json.Marshal(doc)
		cfg, _, loaded := buildFrom(t, b)
		if _, ok := section(cfg, "dns")["strategy"]; ok {
			t.Errorf("dns.strategy prefer_ipv4 kept under the old mark")
		}
		if got := commonResolve(t, cfg)["strategy"]; got != "ipv4_only" {
			t.Errorf("resolve strategy = %v, want ipv4_only kept", got)
		}
		if addr := tunAddresses(t, cfg); len(addr) != 1 {
			t.Errorf("tun address = %v, want IPv4 only (ipv6_enabled=false kept)", addr)
		}
		if !reflect.DeepEqual(loaded.Migrations, state.KnownStateMigrations()) {
			t.Errorf("migrations = %v", loaded.Migrations)
		}
		// Both marks after a save: prefer_ipv4 chosen later stays.
		cfg, _, _ = buildFrom(t, saved(t, profile(vars)))
		if got := section(cfg, "dns")["strategy"]; got != "prefer_ipv4" {
			t.Errorf("migration repeated on a file with both marks: dns.strategy = %v", got)
		}
	})

	// Resolve strategy is a variable of the Traffic Processing preset; the
	// root resolve_strategy of older files moves into it on read and import.
	t.Run("resolve_strategy_preset", func(t *testing.T) {
		cfg, _, _ := buildFrom(t, saved(t, withResolveStrategy(profile(nil), "prefer_ipv6")))
		if got := commonResolve(t, cfg)["strategy"]; got != "prefer_ipv6" {
			t.Errorf("preset prefer_ipv6: resolve strategy = %v", got)
		}
		cfg, _, _ = buildFrom(t, saved(t, withResolveStrategy(profile(nil), "")))
		if got, ok := commonResolve(t, cfg)["strategy"]; ok {
			t.Errorf("preset not set: resolve strategy = %v, want no key", got)
		}
		// Resolution off: no resolve rule, the chosen strategy is kept and
		// comes back when resolution is turned on again.
		off := withResolveStrategy(profile(nil), "prefer_ipv6")
		trafficProcessing(off).Vars["resolve_enabled"] = "false"
		cfg, _, loadedOff := buildFrom(t, saved(t, off))
		for _, r := range sectionRules(cfg, "route") {
			if _, ok := r["network"]; ok && r["action"] == "resolve" {
				t.Errorf("resolution off: resolve rule emitted: %v", r)
			}
		}
		if got := presetVar(loadedOff, "resolve_strategy"); got != "prefer_ipv6" {
			t.Errorf("resolution off: stored strategy = %q, want prefer_ipv6 kept", got)
		}
		trafficProcessing(loadedOff).Vars["resolve_enabled"] = "true"
		cfg, _, _ = buildFrom(t, saved(t, loadedOff))
		if got := commonResolve(t, cfg)["strategy"]; got != "prefer_ipv6" {
			t.Errorf("resolution back on: resolve strategy = %v, want prefer_ipv6", got)
		}
		// Old state with the root variable: the value moves into the preset.
		wantCfg, _, _ := buildFrom(t, saved(t, withResolveStrategy(profile(nil), "prefer_ipv6")))
		gotCfg, _, loaded := buildFrom(t, legacyFile(t, []state.SettingVar{{Name: "resolve_strategy", Value: "prefer_ipv6"}}))
		if got := presetVar(loaded, "resolve_strategy"); got != "prefer_ipv6" {
			t.Errorf("old root prefer_ipv6: preset value = %q", got)
		}
		for _, v := range loaded.Vars {
			if v.Name == "resolve_strategy" {
				t.Errorf("root resolve_strategy kept: %v", v)
			}
		}
		// Same route and DNS (the rest differs by a random clash secret).
		for _, sec := range []string{"route", "dns"} {
			if !reflect.DeepEqual(section(gotCfg, sec), section(wantCfg, sec)) {
				t.Errorf("%s differs after the move", sec)
			}
		}
		// Saved again: no root key in the file.
		p := filepath.Join(t.TempDir(), "state.json")
		if err := loaded.Save(p); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(p); strings.Contains(string(b), `"name": "resolve_strategy"`) || strings.Contains(string(b), `"name":"resolve_strategy"`) {
			t.Errorf("root resolve_strategy written back")
		}
		// A backup with the old root key: a manual value moves, prefer_ipv4 reads as not set.
		for _, tc := range []struct{ val, want string }{{"ipv6_only", "ipv6_only"}, {"prefer_ipv4", ""}} {
			file, _, err := backup.Export10(profile(nil), backup.ExportOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if file.Vars == nil {
				file.Vars = map[string]string{}
			}
			file.Vars["resolve_strategy"] = tc.val
			fb, _ := json.Marshal(file)
			var back backup.Backup10
			if err := json.Unmarshal(fb, &back); err != nil {
				t.Fatal(err)
			}
			dst := profile(nil)
			if _, err := backup.Import10(dst, &back, backup.ImportOptions{}); err != nil {
				t.Fatal(err)
			}
			if got := presetVar(dst, "resolve_strategy"); got != tc.want {
				t.Errorf("backup root %s: preset value = %q, want %q", tc.val, got, tc.want)
			}
			out, _, err := backup.Export10(dst, backup.ExportOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := out.Vars["resolve_strategy"]; ok {
				t.Errorf("export writes the root resolve_strategy")
			}
		}
	})

	// ── Т4. A rule of the user's own with its IP version follows the common resolve.
	t.Run("user_resolve_rule", func(t *testing.T) {
		num := 2000
		own := state.Rule{Kind: state.RuleKindInline, Name: "v6", Enabled: true, Num: &num,
			Body: json.RawMessage(`{"domain_suffix":["example.com"],"action":"resolve","strategy":"prefer_ipv6"}`)}
		cfg, _, _ := buildFrom(t, saved(t, profile(nil, own)))
		common, mine := -1, -1
		for i, r := range sectionRules(cfg, "route") {
			if r["action"] != "resolve" {
				continue
			}
			if _, ok := r["network"]; ok && common < 0 {
				common = i
			}
			if r["strategy"] == "prefer_ipv6" {
				mine = i
			}
		}
		if common < 0 || mine < 0 || common > mine {
			t.Errorf("common resolve at %d, own resolve at %d: want both, common first", common, mine)
		}
	})

	// ── Т6. Backup: "not set" goes there and back; an old ipv4_only stays explicit.
	// ── Т4. IP version of a rule of the user's own (rule window, DNS tab).
	ytRule := func(dns *state.RuleDNS) state.Rule {
		num := 2000
		return state.Rule{Kind: state.RuleKindInline, Name: "yt", Enabled: true, Num: &num,
			Body: json.RawMessage(`{"domain_suffix":["youtube.com"],"outbound":"proxy-out"}`), DNS: dns}
	}
	ytRoute := func(cfg map[string]interface{}) (out []map[string]interface{}) {
		for _, r := range sectionRules(cfg, "route") {
			if d, _ := r["domain_suffix"].([]interface{}); len(d) == 1 && d[0] == "youtube.com" {
				out = append(out, r)
			}
		}
		return out
	}
	ytDNS := func(cfg map[string]interface{}) (out []map[string]interface{}) {
		for _, r := range sectionRules(cfg, "dns") {
			if d, _ := r["domain_suffix"].([]interface{}); len(d) == 1 && d[0] == "youtube.com" {
				out = append(out, r)
			}
		}
		return out
	}
	t.Run("rule_ip_version", func(t *testing.T) {
		for _, tc := range []struct {
			strategy string
			dnsVer   interface{} // ip_version of the empty answer; nil — none
		}{
			{"ipv6_only", float64(4)},
			{"ipv4_only", float64(6)},
			{"prefer_ipv6", nil},
			{"", nil},
		} {
			cfg, _, loaded := buildFrom(t, saved(t, profile(nil, ytRule(&state.RuleDNS{Strategy: tc.strategy}))))
			route := ytRoute(cfg)
			if tc.strategy == "" {
				if len(route) != 1 || route[0]["action"] == "resolve" {
					t.Errorf("not set: route = %v, want only the rule", route)
				}
			} else {
				want := map[string]interface{}{"domain_suffix": []interface{}{"youtube.com"}, "action": "resolve", "strategy": tc.strategy}
				if len(route) != 2 || !reflect.DeepEqual(route[0], want) || route[1]["outbound"] != "proxy-out" {
					t.Errorf("%s: route = %v, want resolve then the rule", tc.strategy, route)
				}
			}
			dns := ytDNS(cfg)
			if tc.dnsVer == nil {
				if len(dns) != 0 {
					t.Errorf("%q: DNS rules = %v, want none", tc.strategy, dns)
				}
			} else if len(dns) != 1 || dns[0]["ip_version"] != tc.dnsVer || dns[0]["action"] != "predefined" || dns[0]["rcode"] != "NOERROR" {
				t.Errorf("%s: DNS rules = %v, want an empty answer to ip_version %v", tc.strategy, dns, tc.dnsVer)
			}
			if _, ok := dnsRuleStrategy(dns); ok {
				t.Errorf("%s: strategy in a DNS rule", tc.strategy)
			}
			if got := state.RuleIPStrategy(ruleNamed(loaded, "yt").DNS); got != tc.strategy {
				t.Errorf("state round trip: strategy = %q, want %q", got, tc.strategy)
			}
			if tc.strategy == "ipv6_only" || tc.strategy == "prefer_ipv6" {
				dump(t, "yt_"+tc.strategy+".json", ytFragment(route, dns))
			}
		}
		// The former checkbox reads as IPv4 only.
		cfg, _, _ := buildFrom(t, saved(t, profile(nil, ytRule(&state.RuleDNS{ForceIPv4: true}))))
		if r := ytRoute(cfg); len(r) != 2 || r[0]["strategy"] != "ipv4_only" {
			t.Errorf("saved Force IPv4: route = %v, want resolve ipv4_only first", r)
		}
		// On disk and in a backup: resolve.strategy (L×Box form); ipv4_only keeps dns.forceIpv4.
		raw, _ := json.Marshal(ytRule(&state.RuleDNS{Strategy: "ipv4_only"}))
		if !strings.Contains(string(raw), `"resolve":{"strategy":"ipv4_only"}`) || !strings.Contains(string(raw), `"forceIpv4":true`) {
			t.Errorf("record = %s, want resolve.strategy and dns.forceIpv4", raw)
		}
		src := profile(nil, ytRule(&state.RuleDNS{Strategy: "prefer_ipv6"}))
		file, _, err := backup.Export10(src, backup.ExportOptions{})
		if err != nil {
			t.Fatal(err)
		}
		fb, _ := json.Marshal(file)
		var back backup.Backup10
		if err := json.Unmarshal(fb, &back); err != nil {
			t.Fatal(err)
		}
		dst := profile(nil)
		if _, err := backup.Import10(dst, &back, backup.ImportOptions{}); err != nil {
			t.Fatal(err)
		}
		if got := state.RuleIPStrategy(ruleNamed(dst, "yt").DNS); got != "prefer_ipv6" {
			t.Errorf("backup round trip: strategy = %q, want prefer_ipv6", got)
		}
	})

	// dnsTab — the DNS tab picking value for Strategy: the same write the
	// wizard does before a save (SyncDNSModelToSettingsVars).
	dnsTab := func(s *state.State, value string) {
		vars := make(map[string]string, len(s.Vars))
		for _, v := range s.Vars {
			vars[v.Name] = v.Value
		}
		build.ApplyDNSScalarsToVars(td, build.DNSScalars{Strategy: value}, vars)
		s.Vars = s.Vars[:0]
		for name, v := range vars {
			s.Vars = append(s.Vars, state.SettingVar{Name: name, Value: v})
		}
	}
	strategyOf := func(s *state.State) (string, bool) {
		for _, v := range s.Vars {
			if v.Name == "dns_strategy" {
				return v.Value, true
			}
		}
		return "", false
	}

	// ── 3. "Not set (default)" on the DNS tab beats a dns.strategy duplicate
	// with another value (an older state, a backup import).
	t.Run("dns_tab_not_set", func(t *testing.T) {
		s := profile([]state.SettingVar{{Name: "dns_strategy", Value: "prefer_ipv6"}})
		s.DNS.Strategy = "prefer_ipv6"
		dnsTab(s, "")
		if v, ok := strategyOf(s); !ok || v != "" {
			t.Fatalf("DNS tab not set: dns_strategy = %q (stored %v), want an explicit empty value", v, ok)
		}
		cfg, _, _ := buildFrom(t, saved(t, s))
		if got, ok := section(cfg, "dns")["strategy"]; ok {
			t.Errorf("dns.strategy = %v after Not set, want no key", got)
		}
	})

	// ── Т6. Backup: "not set" goes there and back; an old ipv4_only stays explicit.
	t.Run("backup", func(t *testing.T) {
		src := profile(nil)
		dnsTab(src, "")
		file, _, err := backup.Export10(src, backup.ExportOptions{})
		if err != nil {
			t.Fatalf("export: %v", err)
		}
		dst := withResolveStrategy(profile([]state.SettingVar{{Name: "dns_strategy", Value: "ipv4_only"}}), "ipv4_only")
		dst.DNS.Strategy = "ipv4_only"
		if _, err := backup.Import10(dst, file, backup.ImportOptions{}); err != nil {
			t.Fatalf("import: %v", err)
		}
		for _, v := range dst.Vars {
			if (v.Name == "dns_strategy" || v.Name == "resolve_strategy") && v.Value != "" {
				t.Errorf("after import %s = %q, want not set", v.Name, v.Value)
			}
		}
		cfg, _, _ := buildFrom(t, saved(t, dst))
		if got, ok := section(cfg, "dns")["strategy"]; ok {
			t.Errorf("dns.strategy = %v after restoring not set", got)
		}
		if _, ok := commonResolve(t, cfg)["strategy"]; ok {
			t.Errorf("resolve strategy present after restoring not set")
		}

		old := profile([]state.SettingVar{{Name: "dns_strategy", Value: "ipv4_only"}})
		file, _, err = backup.Export10(old, backup.ExportOptions{})
		if err != nil {
			t.Fatal(err)
		}
		dst = profile(nil)
		if _, err := backup.Import10(dst, file, backup.ImportOptions{}); err != nil {
			t.Fatal(err)
		}
		cfg, _, _ = buildFrom(t, saved(t, dst))
		if got := section(cfg, "dns")["strategy"]; got != "ipv4_only" {
			t.Errorf("imported ipv4_only lost: dns.strategy = %v", got)
		}
	})
}

func dump(t *testing.T, name string, raw []byte) {
	t.Helper()
	dir := os.Getenv("IP_VERSION_DUMP_DIR")
	if dir == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(dir, name), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func section(cfg map[string]interface{}, name string) map[string]interface{} {
	m, _ := cfg[name].(map[string]interface{})
	return m
}

func sectionRules(cfg map[string]interface{}, name string) []map[string]interface{} {
	list, _ := section(cfg, name)["rules"].([]interface{})
	out := make([]map[string]interface{}, 0, len(list))
	for _, r := range list {
		if m, ok := r.(map[string]interface{}); ok {
			out = append(out, m)
		}
	}
	return out
}

// rulesWithSets — rules of a section that reference the preset set <set>
// (built tags carry the "<preset>:" prefix).
func rulesWithSets(cfg map[string]interface{}, name, set string) []map[string]interface{} {
	var out []map[string]interface{}
	for _, r := range sectionRules(cfg, name) {
		var sets []interface{}
		switch v := r["rule_set"].(type) {
		case string:
			sets = []interface{}{v}
		case []interface{}:
			sets = v
		}
		for _, s := range sets {
			if str, _ := s.(string); strings.HasSuffix(str, ":"+set) {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

func containsAny(list []interface{}, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func commonResolve(t *testing.T, cfg map[string]interface{}) map[string]interface{} {
	t.Helper()
	for _, r := range sectionRules(cfg, "route") {
		if r["action"] == "resolve" && r["network"] != nil {
			return r
		}
	}
	t.Fatalf("common resolve rule not found in route.rules")
	return nil
}

func tunAddresses(t *testing.T, cfg map[string]interface{}) []string {
	t.Helper()
	list, _ := cfg["inbounds"].([]interface{})
	for _, in := range list {
		m, _ := in.(map[string]interface{})
		if m["type"] != "tun" {
			continue
		}
		addrs, _ := m["address"].([]interface{})
		out := make([]string, 0, len(addrs))
		for _, a := range addrs {
			s, _ := a.(string)
			out = append(out, s)
		}
		return out
	}
	t.Fatalf("tun inbound not found")
	return nil
}

func ruleNamed(s *state.State, name string) state.Rule {
	for _, r := range s.Rules {
		if r.Name == name {
			return r
		}
	}
	return state.Rule{}
}

func dnsRuleStrategy(rules []map[string]interface{}) (interface{}, bool) {
	for _, r := range rules {
		if v, ok := r["strategy"]; ok {
			return v, true
		}
	}
	return nil, false
}

func ytFragment(route, dns []map[string]interface{}) []byte {
	b, _ := json.MarshalIndent(map[string]interface{}{"route.rules": route, "dns.rules": dns}, "", "  ")
	return b
}

func trafficProcessing(s *state.State) *state.Rule {
	for i := range s.Rules {
		if s.Rules[i].Kind == state.RuleKindPreset && s.Rules[i].Ref == state.TrafficProcessingPresetID {
			return &s.Rules[i]
		}
	}
	return nil
}

func withResolveStrategy(s *state.State, v string) *state.State {
	r := trafficProcessing(s)
	if r.Vars == nil {
		r.Vars = map[string]string{}
	}
	r.Vars["resolve_strategy"] = v
	return s
}

func presetVar(s *state.State, name string) string {
	if r := trafficProcessing(s); r != nil {
		return r.Vars[name]
	}
	return ""
}
