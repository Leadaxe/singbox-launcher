package nettools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Why a rule set was not looked into.
const (
	ReasonNotDownloaded = "not_downloaded"
	ReasonUnreadable    = "unreadable"
)

// RuleSetRule — a routing rule a rule set belongs to.
type RuleSetRule struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	// Action — route, reject and so on; "dns" — only DNS uses the set.
	Action string `json:"action"`
	// Direction — nil: the rule sends nowhere.
	Direction *string `json:"direction"`
}

// RuleSetMatch — a rule set with the target in it.
type RuleSetMatch struct {
	RuleSet   string  `json:"rule_set"`
	UpdatedAt *string `json:"updated_at"`
	// MatchedBy — domain or ip; IP — the address then.
	MatchedBy string  `json:"matched_by"`
	IP        *string `json:"ip"`
	// Conditional — the address fits, but the set also asks for a port, a
	// protocol or an app: the address alone does not decide.
	Conditional bool          `json:"conditional"`
	Rules       []RuleSetRule `json:"rules"`
}

// RuleSetSkipped — a rule set that was not looked into.
type RuleSetSkipped struct {
	RuleSet string        `json:"rule_set"`
	Reason  string        `json:"reason"`
	Rules   []RuleSetRule `json:"rules"`
}

// RuleSetAnswer — in which rule sets an address is.
type RuleSetAnswer struct {
	Outcome    string           `json:"outcome"`
	Target     string           `json:"target"`
	Kind       string           `json:"kind"`
	Matches    []RuleSetMatch   `json:"matches"`
	Checked    int              `json:"checked"`
	NotChecked []RuleSetSkipped `json:"not_checked"`
	// DNSError — DNS did not answer: only the domain was looked for.
	DNSError string `json:"dns_error"`
	Error    string `json:"error"`
}

// RuleSetSource — one rule set of the settings.
type RuleSetSource struct {
	Name  string
	Rules []RuleSetRule
	// Updated — when the copy was downloaded; zero — unknown or no copy.
	Updated time.Time
	// Missing — there is no copy on this computer.
	Missing bool
	// Match looks into the set. ips — the addresses of the domain, or the target
	// itself without a name.
	Match func(ctx context.Context, name string, ips []netip.Addr) (RuleSetHit, error)
}

// RuleSetsTimeout — a whole search.
const RuleSetsTimeout = time.Minute

// ruleSetsAtOnce — sets read at the same time: each is a run of the core.
const ruleSetsAtOnce = 4

// Resolver — the addresses of a name.
type Resolver = func(ctx context.Context, name string) ([]netip.Addr, error)

// FindRuleSets looks for the target in the sets. resolve — the addresses of a
// domain: a set of networks knows no names. They are asked only when a
// set with networks does not hold the name itself.
func FindRuleSets(ctx context.Context, target Target, sets []RuleSetSource, resolve Resolver) RuleSetAnswer {
	out := RuleSetAnswer{
		Outcome: OutcomeOK, Target: target.String(), Kind: target.Kind(),
		Matches: []RuleSetMatch{}, NotChecked: []RuleSetSkipped{},
	}
	var results []ruleSetFound
	if target.Kind() == KindDomain {
		results = searchRuleSets(ctx, target.Name, nil, sets)
		again := make([]RuleSetSource, len(sets))
		some := false
		for i, r := range results {
			again[i].Missing = r.err != nil || r.hit.By != "" || !r.hit.Networks
			if !again[i].Missing {
				again[i], some = sets[i], true
			}
		}
		if some && ctx.Err() == nil {
			ips, err := resolve(ctx, target.Name)
			if err != nil {
				out.DNSError = err.Error()
			} else {
				for i, r := range searchRuleSets(ctx, target.Name, ips, again) {
					if !again[i].Missing {
						results[i] = r
					}
				}
			}
		}
	} else {
		results = searchRuleSets(ctx, "", []netip.Addr{target.IP}, sets)
	}

	for i, set := range sets {
		switch r := results[i]; {
		case set.Missing:
			out.NotChecked = append(out.NotChecked, RuleSetSkipped{set.Name, ReasonNotDownloaded, set.Rules})
		case r.err != nil:
			out.NotChecked = append(out.NotChecked, RuleSetSkipped{set.Name, ReasonUnreadable, set.Rules})
		default:
			out.Checked++
			if r.hit.By == "" {
				continue
			}
			m := RuleSetMatch{RuleSet: set.Name, MatchedBy: r.hit.By, Conditional: r.hit.Conditional, Rules: set.Rules}
			if r.hit.By == KindIP {
				ip := r.hit.IP.String()
				m.IP = &ip
			}
			if !set.Updated.IsZero() {
				at := set.Updated.UTC().Format(time.RFC3339)
				m.UpdatedAt = &at
			}
			out.Matches = append(out.Matches, m)
		}
	}
	if err := ctx.Err(); err != nil {
		out.Outcome, out.Error = outcomeOf(ctx, err), "the check was not finished: "+err.Error()
	}
	return out
}

