package nettools

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptrace"
	"sort"
	"strings"
	"sync"
	"time"

	"singbox-launcher/api"
	"singbox-launcher/core/services"
)

const (
	// exitsAtOnce — the core runs four checks: a place is left for the person.
	exitsAtOnce = 3
	// exitTimeout — one server.
	exitTimeout = 10 * time.Second
	// notCheckedShown — names in the answer; the summary counts all.
	notCheckedShown = 20

	DefaultExitsLimit = 20
	MaxExitsLimit     = 100
)

// ExitResult — did the site open one way. Empty and nil — not known: the classic
// engine tells only the time.
type ExitResult struct {
	Exit        string `json:"exit,omitempty"`
	Outcome     string `json:"outcome"`
	FailedStage string `json:"failed_stage"`
	Error       string `json:"error"`
	HTTPStatus  *int   `json:"http_status"`
	ElapsedMs   *int64 `json:"elapsed_ms"`
}

// ExitsSummary — the count of servers.
type ExitsSummary struct {
	Total   int `json:"total"`
	Checked int `json:"checked"`
	Opened  int `json:"opened"`
	// Refused — the site has answered, but does not open: see SiteAnswerOf.
	Refused    int `json:"refused"`
	Failed     int `json:"failed"`
	NotChecked int `json:"not_checked"`
}

// ExitsReport — through which servers a site opens.
type ExitsReport struct {
	Outcome    string       `json:"outcome"`
	URL        string       `json:"url"`
	Direction  string       `json:"direction"`
	Complete   bool         `json:"complete"`
	Direct     *ExitResult  `json:"direct"`
	Results    []ExitResult `json:"results"`
	Summary    ExitsSummary `json:"summary"`
	NotChecked []string     `json:"not_checked"`
	Error      string       `json:"error"`
	Advice     string       `json:"advice"`
}

// ErrNoGroup — the core has no such group or server.
var ErrNoGroup = errors.New("no such Direction, group or server in the running core")

// ExitsCheck — what to open and through what. No choice of a group changes.
type ExitsCheck struct {
	URL string // of ParseURL
	// Direction — the group whose servers are tried.
	Direction string
	// Exits — only these servers; nil — those of the group.
	Exits []string
	Limit int // 0 — DefaultExitsLimit
	// SkipDirect — not to open the site past the working VPN: the provider would
	// see its name.
	SkipDirect bool
	// Transport — the core; nil — it is not running: only the direct way is left.
	Transport services.ProxyTransport
	// OnUpdate — the answer so far, after every server. Called one at a time.
	OnUpdate func(ExitsReport)

	direct func(ctx context.Context, link string) ExitResult
}

// Run checks the servers until all are done or ctx ends: then what is ready is
// given. An error — there is nothing to check at all.
func (c ExitsCheck) Run(ctx context.Context) (ExitsReport, error) {
	if c.direct == nil {
		c.direct = OpenDirect
	}
	if c.Limit <= 0 {
		c.Limit = DefaultExitsLimit
	}
	out := ExitsReport{Outcome: OutcomeOK, URL: c.URL, Direction: c.Direction, Results: []ExitResult{}, NotChecked: []string{}}
	if c.Transport == nil {
		direct := c.direct(ctx, c.URL)
		out.Outcome = OutcomeVPNOff
		if stopped(ctx, direct) {
			out.Error = checkStopped
			return out, nil
		}
		out.Direct, out.Complete = &direct, true
		out.Error, out.Advice = "the VPN is off: only the direct way was checked", "Start the VPN and repeat the check."
		return out, nil
	}

	servers, err := c.servers()
	if err != nil {
		return out, err
	}
	out.Summary.Total = len(servers)
	planned, rest := servers, []string(nil)
	if len(planned) > c.Limit {
		planned, rest = servers[:c.Limit], servers[c.Limit:]
	}

	try, atOnce := c.opener()
	if try == nil {
		out.Outcome, out.Error = OutcomeUnsupported, services.ErrConnectionTestUnsupported.Error()
		out.Advice = "Update the core."
		out.setNotChecked(servers)
		return out, nil
	}
	if _, classic := c.Transport.(services.ClashTransport); classic {
		if !strings.HasPrefix(strings.ToLower(c.URL), "https://") {
			out.Outcome, out.Error = OutcomeUnsupported, "in the classic engine the core checks only https addresses"
			out.Advice = "Check an https address or run the core as a service."
			out.setNotChecked(servers)
			return out, nil
		}
		out.Advice = "The classic engine tells only whether the site answers and how fast. An Auto group may change the server by itself for a moment after such a check."
	}

	var mu sync.Mutex
	done := make(map[string]bool, len(planned))
	update := func(tag string, direct bool, r ExitResult) {
		mu.Lock()
		defer mu.Unlock()
		if direct {
			out.Direct = &r
		} else {
			r.Exit = tag
			done[tag] = true
			out.Results = append(out.Results, r)
			sortExits(out.Results)
			out.Summary.Checked++
			switch {
			case r.Opens():
				out.Summary.Opened++
			case r.Outcome == OutcomeOK:
				out.Summary.Refused++
			default:
				out.Summary.Failed++
			}
		}
		if c.OnUpdate != nil {
			c.OnUpdate(out.copy(planned, rest, done))
		}
	}

	type job struct {
		tag    string
		direct bool
	}
	jobs := make(chan job, len(planned)+1)
	if c.SkipDirect {
		out.Direct = &ExitResult{Outcome: OutcomeNotAsked}
	} else {
		jobs <- job{DirectOutbound, true}
	}
	for _, tag := range planned {
		jobs <- job{tag, false}
	}
	close(jobs)
	var wait sync.WaitGroup
	for i := 0; i < atOnce; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for j := range jobs {
				if ctx.Err() != nil {
					return
				}
				r, ok := try(ctx, j.tag)
				if ok && !stopped(ctx, r) {
					update(j.tag, j.direct, r)
				}
			}
		}()
	}
	wait.Wait()
	final := out.copy(planned, rest, done)
	if len(c.Exits) > 0 {
		for _, r := range final.Results {
			if strings.HasPrefix(r.Error, unknownOutbound) || r.Error == ErrClashOutbound.Error() {
				return final, fmt.Errorf("%w: %s", ErrNoGroup, r.Exit)
			}
		}
	}
	final.Complete = len(done) == len(planned) && out.Direct != nil
	if !final.Complete {
		final.Error = checkStopped
	}
	return final, nil
}

