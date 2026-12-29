package aichat

import (
	"bytes"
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
	// KeyNo — which key of the subscription Owner it is: many servers share a
	// key, and the name of one of them misleads. 0 — not a key of its servers.
	KeyNo int `json:"key_no,omitempty"`
	// LinkNo — a whole link the person sent and chose to cut out: the number of
	// its label URLn. 0 — a key.
	LinkNo int `json:"link_no,omitempty"`
	// Created — a key this conversation made with POST /diagnostics/keys: the name
	// of its field, private_key or uuid. The person has it nowhere else yet, so the
	// window shows the key itself, see Entry.Present. It stays when the key gets
	// an owner.
	Created string `json:"created,omitempty"`
}

// keyID — what a label stands for. A label inside a link is put back byte for
// byte, so a key gets one more label for each unusual spelling.
type keyID struct {
	value string
	// spell — the spelling of the key in a link to a server; empty — the usual
	// percent-encoding.
	spell string
	// prefix — a web link up to its secret part, which is the value.
	prefix string
}

// full — the whole link for the secret part of a web link, else the key.
func (id keyID) full() string { return id.prefix + id.value }

type secret struct {
	number int
	keyID
	KeyRef
	// same — the same key in the usual spelling: its name is there.
	same *secret
	// home — addresses of the link the person sent the key in.
	home map[string]bool
	// sent — known only from the words of the person, not from the settings.
	sent bool
}

// name — the label without its delimiters.
func (s *secret) name() string {
	if s.LinkNo > 0 {
		return urlName + strconv.Itoa(s.LinkNo)
	}
	return keyName + strconv.Itoa(s.number)
}

// The names of labels: a key, a link cut out of the words of the person.
const (
	keyName = "KEY"
	urlName = "URL"
)

func (s *secret) base() *secret {
	if s.same != nil {
		return s.same
	}
	return s
}

// keyOwner — whose keys are being collected.
type keyOwner struct {
	origin SecretOrigin
	name   string
	// sub — inside the servers of the subscription `name`; node — the number of
	// the first key of the server being read; raw — its source text is read:
	// the same key in another form keeps the number.
	sub  bool
	node *int
	raw  bool
	// byLook — found in a text by its look: it may be a log with a link the
	// person sent, so the key does not become one of the settings.
	byLook bool
}

// KeyUse — a key a call gets when it runs. Host — the address the key goes to
// when it stands inside a link.
type KeyUse struct {
	KeyRef
	Host string `json:"host,omitempty"`
	// Link — a link cut out of the words of the person, for the window only.
	Link string `json:"-"`

	id   keyID
	home map[string]bool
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
	"invite", "url_at_fetch", "last_error_url",
}

// webLinkKeys — fields with the address of a subscription.
var webLinkKeys = map[string]bool{"url_at_fetch": true, "last_error_url": true}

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
	byID      map[keyID]*secret
	all       []*secret
	// urls — the links behind URLn, in the order of their numbers.
	urls  []*secret
	byURL map[string]*secret
	// allowed — the links the person chose to send whole.
	allowed map[string]bool
	// open — links of big subscriptions, without the fragment: seen as they are
	// everywhere.
	open map[string]bool
	// lastNo — the last number given to a key of the subscription.
	lastNo map[string]int

	// needles — first bytes of a searched string → the strings.
	needles map[string]*needleList
	// indexed — the searched strings; true — a link with open parts.
	indexed map[string]bool
	// links — links to servers already read: thousands are read more than once.
	links map[string]readLink

	// own — the keys of the own model, the present one and those before it: they
	// are hidden like any other and are not written into the conversation.
	own map[string]bool

	// shown — whose key stands under a number, with a lock of its own: the window
	// asks for the names while mu is held for a long document.
	shownMu sync.RWMutex
	shown   map[string]shownKey

	encodedDelimiter string
	labelRe          *regexp.Regexp
	encodedLabelRe   *regexp.Regexp
}

// needle — a searched string and what is written in its place: the open parts
// of a link stay between the labels.
type needle struct {
	text  string
	parts []needlePart
	tail  string
	link  bool
}

type needlePart struct {
	keep string
	key  *secret // nil — the delimiter itself, it has no number until found
}

type needleList struct {
	list   []needle
	sorted bool
}

// longest — the longest needle the text begins with.
func (l *needleList) longest(text string, fits func(*needle) bool) *needle {
	if !l.sorted {
		sort.Slice(l.list, func(i, j int) bool { return l.list[i].text < l.list[j].text })
		l.sorted = true
	}
	for {
		// A longer needle goes after a shorter one it begins with.
		k := sort.Search(len(l.list), func(k int) bool { return l.list[k].text > text })
		if k == 0 {
			return nil
		}
		n := &l.list[k-1]
		same := 0
		for same < len(text) && same < len(n.text) && text[same] == n.text[same] {
			same++
		}
		if same == len(n.text) {
			if fits(n) {
				return n
			}
			same--
		}
		if same < minPlainLength {
			return nil
		}
		text = text[:same]
	}
}

type readLink struct {
	keys  []linkKey
	names []span
	ok    bool
}

// maxReadLinks — the limit of the table of read links.
const maxReadLinks = 20000

const labelName = `((?:` + keyName + `|` + urlName + `)\d+)`

func newSecretLabels() *secretLabels { return newSecretLabelsWith(randomDelimiter()) }

func newSecretLabelsWith(delimiter string) *secretLabels {
	enc := encodeComponent(delimiter)
	l := &secretLabels{
		delimiter:        delimiter,
		names:            map[string]bool{},
		shown:            map[string]shownKey{},
		byURL:            map[string]*secret{},
		allowed:          map[string]bool{},
		open:             map[string]bool{},
		byID:             map[keyID]*secret{},
		lastNo:           map[string]int{},
		needles:          map[string]*needleList{},
		links:            map[string]readLink{},
		indexed:          map[string]bool{},
		own:              map[string]bool{},
		encodedDelimiter: enc,
		labelRe:          regexp.MustCompile(regexp.QuoteMeta(delimiter) + labelName + regexp.QuoteMeta(delimiter)),
		encodedLabelRe:   regexp.MustCompile(`(?i)` + regexp.QuoteMeta(enc) + labelName + regexp.QuoteMeta(enc)),
	}
	for _, n := range storageSecretKeys {
		l.names[n] = true
	}
	for n := range registrySecretNames() {
		l.names[n] = true
	}
	// The delimiter found in foreign data becomes a label itself: nobody can
	// forge a label.
	l.index(needle{text: delimiter, parts: []needlePart{{}}})
	return l
}

