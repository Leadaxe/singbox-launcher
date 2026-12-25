package aichat

import (
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
)

// The news in the L×Box chat. They are the feed of L×Box on GitHub, a file
// changed without a release; the chat server has nothing to do with it.
//
// A record is for the launcher only when it has the object "launcher" with a
// version, terms and texts of its own: the versions, the words and the buttons
// of a phone do not fit a computer. Every L×Box passes an unknown field over and
// would show the record, so one for the launcher alone has "skip": true beside
// it: that is a word to L×Box.
//
// They come one by one, as in L×Box: the next one after its hours of work of the
// VPN since the previous was read, and never while there is an unread one.

// builtinNews — the copy of the build: for a launcher without the network and
// while the file on GitHub has nothing for the launcher.
//
//go:embed news.json
var builtinNews []byte

// NewsURL — the feed. It is fetched by Host.News.
const NewsURL = "https://raw.githubusercontent.com/Leadaxe/LxBox/main/app/assets/nudges.json"

const (
	newsFileName = "news.json"
	// newsSave — how often the hours of the VPN are written to the disk.
	newsSave = 10 * time.Minute
	// newsGap — between two looks passes less; more — the computer slept.
	newsGap = 3 * pollLook
)

type newsLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type newsText struct {
	Title   string     `json:"title"`
	Message string     `json:"message"`
	Links   []newsLink `json:"links"`
}

// newsRecord — a message of the feed as the launcher takes it.
type newsRecord struct {
	id string
	// Since — for launchers not older; raised above the version it was read
	// with, it brings the message once more.
	Since   string              `json:"since_version"`
	Hours   float64             `json:"min_active_hours"`
	Minutes float64             `json:"min_session_minutes"`
	Skip    bool                `json:"skip"`
	Texts   map[string]newsText `json:"i18n"`
}

// parseNews — the messages for the launcher in their order; nil — there are
// none. A record that cannot be read does not spoil the others.
func parseNews(data []byte) []newsRecord {
	var feed struct {
		Messages []json.RawMessage `json:"messages"`
	}
	if json.Unmarshal(data, &feed) != nil {
		return nil
	}
	var out []newsRecord
	for _, raw := range feed.Messages {
		var m struct {
			ID       string      `json:"id"`
			Launcher *newsRecord `json:"launcher"`
		}
		if json.Unmarshal(raw, &m) != nil || m.ID == "" || m.Launcher == nil {
			continue
		}
		if en := m.Launcher.Texts["en"]; en.Title == "" || en.Message == "" {
			continue
		}
		m.Launcher.id = m.ID
		out = append(out, *m.Launcher)
	}
	return out
}

func (m newsRecord) text(lang string) newsText {
	if t := m.Texts[lang]; t.Title != "" && t.Message != "" {
		return t
	}
	return m.Texts["en"]
}

// newerVersion — a > b. A build without a version is newer than any.
func newerVersion(a, b string) bool {
	b = strings.TrimPrefix(b, "v")
	if b == "" || b[0] < '0' || b[0] > '9' {
		return false
	}
	return constants.CompareVersions(a, b) > 0
}

// expandNews puts the addresses of the project in place of @names. The names are
// those of L×Box, the addresses — of the launcher.
func expandNews(s, lang, version string) string {
	if !strings.Contains(s, "@") {
		return s
	}
	ru := ""
	if lang == "ru" {
		ru = ".ru"
	}
	const github = "https://github.com/Leadaxe/"
	return strings.NewReplacer(
		"@selfLink", github+"singbox-launcher/releases/latest",
		"@repoLink", github+"singbox-launcher",
		"@launcherLink", github+"singbox-launcher",
		"@lxboxLink", github+"LxBox",
		"@coreLink", github+"sing-box-lx",
		"@tgLink", "https://t.me/singbox_launcher",
		"@issuesLink", github+"singbox-launcher/issues",
		"@donatePage", github+"LxBox/blob/main/docs/DONATE"+ru+".md",
		"@donateLink", github+"LxBox/blob/main/docs/DONATE"+ru+".md",
		"@guideLink", github+"singbox-launcher/blob/main/README"+ru+".md",
		"@appVersion", version,
	).Replace(s)
}

type newsArrival struct {
	Version string `json:"v"`
	At      int64  `json:"at"` // ms
}

// newsFile — ai_chat/news.json. Neither turning the AI chat off nor an older
// build touches it.
type newsFile struct {
	// Active — for how long the VPN has worked, seconds; Baseline — the same when
	// the last message was read or the launcher was updated.
	Active          int64  `json:"active_seconds"`
	Baseline        int64  `json:"baseline_seconds"`
	BaselineVersion string `json:"baseline_version"`
	// Read — with what version of the launcher a message was read.
	Read    map[string]string      `json:"read"`
	Arrived map[string]newsArrival `json:"arrived"`
	// Feed — the last one from GitHub, as it came.
	Feed string `json:"feed,omitempty"`

	extra map[string]json.RawMessage
}

type news struct {
	newsFile
	feed []newsRecord

	fetching bool
	fetched  bool
	tried    time.Time
	// seenAt — the last look with the VPN on, session — how long it is on.
	seenAt  time.Time
	session time.Duration
	saved   time.Time
}

func (c *Controller) loadNews() {
	n := &news{}
	if c.store.read(newsFileName, &n.newsFile) {
		n.extra = c.store.unknownIn(newsFileName, n.newsFile)
	}
	if n.Read == nil {
		n.Read = map[string]string{}
	}
	if n.Arrived == nil {
		n.Arrived = map[string]newsArrival{}
	}
	if n.feed = parseNews([]byte(n.Feed)); n.feed == nil {
		n.feed = parseNews(builtinNews)
	}
	c.news = n
}

