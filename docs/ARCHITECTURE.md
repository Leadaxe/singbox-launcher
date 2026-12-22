# Architecture — singbox-launcher

**🌐 Language**: English | [Русский](ARCHITECTURE.ru.md)

> Status: layer model and ADRs current as of [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) (architecture refactor &
> cleanup); §11 covers the core-engine and remote-machine seams added by SPEC
> 096–099. Branch `develop`.
> This document describes the **layer model, dependency rules, event system, state
> model, data flow, and build pipeline** of the application, plus the Architecture
> Decision Records (ADRs) that govern them.
>
> Companion documents:
> - **[ARCHITECTURE_PACKAGES.md](ARCHITECTURE_PACKAGES.md)** — per-package / per-file inventory (section 8), grouped by layer.
> - **[DATA_FLOW.md](DATA_FLOW.md)** — load / save / build / preset-toggle / edit-dialog flows (storage-time view).
> - **[WIZARD_STATE.md](WIZARD_STATE.md)** — `state.json` v6 schema.
> - **[TEMPLATE_REFERENCE.md](TEMPLATE_REFERENCE.md)** — `wizard_template.json` schema, presets, vars, `#if`.
> - **[ParserConfig.md](ParserConfig.md)** — subscription parser / share-URI reference.
> - **[API.md](API.md)** — Debug HTTP API reference.
> - **[DAEMON_AND_REMOTE.md](DAEMON_AND_REMOTE.md)** — daemon core engine, pairing, remote machines (user-facing view of §11).

---

## 1. Overview

