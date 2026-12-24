package core

import (
	"reflect"
	"testing"
)

// TestLinkInboxKeepsLinksUntilTheWindowIsReady — ссылки, пришедшие до окна,
// открываются по порядку и один раз.
func TestLinkInboxKeepsLinksUntilTheWindowIsReady(t *testing.T) {
	var b LinkInbox
	var got []string
	b.Deliver("1")
	b.Deliver("2")
	if got != nil {
		t.Fatal("открыто до готовности окна")
	}
	b.Start(func(l string) { got = append(got, l) })
	b.Deliver("3")
	if !reflect.DeepEqual(got, []string{"1", "2", "3"}) {
		t.Fatalf("получили %v", got)
	}
}
