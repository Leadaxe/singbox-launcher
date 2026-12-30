# Architecture — singbox-launcher

**🌐 Language**: English | [Русский](ARCHITECTURE.ru.md)

> Checked against the code on 2026-12-24 (state schema v10), branch `develop`.
> The document describes the layers, the dependency rules, events, the state
> model, data flow and the build, plus the Architecture Decision Records (ADRs).
> Files and line numbers are named only where a symbol is not enough to find the place.
>
> Companion documents:
> - **[ARCHITECTURE_PACKAGES.md](ARCHITECTURE_PACKAGES.md)** — package inventory, by layer.
> - **[DATA_FLOW.md](DATA_FLOW.md)** — load / save / build / preset-toggle / edit-dialog flows and the build in detail.
> - **[WIZARD_STATE.md](WIZARD_STATE.md)** — `state.json` schema v10.
> - **[TEMPLATE_REFERENCE.md](TEMPLATE_REFERENCE.md)** — `wizard_template.json` schema, presets, vars, `#if`.
> - **[Protocols.md](Protocols.md)** — protocols and link formats.
> - **[API.md](API.md)** — Debug HTTP API reference.
> - **[SECURITY_MODEL.md](SECURITY_MODEL.md)** — what runs with elevated rights and the rules for that code.
> - **[DAEMON_AND_REMOTE.md](DAEMON_AND_REMOTE.md)** — daemon engine, pairing, remote machines (user-facing view of §11).

---

## 1. Overview

