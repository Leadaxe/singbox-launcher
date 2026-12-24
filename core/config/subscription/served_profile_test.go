package subscription

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

// Подписка отдаёт сам файл `.ovpn` или `.conf`, а не список ссылок: путь
// целиком — ответ сервера, декодирование, разбор тела.
func TestSubscriptionServesProfileFile(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile("../../../contract/corpus/body/ovpn/" + name + ".body")
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	const conf = "[Interface]\nPrivateKey = yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk=\nAddress = 10.0.0.2/32\n[Peer]\nPublicKey = xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=\nEndpoint = a.example.com:51820\n"
	cases := []struct {
		name, body, kind string
		nodes            int
		code             string
	}{
		{"ovpn", read("tls_basic"), OriginKindOvpn, 1, ""},
		{"ovpn, отказ", read("tap"), OriginKindOvpn, 0, "ovpn_tap_unsupported"},
		{"conf", conf, OriginKindWGIni, 1, ""},
		{"conf после комментария", "# office\n" + conf, OriginKindWGIni, 1, ""},
	}
	for _, tc := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(tc.body))
		}))
		res, err := FetchSubscriptionWithMeta(srv.URL)
		srv.Close()
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		parsed, err := ParseSubscriptionBody(res.Body, nil, 0)
		if err != nil || len(parsed.Entries) != tc.nodes {
			t.Errorf("%s: err=%v, узлов %d, ожидали %d", tc.name, err, len(parsed.Entries), tc.nodes)
			continue
		}
		if tc.nodes == 1 && parsed.Entries[0].OriginKind != tc.kind {
			t.Errorf("%s: вид исходника %q", tc.name, parsed.Entries[0].OriginKind)
		}
		if tc.code != "" && (len(parsed.Rejected) != 1 || parsed.Rejected[0].Code != tc.code) {
			t.Errorf("%s: отбраковка %+v", tc.name, parsed.Rejected)
		}
	}
}
