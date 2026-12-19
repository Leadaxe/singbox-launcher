package linkmap

import (
	"encoding/base64"
	"strings"
	"testing"

	"singbox-launcher/core/config/nodeflow"
)

// Ссылка vmess — контейнер с ПЕРЕЧНЕМ ключей (`emit.json_map`): настройка
// XHTTP, которой в перечне нет, из ссылки пропадает молча. Здесь — полный круг
// всех настроек и неизменность ссылок, у которых их нет.

func vmessShareBody(transport map[string]interface{}) map[string]interface{} {
	b := map[string]interface{}{
		"type": "vmess", "server": "a.example", "server_port": 443,
		"uuid": "11111111-2222-3333-4444-555555555555", "security": "auto",
		"tls": map[string]interface{}{"enabled": true, "server_name": "a.example"},
	}
	if transport != nil {
		b["transport"] = transport
	}
	return b
}

func vmessShareJSON(t *testing.T, uri string) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, "vmess://"))
	if err != nil {
		t.Fatalf("контейнер не base64: %v (%s)", err, uri)
	}
	return string(raw)
}

// vmessXHTTPFull — все настройки XHTTP, у которых есть параметр ссылки.
func vmessXHTTPFull() map[string]interface{} {
	return map[string]interface{}{
		"type": "xhttp", "path": "/p", "host": "cdn.example", "mode": "packet-up",
		"headers":                  map[string]interface{}{"X-Edge-Key": "k1"},
		"x_padding_bytes":          "100-500",
		"session_placement":        "cookie",
		"session_key":              "sid",
		"session_table":            "base36",
		"session_length":           "10-20",
		"seq_placement":            "query",
		"seq_key":                  "n",
		"uplink_data_placement":    "header",
		"uplink_data_key":          "X-D",
		"uplink_chunk_size":        "3000",
		"uplink_http_method":       "PUT",
		"x_padding_obfs_mode":      true,
		"x_padding_key":            "pad",
		"x_padding_header":         "X-Pad",
		"x_padding_placement":      "cookie",
		"x_padding_method":         "tokenish",
		"sc_max_each_post_bytes":   "500000",
		"sc_min_posts_interval_ms": "40-50",
		"sc_stream_up_server_secs": "20-80",
		"sc_max_buffered_posts":    20,
		"no_grpc_header":           true,
		"no_sse_header":            true,
		"xmux": map[string]interface{}{
			"max_concurrency": "8-16", "c_max_reuse_times": "64-128",
			"h_max_request_times": "600-900", "h_max_reusable_secs": "1800-3000",
			"h_keep_alive_period": 30,
		},
	}
}

func TestVMessShareXHTTPRoundTrip(t *testing.T) {
	h := newEmitHarness(t)
	want := vmessShareBody(vmessXHTTPFull())
	uri, got := emitOverlayRoundTrip(t, h, "vmess", want, "n")
	requireSameBody(t, h, "vmess", want, got, vmessShareJSON(t, uri))

	conns := vmessShareBody(map[string]interface{}{
		"type": "xhttp", "path": "/p", "mode": "stream-up",
		"xmux": map[string]interface{}{"max_connections": "3"},
	})
	uri, got = emitOverlayRoundTrip(t, h, "vmess", conns, "n")
	requireSameBody(t, h, "vmess", conns, got, vmessShareJSON(t, uri))
}

// Каждая запись блока xhttp, пишущая в тело, обязана иметь ключ контейнера:
// новое поле транспорта без него потерялось бы в ссылке vmess так же молча.
func TestVMessShareMapCoversXHTTP(t *testing.T) {
	h := newEmitHarness(t)
	_, plan, ok := h.planForDir("vmess")
	if !ok {
		t.Fatal("плана vmess нет")
	}
	refs := map[string]bool{}
	for _, ref := range plan.Mapper.Emit.JSONMap {
		refs[ref] = true
	}
	st := &emitState{plan: plan, spec: plan.Mapper.Emit}
	seen := 0
	for _, group := range [][]Entry{plan.Selectors, plan.Rest} {
		for _, e := range group {
			p := e.Param
			if p == nil || p.MapsTo == nil || p.When["transport.type"] != "xhttp" ||
				p.RoundTripOnly == roundTripParseOnly || p.EmitAs == emitAsOverlay {
				continue
			}
			name, ok := st.queryName(p)
			if !ok {
				continue
			}
			seen++
			if !refs["$param."+name] {
				t.Errorf("%s (%s): ключа нет в emit.json_map", name, p.MapsTo.Path)
			}
		}
	}
	if seen < 20 {
		t.Fatalf("записей xhttp найдено %d — проверка ничего не проверяет", seen)
	}
}

