# Daemon core engine and remote machines

**🌐 Language**: English | [Русский](DAEMON_AND_REMOTE.ru.md)

> Status: current for [SPEC 096](../SPECS/096-F-C-DAEMON_CORE_ENGINE/SPEC.md) (daemon core engine), 097 (remote config target),
> 098 (Local/Remote tabs, one profile per machine), 099 (machine traffic profiler),
> 100 (remote/daemon coverage in the Debug API), 136 (the service runs a root-owned
> copy of the core), 137 (the classic TUN start runs the same copy), 161 (the Service
> window: keeping the daemon running locally and on remote machines).
>
> When the daemon is down, its core is too old or pairing is lost — the recipes are in
> **[TROUBLESHOOTING.md → Daemon](TROUBLESHOOTING.md#daemon)**.
>
> Companion documents:
> - **[ARCHITECTURE.md](ARCHITECTURE.md)** — layers, the `CoreBackend`/`ProxyTransport` seams.
> - **[TRAFFIC_PROFILER.md](TRAFFIC_PROFILER.md)** — the profiler, including the per-machine instance.
> - **[API.md](API.md)** — the launcher's Debug HTTP API (not to be confused with the
>   daemon's admin REST); see its `/remote/machines*`, `/daemon/*` and raw passthrough sections.

---

## 1. Two core engines

The launcher can drive the core in two ways. Nothing above the seam sees which one
is active: the UI, tray, keyboard shortcuts and Debug API reach the core only
through the active engine (`CoreBackend`).

| | **Classic** | **Daemon (lxd)** |
|---|---|---|
| Platforms | Windows, macOS, Linux | **macOS only** (Windows x64/arm64 — [SPEC 141](../SPECS/141-F-N-DAEMON_MODE_WINDOWS/SPEC.md), with core v1.14.2-lx.2) |
| Default | yes | no, opt-in |
| How the core lives | child process `sing-box run` | inside the long-lived system service `sing-box lxd` |
| Control plane | Clash HTTP API | gRPC (`daemon.StartedService`) + admin REST |
| Applying a config | kill + restart the process | the core is swapped in place, without restarting the service |
| Privileges | macOS: a password on the first TUN start of a launcher session; root runs only the root-owned copy of the core (§2.2) | once, at install time; nothing afterwards |
| Quitting the launcher | brings the VPN down | **leaves the VPN running** by default |
| Core requirement | an ordinary fork build | a build with the `lxd` subcommand (`with_lx_command`) |

Implementation: `LegacyBackend` — the classic spawn; `DaemonBackend` — lxd. Proxy
group operations are abstracted behind the `ProxyTransport` seam (Clash HTTP for
classic, gRPC for daemon), so the server list is identical in both modes.

Build tags ([SPEC 141](../SPECS/141-F-N-DAEMON_MODE_WINDOWS/SPEC.md)). The engine code — `DaemonBackend` with its DNS, traffic
and tailscale streams, the chain probe, the service classifier and its version
gate, the classic privileged-start gate verdicts, pairing, config preparation,
command assembly, the Debug API wiring — is shared by the *daemon platforms*:
`//go:build darwin || (windows && !386)`. Per-OS parts live next to it:
`*_darwin.go` — launchd, plist, the uid ownership chain (`Stat_t`), the hash
cache key by dev/inode, sudo rendering, Terminal, dialog texts; `*_windows.go` —
extension-point stubs until the Windows service layer lands, and until then the
engine stays closed there (`daemonEngineAvailable`) and the launcher remains on
classic. Linux and Win7 (`windows/386`, Go 1.20, `go.win7.mod`) compile the
stubs tagged `!darwin && (!windows || 386)`; `tools/win7guard` never sees the
daemon files. The gRPC client (`internal/lxdclient`, `internal/daemonpb`) and the
remote-machine code (`core/services/lxd_remote_*.go`) carry no tags and build
everywhere.

### 1.1 Where to switch it

**Local → ⚙ (connection settings) → LOCAL tab** — a Process / Daemon radio.
The radio expresses *intent*: choosing Daemon shows the command panel even before
pairing, and the engine actually switches once pairing is complete (the section's
status line reflects this). The engine can only be switched while the VPN is
stopped.

The **REMOTE** tab of the same window is the older remote Clash API override
([SPEC 064](../SPECS/064-F-N-SERVERS_TAB_REMOTE_ENDPOINT/SPEC.md)) — a separate thing from daemon mode.

---

## 2. Installing the service: sudo, in your own terminal

The launcher **never performs privileged operations itself**. It prepares a ready
sudo command and lets you copy it or open it in Terminal; you see the full output,
and sudo asks you.

| Operation | Command |
|---|---|
| Install or update the service | `sudo <launcher-core> lxd --service=install` |
| Uninstall the service | `sudo <service-core> lxd --service=uninstall --keep-copy` |
| Uninstall along with the daemon's data | the same `+ --purge` |
| Uninstall in **Remove all data…** | `sudo <service-core> lxd --service=uninstall --purge` |
| Mint a fresh invite | `sudo <service-core> lxd client add --name singbox-launcher` |

`<launcher-core>` is the core the launcher uses (Settings → Storage → Core).
`<service-core>` is the service's root-owned copy (§2.1) when the service runs one,
otherwise the launcher core. `--keep-copy` (core lx.12+) removes the plist and the
launchd job but leaves the copy and its `.install.json` in place — the classic TUN start
runs that copy (§2.2). **Remove all data…** offers the full uninstall without it, so
the copy goes away together with the data.

`--service=install` takes no parameters: it picks a free loopback port itself
(19091+, or keeps the address of an existing installation), generates the secret,
forces mTLS on, and prints a **one-time invite** at the end.

After that, starting/stopping the VPN and applying configs need no password.

### 2.1 The service runs a root-owned copy of the core ([SPEC 136](../SPECS/136-F-N-DAEMON_SERVICE_ROOT_OWNED_CORE/SPEC.md))

launchd starts the service as root. Earlier cores wrote into
`/Library/LaunchDaemons/com.leadaxe.sing-box-lxd.plist` the path of whatever binary
ran the install command — the core inside the app bundle or in the data folder.
Both files belong to your user account, so any program running as you could replace
the file and get root on the next service start.

Since core **lx.12** the install command copies the core into a root-owned
place and points the plist at the copy:

| What | Where |
|---|---|
| Copy of the core | the flat file `/Library/PrivilegedHelperTools/sing-box-lxd` (`root:wheel 0755`, core lx.12+); no service folder; the root process is named `sing-box-lxd` |
| Install record | `/Library/PrivilegedHelperTools/sing-box-lxd.install.json` (`root:wheel 0644`): source, sha256, version, time, plist, label |

The same command covers every case — first install, an old plist that points at your
own files, and a core update: `sudo <launcher-core> lxd --service=install`. It is
idempotent (an identical core leaves the copy alone), keeps `daemon.json`, the secret
and the paired clients, and restarts the service. After downloading a new core the
launcher shows this command instead of a plain restart: restarting would bring the
old copy back up.

The launcher checks the service without sudo and shows the result in the header of
the Service view on the LOCAL tab of the connection settings (§2.3):

| State | Meaning | Shown as |
|---|---|---|
| not installed | no plist | nothing |
| unsafe | the plist does not point at the copy, or the copy, `/Library/PrivilegedHelperTools` or `/Library` is a symlink, not owned by root, or writable by group/others; a plist on the legacy layout of early lx.11 builds (`/Library/PrivilegedHelperTools/com.leadaxe.sing-box-lxd/` or the flat file `/Library/PrivilegedHelperTools/com.leadaxe.sing-box-lxd`) is reported as “legacy layout — install, then remove it: `sudo rm -rf /Library/PrivilegedHelperTools/com.leadaxe.sing-box-lxd /Library/PrivilegedHelperTools/com.leadaxe.sing-box-lxd.install.json`” | red, with the command; a one-time dialog per launcher version; a WARN line in the log before every config apply |
| stale | the copy differs from the launcher core (sha256), or is missing | yellow, with the command |
| not running | the files are fine (plist on the safe copy, sha256 matches), but launchd does not run the service: not loaded or `state` ≠ `running` (`launchctl print`, no sudo) | yellow, with `sudo launchctl bootstrap system /Library/LaunchDaemons/com.leadaxe.sing-box-lxd.plist` — loading, not reinstalling |
| process stale | the files match, but the running daemon reports another binary (`executable_sha256` from `/admin/info`; with an older core — another version) | yellow, with the command |
| ok | the service runs the current root-owned copy | nothing |

An unsafe service is warned about loudly but not blocked: the VPN keeps working until
you run the command. `<launcher-core> lxd --service=status` (no sudo needed) prints
the same check from the core's side, comparing the copy with the binary that runs it:
exit 0 — ok, 2 — mismatch or unsafe, 3 — not installed, 4 — copy only (a copy without
the service, [SPEC 137](../SPECS/137-F-N-CLASSIC_TUN_ROOT_OWNED_CORE/SPEC.md)), 5 — not running (loaded state at launchd), 1 — error. The install
command may take up to ~20 s: the core waits up to 10 s for the old service to unload
and retries `bootstrap`. The copy lives outside the
launcher's data folder, so **Remove all data…** leaves the service in place and offers
its uninstall command through the copy.

### 2.2 The classic TUN start runs the same copy ([SPEC 137](../SPECS/137-F-N-CLASSIC_TUN_ROOT_OWNED_CORE/SPEC.md))

In the classic engine on macOS a config with TUN starts the core as root through the
system password prompt (once per launcher session). Root runs only the root-owned
copy from §2.1 and system utilities by absolute path — never a file from the data
folder, the app bundle or `PATH`:

| Action | What root runs |
|---|---|
| Start with TUN | `/usr/bin/env -i PATH=/usr/bin:/bin:/usr/sbin:/sbin /bin/bash -p -c '<constant body>' start-singbox-privileged <data>/bin <copy> config.json /Library/Logs/sing-box-lxd 0 <your uid> 2097152 0` |
| Stop / restart | `/bin/kill -TERM <shell pid> <core pid>` |
| Kill in "Sing-Box already running" and in Diagnostics | `/usr/bin/pkill -TERM -f 'sing-box run\|start-singbox-privileged'` |
| Turning TUN off in the wizard | nothing — the launcher removes the leftovers itself |

The shell body is a constant compiled into the launcher, paths arrive as arguments,
and `env -i` keeps the launcher's environment (its `PATH`, exported bash functions)
away from the root shell. The `bin/start-singbox-privileged.sh` script of earlier
versions is no longer written and is removed on the next start.

Root never writes into your folders. The core's output goes to
`/Library/Logs/sing-box-lxd/classic.log` — a root-owned folder (`root:wheel 0755`)
with a file that belongs to you, `0600` (previous run in `classic.log.old`, same owner):
other local accounts cannot read it, and you cannot swap it for a link because the
folder is root's. The body checks your uid (digits, 501 or above, an existing
account), creates the folder, refuses to touch the folder or the file if either is a
symlink, of another type or another owner — the refusal reason reaches the startup
error — and rotates the file above 2 MiB. The
launcher only reads it: **Logs → Core** and the traffic profiler follow the log of the
last start (a non-TUN start keeps writing `<logs>/sing-box.log` itself). Turning TUN
off removes the root-owned cache and old core logs left in the data and log folders
with the launcher's own rights — the folder, not the file owner, grants deletion — so
no password is asked. **Remove all data…** does not remove
`/Library/Logs/sing-box-lxd` (it needs root): `sudo rm -rf /Library/Logs/sing-box-lxd`.

