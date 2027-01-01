package nodeflow

import (
	"testing"

	"singbox-launcher/core/config/registry"
)

// TestIDSpaceJudged — session_table и session_length узла xhttp: что остаётся как есть,
// где поднята нижняя граница и какой узел отброшен (resolveSessionID ядра, roomSize
// Xray, контракт 1.1.305).
func TestIDSpaceJudged(t *testing.T) {
	if _, err := registry.Get(); err != nil {
		t.Fatal(err)
	}
	const dropped = "dropped"
	for _, c := range []struct{ table, length, want string }{
		{"Base62", "6", "6"},
		{"Base62", "6-8", "6-8"},
		{"Base62", "6 - 8", "6 - 8"},
		{"Base62", "4-8", "6-8"}, // жалоба № 58
		{"Base62", "4-6", "6"},
		{"Base62", "8-4", "6-8"}, // перевёрнутая пара
		{"Base62", "4", dropped}, // 4PDA 22.12.2026
		{"Base62", "4-5", dropped},
		{"Base62", "0-8", dropped}, // Xray и ядро не берут нижнюю границу 0
		{"hex", "8", "8"},          // 16^8 = 2^32
		{"hex", "4-8", "8"},
		{"hex", "4-7", dropped},
		{"number", "4-12", "10-12"},
		{"number", "9", dropped},
		{"base62", "12", "12"},       // регистр значим: не имя, а шесть символов
		{"ab", "31", "31"},           // ровно 2^31
		{"ab", "30", dropped},        //
		{"abcdefg", "1-11", dropped}, // Xray берёт по сумме длин, ядру мало и наибольшей
		{"abcdefg", "1-12", "12"},    //
		{"a", "100", dropped},        // один символ
		{"абв", "40", dropped},       // не ASCII
	} {
		res := Sanitize("vless", map[string]interface{}{
			"type": "vless", "server": "example-1.com", "server_port": 443, "uuid": "11111111-1111-1111-1111-111111111111",
			"transport": map[string]interface{}{"type": "xhttp", "session_table": c.table, "session_length": c.length},
		})
		got, codes := dropped, ""
		if res.Drop == nil {
			tr, _ := res.Clean["transport"].(map[string]interface{})
			got, _ = tr["session_length"].(string)
		}
		for _, w := range res.Warnings {
			codes += w.Code
		}
		raised := got != c.length && got != dropped
		if got != c.want || raised != (codes == "xhttp_session_length_raised") {
			t.Errorf("%s %s: %s, want %s; codes %q", c.table, c.length, got, c.want, codes)
		}
	}
}
