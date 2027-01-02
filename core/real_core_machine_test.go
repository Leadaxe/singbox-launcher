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
//
// REAL_CORE_MACHINE_ROUTER is the platform of an OpenWrt machine (GOARCH) that
// shares the network of this runner: procd, root over ssh, any of the platforms the
// core is built for; the runner starts its binaries through qemu.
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
	arch, router := runtime.GOARCH, os.Getenv("REAL_CORE_MACHINE_ROUTER")
	patience := time.Duration(1)
	if router != "" {
		arch, patience = router, 6 // the core of another platform is slow in qemu
	}
	packed := arch == "arm64" // routers of this platform carry the packed core
	fetch := func(version string) string {
		t.Helper()
		progress := make(chan DownloadProgress, 100)
		go func() {
			for range progress {
			}
		}()
		got, err := ac.DownloadCoreForTarget(t.Context(), version, "linux", arch, strings.TrimSuffix(SingboxAssetSuffixFor("linux", arch), ".tar.gz"), packed, progress)
		if err != nil || !got.SumsVerified || got.Packed != packed {
			t.Fatalf("download %s: %+v, %v", version, got, err)
		}
		t.Logf("%s for the machine, checksum matches", got.Asset)
		return got.Path
	}

	// The machine as the user set it up: the previous core and the service files
	// the launcher offers.
	place := ServicePlatform{GOOS: "linux", GOARCH: arch, Init: ServiceInitSystemd}
	if router != "" {
		place.Init = ServiceInitProcd
	}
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
	// remote runs a command as root on the machine; put writes a file there.
	remote := func(command string) string {
		t.Helper()
		if router != "" {
			return local(WrapSSH(ssh, command, false))
		}
		return local("sudo sh -c " + singleQuote(command))
	}
	put := func(from, to, mode string) {
		t.Helper()
		if router != "" {
			local(WrapSSH(ssh, "cat > "+to+" && chmod "+mode+" "+to, false) + " < " + from)
			return
		}
		local("sudo install -m " + mode + " " + from + " " + to)
	}
	unitMode := "644"
	if router != "" {
		unitMode = "755"
	}
	remote("mkdir -p -m 700 " + state)
	put(oldCore, paths.Executable.Value, "755")
	put(files+"/daemon.json", state+"/daemon.json", "600")
	put(files+"/unit", setup.ScratchPath, unitMode)
	step(setup, ServiceStepScratchEnable)
	t.Cleanup(func() {
		if t.Failed() {
			show := "sudo journalctl -u " + ServiceName + " --no-pager | tail -100; sudo tail -n 200 " + paths.LogPath.Value
			if router != "" {
				show = WrapSSH(ssh, "logread | tail -100; tail -n 200 "+paths.LogPath.Value+"; ls -l /root "+state, false)
			}
			out, _ := exec.Command("bash", "-c", show).CombinedOutput()
			t.Logf("daemon log:\n%s", out)
		}
		step(recipes(previous, ""), ServiceStepRemoveService)
	})

	// Pairing by the invite.
	paths.Listen = ServicePath{Value: fmt.Sprintf("127.0.0.1:%d", port)}
	time.Sleep(3 * patience * time.Second)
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
	if health.Err != "" || health.Version != previous || health.InitSystem != string(place.Init) || health.StateDir != state {
		t.Fatalf("the machine before the update: %+v", health)
	}

	// A config of the launcher for this machine, with a rule set of its store.
	mixed := freeRealCorePort(t)
	s, info := realCoreRunState(t, mixed, 0)
	s.Target, s.TargetPlatform, s.TargetArch = constants.ConfigTargetRemote, "linux", arch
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
	compiler := fetchRunnerCore(t, ac, previous)
	local(compiler + " rule-set compile --output " + filepath.Join(setsDir, setName) + " " + source)
	var steps []string
	services.WatchDeploys(func(_ string, p *services.DeployProgress) {
		if p != nil {
			steps = append(steps, fmt.Sprintf("%s %d/%d", p.Stage, p.Done, p.Total))
			return
		}
		steps = append(steps, "end")
	})
	deployed, err := registry.Deploy(id, config)
	services.WatchDeploys(nil)
	if got := strings.Join(steps, ", "); got != "rule_sets 0/0, send 1/1, apply 0/0, end" {
		t.Errorf("steps of the deploy: %s", got)
	}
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
		waitRealCore(t, when+": the machine runs "+version, 60*patience*time.Second, func() bool {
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
		running, want := "systemctl is-enabled "+ServiceName+"; systemctl is-active "+ServiceName, "enabled\nactive\n"
		if router != "" {
			running, want = "/etc/init.d/"+ServiceName+" enabled && echo enabled; /etc/init.d/"+ServiceName+" status", "enabled\nrunning\n"
		}
		if out := remote(running); out != want {
			t.Errorf("%s: service %q", when, out)
		}
		if _, fresh := parseNewLine(version); strings.Contains(remote("cat "+state+"/last_good.json"), `"masque-client"`) != fresh {
			t.Errorf("%s: the machine has a config in the form of another core", when)
		}
		if out := remote("cat " + state + "/daemon.json"); !bytes.Equal([]byte(out), []byte(daemonJSON)) {
			t.Errorf("%s: daemon.json changed:\n%s", when, out)
		}
		if out := remote("cat " + setup.ScratchPath); out != setup.ScratchScript {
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
	works("after Swap", constants.RequiredCoreVersion)
	// The window builds the command when the machine already names the new version.
	step(recipes(constants.RequiredCoreVersion, ""), ServiceStepCoreRollback)
	works("after Roll back", previous)

	// 2. The Update button: the command of the daemon. It takes the last stable
	// release, so the versions agree only while the pinned core is that release.
	command := func(name string) lxdclient.Command {
		t.Helper()
		if _, err := registry.RunCommand(id, name); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var c lxdclient.Command
		waitRealCore(t, name+" has ended", 5*patience*time.Minute, func() bool {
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
	if c := command("check-update"); !strings.Contains(c.Log, constants.RequiredCoreVersion) {
		t.Errorf("check-update does not offer %s", constants.RequiredCoreVersion)
	}
	command("update")
	works("after Update", constants.RequiredCoreVersion)
	machine, _, _ = registry.Get(id)
	if machine.Passport == nil || machine.Passport.Packed != packed {
		t.Errorf("packed after the update: %+v, want %v", machine.Passport, packed)
	}

	// 3. A core of the next line put by hand: the machine has the config of the old
	// one until Deploy, which writes it for the core that answers. And back.
	for _, version := range []string{constants.PreviewCoreVersion, constants.RequiredCoreVersion} {
		put(fetch(version), "/tmp/by-hand", "755")
		remote("mv /tmp/by-hand " + paths.Executable.Value)
		step(recipes(version, ""), ServiceStepRestart)
		waitRealCore(t, "by hand: the daemon answers", 60*patience*time.Second, func() bool {
			h := registry.HealthWithin(id, 5*time.Second)
			return h.Err == "" && h.Version == version
		})
		h := registry.HealthWithin(id, 5*time.Second)
		t.Logf("%s by hand, before Deploy: core %s, %s", version, h.CoreStatus, h.LastError)
		if deployed, err = registry.Deploy(id, config); err != nil {
			t.Fatalf("%s by hand: deploy: %v", version, err)
		}
		works("by hand", version)
	}
	if router != "" {
		return
	}
	// The service turns a setting off and says so; the command of the launcher allows it.
	var root map[string]interface{}
	if err := json.Unmarshal(config, &root); err != nil {
		t.Fatal(err)
	}
	endpoints, _ := root["endpoints"].([]interface{})
	root["endpoints"] = append(endpoints, map[string]interface{}{
		"type": "tailscale", "tag": "ts [home]", "control_url": "http://127.0.0.1:1", "ssh_server": true,
	})
	withSSH, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	res, err := registry.Deploy(id, withSSH)
	if err != nil || len(res.Refused) != 1 || res.Refused[0] != (lxdclient.RefusedSetting{Node: "ts [home]", Name: "tailscale.ssh_server"}) {
		t.Fatalf("the service turned off: %+v, %v", res.Refused, err)
	}
	if err := registry.SetSSH(id, target); err != nil { // not root: the command needs sudo
		t.Fatal(err)
	}
	machine, _, _ = registry.Get(id)
	allow := AllowSettingsOnMachine(machine, place, res.Refused)
	t.Logf("%s\n%s", allow, local(allow))
	waitRealCore(t, "after the command of the launcher: the core is up", 60*time.Second, func() bool {
		h := registry.HealthWithin(id, 5*time.Second)
		return h.Err == "" && h.CoreStatus == "started"
	})
	if res, err = registry.Deploy(id, withSSH); err != nil || len(res.Refused) != 0 {
		t.Errorf("after the command of the launcher: %+v, %v", res.Refused, err)
	}
	local("sudo sing-box lxd feature deny tailscale.ssh_server --state-dir " + state)
	// The command of the release notes, word for word.
	t.Log(local("sudo sing-box lxd feature allow tailscale.ssh_server && sudo systemctl restart sing-box-lxd"))
	waitRealCore(t, "after the command of the notes: the core is up", 60*time.Second, func() bool {
		h := registry.HealthWithin(id, 5*time.Second)
		return h.Err == "" && h.CoreStatus == "started"
	})
	if out := local("sudo sing-box lxd feature list"); !strings.Contains(out, "allowed") {
		t.Errorf("the command of the notes allowed nothing:\n%s", out)
	}
}

// fetchRunnerCore — a core of the platform of this runner.
func fetchRunnerCore(t *testing.T, ac *AppController, version string) string {
	t.Helper()
	progress := make(chan DownloadProgress, 100)
	go func() {
		for range progress {
		}
	}()
	got, err := ac.DownloadCoreForTarget(t.Context(), version, runtime.GOOS, runtime.GOARCH, "", false, progress)
	if err != nil {
		t.Fatal(err)
	}
	return got.Path
}
