# Per-package inventory

**🌐 Language**: English | [Русский](ARCHITECTURE_PACKAGES.ru.md)

> Companion to **[ARCHITECTURE.md](ARCHITECTURE.md)** (§8): one row per package, by layers
> L0–L7; the layers and the import rule are described there, in §2.
> A package with several different duties has a list of them under the table.
> Files are not listed: what a file is for is said in its first comment, and
> `go doc ./<package>` shows the exported functions.

---

## L0 — platform

| Package | Responsibility |
|---|---|
| `internal/constants` | File names, the pinned core and template versions, User-Agent strings, limits, target names. |
| `internal/debuglog` | Leveled log, in-memory copy for the log window, timing helpers. |
| `internal/paths` | The AppDir / DataDir / LogDir layout ([SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md)): choosing it, migration of old data, the Portable switch, the plan of "Remove all data". |
| `internal/process` | Thin wrapper over the list of processes. |
| `internal/srstag` | Name and format of a local rule-set file, derived from its link. |
| `internal/linkscheme` | The `lxbox://` scheme in the operating system: who opens it, the launcher's own entry, passing a link to the running instance. |
| `internal/platform` | The operating system behind one interface (list below). |

`internal/platform`:

- sleep and wake, notifications, system file dialogs, clipboard watch, Dock;
- device info for subscription headers, list of processes, path of the core;
- elevated rights: UAC restart, privileged start of the core on macOS, protected copy and log on Windows, the Windows service, autostart, system proxy;
- network cleanup on Windows: phantom WinTun adapters, network profiles, firewall rules, the IPv6 switch;
- OpenGL check and Mesa3D on Windows;
- atomic replacement of a file (`ReplaceFile`).

---

## L1 — shared-internal

| Package | Responsibility |
|---|---|
| `internal/locale` | Translations keyed by the English text ([SPEC 111](../SPECS/111-F-C-L10N_NATURAL_KEYS/SPEC.md)) and `settings.json`: `LoadSettings` and the only way to change it, `UpdateSettings`. |
| `internal/ctxutil` | A pause that ends when the context is cancelled. |
| `internal/daemonpb` | Generated gRPC stubs of the `lxd` daemon, taken from the fork by `scripts/sync_daemonpb.sh`; not edited by hand. |
| `internal/dialogs` | Dialogs shared by `core` and `ui`: error, command with Retry, list of actions, auto-hiding message. Uses Fyne. |
| `internal/emojitag` | Emoji in node names: search and the regular expression over them. |
| `internal/jsonfmt` | Compact JSON printing with the key order kept, removal of comments. |
| `internal/lxdclient` | mTLS client of the `lxd` daemon: invites, per-machine keys, certificate pinning, admin REST, host telemetry. No state of the application. |
| `internal/outboundutil` | `reject` / `drop` as a target → rule action; one for the build and the UI. |
| `internal/textnorm` | Cleanup of node names for display. |
| `internal/traffic` | The Traffic Profiler engine: polling of connections over Clash API or gRPC, reading of the core log, ring buffer, recording, refusals of `reject` rules. |
| `internal/urlredact` | Removes credentials from links before they get into the log. |
| `internal/urlsafe` | Which link schemes may be opened by a click. |
| `internal/wizardsync` | Checks for moving values from widgets to the model; apart from Fyne so that tests do not need OpenGL. |
| `api` | Clash API client: configuration search, proxy list and switching, delays, request log. |

---

## L2 — core-domain

