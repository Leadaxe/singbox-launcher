package aichat

import (
	"encoding/base64"
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"singbox-launcher/core/config/linkmap"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/config/subscription"
)

// linkKey — a secret part of a link: where it stands and what it is. raw is
// its spelling in the link, value — the key itself, without percent-encoding.
type linkKey struct {
	from, to   int
	value, raw string
}

// nodeLinkBody reads a link to a server by the tables of the registry.
func nodeLinkBody(link string) (scheme string, plan *linkmap.Plan, body map[string]any, ok bool) {
	if !strings.Contains(link, "://") || strings.ContainsAny(link, "\t\r\n\\") {
		return "", nil, nil, false
	}
	plans, err := linkmap.Planes()
	if err != nil {
		return "", nil, nil, false
	}
	if scheme, plan, ok = linkmap.SelectURI(plans, link); !ok {
		return "", nil, nil, false
	}
	res, err := linkmap.ParseURI(plan, link, registry.MustGet().SingboxType(scheme), nil)
	if err != nil {
		return "", nil, nil, false
	}
	return scheme, plan, res.Body, true
}

// nodeLinkSecrets — the keys of a link to a server, wherever they are in it.
func nodeLinkSecrets(link string) []string {
	scheme, _, body, ok := nodeLinkBody(link)
	if !ok {
		return nil
	}
	secrets, _ := bodySecrets(registry.MustGet(), scheme, body)
	return secrets
}

// nodeLinkKeys finds the keys of a link to a server by the tables of the
// contract registry. false — they cannot be cut out one by one (the link is not
// read, the host is inside base64 too): the whole link is hidden. names — the
// names of the known parameters: they are not searched for keys.
//
// A key is found by its place, not by a search for its value: a short password
// cannot be searched for, and one equal to the host would spoil the link.
func nodeLinkKeys(link string) (keys []linkKey, names []span, ok bool) {
	scheme, plan, body, ok := nodeLinkBody(link)
	if !ok {
		return nil, nil, false
	}
	sep := strings.Index(link, "://")
	reg := registry.MustGet()
	secrets, hosts := bodySecrets(reg, scheme, body)

	from, end := sep+3, len(link)
	if i := strings.IndexByte(link, '#'); i >= from {
		end = i
	}
	question := end
	if i := strings.IndexByte(link[from:end], '?'); i >= 0 {
		question = from + i
	}
	add := func(from, to int) {
		if to > from && strings.Trim(link[from:to], "*") != "" { // not hidden already
			raw := link[from:to]
			keys = append(keys, linkKey{from: from, to: to, value: unescaped(raw), raw: raw})
		}
	}

	if at := strings.LastIndexByte(link[from:question], '@'); at > 0 {
		at += from
		userInfoKeys(reg, scheme, plan.Mapper.UserInfo, link, from, at, add)
	}

	hidden, shown := linkParams(reg, scheme, plan)
	// What stays visible, without the names of the known parameters.
	var open strings.Builder
	for i := question + 1; i < end; {
		stop := end
		if n := strings.IndexByte(link[i:end], '&'); n >= 0 {
			stop = i + n
		}
		if eq := strings.IndexByte(link[i:stop], '='); eq >= 0 {
			eq += i
			name := strings.ToLower(unescaped(link[i:eq]))
			value := unescaped(link[eq+1 : stop])
			switch {
			case hidden[name], !shown[name] && keyNameRe.MatchString(name),
				innerKeyRe.MatchString(value), holdsLink(unescapedFully(value)),
				len(value) >= minPlainLength && !(shown[name] && isAddress(value)) && sameAsAny(value, secrets):
				add(eq+1, stop)
			default:
				open.WriteString(" " + link[eq+1:stop])
			}
			if (hidden[name] || shown[name]) && eq > i {
				names = append(names, span{from: i, to: eq})
			} else {
				open.WriteString(" " + link[i:eq])
			}
		} else {
			open.WriteString(" " + link[i:stop])
		}
		i = stop + 1
	}

	// Every key of the node has its place, the host is seen as it is, and
	// nothing of the rest is a key or one more link to a server.
	for _, s := range secrets {
		if !hasKey(keys, s) {
			return nil, nil, false
		}
	}
	authority := link[from:question]
	authority = authority[strings.LastIndexByte(authority, '@')+1:]
	if !containsAny(strings.ToLower(authority), hosts) {
		return nil, nil, false
	}
	rest := unescapedFully(authority + open.String() + " " + link[end:])
	if holdsLink(rest) {
		return nil, nil, false
	}
	searched := append([]string(nil), secrets...)
	for _, k := range keys {
		searched = append(searched, k.value)
	}
	for _, s := range searched {
		if len(s) >= minPlainLength && !isAddress(s) && strings.Contains(rest, s) {
			return nil, nil, false
		}
	}
	return keys, names, true
}

