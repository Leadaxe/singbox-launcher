package aichat

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/config/subscription"
)

// SecretOrigin — where a secret comes from, for the "uses key" line of a card.
type SecretOrigin string

const (
	OriginNamed      SecretOrigin = "named" // a server, a subscription or a machine: see Owner
	OriginWarp       SecretOrigin = "warp"
	OriginDebugAPI   SecretOrigin = "debug_api"
	OriginLocalProxy SecretOrigin = "local_proxy"
	OriginMessage    SecretOrigin = "message" // the person wrote it in the chat
	OriginOther      SecretOrigin = "other"
)

// KeyRef names a secret for the window; the value never leaves the package.
type KeyRef struct {
	Origin SecretOrigin `json:"origin"`
	Owner  string       `json:"owner,omitempty"`
}

type secret struct {
	number int
	value  string
	KeyRef
}

// KeyUse — a key a call gets when it runs. Host — the address the key goes to
// when it stands inside a link.
type KeyUse struct {
	KeyRef
	Host string `json:"host,omitempty"`

	value string
}

// unknownLabelError — a call named a label this conversation never had.
type unknownLabelError string

func (e unknownLabelError) Error() string { return "unknown secret label: " + string(e) }

// storageSecretKeys — names of fields with keys outside of node bodies: the
// files of the launcher and its API.
var storageSecretKeys = []string{
	"private_key_der", "token", "license", "client_id", "account_id", "device_id",
	"hwid", "x-hwid", "debug_api_token", "daemon_secret", "secret",
	"proxy_pass", "proxy_password", "proxy_in_password", "clash_secret",
	"invite", "url_at_fetch",
}

// nodeOnlyKeys — names the registry calls a key only inside a node body:
// elsewhere the same word means something else (the key of a variable, the user
// of a rule).
var nodeOnlyKeys = map[string]bool{"key": true, "user": true, "auth": true, "obfs": true}

// minPlainLength — a shorter secret is not searched for in free text: ports and
// dates would suffer.
const minPlainLength = 8

// secretLabels is the label table of one conversation. Everything that leaves
// the computer passes through mask/maskText; the values come back only through
// restoreAPI/restoreBody, in a batch that may change things.
type secretLabels struct {
	mu        sync.Mutex
	delimiter string
	names     map[string]bool
	byValue   map[string]*secret
	all       []*secret

	// needles — first bytes of a searched string → the strings, longer first.
	needles map[string][]needle
	indexed map[string]bool

	encodedDelimiter string
	labelRe          *regexp.Regexp
	encodedLabelRe   *regexp.Regexp
}

type needle struct {
	text  string
	value string
}

func newSecretLabels() *secretLabels { return newSecretLabelsWith(randomDelimiter()) }

func newSecretLabelsWith(delimiter string) *secretLabels {
	enc := encodeComponent(delimiter)
	l := &secretLabels{
		delimiter:        delimiter,
		names:            map[string]bool{},
		byValue:          map[string]*secret{},
		needles:          map[string][]needle{},
		indexed:          map[string]bool{},
		encodedDelimiter: enc,
		labelRe:          regexp.MustCompile(regexp.QuoteMeta(delimiter) + `KEY(\d+)` + regexp.QuoteMeta(delimiter)),
		encodedLabelRe:   regexp.MustCompile(`(?i)` + regexp.QuoteMeta(enc) + `KEY(\d+)` + regexp.QuoteMeta(enc)),
	}
	for _, n := range storageSecretKeys {
		l.names[n] = true
	}
	for n := range registrySecretNames() {
		l.names[n] = true
	}
	// The delimiter found in foreign data becomes a label itself: nobody can
	// forge a label.
	l.index(delimiter, delimiter)
	return l
}

type labelsFile struct {
	Delimiter string      `json:"delimiter"`
	Secrets   [][3]string `json:"secrets"`
}

