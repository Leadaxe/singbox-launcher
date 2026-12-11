package services

import (
	"strings"
	"testing"

	"singbox-launcher/internal/paths"
)

// Ручной порядок машин (окно «Machine order»): без порядка — по имени,
// заданный порядок переживает перечитывание файла, новая машина встаёт в
// конец, пустой порядок возвращает алфавит.
func TestRemoteRegistryManualOrder(t *testing.T) {
	r := NewRemoteRegistry(paths.DataDir(t.TempDir()))
	names := func() string {
		list, err := r.List()
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, d := range list {
			out = append(out, d.Name)
		}
		return strings.Join(out, ",")
	}
	r.mu.Lock()
	if err := r.saveLocked([]RemoteDaemon{
		{ID: "parnas", Name: "Parnas"}, {ID: "ira", Name: "IRA"}, {ID: "home", Name: "LexHomeRouter"},
	}); err != nil {
		t.Fatal(err)
	}
	r.mu.Unlock()
	if got := names(); got != "IRA,LexHomeRouter,Parnas" {
		t.Fatalf("без порядка: %s", got)
	}
	if err := r.SetOrder([]string{"home", "parnas", "ira"}); err != nil {
		t.Fatal(err)
	}
	if got := names(); got != "LexHomeRouter,Parnas,IRA" {
		t.Fatalf("ручной порядок: %s", got)
	}
	// Новая машина (порядка у неё нет) — в конец.
	r.mu.Lock()
	list, _ := r.listLocked()
	if err := r.saveLocked(append(list, RemoteDaemon{ID: "a", Name: "Alpha"})); err != nil {
		t.Fatal(err)
	}
	r.mu.Unlock()
	if got := names(); got != "LexHomeRouter,Parnas,IRA,Alpha" {
		t.Fatalf("новая машина: %s", got)
	}
	if err := r.SetOrder(nil); err != nil {
		t.Fatal(err)
	}
	if got := names(); got != "Alpha,IRA,LexHomeRouter,Parnas" {
		t.Fatalf("A–Z: %s", got)
	}
}
