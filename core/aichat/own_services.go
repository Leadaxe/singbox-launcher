package aichat

import (
	"net"
	"net/url"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// ─── the services of the own model ───

// OwnService — a service with an API of the OpenAI format, a preset of the
// screen. A new service is a new record in ownServices and nothing else.
type OwnService struct {
	ID string
	// Name — as the texts of the chat call it; a custom address is called by its
	// host.
	Name string
	// Address — the path of a request is added to it. Custom — the person enters
	// it.
	Address string
	Custom  bool
	// Models — the queues tried with the chat, in the order they are asked; the
	// same as in L×Box.
	Models map[Level][]string
	// KeySite, KeyPage and KeySteps — where and how the person gets a key,
	// LimitsPage — where its limits are seen.
	KeySite    string
	KeyPage    string
	KeySteps   []string
	LimitsPage string
}

const (
	ServiceGoogle = "google"
	ServiceCustom = "custom"
)

// ownModelURL — the address of Google. A variable only for a build with
// -ldflags -X that is checked against a stand-in.
var ownModelURL = "https://generativelanguage.googleapis.com/v1beta/openai/"

var ownServices = []OwnService{
	{
		ID: ServiceGoogle, Name: "Google", Address: ownModelURL,
		Models: map[Level][]string{
			LevelMedium: {"gemini-3-flash-preview"},
			LevelLow:    {"gemini-3.5-flash-lite", "gemini-3.1-flash-lite"},
		},
		KeySite: "Google AI Studio", KeyPage: "https://aistudio.google.com/apikey",
		KeySteps: []string{
			"Open Google AI Studio with the button below. You need a Google account.",                  // l10n-key
			"Click Create API key. If it asks for a project, choose Create project, any name will do.", // l10n-key
			"Copy the key (Copy key), come back here and paste it.",                                    // l10n-key
			"Click “Check connection”.",                                                                // l10n-key
		},
		LimitsPage: "https://aistudio.google.com/rate-limit",
	},
	{ID: ServiceCustom, Name: "Custom address" /* l10n-key */, Custom: true},
}

// OwnServices — what the person chooses from.
func OwnServices() []OwnService { return append([]OwnService(nil), ownServices...) }

// OwnServiceOf — the record of a service; an unknown one is Google, the only
// service there was before the choice.
func OwnServiceOf(id string) OwnService {
	for _, s := range ownServices {
		if s.ID == id {
			return s
		}
	}
	return ownServices[0]
}

var addressTails = []string{"/chat/completions", "/models"}

// CleanAddress — an address as it is copied: with spaces around it, a slash or
// the path of a request at the end, without a scheme. "" — not an address of a
// service: a space inside makes it words, and so does a name without a dot when
// neither a scheme nor a port tells that it is a host.
func CleanAddress(raw string) string {
	s := strings.TrimFunc(raw, hiddenRune)
	if s == "" || strings.IndexFunc(s, hiddenRune) >= 0 {
		return ""
	}
	if !strings.Contains(s, "://") {
		host := s
		if i := strings.IndexAny(host, "/?#"); i >= 0 {
			host = host[:i]
		}
		word := !strings.Contains(host, ".")
		if word && !strings.Contains(host, ":") && !isLocalHost(host) {
			return ""
		}
		if word || isLocalHost(host) {
			s = "http://" + s
		} else {
			s = "https://" + s
		}
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil || u.Opaque != "" || u.Hostname() == "" {
		return ""
	}
	scheme, host := strings.ToLower(u.Scheme), strings.ToLower(u.Host)
	switch scheme {
	case "http":
		host = strings.TrimSuffix(host, ":80")
	case "https":
		host = strings.TrimSuffix(host, ":443")
	default:
		return ""
	}
	path := u.EscapedPath()
	for {
		was := path
		path = strings.TrimRight(path, "/")
		for _, t := range addressTails {
			path = strings.TrimSuffix(path, t)
		}
		if path == was {
			break
		}
	}
	return scheme + "://" + strings.TrimSuffix(host, ":") + path
}

// isLocalHost — this computer or the home network: a model there has no TLS.
func isLocalHost(hostPort string) bool {
	host := hostPort
	if h, _, err := net.SplitHostPort(hostPort); err == nil {
		host = h
	}
	host = strings.Trim(strings.ToLower(host), "[]")
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	return host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".lan")
}

// addressOrigin — the scheme, the host and the port of a clean address: a key
// belongs to them.
func addressOrigin(address string) string {
	i := strings.Index(address, "://")
	if i < 0 {
		return ""
	}
	if j := strings.IndexByte(address[i+3:], '/'); j >= 0 {
		return address[:i+3+j]
	}
	return address
}

var modelNameRe = regexp.MustCompile(`^[\w.:/@~+-]{1,120}$`)

// GoodModelName — the chat server takes such names only.
func GoodModelName(name string) bool { return modelNameRe.MatchString(name) }

func cleanModels(m map[Level][]string) map[Level][]string {
	out := map[Level][]string{}
	for _, l := range levelsUp {
		seen := map[string]bool{}
		for _, name := range m[l] {
			if GoodModelName(name) && !seen[name] {
				seen[name] = true
				out[l] = append(out[l], name)
			}
		}
	}
	return out
}

// ─── a saved service ───

// ownModel — a key together with the only address it goes to, and the queues. A
// value is never changed in place: a step on its way holds a copy.
type ownModel struct {
	Service string
	// Address — of a custom one; that of the others is built in.
	Address string
	Key     string
	// Level — with which models to begin; the promo code has a level of its own.
	Level Level
	// On — it answers; false — it is set up, but the promo code answers.
	On bool
	// Models — the queues of the person; nil — those of the service, a new build
	// may bring others.
	Models map[Level][]string
	// Via — "Go through the L×Box server": see serverAsks. The setting belongs to
	// its service.
	Via bool
}

func (o ownModel) service() OwnService { return OwnServiceOf(o.Service) }

func (o ownModel) base() string {
	if s := o.service(); !s.Custom {
		return strings.TrimRight(s.Address, "/")
	}
	return o.Address
}

// name — what the texts call it.
func (o ownModel) name() string {
	if s := o.service(); !s.Custom {
		return s.Name
	}
	return strings.TrimPrefix(strings.TrimPrefix(addressOrigin(o.Address), "https://"), "http://")
}

// place — whom the key is given to: the service, of a custom one the origin of
// the address too.
func (o ownModel) place() string { return placeOf(o.Service, o.Address) }

func placeOf(service, address string) string {
	s := OwnServiceOf(service)
	if !s.Custom {
		return s.ID
	}
	return s.ID + " " + addressOrigin(address)
}

func (o ownModel) models(l Level) []string {
	if o.Models != nil {
		return o.Models[l]
	}
	return o.service().Models[l]
}

// needsKey — a custom address may take no key: a model on this computer, a gateway
// of an own network. The L×Box server asks known services only, and they do.
func (o ownModel) needsKey() bool { return !o.service().Custom || o.serverAsks() }

// ready — there is whom to ask and with what key.
func (o ownModel) ready() bool {
	return (o.Key != "" || !o.needsKey()) && o.base() != "" && len(o.models(LevelLow)) > 0
}

// sameWay — the same address, key and queues: a queue that has gone some way
// may go on.
func (o ownModel) sameWay(x ownModel) bool {
	return o.base() == x.base() && o.Key == x.Key && reflect.DeepEqual(o.Models, x.Models)
}

func (o ownModel) equal(x ownModel) bool { return reflect.DeepEqual(o, x) }

// ─── what is on the disk ───

// googleRecord — the fields own_model and own_draft of a build that knew Google
// only. They hold Google and never another key: that build sends what is there
// to Google.
type googleRecord struct {
	Key   string `json:"key"`
	Level Level  `json:"level"`
	On    bool   `json:"on"`
	// Via — a build that does not know it asks Google by itself.
	Via bool `json:"via_server,omitempty"`
}

// serviceRecord — a service of the field own_services; of Google only the queues
// are here.
type serviceRecord struct {
	Service string             `json:"service"`
	Address string             `json:"address,omitempty"`
	Key     string             `json:"key,omitempty"`
	Level   Level              `json:"level,omitempty"`
	Models  map[Level][]string `json:"models,omitempty"`
	Via     bool               `json:"via_server,omitempty"`
}

type servicesFile struct {
	// Chosen — the place the screen was left at; Connected — the place of the
	// connected model when it is not Google.
	Chosen    string          `json:"chosen,omitempty"`
	Connected string          `json:"connected,omitempty"`
	On        bool            `json:"on,omitempty"`
	List      []serviceRecord `json:"list,omitempty"`
}

type deviceFile struct {
	deviceState
	Google      *googleRecord `json:"own_model,omitempty"`
	GoogleDraft *googleRecord `json:"own_draft,omitempty"`
	Services    *servicesFile `json:"own_services,omitempty"`
}

func (d deviceState) file() deviceFile {
	f, s := deviceFile{deviceState: d}, servicesFile{Chosen: d.OwnChosen}
	put := func(o ownModel, connected bool) {
		if o.Service == ServiceGoogle {
			r := &googleRecord{Key: o.Key, Level: o.Level, On: o.On, Via: o.Via}
			if connected {
				f.Google = r
			} else {
				f.GoogleDraft = r
			}
			if o.Models != nil {
				s.List = append(s.List, serviceRecord{Service: o.Service, Models: o.Models})
			}
			return
		}
		if connected {
			s.Connected, s.On = o.place(), o.On
		}
		s.List = append(s.List, serviceRecord{Service: o.Service, Address: o.Address, Key: o.Key, Level: o.Level, Models: o.Models, Via: o.Via})
	}
	for _, o := range d.OwnKept {
		put(o, false)
	}
	if d.Own != nil {
		put(*d.Own, true)
	}
	if len(s.List) > 0 || s.Chosen != "" && s.Chosen != ServiceGoogle {
		f.Services = &s
	}
	return f
}

func (f deviceFile) state() deviceState {
	d := f.deviceState
	d.Own, d.OwnKept, d.OwnChosen = nil, nil, ""
	s := servicesFile{}
	if f.Services != nil {
		s = *f.Services
	}
	d.OwnChosen = s.Chosen
	var googleModels map[Level][]string
	broken := f.Google != nil && f.Google.Key == ""
	for _, r := range s.List {
		if r.Service == ServiceGoogle {
			googleModels = cleanModels(r.Models)
			continue
		}
		o := ownModel{Service: r.Service, Address: CleanAddress(r.Address), Key: r.Key, Level: validOwnLevel(r.Level), Models: cleanModels(r.Models), Via: r.Via}
		if len(o.Models) == 0 {
			o.Models = nil
		}
		if !o.service().Custom || o.Address == "" {
			continue
		}
		if o.place() == s.Connected && o.ready() && f.Google == nil {
			o.On = s.On
			d.Own = &o
			continue
		}
		d.OwnKept = append(d.OwnKept, o)
	}
	for i, r := range []*googleRecord{f.Google, f.GoogleDraft} {
		if r == nil || i == 0 && broken {
			continue
		}
		o := ownModel{Service: ServiceGoogle, Key: r.Key, Level: validOwnLevel(r.Level), Models: googleModels, Via: r.Via}
		if i == 0 {
			o.On = r.On
			d.Own = &o
		} else if d.Own == nil || d.Own.Service != ServiceGoogle {
			d.OwnKept = append(d.OwnKept, o)
		}
	}
	if broken || s.Connected != "" && d.Own == nil {
		d.OwnOnly = false
	}
	return d
}

// ─── the saved services ───

// savedOwn — the connected model or a saved one of the place; nil — none.
func (d *deviceState) savedOwn(place string) *ownModel {
	if d.Own != nil && d.Own.place() == place {
		return d.Own
	}
	for i := range d.OwnKept {
		if d.OwnKept[i].place() == place {
			o := d.OwnKept[i]
			return &o
		}
	}
	return nil
}

func (d *deviceState) dropOwn(place string) {
	var left []ownModel
	for _, o := range d.OwnKept {
		// An address with neither a key nor a model is remembered only while it is
		// the last one.
		if o.place() != place && (o.Key != "" || !o.service().Custom || o.ready()) {
			left = append(left, o)
		}
	}
	d.OwnKept = left
}

// keepOwn saves a service that is not connected; the last one is the newest.
func (d *deviceState) keepOwn(o ownModel) {
	o.On = false
	d.dropOwn(o.place())
	if o.Key != "" || o.Address != "" || o.Models != nil || o.Level != LevelLow {
		d.OwnKept = append(d.OwnKept, o)
	}
}

// ownKeys — every key of the person by its place in the table of labels. That
// of Google is called as a build that knew only Google calls it.
func (d *deviceState) ownKeys() map[string]string {
	out := map[string]string{}
	put := func(o ownModel) {
		if o.Key == "" {
			return
		}
		if o.Service == ServiceGoogle {
			out[ownKeyHere] = o.Key
		} else {
			out[ownKeyHere+" "+o.place()] = o.Key
		}
	}
	for _, o := range d.OwnKept {
		put(o)
	}
	if d.Own != nil {
		put(*d.Own)
	}
	return out
}

func sortedPlaces(keys map[string]string) []string {
	out := make([]string, 0, len(keys))
	for p := range keys {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// CleanKey — a key is copied with spaces and line breaks.
func CleanKey(raw string) string {
	return strings.Map(func(r rune) rune {
		if hiddenRune(r) {
			return -1
		}
		return r
	}, raw)
}

func hiddenRune(r rune) bool {
	return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
}