// toFile / labelsFromFile keep the table of a saved conversation: the numbers
// stay the same.
func (l *secretLabels) toFile() labelsFile {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := labelsFile{Delimiter: l.delimiter, Secrets: make([][3]string, 0, len(l.all))}
	for _, s := range l.all {
		f.Secrets = append(f.Secrets, [3]string{s.value, string(s.Origin), s.Owner})
	}
	return f
}

func labelsFromFile(f labelsFile) (*secretLabels, error) {
	if len(f.Delimiter) < minPlainLength {
		return nil, constError("saved labels: no delimiter")
	}
	l := newSecretLabelsWith(f.Delimiter)
	for i, s := range f.Secrets {
		if got := l.register(s[0], SecretOrigin(s[1]), s[2]); got.number != i+1 {
			return nil, constError("saved labels: a repeated value")
		}
	}
	return l, nil
}

func randomString(alphabet string, n int) string {
	out := make([]byte, n)
	size := big.NewInt(int64(len(alphabet)))
	for i := range out {
		k, err := rand.Int(rand.Reader, size)
		if err != nil {
			// No system randomness: a predictable marker or token is worse than a stop.
			panic("aichat: random: " + err.Error())
		}
		out[i] = alphabet[k.Int64()]
	}
	return string(out)
}

func randomDelimiter() string {
	return "⟦" + randomString("abcdefghijkmnpqrstuvwxyz23456789", 8) + "⟧"
}

// encodeComponent — percent-encoding of a query value, a space as %20.
func encodeComponent(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func (l *secretLabels) label(s *secret) string {
	return l.delimiter + "KEY" + strconv.Itoa(s.number) + l.delimiter
}

// addNames — names of the secret variables of the template.
func (l *secretLabels) addNames(names []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, n := range names {
		l.names[strings.ToLower(n)] = true
	}
}

// ─── collecting ───

// collect remembers every key of a document: a file of the launcher or an
// answer of its API.
func (l *secretLabels) collect(doc any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.walk(doc, nil, OriginOther, "", false)
}

// collectValue remembers one key by itself.
func (l *secretLabels) collectValue(value string, origin SecretOrigin, owner string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if isRealSecret(value) {
		l.register(value, origin, owner)
	}
}

func (l *secretLabels) register(value string, origin SecretOrigin, owner string) *secret {
	if known := l.byValue[value]; known != nil {
		// A key first seen without an owner gets one when it is found again.
		if known.Owner == "" && owner != "" {
			known.KeyRef = KeyRef{Origin: OriginNamed, Owner: owner}
		}
		return known
	}
	s := &secret{number: len(l.all) + 1, value: value, KeyRef: KeyRef{Origin: origin, Owner: owner}}
	l.all = append(l.all, s)
	l.byValue[value] = s
	if len(value) >= minPlainLength {
		for _, v := range spellings(value) {
			l.index(v, value)
		}
		// A link is printed in errors without its fragment.
		if i := strings.IndexByte(value, '#'); i > 0 && strings.Contains(value[:i], "://") {
			for _, v := range spellings(value[:i]) {
				l.index(v, value)
			}
		}
	}
	return s
}

// spellings — the ways a value is written in what leaves the computer: as is,
// percent-encoded, inside a JSON string and inside a JSON text kept in one.
func spellings(value string) []string {
	plain, html := quoteBody(value), quoteBodyHTML(value)
	return []string{
		value,
		encodeComponent(value),
		url.QueryEscape(value),
		url.PathEscape(value),
		plain, html,
		quoteBody(plain), quoteBody(html), quoteBodyHTML(html),
	}
}

func (l *secretLabels) index(text, value string) {
	if len(text) < minPlainLength || l.indexed[text] {
		return
	}
	l.indexed[text] = true
	head := text[:minPlainLength]
	list := append(l.needles[head], needle{text: text, value: value})
	sort.SliceStable(list, func(i, j int) bool { return len(list[i].text) > len(list[j].text) })
	l.needles[head] = list
}

// ─── outgoing ───

// mask — a copy of the document with labels instead of keys. New keys are
// remembered.
func (l *secretLabels) mask(doc any) any {
	l.mu.Lock()
	defer l.mu.Unlock()
	// First the whole document: a key may stand in a text before its field.
	l.walk(doc, nil, OriginOther, "", false)
	return l.walk(doc, nil, OriginOther, "", true)
}

// maskText — a text with labels. message — the person wrote it: a web link with
// a path or parameters may be a subscription and is hidden too.
func (l *secretLabels) maskText(text string, message bool) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.maskTextLocked(text, message)
}