Before the password prompt the launcher checks the copy without sudo — the ownership
chain as in §2.1 and the sha256 of the copy against the launcher core. A missing,
unprotected or outdated copy (for example after a core update) stops the start, and a
dialog shows one command with **Copy the command**, **Run in Terminal** and **Retry**:

| Case | Command |
|---|---|
| no daemon service | `sudo <launcher-core> lxd --service=copy` — core lx.12+: only the copy and its `.install.json`, no plist, no launchd |
| the daemon service is installed | `sudo <launcher-core> lxd --service=install` — the §2 command; it refreshes the same copy and restarts the service |

After a core download the log gets a WARN with both sha256 values, and the next TUN
start shows the dialog. With a copy and no service, `<launcher-core> lxd --service=status`
exits with 4 (copy only).

### 2.3 The Service view of this computer ([SPEC 161](../SPECS/161-F-C-MACHINE_SERVICE_WINDOW/SPEC.md))

Servers → ⚙ → **LOCAL**, Daemon engine: under the engine radio and **Stop VPN when
quitting** (both stay where they were) sits the same Service window a remote machine
has (§4.6) — a header plus the tabs **Not running**, **Core**, **Pairing**,
**Reference** — and one more, **Uninstall**. The former Status and Install tabs are
gone; their content moved:

