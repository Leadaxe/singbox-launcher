package services

import (
	"errors"
	"fmt"
	"testing"

	daemonpb "singbox-launcher/internal/daemonpb"
)

// TestProxyInfosFromGroupsExpandsTruncated — SPEC 168 §6.1 ядра (lx.51):
// список групп несёт не больше 10 узлов. Урезанная группа дочитывается через
// GetGroup; ошибка дочитывания — ошибка, а не первые 10 узлов вместо группы;
// группа без items_total (ядро старше lx.51) отдаётся как пришла.
func TestProxyInfosFromGroupsExpandsTruncated(t *testing.T) {
	items := func(n int) []*daemonpb.GroupItem {
		out := make([]*daemonpb.GroupItem, n)
		for i := range out {
			out[i] = &daemonpb.GroupItem{Tag: fmt.Sprintf("n%d", i)}
		}
		return out
	}
	list := &daemonpb.Groups{Group: []*daemonpb.Group{
		{Tag: "big", Selected: "n0", Items: items(10), ItemsTotal: 25},
		{Tag: "old", Selected: "n0", Items: items(12)},
	}}
	calls := 0
	full := func(tag string) (*daemonpb.Group, error) {
		calls++
		return &daemonpb.Group{Tag: tag, Selected: "n0", Items: items(25), ItemsTotal: 25}, nil
	}

	got, sel, ok, err := ProxyInfosFromGroups(list, "big", full)
	if err != nil || !ok || len(got) != 25 || sel != "n0" || calls != 1 {
		t.Fatalf("truncated group: %d items, sel %q, ok %v, err %v, calls %d", len(got), sel, ok, err, calls)
	}
	if got, _, ok, err := ProxyInfosFromGroups(list, "old", full); err != nil || !ok || len(got) != 12 || calls != 1 {
		t.Fatalf("group without items_total must not be re-read: %d items, err %v, calls %d", len(got), err, calls)
	}
	failing := func(string) (*daemonpb.Group, error) { return nil, errors.New("unavailable") }
	if got, _, _, err := ProxyInfosFromGroups(list, "big", failing); err == nil || got != nil {
		t.Fatalf("a failed GetGroup must be an error, got %d items", len(got))
	}
	if _, _, ok, _ := ProxyInfosFromGroups(list, "missing", full); ok {
		t.Fatal("missing group reported as found")
	}
}
