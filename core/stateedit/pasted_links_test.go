package stateedit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/state"
)

// A pasted server names another one: a server in the same text stays its detour or
// jump server, a name the text does not have is removed and the server is added.
func TestPastedServerLinks(t *testing.T) {
	const (
		warpKeys = `"server":"162.159.198.2","server_port":443,"profile":"cloudflare","private_key":"cHJpdmF0ZS1rZXk=","public_key":"cHVibGljLWtleQ==","address":["172.16.0.2/32"]`
		socks    = `{"type":"socks","tag":"de","server":"192.0.2.1","server_port":1080}`
	)
	warp := func(tag, more string) string {
		return `{"type":"masque-client","tag":"` + tag + `",` + warpKeys + more + `}`
	}
	proxy := func(tag, more string) string {
		return `{"type":"socks","tag":"` + tag + `","server":"192.0.2.2","server_port":1080` + more + `}`
	}
	for name, c := range map[string]struct {
		input   string
		want    []string // tag → detour / jump server
		removed []string
	}{
		"one, detour":             {proxy("a", `,"detour":"de"`), []string{"a//"}, []string{"a detour de"}},
		"one, handshake":          {warp("w", `,"handshake_detour":"de"`), []string{"w//"}, []string{"w handshake_detour de"}},
		"array, detour gone":      {"[" + proxy("a", `,"detour":"gone"`) + "," + socks + "]", []string{"a//", "de//"}, []string{"a detour gone"}},
		"array, detour here":      {"[" + proxy("a", `,"detour":"de"`) + "," + socks + "]", []string{"a/de/", "de//"}, nil},
		"config, handshake here":  {`{"endpoints":[` + warp("w", `,"handshake_detour":"de"`) + `],"outbounds":[` + socks + `]}`, []string{"de//", "w//de"}, nil},
		"config, handshake gone":  {`{"endpoints":[` + warp("w", `,"handshake_detour":"gone"`) + `],"outbounds":[` + socks + `]}`, []string{"de//", "w//"}, []string{"w handshake_detour gone"}},
		"jump server of a hop":    {`{"endpoints":[` + warp("w", `,"handshake_detour":"b"`) + `],"outbounds":[` + proxy("a", `,"detour":"b"`) + "," + proxy("b", `,"detour":"de"`) + "," + socks + `]}`, []string{"a/b/", "b/de/", "de//", "w//b"}, nil},
		"HTTP/2 and handshake":    {`{"endpoints":[` + warp("w", `,"version":2,"handshake_detour":"de"`) + `],"outbounds":[` + socks + `]}`, []string{"de//", "w//de"}, nil},
		"handshake to direct":     {`{"endpoints":[` + warp("w", `,"handshake_detour":"direct"`) + `],"outbounds":[{"type":"direct","tag":"direct"}]}`, []string{"w//"}, []string{"w handshake_detour direct"}},
		"handshake not for socks": {"[" + proxy("a", `,"handshake_detour":"de"`) + "," + socks + "]", []string{"a//", "de//"}, []string{"a handshake_detour de"}},
		"two configs, same names": {`[{"outbounds":[` + proxy("a", `,"detour":"de"`) + "," + socks + `]},{"outbounds":[` + proxy("c", `,"detour":"de"`) + `]}]`, []string{"a/de/", "de//", "c//"}, []string{"c detour de"}},
	} {
		st := &state.State{}
		res, err := AddServers(st, nil, AddServersRequest{Input: c.input})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(res.Skipped) != 0 {
			t.Errorf("%s: skipped %+v", name, res.Skipped)
		}
		var got, removed []string
		for _, s := range st.Sources {
			detour, jump := "", ""
			if s.Detour != nil {
				detour = s.Detour.Tag
			}
			if s.HandshakeDetour != nil {
				jump = s.HandshakeDetour.Tag
			}
			got = append(got, s.Tag+"/"+detour+"/"+jump)
			var body map[string]any
			_ = json.Unmarshal(s.Body, &body)
			if body["detour"] != nil || body["handshake_detour"] != nil {
				t.Errorf("%s: a link stays in the body %s", name, s.Body)
			}
		}
		for _, l := range res.LinksRemoved {
			removed = append(removed, l.Tag+" "+l.Field+" "+l.Target)
		}
		if fmt.Sprint(got) != fmt.Sprint(c.want) || fmt.Sprint(removed) != fmt.Sprint(c.removed) {
			t.Errorf("%s: servers %v, removed %v; want %v, %v", name, got, removed, c.want, c.removed)
		}
	}
}

