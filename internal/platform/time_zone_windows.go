//go:build windows

package platform

import "strings"

// TimeZoneName — имя часового пояса системы: IANA ("Europe/Moscow"), на Windows —
// имя самой Windows ("Russian Standard Time"). "" — система его не называет.
// Читается каждый раз: пояс меняют, не перезапуская программу.
func TimeZoneName() string {
	name := registryString(`SYSTEM\CurrentControlSet\Control\TimeZoneInformation`, "TimeZoneKeyName")
	// Старые сборки Windows оставляли после имени нулевые символы и мусор.
	if i := strings.IndexByte(name, 0); i >= 0 {
		name = name[:i]
	}
	return name
}
