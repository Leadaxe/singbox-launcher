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
     │   ApplyTemplateWithVars(runtime.GOOS) → effective Config sections
     │   SubstituteVarsInJSONCanonWarnings(target):
     │     · resolves "@var" placeholders across the whole JSON tree
     │     · handles the "#if" construct (map-spread + array-element),
     │       runtime globals @runtime.platform / @runtime.arch
     │   LoadPresets + filterPresetsByPlatform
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
     │     SourcesBase = sources as read from the file       │  ◄── for Save, §2
     │     MigrateSettingsVarsFromConfigParams (one-shot)    │
     │     restoreConfigParams + restoreDNS                  │
     │     restoreCustomRules + restorePresetRefs            │
     │       rule targets stay as in the file; the build     │
     │       leaves out a rule whose target is a             │
     │       subscription node or is gone, Final names it    │
     │       route.final stays too, also on a switched-off   │
     │       Direction; the build switches such a target to  │
     │       the template's required Direction (proxy-out),  │
     │       a saved reject, drop or block to block-out and  │
     │       direct to direct-out; Final names it; if the    │
     │       replacement is unusable too, the build stops    │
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
UI renders (Sources / Directions / Rules / DNS / Settings / Final tabs)
```

From here on the model is read and changed only on the UI thread; background work
takes a snapshot of it ([ARCHITECTURE.md](ARCHITECTURE.md), §6.2). While the window is
open, a write of the same state from elsewhere makes it ask "Reload settings /
Keep mine".

The key point: `SyncOutboundsWithTemplate` on Load performs
**adopt-on-first-sync** — an old state (where preset-added outbounds
lived as ordinary globals) gets the correct `Ref` without any user
intervention. The same happens when a preset is switched on while its group
lives as the user's own Direction. What differs from the preset's body stays
on top as the USER patch (`bindDirectionToBase`, shared with the migration).

**The [SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md) migration** runs in `presenter.LoadState`, right before the sync; the headless
paths call the same pair (`core/rebuild_snapshot.go`, `core/config_service.go`). A legacy [SPEC 057](../SPECS/057-R-C-OUTBOUNDS_PRESET_BINDING/SPEC.md)
state stores a template-derived outbound with an empty `ref` and a snapshotted
body — `MigrateOutboundsToReferencedShape` converts such entries into the
referenced shape (`ref="#TEMPLATE#"` plus the diff over template defaults in
`updates[].patch` with `ref="#USER#"`). The migration is idempotent; entries
with no template match (true direct outbounds) are left alone.

---

## 2. Save flow

`model.WizardModel` → `state.json`. The state is collected and returned to the model
on the UI thread; only the write runs in the background.

```
Save button                                   (UI thread)
     │   SyncGUIToModel, validation of DNS and sources
     ▼
presenter.prepareSave
     │   CreateStateFromModel:
     │     canonical Sources / Directions        ParserConfig stays empty
     │     ReconcileRuleOrder + EmitStateRulesInAxisOrder → state.Rules
     │     ReconcileDNSRuleOrder + SyncDNSByOrderToState  → state.DNS
     │     state.SyncDNSOptionsWithActivePresets          preset DNS entries
     │     build.SyncOutboundsWithTemplate                preset outbounds, once
     │     state.ApplyRecordVars                          record vars without defaults
     │   + SourcesBase: the sources as the window read them
     ▼
pendingSave.write                             (background)
     │   state.SaveOver(path, state, base) — under the lock of the file:
     │     read the file as it is now
     │     fresh nodes, statuses, core verdicts → from the file
     │     the user's edits                     → from the window
     │     base == nil → the window is written as is
     │     marshalDisk (meta.version = 10)
     │     one-time copies: state.json.pre-058.bak, <state>.vN.bak
     │     temporary file → fsync → rename
     ▼
presenter.finishSave                          (UI thread)
     │   the model takes what was written; new nodes → parse again
     │   an edit made during the write stays; the window is unsaved
     ▼
