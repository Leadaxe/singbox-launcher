package aichat

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"singbox-launcher/internal/paths"
)

// A conversation nobody touched for thirty days leaves the disk at the start,
// with the answers of the launcher; a younger one stays.
func TestOldConversationIsErased(t *testing.T) {
	for _, c := range []struct {
		name string
		age  time.Duration
		kept bool
	}{
		{"young", keepFor - time.Hour, true},
		{"old", keepFor + time.Hour, false},
	} {
		dir := t.TempDir()
		chatDir := filepath.Join(paths.DataDir(dir).Bin(), dirName)
		write := func(name string, v any) {
			t.Helper()
			data, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(chatDir, name)
			if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, fileMode); err != nil {
				t.Fatal(err)
			}
		}
		device := newDeviceState()
		device.Token, device.Active = "token", true
		write(deviceFileName, device)
		write(conversationFileName, conversationFile{
			V: 1, Saved: time.Now().Add(-c.age).UnixMilli(), Conversation: "c_test", Seq: 2,
			Labels:  labelsFile{Delimiter: "abcdefghijkl"},
			Entries: []entryFile{{Kind: EntryUser, Text: "hello"}, {Kind: EntryRun, RunID: "r"}},
		})
		answer := answersFile("c_test", "r", 0)
		write(answer, []string{"answer"})

		chat := New(Options{API: &fakeAPI{}, Transport: &fakeServer{}, Layout: paths.Layout{Data: paths.DataDir(dir)},
			Host: Host{Version: "test", Locale: func() string { return "en" }}})
		t.Cleanup(chat.Close)
		chat.Load()
		if err := chat.store.flush(); err != nil {
			t.Fatal(err)
		}
		if shown := len(chat.View().Entries) > 0; shown != c.kept {
			t.Errorf("%s: shown %v", c.name, shown)
		}
		for _, name := range []string{conversationFileName, answer} {
			if _, err := os.Stat(filepath.Join(chatDir, name)); (err == nil) != c.kept {
				t.Errorf("%s: %s kept %v, want %v", c.name, name, err == nil, c.kept)
			}
		}
	}
}
