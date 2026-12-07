# PLAN 207

1. `internal/lxdclient/tailscale_state.go` — client of the routes: list and delete by name (lx.50), delete by tag and touch (lx.51).
2. `core/config`: guard the local cleanup to local builds; remember the tags of the last local build; per-target delete queue.
3. `core/services/tailscale_state_gc.go` — `SyncTailscaleState` (queue → `DELETE ?tag=`, tags → `touch`); machine: after Deploy and from the health check once a day.
4. `core/daemon_tailscale_gc.go` + `backend_daemon.go` — local daemon: after a successful apply, on every connection to the daemon (polled every 10 minutes from backend start) and daily.
5. Wizard and Debug API node delete → queue for the profile's target.
6. Integration test: a remote build keeps a local directory and the local tags, a local build still removes an orphan.
7. §4: under the daemon no Tailscale path is written (local step 4 drops the build's paths, a remote build writes none); pin lx.51.
