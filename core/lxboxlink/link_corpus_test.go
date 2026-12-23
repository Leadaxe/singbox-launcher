package lxboxlink

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLxboxLinkCorpus — кейсы contract/corpus/lxbox_link (BACKUP.md §13).
func TestLxboxLinkCorpus(t *testing.T) {
	dir := filepath.Join("..", "..", "contract", "corpus", "lxbox_link")
	links, err := filepath.Glob(filepath.Join(dir, "*.link"))
	if err != nil || len(links) == 0 {
		t.Fatalf("корпус недоступен: %v", err)
	}
	for _, p := range links {
		name := strings.TrimSuffix(filepath.Base(p), ".link")
		t.Run(name, func(t *testing.T) {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			var lines []string
			for _, l := range strings.Split(string(b), "\n") {
				if l != "" && !strings.HasPrefix(l, "# ") {
					lines = append(lines, l)
				}
			}
			var want struct {
				Action, URL, Name, Text string
				ErrorContains           string `json:"error_contains"`
			}
			eb, err := os.ReadFile(filepath.Join(dir, name+".expected.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(eb, &want); err != nil {
				t.Fatal(err)
			}
			got, err := Parse(strings.Join(lines, "\n"))
			if want.ErrorContains != "" {
				if err == nil || !strings.Contains(err.Error(), want.ErrorContains) {
					t.Fatalf("ждали отказ %q, получили %+v, %v", want.ErrorContains, got, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Action != want.Action || got.URL != want.URL || got.Name != want.Name {
				t.Fatalf("получили %+v, ждали %+v", got, want)
			}
			if want.Action == ActionNode && got.Text != want.Text {
				t.Fatalf("текст сервера %q, ждали %q", got.Text, want.Text)
			}
		})
	}
}

// Предел текста — отказ, а не трата памяти дальше по пути.
func TestLxboxLinkTooLarge(t *testing.T) {
	_, err := Parse("lxbox://node/vless://" + strings.Repeat("a", MaxTextBytes))
	if err == nil || err.Error() != TextTooLarge {
		t.Fatalf("ждали %q, получили %v", TextTooLarge, err)
	}
}