`singbox-launcher` is a desktop GUI for Windows, macOS and Linux that manages a
sing-box VPN core. It is written in Go with [Fyne](https://fyne.io). The launcher
downloads and pins the core — the [`sing-box-lx`](https://github.com/Leadaxe/sing-box-lx)
fork, version `constants.RequiredCoreVersion`. On this computer a person may take
`PreviewCoreVersion` instead, the core of the next line (`core/core_choice.go`): the
choice is the line of the installed core, so a core put by hand is a choice too; the
service of this computer follows it, machines do not. The fork builds every platform,
Windows 7 (`windows/386`) included.

The launcher fetches and parses proxy subscriptions, share links, Xray JSON,
Amnezia `vpn://` profiles, WireGuard `.conf` and OpenVPN `.ovpn` text, and assembles `config.json`
from a user-edited **state** and a versioned **template**. The supported protocols
are the schemes of the contract registry:
[contract/docs/generated/index.md](../contract/docs/generated/index.md). The
**Configurator** edits sources, Directions (outbound groups), routing rules, DNS
and settings; its preview goes through the same resolvers as the final build.

At run time the launcher starts and supervises the core (restart after a crash,
sleep and wake, cleanup of phantom WinTun adapters on Windows), reads the proxy
list and delays, serves an optional Debug HTTP API and runs a Traffic Profiler.

The running core is not necessarily a child process of the launcher. The
`CoreBackend` seam has two engines: *classic* spawns `sing-box run` and talks to it
over the Clash HTTP API; *daemon* (macOS and Windows 10/11 x64 and arm64) drives
the core inside the long-lived `sing-box lxd` service over gRPC and admin REST. The
same gRPC client drives **remote machines** (router, VPS, another computer), each
with its own profile, built config, deploy, profiler and telemetry window. See §11.

---

## 2. Layer model (L0 → L7)

The codebase has **eight layers** and one rule:

> **Imports flow downward only.** A package of layer L*n* imports packages of L*n*
> or lower. Where a lower layer needs to reach up, it goes through an interface
> (`UIUpdater`, `ControllerFacade`, `PresetLite`), a callback or the EventBus.

| Layer | Name | Packages | Responsibility |
|-------|------|----------|----------------|
| **L0** | platform | `internal/constants`, `internal/debuglog`, `internal/paths`, `internal/process`, `internal/srstag`, `internal/platform`, `internal/linkscheme` | Constants and logging; the AppDir / DataDir / LogDir layout ([SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md)); the OS behind one interface: sleep and wake, device info, processes, elevation, autostart, the Windows service, native file dialogs, atomic file replacement. |
| **L1** | shared-internal | `internal/locale`, `internal/ctxutil`, `internal/daemonpb`, `internal/emojitag`, `internal/jsonfmt`, `internal/lxdclient`, `internal/outboundutil`, `internal/textnorm`, `internal/traffic`, `internal/urlredact`, `internal/urlsafe`, `internal/wizardsync`, `internal/dialogs`, `api` | Leaf helpers used by several layers: translations and `settings.json`, the mTLS client of the `lxd` daemon and its gRPC stubs, the Traffic Profiler engine, the Clash API client, URL and tag helpers, shared dialogs (the only package here with Fyne). |
| **L2** | core-domain | `core/state`, `core/stateedit`, `core/template`, `core/build`, `core/snapshot`, `core/backup`, `core/config` with `configtypes`, `registry`, `linkmap`, `nodeflow`, `subscription`, `importrules`, `parser`; `core/warp`, `core/certpin`, `core/corereject`, `core/netiface`, `core/maintenance`, `core/lxboxlink` | The domain: state schema, load, save and migration; template and presets; node parsing and emission by registry tables; the config build; LX Backup; WARP registration. **No Fyne and no `AppController`.** |
| **L3** | services + lifecycle | `core`, `core/services`, `core/nettools`, `core/aichat`, `core/uiservice`, `core/events` | The `AppController`, process supervision, the engines behind `CoreBackend`, auto-update, downloads; stateful services (files, proxy list, remote machines, rule sets); the EventBus; the UI callback container. Owns the EventBus and the DI wiring. |
| **L4** | remote control | `core/debugapi` | The inbound Debug HTTP API. Reaches the controller only through `ControllerFacade`. |
| **L5** | ui-presentation | `ui/configurator/models`, `ui/configurator/utils`, `ui/configurator/business`, `ui/configurator/treepick`, `ui/configurator/presentation` | The Configurator's model, its logic behind `UIUpdater`, and the presenter that connects them to the window. `business` never imports `presentation`. |
| **L6** | ui-views | `ui`, `ui/configurator`, `ui/configurator/tabs`, `ui/configurator/dialogs`, `ui/configurator/outbounds_configurator`, `ui/configurator/autogroupform`, `ui/configurator/tailscaledoc`, `ui/traffic`, `ui/aichat` | Fyne windows, tabs and dialogs. Main tabs: Local, Remote, Settings, Diagnostics, Help. Configurator tabs: Sources, Directions, Rules, DNS, Settings, Mixins, Final, plus Target for a machine. |
| **L7** | ui-widgets / assets | `internal/fynewidget`, `internal/nodewarn`, `ui/components`, `internal/icons`, `internal/uitheme` | Reusable widgets, node-warning texts and icons, SVG icons. A side library: L5 and L6 import it, it imports L0–L1 (`nodewarn` is the exception, V7). |

Outside the layers: the root `main` package (flags, layout, controller, event
loop), `contract` (the embedded registry shared with LxBox, read by L2 and L3), and
the tools `contract/tools/gendocs` and `tools/*`.

### Dependency diagram

```mermaid
graph TD
    L7["L7 ui-widgets / assets<br/>fynewidget · nodewarn · components · icons"]
    L6["L6 ui-views<br/>ui · configurator · tabs · dialogs · traffic"]
    L5["L5 ui-presentation<br/>presentation · business · models"]
    L4["L4 remote control<br/>core/debugapi"]
    L3["L3 services + lifecycle<br/>core · services · uiservice · events"]
    L2["L2 core-domain<br/>state · template · config · build · backup"]
    L1["L1 shared-internal<br/>locale · lxdclient · traffic · api · …"]
    L0["L0 platform<br/>constants · debuglog · paths · platform"]

    L6 --> L5
    L6 --> L4
    L6 --> L3
    L6 --> L7
    L5 --> L3
    L5 --> L2
    L5 --> L7
    L4 --> L3
    L4 --> L2
    L3 --> L2
    L3 --> L1
    L2 --> L1
    L1 --> L0

    classDef ui fill:#e8f0ff,stroke:#3366cc;
    classDef core fill:#eaffea,stroke:#339933;
    classDef base fill:#fff4e0,stroke:#cc8800;
    class L7,L6,L5 ui;
    class L4,L3,L2 core;
    class L1,L0 base;
```

> **Ways up that are part of the design:**
> - `core/debugapi` → `AppController` through `ControllerFacade`.
> - `ui/configurator/business` → the presenter through `UIUpdater`.
> - `PresetLite` lives in `core/state` so that `core/template` and `core/state` do not form a cycle.
> - L3 → L5/L6 through the EventBus, the `UIService` callbacks and hooks set by the UI (`MachineConfigRebuildFunc`).

---

## 3. Layering rules + known violations

Closed violations are not listed, their numbers are not reused.

| # | Violation | Status |
|---|-----------|--------|
| V2 | `ui/core_dashboard_tab.go` imports `ui/configurator` and its models: the dashboard opens the Configurator itself. | Open. To be narrowed to one entry point. |
| V4 | `core/state` still holds legacy `CustomRules` / `DNSOptions` next to the canonical `Rules` / `DNS`: two views of one truth. | Open, see ADR-070-2. |
| V5 | `VpnStateChanged` is delivered twice: through the EventBus and through `UIService.UpdateCoreStatusFunc`. | Open, see ADR-070-3. |
| V6 | `core` (L3) imports `core/debugapi` (L4). | By design: the controller creates the server and implements its facade. |
| V7 | `internal/nodewarn` (L7) imports `core/state` and the registry, and `ui/configurator/business` imports it. Fyne therefore gets into the build of `business`, which itself does not use it. | Open. The texts need to be split from the widgets. |
| V8 | `core`, `core/uiservice` and `core/services` (`APIService`) import Fyne: tray, windows, `fyne.Do`. | Open. New code of L3 does not add Fyne where a callback is enough. |

**Rule "the UI does not go to the network and does not write files itself"**
([constitution](../SPECS/CONSTITUTION.md), §2.5). Known debt:

| Where | What it does |
|---|---|
| Diagnostics tab, STUN check without the core | UDP to the STUN server, directly or through the system SOCKS5 |
| Get free VPN dialog | downloads `get_free.json` and writes it |
| traffic profiler start in `ui` | creates the HTTP client that polls the Clash API; the polling itself is in `internal/traffic` |
| Save of a machine's Configurator | creates the machine folder and writes its `config.json` through a temporary file and `platform.ReplaceFile` |
| core check of the Configurator draft | creates the folder of the config |
| Settings tab, TUN off on macOS | removes TUN leftovers |
| `StateStore` in `ui/configurator/business` | creates the folder of the states; the files themselves are written by `core/state` |

Saving a profiler recording into a file chosen by the user and changing settings
through `internal/locale` do not break the rule.

### 3.1 Guards

| Guard | What it holds |
|---|---|
| `TestLayersDoNotImportUpwards` (`core/build`) | `core/build`, `core/config`, `core/state` and `core/template` do not depend on `core`, `core/services`, `core/uiservice` or `ui`, directly or through other packages. The other layers have no such check. |
| `tools/paths_guard` | nothing writes into AppDir (§7a.4) |
| `tools/win7guard` | common code has no constructs newer than Go 1.20 (the Windows 7 build) |
| `tools/l10n/l10n_check`, `tools/l10n/hardcoded_check` | user-visible strings go through `internal/locale` |
| `TestRegistryCodeRefsResolve` | the registry's references to code are alive |
| `build/ui_tests.txt` | tests of packages under `/ui/` that need no window. The CI scripts skip those packages, so a test runs in CI only if it is listed here: package, then the pattern for `go test -run`. |

---

## 4. Event system

### 4.1 The EventBus (`core/events`)

A small typed **synchronous** bus ([SPEC 047](../SPECS/047-F-C-TYPED_EVENT_BUS/SPEC.md)).

- Each event is `events.Event{Kind, Payload}`; the payload type is fixed per kind (`payloads.go`).
- `Publish` runs every handler **in the calling goroutine**. A handler must be
  cheap, must not block, and goes to the UI thread through `fyne.Do`.
- A panicking handler does not affect the publisher or the other handlers.
- `Subscribe` returns an idempotent `Cancel`; subscribing is thread-safe.
- The implementation is `MemoryBus`; the one instance is `AppController.EventBus`.

A new kind is added only together with a real publisher and a subscriber.

### 4.2 Live event catalog

| Event | Published by | Subscribers |
|-------|--------------|-------------|
| **VpnStateChanged** `{Running}` | `RunningState` on a change of the running flag | auto-update (retry of failed subscriptions and rule sets, dismissal of the "updated" banner), icon of the Local tab |
| **ConfigBuilt** `{OK, Error, Warnings, DisabledNodes}` | `RebuildConfigIfDirty` for an accepted and for a rejected config; the core check of the Configurator draft, when it disabled nodes | config status and the message about nodes the core rejected on the Local tab; the group list of the Local tab |
| **StateChanged** `{Changed, Source, Target, MachineID}` | `StateService` (the "config is stale" mark), Save of the Configurator, writes of the state past the window (table below) | "Restart to apply the changes" in the block of messages of the Local tab; every open Configurator |
| **MachineAutoDeploy** `{ID, Name, Result, SHA, Note, Code}` | the machine auto-deploy sweep (§11.9) | the machine list |

`StateChanged.Source` says who wrote the state. An open Configurator of the same
target asks "Reload settings / Keep mine" for all of these except `auto-update`:

| `Source` | Written by |
|---|---|
| `debugapi` | the Debug API |
| `node-fix` | the certificate fix in the node window |
| `saved-state` | another saved state was made current |
| `profile-copy` | the settings of another machine were copied into this one |
| `app-setting` | another window: log level, Tailscale Save choice, "Switch to proxy mode", "Start without IPv6" |
| `auto-update` | the auto-deploy sweep; no question, Save carries the fresh nodes over (§5.3) |

### 4.3 UIService callbacks

`core/uiservice` also holds callback fields that the UI fills:

| Callback | Role | Direction |
|----------|------|-----------|
| `UpdateCoreStatusFunc` | Start / Stop / Restart buttons and the core status | Duplicates `VpnStateChanged` (V5); also redraws the start phase (§6.5). |
| `UpdateConfigStatusFunc` | Config status | Builds deliver it through `ConfigBuilt`; the callback is left for actions of the UI itself and for a downloaded template. |
| `UpdateParserProgressFunc` / `ShowSubsResultFunc` | Progress and result of a subscription update | Stay. |
| `RefreshAPIFunc` / `ResetAPIStateFunc` / `AutoPingAfterConnectFunc` | Proxy list: reload, reset, ping after connect | Stay. |

### 4.4 Configurator window registry ([SPEC 178](../SPECS/178-F-C-PARALLEL_TARGET_WINDOWS/SPEC.md))

`UIService` keeps the open Configurator windows in a registry keyed by target
(`TargetSpec.WizardWindowKey()`: `local` or `machine:<id>`), one window per target. `ShowConfigWizard` / `ShowConfigWizardForMachine`
focus the window of *their* target or open a new one next to the others; the window
title carries the target (`Config Wizard — Local` / `Config Wizard — <machine name>`),
and closing a window removes only its own key. Each entry carries its own
`FocusChildWindows` (View / Outbound Edit / rule dialogs belong to that Configurator).
The TUN-rights and IPv6 dialogs block "Switch to proxy mode" and "Start without IPv6"
only while `LocalWizardOpen()`. All registry access is UI-thread only.

The tailnet state root of a machine (`TargetSpec.TailscaleStateDir`) is an input of
the build, not a package global: `ParseAndPreview` copies it from the window's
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
options resolve from the machine's Settings (`generatorOptions` of the window). Template
presets are filtered by the target OS: `TemplateData.Presets` holds the launcher-OS
selection, `TemplateData.ForTarget(target)` re-selects from `AllPresets`, and the model
calls it after every `Target` change (`WizardModel.SyncTemplateToTarget`).

The traffic profiler windows (local singleton + one per machine) put the target into
the title the same way (`WindowDeps.Subject` → `FormatRecordingTitle(subject, session)`),
including while recording.

---

## 5. State model

### 5.1 Canonical v10 and the read-only legacy view

`core/state.State` holds the canonical data and a set of legacy fields.

- **Canonical fields:** `Sources[]` (a union by `kind`: server / chain / auto /
  folder / subscription, with materialized `nodes[]`), `Directions[]`, `Rules[]`
  (preset / inline / srs), `Vars`, `DNS`, `WarpAccounts` and meta. They are the only
  source of truth; every edit goes to them.
- **Save** serializes only the canonical fields (`marshalDisk`):
  `meta.version = 10`, `meta.schema.name = sources_v10`.
- **Load** (`load_router.go`) reads the schema version once and routes the file:
  v8 and newer to `parseV8`, v7 through `migrateV7DocToV8`, v2–v6 through the legacy
  parsers and migrations. Before migrating a file Load or Save keeps a copy next to
  it (`<path>.vN.bak`). The full schema is in [WIZARD_STATE.md](WIZARD_STATE.md).
- **`ParserConfig`** is a projection that Load builds once
  (`syncLegacyFromCanonical`): `Sources[i]` → `Proxies[i]`, `Directions` →
  `Outbounds`. The build reads it after re-reading the state from disk. After an
  in-memory edit of `Sources` it is stale, and editing code does not read it.
- **`CustomRules`** is derived from `Rules` on Load. Outside `core/state` it is read
  by the Configurator when it opens a state, by the cleanup of unused rule-set files
  and by the start-up log.
- **Schema gate** (`schema_gate.go`) reads the schema major without Load. The Debug
  API refuses to copy or patch a state newer than `SchemaMajor`
  (`SchemaMismatchError`).

### 5.2 Remaining legacy fields (ADR-070-2)

The write path has one shape; two views are left only in memory: `ParserConfig`,
`CustomRules`, `DNSOptions`, `SelectableRuleStates`, `RulesLibraryMerged` (V4). The
goal is that readers compute these views themselves, and the conversion from legacy
fields stays only as a migration step for v2–v5 files. Deferred: it needs a check of
opening and saving on the Rules, DNS and Sources tabs.

### 5.3 One writer of `state.json`

Every write of a state file — this computer's, a machine's, a named saved state —
goes through `core/state` under a lock of that path:

| Entry | For what |
|---|---|
| `Update` / `UpdateOrCreate` | read → mutate → write in one lock. Debug API, subscription results, core verdicts, settings changed outside the Configurator |
| `SaveOver` | Save of the Configurator |
| `Save`, `WriteFile`, `RemoveFile` | a whole write, a byte copy, removal |

`Load` takes the lock only when it has to write a migrated file.

**Lock order** (recorded in `core/state/update.go`): the build gate (`rebuildGate`)
→ the subscription download queue (`subscriptionFetchMu`) → the file lock. Under the
file lock only the settings lock may be taken. A mutator does not go to the
network, does not wait for a person, does not call Load, Save or Update of the same
file, a config build or engine methods. The state is not written under `CmdMutex`.

**Results are merged, not written over.** A download works on a snapshot without the
lock; its answer is merged into the current record by source ID
(`MergeSubscriptionNodes`), so nodes switched off meanwhile stay off. If the
source is gone, is switched off or has another address, the answer is dropped.

**Save of a window opened earlier.** `SaveOver` compares three versions of a source:
as the window read it (`SourcesBase`), as it is in the window, and as it is in the
file. Fresh nodes, statuses and core verdicts come from the file, the user's edits
from the window. After "Keep mine" on a switched state or a copied profile there is
no base, and the window is written as is.

Named states are copied, switched and saved by `core/saved_states.go`; the Debug API does it for a machine too (`core/debugapi/saved_states_endpoints.go`), the list and the reserved names are in `core/state/saved.go`.

### 5.4 `settings.json`

`locale.UpdateSettings` is the only way to change it: read, mutate and write under
one lock; nothing is written when nothing changed. `locale.LoadSettings` returns a
snapshot. A mutator does not call other settings functions: they take the same lock.

- A file that does not parse is renamed to `settings.json.bad`, and the program
  starts from defaults. This happens at start (`ResetDamagedSettings`), and the user
  sees a notice about it.
- A file that cannot be read (locked, no rights) is left alone, and the write returns
  an error: its content is probably intact. The window shows the error and puts the
  control back (`ui/settings_save.go`).

Both files, and every other file that somebody may be reading, are replaced through
`platform.ReplaceFile`: on Windows it repeats the rename while the file is busy.

### 5.5 Node addresses and copies

| Need | Function |
|---|---|
| node by its record address (`NodeLink`) | `state.FindNodeByLink` |
| node by the tag the running core uses | `findNodeByFinalTag` in `core`: runs the same emission as the build, because `X #2` may be a node's own name or a suffix |
| change links after a rename, move or delete | `state.EditNodeLinks` — the one walk over `detour`, `handshake_detour`, chain positions, group members and defaults |
| who refers to a root name | `state.RootNameRefs`; the window model has its own walk, `editRootNameRefs`. A new kind of reference is added to both |
| the final tags of all nodes | `config.EmitSources` — the only place that hands them out: Directions, folds, then nodes with one counter. The build, the node pool and the source lists call it; `config.FinalNodeTags` gives the list |
| a free name | `state.FreeName` |
| a copy of a record | `Node.Clone`, `Source.Clone`, `importrules.Rule.Clone`; `TestCloneSharesNothing` fails when a new field is forgotten |

---

## 6. Data flow

Two flows: **ingest** (subscription → nodes → state → config) and **edit**
(Configurator → state → config). Both end in one writer of the config. Diagrams are
in [DATA_FLOW.md](DATA_FLOW.md).

### 6.0 Node flow: three stages from text to body ([SPEC 131](../SPECS/131-F-C-UNIFIED_NODE_PIPELINE/SPEC.md))

Whatever a node arrives as — a share link, a hand-written JSON object, a
subscription body, a WireGuard `.conf`, an OpenVPN `.ovpn`, a backup entry or a form edit — its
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
  ⚠ is raised. A body whose protocol has a `successor` in the registry is written
  in the new form (`nodeflow.PromoteNodes`, WARP MASQUE on core 1.15). The node-level gate is a different class: it drops the whole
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
`order` is the emission slot of the pass-through keys (alphabetical). The **`form` attribute**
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

1. **Download.** A button or auto-update calls
   `ConfigService.UpdateConfigFromSubscriptions`; each subscription goes through
   `fetchSubscriptionSource` (HTTP with the user agent and HWID headers, 10 MB at
   most). Downloads run one at a time; the state file is not locked meanwhile.
2. **Parsing.** `subscription.ParseSubscriptionBody` is the only body parser.
   `ClassifySubscriptionBody` picks a branch: a list of links (each line goes to
   the registry engine, §6.0), an Xray JSON array, sing-box JSON
   ([SPEC 094](../SPECS/094-F-C-SUBSCRIPTION_PARSER_PARITY/SPEC.md)), or one
   `.ovpn` / `.conf` file. In sing-box JSON `outbounds` and
   `endpoints` are one list, service types are skipped, `detour` chains are resolved
   up to 8 hops with a cycle check, and the other config sections are not imported.
   An imported `selector` / `urltest` becomes a node with scheme `group`: it does
   not appear among Directions, rules do not reference it, its members are not
   edited.
3. **Filter and dedup.** The skip filter runs, then nodes with the same content are
   collapsed — before tags are given out, otherwise a duplicate would get `-2`. The key is
   `config.LegacyNodeIdentityHash`, passed into the parser as a hook to avoid an
   import cycle. It serves only this; a node's identity is its tag. The prefix and
   suffix of a subscription are applied later, at emission.
4. **Import rules** ([SPEC 213](../SPECS/213-F-N-SUBSCRIPTION_IMPORT_RULES/SPEC.md)).
   `config.ApplyImportRules` changes fields, renames, switches nodes on and off. A
   changed body passes the registry rules again; a new name goes to `Node.RuleTag`,
   the raw tag stays the identity.
5. **State write.** The answer is merged into the state (§5.3). A failed download or
   an unreadable answer leaves the nodes as they were. A "device not supported"
   answer without real nodes keeps the previous headers too and writes the reason
   to the status. The subscription body is not stored: the nodes are the cache.
6. **Result.** Counts are of subscriptions, not of all sources. No subscription
   updated — `SubscriptionsNotRefreshedError`; updated but the config was not built —
   `ConfigNotRebuiltError`. The Debug API returns both as `500`.
7. **Build.** `RebuildConfigIfDirty` (§6.3) emits outbounds from `nodes[]` without
   network and without parsing. Only when no enabled subscription has nodes does it
   run an update first.
8. **Start.** `ProcessService.Start` rebuilds the config when needed and starts the
   core (§6.5).

### 6.2 UI edit → state → rebuild

Save collects the state from the model on the UI thread, writes it in the background
through `state.SaveOver`, returns what was written to the model, publishes
`StateChanged` and starts `RebuildConfigIfDirty`. For a machine it writes the
machine's `config.json` instead (§11.4).

**The model belongs to the UI thread.** Only it reads and changes `WizardModel`.
Background work takes a copy through `WizardPresenter.InUI`, computes on the copy
and applies the result through `InUI` again:

| Work | Input |
|---|---|
| node pool | `SnapshotNodePool` |
| build for Final and for a machine | `SnapshotForBuild`, on top of `WizardModel.Snapshot` |
| Save | `prepareSave` / `finishSave`; an edit made during the write stays in the window and leaves it unsaved |

`InUI` waits, so calling it from the UI thread is a deadlock. Without a window
(`configurator.RebuildMachineConfig`) the function runs in place.
`TestBackgroundWorkLeavesModelToItsThread` keeps the rule under the race detector.

**`WizardPresenter.SourcesChanged`** is the one chain after any edit of sources or
Directions: unsaved mark, revision, new parse, node pool, counters, rule targets,
lists. New code calls it instead of repeating the steps.

**Child windows.** `WizardPresenter.RaiseChildWindow` brings a child window (source,
Direction, rule, DNS record, Add server, WARP) forward. The overlay, the close
button, Save and Save As all call it: the Configurator does not close while a child
window is open. A source window finds its row by the source ID on every access
(`sourceRowRef`), not by the row number at opening.

**Shared widgets.** `fynewidget.PickNative` runs a system file dialog without
blocking the UI thread and does not open a second one. `fynewidget.NewThrottled`
merges frequent signals into a call no more often than the given pause and never
runs the function in parallel with itself.

### 6.2.1 config.json → node details in the UI ([SPEC 095](../SPECS/095-F-C-NODE_SUBTITLE_AND_INFO/SPEC.md))

The Clash API gives a name, a type, a delay and traffic. Everything else in the
server list — subtitle (`vless·tcp·Reality+Vision`), group mode icon (fastest,
balancer, hold, failover) and the Info window — comes from the built
`config.json` through `business.LoadConfigNodes` → `ConfigNodes.Lookup(tag)`. A tag
missing there is not an error: the core may still run the previous config.

The node list of a source needs the same details before any config exists, so it
reads them from `ParsedNode` (`preview_node_subtitle.go`, `preview_node_info.go`).

### 6.3 One writer of `config.json` (ADR-070-4)

> **The local `config.json` is written by one function: `AppController.RebuildConfigIfDirty`.**
> `Start`, Update and Save call it; without the "stale" marks and without force it
> builds only when `config.json` is missing, the template has just been downloaded or
> the nodes had to be loaded first. The file always holds a config that the core accepted.

**Builds run one at a time** (`rebuildGate`). The gate is not taken on the UI
thread: a build waits for the network and the core. If the running build waits for
a person's answer, the others get `ErrRebuildAwaitingAnswer` instead of standing in
line. A build made for a start is abandoned when the start is cancelled.

**Candidate → check → replace.** The JSON goes to its own file
`config.json.candidate-*` (an unfinished one older than an hour is removed), the core
runs `check` on it, and only an accepted candidate is renamed to `config.json`.

**The core rejected a node** ([SPEC 132](../SPECS/132-F-N-CORE_REJECTED_NODE_AUTO_DISABLE/SPEC.md)). The core refuses
the whole config over one bad node, so there is a loop (`coreRejectLoop`):

1. `core/corereject` finds the node in the core's text: by tag, or by position for a decode error (four forms, PARSING_PRINCIPLES §9.1).
   A server on a later hop of a chain is rewritten by the chain before the core creates it, so the core is asked once more about the
   config without that chain: accepted — the chain is to blame, not the server (`rebuild_chain_blame.go`);
2. the node is switched off with the reason, the config is rebuilt and checked again;
3. after 10 nodes the user is asked whether to continue; an entry without a person
   goes on silently up to 200;
4. a repeated tag, an error not about a node, or "stop" ends the loop.

A node may pass `check` and still stop the core at start: the AmneziaWG lines I1–I5
are read only there. The build leaves out a line the target core cannot read
(`line_tags` of the registry, `nodeflow/line_tags.go`) and keeps the node. If the core
names a node when the start fails, the message names it too (`corereject.ParseStart`);
such a node is not switched off, since the cause may be the machine.

Switched-off nodes are written to the state by address, into the current file; a
node whose body has changed meanwhile is not touched. They go to the main window as
a notice and stay off after a stop too.

**Any `POST` or `PATCH` of the Debug API that writes the settings of this computer** goes through the same loop before it is saved (`edit_check.go`): the config is
built in memory from the state with the edit, and an edit that the core rejects while it accepted the previous state gets `422`.
The check stands in the access to the state (`debugapi/state_core_check.go`), so a new command gets it by itself; the exceptions are a list with reasons there. It runs without the lock of the state file; what was checked is written only if the file is still the same. The build after
the save takes the answers of the core from the check. Of the servers added or switched on together only the wrong ones are left out.

**Rejected config.** The previous `config.json` stays, the "stale" mark stays, the
caller gets `*ConfigRejectedError`. Start goes on with the previous config;
"Switch to proxy mode", "Start without IPv6" and a log level change stop. The same
error comes when the build itself stops over Default direction (§7).

The stale mark is removed only if the state was not changed since the build began
(`ClearConfigStaleSince`).

**After a launcher restart.** The mark lives in memory. On disk `settings.json` keeps
`config_state_print`, the fingerprint of the settings `config.json` was built from
(`state.SettingsPrint`; the results of subscription loads are not part of it). Every
build compares it with the current state before it decides that there is nothing to do,
and `restoreConfigStale` compares it at launch, so **Restart** lights up at once. A
missing record means one more build. A reason that is not in the settings (a new
template, a rule set that has appeared) clears the record (`markConfigOutdated`).
"Refresh the subscriptions" (`CacheStale`) is not restored: they have a schedule of
their own. A machine keeps the same record in `built` of its registry entry.

### 6.4 One build, two sources of inputs

The config has one build and two sources: `RebuildConfigIfDirty` works from the state
file, the Configurator (Final and a machine's config) from a snapshot of its model.
Each source only fills in `build.Inputs` (`core.stateBuildInputs`,
`business.modelBuildInputs`). What follows from the inputs is computed in
`Inputs.Context`; `core.BuildConfigReported` runs the build and writes everything that
was lost — nodes, rules, detours, settings of the template — to the build report. A
new derived value goes to `Inputs.Context`, a new kind of loss to
`FeedBuildReportFromBuild`; neither is written in a source.

The last step of `build.BuildConfig` is the user's edits, mixins (`core/mixin`,
[MIXINS.md](MIXINS.md)): they see the finished config, and nothing sanitizes what they
put in. A mixin that cannot be applied stops the build (`mixin.Error`). A node changed
by a mixin is not switched off when the core rejects it (`WithoutMixinChanged`).

`TestBothBuildPathsAgree` builds one state from both sources and compares the config
and the report. It is the guard for any change of either source.

The report is kept per attempt (`config.StartBuildReport`, `BuildReportOf`): a
foreign build started meanwhile does not erase the losses of this one. It is
"ready" only after the core accepted the config. The last attempt of every owner is
kept too — this computer and each machine (`StartBuildReportFor`, `BuildReportFor`):
the chain banner and `/assistant/overview` read their own.

### 6.5 Core start, stop and version

**Start, Stop and Restart run in the background.** `AppController.StartPhase` tells
whether a start is being prepared, for both engines; the dashboard and the tray draw
"Starting…" from it. A second start during the first is dropped. Stop, an engine
change, a data move and exit cancel a start that is still being prepared.
`CmdMutex` is held only while the process is started and its state recorded, not
during the build or the password prompt — otherwise exit would wait for the
password.

**A failed start is not repeated.** The core left within 15 seconds or with a FATAL
line: the user sees the reason from the core log (`core/core_start_failure.go`).
On Windows a refused IPv6 address gets its own dialog with "Start without IPv6"
(`core/ipv6_unavailable.go`). A core that fell while working is restarted once;
the decision is in `core/crash_handler.go`, one for the ordinary and the privileged
start.

**Facts about the core.** Version, build tags and `chain` support come from one run
of `sing-box version` (`core/core_binary_info.go`), cached by path, time and size of
the file. The UI thread does not wait: a new file is asked in the background and
the window is redrawn on the answer. A failure is remembered too and rechecked in
the background, not more often than once a minute.

**Core download.** The archive is compared with `SHA256SUMS` of its release: a
mismatch cancels the installation, an unavailable list of checksums only goes to the
log. The new file is put next to the old one, then they change places; if that
fails, the old one returns. The same check is used for a machine's core.

**Marks and the watchdog.** `CheckVersionMarks` notices that the launcher or the
core changed and calls the hooks of `core/maintenance` (they only write to the log
now). `StartUIWatchdog` writes all goroutines to `ui-freeze-*.txt` when the UI thread
does not answer for 30 seconds.

### 6.6 Auto-update

One hourly loop (`core/auto_update.go`), first run 30 seconds after the start:
subscriptions of this computer, then rule sets (§11.11), then machines (§11.9). What
to download and when is decided there; `autoUpdater` holds only the memory of
pending retries, pauses between VPN events and the "updated" banner.

- A subscription is due when its period has passed or its last download failed.
- The first failure in a row gets one retry after 15 seconds; the next attempt is on
  the hourly round or on a VPN state change.
- A manual update cancels pending retries. With auto-update off in Settings a manual
  update does not turn it on.

### 6.7 LX Backup

`core/backup` exports and imports settings in the format shared with LxBox
(`contract/docs/BACKUP.md`). Import is a **merge by identity**, not a replacement:
what the file does not have stays. A subscription is matched by its address, a
server by its body, a chain and a Direction by tag. Only the list of rules is
replaced whole. The package does not know about the UI: the Configurator and the
Debug API call the same functions.

---

## 7. Build / config pipeline

The build is a **pure pipeline** (ADR-070-5). Network, files and messages are in
`core`; `build.BuildConfig` is a function of an explicit `BuildContext`.

```
state (materialized nodes[])  +  template
            │
            ▼
build.Inputs (from the state file or the window model, §6.4)
            ▼
Inputs.Context → BuildContext{Template, Vars, Cache, DNS, Route, Preset}
            ▼
build.BuildConfig  (pure)
            ├─► sanitizeOutboundGraph   one walk over all edges between outbounds
            ├─► outbounds / endpoints
            ├─► dns    → ResolveDNS
            └─► route  → ResolveRouteTagged
            ▼
candidate → core check → config.json   (§6.3)
```

Properties that every change must keep:

- **One resolved view for the UI and the build.** `ResolveDNS`, `ResolveRouteTagged`
  and the outbound resolver serve both the preview and the emission.
- **One graph sanitizer.** A dangling link, a loop through different kinds of edges,
  an emptied group or a broken chain costs one element and a warning, not the whole
  config. A new kind of edge is added to this walk, not checked separately.
- **`detour` never disappears silently.** An unavailable target is a warning in the
  report; a node never starts dialling directly without it.
- **Default direction never falls to direct by itself.** An unusable `route.final` goes
  to the template's main Direction (`reject` / `drop` / `block` — to `block-out`,
  `direct` — to `direct-out`); if that is unusable too, the build stops with
  `RouteFinalUnavailableError`. The mark in the Configurator uses the same code
  (`build.CollectRuleTargets`).
- **One template walker.** Every `@var` and `#if` goes through
  `template.SubstituteVarsInJSONCanonWarnings`.
- **The config is built for the target core.** Keys, group modes and rules that the
  core of the target does not know are dropped or rewritten, once at build time and
  once more before sending to a daemon.

The details — DNS catalog, node loops of presets, version gates, record fields, large
subscriptions — are in [DATA_FLOW.md](DATA_FLOW.md), §3.

---

## 7a. Data directory layout ([SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md))

Paths come from three roles, computed once at start and passed by value — never a
package global and never derived again. The program folder may be read-only (NixOS,
Flatpak, `/opt`) or replaced as a whole (a macOS `.app`), so user data does not live
there unless the installation is portable:

| Role | Type | Rights | Holds |
|---|---|---|---|
| **AppDir** | `paths.AppDir` | read-only | the executable, the shipped template + locales (`bin/wizard_template.json`, `bin/wizard_template.version`, `bin/locale/`), the shipped core + companions if bundled, `mesa3d/`, the `portable.txt` marker |
| **DataDir** | `paths.DataDir` | read-write | all state and caches, in the pre-existing internal `bin/…` layout (state, snapshots, remote-machine profiles, `config.json`, downloaded template/locales/core, `.srs`, subscriptions, `settings.json`, `gl-state.json`, `wintun.dll`, `tailscale/`, `daemon/`, `remote-daemons/`, `ai_chat/`) |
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
    MarkerIgnored   bool     // portable.txt present, AppDir not user-writable
}

