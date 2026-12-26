package debugapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"singbox-launcher/core/services"
	daemonpb "singbox-launcher/internal/daemonpb"
)

// taildropFakeCore — ядро с одним узлом tailnet "net"; запоминает присланное.
type taildropFakeCore struct {
	daemonpb.UnimplementedStartedServiceServer
	start *daemonpb.TaildropSendStart
	body  bytes.Buffer
	fail  error
}

func (c *taildropFakeCore) GetTailscaleStatus(_ context.Context, r *daemonpb.TailscaleStatusRequest) (*daemonpb.TailscaleEndpointStatus, error) {
	if r.GetEndpointTag() != "net" {
		return nil, status.Error(codes.NotFound, "no such endpoint")
	}
	peer := func(id, name string, online, takes bool) *daemonpb.TailscalePeer {
		return &daemonpb.TailscalePeer{StableID: id, HostName: name, DnsName: name + ".example.ts.net.", Online: online, CanReceiveFiles: takes}
	}
	return &daemonpb.TailscaleEndpointStatus{EndpointTag: "net", BackendState: "Running", CanShareFiles: true,
		UserGroups: []*daemonpb.TailscaleUserGroup{{DisplayName: "Me", Peers: []*daemonpb.TailscalePeer{
			peer("n1", "phone", true, true), peer("n2", "tablet", false, true), peer("n3", "twin", true, true), peer("n4", "twin", true, true), peer("n5", "tv", true, false),
		}}}}, nil
}

func (c *taildropFakeCore) SendTaildropFiles(stream grpc.BidiStreamingServer[daemonpb.TaildropSendClientMessage, daemonpb.TaildropSendServerMessage]) error {
	c.start = nil
	c.body.Reset()
	for {
		m, err := stream.Recv()
		if err == io.EOF {
			return c.fail
		}
		if err != nil {
			return err
		}
		if m.GetStart() != nil {
			c.start = m.GetStart()
		}
		c.body.Write(m.GetChunk().GetData())
	}
}

// TestTaildropSendOverAPI — файл по полному пути, текст и ссылка доходят до ядра
// той же отправкой, что у окна узла; недоступное устройство, папка и лишнее поле —
// отказ до отправки.
func TestTaildropSendOverAPI(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	core := &taildropFakeCore{}
	gs := grpc.NewServer()
	daemonpb.RegisterStartedServiceServer(gs, core)
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(gs.Stop)
	srv, err := NewServer(&fakeFacade{})
	if err != nil {
		t.Fatal(err)
	}
	srv.EnableDaemon(&impairDaemonFacade{addr: lis.Addr().String()})
	api := srv.Handler()
	call := func(want int, method, path, body string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		t.Logf("%s %s %s → %d %s", method, path, body, rec.Code, rec.Body)
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != want {
			t.Fatalf("%s %s %s: %d, want %d", method, path, body, rec.Code, want)
		}
		return out
	}
	send := func(want int, fields string) map[string]any {
		t.Helper()
		core.start = nil
		out := call(want, http.MethodPost, "/taildrop/send", `{"tag":"net",`+fields+`}`)
		if (core.start != nil) != (want == 200 || want == 502) {
			t.Errorf("%s: %d, the core was asked to send: %v", fields, want, core.start != nil)
		}
		return out
	}

	list, _ := call(200, http.MethodGet, "/taildrop/devices?tag=net", "")["devices"].([]any)
	can := ""
	for _, x := range list {
		if d := x.(map[string]any); d["can_send"] == true {
			can += d["id"].(string) + " "
		}
	}
	if len(list) != 5 || can != "n1 n3 n4 " {
		t.Errorf("devices: %v", list)
	}
	call(404, http.MethodGet, "/taildrop/devices?tag=other", "")

	dir := t.TempDir()
	content := strings.Repeat("0123456789", 5000)
	path := filepath.Join(dir, "plan.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	quoted, _ := json.Marshal(path)
	out := send(200, `"to":"Phone","path":`+string(quoted))
	if f := core.start.GetFiles(); core.start.GetPeerStableID() != "n1" || core.start.GetEndpointTag() != "net" || len(f) != 1 ||
		f[0].GetName() != "plan.txt" || f[0].GetSize() != int64(len(content)) || core.body.String() != content {
		t.Errorf("sent: %v, %d bytes; %v", core.start, core.body.Len(), out)
	}

	rules, err := services.TaildropServiceRulesFromRegistry()
	if err != nil {
		t.Fatal(err)
	}
	command := func() services.TaildropServiceCommand {
		t.Helper()
		cmds, ok := rules.ParseTaildropService(core.body.Bytes())
		if !ok || len(cmds) != 1 {
			t.Fatalf("not a service file: %s", core.body.String())
		}
		return cmds[0]
	}
	send(200, `"to":"n3","text":"привет <b>"`)
	if c := command(); c.Kind != services.TaildropServiceClipboard || c.Text != "привет <b>" || core.start.GetPeerStableID() != "n3" {
		t.Errorf("text: %+v", c)
	}
	send(200, `"to":"phone.example.ts.net","url":"https://example.com/a?b=1&c=2"`)
	if c := command(); c.Kind != services.TaildropServiceOpenURL || c.URL != "https://example.com/a?b=1&c=2" {
		t.Errorf("link: %+v", c)
	}

	folder, _ := json.Marshal(dir)
	for _, c := range []struct {
		status int
		fields string
	}{
		{422, `"to":"tablet","text":"x"`},
		{422, `"to":"tv","text":"x"`},
		{422, `"to":"nobody","text":"x"`},
		{409, `"to":"twin","text":"x"`},
		{422, `"to":"phone","text":""`},
		{422, `"to":"phone","url":"file:///etc/hosts"`},
		{422, `"to":"phone","path":"plan.txt"`},
		{422, `"to":"phone","path":` + string(folder)},
		{400, `"to":"phone"`},
		{400, `"to":"phone","text":"x","url":"https://example.com"`},
	} {
		send(c.status, c.fields)
	}
	core.fail = status.Error(codes.Unavailable, "peer went away")
	if out := send(502, `"to":"phone","text":"x"`); !strings.Contains(out["error"].(string), "peer went away") {
		t.Errorf("reason: %v", out)
	}
}
