# Data flow

**🌐 Language**: English | [Русский](DATA_FLOW.ru.md)

Summary diagrams of the Configurator's load / save / build / preset-toggle flows
and the single build path. A companion to
[WIZARD_STATE.md](WIZARD_STATE.md) and [TEMPLATE_REFERENCE.md](TEMPLATE_REFERENCE.md)
(those specify the state and template sections; this one shows how they move
together over time).

---

## 1. Load flow

`state.json` + `wizard_template.json` → `model.WizardModel` (in-memory) → UI.

```
launcher start
     │
     ▼
AppController.StartTemplateRefresh → RefreshTemplateIfStale   (background)
     │   compare Settings.LastTemplateLauncherVersion vs constants.AppVersion
     │   older → download the pinned template and replace the file in DataDir
     │           atomically; on failure the installed file stays in use
     │           (dev AppVersion — skipped; a template shipped for exactly
     │           this version is kept without a download)
     │   builds wait for it: awaitTemplateRefresh
     ▼
core/template.LoadTemplateData(paths.Layout)
     │   ResolveTemplate: DataDir/bin or AppDir/bin (TEMPLATE_REFERENCE.md §8)
     │   read JSON
     │   ValidateWizardTemplate (including the #if construct and outer @-only)
     │   ApplyParams(runtime.GOOS) → effective Config sections
     │   SubstituteVarsInJSONCanonWarnings(target):
     │     · resolves "@var" placeholders across the whole JSON tree
     │     · handles the "#if" construct (map-spread + array-element),
     │       runtime globals @runtime.platform / @runtime.arch
     │   ParsePresets + filter platforms
     ▼
model.TemplateData (immutable; each build and each Configurator window reads the file again)
     │
     ▼─── path A: state.json exists ─────────────────────────┐
     │                                                       │
     │   core/state.Load(path)                               │
     │     probe meta.version                                │
     │     parseV8 / migrateV7DocToV8 → parseV8              │
     │     parseV6Legacy / parseV5Legacy /                   │
     │       parseLegacyAndMigrate                           │
     │     legacyDevDNSToOptions (if dev-shape `dns.{...}`)  │
     │   → State {Sources, Directions, Rules, DNS, Vars}     │
     │                                                       │
     │   presenter.LoadState(stateFile)                      │
     │     restoreParserConfig (Sources, GlobalOutbounds)    │
     │     MigrateSettingsVarsFromConfigParams (one-shot)    │
     │     restoreConfigParams + restoreDNS                  │
     │     restoreCustomRules + restorePresetRefs            │
     │     build.MigrateOutboundsToReferencedShape           │  ◄── one-shot
     │       (&model.GlobalOutbounds, Rules, template)       │      empty Ref + tag in template
     │     build.SyncOutboundsWithTemplate                   │  ◄── adopt-on-first-sync
     │       (Rules, &model.GlobalOutbounds, presets, tags)  │      legacy → preset-bound
     │     model.BumpRevision                                │
     │                                                       │
     │   model.WizardModel populated                         │
     │                                                       │
     ▼─── path B: state.json missing (fresh install) ───────┤
     │                                                       │
     │   business.LoadConfigFromFile                         │
     │     template.parser_config only                       │
     │   initializeWizardContent                             │
     │     InitializeTemplateState                           │
     │     ApplyWizardDNSTemplate (if DNS empty)             │
     │                                                       │
     ▼───────────────────────────────────────────────────────┘
     │
     ▼
SyncModelToGUI + RefreshOutboundOptions
     │
     ▼
UI renders (Sources / Directions / Rules / DNS / Settings tabs)
```

The key point: `SyncOutboundsWithTemplate` on Load performs
**adopt-on-first-sync** — an old state (where preset-added outbounds
lived as ordinary globals) gets the correct `Ref` without any user
intervention.

**The [SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md) migration** runs in `presenter.LoadState`, right before the sync; the headless
paths call the same pair (`core/rebuild_snapshot.go`, `core/config_service.go`). A legacy [SPEC 057](../SPECS/057-R-C-OUTBOUNDS_PRESET_BINDING/SPEC.md)
state stores a template-derived outbound with an empty `ref` and a snapshotted
body — `MigrateOutboundsToReferencedShape` converts such entries into the
referenced shape (`ref="#TEMPLATE#"` plus the diff over template defaults in
`updates[].patch` with `ref="#USER#"`). The migration is idempotent; entries
with no template match (true direct outbounds) are left alone.

---

## 2. Save flow

`model.WizardModel` → `state.json` (atomic write).

