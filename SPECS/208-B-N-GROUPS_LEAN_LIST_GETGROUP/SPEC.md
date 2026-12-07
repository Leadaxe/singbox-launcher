# SPEC 208 — lean group list, one group through GetGroup (core lx.51)

| Field | Value |
|---|---|
| Type | B (breaking core API) |
| Status | N — in progress; pin waits for the lx.51 tag |
| Core | sing-box-lx SPEC 168 §6.1, §7 (lx.51) |

## 1. Problem

From lx.51 `GetGroups` and every `SubscribeGroups` frame carry at most 10 nodes per group plus `items_total` and `pool_size`; check state, penalties and group settings are gone from the list. The full group is the new unary `GetGroup(tag)`. The launcher took every node of a group from `GetGroups`: without a change, any group bigger than 10 would be silently cut (Servers list, the node window members, the core runtime window, diagnostics).

## 2. Decision

- `services.ProxyInfosFromGroups(groups, group, full)` is the only place that reads group items. When `items_total > len(items)` it reads the group through `full` (`GetGroup`); a failed read is an error, never the first 10 nodes.
- Both gRPC transports (local daemon, remote machine): `GroupProxies` reads with the same call context; the all-groups snapshot (`GroupsSnapshot`, SPEC 197) reads a cut group lazily with its own call.
- `services.GroupDetailSource.GroupDetail(tag)` returns the whole `daemonpb.Group` (all nodes, penalties, check state, tolerance, hold, interval) for the group telemetry UI (separate session); the Clash transport has none.
- A group without `items_total` (core older than lx.51) is used as it came. `services.FetchGroup` answers a core without `GetGroup` (`Unimplemented`) with the group from `GetGroups`, which such a core does not cut. Old cores are not supported (owner's decision); this only keeps them from breaking.
- Unchanged: group tags and types (`Groups()`), the selected node (`SubscribeGroupSelectionOn`, list fields), the change trigger (`SubscribeGroupsChanged`), `GetPool`.

## 3. Test

`TestProxyInfosFromGroupsExpandsTruncated`.
