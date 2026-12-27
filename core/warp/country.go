package warp

import (
	"strings"

	"singbox-launcher/internal/platform"
)

// Имя, под которым идёт MASQUE, — своё для страны человека: местный сайт в его
// сети обычнее любого международного. Страну говорит часовой пояс компьютера:
// запросов в сеть для этого нет, а язык и регион системы о месте не говорят.

// countrySNI — местные имена страны и часовые пояса, по которым её узнают.
type countrySNI struct {
	SNI              []string `json:"sni"`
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
	return append(append([]string(nil), masqueByCountry[Country()].SNI...), masqueSNIPool...)
}

// DefaultMasqueSNI — имя, с которого начинают, когда человек его не назвал.
func DefaultMasqueSNI() string { return MasqueSNINames()[0] }
