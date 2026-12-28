package stateedit

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// TestWarpProfileSetting — выбор формата WARP доходит до state.json в трёх
// состояниях, чужому серверу не ставится, а бездействующий назван.
func TestWarpProfileSetting(t *testing.T) {
	prev := build.CoreVersionForTarget
	t.Cleanup(func() { build.CoreVersionForTarget = prev })
	core := "1.15.0-lx.1-rc.15"
	build.CoreVersionForTarget = func(template.TargetSpec) string { return core }

	st := state.New()
	add := func(tag, key, extra string) {
		s := state.NewServerSource(tag, json.RawMessage(`{"type":"wireguard","address":["172.16.0.2/32"],"private_key":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="`+extra+
			`,"peers":[{"address":"162.159.192.1","port":2408,"public_key":"`+key+`","allowed_ips":["0.0.0.0/0"]}]}`))
		s.ID, s.Tag = state.MakeULID(), tag
		st.Sources = append(st.Sources, s)
	}
	const warp = "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo="
	add("warp", warp, "")
	add("headers", warp, `,"s1":20`)
	add("home", "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBA=", "")
	set := func(tag, value string) error {
		_, _, err := PatchServerSettings(st, tag, "", Fields{"warp_profile": json.RawMessage(value)})
		return err
	}
	saved := func() string {
		path := filepath.Join(t.TempDir(), "state.json")
		if err := st.Save(path); err != nil {
			t.Fatal(err)
		}
		got, err := state.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(got.Sources[0].WarpProfile)
		return string(raw)
	}
	for _, value := range []string{"true", "false", "null"} {
		if err := set("warp", value); err != nil {
			t.Fatal(err)
		}
		if got := saved(); got != value {
			t.Errorf("saved %s, want %s", got, value)
		}
	}
	if err := set("home", "true"); err == nil || st.Sources[2].WarpProfile != nil {
		t.Errorf("a server that is not WARP took it: %v", err)
	}
	for _, c := range []struct{ tag, core, want string }{
		{"warp", "1.15.0-lx.1-rc.15", ""},
		{"warp", "1.15.0-lx.1-rc.14", "1.15.0-lx.1-rc.15"},
		{"warp", "", "1.15.0-lx.1-rc.15"},
		{"headers", "1.15.0-lx.1-rc.15", "S1–S4"},
	} {
		if err := set(c.tag, "true"); err != nil {
			t.Fatal(err)
		}
		core = c.core
		if got := WarpProfileWarning(st, c.tag, ""); (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s on %q: %q", c.tag, c.core, got)
		}
	}
	// Импорт: значение файла замещает своё, без поля своё остаётся.
	off := false
	flags := st.Sources[0].NodeRecordFlags
	file := flags
	file.WarpProfile = &off
	flags.MergeTrue(file)
	file.WarpProfile = nil
	flags.MergeTrue(file)
	if flags.WarpProfile == nil || *flags.WarpProfile {
		t.Error("false of the file did not replace true")
	}
}