type span struct{ from, to int }

func (l *secretLabels) maskTextLocked(text string, message bool) string {
	if text == "" {
		return text
	}
	origin := OriginOther
	if message {
		origin = OriginMessage
	}
	spans := textSpans(text, message, l.names)
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].from != spans[j].from {
			return spans[i].from < spans[j].from
		}
		return spans[i].to > spans[j].to
	})
	var out strings.Builder
	kept, next := 0, 0
	for i := 0; i < len(text); {
		for next < len(spans) && spans[next].from < i {
			next++
		}
		end := 0
		var s *secret
		if next < len(spans) && spans[next].from == i {
			end = spans[next].to
			s = l.register(text[i:end], origin, "")
		} else if n, ok := l.hitAt(text, i); ok {
			end = i + len(n.text)
			s = l.register(n.value, OriginOther, "")
		}
		if s == nil {
			i++
			continue
		}
		out.WriteString(text[kept:i])
		out.WriteString(l.label(s))
		i, kept = end, end
	}
	if kept == 0 {
		return text
	}
	out.WriteString(text[kept:])
	return out.String()
}

func (l *secretLabels) hitAt(text string, i int) (needle, bool) {
	if i+minPlainLength > len(text) {
		return needle{}, false
	}
	for _, n := range l.needles[text[i:i+minPlainLength]] {
		if strings.HasPrefix(text[i:], n.text) {
			return n, true
		}
	}
	return needle{}, false
}

var (
	urlRe      = regexp.MustCompile("[A-Za-z][A-Za-z0-9+.\\-]*://[^\\s\"'<>`]+")
	iniKeyRe   = regexp.MustCompile(`(?i)(?:PrivateKey|PresharedKey|HeaderProtectionKey)\s*=\s*([^\s"\\]+)`)
	pemRe      = regexp.MustCompile(`(?i)-----BEGIN [A-Z0-9 ]*(?:PRIVATE KEY|Static key)[A-Z0-9 ]*-----[\s\S]*?-----END [^-]*-----`)
	userPassRe = regexp.MustCompile(`(?is)<auth-user-pass>(.+?)</auth-user-pass>`)
	jsonPairRe = regexp.MustCompile(`"([A-Za-z_\-]+)"\s*:\s*"((?:[^"\\]|\\.)+)"`)
	base64Re   = regexp.MustCompile(`^[A-Za-z0-9+/_\-\s]{40,}={0,2}\s*$`)
)

// urlTail — signs after a link in a text are not a part of it.
const urlTail = ".,;:!?)]}»\\"