type ruleSetFound struct {
	hit RuleSetHit
	err error
}

// searchRuleSets — one answer per set, in their order.
func searchRuleSets(ctx context.Context, name string, ips []netip.Addr, sets []RuleSetSource) []ruleSetFound {
	results := make([]ruleSetFound, len(sets))
	var wait sync.WaitGroup
	places := make(chan struct{}, ruleSetsAtOnce)
	for i := range sets {
		if sets[i].Missing {
			continue
		}
		wait.Add(1)
		go func(i int) {
			defer wait.Done()
			places <- struct{}{}
			defer func() { <-places }()
			if ctx.Err() != nil {
				results[i].err = ctx.Err()
				return
			}
			results[i].hit, results[i].err = sets[i].Match(ctx, name, ips)
		}(i)
	}
	wait.Wait()
	return results
}

// RuleSetHit — how a set matched; By empty — it did not.
type RuleSetHit struct {
	By          string
	IP          netip.Addr
	Conditional bool
	// Networks — the set has networks too: an address may be in it.
	Networks bool
}

// MatchRuleSetJSON looks into a rule set in the source format of sing-box. The
// rules are read one by one: a set may hold hundreds of thousands of names.
func MatchRuleSetJSON(r io.Reader, name string, ips []netip.Addr) (RuleSetHit, error) {
	dec := json.NewDecoder(r)
	best := newBest(name, ips)
	if _, err := dec.Token(); err != nil {
		return RuleSetHit{}, err
	}
	seen := false
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return RuleSetHit{}, err
		}
		if key != "rules" {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return RuleSetHit{}, err
			}
			continue
		}
		seen = true
		if _, err := dec.Token(); err != nil {
			return RuleSetHit{}, err
		}
		for dec.More() {
			var rule map[string]json.RawMessage
			if err := dec.Decode(&rule); err != nil {
				return RuleSetHit{}, err
			}
			if err := best.take(rule); err != nil {
				return RuleSetHit{}, err
			}
		}
		if _, err := dec.Token(); err != nil {
			return RuleSetHit{}, err
		}
	}
	if !seen {
		return RuleSetHit{}, fmt.Errorf("no rules in the rule set")
	}
	return best.hit(), nil
}

// MatchRuleSetRules — the same for the rules kept inside the settings.
func MatchRuleSetRules(rules any, name string, ips []netip.Addr) (RuleSetHit, error) {
	raw, err := json.Marshal(map[string]any{"rules": rules})
	if err != nil {
		return RuleSetHit{}, err
	}
	return MatchRuleSetJSON(strings.NewReader(string(raw)), name, ips)
}

// matchState — what a rule says of an address alone. The order matters: OR takes
// the biggest.
type matchState int

const (
	matchNo      matchState = iota
	matchForeign            // the rule names no addresses at all, only other conditions
	matchMaybe              // the address fits, other conditions are left
	matchYes
)

// bestMatch — the best answer over the rules: by the name and by each address.
type bestMatch struct {
	name   string
	ips    []netip.Addr
	byName matchState
	byIP   []matchState
	nets   bool
}

func newBest(name string, ips []netip.Addr) *bestMatch {
	return &bestMatch{name: name, ips: ips, byIP: make([]matchState, len(ips))}
}

func (b *bestMatch) take(rule map[string]json.RawMessage) error {
	b.nets = b.nets || hasNetworks(rule)
	probes := make([]probe, 0, len(b.ips)+1)
	if b.name != "" {
		probes = append(probes, probe{name: b.name})
	}
	for _, ip := range b.ips {
		probes = append(probes, probe{name: b.name, ip: ip})
	}
	states, err := evalRule(rule, probes)
	if err != nil {
		return err
	}
	if b.name != "" {
		b.byName = bigger(b.byName, states[0])
		states = states[1:]
	}
	for i, s := range states {
		b.byIP[i] = bigger(b.byIP[i], s)
	}
	return nil
}

// hit — the name first; an address counts when it says more than the name.
func (b *bestMatch) hit() RuleSetHit {
	out, state := RuleSetHit{}, matchNo
	if b.byName >= matchMaybe {
		out, state = RuleSetHit{By: KindDomain, Conditional: b.byName == matchMaybe}, b.byName
	}
	for i, s := range b.byIP {
		if s >= matchMaybe && s > state {
			out, state = RuleSetHit{By: KindIP, IP: b.ips[i], Conditional: s == matchMaybe}, s
		}
	}
	out.Networks = b.nets
	return out
}

// hasNetworks — the rule or a part of a logical one asks for a network.
func hasNetworks(rule map[string]json.RawMessage) bool {
	_, ok := rule["ip_cidr"]
	return ok || bytes.Contains(rule["rules"], []byte(`"ip_cidr"`))
}