type labelsFile struct {
	Delimiter string      `json:"delimiter"`
	Secrets   [][3]string `json:"secrets"`
	// More — what else is known of a secret, by its number.
	More map[int]secretMore `json:"more,omitempty"`
	// URLs — the links behind URL1, URL2…
	URLs []string `json:"urls,omitempty"`
	// Allowed — the links the person chose to send whole.
	Allowed []string `json:"allowed_links,omitempty"`
	// Open — see secretLabels.
	Open []string `json:"open_links,omitempty"`
}

type secretMore struct {
	KeyNo int `json:"key_no,omitempty"`
	// Created — see KeyRef; an older build passes it over.
	Created string   `json:"created,omitempty"`
	Spell   string   `json:"spell,omitempty"`
	Prefix  string   `json:"prefix,omitempty"`
	Home    []string `json:"home,omitempty"`
}

// In the place of a key of an own model: ownKeyHere — the present one of Google
// or, with the place after it, of another service, ownKeyGone — it was replaced or
// deleted.
const (
	ownKeyHere = "own"
	ownKeyGone = "gone"
)

// hideOwnKey — a key of the own model, see secretLabels.own.
func (l *secretLabels) hideOwnKey(key string) {
	if !isRealSecret(key) {
		return
	}
	l.collectValue(key, OriginOther, "")
	l.mu.Lock()
	defer l.mu.Unlock()
	l.own[key] = true
}

// withoutOwnKeys — a text for the disk or for the server with the keys of the
// own model crossed out wherever they stand.
func (l *secretLabels) withoutOwnKeys(text []byte) []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key := range l.own {
		if len(key) < minPlainLength {
			continue
		}
		for _, s := range spellings(key) {
			text = bytes.ReplaceAll(text, []byte(s), []byte(hiddenKey))
		}
	}
	return text
}

// toFile / labelsFromFile keep the table of a saved conversation: the numbers
// stay the same. ownKeys — the present keys of the own models: only their places
// are in the file.
func (l *secretLabels) toFile(ownKeys map[string]string) labelsFile {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := labelsFile{Delimiter: l.delimiter, Secrets: make([][3]string, 0, len(l.all)), More: map[int]secretMore{}}
	for _, s := range l.all {
		if s.value == "" || l.own[s.value] {
			place := ownKeyGone
			for _, p := range sortedPlaces(ownKeys) {
				if s.value != "" && s.value == ownKeys[p] && s.spell == "" {
					place = p
					break
				}
			}
			f.Secrets = append(f.Secrets, [3]string{"", place, ""})
			continue
		}
		f.Secrets = append(f.Secrets, [3]string{s.value, string(s.Origin), s.Owner})
		if s.KeyNo > 0 || s.Created != "" || s.spell != "" || s.prefix != "" || len(s.home) > 0 {
			more := secretMore{KeyNo: s.KeyNo, Created: s.Created, Spell: s.spell, Prefix: s.prefix}
			for a := range s.home {
				more.Home = append(more.Home, a)
			}
			sort.Strings(more.Home)
			f.More[s.number] = more
		}
	}
	for _, s := range l.urls {
		f.URLs = append(f.URLs, s.value)
	}
	for link := range l.allowed {
		f.Allowed = append(f.Allowed, link)
	}
	sort.Strings(f.Allowed)
	for link := range l.open {
		f.Open = append(f.Open, link)
	}
	sort.Strings(f.Open)
	return f
}

func labelsFromFile(f labelsFile, ownKeys map[string]string) (*secretLabels, error) {
	if len(f.Delimiter) < minPlainLength {
		return nil, constError("saved labels: no delimiter")
	}
	l := newSecretLabelsWith(f.Delimiter)
	for _, link := range f.Open {
		l.open[link] = true
	}
	for i, saved := range f.Secrets {
		if ownKey := ownKeys[saved[1]]; saved[0] == "" && ownKey != "" {
			l.add(keyID{value: ownKey}, KeyRef{Origin: OriginOther})
			l.own[ownKey] = true
			continue
		}
		if saved[0] == "" { // the numbers of the others stay
			l.all = append(l.all, &secret{number: i + 1, KeyRef: KeyRef{Origin: OriginOther}})
			continue
		}
		more := f.More[i+1]
		id := keyID{value: saved[0], spell: more.Spell, prefix: more.Prefix}
		if l.byID[id] != nil { // two links that differed only in a crossed out key
			l.all = append(l.all, &secret{number: i + 1, KeyRef: KeyRef{Origin: OriginOther}})
			continue
		}
		ref := KeyRef{Origin: SecretOrigin(saved[1]), Owner: saved[2], KeyNo: more.KeyNo, Created: more.Created}
		if id.spell != "" && l.byID[keyID{value: id.value}] == nil {
			return nil, constError("saved labels: a spelling without its key")
		}
		s := l.add(id, ref)
		for _, a := range more.Home {
			s.live(a)
		}
	}
	for _, s := range append([]*secret(nil), l.all...) {
		if s.prefix != "" {
			l.linkParts(s.full(), false, keyOwner{origin: s.Origin}, nil)
		}
	}
	for _, link := range f.URLs {
		l.addURL(link)
	}
	for _, link := range f.Allowed {
		l.allowed[link] = true
	}
	return l, nil
}