```
trigger: Save button / autosave hook
     │
     ▼
presenter.CreateStateFromModel(comment, id)
     │   SyncGUIToModel                       — flush GUI widget values into model
     │   build WizardStateFile                — canonical Sources / Directions (ParserConfig stays empty)
     │   extractConfigParams                  — always empty (the values live in state.vars)
     │
     │   ReconcileRuleOrder(model)            — collapse RuleOrder vs PresetRefs/CustomRules
     │   EmitStateRulesInAxisOrder + CarryRuleMetadata — produces state.Rules (UI order, keeps id/name)
     │
     │   ExtractTemplateDNSTags(TemplateData)
     │   ReconcileDNSRuleOrder + SyncDNSByOrderToState — DNS UI list → state.DNS.servers/rules
     │
     │   state.SyncDNSOptionsWithActivePresets — ensure kind=preset DNS entries match active preset-refs
     │     (state.Rules, &state.DNS, presetMap)
     │   applyPresetEnabledOverrides          — UI toggle for kind=preset → entry.Enabled
     │
     │   build.SyncOutboundsWithTemplate      — ONCE, on the canonical view
     │     state.Directions                    (ParserConfig is a Load-only projection)
     │
     ▼
state.State.Save(path)
     │   meta.version = 10                    — Save does not read ParserConfig
     │                                          (no reverse sync; mutations go to canonical fields)
     │   hasReferencedOutbounds(s) ? maybeBackupSPEC058(path) : skip
     │                                          ◄── one-shot copy state.json.pre-058.bak
     │                                          (on the first save after the migration)
     │   marshalDisk                          — single canonical write path
     │                                          (meta.version=10, schema={name: sources_v10, min_reader: 10})
     │   keepPreV9File                        — one-shot copy of a pre-v10 file (.v9.bak / .v8.bak / …)
     │
     │   atomic write: open .tmp, write+fsync, Rename .tmp → path, fsync(dir)
     ▼
disk: <DataDir>/bin/wizard_states/state.json
```

**Why one sync?** Save serializes only the canonical fields. `ParserConfig`
is a read-only projection that Load fills once (`syncLegacyFromCanonical`);
Save does not read it, so syncing `state.Directions` is enough and nothing
copies a stale view back over the fresh `updates[]`.

Save always writes the canonical v10 shape. Older files (v2–v9) are read by
`Load` (`load_router.go` → `parseV8` / `migrateV7DocToV8` / `parseV6Legacy` /
`parseV5Legacy` / `parseLegacyAndMigrate`) and normalized into `State`; the
next Save rewrites them in the v10 layout.

---

## 3. Build flow

`state` + `template` → `bin/config.json` (sing-box-compatible).

> **Single-writer invariant (ADR-070-4).** `config.json` has **exactly one writer**:
> `AppController.RebuildConfigIfDirty`. The assembled JSON goes to its own `config.json.candidate-*`,
> the core checks it, and only an accepted candidate is renamed to `config.json`
> (`coreRejectLoop`, `core/rebuild_corereject.go`).
> `Start()` rebuilds before launching sing-box (pre-start hook, [SPEC 068](../SPECS/068-Q-C-CODE_THREAT_MODEL/SPEC.md) dirty
> markers); `Update()` auto-rebuilds on cache-refresh success; `RebuildConfigIfDirty`
> noop-skips when clean and not forced. Neither `Start` nor `Update` writes
> `config.json` directly. See [ARCHITECTURE.md §6.3 / §7](ARCHITECTURE.md).

