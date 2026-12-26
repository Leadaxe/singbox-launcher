package core_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode"

	"singbox-launcher/core"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
	"singbox-launcher/ui/configurator/business"
)

// TestServerBodyThroughTheAPI — содержимое сервера меняется на месте: вызов →
// запись состояния → собранный конфиг. Прочие поля, detour, флаги, место и ссылки
// целы, запись — та же, что у окна, отказ ничего не пишет; то же у машины.
func TestServerBodyThroughTheAPI(t *testing.T) {
	prevVer := config.CoreVersionProbe
	config.CoreVersionProbe = func() string { return "1.15.0-lx.1-rc.13" }
	t.Cleanup(func() { config.CoreVersionProbe = prevVer })
	// Окно по-русски, ответы API — по-английски.
	lang := locale.GetLang()
	locale.LoadExternalLocales(filepath.Join("..", "bin", "locale"))
	locale.SetLang("ru")
	t.Cleanup(func() { locale.SetLang(lang) })
	td, err := template.LoadTemplateData(paths.Layout{App: paths.AppDir(".."), Data: paths.DataDir(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	f := &buildFacade{path: filepath.Join(t.TempDir(), "state.json"), td: td}
	srv, err := debugapi.NewServer(f)
	if err != nil {
		t.Fatal(err)
	}
	machineDir := paths.DataDir(t.TempDir())
	if err := os.MkdirAll(machineDir.Bin(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(machineDir.Bin(), "remote-daemons.json"), []byte(`[{"id":"m1","name":"m1","addr":"127.0.0.1:1"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	registry := services.NewRemoteRegistry(machineDir)
	srv.EnableRemote(&debugapi.RemoteAPI{Registry: registry, Pool: services.NewTransportPool(registry), DataDir: machineDir})
	api := srv.Handler()

	const (
		uuid   = "11111111-2222-4333-8444-555555555555"
		pbk    = "jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0"
		vless  = "vless://" + uuid + "@a.example.com:443?security=reality&sni=www.example.com&fp=firefox&pbk=" + pbk + "&sid=ab&flow=xtls-rprx-vision&type=tcp#V"
		conf   = "[Interface]\nPrivateKey = 2BfWIBWcDEZnpn/iMT272pAFH0lmX+ix1xHP4QDM+28=\nAddress = 10.2.0.2/32\nMTU = 1300\n\n[Peer]\nPublicKey = tw0rM/g0IiZKM+Hz0T7jJTSDk8aiOgGEUuG6NkR2mik=\nAllowedIPs = 0.0.0.0/0\nEndpoint = 198.51.100.7:51820\n"
		trojan = "trojan://pw@t.example.com:443?sni=t.example.com#T"
	)
	seed := func(st *state.State) error {
		node := func(raw string) state.Node {
			n := state.Node{Kind: state.SourceKindServer, Enabled: true, Origin: &state.Origin{}}
			if err := stateedit.RebuildBody(&n, raw); err != nil {
				t.Fatal(err)
			}
			return n
		}
		v := state.Source{ID: "V", Node: node(vless)}
		v.Tag, v.Detour = "V", &state.NodeLink{Tag: "Hop"}
		hop := state.Source{ID: "HOP", Node: node(trojan)}
		hop.Tag = "Hop"
		ts := state.Source{ID: "TS", Node: node(`{"type":"tailscale","auth_key":"tskey-auth-x","hostname":"mac","exit_node":"gw","exit_node_allow_lan_access":true}`)}
		ts.Tag, ts.DisableTaildropAutosave = "TS", true
		work := state.NewFolderSource("Work")
		work.ID = "WORK"
		w := node(conf)
		w.Tag, w.AllowLocal, w.Origin.SubURL = "W", true, "https://sub.example/abc"
		work.Nodes = []state.Node{w}
		sub := state.NewSubscriptionSource("Provider", "https://sub.example/abc")
		s1 := node(trojan)
		s1.Tag = "s1"
		sub.Nodes = []state.Node{s1, {Kind: state.SourceKindAuto, Tag: "auto", Enabled: true, Group: &state.AutoGroup{GroupType: "urltest"}}}
		st.Sources = []state.Source{v, hop, ts, work, sub}
		st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
		num := 1000
		st.Rules = append(state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets)), state.Rule{Kind: state.RuleKindInline, Name: "to it", Enabled: true, Num: &num,
			Body: json.RawMessage(`{"domain_suffix":["kept.example"],"outbound":"V"}`)})
		return nil
	}
	if err := state.UpdateOrCreate(f.path, seed); err != nil {
		t.Fatal(err)
	}

	type object = map[string]any
	call := func(want int, method, path, body string) object {
		t.Helper()
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		var out object
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != want {
			t.Fatalf("%s %s %s: %d %s, want %d", method, path, body, rec.Code, rec.Body, want)
		}
		return out
	}
	patch := func(path string, fields object) object {
		t.Helper()
		body, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		out := call(200, "PATCH", path, string(body))
		answer, _ := json.Marshal(out)
		t.Log("PATCH", path, string(body), "→", string(answer))
		return out
	}
	node := func(file, tag, folder string) state.Node {
		t.Helper()
		st, err := state.Load(file)
		if err != nil {
			t.Fatal(err)
		}
		_, n, err := stateedit.GetNode(st, state.SourceKindServer, tag, folder)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	bodyMap := func(raw json.RawMessage) object {
		t.Helper()
		var m object
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	// built — запись сервера в собранном конфиге.
	built := func(file, tag string) object {
		t.Helper()
		raw := core.BuildSavedState(t, file, td)
		var cfg struct{ Outbounds, Endpoints []object }
		if err := json.Unmarshal(raw, &cfg); err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), "kept.example") != 1 {
			t.Error("the rule is not in the config")
		}
		for _, o := range append(cfg.Outbounds, cfg.Endpoints...) {
			if o["tag"] == tag {
				return o
			}
		}
		t.Fatalf("%q is not in the config", tag)
		return nil
	}
	// asWindow — тот же сервер, если поля формы изменить в окне.
	asWindow := func(n state.Node, fields map[string]string) state.Node {
		t.Helper()
		ob, before := bodyMap(n.Body), n.Body
		model, err := business.NewNodeFormModel(stateedit.SchemeOfBody(ob), nil, business.NodeFormOptions{SkipBlocks: []string{"amnezia"}})
		if err != nil {
			t.Fatal(err)
		}
		values := model.FormFromBody(ob)
		for k, v := range fields {
			if model.Field(k) == nil {
				t.Fatalf("the form has no field %q", k)
			}
			values.Fields[k] = v
		}
		body, err := model.BodyFromForm(ob, values)
		if err == nil {
			err = model.Verdict(body)
		}
		if err == nil {
			err = stateedit.WriteBody(&n, model.Scheme, body, nil)
		}
		if err != nil {
			t.Fatal(err)
		}
		stateedit.SourceAfterWrite(&n, before, true)
		return n
	}
	warned := func(out object, text string) bool {
		raw, _ := json.Marshal(out["warnings"])
		return strings.Contains(string(raw), text)
	}
	same := func(what string, got, want state.Node) {
		t.Helper()
		g, _ := json.Marshal(got)
		w, _ := json.Marshal(want)
		if string(g) != string(w) {
			t.Errorf("%s:\n got %s\nwant %s", what, g, w)
		}
	}

	// ── чтение ──
	out := call(200, "GET", "/state/servers?tag=V", "")
	record, _ := out["record"].(object)
	if origin, _ := record["origin"].(object); origin["raw"] != vless {
		t.Errorf("record: %v", record)
	}
	paths := map[string]object{}
	for _, e := range out["editable"].(object)["fields"].([]any) {
		paths[e.(object)["path"].(string)] = e.(object)
	}
	for _, p := range []string{"server", "server_port", "uuid", "tls.reality.public_key", "tls.utls.fingerprint", "transport.type"} {
		if paths[p] == nil {
			t.Errorf("editable has no %s: %v", p, paths)
		}
	}
	if out = call(200, "GET", "/state/servers?tag=s1&folder=Provider", ""); !strings.Contains(out["editable"].(object)["note"].(string), "until its next update") {
		t.Errorf("editable of a subscription node: %v", out["editable"])
	}

	// ── отказы ──
	before, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		status      int
		path, body  string
		field, want string
	}{
		{422, "tag=V", `{"body":{"tls":{"reality":{"public_key":"zz"}}}}`, "body", "body rejected: "},
		{422, "tag=V", `{"body":{"tls":{"utls":{"fingerprint":"nokia"}}}}`, "body", "body rejected: "},
		{422, "tag=V", `{"body":{"uuid":null}}`, "body", "body rejected: required: uuid. Nothing was changed"},
		{422, "tag=V", `{"body":{"colour":"red"}}`, "body", "body rejected: "},
		{422, "tag=V", `{"body":{"server_port":"many"}}`, "body", "body rejected: "},
		{422, "tag=V", `{"body":{"detour":"Hop"}}`, "body.detour", "detour is not a part of the body"},
		{422, "tag=V", `{"body":[1]}`, "body", "body must be an object"},
		{422, "tag=V", `{"body":{"server":"x"},"replace_body":true}`, "body", "body rejected: "},
		{409, "tag=V", `{"body":{"type":"trojan","password":"p"}}`, "", `body changes the node type from vless to trojan, the current node is kept; send "force": true to replace it`},
		{409, "tag=V", `{"raw":"` + trojan + `"}`, "", `raw changes the node type from vless to trojan`},
		{422, "tag=V", `{"raw":"vless://nothing"}`, "raw", "raw rejected: invalid vless URI: the link has no user part (the text before @)"},
		{422, "tag=V", `{"raw":" "}`, "raw", "raw is empty"},
		{422, "tag=V", `{"raw":"{\"type\":"}`, "raw", "raw rejected: "},
		{422, "tag=V", `{"raw":"` + trojan + `\n` + trojan + `"}`, "raw", "raw rejected: 2 lines, expected one link"},
		{400, "tag=V", `{"body":{"server":"x"`, "", "invalid body: "},
		{400, "tag=V", `{"body":{},"raw":"x"}`, "", "send one of body and raw"},
		{400, "tag=V", `{"body":{},"tag":"X"}`, "", "body and raw are sent without other settings: change tag"},
		{400, "tag=V", `{"raw":null}`, "", "raw must be a string"},
		{400, "tag=V", `{"body":{},"force":"yes"}`, "", "force must be true or false"},
		{404, "tag=nope", `{"body":{"server":"x"}}`, "", `server "nope" in root: not found`},
		{422, "tag=auto&folder=Provider", `{"body":{"server":"x"}}`, "tag", `"auto" is not a server`},
		{422, "tag=W&folder=Work", `{"body":{"id":"-bad.example","ip":"quic"}}`, "body", "body rejected: "},
		{422, "tag=W&folder=Work", `{"body":{"jc":4,"jmin":70,"jmax":40}}`, "body", "body rejected: "},
		{422, "tag=W&folder=Work", `{"body":{"mtu":9000}}`, "body", "body rejected: "},
		{422, "tag=W&folder=Work", `{"body":{"private_key":"short"}}`, "body", "body rejected: "},
		{422, "tag=TS", `{"body":{"advertise_exit_node":true,"exit_node":"gw"}}`, "body.exit_node", "a server that is an exit node itself cannot use another one"},
		{422, "tag=TS", `{"body":{"exit_node":5}}`, "body.exit_node", "exit_node must be a string or null"},
	} {
		out := call(tc.status, "PATCH", "/state/servers?"+tc.path, tc.body)
		t.Log(tc.body, "→", tc.status, out["error"])
		if msg, _ := out["error"].(string); strings.IndexFunc(msg, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) >= 0 {
			t.Errorf("%s: the reason is not in English: %s", tc.body, msg)
		}
		field, _ := out["field"].(string)
		if msg, _ := out["error"].(string); !strings.HasPrefix(msg, tc.want) || field != tc.field {
			t.Errorf("%s: field %q, %q; want %q, %q", tc.body, field, msg, tc.field, tc.want)
		}
	}
	if after, err := os.ReadFile(f.path); err != nil || string(after) != string(before) {
		t.Errorf("state.json changed by a refused edit (%v)", err)
	}

	bad := state.Node{Origin: &state.Origin{}}
	if got := locale.ErrText(stateedit.RebuildBody(&bad, "vless://nothing")); got != "ссылка vless не читается: в ссылке нет учётных данных (текста до @)" {
		t.Errorf("the same refusal in the window: %s", got)
	}

	// ── VLESS с REALITY ──
	was := node(f.path, "V", "")
	out = patch("/state/servers?tag=V", object{"body": object{"server": "b.example.com", "tls": object{"utls": object{"fingerprint": "chrome"}}}})
	if out["changed"] != true || out["config_rebuilt"] != true || out["removed"] != nil {
		t.Errorf("answer: %v", out)
	}
	now := node(f.path, "V", "")
	same("VLESS as in the window", now, asWindow(was, map[string]string{"server": "b.example.com", "tls.utls.fingerprint": "chrome"}))
	want := bodyMap(was.Body)
	want["server"], want["tls"].(object)["utls"].(object)["fingerprint"] = "b.example.com", "chrome"
	if !reflect.DeepEqual(bodyMap(now.Body), want) || now.Detour == nil || now.Detour.Tag != "Hop" {
		t.Errorf("other fields: %s, detour %v", now.Body, now.Detour)
	}
	if o := built(f.path, "V"); o["server"] != "b.example.com" || o["detour"] != "Hop" || o["tls"].(object)["reality"].(object)["public_key"] != pbk {
		t.Errorf("config: %v", o)
	}
	if out = patch("/state/servers?tag=V", object{"body": object{"server": "b.example.com"}}); out["changed"] != false {
		t.Errorf("the same value: %v", out)
	}
	// Транспорт сменился: ключей прежнего нет.
	patch("/state/servers?tag=V", object{"body": object{"flow": nil, "transport": object{"type": "ws", "path": "/ws"}}})
	if out = patch("/state/servers?tag=V", object{"body": object{"transport": object{"type": "grpc", "service_name": "g"}}}); out["removed"] != nil || out["warnings"] != nil {
		t.Errorf("another transport: %v", out)
	}
	if o := built(f.path, "V"); !reflect.DeepEqual(o["transport"], object{"type": "grpc", "service_name": "g"}) || o["flow"] != nil {
		t.Errorf("transport: %v, flow %v", o["transport"], o["flow"])
	}
	// Исходник: тело заново, место и detour прежние.
	patch("/state/servers?tag=V", object{"raw": strings.Replace(vless, "a.example.com", "c.example.com", 1)})
	if now = node(f.path, "V", ""); now.Origin.Kind != state.OriginKindURI || now.Detour == nil {
		t.Errorf("raw: %+v", now)
	}
	if o := built(f.path, "V"); o["server"] != "c.example.com" || o["transport"] != nil {
		t.Errorf("config after raw: %v", o)
	}
	// Тело целиком: незнакомый ключ своего сервера остаётся, как у Apply JSON.
	out = patch("/state/servers?tag=V", object{"replace_body": true, "body": object{"type": "vless", "server": "d.example.com", "server_port": 443, "uuid": uuid, "colour": "red"}})
	if now = node(f.path, "V", ""); !strings.Contains(string(now.Body), "colour") || now.Origin.Kind != state.OriginKindSingbox || len(out["warnings"].([]any)) == 0 {
		t.Errorf("whole body: %s, %+v, %v", now.Body, now.Origin, out)
	}
	// Правка поля такого тела снимает незнакомый ключ, как форма, и говорит об этом.
	if out = patch("/state/servers?tag=V", object{"body": object{"server_port": 8443}}); !reflect.DeepEqual(out["removed"], []any{"colour"}) {
		t.Errorf("removed: %v", out)
	}
	patch("/state/servers?tag=V", object{"raw": trojan, "force": true})
	if o := built(f.path, "V"); o["type"] != "trojan" || o["detour"] != "Hop" {
		t.Errorf("another type with force: %v", o)
	}

	// ── WireGuard в папке, обфускация AmneziaWG ──
	was = node(f.path, "W", "Work")
	out = patch("/state/servers?tag=W&folder=Work", object{"body": object{"mtu": 1280}})
	if now = node(f.path, "W", "Work"); !now.AllowLocal || now.Origin.SubURL != "" || !warned(out, "no longer follows its subscription") || !warned(out, "is no longer kept") {
		t.Errorf("folder member: %+v, %v", now, out)
	}
	same("WireGuard as in the window", now, asWindow(was, map[string]string{"mtu": "1280"}))
	patch("/state/servers?tag=W&folder=Work", object{"body": object{"jc": 4, "jmin": 40, "jmax": 70, "id": "example.com", "ip": "quic", "ib": "chrome"}})
	if o := built(f.path, "W"); o["mtu"] != 1280.0 || o["jc"] != 4.0 || o["id"] != "example.com" || o["private_key"] != "2BfWIBWcDEZnpn/iMT272pAFH0lmX+ix1xHP4QDM+28=" {
		t.Errorf("config: %v", o)
	}
	patch("/state/servers?tag=W&folder=Work", object{"body": object{"jc": nil, "jmin": nil, "jmax": nil, "id": nil, "ip": nil, "ib": nil}})
	if o := built(f.path, "W"); o["jc"] != nil || o["id"] != nil || o["mtu"] != 1280.0 {
		t.Errorf("obfuscation off: %v", o)
	}
	patch("/state/servers?tag=W&folder=Work", object{"raw": strings.Replace(conf, "198.51.100.7", "198.51.100.8", 1)})
	if now = node(f.path, "W", "Work"); now.Origin.Kind != state.OriginKindWGIni || !strings.Contains(string(now.Body), "198.51.100.8") {
		t.Errorf(".conf: %+v", now.Origin)
	}

	// ── Tailscale ──
	was = node(f.path, "TS", "")
	patch("/state/servers?tag=TS", object{"body": object{"accept_routes": true, "disable_taildrop": false}})
	role := was
	if err := stateedit.WriteTailscaleRole(&role, stateedit.TailscaleRole{ExitNode: "gw", AcceptRoutes: true, AllowTaildrop: true}); err != nil {
		t.Fatal(err)
	}
	stateedit.SourceAfterWrite(&role, was.Body, true)
	same("Tailscale as in the window", node(f.path, "TS", ""), role)
	patch("/state/servers?tag=TS", object{"body": object{"advertise_exit_node": true}})
	if o := built(f.path, "TS"); o["advertise_exit_node"] != true || o["exit_node"] != nil || o["exit_node_allow_lan_access"] != nil || o["accept_routes"] != true || o["hostname"] != "mac" || o["disable_taildrop"] != false {
		t.Errorf("exit node: %v", o)
	}

	// ── узел подписки: как в окне, до её обновления ──
	out = patch("/state/servers?tag=s1&folder=Provider", object{"body": object{"server": "e.example.com"}})
	if now = node(f.path, "s1", "Provider"); now.Origin.Raw != trojan || bodyMap(now.Body)["server"] != "e.example.com" || !warned(out, "until its next update") || warned(out, "is no longer kept") {
		t.Errorf("subscription node: %+v, %v", now, out)
	}

	// ── машина ──
	machinePath := platform.GetWizardStatePathFor(machineDir, constants.ConfigTargetRemote, "m1")
	if err := os.MkdirAll(filepath.Dir(machinePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := state.UpdateOrCreate(machinePath, seed); err != nil {
		t.Fatal(err)
	}
	out = patch("/remote/machines/m1/state/servers?tag=V", object{"body": object{"server": "m.example.com"}})
	if out["config_rebuilt"] != false || out["changed"] != true {
		t.Errorf("machine: %v", out)
	}
	if o := built(machinePath, "V"); o["server"] != "m.example.com" || o["detour"] != "Hop" {
		t.Errorf("config of the machine: %v", o)
	}
	if out = call(200, "GET", "/remote/machines/m1/state/servers?tag=V", ""); out["editable"] == nil {
		t.Error("no editable for a machine")
	}
}