`singbox-launcher` is a cross-platform (Windows / macOS / Linux) desktop GUI that
manages a sing-box VPN core. It is written
in Go with [Fyne](https://fyne.io) for the UI. The launcher downloads and pins a
sing-box binary — specifically the [`sing-box-lx`](https://github.com/Leadaxe/sing-box-lx)
fork (`constants.RequiredCoreVersion` — see `internal/constants/constants.go` for the current pin; built with the `with_xhttp` +
`with_awg` build tags and fetched from the fork's GitHub Releases; the fork builds
every platform, including the Windows 7 (`windows/386`) `legacy-windows-7` asset,
so XHTTP/AWG work there too — there is no upstream/legacy split anymore). It fetches
and parses proxy subscriptions (VLESS / VMess / Trojan /
Shadowsocks / Hysteria2 / TUIC / SSH / SOCKS / Naive / WireGuard, plus the Xray
JSON-array format, Amnezia `vpn://` profiles and pasted WG/AWG `[Interface]/[Peer]`
conf text) — including the **XHTTP** transport (`type=xhttp` for VLESS/VMess/Trojan,
parsed, generated into `config.json`, and round-tripped to share URIs) and
**AmneziaWG 2.0** on WireGuard endpoints (obfuscation params `jc`/`jmin`/`jmax`,
`s1`–`s4`, `h1`–`h4` — single values or `lo-hi` randomization ranges, CPS packets
`i1`–`i5`; AWG endpoint MTU kept as written, 1360 when absent) —
and assembles a working `config.json` from a user-edited **state** plus a
versioned **template**. A configuration **wizard** (the "configurator") lets users
edit subscription sources, global outbounds, routing rules, and DNS, all preview-
rendered against the same resolver pipeline the final build uses.

The runtime side launches and supervises the sing-box process (crash/restart state
machine, power sleep/resume handling, phantom WinTun-adapter cleanup on Windows),
talks to the running core through the Clash API (proxy list, switch, delay tests),
exposes an optional inbound Debug HTTP API for introspection/automation, and runs a
Traffic Profiler.

Since [SPEC 096](../SPECS/096-F-C-DAEMON_CORE_ENGINE/SPEC.md)–099 the "running core" is no longer necessarily a child process on
this machine. A `CoreBackend` seam makes two engines interchangeable — *classic*
(spawn `sing-box run`, Clash HTTP) and *daemon* (macOS: the core lives inside the
long-lived `sing-box lxd` service, driven over gRPC + admin REST) — and the same
gRPC client drives **remote machines** (router, VPS, another Mac), each with its
own wizard profile, built config, deploy, traffic profiler and host-telemetry
window. See §11.

The codebase is organized into strict downward-dependency layers
(L0–L7); [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) codified those layers, removed dead code, de-duplicated leaf
helpers, and split most large monolith files — while deliberately deferring the
high-risk lifecycle/UI-controller decompositions that need GUI runtime verification.

---

## 2. Layer model (L0 → L7)

The codebase is organized into **eight layers**. The cardinal rule:

> **Imports flow downward only.** A package in layer L*n* may import packages in
> L*n* or any lower layer, but must never import a higher layer. Where a lower
> layer needs to reach "up" (e.g. domain code notifying the UI), it does so through
> an **interface** (`UIUpdater`, `ControllerFacade`, `PresetLite`) or a **callback /
> EventBus**, never a concrete import.

| Layer | Name | Packages | Responsibility |
|-------|------|----------|----------------|
| **L0** | platform | `internal/platform`, `internal/paths` | OS abstraction behind a unified interface: power sleep/wake, HWID device-info, process enumeration, WinTun ghost-adapter cleanup, canonical filesystem path getters. `internal/paths` ([SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md)) resolves the AppDir/DataDir/LogDir layout — a package-leaf below `platform`, which imports it. Depends only on stdlib + `debuglog`/`constants`. No upward imports. |
| **L1** | shared-internal (leaf utilities) | `internal/locale`, `internal/srstag`, `internal/outboundutil`, `internal/urlsafe`, `internal/debuglog`, `internal/constants`, `internal/traffic`, `internal/textnorm`, `internal/urlredact`, `internal/ctxutil`, `internal/process`, `internal/wizardsync`, `internal/lxdclient` | Self-contained, dependency-free helpers reused across layers: i18n catalog, content-addressed SRS tag hashing, reject/drop outbound→rule mapping (single source of truth shared by core + UI), URL-scheme allowlist, leveled logging, traffic profiler (decoupled, stdlib-only), tag display normalization, URL redaction, and the mTLS client for the `sing-box lxd` daemon (pinning, invite parsing, per-machine identity — no app state). |
| **L2** | core-domain (state + build + config + template) | `core/state`, `core/snapshot`, `core/build`, `core/config`, `core/config/subscription`, `core/config/configtypes`, `core/config/parser`, `core/template`, `core/stateedit` | Pure domain: state schema/load/save/migration, the JSON build pipeline and pure resolvers, subscription fetch/parse/encode and outbound generation, template load + preset extraction, snapshot capture; `core/stateedit` ([SPEC 160](../SPECS/160-F-C-STATE_API_CRUD/SPEC.md)) — single-entry edits of a `state.State` (add a server with an optional detour, delete a server, add/delete a folder, a routing rule, a DNS server or rule) that mirror the Configurator's buttons: link/`.conf`/`vpn://`/JSON parsing over `core/config`, root-namespace tag uniqueness (`state.TakenRootTags`), NodeLink cleanup on delete; it neither saves nor rebuilds — the caller (Debug API) does, under its own mutex. Pure functions where possible; **no Fyne, no `AppController`**. |
| **L3** | services + lifecycle | `core/services`, `core/uiservice`, `core/events`, `core` (`controller.go`, `process_service.go`, `config_service.go`, `rebuild.go`, `auto_update.go`, `backend*.go`, `daemon_manager*.go`, `main.go`, downloaders) | Stateful service implementations (`FileService`/`APIService`/`StateService`/`SRSDownloader`, the remote-machine registry / transport / deploy-resource collector), the UI-callback container (no Fyne deps), the typed `EventBus`, app/process lifecycle orchestration, and the `CoreBackend` engine seam (`LegacyBackend` / `DaemonBackend`). **Owns the EventBus and all DI wiring.** |
| **L4** | api / remote-control | `api`, `core/debugapi` | Outbound Clash API client (`api/`) and inbound Debug HTTP API (`core/debugapi`) that introspects/controls the app through a `ControllerFacade` interface. Both sit above domain but are reachable from services; `debugapi` talks to the controller only via an interface. |
| **L5** | ui-presentation (configurator MVP) | `ui/configurator/presentation`, `ui/configurator/business`, `ui/configurator/models`, `ui/configurator/configurator.go`, `ui/configurator/utils` | MVP layers for the wizard: **presentation** (orchestration + `fyne.Do` dispatch), **business** (pure logic behind the `UIUpdater` interface — never imports Fyne), **models** (pure `WizardModel` + slot/order containers). `business → models → core-domain`; `presentation → business`; **business never imports presentation**. |
| **L6** | ui-views (tabs / dialogs / root) | `ui` (`app.go` + `*_tab.go`), `ui/configurator/tabs`, `ui/configurator/dialogs`, `ui/configurator/outbounds_configurator`, `ui/traffic` | Fyne views: root tab strip, main tabs (Local = proxy list + core dashboard, Remote = proxy list + machine list, then Settings / Diagnostics / Help), configurator tabs/dialogs, outbounds configurator, traffic profiler window, and the per-machine windows (add-machine, connection settings, host telemetry, resources, machine profiler, the Service window, the machine's live core log). The Service window (`ui/service_*.go`, [SPEC 161](../SPECS/161-F-C-MACHINE_SERVICE_WINDOW/SPEC.md)) is one view for the local daemon and for each machine — see §11.8. Subscribes to EventBus / UIService callbacks; reads core-domain for rendering. |
| **L7** | ui-widgets / assets | `internal/fynewidget`, `ui/icons`, `ui/components` | Reusable, self-contained Fyne building blocks and assets: hover rows, check-with-content, hover forwarding, tooltips, scroll gutter, embedded SVG icons. Pure Fyne composition, with no dependency on `core` (the former `click_redirect.go` exception was removed — see §3, V1). |

### Dependency diagram

```mermaid
graph TD
    L7["L7 ui-widgets / assets<br/>fynewidget · icons · components"]
    L6["L6 ui-views<br/>ui/*_tab · configurator/tabs · dialogs · traffic"]
    L5["L5 ui-presentation (MVP)<br/>presentation · business · models"]
    L4["L4 api / remote-control<br/>api · core/debugapi"]
    L3["L3 services + lifecycle<br/>controller · process · config · rebuild · services · uiservice · events"]
    L2["L2 core-domain<br/>state · build · config · subscription · template · snapshot"]
    L1["L1 shared-internal<br/>locale · constants · debuglog · traffic · outboundutil · …"]
    L0["L0 platform<br/>internal/platform"]

    L6 --> L5
    L6 --> L4
    L6 --> L3
    L6 --> L2
    L6 --> L7
    L5 --> L4
    L5 --> L3
    L5 --> L2
    L5 --> L7
    L4 --> L3
    L4 --> L2
    L3 --> L2
    L3 --> L1
    L3 --> L0
    L2 --> L1
    L2 --> L0
    L1 --> L0

    classDef ui fill:#e8f0ff,stroke:#3366cc;
    classDef core fill:#eaffea,stroke:#339933;
    classDef base fill:#fff4e0,stroke:#cc8800;
    class L7,L6,L5 ui;
    class L4,L3,L2 core;
    class L1,L0 base;
```

ASCII fallback (arrows = allowed import direction, always downward):

```
L7  ui-widgets / assets ─────────────────────────────────┐ (reached up to by L6/L5)
L6  ui-views ────────────────► L5, L4, L3, L2, L7
L5  ui-presentation (MVP) ────► L4, L3, L2, L7
L4  api / remote-control ─────► L3, L2
L3  services + lifecycle ─────► L2, L1, L0          (owns EventBus + DI)
L2  core-domain ──────────────► L1, L0              (pure; no Fyne, no controller)
L1  shared-internal ──────────► L0
L0  platform ─────────────────► (stdlib only)
```

> **Upward escape hatches (by design, not violations):**
> - `core/debugapi` (L4) → `AppController` via the `ControllerFacade` interface.
> - `ui/configurator/business` (L5) → presentation via the `UIUpdater` interface.
> - `core/template`'s `PresetLite` interface lives in `core/state` to break a cycle.
> - L3 → L6/L5 notifications go through the EventBus and UIService callbacks.

---

## 3. Layering rules + known violations

The single rule (imports flow downward; cross-layer-up only via interface/callback)
is mostly upheld — `internal/platform`, `internal/traffic`, `internal/lxdclient` and
`api` have no upward imports; `business` never imports Fyne; `debugapi` uses a
facade. [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) codified the layers specifically so the few real violations become
visible and trackable; the [SPEC 094](../SPECS/094-F-C-SUBSCRIPTION_PARSER_PARITY/SPEC.md)–099 cleanup pass then closed V1 and V3.

| # | Violation | Location | Status | Designed fix |
|---|-----------|----------|--------|--------------|
| V1 | An L7 widget package imports `singbox-launcher/core` to reach `UIService.WizardWindow` for focus elevation. | `ui/components/click_redirect.go` → `core` | **Fixed** ([SPEC 094](../SPECS/094-F-C-SUBSCRIPTION_PARSER_PARITY/SPEC.md)–099 cleanup pass, `ce8048e`) | Done: `ClickRedirect` now takes `*uiservice.UIService` — a leaf package — instead of the whole `*core.AppController`. `ui/components` no longer imports `core` at all, which also cut `ui/traffic` from 20 transitive internal deps to 8, making its documented isolation from `AppController` factual. |
| V2 | A root main tab (L6) reaches sideways/down into the configurator package and its models. | `ui/core_dashboard_tab.go` → `ui/configurator` + `ui/configurator/models` | **Open** (intentional "launch wizard from dashboard"; over-broad). ID validation and the saved-state switch are already in `core/state` and `core/saved_states.go`. | Narrow to a launcher entrypoint. ([SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) P6) |
| V3 | `GetController()` fallback constructs a half-wired `AppController` divergent from `NewAppController`, creating two construction paths. | `core/controller.go` `GetController()` | **Fixed** (the fallback is gone) | Done: `GetController()` now just returns the singleton (nil before construction), `NewAppController` in `main()` is the only construction path, and `GetControllerOrPanic()` covers callsites that cannot proceed without it. The *field/lock extraction* half of ADR-070-7 remains deferred (§10.2). |
| V4 | Legacy `State.CustomRules`/`DNSOptions` and canonical `State.Rules`/`DNS` are kept as **parallel sources of truth** inside the domain layer (a layering-of-truth violation, not a package-edge one). | `core/state` load/sync helpers | **Open** (deferred; see ADR-070-2) | Make canonical `Rules`/`DNS` the sole stored truth; derive legacy views on-demand in the UI/business layer. |
| V5 | `StateChanged` + `ConfigBuilt` are published from L3/L5 but have **zero EventBus subscribers**, while `VpnStateChanged` uses **both** EventBus and a legacy UIService callback (`UpdateCoreStatusFunc`) — a dual-wiring inconsistency across the L3/L6 boundary. | `core/services/state_service.go`, `core/rebuild.go`, `presenter_save.go` (publishers); no subscribers | **Open** (deferred; see ADR-070-3, [SPEC 047](../SPECS/047-F-C-TYPED_EVENT_BUS/SPEC.md) phase 6) | Wire `ConfigBuilt`/`StateChanged` subscriptions in the dashboard and retire the parallel callbacks. |

> A CI import-graph check that enforces the L*n* → L*≤n* rule is **planned** (ADR-070-1) but not yet implemented.

---

## 4. Event system

### 4.1 The EventBus (`core/events`)

The launcher has a small, typed, **synchronous** event bus introduced in [SPEC 047](../SPECS/047-F-C-TYPED_EVENT_BUS/SPEC.md).

- **Typed.** Each event is an `events.Event{Kind EventKind, Payload any}`. The
  payload type is fixed per kind (`StateChangedPayload`, `ConfigBuiltPayload`,
  `VpnStateChangedPayload` in `payloads.go`).
- **Synchronous.** `Publish` invokes every subscriber's `Handler` **in the calling
  goroutine**, in order. Handlers must be cheap and must not block (no network/IO).
- **Panic-isolated.** A panicking handler is recovered so it cannot take down the
  publisher or sibling handlers.
- **`Subscribe` returns a `Cancel` closure** (idempotent) and is thread-safe; the
  handler map is guarded by an `RWMutex`.
- The concrete implementation is `MemoryBus` (`memory_bus.go`); the `AppController`
  owns the single instance (`ac.EventBus`).

```go
// usage
cancel := bus.Subscribe(events.VpnStateChanged, func(ev events.Event) {
    p := ev.Payload.(events.VpnStateChangedPayload)
    // cheap UI refresh dispatch …
})
defer cancel()

bus.Publish(events.Event{Kind: events.ConfigBuilt, Payload: events.ConfigBuiltPayload{OK: true}})
```

> **Stage A cleanup ([SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md), done).** The bus surface was trimmed to only the
> kinds that have a real producer or consumer. Removed: the dead `EventKind`s
> `SubscriptionUpdated`, `AutoUpdateStatus`, `PowerResume`, and the
> `ProxyActiveChanged` subscriber (it had no publisher); plus the unused
> `Bus.SubscribeAll` interface method and its `MemoryBus` "all"-subscriber slice.
> `events.go` now defines **exactly three** kinds.

### 4.2 Live event catalog

| Event | Payload | Publisher(s) | Subscriber(s) | Status |
|-------|---------|--------------|---------------|--------|
| **VpnStateChanged** | `VpnStateChangedPayload` | `core/controller.go:474` (on `RunningState.Set` running-bool transition) | `core/auto_update.go:71` (retry failed sources), `ui/app.go:155` (refresh Core-tab icon via `fyne.Do`) | **Wired** — but dual-delivered: also fanned out via the legacy `UpdateCoreStatusFunc` callback. |
| **ConfigBuilt** | `ConfigBuiltPayload{OK bool}` | `core/rebuild.go:188` (OK=false on check failure), `core/rebuild.go:221` (OK=true on successful write+validate) | **none** | **Dead-subscribe** — published, never consumed via the bus. Config-status UI is currently driven by the `UpdateConfigStatusFunc` callback instead. |
| **StateChanged** | `StateChangedPayload` | `core/services/state_service.go:207` (dirty-marker mutations), `ui/configurator/presentation/presenter_save.go:174` (on Configurator Save) | **none** | **Dead-subscribe** — published, never consumed via the bus. |

### 4.3 Legacy UIService callbacks (still in use)

In parallel with the bus, `core/uiservice` holds a set of callback fields the UI
registers handlers on. These pre-date the EventBus and remain the primary mechanism
for several signals:

| Callback | Role | Migration direction |
|----------|------|---------------------|
| `UpdateCoreStatusFunc` | VPN-state UI refresh (Start/Stop/Restart button states) | Parallel to `VpnStateChanged`. Retire in favor of the bus subscription. |
| `UpdateConfigStatusFunc` | Config-status label / Update-button gating / dirty markers | Replace with a `ConfigBuilt` subscription in the Core dashboard. |
| `UpdateParserProgressFunc` / `ShowSubsResultFunc` | Multi-shot subscription progress + final toast | **Keep** — multi-shot progress; could become a typed progress event later (low priority). |
| `RefreshAPIFunc` / `ResetAPIStateFunc` / `AutoPingAfterConnectFunc` | Clash-API refresh/reset/auto-ping wiring | **Keep** — out of scope for [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) event cleanup. |

> **Migration direction (ADR-070-3).** The target is: `VpnStateChanged`,
> `ConfigBuilt`, and `StateChanged` are delivered **exclusively** through the
> EventBus, and `UpdateCoreStatusFunc`/`UpdateConfigStatusFunc` are removed. That
> consolidation is **[SPEC 047](../SPECS/047-F-C-TYPED_EVENT_BUS/SPEC.md) phase 6 / [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) P5** and is **not yet done** — the
> dual-wiring described above is the current reality. The publish calls for
> `ConfigBuilt`/`StateChanged` are kept (not deleted) precisely so the subscribers
> can be wired without re-plumbing publishers.

### 4.4 Configurator window registry ([SPEC 178](../SPECS/178-F-C-PARALLEL_TARGET_WINDOWS/SPEC.md))

`UIService` keeps the open Configurator windows in a registry keyed by target
(`TargetSpec.WizardWindowKey()`: `local` or `machine:<id>`), one window per target,
instead of a single `WizardWindow` field. `ShowConfigWizard` / `ShowConfigWizardForMachine`
focus the window of *their* target or open a new one next to the others; the window
title carries the target (`Config Wizard — Local` / `Config Wizard — <machine name>`),
and closing a window removes only its own key. Each entry carries its own
`FocusChildWindows` (View / Outbound Edit / rule dialogs belong to that Configurator).
Consumers ask a specific question: the main-window click overlay is shown while
`WizardWindowCount() > 0` and raises `AnyWizardWindow()` (local first); the TUN-rights
dialog blocks "Switch to proxy mode" only while `LocalWizardOpen()`. All registry access
is UI-thread only.

The tailnet state root of a machine (`TargetSpec.TailscaleStateDir`) is no longer a
package global set when a window opens: `ParseAndPreview` copies it from the window's
`model.Target` into the build-only field `ParserConfig.TailscaleRemoteStateDirRoot`
(`json:"-"`), and `GenerateOutboundsFromParserConfig` passes it to
`EmitNodeJSONsFor`. Local builds (local window, rebuild outside the Configurator) never
set it, so a machine path cannot leak into the local `config.json`. Window previews
(source JSON tab, folder copy, Add server) use the same root via
`wizardbusiness.TailscaleRemoteRootOf(model)`.

The same rule covers the other machine-owned build inputs ([SPEC 186](../SPECS/186-B-C-REMOTE_BUILD_TARGET_INPUTS/SPEC.md)), carried in the
build-only field `ParserConfig.BuildTarget` (`wizardbusiness.BuildTargetOf(model)`,
nil for Local): the node gate uses the machine's OS and the core version from its
daemon passport instead of the launcher's probes (the machine's build tags are unknown,
so the tag gate and the chain probe are not applied to it), and `@vars` in direction
options resolve from the machine's Settings (`config.BuildVarSubstituterFor`). Template
presets are filtered by the target OS: `TemplateData.Presets` holds the launcher-OS
selection, `TemplateData.ForTarget(target)` re-selects from `AllPresets`, and the model
calls it after every `Target` change (`WizardModel.SyncTemplateToTarget`).

The traffic profiler windows (local singleton + one per machine) put the target into
the title the same way (`WindowDeps.Subject` → `FormatRecordingTitle(subject, session)`),
including while recording.

---

## 5. State model

### 5.1 Current state model: canonical v10 + Load-only legacy view

`core/state.State` (`state.go`) holds the canonical data and a set of legacy fields.

- **Canonical fields:** `Sources[]` (a union by `kind`: server / chain / auto /
  folder / subscription, with materialized `nodes[]`; types in `sources_v7.go`),
  `Directions[]`, `Rules[]` (kind = preset / inline / srs), `Vars`, `DNS`
  (`servers[]` / `rules[]` with a kind discriminator), `WarpAccounts` and the meta
  fields. They are the only source of truth.
- **Save** (`save.go`) serializes only the canonical fields through `marshalDisk`:
  `meta.version = 10`, `meta.schema.name = sources_v10`. Save reads no legacy field;
  there is no reverse sync from a legacy view into the canonical fields. Every
  mutation goes to the canonical fields.
- **Load** (`load_router.go`) reads the schema version once (`sniffSchema`) and
  routes the file. v8 and newer go to `parseV8` (`disk_v8.go`;
  `disk_v8_flat_identity.go` lifts flat subscription identity keys into the
  source). v7 goes through `migrateV7DocToV8` and then `parseV8`. v2–v6 go through
  the legacy parsers (`load_v6.go`, `load_v5.go`, `load_v2_v3_v4.go`) and the
  migrations to the current shape. Before Load migrates a v2–v6 or v7 file it writes
  a copy next to it (`<path>.v6.bak`, `<path>.v7.bak`). Every parser ends with
  `syncLegacyFromCanonical` (`sync_to_legacy.go`) and `normalizeNilSlices`
  (`load_normalize.go`).
- **`ParserConfig`** is a read-only projection built once on Load:
  `syncLegacyFromCanonical` converts `Sources[i]` into `ParserConfig.Proxies[i]`
  one to one and copies `Directions` into `ParserConfig.Outbounds`. Build paths that
  re-read the state from disk use it (`loadParserConfigForUpdate` in
  `core/config_service.go`, `core/rebuild_snapshot.go`). After an in-memory mutation
  of `Sources` the projection of the same instance is stale, so mutating code does
  not read it.
- **Legacy rule and DNS fields.** `CustomRules` is derived from `Rules` on Load
  (`legacyCustomRulesFromV6`, `RebuildLegacyRuleView` in `load_v6.go`); outside
  `core/state` only counters read it (`main.go`, `ui/core_dashboard_tab.go`).
  `DNSOptions`, `SelectableRuleStates` and `RulesLibraryMerged` are filled only when
  a v2–v5 file is parsed. For such a file `deriveV6FromLegacy` (`load_v5.go`) fills
  empty `Rules`/`DNS` from `CustomRules`/`DNSOptions`, so the next Save keeps the
  user's rules and DNS.
- **Schema gate** (`schema_gate.go`). `SchemaVersionOfFile` / `SchemaVersionOfBytes`
  read the schema major without Load. The Debug API paths that copy a state between
  machines or patch a remote machine's rules and DNS refuse a file whose major is
  newer than `SchemaMajor` (`SchemaMismatchError`); a file of an older major goes
  through the migration.

### 5.2 Remaining legacy fields (ADR-070-2)

The write path has one shape. The dual state remains only in memory: `State` still
carries `ParserConfig`, `CustomRules`, `DNSOptions`, `SelectableRuleStates` and
`RulesLibraryMerged` (layering violation **V4** above).

The target of ADR-070-2:

- the legacy views become projections computed by their readers, not fields of
  `State`;
- the conversion from legacy fields stays only as a migration step for v2–v5 files;
- `deriveV6FromLegacy`, `legacyCustomRulesFromV6` and the legacy fields are removed.

The work is deferred to [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) P6 (see §10): it needs a GUI check of save and load
on the Rules, DNS and source tabs.

### 5.3 On-disk schema migration

`Load` parses any v2..v10 disk shape and normalizes forward to the canonical
in-memory `State`; `Save` always writes v10. Schema detection routes to per-version
parsers (`load_router.go` → `parseV8` in `disk_v8.go` for v8+, `migrateV7DocToV8`,
`load_v6.go` / `load_v5.go` / `load_v2_v3_v4.go`), each ending with
`syncLegacyFromCanonical` and `normalizeNilSlices` (`load_normalize.go`). See
[WIZARD_STATE.md](WIZARD_STATE.md) for the full schema.

---

## 6. Data flow

The launcher has two driving flows: **ingest** (subscription → nodes → state →
config) and **UI edit** (wizard → state → rebuild). Both converge on a single config
writer. (For the storage-time view with diagrams, see [DATA_FLOW.md](DATA_FLOW.md).)

### 6.0 Node flow: three stages from text to body ([SPEC 131](../SPECS/131-F-C-UNIFIED_NODE_PIPELINE/SPEC.md))

Whatever a node arrives as — a share link, a hand-written JSON object, a
subscription body, a WireGuard `.conf`, a backup entry or a form edit — its
**body** is produced by exactly one sequence:

```
text ──▶ 1. mapper ──▶ 2. sanitizer ──▶ 3. emitter ──▶ state.Node{Body, Warnings[]}
         (dialect)     (registry rules)   (table)                    │
                                                                     ▼  build
                                                      core/platform gate ──▶ config.json
```

1. **Mapper** (`core/config/linkmap`, driven by the `contract/registry/**/mappers.*`
   tables) translates a dialect into the canonical sing-box shape:
   `sni`→`tls.server_name`, `?ed=N`→`max_early_data`, Xray
   `streamSettings.*`→`transport.*`. **Which** value goes **where** is declared by
   the registry, not written in Go: there is no scheme or protocol name in the
   engine, because every such name would be a second copy of a rule that already
   exists as data. It decides nothing about *values*; its only refusals are "form
   not recognised" and "syntax unparseable". Architecture —
   `contract/docs/MAPPER_ENGINE.md`.
2. **Sanitizer** (`core/config/nodeflow.Sanitize`) applies the rules of
   `contract/registry/**` — type, enum, format, per-scheme bans, conflicts,
   unknown keys. Anything removed or coerced produces a `{code, path}` warning.
   The code knows no protocol by name; every scheme-specific difference is data.
3. **Emitter** (`core/config/nodeflow.Emit`) walks the registry's field order and
   writes what the sanitizer left. No per-scheme branching and no type asserts —
   the values are already coerced.

`core/config.materializeBody` is the single entry point to that sequence, and
`state.Node.Body` is only ever written from its output.

Two properties fall out of this, and both are load-bearing:

- **A value the core rejects fatally cannot reach a body.** sing-box refuses a
  `config.json` *whole* on one bad field, so a single bad node from a
  500-node subscription would otherwise leave the user with no VPN at all.
  `TestCorpusBodiesPassSingboxCheck` enforces this by assembling every corpus
  case into one config and running the pinned core's `check`.
- **The body is frozen; the core is not.** A body carries the fields of whatever
  core wrote it, so the version/platform gate (`nodeflow.GateForCore`, driven by
  `min_core`/`platform` in the registry) runs at *build* time and omits keys the
  target core does not know. The node stays; only the runtime is narrowed, so no
  ⚠ is raised. The node-level gate is a different class: it drops the whole
  node before emission. It is table-driven too (`nodeflow.NodeCoreRefusal`):
  a protocol body, a field or a range form (`range_form`) that declares
  `on_core_unsupported: drop_node` names its requirement (`build_tag`/
  `min_core`) and code; the app layer only supplies the core's build tags
  (`config.CoreBuildTagsProbe`, from `sing-box version`) and version. Dropped
  nodes travel as `OutboundGenerationResult.CoreSkips` into the build report
  (`core_unsupported`). Chains keep their own gate (`ChainSupportProbe`).

[SPEC 142](../SPECS/142-F-C-REGISTRY_LOCAL_RULES_PURGE) removed the last hand-written per-scheme rules about node fields from
Go; every such rule is now registry data, read by the same three-stage engine
above, and `TestRegistryCodeRefsResolve` (`core/config/registry_refs_test.go`)
keeps the registry's own pointers to code (`refs.go`, `impl`/`go`/`note`)
truthful — it fails the Contract CI job on any `.go` change if a referenced
file or identifier no longer exists. Two attributes and two post-walk
primitives came out of that work:

- **Field role** (`role: credential | private_key`, top-level body fields
  only) — `registry.FieldWithRole` finds a node's account secret
  (UUID/password/username slot) and its private-key field by role instead of
  a per-scheme table, so link and JSON inputs agree on what goes in the
  userinfo slot and which share links need a "contains a private key"
  confirmation.
- **Field allowed on a body** — `registry.Registry.FieldAllowedOn` answers
  "would the sanitizer keep this field in this finished body" (scheme gate plus
  every `conflicts` relation with its `when`/`unless_set`). Code that writes
  fields after the sanitizer — the build's global anti-DPI TLS transforms
  (`core/build/tls_transforms.go`) — asks it per node, so MASQUE on
  `vhttp: h3` gets no TLS fragmentation (contract 1.1.64).
- **Fields yielding to a build-written field** — `registry.Registry.YieldsTo`
  is the other side of the same question: which fields of a finished body the
  sanitizer would drop by a `conflicts {with}` relation if the managed
  neighbour `with` had been present during the walk. `detour` is written by
  the build after the sanitizer (`ApplyCanonicalNodeLinks` →
  `resolveCanonicalDetour`), so right after it is set
  `yieldToBuildDetour` drops the yielding fields with the relation's code into
  the build report — WireGuard `listen_port` gives way to `detour`
  (`detour_with_listen_port`), `tls.fragment` too (`detour_with_tls_fragment`,
  contract 1.1.84); the detour itself stays (fail-closed). No
  scheme names in code (contract 1.1.65). A materialised node is emitted
  from its frozen `EmitBody`, so the removal itself happens where `detour`
  meets the body — `stampTagAndDetour` → `yieldBodyToDetour` — for
  Directions and chain owners alike (chains log it via `yieldChainDetour`).
  During the sanitizer walk a managed field counts as absent for relations:
  a `detour` that arrived in the input never reaches the core and must not
  drop a neighbour.
- **`requires[].set`** — a missing required neighbour is *materialised* (with
  a warning code) instead of the field being dropped, and **`coerce_when`** —
  a field's already-valid value is replaced under a condition (also coded).
  Both are judged on the finished body after the sanitizer's normal walk
  (`deferred`, mode `final`), which is how REALITY↔uTLS became one registry
  rule instead of a build-time patch (`nodeflow.NodeCoreRefusal`'s sibling for
  values). Bodies the build does not run through the sanitizer — frozen state
  bodies, manual `config_json` — still get these two as repairs via
  `nodeflow.Repairs`, with the code going to the log instead of a stored
  warning.

Contract 1.1.123 ([SPEC 168](../SPECS/168-F-C-NODE_FORMS/SPEC.md)) makes `form` the single source of every node
form. A scheme opts into a shared section by putting `form` on its ref field
(`server`/`server_port` → `dialer.common`, `tls`, `transport`); fields of
`tls.json` and of `transports.json` variants carry their own `form`, minus
the scheme's `forbidden_for` and the ref field's `exclude_fields` /
`exclude_variants`. The transport discriminator becomes a selector, variant
fields are visible only for their variant, an array of objects is edited as
its element `[0]` (`peers.0.address`), `form.fixed` values are always written
and never drawn (`tls.enabled` for Hysteria2, Trojan, naive, masque), and
`form.implies` writes companion keys (`tls.utls.enabled` with a fingerprint).
`registry.FormFields` lists the drawn fields; the UI side is one model
(`ui/configurator/business/node_form_model.go`, labels by body path in
`node_form_labels.go`) and one view (`ui/configurator/dialogs/node_form_view.go`)
used by Add server and by the node window (`tabs/source_form_edit.go`). The
form hands out a body already run through the sanitizer and emitter, so
registry defaults (WireGuard `allowed_ips`, the AmneziaWG MTU) are in the
stored body.

Contract 1.1.122 ([SPEC 167](../SPECS/167-F-C-OPENCONNECT_FORM/SPEC.md)) added three registry primitives for protocols
whose core config is large and mostly pass-through (OpenConnect). **Wildcard
`*`** — an entry `"*"` in an object's `fields` (listed in `order`) lets the
keys the registry does not describe pass through that object untouched, with
no `unknown_key`, while the described ones keep their own rules. It is not
inherited: a `*` at the body root leaves a described `tls` object strict, and
a loose `tls` needs its own `*` in `tls.fields`. The position of `*` in
`order` is the emission slot of the pass-through keys (alphabetical). It
replaced `fields_unchecked`, which was exactly `order: ["*"]`; the sanitizer
and emitter lost their `FieldsUnchecked` branches. The **`form` attribute**
(`form { block, visible_when, required, required_unless, min, max }` on a
field, `form { blocks[], choices[] }` on a body, loaded by
`core/config/registry/form.go`) is read by the node forms only; the
sanitizer, emitter, gate and mapper do not see it, and a field hidden by the
form is not removed from the body. The **`variant` role** names the one field
whose value becomes the second part of the node label after `transport` and
`vhttp` (`openconnect·fortinet`). `server`/`server_port` are materialised
into a body (`core/config/node_materialize.go`) only when the scheme
describes them.

Warnings are derived data — recomputable from `origin.raw` — and are stored only
so the UI can draw ⚠ without re-parsing. `nil` means "never counted" and an empty
list means "counted, clean"; a one-time pass at load turns the former into the
latter for nodes saved before the pipeline existed.

### 6.1 Ingest → state → build → config.json → run

1. **INGEST (subscription → nodes).** UI/auto-update triggers
   `config_service.UpdateConfigFromSubscriptions` → `refreshOneSubscriptionSource` →
   `fetcher.FetchSubscriptionWithMetaFor` (HTTP GET with HWID/UA headers, max 10 MB,
   announce-header decode) → `decoder.DecodeSubscriptionContent` (base64 strip) →
   `config.MaterializeSubscriptionBody` → `subscription.ParseSubscriptionBody`
   (the only body parser); `subscription.ClassifySubscriptionBody` picks one of
   three branches:
   - **URI list** — `subscription.ParseNode` per line, which hands the raw text to
     the registry engine (`core/config/linkmap`): the section is chosen by the
     registry's `detect`, its table builds the sing-box body. Two branches stand
     beside the engine: the Amnezia `vpn://` profile, and "scheme not supported"
     for text no section recognises;
   - **Xray JSON array** — `ParseNodesFromXrayJSONArray`;
   - **sing-box JSON** (single outbound / outbound array / whole config / config
     array, [SPEC 094](../SPECS/094-F-C-SUBSCRIPTION_PARSER_PARITY/SPEC.md)) — `ParseSingboxBody`: `outbounds` + `endpoints` are read as
     one list, service types (`direct`/`block`/`dns`) are skipped, `detour` chains
     are resolved up to 8 hops with cycle detection, `selector`/`urltest` become
     the source's local outbounds, and `route`/`dns`/`inbounds`/`experimental` are
     ignored by design (reported back for the UI).

   Then skip-filter + dedup + raw-tag uniquification → `Subscription.nodes[]`;
   tag prefix/postfix is applied later, at emission (`EmitCanonicalSource`).

   An imported `selector`/`urltest` becomes a **node** with scheme `group`
   (`configtypes.SchemeGroup`), sitting in the same list as regular nodes. It has
   no privileges: it never enters the wizard's Directions tab, routing rules do
   not reference it, and its membership is not user-editable. That tab stays
   reserved for the launcher's own **channels**, which do drive routing. For
   sing-box the node still emits as a real selector/urltest inside `outbounds`
   (`generateGroupNodeJSON`).

   `ParseSubscriptionBody` returns a `ParsedBody` — entries (groups included, with
   members resolved to raw tags) plus the config sections the parser deliberately
   ignores.

   Within a single source, nodes are deduplicated by content signature ([SPEC 094](../SPECS/094-F-C-SUBSCRIPTION_PARSER_PARITY/SPEC.md) D3)
   **before** tags are assigned, otherwise `MakeTagUnique` would hand a duplicate
   a `…-2` tag first. The key is `config.LegacyNodeIdentityHash`: sha256 over the
   emitted outbound JSON with `tag` and `detour` removed and keys sorted. The
   emitter lives in `config` while the parser lives in `subscription`, so the
   dependency is injected top-down via `subscription.LegacyNodeIdentityHashFunc`
   (wired in `core/controller.go`): a direct call would close an import cycle.
   The hash is only a dedup key within one parse; a node's identity is its tag.
   With the hook unset the parser still works, it simply does not deduplicate.
2. **MATERIALIZE + STATE WRITE.** `refreshOneSubscriptionSource` first runs the
   subscription's import rules over the freshly parsed nodes
   (`config.ApplyImportRules`, engine `core/config/importrules`,
   [SPEC 213](../SPECS/213-F-N-SUBSCRIPTION_IMPORT_RULES/SPEC.md)): a patched body
   passes the registry rules (`MaterializeEditedBody`), a rename goes to
   `Node.RuleTag` (the raw tag stays the identity), enable/disable verdicts are
   handed to the merge. Then it merges the nodes into the source's `nodes[]` by raw
   tag (`state.MergeSubscriptionNodes`) and
   replaces `Meta`/`updateStatus`; a failed fetch or an untrusted parse leaves
   `nodes[]` untouched. An answer with `X-Hwid-Not-Supported` and no real node in it
   (`SubscriptionFetchMaterial.HasRealNodes`) keeps the previous headers too, writes
   `HWIDNotSupportedNotice` to the status and the safe response headers to the log.
   No subscription body is kept on disk: the materialized nodes
   are the cache. After the sweep
   `state.Save` → `marshalDisk` (v10 layout) → atomic write (`.tmp` + `Sync` + `Rename`).
3. **OUTBOUNDS CHECK.** `config.GenerateOutboundsFromParserConfig` (three passes:
   `buildOutboundsInfo` → `computeOutboundValidity` topological sort →
   `generateSelectorJSONs`) runs over the materialized nodes for the build report;
   an empty result fails the Update. `ClearCacheStale` + `MarkConfigStale` set.
   **`config.json` is NOT written here**; the Update then calls `RebuildConfigIfDirty`
   (not when it runs as that function's own auto-Update fallback).
4. **BUILD (state → sing-box config).** `rebuild.RebuildConfigIfDirty` (the sole
   `config.json` writer; noop fast-path when clean and not forced) →
   `buildSnapshotFromState` emits the outbounds from `nodes[]` with no network and
   no body parsing (no nodes in any enabled subscription → auto-Update first) →
   `config_service.buildContextFromState` assembles
   `BuildContext{Template, Vars, Cache, DNS, Route, Preset}` → `build.BuildConfig`
   (pure) dispatches per section: `BuildOutboundsSection`,
   `MergeDNSSection → MergePresetsIntoDNS (ResolveDNS)`,
   `MergeRouteSection → MergePresetsIntoRoute (ResolveRoute → ExpandPreset per
   preset-ref)` → concat final JSON → `atomicWriteConfig(ConfigPath, …)`.
5. **RUN.** User Connect → `ProcessService.Start` → `RebuildConfigIfDirty` pre-start
   hook (applies Wizard-Save dirty markers, [SPEC 068](../SPECS/068-Q-C-CODE_THREAT_MODEL/SPEC.md)) → launch sing-box + `Monitor`
   goroutine → `RunningState.Set(true)` → publish `VpnStateChanged` → auto_update
   retry + `ui/app` Core-tab refresh + auto-ping arm.

### 6.2 UI edit → state → rebuild

User edits the `WizardModel` (Sources / GlobalOutbounds / Rules / DNS) in the
configurator tabs → presenter syncs GUI → model (`ReconcileRuleOrder`,
`EmitStateRulesInAxisOrder`, `SyncDNSByOrderToState`) on Save → `presenter_save`
validates → `state.Save` (v10) → publish `StateChanged` + auto-`RebuildConfigIfDirty`
→ success dialog. The next Start re-applies via the pre-start rebuild hook.

### 6.2.1 config.json → node details in the UI ([SPEC 095](../SPECS/095-F-C-NODE_SUBTITLE_AND_INFO/SPEC.md))

The Servers list is driven by `api.ProxyInfo` from the Clash API, which carries
only `Name`, `ClashType`, `Delay` and `Traffic` — no transport, no TLS, no group
membership. Everything the UI shows beyond a tag and a latency therefore comes
from the generated `config.json`, read back through
`ui/configurator/business.LoadConfigNodes` → `ConfigNodes.Lookup(tag)`.

That read-back feeds the row subtitle (`vless·tcp·Reality+Vision`), the group
mode badge (`⚖️ [37]` for `mode: round_robin`, `🎯 [11]` otherwise) and the Info
window. A tag missing from the config is not an error — the Clash API can report
a node from a config that has since been regenerated — and the UI simply omits
the detail.

The source Preview tab needs the same detail **before** any config exists: the
subscription has only just been parsed and not yet saved. It therefore reads
straight from `ParsedNode` via a parallel pair of files
(`ui/configurator/tabs/preview_node_subtitle.go`, `preview_node_info.go`).

### 6.3 The single-writer invariant (ADR-070-4)

> **`config.json` has exactly one writer: `rebuild.RebuildConfigIfDirty`.**
> Verified in code: `RebuildConfigIfDirty` is the only function that calls
> `atomicWriteConfig(ac.FileService.ConfigPath, …)` (`core/rebuild.go:170`).
> `Start()` rebuilds before launching sing-box (pre-start hook); `Update()`
> auto-rebuilds on cache success; `RebuildConfigIfDirty` noop-skips when clean and
> not forced. Neither `Start` nor `Update` writes `config.json` directly. This
> invariant prevents stale-config-on-start regressions and is the anchor of the
> Start/Build/Save state machine.

---

## 7. Build / config pipeline

The build pipeline is a **pure resolver pipeline** (ADR-070-5): impure concerns
(network fetch, state I/O, UI signaling) live in `config_service`/`services`, and the
actual JSON assembly is a pure function over an explicit `BuildContext`.

```
state.json (materialized nodes[])  +  wizard_template.json
            │
            ▼
config_service.buildContextFromState
            │   assembles BuildContext{Template, Vars, Cache, DNS, Route, Preset}
            ▼
build.BuildConfig  (pure)
            │
            ├─► sanitizeOutboundGraph  (final dependency-graph pass)
            │      one walk over ALL edge kinds (group member / detour / chain
            │      position): dangling refs, cross-edge cycles, chain invariants
            │      («nested chain only at position 0») — degrade one element with
            │      a warning instead of letting the core reject the whole config
            │
            ├─► BuildOutboundsSection / BuildEndpointsSection
            │      (consume BuildContext.Cache = GenerateOutboundsFromParserConfig output)
            │
            ├─► MergeDNSSection → MergePresetsIntoDNS → ResolveDNS (pure)
            │      walk state.DNS kind switch (template / preset / user),
            │      attach metadata (Source / Required / Locked / Active / Enabled);
            │      dns.rules are walked as a synced copy: an active preset with no
            │      state entry yet gets its slot by the rule axis (state.PresetDNSSlotIndex,
            │      SPEC 171) — the same rule the Configurator and Debug API apply;
            │      DNS mirrors of own rules (rules[].dns, SPEC 172) are derived from the
            │      resolved route by the rule's condition tree (SPEC 188, §11.12;
            │      RuleDNSMirrorMatch: registry allowlists) and inserted
            │      before the first preset slot with a higher axis number
            │      (RuleDNSMirrorIndex) — never stored in state.DNS.Rules; per rule the
            │      order is Block HTTPS (dns.blockHttps, SPEC 181) → Force IPv4 →
            │      server or Fixed IP; ports/protocol/network do not gate them;
            │      template servers come from the catalog (SPEC 173, below): a catalog
            │      server is emitted only when state.DNS.Servers has its kind=template
            │      entry (required — always)
            │
            └─► MergeRouteSection → MergePresetsIntoRoute → ResolveRouteTagged (pure)
                   walk state.Rules kind switch (preset / inline / srs),
                   ExpandPreset per preset-ref (canonical @var walker, eval if/if_or,
                   prefix tags, clean dangling rule_set refs); own rules walk the
                   body condition tree (rule sets from refs, tags from the rule
                   name — §11.12)
            │
            ▼
concat final JSON → atomicWriteConfig(config.json)
```

**Template DNS servers — catalog → list → build ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md), contract 1.1.135,
D-139).** `dns_options.servers` of the template is a **catalog**, not the list.
`state.SeedDNSTemplateCatalog` (first step of `state.ApplyRecordVars`, i.e. every
place where state meets the template: Configurator load/save, build from file,
export, import, Debug API) seeds the list once: each catalog tag that
`state.DNS.TemplateCatalog` has not seen yet gets a `{kind: template, tag,
enabled: template default}` entry (the first seed is also the migration of
pre-173 states), a `required` server gets its entry back whenever it is missing,
and `TemplateCatalog` is set to the catalog. After that a catalog tag without an
entry means "deleted by the user": the build (`ResolveDNS`) skips it, the
Configurator reconcile (`reconcileDNSServers`, `model.DNSTemplateListed`) does not
rebuild its row, and `syncDNSServersOnly` writes exactly the model's rows. The DNS
tab deletes template servers except `required` and those held by a reference, and
returns them with "Add from template" / "Add all defaults". **Holders** are one
pure function, `state.DNSServerHolders` (tag → `used_by` of the contract
vocabulary: final, default resolver, DNS rule of the list, `rules[].dns`, group,
`domain_resolver`, enabled preset, `required`), used by the DNS tab (Delete lock,
"Used by …") and by the backup import. The enable check of the tab asks
`state.DNSServerDisableHolders` — the same list without group membership: the
build drops members that are off from a group and does not emit an emptied
group, so a member can be turned off. The backup carries
`dns.template_catalog` = `state.DNS.TemplateCatalog` (the same field); import
(`importDNS`, BACKUP.md §9 p. 5) removes a recipient template entry whose tag is
in the file's catalog with no file entry and no holder (`backup_dns_entry_kept`
otherwise), resets a dangling `final` / default resolver
(`backup_dns_resolver_reset`) and turns off an imported group with no member in
the list (`backup_dns_group_empty`); a file without a catalog only merges.

