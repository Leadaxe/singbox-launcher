package aichat

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"singbox-launcher/internal/paths"
)

// The only conversation of an older build becomes the first of the list. One
// nobody touched for thirty days is only read, with a younger one the chat goes
// on.
func TestConversationOfAnOlderBuild(t *testing.T) {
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
		write(oldFileName, conversationFile{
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
		if v := chat.View(); len(v.Entries) != 2 || v.CanWrite != c.kept || (v.ReadOnly == ReadOnlyOld) == c.kept {
			t.Errorf("%s: %+v", c.name, v)
		}
		if list := chat.Chats(); len(list) != 1 || list[0].Title != "hello" || list[0].ID != "c_test" {
			t.Errorf("%s: the list: %+v", c.name, list)
		}
		for name, want := range map[string]bool{oldFileName: false, chatFile("c_test"): true, answer: true} {
			if _, err := os.Stat(filepath.Join(chatDir, name)); (err == nil) != want {
				t.Errorf("%s: %s kept %v, want %v", c.name, name, err == nil, want)
			}
		}
	}
}
