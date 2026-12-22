# Per-package inventory

**🌐 Language**: English | [Русский](ARCHITECTURE_PACKAGES.ru.md)

> Companion to **[ARCHITECTURE.md](ARCHITECTURE.md)** (§8). One-line responsibility
> per package + key files with one-line purposes, grouped by layer L0–L7. Reflects
> the **current** post-SPEC-070 file layout (the monolith splits are landed). Test
> files (`*_test.go`) are omitted from the per-file lists.

Legend for layer headers matches ARCHITECTURE.md §2.

---

## L0 — platform (`internal/platform`)

**Responsibility:** OS abstraction behind one interface — power sleep/wake, HWID
device info, process enumeration, WinTun ghost-adapter cleanup, canonical filesystem
path getters. Platform-tagged files (`*_darwin.go`/`*_linux.go`/`*_windows.go`/
`*_stub.go`); no upward imports.

| File | Purpose |
|------|---------|
| `platform_common.go` | Shared path getters (config.json, wizard_template.json, `bin/wizard_states`, rule-sets, subscriptions) — single source of truth for filesystem layout. |
| `platform_darwin.go` / `platform_linux.go` / `platform_windows.go` | Per-OS path roots, tray/Dock specifics, console-ctrl send (Windows). |
| `power_darwin.go` / `power_linux.go` / `power_windows.go` / `power_stub.go` | Sleep/wake event subscription (IOKit / logind DBus / WM_POWERBROADCAST) + `IsSleeping`/`PowerContext` state; stub = no-op fallback. |
| `device_info_darwin.go` / `_linux.go` / `_windows.go` | HWID extraction (sw_vers / `/etc/os-release` / wmic), cached per process. |
| `proclist.go` + `proclist_darwin.go` / `_linux.go` / `_windows.go` | Cross-platform process enumeration interface + `ProcessEntry` (Traffic Profiler picker). |
| `wintun_cleanup.go` / `wintun_cleanup_other.go` | Shared ghost-adapter mode constants + `ghostTunDecision` pure predicate (platform-agnostic, unit-tested). |
| `wintun_cleanup_windows_device.go` | [SPEC 065](../SPECS/065-B-C-CLEANUP_GHOST_WINTUN_ADAPTERS/SPEC.md): SetupAPI device enumeration + `DIF_REMOVE` of phantom adapters. |
| `wintun_cleanup_windows_nla_profiles.go` / `_nla_sigs.go` | NLA network-profile / signature cleanup. |
| `wintun_cleanup_windows_syscall.go` | Lazy DLL bindings + GUID constants shared by the cleanup files. |
| `fs_unix.go` / `fs_windows.go` | Atomic-write / fsync filesystem helpers per OS. |
| `dock_handler.go` / `dock_handler_stub.go` | macOS Dock hide; stub elsewhere. |
| `privileged_darwin.go` / `privileged_stub.go` | macOS privileged execution via AEWP ([SPEC 137](../SPECS/137-F-C-CLASSIC_TUN_ROOT_OWNED_CORE/SPEC.md)): the TUN start of the root-owned core copy through `env -i` + a constant `sh` body, the core log `/Library/Logs/sing-box-lxd/classic.log` (root-owned folder, file owned by the launcher user `0600`) prepared and rotated by the same body (137.1), kill / pkill by absolute path without a shell, the authorization-lifetime flag `privilegedAuthReuse`; stub elsewhere. |
| `elevation.go` / `elevation_windows.go` / `elevation_other.go` | **[SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md).** `IsElevated` (`TokenElevation` or membership in Administrators, once per process), `ElevationAsksOtherAccount`, `AdminCleanupTasks`; `RunElevated` — `ShellExecuteExW` `runas` returning `*ElevatedProcess` (pid, `Wait`, `Close`; reused by [SPEC 141](../SPECS/141-F-C-DAEMON_MODE_WINDOWS/SPEC.md)), `ErrElevationCancelled`; `WaitForProcessExit` for `-handoff`. Off Windows: `euid == 0` and "not supported". |
| `autostart.go` / `autostart_windows.go` / `autostart_other.go` | **[SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md) §8.** `HKCU\…\Run\singbox-launcher` value: `"<exe>" -tray [-start]` format and parsing (common), registry read/write/delete (Windows). |
| `singbox_exec_path.go` | Resolve the sing-box executable path: `SINGBOX_LAUNCHER_CORE` → `DataDir/bin` → `AppDir/bin` → `PATH` ([SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md) §3.3; unified across platforms, `PATH` last everywhere — previously Linux-only and first). |

### `internal/paths` ([SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md))

**Responsibility:** resolves the AppDir/DataDir/LogDir data-directory layout — a
package-leaf (stdlib + `internal/constants` only) sitting **below** `internal/platform`,
which imports it, so it stays importable from `main`, tests and every layer without
cycles.

| File | Purpose |
|------|---------|
| `paths.go` | `AppDir`/`DataDir`/`LogDir`/`Mode`/`Layout` types, `Resolve` (env → `portable.txt` → legacy detection → platform default), `AppDirUserWritable` (probe + protected Windows folders, [SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md) §7), `Layout.Handoff` / `ParseHandoff` (`-handoff`), `ProbeWritable`, `Executable` (`EvalSymlinks`), `IsAppBundle`, `Layout.LogLine()`, `PathsInfo` (Settings/`-paths`/`/debug/paths` block). |
| `copytree.go` | `CopyTree` — shared copier for migration and the Portable switch: temp `dst.migrating`, owner rwx/rw normalization, unreadable-entry skip with a report, atomic promote-by-rename. |
| `migrate.go` | `MigrateLegacyData` — copies `AppDir/bin` → `DataDir/bin` on first start when the layout is system/env and only the legacy location has `state.json`; writes `.migrated_from` last. |
| `switch.go` | `SwitchToPortable` / `SwitchToSystem` / `SystemDefault` for the Settings → Storage Portable checkbox; `MovedBinPrefix` for leftovers from a failed switch. |
| `purge.go` | `BuildPurgePlan` / `ExecutePurge` for the “Remove all data…” dialog and `-purge-data [-yes]`: what counts as data vs. shipped-and-kept, leftover detection, byte/file counting; leftovers under an AppDir the process cannot write are `NeedsAdmin` (skipped, [SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md) §6). |

---

## L1 — shared-internal (leaf utilities)

Each package is self-contained and dependency-free (or depends only on `debuglog`/`constants`).

| Package | Responsibility | Key files |
|---------|----------------|-----------|
| `internal/constants` | App-wide constants (file names, pinned core/template refs, UA strings, limits). | `constants.go` |
| `internal/debuglog` | Leveled logging (Off/Error/Warn/Info/Verbose/Trace), optional in-memory sink for the diagnostics log viewer, timing helpers. | `debuglog.go`, `close.go` |
| `internal/locale` | i18n on natural keys ([SPEC 111](../SPECS/111-F-C-L10N_NATURAL_KEYS/SPEC.md)): the English text at the call site IS the key; English lives in the code, translations come from external/remote `bin/locale/<tag>.json` (`Entry`: value / plural forms / `special` collision forms). `T`/`Tf`/`TN`/`TfN`/`Plural`/`PluralN`; any miss degrades into the key itself. Guarded by `tools/l10n` CI checkers. | `locale.go`, `entry.go`, `plural.go`, `settings.go` |
| `internal/traffic` | Decoupled Traffic Profiler (stdlib only): Clash poller + log tailer join (the tailer can follow a changing path — `StartFollowing`, [SPEC 137](../SPECS/137-F-C-CLASSIC_TUN_ROOT_OWNED_CORE/SPEC.md).1), rolling buffer, session recording, per-process attribution. | `profiler.go`, `session.go`, `types.go`, `clash_connections.go`, `logtail.go`, `parser.go`, `http_client.go`, `singleton.go`, `inode_unix.go`/`inode_windows.go` |
| `internal/outboundutil` | Single source of truth for `reject`/`drop` literal → rule `action`/`method` mapping (shared by core build + UI). | `outbound.go` |
| `internal/srstag` | Content-addressed local SRS filename generation (`name-<hash8>`) for dedup. | `srstag.go` |
| `internal/urlsafe` | URL-scheme allowlist for clickable affordances (http/https/tg allowed; javascript/file/data blocked). | `url.go` |
| `internal/urlredact` | Redact userinfo / sensitive query from URLs before logging. | `urlredact.go` |
| `internal/textnorm` | Normalize UTF-8 / display symbols in proxy tags (e.g. `❯ → >`), strip ANSI. | `proxy_display.go`, `stripansi.go` |
| `internal/ctxutil` | Sleep-aware context helper. | `sleep.go` |
| `internal/process` | Thin process-list wrapper used by runtime checks. | `process.go` |
| `internal/wizardsync` | Fyne-free predicates for GUI→model merge (`GuiTextAwaitingProgrammaticFill`, `FinalOutboundSelectReadLooksStale`) — unit-testable without CGO/GL. | `guards.go` |
| `internal/dialogs` | Shared dialog primitives independent of `ui` (custom dialog, download-failed dialog, auto-hide info, command + Retry dialog, action list with a status line — `ShowActions`, [SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md)). | `dialogs.go` |
| `internal/lxdclient` | mTLS client for the `sing-box lxd` daemon ([SPEC 096](../SPECS/096-F-C-DAEMON_CORE_ENGINE/SPEC.md)/097): admin REST calls, certificate pinning (never optional), one-time invite parsing (`address#fingerprint#code`), per-machine client identity, channel detection, host telemetry + clients-info readers. No app state. | `client.go`, `identity.go`, `invite.go`, `host.go` |
| `internal/daemonpb` | Generated protobuf/gRPC stubs of the `sing-box lxd` daemon protocol, vendored from the sing-box-lx fork by `scripts/sync_daemonpb.sh` (revision in `SYNC_REV`); not edited by hand. | `started_service*.pb.go`, `managed_service*.pb.go` |
| `internal/emojitag` | Emoji in node names: finding them (a flag is a pair of regional indicators) and building/toggling the OR-regex over them; shared by the Direction flag picker and the server filter window. | `emojitag.go` |
| `internal/jsonfmt` | Compact canonical JSON printing (short containers on one line, long ones one element per line; key order kept) + `StripComments`. | `jsonfmt.go`, `comments.go` |
| `internal/nodewarn` | Node warnings in the user's language, one text for every surface: texts from the contract registry (`registry.WarningText`), marks, subtitles, tooltip, Fyne section and info icon. Depends on `core/state`, `core/config/registry` and Fyne. | `nodewarn.go`, `section.go`, `info_icon.go` |