| Was | Now |
|---|---|
| Status: status lines, the service notice (§2.1) | the header |
| Install: **Install or update service**, the core hint | Core |
| the notice's `bootstrap` command (not running) | Not running, "Load the service" |
| — | Not running: status (`launchctl print` / `sc.exe query`), **restart** (`sudo launchctl kickstart -k …` on macOS, `Restart-Service -Name sing-box-lxd -Force` with one UAC prompt on Windows), the log, the last working config |
| Install: invite field + Pair, "Need a fresh invite" (`client add`) | Pairing |
| Status: daemon address, Bearer secret | Pairing (channel parameters) |
| the secret's help command (`show_secret`) | Reference, next to `daemon.json` |
| ↻ Refresh daemon status | removed: the view polls the daemon every 5 s by itself |
| Uninstall | Uninstall, unchanged |

The view opens on the first tab that needs attention. Locally the Core tab has no
upload or swap steps: the launcher's core is downloaded on the dashboard's Core tab,
and **Install or update service** puts it into the protected copy (§2.1); Roll back is
not offered (the same install restores it), Remove leads to the Uninstall tab. On
Windows the steps that change the service run through "Run as administrator"; the
others are copy-only.

On macOS a service whose core is `1.14.8-lx.52` or newer updates itself: the Core
tab shows **Update**, the daemon downloads the new core and restarts the service, and
progress and the log are in the Daemon command row. A service with an older core, or
one installed without the update command, gets **Update** after one more **Install or
update service** with a core of `1.14.8-lx.52` or newer. When the daemon's core is
older than the launcher needs, ⚙ next to the core status on the dashboard gets a
yellow dot. After **Update** the service's core can be newer than the launcher's own
core; a manual reinstall from Terminal with the launcher's core then puts the older
core back, so download the new core on the dashboard's Core tab first.

