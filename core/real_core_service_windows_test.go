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
	if err := client().Apply(config); err != nil {
		t.Fatal(err)
	}
	active, kept := goes("on the previous core"), secret()
	clients := len(strings.Split(strings.TrimSpace(lxd("client list")), "\n"))

	installRealCore(t, ac, "")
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
	if err := client().Apply(config); err != nil {
		t.Fatal(err)
	}
	goes("after the folder was moved aside")
	if strings.Contains(lxd("client list"), "other") {
		t.Error("the client of another account is trusted")
	}
}

func itoaPort(port int) string { raw, _ := json.Marshal(port); return string(raw) }
