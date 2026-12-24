package main

import (
	"os"
	"reflect"
	"testing"
)

// TestForgetLaunchLink — показанная ссылка не уходит в аргументы перезапуска;
// остальные флаги остаются.
func TestForgetLaunchLink(t *testing.T) {
	old := os.Args
	defer func() { os.Args = old }()
	for _, args := range [][]string{
		{"exe", "-tray", "-link", "lxbox://sub/x", "-start"},
		{"exe", "-tray", "--link=lxbox://sub/x", "-start"},
		{"exe", "-tray", "-start", "-link"},
	} {
		os.Args = args
		forgetLaunchLink()
		if want := []string{"exe", "-tray", "-start"}; !reflect.DeepEqual(os.Args, want) {
			t.Errorf("%v → %v", args, os.Args)
		}
	}
}

// TestLinkCannotSmuggleFlags — остаток ссылки с незакодированной кавычкой не
// становится флагом: -purge-data из неё данные не удаляет.
func TestLinkCannotSmuggleFlags(t *testing.T) {
	for _, c := range []struct{ args, want []string }{
		{[]string{"exe", "-link", "lxbox://sub/x", "-purge-data", "-yes"}, []string{"exe", "-link", "lxbox://sub/x"}},
		{[]string{"exe", "--link", "lxbox://sub/x", "-handoff=1|portable|/|/"}, []string{"exe", "-link", "lxbox://sub/x"}},
		{[]string{"exe", "-link=lxbox://sub/x", "-purge-data"}, []string{"exe", "-link=lxbox://sub/x"}},
		{[]string{"exe", "-tray", "-handoff=h", "-link=lxbox://sub/x"}, []string{"exe", "-tray", "-handoff=h", "-link=lxbox://sub/x"}},
		{[]string{"exe", "-purge-data", "-yes"}, []string{"exe", "-purge-data", "-yes"}},
		{[]string{"exe"}, []string{"exe"}},
	} {
		got := trustedArgs(c.args)
		if len(got) > 1 && got[1] == "--link" {
			got = append([]string{got[0], "-link"}, got[2:]...)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v → %v, ждали %v", c.args, got, c.want)
		}
	}
}