---

## 3. Pairing (mTLS)

The channel to the daemon is mutually authenticated TLS. The client's credential is
its own certificate; pinning the server certificate is always mandatory.

An **invite** is a single line shaped like:

```
address#fingerprint#code
```

It is printed by the install command (the launcher extracts the invite from the
output of the privileged call and writes it to its own log with the invite redacted)
or by `lxd client add` — for re-pairing and for remote daemons. The invite is pasted
into the pairing field by hand.

**Who owns what.** The daemon's home is its own state directory: `daemon.json`,
holding the listen address and the admin secret, lives there and is served over
`GET /admin/info`. The launcher keeps only its own client keypair. Each machine gets
**its own** pair: a certificate is the entire credential, and one shared key across
all devices would mean that revoking access on one router revokes it everywhere.

> A practical consequence: **removing a machine from the list in the launcher does
> not revoke access.** Revocation happens on the machine itself — the launcher warns
> about this when you remove one.

---

## 4. Remote machines

A remote machine is a router, a VPS or another Mac running its core under
`sing-box lxd`, with the launcher acting as its mTLS client.

### 4.1 The Remote tab

`Local` and `Remote` are built the same way — servers on the left, management on
the right. The difference is only what is managed: your own core, or a list of
other machines. A machine's row shows its name, platform, address and core state;
the same row carries **Configure** (the wizard rooted on its profile), Start/Stop,
**Restart ↻** (Stop + Start as one action, behind a confirmation — the machine's
VPN clients blink during the restart), **Deploy**, edit, remove, and a **More**
block (traffic profiler, host telemetry, resources, diagnostics).