func Resolve(exe string, env func(string) string, goos string, probe func(dir string) bool) (Layout, error)
func AppDirUserWritable(app string, env func(string) string, goos string, probe func(string) bool) bool
func ParseHandoff(value, exe string) (Layout, int, error) // -handoff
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
   decide, on every OS.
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
  time the stamp is read. `template.ReadTemplateMarker` reads
  the marker from AppDir only.
- **Core.** `internal/platform.ResolveSingboxExecPath` walks
  `SINGBOX_LAUNCHER_CORE` (explicit override) → `<DataDir>/bin/sing-box` →
  `<AppDir>/bin/sing-box` → `PATH`, in that order, **on every platform** — DataDir
  always wins over a newer shipped core, because that is where hand-placed dev
  builds live. When two are found, the loser is logged as `shadowed`. `PATH` comes
  last: the launcher needs the `sing-box-lx` fork, and a packaged `sing-box` is
  almost never that build.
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
  takes effect only in the new one. Off Windows the child is detached with `Setsid`.
  The switch and “Remove all data…” refuse while the core runs or a start is being
  prepared (`CoreRunningOrStarting`).
- **`config_data_root` stamp**: `settings.json` records the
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
  value is removed when it points to this executable; so is the system entry for
  `lxbox://` links, on every platform. On Windows network cleanup
  (adapters, NLA, firewall rules) is skipped without rights with a hint (§11.7).
