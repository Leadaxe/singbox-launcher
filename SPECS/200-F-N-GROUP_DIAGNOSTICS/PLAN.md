# PLAN 200

- `core/services/connection_test_rpc.go`: `ConnectionTestStage.Attrs map[string]string`, filled in `stageFromPB` from the stage attrs.
- `ui/servers_node_diagnostics_tab.go`:
  - remove `case node.IsGroup()`; pass `group bool` to `buildDiagnosticsCheck` and `buildNodeSTUNCheck`;
  - `groupStageMember(stages, tag)` — member from the last `group` stage;
  - `groupSelectionAtStart(ac, target, tag)` — chain from GetGroups via `services.GroupLookup`;
  - a caption line «Went through» / «Group selection at start» above Stages.
- `ui/diagnostics_tools.go`: `buildNodeSTUNCheck(…, group bool)` shows «Group selection at start» above the result.
- `bin/locale/ru.json`, `docs/release_notes/upcoming.md`.
