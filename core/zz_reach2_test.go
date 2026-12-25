package core

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
)

func TestZZReachGraph(t *testing.T) {
	td := nodeBuildTemplate(t)
	for _, text := range []string{
		`{"type":"http","server":"127.0.0.1","server_port":9,"detour":"nope"}`,
		`{"type":"http","server":"127.0.0.1","server_port":9,"detour":"x"}`,
		`{"type":"selector","outbounds":["nope"]}`,
		`{"type":"urltest","outbounds":["nope"]}`,
		`{"type":"chain","outbounds":["good","nope"]}`,
		`{"type":"chain","outbounds":["good"]}`,
		`{"type":"chain","outbounds":["good","x"]}`,
		`{"type":"chain-hop","outbound":"good"}`,
		`{"type":"wireguard","private_key":"UFJJVkFURUtFWTAwMDAwMDAwMDAwMDAwMDAwMDAwMDA=","address":["10.8.1.2/32"],"detour":"nope","peers":[{"address":"1.1.1.1","port":1,"public_key":"UFJJVkFURUtFWTAwMDAwMDAwMDAwMDAwMDAwMDAwMDA=","allowed_ips":["0.0.0.0/0"]}]}`,
	} {
		for _, stored := range []bool{false, true} {
			s := state.New()
			s.Directions = []config.Direction{{Tag: "proxy-out", Ref: config.RefTemplate}}
			good := state.NewServerSource("good", json.RawMessage(`{"type":"http","server":"127.0.0.1","server_port":9}`))
			good.ID = state.MakeULID()
			body := text
			if !stored {
				mat, err := config.MaterializeServerNode("", json.RawMessage(text))
				if err != nil {
					t.Logf("%.70s | refused on input: %v", text, err)
					continue
				}
				body = string(mat.Body)
			}
			src := state.NewServerSource("x", json.RawMessage(body))
			src.ID, src.Origin = state.MakeULID(), &state.Origin{Kind: state.OriginKindSingbox, Raw: text}
			s.Sources = append(s.Sources, good, src)
			_, nodes, codes := buildStateForCore(t, td, "1.14.11-lx.61", s)
			raw, _ := json.Marshal(nodes["x"])
			t.Logf("%.70s | stored=%v | %.200s | %v", text, stored, raw, codes)
		}
	}
}
