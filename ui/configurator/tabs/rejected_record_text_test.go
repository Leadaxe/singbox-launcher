package tabs

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/subscription"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// Отклонённая запись подписки читается словами кода отказа, а не текстом
// парсера, — в строке списка, в подсказке и в диагностике источника. Путь
// целиком: тело подписки → то, что лежит в состоянии → показ.
func TestRejectedRecordShowsCodeText(t *testing.T) {
	lang := locale.GetLang()
	defer locale.SetLang(lang)
	locale.LoadExternalLocales("../../../bin/locale")

	tap, err := os.ReadFile("../../../contract/corpus/body/ovpn/tap.body")
	if err != nil {
		t.Fatal(err)
	}
	const wgNoKey = "[Interface]\nAddress = 10.0.0.2/32\n[Peer]\nPublicKey = xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=\nEndpoint = a.example.com:51820\n"
	cases := []struct{ name, body, en, ru string }{
		{"ovpn", string(tap), "TAP profiles are not supported, only TUN", "Профили TAP не поддерживаются, только TUN"},
		{"conf", wgNoKey, "Private key is missing", "Не указан закрытый ключ"},
		{"xray without an address", `{"outbounds":[{"tag":"x","protocol":"vless","settings":{"vnext":[{"port":443,"users":[{"id":"11111111-2222-3333-4444-555555555555"}]}]}}]}`,
			"Server address is missing", "Не указан адрес сервера"},
		{"vpn", "vpn://AAAA\ntrojan://p@a.example.com:443#x", "Entry could not be read", "Запись не прочитана"},
		{"banner", "Оплата: РФ/зарубеж\ntrojan://p@a.example.com:443#x", "", ""},
	}
	cyrillic := regexp.MustCompile(`[а-яА-Я]`)
	for _, tc := range cases {
		parsed, err := subscription.ParseSubscriptionBody([]byte(tc.body), nil, 0)
		if err != nil || len(parsed.Rejected) != 1 {
			t.Fatalf("%s: err=%v, отклонено %d, ожидали 1", tc.name, err, len(parsed.Rejected))
		}
		rec := parsed.Rejected[0]
		nodes := []corestate.Node{corestate.NewUnsupportedNode("n", rec.Reason, rec.OriginKind, rec.OriginRaw)}
		row := buildPreviewRows(nodes, nil)[0]
		status := &corestate.SubUpdateStatus{}
		for _, w := range parsed.Warnings {
			status.Warnings = append(status.Warnings, corestate.FetchWarning{Kind: "parse", Message: w})
		}
		var report []config.BuildReportEntry
		for _, c := range parsed.WarningCodes {
			status.Warnings[c.Index].Code, status.Warnings[c.Index].Params = c.Code, c.Params
			report = append(report, config.BuildReportEntry{Kind: config.BuildReportFetchDegraded,
				Subject: "Office", Reason: parsed.Warnings[c.Index], Code: c.Code, Params: c.Params})
		}

		for l, want := range map[string]string{"en": tc.en, "ru": tc.ru} {
			locale.SetLang(l)
			if want == "" {
				// Объявление провайдера — не отказ разбора: причина прежняя.
				if got := previewRowSubtitle(row); got != "⚠ "+locale.T(rec.Reason) {
					t.Errorf("%s/%s: причина подменена: %q", tc.name, l, got)
				}
				continue
			}
			if got := previewRowSubtitle(row); got != "⚠ "+want {
				t.Errorf("%s/%s: строка %q, ожидали %q", tc.name, l, got, "⚠ "+want)
			}
			tip, _, _ := strings.Cut(previewRowToolTip(row), "\n"+rec.OriginRaw)
			if !strings.HasPrefix(tip, want+"\n\n") || (l == "en" && cyrillic.MatchString(tip)) {
				t.Errorf("%s/%s: подсказка %q", tc.name, l, tip)
			}
			got := strings.Join(fetchWarningTexts(status), " | ")
			if !strings.Contains(got, want) || strings.Contains(got, rec.Reason) {
				t.Errorf("%s/%s: диагностика источника %q", tc.name, l, got)
			}
			// «Итог» говорит объяснением того же кода — вторым абзацем подсказки.
			_, text, _ := strings.Cut(tip, "\n\n")
			lines := wizardbusiness.BuildReportLines(report)
			if len(lines) != 1 || lines[0].Text != "Office — "+text {
				t.Errorf("%s/%s: «Итог» %+v", tc.name, l, lines)
			}
		}
	}
}