Each machine's Configurator is a window of its own and stays open next to the
local one. The window title names the target — `Config Wizard — This computer` or
`Config Wizard — <machine>` — and **Configure** on a machine whose window is
already open brings that window forward. The traffic profiler title names its
target the same way: `Traffic Profiler — <machine>`, also while recording.

The machine's node list heals itself. Right after Start the daemon already
reports "started", but the core inside is still coming up and returns no groups
yet — so groups are polled in the background with retries, and the auto-refresh
tick re-reads them whenever the group selection is empty. An empty list right
after Stop/Start is a transient state measured in seconds, not a reason to
Disconnect/Connect.

**⚙ — the machine's Service window ([SPEC 161](../SPECS/161-F-C-MACHINE_SERVICE_WINDOW/SPEC.md)).** Next to ⓘ (what the daemon says
about itself) sits ⚙, which opens the machine's Service window (§4.6); before Connect
it sits left of Connect, without a dot — the window works from the cached passport.
When there is something to fix, ⚙ carries a dot and a warning line appears under the
status line, with no button of its own:

| Dot on ⚙ | Line | Tooltip |
|---|---|---|
| yellow | `⚠ Core lx.11 is older than required (lx.14)` | Core is older than required — open Service |
| red | `✖ <first line of the error>` | Daemon does not answer — open Service |

A red dot also means a rolled-back deploy (`interrupted_apply`) while the daemon does
not answer. The three dots of a row read the same way: Deploy• — the built config
differs from the one running; Configure• — the last deploy rolled back; ⚙• — the
service or the core.

The key property: **picking a machine and picking "who are we building for" are the
same choice.** "Configure" opens the wizard rooted on that machine's profile, and
Deploy in the same row ships that machine's own config. The "built for one, deployed
to another" mistake is impossible by construction, not caught by validation.

### 4.2 The registry entry

The machine registry is `bin/remote-daemons.json`. An entry (`services.RemoteDaemon`)
carries:

| Field | Meaning |
|---|---|
| `id` | stable identifier (a slug of the name); also the directory name for the client keypair and the profile |
| `name` | human-readable name |
| `addr` | `host:port` of the control channel |
| `server_fingerprint` | SHA-256 pin of the server certificate; empty = plain h2c (a dev daemon on loopback) |
| `secret` | bearer secret; only needed by a plain-h2c daemon. Under mTLS the client certificate is the credential |
| `goos` / `goarch` | platform and architecture of the **machine** |
| `ssh` | ssh target for the Service window's commands, `user@host[:port]`; empty = `root@<host of addr>`. Set in the machine's Edit window (the **SSH** field next to the address) |
| `init_system` | `systemd` \| `procd` for a Linux machine, chosen in the Service window's header (the daemon does not report it); empty = by architecture: `procd` for `linux/arm*`, `mips*`, `systemd` otherwise |
| `core_warn_ack` | the core version for which Deploy no longer warns that the core is older than required (§4.4) |
| `passport` | the last daemon passport (`version`, `executable`, `log_path`, `listen`, `tls`, `seen_at`) — the Service window's paths stay known when the daemon is down. Rewritten only when it changes or every 10 min; the state dir is in `state_dir` |

`goos`/`goarch` live here rather than in the wizard state because they are a
property of the machine, not of one of its settings. The row displays them, the
wizard reads them, generation builds a `TargetSpec` from them — one source of truth,
otherwise a way remains to build a config for an architecture other than the one
shown in the list.

### 4.3 One profile per machine — the on-disk layout

```
bin/
├── wizard_states/
│   ├── state.json                  — THIS machine's wizard state (historical layout)
│   ├── <name>.json                 — named local snapshots
│   └── remote/
│       └── <machine-id>/           — everything belonging to one machine
│           ├── state.json          — its wizard state
│           ├── config.json         — its built config
│           ├── srs/*.srs           — its rule-sets
│           └── subscriptions/*.raw — retired body cache, read only by the v6 → v7 migration
├── subscriptions/<id>.raw          — retired body cache, read only by the v6 → v7 migration
└── rule-sets/*.srs                 — local SRS
```

