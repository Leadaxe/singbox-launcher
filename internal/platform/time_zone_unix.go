//go:build !windows

package platform

import (
	"os"
	"strings"
)

// TimeZoneName — имя часового пояса системы: IANA ("Europe/Moscow"), на Windows —
// имя самой Windows ("Russian Standard Time"). "" — система его не называет.
// Читается каждый раз: пояс меняют, не перезапуская программу.
func TimeZoneName() string {
	// macOS — ссылка в /var/db/timezone/zoneinfo, Linux — в /usr/share/zoneinfo.
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		if i := strings.LastIndex(target, "zoneinfo/"); i >= 0 {
			name := target[i+len("zoneinfo/"):]
			return strings.TrimPrefix(strings.TrimPrefix(name, "posix/"), "right/")
		}
	}
	// Linux, где /etc/localtime — копия файла.
	data, err := os.ReadFile("/etc/timezone")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
