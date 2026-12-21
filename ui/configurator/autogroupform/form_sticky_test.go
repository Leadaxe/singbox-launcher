package autogroupform

import (
	"reflect"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config/configtypes"
)

// Галка "domain" и «+» под рядом (решение владельца 21.12.2026, так же в
// L×Box): с «+» галка читается «domain+» и пишет base_domain|process|dest_ip,
// без неё — «domain» и base_domain.

func newStickyForm(t *testing.T) *Form {
	t.Helper()
	test.NewTempApp(t)
	f := New(Choices{
		Interval:  VarChoices{LabelToValue: map[string]string{}},
		Tolerance: VarChoices{LabelToValue: map[string]string{}},
		URL:       VarChoices{LabelToValue: map[string]string{}},
	})
	f.Content(nil, widget.NewLabel("Mode"))
	return f
}

func balancer(sticky ...string) *configtypes.DirectionAuto {
	return &configtypes.DirectionAuto{Mode: configtypes.AutoModeBalancer, Pool: 3, StickyHash: sticky}
}

func collectSticky(f *Form) []string {
	f.ModeSelect.SetSelected(modeLabel(configtypes.AutoModeBalancer))
	return f.Collect().StickyHash
}

func TestStickyNewGroupProcessDomainPlus(t *testing.T) {
	f := newStickyForm(t)
	f.Load(nil)
	if !f.StickyPlus.Checked || f.StickyChecks["domain"].Text != "domain+" || !f.stickyPlusRow.Visible() {
		t.Fatalf("new group: plus=%v label=%q visible=%v", f.StickyPlus.Checked, f.StickyChecks["domain"].Text, f.stickyPlusRow.Visible())
	}
	if got, want := collectSticky(f), []string{"process", "base_domain|process|dest_ip"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("sticky = %v, want %v", got, want)
	}
}

func TestStickyPlusOffWritesBaseDomain(t *testing.T) {
	f := newStickyForm(t)
	f.Load(balancer("process", "base_domain|process|dest_ip"))
	f.StickyPlus.SetChecked(false)
	if f.StickyChecks["domain"].Text != "domain" {
		t.Fatalf("label = %q", f.StickyChecks["domain"].Text)
	}
	if got, want := collectSticky(f), []string{"process", "base_domain"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("sticky = %v, want %v", got, want)
	}
}

func TestStickyOldHostDomainOpensWithoutPlus(t *testing.T) {
	f := newStickyForm(t)
	f.Load(balancer("process", "domain"))
	if !f.StickyChecks["domain"].Checked || f.StickyPlus.Checked {
		t.Fatalf("old domain: checked=%v plus=%v", f.StickyChecks["domain"].Checked, f.StickyPlus.Checked)
	}
	if got, want := collectSticky(f), []string{"process", "base_domain"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("sticky = %v, want %v", got, want)
	}
}

func TestStickyDomainOffHidesPlusAndReturnsWithIt(t *testing.T) {
	f := newStickyForm(t)
	f.Load(balancer("base_domain"))
	f.StickyChecks["domain"].SetChecked(false)
	if f.stickyPlusRow.Visible() {
		t.Fatal("plus row visible with domain off")
	}
	if got := collectSticky(f); len(got) != 0 {
		t.Fatalf("sticky = %v, want empty (none)", got)
	}
	f.StickyChecks["domain"].SetChecked(true)
	if !f.StickyPlus.Checked {
		t.Fatal("domain re-checked without plus")
	}
}

func TestStickyBalancerOffStaysOff(t *testing.T) {
	f := newStickyForm(t)
	f.Load(balancer())
	if f.StickyChecks["process"].Checked || f.StickyChecks["domain"].Checked {
		t.Fatal("balancer with stickiness off got default checks")
	}
}

func TestStickyChainWithoutCheckKept(t *testing.T) {
	f := newStickyForm(t)
	f.Load(balancer("process|source_ip", "base_domain|process|dest_ip"))
	if got, want := collectSticky(f), []string{"process|source_ip", "base_domain|process|dest_ip"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("sticky = %v, want %v", got, want)
	}
}
