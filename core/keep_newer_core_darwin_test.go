package core

import (
	"fmt"
	"testing"

	"singbox-launcher/internal/lxdclient"
)

// TestNewerServiceCoreIsKept — ядро новее ядра лаунчера не понижается: служба
// в порядке, а install запускается из самой копии. Копия старше, повреждена
// или без хэша в сайдкаре обновляется ядром лаунчера, как раньше.
func TestNewerServiceCoreIsKept(t *testing.T) {
	const older, newer = "1.14.11-lx.61", "1.15.0-lx.1-rc.12"
	l := newTestServiceLayout(t)
	var hashes fileHashCache
	writeTestPlist(t, l.PlistPath, l.CorePath)
	writeTestFile(t, l.launcherCore, "launcher core")
	writeTestFile(t, l.CorePath, "service core")
	sum, err := hashes.sum(l.CorePath)
	if err != nil {
		t.Fatal(err)
	}
	sidecar := func(version, sha string) {
		writeTestFile(t, daemonServiceSidecarPath(l.CorePath), fmt.Sprintf(`{"version":%q,"sha256":%q}`, version, sha))
	}
	classify := func(launcher string) DaemonServiceCheck {
		return classifyDaemonServiceFiles(l.daemonServiceLayout, l.launcherCore, launcher, &hashes)
	}
	source := func(launcher string) string {
		binary, _ := serviceInstallSource(l.daemonServiceLayout, l.launcherCore, launcher, &hashes)
		return binary
	}

	sidecar(newer, sum)
	c := classify(older)
	if c.State != DaemonServiceOK || c.KeptVersion != newer || source(older) != l.CorePath {
		t.Fatalf("newer copy: state %s kept %q source %s", c.State, c.KeptVersion, source(older))
	}
	// Работающий демон той же версии — порядок, другой версии — перезапуск.
	run := c
	compareDaemonServiceProcess(&run, lxdclient.InfoData{Version: newer}, l.CorePath)
	if run.State != DaemonServiceOK {
		t.Fatalf("running the kept core: %s", run.State)
	}
	compareDaemonServiceProcess(&run, lxdclient.InfoData{Version: older}, l.CorePath)
	if run.State != DaemonServiceProcessStale {
		t.Fatalf("running another core: %s", run.State)
	}

	for name, set := range map[string]func(){
		"older copy":   func() { sidecar("1.14.10-lx.60", sum) },
		"damaged copy": func() { sidecar(newer, "00"+sum[2:]) },
		"no hash":      func() { sidecar(newer, "") },
	} {
		set()
		if c := classify(older); c.State != DaemonServiceStale || c.KeptVersion != "" || source(older) != l.launcherCore {
			t.Fatalf("%s: state %s kept %q source %s", name, c.State, c.KeptVersion, source(older))
		}
	}
}