func (s *secret) live(address string) {
	if s.home == nil {
		s.home = map[string]bool{}
	}
	s.home[address] = true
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

type span struct{ from, to int }

func (l *secretLabels) label(s *secret) string {
	return l.delimiter + s.name() + l.delimiter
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
	l.walk(doc, nil, keyOwner{origin: OriginOther}, false)
}

// collectValue remembers one key by itself.
func (l *secretLabels) collectValue(value string, origin SecretOrigin, owner string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if isRealSecret(value) {
		l.register(keyID{value: value}, keyOwner{origin: origin, name: owner}, nil)
	}
}

// register gives a key its label. home — addresses of the link the person sent
// the key in.
func (l *secretLabels) register(id keyID, o keyOwner, home map[string]bool) *secret {
	if id.spell != "" {
		same := l.register(keyID{value: id.value}, o, home)
		if known := l.byID[id]; known != nil {
			return known
		}
		return l.add(id, same.KeyRef)
	}
	s := l.byID[id]
	switch {
	case s == nil:
		s = l.add(id, l.refOf(o))
	case s.Owner == "" && o.name != "":
		// A key first seen without an owner gets one when it is found again.
		o.origin = OriginNamed
		created := s.Created
		s.KeyRef = l.refOf(o)
		s.Created = created
		l.show(s)
	}
	s.sent = s.sent && (o.origin == OriginMessage || o.byLook)
	if o.node != nil && *o.node == 0 && s.Owner == o.name {
		*o.node = s.KeyNo
	}
	for a := range home {
		s.live(a)
	}
	return s
}

// refOf — the name of a new key. The keys of the servers of a subscription are
// counted in the order they are met; the number stays till the end of the
// conversation.
func (l *secretLabels) refOf(o keyOwner) KeyRef {
	ref := KeyRef{Origin: o.origin, Owner: o.name}
	if o.sub && o.origin == OriginNamed {
		if o.raw && o.node != nil && *o.node > 0 {
			ref.KeyNo = *o.node
		} else {
			ref.KeyNo = l.lastNo[o.name] + 1
		}
	}
	return ref
}

// shownKey — what the window shows for a label. same — the number of the key
// this one is a spelling of: its name is there; empty — it has its own. link —
// a link cut out of the words of the person.
//
// value — a key made here, see KeyRef.Created.
type shownKey struct {
	ref   KeyRef
	same  string
	link  string
	value string
}

func (l *secretLabels) show(s *secret) {
	k := shownKey{ref: s.KeyRef}
	if s.LinkNo > 0 {
		k.link = s.value
	}
	if s.Created != "" {
		k.value = s.value
	}
	if s.same != nil {
		k.same = s.same.name()
	}
	l.shownMu.Lock()
	defer l.shownMu.Unlock()
	l.shown[s.name()] = k
}

func (l *secretLabels) shownRef(name string) (shownKey, bool) {
	l.shownMu.RLock()
	defer l.shownMu.RUnlock()
	k, ok := l.shown[name]
	if ok && k.same != "" {
		k = l.shown[k.same]
	}
	return k, ok
}

func (l *secretLabels) add(id keyID, ref KeyRef) *secret {
	s := &secret{number: len(l.all) + 1, keyID: id, KeyRef: ref, sent: ref.Origin == OriginMessage}
	if id.spell != "" {
		s.same = l.byID[keyID{value: id.value}]
	}
	l.all = append(l.all, s)
	l.byID[id] = s
	l.show(s)
	if ref.KeyNo > l.lastNo[ref.Owner] {
		l.lastNo[ref.Owner] = ref.KeyNo
	}
	l.indexValue(s)
	return s
}

// addURL — the label of a whole link; the same link has the same number.
func (l *secretLabels) addURL(link string) *secret {
	if s := l.byURL[link]; s != nil {
		return s
	}
	s := &secret{keyID: keyID{value: link}, sent: true, KeyRef: KeyRef{Origin: OriginMessage, LinkNo: len(l.urls) + 1}}
	l.urls = append(l.urls, s)
	l.byURL[link] = s
	l.show(s)
	l.indexValue(s)
	return s
}

// indexValue — the value is found in every spelling.
func (l *secretLabels) indexValue(s *secret) {
	id := s.keyID
	texts := []string{id.value}
	if id.spell != "" {
		texts = []string{id.spell}
	}
	// A link is printed in errors without its fragment.
	if i := strings.IndexByte(id.value, '#'); i > 0 && strings.Contains(id.value[:i], "://") {
		texts = append(texts, id.value[:i])
	}
	for _, text := range texts {
		// The secret part of a web link is an ordinary word as often as not: it
		// is searched for only together with its host, see indexLink.
		if len(text) < minPlainLength || id.prefix != "" {
			continue
		}
		for _, spell := range spellers {
			l.index(needle{text: spell(text), parts: []needlePart{{key: s}}, link: strings.Contains(id.value, "://")})
		}
	}
}

// spellers — the ways a value is written in what leaves the computer: as is,
// percent-encoded, inside a JSON string and inside a JSON text kept in one.
// Each one writes a string sign by sign.
var spellers = []func(string) string{
	func(s string) string { return s },
	encodeComponent,
	url.QueryEscape,
	url.PathEscape,
	quoteBody,
	quoteBodyHTML,
	func(s string) string { return quoteBody(quoteBody(s)) },
	func(s string) string { return quoteBody(quoteBodyHTML(s)) },
	func(s string) string { return quoteBodyHTML(quoteBodyHTML(s)) },
}

func spellings(value string) []string {
	out := make([]string, 0, len(spellers))
	for _, spell := range spellers {
		out = append(out, spell(value))
	}
	return out
}

func (l *secretLabels) index(n needle) {
	parted, known := l.indexed[n.text]
	open := n.tail != "" || n.parts[0].keep != ""
	cut := n.parts[0].key != nil && n.parts[0].key.LinkNo > 0
	if len(n.text) < minPlainLength || known && !cut && (parted || !open) {
		return
	}
	head := n.text[:minPlainLength]
	list := l.needles[head]
	if list == nil {
		list = &needleList{}
		l.needles[head] = list
	}
	l.indexed[n.text] = open
	if known {
		// In a conversation of an older build the link was one label. A link that
		// was cut out stays one, also when it is in the settings.
		for i := range list.list {
			if old := list.list[i].parts[0].key; list.list[i].text == n.text && (cut || old == nil || old.LinkNo == 0) {
				list.list[i] = n
			}
		}
		return
	}
	list.list = append(list.list, n)
	list.sorted = false
}

// ─── links ───

// linkPart — a part of a link that a label stands for.
type linkPart struct {
	span
	key *secret
}

func (l *secretLabels) readNode(link string) readLink {
	read, seen := l.links[link]
	if !seen {
		read.keys, read.names, read.ok = nodeLinkKeys(link)
		if len(l.links) >= maxReadLinks {
			l.links = map[string]readLink{}
		}
		l.links[link] = read
	}
	return read
}

// linkParts remembers the keys of a link; names — the parts not to be searched
// for keys. false — the link is hidden as a whole.
func (l *secretLabels) linkParts(link string, node bool, o keyOwner, home map[string]bool) (parts []linkPart, names []span, ok bool) {
	if node {
		read := l.readNode(link)
		if !read.ok {
			return nil, nil, false
		}
		for _, k := range read.keys {
			id := keyID{value: k.value}
			if encodeComponent(k.value) != k.raw || strings.Contains(k.value, "://") {
				id.spell = k.raw
			}
			parts = append(parts, linkPart{span{k.from, k.to}, l.register(id, o, home)})
		}
		names = read.names
	} else {
		info, tail := webLinkParts(link)
		opened := l.open[withoutFragment(link)]
		if info.to > 0 {
			parts = append(parts, linkPart{info, l.register(keyID{value: link[info.from:info.to]}, o, home)})
		}
		switch {
		case opened: // the login alone is a key: it opens the site, not the file
		case isPublic(link):
			for _, k := range publicLinkKeys(link) {
				// Found again only in its link: the value may be an ordinary word.
				id := keyID{value: link[k.from:k.to], prefix: link[:k.from]}
				parts = append(parts, linkPart{k, l.register(id, o, home)})
			}
		case tail.to > 0:
			id := keyID{value: link[tail.from:], prefix: link[:tail.from]}
			parts = append(parts, linkPart{tail, l.register(id, o, home)})
		}
	}
	l.indexLink(link, parts)
	return parts, names, true
}

// indexLink — the link is found in every spelling, its open parts stay.
func (l *secretLabels) indexLink(link string, parts []linkPart) {
	if len(parts) == 0 || l.indexed[link] {
		return
	}
	texts := []string{link}
	// A link is printed in errors without its fragment.
	if i := strings.IndexByte(link, '#'); i > parts[0].from {
		texts = append(texts, link[:i])
	}
	for _, text := range texts {
		for _, spell := range spellers {
			n := needle{text: spell(text), link: true}
			kept := 0
			for _, p := range parts {
				if p.from >= len(text) {
					break
				}
				n.parts = append(n.parts, needlePart{keep: spell(text[kept:p.from]), key: p.key})
				kept = p.to
				if kept > len(text) {
					kept = len(text)
				}
			}
			n.tail = spell(text[kept:])
			l.index(n)
		}
	}
}

func withoutFragment(link string) string {
	link, _, _ = strings.Cut(strings.TrimSpace(link), "#")
	return link
}

// openLink — the link of a big subscription is not hidden any more, also where it
// was met before: one link must look the same everywhere.
func (l *secretLabels) openLink(link string) {
	link = strings.TrimSpace(link)
	plain := withoutFragment(link)
	if !isWebLink(link) || l.open[plain] || l.byURL[link] != nil {
		return // the person chose to cut it out
	}
	l.open[plain] = true
	for _, text := range []string{link, plain} {
		for _, spell := range spellers {
			text := spell(text)
			if _, known := l.indexed[text]; !known {
				continue
			}
			delete(l.indexed, text)
			list := l.needles[text[:minPlainLength]]
			kept := list.list[:0]
			for _, n := range list.list {
				if n.text != text {
					kept = append(kept, n)
				}
			}
			list.list = kept
		}
	}
}

func (l *secretLabels) openBigLinks(sources []any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, v := range sources {
		if source, _ := v.(map[string]any); isBigSubscription(source) {
			l.openLink(firstText(source, "url"))
		}
	}
}

// linkValue — a value that is a link as a whole: the source of a node, the
// address of a subscription. false — it is not one or is hidden as a whole.
func (l *secretLabels) linkValue(value string, o keyOwner, masking bool) (string, bool) {
	link := strings.TrimSpace(value)
	web := isWebLink(link)
	if strings.ContainsAny(link, "\t\r\n") || web && strings.Contains(link, " ") || !web && !isNodeLink(link) {
		return "", false
	}
	parts, names, ok := l.linkParts(link, !web, o, nil)
	if cut := l.byURL[link]; cut != nil && masking {
		return strings.Replace(value, link, l.label(cut), 1), true
	}
	if !ok || !masking {
		return value, ok
	}
	at := strings.Index(value, link)
	c := cuts{open: []foundLink{{span: span{0, len(value)}, node: !web}}}
	c.link(at, parts, names)
	return l.render(value, c), true
}

// ─── outgoing ───

// mask — a copy of the document with labels instead of keys. New keys are
// remembered.
func (l *secretLabels) mask(doc any) any {
	l.mu.Lock()
	defer l.mu.Unlock()
	// First the whole document: a key may stand in a text before its field.
	l.walk(doc, nil, keyOwner{origin: OriginOther}, false)
	return l.walk(doc, nil, keyOwner{origin: OriginOther}, true)
}

// maskText — a text not written by the person with labels.
func (l *secretLabels) maskText(text string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.maskTextLocked(text)
}

// LinkChoice — the answer of the person about the new links of a message.
type LinkChoice string

const (
	LinksByLook LinkChoice = ""     // there was no question
	LinksKeep   LinkChoice = "keep" // the links are sent whole, with the keys in them
	LinksCut    LinkChoice = "cut"  // URLn in place of each link
)

// maskWords — the words of the person with labels. A link goes by the answer
// about it; open — all the others may be sent whole. The path and the parameters
// of a web link nobody was asked about may be the key of a subscription and are
// hidden, unless the site is public.
func (l *secretLabels) maskWords(text string, open bool) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.render(text, l.textCuts(text, keyOwner{origin: OriginMessage}, open))
}