| Package | Responsibility |
|---|---|
| `core/state` | The state: schema, load, migrations, writing, rules, DNS records, node addresses (list below). |
| `core/stateedit` | Edits of the state the way the Configurator makes them, for the Debug API ([SPEC 160](../SPECS/160-F-C-STATE_API_CRUD/SPEC.md)); checks shared with the windows: circles of links, members of an auto group, hops of a chain. Does not save and does not rebuild. |
| `core/template` | `wizard_template.json`: which copy to read, downloading, variables, presets, `#if`, loops over nodes, validation, the build target (`TargetSpec`). |
| `core/mixin` | Mixins: the path language, applying the edits to the finished config, preview and suggestions. Knows nothing of the state or the build. |
| `core/build` | `BuildConfig` and the resolvers: the pure build of `config.json` (list below). |
| `core/snapshot` | Template, state and config in one JSON for diagnostics. |
| `core/backup` | LX Backup: export, import by merging, reading of 0.x files, rules as a file and a link. |
| `core/config` | From sources to outbounds, and reading of a built config (list below). |
| `core/config/configtypes` | Types shared by the parser and the generator, without a cycle of imports; filters by pattern. |
| `core/config/registry` | Loads `contract/registry` and hands it out resolved: fields, forms, mapper tables, rule conditions, warning texts. |
| `core/config/linkmap` | The engine of the mapper tables: a link, an Xray element, a `.conf` or an `.ovpn` profile → node body and back. No scheme names in the code. |
| `core/config/nodeflow` | Sanitizer, emitter and gates of a node body by the registry; gates of the whole config by the core version. |
| `core/config/subscription` | Downloading a subscription, its headers, body parsing, share links of nodes. |
| `core/config/importrules` | Import rules of a subscription: "if a node is such — switch off, switch on, change a field" ([SPEC 213](../SPECS/213-F-N-SUBSCRIPTION_IMPORT_RULES/SPEC.md)). |
| `core/config/parser` | Extracts the old `ParserConfig` block from a config file. |
| `core/lxboxlink` | Reading of `lxbox://` links: a subscription and a server. |
| `core/warp` | Registration of Cloudflare WARP accounts and building of nodes from them. |
| `core/certpin` | Certificate fingerprint of a server and diagnosis of a certificate error ([SPEC 194](../SPECS/194-F-C-OPENCONNECT_CERT_PIN_AND_NETWORK/SPEC.md)). |
| `core/corereject` | Reads the core's error text: which node it names. |
| `core/netiface` | Network interfaces of the computer; tells its own TUN from foreign ones. |
| `core/maintenance` | Hooks for "the launcher was updated" and "the core was updated"; no work in them yet. |

`core/state`:

- schema v10 and reading of v2–v9 with migrations;
- the only writer of state files and the lock order (`update.go`), Save of a window over newer data (`window_save.go`);
- merging a downloaded subscription into the state;
- node addresses, links between nodes, free names, copies of records;
- rules: order, condition tree, tags of rule sets; DNS records and who holds a server.

`core/build`:

- inputs of the build and everything derived from them, one for the state file and the window (`inputs.go`);
- resolvers of DNS, rules and outbounds, shared by the build and the preview;
- expansion of presets, loops over nodes;
- the graph sanitizer; TLS transforms; TUN stack and other settings that depend on the core version;
- synchronization of the state's outbounds with the template and their full bodies for the generator.

`core/config`:

- emission of nodes, giving out tags, chains, folder folding, auto groups;
- generation of Directions and the check for loops;
- the build report (`BuildReportOf`);
- node bodies: creation, editing, gate by the core's build tags, Tailscale state folders;
- reading of a built `config.json`.

---

## L3 — services + lifecycle

| Package | Responsibility |
|---|---|
| `core/events` | The typed synchronous EventBus: kinds, payloads, `MemoryBus`. |
| `core/uiservice` | Fyne application, main window, tray icon, registry of Configurator windows, callbacks that the UI fills. |
| `core/aichat` | The AI chat without its window ([SPEC 223](../SPECS/223-F-O-AI_CHAT/SPEC.md)): exchange with the chat server, labels in place of keys, calls of the local API by their class, the conversations on the disk and the line in which they change the settings. |
| `core/services` | Services with state (list below). |
| `core/nettools` | Network and key tools of Diagnostics and `/diagnostics/*`: exact time, WireGuard keys and UUIDs, search in rule sets, DNS, WHOIS, where an address goes, through which servers it opens. |
| `core` | `AppController` and everything that runs around the core (list below). |

