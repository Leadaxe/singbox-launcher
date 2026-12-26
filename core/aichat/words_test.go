package aichat

import (
	"encoding/base64"
	"net/http"
	"reflect"
	"strconv"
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
	newWGLink = "wireguard://" + "bmV3IHByaXZhdGUga2V5IG9mIGEgbGluayBmaWxlISE%3D" + "@new.example-5.com:51820?publickey=cHVibGljIGtleSBvZiBhIHBlZXIgb2YgYSBsaW5rISE%3D&address=10.0.0.2%2F32#wg"
	newSS     = "ss://YWVzLTI1Ni1nY206bmV3c3NwYXNzd29yZA==@new.example-6.com:8388#ss"
	newPEM    = "-----BEGIN PRIVATE KEY-----\nTkVXUEVNS0VZ\n-----END PRIVATE KEY-----"
)

// vmessLink — a link to a server with everything in base64.
func vmessLink(uuid, name string) string {
	return "vmess://" + base64.StdEncoding.EncodeToString([]byte(`{"v":"2","ps":"`+name+`","add":"new.example-7.com","port":"443","id":"`+uuid+`","aid":"0","net":"tcp","tls":"tls"}`))
}

// TestNewLinks — which links the person is asked about. Asking changes nothing:
// the window was closed, the next time the question is the same.
func TestNewLinks(t *testing.T) {
	const knownUUID = "99999999-3333-4444-8555-666666666666"
	l := newSecretLabels()
	l.mask(map[string]any{"kind": "subscription", "name": "S", "url": testSubURL})
	l.mask(map[string]any{"type": "vless", "tag": "n", "server": "a.example-1.com", "uuid": knownUUID})
	l.collectValue(testOwnKey, OriginOther, "")
	noName := strings.Split(testSubURL, "#")[0]
	before := string(marshalText(l.toFile(nil)))
	for round := 0; round < 2; round++ {
		for _, c := range []struct {
			text string
			want []string
		}{
			// New: web links and links to servers, each one once.
			{newWeb, []string{newWeb}}, {newGist, []string{newGist}}, {"see " + newSigned + ".", []string{newSigned}},
			{"clash://install-config?url=https%3A%2F%2Fsub.example%2Fk3y", []string{"clash://install-config?url=https%3A%2F%2Fsub.example%2Fk3y"}},
			{newVLESS, []string{newVLESS}}, {newWGLink, []string{newWGLink}}, {newSS, []string{newSS}}, {vmessLink(newUUID, "a"), []string{vmessLink(newUUID, "a")}},
			{newVLESS + "\n" + newWeb + " " + newVLESS, []string{newVLESS, newWeb}},
			// Known: a subscription by its address, a server by its key.
			{testSubURL + " " + testOwnKey, nil}, {noName, nil}, {testSubURL + "-other", nil}, {noName + "9", []string{noName + "9"}},
			{"vless://" + knownUUID + "@other.example-1.com:443?type=ws#x", nil}, {vmessLink(knownUUID, "b"), nil},
			// Not a link: hidden by its look.
			{newConf + newJSON + "\n" + newPEM, nil},
			// Public sites: only with a password, a key or another link inside.
			{"https://github.com/a/b https://example.com https://t.me/proxy?secret=ee12 tg://proxy?server=a&secret=ee12 hello", nil},
			{"https://me:pw@github.com/a", []string{"https://me:pw@github.com/a"}}, {newLogin, []string{newLogin}},
			{"https://who.github.io/c?url=" + newWeb, []string{"https://who.github.io/c?url=" + newWeb}},
		} {
			if got := l.newLinks(c.text); !reflect.DeepEqual(got, c.want) {
				t.Errorf("round %d: new links in %q: %q", round, c.text, got)
			}
		}
	}
	if after := string(marshalText(l.toFile(nil))); after != before {
		t.Errorf("a question changed the table:\n%s\n%s", before, after)
	}
	// Nor does a message that went without a question make a link known.
	l.maskWords(newWeb+" "+newVLESS, false)
	if got := l.newLinks(newWeb + " " + newVLESS); len(got) != 2 {
		t.Errorf("known from the words of the person: %q", got)
	}
}