func (c *Controller) keepNews() {
	data := withFields(marshalText(c.news.newsFile), c.news.extra)
	c.news.saved = c.clock()
	c.store.put(newsFileName, func() []byte { return data })
}

// newsTick — a look at the clock once a minute: the hours of the VPN, the feed
// and whether it is time for the next message.
func (c *Controller) newsTick() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.loaded || c.stopped() || c.sleeps() {
		return
	}
	n, now := c.news, c.clock()
	// Once per launch; without a connection — once more after the VPN is up.
	if c.opts.Host.News != nil && !n.fetched && !n.fetching && (n.tried.IsZero() || c.vpnAt.After(n.tried)) {
		n.fetching, n.tried = true, now
		go c.fetchNews()
	}
	if c.opts.Host.VPNOn == nil || !c.opts.Host.VPNOn() {
		if !n.seenAt.IsZero() {
			n.seenAt, n.session = time.Time{}, 0
			c.keepNews()
		}
		return
	}
	if !n.seenAt.IsZero() {
		if d := now.Sub(n.seenAt); d > 0 && d <= newsGap {
			n.session += d
			n.Active += int64(d / time.Second)
		}
	}
	n.seenAt = now
	if version := wireVersion(c.opts.Host.Version); n.BaselineVersion != version {
		// The first start or an update: the messages do not come all at once.
		n.Baseline, n.BaselineVersion = n.Active, version
		c.keepNews()
	}
	if m := c.nextNews(); m != nil {
		arrived := map[string]newsArrival{m.id: {wireVersion(c.opts.Host.Version), now.UnixMilli()}}
		for id, a := range n.Arrived {
			if id != m.id {
				arrived[id] = a
			}
		}
		n.Arrived = arrived
		debuglog.InfoLog("aichat: news %s", m.id)
		c.keepNews()
		c.changed()
	} else if now.Sub(n.saved) >= newsSave {
		c.keepNews()
	}
}

// nextNews — the message whose time has come. The order is strict: only the first
// unread one is looked at.
func (c *Controller) nextNews() *newsRecord {
	n := c.news
	if c.newsUnseen() {
		return nil
	}
	for i := range n.feed {
		m := &n.feed[i]
		if !c.newsFits(*m) || !n.unread(*m) {
			continue
		}
		if n.session < time.Duration(m.Minutes*float64(time.Minute)) || float64(n.Active-n.Baseline) < m.Hours*3600 {
			return nil
		}
		return m
	}
	return nil
}

func (c *Controller) newsFits(m newsRecord) bool {
	return !m.Skip && !newerVersion(m.Since, wireVersion(c.opts.Host.Version))
}

func (n *news) unread(m newsRecord) bool {
	version, ok := n.Read[m.id]
	return !ok || newerVersion(m.Since, version)
}

// isNew — it has come and was not read since.
func (n *news) isNew(m newsRecord) bool {
	a, ok := n.Arrived[m.id]
	return ok && n.unread(m) && !newerVersion(m.Since, a.Version)
}

func (c *Controller) newsUnseen() bool {
	for _, m := range c.news.feed {
		if c.newsFits(m) && c.news.isNew(m) {
			return true
		}
	}
	return false
}

func (c *Controller) fetchNews() {
	data, err := c.opts.Host.News()
	c.mu.Lock()
	defer c.mu.Unlock()
	n := c.news
	n.fetching, n.fetched = false, err == nil
	if err != nil {
		debuglog.InfoLog("aichat: news not fetched: %v", err)
		return
	}
	feed := parseNews(data)
	if feed == nil { // nothing for the launcher there yet
		return
	}
	if n.feed = feed; n.Feed != string(data) {
		n.Feed = string(data)
		c.keepNews()
	}
	c.changed()
}

// readNews — the person saw them: the clock of the next one goes from now.
func (c *Controller) readNews() bool {
	n, read := c.news, map[string]string{}
	for _, m := range n.feed {
		if c.newsFits(m) && n.isNew(m) {
			read[m.id] = wireVersion(c.opts.Host.Version)
		}
	}
	if len(read) == 0 {
		return false
	}
	for id, version := range n.Read {
		if read[id] == "" {
			read[id] = version
		}
	}
	n.Read, n.Baseline = read, n.Active
	c.keepNews()
	return true
}

// newsLines — the messages that have come, the oldest first.
func (c *Controller) newsLines() []LxBoxLine {
	n, lang := c.news, "en"
	if c.opts.Host.Locale != nil {
		lang = c.opts.Host.Locale()
	}
	var out []LxBoxLine
	for _, m := range n.feed {
		a, ok := n.Arrived[m.id]
		if !ok || !c.newsFits(m) {
			continue
		}
		t := m.text(lang)
		line := LxBoxLine{ID: m.id, Kind: LineNews, At: time.UnixMilli(a.At), came: a.At, New: n.isNew(m),
			Title: expandNews(t.Title, lang, c.opts.Host.Version), Text: expandNews(t.Message, lang, c.opts.Host.Version)}
		for _, l := range t.Links {
			if b := goodButton(&MessageButton{Label: expandNews(l.Label, lang, c.opts.Host.Version), URL: expandNews(l.URL, lang, c.opts.Host.Version)}); b != nil {
				line.Buttons = append(line.Buttons, *b)
			}
		}
		out = append(out, line)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}