Key properties:

- **`BuildContext` is the seam.** Everything `BuildConfig` needs is captured in the
  context struct; the function performs no I/O. The `Preset.ExecDir` invariant (set
  by the context builder) is required for SRS local-path resolution.
- **One resolved view for UI and build.** `ResolveDNS` / `ResolveRoute` (and the
  per-entry outbound resolver) are the single source of truth consumed by **both**
  the wizard's preview rendering and the final emit — so preview never diverges from
  the written config.
- **`ExpandPreset` is single-sourced.** Both `ResolveRoute` and `ResolveDNS` call it
  once and consume the result; `evalIf` / if-filtering live in one place
  (`preset_expand.go`, unified in [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) cleanup Stage 3b).
- **Node loops ([SPEC 166](../SPECS/166-F-C-TEMPLATE_NODE_LOOPS/SPEC.md), contract 1.1.119).** A preset with `for_each_node` /
  `for_each_node_do` is expanded by `build.ExpandPresetForNodes` over the config
  nodes collected after the graph sanitizer (`CollectPresetNodes` →
  `PresetMergeContext.PresetNodes`); `#filter` selects nodes
  (`template.EvalNodeFilter`, scope `@node`). `for_each_node` repeats the body
  per node; `for_each_node_do` runs `#do` (`#append` into the preset's own
  `text_list` vars, on a copy) → `#final` → `unique`, then expands the body
  once, so the same fragment gate drops a rule whose collected list came out
  empty. The wizard uses the same functions on the nodes of the last emission
  (`business.PresetNodesForView`, `build.PresetForEachNodes` for the
  "served nodes" label and the node's Skip Tailscale presets toggle). The legacy
  `for_each` key is a load error (preset skipped).
- **Large subscriptions ([SPEC 197](../SPECS/197-F-C-PERF_LARGE_SUBSCRIPTIONS/SPEC.md)).** Three in-process memos keep a rebuild on
  thousands of nodes cheap without changing its output. (1) "Clean by the
  registry" verdicts (`core/config/clean_verdict_cache.go`): a frozen body
  that the stored-body sanitizer (state load) or the build repairs found
  nothing in is not walked again; only the clean outcome is remembered, keyed
  by sha256 of the check kind, its inputs and the body (the registry is
  embedded, so it cannot change within the process). (2) Filter regexes are
  compiled once (`configtypes.compileFilterRegex`). (3) A node's flattened
  `@node` scope is computed once per build (`CollectPresetNodes` →
  `template.MemoizeNodeScopes`, `PresetNode.Scope`), and a loop's `#filter`
  is evaluated by `template.NodeFilterEval` over one preset-vars map with the
  node names overlaid. `state.Load` sniffs the schema version once. The
  Servers list reads the proxy list without copying
  (`APIService.ProxiesViewIn`): the list in state is only ever replaced
  whole, never edited in place. `core/perf_stand_test.go` is the stand that
  measures these phases on corpora kept outside git.
- **Rules as a link ([SPEC 220](../SPECS/220-F-N-RULE_LINKS/SPEC.md), contract 1.1.241, BACKUP.md §12).** `core/backup/rules_link.go` reads and writes the rules file `{app: lxbox, kind: rules, format: 2}` and the link `lxbox://rules:` (raw DEFLATE, base64url); `PlanRulesImport` reads each record through the backup record path (`readRuleBody`, `decode10Rule`) and decides what comes in. `core.FetchRulesFile` downloads the `https://` form (5 MB, 30 s, https on redirects). The Rules tab (`tabs/rule_link_dialogs.go`) shows the plan and only then appends to the model (`models.AppendImportedRules`, the same path as opening the state); **Copy as link** writes records the way Save does (`models.RuleStatesToRecords`).
- **Node record fields ([SPEC 170](../SPECS/170-F-C-TUNNEL_INGRESS/SPEC.md), contract 1.1.126).** `skip_tailscale_presets`,
  `allow_local`, `allow_lan`, `allow_gateway` of an own server / folder member
  travel as one `configtypes.NodeRecordFlags`: `state.Node` (embedded, JSON
  keys of the record; legacy `skip_presets` lifted on load and backup import)
  → `CanonicalNode.Record` (zero for subscription nodes) → `ParsedNode.Record`
  → `OutboundGenerationResult.RecordFlags` → `ParsedCache.RecordFlags` /
  `WizardModel.GeneratedRecordFlags` → `template.PresetNode.Record` →
  `@node.<field>` (`PresetNodeRecordFields`). The stock `tunnel-ingress` preset
  (`for_each_node_do`, num 940) reads the `allow_*` fields to reject inbound
  connections from client tunnel endpoints by `inbound` tag. `own_routes`
  ([SPEC 180](../SPECS/180-F-C-TUNNEL_ROUTES/SPEC.md), contract 1.1.161) rides the same struct: the stock `tunnel-routes`
  preset (`for_each_node`, num 943, late default) emits, for each
  `wireguard` / `openvpn-client` / `openconnect` node with the flag, a route
  rule `preferred_by: [node] → node`, and for the last two a `resolve` rule, a
  DNS server of type `openvpn` / `openconnect` and a DNS rule. The switch
  lives in `tunnelRoutesBlock` (`ui/configurator/tabs/source_tunnel_access.go`).
- **One template walker ([SPEC 143](../SPECS/143-F-C-TEMPLATE_CANON_WALKER/SPEC.md)).** Every `@var` / `#if` substitution goes
  through the canonical walker `template.SubstituteVarsInJSONCanonWarnings`
  (`core/template/substitute_canon.go`, rules of `contract/docs/TEMPLATE_LANG.md`):
  the main config (`ApplyTemplateWithVarsForWarnings` /
  `GetEffectiveConfigForWarnings`), `on_change.set` (`EvalIfScalar`), preset
  bodies (`substitutePresetBody`, which declares all template vars plus the
  preset's own, so an empty global drops the key instead of leaking `"@name"`)
  and template DNS servers (`substituteTemplateDNSServer`). The old lenient and
  strict walkers and the hard-coded list of numeric var names are gone: a value
  becomes a number only by its declared `type: int` (`template.CastIntValue`,
  clamp [0, 65535], a non-number stays a string with a warning; the same cast
  serves `@var` in `parser_config` via `core/config/varsubst.go`). After the
  Dropped cascade validity gates run in one place, `preset_expand.go` (preset
  fragments and template DNS servers alike): a route rule without `outbound`/`action`, a DNS rule without
  `server`/`action`, a `rule_set` without a source, a DNS server without an
  address or a rule without conditions is dropped with
  `template_fragment_dropped`.
- **Template warnings reach the build report.** The walker returns
  `[]TemplateWarning{Code, Params}` (deduplicated by code + params):
  `template_var_undeclared`, `template_unknown_directive`,
  `template_int_clamped`, `template_int_invalid`, plus
  `template_fragment_dropped` from the gates. The build collects those of the
  main config, presets and DNS servers into `build.Result.TemplateWarnings`;
  `core.FeedBuildReportFromTemplate` (called in `core/rebuild.go` and
  `ui/configurator/business/create_config.go`, next to the sanitizer feed) turns
  each into a `template_degraded` entry, which goes **first** in the Summary: a
  broken setting explains everything below it. Text comes from
  `contract/registry/warnings.json` by code; nothing blocks Save. Warnings of
  `on_change.set` (UI edit, no build running) and of the `parser_config`
  substitution go to the log only.
- **Outbound JSON generation** was split out of the 1086-LOC monolith into
  `outbound_validity.go` (the three-pass algorithm), `outbound_jsonbuilder.go`
  (the `JSONBuilder` that appends fields in insertion order, replacing the fragile
  `fmt.Sprintf` + `strings.Join` pattern), and `outbound_filter.go`. The
  `JSONBuilder` is **partially adopted** — the full migration of every protocol
  generator onto it is deferred (see §10).
- **Root sections without a handler pass through.** A template `config` section
  with no dedicated builder (`log`, `certificate`, `experimental`, the fork's root
  `lx` block) is emitted as-is after `@var` / `#if` substitution. This is the only
  channel for `lx.masque.idle_timeout` (core ≥ lx.13; the template may carry `lx`
  only together with that pin, lx.12 rejects the unknown root key). There is no UI
  for it. Since core lx.36 the same block carries `lx.wg.buffers.*` and
  `lx.wg.connected_socket` (Settings → WireGuard, vars `wg_read_datagram_count`,
  `wg_send_by_mtu`, `wg_connected_socket`; a key is written only when it differs
  from the core default; `wg_read_datagram_count` defaults to 8 for a remote Linux
  machine, contract 1.1.183; pinned by `TestBundledTemplate_WGBlock`).
  The launcher never emits the WireGuard idle-suspend keys in any form
  (`route.lx_idle_*`, the flat `lx.wg.idle_*` of cores before lx.36, `lx.wg.idle.*`):
  desktop core builds lack `with_lx_idle_suspend` and refuse them at start ([SPEC 138](../SPECS/138-F-C-LX_WG_IDLE_KEYS/SPEC.md); pinned by `TestBuildConfigPassesRootLXBlock`).
  A pass-through section that substitution left as `{}` is not written, and keys
  outside node bodies newer than the executing core are dropped by the table
  `contract/registry/core_config.json` (`nodeflow.GateConfigForCore`): at build
  for the target's core (`build.CoreVersionForTarget` — installed core for Local,
  the machine's cached passport version for a remote) and before the daemon apply
  for the service core (`config.GateConfigJSONForCore`). Unknown version — no gate.
  TUN stack (`core/build/tun_stack.go`, [SPEC 215](../SPECS/215-F-N-TUN_STACK_GO/SPEC.md)):
  for a target core 1.15+ `gvisor`, `mixed` and an unset `tun_stack` are written as
  `go`, the Settings row offers `go` and `system`; the state keeps `gvisor`, which
  both core lines accept. A 1.14 core does not start with `go` and never gets it.
  Tunnel fast-fail keys (`core/build/fast_fail.go`, `nodeflow/fast_fail_gate.go`):
  `lx.fast_fail: true` and `tcp_lookahead: {"ip_version": [6]}` on the `sniff` line
  of the Traffic Processing preset, wherever the rule stands, are written and dropped
  only as a pair. They go to an lx core not older than `nodeflow.FastFailMinCore` of
  its line (1.14 from `1.14.10-lx.57`, 1.15 from `1.15.0-lx.1-rc.6`); a line outside
  the table, an upstream core or an unknown version gets neither. The user's rules are not changed: a `reject` that
  matches before the site name is known is a real refusal. The preset variable
  `fast_fail_enabled` (on by default) turns both keys off; the preset form hides it
  while the target's core does not know them. Before sending, the version is asked
  again: the service's `/admin/info`, and for a remote machine a fresh `/admin/info`
  in `RemoteRegistry.Deploy`, not the cached passport. No answer or an old core — the
  keys are dropped (`config.StripFastFailForCore`), and after a successful Deploy the
  machine's built config is replaced with what was sent, so the hashes match.
  Rules the core would reject (`nodeflow/rule_core_gate.go`, norm in the `note` of
  `core_config.json`): at the same two points foreign keys of `reject` and
  `route-options` rules are dropped, the Tailscale sniffer gets the name the core
  knows, and of `fragment` + `record_fragment` only `record_fragment` goes to a core from
  `1.15.0-lx.1-rc.6`. The saved rule is not changed. `config_core_version` in
  `settings.json` is the core `config.json` was built for: when the core differs,
  the config is rebuilt before start (`configBuiltForOtherCore`).
  The same two points rewrite `urltest` group modes for the executing core
  (`nodeflow.DowngradeGroupModesRaw`, [SPEC 195](../SPECS/195-F-C-URLTEST_MODES_CORE_LX40/SPEC.md)): the config carries the lx.40
  names (`fastest`, `balancer`, `failover` = first alive in list order, "hold until
  it fails" = `fastest` + `tolerance: false`); a core older than
  `1.14.4-lx.40-rc.1` gets `least_test` (no `mode`), `round_robin` and the old
  `failover`, the ordered mode falling back to the old `failover` with a WARN.
  Unknown version — only `balancer` → `round_robin`, a name both cores load.
  The state stores `auto.mode` as `fastest` (no key) | `balancer` | `hold` |
  `failover` (state v10, `lx_backup: 4`; older files are translated on read —
  their `failover` meant hold), mapped to the core form in
  `core/config/direction_twins.go` (`hold` → `fastest` + `tolerance: false`).

See [DATA_FLOW.md §3](DATA_FLOW.md) for the build flow with the [SPEC 057](../SPECS/057-R-C-OUTBOUNDS_PRESET_BINDING/SPEC.md)/058 outbound
`Ref`/`Updates` resolution detail.

---

## 7a. Data directory layout ([SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md))

Before [SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md) every path derived from one root, `FileService.ExecDir =
filepath.Dir(os.Executable())`: on a read-only install (NixOS, Guix, Flatpak,
`/opt`) `EnsureDirectories` failed on the first `MkdirAll`, and on macOS all state
lived **inside the `.app` bundle**, so replacing it wiped user data. [SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md)
replaces the single root with three roles, computed once and passed by value —
never a package-level global or lazy re-derivation:

| Role | Type | Rights | Holds |
|---|---|---|---|
| **AppDir** | `paths.AppDir` | read-only | the executable, the shipped template + locales (`bin/wizard_template.json`, `bin/wizard_template.version`, `bin/locale/`), the shipped core + companions if bundled, `mesa3d/`, the `portable.txt` marker |
| **DataDir** | `paths.DataDir` | read-write | all state and caches, in the pre-existing internal `bin/…` layout (state, snapshots, remote-machine profiles, `config.json`, downloaded template/locales/core, `.srs`, subscriptions, `settings.json`, `gl-state.json`, `wintun.dll`, `tailscale/`, `daemon/`, `remote-daemons/`) |
| **LogDir** | `paths.LogDir` | read-write | the four rotated logs, `crash.log`, `native-stderr.log` |

The only sanctioned write into AppDir is the Windows Mesa3D toggle
(`internal/platform/glstate.go` `DisableMesa`/`EnableMesa`): `opengl32.dll` must
sit next to the exe for the OS loader to find it. The Mesa buttons in Diagnostics
are hidden when AppDir does not pass the write probe.

### 7a.1 Paths per platform

| Platform | AppDir | DataDir | LogDir |
|---|---|---|---|
| Linux | executable's directory | `$XDG_DATA_HOME/singbox-launcher` (default `~/.local/share/singbox-launcher`) | `$XDG_STATE_HOME/singbox-launcher/logs` (default `~/.local/state/…`) |
| macOS, launched from `.app` | `…app/Contents/MacOS` | `~/Library/Application Support/singbox-launcher` | `~/Library/Logs/singbox-launcher` |
| macOS, bare binary | executable's directory | = AppDir (portable) | `AppDir/logs` |
| Windows | exe's directory | `%LOCALAPPDATA%\singbox-launcher` | `%LOCALAPPDATA%\singbox-launcher\logs` |
| Any platform, portable | executable's directory | = AppDir | `AppDir/logs` |

The executable's directory is taken **after** `filepath.EvalSymlinks` (Homebrew and
`/nix/store` install symlinks); an empty `%LOCALAPPDATA%` falls back to
`%USERPROFILE%\AppData\Local`, and if that is empty too the launcher goes portable
when AppDir is writable, otherwise it refuses to start with a message pointing at
`SINGBOX_LAUNCHER_DATA_DIR`.

### 7a.2 `paths.Resolve` — how the layout is chosen

`internal/paths` (package-leaf: stdlib + `internal/constants` only, so it can be
imported from `main`, `internal/platform` and every test without cycles) exposes:

```go
type AppDir string   // read-only
type DataDir string  // read-write
type LogDir string    // read-write
type Mode string      // "env" | "portable" | "legacy" | "system"

type Layout struct {
    App, Data, Logs AppDir/DataDir/LogDir
    Mode            Mode
    EnvSource       []string // which env vars fired, when Mode == "env"
    MarkerIgnored   bool     // portable.txt present, AppDir not user-writable (SPEC 139)
}

func Resolve(exe string, env func(string) string, goos string, probe func(dir string) bool) (Layout, error)
func AppDirUserWritable(app string, env func(string) string, goos string, probe func(string) bool) bool
func ParseHandoff(value, exe string) (Layout, int, error) // -handoff, SPEC 139
```

`Resolve` runs **once**, right after `flag.Parse()` in `main()`, before `crash.log`
is opened and before `RunGLProbeChild`, and the result is passed by value into
`services.NewFileService(layout)` → `AppController`. The first rule that matches
wins:

1. **Environment variables** `SINGBOX_LAUNCHER_DATA_DIR` / `SINGBOX_LAUNCHER_LOG_DIR`
   (independently) → `ModeEnv`.
2. **`portable.txt`** next to the executable (content ignored, existence is enough)
   **and AppDir is user-writable** → `ModePortable`. Shipped by the Windows zip
   distributions or written by the in-app Portable toggle (§7a.4). A marker in a
   folder that is not user-writable is ignored (`Layout.MarkerIgnored`, WARN at
   start, `portable.txt ignored` in the log line and the Mode row) and rules 3–4
   decide — on every OS: before [SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md) a marker in a read-only folder on Linux
   failed the start the way #85 did.
3. **Legacy layout detected**: `bin/wizard_states/state.json` exists next to the
   binary and AppDir is user-writable → `ModeLegacy`, data stays where it was,
   nothing is copied, no marker is written.
4. **Platform default** from the table above → `ModeSystem`.

**“AppDir is user-writable”** (`paths.AppDirUserWritable`, [SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md) §7) is the
write probe **and**, on Windows, AppDir not lying under `%ProgramFiles%`,
`%ProgramFiles(x86)%`, `%ProgramW6432%` or `%SystemRoot%` (case-insensitive, by
directory boundary; the variables come through the resolver's `env`). The probe
alone is not enough since the launcher runs `asInvoker`: in Program Files an
elevated instance passes it and a normal one does not, and the two would pick
different DataDirs. Every place that chooses a layout uses the predicate: rules
2–3, the Windows fallback without `LOCALAPPDATA`, `SystemDefault` (purge plan,
Portable switch target) and the Portable switch blocker.

**`-handoff`.** An instance restarted as administrator does not resolve its layout:
it gets the parent's one as `-handoff=<pid>|<mode>|<data>|<logs>`
(`Layout.Handoff` / `paths.ParseHandoff`; App is its own executable's folder). The
session environment under `runas` is not relied on — elevation may use another
account, whose `%LOCALAPPDATA%` would be a different DataDir. The PID is parsed
first; DataDir and LogDir must be existing directories. An invalid value goes to
stderr and falls back to `Resolve`, but a valid PID is still waited for.

Rules 2 and 3 are **disabled when launched from a macOS `.app` bundle**
(`paths.IsAppBundle`): nobody can drop a marker next to the bundle, and Gatekeeper
quarantine relocates it anyway. A bare macOS binary follows the same rules as
Linux. The write probe (`paths.ProbeWritable`) creates and removes
`AppDir/.write-probe-<pid>` — permission bits and Windows ACLs both lie, only an
actual write is trusted.

The chosen layout is logged as the first line of every start
(`Layout.LogLine()`): `layout: mode=<mode> app=<path> data=<path> logs=<path>`
(plus `, portable.txt ignored` when the marker was ignored); the same WARN line
carries `elevated=yes|no`.

### 7a.3 Two-tier read of shipped vs. downloaded

Template, locales and core are **read** through a `DataDir → AppDir` chain;
**writes** (downloads) always go to DataDir. `EnsureDirectories(Layout)` only
creates the writable side (`Data/bin`, `Data/bin/rule-sets`, `Logs`) — AppDir is
never touched.

- **Template variable container.** Variables are declared in root `sections[]`
  (`{id, name, description, chapter, vars[]}`, the form shared with LxBox —
  `contract/docs/TEMPLATE_LANG.md` §2.3) or, in templates shipped before [SPEC 183](../SPECS/183-F-C-TEMPLATE_VAR_SECTIONS/SPEC.md),
  in the flat root `vars[]`. `core/template.DecodeVarContainer` is the only reader of
  the container: it flattens sections into `TemplateData.Vars` in declaration order
  (each `TemplateVar` keeps its `Section` id) and returns `TemplateData.Sections`.
  Everything downstream — defaults, substitution, build — works on the flat list;
  the Settings tab draws a heading above the first visible row of a section.
- **Template.** `core/template.ResolveTemplate(Layout)` is the single rule used by
  every read site. Order-by-location has one deliberate exception: if AppDir's
  `wizard_template.json` carries a version marker (`wizard_template.version`)
  equal to `constants.AppVersion` **and** DataDir's stamp
  (`LastTemplateLauncherVersion` in `settings.json`) is empty or older, AppDir
  wins — a fresh shipped template beats a stale downloaded one after an upgrade,
  without a network round-trip. Otherwise the order is DataDir → AppDir. When the
  shipped template wins, the stale downloaded copy in DataDir is **deleted**;
  skipping that step would make the rule loop back onto the stale file the next
  time the stamp is read (see §11, item b). `template.ReadTemplateMarker` reads
  the marker from AppDir only.
- **Core.** `internal/platform.ResolveSingboxExecPath` walks
  `SINGBOX_LAUNCHER_CORE` (explicit override) → `<DataDir>/bin/sing-box` →
  `<AppDir>/bin/sing-box` → `PATH`, in that order, **on every platform** — DataDir
  always wins over a newer shipped core, because that is where hand-placed dev
  builds live. When two are found, the loser is logged as `shadowed`. `PATH` is
  now searched **last** (previously first on Linux,
  `internal/platform/singbox_exec_path_linux.go`, now removed — the resolver is
  unified across platforms): the launcher needs the `sing-box-lx` fork
  (XHTTP, AWG), and a distro-packaged `sing-box` is almost never that build.
- **Companions** (`wintun.dll`, `libcronet.*`) are resolved from the directory of
  the **selected** core (`FileService.WintunPath = Dir(SingboxPath)/wintun.dll`),
  not from AppDir/DataDir directly — the OS loader looks next to the binary that
  loads them.
- **Locales.** `LoadExternalLocales` runs twice at startup: `AppDir/bin/locale`
  first, then `DataDir/bin/locale`; the later call overrides a whole language.

### 7a.4 Migration, Portable switch, and cleanup

- **Migration** (`internal/paths.MigrateLegacyData`, called from
  `services.NewFileService` before `EnsureDirectories` and before any
  settings/state read) copies `AppDir/bin` → `DataDir/bin` when the layout mode is
  `system` or `env`, DataDir has no `state.json` yet, and AppDir does. The main
  case is macOS launched from `.app` (rule 3 is disabled there); the others are a
  Windows/Linux install whose AppDir stopped being writable, or a fresh
  `SINGBOX_LAUNCHER_DATA_DIR` override on an existing install. Copying goes
  through the shared copier (`internal/paths.CopyTree`) into a temporary
  `DataDir/bin.migrating`, which is renamed into place only once complete; a
  `DataDir/.migrated_from` marker (source path) is written **last**. An
  interruption before the rename leaves DataDir without `state.json`, so the next
  start retries from scratch; the source next to the binary is never touched
  (rollback to a previous version keeps working).
- **Portable switch** (`internal/paths.SwitchToPortable` /
  `SwitchToSystem`, wired through `core/storage_switch.go` and the Settings →
  Storage checkbox) uses the same copier both ways, then deletes the old copy
  (leftovers, if deletion fails, surface in cleanup) and restarts the process via
  `platform.RestartSelf()` — layout is resolved once per process, so switching
  takes effect only in the new one. `RestartSelf` is a real implementation on all
  platforms now (previously a Windows-only feature; the non-Windows path uses
  `Setsid` to detach the child from the parent's session).
- **`config_data_root` stamp** (§3.5 of the SPEC): `settings.json` records the
  DataDir a saved `config.json` was built against, because it embeds **absolute**
  paths to `.srs` files and the Tailscale state directory. Any DataDir change
  (migration, Portable switch, env override, hand-moved `bin/`) is caught at
  start by comparing the stamp to the current DataDir and calling
  `MarkConfigStale` if they differ — not only after a macOS migration.
- **Cleanup** (`internal/paths.BuildPurgePlan` / `ExecutePurge`, wired through
  `core/purge.go`) never removes AppDir or `portable.txt`; it removes DataDir,
  LogDir, and any detected leftovers (a failed switch's `bin.moved-*`, an unused
  system DataDir while portable, stale `AppDir/logs`, a leftover
  pre-migration source). Available as the Settings → Storage “Remove all
  data…” dialog and as the `-purge-data [-yes]` flag (dry-run without `-yes`).
  Leftovers under an AppDir the process cannot write (Program Files without
  rights) are `PurgeItem.NeedsAdmin`: unselected and skipped, not failed (exit
  code 0); then `DataDir/.migrated_from` is kept, so the same command from an
  administrator prompt finds and removes them. On Windows the Start with Windows
  value is removed when it points to this executable, and network cleanup
  (adapters, NLA, firewall rules) is skipped without rights with a hint (§11.7).
- **Guard.** `tools/paths_guard` is planned as an AST scan (same shape as
  `tools/l10n/l10n_check/scan.go`) over calls to writing helpers with an `AppDir`
  argument, with the Mesa functions named as the sole exception — this is the
  main defense across the ~190 call sites [SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md) touched, on top of the
  compiler catching a plain `AppDir`-into-`DataDir`-parameter mismatch. Not yet
  implemented ([SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md) TASKS.md, stage 4).

### 7a.5 User-facing surface

Settings → Storage (`ui/settings_storage.go`) shows Mode / Program (AppDir) / Data
(DataDir) / Logs (LogDir) / Core (path, version, source) / Template (level,
marker version) with per-row **Open** buttons and a **Copy paths** button (same
pattern as “Copy API info”). The same block is the first line of every log, is
served as `GET /debug/paths` (`core/debugapi`), and is printed by the `-paths`
flag before GUI init (the only way to see paths on a machine where the window
cannot come up — headless CI, NixOS without GL).

See [SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md)
for the full design (including the rejected alternatives and the owner's
decisions) and its §11 for where the implementation diverges from the original
design in small ways.

### 7a.6 Windows installer ([SPEC 140](../SPECS/140-F-C-WINDOWS_INSTALLER/SPEC.md))

`build/installer/singbox-launcher.iss` (Inno Setup 6) installs per machine into
`{autopf}\singbox-launcher`: that is an AppDir **without** `portable.txt` and
not writable for the unelevated launcher, so the layout resolves to **System**
(data in `%LOCALAPPDATA%\singbox-launcher`). The payload is the win64-full set
staged by `build/installer/stage_win64_full.sh` — the same script the release
job uses for `win64-full.zip`, which adds `portable.txt` itself. Mesa3D lands
next to the exe only through the installer task (the GL gate cannot write there
and points to the task instead).

The installer closes a running launcher through the launcher itself:
`internal/platform/instance_windows.go` creates `Local\` and
`Global\SingboxLauncher.Instance` mutexes (detection) and the manual-reset event
`Local\SingboxLauncher.Quit`; `main.go` registers them in GUI mode only, and the
event runs `GracefulExit` on the UI thread (core stopped cleanly, system proxy
cleared). Uninstall asks whether to remove the current user's data; on yes it
deletes `{app}\bin\wizard_states` first (otherwise the elevated purge would pick
the Legacy layout) and runs `-purge-data -yes`. Autostart is written and removed
by the launcher's own `-autostart=on|off` flag ([SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md)), not by the installer.

---

## 8. Per-package inventory

The full per-package, per-file inventory (one-line responsibility per package, key
files with one-line purposes), grouped by layer L0–L7, lives in a companion file to
keep this document readable:

➡ **[ARCHITECTURE_PACKAGES.md](ARCHITECTURE_PACKAGES.md)**

That file reflects the **current** layout, which is post-SPEC-070 **and**
post-SPEC-133: the split files of [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) are still there (`clash_*`, `load_v*`,
`sync_to_*`, `outbound_validity`/`outbound_jsonbuilder`, the `reconcilers`/`fillers`/
`validators` DNS split, the Windows WinTun cleanup split), but the per-protocol
`node_parser_*` and `shareuri_*` files are **gone** — one engine
(`core/config/linkmap`) reads the registry tables in both directions instead.

---

## 9. Architecture Decision Records (ADRs)

The seven ADRs adopted by [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md). Status legend: **Implemented** · **Partially
implemented** · **Planned (deferred)**.

### ADR-070-1 — Seven-layer package model with strict downward dependencies
- **Decision:** Adopt layers L0 platform → L1 shared-internal → L2 core-domain →
  L3 services+lifecycle → L4 api → L5 ui-presentation (MVP) → L6 ui-views →
  L7 ui-widgets/assets. Imports flow downward only; cross-layer access from below is
  via interfaces (`UIUpdater`, `ControllerFacade`) or callbacks. Add a CI
  import-graph check.
- **Rationale:** The codebase already approximated this; codifying it makes the two
  real package-edge violations (V1, V2) visible and fixable and prevents regressions
  as monoliths are split.
- **Status:** **Partially implemented.** Layers are documented and largely honored;
  the CI import-graph check is **planned**; violation V2 remains open (V1 is fixed, see §3).

### ADR-070-2 — Canonical state is the single source of truth; legacy views are derived projections
- **Decision:** `State` stores only canonical `Sources`/`Directions`/`Rules`/`DNS`. Legacy
  `CustomRules`/`DNSOptions`/`ParserConfig` are computed on-demand in the UI/business
  layer, not stored or runtime-backfilled. The adapter survives solely as a read-time
  migration shim for v2–v5 disk files.
- **Rationale:** Eliminates the BUG1 dual-state problem where headless
  `Load → mutate → Save` paths diverge from the UI.
- **Status:** **Planned (deferred).** Write path is already single-canonical (v10),
  but the in-memory legacy fields and `deriveV6FromLegacy`/`legacyCustomRulesFromV6`
  backfill are still present ([SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) P6).

### ADR-070-3 — Typed EventBus is the single mechanism for cross-layer state-change notifications
- **Decision:** `VpnStateChanged`, `ConfigBuilt`, and `StateChanged` are delivered
  exclusively via the EventBus; legacy `UpdateCoreStatusFunc`/`UpdateConfigStatusFunc`
  callbacks are retired ([SPEC 047](../SPECS/047-F-C-TYPED_EVENT_BUS/SPEC.md) phase 6). Events with no producer/consumer are
  deleted rather than kept as placeholders.
- **Rationale:** Dual-wiring the same signal is confusing/error-prone; dead event
  artifacts inflate the bus surface.
- **Status:** **Partially implemented.** Dead kinds + `SubscribeAll` already deleted
  (Stage A). `VpnStateChanged` is on the bus but still dual-wired; `ConfigBuilt`/
  `StateChanged` are published but not yet subscribed. Callback retirement deferred
  ([SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) P5).

### ADR-070-4 — config.json has exactly one writer (`rebuild.RebuildConfigIfDirty`)
- **Decision:** Only `RebuildConfigIfDirty` writes `config.json`. `Start()` rebuilds
  before launching sing-box (pre-start hook, [SPEC 068](../SPECS/068-Q-C-CODE_THREAT_MODEL/SPEC.md) dirty markers); `Update()`
  auto-rebuilds on cache success; `RebuildConfigIfDirty` noop-skips when clean and
  not forced.
- **Rationale:** Makes the implicit Start/Build/Save invariant explicit; prevents
  stale-config-on-start regressions.
- **Status:** **Implemented.** Verified: `atomicWriteConfig(ConfigPath, …)` is called
  only from `RebuildConfigIfDirty`. (A dedicated integration test asserting the trio
  stays coordinated is still recommended.)

### ADR-070-5 — Pure resolver pipeline (state → BuildContext → BuildConfig)
- **Decision:** `BuildConfig` and the `ResolveDNS`/`ResolveRoute`/`ExpandPreset`
  resolvers remain pure functions over an explicit `BuildContext`; impure concerns
  live in `config_service`/`services`. Outbound JSON generation moves from
  string-concat to a `JSONBuilder` with golden-test coverage.
- **Rationale:** Purity is the codebase's main testability lever and lets the
  outbound generator and build pipeline be decomposed safely.
- **Status:** **Partially implemented.** Resolver pipeline is pure and golden-tested;
  `outbound_jsonbuilder.go` exists and is used, but the full migration of every
  protocol field generator onto the builder is deferred (§10).

### ADR-070-6 — Bidirectional protocol logic is single-sourced via spec builders
- **Decision:** Transport and TLS parsing converge on shared `TransportSpec`/
  `TLSSpec` builders accepting either subscription-URI-query or Xray-JSON input and
  emitting one sing-box shape; UTF-8 and base64 helpers are single utilities;
  per-protocol parse and share-URI-encode logic are co-located one file per protocol.
- **Rationale:** Parser/encoder and URI/Xray paths drift when sing-box's schema
  changes (e.g. a new REALITY field updated in one path only). Single-sourcing the
  spec conversion prevents silent round-trip breakage.
- **Status:** **Superseded by [SPEC 133](../SPECS/133-F-C-REGISTRY_DRIVEN_LINK_MAPPER/SPEC.md)** (the record above is the 2025 decision and is
  kept as history). Single-sourcing was achieved, but not by builders in Go: both
  directions and both inputs now read **one registry table** per scheme
  (`contract/registry/**/mappers.*`) through one engine, `core/config/linkmap`. The
  per-protocol files the ADR called for (`node_parser_*`, `shareuri_*`) are gone with
  the hand-written logic itself; the shared `utf8_utils.go` / `encoding_utils.go`
  remain. The deferred `TransportSpec`/`TLSSpec` unification is therefore **not
  deferred any more but moot** — there are no longer two transport/TLS builders to
  merge.

### ADR-070-7 — Single AppController construction path with focused sub-managers
- **Decision:** `NewAppController` is the only constructor (delete the `GetController`
  fallback; add `GetControllerOrPanic`). The ~113-field controller is decomposed into
  `ProcessLifecycleManager` and `CacheManager`, each owning its own lock with no
  cross-locking; `AppController` becomes a thin orchestrator over services + EventBus
  + callbacks.
- **Rationale:** The half-wired fallback diverges from the real constructor, and four
  independent mutexes create deadlock/race windows under concurrent Update+Start.
- **Status:** **Partially implemented.** The single construction path is **done**:
  `GetControllerOrPanic` exists and the half-wired `GetController` fallback has been
  removed, so `NewAppController` is the only constructor. The field/lock extraction
  is still **not done** (high concurrency risk; [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) P5).

---

## 10. Refactor roadmap ([SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md))

### 10.1 What was done

[SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) was executed as a sequence of stages, each behavior-preserving and (where
applicable) golden-test guarded.

- **Stage A — event cleanup.** Removed dead `EventKind`s (`SubscriptionUpdated`,
  `AutoUpdateStatus`, `PowerResume`) and payloads; removed the `ProxyActiveChanged`
  subscriber (no publisher); removed `Bus.SubscribeAll` + the `MemoryBus`
  "all"-subscriber slice. `events.go` now has exactly three kinds.
- **Stage B/C — leaf + protocol dedup.** Subscription `utf8_utils.go` and
  `encoding_utils.go` consolidate the duplicated UTF-8 repair and base64-decode
  helpers; `internal/outboundutil` is the single reject/drop → action/method mapper;
  `connections_helpers.go` hosts the hoisted `buildTagSpec`.
- **Stage D — domain monolith splits.**
  - `core/state/load.go` (652 LOC) → `load_router.go` + `load_v6.go` + `load_v5.go`
    + `load_v2_v3_v4.go` + shared `load_normalize.go`.
  - `core/state/adapter.go` (231 LOC) → `sync_to_connections.go` + `sync_to_legacy.go`
    + `connections_helpers.go`.
  - `core/config/subscription/node_parser.go` (744 LOC) → `node_parser_core.go` +
    per-protocol `node_parser_ss/ssh/vmess/wireguard/hysteria2/naive.go`.
  - `core/config/subscription/share_uri_encode.go` (883 LOC) → `share_uri.go`
    dispatcher + `shareuri_*.go` per protocol + `shareuri_helpers.go`.

  > **As of [SPEC 133](../SPECS/133-F-C-REGISTRY_DRIVEN_LINK_MAPPER/SPEC.md) these two bullets are history, not layout.** Splitting a
  > monolith into one file per protocol made the copies visible but kept them:
  > the same rule lived in the URI parser, the Xray converter and the encoder, and
  > they drifted. Both families of files are deleted; one engine
  > (`core/config/linkmap`) reads the registry tables in both directions.
  - `api/clash.go` (599 LOC) → `clash_config/transport/log/error/proxy/switch/delay.go`.
  - `internal/platform/wintun_cleanup_windows.go` (681 LOC) →
    `wintun_cleanup_windows_device/nla_profiles/nla_sigs/syscall.go`.
- **Stage E — build pipeline decomposition.** `core/config/outbound_generator.go`
  (1086 → 694 LOC) had the three-pass algorithm extracted to `outbound_validity.go`,
  the `JSONBuilder` to `outbound_jsonbuilder.go`, and filtering to `outbound_filter.go`.
- **Stage F — presentation/business dedup + splits.** `business/wizard_dns.go`
  (652 LOC) split into `reconcilers.go` / `fillers.go` / `validators.go` (public API
  now ~232 LOC); `dns_helpers.go` / `template_helpers.go` absorb the duplicated
  template-DNS parsing and `effectiveTemplate` logic; `presenter_state.go` (529 LOC)
  shed helpers into `presenter_state_helpers.go` (now ~325 LOC); UI dashboard/clash
  tabs split into `*_helpers.go` / `*_status.go` / `*_render.go` files.
- **Stage 1–3b correctness/cleanup commits** (see git log `4ddb638`, `df070f9`,
  `b6085a6`, `c2d83c5`): unified `evalIf` / outbound / label helpers, de-duplicated
  `api` + `config` across disjoint zones, removed large dead-code clusters, and
  applied correctness/safety fixes.

### 10.2 What remains (designed-but-deferred)

These targets are **specified by ADRs but intentionally not implemented in [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md)**.
The common reason: they touch the live GUI runtime and/or the high-concurrency
lifecycle, so they need interactive runtime verification that the mechanical splits
above did not.

| Target | ADR | Why deferred |
|--------|-----|--------------|
| **Controller field/lock extraction** — split `controller.go` into `ProcessLifecycleManager` + `CacheManager` + thin `AppController`; unify `Monitor` + `onPrivilegedScriptExited` via one `CrashHandler`. (The `GetController` fallback deletion, the other half of this ADR, is **done**.) | ADR-070-7 | **High concurrency risk.** Re-partitioning four independent mutexes (`CmdMutex`, `RunningState`, `subscriptionFetchMu`, parser/version locks) under concurrent Update+Start can introduce deadlocks/races that unit tests won't catch — needs GUI runtime verification of the crash/restart and connect/disconnect paths. |
| **Dual-state elimination** — make canonical `Sources`/`Directions`/`Rules`/`DNS` the sole stored truth; delete `deriveV6FromLegacy`, `legacyCustomRulesFromV6`, `State.CustomRules`/`DNSOptions`/`SelectableRuleStates`; migrate UI Rules/DNS/source tabs to canonical fields. | ADR-070-2 | **Needs GUI runtime verification.** Every headless `Load → mutate → Save` callsite and every UI tab that reads the legacy view must be migrated and re-verified against real state files (v2–v6 upgrades + native v10). |
| **Full callback → event retirement** — wire `ConfigBuilt`/`StateChanged` subscriptions in the Core dashboard; retire `UpdateCoreStatusFunc`/`UpdateConfigStatusFunc`; make `VpnStateChanged` single-mechanism. | ADR-070-3 | **Needs GUI runtime verification.** UI status refresh is timing-sensitive (`fyne.Do` dispatch, dirty-marker styling); swapping the delivery mechanism must be observed live. Publishers are already in place so this is low-code-risk but high-verification-cost. |
| **`JSONBuilder` full adoption** — migrate every protocol field generator in `GenerateNodeJSON` / selector generation onto `JSONBuilder` (insertion-order-safe), behind golden tests. | ADR-070-5 | **Partially done.** The builder exists and is used; finishing the migration is incremental and golden-test-guarded, but not blocking. |
| ~~**Transport/TLS unification** — merge `uriTransportFromQuery` + `xrayTransportFromStreamSettings` into one `TransportSpec` builder, and the three TLS builders into one `TLSSpec` builder.~~ | ADR-070-6 | **No longer deferred — removed by [SPEC 133](../SPECS/133-F-C-REGISTRY_DRIVEN_LINK_MAPPER/SPEC.md).** Both hand-written paths are gone: the URI input and the Xray input are led by the same registry table through `core/config/linkmap`, so there is nothing left to merge. The round-trip risk the row describes is now covered by two runners — a byte-for-byte snapshot of the link and `parse(emit(body)) == body` over the whole corpus. |
| **UI view decomposition** — `proxy_list_panel.go` (1701 LOC, still the largest despite the `_helpers`/`_render`/`_autorefresh` peels) → state+handlers; `add_rule_dialog.go` — done in [SPEC 188](../SPECS/188-F-C-RULE_CONDITIONS_TREE/SPEC.md) (568 LOC; condition stack, DNS, Preview and process picker in their own files, §11.12); `outbounds_configurator/edit_dialog.go` (1095 LOC) → edit-state/form-builder/template-resolver. | (supports ADR-070-1) | **Needs GUI runtime verification + ordered after dual-state.** These closures capture large mutable UI state; extracting it safely is best done once dual-state is gone, with live click-through verification. |
| **`config_service.go` decomposition** — the file split is **done** (1066 → 538 LOC, with `config_service_context.go` + `config_service_subscriptions.go` peeled off); what remains is promoting those to real `SubscriptionFetcher` / `ConfigContextBuilder` seams and splitting `UpdateConfigFromSubscriptions` itself. | (supports ADR-070-5) | **High concurrency risk.** Must preserve `subscriptionFetchMu` boundaries across new service seams; needs the existing `refresh_meta`/`update` tests plus runtime verification of auto-update + manual-update races. |
| **CI import-graph check** enforcing L*n* → L*≤n*. | ADR-070-1 | **Planned tooling**, not yet built; would lock in the layer model and catch V1/V2-style regressions. |

> **Bottom line:** [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) completed the *mechanical, behavior-preserving* work
> (event/dead-code cleanup, dedup, monolith splits in domain/api/platform/subscription
> and the lower-risk UI/business files) and *documented* the layer model + ADRs. The
> *behavioral* changes (dual-state removal, callback→event swap) and the
> *high-concurrency* lifecycle decompositions (`AppController`, `config_service`) are
> deferred to follow-up phases (P5/P6) that require GUI runtime verification.

---

## 11. Core-engine and remote-machine seams ([SPEC 096](../SPECS/096-F-C-DAEMON_CORE_ENGINE/SPEC.md)–099)

The user-facing view of this section — install commands, pairing, on-disk layout —
lives in **[DAEMON_AND_REMOTE.md](DAEMON_AND_REMOTE.md)**. Here: the seams and why
they sit where they do.

### 11.1 `CoreBackend` — the engine seam

> **Nothing above the seam knows which engine is running.** UI, tray, keyboard
> shortcuts and the Debug API reach the core only through the active
> `CoreBackend`; neither `ProcessService` nor the Clash client is called directly
> from those layers anymore.

| Implementation | Engine | Control plane | Platforms |
|---|---|---|---|
| `LegacyBackend` | classic — spawn + supervise `sing-box run` | Clash HTTP API | all |
| `DaemonBackend` | daemon — core inside the `sing-box lxd` system service | gRPC (`daemon.StartedService`) + admin REST | macOS only |

Classic remains the default and is unchanged. The daemon engine code is shared by
the *daemon platforms* — `//go:build darwin || (windows && !386)` ([SPEC 141](../SPECS/141-F-C-DAEMON_MODE_WINDOWS/SPEC.md) §4):
`backend_daemon.go` (+ `_dns`, `_traffic`, `_tailscale`), `chain_probe.go`,
`daemon_manager.go`, `daemon_service_state.go`, `classic_privileged.go`,
`debugapi_wiring_daemon.go`, `purge_daemon.go`. Per-OS parts sit in `*_darwin.go`
(launchd, plist, uid ownership chain via `Stat_t`, hash-cache key by dev/inode,
sudo rendering, Terminal, dialog texts) and `*_windows.go` (extension-point
stubs; the engine stays closed on Windows through `daemonEngineAvailable` until
the service layer and core v1.14.2-lx.2 land). Linux and Win7 (`windows/386`,
`go.win7.mod`) compile stubs tagged `!darwin && (!windows || 386)`; the gRPC
client and the remote-machine code are untagged. The daemon protobuf stubs are
vendored from the fork via `scripts/sync_daemonpb.sh`.

**Taildrop ([SPEC 175](../SPECS/175-F-C-TAILDROP_FILES/SPEC.md), 176, 179).** Files of a Tailscale node go over the same gRPC
(`SubscribeTaildropInbox`, `SendTaildropFiles`, `DownloadTaildropFile`,
`DeleteTaildropFile`): `core/services/taildrop.go` holds the RPC code shared by
the local daemon and remote machines, `core/taildrop.go` picks the source by
`TailscaleTarget`. One background inbox subscription per node of this computer's
core (`core/taildrop_autosave.go`) runs while that core runs: it handles service
files first (`core/taildrop_service.go`, codec `core/services/taildrop_service.go`,
constants from `contract/registry/service_files.json`) — runs clipboard / open_url
commands from the user's own devices and always deletes the file — then saves
ordinary files to Downloads or notifies about them. Remote machines have no
background subscription: their files are taken with Save in the node window.

Taildrop settings are fields of the node record in `state.json` and travel with
backups: `disable_taildrop_commands`, `disable_taildrop_autosave`,
`taildrop_double_copy` (one device). If Taildrop is allowed on a node of this
computer's core, commands and auto-save are on by default. They act on this
computer, so nodes of remote machines neither show nor apply them.

The state directory of a Tailscale node is named by the record field
`state_dir_id`; without it, by the final tag. New nodes and copies get a random
name; renaming a node without the field stores the current directory name in it,
so the directory never moves and the tailnet device stays the same
(`core/config/tailscale_state_dir.go`, `ui/configurator/business/tailscale_state_dir.go`).

That naming holds in classic mode only. Under a daemon (the local `lxd` service on
any OS, a remote machine) the launcher writes neither `state_directory` nor
`taildrop_directory`: the daemon puts each node in `<state_dir>/tailscale/<name>`
itself (core lx.51). A remote build leaves both keys out, and the config prepared
for the local daemon drops the ones the build placed under the launcher's root
(`core/daemon_manager.go`, step 4). The launcher talks to the daemon in node tags
([SPEC 207](../SPECS/207-B-C-TAILSCALE_STATE_GC_DAEMON/SPEC.md)): a deleted node is queued per target and goes out as
`DELETE /admin/tailscale-state?tag=` after the next apply / Deploy; the tags of all
stored nodes, disabled ones included, go to `POST /admin/tailscale-state/touch` on
every connection to the daemon and daily, so the daemon's 7-day auto-collection
spares them (`core/services/tailscale_state_gc.go`, `core/daemon_tailscale_gc.go`).

### 11.2 `ProxyTransport` — the proxy-operation seam

Proxy-group operations (list groups, select a node, latency test, balancer pool)
go through a separate `ProxyTransport` seam: Clash HTTP for classic, gRPC for
daemon or for a selected remote machine. That is why the server list is one widget
with one behavior on both the Local and Remote tabs.

**Scope, not mode.** The transport is resolved per *scope* (this machine vs. a
selected remote machine), never from a global "backend mode" flag. A global
override is what made the remote connection drag the Local tab onto an empty
base URL (fixed in `fe575b6`): resolvers must ask for the scope's transport, and
the gRPC gate must consult the remote override rather than the backend mode.

**Group lists are cut.** From core lx.51 `GetGroups` and `SubscribeGroups` carry at
most 10 nodes per group plus `items_total`; the whole group is `GetGroup(tag)`.
`services.ProxyInfosFromGroups` is the only reader of group items and reads a cut
group whole; `GroupDetailSource.GroupDetail` serves the full group (penalties, check
state) to the telemetry UI. A core without `GetGroup` answers `Unimplemented`, and
`services.FetchGroup` takes the group from `GetGroups` instead ([SPEC 208](../SPECS/208-B-C-GROUPS_LEAN_LIST_GETGROUP/SPEC.md)).

**The heartbeat owns the machine's gRPC socket.** A machine's gRPC `ClientConn`
has no keepalive of its own (the daemon's ping policy is not ours to assume), so
a socket whose route is gone — Wi-Fi changed, router rebooted — stays "open" for
the OS for minutes and every call on it hangs to its 25 s deadline. The machine
heartbeat (`ui/machine_heartbeat.go`, plain HTTPS to `/admin/status`) is the one
place that knows the truth, so it drives the channel through
`LxdRemoteTransport.Reconnect`: on the "not answering" verdict it drops the TCP
socket under the conn (`lxdclient.Client.DropGRPCSockets` — the client dials
gRPC through its own tracked dialer); on the first answer after that verdict it
resets the reconnect backoff, waits for the channel and reloads the nodes. The
`ClientConn` object is never replaced: status streams hold it and resubscribe on
it (`runResilientStream`). Errors of the node list never open a dialog — they go
to the line under the list and to Diagnostics → Errors (`reportGRPCError` in
`ui/proxy_list_panel.go`).

**Scope, not the visible tab.** `APIService` holds one transport slot
(`SetTransport` / `TransportOverride`) whose content follows the main window's
tab: the own engine's transport on Local (`RestoreOwnTransport`), the selected
machine's on Remote (`ReapplyLxdRemoteTransport`). Only scope-less core
operations read it (`wireTransport`: auto-load of the list, tray, hotkeys) — so
while Remote is on screen with a machine connected, they go to that machine.
Everything that has a scope reads its source directly:
- `ui.EffectiveProxyTransportIn(ScopeLocal)` → `core.LocalProxyTransport()`:
  the own backend's gRPC transport in daemon mode, the own core's Clash HTTP in
  classic. A machine's transport never reaches Local.
- `ScopeRemote` → the selected machine from its selection, then the own daemon
  transport, then the Clash override ([SPEC 064](../SPECS/064-F-C-SERVERS_TAB_REMOTE_ENDPOINT/SPEC.md)), then the own Clash API.
- Core readers of pools, chains and tailnet take a `core.CoreTarget`
  (scope + machine id): Local reads the own backend, Remote reads the machine
  through `UIService.LxdMachineTransportFunc`. A node window fixes its target
  when opened (`nodeWindowTarget`): opened from Remote it stays bound to the
  machine selected then, and after the selection changes its commands answer
  "not available" instead of going to another machine.

**List state is addressed by scope too.** `APIService` keeps one list state per
scope (list, active node, selected index, ping errors, last selection per group).
The accessors without a suffix read the active scope (the visible tab); the `…In(scope)`
variants address one scope explicitly. `ProxyListPanel` uses only the `In` variants
and its own widgets (`panel.proxiesList`, `listStatusLabel`, `apiStatusLabel`), never
the `UIService` slots: a reply to its network request may land after the tab has
changed. `AutoLoadProxies` takes transport and scope under one lock
(`wireTransportAndScope`) and writes the reply into that scope.
`machineListPanel.loadNodes` resets its own panel (`ProxyListPanel.ResetState`).
`UIService.ResetAPIStateFunc` stays with Local for good: only local-core events call it.

### 11.3 Target and role are independent axes ([SPEC 097](../SPECS/097-F-C-REMOTE_CONFIG_TARGET/SPEC.md))

Config generation used to assume "the machine the launcher runs on": `runtime.GOOS`
was baked into the pipeline and local assumptions (`clash_api`, `find_process`,
`set_system_proxy`) sat in the template as literals.

| Axis | Values | Decides |
|---|---|---|
| **target** | `local` \| `remote` | where the machine is: which state file, which control channel, where the result goes |
| **role** | `gateway_mode` (bool) | whether the machine forwards someone else's traffic |
| **platform** | GOOS / GOARCH | set explicitly for remote; substitutes `runtime.GOOS` throughout generation |

The role is *not* derived from the target: a local gateway is legal (Mac +
Internet Sharing) and a remote server is usually not a gateway. Target lives in
`state.meta.target` and reaches the template as `@runtime.target`; platform lives
in the machine's registry entry, so the list, the wizard and `TargetSpec` cannot
disagree.

### 11.4 One profile per machine ([SPEC 098](../SPECS/098-F-C-LOCAL_REMOTE_TABS/SPEC.md))

Each machine owns a directory — `bin/wizard_states/remote/<machine-id>/` — holding
its `state.json`, built `config.json`, `srs/` and `subscriptions/`. Before this, a
single shared profile meant configuring a second machine silently overwrote the
first. Migration is automatic when exactly one machine is paired; with several, the
legacy files are left untouched and a warning is logged, because ownership can't be
inferred.

Selecting a machine and choosing what to build for are the **same** selection:
"Configure" on a machine's row roots the wizard on that machine's profile, and
Deploy on the same row ships that machine's own config — the mismatch is
impossible by construction rather than caught by validation.

### 11.5 Per-machine observability ([SPEC 099](../SPECS/099-F-C-REMOTE_TRAFFIC_PROFILER/SPEC.md))

The local `TrafficProfiler` is a singleton (`GetInstance`); a machine's profiler is
a **separate instance** with its own window, streams and ring buffer. One shared
profiler would reproduce the disease [SPEC 098](../SPECS/098-F-C-LOCAL_REMOTE_TABS/SPEC.md) cured in the node list: opening the
router's profiler would lose the local one, and two machines could not be compared
side by side. Instances die with their channel (on Disconnect and on machine
removal).

Sources are gRPC only — a machine's config has no Clash API by design, and its
`sing-box.log` is on its own filesystem. There is no per-process breakdown for a
machine: `find_process` is off in a router's config because traffic comes from
network devices, not from processes of this computer, so the per-process axis is
replaced by a per-client one. Host telemetry (CPU / memory / storage / network of
the machine itself) is a separate window over admin REST — the profiler describes
the *core*, telemetry describes the *machine*.

Refusals of `reject` rules ([SPEC 216](../SPECS/216-F-N-REJECTED_IN_PROFILER/SPEC.md)) arrive in the same
`SubscribeConnections` stream, for this computer's daemon and for a machine alike.
They are state, not events: `ConnTracker.ApplyBatch` keeps them in a separate set
(`internal/traffic/rejected.go`), never among the connections, and the window polls
the set's version once a second. They do not go through the profiler's ring and
subscriber channels, which drop on overflow.

### 11.6 Privileged classic start on macOS ([SPEC 136](../SPECS/136-F-C-DAEMON_SERVICE_ROOT_OWNED_CORE/SPEC.md)–137)

The classic engine starts a TUN config as root through
`AuthorizationExecuteWithPrivileges`; the daemon service is started as root by
launchd. Both follow one rule: **root executes only root-owned files** — the service's
copy of the core (`/Library/PrivilegedHelperTools/sing-box-lxd`,
written by the core itself on `lxd --service=install|copy`) and system utilities by
absolute path. The launcher never copies the core and never runs sudo itself.

`ProcessService.startSingBoxPrivileged` asks a gate first
(`core/classic_privileged.go`, dialog texts in `_darwin.go`): the copy must exist, pass the ownership chain
and match the launcher core by sha256 — the chain check and the hash cache are the
[SPEC 136](../SPECS/136-F-C-DAEMON_SERVICE_ROOT_OWNED_CORE/SPEC.md) classifier's. Only then `platform.StartPrivilegedCore` runs
`/usr/bin/env -i PATH=… /bin/bash -p -c <constant body> <paths>`: no script file, no
launcher environment in the root shell. A refused gate shows a command dialog
(`internal/dialogs.ShowCommandRetry`) instead of a startup error, and Retry goes
through `StartSingBoxProcess`. The authorization lives for the launcher session;
`privilegedAuthReuse` in `internal/platform/privileged_darwin.go` narrows it to a
single action.

Root also never writes into user paths (137.1): the core's output goes to the
`/Library/Logs/sing-box-lxd/classic.log` (root-owned folder, file owned by the
launcher user `0600`), prepared and rotated by the
same constant body, and `AppController.CoreLogPath()` tells readers which log the
last start wrote — the Core tab of the log window and the traffic profiler's tailer
(`TrafficProfiler.StartFollowing`, re-resolved every poll). The TUN-off cleanup
deletes root-owned leftovers with the launcher's own uid; no AEWP there.

### 11.7 Elevation on demand on Windows ([SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md))

The Windows executables carry an `asInvoker` manifest (it stays embedded: a
32-bit process without `requestedExecutionLevel` is subject to UAC file
virtualization). Proxy-only never elevates; TUN elevates only on an explicit action.

- **`platform.IsElevated()`** (`internal/platform/elevation_windows.go`, once per
  process): `TokenElevation` or effective membership in `BUILTIN\Administrators`
  (the latter covers machines with UAC off). `ElevationAsksOtherAccount()` —
  `TokenElevationTypeDefault` while not elevated (a standard user: UAC will ask
  for an administrator account). Off Windows `IsElevated` is `euid == 0` and no
  gate uses it.
- **TUN gate** — `ProcessService.Start` after the pre-start rebuild, before the
  darwin branch and `exec` (`core/elevation.go`): Windows, not elevated,
  `config.ConfigHasTun`. Every entry point (button, tray, `-start`, Debug API,
  auto-restart) goes through it. Instead of the core — a dialog
  (`internal/dialogs.ShowActions`): **Restart as administrator**, **Switch to
  proxy mode** (unavailable while the configurator is open), Cancel; [SPEC 141](../SPECS/141-F-C-DAEMON_MODE_WINDOWS/SPEC.md) puts
  **Install service** first in the same action list.
- **Restart as administrator** — the new instance first, the old one exits after
  success: `platform.RunElevated(exe, args, AppDir, show)` (`ShellExecuteExW`
  `runas`, `SEE_MASK_NOCLOSEPROCESS|SEE_MASK_NOASYNC`, owner = the foreground
  window, on a locked OS thread with COM initialized) returns an
  `*ElevatedProcess` (pid, `Wait(timeout)`, `Close`) — the primitive [SPEC 141](../SPECS/141-F-C-DAEMON_MODE_WINDOWS/SPEC.md)
  reuses for the service commands. Arguments come from `flag.Visit` (without
  `-tray` and a previous `-handoff`) plus `-start` and `-handoff`. A cancelled UAC
  prompt (`ErrElevationCancelled`) keeps the dialog open with a status line;
  success → `GracefulExit`, as Quit in the tray.
- **New instance** — `-handoff` layout (§7a.2), then, before `crash.log`, the GL
  probe, the controller and the tray, `platform.WaitForProcessExit(parent, exe,
  25 s)`: `OpenProcess` + image file-name check, case-insensitive (a reused PID
  is not waited for; the full path would differ under subst, a junction, a network
  drive or `\\?\`) + `WaitForSingleObject`; without access to the parent (another
  account) — polling the process list every 250 ms with the same name check.
- **Switch to proxy mode** — `tun=false`, `enable_proxy_in=true`,
  `proxy_in_set_system_proxy=true` in the local state → Save → forced rebuild →
  `StartSingBoxProcess` (the same state-write helper as the log-level switch).
- **Gates without rights** (skip, one INFO line at start instead of a WARN per
  place): startup NLA/adapter/firewall cleanup, ghost-adapter cleanup after Stop,
  network cleanup in Remove all data / `-purge-data` (CLI prints the command to
  finish from an administrator prompt), Kill of a core started by an elevated
  instance (a message with Restart as administrator; `RunningState` is not
  reset), the Portable switch (predicate §7a.2; unavailable in an instance
  elevated through UAC).
- **Autostart** — `HKCU\…\Run\singbox-launcher` = `"<exe>" -tray [-start]`
  (`internal/platform/autostart*.go`, `core/autostart.go`): Settings → Connection
  (locked in an instance elevated through UAC — `platform.ElevatedViaUAC`,
  `TokenElevationTypeFull`; with UAC off or as the built-in Administrator there
  is no normal start, so it stays available), `-autostart=on|off` for the installer
  ([SPEC 140](../SPECS/140-F-C-WINDOWS_INSTALLER/SPEC.md)), removal in Remove all data and `-purge-data`, only when the value
  points to this executable.
- The elevated window title ends with `(Administrator)`.

Still open ([SPEC 137](../SPECS/137-F-C-CLASSIC_TUN_ROOT_OWNED_CORE/SPEC.md) §8 item 5): classic + TUN elevated runs
`<Data>\bin\sing-box.exe`; the protected copy comes with [SPEC 141](../SPECS/141-F-C-DAEMON_MODE_WINDOWS/SPEC.md).

### 11.8 The Service window — one runbook for local and remote ([SPEC 161](../SPECS/161-F-C-MACHINE_SERVICE_WINDOW/SPEC.md))

The window that keeps a daemon running (user view: DAEMON_AND_REMOTE §2.3 and §4.6)
is split so that everything a table can check lives in `core`, untagged and without
Fyne, and the UI only lays out ready steps. Local and remote differ by **source**, not
by window.

| Layer | File | What it holds |
|---|---|---|
| core, untagged | `core/core_build.go` | fork build versions: `parseCoreBuild`/`compareCoreBuilds` (moved out of the tagged `daemon_service_state.go` — remote machines are served from every platform), `CompareCoreVersion(running, required)` (`Unknown` never warns), `CoreBuildShort`, `CoreVersionPairLabels` |
| core, untagged | `core/service_recipes.go` | `ServicePlatform`/`ServiceInit` (`procd`/`systemd`/`launchd`/`scm`), default paths, `MergeServicePaths` (passport over defaults, `Default` flag per path), `BuildServiceRecipes` → `ServiceStep{ID, Command, RunsLocally, ForCmd, NeedsRoot, UsesDefault, Interactive, Placeholder}` (`ServiceRecipeInput.LocalGOOS` = "windows" → the upload step for cmd.exe, `ForCmd`), `WrapSSH`/`PosixQuote`, `ClassifyDaemonReachError` (the substrings also drive `diagnoseReachError`) |
| core, untagged | `core/services/ssh_target.go` | `SSHTarget`, `ParseSSHTarget`, `DefaultSSHTarget(addr)` — here because the registry's `SetSSH` validates and `core/services` cannot import `core` |
| core, untagged | `core/core_download_target.go` | `DownloadCoreForTarget` — the core for the **machine's** GOOS/GOARCH into `~/Downloads`, checked against the release's `SHA256SUMS`, a `.sha256` sidecar as the "already downloaded" mark; never touches the launcher's own core |
| core data | `core/services/lxd_remote_registry.go` | `RemoteDaemon.SSH/InitSystem/CoreWarnAck/Passport` (`omitempty`, no migration; the registry is in neither LX Backup nor the contract); `SetPassport` writes the file only on change or every 10 min; `RemoteHealth` carries the full passport |
| core, daemon platforms | `core/daemon_manager*.go` | `DaemonUIStatus.ReachErr/Passport/PassportCached` with an in-memory passport cache; `DaemonServicePaths()` (exact launchd/SCM paths), `DaemonRestartCommand`/`DaemonRestartService`, `DaemonClientList/RemoveCommand` |
| ui, untagged | `ui/service_model.go`, `service_window.go`, `service_tabs.go`, `service_commands.go`, `service_step_row.go`, `service_guides.go` | the `serviceSource` interface and snapshot, the diagnosis (tab glyphs and the start tab — the same function feeds the machine row's ⚙ dot), the window/embeddable view, the four tabs, the step row (⧉ copies the bare command, ▶ wraps it in ssh), guide links by locale |
| ui, untagged | `ui/service_source_remote.go`, `service_core_download.go`, `machine_core_log_window.go` | the "machine" source: reads the panel's heartbeat cache on a 1 s ticker, never the network; step 1 of the Core tab; the machine's live core log (`SubscribeLogLines`) |
| ui, `darwin \|\| (windows && !386)` | `ui/service_source_local.go` | the "local daemon" source: a 5 s `DaemonStatusSnapshot` poll, and `LocalRows` — the existing `daemonOps` rows (install, bootstrap, restart, pair, secret, Uninstall), so tagged symbols never leak into untagged UI |

Rules the split keeps:

- **Recipes never rebuild the service's command line.** A router's init script may
  carry `-c min.json` or `GOMEMLIMIT`; recipes use only the service name and
  `restart/stop/start`, plus the paths the daemon reported (or defaults, marked).
- **No network from the window.** The remote header follows the row's heartbeat; the
  local source polls on its own goroutine. Re-rendering compares snapshots without
  uptime (`healthChanged` in the heartbeat for the same reason) and keeps input widgets.
- **Debug API parity.** The fields the window reads are in the API (`/daemon/status`
  passport and `reach_error`, `/daemon/commands` `restart`/`client_list`, the machine
  entry's `ssh`/`init_system`/`core_warn_ack`/`passport`, `…/health`
  `core_required`/`core_outdated`); the recipes are a pure function over them, so
  there is no recipes endpoint. `core_outdated` comes from a `RemoteAPI.CoreOutdated`
  closure wired in `core` — `debugapi` cannot import `core`.

**[SPEC 162](../SPECS/162-F-C-SERVICE_DAEMON_COMMANDS/SPEC.md) — the daemon as the executor, the passport as the source of platform.**

- `GET /admin/info` from a core with [core SPEC 127](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/127-LXD_INFO_PLATFORM/SPEC.md) adds `goos`, `goarch`, `platform`
  (the release asset suffix), `init_system` and `service`. `healthCtx` rewrites the
  machine record's `goos`/`goarch`/`init_system` from them (one `mutate`, logged);
  the local passport cache keeps the same `InfoData`. `DownloadCoreForTarget` names
  the asset by `platform` and falls back to the goos/goarch table only without a
  passport. `packed` (core lx.21+, issue #146: the running core is UPX-packed) is
  cached in the passport and switches the asset to `<platform>.upx.tar.gz`; a
  release without that copy (absent from SHA256SUMS, or its download fails) gives
  the plain archive with `PackedFallback` and a warning in the window. A known `init_system` hides the header selector; `service:false` moves
  "install the service" to the top of Not running.
- `/admin/commands` ([core SPEC 128](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/128-LXD_COMMANDS/SPEC.md)) is reached through `lxdclient/commands.go` and the
  registry's `Commands/Command/RunCommand` (local: `DaemonAdminClient`). The window
  never sends arguments or a body: `POST /admin/commands/{name}` only. The list is
  refreshed in the heartbeat while a Service window for that machine is open and is
  cached on the panel (`commands[id]`); 404 on the list is the "unsupported" state,
  not an error. `ui/service_commands.go` holds the command bar, the 1 s run watcher
  and the `update` state machine (posted → polling → reconnecting via `HealthWithin`
  up to 90 s → verifying by version and `GET …/update` → finished; a 404 list after
  the restart means the new core has no [core SPEC 128](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/128-LXD_COMMANDS/SPEC.md) and is reported as such).
- Gating is by the daemon's answer (fields present, list status), never by comparing
  with `RequiredCoreVersion`. `parseCoreBuild` treats any suffix other than `-rc<K>`
  after `lx.N` as "cannot compare".
- The sections are a `widget.Accordion` (`MultiOpen=false`): items are created once,
  re-render changes titles and content only, so the open section survives the tick;
  the diagnosis returns full titles (`✖ Not running — <reason>`) and `serviceTabNone`
  closes everything. `core.CommandsRecipe` is a pure function behind the
  "Suggested commands" section.

### 11.9 Machine subscriptions: auto-refresh and auto-deploy ([SPEC 164](../SPECS/164-F-C-MACHINE_SUBSCRIPTION_AUTO_DEPLOY/SPEC.md))

The hourly auto-update loop (`core/auto_update.go`) only walks the local
`state.json`. A machine's profile (`wizard_states/remote/<id>/state.json`)
used to change only through its Configurator, and its `config.json` reached
the machine only through the Deploy button. [SPEC 164](../SPECS/164-F-C-MACHINE_SUBSCRIPTION_AUTO_DEPLOY/SPEC.md) closes that gap without
a second build or delivery path:

- **Consent is per machine.** `RemoteDaemon.AutoDeploySubscriptions`
  (registry, default off, a checkbox in the machine's Edit window) is the only
  reason the loop talks to a machine in the background — the heartbeat rule
  "no network to registry entries without being asked" still holds.
- **Sweep** (`core/machine_auto_deploy.go`, `runMachineSweep`) runs after the
  local sweep on startup and on every heartbeat tick, under the same gates
  (auto-update enabled, not asleep, no data move), sequentially per flagged
  machine: `HealthWithin` → sha256 of the built config (`sha_before`) →
  `refreshStaleSubscriptionsAt` on the machine's state file (the same
  `fetchSubscriptionSource` as everywhere; the answers are merged into the
  current file by `state.Update`, the one writer of state files, so the network
  never runs under the file lock) → rebuild through `MachineConfigRebuildFunc` (the hook `ui` sets to
  `configurator.RebuildMachineConfig`, i.e. the Configurator's own Save) →
  `sha_after` → decision → `RemoteRegistry.Deploy`, the button's chain.
- **What counts as new** is not this tick's load but the digest of all
  subscription nodes against `RemoteDaemon.AutoDeployProgress`: nodes written by
  the 15 s retry or next to a failed subscription are built on the next tick. The
  first failure in a row holds the tick for the retry; a subscription that was
  failing already does not hold the others. A config the sweep built while the
  machine was not ready is remembered there too and sent once it is.
- **Decision** (`autoDeployDecision`, pure, table-tested): deploy only when
  `sha_before == active_sha` (nothing manual was left undeployed) and
  `sha_after != sha_before`, and the machine is quiet — core `started`,
  `active == last_good`, no interrupted apply, core not older than required
  unless acknowledged. Anything else is `skipped` with the reasons in the
  machine's journal; the orange dot on Deploy keeps asking for a manual one.
- **Journal and signals.** Every consideration writes `LastAutoDeploy`
  (`{at, result, sha?, note?}`) into the registry entry; the ⓘ window shows
  it. `applied` / `failed` / `build_failed` / `unreachable` publish
  `events.MachineAutoDeploy`; the machine panel turns it into a system
  notification (no dialog — nobody is watching) and reloads the row, and the
  Remote tab's node list when the active machine was redeployed. A state-file
  rewrite also publishes `StateChanged{Source: auto-update, MachineID}`; an open
  Configurator does not ask about it: its Save carries the fresh nodes over
  (`state.SaveOver`).
- **Manual run:** `POST /remote/machines/{id}/auto-deploy/run[?force_refresh=1]`
  performs one consideration now and returns the outcome.
- **Debug API rebuild** (issue #152): `POST /remote/machines/{id}/config/rebuild[?deploy=1]`
  calls the same `MachineConfigRebuildFunc` unconditionally — the Save step for
  profile edits made through the API's `/remote/machines/{id}/state/*` mirrors,
  which themselves never rebuild — and optionally delivers through
  `RemoteRegistry.Deploy`. It reads the hook at call time (`RemoteAPI.RebuildConfig`
  in `core/debugapi_wiring.go`): headless, there is no builder and it answers `503`.
- **Limits:** works while the launcher runs and the machine is reachable from
  it; one attempt per tick per machine, a failed fetch gets one 15-second
  refresh retry that never deploys by itself.

### 11.10 OpenConnect: second-factor challenge and SSO ([SPEC 167](../SPECS/167-F-C-OPENCONNECT_FORM/SPEC.md))

An `openconnect` endpoint can stop in `auth-pending` while the gateway waits
for a code or a browser sign-in. The core exposes that over the same gRPC
control plane as Tailscale; the classic engine has no channel (no `api`
service is added to a classic config — no extra ports), so there the node only
shows a hint that code prompts need the daemon mode.

```
core: SubscribeOpenConnectStatus (stream)
   │  first frame = current state, so a pending challenge shows on launch
   ▼
services.OpenConnectStatusCache.Apply   (core/services/openconnect_status.go)
   │  notify(newChallenges, changed) — fires on a new challenge.id
   ▼
core.dispatchOpenConnect → SetOnOpenConnectChallenge / SetOnOpenConnectChange
   │  (core/openconnect_status.go, AppController facade over a per-target source)
   ▼
ui.openConnectOnChallenge → form or browser dialog   (ui/servers_openconnect_auth.go)
   ▼
OpenConnectSubmitForm / OpenConnectSubmitBrowser / OpenConnectCancel
   → SubmitOpenConnectAuthResponse / CancelOpenConnectAuthChallenge
```

- **Two sources, one interface.** `openConnectSource` (in
  `core/openconnect_status.go`) is implemented by the local `DaemonBackend`
  (`core/backend_daemon_openconnect.go`: `superviseOpenConnect` holds the
  subscription with backoff modelled on `superviseTailscale`, the backoff
  resets only after a received frame) and by the remote `LxdRemoteTransport`
  (`core/services/lxd_remote_openconnect.go`: `ensureOpenConnectStream` starts
  the stream lazily on first read, `stopOpenConnectStream` runs from `Close`).
  The UI addresses them through `core.OpenConnectTarget` (= `CoreTarget`), so
  Local and a machine take the same path; the cache is shared code.
- **Network tab ([SPEC 194](../SPECS/194-F-C-OPENCONNECT_CERT_PIN_AND_NETWORK/SPEC.md)).** The same cache carries the endpoint's
  `TunnelInfo` (`services.OpenConnectTunnel`: server, flavor, transport,
  addresses, DNS, MTU, connected-since). `ui/servers_node_openconnect_tab.go`
  re-reads it once a second while the node Info window is open; it is not
  part of the `changed` signal, so the Servers list does not redraw on it.
- **Pinning the gateway certificate ([SPEC 194](../SPECS/194-F-C-OPENCONNECT_CERT_PIN_AND_NETWORK/SPEC.md)).** `core/certpin` dials the
  node's `server` from the launcher process (also for remote machines — the
  core has no RPC for an arbitrary TLS dial) and returns
  `pin-sha256:<base64 SHA-256 of the leaf SPKI>`. The node form shows it as a
  field action (`ui/configurator/dialogs/node_form_action.go`: a table by
  scheme and field key, filled from `node_form_certpin.go`), so the
  registry-driven form stays free of scheme names.
- **Certificate error fix ([SPEC 196](../SPECS/196-F-C-OPENCONNECT_CERT_ERROR_FIX/SPEC.md)).** `certpin.ClassifyText` reads the
  core's `error` text (unknown authority, expired, name, pin mismatch);
  for unknown authority `certpin.FetchChain` + `certpin.Diagnose` look at the
  chain the server sends to the launcher (missing issuer → fetched by AIA
  and accepted only if it signed the leaf and the leaf then verifies; full
  chain trusted here → root missing on the core's machine; self-signed;
  private CA). The Network tab block (`ui/servers_openconnect_certfix.go`)
  offers the fixes; `core/openconnect_certfix.go` edits `tls` of the node in
  the target's state (own server or folder member; subscription nodes are
  refused) and applies it: local — dirty markers and a restart; machine —
  `MachineConfigRebuildFunc` + `RemoteRegistry.Deploy`, the auto-deploy path.
- **Unimplemented stops the stream.** A core built without `with_openconnect`
  (or an older daemon) answers `Unimplemented`; `MarkUnsupported` is set and
  the subscription ends for that backend/transport instead of resubscribing
  every few seconds. A new core arrives with a new backend, and the supervisor
  starts again.
- **Dialog rules.** A dialog opens once per new `challenge.id` and again on a
  click on the node's status; it does not reopen on every tick. A form
  challenge renders the gateway's `Form.Fields` as they are; *Not now* closes
  the dialog and sends nothing (the core holds the challenge without a
  timeout); *Request a new code* is an explicit Cancel — the core logs in
  again after about a second with a backoff up to 60 s, which makes the
  gateway send a new code.
- **Browser (SAML) in callback mode.** When the challenge's
  `callbackURLPrefixes` all point to loopback (FortiGate),
  `core.StartSSOCallbackListener` (`core/openconnect_sso_callback.go`) binds a
  temporary listener on `127.0.0.1:<port>` for the lifetime of the dialog;
  the port comes from the prefix, else `DefaultSSOCallbackPort` (8020, as
  FortiClient), and no node key is involved. The redirect URL it catches goes
  back as `BrowserResult.finalURL`. For a remote machine the browser and the
  listener are on this computer and the machine's core receives only the URL
  string. Cookie/header SSO (AnyConnect) is not supported: the dialog says so
  and sends nothing.
### 11.11 Rule-set (.srs) refresh ([SPEC 185](../SPECS/185-F-C-SRS_AUTO_UPDATE/SPEC.md))

A rule-set in **local** mode is a refreshable resource, like a subscription:
the launcher keeps the file, the core reads it as `type: local`.

- **Who needs what** — `build.PresetMergeContext.RuleSetFetches()`
  (`core/build/rule_set_policy.go`): the local-mode sets of the enabled rules
  (`kind: srs` refs, preset `rule_set` entries after the same
  `ExpandPresetForNodes` the build uses), each with its interval. Settings
  resolve rule → template var (`srs_mode`, `srs_update_interval_hours`,
  `srs_download_detour`) → built-in default (`ResolveRuleSetPolicy`).
- **Loop** — `runScheduledSRSRefresh` (`core/srs_refresh.go`) rides the hourly
  auto-update loop next to the subscription sweep: a file older than its
  interval (mtime is the only freshness record) is fetched with a conditional
  GET, validated (`SRS` magic or JSON) and renamed into place. At most two
  downloads at once; a failure keeps the old file, is retried once after 15 s
  and on the next VPN-state event, then not before an hour. The running core
  reloads a replaced local set itself (fswatch), so the config is not rebuilt —
  it is only marked stale when a file that was **missing** appeared.
- **Build and start** — `RebuildConfigIfDirty` downloads only missing files
  (20 s budget) before building; a `kind: srs` rule whose file is still absent
  drops out (`DropUncachedSrsPaths`), like a preset rule. `rebuildConfigBeforeStart`
  forces a build when `config.json` references a local set that is not on disk.
- **Remote machines** — no background push. `services.PreDeployFunc`
  (`RefreshMachineRuleSets`) refreshes the machine's `srs/` directory right
  before `Deploy`, which then uploads the files whose SHA-256 changed.
- **Remote mode** — the build emits `type: remote` with `url`,
  `update_interval` and `download_detour` instead of a local path
  (`remoteRuleSetBody`); the launcher keeps no file. `download_detour` is a
  graph edge: a target missing from the final outbound tags drops the set and
  its rule (`ResolveRouteChecked`), and a Direction rename rewrites it
  (`editRootNameRefs`, kind 8).
- **File sets and JSON ([SPEC 187](../SPECS/187-F-C-RULE_SET_FILE_AND_JSON/SPEC.md))** — a `kind: srs` ref is `http(s)://` or
  `file://`; the source is a property of the ref, not a rule kind. `fetchSRS`
  has a `file://` transport (`copyFileRef`): the source file is copied into the
  rule-set directory through the same tmp → validate → rename tail, the copy
  takes the source mtime, and "unchanged" means equal size and mtime. Such a
  set is compared on every sweep (the interval does not apply; `0` still turns
  auto-update off) and its rule is always local (`build.RulePolicy`). The
  format follows the extension of the ref path: `.json` → `source`, otherwise
  `binary`. `internal/srstag` is the single place for it: a `.json` ref gets
  the tag `<name>-<hash8>.json`, so `FileName(tag)` / `Format(tag)` /
  `TagFromFileName(name)` derive the copy name and format from the tag alone
  in the downloader, the loop, the build, Deploy resources and orphan GC.

### 11.12 Rule condition tree ([SPEC 188](../SPECS/188-F-C-RULE_CONDITIONS_TREE/SPEC.md))

A user rule's `body` is a sing-box route rule as a condition tree: a simple
rule (conditions), or `type: logical` with `mode: and | or`, `rules[]`,
`invert`, nested without limit; the target sits at the root only. Rule-set
links `refs` live inside any simple rule of the tree (state v9, `lx_backup: 3`,
contract 1.1.179–1.1.181). The table "key → condition, field kind, goes to DNS,
goes to a set" is `contract/registry/rule_conditions.json`
(`core/config/registry/rule_conditions.go`); neither the form nor the build
names condition keys.

**Flow: body tree → tags → sets → route rule → DNS mirror.**

1. **Load** — `parseV8` runs `NormalizeRuleRecords` (`core/state/rule_tree.go`):
   a record `refs` (old form) is lifted into the root of the body (a `logical`
   root is wrapped in `and`), `kind` is derived (`refs` in the tree → `srs`).
   `MigrateRuleSetTagRefsV9` (`rule_identity.go`) rewrites handwritten
   `rule_set` references to the old `user:<id>` tags and to the interim
   1.1.179–1.1.181 tags inside rule bodies and `user` DNS rules. `RuleRefs` is the only reader of a rule's links.
2. **Tags** — `ResolveRouteTagged` (`core/build/resolve_route.go`) reserves the
   template's `route.rule_set` tags and every preset's tags
   (`ReservedRuleSetTags`), then `AllocateRuleTags` (`core/state/rule_tags.go`)
   hands out one base per inline/srs record along the axis — enabled or not,
   emitted or not — so the tag depends only on names and order and matches
   LxBox: `B`, `B (2)`, …; links `B:<stem>` (`RefStem`: file name of the link
   path without `.srs` / `.json`; same stem twice — `B:<stem>-<h8>` both,
   no file name — `B:<h8>`), inline sets `B` (root) / `B:inline:<path>`
   (contract 1.1.182).
3. **Sets and route rule** — `emitUserRule` (`core/build/rule_tree_emit.go`)
   walks the tree: each link becomes a `rule_set` entry (local or remote by
   `RulePolicy`, file name from the link — `internal/srstag`), the set keys of
   a simple rule with links (`domain*`, `ip_cidr`) go into its inline set,
   `invert` and everything else stay on the rule, and the rule gets
   `rule_set: [handwritten…, links…, inline]`. All or nothing: a set of the
   tree that is not available drops the whole rule (`Skipped` + log).
   `dropDanglingHandwrittenRuleSets` drops a rule whose handwritten `rule_set`
   names a set that is not emitted, instead of letting the core fail.
4. **DNS mirror** — `ruleTreeMirror` repeats the tree with only the keys of
   `rule_dns_mirror_match`: an inline set without domain keys is dropped from
   `rule_set`, empty children of `and`/`or` are dropped, a single child loses
   its wrapper (its `invert` moves onto the child), `invert` is always carried.
   An empty root means no mirror; `RuleDNSMirrorEmpty` is the ⚠ "DNS options
   have no effect" of the DNS tab and the rule row. `collectRuleDNSMirrors`
   (`rule_dns_mirror.go`) wraps Block HTTPS / Force IPv4 / Fixed IP actions over
   a `logical` mirror (or a simple one with `invert`) in `and`, since the core
   takes no `query_type` / `ip_version` on a `logical` root.

**Form layout** (`ui/configurator`):

| File | Role |
|---|---|
| `models/rule_conditions.go` | Stack model: `StackFromBody` / `Body`; an unchanged stack keeps the original body map |
| `dialogs/add_rule_dialog.go` | Window: name, outbound, tabs Form / JSON / DNS / Preview, save; JSON ↔ form through the model |
| `dialogs/rule_cond_stack.go` | Stack of condition frames, "AND" between them, "+ Condition" menu, "Rule group" below a separator |
| `dialogs/rule_cond_frame.go` | One condition: fields by kind from the registry, "any of", one-of Process, Wi-Fi note by the target platform |
| `dialogs/rule_cond_group.go` | Rule group: all of / any of, Not, nested rules, "+ Rule" (recursive) |
| `dialogs/rule_cond_refs.go` | Rule-set field (URL or file, "Add file…"), private-IP box locked while links are set |
| `dialogs/rule_dialog_dns.go`, `rule_dialog_preview.go`, `rule_process_picker.go`, `rule_set_options.go` | DNS tab with ⚠, Preview over the whole axis, process picker, rule-set settings |
| `tabs/rules_tab.go`, `tabs/dns_unified_rules.go` | ⚠ in the rule row and in the DNS mirror row |

A body with a key outside the table (or two Process ways in one simple rule, a
target below the root, `logical` with extra keys) opens on the JSON tab.

**Pre-v9 copy.** Builds before v9 refuse the v9 file (`meta.schema` is an
object). The first `Save` that turns an older file into v9 keeps the original
beside it as `<state>.v8.bak` (`.v7.bak` / `.v6.bak` for older files) —
`keepPreV9File` in `core/state/save.go`, once, atomically, for the local and
every remote machine state.

### 11.13 WARP quick start and core diagnostics over gRPC ([SPEC 191](../SPECS/191-F-C-WARP_QUICK_START/SPEC.md)–193)

**WARP quick start** (`core/warp`, `core/warp_probe.go`,
`ui/configurator/dialogs/warp_quickstart.go`). Registration goes through
`warp.RegisterViaHosts`: every API host plainly, then a second round with the
ClientHello split into two TLS records for hosts that failed at the TLS stage;
each attempt is classified `DNS / TCP / TLS / HTTP / Response` by its own HTTP
transport (`diagTransport`). Candidates (10 per transport) are checked one by
one with a short-lived user core: `ProbeWARPCandidate` writes a config with only
the candidate node, `direct` and a Clash API on loopback, runs
`sing-box -c … -D … run` (global flags before the subcommand, so the macOS
`pgrep -f` detector does not see it; on Windows/Linux the probe PID is excluded
from `isSingBoxProcessRunning`), asks `/proxies/{tag}/delay` and stops it. The
winners land in a new `WARP` folder with `replace = auto`
(`business.AddWarpQuickStartNodes`).

**Diagnostics and rule counters** read the running core over gRPC
`StartedService` only — the local daemon (`daemonProxyTransport`) and remote
machines (`LxdRemoteTransport`); classic's Clash API has neither:
`GetURLViaOutbound` (reply, headers, redirects), `StartConnectionTest` (stage
tree, `core/services/connection_test_rpc.go`), `GetRules` with match counters
(`core/services/rule_stats.go`, core ≥ 1.14.4-lx.39) — the By rule tab of the
Traffic Profiler (`ui/traffic/by_rule_view.go`; `WindowDeps.RuleStats`, nil in
classic, so the tab is absent there). The local profiler opens from the Core
Status block of the Local tab, like a machine's on Remote. Stubs are vendored by
`scripts/sync_daemonpb.sh`; `internal/daemonpb/SYNC_REV` is the fork revision.