this computer                          a machine
     │  marks "stale", StateChanged         │  model as written: nodes from the file
     │  RebuildConfigIfDirty                │  missing rule sets, build, core check
     ▼                                      ▼
bin/config.json (§3)                   the machine's config.json, waits for Deploy
```

Save As writes a named state and does not touch `config.json`. How other writers of
the state behave and in which order locks are taken —
[ARCHITECTURE.md](ARCHITECTURE.md), §5.3.

**Why one sync?** Only the canonical fields are saved. `ParserConfig` is a
projection that Load fills once; Save does not read it, so an outdated copy cannot
overwrite the fresh `updates[]`.

Older files (v2–v9) are read by `Load` and become v10 at the next Save.

---

## 3. Build flow

`state` + `template` → `bin/config.json`.

> The local `config.json` has one writer, `AppController.RebuildConfigIfDirty`. Why
> builds go one at a time, how a candidate is checked and what happens when the core
> rejects a node — [ARCHITECTURE.md](ARCHITECTURE.md), §6.3.

```
trigger: Save / Update / Start / Rebuild
     │
     ▼
AppController.RebuildConfigIfDirty    (not on the UI thread; no-op if clean and not forced,
     │                                 unless config.json is missing, the template was just
     │                                 downloaded or the nodes had to be loaded first)
     │   awaitTemplateRefresh; rebuildGate.enter — builds go one at a time
     │   state.Load, template
     │   buildSnapshotFromState — outbounds from nodes[], no network
     │     no enabled subscription has nodes → Update first
     │   ensureMissingRuleSets — download missing rule sets, 20 s at most
     │   StartBuildReportFromNodes — a new report attempt with the losses of the nodes
     │   stateBuildInputs → build.Inputs; BuildConfigReported → build.Build
     │   Inputs.Context → BuildContext{Template, Vars, Cache, DNS, Route, Preset}
     ▼
Resolvers  — pure functions over the state and the template
     │
     ├─► ResolveDNS(state, template, vars)        — pure func
     │     walk state.dns.servers[] kind switch
     │       template → resolve body from template.dns_options.servers[tag]
     │                  (catalog: emitted only when listed; required — always)
     │       preset   → resolve body from template.presets[id].dns_servers[local_tag] + substitute vars
     │       user     → body is already flat in the entry
     │     attach metadata: Source / Required / Locked / Active / Enabled
     │
     ├─► ResolveRouteTagged(state, template, …)   — pure func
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
     │                      Required / PresetLabel
     │
     ├─► PrepareOutboundsForGenerator ─────────────────────────────
     │   MigrateOutboundsToReferencedShape + SyncOutboundsWithTemplate
     │     brings the parserCfg view in line with the template and the
     │     enabled presets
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
     │     EmitSources (core/config/final_node_tags.go) hands out the final tags
     │             in one pass: folds take their names first, then the nodes in
     │             source order, a namesake gets "Name #2"; the Configurator
     │             learns the names from the same code
     │     `@name` in group options → values of Settings, once every group is
     │             expanded (DirectionBuildOptions.Vars); a value that does not fit is
     │             replaced with the template default and goes to the report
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
     │      │     sees the final tag set.
     │      └─ buildSection per key:
     │            outbounds → ApplyTLSTransforms → emit
     │            dns       → MergeDNSSection → MergePresetsIntoDNS
     │            route     → MergeRouteSection → mergePresetsIntoRouteNamed
     │                        → healRouteFinal → rules without a target are left out;
     │                        target and replacement both unusable —
     │                        RouteFinalUnavailableError, config.json stays as it was
     │
     └─ 3. concatenate sections into the final JSON
     ▼
