package core

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"singbox-launcher/core/state"
)

// TestRealCoreRejectedNode — a WARP server without a key, written by hand, costs the
// config one server on every core: the words of the refusal differ, the safety net
// knows both. REAL_CORE_PREVIOUS — the core machines may stay on, next to the pinned one.
func TestRealCoreRejectedNode(t *testing.T) {
	requireRealCoreTest(t)
	versions := []string{""}
	if v := os.Getenv("REAL_CORE_PREVIOUS"); v != "" {
		versions = append(versions, v)
	}
	for _, version := range versions {
		name := version
		if name == "" {
			name = "pinned"
		}
		t.Run(name, func(t *testing.T) {
			captureLauncherLog(t)
			l := newRealCoreLauncher(t)
			installRealCore(t, l.ac, version)
			s := state.New()
			for _, n := range []struct{ tag, body string }{
				{"good", `{"type":"http","server":"127.0.0.1","server_port":9}`},
				{"warp]: by hand", `{"type":"masque","server":"162.159.198.2","server_port":443,"profile":"cloudflare","ip":"172.16.0.2/32"}`},
				{"good too", `{"type":"http","server":"127.0.0.1","server_port":10}`},
			} {
				src := state.NewServerSource(n.tag, json.RawMessage(n.body))
				src.ID, src.Label = state.MakeULID(), n.tag
				s.Sources = append(s.Sources, src)
			}
			s.Directions = realCoreDirections()
			if err := s.Save(l.statePath); err != nil {
				t.Fatal(err)
			}
			if err := l.ac.RebuildConfigIfDirty(true); err != nil {
				t.Fatalf("build: %v", err)
			}
			config, err := os.ReadFile(l.configPath)
			if err != nil {
				t.Fatal(err)
			}
			for tag, want := range map[string]bool{`"good"`: true, `"good too"`: true, `"warp]: by hand"`: false} {
				if strings.Contains(string(config), tag) != want {
					t.Errorf("%s in the config: %v, want %v", tag, !want, want)
				}
			}
			saved, err := state.Load(l.statePath)
			if err != nil {
				t.Fatal(err)
			}
			for _, src := range saved.Sources {
				if bad := strings.HasPrefix(src.Tag, "warp"); src.Enabled == bad {
					t.Errorf("%s: enabled %v", src.Tag, src.Enabled)
				} else if bad && (len(src.Warnings) == 0 || src.Warnings[0].Code != "core_rejected" || !strings.Contains(src.Warnings[0].Params["reason"], "private_key")) {
					t.Errorf("%s: no reason of the core: %+v", src.Tag, src.Warnings)
				}
			}
		})
	}
}