Before [SPEC 098](../SPECS/098-F-C-LOCAL_REMOTE_TABS/SPEC.md) there was a single profile for all machines
(`wizard_states/remote/state.json` and `bin/remote-config.json`): configuring a
second machine silently overwrote the first. Existing installs migrate
automatically when **exactly one** machine is paired; with several, the old files
are left untouched and a warning is logged, because ownership cannot be determined.

### 4.4 Deploy

Deploy ships more than JSON. Before sending, the resources the config references are
collected — local rule-sets (`route.rule_set` entries of `type: local` whose path
points into `/resources/`) — and travel into the machine's resource store together with the
config (`services.CollectDeployResources`).

The config is adapted for the daemon before it is sent: relative paths the core
writes itself (`cache_file`) are made absolute against the daemon's directory (the
daemon starts with `cwd=/`), and `experimental.clash_api` is stripped — a machine's
config has no Clash API by design.

Delivery is the admin REST call `POST /admin/apply`: the daemon validates the config
**in a subprocess** before touching the running instance, and automatically rolls
back to the last working config if the new one fails to start. Start/Stop go through
`/admin`.

**An older core on the machine ([SPEC 161](../SPECS/161-F-C-MACHINE_SERVICE_WINDOW/SPEC.md)).** If the machine's core is provably older
than the one this launcher builds configs for (`constants.RequiredCoreVersion`), Deploy
asks first: the old core may reject the config, and then it rolls back to the last
working one. The dialog offers **How to update** (the Service window on the Core tab),
**Deploy anyway** and **Cancel**, and a "Don't ask again for lx.N on this machine"
checkbox that stores the version in `core_warn_ack`. Once the machine runs another
version the warning returns. Deploy is never refused; an unknown version (a dev build,
an upstream core) gives no warning.

The whole "resources strictly before the config" chain is one function,
`services.RemoteRegistry.Deploy`: both the Deploy button and the Debug API
([SPEC 100](../SPECS/100-F-C-REMOTE_API_COVERAGE/SPEC.md)) call it, so "deploying via the API works differently from the button"
is impossible by construction.

### 4.4a Auto-deploy subscription updates ([SPEC 164](../SPECS/164-F-C-MACHINE_SUBSCRIPTION_AUTO_DEPLOY/SPEC.md))

A machine's subscriptions do not refresh on the machine: the daemon has no
subscription parser, and the router on its own keeps the nodes of the last
Deploy. The launcher on your computer can do it for the machine.

**Where.** The machine's row on the Remote tab → **✎** (Edit name, address and
platform) → the **Auto-deploy subscription updates** checkbox → **Save**. It is
off by default and set per machine. The machine's ⓘ window shows `Auto-deploy`
(on/off) and `Last auto-deploy` — when the last check ran and how it ended.

**When.** While the launcher runs: 30 seconds after it starts, then once an hour,
together with the local subscription refresh. It needs **Auto-update
subscriptions** on in Settings and the computer awake. The launcher does not have
to be connected to the machine.

**What it does,** for each machine with the checkbox:

1. Checks that the machine's daemon answers.
2. Refreshes the machine's subscriptions that are due: the interval set in the
   subscription, else the provider's, else the app's default. Only the machine's
   own profile is touched, not the local one.
3. If no subscription changed, stops there.
4. Rebuilds the machine's config the way **Save** in its Configurator does.
5. Sends it with the same chain as **Deploy**, when the config changed and the
   machine is in a quiet state: the config that was running matches the one the
   launcher had built before the refresh (nothing built by hand is waiting for a
   Deploy), the core is started and runs its last working config, the previous
   apply was not interrupted, and the core is not older than required (unless
   Deploy was told not to ask again for that version, §4.4). The core of the machine
   restarts for a moment, as with Deploy.

Otherwise nothing is sent, and the reason is in `Last auto-deploy`; the Deploy
dot keeps asking for a manual Deploy. A machine without a built config (never
configured) is skipped. If a subscription fails to download, the launcher tries
it again in 15 seconds and sends the config at the next hourly check.