coreRejectLoop: config.json.candidate-* → sing-box check
     │   the core named a node → switch it off, rebuild, check again;
     │     the switched-off nodes go to the current state.json by address
     │   accepted → rename the candidate to <DataDir>/bin/config.json,
     │              ClearConfigStaleSince, ConfigBuilt{OK: true}
     │   rejected → the previous config.json stays, ConfigBuilt{OK: false},
     │              the caller gets ConfigRejectedError
```

The Configurator builds with the same functions (Final, a machine's config), but from a
snapshot of its model: `SnapshotForBuild` → parse → `modelBuildInputs` →
`BuildConfigReported`. `TestBothBuildPathsAgree` compares the config and the report of
the two sources. This computer and every machine keep the report of their own last
build (`StartBuildReportFor`, `BuildReportFor`).

**Inputs of the build** (`build.Inputs`) — what the two sources fill in:

| Input | State file (`stateBuildInputs`) | Window model (`modelBuildInputs`) |
|---|---|---|
| Target | `meta` of the state | target of the window, for a machine with its folders |
| Settings values | `vars` of the state | `SettingsVars` with the scalars of the DNS tab |
| Nodes | emission from `nodes[]`, without comments | last parse of the model, node names kept as comments |
| Rules, DNS records | the state, brought to the record norms in memory | the model, converted the way Save does it |
| Default direction, default resolver | come as variables | the choice made in the window |
| Folder of rule sets for the core | none: the launcher's own | `ResourceDir` of the machine |

Everything derived from them — presets for the target OS, missing secrets, variable
declarations, the DNS library of the template, downloaded rule sets, switched-off
Directions — is computed once, in `Inputs.Context`.

**The resolver pattern** — `ResolveDNS`, `ResolveRouteTagged` and
`MergeOutboundUpdates` are pure functions without I/O. The UI and the build use the
same resolved view, so the preview does not differ from the config.

**Directions for the generator.** `buildSnapshotFromState`,
`UpdateConfigFromSubscriptions` and the parse of the Configurator prepare them with one
`build.PrepareOutboundsForGenerator`, on a one-off copy: the stack of edits is lost in
it, so the result never goes back to the state or the model. An empty list is filled
from the template.

### 3.1 DNS servers of the template ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md))

`dns_options.servers` of the template is a **catalog**, not the list.

- **Seeding.** `state.SeedDNSTemplateCatalog` runs wherever the state meets the
  template. A tag that `state.DNS.TemplateCatalog` has not seen gets a record
  `{kind: template, tag, enabled}`; a `required` server gets its record back
  whenever it is missing.
- **Deletion.** After that a catalog tag without a record means "deleted by the
  user": the build skips it and the Configurator does not restore the row.
- **Holders.** `state.DNSServerHolders` says who needs a server: final, the default
  resolver, a DNS rule, `rules[].dns`, a group, `domain_resolver`, an enabled preset,
  `required`. The DNS tab uses it to lock deletion, the backup import — to decide what
  to remove. `state.DNSServerDisableHolders` is the same list without groups: a group
  member may be switched off, the build drops it from the group and does not emit an
  empty group.
- **Backup.** The file carries `dns.template_catalog`. Import removes a template record
  whose tag is in the file's catalog but not in its list, if nobody holds it; resets
  a dangling `final` and default resolver; switches off an imported group without
  members. A file without a catalog is only merged.

### 3.2 Presets that loop over nodes ([SPEC 166](../SPECS/166-F-C-TEMPLATE_NODE_LOOPS/SPEC.md))

A preset with `for_each_node` or `for_each_node_do` is expanded by
`build.ExpandPresetForNodes` over the nodes left after the graph sanitizer
(`CollectPresetNodes`). `#filter` selects nodes. `for_each_node` repeats the body for
each node; `for_each_node_do` collects values into the preset's own `text_list`
vars and expands the body once, so a rule whose list came out empty is dropped. The
Configurator uses the same functions on the nodes of the last emission. The old key
`for_each` is a load error: the preset is skipped.

