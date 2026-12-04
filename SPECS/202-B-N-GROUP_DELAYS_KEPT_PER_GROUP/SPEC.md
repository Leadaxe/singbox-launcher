# SPEC 202 — Delays of the Servers list are kept per group

Status: N (new). Defect from the owner via ai PM, 01.12.2026: «url тесты у всех направлений разные, так вот при переключении данные по тестам теряются, а должны храниться!» On the Local tab, switching **Selector group** (Ai → another Direction → Ai) turns «~219 ms» into «Ping».

## Analysis

Two causes, one in the launcher and one in the core.

1. **Launcher.** `ui/proxy_list_panel.go` (group load) carried delays over only from the list currently on screen — the list of the *other* group. A node absent from that group lost its own ping; a node present in both got the other group's figure (mixing groups with different check URLs). Ping all and a single ping that finished after a switch wrote their figure into the new group's list by name.
2. **Core** (sing-box-lx `common/urltest`, `daemon/started_service.go` GetGroups). The delay history is **one per node tag, not per group**: `GetGroups` gives every group the same `urlTestDelay` of a node (checked on ira: `🔥⛈️ WARP (AWG)` 147 ms in four groups). Auto groups with different check URLs overwrite it, and a failed connection through an auto group deletes it (`route/conn.go:306`, `DeleteURLTestHistory`). So on return to a group the core may give 0, and the «~N ms» disappears. The core cannot give per-group figures, so the launcher keeps its own memory.

LxBox (`app/lib/models/home_state.dart`) already keeps delays per Direction (`delayByDirection`), so it does not lose them.

## Decision

- The launcher keeps the last figures of every group by the pair **(group, node)** — its own ping (and its error) and the core's figure — in process memory until exit; nothing on disk or in the backup. The key also names the core (this computer or the machine), so equal group names of different machines do not mix.
- Leaving a group stores what its list showed; returning gives the group its last figures. A fresh figure overwrites the stored one: a new own ping always; a core figure when the core gives one (> 0), else the stored one stays.
- An own ping belongs to the group where it was started: Ping all or a single ping that finishes after a switch is stored for its group and does not touch the list of the new one.
- Order: the saved sort is applied after the load as before, so with the same figures the order is the same.

## Out of scope

- Per-group history in the core.
- Showing a figure of another Direction as «foreign» (LxBox §325).
