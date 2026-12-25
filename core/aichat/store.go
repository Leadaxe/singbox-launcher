package aichat

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// dirName — the folder of the chat next to the state: <DataDir>/bin/ai_chat.
// Neither the export of the settings nor the diagnostic snapshot take it: they
// read their own lists of files.
const dirName = "ai_chat"

const (
	deviceFileName       = "state.json"
	conversationFileName = "conversation.json"
	dirMode              = 0o700
	fileMode             = 0o600
)

// Permissions — what the assistant does without asking. Bypass — everything;
// otherwise what is on it does by itself and about the rest it asks by a card.
type Permissions struct {
	Bypass bool `json:"bypass"`
	Logs   bool `json:"logs"`
	Config bool `json:"config"`
	Change bool `json:"change"`
	API    bool `json:"api"`
	// Keys — a key goes to an address where it is not used yet. Off until the
	// person turns it on.
	Keys bool `json:"keys"`
	// Links — new links in the words of the person are sent whole. Off until the
	// person turns it on.
	Links bool `json:"links"`
}

// sendsLinks — there is no question about the links of a message.
func (p Permissions) sendsLinks() bool { return p.Bypass || p.Links }

func defaultPermissions() Permissions {
	return Permissions{Bypass: true, Logs: true, Config: true, Change: true, API: true}
}

// Level — which model answers: higher is smarter and costs more of the limit.
type Level string

const (
	LevelLow    Level = "low"
	LevelMedium Level = "medium"
	LevelHigh   Level = "high"
)

func validLevel(l Level) Level {
	if l == LevelLow || l == LevelMedium {
		return l
	}
	return LevelHigh
}

// recentLimit — how many conversation numbers are kept: five past ones and the
// current.
const recentLimit = 6

// deviceState — the chat on this computer.
type deviceState struct {
	// Token exists before the activation too: a lost answer of the server is
	// repeated with the same token.
	Token       string      `json:"token,omitempty"`
	Code        string      `json:"code,omitempty"`
	Active      bool        `json:"active"`
	Permissions Permissions `json:"permissions"`
	// Server and Relay — the last address from GitHub.
	Server string `json:"server,omitempty"`
	Relay  string `json:"relay,omitempty"`
	// UsedPct — spent of the code limit, from the last answer; nil — not known.
	UsedPct *int  `json:"used_pct,omitempty"`
	Level   Level `json:"level"`
	// Recent — conversations of this computer, the newest first: by them the
	// server gives the assistant its notes about the past ones.
	Recent []string `json:"recent,omitempty"`
	// OwnOnly — the chat was turned on with an own model: there is no promo
	// code, the regular mode is closed.
	OwnOnly bool `json:"own_only,omitempty"`
	// Own — the connected own model, nil — not connected. OwnKept — the other
	// services with their keys, the newest last: the chat does not use them.
	// OwnChosen — the place the screen was left at. On the disk — deviceFile.
	Own       *ownModel   `json:"-"`
	OwnKept   []ownModel  `json:"-"`
	OwnChosen string      `json:"-"`
	OwnUsage  *modelUsage `json:"own_usage,omitempty"`
}

func newDeviceState() deviceState {
	return deviceState{Permissions: defaultPermissions(), Level: LevelHigh}
}

// store keeps the files of the chat. Writes go one by one in the background,
// the last one of each file wins.
type store struct {
	dir string

	mu      sync.Mutex
	idle    *sync.Cond
	pending map[string]func() []byte // makes the bytes to write; nil — remove the file
	kept    *answersKept             // a sweep of the answers that is due
	running bool
	failed  error
}

func newStore(layout paths.Layout) *store {
	s := &store{dir: filepath.Join(layout.Data.Bin(), dirName), pending: map[string]func() []byte{}}
	s.idle = sync.NewCond(&s.mu)
	return s
}

func (s *store) readDevice() deviceState {
	f := deviceFile{deviceState: newDeviceState()}
	if !s.read(deviceFileName, &f) {
		return newDeviceState()
	}
	st := f.state()
	st.Active = st.Active && st.Token != ""
	st.Level = validLevel(st.Level)
	if len(st.Recent) > recentLimit {
		st.Recent = st.Recent[:recentLimit]
	}
	return st
}

// readConversation — false when there is none or the file cannot be read.
func (s *store) readConversation(out *conversationFile) bool {
	return s.read(conversationFileName, out)
}

func (s *store) read(name string, out any) bool {
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err == nil {
		err = unmarshalNumbers(data, out)
	}
	if err != nil {
		debuglog.WarnLog("aichat: %s not read: %v", name, err)
		return false
	}
	return true
}

func (s *store) writeDevice(st deviceState) {
	data := marshalText(st.file())
	s.put(deviceFileName, func() []byte { return data })
}

// writeConversation — data makes the bytes in the background: a long
// conversation takes tens of milliseconds, and the window waits for the caller.
func (s *store) writeConversation(data func() []byte) { s.put(conversationFileName, data) }

func (s *store) eraseConversation() { s.put(conversationFileName, nil) }

func (s *store) put(name string, data func() []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending[name] = data
	s.start()
}

// start runs the writer; the mutex is held.
func (s *store) start() {
	if !s.running {
		s.running = true
		go s.drain()
	}
}

func (s *store) drain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.pending) > 0 || s.kept != nil {
		batch, kept := s.pending, s.kept
		s.pending, s.kept = map[string]func() []byte{}, nil
		s.mu.Unlock()
		var failed error
		if kept != nil {
			if err := s.sweepAnswers(kept); err != nil {
				debuglog.WarnLog("aichat: old answers not erased: %v", err)
				failed = err
			}
		}
		for name, make := range batch {
			var data []byte
			if make != nil {
				data = make()
			}
			if err := s.write(name, data); err != nil {
				debuglog.WarnLog("aichat: %s not saved: %v", name, err)
				failed = err
			}
		}
		s.mu.Lock()
		s.failed = failed
	}
	s.running = false
	s.idle.Broadcast()
}

// flush waits until everything is on the disk; the error of the last write.
func (s *store) flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for s.running {
		s.idle.Wait()
	}
	return s.failed
}

func (s *store) write(name string, data []byte) error {
	path := filepath.Join(s.dir, name)
	if data == nil {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if strings.HasSuffix(name, answersExt) {
		var err error
		if data, err = gzipped(data); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, fileMode); err != nil {
		return err
	}
	return platform.ReplaceFile(tmp, path)
}

// newToken — 32 random bytes in base64url.
func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// unmarshalNumbers — json.Unmarshal that keeps the numbers of free values.
func unmarshalNumbers(data []byte, out any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	return dec.Decode(out)
}
