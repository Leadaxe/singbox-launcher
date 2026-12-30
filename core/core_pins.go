package core

import (
	_ "embed"
	"strings"
)

// corePins — SHA-256 архивов закреплённых ядер (RequiredCoreVersion и
// PreviewCoreVersion): эталон лежит в программе и не зависит от того, откуда
// пришёл файл. Пишет scripts/update_core_pins.sh при смене версии.
//
//go:embed core_pins.txt
var corePins string

// pinnedCoreSums — имя архива → sha256 для версии; nil — версия не закреплена.
func pinnedCoreSums(version string) map[string]string {
	var sums map[string]string
	for _, line := range strings.Split(corePins, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || !strings.HasPrefix(fields[1], "sing-box-"+version+"-") {
			continue
		}
		if sums == nil {
			sums = map[string]string{}
		}
		sums[fields[1]] = fields[0]
	}
	return sums
}
