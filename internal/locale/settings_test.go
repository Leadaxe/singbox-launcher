package locale

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// MarkTemplateInstalled is a thin wrapper over UpdateSettings —
// most of the behavior is covered transitively, but we want explicit
// guarantees for the SPEC 046 invalidation contract: the version is written,
// other fields are not clobbered, and a no-op call is truly cheap.

func readSettings(t *testing.T, binDir string) Settings {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(binDir, "settings.json"))
	if err != nil {
		t.Fatalf("read settings.json: %v", err)
	}
	var s Settings
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("unmarshal settings.json: %v", err)
	}
	return s
}

func TestMarkTemplateInstalled_WritesField(t *testing.T) {
	binDir := t.TempDir()
	if err := MarkTemplateInstalled(binDir, "v0.8.8"); err != nil {
		t.Fatalf("MarkTemplateInstalled: %v", err)
	}
	got := readSettings(t, binDir)
	if got.LastTemplateLauncherVersion != "v0.8.8" {
		t.Fatalf("LastTemplateLauncherVersion = %q, want %q", got.LastTemplateLauncherVersion, "v0.8.8")
	}
}

func TestMarkTemplateInstalled_PreservesOtherFields(t *testing.T) {
	binDir := t.TempDir()
	// Pre-seed with several unrelated settings — the helper must not lose
	// them.
	seed := Settings{
		Lang:                           "ru",
		PingTestURL:                    "https://example.com/ping",
		PingTestAllConcurrency:         8,
		SubscriptionAutoUpdateDisabled: true,
		HideAppFromDock:                true,
	}
	if err := UpdateSettings(binDir, func(s *Settings) { *s = seed }); err != nil {
		t.Fatalf("UpdateSettings seed: %v", err)
	}
	if err := MarkTemplateInstalled(binDir, "v0.8.8"); err != nil {
		t.Fatalf("MarkTemplateInstalled: %v", err)
	}
	got := readSettings(t, binDir)
	if got.Lang != "ru" || got.PingTestURL != "https://example.com/ping" ||
		got.PingTestAllConcurrency != 8 || !got.SubscriptionAutoUpdateDisabled || !got.HideAppFromDock {
		t.Fatalf("MarkTemplateInstalled clobbered unrelated fields: %+v", got)
	}
	if got.LastTemplateLauncherVersion != "v0.8.8" {
		t.Fatalf("LastTemplateLauncherVersion = %q, want %q", got.LastTemplateLauncherVersion, "v0.8.8")
	}
}

func TestMarkTemplateInstalled_NoOpWhenSame(t *testing.T) {
	// When the recorded version already matches, Save should be skipped
	// (mtime-stable, useful for telemetry / fs-watch consumers).
	binDir := t.TempDir()
	if err := MarkTemplateInstalled(binDir, "v0.8.8"); err != nil {
		t.Fatalf("first call: %v", err)
	}
	path := filepath.Join(binDir, "settings.json")
	st1, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat after first write: %v", err)
	}
	// Second call with same version — file should not be rewritten.
	if err := MarkTemplateInstalled(binDir, "v0.8.8"); err != nil {
		t.Fatalf("second call: %v", err)
	}
	st2, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat after second write: %v", err)
	}
	if !st1.ModTime().Equal(st2.ModTime()) {
		t.Fatalf("expected no rewrite on idempotent call (mtime changed: %v vs %v)", st1.ModTime(), st2.ModTime())
	}
}