// textSpans — parts of a text hidden as a whole: links with keys, keys of INI
// and JSON, PEM.
func textSpans(text string, message bool, names map[string]bool) []span {
	if isEncodedLinks(text) {
		return []span{{0, len(text)}}
	}
	var out []span
	if strings.Contains(text, "://") {
		for _, m := range urlRe.FindAllStringIndex(text, -1) {
			link := strings.TrimRight(text[m[0]:m[1]], urlTail)
			if s, ok := linkSpan(link, message); ok {
				out = append(out, span{m[0] + s.from, m[0] + s.to})
			}
		}
	}
	group := func(re *regexp.Regexp) {
		for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
			out = append(out, span{m[2], m[3]})
		}
	}
	if strings.Contains(text, "=") {
		group(iniKeyRe)
	}
	if strings.Contains(text, "auth-user-pass") {
		group(userPassRe)
	}
	if strings.Contains(text, "-----BEGIN") || strings.Contains(text, "-----begin") {
		for _, m := range pemRe.FindAllStringIndex(text, -1) {
			out = append(out, span{m[0], m[1]})
		}
	}
	if strings.Contains(text, `":`) || strings.Contains(text, `" :`) {
		for _, m := range jsonPairRe.FindAllStringSubmatchIndex(text, -1) {
			if names[strings.ToLower(text[m[2]:m[3]])] && isRealSecret(text[m[4]:m[5]]) {
				out = append(out, span{m[4], m[5]})
			}
		}
	}
	return out
}

