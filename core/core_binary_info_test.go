package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"singbox-launcher/core/services"
)

// The installed core is run once per binary, whatever is asked about it and
// however often. That holds for a broken core too: the window asks on every
// update. A core that hangs is given up on after the timeout, and one that
// starts working without its file changing is noticed in the background.
func TestCoreBinaryInfo_OneRunPerBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake core is a shell script")
	}
	dir := t.TempDir()
	runs, healed := filepath.Join(dir, "runs"), filepath.Join(dir, "healed")
	install := func(name, body string) *AppController {
		t.Helper()
		_ = os.Remove(runs)
		path := filepath.Join(dir, name)
		script := "#!/bin/sh\necho run >> '" + runs + "'\n" + body + "\n"
		if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		return &AppController{FileService: &services.FileService{SingboxPath: path}}
	}
	countRuns := func() int {
		raw, _ := os.ReadFile(runs)
		return strings.Count(string(raw), "run")
	}
	const answer = "echo 'sing-box version 1.14.10-lx.59'; echo 'Tags: with_quic,with_lx_chain'"

	ac := install("good", answer)
	for i := 0; i < 5; i++ {
		v, err := ac.GetInstalledCoreVersion()
		tags, _ := ac.CoreBuildTags()
		chain, _ := ac.CoreSupportsChain()
		if v != "1.14.10-lx.59" || err != nil || len(tags) != 2 || !chain || ac.launcherCoreVersion() != v {
			t.Fatalf("good core: %q, %v, %v, %v", v, err, tags, chain)
		}
	}
	if n := countRuns(); n != 1 {
		t.Errorf("good core ran %d times", n)
	}

	ac = install("broken", "[ -f '"+healed+"' ] || exit 1\n"+answer)
	for i := 0; i < 5; i++ {
		_, err := ac.GetInstalledCoreVersion()
		tags, _ := ac.CoreBuildTags()
		// Unknown is not a refusal: chains stay on.
		if chain, _ := ac.CoreSupportsChain(); err == nil || tags != nil || !chain || ac.launcherCoreVersion() != "" {
			t.Fatalf("broken core: %v, %v, %v", err, tags, chain)
		}
	}
	if n := countRuns(); n != 1 {
		t.Errorf("broken core ran %d times", n)
	}

	if err := os.WriteFile(healed, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	old := *ac.coreBinary.last.Load()
	old.probedAt = time.Now().Add(-2 * coreRecheckInterval)
	ac.coreBinary.last.Store(&old)
	if _, err := ac.GetInstalledCoreVersion(); err == nil {
		t.Error("the caller waited for the background check")
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := ac.GetInstalledCoreVersion(); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a core that works again is not noticed")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if n := countRuns(); n != 2 {
		t.Errorf("recheck: %d runs, want 2", n)
	}

	// The window asks without waiting and is told when the answer is there.
	ac = install("slow", "sleep 1\n"+answer)
	ready := make(chan struct{}, 10)
	ac.RunningState = &RunningState{controller: ac}
	ac.coreBinary.onReady = func() { ready <- struct{}{} }
	asked := time.Now()
	for i := 0; i < 5; i++ {
		if st := ac.GetVPNButtonState(); !st.CoreChecking || st.BinaryExists || st.StartEnabled {
			t.Fatalf("state before the core answered: %+v", st)
		}
	}
	if took := time.Since(asked); took > 900*time.Millisecond {
		t.Errorf("the window waited %s for the core", took)
	}
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		t.Fatal("the window is not told that the core answered")
	}
	if st := ac.GetVPNButtonState(); st.CoreChecking || !st.BinaryExists {
		t.Errorf("state after the core answered: %+v", st)
	}
	if n := countRuns(); n != 1 || len(ready) != 0 {
		t.Errorf("slow core: %d runs, %d extra updates", n, len(ready))
	}
	ac.FileService.SingboxPath += "-missing"
	if st := ac.GetVPNButtonState(); st.CoreChecking || st.BinaryExists {
		t.Errorf("no core file: %+v", st)
	}

	defer func(d time.Duration) { coreVersionTimeout = d }(coreVersionTimeout)
	coreVersionTimeout = 300 * time.Millisecond
	ac = install("hung", "sleep 30") // the child keeps the output open
	start := time.Now()
	for i := 0; i < 3; i++ {
		if _, err := ac.GetInstalledCoreVersion(); err == nil {
			t.Fatal("hung core reported a version")
		}
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("hung core held the caller for %s", took)
	}
}

// A core fixed while the window is idle — `chmod +x`, an antivirus that let it
// go — reaches the window without anyone asking again.
func TestCoreBinaryInfo_IdleWindowSeesFixedCore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake core is a shell script")
	}
	defer func(timeout, recheck time.Duration) {
		coreVersionTimeout, coreRecheckInterval = timeout, recheck
	}(coreVersionTimeout, coreRecheckInterval)
	coreVersionTimeout, coreRecheckInterval = 2*time.Second, 50*time.Millisecond
	const answer = "echo 'sing-box version 1.14.10-lx.59'\n"

	for _, c := range []struct {
		name, script string
		mode         os.FileMode
		fix          func(path string) error
	}{
		{"not executable", "#!/bin/sh\n" + answer, 0o644, func(path string) error { return os.Chmod(path, 0o755) }},
		{"late answer", "#!/bin/sh\n[ -f \"$0.seen\" ] || { touch \"$0.seen\"; exec sleep 30; }\n" + answer, 0o755, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "sing-box")
			if err := os.WriteFile(path, []byte(c.script), c.mode); err != nil {
				t.Fatal(err)
			}
			ac := &AppController{FileService: &services.FileService{SingboxPath: path}}
			ac.RunningState = &RunningState{controller: ac}
			// The window: draws the state when told to, and never on its own.
			drawn := make(chan VPNButtonState, 100)
			ac.coreBinary.onReady = func() { drawn <- ac.GetVPNButtonState() }
			ac.GetVPNButtonState()
			wait := func(what string, want func(VPNButtonState) bool) {
				t.Helper()
				timeout := time.After(20 * time.Second)
				for {
					select {
					case st := <-drawn:
						if want(st) {
							return
						}
					case <-timeout:
						t.Fatalf("the window never showed: %s", what)
					}
				}
			}
			wait("the failure", func(st VPNButtonState) bool { return !st.CoreChecking && !st.BinaryExists })
			if c.fix != nil {
				if err := c.fix(path); err != nil {
					t.Fatal(err)
				}
			}
			wait("the core works", func(st VPNButtonState) bool { return st.BinaryExists })
		})
	}
}