> Note: `internal/dialogs` and `internal/fynewidget` both depend on Fyne. `dialogs`
> is grouped here as a leaf utility (no internal cross-deps); `fynewidget` is grouped
> at L7 as a widget-tier package. Both are reused across the UI layers.
> `internal/nodewarn` is not a leaf either: it imports Fyne, `core/state` and
> `core/config/registry`; it sits here because every UI layer shares it.

---

## L2 — core-domain (state + build + config + template)

Pure domain. No Fyne, no `AppController`.

### `core/state` — state schema, load/save, migration

**Responsibility:** Canonical `State` (Sources with materialized `nodes[]` / Directions /
Rules / DNS / Vars / WARP), v2–v10 load + forward-migration, atomic save (always v10),
the read-only legacy `ParserConfig` projection, ULID/identity, subscription node merge.

| File | Purpose |
|------|---------|
| `state.go` | Root `State` struct (identity + canonical `Sources`/`Directions`/`Rules`/`Vars`/`DNS`/`WarpAccounts` + read-only legacy `ParserConfig` projection) + accessor helpers. |
| `sources_v7.go` | Canonical source tree: `Source` (flat union with a `kind` discriminator: server / chain / auto / folder / subscription), `Node`, `NodeLink`, `Origin`, `TagPolicy`, `SubMeta`. |
| `subscription_identity.go` | `SubscriptionIdentity`: user agent, HWID and device-model settings a subscription presents to its provider. |
| `subscription_merge.go` | `MergeSubscriptionNodes` / `MergeFolderNodesFromSubscription`: merge a fresh parse into materialized `nodes[]` by raw tag; an untrusted response leaves `nodes[]` untouched. |
| `node_enabled.go` | The single node on/off setter and the stored reason when the app (not the user) disabled a node (`SetCoreRejected`). |
| `authored.go` | `Node.Authored` (the body is the user's own) + `MigrateLegacyOriginKinds`. |
| `tags.go` | `TakenRootTags` / `UniqueTag`: occupancy of the root final-tag namespace. |
| `nodelink_normalize.go` | Tolerant read of `NodeLink`s written by older builds; `NormalizeNodeLinks`, `NodeLinkFinalTag`. |
| `rule_order.go` | The numeric rule-order axis ([SPEC 106](../SPECS/106-F-C-PRESET_MODEL_UNIFICATION/SPEC.md)): lazy shift up to the first gap, re-seed of non-sortable rules (pinned to the template number unless the record has `vars.move_enabled`), normalization of states written before the axis existed. |
| `rule_types.go` | `Rule` (kind = preset/inline/srs), body = the sing-box rule as is; `DecodeBody` + constructors. |
| `rule_tree.go` | The rule body as a condition tree (simple or `type: logical`). |
| `rule_tags.go` | `RuleTags`: one tag assignment for own rule-sets, shared by the build and the tag-reference migration. |
| `rule_set_options.go` | `RuleSetOptions`: who downloads an `.srs` and how often it is refreshed. |
| `rule_identity.go` | `StableRuleID` pure function (preset→Ref, inline/srs→sanitized name); identity is computed, not stored. `CarryRuleMetadata` / `CarryDNSRuleMetadata`. |
| `record_vars.go` | Record variables of template DNS servers and preset rules; `SeedDNSTemplateCatalog`. |
| `record_clone.go` | `CloneRule` / `CloneDNSServer` / `CloneDNSRule` for callers that carry records out of the state (backup export). |
| `dns_options.go` | DNS records: kind discriminator (template/preset/user) + `body` (state v8; the v6 flat shape with custom Marshal/Unmarshal is gone). [SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md): `TemplateCatalog` (seeded by `SeedDNSTemplateCatalog` in `record_vars.go`), `DNSServerHolders` (who holds a server, `used_by` of the contract). |
| `sync_dns.go` | `SyncDNSOptionsWithActivePresets` (idempotent add/remove preset DNS entries on Rule toggle). |
| `save.go` | Memory→disk: `marshalDisk` (v10 layout, canonical fields only; `ParserConfig` is not read), `keepPreV9File` (`.vN.bak` before the first v10 overwrite), atomic fsync+rename, [SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md) backup; `MarshalV8` for debug surfaces. |
| `schema_gate.go` | `SchemaVersionOfFile` / `CheckSchemaCompatible`: the schema major read without loading or migrating. |
| `window_save.go` | `SaveOver`: the Configurator's Save onto a file that changed after the window read it. Fresh subscription loads and core verdicts come from the file, everything else from the window; the third point is `SourcesBase`, the records as the window read them. |
| `update.go` | The one writer of state files: `Update`/`UpdateOrCreate` (read → mutate → atomic write under a lock per path), `WriteFile` for byte copies; the lock order and what a mutator must not call. `Save` takes the same lock. |
| `load_router.go` | `Load`/`Parse`: schema detection (top-level vs `meta.version`), routes to `parseV8` (v8+), the v7 document migration, or the v6/v5/v2-v4 parsers. |
| `disk_v8.go` | `diskStateV8` (the write shape: `meta`, `sources`, `directions`, `rules`, `vars`, `dns`, `warp`), `SchemaVersionV10` / `SchemaMetaV10`, `parseV8`. |
| `disk_v8_flat_identity.go` | Tolerant read of early v8 files with flat subscription identity keys. |
| `disk_v7.go` | v7 constants; a v7 file is read by `migration_v7_to_v8.go`. |
| `disk_v6.go` | v6 constants, `MetaSection`, WARP account types. |
| `load_v6.go` | `parseV6Legacy` + `legacyDevDNSToOptions` fallback + `legacyCustomRulesFromV6` / `RebuildLegacyRuleView` (legacy-view derivation). |
| `load_v5.go` | `parseV5Legacy` + `deriveV6FromLegacy` (BUG1 backfill for headless paths). |
| `load_v2_v3_v4.go` | `parseLegacyAndMigrate` (v2/v3/v4 → v5 → canonical). |
| `load_normalize.go` | `normalizeNilSlices`, `sanitizeOutboundRefs` (drops entries whose `ref` is invalid for its position), `normalizeNodeRecordFlags`. |
| `sync_to_legacy.go` | `syncLegacyFromCanonical` (Load path: fills the read-only `ParserConfig` projection from `Sources`/`Directions`). |
| `adapter_source.go` | `Source.ToProxySourceV4`: the canonical source in the shape the build pipeline reads. |
| `connections.go` | `ConnectionsSection` + `adoptConnectionsV6`: the private `connections` shape of v2–v6, read only by the parsers and migration; `adoptLegacyDirections` carries the pre-SPEC-104 `outbounds` key forward. |
| `connections_helpers.go` | `buildTagSpecFromLegacy` for the legacy → canonical conversion on Load. |
| `migration_v7_to_v8.go` | `migrateV7DocToV8` — the v7 → v8 pass over the raw document. |
| `migration_v6_to_v7.go` | `migrateLegacyStateToV7`: the one-time eight-step v2–v6 → v7 migration (materialize nodes, chains, detours, folds, renames, purge). |
| `migration_hooks.go` | `SetMigrationHooks`: parser/emitter hooks the migration needs without an import cycle. |
| `migration_legacy_source.go` / `migration_legacy_v4_proxy.go` | Migration inputs: legacy v6 source fields and the v2–v4 `parser_config.proxies[]` shape. |
| `migration_raw_cache.go` | `readLegacyRawBody` / `legacyRawPath` — read-only access to the retired `bin/subscriptions/<id>.raw` cache, used only by the v6 → v7 migration. |
| `migration_report.go` | `MigrationReport`: every migration loss in one warning list; persisted and shown to the user. |
| `migration_v5_to_v6.go` | v5→v6 helpers (`migrateCustomRule` kind heuristic, `migrateDNS`). |
| `legacy_migration.go` | v2/v3/v4→v5 migration (`migrateV4ToV5`, `migrateLegacySources`). |
| `legacy_types.go` / `legacy_v4.go` | Legacy in-memory + on-disk v4 types (read-only shims). |
| `source_fold_migrate.go` / `auto_mode_migrate.go` / `node_warnings_migration.go` | One-time load passes: old subscription flags → fold, `auto.mode` → the v10 form, recount of node warning codes. |
| `diff.go` | Change detection: `CacheStale` (parser impact) / `ConfigStale` (template impact). |
| `ulid.go` | Monotonic Crockford-base32 ULID generator. |
| `provider_announce.go` | Parsed announcement headers ([SPEC 061](../SPECS/061-F-C-SUBSCRIPTION_HEADER_PROTOCOL/SPEC.md)): HWID-binding status, max-devices. |

### `core/snapshot`

**Responsibility:** Read-only aggregation of template + state + cache + config into one JSON blob for diagnostics / bug reports.
- `snapshot.go` — `Snapshot.Build`: iterate file specs, handle missing/invalid JSON, report `Files`/`Missing`/`Errors`.

### `core/build` — config-to-JSON pipeline (pure)

**Responsibility:** `BuildConfig` orchestrates per-section rendering via pure section
handlers + the `ResolveDNS`/`ResolveRouteTagged`/`ExpandPresetForNodes` resolvers.

| File | Purpose |
|------|---------|
| `build.go` | `BuildConfig` orchestrator: validate template, `GetEffectiveConfig`, dispatch per section, concat final JSON (pure). |
| `sections.go` | `BuildOutboundsSection`/`BuildEndpointsSection` — render outbounds/endpoints with parser markers + preview truncation. |
| `format.go` | Indentation + JSON formatting helpers (`Indent`, `FormatSectionJSON`). |
| `dns_merge.go` | `MergeDNSSection` — overlay DNS servers/rules/final/strategy onto template DNS; strip wizard-only fields. |
| `route_merge.go` | `MergeRouteSection` — overlay `final` and `default_domain_resolver` onto the template route; rules come from `mergePresetsIntoRouteNamed`. |
| `preset_merge.go` | `mergePresetsIntoRouteNamed`/`MergePresetsIntoDNS` ([SPEC 053](../SPECS/053-F-C-PRESET_BUNDLES/SPEC.md)) — second pass appending preset-bundled fragments via the resolvers; dedup by tag. |
| `preset_expand.go` | `ExpandPresetForNodes` — substitute `@vars`, eval `if`/`if_or`, prefix tags, clean dangling rule_set refs → `PresetFragments`. (Unified `evalIf` in [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) Stage 3b.) |
| `preset_outbounds.go` | Preset outbound expansion (add/update modes, [SPEC 055](../SPECS/055-F-C-PRESET_OUTBOUNDS/SPEC.md)/057). |
| `resolve_dns.go` | `ResolveDNS` pure resolver: unify template/preset/user DNS with Active/Enabled/Locked metadata. |
| `resolve_route.go` | `ResolveRouteTagged` pure resolver: unify preset/inline/srs routing from `state.Rules`. |
| `resolve_outbounds.go` | Per-entry outbound resolver (`Ref`/`Updates` merge, [SPEC 057](../SPECS/057-R-C-OUTBOUNDS_PRESET_BINDING/SPEC.md)/058). |
| `rules_pipeline.go` | Rule-order pipeline helpers shared by route resolution. |
| `sync_outbounds.go` | `SyncOutboundsWithTemplate` (adopt-on-first-sync; preset-bound outbound lifecycle). |
| `migrate_outbounds_spec058.go` | `MigrateOutboundsToReferencedShape` one-shot v5→v6 outbound migration. |
| `outbound_diff.go` | `OutboundFieldDiff` helper (USER patch computation for Edit dialog). |
| `outbound_graph_sanitize.go` | **The final dependency-graph pass.** One walk over every edge kind (group member / detour / chain position) to a fixpoint: dangling refs, cross-edge cycles, emptied groups, a `default` outside its members, and the chain invariants the core only checks at `run`. Degrades one element with a warning instead of handing the core a config it rejects whole. **A new kind of edge belongs here, not in a fourth private check.** |
| `tls_transforms.go` | **[SPEC 092](../SPECS/092-F-C-TLS_ANTIDPI_TRANSFORMS/SPEC.md).** Opt-in anti-DPI TLS transforms (fragment / record fragment / mixed-case SNI) applied to first-hop outbounds before emit. |
| `sync_dns.go` | DNS list sync between the UI model and canonical state. |
| `parsed_cache.go` | In-memory parsed-node cache used by build. |
| `secrets.go` | Materialize/redact secret fields during build. |

### `core/config` — subscription→outbounds generation + config readers

**Responsibility:** Orchestrate the subscription fetch→parse→outbounds-JSON pipeline (three-pass validity + selector filtering); read live `config.json`.

| File | Purpose |
|------|---------|
| `outbound_generator.go` | `GenerateOutboundsFromParserConfig` orchestrator + `GenerateSelectorWithFilteredAddOutbounds`. |
| `node_emit.go` | JSON of one node: `GenerateNodeJSON`/`GenerateEndpointJSON`, `EmitNodeJSONsFor` (hops, groups, raw bodies). |
| `node_detour_cycles.go` | `sanitizeNodeDetours` — detour rings between nodes, before the selectors are built. |
| `outbound_validity.go` | Three-pass algorithm: `buildOutboundsInfo` → `computeOutboundValidity` (topological sort, cycle-detect) → `generateSelectorJSONs`. |
| `outbound_jsonbuilder.go` | `JSONBuilder{parts}` with insertion-order-safe `AppendField` (replaces `fmt.Sprintf`+`strings.Join`). |
| `outbound_filter.go` | Node filtering for selectors (`filterNodesForSelector`, `FilterNodesExcludeFromGlobal`, expose synthetic node, preview helpers). A filter key whose regex does not compile is dropped as if absent — a typo must not cost the user every node, and fixing it in `MatchesPattern` would break subscription skip-filters, where "broken = matched everything" throws all nodes away. |
| `direction_twins.go` | Pass 0 of the generator ([SPEC 104](../SPECS/104-F-C-LAUNCHER_CHANNELS_MODEL/SPEC.md)): drops disabled Directions, expands each `auto` into a paired `<tag>-auto` urltest, and holds the empty-Direction fallback (`[block, direct]`, default=block) plus the "filter matched nothing" warning. Twins are build-only — keeping them in state would mean two objects to hand-sync. |
| `chain_nodes.go` | **[SPEC 110](../SPECS/110-F-C-CHAIN_MULTIHOP/SPEC.md).** Chain sources become nodes here, once the whole pool is loaded: positions reference tags that are only final after every source is parsed. A chain may only reference a chain declared **above** it, so cycles are impossible by construction. A chain failing validation does not become a node at all. |
| `chain_generator.go` | Emission of the `type: chain` object (positions in packet order, `strip`, `rewrite`, `idle_timeout`). |
| `chain_validate.go` | The invariants `sing-box check` misses (only `run` fails): a `strip` key a hop body requires (`ChainUnstripRequired` — registry `on_hop_required`, judged by `nodeflow.StripBlocked`; `tls.utls` on a REALITY hop is kept, the chain builds), a nested chain off position 0. Also `ChainLayerTag` — the `<chain>#<i>` service-tag scheme used by the layered probe. |
| `chain_cycle.go` / `detour_group_cycle.go` | Direction↔chain and node↔group-it-dials-through cycles: the element drops out of the group's **members** rather than taking the config down. The detour itself is **never stripped** — the node stays in the config and keeps dialling through its hop ([SPEC 113](../SPECS/113-F-C-AUDIT_FIXES/SPEC.md)-B: removing the key is a silent direct dial, which is forbidden). An unavailable detour target is handled separately: the key is removed with a `detour_unavailable` warning and the node stays (contract 1.1.171). |
| `folder_replaces.go` | **[SPEC 118](../SPECS/118-F-C-STATE_V7/SPEC.md).** Expands a folder's/subscription's swap (`replace {mode: manual\|auto\|both, tag, auto?}`) into local groups at build time — a selector, an auto group, or a selector plus its `<tag>-auto` twin (the same suffix as Direction twins); nothing is stored in state. A swap tag already declared by a Direction, a swap above or a template tag is not built (`replace_tag_conflict`); built swap tags are claimed in the final-tag counter before nodes, so a namesake node gets `-2`. |
| `outbound_share.go` | Share-URI lookup from a written `config.json` (`GetOutboundMapByTag`, `ShareProxyURIForOutboundTag`). |
| `config_loader.go` | Read `config.json` (JSONC-aware): selector groups, TUN interface name, `experimental.cache_file`. |
| `varsubst.go` | `SubstituteParserConfigPlaceholders` — resolve `@name` placeholders in outbound options (template defaults + state override). |
| `models.go` | Type aliases → `configtypes` for backward-compat (`config.ParsedNode`, etc.). |

### `core/config/configtypes`

**Responsibility:** Shared parser types in a separate package to break a circular import (`subscription` imports `configtypes`, not `config`).
- `types.go` — `ParserConfig`, `ProxySource`, `OutboundConfig`, `ParsedNode`, `NormalizeParserConfig`.
- `matcher.go` — pattern/filter matching (`MatchesPattern`).

### `core/config/parser`

**Responsibility:** Extract/normalize the `ParserConfig` block from `config.json`.
- `factory.go` — `ExtractParserConfig`, `NormalizeParserConfig`, duplicate-tag stats.

### `core/config/registry`

**Responsibility:** Loads the contract registry (`contract/registry/*.json`) and hands it to the node sanitizer and emitter resolved (`ref` substituted, `__dialer` merged, variant transports assembled). Loading and indexes only; no scheme is known by name in code.
- `registry.go` — `Registry`, `Get`; `schema.go` — body schema types; `load.go` — reading the files and resolving `ref`; `query.go` — questions to the registry; `form.go` — the `form` attribute for node forms; `mapper.go`; `rule_conditions.go` — the rule-condition table for the rule form.

### `core/config/nodeflow`

**Responsibility:** Node pipeline core: registry-driven sanitizer, plain emitter and build gate by core version and platform. No `if scheme == …` branches; warnings come in `body.order` order.
- `sanitize.go` — the walk over the body; `relations.go`, `constraints.go`, `implies.go`, `repairs.go`, `values.go` — its rules; `coerce.go`, `emit.go`, `gate.go` / `config_gate.go` / `group_mode_gate.go` / `fast_fail_gate.go` / `rule_core_gate.go`, `authored.go`.

### `core/config/linkmap` — the source-mapping engine

**Responsibility:** Turn the raw text of a node source (a share URI, an element of an Xray JSON array, a wg-quick `.conf` section) into a sing-box node body, driven by the `mappers.*` tables of `contract/registry`. There is **no scheme or protocol name in the engine** — a grep guard (`no_scheme_names_test.go`) keeps it that way, because every such name would be a second copy of a rule that already lives in the registry.

The architecture — pipeline stages, the source space, execution order, the reverse pass — is the shared contract document **`contract/docs/MAPPER_ENGINE.md`**; it is the source of truth and is not restated here.

| File | Purpose |
|------|---------|
| `plan.go` | A section compiled into an execution plan: `include` blocks expanded, `$base` substituted, entries laid out into pass A (selectors) and pass B, the set of declared parameter names collected. Built once per process (`Planes()`). |
| `select.go` / `detect.go` | Which section and which form leads this text — by the registry's `detect` predicates (`SelectURI`, `SelectKind`), with the `default` branch never competing against a real predicate. |
| `space.go` | The source space: the engine's own authority lexer (multi-port, bare IPv6, last `@`), order-preserving query parsing, `json.<path>` / `ini.<S>.<K>` addressing. |
| `exec.go` | The table applied to one entry: passes A/B, `applyEntry`, scheme sets, label. |
| `exec_source.go`, `exec_convert.go`, `exec_when.go` | Where the value comes from (userinfo, lists, `extract`), how it is converted (`split_into`, `value_map`, `normalize`), when the entry applies. |
| `exec_defaults.go`, `exec_write.go`, `path.go` | `sets`/`implies`, section `defaults` last and only into free paths; path conflicts by `priority`/`merge`; body paths. |
| `exec_each.go`, `exec_unknown.go`, `reject.go` | Sections with `each`; unknown parameters; the refusal and its code. |
| `emit.go` | The reverse pass over the **same** table: `maps_to⁻¹`, `value_map⁻¹`, `sets` by matching, `compose`, `emit.form_from`. |
| `parse.go` / `element.go` | Entry points for text and for an already decoded object element. |
| `trace.go` | Optional JSON-Lines trace (off by default) for mechanical Go↔Dart diffing. |

### `core/config/subscription` — source intake + fetch + share URIs

**Responsibility:** Subscription transport (fetch + decode + metadata), document-level decisions about a source (what is a node, what is a chain hop, what is a group), and the share-URI direction. Translating one source into a node body is **not** done here — that is `core/config/linkmap` driven by the registry tables.

| File | Purpose |
|------|---------|
| `source_loader.go` | Identity stamping (`StampNodeIdentity`, `MakeIdentityUnique`), `MakeTagUnique`, the legacy tag machine helpers used by migration. Body parsing itself lives in `parse_body.go` (`ParseSubscriptionBody`). |
| `fetcher.go` | `FetchSubscriptionWithMeta` HTTP fetch (HWID/UA headers, 10 MB cap) + announce-header decode. |
| `meta.go` | Header + inline-`#comment` metadata parsing (Profile-Title, Subscription-Userinfo, update interval), provider-announce on empty body. |
| `decoder.go` | `DecodeSubscriptionContent` (base64 / Xray JSON array detection). |
| `node_parser_core.go` | `ParseNode` — three branches: the Amnezia `vpn://` profile, the registry engine, and "scheme not supported" for text no section recognises. Plus the common helpers (`extractTagAndComment`, `generateDefaultTag`, `normalizeFlagTag`, `IsDirectLink` — a node link is whatever a registry `uri` section's `detect` recognises, plus the Amnezia `vpn://` container — skip filters). |
| `node_parser_engine.go` | The single path into the engine: `parseURIByEngine` hands the **raw text** to `core/config/linkmap`; which section leads the link is decided by the registry's `detect`, not by a list of names here. `ParseWGConfByEngine` / `…Hint` are the pair for input that arrives as a wg-quick `.conf` (section `mappers.conf`, the caller may pass a label the text itself does not carry). |
| `hysteria2_ports.go` | Hysteria2 multi-port ranges — the tables the share-URI direction and Hysteria v1 both need. |
| `node_parser_amnezia.go` | Amnezia `vpn://` profile import: base64url + qCompress decode → WG/AWG container (`last_config`) → wg-quick text, which is then led by the `mappers.conf` section ([SPEC 075](../SPECS/075-F-C-AMNEZIA_VPN_IMPORT/SPEC.md)). |
| `wgconf_text.go` | Pasted `[Interface]/[Peer]` conf text: block extraction and a node per block (`ExtractWGConfBlocks`, `WGConfBodyToConvertedBlocks`, `WGConfBodyToURIs`). No intermediate `wireguard://` URI is built any more — the block carries its own node, because the round-trip through a URI dropped what a URI has no room for: the `wgconf_dns_ignored` code and the label from the `[Peer]` comment ([SPEC 076](../SPECS/076-F-C-WGCONF_PASTE_IMPORT/SPEC.md), 133). |
| `xray_json_array.go` / `xray_element_engine.go` / `xray_outbound_convert.go` / `xray_protocols.go` / `xray_balancer.go` | The Xray JSON array at **document** level: which element becomes a node, which becomes a chain hop (`xrayChainHopFromOutbound`; the hop is translated by the same engine section as a node), which becomes a balancer group; `remarks`→Label, slug tags, server ownership. The element itself is translated by the engine (`parseXrayElementByEngine`). |
| `share_uri.go` | `ShareURIFromOutbound` / `ShareURIFromWireGuardEndpoint` — the reverse direction: a node body in `config.json` form → a share URI (`contract/docs/MAPPER_ENGINE.md` §9). |
| `share_uri_secret.go` | `ShareURICarriesPrivateKey` — one predicate for every place a link is handed out: a link carrying a **private key** is only produced after an explicit confirmation. Judged by the node body and its scheme, not by grepping the finished link. |
| `utf8_utils.go` | Consolidated UTF-8 validate/repair (`FixUTF8*`, `HasControlChars`) — [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) dedup. |
| `encoding_utils.go` | Consolidated multi-variant base64 decode — [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) dedup. |

### `core/backup` — LX Backup v1 (portable settings exchange)

**Responsibility:** Export/import of settings in the format shared with the LxBox
mobile app ([SPEC 103](../SPECS/103-F-C-LX_SHARED_CONTRACT/SPEC.md) phase 4). Schema: `contract/schema/backup.schema.json`,
semantics: `contract/docs/BACKUP.md`.

| File | Purpose |
|------|---------|
| `types.go` | The file's shape: subscriptions, servers, chains, directions, rules, DNS, portable vars. There is no `extensions` mechanism (contract 0.11.0): the file is a serialisation of state and nothing else. |
| `export.go` / `export10.go` | `State` → backup format 1.0 (the only writer since v1.6.0, D-110), a **pure function of state**: per-source fields (skip filters, detour, id, node tag, the swap `replace {mode, tag, auto?}`) are plain optional keys of the entity record. Two indistinguishable states must produce byte-identical files, so nothing about where the state came from may leak in. |
| `import.go` | Backup → `State`. A rule whose target does not exist here is imported **switched off** rather than lost or silently enabled: an enabled rule with a dead target makes the core reject the whole config. Anything the importer does not understand is dropped with a warning — never carried through — so the imported state is indistinguishable from one configured by hand. |
| `portable_vars.go` | Generated from `contract/registry/vars.json` (portable=true) and checked against it by a test — a drifted list would either lose a setting or carry a value that means something else on the other machine. |
| `file.go` | Atomic write with 0600 permissions (the file stores secrets as plain text), size cap, and default-deny reporting of unknown top-level keys. |

---

### `core/template` — template load + presets + expression language

**Responsibility:** Load `wizard_template.json`, apply per-platform params, extract presets ([SPEC 053](../SPECS/053-F-C-PRESET_BUNDLES/SPEC.md)), `@var`/`#if` substitution ([SPEC 067](../SPECS/067-F-C-TEMPLATE_EXPRESSIONS/SPEC.md)), validation.

| File | Purpose |
|------|---------|
| `loader.go` | `LoadTemplateData`: read + validate template, apply params by GOOS, extract presets, return `TemplateData`. |
| `template_validate.go` | `ValidateWizardTemplate` (uniqueness, refs, `#if` body, outer `@`-only). |
| `substitute.go` | `SubstituteVarsInJSONCanonWarnings` (walker in `substitute_canon.go`): the single `@var` substitution + `#if` walker (map-spread / array-element) for the main config, `on_change.set`, preset bodies and template DNS servers; runtime globals `@runtime.platform`/`@runtime.arch`/`@runtime.target`; `CastIntValue` (int by declared `type`, clamp [0, 65535]). Warnings come back as `[]TemplateWarning{Code, Params}` ([SPEC 143](../SPECS/143-F-C-TEMPLATE_CANON_WALKER/SPEC.md)). |
| `ifexpr.go` | `#if` predicate evaluation forms (equality, `#in`/`#matches`/`#not`, AND/OR short-circuit). |
| `vars_resolve.go` / `vars_default.go` | Var resolution (`VarAppliesOnGOOS`, `ParamBoolVarTrue`) + object `default_value` selection (GOOS/win7/default). |
| `preset_loader.go` / `preset_types.go` / `preset_outbounds.go` | Preset parsing + types (rules / dns / outbounds / vars). |
| `cond_deps.go` | Static dependency extraction from a condition ([SPEC 107](../SPECS/107-F-C-ENABLE_REACTIVE_CONDITIONS/SPEC.md)) — the index behind per-row Settings updates, and itself part of the shared contract. |
| `preset_lite.go` | Adapter implementing the `state.PresetLite` interface (the interface itself lives in `core/state` to break the import cycle) + `PresetLiteMap` for `state.SyncDNSOptionsWithActivePresets`. |
| `rule_utils.go` | Rule helpers (`HasOutbound`, `GetDefaultOutbound`, `CloneRuleRaw`). |

### `core/corereject`

**Responsibility:** Pure parse of a core rejection: given the core's error text and the final tags of the built config, says whether a node is named and which one. Two forms: the outbound error with a tag and the config decode error. No files, state or UI.
- `parse.go` — `Parse`, `TagsOf`; `decode.go` — `ParseSent`, `SentConfigFromJSON`.

### `core/certpin`

**Responsibility:** Certificate pinning and diagnosis for a node: TCP+TLS to the node's `server`, leaf fingerprint as `pin-sha256:<base64 SHA-256 of SPKI>`; classifying a certificate error, the chain the server sent, issuer download by AIA.
- `certpin.go` — `Fetch`, `FetchChain`, `PinOf`; `diagnose.go` — `ClassifyText`, `Diagnose`, `FetchIssuer`.

### `core/netiface`

**Responsibility:** Lists the machine's network interfaces for the outgoing uplink (`bind_interface` / `default_interface`) and LAN choices; used by the UI dropdown and by build-time validation of the saved value. Tells own and foreign tunnels apart.
- `interfaces.go` — `List`, `Exists`, `Fitness`, `ListLANCandidates`, `FromRemote`; `own_tun.go`; `friendly_darwin.go` / `friendly_other.go` — friendly names.

### `core/warp`

**Responsibility:** Registers Cloudflare WARP accounts (key pair generated on the device, only the public key is sent) and builds sing-box WireGuard / MASQUE nodes from them; endpoint lists, obfuscation presets, quick start (find a working endpoint). Takes an injected HTTP client; no controller dependency.
- `account.go`, `client.go`, `masque.go`, `endpoints.go` / `endpoints_asset.go`, `obfuscation.go`, `presets.go`, `quickstart.go`, `regdiag.go`, `cache.go`.

---

## L3 — services + lifecycle

### `core/services`

**Responsibility:** Stateful service implementations decoupled from `AppController`, Fyne-free.

| File | Purpose |
|------|---------|
| `file_service.go` | Paths (`ExecDir`, `ConfigPath`, `SingboxPath`, `WintunPath`), log open/close/rotation, backups. |
| `api_service.go` | Clash API integration + proxy-list / active-proxy state + last-ping-error storage. |
| `state_service.go` | Dirty markers (`MarkConfigStale`/`ClearCacheStale`), settings (auto-update enabled, cached launcher version); publishes `StateChanged`. |
| `srs_downloader.go` | Remote rule-set (.srs) HTTP fetch + group download for the Rules tab; target-aware paths (local vs. a machine's `srs/`). |
| `proxy_transport.go` | `ProxyTransport` seam: proxy-group operations (list, select, latency test, balancer pool) resolved **per scope** — Clash HTTP for the local core, gRPC for the daemon or a selected machine. |
| `lxd_remote_registry.go` | Machine registry (`bin/remote-daemons.json`): `RemoteDaemon` entries (id / name / addr / fingerprint / GOOS / GOARCH), order, edit, remove with directory cleanup. |
| `lxd_remote_pairing.go`, `lxd_remote_profile.go`, `lxd_remote_health.go`, `lxd_remote_admin.go` | Pairing and per-machine client-identity directories; copying a profile between machines; health and passport; calls to the machine's daemon. |
| `lxd_remote_transport.go` | gRPC transport to a selected machine (connect / disconnect, streams, admin calls). |
| `lxd_remote_resources.go` | `CollectDeployResources` — gathers the local rule-sets a machine's config references, for Deploy to ship alongside the JSON. Widget-free, hence unit-tested. |
| `lxd_remote_migration.go` | One-time migration of the pre-SPEC-098 singleton remote profile into the owning machine's directory; refuses (with a warning) when several machines are paired. |

### `core/uiservice`

**Responsibility:** UI state + callback container in a separate package so `core/services` can avoid importing Fyne.
- `ui_service.go` — singleton windows (wizard, settings), tray-menu state, icon resources, callback fields (`UpdateCoreStatusFunc`, `UpdateConfigStatusFunc`, `RefreshAPIFunc`, `ShowSubsResultFunc`, …, `FocusOpenChildWindows`); no callback *implementations*.

### `core/events`

**Responsibility:** Typed synchronous EventBus ([SPEC 047](../SPECS/047-F-C-TYPED_EVENT_BUS/SPEC.md)) — see ARCHITECTURE.md §4.
- `events.go` — `EventKind` enum (3 kinds) + `Event`/`Handler`/`Cancel` + `Bus` interface.
- `payloads.go` — `StateChangedPayload`, `ConfigBuiltPayload`, `VpnStateChangedPayload`.
- `memory_bus.go` — `MemoryBus`: `RWMutex`-guarded handler map, panic-isolated sync `Publish`.

### `core/stateedit`

**Responsibility:** Edits `state.State` the way the Configurator does — add/delete servers, folders, rules, DNS servers and DNS rules — for the Debug API, which cannot import `ui/*`. Reuses the same core parsing functions as the UI branches.
- `servers.go`, `folders.go`, `rules.go`, `dns.go`.

### `core/maintenance`

**Responsibility:** Hook for service work on "launcher updated" and "core updated" (`OnLauncherVersionChanged`, `OnCoreVersionChanged`); the version change is logged as WARN. The work lists are empty by design.
- `versions.go`.

### `core` (app + process + config lifecycle)

**Responsibility:** App-lifecycle orchestration, process supervision, config update pipeline, downloaders. The DI wiring + EventBus owner.

| File | Purpose |
|------|---------|
| `controller.go` | `AppController` singleton: `NewAppController` (now the **sole** constructor — the half-wired `GetController` fallback is gone) + `GetController`; holds services + EventBus + UI callbacks; publishes `VpnStateChanged`; idempotent `GracefulExit` (`sync.Once`). (Still ~827 LOC; field/lock extraction deferred — ADR-070-7.) |
| `backend.go` | `CoreBackend` — the engine seam every caller above it uses instead of touching the process manager or Clash client directly. |
| `backend_legacy.go` | `LegacyBackend` — classic engine: spawn + supervise `sing-box run`, Clash HTTP control plane. |
| `backend_daemon.go` (+ `_dns`, `_traffic`, `_tailscale`) | `DaemonBackend` — lxd engine: gRPC control plane, structured DNS, connection and tailnet streams for the profiler. Daemon platforms: `darwin \|\| (windows && !386)` ([SPEC 141](../SPECS/141-F-C-DAEMON_MODE_WINDOWS/SPEC.md)). |
| `backend_daemon_openconnect.go` | OpenConnect status stream of the local daemon and answers to second-factor / SSO challenges; resubscribes with backoff, stops for good when the core is built without `with_openconnect`. |
| `chain_probe.go` | **[SPEC 110](../SPECS/110-F-C-CHAIN_MULTIHOP/SPEC.md).** Shared plumbing for the layered chain probe. Lives in `core`, not in a transport: the local daemon and a remote machine ask the core over the very same RPCs, and a disagreement about which tag is sent or how the answer is read would produce different diagnoses for one chain. |
| `core_chain_capability.go` | `CoreSupportsChain` — whether the installed core has the `chain` outbound (build tag `with_lx_chain`), read from `sing-box version`; a core without it rejects the whole config. |
| `backend_daemon_stub.go` (+ `debugapi_wiring_daemon_stub.go`, `purge_other.go`) | Stubs for Linux and Win7 (`!darwin && (!windows \|\| 386)`) so the rest of the code compiles without the engine (this is what keeps the Win7 build clean). |
| `daemon_manager.go` (+ `_darwin.go`, `_windows.go`) | Daemon lifecycle from the launcher's side: the command strings it hands the user (`--service=install` / `=uninstall [--purge]` / `lxd client add`), pairing, daemon passport (`GET /admin/info`), config preparation, the dialog after a core update. `_darwin.go`: launchd label and plist, bootstrap / kickstart, sudo rendering, Terminal; `_windows.go`: extension-point stubs, the engine closed ([SPEC 141](../SPECS/141-F-C-DAEMON_MODE_WINDOWS/SPEC.md)). Runs nothing privileged itself. |
| `daemon_service_state.go` (+ `_darwin.go`, `_windows.go`) | **[SPEC 136](../SPECS/136-F-C-DAEMON_SERVICE_ROOT_OWNED_CORE/SPEC.md).** Service classifier: reads the launchd plist, checks the root-owned copy of the core and its ownership chain (`/Library` → `PrivilegedHelperTools` → the flat copy file), compares sha256 with the launcher core (cached by dev/inode/size/mtime) and with the running daemon's passport. Verdicts: not installed / unsafe / stale / process stale / ok, and core too old — the install and copy commands are gated on the launcher core version (≥ 1.14.1-lx.12, its release candidates included). Reads only, no sudo. Shared: states, version gate, sha and process verdicts, hash and version caches; `_darwin.go`: `/Library` layout, plist, the uid chain link (`Stat_t`), the cache key, launchd; `_windows.go`: stubs (the service is "not installed"). |
| `daemon_sysproxy_darwin.go` (+ `_windows.go`) | System proxy in daemon mode: on macOS the core sets it; on Windows the launcher sets and clears the user's WinINet proxy itself, with an ownership mark in `settings.json`. |
| `daemon_tailscale_gc.go` | `syncTailscaleState` — tailnet node directories under the local daemon: queued removals and keep-alive of this machine's node directories (disabled nodes included); `startTailscaleTouchLoop` repeats it on every daemon connect and once a day and refreshes the daemon passport. |
| `service_recipes.go` | Daemon service maintenance recipes: status / restart / log / last-good / core replacement / pairing commands per init system, the ssh wrapper and the daemon-link error classifier. Pure functions, used for the local service and for remote machines. |
| `tailscale_status.go` | Tailnet state of the running core from the daemon's `SubscribeTailscaleStatus` stream (one stream per process, all tailscale endpoints); tailnet commands (exit node, logout) go to the core whose devices are on screen. |
| `saved_states.go` | Named states of this computer: save the current one under a name, make a named one current; `publishStateWritten` tells an open Configurator about a write made outside it. |
| `tailscale_exit_save.go` | Save choice on the Network tab: writes the current exit node into `exit_node` of the node body in the profile of the shown scope (Local or a remote machine) and rebuilds; only own nodes (free servers, folder members). |
| `taildrop.go` | Taildrop files of a tailnet node on the target core (local daemon or the selected machine): subscribe, send, download, delete, cancel. Classic cores have no gRPC and no Taildrop. |
| `taildrop_autosave.go` | Saves received Taildrop files to `~/Downloads` on Save and automatically unless the node turns it off; the same background loop handles service files of the own core and notifies about received files. |
| `taildrop_service.go` | Taildrop service files on this computer: settings from the node record, parsing of incoming frames of the own core, `clipboard` / `open_url` execution, sending text to a device. |
| `taildrop_double_copy.go` | Double copy: text copied twice in a row goes as a `clipboard` service file to the device chosen in the node settings; content the OS marks as sensitive is never sent. |
| `openconnect_status.go` | OpenConnect endpoint state of the running core from the `SubscribeOpenConnectStatus` stream and answers to second-factor / SSO challenges; gRPC paths only (local daemon, remote machine transport). |
| `openconnect_sso_callback.go` | Temporary `127.0.0.1` listener for OpenConnect SSO in callback mode: catches the gateway redirect after the browser login and passes the URL to the core; lives while the login dialog is open. |
| `openconnect_certfix.go` | Buttons for an OpenConnect certificate error: edit the node's `tls` in the target's state and apply it (this computer: rebuild and restart; remote machine: rebuild and deploy). |
| `dns_cache.go` | `ClearDNSCache` — clears the DNS cache of a running core through the daemon's gRPC (own core in daemon mode or a remote machine); `DNSCacheRPCAvailable` says whether that path applies. |
| `classic_privileged.go` (+ `_darwin.go`, `_windows.go`, `_other.go`) | **[SPEC 137](../SPECS/137-F-C-CLASSIC_TUN_ROOT_OWNED_CORE/SPEC.md).** Gate of the classic privileged (TUN) start: the root-owned copy of the core must exist, pass the ownership chain and match the launcher core by sha256 (functions and hash cache of `daemon_service_state.go`); dialog texts in `_darwin.go`; otherwise a dialog with one sudo command (`lxd --service=copy`, or `--service=install` when the daemon service is installed) and Retry; a WARN after a core download when the copy falls behind. Reads only, no sudo. |
| `process_service.go` | `ProcessService`: `Start`/`Stop`/`Monitor`, crash/restart state machine, privileged-shell exit handling (the TUN start goes through the copy gate, [SPEC 137](../SPECS/137-F-C-CLASSIC_TUN_ROOT_OWNED_CORE/SPEC.md)), TUN/phantom-adapter cleanup before Start ([SPEC 065](../SPECS/065-B-C-CLEANUP_GHOST_WINTUN_ADAPTERS/SPEC.md)). |
| `crash_handler.go` | `decideCrashAction` — the single decision of what to do after sing-box exits (normal and privileged paths); pure logic over flags and the restart counter, side effects stay with the callers. |
| `process_detect_darwin.go` (+ `process_detect_stub.go`) | Finds a running `sing-box run` by its full command line (`pgrep -f`), so the `sing-box lxd` daemon and `sing-box check` do not match; the stub sends other platforms to the name-based scan and finds the elevated core copy in the user session on Windows. |
| `own_tun_names.go` | `refreshOwnTunNames` — passes the exact TUN interface names of the freshly built `config.json` to `netiface`, so a foreign system tunnel stays a valid `bind_interface` uplink. |
| `config_service.go` (+ `_context.go`, `_subscriptions.go`) | `ConfigService`: `RunParserProcess`, `UpdateConfigFromSubscriptions` (cache-refresh pipeline), `buildContextFromState`, per-source refresh. Split from 1066 → ~538 LOC; promoting the peeled files to real `SubscriptionFetcher` / `ConfigContextBuilder` seams is still deferred. |
| `source_identity.go` | `SourceIdentityOf` — the identification overrides of a subscription (`state.Source`) applied to its fetch request; shared by the refresh pipeline and the diagnostic Reload of the source window. |
| `rebuild.go` | `RebuildConfigIfDirty` — **sole `config.json` writer** (ADR-070-4); validate via `sing-box check`; publishes `ConfigBuilt`; `cleanupLegacyOutboundsCache`. |
| `rebuild_snapshot.go` | `buildSnapshotFromState` — emits the outbounds from materialized `nodes[]` without network or body parsing; `ErrNoMaterializedNodes` triggers the auto-Update. |
| `rebuild_corereject.go` | Core rejected a node → the app disables that node, rebuilds and runs `sing-box check` again (`RunRejectLoop`, `DisableNodeNamedByCore`). |
| `build_report_feed.go` | Turns pipeline results (parser, fetch status, sanitizer, stripped detours, graph warnings) into build report entries; shared by the real build (`rebuild.go`) and the configurator's in-memory build (`ui/configurator/business`). |
| `auto_update.go` | [SPEC 052](../SPECS/052-F-C-CONNECTIONS_REDESIGN/SPEC.md) per-source event-driven auto-update: heartbeat loop, retry timers, subscribes `VpnStateChanged`. |
| `auto_updater.go` | `autoUpdater` — in-memory side of auto-update held by `AppController`: pending retries and event cooldowns of subscriptions and rule-sets, the "updated" notice. |
| `srs_refresh.go` | Refresh of local rule-sets (`.srs`): the hourly loop of `auto_update.go` re-downloads files whose period expired, build and core start download only missing files; freshness is the file's modification time. |
| `machine_auto_deploy.go` | Auto-update of remote machines' subscriptions and auto-deploy when only the nodes changed: runs after the local sweep for machines with `AutoDeploySubscriptions`; `AutoDeployMachine` serves the Debug API run. |
| `log_level.go` | Headless log-level apply (Load→mutate→Save). |
| `elevation.go` | **[SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md).** Windows elevation on demand: TUN gate in `ProcessService.Start` and its dialog (Restart as administrator / Switch to proxy mode), `RestartAsAdministrator` (`flag.Visit` args + `-handoff`, `platform.RunElevated`, then `GracefulExit`), `SwitchToProxyMode`, Kill of an elevated core without rights, `setLocalStateVars` (shared with `log_level.go`), the INFO line of skipped admin-only cleanups. |
| `autostart.go` | **[SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md) §8.** Start with Windows: state for Settings, `SetAutostart`, `AutostartCLI` (`-autostart=on|off`), removal in Remove all data / `-purge-data` only when the value points to this exe. |
| `paths_info.go` | `PathsInfo` — the layout paths block for Settings → Storage, Copy paths and `GET /debug/paths`; `PathsInfoFor` builds it before the controller exists (`-paths` flag). |
| `storage_switch.go` | The Portable switch in Settings → Storage: availability per platform and layout, the switch target, leftovers, `SwitchPortable` and the restart into the new layout. |
| `purge.go` (+ `purge_daemon.go`) | Remove all data: the plan and its execution for Settings → Storage and the `-purge-data` flag; network cleanup; the daemon uninstall hint when the service is installed. |
| `core_downloader.go` / `core_version.go` | sing-box download + version (pinned via `constants.RequiredCoreVersion`); launcher self-update check. |
| `core_build.go` | Fork core versions (`X.Y.Z-lx.N[-rcM]`) and their comparison (`CompareCoreVersion`); no build tag, used by the local service classifier and by remote machine maintenance. |
| `core_binary_info.go` | Facts about the installed core from one run of `sing-box version` with a timeout: version, build tags, `chain` support; cached by the binary file, failures too (rechecked in the background). `core_version.go`, `core_capabilities.go` and `core_chain_capability.go` read them. |
| `core_capabilities.go` | Facts about the installed core binary for the node gate of the build: build tags from `sing-box version`, the cronet library, core fitness for the running macOS. |
| `core_download_target.go` | Core for a remote machine's platform: downloads the fork release archive for its GOOS/GOARCH, checks sha256 against `SHA256SUMS`, unpacks the binary to `~/Downloads`; the launcher's own core is not touched. |
| `version_marks.go` | `CheckVersionMarks` — the launcher and core versions seen last time (marks in `settings.json`) and the change events raised from them. |
| `wintun_downloader.go` | wintun.dll download (Windows). |
| `warp_probe.go` | `ProbeWARPCandidate` — checks a quick-start WARP candidate while the VPN is off: a temporary core without TUN and inbounds, only the candidate node and the Clash API on a free loopback port, a URL test, then the core stops and its directory is removed. |
| `template_migration.go` | `RefreshTemplateIfStale` — brings the wizard template up to the one pinned for this launcher version when the `LastTemplateLauncherVersion` mark is older; the stale file stays in place until the new one is fetched; skipped for dev builds. |
| `tray_menu.go` | System-tray menu construction. |
| `network_utils.go` | Shared HTTP client + network-error classification + URL redaction. |
| `error_handler.go` | Unified error-to-UI surface. |
| `debugapi_wiring.go` | Wire the Debug API `ControllerFacade` to `AppController`. |
| `debugapi_wiring_daemon.go` | `debugAPIDaemonWiring` — adapts `AppController` to `debugapi.DaemonFacade`; nil on platforms without the daemon engine, so the `/daemon/*` group is not registered. |
| `debugapi_ui.go` | `fyneUIInspector` — `debugapi.UIInspector` over the running Fyne app: widget tree snapshot, minimum-size tree, overlays; every canvas access goes through `fyne.DoAndWait`. |
| `ui_watchdog.go` | `StartUIWatchdog` — pings the Fyne main loop and writes a full goroutine dump to `<LogDir>/ui-freeze-*.txt` when it stops answering. |
| `tls_roots_darwin.go` (+ `tls_roots_other.go`) | macOS 11 compatibility: a custom root pool for TLS, because Go's darwin verifier calls an API that exists only on macOS 12+; no-op elsewhere. |

---

## L4 — api / remote-control

### `api` — Clash API client

**Responsibility:** Outbound Clash API HTTP client (proxy list / switch / delay). Split per concern in [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md).

| File | Purpose |
|------|---------|
| `clash_config.go` | `LoadClashAPIConfig` (base URL + token from config). |
| `clash_transport.go` | HTTP client lifecycle + `ResetClashHTTPTransport` (power resume). |
| `clash_log.go` | `api.log` sink/file + `writeLog` timestamping. |
| `clash_error.go` | `classifyRequestError`/`normalizeRequestError` (net-error → user message, sleep-aware). |
| `clash_proxy.go` | `GetProxiesInGroup` + `ProxyInfo` (`Name` raw vs `DisplayName` normalized, `DisplayOrName`). |
| `clash_switch.go` | `SwitchProxy` (PUT, path-escaped group + JSON name). |
| `clash_delay.go` | `GetDelay` + `TestAPIConnection` + ping-test URL/concurrency config. |
| `clash.go` | Remaining shared declarations / package wiring. |

### `core/debugapi` — inbound Debug HTTP API

**Responsibility:** Introspect/control the app via a `ControllerFacade` interface (no concrete upward import).

| File | Purpose |
|------|---------|
| `server.go` | HTTP server scaffold: Bearer auth, route table, facade to `AppController`. |
| `state_endpoints.go` | `/state/*` read + atomic-mutation endpoints (rules, DNS rules, log level). |
| `settings_endpoints.go` | `/settings/*` read/write. |
| `traffic_endpoints.go` | `/traffic/*` (status/live/sessions) wrapping `internal/traffic` ([SPEC 059](../SPECS/059-F-C-TRAFFIC_PROFILER/SPEC.md)). |
| `snapshot.go` | `/snapshot` endpoint wrapping `core/snapshot.Build`. |

---

## L5 — ui-presentation (configurator MVP)

### `ui/configurator/models` — pure data

**Responsibility:** `WizardModel` (canonical Sources/GlobalOutbounds/Defaults) + rule/DNS slot ordering + preset-ref state + persisted state-file schema. No GUI deps.

| File | Purpose |
|------|---------|
| `wizard_model.go` | Central model: Sources (v5-canonical), GlobalOutbounds, Defaults; derived `ParserConfig`/JSON views; `TemplateData`, `RuleOrder`, `DNSRuleOrder`; outbound memo. |
| `wizard_state_file.go` | Persisted v6 state schema + migrations (`MigrateCustomRules`, `MigrateSelectableRuleStates`) + `ValidateStateID` + `NewWizardStateFile` factory. |
| `rule_slot.go` / `dns_rule_slot.go` | Rule / DNS-rule ordering containers (interleave preset + user rows per order). |
| `rule_state.go` / `rule_state_utils.go` | Routing-rule state + effective-outbound helpers. |
| `rule_conditions.go` | Condition-stack model of the rule form ([SPEC 188](../SPECS/188-F-C-RULE_CONDITIONS_TREE/SPEC.md)): `StackFromBody` / `Body`, keeps the original body bytes when the stack is unchanged. |
| `preset_ref_state.go` / `preset_ref_sync.go` | Preset-ref lifecycle (`SyncDNSByOrderToState`, `ReconcileDNSRuleOrder`, kind=preset vs user). |
| `dns_state.go` / `dns_user_rule.go` / `dns_vars.go` | DNS model state + user-rule typed struct (text↔JSON) + DNS vars. |
| `wizard_settings_migrate.go` | Migrate settings vars from legacy `ConfigParams`. |

### `ui/configurator/business` — pure logic (Fyne-free)

**Responsibility:** ParserConfig parsing, DNS/outbound schema, template interpolation, state lifecycle, validation — behind the `UIUpdater` interface; never imports Fyne or presentation.

| File | Purpose |
|------|---------|
| `parser.go` | `ParseAndPreview`, `ApplyURLToParserConfig` (classify lines, build ProxySource, restore tag prefix/postfix). |
| `create_config.go` | `BuildPreviewConfig`/`BuildTemplateConfig`, route-config-from-model, secret materialization (preview vs production). |
| `wizard_dns.go` | DNS public API (`ApplyWizardDNSTemplate`, `LoadPersistedWizardDNS`, `DNSTagLocked`, `DNSTagFromTemplate`). |
| `reconcilers.go` | DNS server reconciliation (extracted from `wizard_dns.go`, [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) Stage F). |
| `fillers.go` | DNS auxiliary fill / pick defaults (extracted, [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) Stage F). |
| `validators.go` | DNS validation (`ValidateDNSModel`) (extracted, [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) Stage F). |
| `dns_helpers.go` | Hoisted `parseTemplateDNSOptions`/`extractTemplateDNSTags` (kills the import-cycle dup). |
| `template_helpers.go` | Merged `effectiveTemplate` (was `effectiveWizardConfig` + `effectiveTemplateConfig`). |
| `dns_settings_vars.go` / `preset_bundled_dns.go` | DNS scalar vars (strategy/final/resolver) + preset-bundled DNS materialization. |
| `outbound.go` | `GetAvailableOutbounds` (memoized), `ResolveMergedOutbound`, default-tag enforcement. |
| `source_local_wizard.go` | Local `WIZARD:` group markers (auto/selector), expose flags, tag rename on prefix change. |
| `sources.go` | Source list helpers. |
| `validator.go` | Input validation (ParserConfig/URL/URI/outbounds/JSON size). |
| `loader.go` | `LoadConfigFromFile` (config.json preferred, template fallback) + `EnsureRequiredOutbounds`. |
| `state_store.go` | Thin wrapper over `core/state.Save`/`Load` (atomic). |
| `preview_cache.go` | Preview outbound cache + `SourceIndex` assignment. |
| `interfaces.go` / `ui_updater.go` | `UIUpdater` interface (the business↔presentation bridge). |
| `config_service.go` / `template_loader.go` / `file_service_adapter.go` | Adapters to `core` services (`ConfigService`, `TemplateLoader`, `FileService`). |

### `ui/configurator/presentation` — MVP presenter (orchestration)

**Responsibility:** Syncs GUI ↔ model via `WizardPresenter`; `fyne.Do` dispatch; save/load/async orchestration.

| File | Purpose |
|------|---------|
| `presenter.go` | `WizardPresenter` base + `SafeFyneDo` + child-window slots + DI for rules-tab recreation. |
| `gui_state.go` | Pure GUI state container (Fyne widgets only) + `ChildWindowsOverlay` + `RuleWidget`. |
| `presenter_sync.go` | Bidirectional model↔GUI sync (`SyncModelToGUI`/`SyncGUIToModel`/`MergeGUIToModel`) with stale-read guards. |
| `presenter_state.go` | `CreateStateFromModel`, `SaveCurrentState`/`SaveStateAs`, `LoadState` (9-step recovery), rule/DNS order sync. |
| `presenter_state_helpers.go` | Restore helpers extracted from `presenter_state.go` ([SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) Stage F). |
| `presenter_save.go` | Save pipeline (state-only post-SPEC-045): validate → GUI→model → `state.Save` → publishes `StateChanged` → auto-rebuild → success dialog. |
| `presenter_methods.go` | `SetSaveState`, `RefreshOutboundOptions` (+ debounced ~300 ms), `InitializeTemplateState`. |
| `presenter_async.go` | `TriggerParseForPreview`, `UpdateTemplatePreviewAsync`. |
| `presenter_thread.go` | The model belongs to the UI thread: `InUI` runs a function there and waits; background work takes a `WizardModel.Snapshot` through it and applies the result the same way. |
| `presenter_sources_changed.go` | `SourcesChanged` — the one refresh chain after any edit of sources or Directions. |
| `presenter_rules.go` | Rules-tab refresh (incl. recreate-after-LoadState via DI). |
| `presenter_ui_updater.go` | `UIUpdater` implementation (the bridge from business). |
| `preset_ref_helpers.go` | `extractTemplateDNSTags` (template DNS tag discrimination for `CreateStateFromModel`). |

### `ui/configurator/configurator.go` + `ui/configurator/utils`

- `configurator.go` — `ShowConfigWizard` entry: singleton check, model/GUI/presenter creation, template load, state.json→config.json fallback, window lifecycle.
- `utils/comparison.go`, `utils/constants.go`, `utils/truncate.go` — struct comparison, timeout/limit constants, text truncation.

---

## L6 — ui-views (tabs / dialogs / root)

### `main` (repository root)

**Responsibility:** the program entry point; lives in the repository root, not in `core`.

| File | Purpose |
|------|---------|
| `main.go` | Entry point: CLI flags answered before the controller (`-paths`, `-purge-data`, `-autostart`, `-gl-probe`), `core.NewAppController`, settings and locale load, first-run and hidden-data notices, `ui.NewApp`, UI watchdog, power-resume callback. |

### `ui` (root tabs + main views)

**Responsibility:** Root tab strip + main tabs (Core dashboard, Clash API, diagnostics, settings, help) + remote Clash API resolver + traffic bootstrap.

| File | Purpose |
|------|---------|
| `app.go` | Root tab container (Local / Remote / Diagnostics / Settings / Help); subscribes `VpnStateChanged`. |
| `local_remote_tabs.go` | Two-column composition shared by both main tabs — proxy list on the left, management on the right ([SPEC 098](../SPECS/098-F-C-LOCAL_REMOTE_TABS/SPEC.md)). |
| `core_dashboard_tab.go` | Core dashboard: sing-box status, version/download/wintun blocks, config status, state selector, subscription toast panel. |
| `core_dashboard_tab_helpers.go` / `_status.go` / `core_dashboard_subs_status.go` | Dashboard sub-builders + status updaters + subscription-status panel ([SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) split). |
| `clash_api_tab.go` | Proxy list shared by both tabs: sort/filter/ping, active-proxy tracking, selector dropdown, share-URI export, balancer pool. (Still ~1701 LOC; decomposition deferred.) |
| `clash_api_tab_helpers.go` / `_render.go` / `_autorefresh.go` | Proxy-list helpers, row rendering, auto-refresh loop. |
| `clash_remote.go` | [SPEC 064](../SPECS/064-F-C-SERVERS_TAB_REMOTE_ENDPOINT/SPEC.md) remote Clash API endpoint resolver. |
| `lxd_remote_override.go` | Scope-aware resolution of the remote override, so Local keeps talking to the local core while Remote follows the selected machine. |
| `machine_list_panel.go` | Remote tab's right column: one row per machine (name, platform, address, core state) with Configure / Start-Stop / Deploy / edit / remove and the **More** block. |
| `machine_add_window.go` | Add-machine window (invite paste, pairing). |
| `connection_window.go` / `connection_local.go` / `connection_local_daemon_darwin.go` / `_stub.go` | Connection-settings window: **Remote** tab = [SPEC 064](../SPECS/064-F-C-SERVERS_TAB_REMOTE_ENDPOINT/SPEC.md) Clash override, **Local** tab = core engine (Process / Daemon radio, install & pairing commands). |
| `command_row.go` (+ `_darwin.go`) | The row that hands a privileged command to the user — copy / open in Terminal, no privileged execution of its own. |
| `machine_profiler.go` | Per-machine Traffic Profiler instance + window ([SPEC 099](../SPECS/099-F-C-REMOTE_TRAFFIC_PROFILER/SPEC.md)); one per machine, dies with its channel. |
| `machine_host_window.go` / `machine_host_format.go` | Host-telemetry window (CPU, load, memory, temperature, FDs, disks, interfaces) with fixed-width table formatting. |
| `machine_resources_window.go` | The machine's resource store (rule-sets). |
| `servers_node_subtitle.go` / `servers_node_info.go` / `servers_row_layout.go` | [SPEC 095](../SPECS/095-F-C-NODE_SUBTITLE_AND_INFO/SPEC.md) node subtitle, info window and row layout. |
| `diagnostics_tab.go` | STUN/DNS tests, sing-box panic kill, settings persistence. |
| `settings_tab.go` / `settings_window.go` | Settings UI (language, log level, …) in standalone window. |
| `help_tab.go` | Help tab. |
| `log_viewer_window.go` | In-app log viewer (reads the debuglog sink). |
| `dialogs.go` | Common dialogs (`ShowError`/`ShowInfo`/`ShowConfirm`/`ShowCustom`) with `fyne.Do`. |
| `traffic_bootstrap.go` / `traffic_verbose.go` | Wire/open the Traffic Profiler window + verbose toggle. |
| `wizard_overlay.go` | `wizardOverlayEnabled` constant + main-window click overlay flip. |

### `ui/configurator/tabs`

**Responsibility:** Wizard tab views (Sources / Directions / Rules / DNS / Settings / Generate / Files, plus Target for a remote machine) + source-edit window.

| File | Purpose |
|------|---------|
| `source_tab.go` | Sources tab: URL input, source list, preview-all window launcher. |
| `source_edit_window.go` + `source_edit_overview.go` / `_raw.go` / `_misc.go` | Per-source edit window (settings / preview / raw JSON; exclude/expose markers). |
| `source_meta_format.go` / `source_support_link.go` | Source metadata formatting + support/web-page link. |
| `source_replace_tab.go` | **[SPEC 118](../SPECS/118-F-C-STATE_V7/SPEC.md).** Group tab of the source window: the swap (`replace`) — selector / auto group / selector with an auto default, plus the explicit swap tag (no positional tag any more). |
| `source_chain_tab.go` / `source_chain_hops.go` / `source_chain_rewrite.go` | **[SPEC 110](../SPECS/110-F-C-CHAIN_MULTIHOP/SPEC.md).** Hop-chain form: positions in packet order (drag reorder), candidate picker (node / group / Direction / builtin), `rewrite` table (protocol · key · JSON value, `null` deletes). Refuses the combinations the core rejects only at `run` — the form is the only line of defence there. |
| `target_tab.go` | Target tab for a remote machine ([SPEC 097](../SPECS/097-F-C-REMOTE_CONFIG_TARGET/SPEC.md)): gateway mode + LAN interfaces. |
| `files_tab.go` | Files tab: build `config.json` into a file, view it read-only in a separate window. |
| `settings_reactive.go` | **[SPEC 107](../SPECS/107-F-C-ENABLE_REACTIVE_CONDITIONS/SPEC.md).** Per-row gate recomputation on the Settings tab: a static dependency index updates only the rows whose condition actually changed. |
| `settings_backup.go` | LX Backup export/import UI ([SPEC 103](../SPECS/103-F-C-LX_SHARED_CONTRACT/SPEC.md) phase 4). |
| `dns_server_form.go` / `dns_template_vars.go` | **[SPEC 109](../SPECS/109-F-C-DNS_FULL_CONFIGURATOR/SPEC.md).** Per-kind DNS server forms (UDP/TCP/DoT/DoH/group) + template-declared server parameters. |
| `rules_tab.go` / `rules_unified_rows.go` | Routing rules list (add/edit/delete, SRS auto-download, per-rule outbound select). |
| `dns_tab.go` / `dns_unified_rules.go` / `dns_user_rules.go` / `dns_preset_bundled.go` | DNS servers + unified rules editor (preset + user). |
| `settings_tab.go` + `settings_tun_darwin.go` / `settings_tun_stub.go` | Template-vars settings; darwin TUN-off cleanup of root-owned leftovers with the launcher's own uid (no AEWP, [SPEC 137](../SPECS/137-F-C-CLASSIC_TUN_ROOT_OWNED_CORE/SPEC.md).1). |
| `preset_ref_edit_dialog.go` / `preset_ref_convert.go` / `preset_ref_srs.go` | Preset-ref edit/convert/SRS handling. |
| `library_rules_dialog.go` | Template-preset library picker (Add selected → CustomRules). |
| `tight_vbox.go` / `tight_hbox.go` | Compact vbox/hbox layout helpers (`tight_hbox.go` packs row icons with a negative gap, `rowIconGap`). |
| `row_scaffold.go` | Shared row scaffolding for the reorderable Rules/DNS/Sources lists: `buildRowLeftLead` (↑/↓ + checkbox), `buildRowEditDelCluster` (edit/delete icons), `newRowLabelToggleTap` (toggle on label tap), `finalizeRow` (Border + HoverRow + tooltip-hover assembly). Unifies icon spacing across builders so it can't drift per-builder. |

### `ui/configurator/dialogs`

| File | Purpose |
|------|---------|
| `add_rule_dialog.go` | Add/edit routing-rule window ([SPEC 188](../SPECS/188-F-C-RULE_CONDITIONS_TREE/SPEC.md)): name, outbound, tabs Form / JSON / DNS / Preview, save; JSON ↔ form through the condition-stack model. |
| `rule_cond_stack.go` / `rule_cond_frame.go` / `rule_cond_group.go` / `rule_cond_refs.go` | The rule form as a stack of conditions from the registry table (`contract/registry/rule_conditions.json`): stack with "AND" and "+ Condition", condition frame (fields by kind, "any of"), rule group (all of / any of, Not, nested rules), rule-set field (URL or file). |
| `rule_dialog_dns.go` / `rule_dialog_preview.go` / `rule_process_picker.go` / `rule_set_options.go` | DNS tab of the rule (options, ⚠ when the mirror is empty), Preview tab, process picker, rule-set settings (mode / interval / detour). |
| `rule_dialog.go` | Field helpers (`ParseLines`). |
| `load_state_dialog.go` / `save_state_dialog.go` | Wizard state load/save dialogs. |
| `get_free_dialog.go` | Get-free-VPN config import dialog. |
| `srs_tag.go` | SRS tag helper for rule dialogs. |

### `ui/configurator/outbounds_configurator`

| File | Purpose |
|------|---------|
| `configurator.go` / `configurator_helpers.go` | Outbound list UI (add/edit/delete/reset, global vs source scope, preset-ref badge). |
| `edit_dialog.go` / `edit_dialog_helpers.go` | Outbound create/edit window (tag/type/comment, urltest options, scope selector, ref+preset merge). (Still ~975 LOC; decomposition deferred.) |
| `flag_picker.go` | Country-flag picker. |

### `ui/configurator/autogroupform`

**Responsibility:** The auto-group settings form (`configtypes.DirectionAuto`), shared by the Direction's auto-select tab and the folded subscription's Group tab: widgets, layout, read/write.
- `form.go`.

### `ui/configurator/treepick`

**Responsibility:** Two-level tree target picker (button + popup): source detour, rule target, DNS-server detour. Split out of `tabs` so the rule dialog (`dialogs`) can use it too.
- `picker.go`.

### `ui/traffic`

| File | Purpose |
|------|---------|
| `window.go` | Traffic Profiler window coordinator (layout, live + per-process tabs, toolbar). |
| `live_view.go` | Packet list (pause/resume, sort, click-to-detail). |
| `per_process_view.go` | Process-grouped aggregation. |
| `event_detail.go` | Expanded event detail panel. |
| `process_picker.go` / `toolbar.go` | Process selection + toolbar filters/sorting. |

---

## L7 — ui-widgets / assets

### `internal/fynewidget`

**Responsibility:** Reusable, self-contained Fyne building blocks. No internal deps.

| File | Purpose |
|------|---------|
| `hover_row.go` | `HoverRow`: hover background + optional selection tint; `WireTooltipLabelHover`. |
| `check_with_content.go` | `CheckWithContent`: checkbox + content that toggles the check on tap. |
| `hover_forward.go` | `HoverForwardButton`/`Select`/`TTButton`: forward child hover to the parent row. |
| `tap_wrap.go` / `secondary_tap_wrap.go` | Tap / secondary-tap (context-menu) wrappers with modifier capture. |
| `tooltip.go` | `SetToolTipSafe` helper (consolidated tooltip type-assertion, [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) dedup). |
| `doc.go` | Package doc: embedding rules, hover-forwarding patterns. |

### `ui/icons`

**Responsibility:** Embedded SVG icon resources.
- `icons.go` — `bolt.svg` (Core tab), `telegram.svg`, `link.svg` as Fyne static resources.

### `ui/components`

**Responsibility:** Shared UI components.
- `scroll_gutter.go` — `NewScrollGutter` / `WrapInScrollWithGutter` (scrollbar spacing).
- `click_redirect.go` — the `ClickRedirect` overlay forwarding clicks to the wizard window for focus elevation. Takes `*uiservice.UIService` (a leaf package) — layering violation V1 is resolved.
