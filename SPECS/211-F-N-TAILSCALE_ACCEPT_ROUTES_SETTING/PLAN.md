# PLAN 211

- `ui/configurator/tabs/source_tailscale_edit.go`: key `accept_routes` in the
  block's keys (sanitizer refusal is checked for it too), `AcceptRoutes` in
  `tailscaleRole`, read/write in `readTailscaleRole` / `applyTailscaleRole`,
  check `acceptRts` under `exitRow`, `values` / `load`.
- `ui/configurator/tabs/source_tailscale_edit_test.go`: write and removal in
  the body and the JSON source.
- `docs/release_notes/upcoming.md`: EN + RU line.
