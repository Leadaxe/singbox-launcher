package core

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"

	"singbox-launcher/core/events"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/platform"
)

// TestStateWritersKeepEachOthersEdits — у файла состояния один вход записи:
// правка, сохранённая, пока грузится подписка, остаётся (в том числе у узлов
// самой подписки); параллельные правки разных полей не теряются; выключения
// страховки ложатся на текущее состояние, а не на снимок начала проверки.
func TestStateWritersKeepEachOthersEdits(t *testing.T) {
	l := newSpec129Launcher(t)
	ac := l.ac
	svc := &ConfigService{ac: ac}
	ac.ConfigService = svc
	t.Cleanup(ac.autoUpdate.sources.cancelAll)

	load := func() *state.State {
		t.Helper()
		s, err := state.Load(l.statePath)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	varOf := func(s *state.State, name string) string {
		for _, v := range s.Vars {
			if v.Name == name {
				return v.Value
			}
		}
		return ""
	}

	// Сервер отвечает, только когда правка соседа уже сохранена: будь
	// блокировка файла взята на время сети, тест бы завис.
	during := func() {}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		during()
		_, _ = w.Write([]byte(vlessLine(1, "NL-1") + "\n" + vlessLine(2, "DE-1")))
	}))
	t.Cleanup(srv.Close)

	src := newFetchTestSource(srv.URL)
	s := state.New()
	s.Sources = []state.Source{*src, spec129ServerSource(`{"type":"socks","tag":"srv-1","server":"192.0.2.1","server_port":1080}`)}
	if err := s.Save(l.statePath); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.refreshSingleSubscription(src.ID); err != nil {
		t.Fatal(err)
	}

	edit := func(name string) func() {
		return func() {
			if err := state.Update(l.statePath, func(s *state.State) error {
				s.Vars = append(s.Vars, state.SettingVar{Name: name, Value: "kept"})
				s.FindSource(src.ID).Nodes[1].Enabled = false
				return nil
			}); err != nil {
				t.Error(err)
			}
		}
	}
	for name, refresh := range map[string]func() error{
		"during_single": func() error { _, _, err := svc.refreshSingleSubscription(src.ID); return err },
		"during_all":    func() error { _, err := svc.fetchAllSubscriptions(); return err },
	} {
		during = edit(name)
		if err := refresh(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := load()
		if varOf(got, name) != "kept" {
			t.Fatalf("%s: a setting saved while the subscription was loading is lost", name)
		}
		if n := got.FindSource(src.ID).Nodes; len(n) != 2 || n[1].Enabled {
			t.Fatalf("%s: a server switched off while the subscription was loading is on again: %+v", name, n)
		}
	}
	during = func() {}

	// Параллельные писатели разными путями.
	const writers = 12
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := setLocalStateVars(ac, []state.SettingVar{{Name: fmt.Sprintf("par_%d", i), Value: "x"}}); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		if _, _, err := svc.refreshSingleSubscription(src.ID); err != nil {
			t.Error(err)
		}
	}()
	wg.Wait()
	got := load()
	for i := 0; i < writers; i++ {
		if varOf(got, fmt.Sprintf("par_%d", i)) != "x" {
			t.Fatalf("parallel write %d is lost", i)
		}
	}

	// Страховка: пока шла проверка, сохранили настройку и исправили узел.
	d := &savedStateDisabler{s: load(), path: l.statePath}
	d.Disable(state.NodeLink{FolderID: src.ID, Tag: "NL-1"}, "bad uuid")
	d.Disable(state.NodeLink{Tag: "srv-1"}, "bad server")
	if err := state.Update(l.statePath, func(s *state.State) error {
		s.Vars = append(s.Vars, state.SettingVar{Name: "during_check", Value: "kept"})
		s.Sources[1].Body = json.RawMessage(`{"type":"socks","tag":"srv-1","server":"192.0.2.9","server_port":1080}`)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.Commit(); err != nil {
		t.Fatal(err)
	}
	got = load()
	if varOf(got, "during_check") != "kept" {
		t.Fatal("a setting saved during the core check is lost")
	}
	if got.FindSource(src.ID).Nodes[0].Enabled {
		t.Fatal("the server the core rejected is still on")
	}
	if !got.Sources[1].Enabled {
		t.Fatal("a server fixed during the core check is switched off for its old settings")
	}

	// Сохранённые состояния: копия, правка, возврат — с событием для окна.
	var sources []string
	cancel := ac.EventBus.Subscribe(events.StateChanged, func(ev events.Event) {
		if p, ok := ev.Payload.(events.StateChangedPayload); ok && p.Source != "" {
			sources = append(sources, p.Source)
		}
	})
	defer cancel()
	if err := ac.SaveCurrentStateAs("copy"); err != nil {
		t.Fatal(err)
	}
	if err := ac.SaveCurrentStateAs("../escape"); err == nil {
		t.Fatal("a state name leading out of the states folder is accepted")
	}
	if err := setLocalStateVars(ac, []state.SettingVar{{Name: "during_check", Value: "changed"}}); err != nil {
		t.Fatal(err)
	}
	if err := ac.SwitchToSavedState("copy"); err != nil {
		t.Fatal(err)
	}
	if v := varOf(load(), "during_check"); v != "kept" {
		t.Fatalf("after switching to the saved state the setting = %q, want kept", v)
	}
	if len(sources) != 2 || sources[0] != events.StateSourceAppSetting || sources[1] != events.StateSourceSavedState {
		t.Fatalf("events = %v", sources)
	}
	if left, _ := filepath.Glob(filepath.Join(platform.GetWizardStatesDir(ac.FileService.Layout.Data), "*.tmp")); len(left) > 0 {
		t.Fatalf("temporary files left: %v", left)
	}
}
