package aichat

import (
	"strings"
	"testing"
)

// TestPublicLinks — a link to a public site is seen whole. In the words of the
// person and in the address of a subscription a password, a key in the parameters
// and a foreign link inside are labels; in other texts only a password and the
// links already known. The path of any other site is hidden as before. In `sent` a label is `*`.
func TestPublicLinks(t *testing.T) {
	const hidden = "" // the site is not public: the path is not seen
	raw := "https://raw.githubusercontent.com/who/repo/main/list.txt"
	for _, c := range []struct{ link, sent string }{
		{"https://github.com/who/repo/blob/main/a.md?plain=1#L10", "same"},
		{raw, "same"},
		{"https://who.github.io/subs/list.json", "same"},
		{"https://gitlab.com/a/b", "same"},
		{"https://codeberg.org/a/b", "same"},
		{"https://bitbucket.org/a/b", "same"},
		{"https://ru.wikipedia.org/wiki/VPN?action=raw", "same"},
		{"https://ru.m.wikipedia.org/wiki/%D0%AF", "same"},
		{"https://t.me/singbox_launcher/4317", "same"},
		{"https://4pda.to/forum/index.php?showtopic=1#entry2", "same"},
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", "same"},
		{"http://m.youtube.com/watch?v=dQw4w9WgXcQ", "same"},
		{"https://youtu.be/dQw4w9WgXcQ", "same"},
		{"https://play.google.com/store/apps/details?id=a.b", "same"},
		{"https://f-droid.org/packages/a.b/", "same"},
		{"HTTPS://GitHub.COM:443/who/repo", "same"},

		{"https://p.example.com/s/abc", hidden},
		{"https://gist.github.com/s/abc", hidden},
		{"https://gist.githubusercontent.com/s/abc/raw/x.txt", hidden},
		{"https://api.github.com/s/abc", hidden},
		{"https://www.m.github.com/s/abc", hidden},
		{"https://github.com.evil.net/s/abc", hidden},
		{"https://github.com@evil.net/s/abc", hidden},
		{"https://github.com:443@evil.net/s/abc", hidden},
		{`https://github.com\@evil.net/s/abc`, hidden},
		{"https://github.com%2eevil.net/s/abc", hidden},
		{"https://git%68ub.com/s/abc", hidden},
		{"https://notgithub.com/s/abc", hidden},
		{"https://github.io/s/abc", hidden},
		{"https://evilgithub.io/s/abc", hidden},

		{"https://me:pa55word@github.com/a/b", "https://*@github.com/a/b"},
		{raw + "?token=GHSAT0&x=1", raw + "?token=*&x=1"},
		{raw + "?x=1#access_TOKEN=GHSAT0;y=2", raw + "?x=1#access_TOKEN=*;y=2"},
		{raw + "?x=1;api_key=k1&secret=k2&pass=k3&pwd=k4&X-Sig=k5&auth=k6&sessionid=k7&code=k8", raw + "?x=1;api_key=*&secret=*&pass=*&pwd=*&X-Sig=*&auth=*&sessionid=*&code=*"},
		{raw + "?%74oken=GHSAT0&x=1", raw + "?%74oken=*&x=1"},
		{raw + "?access_token=k1&api-key=k2&apiKey=k3&X-Amz-Signature=k4&APIKey=k5&AUTHTOKEN=k6&accessToken=k7&token2=k8&authorization=k9&private_token=k0", raw + "?access_token=*&api-key=*&apiKey=*&X-Amz-Signature=*&APIKey=*&AUTHTOKEN=*&accessToken=*&token2=*&authorization=*&private_token=*"},
		{raw + "?author=a&keyword=b&design=c&monkey=d&encode=e&passage=f&Author=g&X-Amz-Credential=h", "same"},
		{"https://ru.wikipedia.org/wiki/Key%3F_Secret?action=raw", "same"},
		{raw + "?%74ok%zzen=GHSAT0&x=1", raw + "?%74ok%zzen=*&x=1"},
		{"https://ru.wikipedia.org/wiki/%D0%AF%3F_100%25?action=raw", "same"},
		{raw + `?x=1\u0026token=GHSAT0\u0026y=2`, raw + `?x=1\u0026token=*\u0026y=2`},
		{"https://github.com/login?to=%2Fa%3Ftoken%3DGHSAT0&x=1", "https://github.com/login?to=%2Fa%3Ftoken%3D*&x=1"},

		{"https://t.me/proxy?server=a.io&port=1&secret=ee1234567890", "same"},
		{"tg://proxy?server=a.io&port=1&secret=ee1234567890", "same"},
		{"TG://proxy?server=a.io&port=1&secret=ee1234567890", "same"},
		{"https://who.github.io/c?url=https%3A%2F%2Ft.me%2Fproxy%3Fsecret%3Dee12", "same"},
		{"https://t.me/socks?server=a.io&port=1&user=u&pass=p4ss", "same"},
		{"https://t.me/a?token=GHSAT0&x=1", "same"},
		{"https://me:pa55word@t.me/proxy?secret=ee12", "https://*@t.me/proxy?secret=ee12"},
		{"https://t.me/share/url?url=https://sub.example/k3y&secret=ee12", "https://t.me/share/url?url=*&secret=ee12"},
		{"https://t.me/share/url?url=https%3A%2F%2Fsub.example%2Fk3y", "https://t.me/share/url?url=*"},
		{"https://t.me/share/url?url=tg://proxy?server=a.io%26secret=dd34", "same"},
		{"https://who.github.io/c?key=1&url=tg%3A%2F%2Fproxy%3Fsecret%3Ddd34", "https://who.github.io/c?key=*&url=tg%3A%2F%2Fproxy%3Fsecret%3Ddd34"},
		{"https://t.me.evil.net/s/abc", hidden},
		{"tg://resolve?domain=lxbox", "same"},
		{"tg://msg_url?url=https://sub.example/k3y&secret=ee12", "same"},
		{"tg://msg_url?url=https%3A%2F%2Fsub.example%2Fk3y", "same"},

		{"https://who.github.io/c?url=https://sub.example/k3y&x=1", "https://who.github.io/c?url=*&x=1"},
		{"https://who.github.io/c?url=https%3A%2F%2Fsub.example%2Fk3y&x=1", "https://who.github.io/c?url=*&x=1"},
		{"https://who.github.io/c?url=https%253a%252f%252fsub.example%252fk3y", "https://who.github.io/c?url=*"},
		{"https://who.github.io/#vless://k3y@sub.example:443", "https://who.github.io/#*"},
		{"https://who.github.io/c?url=https://github.com/a,https://sub.example/k3y", "https://who.github.io/c?url=https://github.com/a,*"},
		{"https://who.github.io/c?key=k1,https://sub.example/k3y&x=1", "https://who.github.io/c?key=*&x=1"},
		{"https://who.github.io/c?url=https%3A%2F%2Fme%3Apw%40github.com%2Fa", "https://who.github.io/c?url=*"},
		{"https://who.github.io/c?url=https%3A%2F%2Fgithub.com%2Fa&x=https://t.me/b", "same"},
	} {
		for _, where := range []string{"message", "text", "subscription", "answer"} {
			if c.sent == hidden && where == "text" {
				continue // a text hides the subscriptions it knows
			}
			l := newSecretLabelsWith("⟦testtest⟧")
			var sent string
			switch where {
			case "message", "text":
				mask := l.maskText
				if where == "message" {
					mask = func(s string) string { return l.maskWords(s, LinksByLook) }
				}
				sent = strings.TrimSuffix(strings.TrimPrefix(mask("see "+c.link+" now"), "see "), " now")
			case "subscription":
				doc := l.mask(map[string]any{"kind": "subscription", "url": c.link, "note": "GET " + c.link})
				sent = doc.(map[string]any)["url"].(string)
				if c.sent != hidden && doc.(map[string]any)["note"] != "GET "+sent {
					t.Errorf("the journal: %v, want as in the address: %s", doc, sent)
				}
			case "answer":
				if c.sent == hidden {
					continue
				}
				sent = l.mask(map[string]any{"rules": []any{c.link}}).(map[string]any)["rules"].([]any)[0].(string)
			}
			want := c.sent
			if (where == "text" || where == "answer") && !hasLogin(c.link) {
				want = "same" // not written by the person: only known keys are hidden
			}
			if want == "same" {
				want = c.link
				if len(l.all) != 0 {
					t.Errorf("%s: a public address has a label: %s", where, c.link)
				}
			}
			got := l.labelRe.ReplaceAllString(sent, "*")
			if want == hidden {
				if strings.Contains(got, "abc") {
					t.Errorf("%s: the path is seen: %s", where, got)
				}
			} else if got != want {
				t.Errorf("%s: %s\n got %s\nwant %s", where, c.link, got, want)
			}
			if back, err := l.restoreBody(sent); err != nil || back != c.link {
				t.Errorf("%s: came back as %v %v, want %s", where, back, err, c.link)
			}
		}
	}

	// What is a secret by itself is hidden inside tg:// too: the address of a known
	// subscription, an encoded link to a server in a message.
	known := newSecretLabels()
	known.mask(map[string]any{"kind": "subscription", "url": "https://sub.example/k3yk3y"})
	for _, link := range []string{"tg://msg_url?url=https://sub.example/k3yk3y", "tg://msg_url?url=https%3A%2F%2Fsub.example%2Fk3yk3y",
		"tg://msg_url?url=vless%3A%2F%2Fk3yk3y%40sub.example%3A443"} {
		if sent := known.maskWords(link, LinksByLook); strings.Contains(sent, "k3yk3y") || !strings.HasPrefix(sent, "tg://msg_url?url=") {
			t.Errorf("a known secret in tg://: %s", sent)
		}
	}

	// The key in the address of a known subscription is hidden in the journal, in
	// the text of an error and in an answer of the API, after a restart too; the
	// key of a link nobody knows and the word itself are seen.
	const token = "GHSAT0AAAA"
	known = newSecretLabels()
	known.mask(map[string]any{"kind": "subscription", "url": raw + "?token=" + token + "&x=1"})
	restarted, err := labelsFromFile(known.toFile(nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []*secretLabels{known, restarted} {
		answer := l.mask(map[string]any{"url": raw + "?token=" + token + "&x=1", "log": []any{"GET " + raw + "?token=" + token + "&x=1 200"},
			"error": `Get "` + raw + "?token=" + token + `&x=1": EOF`})
		if text := string(marshalText(answer)); strings.Contains(text, token) || strings.Count(text, "?token=⟦") != 3 {
			t.Errorf("the key of a known subscription: %s", text)
		}
	}
	said := newSecretLabels()
	said.maskWords("see https://github.com/c?author=Leadaxe12 and "+raw+"?code=singbox-launcher", LinksByLook)
	for _, text := range []string{"by Leadaxe12 of singbox-launcher", "GET " + raw + "?token=" + token} {
		if got := said.maskText(text); got != text {
			t.Errorf("hidden with no reason: %s", got)
		}
	}
	if got := said.maskWords("the words of Leadaxe12", LinksByLook); got != "the words of Leadaxe12" {
		t.Errorf("hidden with no reason: %s", got)
	}
	// A link the person sent is known from then on.
	said.maskWords("see "+raw+"?token="+token, LinksByLook)
	if got := said.maskText("GET " + raw + "?token=" + token + " 200"); strings.Contains(got, token) {
		t.Errorf("the key of a sent link: %s", got)
	}

	// A conversation saved before: the label of a public address still works.
	old := labelsFile{Delimiter: "⟦testtest⟧", Secrets: [][3]string{{"who/repo/main/list.txt", "named", "S"}},
		More: map[int]secretMore{1: {Prefix: "https://raw.githubusercontent.com/"}}}
	l, err := labelsFromFile(old, nil)
	if err != nil {
		t.Fatal(err)
	}
	if back, err := l.restoreBody("https://raw.githubusercontent.com/⟦testtest⟧KEY1⟦testtest⟧"); err != nil || back != raw {
		t.Errorf("the old label: %v %v", back, err)
	}
	if got := l.maskText("GET " + raw); got != "GET "+raw {
		t.Errorf("the address in an old conversation: %s", got)
	}
}
