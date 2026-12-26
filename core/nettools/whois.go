package nettools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"
)

// Where the answer about the owner came from.
const (
	WhoisRDAP  = "rdap"
	WhoisPlain = "whois"
)

const (
	whoisTimeout = 20 * time.Second
	whoisStep    = 8 * time.Second // one server
	whoisLimit   = 1 << 20
	// bootstrapAge — the list of registries changes a few times a month.
	bootstrapAge = 24 * time.Hour
)

// WhoisReport — who owns a domain or an address; nil — the registry does not say.
// Fields of the other kind are absent.
type WhoisReport struct {
	Outcome string `json:"outcome"`
	Kind    string `json:"kind"`
	Target  string `json:"target"`
	Source  string `json:"source"`
	// Server — the registry that was asked.
	Server string  `json:"server"`
	Owner  *string `json:"owner"`

	*WhoisDomain
	*WhoisNetwork

	Error string `json:"error"`
}

// WhoisDomain — a domain in its registry. Registered nil — not known.
type WhoisDomain struct {
	Registered  *bool    `json:"registered"`
	Registrar   *string  `json:"registrar"`
	Created     *string  `json:"created"`
	Updated     *string  `json:"updated"`
	Expires     *string  `json:"expires"`
	NameServers []string `json:"name_servers"`
	Status      []string `json:"status"`
}

// WhoisNetwork — the network of an address.
type WhoisNetwork struct {
	Network *string `json:"network"`
	Range   *string `json:"range"`
	Country *string `json:"country"`
}

// Whois asks the registries. The zero value works with the real ones.
type Whois struct {
	bootstrap string // the folder with dns.json, ipv4.json, ipv6.json
	root      string // the WHOIS server that knows the others
	port      string
	client    *http.Client
}

var errNoRDAP = errors.New("the registry has no RDAP")

// Run asks by RDAP, and by WHOIS where there is no RDAP or it does not answer.
func (w Whois) Run(ctx context.Context, target Target) WhoisReport {
	if w.bootstrap == "" {
		w.bootstrap = "https://data.iana.org/rdap/"
	}
	if w.root == "" {
		w.root = "whois.iana.org"
	}
	if w.port == "" {
		w.port = "43"
	}
	if w.client == nil {
		transport := &http.Transport{Proxy: nil, ForceAttemptHTTP2: true}
		defer transport.CloseIdleConnections()
		w.client = &http.Client{Transport: transport}
	}
	ctx, cancel := context.WithTimeout(ctx, whoisTimeout)
	defer cancel()

	out := WhoisReport{Outcome: OutcomeOK, Kind: target.Kind(), Target: target.String()}
	if target.Kind() == KindDomain {
		// Only a domain itself is registered: what is before it belongs to its owner.
		if name, err := publicsuffix.EffectiveTLDPlusOne(target.Name); err == nil {
			out.Target = name
		}
		out.WhoisDomain = &WhoisDomain{NameServers: []string{}, Status: []string{}}
	} else {
		out.WhoisNetwork = &WhoisNetwork{}
		if ip := target.IP; isPrivate(ip) || isStub(ip) || isFakeIP(ip) || ip.IsMulticast() {
			out.Outcome, out.Error = OutcomeFailed, "this address is for internal use: it has no owner on the internet"
			return out
		}
	}
	rdapErr := w.rdap(ctx, &out)
	if rdapErr == nil {
		return out
	}
	if err := w.plain(ctx, &out); err != nil {
		out.Outcome, out.Error = outcomeOf(ctx, err), err.Error()
		if rdapErr != errNoRDAP {
			out.Error = "RDAP: " + rdapErr.Error() + "; WHOIS: " + err.Error()
		}
	}
	return out
}

// ─── RDAP ───

var bootstraps = struct {
	sync.Mutex
	lists map[string]bootstrapList
}{lists: map[string]bootstrapList{}}