// newLinks — the links of a message to ask the person about: something in them
// is hidden, the settings do not have them and there was no answer. Asking
// changes nothing: it may be done again.
func (l *secretLabels) newLinks(text string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.newLinksLocked(text)
}

func (l *secretLabels) newLinksLocked(text string) (out []string) {
	seen := map[string]bool{}
	for _, found := range linksIn(text) {
		link := text[found.from:found.to]
		if !seen[link] && l.byURL[link] == nil && !l.allowed[link] && l.isNewLink(text, found) {
			out = append(out, link)
		}
		seen[link] = true
	}
	return out
}

func (l *secretLabels) isNewLink(text string, found foundLink) bool {
	link := text[found.from:found.to]
	if found.node {
		read := l.readNode(link)
		if !read.ok {
			return !l.knowsNode(link)
		}
		for _, k := range read.keys {
			if !l.knows(k.value) {
				return true
			}
		}
		return false
	}
	hidden := false
	switch {
	case l.open[withoutFragment(link)]:
	case isTelegramApp(link):
		hidden = len(encodedNodeLinks(link)) > 0
	case isPublic(link):
		hidden = hasLogin(link) || len(publicLinkKeys(link)) > 0
	case isWebLink(link):
		info, tail := webLinkParts(link)
		hidden = info.to > 0 || tail.to > 0
	default:
		_, hidden = linkSpan(link, true)
	}
	if !hidden {
		return false
	}
	// Known also when only the name after # is another one.
	n := l.hitAt(text, found.from, &foundLink{allowed: true})
	return n == nil || len(n.text) < len(link) && !strings.Contains(link[:len(n.text)+1], "#")
}

