package aichat

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// lineServer — the chat server that may be out of reach.
type lineServer struct {
	fakeServer
	down atomic.Bool
}

func (s *lineServer) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := s.fakeServer.RoundTrip(r)
	if s.down.Load() {
		return nil, http.ErrServerClosed // it came, the answer is lost
	}
	return resp, err
}

const (
	newWeb    = "https://new.example-2.com/s/newpath0123456789"
	newGist   = "https://gist.github.com/me/newgist0123456789"
	newSigned = "https://raw.githubusercontent.com/a/b/main/l.txt?token=GHSATNEW0123"
	newUUID   = "22222222-3333-4444-8555-666666666666"
	newVLESS  = "vless://" + newUUID + "@new.example-1.com:443?type=tcp#new"
	newWG     = "bmV3IHByaXZhdGUga2V5IG9mIGEgLmNvbmYgZmlsZSE="
	newConf   = "[Interface]\nPrivateKey = " + newWG + "\n\n[Peer]\nEndpoint = new.example-3.com:51820\n"
	newJSON   = `{"password":"newjsonpassword"}`
	newLogin  = "https://me:newpassword@new.example-4.com"
	newPEM    = "-----BEGIN PRIVATE KEY-----\nTkVXUEVNS0VZ\n-----END PRIVATE KEY-----"
)

// TestLinkChoice — the two choices about the links of one message; the keys found
// by their look are labels under both, as in a log.
func TestLinkChoice(t *testing.T) {
	l := newSecretLabels()
	l.mask(map[string]any{"kind": "subscription", "name": "S", "url": testSubURL})
	l.collectValue(testOwnKey, OriginOther, "")
	d := l.delimiter
	keys := strings.Join([]string{newVLESS, newConf, newJSON, newLogin, newPEM}, "\n")
	links := newWeb + " " + newGist + " " + newSigned
	known := testSubURL + " " + testOwnKey
	text := keys + "\n" + links + "\n" + known

	for _, c := range []struct {
		text string
		want bool
	}{
		{newWeb, true}, {newGist, true}, {"see " + newSigned + ".", true}, {"clash://install-config?url=https%3A%2F%2Fsub.example%2Fk3y", true},
		{known, false}, {strings.Split(testSubURL, "#")[0], false}, {testSubURL + "-other", false}, {strings.Split(testSubURL, "#")[0] + "9", true}, {keys, false},
		{"https://github.com/a/b https://example.com tg://proxy?server=a&secret=ee12 hello", false},
	} {
		if got := l.hasNewLinks(c.text); got != c.want {
			t.Errorf("new links in %q: %v", c.text, got)
		}
	}
	if len(l.urls) != 0 {
		t.Error("a question gave a label")
	}

	check := func(what, sent string) {
		t.Helper()
		for _, s := range []string{newUUID, newWG, "newjsonpassword", "newpassword", "TkVXUEVNS0VZ", "abcdef0123456789", testOwnKey} {
			if strings.Contains(sent, s) {
				t.Errorf("%s: seen: %s", what, s)
			}
		}
		for _, s := range []string{"@new.example-1.com:443?type=tcp#new", "Endpoint = new.example-3.com:51820", "@new.example-4.com", "https://sub.example-9.com/" + d + "KEY"} {
			if !strings.Contains(sent, s) {
				t.Errorf("%s: not seen: %s", what, s)
			}
		}
		if back, err := l.restoreBody(sent); err != nil || back != text {
			t.Errorf("%s: came back as\n%q %v\nwant\n%q", what, back, err, text)
		}
	}
	keep := l.maskWords(text, LinksKeep)
	check("keep", keep)
	if !strings.Contains(keep, links) {
		t.Errorf("keep: the links are not whole: %s", keep)
	}
	if other := newSecretLabelsWith(d); l.maskWords(keys, LinksKeep) == keys || other.maskText(links) != links {
		t.Error("a new link in a log")
	}
	cut := l.maskWords(text, LinksCut)
	check("cut", cut)
	url := func(n string) string { return d + "URL" + n + d }
	if !strings.Contains(cut, url("1")+" "+url("2")+" "+url("3")+"\n") {
		t.Errorf("cut: no whole labels: %s", cut)
	}

	for round := 0; round < 2; round++ { // the second one is after a restart
		if got := l.maskWords(newGist+" "+newWeb+" https://new.example-9.com/x", LinksCut); got != url("2")+" "+url("1")+" "+url([]string{"4", "4"}[round]) {
			t.Errorf("the numbers changed: %s", got)
		}
		if got := l.maskText("GET " + newWeb + ": timeout"); got != "GET "+url("1")+": timeout" {
			t.Errorf("a cut link in a log: %s", got)
		}
		// The choice is of one message: the same link may be sent later.
		if got := l.maskWords("see "+newWeb, LinksKeep); got != "see "+newWeb || !l.hasNewLinks(newWeb) {
			t.Errorf("chosen to be sent: %s", got)
		}
		api, err := l.restoreAPI("/x?u=" + encodeComponent(url("1")))
		if err != nil || api != "/x?u="+encodeComponent(newWeb) {
			t.Errorf("a link in a path: %s %v", api, err)
		}
		uses, err := l.usesOf("/x", map[string]any{"url": url("1"), "password": d + "KEY1" + d})
		if err != nil || len(uses) != 2 || uses[1].LinkNo != 1 || uses[1].Host != "new.example-2.com" {
			t.Errorf("the keys of a call: %+v %v", uses, err)
		}
		if _, err := l.restoreBody(url("77")); err == nil || !strings.Contains(err.Error(), "URL77") {
			t.Errorf("an unknown label: %v", err)
		}
		if got := l.present("add "+url("1"), func(k KeyRef) string { return "link " + string(k.Origin) }); got != "add link message" {
			t.Errorf("on the screen: %s", got)
		}
		again, err := labelsFromFile(l.toFile(nil), nil)
		if err != nil {
			t.Fatal(err)
		}
		l = again
	}

	// In the settings now: known, by the name of its owner, no question.
	l.mask(map[string]any{"kind": "subscription", "name": "New", "url": newWeb})
	if got := l.maskWords(newWeb, LinksKeep); l.hasNewLinks(newWeb) || !strings.HasPrefix(got, "https://new.example-2.com/"+d+"KEY") {
		t.Errorf("a link that was added: %s", got)
	}
}