`core/services`:

- files and folders of the layout, "stale" marks and settings flags (`StateService`);
- proxy list and its transports: Clash HTTP or gRPC;
- remote machines: registry and keys, connection, Deploy, resources, telemetry;
- downloading and cleanup of rule-set files;
- gRPC requests to a running core: groups, DNS, connection test, rule counters, Tailscale, Taildrop, OpenConnect.

`core`:

- start and exit of the application, the engines behind `CoreBackend`, supervision of the process;
- the only writer of `config.json`: build gate, candidate, check by the core, switching off of rejected nodes;
- updating subscriptions, the hourly loop, auto-deploy of machines;
- core: download with a checksum check, version and capabilities, version comparison;
- the daemon service: installation, pairing, state, commands; elevated rights on macOS and Windows;
- named saved states, moving data, "Remove all data";
- implementation of the Debug API facade, tray menu, UI-thread watchdog.

---

## L4 — remote control

| Package | Responsibility |
|---|---|
| `core/debugapi` | The inbound Debug HTTP API ([API.md](API.md)): state and settings, build and start, proxy list, backup, machines, daemon, traffic, diagnostics. Reaches the application only through `ControllerFacade`. |

---

## L5 — ui-presentation

| Package | Responsibility |
|---|---|
| `ui/configurator/models` | `WizardModel` and its copy for background work (`Snapshot`), order of rules and DNS records, conditions of a rule. |
| `ui/configurator/utils` | Constants and text shortening for the Configurator. |
| `ui/configurator/business` | Logic of the Configurator behind `UIUpdater`: sources and folders, node pool, Directions, DNS, the model of the node form, inputs of the build from the model, reading of a built config for the UI. Does not use Fyne itself. |
| `ui/configurator/treepick` | Choice of a target from a two-level tree: detour, rule target. |
| `ui/configurator/presentation` | `WizardPresenter`: opening and saving a state, moving values between widgets and the model, `InUI` and `SourcesChanged`, child windows, building a machine's config. |

---

## L6 — ui-views

| Package | Responsibility |
|---|---|
| `ui` | The main window and everything opened from it (list below). |
| `ui/configurator` | The Configurator window: creation, tabs, closing, question about changes from outside, build of a machine's config without a window. |
| `ui/configurator/tabs` | Tabs Sources, Directions, Rules, DNS, Settings, Mixins, Final, Target, and the source window. |
| `ui/configurator/dialogs` | Dialogs: rule, Add server and the node form, WARP, Get free VPN, saved states, copying settings from another machine. |
| `ui/configurator/outbounds_configurator` | List of Directions and the window for editing one. |
| `ui/configurator/autogroupform` | Form of auto-group settings, shared by a Direction and a folded subscription. |
| `ui/configurator/tailscaledoc` | "?" buttons at Tailscale fields that open the official documentation. |
| `ui/traffic` | The Traffic Profiler window: live list, by process, by client, by rule. |
| `ui/aichat` | The window of the AI chat: access code, the list of conversations, conversation with cards, settings. The entrances are the Chats tab and the tray menu. |

`ui`:

- tabs Local, Remote, Settings, Diagnostics, Help; the core dashboard and update banners;
- the server list: rows, filter, groups, delays; the node window with its tabs (network, diagnostics, files, OpenConnect sign-in);
- remote machines: list, heartbeat, adding, settings, resources, telemetry, profiler, core log;
- the Service window, the same for the local daemon and a machine;
- data storage, "Remove all data", saving of settings with an error message (`settings_save.go`).

---

## L7 — ui-widgets / assets

