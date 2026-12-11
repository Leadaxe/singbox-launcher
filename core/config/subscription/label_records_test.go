package subscription

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestLabelRecordsNoAccountData — отчёт AdGuard VPN, вставленный целиком
// (узел и отвергнутая запись), не оставляет в результате разбора ни почты
// аккаунта, ни Application id: в состояние едут ссылка узла и прочитанные
// строки отказа, а не текст отчёта (контракт 1.1.211, LxBox §805).
func TestLabelRecordsNoAccountData(t *testing.T) {
	var body strings.Builder
	for _, name := range []string{"report_basic", "report_not_connected"} {
		raw, err := os.ReadFile("../../../contract/corpus/body/adguard/" + name + ".body")
		if err != nil {
			t.Fatal(err)
		}
		body.Write(raw)
	}
	// Вставка из буфера Windows — с переводами строк CRLF; лицензия первого
	// отчёта не VALID — проверка параметра кода (значения в корпус не
	// выдумываются, поэтому правка здесь).
	text := strings.Replace(body.String(), "License status: VALID", "License status: EXPIRED", 1)
	text = strings.ReplaceAll(text, "\n", "\r\n")
	for _, secret := range []string{"someone＠example.com", "0000000000000099"} {
		if !strings.Contains(text, secret) {
			t.Fatalf("корпус без %q — тест ничего не проверяет", secret)
		}
	}

	res, err := ParseSubscriptionBody([]byte(text), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 1 || len(res.Rejected) != 1 {
		t.Fatalf("ждали узел и отказ, получили %d и %d", len(res.Entries), len(res.Rejected))
	}
	var status string
	for _, w := range res.Entries[0].Node.Warnings {
		if w.Code == "adguard_license_invalid" {
			status = w.Params["status"]
		}
	}
	if status != "EXPIRED" {
		t.Errorf("adguard_license_invalid: status = %q, ждали EXPIRED", status)
	}
	if res.Rejected[0].Code != "adguard_not_connected" {
		t.Errorf("код отказа %q, ждали adguard_not_connected", res.Rejected[0].Code)
	}
	dump, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"someone", "0000000000000099", "Username", "Application id"} {
		if strings.Contains(string(dump), secret) {
			t.Errorf("в результате разбора есть %q", secret)
		}
	}
}
