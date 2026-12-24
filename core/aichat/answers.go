package aichat

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"singbox-launcher/internal/debuglog"
)

// The answers of the launcher to the calls: a compressed file for every part
// of a batch in ai_chat/answers/<conversation>/, apart from the conversation,
// which is written anew at every change. They live as long as it does.

const (
	answersDirName = "answers"
	answersExt     = ".json.gz"

	// answerLines and answerRunes — how much of an answer is shown at once.
	answerLines = 20
	answerRunes = 2000
)

// AnswerHead — the beginning of an answer for the screen.
type AnswerHead struct {
	Text  string
	Shown int // lines in Text
	Lines int // lines in the whole answer
	Cut   bool
}

// HeadOf cuts a long answer to its first lines.
func HeadOf(full string) AnswerHead {
	h := AnswerHead{Lines: strings.Count(full, "\n") + 1}
	runes, lineEnd := 0, 0 // lineEnd — after the last line that fits
	for i, r := range full {
		if runes == answerRunes {
			h.Cut = true
			if h.Shown == 0 { // a single long line
				lineEnd, h.Shown = i, 1
			}
			break
		}
		runes++
		if r == '\n' {
			h.Shown++
			lineEnd = i
			if h.Shown == answerLines {
				h.Cut = true
				break
			}
		}
	}
	if !h.Cut {
		h.Text, h.Shown = full, h.Lines
		return h
	}
	h.Text = full[:lineEnd]
	return h
}

// bodyText — an answer for the screen: JSON with indents, a text as it is.
func bodyText(body any) string {
	if s, ok := body.(string); ok {
		return s
	}
	raw := marshalText(body)
	var b bytes.Buffer
	if err := json.Indent(&b, raw, "", "  "); err != nil {
		return string(raw)
	}
	return b.String()
}

func answersDir(conversation string) string {
	return filepath.Join(answersDirName, base64.RawURLEncoding.EncodeToString([]byte(conversation)))
}

// answersFile — the number of the batch comes from the server: never a path.
func answersFile(conversation, run string, offset int) string {
	name := base64.RawURLEncoding.EncodeToString([]byte(run)) + "." + strconv.Itoa(offset) + answersExt
	return filepath.Join(answersDir(conversation), name)
}

func (s *store) writeAnswers(file string, results []any, clean func([]byte) []byte) {
	s.put(file, func() []byte { return clean(marshalText(results)) })
}

// readAnswers waits for the writes on their way; nil — there is no such file.
func (s *store) readAnswers(file string) []any {
	_ = s.flush() // logged by the store
	f, err := os.Open(filepath.Join(s.dir, file))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			debuglog.WarnLog("aichat: answers not read: %v", err)
		}
		return nil
	}
	defer func() { _ = f.Close() }()
	z, err := gzip.NewReader(f)
	if err != nil {
		debuglog.WarnLog("aichat: answers not read: %v", err)
		return nil
	}
	data, err := io.ReadAll(z)
	var out []any
	if err == nil {
		err = unmarshalNumbers(data, &out)
	}
	if err != nil {
		debuglog.WarnLog("aichat: answers not read: %v", err)
		return nil
	}
	return out
}

func gzipped(data []byte) ([]byte, error) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	if _, err := z.Write(data); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// answersKept — which answers stay on the disk: those of one conversation;
// files, if not nil, — only these of them.
type answersKept struct {
	conversation string
	files        map[string]bool
}

// keepAnswers erases the answers of other conversations in the background.
func (s *store) keepAnswers(conversation string, files map[string]bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	own := answersDir(conversation) + string(filepath.Separator)
	for name := range s.pending {
		if strings.HasPrefix(name, answersDirName) && !strings.HasPrefix(name, own) {
			delete(s.pending, name)
		}
	}
	s.kept = &answersKept{conversation, files}
	s.start()
}

func (s *store) sweepAnswers(k *answersKept) error {
	root := filepath.Join(s.dir, answersDirName)
	dirs, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	own := answersDir(k.conversation)
	var failed error
	for _, d := range dirs {
		dir := filepath.Join(answersDirName, d.Name())
		if dir != own {
			failed = errors.Join(failed, os.RemoveAll(filepath.Join(s.dir, dir)))
			continue
		}
		if k.files == nil {
			continue
		}
		list, err := os.ReadDir(filepath.Join(s.dir, dir))
		failed = errors.Join(failed, err)
		for _, f := range list {
			if name := filepath.Join(dir, f.Name()); !k.files[name] {
				failed = errors.Join(failed, os.RemoveAll(filepath.Join(s.dir, name)))
			}
		}
	}
	return failed
}