- **Guard.** `tools/paths_guard` scans the code for calls of writing functions with an
  AppDir path and fails CI on a find; the Mesa functions are the only exception. The
  compiler catches the plain mismatch: `AppDir` and `DataDir` are different types.

### 7a.5 User-facing surface

Settings → Storage (`ui/settings_storage.go`) shows Mode / Program (AppDir) / Data
(DataDir) / Logs (LogDir) / Core (path, version, source) / Template (level,
marker version) with per-row **Open** buttons and a **Copy paths** button (same
pattern as “Copy API info”). The same block is the first line of every log, is
served as `GET /debug/paths` (`core/debugapi`), and is printed by the `-paths`
flag before GUI init (the only way to see paths on a machine where the window
cannot come up — headless CI, NixOS without GL).

The full design with rejected alternatives — [SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md).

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

One line per package, grouped by layers L0–L7:
➡ **[ARCHITECTURE_PACKAGES.md](ARCHITECTURE_PACKAGES.md)**. What a file is for is
said in its first comment.

---

## 9. Architecture Decision Records (ADRs)

The seven ADRs adopted by [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md). Statuses: **Implemented** ·
**Partially implemented** · **Deferred** · **Withdrawn**.

### ADR-070-1 — Eight-layer package model with strict downward dependencies
- **Decision:** layers L0–L7 (§2); imports go down only; up — through interfaces or
  callbacks; CI checks the import graph.
