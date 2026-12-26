package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"singbox-launcher/core/build"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/lxdclient"
	"singbox-launcher/internal/platform"
)

// TestRealCoreMachineUpdate — a paired machine moves from the previous core to the
// pinned one, both ways the Service window has: the commands Upload, Check and Swap
// over ssh, and the update command of the daemon. The machine is this Linux runner:
// systemd, sudo without a password and an ssh server for the current user.
// REAL_CORE_MACHINE is its ssh target; the test installs a system service.
func TestRealCoreMachineUpdate(t *testing.T) {
	requireRealCoreTest(t)
	target := os.Getenv("REAL_CORE_MACHINE")
	if target == "" {
		t.Skip("REAL_CORE_MACHINE is not set")
	}
	previous := previousRealCore(t)
	captureLauncherLog(t)
	ssh, err := services.ParseSSHTarget(target)
	if err != nil {
		t.Fatal(err)
	}
	local := func(command string) string {
		t.Helper()
		out, err := exec.Command("bash", "-c", command).CombinedOutput()
		if err != nil {
			t.Fatalf("%s\n%v\n%s", command, err, out)
		}
		return string(out)
	}
	l := newRealCoreLauncher(t)
	ac := l.ac
	dataDir := ac.FileService.Layout.Data
	packed := runtime.GOARCH == "arm64" // routers of this platform carry the packed core
	fetch := func(version string) string {
		t.Helper()
		progress := make(chan DownloadProgress, 100)
		go func() {
			for range progress {
			}
		}()
		got, err := ac.DownloadCoreForTarget(t.Context(), version, "linux", runtime.GOARCH, "linux-"+runtime.GOARCH, packed, progress)
		if err != nil || !got.SumsVerified || got.Packed != packed {
			t.Fatalf("download %s: %+v, %v", version, got, err)
		}
		t.Logf("%s for the machine, checksum matches", got.Asset)
		return got.Path
	}

	// The machine as the user set it up: the previous core and the service files
	// the launcher offers.
	place := ServicePlatform{GOOS: "linux", GOARCH: runtime.GOARCH, Init: ServiceInitSystemd}
	paths := DefaultServicePaths(place)
	recipes := func(running, uploaded string) ServiceRecipes {
		return BuildServiceRecipes(ServiceRecipeInput{Platform: place, Paths: paths, SSH: ssh, Running: running, Uploaded: uploaded, LocalGOOS: "linux"})
	}
	step := func(r ServiceRecipes, id string) string {
		t.Helper()
		st, ok := r.Steps[id]
		if !ok || st.Placeholder {
			t.Fatalf("no command for the step %s: %+v", id, st)
		}
		command := st.Command
		if !st.RunsLocally {
			command = WrapSSH(ssh, st.Command, false)
		}
		out := local(command)
		t.Logf("$ %s\n%s", command, out)
		return out
	}
	port := freeRealCorePort(t)
	commands, ok := CommandsRecipe(place, paths)
	if !ok {
		t.Fatal("no commands for systemd")
	}
	daemonJSON := fmt.Sprintf(`{"api": {"listen": "127.0.0.1:%d", "tls": true, "secret": "test-secret"}, %s}`, port, commands)
	setup := recipes(previous, "")
	files := t.TempDir()
	for name, text := range map[string]string{"daemon.json": daemonJSON, "unit": setup.ScratchScript} {
		if err := os.WriteFile(filepath.Join(files, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	state := paths.StateDir.Value
	oldCore := fetch(previous)
	local("sudo install -m 755 " + oldCore + " " + paths.Executable.Value + " && sudo mkdir -p -m 700 " + state +
		" && sudo install -m 600 " + files + "/daemon.json " + state + "/daemon.json && sudo install -m 644 " + files + "/unit " + setup.ScratchPath)
	step(setup, ServiceStepScratchEnable)
	t.Cleanup(func() {
		if t.Failed() {
			out, _ := exec.Command("bash", "-c", "sudo journalctl -u "+ServiceName+" --no-pager | tail -100; sudo tail -n 200 "+paths.LogPath.Value).CombinedOutput()
			t.Logf("daemon log:\n%s", out)
		}
		step(recipes(previous, ""), ServiceStepRemoveService)
	})

	// Pairing by the invite.
	paths.Listen = ServicePath{Value: fmt.Sprintf("127.0.0.1:%d", port)}
	time.Sleep(3 * time.Second)
	invite := ""
	for _, line := range strings.Split(step(recipes(previous, ""), ServiceStepClientAdd), "\n") {
		if _, err := lxdclient.ParseInvite(line); err == nil {
			invite = strings.TrimSpace(line)
		}
	}
	registry := services.NewRemoteRegistry(dataDir)
	machine, err := registry.Pair(invite, "test machine", "")
	if err != nil {
		t.Fatalf("pair: %v", err)
	}
	id := machine.ID
	health := registry.Health(id)
	if health.Err != "" || health.Version != previous || health.InitSystem != "systemd" || health.StateDir != state {
		t.Fatalf("the machine before the update: %+v", health)
	}

	// A config of the launcher for this machine, with a rule set of its store.
	mixed := freeRealCorePort(t)
	s, info := realCoreRunState(t, mixed, 0)
	s.Target, s.TargetPlatform, s.TargetArch = constants.ConfigTargetRemote, "linux", runtime.GOARCH
	s.RefreshParserConfig()
	snap, _, err := buildSnapshotFromState(s, ac.FileService.Layout, nil, l.td)
	if err != nil {
		t.Fatal(err)
	}
	built, err := build.Build(stateBuildInputs(s, snap, l.td, dataDir))
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(built.ConfigJSON, &cfg); err != nil {
		t.Fatal(err)
	}
	machine, _, _ = registry.Get(id)
	const setName = "test-set.srs"
	route := cfg["route"].(map[string]any)
	sets, _ := route["rule_set"].([]any)
	route["rule_set"] = append(sets, map[string]any{"type": "local", "tag": "test-set", "format": "binary", "path": machine.ResourceDir() + "/" + setName})
	rules, _ := route["rules"].([]any)
	route["rules"] = append(rules, map[string]any{"rule_set": "test-set", "outbound": "direct-out"})
	config, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	setsDir := platform.GetRuleSetsDirFor(dataDir, constants.ConfigTargetRemote, id)
	if err := os.MkdirAll(setsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(files, "set.json")
	if err := os.WriteFile(source, []byte(`{"version": 3, "rules": [{"domain": ["set.example"]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	local(oldCore + " rule-set compile --output " + filepath.Join(setsDir, setName) + " " + source)
	deployed, err := registry.Deploy(id, config)
	if err != nil || deployed.ResourcesUploaded != 1 {
		t.Fatalf("deploy: %+v, %v", deployed, err)
	}

	transport, err := registry.Transport(id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = transport.Close() }()
	// The same connection of the launcher sees the machine, its nodes, and leads the
	// traffic of the machine where it says.
	works := func(when, version string) {
		t.Helper()
		var h services.RemoteHealth
		waitRealCore(t, when+": the machine runs "+version, 60*time.Second, func() bool {
			h = registry.HealthWithin(id, 5*time.Second)
			return h.Err == "" && h.Version == version && h.CoreStatus == "started"
		})
		if h.ActiveSHA != deployed.ConfigSHA || h.StateDir != state || h.Service == nil || !*h.Service || len(h.PathProblems) != 0 {
			t.Fatalf("%s: %+v", when, h)
		}
		transport.Reconnect(false)
		transport.WaitReady(20 * time.Second)
		groups, err := transport.Groups()
		if err != nil || !strings.Contains(strings.Join(groups, " "), "proxy-out") {
			t.Fatalf("%s: groups %v, %v", when, groups, err)
		}
		for _, name := range []string{"a", "b"} {
			if err := transport.SwitchProxy("proxy-out", "node-"+name); err != nil {
				t.Fatalf("%s: switch: %v", when, err)
			}
			list, now, err := transport.GroupProxies("proxy-out")
			if err != nil || now != "node-"+name || len(list) < 2+len(info.offline) {
				t.Fatalf("%s: proxy-out is on %q with %d nodes, %v", when, now, len(list), err)
			}
			if got, err := askThroughProxy(mixed, 15*time.Second); err != nil || got != "exit-"+name {
				t.Fatalf("%s: on node-%s the request went to %q, %v", when, name, got, err)
			}
		}
		if out := local("systemctl is-enabled " + ServiceName + "; systemctl is-active " + ServiceName); out != "enabled\nactive\n" {
			t.Errorf("%s: service %q", when, out)
		}
		if out := local("sudo cat " + state + "/daemon.json"); !bytes.Equal([]byte(out), []byte(daemonJSON)) {
			t.Errorf("%s: daemon.json changed:\n%s", when, out)
		}
		if out := local("sudo cat " + setup.ScratchPath); out != setup.ScratchScript {
			t.Errorf("%s: the unit changed:\n%s", when, out)
		}
		t.Logf("%s: %s, core %s, config and service in place, the launcher switches nodes", when, h.Version, h.CoreStatus)
	}
	works("before the update", previous)
	machine, _, _ = registry.Get(id)
	if machine.Passport == nil || machine.Passport.Packed != packed {
		t.Errorf("packed in the passport: %+v, want %v", machine.Passport, packed)
	}
	paths = MergeServicePaths(RemoteServicePassport(machine), DefaultServicePaths(place))

	// 1. Upload, Check, Swap.
	swap := recipes(previous, fetch(constants.RequiredCoreVersion))
	step(swap, ServiceStepCoreUpload)
	if out := step(swap, ServiceStepCoreCheck); !strings.HasSuffix(strings.TrimSpace(out), "OK") {
		t.Fatalf("check on the machine: %s", out)
	}
	step(swap, ServiceStepCoreSwap)
	// The config on the machine is written for the previous line: Deploy writes it
	// for the core that answers now.
	redeploy := func(when, version string) {
		t.Helper()
		if !swap.OtherLine {
			return
		}
		waitRealCore(t, when+": the daemon answers", 60*time.Second, func() bool {
			h := registry.HealthWithin(id, 5*time.Second)
			return h.Err == "" && h.Version == version
		})
		h := registry.HealthWithin(id, 5*time.Second)
		t.Logf("%s, before Deploy: core %s, %s", when, h.CoreStatus, h.LastError)
		if deployed, err = registry.Deploy(id, config); err != nil {
			t.Fatalf("%s: deploy: %v", when, err)
		}
	}
	redeploy("after Swap", constants.RequiredCoreVersion)
	works("after Swap", constants.RequiredCoreVersion)
	// The window builds the command when the machine already names the new version.
	step(recipes(constants.RequiredCoreVersion, ""), ServiceStepCoreRollback)
	redeploy("after Roll back", previous)
	works("after Roll back", previous)

	// 2. The Update button: the command of the daemon. It takes the last stable
	// release, so the versions agree only while the pinned core is that release.
	command := func(name string) lxdclient.Command {
		t.Helper()
		if _, err := registry.RunCommand(id, name); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var c lxdclient.Command
		waitRealCore(t, name+" has ended", 5*time.Minute, func() bool {
			var err error
			c, err = registry.Command(id, name)
			return err == nil && c.State != lxdclient.CommandRunning
		})
		t.Logf("%s: %s\n%s", name, c.State, c.Log)
		if c.State != lxdclient.CommandDone || c.ExitCode == nil || *c.ExitCode != 0 {
			t.Fatalf("%s: %+v", name, c)
		}
		return c
	}
	updated := constants.RequiredCoreVersion
	if !SelfUpdateReachesRequired() {
		updated = previous // a pre-release is not offered: the machine stays
	}
	if c := command("check-update"); !strings.Contains(c.Log, updated) || strings.Contains(c.Log, constants.RequiredCoreVersion) != (updated == constants.RequiredCoreVersion) {
		t.Errorf("check-update offers something else than %s", updated)
	}
	command("update")
	works("after Update", updated)
	machine, _, _ = registry.Get(id)
	if machine.Passport == nil || machine.Passport.Packed != packed {
		t.Errorf("packed after the update: %+v, want %v", machine.Passport, packed)
	}
}
