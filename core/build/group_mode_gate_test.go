package build

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/template"
)

// SPEC 195: группы с режимами ядра lx.40 уходят в config.json как есть для
// lx.40, прежними именами — для удалённой машины на старом ядре; при
// неизвестной версии balancer пишется round_robin (его грузят оба ядра).
func TestBuildConfig_GroupModesFollowTargetCore(t *testing.T) {
	groups := []json.RawMessage{
		json.RawMessage(`{"tag":"hold","type":"urltest","outbounds":["n"],"mode":"fastest","tolerance":false}`),
		json.RawMessage(`{"tag":"pool","type":"urltest","outbounds":["n"],"mode":"balancer","balancer":{"pool":3}}`),
		json.RawMessage(`{"tag":"order","type":"urltest","outbounds":["n"],"mode":"failover"}`),
		json.RawMessage(`{"tag":"fast","type":"urltest","outbounds":["n"],"mode":"fastest","tolerance":50}`),
	}
	type body struct {
		Mode      *string     `json:"mode"`
		Tolerance interface{} `json:"tolerance"`
	}
	str := func(s string) *string { return &s }
	cases := map[string]map[string]body{
		"1.14.4-lx.40": {
			"hold":  {str("fastest"), false},
			"pool":  {str("balancer"), nil},
			"order": {str("failover"), nil},
			"fast":  {str("fastest"), float64(50)},
		},
		"1.14.4-lx.39": {
			"hold":  {str("failover"), nil},
			"pool":  {str("round_robin"), nil},
			"order": {str("failover"), nil},
			"fast":  {nil, float64(50)},
		},
		"": {
			"hold":  {str("fastest"), false},
			"pool":  {str("round_robin"), nil},
			"order": {str("failover"), nil},
			"fast":  {str("fastest"), float64(50)},
		},
	}
	prev := CoreVersionForTarget
	defer func() { CoreVersionForTarget = prev }()
	for version, want := range cases {
		v := version
		CoreVersionForTarget = func(template.TargetSpec) string { return v }
		res, err := BuildConfig(BuildContext{
			Template:   minimalTemplateData(t, `{"outbounds":[]}`),
			Cache:      &ParsedCache{Outbounds: groups},
			ForPreview: true,
		})
		if err != nil {
			t.Fatalf("%q: BuildConfig: %v", v, err)
		}
		var cfg struct {
			Outbounds []map[string]interface{} `json:"outbounds"`
		}
		if err := json.Unmarshal(res.ConfigJSON, &cfg); err != nil {
			t.Fatalf("%q: parse: %v\n%s", v, err, res.ConfigJSON)
		}
		seen := 0
		for _, ob := range cfg.Outbounds {
			tag, _ := ob["tag"].(string)
			w, ok := want[tag]
			if !ok {
				continue
			}
			seen++
			mode, has := ob["mode"].(string)
			if (w.Mode == nil) == has || (has && mode != *w.Mode) {
				t.Errorf("core %q, %s: mode %v, want %v", v, tag, ob["mode"], w.Mode)
			}
			if ob["tolerance"] != w.Tolerance {
				t.Errorf("core %q, %s: tolerance %v, want %v", v, tag, ob["tolerance"], w.Tolerance)
			}
		}
		if seen != len(want) {
			t.Errorf("core %q: %d groups in config, want %d\n%s", v, seen, len(want), res.ConfigJSON)
		}
	}
}