// Settings survive concurrent writers and a damaged file: parallel updates of
// different fields all land, and a settings.json that doesn't parse is moved to
// settings.json.bad instead of being overwritten with defaults.
func TestUpdateSettings_NoLostEditsNoWipe(t *testing.T) {
	binDir := t.TempDir()
	path := filepath.Join(binDir, "settings.json")

	edits := []func(*Settings){
		func(s *Settings) { s.HWID = "id" },
		func(s *Settings) { s.CoreBackendMode = "daemon" },
		func(s *Settings) { s.DebugAPIToken = "token" },
		func(s *Settings) { s.DaemonSecret = "secret" },
		func(s *Settings) { s.HideAppFromDock = true },
		func(s *Settings) { s.ConfigCoreVersion = "1.2.3" },
		func(s *Settings) { s.PingTestTimeoutMs = 700 },
	}
	const rounds = 30
	var wg sync.WaitGroup
	for _, edit := range edits {
		for i := 0; i < rounds; i++ {
			wg.Add(2)
			go func(edit func(*Settings)) {
				defer wg.Done()
				if err := UpdateSettings(binDir, func(s *Settings) {
					edit(s)
					s.DebugAPIPort++ // counts updates: a lost one shows
				}); err != nil {
					t.Errorf("UpdateSettings: %v", err)
				}
			}(edit)
			go func() {
				defer wg.Done()
				_ = LoadSettings(binDir)
			}()
		}
	}
	wg.Wait()
	want := Settings{Lang: "en", DebugAPIPort: rounds * len(edits)}
	for _, edit := range edits {
		edit(&want)
	}
	if got := readSettings(t, binDir); got != want {
		t.Fatalf("lost edits:\n got %+v\nwant %+v", got, want)
	}

	for _, damaged := range []string{`{"hwid": "first",`, `{"hwid": "second",`} {
		if err := os.WriteFile(path, []byte(damaged), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := LoadSettings(binDir); got != (Settings{Lang: "en"}) {
			t.Fatalf("LoadSettings on a damaged file = %+v, want defaults", got)
		}
		if raw, _ := os.ReadFile(path); string(raw) != damaged {
			t.Fatalf("reading changed the damaged file: %q", raw)
		}
		if err := UpdateSettings(binDir, func(s *Settings) { s.Lang = "ru" }); err != nil {
			t.Fatalf("UpdateSettings over a damaged file: %v", err)
		}
		if raw, _ := os.ReadFile(path + ".bad"); string(raw) != damaged {
			t.Fatalf(".bad = %q, want %q", raw, damaged)
		}
		if got := readSettings(t, binDir); got != (Settings{Lang: "ru"}) {
			t.Fatalf("after update = %+v, want defaults with lang ru", got)
		}
	}

	// The damaged file can't be set aside → it must stay, not be overwritten.
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path + ".bad"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(path+".bad", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := UpdateSettings(binDir, func(s *Settings) { s.Lang = "ru" }); err == nil {
		t.Fatal("UpdateSettings succeeded without keeping the damaged file")
	}
	if raw, _ := os.ReadFile(path); string(raw) != "{" {
		t.Fatalf("damaged file overwritten: %q", raw)
	}
	if left, _ := filepath.Glob(filepath.Join(binDir, "*.tmp")); len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}
}

// What is not damage stays in place: a file with a byte order mark is read, an
// blank one means defaults, one that can't be read is neither moved nor
// overwritten. Leftover temp files of a killed process are removed.
func TestSettings_OnlyDamagedFileIsSetAside(t *testing.T) {
	write := func(t *testing.T, content string) (binDir, path string) {
		t.Helper()
		binDir = t.TempDir()
		path = filepath.Join(binDir, "settings.json")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return binDir, path
	}
	noBad := func(t *testing.T, path string) {
		t.Helper()
		if _, err := os.Stat(path + ".bad"); !os.IsNotExist(err) {
			t.Fatalf(".bad exists: %v", err)
		}
	}

	settingsReset.Store(false)
	binDir, path := write(t, "\xef\xbb\xbf"+`{"lang":"ru","hwid":"id"}`)
	ResetDamagedSettings(binDir)
	if err := UpdateSettings(binDir, func(s *Settings) { s.HideAppFromDock = true }); err != nil {
		t.Fatal(err)
	}
	if got := readSettings(t, binDir); got != (Settings{Lang: "ru", HWID: "id", HideAppFromDock: true}) {
		t.Fatalf("byte order mark: %+v", got)
	}
	noBad(t, path)

	binDir, path = write(t, "\r\n \n")
	stale, fresh := path+".1.tmp", path+".2.tmp"
	for _, p := range []string{stale, fresh} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-settingsTempMaxAge - time.Minute)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	ResetDamagedSettings(binDir)
	if err := UpdateSettings(binDir, func(s *Settings) { s.HWID = "id" }); err != nil {
		t.Fatal(err)
	}
	if got := readSettings(t, binDir); got != (Settings{Lang: "en", HWID: "id"}) {
		t.Fatalf("blank file: %+v", got)
	}
	noBad(t, path)
	if left, _ := filepath.Glob(filepath.Join(binDir, "*.tmp")); len(left) != 1 || left[0] != fresh {
		t.Fatalf("temp files left: %v, want only %s", left, fresh)
	}

	// A folder in place of the file: reading fails on every OS and for root too.
	binDir = t.TempDir()
	path = filepath.Join(binDir, "settings.json")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	ResetDamagedSettings(binDir)
	if err := UpdateSettings(binDir, func(s *Settings) { s.HWID = "id" }); err == nil {
		t.Fatal("UpdateSettings succeeded over an unreadable file")
	}
	noBad(t, path)
	if SettingsWereReset() {
		t.Fatal("SettingsWereReset without a damaged file")
	}

	binDir, path = write(t, "{")
	ResetDamagedSettings(binDir)
	if raw, _ := os.ReadFile(path + ".bad"); string(raw) != "{" || !SettingsWereReset() {
		t.Fatalf("damaged file: .bad = %q, reset = %v", raw, SettingsWereReset())
	}
}