// TestLinkChoiceIsKept — the choice lives with its message: a repeat after a lost
// answer and after a restart is the same request; the link behind URL1 goes into
// the settings.
func TestLinkChoiceIsKept(t *testing.T) {
	for _, links := range []LinkChoice{LinksKeep, LinksCut} {
		layout := paths.Layout{Data: paths.DataDir(t.TempDir())}
		writeJSONFile(t, platform.GetWizardStatePath(layout.Data), map[string]any{"sources": []any{}})
		api, server := &fakeAPI{state: []byte(`{}`)}, &lineServer{}
		start := func() *Controller {
			c := New(Options{API: api, Transport: server, Layout: layout, Host: Host{Version: "test", Locale: func() string { return "en" }}})
			c.Load()
			return c
		}
		c := start()
		if r := c.Activate("ABCD-EFGH-JKMN"); !r.OK {
			t.Fatalf("activation: %+v", r)
		}
		ready := func(v View) bool { return idle(v) && v.CanWrite }
		waitFor(t, c, "the greeting", func(v View) bool { return ready(v) && len(server.all()) == 1 })
		c.SetPermissions(Permissions{Config: true, Change: true})
		if !c.HasNewLinks("add " + newWeb) {
			t.Error("no question about a new link")
		}
		server.down.Store(true)
		n := len(server.all())
		if !c.SendWith("add "+newWeb, links) {
			t.Fatal("the message was not taken")
		}
		waitFor(t, c, "the lost answer", func(v View) bool { return !v.Busy && len(server.all()) > n })
		if err := c.store.flush(); err != nil {
			t.Fatal(err)
		}
		c.Close()
		first := server.all()[n]
		if strings.Contains(first, newWeb) != (links == LinksKeep) || strings.Contains(first, "URL1") != (links == LinksCut) || strings.Contains(first, linkChoiceField) {
			t.Errorf("%s: sent: %s", links, first)
		}

		server.down.Store(false)
		api.calls = nil
		sent := newWeb
		if links == LinksCut {
			sent = c.labels.delimiter + "URL1" + c.labels.delimiter
		}
		server.script(answerOf(false, runItem("b", callItem("PATCH", "/state/servers", map[string]any{"url": sent}))), answerOf(true))
		c = start()
		n = len(server.all())
		c.Retry()
		waitFor(t, c, "the change", func(v View) bool { return ready(v) && len(server.all()) >= n+2 })
		all := server.all()
		if all[n] != first {
			t.Errorf("%s: the repeat is another request:\n%s\n%s", links, all[n], first)
		}
		if made := api.made("PATCH /state/servers "); len(made) != 1 || !strings.Contains(made[0], `"`+newWeb+`"`) {
			t.Errorf("%s: the settings got %q", links, made)
		}
		// A message put into a new step is encoded again by the same choice.
		e := event{"type": evMessage, "text": "add " + newWeb, linkChoiceField: string(links)}
		c.mu.Lock()
		again := string(c.encode([]event{e}))
		c.mu.Unlock()
		if e.links() != links || strings.Contains(again, "add "+newWeb) != (links == LinksKeep) {
			t.Errorf("%s: encoded again: %s", links, again)
		}
		c.Close()
	}
}
