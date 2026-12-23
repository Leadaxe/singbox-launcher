package aichat

import (
	"io/fs"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/core/template"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// Files under bin/ whose names their owners (internal/locale, core/services)
// do not export.
const (
	settingsFileName       = "settings.json"
	remoteMachinesFileName = "remote-daemons.json"
)

// secretCollector gathers the keys of the whole launcher into the label table
// of a conversation: states of this computer and of the remote machines, built
// configs, launcher settings, pairing keys. Called before every send; a file
// that has not changed is not read again.
type secretCollector struct {
	labels *secretLabels
	layout paths.Layout

	mu   sync.Mutex
	seen map[string]fileStamp
}

type fileStamp struct {
	size int64
	mod  time.Time
}

func newSecretCollector(labels *secretLabels, layout paths.Layout) *secretCollector {
	return &secretCollector{labels: labels, layout: layout, seen: map[string]fileStamp{}}
}

func (c *secretCollector) collect() {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Names of the secret variables first: the states are read by them.
	tpl := template.ResolveTemplate(c.layout).Path
	renamed := c.each([]string{tpl}, func(_ string, data []byte) error {
		doc, err := decodeJSON(jsonc.ToJSON(data))
		if err != nil {
			return err
		}
		c.labels.addNames(secretVarNames(doc))
		return nil
	})
	if renamed {
		c.seen = map[string]fileStamp{tpl: c.seen[tpl]}
	}
	c.each(c.jsonFiles(), func(_ string, data []byte) error {
		doc, err := decodeJSON(jsonc.ToJSON(data))
		if err != nil {
			return err
		}
		c.labels.collect(doc)
		return nil
	})
	c.each(c.keyFiles(), func(_ string, data []byte) error {
		if text := strings.TrimSpace(string(data)); strings.Contains(text, "PRIVATE KEY") {
			c.labels.collectValue(text, OriginOther, "")
		}
		return nil
	})
}

// each reads the files changed since the last time; true — there were some.
func (c *secretCollector) each(files []string, read func(path string, data []byte) error) bool {
	any := false
	for _, p := range files {
		st, err := os.Stat(p)
		if err != nil {
			continue // no such file: nothing to hide in it
		}
		stamp := fileStamp{size: st.Size(), mod: st.ModTime()}
		if old, ok := c.seen[p]; ok && old == stamp {
			continue
		}
		data, err := os.ReadFile(p)
		if err == nil {
			err = read(p, data)
		}
		if err != nil {
			debuglog.WarnLog("aichat: keys of %s not collected: %v", filepath.Base(p), err)
			continue
		}
		c.seen[p] = stamp
		any = true
	}
	return any
}

func (c *secretCollector) jsonFiles() []string {
	// The state in use first: its subscriptions name the keys.
	out := append([]string{platform.GetWizardStatePath(c.layout.Data)}, c.stateFiles()...)
	out = append(out,
		filepath.Join(c.layout.Data.Bin(), settingsFileName),
		filepath.Join(c.layout.Data.Bin(), remoteMachinesFileName),
		platform.GetOutboundsCachePath(c.layout.Data),
		platform.GetConfigPath(c.layout.Data))
	return out
}

// stateFiles — settings of this computer and of the remote machines, saved
// snapshots and built machine configs included.
func (c *secretCollector) stateFiles() []string {
	return filesUnder(platform.GetWizardStatesDir(c.layout.Data), func(name string) bool {
		return strings.HasSuffix(name, ".json")
	})
}

func (c *secretCollector) keyFiles() []string {
	pem := func(name string) bool { return strings.Contains(name, "key") }
	return append(filesUnder(platform.GetDaemonIdentityDir(c.layout.Data), pem),
		filesUnder(filepath.Join(c.layout.Data.Bin(), constants.RemoteDaemonsDirName), pem)...)
}

func filesUnder(dir string, match func(name string) bool) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // an unreadable branch: the rest is still collected
		}
		if !d.IsDir() && match(strings.ToLower(d.Name())) {
			out = append(out, p)
		}
		return nil
	})
	return out
}