type bootstrapList struct {
	at       time.Time
	services [][][]string // [[zones or networks], [servers]]
}

func (w Whois) registries(ctx context.Context, file string) ([][][]string, error) {
	link := w.bootstrap + file
	bootstraps.Lock()
	list, ok := bootstraps.lists[link]
	bootstraps.Unlock()
	if ok && time.Since(list.at) < bootstrapAge {
		return list.services, nil
	}
	var doc struct {
		Services [][][]string `json:"services"`
	}
	if _, err := w.getJSON(ctx, link, &doc); err != nil {
		return nil, fmt.Errorf("the list of registries: %w", err)
	}
	bootstraps.Lock()
	defer bootstraps.Unlock()
	bootstraps.lists[link] = bootstrapList{time.Now(), doc.Services}
	return doc.Services, nil
}

func (w Whois) getJSON(ctx context.Context, link string, to any) (status int, err error) {
	ctx, cancel := context.WithTimeout(ctx, whoisStep)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return 0, err
	}
	request.Header.Set("Accept", "application/rdap+json, application/json")
	response, err := w.client.Do(request)
	if err != nil {
		return 0, bareErr(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return response.StatusCode, fmt.Errorf("%s answered HTTP %d", request.URL.Host, response.StatusCode)
	}
	return response.StatusCode, json.NewDecoder(io.LimitReader(response.Body, whoisLimit)).Decode(to)
}

// rdapServer — the server of the zone or of the narrowest network.
func rdapServer(services [][][]string, out WhoisReport, ip netip.Addr) string {
	best, bits := "", -1
	zone := out.Target[strings.LastIndexByte(out.Target, '.')+1:]
	for _, s := range services {
		if len(s) < 2 || len(s[1]) == 0 {
			continue
		}
		server := s[1][0]
		for _, link := range s[1] {
			if strings.HasPrefix(link, "https://") {
				server = link
				break
			}
		}
		for _, key := range s[0] {
			if out.Kind == KindDomain {
				if strings.EqualFold(key, zone) {
					return server
				}
				continue
			}
			if p, err := netip.ParsePrefix(key); err == nil && p.Contains(ip) && p.Bits() > bits {
				best, bits = server, p.Bits()
			}
		}
	}
	return best
}

type rdapEntity struct {
	Roles    []string     `json:"roles"`
	Handle   string       `json:"handle"`
	VCard    []any        `json:"vcardArray"`
	Entities []rdapEntity `json:"entities"`
}

// name — the organization or the person of a card (RFC 7095): every line is
// [property, parameters, type, value].
func (e rdapEntity) name() string {
	if len(e.VCard) < 2 {
		return ""
	}
	lines, _ := e.VCard[1].([]any)
	found := map[string]string{}
	for _, l := range lines {
		line, _ := l.([]any)
		if len(line) < 4 {
			continue
		}
		property, _ := line[0].(string)
		if value, _ := line[3].(string); value != "" && found[property] == "" {
			found[property] = strings.TrimSpace(value)
		}
	}
	if found["org"] != "" {
		return found["org"]
	}
	return found["fn"]
}

func entityWith(list []rdapEntity, role string) string {
	for _, e := range list {
		for _, r := range e.Roles {
			if r == role {
				if name := e.name(); name != "" {
					return name
				}
			}
		}
	}
	return ""
}