// TestLinkChoice — an answer holds for its links till the end of the conversation,
// after a restart too; what is not a link is hidden by its look under any answer.
func TestLinkChoice(t *testing.T) {
	vmess := vmessLink(newUUID, "a")
	links := []string{newVLESS, newWeb, newGist, newSigned, newLogin, newWGLink, newSS, vmess}
	all := strings.Join(links, " ")
	rest := newConf + newJSON + "\n" + newPEM
	known := testSubURL + " " + testOwnKey
	text := all + "\n" + rest + "\n" + known
	for _, choice := range []LinkChoice{LinksKeep, LinksCut, "permission"} {
		l := newSecretLabels()
		l.mask(map[string]any{"kind": "subscription", "name": "S", "url": testSubURL})
		l.collectValue(testOwnKey, OriginOther, "")
		d := l.delimiter
		open := choice == "permission"
		if !open {
			l.decide(text, choice)
		}
		url := func(n int) string { return d + "URL" + strconv.Itoa(n) + d }
		want := all
		if choice == LinksCut {
			want = ""
			for i := range links {
				want += " " + url(i+1)
			}
			want = want[1:]
		}
		sent := l.maskWords(text, open)
		if !strings.HasPrefix(sent, want+"\n") {
			t.Errorf("%s: sent\n%s\nwant\n%s", choice, sent, want)
		}
		for _, s := range []string{newWG, "newjsonpassword", "TkVXUEVNS0VZ", "abcdef0123456789", testOwnKey} {
			if strings.Contains(sent, s) {
				t.Errorf("%s: seen: %s", choice, s)
			}
		}
		for _, s := range []string{"Endpoint = new.example-3.com:51820", "https://sub.example-9.com/" + d + "KEY"} {
			if !strings.Contains(sent, s) {
				t.Errorf("%s: not seen: %s", choice, s)
			}
		}
		if back, err := l.restoreBody(sent); err != nil || back != text {
			t.Errorf("%s: came back as\n%q %v\nwant\n%q", choice, back, err, text)
		}

		for round := 0; round < 3; round++ { // the last ones are after a restart
			// A log with the same link does not make it known.
			log := l.maskText("GET " + newWeb + ": timeout; " + newVLESS + " " + vmess)
			if seen := strings.Contains(log, newUUID) || strings.Contains(log, vmess); seen {
				t.Errorf("%s: a key in a log: %s", choice, log)
			}
			if cut := strings.HasPrefix(log, "GET "+url(2)+": timeout; "+url(1)); cut != (choice == LinksCut) {
				t.Errorf("%s: a link in a log: %s", choice, log)
			}
			if got := l.newLinks(all); (len(got) != 0) != open {
				t.Errorf("%s: asked again: %q", choice, got)
			}
			if got := l.newLinks(all + "9"); len(got) == 0 {
				t.Errorf("%s: no question about another link", choice)
			}
			if got := l.maskWords(text, open); got != sent {
				t.Errorf("%s: another text:\n%s\n%s", choice, got, sent)
			}
			// An answer is stronger than the permission given later.
			if got := l.maskWords(all, true); got != want {
				t.Errorf("%s: with the permission: %s", choice, got)
			}
			again, err := labelsFromFile(l.toFile(nil), nil)
			if err != nil {
				t.Fatal(err)
			}
			l = again
		}

		// A conversation begun again by the server goes on with the same words.
		next := newSecretLabelsWith(d)
		next.takeAnswers(l, text)
		if got := next.maskWords(all, open); got != want {
			t.Errorf("%s: in the next conversation: %s", choice, got)
		}

		// In the settings now: a known key, but a label given before stays.
		doc := string(marshalText(l.mask([]any{map[string]any{"kind": "subscription", "name": "New", "url": newWeb}, map[string]any{"kind": "server", "tag": "n", "raw": newVLESS}})))
		got := l.maskWords(newWeb+" "+newVLESS, open)
		if strings.Contains(got+doc, newUUID) || strings.Contains(got+doc, "newpath") {
			t.Errorf("%s: a key of the settings: %s %s", choice, got, doc)
		}
		if choice == LinksCut && (got != url(2)+" "+url(1) || !strings.Contains(doc, `"`+url(2)+`"`) || !strings.Contains(doc, `"`+url(1)+`"`)) {
			t.Errorf("cut: another label after it was added: %s %s", got, doc)
		}
		if choice != LinksCut && (!strings.Contains(got, "https://new.example-2.com/"+d+"KEY") || !strings.Contains(got, "@new.example-1.com")) {
			t.Errorf("%s: after it was added: %s", choice, got)
		}
		if len(l.newLinks(newWeb+" "+newVLESS)) != 0 {
			t.Errorf("%s: a question about a link of the settings", choice)
		}
		again, err := labelsFromFile(l.toFile(nil), nil)
		if err != nil {
			t.Fatal(err)
		}
		if quoted := encodeComponent(newWeb); choice == LinksCut && (l.maskText(quoted) != url(2) || again.maskText(quoted) != url(2)) {
			t.Errorf("cut: another label in another spelling: %s %s", l.maskText(quoted), again.maskText(quoted))
		}
		if choice != LinksCut {
			continue
		}

		api, err := l.restoreAPI("/x?u=" + encodeComponent(url(2)))
		if err != nil || api != "/x?u="+encodeComponent(newWeb) {
			t.Errorf("a link in a path: %s %v", api, err)
		}
		uses, err := l.usesOf("/x", map[string]any{"url": url(2), "password": d + "KEY1" + d})
		if err != nil || len(uses) != 2 || uses[1].LinkNo != 2 || uses[1].Host != "new.example-2.com" {
			t.Errorf("the keys of a call: %+v %v", uses, err)
		}
		if _, err := l.restoreBody(url(77)); err == nil || !strings.Contains(err.Error(), "URL77") {
			t.Errorf("an unknown label: %v", err)
		}
		if got := l.present("add "+url(2), false, false, func(k KeyRef) string { return "link " + string(k.Origin) }); got != "add link message" {
			t.Errorf("on the screen: %s", got)
		}
	}

	// A link the person chose to send may hold a key of the settings; a link inside
	// JSON is a link too.
	l := newSecretLabels()
	l.collectValue(testOwnKey, OriginOther, "")
	d := l.delimiter
	web, node := newWeb+"?t="+testOwnKey, "vless://"+testOwnKey+"@h.example:443?password=newpassword1"
	msg := `{"url_at_fetch":"` + newWeb + `","password":"newjsonpassword"} ` + web + " " + node
	l.decide(msg, LinksKeep)
	key := func(n string) string { return d + "KEY" + n + d }
	got := l.maskWords(msg, false)
	if !strings.HasPrefix(got, `{"url_at_fetch":"`+newWeb+`","password":"`+d) || !strings.Contains(got, newWeb+"?t="+key("1")) || strings.Contains(got, testOwnKey) || strings.Contains(got, "newjsonpassword") {
		t.Errorf("a known key in a link: %s", got)
	}
}

