package state

import (
	"bytes"
	"encoding/json"
	"strings"

	"singbox-launcher/internal/debuglog"
)

// One-time state migrations (meta.migrations).
//
// A migration here rewrites stored values whose meaning changed with the
// template, where "the user chose this" cannot be told apart from "the
// launcher wrote this for them". It runs once per state file: Save writes the
// full known list into meta.migrations, so a value the user sets after the
// upgrade is never rewritten again. Until the first save the migration is
// repeated in memory on every load, with the same result, so the config
// built without opening the wizard already follows the new meaning.
//
// Backup import does not pass through here: it overlays the file's values
// onto an already loaded state, and a value in a backup is an explicit one.

// MigrationIPVersionNotForced — the Enable IPv6 checkbox no longer drives
// dns_strategy / resolve_strategy (SPEC 210). Before, it wrote ipv4_only
// (off) or prefer_ipv4 (on) into both and was off by default; now both are
// unset by default and the tunnel IPv6 address is on.
const MigrationIPVersionNotForced = "ip_version_not_forced"

// MigrationIPVersionPreferIPv4 — prefer_ipv4 becomes "not set" whatever
// ipv6_enabled says. The first version of MigrationIPVersionNotForced kept
// prefer_ipv4 with IPv6 off as a manual choice; a file it already marked
// gets this step on its own. For the core prefer_ipv4 and "not set" give the
// same address order, so nothing a user chose is lost.
const MigrationIPVersionPreferIPv4 = "ip_version_prefer_ipv4_unset"

// KnownStateMigrations — every migration this build knows, in order.
func KnownStateMigrations() []string {
	return []string{MigrationIPVersionNotForced, MigrationIPVersionPreferIPv4, MigrationHandshakeWarmupAuto}
}

// MigrationHandshakeWarmupAuto — handshake_detour_warmup true of a WARP server
// becomes "not set", auto (contract 1.1.304): cores before 1.15.0-lx.1-rc.18 took
// true for "in turn", and now it means "on every connect". false stays.
const MigrationHandshakeWarmupAuto = "handshake_warmup_true_is_auto"

// Template variable names the IP version migration reads and rewrites.
const (
	varIPv6Enabled     = "ipv6_enabled"
	varDNSStrategy     = "dns_strategy"
	varResolveStrategy = "resolve_strategy"
)

// applyStateMigrations runs the migrations missing from s.Migrations and
// marks them done in memory.
func applyStateMigrations(s *State) {
	if s == nil {
		return
	}
	done := make(map[string]bool, len(s.Migrations))
	for _, m := range s.Migrations {
		done[m] = true
	}
	if !done[MigrationIPVersionNotForced] || !done[MigrationIPVersionPreferIPv4] {
		// A file marked by the first version of the IP version migration
		// gets only the prefer_ipv4 step: its ipv4_only and ipv6_enabled
		// were migrated already, and later values there are the user's.
		if changed := migrateIPVersionNotForced(s, !done[MigrationIPVersionNotForced]); len(changed) > 0 {
			debuglog.InfoLog("state: IP version is no longer forced by the Enable IPv6 checkbox — reset to the new defaults: %s",
				strings.Join(changed, ", "))
		}
	}
	if val, ok := MoveResolveStrategyToPreset(s, nil); ok {
		debuglog.InfoLog("state: route resolve strategy %q moved into the Traffic Processing preset", val)
	}
	if !done[MigrationHandshakeWarmupAuto] {
		migrateHandshakeWarmup(s)
	}
	s.Migrations = KnownStateMigrations()
}

func migrateHandshakeWarmup(s *State) {
	const key = "handshake_detour_warmup"
	fix := func(n *Node) {
		var body map[string]json.RawMessage
		if !bytes.Contains(n.Body, []byte(key)) || json.Unmarshal(n.Body, &body) != nil || string(body[key]) != "true" {
			return
		}
		delete(body, key)
		if raw, err := json.Marshal(body); err == nil {
			n.Body = raw
			debuglog.InfoLog("state: node %q: the warm-up of the direct path is auto now", n.Tag)
		}
	}
	for i := range s.Sources {
		fix(&s.Sources[i].Node)
		for j := range s.Sources[i].Nodes {
			fix(&s.Sources[i].Nodes[j])
		}
	}
}

