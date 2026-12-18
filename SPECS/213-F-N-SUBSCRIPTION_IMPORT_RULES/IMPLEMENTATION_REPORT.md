# IMPLEMENTATION REPORT 213

Date: 19.12.2026.

## Done

- Engine `core/config/importrules`: rule model (contract form, legacy form,
  unknown keys kept), validity, paths in the node JSON, replace / enable /
  disable, trail, field paths for the editor.
- `config.ApplyImportRules` in `refreshOneSubscriptionSource` between the parse
  and the merge; `state.MergeSubscriptionNodes` applies the enable/disable
  verdicts over the manual marks.
- State: `import_rules`, `import_rules_enabled` on the subscription,
  `rule_tag`, `rule_changes`, `disabled_by_rule` on its nodes,
  `update_status.import_rules_applied`.
- The final tag outside the build goes through `Source.NodeEmitTag`, so a
  renamed node has one name in the config, the lists and the Tailscale state
  directory.
- UI: tab «Import rules», rule window with Matches, trail in the node window,
  «Disabled by import rule» in the node tooltip; strings translated.
- Backup: both keys on import and export; `backup_import_rule_invalid`.
  Contract 1.1.226.

## Checked

- `go build ./...`; `TestImportRules_SubscriptionToBuiltOutbound`; by name in
  `core/backup`: `TestBackupCorpus`, `TestLxBoxSideFieldsLeaveStateUnchanged`,
  `TestSource10CoversStateSourceKeys`, `TestRoundTrip10ByteIdentical`,
  `TestRoundTripAllEntitiesByteIdentical`.
- Not checked: the tab and the rule window on the screen, a live provider
  (SPEC §8.1).

## Facts worth keeping

- The preview works on the stored, already fixed bodies: a rule that has
  already been applied shows «no change».
- New state of a node set by rules goes to `NodeRuleMarks`: it is dropped when
  the node is copied out of the subscription.