// linkSpan — what to hide in one link; false — nothing.
func linkSpan(link string, message bool) (span, bool) {
	at := strings.Index(link, "://") + 3
	scheme := strings.ToLower(link[:at-3])
	whole := span{0, len(link)}
	web := scheme == "http" || scheme == "https"
	if !web && subscription.IsDirectLink(link) {
		return whole, true
	}
	authority := link[at:]
	if i := strings.IndexAny(authority, `/?#\`); i >= 0 {
		authority = authority[:i]
	}
	if message {
		if web {
			// A path or parameters may be the key of a subscription.
			if rest := link[at+len(authority):]; len(rest) > 1 {
				return whole, true
			}
		} else if strings.Contains(strings.ToLower(link), "%3a%2f%2f") ||
			(len(authority) >= 40 && !strings.ContainsAny(authority, ".:")) {
			// An import link with a subscription inside, or a node link this
			// build does not know, packed in base64.
			return whole, true
		}
	}
	if i := strings.LastIndexByte(authority, '@'); i > 0 {
		return span{at, at + i}, true
	}
	return span{}, false
}

// isEncodedLinks — a subscription body or a link without its scheme: base64
// with links under it.
func isEncodedLinks(text string) bool {
	if len(text) < 40 || !base64Re.MatchString(text) {
		return false
	}
	raw := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r', '\f', '\v', '=':
			return -1
		case '-':
			return '+'
		case '_':
			return '/'
		}
		return r
	}, text)
	b, err := base64.RawStdEncoding.DecodeString(raw)
	return err == nil && strings.Contains(string(b), "://")
}

// ─── incoming ───

// hasLabel — is there a label in a call, in any spelling.
func (l *secretLabels) hasLabel(api string, body any) bool {
	text := api
	if body != nil {
		text += string(marshalText(body))
	}
	text = strings.ToLower(text)
	// The middle of the delimiter alone: its brackets may be written as codes.
	core := strings.ToLower(strings.Trim(l.delimiter, "⟦⟧"))
	return strings.Contains(text, core)
}

func (l *secretLabels) byNumber(number string) (*secret, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, err := strconv.Atoi(number)
	if err != nil || n < 1 || n > len(l.all) {
		return nil, unknownLabelError("KEY" + number)
	}
	s := *l.all[n-1]
	return &s, nil
}

// substitute replaces every match of re by what value makes of its secret.
func (l *secretLabels) substitute(re *regexp.Regexp, s string, value func(string) string) (string, error) {
	var failed error
	out := re.ReplaceAllStringFunc(s, func(m string) string {
		sec, err := l.byNumber(re.FindStringSubmatch(m)[1])
		if err != nil {
			failed = err
			return m
		}
		return value(sec.value)
	})
	return out, failed
}

// restoreAPI — the path of a call with the real keys, percent-encoded.
func (l *secretLabels) restoreAPI(api string) (string, error) {
	out, err := l.substitute(l.labelRe, api, encodeComponent)
	if err != nil {
		return "", err
	}
	return l.substitute(l.encodedLabelRe, out, encodeComponent)
}

// restoreBody — the body of a call with the real keys.
func (l *secretLabels) restoreBody(body any) (any, error) {
	switch v := body.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, x := range v {
			key, err := l.restoreString(k)
			if err != nil {
				return nil, err
			}
			if out[key], err = l.restoreBody(x); err != nil {
				return nil, err
			}
		}
		return out, nil
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			r, err := l.restoreBody(x)
			if err != nil {
				return nil, err
			}
			out[i] = r
		}
		return out, nil
	case string:
		return l.restoreString(v)
	}
	return body, nil
}

func (l *secretLabels) restoreString(s string) (string, error) {
	if !strings.Contains(s, l.delimiter) {
		return s, nil
	}
	if t := strings.TrimSpace(s); (strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[")) && json.Valid([]byte(s)) {
		return l.restoreJSONText(s)
	}
	return l.substitute(l.labelRe, s, func(v string) string { return v })
}

// restoreJSONText — JSON kept inside a string (`raw` of a node): each string
// literal is restored by itself, so the key is escaped and the order of the
// fields stays.
func (l *secretLabels) restoreJSONText(s string) (string, error) {
	var out strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '"' {
			out.WriteByte(s[i])
			i++
			continue
		}
		end := i + 1
		for end < len(s) && s[end] != '"' {
			if s[end] == '\\' {
				end++
			}
			end++
		}
		literal := s[i : end+1]
		i = end + 1
		var text string
		if !strings.Contains(literal, l.delimiter) || json.Unmarshal([]byte(literal), &text) != nil {
			out.WriteString(literal)
			continue
		}
		restored, err := l.restoreString(text)
		if err != nil {
			return "", err
		}
		out.Write(marshalText(restored))
	}
	return out.String(), nil
}

// usesOf — which keys a call gets and which hosts they go to. One key in links
// to different hosts makes as many records.
func (l *secretLabels) usesOf(api string, body any) ([]KeyUse, error) {
	type place struct {
		number int
		host   string
	}
	seen := map[place]bool{}
	hosted := map[int]bool{}
	var order []place
	uses := map[place]KeyUse{}
	var failed error
	scan := func(s string) {
		for _, re := range []*regexp.Regexp{l.labelRe, l.encodedLabelRe} {
			for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
				sec, err := l.byNumber(s[m[2]:m[3]])
				if err != nil {
					failed = err
					continue
				}
				p := place{sec.number, hostAround(s, m[0], m[1], sec.value)}
				if seen[p] {
					continue
				}
				seen[p] = true
				hosted[p.number] = hosted[p.number] || p.host != ""
				order = append(order, p)
				uses[p] = KeyUse{KeyRef: sec.KeyRef, Host: p.host, value: sec.value}
			}
		}
	}
	scan(api)
	// A link in a path parameter is encoded: its host is seen only in the value.
	if u, err := url.Parse(api); err == nil {
		for _, vs := range u.Query() {
			for _, v := range vs {
				scan(v)
			}
		}
	}
	walkStrings(body, scan)
	if failed != nil {
		return nil, failed
	}
	var out []KeyUse
	for _, p := range order {
		if p.host != "" || !hosted[p.number] {
			out = append(out, uses[p])
		}
	}
	return out, nil
}

// walkStrings calls f for every string of a document, field names included.
func walkStrings(v any, f func(string)) {
	switch x := v.(type) {
	case map[string]any:
		for _, k := range sortedKeys(x) {
			f(k)
			walkStrings(x[k], f)
		}
	case []any:
		for _, e := range x {
			walkStrings(e, f)
		}
	case string:
		f(x)
	}
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// hostAround — the host of the link the label stands in. A foreign link around
// the label matters more than the host of the key itself: the key goes there.
func hostAround(s string, from, to int, value string) string {
	for _, m := range urlRe.FindAllStringIndex(s, -1) {
		if from >= m[0] && to <= m[1] {
			return authorityHost(s[m[0]:m[1]])
		}
	}
	if !strings.Contains(value, "://") {
		return ""
	}
	// In vmess://<base64> the key itself stands where the host is: not shown.
	if u, err := url.Parse(value); err == nil {
		if h := u.Hostname(); strings.ContainsAny(h, ".:") {
			return h
		}
	}
	return ""
}

// authorityHost — host and port of a link, without the user info.
func authorityHost(link string) string {
	rest := link[strings.Index(link, "://")+3:]
	if i := strings.IndexAny(rest, `/\?#`); i >= 0 {
		rest = rest[:i]
	}
	return rest[strings.LastIndexByte(rest, '@')+1:]
}

