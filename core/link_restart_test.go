package core

import (
	"flag"
	"strings"
	"testing"

	"singbox-launcher/internal/linkscheme"
	"singbox-launcher/internal/paths"
)

// TestRestartArgsPutTheLinkLast — свой перезапуск с повышением: ссылка одним
// аргументом и последней, -handoff перед ней; без флагов запуска её нет.
func TestRestartArgsPutTheLinkLast(t *testing.T) {
	old := flag.CommandLine
	defer func() { flag.CommandLine = old }()
	flag.CommandLine = flag.NewFlagSet("t", flag.ContinueOnError)
	flag.String(linkscheme.FlagName, "", "")
	flag.Bool(trayFlagName, false, "")
	const link = `lxbox://sub/x" -purge-data "`
	if err := flag.CommandLine.Parse([]string{"-tray", "-link", link}); err != nil {
		t.Fatal(err)
	}
	args := restartArgs(paths.Layout{}, false, true)
	n := len(args)
	if n < 3 || args[n-1] != "-link="+link || !strings.HasPrefix(args[n-2], "-"+HandoffFlagName+"=") {
		t.Fatalf("аргументы: %q", args)
	}
	for _, a := range restartArgs(paths.Layout{}, false, false) {
		if strings.HasPrefix(a, "-link") {
			t.Fatalf("ссылка повторится: %q", a)
		}
	}
}