### 3.3 Record fields that reach presets

`skip_tailscale_presets`, `allow_local`, `allow_lan`, `allow_gateway`, `own_routes` of an own
server travel as one `configtypes.NodeRecordFlags`: record in the state →
`CanonicalNode` → `ParsedNode` → generation result → `template.PresetNode.Record` →
`@node.<field>` in the template. For subscription nodes the fields are empty.

- `tunnel-ingress` reads `allow_*` and rejects incoming connections from tunnels
  ([SPEC 170](../SPECS/170-F-C-TUNNEL_INGRESS/SPEC.md)).
- `tunnel-routes` gives a node with `own_routes` the networks and DNS its server
  announced ([SPEC 180](../SPECS/180-F-C-TUNNEL_ROUTES/SPEC.md)).

### 3.4 Template language and its warnings ([SPEC 143](../SPECS/143-F-C-TEMPLATE_CANON_WALKER/SPEC.md))

Every substitution goes through `template.SubstituteVarsInJSONCanonWarnings`: the main
config, `on_change.set`, preset bodies, template DNS servers. The rules are in
`contract/docs/TEMPLATE_LANG.md`. A value becomes a number only by the declared
`type: int`.

After substitution a fragment that lost its meaning is dropped with
`template_fragment_dropped`: a route rule without `outbound` and `action`, a DNS rule
without `server` and `action`, a `rule_set` without a source, a DNS server without an
address, a rule without conditions.

Warnings of the walker go to the build report as `template_degraded` and stand first:
a broken setting explains everything below it. They do not block Save. Warnings of
`on_change.set` and of the `parser_config` substitution go only to the log.

### 3.5 Config for the target core

A config is built for the core that will run it: the installed core for this
computer, the version from the passport for a machine (`build.CoreVersionForTarget`).
The same gates run again before sending to a daemon
(`config.GateConfigJSONForCore`), with the version asked anew. With an
unknown version nothing is dropped, except the cases named below.

| What | Rule |
|---|---|
| keys outside node bodies | `nodeflow.GateConfigForCore` drops keys newer than the core, by `contract/registry/core_config.json` |
| keys inside node bodies | `nodeflow.GateForCore`, by `min_core` and `platform` of the registry; a node the core cannot run at all is dropped (`NodeCoreRefusal`) |
| TUN stack ([SPEC 215](../SPECS/215-F-N-TUN_STACK_GO/SPEC.md)) | for a core 1.15 and newer `gvisor`, `mixed` and an unset value are written as `go`; a 1.14 core never gets `go`. The state keeps `gvisor`, which both understand |
| fast fail | `lx.fast_fail` and `tcp_lookahead` of the `sniff` rule are written and dropped only as a pair, for lx cores not older than `nodeflow.FastFailMinCore`; an unknown version gets neither |
| rules | foreign keys of `reject` and `route-options` are dropped; the Tailscale sniffer gets the name the core knows; of `fragment` + `record_fragment` a core that refuses the pair gets only `record_fragment` |
| WARP MASQUE ([SPEC 217](../SPECS/217-F-N-WARP_MASQUE_CLIENT/SPEC.md)) | the state stores a `masque` outbound; for a core from `1.15.0-lx.1-rc.6` the last step over the nodes writes it to `endpoints[]` as `masque-client` (`nodeflow.PromoteNodes`, table `successor` of the registry). A setting with no counterpart is left out with a line in the log, the node stays; a node the table cannot express is dropped (`masque_core_unsupported`): that core has no old type. Before sending to an older or unknown core the same table is read backwards (`nodeflow.DemoteNodes`) |
| `urltest` modes ([SPEC 195](../SPECS/195-F-C-URLTEST_MODES_CORE_LX40/SPEC.md)) | the state stores `fastest`, `balancer`, `hold`, `failover`; `hold` is written as `fastest` + `tolerance: false`; an older core gets its own names (`nodeflow.DowngradeGroupModesRaw`); with an unknown version only `balancer` becomes `round_robin`, a name both cores know |

