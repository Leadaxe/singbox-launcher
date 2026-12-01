# SPEC 199 — History of checks in the Diagnostics window

Status: New · 01.12.2026 · owner's decision via ai PM («да поручи»); model — LxBox `docs/spec/tasks/765-url-check-history.md`.

## Goal

URL check, STUN [UDP] and Network Quality tabs of the Diagnostics window keep the last checks: a **History** block at the bottom of the tab; tapping a row shows the saved result without a new request.

## Rules (as LxBox 765)

- Up to 20 entries per tab, newest first; the 21st (oldest) is dropped.
- Every run is its own entry, a repeated address too.
- An entry is written when a run ends: result, error, or **Stopped** (Network Quality Stop or window closed mid-run; URL check and STUN have no Stop in the launcher, so they end with a result or an error).
- Memory only, until the launcher quits. Not on disk, not in the backup. Closing the window keeps the history.
- Kept per core: the window of This computer and the window of a machine have separate histories (different cores, different results).
- Only the Diagnostics window; the node Info → Diagnostics tab has no history (not asked).
- No clear button, no ▾ of history at the address field (URL check and STUN fields already list recent addresses).

## Row

```
✓  https://www.cloudflare.com/cdn-cgi/trace
   14:05 · HTTP 200 · 132 ms
```

- Mark in the level's color: `✓` success, `⚠` warning, `✗` error, `■` stopped (muted).
- First line — what was checked; second — time first (a long error is cut by an ellipsis, not the time), then the result.
- Rows are not tappable while a check runs.

| Tab | First line | Result |
|---|---|---|
| URL check | address | `HTTP 200 · 132 ms` (✓; HTTP ≥ 400 — ⚠) · `Failed at <stage>: <error>` (✗) · core error (✗) |
| STUN [UDP] | `server · path` | `<external address> · Open NAT / Restricted NAT / Symmetric NAT` (✓, symmetric ⚠); no NAT type — address only; error (✗) |
| Network Quality | `path` | `↓ 25.9 · ↑ 45.8 Mbps · 205 / 323 RPM` (✓) · `Stopped` (■) · error (✗) |

## Tap on a row

Shows the saved result, no new request: the fields (address and headers / server and path / config and path) get the values of that run; the result (stage tree, response, STUN rows, Network Quality rows) is drawn from the entry; above the result a muted line `Saved result from 14:05`; the tab scrolls to the top. A new run — Run. Editing the address of URL check clears the shown result, as for a normal run.

If the path of a saved STUN or Network Quality entry is no longer in the list (node removed), the path select keeps its current value; the result is still shown.

## UI strings (for approval)

| Key | RU |
|---|---|
| History | История |
| Saved result from %s | Сохранённый результат от %s |
| Stopped | Остановлено |
| Failed at %s | Сбой на этапе %s |
| Open NAT | Открытый NAT |
| Restricted NAT | Ограниченный NAT |
| Symmetric NAT | Симметричный NAT |

`HTTP %d`, `Mbps`, `RPM`, `ms` are not translated.

## Files

- `ui/diagnostics_history.go` (new): store (per tab and core) and the History block.
- `ui/servers_node_diagnostics_tab.go`: URL check writes and replays entries (`runDiagnosticsStages` also returns the stages and the error text).
- `ui/diagnostics_tools.go`: STUN; `ui/diagnostics_network_quality.go`: Network Quality.
- `bin/locale/ru.json`, `docs/release_notes/upcoming.md`.
