package warp

import (
	"math/rand"
	"reflect"
	"testing"
)

// Имя MASQUE — местное для страны, которую называет часовой пояс; пояс чужой или
// неизвестен — www.apple.com; названное человеком не меняется. Быстрый старт
// начинает с одних и тех же имён на рекомендованном адресе.
func TestMasqueSNIByCountry(t *testing.T) {
	prev := systemTimeZone
	t.Cleanup(func() { systemTimeZone = prev })
	const apple, ms, cf = "www.apple.com", "www.microsoft.com", "www.cloudflare.com"
	for zone, want := range map[string]struct {
		country string
		first   string
		quick   []string
	}{
		"Europe/Moscow":         {"ru", "2gis.com", []string{apple, ms, "2gis.com", "max.ru", cf}},
		"Russian Standard Time": {"ru", "2gis.com", []string{apple, ms, "2gis.com", "max.ru", cf}},
		"Asia/Shanghai":         {"cn", "www.baidu.com", []string{apple, ms, "www.baidu.com", "www.qq.com", cf}},
		"Iran Standard Time":    {"ir", "www.digikala.com", []string{apple, ms, "www.digikala.com", "www.aparat.com", cf}},
		"Europe/Istanbul":       {"tr", "www.trendyol.com", []string{apple, ms, "www.trendyol.com", "www.hepsiburada.com", cf}},
		"Europe/Berlin":         {"", apple, []string{apple, ms, cf}},
		"Etc/UTC":               {"", apple, []string{apple, ms, cf}},
		"":                      {"", apple, []string{apple, ms, cf}},
	} {
		systemTimeZone = func() string { return zone }
		names := MasqueSNINames()
		seen := map[string]bool{}
		for _, n := range names {
			if seen[n] {
				t.Errorf("%q: %s twice", zone, n)
			}
			seen[n] = true
		}
		if Country() != want.country || names[0] != want.first || seen["www.google.com"] == (want.country == "cn") {
			t.Errorf("%q: country %q, names %v", zone, Country(), names)
		}
		var a MasqueAccount
		if a.ApplyNodeOptions("auto", ""); a.SNI != want.first {
			t.Errorf("%q: the server got %q", zone, a.SNI)
		}
		if a.ApplyNodeOptions("auto", "my.example"); a.SNI != "my.example" {
			t.Errorf("%q: a name given by hand became %q", zone, a.SNI)
		}
		cands, err := MasqueCandidates(&MasqueAccount{PrivateKeyDER: "cA==", ServerPubDER: "cA==", ClientV4: "172.16.0.2/32"}, rand.New(rand.NewSource(1)))
		if err != nil || len(cands) != 15 {
			t.Fatalf("%q: %d candidates, %v", zone, len(cands), err)
		}
		var quick []string
		tried := map[string]int{}
		for i, c := range cands {
			tried[c.Domain]++
			if i < len(want.quick) {
				quick = append(quick, c.Domain)
				if c.Addr != "162.159.198.2:443" {
					t.Errorf("%q: candidate %d at %s", zone, c.Index, c.Addr)
				}
			}
		}
		if !reflect.DeepEqual(quick, want.quick) {
			t.Errorf("%q: the quick start begins with %v", zone, quick)
		}
		// Имён меньше проб — повторяются только после того, как испытаны все.
		if len(tried) != len(names) && len(tried) != 15 {
			t.Errorf("%q: %d of %d names tried: %v", zone, len(tried), len(names), tried)
		}
	}
}
