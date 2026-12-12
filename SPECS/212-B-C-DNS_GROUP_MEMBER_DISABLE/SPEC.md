# SPEC 212 — A DNS server that is a group member can be turned off

| Field | Value |
|---|---|
| Type | B (bug) |
| Status | C — implemented |
| Source | Owner, 12.12.2026, DNS tab of the Config Wizard: the check of `cloudflare_udp` cannot be cleared — «Locked: used by group:dns_shield. Remove the reference first.» — while `dns_shield` itself is off and, being a template group, cannot be edited |
| Owner decision | 12.12.2026: a defect. The group skips members that are off, so turning a member off breaks nothing and must be allowed. Replaces, for group membership only, the part of the 23.10.2026 decision recorded in [SPEC 173](../173-F-C-DNS_TEMPLATE_CATALOG/IMPLEMENTATION_REPORT.md) («a used enabled server is not turned off») |

## 1. Problem

On the DNS tab an enabled server that something refers to cannot be turned
off: the check springs back and a hint names the holder. Membership in a DNS
group counted as such a reference, whether the group was on or off. The seven
members of the template group `dns_shield` were therefore impossible to turn
off, although the group is off by default and its member list cannot be
edited.

## 2. Facts the decision rests on

Established by reading the build and by tests (`TestContractCorpusDNS`,
`TestDNSShieldSkipsDisabledMembers`):

- a server that is off is not written to the config at all;
- the build removes from a group's `servers` every member that did not reach
  the config (off, or declared by an inactive preset) and cleans the group's
  `hosts` key the same way;
- a group left with no members is not written to the config; references to it
  are repaired in the same pass — `dns.final` moves to the first server of the
  list, a DNS rule pointing at it is dropped, `domain_resolver` pointing at it
  is removed. The config stays valid in every case;
- the contract has no norm about the check: the closed `used_by` list
  (`BACKUP.md` §9 p. 5) governs removal of a template entry on backup import.
  The lock on the check was UI behaviour only.

## 3. Decision

- **Turning off.** Group membership (`servers` and `hosts`, of an own group
  and of a template group, the group on or off) does not keep the check of a
  member from being cleared.
- **Other holders keep the check as before:** Final, default domain resolver,
  DNS rule of the list, DNS option of a routing rule, `domain_resolver` of
  another server, DNS rule of an enabled preset, `required`. A server that is
  both a group member and held by one of these stays locked, and the hint
  names that holder, not the group.
- **Deleting is unchanged:** a group member cannot be deleted while the group
  is in the list (Del disabled, «Used by DNS group …»).
- **Backup import is unchanged:** group membership still keeps a template
  entry from being removed (`backup_dns_entry_kept`, `used_by: group:<tag>`).
- **Enabled group with no enabled members** (owner, 12.12.2026: «да пометку
  сделать»). The group's row gets the mark ⚠ and the tooltip line «No enabled
  servers in this group: it is not written to the config.» The mark is shown
  exactly when the build drops the group, by the build's own check
  (`build.EmptiedDNSGroups`, the pass of `pruneDNSGroupMembers`): a server
  reaches the config when its check is on, when the template requires it, or
  when the DNS option of a routing rule needs it (📎); servers of an enabled
  preset — by their own check and the preset's condition; a group whose
  members are all absent is dropped, nested groups included. A group that is
  off gets no mark. Members that do not reach the config are struck through
  by the same calculation. The build does not
  write such a group to the config; a Final that pointed at it moves to the
  first server of the list (both logged). Turning the group on again turns all
  its members on (existing behaviour).
- **Resolver references to a server that is not in the config.**
  `domain_resolver` of a node (outbounds and endpoints, generated and of the
  template) that points at a DNS server absent from the built `dns` section
  moves to `route.default_domain_resolver` of the same config, the form of
  the value (string or object) kept; no default resolver in the config — the
  key is removed. The node's saved settings are not changed. The same rule
  as in L×Box, so both clients build the same config.
  `route.default_domain_resolver` pointing at a group the build dropped (or
  at any DNS server absent from the built `dns` section) used to stay as it
  was, and the core refuses such a config. The build now moves it to the
  template's default resolver if that server is in the config, otherwise to
  the first server of the list that is neither `fakeip` nor `hosts` (those do
  not give nodes a real address); no suitable server — the key is removed.
  The same choice as for a server dropped by the fail-closed line and as in
  L×Box. `dns.final` keeps its own rule (first server of the list).
- **Marks before the member list.** In a group's row the marks (🔒 template
  entry, ⚙ parameters, 📎, ⚠) stand right after «tag · group», and the member
  list follows after « · »: the list is long and clipped by the window width,
  so marks at its end — the template lock of `dns_shield` among them — were
  not visible. A group without marks keeps «tag · group: members».

## 4. Where the rule lives

| Place | Change |
|---|---|
| DNS tab, the enable check | uses the «keeps from turning off» list — changed |
| DNS tab, Del and «Used by …» | full list — unchanged |
| Hint «Locked: used by %s. Remove the reference first.» | text unchanged, no longer shown for `group:` |
| Backup import | full list — unchanged |
| Debug API | never had a lock on turning a server off (`PATCH /state/dns` replaces the section) — unchanged |
| Contract and its corpus | no norm about the check — unchanged, version not bumped |
| L×Box | has the same lock on its switch; to be made the same there, see IMPLEMENTATION_REPORT |

## 5. Not in scope

The member list of a template group stays read-only. An own group with another
member list: «Add from template» → `dns_shield` («in list · copy») adds an
editable copy `dns_shield_2`.

## 6. Acceptance

1. `dns_shield` off: clearing the check of `cloudflare_udp` works, no hint.
2. `dns_shield` on: the same; the saved config lists the group without
   `cloudflare_udp`.
3. All seven members of an enabled `dns_shield` off: its row shows ⚠, the
   tooltip explains; with one member back on the mark is gone.
4. The row of `dns_shield` shows 🔒 before the member list.
5. The server chosen as Final still springs back with «Locked: used by final…».
6. Del of a group member is still disabled with «Used by DNS group …».
