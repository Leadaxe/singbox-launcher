# IMPLEMENTATION REPORT 212

Date: 12.12.2026.

## Done

- `state.DNSServerDisableHolders` — the holders list without group membership;
  `state.DNSServerHolders` unchanged for the delete lock and the backup import.
- The enable check of the DNS tab asks the new list.
- Tests: `TestDNSServerDisableHoldersSkipGroupMembership`,
  `TestDNSShieldSkipsDisabledMembers`; `TestContractCorpusDNS` passes.

- Follow-up the same day (owner's word): ⚠ on a group the build will drop and
  marks before the member list (`dnsGroupMembersAfterMarks`). The condition is
  the build's own: `dnsConfigServerTags` lists the servers that reach the
  config and asks `build.EmptiedDNSGroups` (the pass of `pruneDNSGroupMembers`
  without logging). The first version counted row checks only and marked a
  group whose disabled member was still emitted for a rule's DNS option —
  a false text, fixed. One new UI string, translated.

- Found by the L×Box session, confirmed here: with all members of the group
  off, `route.default_domain_resolver` stayed on the dropped group (only
  servers dropped by the fail-closed line were healed). `BuildConfig` now
  keeps the tags of the built `dns` section and heals the route key
  (`dnsEmittedServers.healRouteResolver`).
- The same for `domain_resolver` of a node: reproduced by the full-build test
  (an outbound and an endpoint pointing at the emptied group kept the
  reference), healed (`healNodeResolvers`, `healNodeResolversInSection`) to
  the default domain resolver of the same config, as L×Box does; the route
  resolver is computed right after the `dns` section (the same merge and
  healing as in the route section), because node sections may be built
  before `route`.

- The replacement for the route resolver is `pickHealDNSResolver` — the
  choice the fail-closed line already used (template default, else the first
  server not `fakeip`/`hosts`); the first version took the first server of
  any type, which could hand nodes a fake address.

## Checked

- `go build ./...`; tests of `core/state`, `core/build` (by name),
  `core/backup`, `ui/configurator/...`.
- Not checked in the running window: the click itself (the handler is Fyne
  code); the decision it asks for is covered by the test.

## Facts worth keeping

- The only place that turns members on is turning the group on
  (`enableDNSGroupMembers`); nothing on load, save or import turns a member
  back on.
- Contract: nothing to change.

## For L×Box

The same lock is on the server switch of its DNS screen. Differences to mind
there: its build writes a group that lost all members as empty and the
validator stops the build (the recorded divergence of
`corpus/dns/group_empty_after_prune_dropped`), and a server referred to by an
active preset or a rule's DNS option is force-included. So in L×Box the last
enabled member of an enabled group needs its own answer.
