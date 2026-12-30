package srstag

import (
	"path/filepath"
	"strings"
	"testing"
)

// The name of a rule set comes from its address and never leads out of the folder
// of rule sets, whatever the system; an ordinary name does not change.
func TestTagNameStaysInFolder(t *testing.T) {
	for _, url := range []string{"https://a.example/..%5C..%5Cx.srs", "https://a.example/C:%5Cx.json", "https://a.example/a%2F..%2Fx.srs"} {
		name := FileName(TagFromURL(url))
		if strings.ContainsAny(name, `/\\:`) || filepath.Base(name) != name {
			t.Errorf("%s -> %s", url, name)
		}
	}
	if got := TagFromURL("https://example.com/path/geoip-ru.srs"); !strings.HasPrefix(got, "geoip-ru-") {
		t.Errorf("an ordinary name changed: %s", got)
	}
	if name := FileName(`..\x`); name != ".._x.srs" {
		t.Errorf("a tag as a path: %s", name)
	}
}
