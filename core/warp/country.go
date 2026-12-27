package warp

import (
	"strings"

	"singbox-launcher/internal/platform"
)

// Имя, под которым идёт MASQUE, — своё для страны человека: местный сайт в его
// сети обычнее любого международного. Страну говорит часовой пояс компьютера:
// запросов в сеть для этого нет, а язык и регион системы о месте не говорят.

// countrySNI — местные имена страны и часовые пояса, по которым её узнают;
// Without — международные имена, которых там не предлагают.
type countrySNI struct {
	SNI              []string `json:"sni"`
	Without          []string `json:"without"`
	TimeZones        []string `json:"time_zones"`
	WindowsTimeZones []string `json:"windows_time_zones"`
}

// systemTimeZone — пояс этого компьютера; тест подставляет свой.
var systemTimeZone = platform.TimeZoneName

// Country — страна этого компьютера из тех, у кого есть местные имена; "" —
// другая или пояс её не называет.
func Country() string {
	zone := systemTimeZone()
	if zone == "" {
		return ""
	}
	for code, c := range masqueByCountry {
		for _, list := range [][]string{c.TimeZones, c.WindowsTimeZones} {
			for _, name := range list {
				if strings.EqualFold(name, zone) {
					return code
				}
			}
		}
	}
	return ""
}

// MasqueSNINames — имена для MASQUE по порядку: местные, международные, Cloudflare.
func MasqueSNINames() []string {
	local := masqueByCountry[Country()]
	skip := map[string]bool{}
	for _, name := range local.Without {
		skip[name] = true
	}
	out := append([]string(nil), local.SNI...)
	for _, name := range masqueSNIPool {
		if !skip[name] {
			out = append(out, name)
		}
	}
	return out
}

// DefaultMasqueSNI — имя, с которого начинают, когда человек его не назвал.
func DefaultMasqueSNI() string { return MasqueSNINames()[0] }

// quickMasqueSNI — имена быстрого старта: first пробуют по порядку на
// рекомендованном адресе, rest — остальные, вперемешку.
func quickMasqueSNI() (first, rest []string) {
	qs, local := quickStart.Masque, masqueByCountry[Country()].SNI
	if len(local) > qs.SNIOfCountry {
		local = local[:qs.SNIOfCountry]
	}
	first = append(append(first, qs.SNIFirst...), local...)
	if qs.SNINext != "" {
		first = append(first, qs.SNINext)
	}
	used := map[string]bool{}
	for _, name := range first {
		used[name] = true
	}
	for _, name := range MasqueSNINames() {
		if !used[name] {
			rest = append(rest, name)
		}
	}
	return first, rest
}