**Notification** `Auto-deploy: <machine>`: "Config updated from subscriptions and
applied.", "Machine unreachable: …" or "Failed: …". A skipped check gives no
notification. A Configurator of that machine left open offers to reload the
changed profile instead of overwriting it.

**What it does not do.** The router does not refresh subscriptions by itself:
with the computer off or the launcher closed, the machine keeps the nodes of the
last deploy.

### 4.5 Observing a machine

| Tool | Source | What it shows |
|---|---|---|
| Proxy list | gRPC (`ProxyTransport`) | groups, node selection, latencies, balancer pool |
| Traffic profiler | gRPC streams (`SubscribeConnections`, `SubscribeDNSQueries`, `SubscribeStatus`) | connections and domains of the machine's **core**; a per-client breakdown instead of a per-process one |
| Host telemetry | admin REST | CPU, memory, storage, network of the **machine itself** |
| Resources | admin REST | the machine's resource store (rule-sets) |

The profiler and the telemetry window are **one instance per machine**: two machines
must be openable side by side, which is exactly why one looks at these. Re-opening
focuses the existing window instead of starting a second stream; an instance dies
with its channel (on Disconnect and on machine removal).

gRPC subscriptions survive Deploy/Start/Stop. Recreating the core instance on the
machine tears down server-side streams — the transport treats that as a normal
event: it resets its state, waits a couple of seconds and resubscribes until the
subscription is cancelled (`runResilientStream`). The profiler and the status keep
showing live data without the Disconnect/Connect ritual.

A machine has no per-process breakdown and cannot have one: `find_process` is off in
a router's config because traffic comes from network devices, not from processes of
this computer.

### 4.6 The Service window ([SPEC 161](../SPECS/161-F-C-MACHINE_SERVICE_WINDOW/SPEC.md))

One runbook for keeping a daemon running, the same for each remote machine and for this
computer (§2.3). It is not a reference sheet: the header gives the diagnosis, and the
window opens on the tab that needs attention.

**Header.** Platform and service (`OpenWrt · linux/arm64 · service sing-box-lxd
(procd)`; for a Linux machine a systemd/procd selector, stored in `init_system`), the
core version against the required one (`Core 1.14.2-lx.11 (required 1.14.3-lx.14 ⚠)`),
the state (`✅ answers · uptime 3 h` or `✖ Not answering for 12 min: <error>, N
attempts`), where the commands run (`Commands run via ssh root@192.168.10.1` / on this
computer) and links to the guides. The header follows the machine's heartbeat (locally —
a 5 s poll): run a restart in Terminal and it turns green on its own; there is no
Re-check button.

**Tabs.** A tab with something to fix carries a glyph (`✖ Not running`, `⚠ Core`,
`✖ Pairing`); the window opens on the first of them, otherwise on Not running.

| Tab | What it holds |
|---|---|
| Not running | from cheap to expensive: status → restart → the log (and what its lines mean) → boot the last working config once → reinstall the core. When the daemon answers, only restart and the log |
| Core | running vs required; for a Linux machine: download the core for the **machine's** platform into `~/Downloads` (checked against the release's `SHA256SUMS`), upload streamed over ssh (`scp` does not work on OpenWrt), check with the new binary, back up, swap, restart; folded: roll back, install from scratch, remove the service |
| Pairing | paired / not paired / certificate changed; mint an invite on the machine (`client add`), paste it, Pair; folded: who is trusted, revoke a client, plain-mode secret |
| Reference | paths (binary, service, state dir, `daemon.json`, last-good, log) — reported by the daemon, or marked `default`; the `daemon.json` keys; the live log window (while the daemon answers), `tail -f`, who holds the port |

**Commands.** Each step is a command field with ⧉ and ▶. The commands use the machine's
own paths from its last passport, and only the service name (`sing-box-lxd`) with
`restart/stop/start` — they never rebuild the service's command line, which may carry
local flags. ⧉ copies the command as is, to paste into your own ssh session; ▶ opens
Terminal on this Mac with `ssh <target> '<command>'` (`-t` when the command needs
`sudo`; a non-root ssh user gets `sudo` added). The upload step is the only one that
runs on this computer. A remote Windows machine gets copy-only commands for an elevated
PowerShell; a remote macOS or Windows machine gets no upload/swap steps — the core is
installed there with `lxd --service=install`. Dangerous steps (roll back, remove the
service, revoke a client, delete the state) are folded, labelled in red and confirmed.