// knows — a key that is not only from the words of the person.
func (l *secretLabels) knows(key string) bool {
	s := l.byID[keyID{value: key}]
	return s != nil && !s.sent
}

// knowsNode — a link to a server that is hidden as a whole: known by its keys.
func (l *secretLabels) knowsNode(link string) bool {
	if l.knows(link) {
		return true
	}
	for _, s := range nodeLinkSecrets(link) {
		if l.knows(s) {
			return true
		}
	}
	return false
}

// decide — the answer about the new links of a message; it holds till the end of
// the conversation.
func (l *secretLabels) decide(text string, choice LinkChoice) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, link := range l.newLinksLocked(text) {
		l.answer(link, choice)
	}
}

func (l *secretLabels) answer(link string, choice LinkChoice) {
	if choice == LinksByLook {
		return
	}
	// Before a log or an answer with the same link: its keys are not known from
	// the settings.
	l.sentKeys(link, isNodeLink(link))
	if choice == LinksCut {
		l.addURL(link)
	} else {
		l.allowed[link] = true
	}
}

// takeAnswers — a new conversation goes on with the words of the one before.
func (l *secretLabels) takeAnswers(before *secretLabels, text string) {
	answers := map[string]LinkChoice{}
	var links []string
	before.mu.Lock()
	for _, found := range linksIn(text) {
		link := text[found.from:found.to]
		links = append(links, link)
		switch {
		case before.byURL[link] != nil:
			answers[link] = LinksCut
		case before.allowed[link]:
			answers[link] = LinksKeep
		}
	}
	before.mu.Unlock()
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, link := range links {
		l.answer(link, answers[link])
	}
}

// sentKeys remembers the keys of a link the person sent, but not its address:
// met in a log later, they do not become keys of the settings.
func (l *secretLabels) sentKeys(link string, node bool) (parts []linkPart, names []span) {
	owner, home := keyOwner{origin: OriginMessage}, addressesIn(link)
	if node {
		parts, names, ok := l.linkParts(link, true, owner, home)
		if !ok {
			parts = []linkPart{{span{0, len(link)}, l.register(keyID{value: link}, owner, home)}}
		}
		return parts, names
	}
	if info, _ := webLinkParts(link); info.to > 0 {
		parts = []linkPart{{info, l.register(keyID{value: link[info.from:info.to]}, owner, home)}}
	}
	return parts, nil
}

// allow — a link that is sent whole: only the keys of the settings are hidden.
func (l *secretLabels) allow(c *cuts, found foundLink, link string) {
	parts, names := l.sentKeys(link, found.node)
	if found.node && !l.readNode(link).ok {
		found.node = false // it has no places of its own
		if l.knowsNode(link) {
			c.link(found.from, parts, nil)
			return
		}
	}
	var known []linkPart
	for _, p := range parts {
		if !p.key.base().sent {
			known = append(known, p)
		}
	}
	found.allowed = true
	c.open = append(c.open, found)
	c.link(found.from, known, names)
}

// isSent — some of it is known only from the words of the person. A link that
// was cut out is hidden everywhere.
func (n *needle) isSent() bool {
	for _, p := range n.parts {
		if p.key != nil && p.key.LinkNo == 0 && p.key.base().sent {
			return true
		}
	}
	return false
}

// cut — a part of a text replaced by a label; no key — the part stays as it is.
type cut struct {
	span
	key *secret
}

// cuts — what to hide in a text. open — the links read by parts: their keys are
// found by place, and a known link or an address is not searched for there.
type cuts struct {
	list []cut
	open []foundLink
}

func (c *cuts) link(at int, parts []linkPart, names []span) {
	for _, p := range parts {
		c.list = append(c.list, cut{span{at + p.from, at + p.to}, p.key})
	}
	for _, n := range names {
		c.list = append(c.list, cut{span{at + n.from, at + n.to}, nil})
	}
}

// opened — the open link the place is in.
func (c *cuts) opened(at int) *foundLink {
	for i := range c.open {
		if at >= c.open[i].from && at < c.open[i].to {
			return &c.open[i]
		}
	}
	return nil
}

func (l *secretLabels) maskTextLocked(text string) string {
	if text == "" {
		return text
	}
	return l.render(text, l.textCuts(text, keyOwner{origin: OriginOther, byLook: true}, false))
}

func (l *secretLabels) render(text string, c cuts) string {
	sort.SliceStable(c.list, func(i, j int) bool {
		if c.list[i].from != c.list[j].from {
			return c.list[i].from < c.list[j].from
		}
		return c.list[i].to > c.list[j].to
	})
	var out strings.Builder
	kept, next, open := 0, 0, 0
	for i := 0; i < len(text); {
		for next < len(c.list) && c.list[next].from < i {
			next++
		}
		if next < len(c.list) && c.list[next].from == i {
			p := c.list[next]
			if p.key != nil {
				out.WriteString(text[kept:i])
				out.WriteString(l.label(p.key))
				kept = p.to
			}
			i = p.to
			continue
		}
		for open < len(c.open) && c.open[open].to <= i {
			open++
		}
		var in *foundLink
		if open < len(c.open) && c.open[open].from <= i {
			in = &c.open[open]
		}
		n := l.hitAt(text, i, in)
		if n == nil {
			i++
			continue
		}
		out.WriteString(text[kept:i])
		for _, p := range n.parts {
			key := p.key
			if key == nil {
				key = l.register(keyID{value: l.delimiter}, keyOwner{origin: OriginOther}, nil)
			}
			if in != nil && in.node && encodeComponent(key.value) != n.text {
				key = l.register(keyID{value: key.value, spell: n.text}, keyOwner{origin: OriginOther, byLook: true}, nil)
			}
			out.WriteString(l.openPart(p.keep))
			out.WriteString(l.label(key))
		}
		out.WriteString(l.openPart(n.tail))
		i += len(n.text)
		kept = i
	}
	if kept == 0 {
		return text
	}
	out.WriteString(text[kept:])
	return out.String()
}

// openPart — what stays between the labels of a known link: a key of another
// server or of the launcher may stand there.
func (l *secretLabels) openPart(text string) string {
	return l.render(text, cuts{open: []foundLink{{span: span{0, len(text)}}}})
}

