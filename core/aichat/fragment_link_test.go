package aichat

import (
	"testing"

	"singbox-launcher/internal/paths"
)

// TestLinkWithoutPath — a link with nothing but a fragment after the host does
// not break the conversation: this message and the next ones are answered.
func TestLinkWithoutPath(t *testing.T) {
	c := New(Options{API: &fakeAPI{state: []byte(`{}`)}, Transport: &fakeServer{}, Layout: paths.Layout{Data: paths.DataDir(t.TempDir())},
		Host: Host{Version: "test", Locale: func() string { return "en" }}})
	defer c.Close()
	c.Load()
	if r := c.Activate("ABCD-EFGH-JKMN"); !r.OK {
		t.Fatalf("activation: %+v", r)
	}
	idle := func(v View) bool { return !v.Busy && v.CanWrite }
	waitFor(t, c, "the greeting", idle)
	for _, text := range []string{"see https://site.example#text", "again https://site.example", "hello"} {
		if !c.Send(text) {
			t.Fatalf("%q was not taken", text)
		}
		waitFor(t, c, text, func(v View) bool { return idle(c.View()) })
		for _, e := range c.View().Entries {
			if e.Kind == EntryNotice {
				t.Errorf("%q: %s", text, e.Notice)
			}
		}
	}
	if got := c.labels.maskWords("err https://site.example#text", LinksByLook); got == "" {
		t.Error("the text is lost")
	}
}
