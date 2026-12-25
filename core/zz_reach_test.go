package core

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
)

func zzInputs(set map[string]string) map[string]string {
	const k = "UFJJVkFURUtFWTAwMDAwMDAwMDAwMDAwMDAwMDAwMDA="
	base := map[string]string{"Jc": "4", "Jmin": "40", "Jmax": "70", "S1": "116", "S2": "61", "H1": "1239197098", "H2": "1929999940", "H3": "1499605721", "H4": "992706287", "I1": "<b 0x0001><r 12>"}
	for a, b := range set {
		base[a] = b
	}
	ini, q, js := "[Interface]\nAddress = 10.8.1.2/32\nPrivateKey = "+k+"\n", url.Values{}, map[string]any{}
	for _, a := range []string{"Jc", "Jmin", "Jmax", "S1", "S2", "S3", "S4", "H1", "H2", "H3", "H4", "I1", "I2", "I3", "I4", "I5"} {
		v, ok := base[a]
		if !ok {
			continue
		}
		ini += a + " = " + v + "\n"
		q.Set(strings.ToLower(a), v)
		var n json.Number
		if json.Unmarshal([]byte(v), &n) == nil {
			js[strings.ToLower(a)] = json.RawMessage(v)
		} else {
			js[strings.ToLower(a)] = v
		}
	}
	ini += "\n[Peer]\nPublicKey = " + k + "\nAllowedIPs = 0.0.0.0/0, ::/0\nEndpoint = 203.0.113.7:38291\n"
	js["type"], js["tag"], js["private_key"], js["address"] = "wireguard", "awg", k, []string{"10.8.1.2/32"}
	js["peers"] = []any{map[string]any{"address": "203.0.113.7", "port": 38291, "public_key": k, "allowed_ips": []string{"0.0.0.0/0", "::/0"}}}
	body, _ := json.Marshal(js)
	last, _ := json.Marshal(map[string]string{"config": ini})
	prof, _ := json.Marshal(map[string]any{"containers": []any{map[string]any{"container": "amnezia-awg", "awg": map[string]any{"last_config": string(last)}}}, "defaultContainer": "amnezia-awg", "hostName": "203.0.113.7", "description": "x"})
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.BigEndian, uint32(len(prof)))
	zw := zlib.NewWriter(&buf)
	_, _ = zw.Write(prof)
	_ = zw.Close()
	return map[string]string{
		"conf":  ini,
		"awg":   "awg://" + url.QueryEscape(k) + "@203.0.113.7:38291?publickey=" + url.QueryEscape(k) + "&address=10.8.1.2%2F32&allowedips=0.0.0.0%2F0&" + q.Encode() + "#awg",
		"vpn":   "vpn://" + base64.RawURLEncoding.EncodeToString(buf.Bytes()),
		"subj":  string(body),
	}
}

func TestZZReach(t *testing.T) {
	td := nodeBuildTemplate(t)
	for name, set := range map[string]map[string]string{
		"ok":         {},
		"unknown tag": {"I3": "<c>"},
		"bad arg":    {"I1": "<b zz>"},
		"unclosed":   {"I1": "<b 0x01"},
		"r neg":      {"I1": "<r -1>"},
		"h1=h2":      {"H1": "5", "H2": "5"},
		"h overlap":  {"H1": "5-10", "H2": "10-20"},
		"h1=default h4": {"H1": "4", "H4": ""},
		"h big":      {"H1": "4294967296"},
	} {
		if v, ok := set["H4"]; ok && v == "" {
			delete(set, "H4")
		}
		in := zzInputs(set)
		for _, kind := range []string{"conf", "awg", "vpn", "subj", "hand", "stored"} {
			text := in[kind]
			if kind == "hand" || kind == "stored" {
				text = in["subj"]
			}
			s := state.New()
			s.Directions = []config.Direction{{Tag: "proxy-out", Ref: config.RefTemplate}}
			good := state.NewServerSource("good", json.RawMessage(`{"type":"http","server":"127.0.0.1","server_port":9}`))
			good.ID = state.MakeULID()
			s.Sources = append(s.Sources, good)
			if kind == "hand" {
				mat, err := config.MaterializeServerNode("", json.RawMessage(text))
				if err != nil {
					t.Logf("%-14s %-5s refused: %v", name, kind, err)
					continue
				}
				text = string(mat.Body)
			}
			if kind == "hand" || kind == "stored" {
				src := state.NewServerSource("awg", json.RawMessage(text))
				src.ID, src.Origin = state.MakeULID(), &state.Origin{Kind: state.OriginKindSingbox, Raw: text}
				s.Sources = append(s.Sources, src)
			} else {
				mat, err := config.MaterializeSubscriptionBody("01REACH0000000000000000000", []byte(text), nil, 0)
				if err != nil {
					t.Logf("%-14s %-5s parse: %v", name, kind, err)
					continue
				}
				src := state.NewSubscriptionSource("s", "https://x.invalid/")
				src.ID = "01REACH0000000000000000000"
				state.MergeSubscriptionNodes(&src, &state.SubFetchMaterial{Nodes: mat.Nodes}, true)
				s.Sources = append(s.Sources, src)
			}
			_, nodes, codes := buildStateForCore(t, td, "1.14.11-lx.61", s)
			res := "NOT in the config"
			for _, n := range nodes {
				if n["type"] == "wireguard" {
					res = fmt.Sprintf("IN the config h1=%v h2=%v h4=%v i1=%v i3=%v", n["h1"], n["h2"], n["h4"], n["i1"], n["i3"])
				}
			}
			t.Logf("%-14s %-5s %s %v", name, kind, res, codes)
		}
	}
}