// hitAt — the known secret the text goes on with. in — the link this place is
// in: read by parts or allowed to be sent.
func (l *secretLabels) hitAt(text string, i int, in *foundLink) *needle {
	if i+minPlainLength > len(text) {
		return nil
	}
	list := l.needles[text[i:i+minPlainLength]]
	if list == nil {
		return nil
	}
	return list.longest(text[i:], func(n *needle) bool {
		if in == nil {
			return true
		}
		if in.allowed && (n.isSent() || !in.node) {
			return !n.isSent()
		}
		key := n.parts[0].key
		return !n.link && (key == nil || !isAddress(key.value) && !strings.Contains(key.value, "\n"))
	})
}

var (
	urlRe      = regexp.MustCompile("[A-Za-z][A-Za-z0-9+.\\-]*://[^\\s\"'<>`]+")
	iniKeyRe   = regexp.MustCompile(`(?i)(?:Private[_-]?Key|Pre[_-]?Shared[_-]?Key|Header[_-]?Protection[_-]?Key)\s*=\s*([^\s"\\]+)`)
	confRe     = regexp.MustCompile(`(?im)^\s*\[Interface\]`)
	sectionRe  = regexp.MustCompile(`(?m)^\s*\[(\w+)\]`)
	endpointRe = regexp.MustCompile(`(?im)^\s*Endpoint\s*=\s*(\S+)`)
	pemRe      = regexp.MustCompile(`(?i)-----BEGIN [A-Z0-9 ]*(?:PRIVATE KEY|Static key)[A-Z0-9 ]*-----[\s\S]*?-----END [^-]*-----`)
	userPassRe = regexp.MustCompile(`(?is)<auth-user-pass>(.+?)</auth-user-pass>`)
	jsonPairRe = regexp.MustCompile(`"([A-Za-z_\-]+)"\s*:\s*"((?:[^"\\]|\\.)+)"`)
	base64Re   = regexp.MustCompile(`^[A-Za-z0-9+/_\-\s]{40,}={0,2}\s*$`)
)

// urlTail — signs after a link in a text are not a part of it.
const urlTail = ".,;:!?)]}»\\"

// textCuts — what is hidden in a text by its look: keys in links, keys of INI
// and JSON, PEM. In the words of the person — any web link too; open — but the
// links there are sent whole, see maskWords.
func (l *secretLabels) textCuts(text string, owner keyOwner, open bool) cuts {
	var c cuts
	links := owner.origin == OriginMessage
	whole := func(from, to int, home map[string]bool) {
		c.list = append(c.list, cut{span{from, to}, l.register(keyID{value: text[from:to]}, owner, home)})
	}
	// known — the known secret at this place covers it.
	known := func(s span) bool {
		n := l.hitAt(text, s.from, nil)
		return n != nil && len(n.text) >= s.to-s.from
	}
	if isEncodedLinks(text) {
		whole(0, len(text), nil)
		return c
	}
	for _, found := range linksIn(text) {
		link := text[found.from:found.to]
		if s := l.byURL[link]; s != nil {
			c.list = append(c.list, cut{found.span, s})
			continue
		}
		if links && (open || l.allowed[link]) {
			l.allow(&c, found, link)
			continue
		}
		var home map[string]bool
		if owner.origin == OriginMessage {
			home = addressesIn(link)
		}
		if found.node || links && isWebLink(link) {
			parts, names, ok := l.linkParts(link, found.node, owner, home)
			switch {
			case ok:
				c.open = append(c.open, found)
				c.link(found.from, parts, names)
			case !known(found.span):
				whole(found.from, found.to, home)
			}
			continue
		}
		if isTelegramApp(link) {
			if links {
				for _, k := range encodedNodeLinks(link) {
					whole(found.from+k.from, found.from+k.to, home)
				}
			}
			continue
		}
		if s, ok := linkSpan(link, links); ok {
			whole(found.from+s.from, found.from+s.to, home)
		}
	}
	group := func(re *regexp.Regexp) {
		for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
			// `presharedkey=` of a link is its parameter, found already.
			if c.opened(m[0]) == nil {
				whole(m[2], m[3], nil)
			}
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
			whole(m[0], m[1], nil)
		}
	}
	if strings.Contains(text, `":`) || strings.Contains(text, `" :`) {
		for _, m := range jsonPairRe.FindAllStringSubmatchIndex(text, -1) {
			name, value := strings.ToLower(text[m[2]:m[3]]), span{m[4], m[5]}
			if in := c.opened(value.from); in != nil && in.allowed {
				continue
			}
			switch v := text[value.from:value.to]; {
			case !l.names[name] || !isRealSecret(v) || webLinkKeys[name] && isTelegramApp(v):
			case webLinkKeys[name] && isWebLink(v):
				if !known(value) {
					parts, _, _ := l.linkParts(v, false, owner, nil)
					c.link(value.from, parts, nil)
				}
			default:
				whole(value.from, value.to, nil)
			}
		}
	}
	return c
}