const checkStopped = "the check was stopped before the end"

// stopped — the check was broken off: that says nothing about the site.
func stopped(ctx context.Context, r ExitResult) bool {
	return ctx.Err() != nil && r.Outcome != OutcomeOK
}

// unknownOutbound — the core about a tag it does not have.
const unknownOutbound = "outbound or endpoint not found"

// DirectOutbound — the way without the VPN in every config of the launcher.
const DirectOutbound = "direct-out"

func (r *ExitsReport) setNotChecked(tags []string) {
	r.Summary.NotChecked = len(tags)
	if len(tags) > notCheckedShown {
		tags = tags[:notCheckedShown]
	}
	r.NotChecked = append([]string{}, tags...)
}

// copy — the answer at this moment, not shared with the workers.
func (r ExitsReport) copy(planned, rest []string, done map[string]bool) ExitsReport {
	r.Results = append([]ExitResult{}, r.Results...)
	if r.Direct != nil {
		direct := *r.Direct
		r.Direct = &direct
	}
	var left []string
	for _, tag := range planned {
		if !done[tag] {
			left = append(left, tag)
		}
	}
	r.setNotChecked(append(left, rest...))
	return r
}

// sortExits — those that opened first, then those the site refused, the fast ones
// first.
func sortExits(list []ExitResult) {
	ms := func(r ExitResult) int64 {
		if r.ElapsedMs == nil {
			return 1 << 40
		}
		return *r.ElapsedMs
	}
	place := func(r ExitResult) int {
		switch {
		case r.Opens():
			return 0
		case r.Outcome == OutcomeOK:
			return 1
		}
		return 2
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if place(a) != place(b) {
			return place(a) < place(b)
		}
		return ms(a) < ms(b)
	})
}

// noServers — members of a group that are not servers.
var noServers = map[string]bool{"direct": true, "block": true, "reject": true, "dns": true, "compatible": true, "pass": true}

// servers — what to try, in order: the server in use, then by the known delay,
// then the rest.
func (c ExitsCheck) servers() ([]string, error) {
	if len(c.Exits) > 0 {
		var out []string
		for _, tag := range c.Exits {
			if tag = strings.TrimSpace(tag); tag != "" && !contains(out, tag) {
				out = append(out, tag)
			}
		}
		if len(out) == 0 {
			return nil, ErrNoGroup
		}
		return out, nil
	}
	lookup := services.GroupLookup(c.Transport)
	var rows []api.ProxyInfo
	inUse := ""
	seen := map[string]bool{}
	var walk func(group string, chosen bool) error
	walk = func(group string, chosen bool) error {
		if seen[group] {
			return nil
		}
		seen[group] = true
		members, now, err := lookup(group)
		if err != nil {
			return err
		}
		for _, m := range members {
			t := strings.ToLower(strings.TrimSpace(m.ClashType))
			switch {
			case noServers[t] || m.Name == DirectOutbound:
			case m.Now != "" || groupTypes[t]:
				// A nested group that does not answer does not spoil the rest.
				_ = walk(m.Name, chosen && m.Name == now)
			case !seen[m.Name]:
				seen[m.Name] = true
				rows = append(rows, m)
			}
			if chosen && m.Name == now && inUse == "" {
				inUse = now
			}
		}
		return nil
	}
	if err := walk(c.Direction, true); err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrNoGroup, c.Direction, err)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if (a.Name == inUse) != (b.Name == inUse) {
			return a.Name == inUse
		}
		if (a.Delay > 0) != (b.Delay > 0) {
			return a.Delay > 0
		}
		return a.Delay > 0 && a.Delay < b.Delay
	})
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Name)
	}
	return out, nil
}

