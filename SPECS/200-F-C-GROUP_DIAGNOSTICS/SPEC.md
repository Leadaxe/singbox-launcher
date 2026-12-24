# SPEC 200 — Diagnostics tab of a group (auto and manual)

Status: N (new). Task from ai PM, 01.12.2026, owner's report: «в авто группе (да и в ручной) не работает диагностика». In parallel LxBox does the same; the rule for the member and the texts are agreed between the two sessions.

## Problem

The Diagnostics tab of a node's Info window shows only «This is a group — it has no connection of its own. Check its members.» for an auto (urltest) or manual (selector) group (`ui/servers_node_diagnostics_tab.go`, `case node.IsGroup()`). The core can test through a group tag: the connection goes through the group's current choice, and a failover group retries a failed connection once through another node (SPEC 168).

## Decision

1. A group gets the same Diagnostics as a node: **Check** (URL check with Stages and Response) and **STUN [UDP]**, both through the group's tag. The stub text is removed.
2. The result says which member the request went through.
   - **URL check.** The core's stage tree has a `group` stage with the attr `selected` (checked live on lx.43: `group · Proton-auto · selected=PL:🇨🇦 Канада #34`). The member is `selected` of the last `group` stage (the highest id; on a failover retry this is the second attempt). A nested group (selector `proxy-out` → urltest `proxy-out-auto`) has one `group` stage, on the inner group; when its subject is not the tested tag, the line shows the chain: `proxy-out-auto → 🔥⛈️ WARP (AWG)`. A manual group pointing straight at nodes has no `group` stage at all (lx.43, `Proton`, `Youtube` on ira); then the member comes from the last `dial` stage whose `via_group` attr (the groups passed, comma-separated) contains the tested tag: the node is its subject, preceded by the groups of `via_group` after the tested one, joined by « → » (the core unfolds a selector there, route/conntest_lx.go; found by LxBox on a VLESS node). Otherwise the `inside` attr of the last stage that carries it (`tcp_connect · inside=PL:🇨🇦 Канада #34`) — only WireGuard writes it. Line: **Went through: %s**. When that `group` stage has the attr `fallback_for` (a failover retry, core SPEC 168), the line is **Went through: %s — after %s failed** with the failed node (verbatim as the «Тексты» section of LxBox docs/spec/tasks/779-group-node-diagnostics.md). The Response block of a group is captioned «through this group in the running core». The Response half is a separate request through the group: in the balancer mode it may take another member, so the line describes the stage check.
   - **Neither** (an older core, a failure before the choice) and **STUN always** (the core gives no stages for STUN through a tag): the group's choice at the start of the run from GetGroups, nested groups unfolded by `selected` while the tag is a group (at most 8 steps). Line: **Selected at start: %s** — honest that this is the choice at the start, not proof of the path.
3. The group is missing from the running config or the core does not answer: the same error text as for a node, no group-specific text.
4. Look: as a node's diagnostics. Captions under the headers say «through the group's current selection» instead of «through this node».

## Out of scope

- The Diagnostics window (URL check by routing rules, STUN and Network Quality with a path picker) — unchanged.
- Showing stage attrs in the tree.
- Mobile (LxBox) — its own session.

## Texts (EN, with RU in `bin/locale/ru.json`)

- `Went through: %s`
- `Went through: %s — after %s failed`
- `Selected at start: %s`
- `through this group in the running core` (Response caption; lowercase like the node's «through this node in the running core»)
- `Request is sent through the group's current selection`
- `UDP request is sent through the group's current selection`
- the chain separator ` → ` (not translated)
