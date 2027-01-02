//go:build windows && !386

package core

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/lxdclient"
)

// TestRealCoreWindowsService — the service on a clean Windows by the button of the
// launcher: installed with the previous core and paired, moved to the pinned core
// with the VPN on, installed over itself, and installed where another account made
// the data folder before. Needs rights of an administrator without a question and
// REAL_CORE_SERVICE; installs a system service.
func TestRealCoreWindowsService(t *testing.T) {
	requireRealCoreTest(t)
	if os.Getenv("REAL_CORE_SERVICE") == "" {
		t.Skip("REAL_CORE_SERVICE is not set")
	}
	previous := previousRealCore(t)
	captureLauncherLog(t)
	ac := newRealCoreLauncher(t).ac
	run := func(command string) string {
		t.Helper()
		out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", command).CombinedOutput()
		if err != nil {
			t.Fatalf("%s\n%v\n%s", command, err, out)
		}
		return string(out)
	}
	root := filepath.Join(os.Getenv("ProgramData"), "sing-box-lxd")
	if _, err := os.Stat(root); err == nil {
		t.Fatalf("%s is there already: not a clean machine", root)
	}
	t.Cleanup(func() { t.Logf("removed: %+v", ac.DaemonUninstallService(false, true)) })

	client := func() *lxdclient.Client {
		t.Helper()
		cfg, err := DaemonConfigFromSettings(ac)
		if err != nil {
			t.Fatal(err)
		}
		return lxdclient.New(cfg)
	}
	install := func(when, version string) DaemonRunResult {
		t.Helper()
		r := ac.DaemonInstallOrUpdate()
		if r.Err != nil || !r.Exited || r.ExitCode != 0 || !r.Paired {
			t.Fatalf("%s: %+v", when, r)
		}
		var info lxdclient.InfoData
		waitRealCore(t, when+": the service answers", 40*time.Second, func() bool {
			var err error
			info, err = client().Info()
			return err == nil
		})
		if info.Version != version {
			t.Fatalf("%s: the service runs %s, want %s", when, info.Version, version)
		}
		return r
	}
	site, mixed := startNamedSite(t, "a page"), freeRealCorePort(t)
	config, _ := json.Marshal(map[string]any{
		"inbounds":  []any{map[string]any{"type": "mixed", "tag": "in", "listen": "127.0.0.1", "listen_port": mixed}},
		"outbounds": []any{map[string]any{"type": "direct", "tag": "direct"}},
	})
	goes := func(when string) string {
		t.Helper()
		waitRealCore(t, when+": the traffic goes", 40*time.Second, func() bool {
			return siteThrough(mixed, "127.0.0.1:"+itoaPort(site)) == "a page"
		})
		st, err := client().Status()
		if err != nil || st.Status != "started" {
			t.Fatalf("%s: %+v, %v", when, st, err)
		}
		return st.ActiveSHA
	}
	lxd := func(args string) string {
		t.Helper()
		out := run("& '" + ac.FileService.SingboxPath + "' lxd " + args + " 2>&1 | Out-String; if ($LASTEXITCODE -ne 0) { exit 1 }")
		t.Logf("lxd %s\n%s", args, out)
		return out
	}
	secret := func() string { return run("Get-Content '" + root + `\state\daemon.json' -Raw`) }

	installRealCore(t, ac, previous)
	install("the first install", previous)
	if _, err := client().Apply(config); err != nil {
		t.Fatal(err)
	}
	active, kept := goes("on the previous core"), secret()
	clients := len(strings.Split(strings.TrimSpace(lxd("client list")), "\n"))

	installRealCore(t, ac, constants.RequiredCoreVersion)
	for _, when := range []string{"the move to the pinned core", "the install over itself"} {
		r := install(when, constants.RequiredCoreVersion)
		if now := goes(when); now != active {
			t.Errorf("%s: another config runs: %s, was %s", when, now, active)
		}
		if secret() != kept {
			t.Errorf("%s: daemon.json changed", when)
		}
		if got := len(strings.Split(strings.TrimSpace(lxd("client list")), "\n")); got != clients {
			t.Errorf("%s: %d lines of clients, was %d", when, got, clients)
		}
		for _, w := range r.Warnings {
			if w.Code == daemonWarnStateDirMoved {
				t.Errorf("%s: its own folder is moved aside: %s", when, w.Text)
			}
		}
	}
	// The folder of another account, made before the service.
	if r := ac.DaemonUninstallService(false, true); r.Err != nil || r.ExitCode != 0 {
		t.Fatalf("uninstall: %+v", r)
	}
	for _, left := range []string{root, filepath.Dir(daemonServiceCorePath())} {
		if _, err := os.Stat(left); err == nil {
			t.Errorf("%s is left after the removal of the service with its data", left)
		}
	}
	run("New-LocalUser other -NoPassword | Out-Null; New-Item '" + root + `\state' -ItemType Directory -Force | Out-Null; ` +
		"Set-Content '" + root + `\state\clients.json' '[{"name":"other","fingerprint":"00"}]'; icacls '` + root + "' /setowner other /T | Out-Null")
	r := install("the folder of another account", constants.RequiredCoreVersion)
	said := ""
	for _, w := range r.Warnings {
		if w.Code == daemonWarnStateDirMoved {
			said = w.DisplayText()
		}
	}
	t.Logf("the launcher says: %q", said)
	if !strings.Contains(said, root+".foreign-") || strings.Contains(said, "WARN") {
		t.Errorf("the folder moved aside is not named in the words of the launcher: %q, %+v", said, r.Warnings)
	}
	if _, err := client().Apply(config); err != nil {
		t.Fatal(err)
	}
	goes("after the folder was moved aside")
	if strings.Contains(lxd("client list"), "other") {
		t.Error("the client of another account is trusted")
	}
}

