package build

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/template"
)

// SPEC 215: `go` получает только ядро 1.15+, ядро 1.14 с ним не стартует.
func TestTunStackFollowsCoreVersion(t *testing.T) {
	prev := CoreVersionForTarget
	defer func() { CoreVersionForTarget = prev }()

	raw := `{"inbounds":[{"type":"tun","tag":"tun-in","stack":"@tun_stack"}],"outbounds":[{"type":"direct","tag":"direct-out"}],"route":{"final":"direct-out"}}`
	td := minimalTemplateData(t, raw)
	if err := json.Unmarshal([]byte(`[{"name":"tun_stack","type":"enum","default_value":"system","options":["system","gvisor","mixed"]}]`), &td.Vars); err != nil {
		t.Fatal(err)
	}

	const unset = "<unset>"
	for _, c := range []struct{ core, stored, want string }{
		{"1.15.0-lx.1-rc.5", unset, "go"},
		{"1.15.0-lx.1-rc.5", "gvisor", "go"},
		{"1.15.0-lx.1-rc.5", "mixed", "go"},
		{"1.15.0-lx.1-rc.5", "go", "go"},
		{"1.15.0-lx.1-rc.5", "system", "system"},
		{"1.16.0-lx.1", unset, "go"},
		{"1.14.9-lx.56", unset, "system"},
		{"1.14.9-lx.56", "mixed", "mixed"},
		{"1.14.9-lx.56", "gvisor", "gvisor"},
		{"1.14.9-lx.56", "go", "gvisor"},
		{"", unset, "system"},
		{"", "go", "gvisor"},
	} {
		CoreVersionForTarget = func(template.TargetSpec) string { return c.core }
		vars := map[string]string{}
		if c.stored != unset {
			vars[TunStackVar] = c.stored
		}
		res, err := BuildConfig(BuildContext{Template: td, Vars: vars})
		if err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		var cfg struct {
			Inbounds []struct {
				Stack string `json:"stack"`
			} `json:"inbounds"`
		}
		if err := json.Unmarshal(res.ConfigJSON, &cfg); err != nil || len(cfg.Inbounds) != 1 {
			t.Fatalf("%+v: %v\n%s", c, err, res.ConfigJSON)
		}
		if got := cfg.Inbounds[0].Stack; got != c.want {
			t.Errorf("core %q, stored %q: stack %q, want %q", c.core, c.stored, got, c.want)
		}
		if v, ok := vars[TunStackVar]; ok != (c.stored != unset) || ok && v != c.stored {
			t.Errorf("core %q: state vars changed to %v", c.core, vars)
		}
	}
}
