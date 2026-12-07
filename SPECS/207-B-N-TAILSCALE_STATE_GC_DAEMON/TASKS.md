# TASKS 207

- [x] lxdclient: `TailscaleStates`, `DeleteTailscaleState` (lx.50); `DeleteTailscaleStateByTag`, `TouchTailscaleState` (lx.51)
- [x] Local cleanup only for a local build
- [x] Delete queue by tag per target; flushed after apply / Deploy
- [x] Touch after apply / Deploy and daily (local loop, machine health check)
- [x] Orphan sweep under the daemon removed
- [x] Test `TestRemoteBuildKeepsLocalTailscaleState`
- [x] Pin core lx.50
- [ ] §4: stop writing `state_directory` / `taildrop_directory` under the daemon (decision pending)
- [ ] Pin core lx.51
- [ ] Live check on the owner's Mac
- [ ] CI green
