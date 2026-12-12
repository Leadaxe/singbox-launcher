# IMPLEMENTATION REPORT 212

Date: 12.12.2026.

## Done

- `state.DNSServerDisableHolders` — the holders list without group membership;
  `state.DNSServerHolders` unchanged for the delete lock and the backup import.
- The enable check of the DNS tab asks the new list.
- Tests: `TestDNSServerDisableHoldersSkipGroupMembership`,
  `TestDNSShieldSkipsDisabledMembers`; `TestContractCorpusDNS` passes.

- Follow-up the same day (owner's word): ⚠ on an enabled group with no enabled
  members (`dnsGroupHasNoEnabledMembers`, the same "enabled" map as the
  strike-through of members), marks moved before the member list
  (`dnsGroupMembersAfterMarks`). One new UI string, translated.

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
