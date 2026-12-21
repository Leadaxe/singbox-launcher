package build

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// Ключи мгновенного отказа уходят только ядру, которое их знает, и только
// парой: лишний или одинокий ключ не даёт ядру стартовать. Номера сборок в
// тесте условные — настоящие пороги впишут после выпуска ядра.
func TestFastFailKeysFollowCoreVersion(t *testing.T) {
	prevMin, prevHook := nodeflow.FastFailMinCore, CoreVersionForTarget
	defer func() { nodeflow.FastFailMinCore, CoreVersionForTarget = prevMin, prevHook }()

	var presets []template.Preset
	if err := json.Unmarshal([]byte(`[{"id":"traffic-processing","label":"Traffic Processing","num":0,"sortable":false,"locked":true,
		"vars":[{"name":"sniff_enabled","type":"bool","default":"true"},{"name":"fast_fail_enabled","type":"bool","default":"true"},{"name":"move_enabled","type":"bool","default":"false"}],
		"rules":[{"#if":["@sniff_enabled",{"network":["tcp","udp"],"action":"sniff","timeout":"1s"}]}]}]`), &presets); err != nil {
		t.Fatal(err)
	}
	// Строка sniff — из пресета Traffic Processing (vars, num — его запись),
	// rules — остальные правила, после него.
	vars, num := map[string]string(nil), 0
	build := func(version, rules string) string {
		t.Helper()
		CoreVersionForTarget = func(template.TargetSpec) string { return version }
		res, err := BuildConfig(BuildContext{
			Template: minimalTemplateData(t, `{"lx":{},"outbounds":[{"type":"direct","tag":"direct-out"}],"route":{"final":"direct-out","rules":`+rules+`}}`),
			Preset: PresetMergeContext{
				Presets: presets,
				Rules:   []state.Rule{{Kind: state.RuleKindPreset, Ref: "traffic-processing", Enabled: true, Num: &num, Vars: vars}},
			},
		})
		if err != nil {
			t.Fatalf("core %q: %v", version, err)
		}
		return string(res.ConfigJSON)
	}
	keys := func(cfg string) [2]bool {
		return [2]bool{strings.Contains(cfg, `"fast_fail"`), strings.Contains(cfg, `"tcp_lookahead"`)}
	}
	const sniff = `[{"port":[25],"outbound":"direct-out"}]`
	both, none := [2]bool{true, true}, [2]bool{false, false}

	// Выпущенные ядра: пороги как в коде.
	for v, want := range map[string][2]bool{
		"1.14.9-lx.56": none, "1.14.10-lx.57": both, "1.14.10": none,
		"1.15.0-lx.1-rc.1": none, "1.15.0-lx.1-rc.5": none,
		"1.15.0-lx.1-rc.6": both, "1.15.0-lx.1": both, "1.15.0-beta.4": none,
	} {
		if got := keys(build(v, sniff)); got != want {
			t.Errorf("released core %q: keys %v, want %v", v, got, want)
		}
	}

	nodeflow.FastFailMinCore = map[string]string{"1.14": "1.14.99-lx.90", "1.15": "1.15.0-lx.2-rc.3"}
	full := build("1.14.99-lx.90", sniff)
	for v, want := range map[string][2]bool{
		"1.14.99-lx.90":    both,
		"1.14.99-lx.89":    none,
		"1.14.9-lx.56":     none,
		"1.15.0-lx.1-rc.5": none, // новее всей линии 1.14, ключей не знает
		"1.15.0-lx.2-rc.3": both,
		"1.15.0-lx.2":      both,
		"1.14.99":          none, // апстрим
		"1.15.1":           none,
		"1.16.0-lx.1":      none, // линия без порога
		"":                 none,
	} {
		if got := keys(build(v, sniff)); got != want {
			t.Errorf("build, core %q: keys %v, want %v", v, got, want)
		}
		// Готовый конфиг отдаётся ядру другой версии (служба, удалённая машина).
		if got := keys(string(config.GateConfigJSONForCore([]byte(full), v))); got != want {
			t.Errorf("ready config, core %q: keys %v, want %v", v, got, want)
		}
	}

	// Правила пользователя не меняются: ни вставок, ни новых ключей. Пометки:
	// S — sniff с ключом, s — без него, r — отказ, o — остальное.
	shape := func(rules string) string {
		t.Helper()
		var cfg struct {
			Route struct {
				Rules []map[string]interface{} `json:"rules"`
			} `json:"route"`
		}
		if err := json.Unmarshal([]byte(build("1.14.99-lx.90", rules)), &cfg); err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, r := range cfg.Route.Rules {
			switch {
			case r["action"] == "sniff" && r["tcp_lookahead"] != nil:
				want := map[string]interface{}{"ip_version": []interface{}{float64(6)}}
				if !reflect.DeepEqual(r["tcp_lookahead"], want) {
					t.Errorf("tcp_lookahead = %v", r["tcp_lookahead"])
				}
				b.WriteString("S")
			case r["action"] == "sniff":
				b.WriteString("s")
			case r["no_drop"] != nil:
				t.Errorf("user's reject changed: %v", r)
			case r["action"] == "reject":
				b.WriteString("r")
			default:
				b.WriteString("o")
			}
		}
		return b.String()
	}
	const named = `{"domain_suffix":["example.com"],"outbound":"direct-out"},`
	for rules, want := range map[string]string{
		named + `{"network":["tcp","udp"],"action":"reject"}`:               "Sor",
		`{"domain_suffix":["example.com"],"invert":true,"action":"reject"}`: "Sr",
		// Своя строка sniff пользователя ключа не получает.
		`{"action":"sniff","timeout":"1s"},` + named: "Sso",
	} {
		if got := shape(`[` + strings.TrimSuffix(rules, ",") + `]`); got != want {
			t.Errorf("%s\n got %s, want %s", rules, got, want)
		}
	}

	// Выключатель снимает оба ключа; без строки sniff остаётся только lx.
	vars = map[string]string{"fast_fail_enabled": "false"}
	if got := keys(build("1.14.99-lx.90", sniff)); got != none {
		t.Errorf("switch off: keys %v", got)
	}
	vars = map[string]string{"sniff_enabled": "false"}
	if got := shape(`[` + named + `{"network":["tcp"],"action":"reject"}]`); got != "or" {
		t.Errorf("sniffing off: got %s", got)
	}

	// Сдвинутое правило: ключ идёт за ним, чужая строка sniff выше — без него.
	vars, num = map[string]string{"move_enabled": "true"}, 1500
	if got := shape(`[{"action":"sniff","timeout":"1s"},` + named[:len(named)-1] + `]`); got != "soS" {
		t.Errorf("moved rule: got %s", got)
	}
}
