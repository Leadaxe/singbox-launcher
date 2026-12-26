package debugapi

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"singbox-launcher/core/build"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/paths"
)

// TestMachinePlatformReachesItsProfile — система машины из PATCH доходит до её
// профиля: сборка берёт платформу оттуда. Порядок и секрет — в списке машин.
func TestMachinePlatformReachesItsProfile(t *testing.T) {
	dir := t.TempDir()
	seedMachine(t, dir, "m1", "127.0.0.1:1")
	registry := services.NewRemoteRegistry(paths.DataDir(dir))
	srv, err := NewServer(&fakeFacade{})
	if err != nil {
		t.Fatal(err)
	}
	srv.EnableRemote(&RemoteAPI{Registry: registry, Pool: services.NewTransportPool(registry), DataDir: paths.DataDir(dir)})
	api := srv.Handler()

	// Машину ещё не настраивали: меняется только список.
	if status, raw := serve(t, api, http.MethodPatch, "/remote/machines/m1", `{"goos":"linux","goarch":"arm64","secret":"s3"}`, nil); status != 200 {
		t.Fatalf("PATCH without a profile: %d %s", status, raw)
	}
	path := srv.machineStatePath("m1")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := state.UpdateOrCreate(path, func(st *state.State) error {
		st.Target, st.TargetPlatform, st.TargetArch = constants.ConfigTargetRemote, "linux", "arm64"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if status, raw := serve(t, api, http.MethodPatch, "/remote/machines/m1", `{"goos":"windows"}`, nil); status != 200 {
		t.Fatalf("PATCH: %d %s", status, raw)
	}
	st, err := state.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if target := build.TargetSpecFromState(st); target.GOOS != "windows" || target.GOARCH != "arm64" {
		t.Errorf("the config would be built for %s/%s, want windows/arm64", target.GOOS, target.GOARCH)
	}
	d, _, err := registry.Get("m1")
	if err != nil || d.GOOS != "windows" || d.Secret != "s3" {
		t.Errorf("machine in the list: %+v, %v", d, err)
	}
	for body, want := range map[string]int{`{"order":["m1"]}`: 200, `{"order":[]}`: 200, `{"order":["m1","m1"]}`: 422, `{"order":["x"]}`: 422, `{}`: 400} {
		if status, raw := serve(t, api, http.MethodPost, "/remote/machines/reorder", body, nil); status != want {
			t.Errorf("reorder %s: %d %s, want %d", body, status, raw, want)
		}
	}
	if status, raw := serve(t, api, http.MethodPost, "/remote/machines/import", `{"path":"relative.json"}`, nil); status != 400 {
		t.Errorf("import by a relative path: %d %s", status, raw)
	}
}