// linkSpan — what to hide in a link that is neither a known link to a server
// nor a web link of the person; false — nothing. whole — a link that may have
// another one inside is hidden as a whole.
func linkSpan(link string, whole bool) (span, bool) {
	at := strings.Index(link, "://") + 3
	authority := link[at:]
	if i := strings.IndexAny(authority, `/?#\`); i >= 0 {
		authority = authority[:i]
	}
	if whole && (strings.Contains(strings.ToLower(link), "%3a%2f%2f") ||
		(len(authority) >= 40 && !strings.ContainsAny(authority, ".:"))) {
		// An import link with a subscription inside, or a node link this build
		// does not know, packed in base64.
		return span{0, len(link)}, true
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

// byName — the secret behind a label: KEY1, URL1, in a path in small letters too.
func (l *secretLabels) byName(name string) (*secret, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	list, kind, number := l.all, strings.ToUpper(name[:len(keyName)]), name[len(keyName):]
	if kind == urlName {
		list = l.urls
	}
	n, err := strconv.Atoi(number)
	if err != nil || n < 1 || n > len(list) {
		return nil, unknownLabelError(kind + number)
	}
	s := *list[n-1]
	if s.value == "" { // a key of the own model that is no more
		return nil, unknownLabelError(kind + number)
	}
	s.KeyRef = s.base().KeyRef
	home := s.base().home
	s.home = make(map[string]bool, len(home))
	for a := range home {
		s.home[a] = true
	}
	return &s, nil
}

// substitute replaces every match of re by what value makes of its secret.
func (l *secretLabels) substitute(re *regexp.Regexp, s string, value func(*secret) string) (string, error) {
	var failed error
	out := re.ReplaceAllStringFunc(s, func(m string) string {
		sec, err := l.byName(re.FindStringSubmatch(m)[1])
		if err != nil {
			failed = err
			return m
		}
		return value(sec)
	})
	return out, failed
}

func plainValue(s *secret) string   { return s.value }
func encodedValue(s *secret) string { return encodeComponent(s.value) }

// nodeLinkValue — a key inside a link to a server: as it was written there.
func nodeLinkValue(s *secret) string {
	switch {
	case s.spell != "":
		return s.spell
	case strings.Contains(s.value, "://"):
		return s.value
	}
	return encodedValue(s)
}

// restoreAPI — the path of a call with the real keys, percent-encoded. In a
// parameter a label may stand inside a link: the key is spelled for the link,
// the link for the parameter.
func (l *secretLabels) restoreAPI(api string) (string, error) {
	path, query, hasQuery := strings.Cut(api, "?")
	encoded := func(s string) (string, error) {
		out, err := l.substitute(l.labelRe, s, encodedValue)
		if err != nil {
			return "", err
		}
		return l.substitute(l.encodedLabelRe, out, encodedValue)
	}
	path, err := encoded(path)
	if err != nil || !hasQuery {
		return path, err
	}
	params := strings.Split(query, "&")
	for i, p := range params {
		if !l.hasLabel(p, nil) {
			continue
		}
		name, value, _ := strings.Cut(p, "=")
		plain, bad := url.QueryUnescape(value)
		if bad != nil || l.hasLabel(name, nil) {
			params[i], err = encoded(p)
		} else if plain, err = l.restoreString(plain); err == nil {
			params[i] = name + "=" + encodeComponent(plain)
		}
		if err != nil {
			return "", err
		}
	}
	return path + "?" + strings.Join(params, "&"), nil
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
	if !l.hasLabel(s, nil) {
		return s, nil
	}
	if t := strings.TrimSpace(s); (strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[")) && json.Valid([]byte(s)) {
		return l.restoreJSONText(s)
	}
	put := func(part string, plain, encoded func(*secret) string) (string, error) {
		part, err := l.substitute(l.labelRe, part, plain)
		if err != nil {
			return "", err
		}
		return l.substitute(l.encodedLabelRe, part, encoded)
	}
	var out strings.Builder
	at := 0
	for _, link := range append(linksIn(s), foundLink{span: span{len(s), len(s)}}) {
		between, err := put(s[at:link.from], plainValue, encodedValue)
		if err != nil {
			return "", err
		}
		value := plainValue
		if link.node {
			value = nodeLinkValue
		}
		inside, err := put(s[link.from:link.to], value, value)
		if err != nil {
			return "", err
		}
		out.WriteString(between + inside)
		at = link.to
	}
	return out.String(), nil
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
		if !l.hasLabel(literal, nil) || json.Unmarshal([]byte(literal), &text) != nil {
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
	type place struct{ name, host string }
	seen := map[place]bool{}
	hosted := map[string]bool{}
	var order []place
	uses := map[place]KeyUse{}
	var failed error
	scan := func(s string) {
		for _, re := range []*regexp.Regexp{l.labelRe, l.encodedLabelRe} {
			for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
				sec, err := l.byName(s[m[2]:m[3]])
				if err != nil {
					failed = err
					continue
				}
				p := place{sec.base().name(), hostAround(s, m[0], m[1], sec.full())}
				if seen[p] {
					continue
				}
				seen[p] = true
				hosted[p.name] = hosted[p.name] || p.host != ""
				order = append(order, p)
				use := KeyUse{KeyRef: sec.KeyRef, Host: p.host, id: sec.keyID, home: sec.home}
				if sec.LinkNo > 0 {
					use.Link = sec.value
				}
				uses[p] = use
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
		if p.host != "" || !hosted[p.name] {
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
	if confRe.MatchString(s) {
		return confHosts(s, from)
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

// confHosts — where a key of a WireGuard .conf goes: the key of a peer to its
// own address, the key of the interface to all of them.
func confHosts(s string, at int) string {
	part := s
	sections := sectionRe.FindAllStringSubmatchIndex(s, -1)
	for i, m := range sections {
		if m[0] > at || !strings.EqualFold(s[m[2]:m[3]], "Peer") {
			continue
		}
		end := len(s)
		if i+1 < len(sections) {
			end = sections[i+1][0]
		}
		if at < end {
			part = s[m[0]:end]
		}
	}
	var hosts []string
	seen := map[string]bool{}
	for _, m := range endpointRe.FindAllStringSubmatch(part, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			hosts = append(hosts, m[1])
		}
	}
	return strings.Join(hosts, ", ")
}

// authorityHost — host and port of a link, without the user info.
func authorityHost(link string) string {
	rest := link[strings.Index(link, "://")+3:]
	if i := strings.IndexAny(rest, `/\?#`); i >= 0 {
		rest = rest[:i]
	}
	return rest[strings.LastIndexByte(rest, '@')+1:]
}

// present — a text with labels → a text for the screen. links — a link cut out
// of the words of the person is shown itself: these are the words on the screen
// of the same person.
//
// made — a key made in this conversation is shown itself.
func (l *secretLabels) present(text string, links, made bool, name func(KeyRef) string) string {
	return l.labelRe.ReplaceAllStringFunc(text, func(m string) string {
		k, ok := l.shownRef(l.labelRe.FindStringSubmatch(m)[1])
		switch {
		case !ok: // a key of the own model that is no more
			return m
		case links && k.link != "":
			return k.link
		case made && k.value != "":
			return k.value
		}
		return name(k.ref)
	})
}

// moveCreated — a text for the disk when the table of its labels is not kept any
// more: a key made in the chat goes into the new table, the person has it nowhere
// else; the others become a word. "" — there is no such key in it.
func (l *secretLabels) moveCreated(text string, to *secretLabels) string {
	moved := false
	out := l.labelRe.ReplaceAllStringFunc(text, func(m string) string {
		k, ok := l.shownRef(l.labelRe.FindStringSubmatch(m)[1])
		if !ok || k.value == "" {
			return "[key]"
		}
		moved = true
		to.mu.Lock()
		defer to.mu.Unlock()
		s := to.register(keyID{value: k.value}, keyOwner{origin: OriginOther}, nil)
		s.Created = k.ref.Created
		to.show(s)
		return to.label(s)
	})
	if !moved {
		return ""
	}
	return out
}

