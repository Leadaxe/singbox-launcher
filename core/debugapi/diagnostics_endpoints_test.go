package debugapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"singbox-launcher/core/nettools"
	"singbox-launcher/internal/debuglog"
)

// callAPI — запрос к таблице команд; журнал пишущих вызовов включён, как у порта.
func callAPI(t *testing.T, s *Server, method, path, body string, out any) int {
	t.Helper()
	rec := httptest.NewRecorder()
	logMutations(s.Handler()).ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("%s %s: %v in %s", method, path, err, rec.Body)
		}
	}
	return rec.Code
}

// TestDiagnosticsKeysNotLogged — ни новый, ни присланный ключ не попадает в
// журнал лаунчера: строка о пишущем вызове несёт начало ответа.
func TestDiagnosticsKeysNotLogged(t *testing.T) {
	var mu sync.Mutex
	var log strings.Builder
	debuglog.SetInternalLogSink(func(_ debuglog.Level, line string) {
		mu.Lock()
		defer mu.Unlock()
		log.WriteString(line + "\n")
	})
	defer debuglog.ClearInternalLogSink()

	s, err := NewServer(&fakeFacade{})
	if err != nil {
		t.Fatal(err)
	}
	var pair, public, id nettools.Keys
	if code := callAPI(t, s, "POST", keysPath, `{"kind":"wireguard"}`, &pair); code != http.StatusOK || pair.PrivateKey == "" {
		t.Fatalf("wireguard: %d %+v", code, pair)
	}
	if code := callAPI(t, s, "POST", keysPath, `{"kind":"wireguard","private_key":"`+pair.PrivateKey+`"}`, &public); code != http.StatusOK ||
		public.PublicKey != pair.PublicKey || public.PrivateKey != "" {
		t.Errorf("public key: %d %+v", code, public)
	}
	if code := callAPI(t, s, "POST", keysPath, `{"kind":"uuid"}`, &id); code != http.StatusOK || id.UUID == "" {
		t.Errorf("uuid: %d %+v", code, id)
	}
	if code := callAPI(t, s, "POST", keysPath, `{"kind":"ssh"}`, nil); code != http.StatusBadRequest {
		t.Errorf("unknown kind: %d", code)
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(log.String(), keysPath) {
		t.Fatal("the calls are not in the log at all: the test proves nothing")
	}
	for _, secret := range []string{pair.PrivateKey, id.UUID} {
		if strings.Contains(log.String(), secret) {
			t.Errorf("a key is in the log:\n%s", log.String())
		}
	}
}
