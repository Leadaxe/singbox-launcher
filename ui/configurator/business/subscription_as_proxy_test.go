package business

import (
	"strings"
	"testing"

	"singbox-launcher/core/config/subscription"
	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Подписка, которая ни разу не загрузилась, становится HTTPS-прокси на своём
// месте; обычная подписка и успевшая загрузиться не меняются.
func TestReplaceSubscriptionWithProxy(t *testing.T) {
	sub := func(id, url string, st corestate.SubUpdateStatus) corestate.Source {
		s := corestate.NewSubscriptionSource("", url)
		s.ID, s.UpdateStatus = id, &st
		return s
	}
	failed := corestate.SubUpdateStatus{LastStatus: "err", LastErrorMsg: "tls: failed to verify certificate: x509: unknown authority"}
	loaded := failed
	loaded.LastSuccessAt = "2026-12-25T10:00:00Z"
	const proxy = "https://alice:p%40ss@proxy.example.com:8443#Office"
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{
		sub("A", "https://one.example/sub/1", failed),
		sub("B", proxy, failed),
		sub("C", proxy, loaded),
	}}
	if _, ok := FailedSubscriptionProxy(&m.Sources[1]); !ok || !ProxyCertCheckFailed(&m.Sources[1]) {
		t.Fatal("подсказка о прокси и сертификате не поставлена")
	}
	for _, id := range []string{"A", "C"} {
		if newID, err := ReplaceSubscriptionWithProxy(m, id, false); err != nil || newID != "" {
			t.Fatalf("%s: заменена (%q, %v)", id, newID, err)
		}
	}
	newID, err := ReplaceSubscriptionWithProxy(m, "B", true)
	if err != nil || newID == "" {
		t.Fatalf("не заменена: %q, %v", newID, err)
	}
	got := m.Sources[1]
	if len(m.Sources) != 3 || got.ID != newID || got.Kind != corestate.SourceKindServer || got.Tag != "Office" || !got.Enabled {
		t.Fatalf("на месте подписки: %+v", got)
	}
	for _, want := range []string{`"p@ss"`, `"alice"`, `8443`, `"insecure":true`} {
		if !strings.Contains(string(got.Body), want) {
			t.Errorf("в теле нет %s: %s", want, got.Body)
		}
	}
}

// В папке обычный http(s) с портом — прокси, адрес подписки — по-прежнему отказ.
func TestAppendNodesToFolder_BareProxy(t *testing.T) {
	m := fillTestModel()
	res, err := AppendNodesToFolder(m, "01FOLDER", "http://203.0.113.10:3128#A\nhttps://one.example/sub/1", "")
	if err != nil || res.Added != 1 || res.SkippedSubscriptions != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

// Несколько прокси разом — серверы (повтор один раз, sni в server_name); одиночный
// адрес и смесь с подпиской — подписки.
func TestParseSourceInput_ProxyList(t *testing.T) {
	const a, b = "http://203.0.113.10:3128#A", "https://u:p@203.0.113.11:8443?sni=cdn.example#B"
	p, err := parseSourceInput("# список\n"+a+"\r\n\n"+b, 0)
	if err != nil || len(p.Nodes) != 2 || len(p.Subscriptions) != 0 {
		t.Fatalf("список: %+v %v", p, err)
	}
	if !strings.Contains(string(p.Nodes[1].Body), `"cdn.example"`) {
		t.Errorf("sni потерян: %s", p.Nodes[1].Body)
	}
	for _, in := range []string{a, "# один\n" + a, a + "\nhttps://one.example/sub/1", a + "\nhttps://u:p@203.0.113.11:8443?sni=cdn.example&padding=true#B"} {
		p, err = parseSourceInput(in, 0)
		if err != nil || len(p.Nodes) != 0 || len(p.Subscriptions) == 0 {
			t.Errorf("%q: %+v %v", in, p, err)
		}
	}
	for _, in := range []string{"https://h.example:1?sni=a&sni=b", "http://h.example:1?sni=a", "http://h.example:1?sni=", "https://h.example?sni=a", "https://h.example:1/p?sni=a"} {
		if link, ok := subscription.BareProxyLink(in); ok {
			t.Errorf("%s принят: %s", in, link)
		}
	}
}
