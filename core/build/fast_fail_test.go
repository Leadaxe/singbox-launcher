package build

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/template"
)

// Ключи мгновенного отказа уходят только ядру, которое их знает, и только
// парой: лишний или одинокий ключ не даёт ядру стартовать. Номера сборок в
// тесте условные — настоящие пороги впишут после выпуска ядра.
func TestFastFailKeysFollowCoreVersion(t *testing.T) {
	prevMin, prevHook := nodeflow.FastFailMinCore, CoreVersionForTarget
	defer func() { nodeflow.FastFailMinCore, CoreVersionForTarget = prevMin, prevHook }()

	build := func(version, rules string) string {
		t.Helper()
		CoreVersionForTarget = func(template.TargetSpec) string { return version }
		res, err := BuildConfig(BuildContext{
			Template: minimalTemplateData(t, `{"lx":{},"outbounds":[{"type":"direct","tag":"direct-out"}],"route":{"final":"direct-out","rules":`+rules+`}}`),
		})
		if err != nil {
			t.Fatalf("core %q: %v", version, err)
		}
		return string(res.ConfigJSON)
	}
	keys := func(cfg string) [2]bool {
		return [2]bool{strings.Contains(cfg, `"fast_fail"`), strings.Contains(cfg, `"tcp_lookahead"`)}
	}
	const sniff = `[{"action":"sniff","timeout":"1s"}]`
	both, none := [2]bool{true, true}, [2]bool{false, false}

	for _, v := range []string{"1.14.99-lx.99", "1.15.0-lx.9"} {
		if got := keys(build(v, sniff)); got != none {
			t.Errorf("no thresholds, core %q: keys %v", v, got)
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

	// Строки sniff, граница и no_drop. Пометки: S — sniff с ключом, B —
	// граница, N — отказ с no_drop, r — прочий отказ, o — остальное.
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
				if r["timeout"] != "1s" {
					t.Errorf("boundary differs from the first sniff: %v", r)
				}
				b.WriteString("B")
			case r["action"] == "reject" && r["no_drop"] == true:
				b.WriteString("N")
			case r["action"] == "reject":
				b.WriteString("r")
			default:
				b.WriteString("o")
			}
		}
		return b.String()
	}
	const (
		s     = `{"action":"sniff","timeout":"1s"},`
		named = `{"domain_suffix":["example.com"],"outbound":"direct-out"},`
	)
	for rules, want := range map[string]string{
		s + `{"inbound":["wg"],"action":"reject"}`:                                                                            "Sr",
		s + named + `{"port":[25],"action":"reject"}`:                                                                         "Sor",
		s + named + `{"network":["tcp","udp"],"action":"reject"}`:                                                             "SoBN",
		s + named + `{"ip_cidr":["0.0.0.0/0","::/0"],"action":"reject"}`:                                                      "SoBN",
		s + named + `{"ip_version":4,"action":"reject"}`:                                                                      "SoN",
		s + `{"ip_version":6,"action":"reject"}`:                                                                              "SN",
		s + `{"domain_suffix":["example.com"],"invert":true,"action":"reject"}`:                                               "SBr",
		s + named + `{"network":["udp"],"port":[443],"action":"reject"}`:                                                      "SoN",
		s + named + `{"network":["udp"],"port":[443],"action":"reject","method":"drop"}`:                                      "Sor",
		s + `{"domain_suffix":["ads.example"],"action":"reject"}`:                                                             "Sr",
		s + `{"type":"logical","mode":"or","rules":[{"domain":["a.example"],"invert":true},{"port":[25]}],"action":"reject"}`: "SBr",
		named + `{"network":["tcp"],"action":"reject"}`:                                                                       "oN",
	} {
		if got := shape(`[` + rules + `]`); got != want {
			t.Errorf("%s\n got %s, want %s", rules, got, want)
		}
	}
}