func itoaPort(port int) string { raw, _ := json.Marshal(port); return string(raw) }

// TestRealCoreWindowsServiceFeature — the service does not turn on the SSH server
// of a config until the administrator allows it: neither with the config it had
// before the update, nor with one the launcher sends. The VPN works, and the
// launcher does not take the words of the service for a failure.
func TestRealCoreWindowsServiceFeature(t *testing.T) {
	requireRealCoreTest(t)
	if os.Getenv("REAL_CORE_SERVICE") == "" {
		t.Skip("REAL_CORE_SERVICE is not set")
	}
	previous := previousRealCore(t)
	captureLauncherLog(t)
	ac := newRealCoreLauncher(t).ac
	root := filepath.Join(os.Getenv("ProgramData"), "sing-box-lxd")
	t.Cleanup(func() { ac.DaemonUninstallService(false, true) })
	client := func() *lxdclient.Client {
		t.Helper()
		cfg, err := DaemonConfigFromSettings(ac)
		if err != nil {
			t.Fatal(err)
		}
		return lxdclient.New(cfg)
	}
	const refused = "tailscale.ssh_server"
	log := func() string {
		raw, _ := os.ReadFile(filepath.Join(root, "logs", "lxd.log"))
		return string(raw)
	}
	site, mixed := startNamedSite(t, "a page"), freeRealCorePort(t)
	config, _ := json.Marshal(map[string]any{
		"log": map[string]any{"level": "warn"},
		"endpoints": []any{map[string]any{"type": "tailscale", "tag": "ts", "control_url": "http://127.0.0.1:9", "hostname": "x",
			"ssh_server": map[string]any{"enabled": true}}},
		"inbounds":  []any{map[string]any{"type": "mixed", "tag": "in", "listen": "127.0.0.1", "listen_port": mixed}},
		"outbounds": []any{map[string]any{"type": "direct", "tag": "direct"}},
		"route":     map[string]any{"final": "direct"},
	})
	install := func(version string) {
		t.Helper()
		if r := ac.DaemonInstallOrUpdate(); r.Err != nil || r.ExitCode != 0 || !r.Paired {
			t.Fatalf("%s: %+v", version, r)
		}
		waitRealCore(t, version+": the service answers", 40*time.Second, func() bool {
			info, err := client().Info()
			return err == nil && info.Version == version
		})
	}
	goes := func(when string) string {
		t.Helper()
		waitRealCore(t, when+": the traffic goes", 40*time.Second, func() bool { return siteThrough(mixed, "127.0.0.1:"+itoaPort(site)) == "a page" })
		st, err := client().Status()
		if err != nil || st.Status != "started" {
			t.Fatalf("%s: %+v, %v", when, st, err)
		}
		return st.ActiveSHA
	}
	apply := func(when string) string {
		t.Helper()
		code, body, _, err := client().Do("POST", "/admin/apply", config, "application/json")
		var answer struct {
			Applied bool
			Warning string
		}
		if err != nil || code != 200 || json.Unmarshal(body, &answer) != nil || !answer.Applied {
			t.Fatalf("%s: %d %s, %v", when, code, body, err)
		}
		if _, err := client().Apply(config); err != nil {
			t.Fatalf("%s: the launcher takes the answer for a failure: %v", when, err)
		}
		t.Logf("%s: warning %q", when, answer.Warning)
		return answer.Warning
	}

	installRealCore(t, ac, previous)
	install(previous)
	apply("the previous core")
	active := goes("the previous core")

	installRealCore(t, ac, constants.RequiredCoreVersion)
	before := len(log())
	install(constants.RequiredCoreVersion)
	if now := goes("the service has started with the old config"); now != active {
		t.Errorf("another config runs: %s, was %s", now, active)
	}
	if since := log(); len(since) < before || !strings.Contains(since[before:], refused) {
		t.Errorf("the log does not say the SSH server is off:\n%s", since)
	}
	if !strings.Contains(apply("not allowed"), refused) || goes("not allowed") != active {
		t.Error("no words about the SSH server, or another config runs")
	}
	for _, args := range [][]string{{"feature", "list"}, {"feature", "allow", refused}, {"feature", "list"}} {
		out, err := exec.Command(ac.FileService.SingboxPath, append([]string{"lxd"}, args...)...).CombinedOutput()
		t.Logf("lxd %v: %v\n%s", args, err, out)
		if err != nil {
			t.Fatal(err)
		}
	}
	if r := ac.DaemonRestartService(); r.Err != nil || r.ExitCode != 0 {
		t.Fatalf("restart: %+v", r)
	}
	goes("allowed, after the restart")
	if w := apply("allowed"); strings.Contains(w, refused) {
		t.Errorf("still refused: %s", w)
	}
}