// Ссылка без этих настроек — байт в байт прежняя.
func TestVMessShareUnchangedWithoutXHTTPSettings(t *testing.T) {
	h := newEmitHarness(t)
	for name, c := range map[string]struct {
		tr   map[string]interface{}
		want string
	}{
		"tcp":           {nil, `{"v":"2","ps":"n","add":"a.example","port":443,"id":"11111111-2222-3333-4444-555555555555","aid":"0","scy":"auto","net":"tcp","type":"none","host":"","path":"","tls":"tls","sni":"a.example"}`},
		"ws":            {map[string]interface{}{"type": "ws", "path": "/w", "headers": map[string]interface{}{"Host": "cdn.example"}, "max_early_data": 2048, "early_data_header_name": "Sec-WebSocket-Protocol"}, `{"v":"2","ps":"n","add":"a.example","port":443,"id":"11111111-2222-3333-4444-555555555555","aid":"0","scy":"auto","net":"ws","type":"none","host":"cdn.example","path":"/w?ed=2048","tls":"tls","sni":"a.example"}`},
		"grpc":          {map[string]interface{}{"type": "grpc", "service_name": "svc"}, `{"v":"2","ps":"n","add":"a.example","port":443,"id":"11111111-2222-3333-4444-555555555555","aid":"0","scy":"auto","net":"grpc","type":"none","host":"","path":"svc","tls":"tls","sni":"a.example"}`},
		"http":          {map[string]interface{}{"type": "http", "path": "/h", "host": []interface{}{"cdn.example"}}, `{"v":"2","ps":"n","add":"a.example","port":443,"id":"11111111-2222-3333-4444-555555555555","aid":"0","scy":"auto","net":"http","type":"none","host":"cdn.example","path":"/h","tls":"tls","sni":"a.example"}`},
		"httpupgrade":   {map[string]interface{}{"type": "httpupgrade", "path": "/u", "host": "cdn.example"}, `{"v":"2","ps":"n","add":"a.example","port":443,"id":"11111111-2222-3333-4444-555555555555","aid":"0","scy":"auto","net":"httpupgrade","type":"none","host":"cdn.example","path":"/u","tls":"tls","sni":"a.example"}`},
		"xhttp":         {map[string]interface{}{"type": "xhttp", "path": "/p", "host": "cdn.example", "mode": "stream-up"}, `{"v":"2","ps":"n","add":"a.example","port":443,"id":"11111111-2222-3333-4444-555555555555","aid":"0","scy":"auto","net":"xhttp","type":"none","host":"cdn.example","path":"/p","tls":"tls","sni":"a.example","mode":"stream-up"}`},
		"xhttp_headers": {map[string]interface{}{"type": "xhttp", "path": "/p", "mode": "auto", "headers": map[string]interface{}{"X-Edge-Key": "k1"}}, `{"v":"2","ps":"n","add":"a.example","port":443,"id":"11111111-2222-3333-4444-555555555555","aid":"0","scy":"auto","net":"xhttp","type":"none","host":"","path":"/p","tls":"tls","sni":"a.example","extra":"{\"headers\":{\"X-Edge-Key\":\"k1\"}}","mode":"auto"}`},
	} {
		uri, err := h.emitOne("vmess", vmessShareBody(c.tr), "n")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := vmessShareJSON(t, uri); got != c.want {
			t.Errorf("%s:\n got: %s\nwant: %s", name, got, c.want)
		}
	}
}

// Ссылка L×Box: те же ключи, свой порядок, порт строкой.
func TestVMessShareReadsLxBoxLink(t *testing.T) {
	h := newEmitHarness(t)
	raw := `{"v":"2","ps":"n","add":"a.example","port":"443","id":"11111111-2222-3333-4444-555555555555","aid":"0","scy":"auto","net":"xhttp","type":"none","host":"cdn.example","path":"/p","tls":"tls","sni":"a.example","mode":"packet-up","xPaddingBytes":"100-500","sessionPlacement":"cookie","sessionKey":"sid","sessionTable":"base36","sessionLength":"10-20","seqPlacement":"query","seqKey":"n","uplinkDataPlacement":"header","uplinkDataKey":"X-D","uplinkChunkSize":"3000","uplinkHTTPMethod":"PUT","xPaddingKey":"pad","xPaddingHeader":"X-Pad","xPaddingPlacement":"cookie","xPaddingMethod":"tokenish","scMaxEachPostBytes":"500000","scMinPostsIntervalMs":"40-50","scStreamUpServerSecs":"20-80","noGRPCHeader":"true","noSSEHeader":"true","xPaddingObfsMode":"true","scMaxBufferedPosts":"20","maxConcurrency":"8-16","cMaxReuseTimes":"64-128","hMaxRequestTimes":"600-900","hMaxReusableSecs":"1800-3000","hKeepAlivePeriod":"30","extra":"{\"headers\":{\"X-Edge-Key\":\"k1\"}}"}`
	uri := "vmess://" + base64.RawStdEncoding.EncodeToString([]byte(raw))
	scheme, plan, ok := selectPlanFor(h.plans, uri)
	if !ok {
		t.Fatal("ссылку не опознала ни одна секция")
	}
	res, err := ParseURI(plan, uri, h.reg.SingboxType(scheme), nil)
	if err != nil {
		t.Fatal(err)
	}
	sr := nodeflow.SanitizeFrom(scheme, plan.Mapper.BodySource, res.Body)
	if sr.Drop != nil {
		t.Fatalf("санитайзер отверг узел: %s", sr.Drop.Code)
	}
	requireSameBody(t, h, "vmess", vmessShareBody(vmessXHTTPFull()), sr.Clean, raw)
}
