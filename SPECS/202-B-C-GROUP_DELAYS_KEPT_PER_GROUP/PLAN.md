# PLAN 202

- `ui/proxy_list_delay_memory.go` (new): memory `(core, group) → node → {Delay, FromCore, CoreDelay, Err}`; `rememberGroupDelay`, `rememberGroupDelays`, `recallGroupDelay`.
- `ui/proxy_list_panel.go`: `loadedGroup`; group load keeps figures from the screen only for the same group, stores the leaving group, recalls the returning one; single ping and Ping all store their figure under the group where they started and skip the list of another group.
- `docs/release_notes/upcoming.md`.
