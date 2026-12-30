//go:build darwin || (windows && !386)

package core

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	fynetest "fyne.io/fyne/v2/test"

	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/lxdclient"
)

// TestRealCoreService — the VPN through the service of this computer moves from the
// previous core to the pinned one, then to 1.15 by choice and back: the core on
// Local, then Install or update the service; the VPN comes back by itself and every
// server stays on. It installs a system service, so only a runner may do it.
func TestRealCoreService(t *testing.T) {
	requireRealCoreTest(t)
	if os.Getenv("GITHUB_ACTIONS") == "" {
		t.Skip("installs a system service: runs in GitHub Actions only")
	}
	previous := previousRealCore(t)
	captureLauncherLog(t)
	app := fynetest.NewApp()
	t.Cleanup(app.Quit)
	t.Cleanup(func() { returnedToBase.Store(false) })
	l := newRealCoreLauncher(t)
	ac := l.ac
	s, info := realCoreRunState(t, freeRealCorePort(t), freeRealCorePort(t))
	addHandshakeServer(t, s)
	if err := s.Save(l.statePath); err != nil {
		t.Fatal(err)
	}
	var err error
	if ac.APIService, err = services.NewAPIService(l.configPath, ac.RunningState.IsRunning, nil, nil); err != nil {
		t.Fatal(err)
	}
	ac.StateService.MarkConfigStale()

	admin := func(binary string, args ...string) string {
		t.Helper()
		name := binary
		if runtime.GOOS == "darwin" {
			name, args = "sudo", append([]string{"-n", binary}, args...)
		}
		out, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
		return string(out)
	}
	install := func() {
		t.Helper()
		binary, version := ac.serviceInstallSource()
		if err := serviceCoreGate(version); err != nil {
			t.Fatal(err)
		}
		admin(binary, daemonInstallArgs()...)
	}
	works := func(when, version string, start bool) {
		t.Helper()
		client, err := ac.DaemonAdminClient()
		if err != nil {
			t.Fatal(err)
		}
		waitRealCore(t, when+": the service runs "+version, 60*time.Second, func() bool {
			i, err := client.Info()
			if err == nil {
				NoteDaemonPassport(i)
			}
			return err == nil && i.Version == version
		})
		if st, err := client.Status(); err == nil {
			t.Logf("%s, before Start: %+v", when, st)
		}
		if start {
			ac.Backend().StartVPN()
		}
		got := ""
		waitRealCore(t, when+": traffic", 60*time.Second, func() bool {
			got, err = askThroughProxy(info.mixed, 5*time.Second)
			return err == nil && strings.HasPrefix(got, "exit-")
		})
		checkCoreForm(t, l.configPath, version)
		saved, err := state.Load(l.statePath)
		if err != nil {
			t.Fatal(err)
		}
		for _, src := range saved.Sources {
			if !src.Enabled {
				t.Errorf("%s: the server %s is switched off", when, src.Tag)
			}
		}
		t.Logf("%s: core %s, the request went to %s", when, version, got)
	}

	installRealCore(t, ac, previous)
	install()
	t.Cleanup(func() {
		binary := daemonServiceBinaryFor(systemDaemonServiceLayout(), ac.FileService.SingboxPath)
		if runtime.GOOS == "windows" {
			binary = ac.FileService.SingboxPath // the copy cannot remove itself while it runs
		}
		admin(binary, "lxd", "--service=uninstall", "--purge")
	})
	invite := ""
	waitRealCore(t, "an invite of the service", 60*time.Second, func() bool {
		binary := daemonServiceBinaryFor(systemDaemonServiceLayout(), ac.FileService.SingboxPath)
		for _, field := range strings.Fields(admin(binary, "lxd", "client", "add", "--name", "test")) {
			if _, err := lxdclient.ParseInvite(field); err == nil {
				invite = field
			}
		}
		return invite != ""
	})
	waitRealCore(t, "pairing", 60*time.Second, func() bool { return ac.PairDaemonWithInvite(invite, "") == nil })
	backend, err := newDaemonBackend(ac)
	if err != nil {
		t.Fatal(err)
	}
	ac.setBackend(backend)
	t.Cleanup(func() { ac.Backend().Close() })
	works("the previous core", previous, true)

	for _, line := range []CoreLine{CoreLineBase, CoreLinePreview, CoreLineBase} {
		version := CoreVersionOf(line)
		chooseCore(t, ac, line) // the VPN is on
		if got, err := askThroughProxy(info.mixed, 5*time.Second); err != nil {
			t.Errorf("after the choice of %s the VPN must go on: %q, %v", line, got, err)
		}
		if check := ac.daemonServiceFileCheck(); !check.NeedsInstall() {
			t.Errorf("%s: the launcher does not offer to update the service: %+v", line, check)
		}
		install()
		works(version, version, false) // the VPN comes back by itself
		if check := ac.daemonServiceFileCheck(); check.State != DaemonServiceOK || ac.ServiceCoreDiffers(version) {
			t.Errorf("%s: after the update of the service: %+v", line, check)
		}
	}

	// The command of the release notes, word for word.
	shell, command := []string{"bash", "-c"}, "sudo /Library/PrivilegedHelperTools/sing-box-lxd lxd feature allow tailscale.ssh_server && sudo launchctl kickstart -k system/com.leadaxe.sing-box-lxd"
	list := "sudo /Library/PrivilegedHelperTools/sing-box-lxd lxd feature list"
	if runtime.GOOS == "windows" {
		shell = []string{"powershell", "-NoProfile", "-NonInteractive", "-Command"}
		command = `& "$env:ProgramFiles\sing-box-lxd\sing-box-lxd.exe" lxd feature allow tailscale.ssh_server; Restart-Service sing-box-lxd`
		list = `& "$env:ProgramFiles\sing-box-lxd\sing-box-lxd.exe" lxd feature list`
	}
	run := func(text string) string {
		t.Helper()
		out, err := exec.Command(shell[0], append(shell[1:len(shell):len(shell)], text)...).CombinedOutput()
		t.Logf("%s: %v\n%s", text, err, out)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	if out := run(list); strings.Contains(out, "allowed") {
		t.Errorf("allowed before the command")
	}
	run(command)
	works("after the command of the notes", CoreVersionOf(CoreLineBase), false)
	allowed := false
	for _, line := range strings.Split(run(list), "\n") {
		allowed = allowed || strings.HasPrefix(line, "tailscale.ssh_server") && strings.Contains(line, "allowed")
	}
	if !allowed {
		t.Error("the command of the notes allowed nothing")
	}
}