func bigger(a, b matchState) matchState {
	if a > b {
		return a
	}
	return b
}

// probe — what is looked for: the name, the address or both.
type probe struct {
	name string
	ip   netip.Addr
}

// evalRule — the answers of one rule, one per probe. The groups are those of
// sing-box: names and networks of the destination are alternatives, every other
// condition must hold too.
func evalRule(rule map[string]json.RawMessage, probes []probe) ([]matchState, error) {
	out := make([]matchState, len(probes))
	var invert bool
	if raw, ok := rule["invert"]; ok {
		if err := json.Unmarshal(raw, &invert); err != nil {
			return nil, fmt.Errorf("invert: %w", err)
		}
	}
	var kind string
	if raw, ok := rule["type"]; ok {
		_ = json.Unmarshal(raw, &kind) // absent or odd — a usual rule
	}
	var err error
	if kind == "logical" {
		err = evalLogical(rule, probes, out)
	} else {
		err = evalDefault(rule, probes, out)
	}
	if err != nil {
		return nil, err
	}
	if invert {
		for i, s := range out {
			switch s {
			case matchNo:
				out[i] = matchYes
			case matchYes:
				out[i] = matchNo
			}
		}
	}
	return out, nil
}

func evalLogical(rule map[string]json.RawMessage, probes []probe, out []matchState) error {
	var mode string
	if err := json.Unmarshal(rule["mode"], &mode); err != nil {
		return fmt.Errorf("mode: %w", err)
	}
	var parts []map[string]json.RawMessage
	if err := json.Unmarshal(rule["rules"], &parts); err != nil {
		return fmt.Errorf("rules: %w", err)
	}
	states := make([][]matchState, 0, len(parts))
	for _, part := range parts {
		s, err := evalRule(part, probes)
		if err != nil {
			return err
		}
		states = append(states, s)
	}
	for i := range out {
		no, foreign, yes := 0, 0, 0
		for _, s := range states {
			switch s[i] {
			case matchNo:
				no++
			case matchForeign:
				foreign++
			case matchYes:
				yes++
			}
			out[i] = bigger(out[i], s[i])
		}
		if mode != "and" {
			continue
		}
		switch len(states) {
		case 0:
			out[i] = matchNo
		case yes:
			out[i] = matchYes
		case foreign:
			out[i] = matchForeign
		default:
			out[i] = matchMaybe
			if no > 0 {
				out[i] = matchNo
			}
		}
	}
	return nil
}

// notConditions — the keys of a rule that ask for nothing.
var notConditions = map[string]bool{"type": true, "invert": true}

func evalDefault(rule map[string]json.RawMessage, probes []probe, out []matchState) error {
	addresses, others := false, false
	fit := make([]bool, len(probes))
	for key, raw := range rule {
		match, ok := addressItems[key]
		if !ok {
			others = others || !notConditions[key]
			continue
		}
		addresses = true
		values, err := listOf(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		for _, v := range values {
			for i, p := range probes {
				if !fit[i] && match(v, p) {
					fit[i] = true
				}
			}
		}
	}
	for i := range out {
		switch {
		case !addresses && !others:
			out[i] = matchNo
		case !addresses:
			out[i] = matchForeign
		case !fit[i]:
			out[i] = matchNo
		case others:
			out[i] = matchMaybe
		default:
			out[i] = matchYes
		}
	}
	return nil
}

// listOf — a value of sing-box: one string or a list of them.
func listOf(raw json.RawMessage) ([]string, error) {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return []string{one}, nil
	}
	var list []string
	err := json.Unmarshal(raw, &list)
	return list, err
}

var addressItems = map[string]func(value string, p probe) bool{
	"domain": func(v string, p probe) bool { return p.name != "" && strings.EqualFold(v, p.name) },
	"domain_suffix": func(v string, p probe) bool {
		if p.name == "" || len(v) > len(p.name) {
			return false
		}
		if v == "" || !strings.EqualFold(p.name[len(p.name)-len(v):], v) {
			return false
		}
		// ".example.com" — only what is under it; "example.com" — itself too.
		return v[0] == '.' || len(v) == len(p.name) || p.name[len(p.name)-len(v)-1] == '.'
	},
	"domain_keyword": func(v string, p probe) bool {
		return p.name != "" && strings.Contains(p.name, strings.ToLower(v))
	},
	"domain_regex": func(v string, p probe) bool {
		if p.name == "" {
			return false
		}
		re, err := regexp.Compile(v)
		return err == nil && re.MatchString(p.name)
	},
	"ip_cidr": func(v string, p probe) bool {
		if !p.ip.IsValid() {
			return false
		}
		if prefix, err := netip.ParsePrefix(v); err == nil {
			return prefix.Contains(p.ip)
		}
		ip, err := netip.ParseAddr(v)
		return err == nil && ip.Unmap() == p.ip
	},
}