The saved rule and the saved setting do not change. `config_core_version` in
`settings.json` is the core `config.json` was built for: another core at start
means a rebuild. After Deploy the machine's built config is replaced with what was
sent, so that the checksums match.

**Root sections without a builder** (`log`, `certificate`, `experimental`, the fork's
`lx`) go from the template as they are, after substitution; a section left empty is
not written. This is the only channel for `lx.masque.*` and `lx.wg.*`. The
WireGuard idle keys are never written: desktop cores are built without them and
refuse them at start ([SPEC 138](../SPECS/138-F-C-LX_WG_IDLE_KEYS/SPEC.md)).

### 3.6 Large subscriptions ([SPEC 197](../SPECS/197-F-C-PERF_LARGE_SUBSCRIPTIONS/SPEC.md))

Three in-process caches keep a build on thousands of nodes cheap; its result does
not depend on them:

- a node body that the registry check found clean is not checked again
  (`core/config/clean_verdict_cache.go`); only the "clean" outcome is remembered;
- filter regular expressions are compiled once;
- a node's fields for `@node` are computed once per build (`template.MemoizeNodeScopes`).

The server list reads the proxy list without copying (`APIService.ProxiesViewIn`):
that list is only replaced whole, never edited in place.

### 3.7 Links lxbox:// ([SPEC 220](../SPECS/220-F-N-RULE_LINKS/SPEC.md))

`core/backup/rules_link.go` reads and writes a rules file and the link
`lxbox://rules/`. `PlanRulesImport` decides what comes in through the same record path
as the backup import; `core.FetchRulesFile` downloads the `https://` form (5 MB,
30 seconds). The Rules tab shows the plan and only then appends the rules to the
model.

`core/lxboxlink` splits every `lxbox://` link into an action and data and reads
`sub` (a subscription address and a name) and `node` (text for the source parser);
the norm is `contract/docs/BACKUP.md` §13. A clicked link reaches the process as an
Apple Event (macOS) or as `-link` of a new process, which passes the text to the
running launcher (`internal/linkscheme`) and exits. `core.LinkInbox` holds it until
the window is ready; `ui/configurator.OpenLink` opens or raises the local
Configurator without touching its unsaved changes. The confirmation dialog
(`source_link_dialog.go`) is the only way on to `AppendNamedSources`, the path of
the Add button; a link pasted into the Add field goes through it too.

---

## 4. Preset toggle flow

The user clicks the checkbox on a preset row in the Rules tab → an eager state
mutation plus a UI refresh, without a full re-render.

```
UI: Rules tab — checkbox toggle on a preset row
     │   handler in rules_unified_rows.go
     ▼
mutate model:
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
     ├─► business.SyncPresetDirections — over model.GlobalOutbounds
     │     then model.BumpRevision and InvalidateNodePool: a preset group takes
     │     its name before the nodes, so the "#2" numbers and the Sources list
     │     are recomputed
     │
     ├─► refresh Directions tab UI
     │     collectRowsForUI reads state directly
     │     preset rows are shown with 🔒 + the preset label
     │     records by reference with the user's edit show ✏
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

The outbound Edit dialog handles three classes of entry (direct / referenced
template / referenced preset) and stores the user's edit as a field-level diff over
the merged base.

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
     │     a deleted options key is written as null; a renamed entry becomes direct
     │   case direct (ref=""):
     │     the body is overwritten directly; for a preset group that became an own
     │     record, deleted options keys and a full clear stay as a #USER# mark
     │     in updates[]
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
| Package inventory (by layers L0–L7) | [ARCHITECTURE_PACKAGES.md](ARCHITECTURE_PACKAGES.md) |
| Release notes v0.9.6 (preset-binding terminology) | [release_notes/0-9-6.md](release_notes/0-9-6.md) |
