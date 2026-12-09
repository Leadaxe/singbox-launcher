# IMPLEMENTATION REPORT 207

Status: implemented, 08.12.2026, on core `1.14.8-lx.51`. Commits on `develop`: `c1c4c363`, `fdf496e3`, `a48dbf0d`, `093a3f9e`, `4bf70ae6` (variant (b), later removed), `be7f51d2`, `786120da`, `5b8dfb5c` (variant (a)), `b298dc12` (pin).

## What changed

1. `internal/lxdclient/tailscale_state.go` — `TailscaleStates`, `DeleteTailscaleState` (lx.50); `DeleteTailscaleStateByTag`, `TouchTailscaleState` (lx.51).
2. `core/config/tailscale_state_dir.go` — the local cleanup (SPEC 122 norm 3) only for a local build; tags of the last local build; per-target delete queue by tag.
3. `core/services/tailscale_state_gc.go` — `SyncTailscaleState`: queue → `DELETE ?tag=` (409 back to the queue, 404 skipped), tags → `touch`; the touch mark is set on every outcome. Machines: after Deploy and from the health check (first answer, first answer after a gap, daily).
4. `core/daemon_tailscale_gc.go`, `core/backend_daemon.go` — local daemon: after apply, and a loop from backend start that polls the daemon every 10 minutes and touches on connection and daily; tags from the last local build or `state.json`.
5. `core/daemon_manager.go` step 4 and `core/config/endpoint_schemes.go` — variant (a): under the daemon no `state_directory` / `taildrop_directory` on any OS; classic unchanged.
6. Wizard and Debug API node delete queue the tag for the profile's target; a remote profile delete no longer removes a local directory.
7. Docs: SPEC §2–§4, `docs/ARCHITECTURE.md` §11.1, release notes 2.4.8.

## Verification

- `go build ./...`; `go test` by name: `TestRemoteBuildKeepsLocalTailscaleState`, `TestTailscaleStateDirRemoteRootWins`, `TestPrepareConfigForDaemonTailscalePaths`, `TestPrepareConfigForDaemon*`.
- CI `ci.yml` tests + build green on `5b8dfb5c`.
- Live check on the owner's Mac on lx.51 — see TASKS.

## Risks and limits

- Every Tailscale node under the daemon logs in once after the update (owner's decision).
- macOS classic mode: old directories are not removed (separate SPEC).
- A machine shared by two launchers: the other launcher's disabled nodes expire after a week.