```
trigger: app start / config dirty / explicit rebuild
     │
     ▼
core.AppController.RebuildConfigIfDirty  (sole config.json writer; noop if clean & not forced)
     │   assembles BuildContext{Template, Vars, Cache, DNS, Route, Preset}
     │   via buildContextFromState
     ▼
core/build entry (BuildConfig)  — pure function over BuildContext
     │
     ├─► ResolveDNS(state, template, vars)        — pure func
     │     walk state.dns.servers[] kind switch
     │       template → resolve body from template.dns_options.servers[tag]
     │                  (catalog: emitted only when listed; required — always)
     │       preset   → resolve body from template.presets[id].dns_servers[local_tag] + substitute vars
     │       user     → body is already flat in the entry
     │     attach metadata: Source / Required / Locked / Active / Enabled
     │
     ├─► ResolveRouteTagged(state, template, …)   — pure func; ResolveRoute is a wrapper
     │     with fewer parameters
     │     walk state.rules[] kind switch
     │       preset → resolve via template.presets[id].rules (expand + tag prefix)
     │       inline, srs → emitUserRule (rule_tree_emit.go): body is a tree of
     │                conditions; every `refs` inside it becomes `rule_set` tags,
     │                one rule_set per file; + outbound
     │
     ├─► MergeOutboundUpdates(ob, template)       — pure func
     │     per-entry resolver (UI preview / dialog Edit); build runtime
     │     calls MergeOutboundUpdatesInPlace below over the whole parserCfg
     │     for each outbound entry: lookup base by Ref (resolveBaseBody)
     │       ref=""           → direct entry, body inline in state
     │       ref="#TEMPLATE#" → template.parser_config.outbounds[tag]
     │       ref=<preset_id>  → template.presets[id].outbounds (mode=add)
     │     applyUpdatesToBase(base, Updates[]) → merged body
     │       preset patches in rule order, the USER patch (ref="#USER#") last
     │     attach metadata: IsDirect / IsTemplate / IsPreset / HasUserPatch /
     │                      HasPresetUpdates / Required / PresetLabel
     │
     ├─► (headless paths only) ────────────────────────────────────
     │   MigrateOutboundsToReferencedShape + SyncOutboundsWithTemplate
     │     ensures the parserCfg view is in sync (defensive — UI paths
     │     already synced it in CreateStateFromModel)
     │   MergeOutboundUpdatesInPlace(parserCfg, template)
     │     resolves the template body for referenced entries
     │     and takes the inline one for direct; then applies the Updates[] stack
     │     in order (preset patches → USER patch). The generator knows neither
     │     Ref nor Updates.
     │
     ▼
GenerateOutboundsFromParserConfig
     │     consume merged parserCfg.Outbounds[]
     │     pass 0: direction twins — expand `auto` into `<tag>-auto`
     │             (core/config/direction_twins.go); an empty
     │             Direction falls back to [block, direct]
     │     resolve filters / addOutbounds / preferredDefault
     │     append per-source proxies (from materialized nodes[])
     │     materialize chain sources into one `type: chain` node each
     │             (core/config/chain_nodes.go); a chain failing
     │             ChainEmitError does not become a node at all — the core
     │             rejects the whole config over one bad chain
     ▼
BuildConfig (core/build/build.go) — three steps, pure over BuildContext
     │
     ├─ 1. effectiveConfig(template, vars, target)
     │      GetEffectiveConfigFor; on failure falls back to the pre-cached
     │      td.Config/td.ConfigOrder plus a warning in Result.Validation;
     │      gateConfigForTargetCore then drops the keys the target core rejects
     │
     ├─ 2. buildOrderedSections(ctx, cfg, order)
     │      ├─ sanitizeOutboundGraph(ctx.Cache, finalOutboundTags)
     │      │     ONE pass over every edge kind (group member / detour /
     │      │     chain position) BEFORE the section walk, because
     │      │     `endpoints` precedes `outbounds` in the template and a
     │      │     per-section cleanup would not see a cross-section
     │      │     reference. Dangling refs, cross-edge cycles, emptied
     │      │     groups and chain invariants degrade ONE element with a
     │      │     warning instead of handing the core a config it rejects
     │      │     outright. Mutates finalOutboundTags, so the route section
     │      │     sees the final tag set. Skipped when ForPreview.
     │      └─ buildSection per key:
     │            outbounds → ApplyTLSTransforms → emit
     │            dns       → MergeDNSSection → MergePresetsIntoDNS
     │            route     → MergeRouteSection → MergePresetsIntoRoute
     │
     └─ 3. concatenate sections into the final JSON
     ▼
coreRejectLoop: config.json.candidate-* → sing-box check
     │   the core named a node → disable it in state.json, rebuild, check again
     │   accepted → rename the candidate to <DataDir>/bin/config.json
     │   rejected → the previous config.json stays, ConfigBuilt{OK: false},
     │              the caller gets ConfigRejectedError
```

Core-version gates, the TUN stack, the fast reject, auto-group modes, preset
loops over nodes and the DNS mirrors of rules are described in
[ARCHITECTURE.md](ARCHITECTURE.md), §7.

**The resolver pattern** — `ResolveDNS` / `ResolveRoute` (plus
`MergeOutboundUpdates` for outbounds) are pure functions with no I/O. The UI
render and the build emit consume the very same resolved view → no divergence
between the preview and the final config.

**Headless vs UI paths.** In a UI session `CreateStateFromModel` has already
synced the state before Save, and the build only reads. On headless paths
(`buildSnapshotFromState`, `UpdateConfigFromSubscriptions`, `ParseAndPreview`) the
state is read from disk, the sync is called defensively, and then
`MergeOutboundUpdatesInPlace` runs for the generator.

