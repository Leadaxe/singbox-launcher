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
	"regexp"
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
	deviceFileName = "state.json"
	// chatsDirName — a file for every conversation. oldFileName — the only one of
	// the builds before, see adoptOld.
	chatsDirName = "chats"
	oldFileName  = "conversation.json"
	dirMode      = 0o700
	fileMode     = 0o600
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
	// Account — of the present activation. The server gives a conversation to the
	// code it was begun with: those of another activation are only read.
	Account string `json:"account,omitempty"`
	// OnScreen — the conversation the person looked at last.
	OnScreen string `json:"on_screen,omitempty"`
	// Poll — when to ask the server for messages of the team, see poll.go; nil —
	// it was never asked. Not changed in place.
	Poll *pollState `json:"poll,omitempty"`
	// Shown — the numbers of the messages of the team shown in any conversation,
	// a deleted one too, the newest last. Not changed in place.
	// nil — not moved from the files yet, see moveShown.
	Shown []string `json:"shown"`
	// Gone — the conversations erased here the server is to finish. Not changed
	// in place.
	Gone []finishRecord `json:"finish,omitempty"`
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

	// extra — the fields of a later build.
	extra map[string]json.RawMessage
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
	wipe    bool                     // the conversations are to be erased, before the writes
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
	if raw, err := os.ReadFile(filepath.Join(s.dir, deviceFileName)); err == nil {
		st.extra = unknownFields(raw, f)
	}
	st.Active = st.Active && st.Token != ""
	st.Level = validLevel(st.Level)
	if len(st.Recent) > recentLimit {
		st.Recent = st.Recent[:recentLimit]
	}
	return st
}

var chatNameRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)

func chatFile(key string) string { return filepath.Join(chatsDirName, key+".json") }

// readChat — false when there is none or the file cannot be read.
func (s *store) readChat(key string, out *conversationFile) bool {
	data, err := os.ReadFile(filepath.Join(s.dir, chatFile(key)))
	if err == nil {
		err = unmarshalNumbers(data, out)
	}
	if err != nil {
		debuglog.WarnLog("aichat: conversation %s not read: %v", key, err)
		return false
	}
	out.extra = unknownFields(data, *out)
	return true
}

// adoptOld — the only conversation of the builds before becomes one of the
// list: the file is moved as it is.
func (s *store) adoptOld() {
	var f conversationFile
	if !s.read(oldFileName, &f) || !chatNameRe.MatchString(f.Conversation) {
		return
	}
	err := os.MkdirAll(filepath.Join(s.dir, chatsDirName), dirMode)
	if err == nil {
		err = platform.ReplaceFile(filepath.Join(s.dir, oldFileName), filepath.Join(s.dir, chatFile(f.Conversation)))
	}
	if err != nil {
		debuglog.WarnLog("aichat: the conversation of an older build not moved: %v", err)
	}
}

// readHeads — the heads of the conversations by their keys. A file that cannot
// be read has a head that says so.
func (s *store) readHeads() map[string]chatHead {
	out := map[string]chatHead{}
	list, err := os.ReadDir(filepath.Join(s.dir, chatsDirName))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			debuglog.WarnLog("aichat: conversations not read: %v", err)
		}
		return out
	}
	for _, f := range list {
		key := strings.TrimSuffix(f.Name(), ".json")
		if key == f.Name() || key == authorKey || !chatNameRe.MatchString(key) {
			continue
		}
		head, err := readHead(filepath.Join(s.dir, chatsDirName, f.Name()))
		if err != nil {
			debuglog.WarnLog("aichat: conversation %s not read: %v", key, err)
			head = chatHead{broken: true}
			if info, err := f.Info(); err == nil {
				head.Last = info.ModTime().UnixMilli()
			}
		}
		out[key] = head
	}
	return out
}

// readHead reads only the beginning of the file: the head is its first field. A
// file of an older build has none and is read whole.
func readHead(path string) (chatHead, error) {
	f, err := os.Open(path)
	if err != nil {
		return chatHead{}, err
	}
	defer func() { _ = f.Close() }()
	dec := json.NewDecoder(f)
	brace, err := dec.Token()
	if err != nil {
		return chatHead{}, err
	}
	name, err := dec.Token()
	if err != nil {
		return chatHead{}, err
	}
	if brace == json.Delim('{') && name == "head" {
		var h chatHead
		err = dec.Decode(&h)
		return h, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return chatHead{}, err
	}
	var whole conversationFile
	if err := unmarshalNumbers(data, &whole); err != nil {
		return chatHead{}, err
	}
	return whole.oldHead(), nil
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

// unknownIn — the fields of a file of a later build.
func (s *store) unknownIn(name string, known any) map[string]json.RawMessage {
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		return nil
	}
	return unknownFields(data, known)
}

func (s *store) writeDevice(st deviceState) {
	data := withFields(marshalText(st.file()), st.extra)
	s.put(deviceFileName, func() []byte { return data })
}

// writeChat — data makes the bytes in the background: a long conversation takes
// tens of milliseconds, and the window waits for the caller.
func (s *store) writeChat(key string, data func() []byte) { s.put(chatFile(key), data) }

func (s *store) eraseChat(key string) { s.put(chatFile(key), nil) }

func (s *store) eraseAll() (failed error) {
	names := []string{oldFileName, answersDirName}
	list, err := os.ReadDir(filepath.Join(s.dir, chatsDirName))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		failed = err
	}
	for _, f := range list {
		name := filepath.Join(chatsDirName, f.Name())
		if isOurFile(name) {
			continue
		}
		if head, err := readHead(filepath.Join(s.dir, name)); err == nil && head.foreign() {
			continue
		}
		names = append(names, name)
	}
	for _, name := range names {
		if err := os.RemoveAll(filepath.Join(s.dir, name)); err != nil {
			debuglog.WarnLog("aichat: %s not erased: %v", name, err)
			failed = err
		}
	}
	return failed
}

// eraseChats erases all the conversations with their answers, those not written
// yet too.
func (s *store) eraseChats() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for name := range s.pending {
		if name != deviceFileName && !isOurFile(name) {
			delete(s.pending, name)
		}
	}
	s.wipe, s.kept = true, nil
	s.start()
}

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
	for len(s.pending) > 0 || s.kept != nil || s.wipe {
		batch, kept, wipe := s.pending, s.kept, s.wipe
		s.pending, s.kept, s.wipe = map[string]func() []byte{}, nil, false
		s.mu.Unlock()
		var failed error
		if wipe {
			failed = s.eraseAll()
		}
		if kept != nil {
			if err := s.sweepAnswers(kept); err != nil {
				debuglog.WarnLog("aichat: old answers not erased: %v", err)
				failed = err
			}
		}
		// The list of the shown messages goes after the conversations they are in.
		names := make([]string, 0, len(batch))
		for name := range batch {
			if name != deviceFileName {
				names = append(names, name)
			}
		}
		if _, ok := batch[deviceFileName]; ok {
			names = append(names, deviceFileName)
		}
		for _, name := range names {
			var data []byte
			bytesOf := batch[name]
			if bytesOf != nil {
				data = bytesOf()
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
