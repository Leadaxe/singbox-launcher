# IMPLEMENTATION REPORT 206

Status: implemented, 07.12.2026. Commits on `develop`: `5fe5f594` and the follow-up below.

## What changed

1. `core/config/singbox_paste.go` — `MaterializePastedSingboxNodes`: owner + `Chain` of every top-level node of a parsed document → flat list of materialized nodes with `Detour` (tag of the next pasted node). Equal entries (tag, body, rest of the chain) are one node; tags are unique within the paste; a hop that does not materialize drops every node that dials through it. `PastedDetourLink` builds the NodeLink after the container made tags unique.
2. Configurator: `sources_json.go` (multi-node branch uses the shared function), `source_input.go` (`DetourOf`, `pastedDetours`), `sources.go` (root), `folder_fill.go` (folder, link with the folder id).
3. Debug API `POST /state/servers`: `core/stateedit/servers.go` — the same; the request `detour` goes only to nodes without their own.
4. Docs: `docs/API.md`, `docs/API.ru.md`, `docs/release_notes/upcoming.md`.

## Verification

- `go build ./...`.
- `go test ./core/stateedit -run TestPastedDetourTargetKeepsTailscaleState`: the issue document → two root nodes, `detour` kept, `state_dir_id` set → build → device key in the emitted `state_directory` → stopped rebuild keeps it; a standalone endpoint gets its own directory; the same document in a folder with the endpoint tag taken → `State-Record-Probe-2`, detour follows with the folder id; removing the issue's nodes removes only their directory.
- One-off runs (not kept): Configurator root paste with a taken tag (`AppendURLsToSources`) and folder paste with two owners on one endpoint (`AppendNodesToFolder`) — one shared endpoint node, detours on the final tag, `state_dir_id` set; an array of configs with the same hop and different continuations → `H` and `H-2`.
- CI: `ci.yml` run_mode=tests on `develop`.

## Risks and limits

- Paste of such a document gives two nodes instead of one (intended; see SPEC).
- The node JSON tab and the Add server dialog still edit one node: a two-node document is refused or "the rest is not kept"; the single node kept there loses its `detour` as before.
- Subscription relays: a change of the relay count or of the subscription prefix renames the relay and starts a new Tailscale device (no `state_dir_id` for subscription nodes, SPEC 179). Described, not run.