// opener — how to open a site through a server and how many at once; nil — this
// core cannot. false of the opener — the check did not take place.
func (c ExitsCheck) opener() (func(ctx context.Context, tag string) (ExitResult, bool), int) {
	switch t := c.Transport.(type) {
	case services.ClashTransport:
		return func(ctx context.Context, tag string) (ExitResult, bool) { return openByDelay(ctx, t, tag, c.URL) }, 1
	case services.ConnectionProbeSource:
		return func(ctx context.Context, tag string) (ExitResult, bool) { return openByProbe(ctx, t, tag, c.URL) }, exitsAtOnce
	}
	return nil, 0
}

func openByProbe(ctx context.Context, src services.ConnectionProbeSource, tag, link string) (ExitResult, bool) {
	for {
		stages, res, err := runProbe(ctx, src, services.ConnectionProbe{URL: link, Tag: tag, Timeout: exitTimeout})
		if ctx.Err() != nil {
			return ExitResult{}, false
		}
		if err == nil && res.Error == coreBusy {
			// Somebody else is checking too: wait for a place.
			select {
			case <-ctx.Done():
				return ExitResult{}, false
			case <-time.After(500 * time.Millisecond):
			}
			continue
		}
		if err != nil {
			return ExitResult{Outcome: outcomeOf(ctx, err), Error: err.Error()}, true
		}
		out := ExitResult{Outcome: OutcomeOK}
		if ms := res.Elapsed.Milliseconds(); ms > 0 {
			out.ElapsedMs = &ms
		}
		if res.Status > 0 {
			status := res.Status
			out.HTTPStatus = &status
			return out, true
		}
		out.Outcome, out.Error = OutcomeFailed, res.Error
		if res.RootCause != 0 {
			out.Error = stages.byID[res.RootCause].Error
			out.FailedStage, _ = FailedStage(stages.byID, res.RootCause)
		}
		if res.NoAnswer {
			out.Error, out.FailedStage = NoSiteAnswer, StageHTTP
		}
		if out.Error == "timeout" {
			out.Outcome = OutcomeTimeout
		}
		return out, true
	}
}

// openByDelay — the classic engine. The usual ping afterwards gives the server
// its own delay back: the core writes the measurement of a foreign address there.
func openByDelay(ctx context.Context, t services.ClashTransport, tag, link string) (ExitResult, bool) {
	ClashDelayMu.Lock()
	defer ClashDelayMu.Unlock()
	if ctx.Err() != nil {
		return ExitResult{}, false
	}
	ms, err := ClashDelay(ctx, t, tag, link)
	if tag != DirectOutbound {
		_, _ = t.Delay(tag) // only for the sake of the record in the core
	}
	switch {
	case ctx.Err() != nil:
		return ExitResult{}, false
	case errors.Is(err, ErrClashTimeout):
		return ExitResult{Outcome: OutcomeTimeout, Error: err.Error()}, true
	case err != nil:
		return ExitResult{Outcome: OutcomeFailed, Error: err.Error()}, true
	}
	return ExitResult{Outcome: OutcomeOK, ElapsedMs: &ms}, true
}

// OpenDirect opens a site by this program itself, with the step it broke at.
func OpenDirect(ctx context.Context, link string) ExitResult {
	return openDirect(ctx, link, &tls.Config{MinVersion: tls.VersionTLS12})
}

func openDirect(ctx context.Context, link string, secure *tls.Config) ExitResult {
	ctx, cancel := context.WithTimeout(ctx, exitTimeout)
	defer cancel()
	var mu sync.Mutex
	stage := StageDNS
	at := func(s string) {
		mu.Lock()
		defer mu.Unlock()
		stage = s
	}
	trace := &httptrace.ClientTrace{
		ConnectStart:      func(string, string) { at(StageConnect) },
		TLSHandshakeStart: func() { at(StageTLS) },
		GotConn:           func(httptrace.GotConnInfo) { at(StageHTTP) },
	}
	request, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodGet, link, nil)
	if err != nil {
		return ExitResult{Outcome: OutcomeFailed, Error: err.Error()}
	}
	client := &http.Client{
		Transport: &http.Transport{
			Proxy: nil, DisableKeepAlives: true, ForceAttemptHTTP2: true, TLSClientConfig: secure,
			DialContext: (&net.Dialer{}).DialContext,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	began := time.Now()
	response, err := client.Do(request)
	ms := time.Since(began).Milliseconds()
	if err != nil {
		mu.Lock()
		defer mu.Unlock()
		return ExitResult{Outcome: outcomeOf(ctx, err), FailedStage: stage, Error: bareErr(err).Error(), ElapsedMs: &ms}
	}
	_ = response.Body.Close()
	return ExitResult{Outcome: OutcomeOK, HTTPStatus: &response.StatusCode, ElapsedMs: &ms}
}