// keysPath — the command that makes keys; the names of the fields of its answer
// with a secret in them.
const keysPath = "/diagnostics/keys"

var createdFields = []string{"private_key", "uuid"}

// createdNote goes to the model with the labels of new keys: it sees labels only
// and would tell the person that the key cannot be shown.
const createdNote = "You see a label instead of the key; the person sees the key itself. To show the key, put its label into your answer word for word: the app replaces it with the real key on the person's screen and adds a Copy button. Never say that the key is hidden or cannot be shown. The same label can be used as the value of the key when you add a server."

// markCreated remembers the new keys of an answer of keysPath; false — there are
// none in it.
func (l *secretLabels) markCreated(answer any) (created bool) {
	fields, _ := answer.(map[string]any)
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, field := range createdFields {
		if value, _ := fields[field].(string); isRealSecret(value) {
			s := l.register(keyID{value: value}, keyOwner{origin: OriginOther}, nil)
			s.Created = field
			l.show(s)
			created = true
		}
	}
	return created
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
func (l *secretLabels) walk(v any, fields map[string]*registry.Field, o keyOwner, masking bool) any {
	switch x := v.(type) {
	case []any:
		out := make([]any, len(x))
		// Subscriptions first: a key both in one and apart belongs to it.
		for _, subs := range []bool{true, false} {
			for i, e := range x {
				if m, ok := e.(map[string]any); (ok && isSubscription(m)) != subs {
					continue
				}
				item := o
				if o.sub && o.node == nil {
					item.node = new(int)
				}
				out[i] = l.walk(e, fields, item, masking)
			}
		}
		return out
	case string:
		if masking {
			return l.maskTextLocked(x)
		}
		return x
	case map[string]any:
		return l.walkMap(x, fields, o, masking)
	}
	return v
}

func (l *secretLabels) walkMap(v map[string]any, fields map[string]*registry.Field, o keyOwner, masking bool) any {
	own := bodyFields(v)
	schema := own
	if schema == nil {
		schema = fields
	}
	_, hasKind := v["kind"].(string)
	_, hasURL := v["url"].(string)
	_, hasAddr := v["addr"].(string)
	if !o.sub && (hasKind || hasURL || hasAddr || own != nil) {
		for _, k := range []string{"name", "tag", "label"} {
			if n, _ := v[k].(string); n != "" {
				o.name, o.origin = n, OriginNamed
				break
			}
		}
	}
	subscription := isSubscription(v)
	if u, _ := v["url"].(string); u != "" && isBigSubscription(v) {
		l.openLink(u)
	}
	if n := subscriptionSite(v["url"]); subscription && n != "" && !named(v) {
		o.name, o.origin = n, OriginNamed
	}
	// {name: …, value: …, effective: …} — a variable of the template.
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
		from := o
		from.origin = originOf(key, o.origin)
		if subscription && key == "nodes" && o.name != "" {
			from.sub = true
		}
		hidden := isSchemaSecret(f) || l.isSecretName(key) ||
			(subscription && key == "url") || (varIsSecret && (key == "value" || key == "effective")) ||
			(key == "source" && isLinkWithPath(value))
		outKey := key
		// A password may be the very word "password": the name of a field is not it.
		if masking && !l.isSecretName(key) {
			outKey = l.maskTextLocked(key)
		}
		list, isList := value.([]any)
		raw, isText := value.(string)
		var number json.Number
		if n, ok := value.(json.Number); ok {
			number = n
		}
		if (key == "url" || webLinkKeys[key]) && isTelegramApp(raw) {
			hidden = false
		}
		if hidden && isText && (key == "url" || key == "source" || webLinkKeys[key]) && isWebLink(strings.TrimSpace(raw)) {
			if link, ok := l.linkValue(raw, from, masking); ok {
				out[outKey] = link
				continue
			}
		}
		switch {
		case hidden && (isText || number != ""):
			out[outKey] = l.secretValue(value, from, masking)
		case hidden && isList:
			items := make([]any, len(list))
			for i, e := range list {
				if _, ok := e.(string); ok {
					items[i] = l.secretValue(e, from, masking)
				} else {
					items[i] = l.walk(e, itemFields(f), from, masking)
				}
			}
			out[outKey] = items
		case (key == "raw" || key == "uri") && isText:
			out[outKey] = l.rawValue(raw, from, masking)
		default:
			out[outKey] = l.walk(value, childFields(f, value), from, masking)
		}
	}
	return out
}

func isSubscription(v map[string]any) bool {
	return v["kind"] == "subscription" || v["type"] == "subscription"
}

func named(v map[string]any) bool {
	for _, k := range []string{"name", "tag", "label"} {
		if n, _ := v[k].(string); n != "" {
			return true
		}
	}
	return false
}

// subscriptionSite — the host of a web link: the name of a subscription without one.
func subscriptionSite(v any) string {
	s, _ := v.(string)
	if s = strings.TrimSpace(s); !isWebLink(s) {
		return ""
	}
	return authorityHost(s)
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

func (l *secretLabels) secretValue(value any, o keyOwner, masking bool) any {
	s := fmt.Sprint(value)
	if !isRealSecret(s) {
		return value
	}
	sec := l.register(keyID{value: s}, o, nil)
	if cut := l.byURL[s]; cut != nil {
		sec = cut
	}
	if masking {
		return l.label(sec)
	}
	return value
}

// rawValue — the source text of a node: in a sing-box body only the keys are
// hidden, in a link and in a WireGuard .conf their secret parts, any other text
// (base64, .ovpn) is one label.
func (l *secretLabels) rawValue(value string, o keyOwner, masking bool) any {
	o.raw = true
	if strings.HasPrefix(strings.TrimSpace(value), "{") {
		if doc, err := decodeJSON([]byte(value)); err == nil {
			if body, ok := doc.(map[string]any); ok && bodyFields(body) != nil {
				masked := l.walk(body, nil, o, masking)
				if masking {
					return string(marshalText(masked))
				}
				return value
			}
		}
	}
	if link, ok := l.linkValue(value, o, masking); ok {
		return link
	}
	if confRe.MatchString(value) && iniKeyRe.MatchString(value) {
		c := l.textCuts(value, o, false)
		if !masking {
			return value
		}
		// In a conversation of an older build the whole text was one label.
		c.open = []foundLink{{span: span{0, len(value)}}}
		return l.render(value, c)
	}
	return l.secretValue(value, o, masking)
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
