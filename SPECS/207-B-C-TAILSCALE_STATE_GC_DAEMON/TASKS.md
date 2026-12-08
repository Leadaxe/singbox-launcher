# TASKS 207

- [x] lxdclient: `TailscaleStates`, `DeleteTailscaleState` (lx.50); `DeleteTailscaleStateByTag`, `TouchTailscaleState` (lx.51)
- [x] Local cleanup only for a local build
- [x] Delete queue by tag per target; flushed after apply / Deploy
- [x] Touch after apply / Deploy, on every connection to the daemon and daily (local loop from backend start, machine health check)
- [x] Orphan sweep under the daemon removed
- [x] Test `TestRemoteBuildKeepsLocalTailscaleState`
- [x] Pin core lx.50
- [x] §4: no `state_directory` / `taildrop_directory` under the daemon on any OS, local or remote
- [x] Pin core lx.51 (1.14.8-lx.51)
- [ ] Live check on the owner's Mac
- [x] CI green