// secretVarNames — names of the `type: secret` variables of the template.
func secretVarNames(doc any) []string {
	var out []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if t, _ := x["type"].(string); strings.EqualFold(t, "secret") {
				if n, _ := x["name"].(string); n != "" {
					out = append(out, n)
				}
			}
			for _, e := range x {
				walk(e)
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(doc)
	return out
}

// ─── the address a key belongs to ───

// A host name: at least one dot and a last part of letters, an IDN one
// included; IPv4; IPv6.
var addressRe = regexp.MustCompile(`(?i)[\p{L}\p{N}_-]+(?:\.[\p{L}\p{N}_-]+)+|(?:[0-9a-f]{0,4}:){2,}[0-9a-f.]{0,15}`)

var hostLabelRe = regexp.MustCompile(`(?i)^(?:\p{L}{2,}|xn--[a-z0-9-]+)$`)

// addressKeys — fields that hold an address whatever it looks like.
var addressKeys = map[string]bool{
	"server": true, "server_name": true, "address": true, "addr": true, "host": true, "url": true,
}

// addressesIn — every address named in a document or a text.
func addressesIn(v any) map[string]bool {
	out := map[string]bool{}
	addressesInto(out, v)
	return out
}

func addressesInto(out map[string]bool, v any) {
	walkStrings(v, func(s string) { textAddresses(out, s) })
	var fields func(v any)
	fields = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, e := range x {
				if s, ok := e.(string); ok && s != "" && addressKeys[strings.ToLower(k)] && !strings.ContainsAny(s, "/⟦ ") {
					out[strings.ToLower(s)] = true
				}
				fields(e)
			}
		case []any:
			for _, e := range x {
				fields(e)
			}
		case string:
			// A node body kept as a text.
			if t := strings.TrimSpace(x); strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
				if doc, err := decodeJSON([]byte(x)); err == nil {
					fields(doc)
				}
			}
		}
	}
	fields(v)
}

func textAddresses(out map[string]bool, text string) {
	for _, m := range addressRe.FindAllString(text, -1) {
		m = strings.ToLower(m)
		if ip, err := netip.ParseAddr(m); err == nil {
			out[ip.String()] = true
			continue
		}
		if hostLabelRe.MatchString(m[strings.LastIndexByte(m, '.')+1:]) {
			out[m] = true
		}
	}
	// A host without dots (localhost, a number) counts when it stands in a link.
	for _, link := range urlRe.FindAllString(text, -1) {
		if u, err := url.Parse("x://" + authorityHost(link)); err == nil && u.Hostname() != "" {
			out[strings.ToLower(u.Hostname())] = true
		}
	}
}

// homeAddresses — the addresses next to a key in the record of the server, the
// subscription or the machine it belongs to; nil — the key is of none of them.
func (c *secretCollector) homeAddresses(id keyID) map[string]bool {
	var out map[string]bool
	// Inside `origin.raw` JSON is escaped twice.
	needles := spellings(id.full())
	if id.spell != "" {
		needles = append(needles, spellings(id.spell)...)
	}
	look := func(record any) {
		text := string(marshalText(record))
		for _, n := range needles {
			if strings.Contains(text, n) {
				if out == nil {
					out = map[string]bool{}
				}
				addressesInto(out, record)
				return
			}
		}
	}
	for _, p := range append(c.stateFiles(), filepath.Join(c.layout.Data.Bin(), remoteMachinesFileName)) {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		doc, err := decodeJSON(jsonc.ToJSON(data))
		if err != nil {
			continue
		}
		records, _ := doc.([]any) // the list of machines
		if m, ok := doc.(map[string]any); ok {
			records, _ = m["sources"].([]any)
		}
		for _, r := range records {
			source, ok := r.(map[string]any)
			nodes, _ := source["nodes"].([]any)
			if !ok || nodes == nil {
				look(r)
				continue
			}
			// The key belongs to one node, not to the whole folder.
			for _, n := range nodes {
				look(n)
			}
			alone := make(map[string]any, len(source))
			for k, v := range source {
				if k != "nodes" {
					alone[k] = v
				}
			}
			look(alone)
		}
	}
	return out
}
