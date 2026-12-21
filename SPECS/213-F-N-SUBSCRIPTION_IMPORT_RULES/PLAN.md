# PLAN 213 — Import rules of a subscription

[SPEC](SPEC.md). Agreed by the owner 17.12.2026 (SPEC §9).

## 1. Engine — `core/config/importrules` (new package, pure)

- `Rule`, `Condition`, enums; JSON form = contract (`import_rules` item),
  unknown keys kept in `Extra map[string]json.RawMessage` for round trip.
- `FromJSON` with the legacy form conversion (L×Box `ImportRule.fromJson`).
- `Usable()` / `InvalidReason()` (SPEC §3.4, RE2 compile).
- `ReadPath` / `WritePath` / `coerceLike` — port of `readJsonPath`,
  `writeJsonPath`, `coerceJsonLike`. Decode bodies with `json.Decoder.UseNumber`
  so `52006` stays `52006`, not `52006.0`; keep key order of the body
  (`body_keyorder.go`) when re-encoding.
- `ApplyToBody(body json.RawMessage, rules) Outcome{Body, Disabled *bool,
  Trail []string}`; whole-node substitute, pockets `$1…$9`, `$$`.
- `FieldPaths(bodies, limit)` for the editor's suggestions.
- Go 1.20 compatible (no `slices`, `maps`, builtin `min`/`max`).

## 2. State

- `state.Source`: `ImportRules []importrules.RawRule` (json `import_rules`,
  omitempty), `ImportRulesEnabled *bool` (json `import_rules_enabled`,
  omitempty; nil = true). The state package must not import config:
  store rules as `json.RawMessage` items in state, decode in config.
- `state.Node`: `RuleChanges []string` (`rule_changes`, omitempty),
  `DisabledByRule bool` (`disabled_by_rule`, omitempty).
- `MergeSubscriptionNodes`: after carrying `Enabled` from the old node,
  apply the rule outcome carried on the fresh node (enable/disable wins);
  a node previously `DisabledByRule` with no rule now → back to enabled.

## 3. Application point

- The fetch service, after `MaterializeSubscriptionBody` and before
  `MergeSubscriptionNodes`: if the subscription has usable rules and the set
  is on, run `ApplyToBody` on every non-unsupported `res.Nodes[i].Body`,
  set body, `RuleChanges`, pending enable/disable for the merge.
- Folders filled from a subscription (`MergeFolderNodesFromSubscription`):
  not touched.
- Core verdict: nothing to add — `CarryCoreVerdict` already compares bodies.
- Replace on `tag`: the patched `tag` of the body becomes the node's display
  name for emission (the path of `applyCanonicalDisplay` /
  `applyEmissionTagMachine`), `Node.Tag` (identity, merge key, NodeLink)
  stays raw. Check that the build does not overwrite it with `node.Tag`.

## 4. UI — `ui/configurator/tabs`

- `source_import_rules_tab.go`: tab «Import rules» for subscription sources
  in `source_edit_window.go` (after Settings), working copy, banner with
  «Update now» (calls the existing subscription update action).
- `source_import_rule_editor.go`: editor window (Rule / Matches tabs),
  editable selects for paths, Save gated by `InvalidReason`, unsaved-changes
  dialog as in other windows.
- Node window: trail line under the subscription note; list tooltip
  «Disabled by import rule».
- Strings via `locale.T` + `bin/locale/ru.json`.

## 5. Backup — `core/backup`

- `file_keys_10.go`: remove `import_rules`, `import_rules_enabled` from the
  LxBox-only ignored keys of `subscription`.
- Decode → state (replace list on merge import), export from state.
- Invalid rule on import → warning `backup_import_rule_invalid`.

## 6. Contract

- `schema/backup.schema.json`: descriptions «Support: both», launcher
  behaviour; `docs/BACKUP.md` §2 rows; `registry/backup_warnings.json` new
  code; corpus `v10_lxbox_fields` launcher expectation.
- `contract/VERSION` 1.1.225 → 1.1.226, changelog in `contract/README.md`,
  paragraph in `contract/TASKS_LXBOX.md`.

## 7. Test (one, data-critical)

`TestImportRules_SubscriptionToBuiltOutbound` in `core/config`: body with
vless nodes (port 52006, no SNI) → materialize → rules → merge → build;
outbound has `tls.server_name`; second identical fetch — body unchanged, no
accumulation; Disable+Enable order respected.

## 8. Docs

`docs/release_notes/upcoming.md` (EN + RU), `SPECS/features/subscriptions.md`,
`docs/ARCHITECTURE.md` (application point in the fetch flow).
