package warp

import (
	"math/rand"
	"testing"
)

// Имя MASQUE — местное для страны, которую называет часовой пояс; пояс чужой или
// неизвестен — www.microsoft.com; названное человеком не меняется.
func TestMasqueSNIByCountry(t *testing.T) {
	prev := systemTimeZone
	t.Cleanup(func() { systemTimeZone = prev })
	for zone, want := range map[string]struct{ country, first, second string }{
		"Europe/Moscow":         {"ru", "2gis.com", "yandex.ru"},
		"Asia/Vladivostok":      {"ru", "2gis.com", "yandex.ru"},
		"Russian Standard Time": {"ru", "2gis.com", "yandex.ru"},
		"Europe/Berlin":         {"", "www.microsoft.com", "www.apple.com"},
		"Etc/UTC":               {"", "www.microsoft.com", "www.apple.com"},
		"":                      {"", "www.microsoft.com", "www.apple.com"},
	} {
		systemTimeZone = func() string { return zone }
		names := MasqueSNINames()
		if Country() != want.country || names[0] != want.first || names[1] != want.second || names[len(names)-1] != "www.cloudflare.com" {
			t.Errorf("%q: country %q, names %v", zone, Country(), names)
		}
		seen := map[string]bool{}
		for _, n := range names {
			if seen[n] {
				t.Errorf("%q: %s twice", zone, n)
			}
			seen[n] = true
		}
		var a MasqueAccount
		if a.ApplyNodeOptions("auto", ""); a.SNI != want.first {
			t.Errorf("%q: the server got %q", zone, a.SNI)
		}
		if a.ApplyNodeOptions("auto", "my.example"); a.SNI != "my.example" {
			t.Errorf("%q: a name given by hand became %q", zone, a.SNI)
		}
		// Быстрый старт: первая проба прежняя, дальше имена по порядку.
		cands, err := MasqueCandidates(&MasqueAccount{PrivateKeyDER: "cA==", ServerPubDER: "cA==", ClientV4: "172.16.0.2/32"}, rand.New(rand.NewSource(1)))
		if err != nil {
			t.Fatal(err)
		}
		next := want.first
		if next == "www.microsoft.com" {
			next = want.second
		}
		if cands[0].Domain != "www.microsoft.com" || cands[1].Domain != next || len(cands) != CandidatesPerTransport {
			t.Errorf("%q: candidates %q, %q of %d", zone, cands[0].Domain, cands[1].Domain, len(cands))
		}
	}
}
