package services

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/lxdclient"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// Every window and background job makes its own RemoteRegistry over the same
// file. Their edits must not lose each other, including edits made while a
// pairing waits for the machine to answer; a failed re-pair keeps the old keys.
func TestRemoteRegistryInstancesShareFile(t *testing.T) {
	data := paths.DataDir(t.TempDir())
	a, b := NewRemoteRegistry(data), NewRemoteRegistry(data)
	router, err := a.ImportPairedDaemon("Router", "10.0.0.1:9091", "aa", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lxdclient.LoadOrCreateIdentity(a.identityDir(router.ID)); err != nil {
		t.Fatal(err)
	}

	// Each round both instances change their own field; a lost edit shows at
	// once, because the field's owner reads it back.
	const rounds = 100
	var wg sync.WaitGroup
	run := func(set func(i int) error, ok func(d RemoteDaemon, i int) bool, reg *RemoteRegistry) {
		defer wg.Done()
		for i := 0; i < rounds; i++ {
			if err := set(i); err != nil {
				t.Errorf("set: %v", err)
				return
			}
			d, _, err := reg.Get(router.ID)
			if err != nil || !ok(d, i) {
				t.Errorf("round %d: edit lost: %+v, %v", i, d, err)
				return
			}
		}
	}
	wg.Add(2)
	go run(func(i int) error { return a.SetCoreWarnAck(router.ID, fmt.Sprint(i)) },
		func(d RemoteDaemon, i int) bool { return d.CoreWarnAck == fmt.Sprint(i) }, a)
	go run(func(i int) error { return b.SetSecret(router.ID, fmt.Sprint(i)) },
		func(d RemoteDaemon, i int) bool { return d.Secret == fmt.Sprint(i) }, b)
	wg.Wait()

	// The daemon side: while it handles enroll, another instance edits the
	// registry.
	var during func()
	refuse := false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if during != nil {
			during()
		}
		if refuse {
			http.Error(w, "code already used", http.StatusForbidden)
		}
	}))
	defer srv.Close()
	invite := srv.Listener.Addr().String() + "#" + lxdclient.FingerprintOf(srv.Certificate().Raw) + "#CODE"

	during = func() {
		if err := b.SetSSH(router.ID, "root@10.0.0.1"); err != nil {
			t.Errorf("SetSSH during pairing: %v", err)
		}
		// Same name while the first pairing is in flight: its ID is taken.
		if d, err := b.ImportPairedDaemon("Second", "10.0.0.3:9091", "", "", ""); err != nil || d.ID == "second" {
			t.Errorf("import during pairing: id %q, %v", d.ID, err)
		}
	}
	second, err := a.PairWithAddr(invite, "Second", "", "")
	if err != nil {
		t.Fatalf("pair: %v", err)
	}
	if list, _ := b.List(); len(list) != 3 || second.ID != "second" {
		t.Fatalf("after pair: id %q, list %+v", second.ID, list)
	}
	if d, _, _ := b.Get(router.ID); d.SSH != "root@10.0.0.1" {
		t.Fatalf("edit made during pairing is lost: %+v", d)
	}

	oldKey, err := lxdclient.LoadOrCreateIdentity(a.identityDir(router.ID))
	if err != nil {
		t.Fatal(err)
	}
	during, refuse = nil, true
	if _, err := a.RePair(router.ID, invite, "", ""); err == nil {
		t.Fatal("refused re-pair reported success")
	}
	if k, _ := lxdclient.LoadOrCreateIdentity(a.identityDir(router.ID)); k == nil || k.Fingerprint != oldKey.Fingerprint {
		t.Fatal("refused re-pair replaced the working keys")
	}
	refuse = false
	during = func() {
		if err := b.SetAutoDeploySubscriptions(router.ID, true); err != nil {
			t.Errorf("SetAutoDeploySubscriptions during re-pair: %v", err)
		}
	}
	d, err := a.RePair(router.ID, invite, "", "")
	if err != nil {
		t.Fatalf("re-pair: %v", err)
	}
	if !d.AutoDeploySubscriptions || d.Addr != srv.Listener.Addr().String() {
		t.Fatalf("after re-pair: %+v", d)
	}
	if k, _ := lxdclient.LoadOrCreateIdentity(a.identityDir(router.ID)); k == nil || k.Fingerprint == oldKey.Fingerprint {
		t.Fatal("re-pair kept the old keys")
	}

	// The registry can't be written: the machine keeps its old keys and pin.
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		during = nil
		newKey, _ := lxdclient.LoadOrCreateIdentity(a.identityDir(router.ID))
		if err := os.Chmod(data.Bin(), 0o555); err != nil {
			t.Fatal(err)
		}
		_, err := a.RePair(router.ID, invite, "", "changed")
		if cerr := os.Chmod(data.Bin(), 0o755); cerr != nil {
			t.Fatal(cerr)
		}
		if err == nil {
			t.Fatal("re-pair succeeded without a registry record")
		}
		if d, _, _ := b.Get(router.ID); d.Secret == "changed" {
			t.Fatal("record changed")
		}
		if k, _ := lxdclient.LoadOrCreateIdentity(a.identityDir(router.ID)); k == nil || k.Fingerprint != newKey.Fingerprint {
			t.Fatal("failed record replaced the keys")
		}
	}
	for _, glob := range []string{filepath.Join(data.Bin(), "*.tmp"), a.identityDir(router.ID) + ".*"} {
		if left, _ := filepath.Glob(glob); len(left) != 0 {
			t.Errorf("left behind: %v", left)
		}
	}
}

// What a killed launcher leaves behind is put in order: key folders on the first
// use of the registry, unfinished rule sets when the machine's files are read.
func TestRemoteRegistryCleansInterruptedWork(t *testing.T) {
	data := paths.DataDir(t.TempDir())
	keys := func(name string) string { return platform.GetRemoteDaemonIdentityDir(data, name) }
	want := map[string]string{}
	for _, name := range []string{"lost.prev", "done.prev", "done", "old.repair-1", "live.repair-2"} {
		id, err := lxdclient.LoadOrCreateIdentity(keys(name))
		if err != nil {
			t.Fatal(err)
		}
		want[name] = id.Fingerprint
	}
	stale := time.Now().Add(-identityRepairMaxAge - time.Minute)
	if err := os.Chtimes(keys("old.repair-1"), stale, stale); err != nil {
		t.Fatal(err)
	}
	NewRemoteRegistry(data)
	for name, was := range map[string]string{"lost": "lost.prev", "done": "done", "live.repair-2": "live.repair-2"} {
		if k, err := lxdclient.LoadOrCreateIdentity(keys(name)); err != nil || k.Fingerprint != want[was] {
			t.Errorf("%s: keys are not those of %s (%v)", name, was, err)
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(keys("x")))
	if len(entries) != 3 {
		t.Errorf("key folders left: %v", entries)
	}

	dir := platform.GetRuleSetsDirFor(data, constants.ConfigTargetRemote, "router")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ads.srs", "ads.srs.1.tmp", "ads.srs.2.tmp"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("SRS"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chtimes(filepath.Join(dir, "ads.srs.1.tmp"), stale, stale); err != nil {
		t.Fatal(err)
	}
	files, err := localResourceFiles(data, "router")
	if _, ok := files["ads.srs"]; err != nil || !ok || len(files) != 1 {
		t.Errorf("machine files = %v, %v; want only ads.srs", files, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) != 1 || filepath.Base(left[0]) != "ads.srs.2.tmp" {
		t.Errorf("temp files left: %v", left)
	}
}