- **Rationale:** violations become visible and do not come back when large files are split.
- **Status:** **Partially implemented.** The domain core is held by
  `TestLayersDoNotImportUpwards`; there is no check for the upper layers. Open
  violations are in §3.

### ADR-070-2 — Canonical state is the single source of truth; legacy views are derived projections
- **Decision:** `State` stores only `Sources` / `Directions` / `Rules` / `DNS`; the
  legacy views are computed by their readers; the adapter stays only for reading
  v2–v5 files.
- **Rationale:** two copies diverge when the state is edited outside the UI.
- **Status:** **Deferred.** The write path is canonical, the legacy fields are still
  in memory (§5.2).

### ADR-070-3 — Typed EventBus is the single mechanism for cross-layer state-change notifications
- **Decision:** `VpnStateChanged`, `ConfigBuilt` and `StateChanged` are delivered only
  by the EventBus; `UpdateCoreStatusFunc` and `UpdateConfigStatusFunc` are removed;
  kinds without a publisher or a subscriber are not kept.
- **Rationale:** double wiring of one signal causes errors.
- **Status:** **Partially implemented.** All kinds have publishers and subscribers;
  builds report only through `ConfigBuilt`. Left: `UpdateCoreStatusFunc` next to
  `VpnStateChanged` (V5) and `UpdateConfigStatusFunc` for actions of the UI (§4.3).

### ADR-070-4 — config.json has exactly one writer (`RebuildConfigIfDirty`)
- **Decision:** the local `config.json` is written only by `RebuildConfigIfDirty`;
  Start, Update and Save call it.
