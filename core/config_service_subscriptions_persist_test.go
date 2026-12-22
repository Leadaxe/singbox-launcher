package core

import (
	"net/http"
	"testing"

	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// TestRefreshInWindowMergesIntoSavedState — Refresh в Конфигураторе. Ответ
// ложится в файл ТОЙ цели, чьё окно открыто (SPEC 165: машина — копия Local, ID
// источников общие), сливается с тем, что там лежит, и не пишется, если адрес в
// окне сменили и не сохранили.
func TestRefreshInWindowMergesIntoSavedState(t *testing.T) {
	dataDir := paths.DataDir(t.TempDir())
	ac := &AppController{FileService: &services.FileService{Layout: paths.Layout{Data: dataDir}}}
	svc := &ConfigService{ac: ac}
	stub := newStubSub(t, vlessLine(1, "A")+"\n"+vlessLine(2, "B"))
	saved := newFetchTestSource(stub.srv.URL)
	fetchOnce(t, saved, locale.Settings{})

	localPath := platform.GetWizardStatePath(dataDir)
	machinePath := platform.GetWizardStatePathFor(dataDir, constants.ConfigTargetRemote, "m1")
	for _, path := range []string{localPath, machinePath} {
		if err := (&state.State{Sources: []state.Source{saved.Clone()}}).Save(path); err != nil {
			t.Fatal(err)
		}
	}
	load := func(path string) *state.Source {
		t.Helper()
		s, err := state.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		return s.FindSource(saved.ID)
	}

	window := saved.Clone()
	// Мимо окна: ядро отвергло B, а фильтр сохранённой подписки отсекает A.
	if err := state.Update(machinePath, func(s *state.State) error {
		src := s.FindSource(saved.ID)
		src.Nodes[1].SetCoreRejected("bad uuid")
		src.Skip = []map[string]string{{"tag": "/^A$/"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	stub.set(vlessLine(1, "A")+"\n"+vlessLine(2, "B")+"\n"+vlessLine(3, "C"), http.StatusOK)
	if _, err := svc.RefreshSourceInPlaceFor(&window, constants.ConfigTargetRemote, "m1"); err != nil {
		t.Fatal(err)
	}
	if got := nodeTags(&window); got != "A,B,C" {
		t.Fatalf("window nodes = %s", got)
	}
	disk := load(machinePath)
	if got := nodeTags(disk); got != "B,C" {
		t.Fatalf("machine nodes = %s, want the saved filter applied", got)
	}
	if disk.Nodes[0].CoreRejectedReason() != "bad uuid" {
		t.Fatal("the core's verdict is lost by a refresh in the window")
	}
	if got := nodeTags(load(localPath)); got != "A,B" {
		t.Fatalf("local state touched by a machine refresh: %s", got)
	}

	// Новый адрес, ещё не сохранённый.
	other := newStubSub(t, vlessLine(4, "OTHER"))
	window.URL = other.srv.URL
	if _, err := svc.RefreshSourceInPlaceFor(&window, constants.ConfigTargetLocal, ""); err != nil {
		t.Fatal(err)
	}
	if got := nodeTags(&window); got != "OTHER" {
		t.Fatalf("window nodes = %s", got)
	}
	if got := nodeTags(load(localPath)); got != "A,B" {
		t.Fatalf("nodes of an unsaved address are written under the saved one: %s", got)
	}
}