// userInfoKeys — the keys before the host. A part stays visible only when the
// registry puts it into a field that is not a key (the method of a cipher).
func userInfoKeys(reg *registry.Registry, scheme string, ui *registry.UserInfo, link string, from, at int, add func(from, to int)) {
	if ui == nil || ui.Split == nil || ui.Split.Sep == "" {
		add(from, at)
		return
	}
	for i, start := 0, from; start <= at; i++ {
		to := at
		if n := strings.Index(link[start:at], ui.Split.Sep); n >= 0 && (ui.Split.Limit <= 0 || i+1 < ui.Split.Limit) {
			to = start + n
		}
		alone := start == from && to == at // may be the pair in base64
		if alone || i >= len(ui.Into) || isSecretPath(reg, scheme, ui.Into[i]) {
			add(start, to)
		}
		start = to + len(ui.Split.Sep)
	}
}

// bodySecrets — the values of the keys in the body of a node and its hosts.
func bodySecrets(reg *registry.Registry, scheme string, body map[string]any) (secrets, hosts []string) {
	addTo := func(out *[]string, v any) {
		switch x := v.(type) {
		case string:
			if x != "" {
				*out = append(*out, x)
			}
		case []string:
			*out = append(*out, x...)
		case []any:
			for _, e := range x {
				if s, ok := e.(string); ok && s != "" {
					*out = append(*out, s)
				}
			}
		}
	}
	reg.WalkPresent(scheme, body, func(path string, f *registry.Field, v any) {
		switch {
		case isSchemaSecret(f):
			addTo(&secrets, v)
		case path == "server" || path == "peers[].address":
			var h []string
			addTo(&h, v)
			for _, s := range h {
				hosts = append(hosts, strings.ToLower(s))
			}
		}
	})
	return secrets, hosts
}

func isSecretPath(reg *registry.Registry, scheme, path string) bool {
	f, ok := reg.Field(scheme, strings.ReplaceAll(path, "[]", ""))
	return ok && isSchemaSecret(f)
}

// linkParams — the names of the parameters of a link by the registry, in lower
// case: with keys and the others.
func linkParams(reg *registry.Registry, scheme string, plan *linkmap.Plan) (hidden, shown map[string]bool) {
	hidden, shown = map[string]bool{}, map[string]bool{}
	for _, list := range [][]linkmap.Entry{plan.Selectors, plan.Rest} {
		for _, e := range list {
			if e.Param == nil {
				continue
			}
			into := shown
			for _, p := range e.Param.MapsTo.Paths() {
				if isSecretPath(reg, scheme, p) {
					into = hidden
				}
			}
			for _, s := range e.Param.Source.All() {
				if name := strings.TrimPrefix(s, "query."); name != s {
					into[strings.ToLower(name)] = true
				}
			}
			for _, a := range e.Param.Aliases {
				into[strings.ToLower(a)] = true
			}
		}
	}
	return hidden, shown
}

