// Package ownaccess finds the settings that open this computer: remote sign-in,
// a program to run, a folder to write into. The list is of the contract: the
// fields own_only of the registry. A person is asked about them when a server
// comes from elsewhere: pasted, by a link or added by the assistant.
package ownaccess

import (
	"encoding/base64"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"

	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/lxboxlink"
)

// Kind — what the setting does.
type Kind string

const (
	RemoteSignIn Kind = "remote_sign_in"
	RunsProgram  Kind = "runs_program"
	OwnFolder    Kind = "own_folder"
)

var kindOf = map[string]Kind{"ssh_server": RemoteSignIn, "csd": RunsProgram, "hip": RunsProgram, "tncc": RunsProgram}

// fields — the lower-case names: the core reads keys in any case.
func fields() map[string]Kind {
	fieldsOnce.Do(func() {
		fieldKinds = map[string]Kind{}
		for _, name := range registry.MustGet().OwnOnlyFields() {
			kind, ok := kindOf[name]
			if !ok {
				kind = OwnFolder
			}
			fieldKinds[strings.ToLower(name)] = kind
		}
	})
	return fieldKinds
}

// sync.Once: sync.OnceValue is not in go1.20 of the Windows 7 build.
var (
	fieldsOnce sync.Once
	fieldKinds map[string]Kind
)

// Find — the kinds among the values of a decoded JSON or in a text: a document, a
// link lxbox://, or a text with them.
func Find(v any) []Kind {
	seen := map[Kind]bool{}
	walk(v, seen, 0)
	out := make([]Kind, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] > out[j] })
	return out
}

const maxDepth = 64

func walk(v any, seen map[Kind]bool, depth int) {
	if depth > maxDepth {
		return
	}
	switch v := v.(type) {
	case map[string]any:
		for key, x := range v {
			if kind, ok := fields()[strings.ToLower(key)]; ok && !switchedOff(x) {
				seen[kind] = true
			}
			walk(key, seen, depth+1)
			walk(x, seen, depth+1)
		}
	case []any:
		for _, x := range v {
			walk(x, seen, depth+1)
		}
	case string:
		text(v, seen, depth)
	}
}

// switchedOff — nothing is opened: null, false, an empty text or enabled: false.
func switchedOff(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case bool:
		return !v
	case string:
		return strings.TrimSpace(v) == ""
	case map[string]any:
		on, has := v["enabled"].(bool)
		return len(v) == 0 || has && !on
	}
	return false
}

var link = regexp.MustCompile(`(?i)lxbox://\S+`)

func text(s string, seen map[Kind]bool, depth int) {
	if len(s) < 3 {
		return
	}
	// Documents in the text, wherever they begin.
	for rest := s; ; {
		i := strings.IndexAny(rest, "{[")
		if i < 0 {
			break
		}
		rest = rest[i:]
		var doc any
		d := json.NewDecoder(strings.NewReader(rest))
		if d.Decode(&doc) != nil {
			// Not JSON the way it is written (comments, a cut): by the names.
			names(rest, seen)
			break
		}
		walk(doc, seen, depth+1)
		rest = rest[d.InputOffset():]
	}
	for _, l := range link.FindAllString(s, -1) {
		if parsed, err := lxboxlink.Parse(l); err == nil && parsed.Text != s {
			walk(parsed.Text, seen, depth+1)
		}
	}
	if !strings.ContainsAny(s, "{[") {
		packed := strings.Join(strings.Fields(s), "")
		for _, enc := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
			if raw, err := enc.DecodeString(strings.TrimRight(packed, "=")); err == nil && strings.ContainsAny(string(raw), "{[") {
				walk(string(raw), seen, depth+1)
				break
			}
		}
	}
}

func names(s string, seen map[Kind]bool) {
	s = strings.ToLower(s)
	for name, kind := range fields() {
		if strings.Contains(s, `"`+name+`"`) {
			seen[kind] = true
		}
	}
}