func (w Whois) rdap(ctx context.Context, out *WhoisReport) error {
	file, object := "dns.json", "domain/"
	var ip netip.Addr
	if out.Kind == KindIP {
		ip, _ = netip.ParseAddr(out.Target)
		if file, object = "ipv4.json", "ip/"; ip.Is6() {
			file = "ipv6.json"
		}
	}
	services, err := w.registries(ctx, file)
	if err != nil {
		return err
	}
	server := rdapServer(services, *out, ip)
	if server == "" {
		return errNoRDAP
	}
	u, err := url.Parse(server)
	if err != nil {
		return err
	}
	var doc struct {
		Status   []string     `json:"status"`
		Entities []rdapEntity `json:"entities"`
		Events   []struct {
			Action string `json:"eventAction"`
			Date   string `json:"eventDate"`
		} `json:"events"`
		NameServers []struct {
			Name string `json:"ldhName"`
		} `json:"nameservers"`

		Name    string `json:"name"`
		Start   string `json:"startAddress"`
		End     string `json:"endAddress"`
		Country string `json:"country"`
	}
	status, err := w.getJSON(ctx, strings.TrimSuffix(server, "/")+"/"+object+url.PathEscape(out.Target), &doc)
	if err != nil {
		if status != http.StatusNotFound || out.Kind != KindDomain {
			return err
		}
		out.Source, out.Server = WhoisRDAP, u.Host
		no := false
		out.Registered = &no
		return nil
	}
	out.Source, out.Server = WhoisRDAP, u.Host
	owner := entityWith(doc.Entities, "registrant")
	if out.Kind == KindIP {
		if owner == "" {
			owner = entityWith(doc.Entities, "administrative")
		}
		out.Network, out.Country = text(doc.Name), text(strings.ToUpper(doc.Country))
		if doc.Start != "" && doc.End != "" {
			r := doc.Start + " - " + doc.End
			out.Range = &r
		}
		out.Owner = text(owner)
		return nil
	}
	yes := true
	out.Registered, out.Owner, out.Registrar = &yes, text(owner), text(entityWith(doc.Entities, "registrar"))
	out.Status = append(out.Status, doc.Status...)
	for _, s := range doc.NameServers {
		out.NameServers = append(out.NameServers, strings.ToLower(strings.TrimSuffix(s.Name, ".")))
	}
	for _, e := range doc.Events {
		switch e.Action {
		case "registration":
			out.Created = day(e.Date)
		case "expiration":
			out.Expires = day(e.Date)
		case "last changed":
			out.Updated = day(e.Date)
		}
	}
	return nil
}

func text(s string) *string {
	s = strings.TrimSpace(s)
	switch strings.ToLower(s) {
	case "", "redacted for privacy", "redacted", "data redacted", "not disclosed":
		return nil
	}
	return &s
}

// day — the date of a registry without the time; an unknown form as it is.
func day(s string) *string {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02", "2006.01.02", "02-Jan-2006", "20060102"} {
		if len(s) < len(layout) && layout != time.RFC3339 {
			continue
		}
		cut := s
		if layout != time.RFC3339 {
			cut = s[:len(layout)]
		}
		if t, err := time.Parse(layout, cut); err == nil {
			d := t.Format("2006-01-02")
			return &d
		}
	}
	return text(s)
}

// ─── WHOIS ───

