package aichat

import (
	"context"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
)

// keyLauncher — a launcher that makes keys.
type keyLauncher struct{ slowLauncher }

const (
	madeKey    = "yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk="
	madePublic = "xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg="
	madeUUID   = "0b5b8a5e-6f0c-4c39-9a53-6d2f3f1f7a10"
)

func (l *keyLauncher) Help() []Route {
	return append(l.slowLauncher.Help(), Route{Method: "POST", Path: keysPath, Class: string(ClassRead)})
}

func (l *keyLauncher) Call(ctx context.Context, method, path string, body []byte) (int, string, []byte) {
	if path == keysPath {
		if strings.Contains(string(body), "uuid") {
			return 200, "application/json", []byte(`{"kind":"uuid","uuid":"` + madeUUID + `"}`)
		}
		return 200, "application/json", []byte(`{"kind":"wireguard","private_key":"` + madeKey + `","public_key":"` + madePublic + `"}`)
	}
	return l.slowLauncher.Call(ctx, method, path, body)
}

// TestCreatedKey — a key the assistant made: the person sees it, before and after
// a restart and when it has gone into a server; the chat server and the log get
// only the label, the copy of the conversation the name.
func TestCreatedKey(t *testing.T) {
	var mu sync.Mutex
	var log strings.Builder
	debuglog.SetInternalLogSink(func(_ debuglog.Level, line string) {
		mu.Lock()
		defer mu.Unlock()
		log.WriteString(line + "\n")
	})
	defer debuglog.ClearInternalLogSink()

	s := newStand(t)
	launcher := &keyLauncher{slowLauncher: slowLauncher{guardedLauncher: guardedLauncher{settings: "own;", snapshots: map[string]string{}, vpn: VPNMark{On: true, Starts: 1}}}}
	s.opts.API, s.opts.Guard = launcher, launcher
	s.start()
	s.activate()
	s.c.SetPermissions(Permissions{Logs: true, Config: true, Change: true, Keys: true, API: true})

	s.ask("make keys", answerOf(false, runItem("k", callItem("POST", keysPath, map[string]any{"kind": "wireguard"}), callItem("POST", keysPath, map[string]any{"kind": "uuid"}))), said("Made."))
	s.wait("the keys", func() bool { return idle(s.c.View()) && lastText(s.c.View()) == "Made." })
	sent := s.server.everything()
	if !strings.Contains(sent, madePublic) {
		t.Fatal("the public key did not reach the assistant")
	}
	labels := regexp.MustCompile(`"(?:private_key|uuid)\\?":\\?"([^"\\]*KEY\d+[^"\\]*)`).FindAllStringSubmatch(sent, -1)
	if len(labels) < 2 {
		t.Fatalf("no labels in the answer: %s", sent)
	}
	key, id := labels[0][1], labels[1][1]
	if n := strings.Count(sent, "put its label into your answer word for word"); n < 2 {
		t.Errorf("the assistant is not told that the person sees the key: %d", n)
	}

	// The assistant names them and puts the key into a server.
	s.server.script("add it", answerOf(false, map[string]any{"type": "text", "text": "Private: " + key + "\nID: " + id + "\nPublic: " + madePublic},
		runItem("b", change(`{"private_key":"`+key+`"}`))), said("Done with "+key))
	if !s.c.Send("add it") {
		t.Fatal("not sent")
	}
	s.wait("the server is added", func() bool { return idle(s.c.View()) && strings.HasPrefix(lastText(s.c.View()), "Done with") })
	if !strings.Contains(launcher.now(), madeKey) {
		t.Errorf("the server got something else: %s", launcher.now())
	}

	name := func(k KeyRef) string { return "[" + k.Created + "]" }
	check := func(when string) {
		t.Helper()
		var screen, copied string
		var keys []CreatedKey
		used := false
		for _, e := range s.c.View().Entries {
			screen += e.Present(e.Text, name) + "\n"
			copied += e.PresentToCopy(e.Text, name) + "\n"
			keys = append(keys, e.CreatedKeys(e.Text)...)
			for i, c := range e.Calls {
				for _, u := range c.Uses {
					used = used || u.Created == "private_key"
				}
				if answer, ok := s.c.StepAnswer(e.ID, i); ok && strings.Contains(answer, "public_key") {
					if shown := e.Present(answer, name); !strings.Contains(shown, madeKey) {
						t.Errorf("%s: the unfolded step: %s", when, shown)
					}
				}
			}
		}
		if !strings.Contains(screen, "Private: "+madeKey+"\nID: "+madeUUID) || !strings.Contains(screen, "Done with "+madeKey) {
			t.Errorf("%s: on the screen: %s", when, screen)
		}
		if strings.Contains(copied, madeKey) || strings.Contains(copied, madeUUID) || !strings.Contains(copied, "Private: [private_key]") {
			t.Errorf("%s: in the copy: %s", when, copied)
		}
		if len(keys) < 2 || keys[0] != (CreatedKey{"private_key", madeKey}) || keys[1] != (CreatedKey{"uuid", madeUUID}) {
			t.Errorf("%s: to copy one by one: %+v", when, keys)
		}
		if !used {
			t.Errorf("%s: the card does not say that the key was made here", when)
		}
	}
	check("at once")

	// The settings have the key now: it gets an owner and is shown still.
	state := platform.GetWizardStatePath(s.opts.Layout.Data)
	writeJSONFile(t, state, map[string]any{"sources": []any{map[string]any{
		"kind": "server", "tag": "home", "body": map[string]any{"type": "wireguard", "private_key": madeKey},
	}}})
	defer func() { _ = os.Remove(state) }()
	s.server.script("and now?", said("Still "+key))
	if !s.c.Send("and now?") {
		t.Fatal("not sent")
	}
	s.wait("one more answer", func() bool { return idle(s.c.View()) && strings.HasPrefix(lastText(s.c.View()), "Still") })
	check("with an owner")

	s.start()
	check("after a restart")

	mu.Lock()
	defer mu.Unlock()
	for where, text := range map[string]string{"the chat server": s.server.everything(), "the log": log.String()} {
		for _, secret := range []string{madeKey, madeUUID, strings.ReplaceAll(madeKey, "+", "%2B")} {
			if strings.Contains(text, secret) {
				t.Errorf("a key is in what %s got", where)
			}
		}
	}
}
