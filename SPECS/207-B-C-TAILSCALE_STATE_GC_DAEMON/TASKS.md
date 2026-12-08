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
- [x] Live check on the owner's Mac (09.12, daemon 1.14.8-lx.51): the node folder `tailscale/tailscale-9c9d7fb7` is chosen by the daemon after a login, the launcher's `state_directory` does not reach it; `touch` and `DELETE ?tag=` answer as specified. A corrupt `tailscaled.state` is checked in the core code only (SPEC 175 of the core: `protocol/tailscale/start_failure_lx.go`, set aside as `.corrupt-<unix>` at Initialize, start errors fail only the endpoint; tests `TestStartSetsAsideCorruptState_LX`, `TestStartFailureFailsEndpointOnly_LX`); the live run is postponed by the owner.
- [x] CI green