// TestLinkChoiceIsKept — the way of the window: the question, the answer, the
// permission; a repeat after a lost answer and after a restart is the same
// request; the link behind URL1 goes into the settings.
func TestLinkChoiceIsKept(t *testing.T) {
	for _, c := range []struct {
		name   string
		perm   Permissions
		choice LinkChoice
		asked  bool
		whole  bool
	}{
		{"keep", Permissions{Config: true, Change: true}, LinksKeep, true, true},
		{"cut", Permissions{Config: true, Change: true}, LinksCut, true, false},
		{"permission", Permissions{Config: true, Change: true, Links: true}, LinksByLook, false, true},
		{"bypass", Permissions{Bypass: true}, LinksByLook, false, true},
	} {
		layout := paths.Layout{Data: paths.DataDir(t.TempDir())}
		writeJSONFile(t, platform.GetWizardStatePath(layout.Data), map[string]any{"sources": []any{}})
		api, server := &fakeAPI{state: []byte(`{}`)}, &lineServer{}
		start := func() *Controller {
			c := New(Options{API: api, Transport: server, Layout: layout, Host: Host{Version: "test", Locale: func() string { return "en" }}})
			c.Load()
			return c
		}
		chat := start()
		if r := chat.Activate("ABCD-EFGH-JKMN"); !r.OK {
			t.Fatalf("activation: %+v", r)
		}
		ready := func(v View) bool { return idle(v) && v.CanWrite }
		waitFor(t, chat, "the greeting", func(v View) bool { return ready(v) && len(server.all()) == 1 })
		chat.SetPermissions(c.perm)
		text := "add " + newWeb + " " + newVLESS
		for i := 0; i < 2; i++ { // closed the window, sent again
			if got := chat.NewLinks("", text); (len(got) == 2) != c.asked || !c.asked && len(got) != 0 {
				t.Errorf("%s: the question %d: %q", c.name, i, got)
			}
		}
		server.down.Store(true)
		n := len(server.all())
		if !chat.SendWith("", text, c.choice) {
			t.Fatal("the message was not taken")
		}
		if got := chat.NewLinks("", text); len(got) != 0 { // the message may be on its way
			t.Errorf("%s: asked again: %q", c.name, got)
		}
		waitFor(t, chat, "the lost answer", func(v View) bool { return !v.Busy && len(server.all()) > n })
		// The permission taken back later is for later messages.
		chat.SetPermissions(Permissions{Config: true, Change: true})
		if err := chat.store.flush(); err != nil {
			t.Fatal(err)
		}
		chat.Close()
		first := server.all()[n]
		if strings.Contains(first, text) != c.whole || strings.Contains(first, "URL2") == c.whole || strings.Contains(first, linksOpenField) {
			t.Errorf("%s: sent: %s", c.name, first)
		}

		server.down.Store(false)
		api.calls = nil
		chat = start()
		if got := chat.NewLinks("", text); (len(got) == 0) != c.asked {
			t.Errorf("%s: the question after a restart: %q", c.name, got)
		}
		sent := newWeb
		if !c.whole {
			sent = chat.now.labels.delimiter + "URL1" + chat.now.labels.delimiter
		}
		server.script(answerOf(false, runItem("b", callItem("PATCH", "/state/servers", map[string]any{"url": sent}))), answerOf(true))
		n = len(server.all())
		chat.Retry()
		waitFor(t, chat, "the change", func(v View) bool { return ready(v) && len(server.all()) >= n+2 })
		all := server.all()
		if all[n] != first {
			t.Errorf("%s: the repeat is another request:\n%s\n%s", c.name, all[n], first)
		}
		if made := api.made("PATCH /state/servers "); len(made) != 1 || !strings.Contains(made[0], `"`+newWeb+`"`) {
			t.Errorf("%s: the settings got %q", c.name, made)
		}
		// A message put into a new step is the same; the event is not changed.
		e := event{"type": evMessage, "text": text, linksOpenField: c.perm.sendsLinks()}
		chat.mu.Lock()
		again := string(chat.now.encode([]event{e}))
		chat.mu.Unlock()
		if e.linksOpen() != c.perm.sendsLinks() || e["text"] != text || strings.Contains(again, text) != c.whole {
			t.Errorf("%s: encoded again: %s", c.name, again)
		}
		// The server has forgotten the conversation: the words go into a new one by
		// the same answer.
		if c.asked {
			server.script(`{"v":1,"error":{"code":"unknown_conversation","message":"m"}}`)
			n = len(server.all())
			if !chat.SendWith("", text, LinksByLook) {
				t.Fatal("the message was not taken")
			}
			waitFor(t, chat, "a new conversation", func(v View) bool { return ready(v) && len(server.all()) >= n+2 })
			if got := server.all()[n+1]; strings.Contains(got, text) != c.whole || strings.Contains(got, "URL2") == c.whole {
				t.Errorf("%s: in a new conversation: %s", c.name, got)
			}
		}
		chat.Close()
	}

	// A file of an older build has no such permission: it is off.
	s := newStore(paths.Layout{Data: paths.DataDir(t.TempDir())})
	if err := s.write(deviceFileName, []byte(`{"active":true,"token":"t","permissions":{"bypass":false,"logs":true}}`)); err != nil {
		t.Fatal(err)
	}
	if p := s.readDevice().Permissions; p.Links || p.sendsLinks() || !p.Logs || defaultPermissions().Links {
		t.Errorf("the permission of an old file: %+v", p)
	}
	st := newDeviceState()
	st.Token, st.Permissions = "t", Permissions{Links: true}
	s.writeDevice(st)
	if err := s.flush(); err != nil || !s.readDevice().Permissions.Links {
		t.Errorf("the permission is not kept: %v", err)
	}
}