| Package | Responsibility |
|---|---|
| `internal/fynewidget` | Widgets without knowledge of the application: rows with hover, chips, JSON editor, dragging of rows, tooltips, system file dialog without blocking the window (`PickNative`), merging of frequent redraws (`NewThrottled`). |
| `internal/nodewarn` | Node warnings in the user's language: texts from the registry, icons, a section for windows. Imports `core/state` (violation V7). |
| `ui/components` | The overlay that brings a child window forward on a click (`ClickRedirect`), scrollbar gutter, wheel forwarding. |
| `internal/icons` | The icon set of the launcher and its theme: `Theme` replaces the standard Fyne icons, `LocalState` draws the core state on the Local tab. The SVG files are written by `tools/icons/make.py`, not by hand: Fyne recolors only a filled outline. Imported by `core/uiservice` too. |
| `internal/uitheme` | The theme of all windows: colors, corner radii, Noto Sans Medium instead of bold. The icons come from `internal/icons`. The rules are in [UI_STYLE.md](UI_STYLE.md). |

---

## Outside the layers

| Package | Responsibility |
|---|---|
| root `main` | Flags, layout, OpenGL check, controller, single instance, event loop. |
| `contract` | The contract with LxBox: registry, schemas, corpus, documents; embeds the registry into the program. |
| `contract/tools/gendocs` | Generates `contract/docs/generated` from the registry. |
| `tools/idlemachine` | CI: a fake remote machine for the check of redraws at rest. |
| `tools/l10n/l10n_check` | CI: every `locale.T` key has a translation, no extra ones. |
| `tools/l10n/hardcoded_check` | CI: visible text does not go past `internal/locale`. |
| `tools/paths_guard` | CI: nothing writes into AppDir. |
| `tools/tplfmt` | Formats the template JSON the way `internal/jsonfmt` does. |
| `tools/win7guard` | CI: common code has nothing newer than Go 1.20. |
| `build/win7stub/go-fyne-pretty-view` | Empty replacement of the JSON-view library for the Windows 7 build. |
| `third_party/fyne-tooltip` | Copy of the tooltip library (BSD-3-Clause) with one change: a tooltip appears after 1.5 seconds. |

## The launcher at rest

What the launcher does when nobody touches it, and what keeps it cheap (measured on 2026-12-26 with Fyne 2.8.5).

**The rule: no change — no `Refresh`.** Fyne cannot repaint a part of a window: any `Refresh` or `SetText` of any object draws the whole window, and `Label.SetText` does not compare the text. A poll on a timer therefore compares the answer with what is on the screen and returns if they match. The list of servers does it in `refreshChangedRows` (`ui/proxy_list_panel.go`). The refresh icon of the **Remote** tab that faded all the time cost a third of a core because of this.

**The floor is the main loop of Fyne.** It asks the system for events 60 times a second, for a hidden window too. Share of one core on an Apple M runner of GitHub Actions, 60 seconds, one or two measurements per line:

| | Share |
|---|---|
| Empty Fyne window | 1.0–1.2 % |
| Launcher, any tab, focused or not | 1.0–1.75 % |
| Launcher, window hidden in the tray | 1.65 % |

**The check.** `gh workflow run ci.yml --ref <branch> -f run_mode=idle` opens every section and counts the frames at rest, without a machine and with a fake one; it is a part of `run_mode=tests` too. How it works and how to see who redraws is written in `build/check_idle_redraws.py`.

**Rejected: a fork of Fyne that waits for events instead of asking for them.** At rest the loop slept in `glfw.WaitEventsTimeout`, and events, `fyne.Do` and animations woke it. An empty window took 0.15 % instead of 1.1 %, the launcher in focus 0.47 % instead of 1.0–1.3 %. On Linux updates reached the screen in 10–12 ms and animations kept 60 frames a second. The tray, macOS, Windows and the sleep of the computer were not checked. The owner decided on 2026-12-26 that 1–1.5 % is acceptable: the gain is not worth a fork that has to be moved to every new Fyne.
