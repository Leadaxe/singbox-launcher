package stateedit

import (
	"encoding/json"
	"fmt"
	"testing"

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