---

## 4. Preset toggle flow

The user clicks the checkbox on a preset row in the Rules tab → an eager state
mutation plus a UI refresh, without a full re-render.

```
UI: Rules tab — checkbox toggle on a preset row
     │   handler in rules_unified_rows.go (a one-liner after the refactor)
     ▼
mutate model:
     state.Rules = update Enabled flag
     PresetRefs[i].Enabled = new value
     │
     ▼
presenter.RefreshAfterPresetToggle()
     │
     ├─► RefreshDNSListAndSelects
     │     re-render the DNS tab list (if open): the renderer shows the DNS
     │     servers and rules of the enabled presets; the records themselves are
     │     created and removed on Save (state.SyncDNSOptionsWithActivePresets)
     │     refresh the DNS dropdowns (Final / DefaultDomainResolver / per-rule server)
     │
     ├─► build.SyncOutboundsWithTemplate — over model.GlobalOutbounds
     │     then model.BumpRevision: derived views are recomputed by revision
     │
     ├─► refresh Directions tab UI
     │     collectRowsForUI reads state directly
     │     preset rows are shown with 🔒 + the preset label
     │     globals with updated filters show "⚠ modified by N preset(s)"
     │
     └─► RefreshOutboundOptions
           rebuild the per-rule outbound dropdowns in the Rules tab
           (newly preset-added tags appear; disabled ones vanish)

  ▲
  │
  MarkAsChanged → the Save button becomes enabled
```

Eager sync (rather than lazy, on Save) exists because the user must see the
effect immediately: a DNS server was added to the list, a new outbound appeared,
the rule dropdowns changed. Without it, the DNS and Directions tabs would show a
stale state until Save.

---

## 5. Edit dialog flow ([SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md))

Since [SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md) the outbound Edit dialog handles three classes of entry (direct /
referenced template / referenced preset) and stores the USER edit as a
field-level diff over the merged base.

```
Open Edit dialog (Directions tab → Edit button)
     │
     ▼
ResolveMergedOutbound(state, template, tag)
     │   case ref="":          merged_base = the body inline in state
     │   case ref="#TEMPLATE#": merged_base = template.parser_config.outbounds[tag]
     │                                       + apply every active preset patch
     │   case ref=<preset_id>: merged_base = template.presets[id].outbounds(tag)
     │                                       + apply every active preset patch
     │   displayBody = merged_base + apply the existing USER patch (if any)
     ▼
populate the form fields from displayBody
     │
     │   the user edits filters / options / addOutbounds / ...
     │
     ▼
[switching between the Settings tab ↔ JSON tab]
     │   syncFormToRaw(): shows the save shape (thin for referenced —
     │     only the diffed fields; the full body for direct)
     │   syncRawToForm(): takes the raw JSON and re-merges it with the template
     │     body for referenced entries → the populated form shows the merged view
     │
     ▼
Save → applyEditedConfig
     │   form_value = the body assembled from the form
     │   case referenced (ref != ""):
     │     USER_patch = field_diff(form_value, merged_base)
     │     if the diff is empty → drop the existing USER patch (a no-op Save)
     │     else replace the USER patch in updates[] (always one, always last)
     │   case direct (ref=""):
     │     the body is overwritten directly (no diff, no USER patch)
     │
     ▼
MarkAsChanged → the Save button becomes enabled
```

`syncFormToRaw` / `syncRawToForm` are critical to the two-tab UX: the state
stores the thin shape, yet the Settings tab shows the user a merged view. The
re-merge on every switch guarantees the form always shows what will actually be
emitted, not a stale snapshot.

---

## 6. Cross-references

| Aspect | Document |
|--------|----------|
| What lives in state.json, which kinds, schema v10 | [WIZARD_STATE.md](WIZARD_STATE.md) |
| What lives in wizard_template.json, presets / vars / required | [TEMPLATE_REFERENCE.md](TEMPLATE_REFERENCE.md) |
| Syntax reference — preset / template var | [WIZARD_TEMPLATE.md](WIZARD_TEMPLATE.md) |
| Overall application architecture (layers, events, ADRs) | [ARCHITECTURE.md](ARCHITECTURE.md) |
| Per-package / per-file inventory (by layers L0–L7) | [ARCHITECTURE_PACKAGES.md](ARCHITECTURE_PACKAGES.md) |
| Release notes v0.9.6 (preset-binding terminology) | [release_notes/0-9-6.md](release_notes/0-9-6.md) |