// present — a text with labels → a text for the screen.
func (l *secretLabels) present(text string, name func(KeyRef) string) string {
	return l.labelRe.ReplaceAllStringFunc(text, func(m string) string {
		s, err := l.byNumber(l.labelRe.FindStringSubmatch(m)[1])
		if err != nil {
			return m
		}
		return name(s.KeyRef)
	})
}

// ─── the walk ───

func isSchemaSecret(f *registry.Field) bool {
	return f != nil && (f.Secret || f.Role == "credential" || f.Role == "private_key")
}

// registrySecretNames — names of the secret fields of every protocol of the
// contract registry.
func registrySecretNames() map[string]bool {
	out := map[string]bool{}
	var walk func(fields map[string]*registry.Field)
	walk = func(fields map[string]*registry.Field) {
		for name, f := range fields {
			if f == nil {
				continue
			}
			if isSchemaSecret(f) && !nodeOnlyKeys[name] {
				out[name] = true
			}
			walk(f.Fields)
			if f.Items != nil {
				walk(f.Items.Fields)
			}
			for _, v := range f.Variants {
				walk(v.Fields)
			}
		}
	}
	reg := registry.MustGet()
	for _, scheme := range reg.Schemes() {
		if b, ok := reg.Body(scheme); ok {
			walk(b.Fields)
		}
	}
	return out
}

// bodyFields — the fields of a node body by its `type`; nil — not a node.
func bodyFields(v map[string]any) map[string]*registry.Field {
	t, ok := v["type"].(string)
	if !ok {
		return nil
	}
	reg := registry.MustGet()
	scheme, ok := reg.SchemeForSingboxType(t)
	if !ok {
		return nil
	}
	b, ok := reg.Body(scheme)
	if !ok {
		return nil
	}
	return b.Fields
}

func (l *secretLabels) isSecretName(key string) bool { return l.names[strings.ToLower(key)] }

// walk goes through a document. masking=false remembers the keys and returns
// nothing useful; true returns a copy with labels.
func (l *secretLabels) walk(v any, fields map[string]*registry.Field, origin SecretOrigin, owner string, masking bool) any {
	switch x := v.(type) {
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = l.walk(e, fields, origin, owner, masking)
		}
		return out
	case string:
		if masking {
			return l.maskTextLocked(x, false)
		}
		return x
	case map[string]any:
		return l.walkMap(x, fields, origin, owner, masking)
	}
	return v
}

