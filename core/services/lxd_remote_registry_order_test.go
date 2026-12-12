package services

import (
	"strings"
	"testing"

	"singbox-launcher/internal/paths"
)

// Ручной порядок машин (окно «Machine order»): без порядка — порядок
// добавления, заданный порядок переживает перечитывание файла, новая машина
// встаёт в конец, пустой порядок возвращает порядок добавления.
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
		{ID: "parnas", Name: "Parnas", AddedAt: "2026-10-01T10:00:00Z"},
		{ID: "ira", Name: "IRA", AddedAt: "2026-11-01T10:00:00Z"},
		{ID: "home", Name: "LexHomeRouter", AddedAt: "2026-09-01T10:00:00Z"},
	}); err != nil {
		t.Fatal(err)
	}
	r.mu.Unlock()
	if got := names(); got != "LexHomeRouter,Parnas,IRA" {
		t.Fatalf("без порядка (по добавлению): %s", got)
	}
	if err := r.SetOrder([]string{"ira", "home", "parnas"}); err != nil {
		t.Fatal(err)
	}
	if got := names(); got != "IRA,LexHomeRouter,Parnas" {
		t.Fatalf("ручной порядок: %s", got)
	}
	// Новая машина (порядка у неё нет) — в конец.
	r.mu.Lock()
	list, _ := r.listLocked()
	if err := r.saveLocked(append(list, RemoteDaemon{ID: "a", Name: "Alpha", AddedAt: "2026-12-12T10:00:00Z"})); err != nil {
		t.Fatal(err)
	}
	r.mu.Unlock()
	if got := names(); got != "IRA,LexHomeRouter,Parnas,Alpha" {
		t.Fatalf("новая машина: %s", got)
	}
	if err := r.SetOrder(nil); err != nil {
		t.Fatal(err)
	}
	if got := names(); got != "LexHomeRouter,Parnas,IRA,Alpha" {
		t.Fatalf("сброс к порядку добавления: %s", got)
	}
}
