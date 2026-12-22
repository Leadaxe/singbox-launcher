package build

import (
	"testing"

	"singbox-launcher/core/state"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/srstag"
)

// SPEC 063: у конфига удалённой машины путь .srs указывает в ЕЁ ресурс-стор.
// Путь файловой системы лаунчера там не существует: apply проходил, а ядро
// падало. У этого компьютера путь свой, из bin/rule-sets/.
func TestRemoteRuleSetPointsAtResourceStore(t *testing.T) {
	const ref = "https://example.com/geosite-ru.srs"
	const resourceDir = "/var/lib/sing-box-lxd/state/resources"
	dataDir := paths.DataDir(t.TempDir())
	rules := []state.Rule{state.NewSrsRule("ru", []string{ref}, "direct-out")}
	tag := srstag.TagFromURL(ref)

	if got, want := CollectSrsCachedPaths(rules, dataDir, resourceDir)[ref], resourceDir+"/"+ResourceNameForSRS(tag); got != want {
		t.Errorf("machine: path = %q, want %q", got, want)
	}
	if got, want := CollectSrsCachedPaths(rules, dataDir, "")[ref], platform.GetRuleSetPath(dataDir, tag); got != want {
		t.Errorf("this computer: path = %q, want %q", got, want)
	}
}
