# PLAN 206

1. `core/config/singbox_paste.go`: `MaterializePastedSingboxNodes([]*ParsedNode)` — flattens owner + `Chain`, shares equal entries, gives unique tags within the paste, materializes with `MaterializeServerNode`, sets `Detour` (tag of the next pasted node), drops a chain fail-closed when a hop fails. `PastedDetourLink` rewrites the link after the caller made tags unique.
2. `ui/configurator/business/sources_json.go`, `source_input.go`: the multi-node branch uses the shared function; `parsedSourceInput` carries `DetourOf[i]`.
3. `ui/configurator/business/sources.go` (root) and `folder_fill.go` (folder): place nodes, then set `Detour` from the final tags.
4. `core/stateedit/servers.go`: the same for the debug API; request `detour` only for nodes without their own.
5. Test `core/stateedit`: the issue document through `AddServers` → build → sentinel in the emitted `state_directory` → stopped rebuild; a standalone endpoint; removing the source removes only its directory.
6. `docs/release_notes/upcoming.md`, `docs/ARCHITECTURE.md` if the flow is described there.
