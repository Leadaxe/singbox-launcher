# PLAN 212

One calculation, two entries — no second copy of the rule.

- `core/state/dns_options.go`: `dnsServerHolders(s, decls, groupMembership)` is
  the former body of `DNSServerHolders`; `DNSServerHolders` calls it with
  membership (delete lock, backup import), the new `DNSServerDisableHolders`
  without it. The result is not filtered afterwards: the map keeps only the
  first holder per tag, and `group` outranks `server`, `preset` and `required`.
- `ui/configurator/presentation/presenter_state.go`: `DNSServerDisableHolders`
  next to `DNSServerHolders`, both over the shared `dnsHoldersState`.
- `ui/configurator/tabs/dns_tab.go`: the check handler asks
  `DNSServerDisableHolders`.
- Tests: `core/state/dns_disable_holders_test.go`,
  `core/build/dns_group_member_disabled_test.go` (real template).
- Docs: `docs/ARCHITECTURE.md` / `.ru.md`, `docs/release_notes/upcoming.md`,
  note in the SPEC 173 report.

The build is not touched. No new UI strings.
