package nodeflow

import "testing"

// TestIDSpaceSufficient — зеркало resolveSessionID ядра (transport/v2rayxhttp/
// meta.go): пороги ёмкости, не-ASCII алфавит, разбор длины.
func TestIDSpaceSufficient(t *testing.T) {
	named := map[string]string{
		"Base62": "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz",
		"hex":    "0123456789abcdef",
		"number": "0123456789",
	}
	const min = 2147483648
	cases := []struct {
		table, length string
		want          bool
	}{
		{"Base62", "4", false}, // 4PDA 22.12.2026: 62^4 < 2^31
		{"Base62", "5", false}, // 62^5 ≈ 9.2e8
		{"Base62", "6", true},
		{"Base62", "6-8", true},
		{"Base62", "8-4", false}, // перевёрнутая пара: нижняя граница 4
		{"hex", "7", false},
		{"hex", "8", true}, // 16^8 = 2^32
		{"number", "9", false},
		{"number", "10", true},
		{"number", "4", false}, // кейс из тестов ядра
		{"base62", "12", true}, // регистр значим: не имя, а литерал из 6 символов, 6^12 ≈ 2.2e9
		{"ab", "31", true},     // 2^31 ровно — порог включительно
		{"ab", "30", false},
		{"a", "100", false},       // алфавит из одного символа
		{"абв", "40", false},      // не ASCII
		{"Base62", "0", false},    // нижняя граница не выше нуля
		{"Base62", "x", false},    // не разбирается
		{"Base62", "6-x", false},  // вторая граница не разбирается
		{"Base62", "6 - 8", true}, // пробелы вокруг частей допустимы
	}
	for _, c := range cases {
		if got := IDSpaceSufficient(c.table, c.length, named, min); got != c.want {
			t.Errorf("IDSpaceSufficient(%q, %q) = %v, want %v", c.table, c.length, got, c.want)
		}
	}
}
