package build

import (
	"os/exec"
	"strings"
	"testing"
)

// TestLayersDoNotImportUpwards — сборка конфига, состояние, шаблон и разбор
// узлов не тянут за собой службы, контроллер и окна (ADR-070-1): ни прямо, ни
// через другие пакеты. Долга нет, список полный.
func TestLayersDoNotImportUpwards(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go is not in PATH")
	}
	const mod = "singbox-launcher/"
	for _, pkg := range []string{"core/build", "core/config/...", "core/state", "core/template"} {
		out, err := exec.Command(goBin, "list", "-deps", mod+pkg).CombinedOutput()
		if err != nil {
			t.Fatalf("go list %s: %v\n%s", pkg, err, out)
		}
		for _, dep := range strings.Fields(string(out)) {
			if dep == mod+"core" || dep == mod+"core/services" || dep == mod+"core/uiservice" || dep == mod+"ui" || strings.HasPrefix(dep, mod+"ui/") {
				t.Errorf("%s imports %s — an import up the layers", pkg, dep)
			}
		}
	}
}