// Resolve strategy lives in the Traffic Processing preset (contract 1.1.220):
// its own variable resolve_strategy, next to resolve_enabled. The root
// variable of the same name is a tolerated read form: a reader moves the
// value into the preset record, a writer never writes it.
const (
	TrafficProcessingPresetID = "traffic-processing"
	ResolveStrategyVar        = "resolve_strategy"
)

// IPVersionForcedStrategy — a strategy value that the Enable IPv6 checkbox
// used to write (SPEC 210 Т5): prefer_ipv4 always, ipv4_only with IPv6 off
// or unset. It reads as "not set".
func IPVersionForcedStrategy(val string, ipv6On bool) bool {
	val = strings.TrimSpace(val)
	return val == "prefer_ipv4" || (!ipv6On && val == "ipv4_only")
}

// MoveResolveStrategyToPreset drops the root resolve_strategy and, when it
// holds a value (not "", not one forced() rejects), puts it into
// vars.resolve_strategy of the traffic-processing preset record — unless
// the record has its own value already. No record — the value goes (there
// is no resolve rule to carry it). Returns the moved value and whether the
// root key was there.
func MoveResolveStrategyToPreset(s *State, forced func(string) bool) (string, bool) {
	if s == nil {
		return "", false
	}
	val, found := "", false
	kept := s.Vars[:0:0]
	for _, v := range s.Vars {
		if v.Name == ResolveStrategyVar {
			val, found = strings.TrimSpace(v.Value), true
			continue
		}
		kept = append(kept, v)
	}
	if !found {
		return "", false
	}
	s.Vars = kept
	if val == "" || (forced != nil && forced(val)) {
		return "", true
	}
	for i := range s.Rules {
		r := &s.Rules[i]
		if r.Kind != RuleKindPreset || r.Ref != TrafficProcessingPresetID {
			continue
		}
		if strings.TrimSpace(r.Vars[ResolveStrategyVar]) != "" {
			return "", true
		}
		if r.Vars == nil {
			r.Vars = map[string]string{}
		}
		r.Vars[ResolveStrategyVar] = val
		return val, true
	}
	return "", true
}

// migrateIPVersionNotForced moves values the Enable IPv6 checkbox used to
// write to the new defaults (the keys are dropped, the template default
// applies):
//   - dns_strategy, resolve_strategy and the dns.strategy duplicate equal to
//     prefer_ipv4 (any ipv6_enabled), or to ipv4_only with IPv6 off — become
//     unset; any other value is the user's and stays;
//   - ipv6_enabled=false — becomes the new default true.
//
// A missing ipv6_enabled is the old default, false. full=false — only the
// prefer_ipv4 step (MigrationIPVersionPreferIPv4 over a file the first
// version already migrated). Returns the names that changed.
func migrateIPVersionNotForced(s *State, full bool) []string {
	ipv6On := false
	for _, v := range s.Vars {
		if v.Name == varIPv6Enabled {
			ipv6On = strings.EqualFold(strings.TrimSpace(v.Value), "true")
		}
	}
	isForced := func(v string) bool {
		if !full {
			return strings.TrimSpace(v) == "prefer_ipv4"
		}
		return IPVersionForcedStrategy(v, ipv6On)
	}

	var changed []string
	kept := s.Vars[:0:0]
	for _, v := range s.Vars {
		val := strings.TrimSpace(v.Value)
		switch v.Name {
		case varDNSStrategy:
			// Kept as an explicit "" ("not set"), the form the DNS tab
			// writes: an absent key would let the dns.strategy duplicate
			// stand in for it.
			if isForced(val) {
				changed = append(changed, v.Name+"="+val)
				v.Value = ""
			}
		case varResolveStrategy:
			if isForced(val) {
				changed = append(changed, v.Name+"="+val)
				continue
			}
		case varIPv6Enabled:
			if full && !ipv6On {
				changed = append(changed, v.Name+"="+val)
				continue
			}
		}
		kept = append(kept, v)
	}
	if len(changed) > 0 {
		s.Vars = kept
	}
	if isForced(s.DNS.Strategy) {
		changed = append(changed, "dns.strategy="+s.DNS.Strategy)
		s.DNS.Strategy = ""
	}
	if s.DNSOptions != nil && isForced(s.DNSOptions.Strategy) {
		changed = append(changed, "dns_options.strategy="+s.DNSOptions.Strategy)
		s.DNSOptions.Strategy = ""
	}
	return changed
}