- **Rationale:** the core does not start with an old config unnoticed.
- **Status:** **Implemented**, and extended: only a config accepted by the core gets
  into the file, builds go one at a time (§6.3).

### ADR-070-5 — Pure resolver pipeline (state → BuildContext → BuildConfig)
- **Decision:** `BuildConfig` and the resolvers are pure functions of `BuildContext`.
- **Rationale:** a pure build can be checked by tests without a window and network.
- **Status:** **Implemented.** The second half of the decision — a `JSONBuilder` for
  outbound JSON — is **withdrawn**: a node's body is written by the emitter from the
  registry tables (`nodeflow.Emit`), so there is nothing left to build by hand.

### ADR-070-6 — Bidirectional protocol logic is single-sourced via spec builders
- **Decision:** common `TransportSpec` / `TLSSpec` builders for links and Xray JSON, one
  file per protocol.
- **Rationale:** the parser, the encoder and the two inputs diverge when the schema changes.
- **Status:** **Withdrawn**, replaced by [SPEC 133](../SPECS/133-F-C-REGISTRY_DRIVEN_LINK_MAPPER/SPEC.md): both inputs and both
  directions read one registry table through `core/config/linkmap`; there are no
  per-protocol files.

### ADR-070-7 — Single AppController construction path with focused sub-managers
- **Decision:** `NewAppController` is the only constructor; process and cache state
  move into separate managers with their own locks.
- **Rationale:** the controller holds too many unrelated fields and locks.
- **Status:** **Partially implemented.** There is one constructor. Taken out of the
  controller: the decision after a crash, the facts about the core binary, the
  auto-update memory, the build gate. Process fields and `CmdMutex` are still in it.

---

## 10. Deferred work

Current code inspection and its tasks — [SPEC 221](../SPECS/221-Q-O-CODE_INSPECTION_2026_12/SPEC.md).

| Work | ADR | Why deferred |
|------|-----|--------------|
| Move process fields and `CmdMutex` out of `AppController` | 070-7 | Risk of deadlocks and races between Start, Stop, Update and exit; needs a live check of connect, disconnect and restart. |
| Remove the legacy fields of `State` | 070-2 | Every reader of the legacy view has to be moved and checked on real v2–v10 files. |
| Retire `UpdateCoreStatusFunc` and `UpdateConfigStatusFunc` | 070-3 | The order and timing of redraws have to be observed live. |
| One build function for both build paths (§6.4) | 070-5 | The two paths differ in input: the state file and the window model. `TestBothBuildPathsAgree` holds them together until then. |
| Split `internal/nodewarn` into texts and widgets (V7) | 070-1 | Low priority: does not change behaviour. |
| Import-graph check for L3–L7 | 070-1 | First V2, V6 and V7 have to be resolved or listed as exceptions. |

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
| `DaemonBackend` | daemon — core inside the `sing-box lxd` system service | gRPC (`daemon.StartedService`) + admin REST | macOS; Windows 10/11 x64 and arm64 |

Classic is the default. The daemon engine is compiled for the *daemon platforms*
(`//go:build darwin || (windows && !386)`, [SPEC 141](../SPECS/141-F-C-DAEMON_MODE_WINDOWS/SPEC.md)); per-OS parts are
in `*_darwin.go` and `*_windows.go`. Linux and Windows 7 get stubs. The gRPC client and
the remote-machine code have no build tags. The protobuf stubs are taken from the
fork by `scripts/sync_daemonpb.sh`.

| | macOS | Windows |
|---|---|---|
| Service manager | launchd, a plist | SCM |
| How commands run | the user runs a ready command in Terminal; the launcher does not run sudo | the launcher runs them through `platform.RunElevated` (UAC prompt) and waits for the exit code |
| Pairing after installation | by an invite | automatic, by the invite file the service writes |
| Core of the service | a root-owned copy in `/Library/PrivilegedHelperTools` | a protected copy in Program Files, `sing-box-lxd` folder |
| System proxy | set by the core | set and cleared by the launcher (`core/daemon_sysproxy_windows.go`): the service runs as SYSTEM and has no access to the user's settings |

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
selected remote machine), never from a global "backend mode" flag: with a global
override a connection to a machine would drag the Local tab along. Resolvers ask for
the transport of their scope, and the gRPC gate looks at the remote override, not at
the backend mode.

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
  transport, then the own Clash API.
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

Config generation does not assume that the core runs where the launcher does:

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
its `state.json`, built `config.json` and `srs/`. Save of a machine's Configurator
builds that file from what was written to the state, checks it with the core and replaces it
atomically. A config the core rejected is written too, with an error in the window:
the machine's core may be newer than the one that checked. Rule sets missing on disk
are downloaded before the build. Other commands of a person (Save choice, a certificate
fix, the Debug API) build through `core.RebuildMachineConfig`; the auto-deploy sweep
calls the hook `MachineConfigRebuildFunc` itself, because it needs every rejection.

**Registry of machines** (`services.RemoteRegistry`, `remote-daemons.json`). Every
window and every background job creates its own instance; they share one lock per
file, and nobody goes to the network under it. Pairing talks to the machine without
the lock and re-reads the list before writing. Re-pairing creates the new key pair in
a separate folder and swaps the folders only after the daemon accepted it; if the
record cannot be written, the previous folder returns. Work interrupted by a
killed process is finished at the first use of the registry (`recoverIdentityDirs`).

Selecting a machine and choosing what to build for are the **same** selection:
"Configure" on a machine's row roots the wizard on that machine's profile, and
Deploy on the same row ships that machine's own config — the mismatch is
impossible by construction rather than caught by validation.

### 11.5 Per-machine observability ([SPEC 099](../SPECS/099-F-C-REMOTE_TRAFFIC_PROFILER/SPEC.md))

The local `TrafficProfiler` is a singleton (`GetInstance`); a machine's profiler is
a **separate instance** with its own window, streams and ring buffer, so two machines
can be watched side by side. Instances die with their channel (on Disconnect and on machine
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
virtualization). Proxy-only never elevates. With TUN on, the launcher asks for
administrator rights itself.

- **At start** — `AppController.ElevateAtStartForTun`, called from `main` before the
  window and the tray: Windows x64 or arm64, no rights, classic engine, TUN in the
  built config, and the setting `elevate_on_start_for_tun` is on (the default;
  Settings → Connection). A refused UAC prompt means an ordinary start without
  rights.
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
  `-tray` and a previous `-handoff`) plus `-start` and `-handoff`, and `-link` last
  when the launcher elevates itself at its own start. A cancelled UAC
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
- **`lxbox://` links** ([SPEC 220](../SPECS/220-F-N-RULE_LINKS/SPEC.md)) —
  `internal/linkscheme`, `core/link_handler.go`: the checkbox in Settings → Connection
  shows whom the system opens and keeps no value of its own. The installer writes
  `HKLM\Software\Classes\lxbox`, the checkbox `HKCU` or, on Linux, a `.desktop` file; at
  start the launcher writes nothing. Removing the HKLM entry runs the system
  `reg.exe` through UAC. The link goes to the running launcher through a pipe
  (Windows) or a socket (Linux) open to the same user only; the pipe has the
  medium integrity label, so an ordinary click reaches an elevated launcher. Only
  text passes, up to 1 MB, and it only opens the confirmation dialog.
  The system starts `-link "<link>"` with text from outside: when `-link` comes first,
  every argument after the link is dropped before the flags are parsed.
- The elevated window title ends with `(Administrator)`.
- **An elevated classic core is a protected copy** (`core/classic_privileged_windows.go`):
  the same file in Program Files that the service runs, whatever the config. The copy
  must exist, be protected from ordinary users and match the launcher's core by
  sha256; otherwise the launcher shows a command dialog. The core writes to
  `classic.log` in a protected folder. "Run anyway" starts the launcher's own core
  until the program is closed, after a warning about the risk.

### 11.8 The Service window — one runbook for local and remote ([SPEC 161](../SPECS/161-F-C-MACHINE_SERVICE_WINDOW/SPEC.md))

The window that keeps a daemon running (user view: DAEMON_AND_REMOTE §2.3 and §4.6)
is split so that everything a table can check lives in `core`, untagged and without
Fyne, and the UI only lays out ready steps. Local and remote differ by **source**, not
by window.

