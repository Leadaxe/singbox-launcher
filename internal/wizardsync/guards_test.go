package wizardsync

import "testing"

func TestGuiTextAwaitingProgrammaticFill(t *testing.T) {
	t.Parallel()
	if !GuiTextAwaitingProgrammaticFill(false, "", "x") {
		t.Fatal("before ready, empty widget and non-empty model => await fill")
	}
	if GuiTextAwaitingProgrammaticFill(true, "", "x") {
		t.Fatal("after ready, empty widget is user clear")
	}
	if GuiTextAwaitingProgrammaticFill(false, "a", "y") {
		t.Fatal("non-empty widget => not awaiting fill")
	}
}