var (
	schemeRe = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.\-]*://`)
	// keyNameRe — a parameter the registry does not know, with the name of a key.
	keyNameRe = regexp.MustCompile(`pass|secret|token|private|psk|preshared|^auth|^key$|uuid`)
	// innerKeyRe — a key inside a value: `plugin=…;password=…`, JSON.
	innerKeyRe = regexp.MustCompile(`(?i)(?:pass(?:word|wd)?|secret|token|private_?key|uuid)["']?\s*[=:]`)
	domainRe   = regexp.MustCompile(`(?i)^(?:[a-z0-9_](?:[a-z0-9_-]*[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z]$`)
)

// isAddress — a domain or an IP: a key that looks so is not searched for.
func isAddress(s string) bool {
	if domainRe.MatchString(s) {
		return true
	}
	_, err := netip.ParseAddr(strings.Trim(s, "[]"))
	return err == nil
}

// holdsLink — is there a link to a server or one with a login inside.
func holdsLink(s string) bool {
	for _, m := range schemeRe.FindAllStringIndex(s, -1) {
		link, _, _ := strings.Cut(s[m[0]:], " ")
		if strings.Contains(link, "@") || isNodeLink(link) {
			return true
		}
	}
	return false
}

func unescaped(s string) string {
	if out, err := url.PathUnescape(s); err == nil {
		return out
	}
	return s
}

func unescapedFully(s string) string {
	for i := 0; i < 3 && strings.Contains(s, "%"); i++ {
		next, err := url.PathUnescape(s)
		if err != nil || next == s {
			break
		}
		s = next
	}
	return s
}

