package state

import (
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

// KnownStateMigrations — every migration this build knows, in order.
func KnownStateMigrations() []string {
	return []string{MigrationIPVersionNotForced}
}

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
	if !done[MigrationIPVersionNotForced] {
		if changed := migrateIPVersionNotForced(s); len(changed) > 0 {
			debuglog.InfoLog("state: IP version is no longer forced by the Enable IPv6 checkbox — reset to the new defaults: %s",
				strings.Join(changed, ", "))
		}
	}
	s.Migrations = KnownStateMigrations()
}

// migrateIPVersionNotForced moves values the Enable IPv6 checkbox used to
// write to the new defaults (the keys are dropped, the template default
// applies):
//   - dns_strategy, resolve_strategy and the dns.strategy duplicate equal to
//     what the checkbox wrote (ipv4_only with IPv6 off, prefer_ipv4 with IPv6
//     on) — become unset; any other value is the user's and stays;
//   - ipv6_enabled=false — becomes the new default true.
//
// A missing ipv6_enabled is the old default, false. Returns the names that
// changed.
func migrateIPVersionNotForced(s *State) []string {
	ipv6On := false
	for _, v := range s.Vars {
		if v.Name == varIPv6Enabled {
			ipv6On = strings.EqualFold(strings.TrimSpace(v.Value), "true")
		}
	}
	forced := "ipv4_only"
	if ipv6On {
		forced = "prefer_ipv4"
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
			if val == forced {
				changed = append(changed, v.Name+"="+val)
				v.Value = ""
			}
		case varResolveStrategy:
			if val == forced {
				changed = append(changed, v.Name+"="+val)
				continue
			}
		case varIPv6Enabled:
			if !ipv6On {
				changed = append(changed, v.Name+"="+val)
				continue
			}
		}
		kept = append(kept, v)
	}
	if len(changed) > 0 {
		s.Vars = kept
	}
	if strings.TrimSpace(s.DNS.Strategy) == forced {
		changed = append(changed, "dns.strategy="+s.DNS.Strategy)
		s.DNS.Strategy = ""
	}
	if s.DNSOptions != nil && strings.TrimSpace(s.DNSOptions.Strategy) == forced {
		changed = append(changed, "dns_options.strategy="+s.DNSOptions.Strategy)
		s.DNSOptions.Strategy = ""
	}
	return changed
}