The same recipes, for when the launcher is not at hand:
[TROUBLESHOOTING.md → Daemon](TROUBLESHOOTING.md#daemon). Fork guides:
[lxd-daemon](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lxd-daemon.md),
[openwrt-vpn-ssid](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/openwrt-vpn-ssid.md).

---

## 5. Remote in the Debug API ([SPEC 100](../SPECS/100-F-C-REMOTE_API_COVERAGE/SPEC.md))

The entire remote/daemon feature set is also available without the UI — through
the launcher's own Debug API (loopback + bearer). The full reference with
examples lives in [API.md](API.md); this section is about the principles.

- **Stateless addressing.** Every call names the machine explicitly —
  `/remote/machines/{id}/…`: registry and pairing, health, core
  Start/Stop/rollback, deploy, mirrors of the wizard state handles,
  observability, resources. The UI notion of the "active machine" (Connect on
  the Remote tab) does not affect working calls; the override itself is managed
  by the separate `/remote/ui*` handles and changes only what the Servers tab
  looks at.
- **Parity with the button.** Deploying via the API and via the Deploy button is
  the same `services.RemoteRegistry.Deploy` chain (§4.4).
- **Streams as snapshots.** `connections`, `dns/queries`, `logs` return a window
  (`?duration=…&max=…`), not an endless stream; SSE subscriptions are
  deliberately deferred.
- **Raw passthrough.** An arbitrary admin REST call (`…/raw/rest`) and an
  arbitrary gRPC call (`…/raw/grpc`, discovery via `GET /grpc/methods`) go
  **only** to the control channel of a paired machine, with its mTLS keys and
  pin from the registry. There are no requests to arbitrary addresses.
- **`/daemon/*` (darwin).** Status, pairing and engine of the local daemon, plus
  ready-made privileged command strings (`/daemon/commands`) — the API never
  executes them: "sudo only in your own terminal" applies here too.
- **Service window parity ([SPEC 161](../SPECS/161-F-C-MACHINE_SERVICE_WINDOW/SPEC.md)).** The fields the Service window reads are in the
  API too: the passport paths and the reach error in `/daemon/status`, `restart` and
  `client_list` in `/daemon/commands`, `ssh`/`init_system`/`core_warn_ack`/`passport`
  in the machine entry (`ssh` and `init_system` are writable via `PATCH`), and
  `core_required`/`core_outdated` in `…/health`. The recipes themselves are a pure
  function of those fields; there is no endpoint for them.
- **The `capabilities` manifest.** `GET /` reports which groups this build has:
  Win7 — no remote at all, non-darwin — no `/daemon/*`.

---

## 6. Boundaries and requirements

- **Classic does not change.** The same spawn, the same Clash API, the same behavior.
- **Daemon is macOS-only for now.** Its engine code is shared by the daemon
  platforms (`darwin || (windows && !386)`, §1); on Windows it stays closed until
  the service layer of [SPEC 141](../SPECS/141-F-N-DAEMON_MODE_WINDOWS/SPEC.md) and core v1.14.2-lx.2; Linux and Win7 compile
  stubs.
- **The core must support `lxd`** (`with_lx_command`). The pinned
  `constants.RequiredCoreVersion` includes that build (the current pin lives in `internal/constants/constants.go`).
  Check the feature boundary by running the binary (`sing-box lxd --help`), not by
  release number.
- **The root-owned copy needs core lx.12+.** With a launcher core below lx.12 (or of
  an unknown version) the launcher offers no install or copy command at all — such a
  core would point the plist back at the launcher's own file (lx.11: at the legacy
  layout) — and shows "Update the core first: Local tab → Download/Reinstall" instead
  (`service_state` `core_too_old`).
- **A remote config has no Clash API** by design — hence the gRPC sources for both
  the node list and the profiler.
