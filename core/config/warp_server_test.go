package config

import (
	"strconv"
	"testing"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/warp"
)

// Сервер WARP за шлюзом NAT64 с detour уходит в конфиг с MTU, который помещается в
// другой WARP — и когда detour общий у папки; прямой сервер (и через другой WARP),
// сервер без detour и меньшее своё значение не меняются.
func TestWarpBehindGatewayFitsDetour(t *testing.T) {
	gateway := warp.ServerLists{}.Gateways()[0].Host
	node := func(tag, host string, mtu float64, detour bool) configtypes.CanonicalNode {
		n := canonServerNode(tag, tag, "x.example", 443)
		n.Body = []byte(`{"type":"wireguard","address":["172.16.0.2/32","fd01::2/128"],"private_key":"cHJpdmF0ZWtleXByaXZhdGVrZXlwcml2YXRla2V5MDA=","mtu":` + strconv.Itoa(int(mtu)) +
			`,"peers":[{"address":"` + host + `","port":2408,"public_key":"` + warpPeerPublicKey + `","allowed_ips":["0.0.0.0/0","::/0"]}]}`)
		if detour {
			n.Detour = &configtypes.NodeLink{FolderID: "F1", Tag: "bridge"}
		}
		return n
	}
	inherits := canonFolder("F2", "", "", node("inherits", gateway, 1280, false), node("inherits-small", gateway, 1100, false),
		node("inherits-direct", "162.159.192.1", 1280, false))
	inherits.Canonical.FolderDetour = &configtypes.NodeLink{FolderID: "F1", Tag: "bridge"}
	res := runCanonicalBuild(t, []ProxySource{canonFolder("F1", "", "",
		node("bridge", "162.159.192.1", 1280, false), node("behind", gateway, 1280, true), node("small", gateway, 1100, true),
		node("alone", gateway, 1280, false), node("direct", "162.159.192.1", 1280, true)), inherits}, nil)
	res.OutboundsJSON = res.EndpointsJSON // WireGuard — endpoint
	for tag, want := range map[string]float64{"bridge": 1280, "behind": 1200, "small": 1100, "alone": 1280, "direct": 1280,
		"inherits": 1200, "inherits-small": 1100, "inherits-direct": 1280} {
		if got := emittedObject(t, res, tag)["mtu"]; got != want {
			t.Errorf("%s: mtu %v, want %v", tag, got, want)
		}
	}
}
