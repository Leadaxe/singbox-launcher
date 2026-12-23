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