| Layer | File | What it holds |
|---|---|---|
| core, untagged | `core/core_build.go` | fork build versions: `parseCoreBuild`/`compareCoreBuilds` (no build tag: remote machines are served from every platform), `CompareCoreVersion(running, required)` (`Unknown` never warns), `CoreBuildShort`, `CoreVersionPairLabels` |
| core, untagged | `core/service_recipes.go` | `ServicePlatform`/`ServiceInit` (`procd`/`systemd`/`launchd`/`scm`), default paths, `MergeServicePaths` (passport over defaults, `Default` flag per path), `BuildServiceRecipes` → `ServiceStep{ID, Command, RunsLocally, ForCmd, NeedsRoot, UsesDefault, Interactive, Placeholder}` (`ServiceRecipeInput.LocalGOOS` = "windows" → the upload step for cmd.exe, `ForCmd`), `WrapSSH`/`PosixQuote`, `ClassifyDaemonReachError` (the substrings also drive `diagnoseReachError`) |
| core, untagged | `core/services/ssh_target.go` | `SSHTarget`, `ParseSSHTarget`, `DefaultSSHTarget(addr)` — here because the registry's `SetSSH` validates and `core/services` cannot import `core` |
| core, untagged | `core/core_download_target.go` | `DownloadCoreForTarget` — the core for the **machine's** GOOS/GOARCH into `~/Downloads`, checked against the release's `SHA256SUMS`, a `.sha256` sidecar as the "already downloaded" mark; never touches the launcher's own core |
| core data | `core/services/lxd_remote_registry.go`, `lxd_remote_health.go` | `RemoteDaemon.SSH/InitSystem/CoreWarnAck/Passport` (`omitempty`, no migration; the registry is in neither LX Backup nor the contract); `SetPassport` writes the file only on change or every 10 min; `RemoteHealth` carries the full passport |
| core, daemon platforms | `core/daemon_manager*.go` | `DaemonUIStatus.ReachErr/Passport/PassportCached` with an in-memory passport cache; `DaemonServicePaths()` (exact launchd/SCM paths), `DaemonRestartCommand`/`DaemonRestartService`, `DaemonClientListCommand`/`DaemonClientRemoveCommand` |
| ui, untagged | `ui/service_model.go`, `service_window.go`, `service_tabs.go`, `service_commands.go`, `service_step_row.go`, `service_guides.go` | the `serviceSource` interface and snapshot, the diagnosis (section glyphs and the section opened first — the same function feeds the machine row's ⚙ dot), the window/embeddable view, the Troubleshooting sections, the step row (⧉ copies the bare command, ▶ wraps it in ssh), guide links by locale |
| ui, untagged | `ui/service_source_remote.go`, `service_core_download.go`, `machine_core_log_window.go` | the "machine" source: reads the panel's heartbeat cache on a 1 s ticker, never the network; step 1 of the Core section; the machine's live core log (`SubscribeLogLines`) |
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

The hourly loop (§6.6) can also refresh the subscriptions of a machine and deliver
the result, through the same build and the same delivery as the buttons:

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
- **Rejected build.** If the core rejects the config built by the sweep, the previous
  file of the machine is put back, and nothing is sent. A rule set that appeared
  after the last build and is not in the config is also a reason to rebuild.
- **Journal and signals.** Every consideration writes `LastAutoDeploy`
  (`{at, result, sha?, note?}`) into the registry entry; the ⓘ window shows
  it. Rules the build left out because of their target go to
  `RemoteDaemon.LeftOut` with the sha256 of the built config; every build of a
  machine's config writes it, and ⓘ shows it while the file is the same. `applied` / `failed` / `build_failed` / `unreachable` publish
  `events.MachineAutoDeploy`; the machine panel turns it into a system
  notification (no dialog — nobody is watching) and reloads the row, and the
  Remote tab's node list when the active machine was redeployed. A state-file
  rewrite also publishes `StateChanged{Source: auto-update, MachineID}`; an open
  Configurator does not ask about it: its Save carries the fresh nodes over
  (`state.SaveOver`).
- **Manual run:** `POST /remote/machines/{id}/auto-deploy/run[?force_refresh=1]`
  performs one consideration now and returns the outcome.
- **Debug API rebuild** (issue #152): `POST /remote/machines/{id}/config/rebuild[?deploy=1]`
  calls `core.RebuildMachineConfig` unconditionally — the Save step for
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
  `RebuildMachineConfig` + `RemoteRegistry.Deploy`.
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
  `CallbackURLPrefixes` all point to loopback (FortiGate),
  `core.StartSSOCallbackListener` (`core/openconnect_sso_callback.go`) binds a
  temporary listener on `127.0.0.1:<port>` for the lifetime of the dialog;
  the port comes from the prefix, else `DefaultSSOCallbackPort` (8020, as
  FortiClient), and no node key is involved. The redirect URL it catches goes
  back as `VPNBrowserResult.FinalURL`. For a remote machine the browser and the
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
transport (`diagTransport`). Candidates (15 per transport) are checked one by
one with a short-lived user core: `ProbeWARPCandidate` writes a config with only
the candidate node, `direct` and a Clash API on loopback, runs
`sing-box -c … -D … run` (global flags before the subcommand, so the macOS
`pgrep -f` detector does not see it; on Windows/Linux the probe PID is excluded
from `isSingBoxProcessRunning`), asks `/proxies/{tag}/delay` and stops it. The
winners land in a new `WARP` folder with `replace = auto`
(`business.AddWarpQuickStartNodes`).

Then `core/warp/quicknat64.go` looks for up to three servers with another exit
country, through public NAT64 gateways (`nat64` of `warp_endpoints.json`).
`TraceWARP` starts one core for a whole chain of nodes linked by `detour` and
`handshake_detour`, with an HTTP inbound on loopback (random password) per asked
node, and reads `cdn-cgi/trace` through each. `stateedit.ArrangeWarpFolder` sets
the links. With a server that goes through a gateway all the way the folder
becomes `replace = manual`: its first member is the `kind: auto` node `WARP auto`
with the other servers, so automatic selection never takes such a server.

**Address of a WARP server.** `config.WarpServerOf` and `SetWarpServer` read and
write it in the body, `warp.ServerLists` holds what can be chosen,
`stateedit.Nat64HintOf` says where a server behind a gateway gets IPv6. The window
(`tabs/source_warp_server.go`) and the Debug API share all three.

**Diagnostics and rule counters** read the running core over gRPC
`StartedService` only — the local daemon (`daemonProxyTransport`) and remote
machines (`LxdRemoteTransport`); classic's Clash API has neither:
`GetURLViaOutbound` (reply, headers, redirects), `StartConnectionTest` (stage
tree, `core/services/connection_test_rpc.go`), `GetRules` with match counters
(`core/services/rule_stats.go`, core ≥ 1.14.4-lx.39) — the By rule tab of the
Traffic Profiler (`ui/traffic/by_rule_view.go`; `WindowDeps.RuleStats`, nil in
classic, so the tab is absent there). The local profiler opens from the
bottom of the right column of the Local tab, a machine's from its row on Remote. Stubs are vendored by
`scripts/sync_daemonpb.sh`; `internal/daemonpb/SYNC_REV` is the fork revision.

### 11.14 AI chat ([SPEC 223](../SPECS/223-F-O-AI_CHAT/SPEC.md))

`core/aichat` is the chat without its window: the exchange with the chat server, labels
in place of keys, the calls of the local API by their class, the conversation on the disk.
A batch of calls is one card on the screen; `batchParts` divides it into the parts that are
asked about one by one, the dangerous ones in a red block. The answers to the calls lie in
`ai_chat/answers/<conversation>/`, apart from the conversation, and are kept for the one on
the screen only.
The switch that replaces a deletion is found in the list of commands: `PATCH <path>/enabled`.
A message is taken while the assistant is at work and goes with the nearest step. `Stop` drops
the step on its way and lets the running call finish; the next step repeats the dropped one,
ignores its answer and then sends `stopped` before the message.

There are several conversations (`chats.go`). `Controller` holds what is common: the state of
the chat, the mutex, the snapshots, the list; `talk` is one conversation with its step, cards,
labels and timers, and it goes on whatever is on the screen (`Controller.now`). The settings
are changed by one of them at a time: `takeTurn` puts it in the line for the time of a batch,
of the check after it and of a restore. The snapshots pass to the conversation that changes
the settings: the one before loses **Undo all** (`releaseUndo`), and if its changes did not
prove to work yet, `heldStep.Others` remembers its batches, so that a restore tells it too.
A conversation deleted in the middle of a change leaves the list at once and is erased when
the turn ends.

A conversation is a file `ai_chat/chats/<number>.json`. The first field, `head`, is all the
list needs; at the start only the heads are read, and in full those with `pending`. Fields and
records not known to this build are written back as they were, a file with another
`head.kind` is not touched. `account` changes with every activation: a conversation of another
one is only read, as is one that is over 30 days old or that the server does not know. In the
last case the message it was refused with goes in a new conversation.

The reads of a batch that stand before its first change run at the same time (`together.go`):
up to eight, up to three per machine, this computer included. Looks (`GET`) and checks
(`check-exit`, `check-url`, `proxies/delay`) are not mixed, one kind waits for the other: a
check leaves traces in the logs and connections of the core. The probe of a chain,
`ping-all` and the list of goroutines always run alone. The first change and everything
after it go one by one. Results are masked, shown and sent in the order of the calls. Checks
of one machine that overlap share one poll of its health (`machineHealth` in
`core/debugapi`). The launcher log has a line per batch (its time and the sum of its calls)
and per step (how long the server was waited for).

The window takes the mutex of the controller in its main goroutine (`View`), so nothing long
is done under it: besides the calls, the network and the disk, the bytes of the saved
conversation and of the answers are made by the writer of the store, and the length of the
results in JSON is counted once, outside (`weigh`). The names of the keys on the screen have
a lock of their own: the one of the label table is held for the whole of a long document.

While the chat is on, the launcher asks the server about messages of the L×Box team (`poll.go`; only
`poll_exchange.go` knows the fields of the exchange): one request for the whole computer, without the numbers of
conversations. The term is kept in `state.json` (`poll`) and compared with the clock once a minute: a timer set for the
whole term would stand still while the computer sleeps. The term is moved before the request, so a failure does not lead
to frequent repeats. While a conversation is open, the terms are `next_s`; otherwise once after the start and in `rest_s`,
not sooner than two hours after the last request (`asked`). A lost request is repeated once, two minutes after
`events.VpnStateChanged`, the same event as of the auto-update of subscriptions; the machines do not send it.

The server repeats the messages in every answer; the numbers of those shown are `shown` in `state.json`, common for all
the conversations: they outlive a deleted one. A message into a conversation that is not here goes to the L×Box
chat (`addLetters`), with the day and the beginning of that conversation. An older build began a conversation for it, with
`letter_of` in the head; those go on, and their first step names the message in `reply_to`. A conversation erased here is finished on the server: the numbers wait in `finish` of `state.json`. The word of
the server about the state (`head.state`) is not taken when the person has written into the conversation, finished or rated
it since the request went (`stateRev`); a finish the server does not know of yet is kept in `head.finish`. `code_required`
in the answer to a poll means "nothing yet".

Compressing a conversation (`compress.go`) is an ordinary step with the only event `compress`, so an own model, a repeat
after a cut and **Stop** work as for a message. No message is taken until the answer comes: it would have the number of the
same step. A step that was stopped or cut by the end of the launcher goes again under the same number, and the server gives
the ready outcome. The poll tells of a conversation compressed by the team (`compressed_at`).

A change may cut the chat off from its own server, so a batch with changes goes this way
(`undo.go`): ping of the chat server → snapshot → the calls → wait for the VPN → ping. No
answer after the calls while there was one before them → the snapshot is restored and the
assistant is told (`rolled_back`). There are two snapshots: `ai_start`, before the first change of the conversation that changed the settings last, is what **Undo all** returns to; `ai_step` is the last state in
which the VPN worked and the link was checked on it. `ai_step` is not replaced while the
changes are only saved: a good ping over the old config proves nothing. A fingerprint of the
settings after each batch tells the edits of the person from those of the assistant; when
there are any, the person is asked instead of a silent restore. A check put off (no network,
the launcher was closed) is done later by a timer.

The package reaches the launcher through the `Guard` interface; `core/settings_snapshots.go`
implements it and `/snapshots` of the Debug API. A restore writes the bytes of `state.json`
by the same way as a switch to a saved state (`replaceState`), then `RebuildConfigIfDirty`.
In the service engine it brings the VPN back as well; in the classic one never, because a
start may open the password prompt of the system. `core/core_run.go` counts the starts of
the core and remembers on which `config.json` it runs.

With an own model (`own_services.go`, `own_model.go`, `own_control.go`) the launcher asks the provider itself.
`exchange` sends a step marked `own_model`; instead of an answer the server returns
`model_requests`, `modelCaller` sends them to the service with the key of the person, and
`model_results` go back under the same `seq` until an ordinary answer comes. The queue of the
models (`modelQueue`) goes down from the chosen level within the answer to one message. A
service is a record of `ownServices`: Google or a custom address. A key is saved with its
service and the origin of its address (`ownModel.place`) and travels with them in one value; a
path from the server is only added to the address and redirects are not followed. The keys are
in `ai_chat/state.json`: `own_model` and `own_draft` hold Google only, the others are in
`own_services`, so a build that knew only Google never sends a foreign key there; in the label table a key is a
secret without a value on the disk, and `deliver` crosses it out of every body for the chat
server, logs included. With "Go through the L×Box server" on (`own_via.go`, `ownModel.Via`, only
for the services of `serverServices`) the server asks the provider: `deliver` writes `own_model`
with the key after everything else is crossed out, there are no `model_requests`, and `own_used`
of the answers is counted by difference.

The way of a request is told by its transport (`core/aichat_proxy.go`): `aichat.Sent` travels in
the context of a request, `aiChatWay` finds the connection by its local port in the list of the
core, while it is open, and gives the server, the Direction and the pool; a request the local
proxy did not take is said to go past the VPN. When the transport told nothing, `aiChatPath` in
`core/aichat_wiring.go` answers for the address in general.

There is one `Controller` per process, `AppController.AIChat()`. The package knows neither
`core/debugapi` nor Fyne: calls go through its `LocalAPI` interface, and
`core/aichat_wiring.go` ties it to the handlers of the Debug API inside the process, so the
checkbox of the Debug API does not matter.

`ui/aichat` is the window: the two ways to turn the chat on, the promo code, the own model, the
list of conversations beside the conversation (`splitLayout`; one of the two in a narrow window),
the settings. It draws a copy of the state (`Controller.View`) after every change (`Subscribe` → `fyne.Do`) and
keeps nothing itself; a row of the conversation is made anew only when its entry changed.
Calls that wait for the server go in goroutines. The entrances are the tray menu
(`trayMenu` in `main.go`: `core` does not know the windows) and the **Chats** tab;
`OnUnseenChange` puts a dot on both.

Two rules of this window. Texts stand in `columnLayout`, whose minimal width does not depend
on them, so a long address or an error does not widen the window. An answer of the model
loads nothing by itself: a picture in its Markdown becomes text, and only `http`, `https`
and `tg` links are clickable, with the address in sight. What leaves the computer is
described for users in [AI_CHAT.md](AI_CHAT.md).

### 11.14.1 The L×Box chat

The first line of **Chats** is not a conversation with the assistant: news and messages to a person. It works while the AI
chat was never turned on. `lxbox.go` keeps the messages, `lxbox_exchange.go` knows the fields of `/v1/author`, `news.go` the
news; the window is `ui/aichat/lxbox_page.go`, its state `Controller.LxBox`.

- **Common with the AI chat** are the key of this computer (`token` in `state.json`), the poll, the numbers of the
  messages shown and the way to the server with the relay. `wrote` in the file of the messages says that the server knows
  the computer by them: then turning the AI chat off, a revoked code and `code_required` leave the key, and the poll goes
  on (`Controller.asks`). The key is made with the first message or at the activation, whichever is first (`ensureToken`),
  and erased by `dropKey` when neither chat needs it: `TurnOff`, `StopLetters`.
- **Before the consent** nothing goes to the server but the question whether messages are accepted, without the key.
- **A message** is written to the disk before it is sent, and a repeat goes with the same number, after a restart too. When
  the server has rewritten it, the text on the disk and on the screen is replaced; what was typed is nowhere.
- **Files**: `ai_chat/chats/author.json` (`head.kind` is `author`: a build that does not know it neither shows nor erases
  it) and `ai_chat/news.json`. `eraseChats` leaves both. Neither is part of a backup.
- **News** are the feed of L×Box on GitHub, downloaded at every start by the way of the check for a new version
  (`fetchChatNews`), with a copy in the build. A record is for the launcher when it has the object `launcher` with its own
  versions, terms and texts. L×Box passes an unknown field over, so a record for the launcher alone has `"skip": true`
  beside it: that word is for L×Box. A feed without a record for the launcher does not replace the copy of the build. The
  hours of the VPN are counted once a minute by the loop of the poll (`newsTick`); after an update of the launcher and after
  reading the count begins again, so the messages do not come all at once.
