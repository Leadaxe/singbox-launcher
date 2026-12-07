# PLAN 207

1. `internal/lxdclient/tailscale_state.go` — client of the two routes.
2. `core/config`: guard the local cleanup to local builds; remember the expected set.
3. `core/services/tailscale_state_gc.go` — `RemoveTailscaleStateOrphans`, remote set from the profile, call after Deploy.
4. `core/daemon_tailscale_gc.go` + `backend_daemon.go` — call after a successful local apply.
5. Integration test: a remote build keeps a local directory, a local build still removes an orphan.
6. Pin lx.50 → lx.51; macOS: move the local daemon root (after lx.51).
