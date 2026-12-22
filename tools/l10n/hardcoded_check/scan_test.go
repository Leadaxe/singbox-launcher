package main

import (
	"go/token"
	"testing"
)

var testPos = Positions{"NewLabel": {0}, "ShowErrorText": {1, 2}}

func scanTest(t *testing.T, src string) []Site {
	t.Helper()
	sites, err := ScanFile(token.NewFileSet(), "demo.go", []byte(src), testPos)
	if err != nil {
		t.Fatal(err)
	}
	return sites
}

func TestFindsHardcoded(t *testing.T) {
	sites := scanTest(t, `package demo

func f() {
	_ = NewLabel("Plain hardcode")
	ShowErrorText(nil, "Title here", "Body here")
}
`)
	if len(sites) != 3 {
		t.Fatalf("sites = %v, want 3", sites)
	}
}

func TestLocaleWrapIsLegal(t *testing.T) {
	sites := scanTest(t, `package demo

func f() {
	_ = NewLabel(locale.T("Wrapped"))
}
`)
	if len(sites) != 0 {
		t.Errorf("wrapped literal flagged: %v", sites)
	}
}

func TestExemptSameLineAndAbove(t *testing.T) {
	sites := scanTest(t, `package demo

func f() {
	_ = NewLabel("wire-tag") // l10n-exempt: wire tag
	// l10n-exempt: sample
	_ = NewLabel("sample text")
	_ = NewLabel("Not exempt")
}
`)
	if len(sites) != 1 || sites[0].Text != "Not exempt" {
		t.Errorf("sites = %v, want only Not exempt", sites)
	}
}

func TestSymbolsSkipped(t *testing.T) {
	sites := scanTest(t, `package demo

func f() {
	_ = NewLabel("?")
	_ = NewLabel("")
	_ = NewLabel("→ · ✕")
	_ = NewLabel("100%")
}
`)
	if len(sites) != 0 {
		t.Errorf("symbol-only literals flagged: %v", sites)
	}
}

func TestUnwatchedFunctionIgnored(t *testing.T) {
	sites := scanTest(t, `package demo

func f() {
	log("Some log message")
	_ = errors.New("not a display position")
}
`)
	if len(sites) != 0 {
		t.Errorf("unwatched calls flagged: %v", sites)
	}
}

func TestConcatSprintfAndVariables(t *testing.T) {
	sites := scanTest(t, `package demo

func f(n int, err error) {
	_ = NewLabel("Error: " + err.Error())
	_ = NewLabel(fmt.Sprintf("%d events (%s)", n, "new"))
	title := "Target: " + name()
	if n == 0 {
		title = "Nothing picked"
	}
	_ = NewLabel(title)
	_ = NewLabel(title)
}
`)
	want := []string{"Error: ", "%d events (%s)", "new", "Target: ", "Nothing picked"}
	if len(sites) != len(want) {
		t.Fatalf("sites = %v, want %v", sites, want)
	}
	for i, w := range want {
		if sites[i].Text != w {
			t.Errorf("site %d = %q, want %q", i, sites[i].Text, w)
		}
	}
}

func TestComposedTextLegal(t *testing.T) {
	sites := scanTest(t, `package demo

func f(n int) {
	_ = NewLabel(fmt.Sprintf("%s:%d · %5.1f%%", host, n, x))
	_ = NewLabel("· " + locale.Tf("%d events", n))
	text := locale.T("Wrapped")
	_ = NewLabel(text)
	log(strings.Join([]string{"not shown"}, ""))
	text2 := "tag" // l10n-exempt: wire tag
	_ = NewLabel(text2)
}

func g() {
	text := "Another function"
	log(text)
}
`)
	if len(sites) != 0 {
		t.Errorf("legal text flagged: %v", sites)
	}
}