func (l *secretLabels) walkMap(v map[string]any, fields map[string]*registry.Field, origin SecretOrigin, owner string, masking bool) any {
	own := bodyFields(v)
	schema := own
	if schema == nil {
		schema = fields
	}
	_, hasKind := v["kind"].(string)
	_, hasURL := v["url"].(string)
	_, hasAddr := v["addr"].(string)
	if hasKind || hasURL || hasAddr || own != nil {
		for _, k := range []string{"name", "tag", "label"} {
			if n, _ := v[k].(string); n != "" {
				owner, origin = n, OriginNamed
				break
			}
		}
	}
	isSubscription := v["kind"] == "subscription" || v["type"] == "subscription"
	// {name: …, value: …} — a variable of the template.
	varIsSecret := false
	for _, k := range []string{"name", "key"} {
		if n, ok := v[k].(string); ok && l.isSecretName(n) {
			varIsSecret = true
		}
	}

	out := make(map[string]any, len(v))
	for _, key := range sortedKeys(v) {
		value := v[key]
		f := schema[key]
		from := originOf(key, origin)
		hidden := isSchemaSecret(f) || l.isSecretName(key) ||
			(isSubscription && key == "url") || (varIsSecret && key == "value") ||
			(key == "source" && isLinkWithPath(value))
		outKey := key
		// A password may be the very word "password": the name of a field is not it.
		if masking && !l.isSecretName(key) {
			outKey = l.maskTextLocked(key, false)
		}
		list, isList := value.([]any)
		raw, isText := value.(string)
		var number json.Number
		if n, ok := value.(json.Number); ok {
			number = n
		}
		switch {
		case hidden && (isText || number != ""):
			out[outKey] = l.secretValue(value, from, owner, masking)
		case hidden && isList:
			items := make([]any, len(list))
			for i, e := range list {
				if _, ok := e.(string); ok {
					items[i] = l.secretValue(e, from, owner, masking)
				} else {
					items[i] = l.walk(e, itemFields(f), from, owner, masking)
				}
			}
			out[outKey] = items
		case (key == "raw" || key == "uri") && isText:
			out[outKey] = l.rawValue(raw, from, owner, masking)
		default:
			out[outKey] = l.walk(value, childFields(f, value), from, owner, masking)
		}
	}
	return out
}

// isLinkWithPath — `source` of a subscription in the files of old versions.
func isLinkWithPath(v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	u, err := url.Parse(strings.TrimSpace(s))
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && (len(u.Path) > 1 || u.RawQuery != "")
}

func itemFields(f *registry.Field) map[string]*registry.Field {
	if f == nil || f.Items == nil {
		return nil
	}
	return f.Items.Fields
}

// childFields — the schema of what is under the field: the variant chosen by
// the value, the object or the element of a list.
func childFields(f *registry.Field, value any) map[string]*registry.Field {
	if f == nil {
		return nil
	}
	if m, ok := value.(map[string]any); ok && f.Discriminator != "" {
		if v := f.Variants[fmt.Sprint(m[f.Discriminator])]; v != nil {
			return v.Fields
		}
	}
	if f.Fields != nil {
		return f.Fields
	}
	return itemFields(f)
}

func (l *secretLabels) secretValue(value any, origin SecretOrigin, owner string, masking bool) any {
	s := fmt.Sprint(value)
	if !isRealSecret(s) {
		return value
	}
	sec := l.register(s, origin, owner)
	if masking {
		return l.label(sec)
	}
	return value
}

// rawValue — the source text of a node: in a sing-box body only the keys are
// hidden, any other text (a link, INI, base64) is one label.
func (l *secretLabels) rawValue(value string, origin SecretOrigin, owner string, masking bool) any {
	if strings.HasPrefix(strings.TrimSpace(value), "{") {
		if doc, err := decodeJSON([]byte(value)); err == nil {
			if body, ok := doc.(map[string]any); ok && bodyFields(body) != nil {
				masked := l.walk(body, nil, origin, owner, masking)
				if masking {
					return string(marshalText(masked))
				}
				return value
			}
		}
	}
	return l.secretValue(value, origin, owner, masking)
}

func originOf(key string, inherited SecretOrigin) SecretOrigin {
	switch key {
	case "warp", "warp_account", "masque_account":
		return OriginWarp
	case "debug_api_token":
		return OriginDebugAPI
	case "proxy_pass", "proxy_password", "proxy_in_password":
		return OriginLocalProxy
	}
	return inherited
}

// isRealSecret — an empty value, a flag written as a word and what is already
// hidden are not keys.
func isRealSecret(s string) bool {
	switch s {
	case "", "true", "false", "null":
		return false
	}
	return !strings.HasPrefix(s, "file:") && strings.Trim(s, "*") != ""
}