// plain asks by the old protocol: the root server names the one of the registry.
func (w Whois) plain(ctx context.Context, out *WhoisReport) error {
	query := out.Target
	if out.Kind == KindDomain {
		query = out.Target[strings.LastIndexByte(out.Target, '.')+1:]
	}
	first, err := w.ask(ctx, w.root, query)
	if err != nil {
		return err
	}
	server := first.first("refer", "whois")
	if server == "" {
		return errors.New("the registry of this zone has neither RDAP nor WHOIS")
	}
	server = strings.TrimPrefix(strings.TrimPrefix(server, "whois://"), "rwhois://")
	query = out.Target
	if server == "whois.denic.de" { // a bare name gets only its status there
		query = "-T dn,ace " + query
	}
	answer, err := w.ask(ctx, server, query)
	if err != nil {
		return err
	}
	out.Source, out.Server = WhoisPlain, server
	if h, _, err := net.SplitHostPort(server); err == nil {
		out.Server = h
	}
	if out.Kind == KindIP {
		out.Owner = text(answer.first("org-name", "orgname", "organization", "owner", "descr"))
		out.Network = text(answer.first("netname", "network name"))
		out.Range = text(answer.first("inetnum", "inet6num", "netrange", "cidr"))
		out.Country = text(strings.ToUpper(answer.first("country")))
		if out.Owner == nil && out.Network == nil && out.Range == nil {
			return fmt.Errorf("%s gave no network for the address", out.Server)
		}
		return nil
	}
	created := answer.first("created", "creation date", "registered", "registered on", "registration time", "domain registration date")
	registrar := answer.first("registrar", "sponsoring registrar", "registrar name")
	out.NameServers = append(out.NameServers, answer.servers()...)
	registered := created != "" || registrar != "" || len(out.NameServers) > 0 ||
		strings.EqualFold(answer.first("domain", "domain name"), out.Target) && !answer.saysFree()
	if !registered && !answer.saysFree() {
		return fmt.Errorf("%s gave an answer without the data of a domain", out.Server)
	}
	out.Registered = &registered
	if !registered {
		return nil
	}
	out.Owner = text(answer.first("registrant organization", "registrant name", "registrant", "org", "person", "holder", "owner"))
	out.Registrar, out.Created = text(registrar), day(created)
	out.Updated = day(answer.first("updated date", "last updated", "last-update", "changed", "modified", "last modified"))
	out.Expires = day(answer.first("registry expiry date", "paid-till", "expiry date", "expiration date", "expires", "expires on", "expire date", "renewal date"))
	for _, key := range []string{"state", "status", "domain status"} {
		for _, v := range answer.all[key] {
			// "clientTransferProhibited https://icann.org/epp#…", "REGISTERED, DELEGATED"
			for _, s := range strings.Split(v, ",") {
				if f := strings.Fields(s); len(f) > 0 {
					out.Status = append(out.Status, f[0])
				}
			}
		}
	}
	return nil
}

type whoisAnswer struct {
	raw string
	all map[string][]string // names in small letters
}

func (a whoisAnswer) first(names ...string) string {
	for _, n := range names {
		for _, v := range a.all[n] {
			if v != "" {
				return v
			}
		}
	}
	return ""
}

func (a whoisAnswer) servers() []string {
	out := []string{}
	for _, key := range []string{"nserver", "name server", "nameserver", "name servers"} {
		for _, v := range a.all[key] {
			if f := strings.Fields(v); len(f) > 0 {
				if name := strings.ToLower(strings.TrimRight(f[0], ".,")); !contains(out, name) {
					out = append(out, name)
				}
			}
		}
	}
	return out
}

// saysFree — the ways registries say there is no such domain.
func (a whoisAnswer) saysFree() bool {
	low := strings.ToLower(a.raw)
	for _, s := range []string{"no match", "not found", "no entries found", "no data found", "no object found", "nothing found", "is available", "status: free", "status: available", "not registered", "not been registered"} {
		if strings.Contains(low, s) {
			return true
		}
	}
	return false
}

func (w Whois) ask(ctx context.Context, server, query string) (whoisAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, whoisStep)
	defer cancel()
	address := server
	if _, _, err := net.SplitHostPort(server); err != nil {
		address = net.JoinHostPort(server, w.port)
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return whoisAnswer{}, err
	}
	defer guard(ctx, conn)()
	if _, err := io.WriteString(conn, query+"\r\n"); err != nil {
		return whoisAnswer{}, ctxErr(ctx, err)
	}
	raw, err := io.ReadAll(io.LimitReader(conn, whoisLimit))
	if err != nil && len(raw) == 0 {
		return whoisAnswer{}, ctxErr(ctx, err)
	}
	out := whoisAnswer{raw: string(raw), all: map[string][]string{}}
	for _, line := range strings.Split(out.raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '%' || line[0] == '#' {
			continue
		}
		i := strings.IndexByte(line, ':')
		if i <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(strings.Trim(line[:i], ".")))
		out.all[key] = append(out.all[key], strings.TrimSpace(line[i+1:]))
	}
	return out, nil
}
