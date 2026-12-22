package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestPlainNotificationTextRunsNothing puts hostile names into a script the way
// Fyne 2.7.3 does and runs it in the real PowerShell on Windows.
func TestPlainNotificationTextRunsNothing(t *testing.T) {
	marker := filepath.ToSlash(filepath.Join(t.TempDir(), "ran.txt"))
	run := "Set-Content -Path '" + marker + "' -Value x"
	for _, name := range []string{
		"node $(" + run + ")",
		"node `$(" + run + ")",
		"node \"; " + run + "; \"",
		"node \u201c; " + run + "; \u201c",
		"node \u201d; " + run + "; \u201d",
		"node \u201e; " + run + "; \u201e",
		"node $env:USERNAME",
	} {
		text := PlainNotificationText(name)
		if strings.ContainsAny(text, "$\u201c\u201d\u201e\x00") {
			t.Errorf("%q: active characters left in %q", name, text)
		}
		if runtime.GOOS != "windows" {
			continue
		}
		// escapeNotificationString of Fyne 2.7.3.
		escaped := strings.ReplaceAll(strings.ReplaceAll(text, "`", "``"), "\"", "`\"")
		script := filepath.Join(t.TempDir(), "notify.ps1")
		body := "$title = \"" + escaped + "\"\n" +
			"[Console]::OutputEncoding = [Text.Encoding]::UTF8\n[Console]::Write($title)"
		if err := os.WriteFile(script, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		launch := "(Get-Content -Encoding UTF8 -LiteralPath '" + script + "' -Raw) | Invoke-Expression"
		out, err := exec.Command("PowerShell", "-NoProfile", "-ExecutionPolicy", "Bypass", launch).CombinedOutput()
		if err != nil {
			t.Fatalf("%q: PowerShell: %v\n%s", name, err, out)
		}
		if got := strings.TrimPrefix(string(out), "\ufeff"); got != text {
			t.Errorf("%q: PowerShell read %q, want %q", name, got, text)
		}
		if _, err := os.Stat(marker); err == nil {
			t.Fatalf("%q: the command from the name was executed", name)
		}
	}
}
