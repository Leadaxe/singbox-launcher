# TASKS 213 — Import rules of a subscription

## 0. Agreement
- [x] Owner agrees on the window (SPEC §4) and §9 questions — 17.12.2026

## 1. Engine
- [x] `core/config/importrules`: model, legacy form, validity, paths, apply, field paths

## 2. State and application
- [x] `state.Source` rule fields, `state.Node` trail / disabled-by-rule
- [x] Apply in the fetch flow before merge; merge respects rule enable/disable

## 3. UI
- [x] Tab «Import rules» with banner and Update now
- [x] Rule editor window with Matches preview
- [x] Trail in the node window, tooltip reason in the node list
- [x] `bin/locale/ru.json`

## 4. Backup and contract
- [x] Import / export of `import_rules`, `import_rules_enabled`; `backup_import_rule_invalid`
- [x] Contract: schema, BACKUP.md, registry, corpus, VERSION 1.1.226, changelog, TASKS_LXBOX paragraph

## 5. Check and close
- [x] `go build ./...`; `TestImportRules_SubscriptionToBuiltOutbound`
- [x] CI `gh workflow run ci.yml --ref develop -f run_mode=tests` green
- [ ] #169 scenario checked by hand (owner) — SPEC §8.1
- [x] `docs/release_notes/upcoming.md`, `SPECS/features/subscriptions.md`, `docs/ARCHITECTURE.md`
- [ ] IMPLEMENTATION_REPORT.md, folder → `213-F-C-…`