func containsAny(s string, parts []string) bool {
	for _, p := range parts {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

// sameKey — one key in the spellings of base64 and of a form.
func sameKey(a, b string) bool { return a == b || plainKey(a) == plainKey(b) }

func plainKey(s string) string {
	return strings.TrimRight(strings.NewReplacer("-", "+", "_", "/", " ", "+").Replace(s), "=")
}

func sameAsAny(s string, list []string) bool {
	for _, x := range list {
		if sameKey(s, x) {
			return true
		}
	}
	return false
}

// hasKey — is a key of the node among the parts of the link: as it is or in a
// pair with the method or the login.
func hasKey(keys []linkKey, secret string) bool {
	for _, k := range keys {
		if sameKey(k.value, secret) {
			return true
		}
		for _, pair := range []string{k.value, unpackedPair(k.value)} {
			if strings.HasPrefix(pair, secret+":") || strings.HasSuffix(pair, ":"+secret) {
				return true
			}
		}
	}
	return false
}

// unpackedPair — `method:password` written in base64 before the host.
func unpackedPair(s string) string {
	b, err := base64.RawStdEncoding.DecodeString(plainKey(s))
	if err != nil {
		return ""
	}
	return string(b)
}

// ─── web links ───

func isWebLink(s string) bool {
	for _, p := range []string{"http://", "https://"} {
		if len(s) > len(p) && strings.EqualFold(s[:len(p)], p) {
			return true
		}
	}
	return false
}

// webLinkParts — the user info of a web link and everything after its host,
// without the sign that begins it; an empty span — there is none.
func webLinkParts(link string) (info, tail span) {
	at := strings.Index(link, "://") + 3
	end := len(link)
	if i := strings.IndexAny(link[at:], `/?#\`); i >= 0 {
		end = at + i
	}
	if i := strings.LastIndexByte(link[at:end], '@'); i > 0 {
		info = span{from: at, to: at + i}
	}
	if end+1 < len(link) {
		tail = span{from: end + 1, to: len(link)}
	}
	return info, tail
}

// publicHosts — sites whose pages are open to everybody: a link to them is not
// hidden; `*.` — any name under the zone, not the zone itself. The key of a
// subscription stands in the path, so other sites are not here, and neither is
// Gist: the address of a secret one looks like a public one. L×Box has the same
// list.
var publicHosts = map[string]bool{
	"github.com":                true,
	"raw.githubusercontent.com": true,
	"*.github.io":               true,
	"gitlab.com":                true,
	"codeberg.org":              true,
	"bitbucket.org":             true,
	"*.wikipedia.org":           true,
	"t.me":                      true,
	"4pda.to":                   true,
	"youtube.com":               true,
	"youtu.be":                  true,
	"play.google.com":           true,
	"f-droid.org":               true,
}

var (
	// telegramRe — a link to t.me: nothing in its parameters is a key, the secret of a
	// proxy neither (decision of the owner, 24.12.2026).
	telegramRe = regexp.MustCompile(`(?i)^https?://(?:[^/?#\\]*@)?(?:(?:www|m)\.)?t\.me(?::\d*)?(?:[/?#]|$)`)

	portRe = regexp.MustCompile(`:\d*$`)
	// linkParamRe — a parameter up to its value, percent-encoded or inside a JSON
	// text too.
	linkParamRe = regexp.MustCompile(`(?i)(?:[?&#;]|\\+u0026|%(?:25)*(?:3f|26|23|3b))([^=&#;]*?)(?:=|%(?:25)*3d)`)
	paramEndRe  = regexp.MustCompile(`[&#;]|\\+u0026`)
	// innerLinkRe — where a link inside a link begins.
	innerLinkRe = regexp.MustCompile(`(?i)[a-z][a-z0-9+.\-]*(?::|%(?:25)*3a)(?:/|%(?:25)*2f){2}`)
)

// openKeyWords — words in the name of a parameter that opens what is closed;
// L×Box has the same list.
var openKeyWords = map[string]bool{
	"token": true, "key": true, "secret": true, "pass": true, "password": true, "passwd": true, "pwd": true,
	"sig": true, "signature": true, "auth": true, "authorization": true, "session": true, "code": true,
	"apikey": true, "accesskey": true, "authkey": true, "privatekey": true,
	"accesstoken": true, "authtoken": true, "privatetoken": true, "sessionid": true,
}

// isKeyParam — is a parameter with a key. Whole words are compared: `access_token`
// and `apiKey` are keys, `author` is not. A name with broken percent-encoding
// cannot be read: it may be a key.
func isKeyParam(name string) bool {
	if _, err := url.PathUnescape(name); err != nil {
		return true
	}
	name = unescapedFully(name)
	name = name[strings.LastIndexAny(name, "?&#;")+1:]
	for _, part := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if openKeyWords[strings.ToLower(part)] {
			return true
		}
		letters, from := []rune(part), 0
		for i := 1; i <= len(letters); i++ {
			// accessToken → access, Token; APIKey → API, Key.
			if i < len(letters) && !(unicode.IsUpper(letters[i]) &&
				(!unicode.IsUpper(letters[i-1]) || i+1 < len(letters) && unicode.IsLower(letters[i+1]))) {
				continue
			}
			if openKeyWords[strings.ToLower(string(letters[from:i]))] {
				return true
			}
			from = i
		}
	}
	return false
}

// isTelegramApp — tg://: seen as it is, only what is known as a secret is hidden.
func isTelegramApp(link string) bool {
	return len(link) >= 5 && strings.EqualFold(link[:5], "tg://")
}

// isPublic — a link to a public site.
func isPublic(link string) bool {
	if !isWebLink(link) {
		return false
	}
	at := strings.Index(link, "://") + 3
	if i := strings.IndexAny(link[at:], `/?#\`); i >= 0 && link[at+i] == '\\' {
		return false // programs disagree on where such a host ends
	}
	host := strings.ToLower(portRe.ReplaceAllString(authorityHost(link), ""))
	if publicHosts[host] || publicHosts[strings.TrimPrefix(host, "www.")] || publicHosts[strings.TrimPrefix(host, "m.")] {
		return true
	}
	for i := 1; i < len(host); i++ {
		if host[i] == '.' && publicHosts["*"+host[i:]] {
			return true
		}
	}
	return false
}

// publicLinkKeys — what to hide after the host of a public link: the values of
// the parameters with keys and a link inside that is not public.
func publicLinkKeys(link string) []span {
	keys := paramKeys(link)
	inner := innerLinkRe.FindAllStringIndex(link, -1)
	for i, next := 1, 0; i < len(inner); i++ { // the first one is the link itself
		from, end := inner[i][0], valueEnd(link, inner[i][0])
		if from < next {
			continue
		}
		stop := end
		if i+1 < len(inner) && inner[i+1][0] < end {
			stop = inner[i+1][0]
		}
		part := unescapedFully(link[from:stop])
		app := isTelegramApp(part)
		if app {
			stop, next = end, end
		}
		if app || telegramRe.MatchString(part) { // its own parameters are not keys
			var rest []span
			for _, k := range keys {
				if k.from < from || k.from >= stop {
					rest = append(rest, k)
				}
			}
			keys = rest
		}
		switch {
		case app:
			for _, k := range encodedNodeLinks(link[from:end]) {
				keys = append(keys, span{from + k.from, from + k.to})
			}
		case !isPublic(part) || hasLogin(part) || len(paramKeys(part)) > 0:
			keys = append(keys, span{from, end})
		}
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].from < keys[j].from })
	var out []span
	for _, k := range keys {
		if n := len(out); n == 0 || k.from >= out[n-1].to {
			out = append(out, k)
		} else if k.to > out[n-1].to {
			out[n-1].to = k.to
		}
	}
	return out
}

// encodedNodeLinks — links to servers percent-encoded inside a link.
func encodedNodeLinks(link string) (out []span) {
	for _, m := range innerLinkRe.FindAllStringIndex(link, -1) {
		s := span{m[0], valueEnd(link, m[0])}
		if !strings.Contains(link[m[0]:m[1]], "://") && isNodeLink(unescapedFully(link[s.from:s.to])) {
			out = append(out, s)
		}
	}
	return out
}

// valueEnd — where the value of a parameter that holds this place ends.
func valueEnd(link string, at int) int {
	if end := paramEndRe.FindStringIndex(link[at:]); end != nil {
		return at + end[0]
	}
	return len(link)
}

func hasLogin(link string) bool {
	info, _ := webLinkParts(link)
	return info.to > 0
}

// paramKeys — the values of the parameters with keys.
func paramKeys(link string) (keys []span) {
	if telegramRe.MatchString(link) {
		return nil
	}
	for at := 0; at < len(link); {
		m := linkParamRe.FindStringSubmatchIndex(link[at:])
		if m == nil {
			break
		}
		name, from := link[at+m[2]:at+m[3]], at+m[1]
		at = from
		if !isKeyParam(name) {
			continue
		}
		at = valueEnd(link, from)
		if strings.Trim(link[from:at], "*") != "" { // not hidden already
			keys = append(keys, span{from, at})
		}
	}
	return keys
}

// isNodeLink — a link to a server, not a web address.
func isNodeLink(link string) bool { return !isWebLink(link) && subscription.IsDirectLink(link) }

type foundLink struct {
	span
	node bool
	// allowed — the person sends it whole.
	allowed bool
}

var (
	// A password in a link to a server may have a quote in it.
	nodeLinkRe = regexp.MustCompile(`^[^\s"<>]*`)
	nodeTail   = urlTail + "'`"
)

// linksIn — the links of a text.
func linksIn(text string) []foundLink {
	if !strings.Contains(text, "://") {
		return nil
	}
	var out []foundLink
	for i := 0; i < len(text); {
		m := urlRe.FindStringIndex(text[i:])
		if m == nil {
			break
		}
		from := i + m[0]
		link := strings.TrimRight(text[from:i+m[1]], urlTail)
		node := isNodeLink(link)
		if node {
			link = strings.TrimRight(nodeLinkRe.FindString(text[from:]), nodeTail)
		}
		out = append(out, foundLink{span: span{from, from + len(link)}, node: node})
		i += m[1]
		if from+len(link) > i {
			i = from + len(link)
		}
	}
	return out
}