// The shared examples of a paste, contract/corpus/paste.
func TestContractCorpusPaste(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "..", "contract", "corpus", "paste", "*.json"))
	if len(files) == 0 {
		t.Fatal("no examples")
	}
	type links struct {
		Detour    []string `json:"detour"`
		Handshake string   `json:"handshake_detour"`
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".json"), func(t *testing.T) {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var c struct {
				Paste   json.RawMessage            `json:"paste"`
				Servers map[string]links           `json:"servers"`
				Removed []subscription.DroppedLink `json:"removed"`
			}
			if err := json.Unmarshal(raw, &c); err != nil {
				t.Fatal(err)
			}
			st := &state.State{}
			res, err := AddServers(st, nil, AddServersRequest{Input: string(c.Paste)})
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Skipped) != 0 {
				t.Errorf("skipped %+v", res.Skipped)
			}
			nodes, hops := map[string]state.Node{}, map[string]bool{}
			for _, s := range st.Sources {
				if s.Kind != state.SourceKindServer || subscription.IsSingboxGroupType(bodyType(s.Body)) {
					continue
				}
				nodes[s.Tag] = s.Node
				if s.Detour != nil {
					hops[s.Detour.Tag] = true
				}
			}
			for tag := range nodes {
				if _, want := c.Servers[tag]; !want && !hops[tag] {
					t.Errorf("extra server %q", tag)
				}
			}
			for tag, want := range c.Servers {
				n, ok := nodes[tag]
				if !ok {
					t.Errorf("no server %q", tag)
					continue
				}
				got := links{}
				if n.HandshakeDetour != nil {
					got.Handshake = n.HandshakeDetour.Tag
				}
				for at := n; at.Detour != nil && len(got.Detour) < 9; at = nodes[at.Detour.Tag] {
					got.Detour = append(got.Detour, at.Detour.Tag)
				}
				if fmt.Sprint(got) != fmt.Sprint(want) {
					t.Errorf("%q: links %+v, want %+v", tag, got, want)
				}
			}
			text := func(list []subscription.DroppedLink) string {
				var out []string
				for _, l := range list {
					out = append(out, l.Tag+" "+l.Field+" "+l.Target)
				}
				sort.Strings(out)
				return fmt.Sprint(out)
			}
			if got, want := text(res.LinksRemoved), text(c.Removed); got != want {
				t.Errorf("removed %s, want %s", got, want)
			}
		})
	}
}

// A server whose detour is in the text but cannot be read is not added, and the
// answer says why; a WARP server is added without such a jump server.
func TestPastedBrokenNeighbour(t *testing.T) {
	const broken = `{"type":"no-such-type","tag":"b","server":"192.0.2.2","server_port":1}`
	st := &state.State{}
	res, err := AddServers(st, nil, AddServersRequest{Input: `[{"type":"socks","tag":"a","server":"192.0.2.1","server_port":1,"detour":"b"},{"type":"socks","tag":"c","server":"192.0.2.3","server_port":1},` + broken + `]`})
	if err != nil || len(res.Added) != 1 || len(res.Skipped) == 0 || res.Skipped[0].Tag != "a" {
		t.Errorf("detour: %v: %+v", err, res)
	}
	st = &state.State{}
	res, err = AddServers(st, nil, AddServersRequest{Input: `[{"type":"masque-client","tag":"w","server":"162.159.198.2","server_port":443,"profile":"cloudflare","private_key":"cHJpdmF0ZS1rZXk=","public_key":"cHVibGljLWtleQ==","address":["172.16.0.2/32"],"handshake_detour":"b"},` + broken + `]`})
	if err != nil || len(res.Added) != 1 || len(res.LinksRemoved) != 1 {
		t.Errorf("handshake_detour: %v: %+v", err, res)
	}
}
