package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestSelectorGroupsOrder — выпадашка «Selector group» (решение владельца
// 12.12.2026): сперва Направления в порядке их списка, затем папки, затем
// прочие группы источников, неизвестные — в конце в порядке ядра. Пример —
// машина владельца, список ядра перемешан так, как он был на экране.
func TestSelectorGroupsOrder(t *testing.T) {
	stateJSON := `{
	 "directions": [{"tag":"proxy-out"},{"tag":"Ad and trash"},{"tag":"Youtube + CDN"},{"tag":"Ai"},{"tag":"Jump server"},{"tag":"ru VPN 🇷🇺"},{"tag":"Dota"}],
	 "sources": [
	  {"kind":"subscription","url":"https://a"},
	  {"kind":"subscription","url":"https://b","replace":{"mode":"manual","tag":"WL:select"}},
	  {"kind":"folder","name":"PROTON FREE"},
	  {"kind":"subscription","url":"https://c","replace":{"mode":"manual","tag":"🗽Liberty"}},
	  {"kind":"folder","name":"AdGuard","replace":{"mode":"manual","tag":"AD:select"}}
	 ]}`
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(stateJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	core := []string{"🗽Liberty", "AD:select", "proxy-out", "Ad and trash", "Youtube + CDN", "Ai", "Jump server", "extra", "ru VPN 🇷🇺", "Dota"}
	snap := orderSelectorSnapshot(selectorGroupsSnapshot{options: core, defaultGroup: core[0]}, path)
	want := []string{"proxy-out", "Ad and trash", "Youtube + CDN", "Ai", "Jump server", "ru VPN 🇷🇺", "Dota", "AD:select", "🗽Liberty", "extra"}
	if !reflect.DeepEqual(snap.options, want) {
		t.Fatalf("порядок:\n got %q\nwant %q", snap.options, want)
	}
	if snap.defaultGroup != "proxy-out" {
		t.Errorf("группа по умолчанию %q, ожидалась первая — proxy-out", snap.defaultGroup)
	}
	// Без состояния — порядок ядра как есть.
	if got := orderSelectorGroups(core, loadSelectorOrderState(filepath.Join(t.TempDir(), "none.json"))); !reflect.DeepEqual(got, core) {
		t.Errorf("без состояния порядок изменился: %q", got)
	}
}