// TestCutLinkOnTheScreen — the person sees the link that was cut out, a key goes
// by its name, both in one text.
func TestCutLinkOnTheScreen(t *testing.T) {
	const link, key = "https://sub.example.com/abcdef123456", "0123456789abcdef-key"
	l := newSecretLabels()
	l.decide("add "+link, LinksCut)
	l.mu.Lock()
	k := l.register(keyID{value: key}, keyOwner{origin: OriginNamed, name: "Home"}, nil)
	l.mu.Unlock()
	text := l.maskText("err " + link + " " + key)
	if strings.Contains(text, link) || strings.Contains(text, key) || !strings.Contains(text, "URL1") || !strings.Contains(text, k.name()) {
		t.Fatalf("sent: %q", text)
	}
	name := func(k KeyRef) string { return "[" + k.Owner + "]" }
	if got := (Entry{labels: l}).Present(text, name); got != "err "+link+" [Home]" {
		t.Errorf("on the screen: %q", got)
	}
	l.mu.Lock()
	body := map[string]any{"url": l.label(l.byURL[link]), "key": l.label(k)}
	l.mu.Unlock()
	uses, err := l.usesOf("/state/servers", body)
	if err != nil || len(uses) != 2 {
		t.Fatalf("uses: %+v %v", uses, err)
	}
	for _, u := range uses {
		if want := map[bool]string{true: link}[u.LinkNo > 0]; u.Link != want {
			t.Errorf("on the card: %+v", u)
		}
	}
}
