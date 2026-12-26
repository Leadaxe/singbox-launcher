# Daemon core engine and remote machines

**🌐 Language**: English | [Русский](DAEMON_AND_REMOTE.ru.md)

> When the daemon is down, its core is too old or pairing is lost — the recipes are in
> **[TROUBLESHOOTING.md → Daemon](TROUBLESHOOTING.md#daemon)**.
>
> Companion documents:
> - **[ARCHITECTURE.md](ARCHITECTURE.md)** — for developers: how both engines are built.
> - **[TRAFFIC_PROFILER.md](TRAFFIC_PROFILER.md)** — the profiler, including the per-machine instance.
> - **[API.md](API.md)** — the launcher's Debug HTTP API (not to be confused with the
>   daemon's admin REST); see its `/remote/machines*`, `/daemon/*` and raw passthrough sections.

---

## 1. Two core engines

The launcher can drive the core in two ways. The window, the tray, the keyboard
shortcuts and the Debug API work the same with both.

| | **Classic** | **Daemon (lxd)** |
|---|---|---|
| Platforms | Windows, macOS, Linux | macOS; Windows 10/11 x64 and arm64 |
| Default | yes | no, opt-in |
| How the core lives | child process `sing-box run` | inside the long-lived system service `sing-box lxd` |
| Control plane | Clash HTTP API | gRPC + admin REST |
| Applying a config | kill + restart the process | the core is swapped in place, without restarting the service |
| Privileges | macOS: a password on the first TUN start of a launcher session; root runs only the root-owned copy of the core (§2.2). Windows: administrator rights for TUN | once, at install time; nothing afterwards |
| Quitting the launcher | brings the VPN down | **leaves the VPN running** by default |
| Core requirement | an ordinary fork build | a build with the `lxd` command; the core the launcher downloads has it |

The server list is the same in both modes.

### 1.1 Where to switch it

**Local → ⚙ (connection settings) → LOCAL tab** — a Process / Daemon radio.
The radio expresses *intent*: choosing Daemon shows the command panel even before
pairing, and the engine actually switches once pairing is complete (the section's
status line reflects this). The engine can only be switched while the VPN is
stopped.

The **REMOTE** tab of the same window points the server list at another Clash API. It
does not depend on the engine.

---

## 2. Installing the service

On Windows the launcher installs the service itself, with one UAC prompt (§2.4). The rest
of this section and §2.1–2.2 are about macOS.

On macOS the launcher does not install the service itself. It prepares a ready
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
otherwise the launcher core. `--keep-copy` (core `1.14.1-lx.12` or newer) removes the plist and the
launchd job but leaves the copy and its `.install.json` in place — the classic TUN start
runs that copy (§2.2). **Remove all data…** offers the full uninstall without it, so
the copy goes away together with the data.

If the root-owned copy is intact and newer than the launcher core, it is not replaced with
an older one: install runs from the copy itself (`sudo <service-core> lxd
--service=install`), repairs the service and keeps the core.

`--service=install` takes no parameters: it picks a free loopback port itself
(19091+, or keeps the address of an existing installation), generates the secret,
forces mTLS on, and prints a **one-time invite** at the end.

After that, starting/stopping the VPN and applying configs need no password.

### 2.1 The service runs a root-owned copy of the core

launchd starts the service as root. The core in the app bundle and in the data folder
belongs to your user account: if the service ran that file, any program running as you
could replace it and get root on the next start. So the install command copies the core
into a root-owned place and points
`/Library/LaunchDaemons/com.leadaxe.sing-box-lxd.plist` at the copy:

| What | Where |
|---|---|
| Copy of the core | the flat file `/Library/PrivilegedHelperTools/sing-box-lxd` (`root:wheel 0755`); no service folder; the root process is named `sing-box-lxd` |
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
the service), 5 — not running (loaded state at launchd), 1 — error. The install
command may take up to ~20 s: the core waits up to 10 s for the old service to unload
and retries `bootstrap`. The copy lives outside the
launcher's data folder, so **Remove all data…** leaves the service in place and offers
its uninstall command through the copy.

### 2.2 The classic TUN start runs the same copy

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
away from the root shell.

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
| no daemon service | `sudo <launcher-core> lxd --service=copy` — only the copy and its `.install.json`, no plist, no launchd |
| the daemon service is installed | `sudo <launcher-core> lxd --service=install` — the §2 command; it refreshes the same copy and restarts the service |

After a core download the log gets a WARN with both sha256 values, and the next TUN
start shows the dialog. With a copy and no service, `<launcher-core> lxd --service=status`
exits with 4 (copy only).

### 2.3 The Service view of this computer

Local → ⚙ → **LOCAL**, Daemon engine: under the engine radio and **Stop VPN when
quitting the launcher** sits the same Service window a remote machine has (§4.6) — a
header and foldable sections:

| Section | What it holds |
|---|---|
| **Not running** | status, **restart**, "Load the service" when launchd does not run it, the log, the last working config |
| **Core** | **Install or update the service**, **Update** |
| **Pairing** | the invite field and **Pair**, a fresh invite, the daemon's address, the Bearer secret |
| **Reference** | paths, the keys of `daemon.json`, the command that shows the secret |
| **Suggested commands** | the daemon's own commands |
| **Uninstall** | removing the service; **Also wipe all daemon data** adds the daemon's data |

The header shows the state of the service (§2.1) and refreshes by itself every 5 s.

The view opens on the first section that needs attention. Locally the Core section has no
upload or swap steps: the launcher's core is downloaded on the **Local** tab,
and **Install or update the service** puts it into the protected copy (§2.1); Roll back is
not offered (the same install restores it), Remove leads to the Uninstall section.

On macOS a service whose core is `1.14.8-lx.52` or newer updates itself: the Core
section shows **Update**, the daemon downloads the new core and restarts the service, and
progress and the log are in the Daemon command row. A service with an older core, or
one installed without the update command, gets **Update** after one more **Install or
update the service** with a core of `1.14.8-lx.52` or newer. **Update** takes stable
releases only: while the launcher needs a pre-release core, the section offers **Install
or update the service** with the launcher's core instead. When the daemon's core is
older than the launcher needs, ⚙ next to the core status on the dashboard gets a
yellow dot. After **Update** the service's core can be newer than the launcher's own
core; a manual reinstall from Terminal with the launcher's core then puts the older
core back, so download the new core on the **Local** tab first.

### 2.4 The service on Windows

On Windows 10/11 x64 and arm64 the daemon is the Windows service `sing-box-lxd`. The
VPN then needs no administrator rights for the launcher and starts before sign-in.

**Install.** In Process mode with TUN on, the launcher asks for administrator rights when
it starts (Settings → **Ask for administrator rights at start when TUN is enabled**). If
you decline or turn this off, Start shows the **TUN needs administrator rights** dialog
with **Install service**. One UAC prompt installs the service; the launcher pairs with it
by itself, switches the engine to Daemon and starts the VPN. The same install is in Local → ⚙ → **LOCAL** → **Core**.

**Rights.** The steps that change the service — install, start, restart, a fresh invite,
uninstall — have the button **Run as administrator**: the launcher runs the shown command
with one UAC prompt and waits for the result. The command can also be copied and run in
PowerShell as administrator:

```powershell
& '<launcher-core>' lxd --service=install --invite-name singbox-launcher-<user>
```

A command run by hand prints the invite; paste it into **Pairing** (§3).

| What | Where |
|---|---|
| Protected copy of the core | `C:\Program Files\sing-box-lxd\sing-box-lxd.exe` — the service runs only this file, your account cannot change it |
| Data and settings of the daemon | `C:\ProgramData\sing-box-lxd\state` |
| Log of the daemon | `C:\ProgramData\sing-box-lxd\logs\lxd.log` |

After a core download the launcher shows **Core updated — update the daemon service**: the
service keeps the old copy until **Run as administrator** installs the new one.

**System proxy.** The service runs under another account and cannot set the proxy for you,
so in Daemon mode the launcher sets it in your profile. It clears it on Stop, when the
service is uninstalled, on Unpair and when the engine goes back to Process.

**Classic as administrator.** A launcher started as administrator in Process mode runs the
core from the same protected copy. There is no copy, or it is older than the launcher's
core — a dialog offers to make it. **Run anyway** starts the launcher's own core until the
launcher is closed. The log of such a start is
`C:\ProgramData\sing-box-lxd\logs\classic.log`.

> ⚠️ With **Run anyway** any program under your account can replace the core file and get
> administrator rights on the next start. Make the protected copy instead.

The Windows 7 build has no daemon mode.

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

**How to connect a machine:**

1. **Install the core with the `lxd` service on the machine.** A router with OpenWrt:
   the [installer](https://github.com/Leadaxe/sing-box-lx/blob/lx/scripts-lx/openwrt/README.md) does it with one command and adds a
   separate Wi-Fi network that goes through the VPN; the main network stays as it was. A
   server with Linux: [the setup by steps](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lxd-daemon.md#8-linux--setup-approaches).
2. **Get an invite**, a line `address#fingerprint#code`. The OpenWrt installer prints it at
   the end; on another machine run `sudo sing-box lxd client add`.
3. **Add the machine.** On the **Remote** tab press **Add**, paste the invite, choose
   the platform and the architecture, press **Add**.
4. **Send the settings.** Open the Configurator of the machine, add servers and rules. For
   a router enter the [values the installer printed](https://github.com/Leadaxe/sing-box-lx/blob/lx/scripts-lx/openwrt/README.md#2-upload-the-production-config).
   Save, then press **Deploy** and **Start** in its row.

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

**⚙ — the machine's Service window.** Next to ⓘ (what the daemon says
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
same choice.** "Configure" opens the wizard on that machine's profile, and Deploy in the same row
ships that machine's own config, so a config built for one machine cannot be sent to
another.

### 4.2 The registry entry

The machine registry is `bin/remote-daemons.json`. An entry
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
| `passport` | the last daemon passport (`version`, `executable`, `log_path`, `listen`, `tls`, `seen_at`) — the Service window's paths stay known when the daemon is down. Rewritten only when it changes or every 10 min |
| `state_dir` | the daemon's state directory on the machine |
| `auto_deploy_subscriptions` | the **Auto-deploy subscription updates** checkbox (§4.4a) |
| `last_auto_deploy` | when the last auto-deploy check ran and how it ended |
| `left_out` | the rules the last build of the machine's config left out because of their target, and the sha256 of that config |
| `built` | what the machine's config was built from: the sha256 of the config and the fingerprint of the settings. When the saved settings differ, **Deploy** has an orange dot, also after a restart of the launcher, and builds the config before sending it |

The row shows `goos`/`goarch`, and the machine's config is built for the same pair.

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

Installs of old versions may still have one profile for all machines
(`wizard_states/remote/state.json` and `bin/remote-config.json`). It moves to the machine
when exactly one is paired; with several, the files stay in place and the log gets a
warning.

### 4.4 Deploy

Deploy ships more than JSON. Before sending, the resources the config references are
collected — local rule-sets (`route.rule_set` entries of `type: local` whose path
points into `/resources/`) — and travel into the machine's resource store before the
config.

The config is adapted for the daemon before it is sent: relative paths the core
writes itself (`cache_file`) are made absolute against the daemon's directory (the
daemon starts with `cwd=/`), and `experimental.clash_api` is stripped — a machine's
config has no Clash API by design.

Delivery is the admin REST call `POST /admin/apply`: the daemon validates the config
**in a subprocess** before touching the running instance, and automatically rolls
back to the last working config if the new one fails to start. Start/Stop go through
`/admin`.

**An older core on the machine.** If the machine's core is provably older
than the one this launcher builds configs for, Deploy
asks first: the old core may reject the config, and then it rolls back to the last
working one. The dialog offers **How to update** (the Service window, section Core),
**Deploy anyway** and **Cancel**, and a "Don't ask again for lx.N on this machine"
checkbox that stores the version in `core_warn_ack`. Once the machine runs another
version the warning returns. Deploy is never refused; an unknown version (a dev build,
an upstream core) gives no warning.

Deploy through the Debug API does the same as the button.

### 4.4a Auto-deploy subscription updates

A machine's subscriptions do not refresh on the machine: the daemon has no
subscription parser, and the router on its own keeps the nodes of the last
Deploy. The launcher on your computer can do it for the machine.

**Where.** The machine's row on the Remote tab → **✎** (Edit name, address and
platform) → the **Auto-deploy subscription updates** checkbox → **Save**. It is
off by default and set per machine. The machine's ⓘ window shows `Auto-deploy`
(on/off) and `Last auto-deploy` — when the last check ran and how it ended.
`Left out of the config` lists the rules the last build left out because their
target is a subscription node, is switched off or no longer exists.

**When.** While the launcher runs: 30 seconds after it starts, then once an hour,
together with the local subscription refresh. It needs **Auto-update
subscriptions** on in Settings and the computer awake. The launcher does not have
to be connected to the machine.

**What it does,** for each machine with the checkbox:

1. Checks that the machine's daemon answers.
2. Refreshes the machine's subscriptions that are due: the interval set in the
   subscription, else the provider's, else the app's default. Only the machine's
   own profile is touched, not the local one.
3. Stops there if there are no new servers, no newly downloaded rule set and no
   config waiting to be sent from an earlier check.
4. Rebuilds the machine's config the way **Save** in its Configurator does. If the
   core rejects the new config, the previous file is put back and nothing is sent.
5. Sends it with the same chain as **Deploy**, when the config changed and the
   machine is in a quiet state: the config that was running matches the one the
   launcher had built before the refresh (nothing built by hand is waiting for a
   Deploy), the core is started and runs its last working config, the previous
   apply was not interrupted, and the core is not behind the last one of its line, §4.6 (unless
   Deploy was told not to ask again for that version, §4.4). The core of the machine
   restarts for a moment, as with Deploy.

Otherwise nothing is sent, and the reason is in `Last auto-deploy`; the Deploy
dot keeps asking for a manual Deploy. A machine without a built config (never
configured) is skipped. If a subscription fails to download, the launcher tries
it again in 15 seconds and sends the config at the next hourly check.

**Notification** `Auto-deploy: <machine>`: "Config updated from subscriptions and
applied.", "Machine unreachable: …" or "Failed: …". A skipped check gives no
notification. A Configurator of that machine left open does not ask anything: its
Save keeps the fresh servers.

**What it does not do.** The router does not refresh subscriptions by itself:
with the computer off or the launcher closed, the machine keeps the nodes of the
last deploy.

### 4.5 Observing a machine

| Tool | Source | What it shows |
|---|---|---|
| Proxy list | gRPC | groups, node selection, latencies, balancer pool |
| Traffic profiler | gRPC streams | connections and domains of the machine's **core**; a per-client breakdown instead of a per-process one |
| Host telemetry | admin REST | CPU, memory, storage, network of the **machine itself** |
| Resources | admin REST | the machine's resource store (rule-sets) |

The profiler and the telemetry window are **one instance per machine**: two machines
must be openable side by side, which is exactly why one looks at these. Re-opening
focuses the existing window instead of starting a second stream; an instance dies
with its channel (on Disconnect and on machine removal).

The profiler and the status survive Deploy, Start and Stop: the launcher reconnects to
the machine's streams by itself in a couple of seconds, no Disconnect/Connect needed.

A machine has no per-process breakdown and cannot have one: `find_process` is off in
a router's config because traffic comes from network devices, not from processes of
this computer.

### 4.6 The Service window

One runbook for keeping a daemon running, the same for each remote machine and for this
computer (§2.3). It is not a reference sheet: the header gives the diagnosis, and the
window opens on the section that needs attention.

**Header.** Platform and service (`OpenWrt · linux/arm64 · service sing-box-lxd
(procd)`; for a Linux machine a systemd/procd selector, stored in `init_system`), the
core version against the required one (`Core 1.14.2-lx.11 (required 1.14.3-lx.14 ⚠)`),
the state (`✅ answers · uptime 3 h` or `✖ Not answering for 12 min: <error>, N
attempts`), where the commands run (`Commands run via ssh root@192.168.10.1` / on this
computer) and links to the guides. The header follows the machine's heartbeat (locally —
a 5 s poll): run a restart in Terminal and it turns green on its own; there is no
Re-check button.

**Tabs.** A section with something to fix carries a glyph (`✖ Not running`, `⚠ Core`,
`✖ Pairing`); the window opens on the first of them, otherwise on Not running.

| Section | What it holds |
|---|---|
| Not running | from cheap to expensive: status → restart → the log (and what its lines mean) → boot the last working config once → reinstall the core. When the daemon answers, only restart and the log |
| Core | running vs required; for a Linux machine: download the core for the **machine's** platform into `~/Downloads` (checked against the release's `SHA256SUMS`), upload streamed over ssh (`scp` does not work on OpenWrt), check with the new binary, back up, swap, restart; folded: roll back, install from scratch, remove the service |
| Pairing | paired / not paired / certificate changed; mint an invite on the machine (`client add`), paste it, Pair; folded: who is trusted, revoke a client, plain-mode secret |
| Reference | paths (binary, service, state dir, `daemon.json`, last-good, log) — reported by the daemon, or marked `default`; the `daemon.json` keys; the live log window (while the daemon answers), `tail -f`, who holds the port |
| Suggested commands | the commands the daemon itself offers |

**Cores 1.14 and 1.15.** The launcher installs core 1.15 on this computer, a machine may
stay on 1.14: its configs are written for the core it runs, auto-deploy included, and it
counts as old only behind the last 1.14 core (`1.14.11-lx.61`). **Update** of the daemon
does not take a machine to a pre-release of another line. To move it, open Core →
**Move to core …**: the same steps, but the check covers only the build of the core, since
core 1.15 cannot read a config with a WARP (MASQUE) server written for 1.14. Press
**Deploy** right after the swap: until then the VPN of the machine may not work. The same
goes for Roll back to 1.14.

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

## 5. Remote in the Debug API

The entire remote/daemon feature set is also available without the UI — through
the launcher's own Debug API (loopback + bearer). The full reference with
examples lives in [API.md](API.md); this section is about the principles.

- **Stateless addressing.** Every call names the machine explicitly —
  `/remote/machines/{id}/…`: registry and pairing, health, core
  Start/Stop/rollback, deploy, mirrors of the wizard state handles,
  observability, resources. The UI notion of the "active machine" (Connect on
  the Remote tab) does not affect working calls; the override itself is managed
  by the separate `/remote/ui*` handles and changes only whose
  server list the launcher shows.
- **Parity with the button.** Deploying via the API and via the Deploy button is
  the same chain (§4.4).
- **Streams as snapshots.** `connections`, `dns/queries`, `logs` return a window
  (`?duration=…&max=…`), not an endless stream.
- **Raw passthrough.** An arbitrary admin REST call (`…/raw/rest`) and an
  arbitrary gRPC call (`…/raw/grpc`, discovery via `GET /grpc/methods`) go
  **only** to the control channel of a paired machine, with its mTLS keys and
  pin from the registry. There are no requests to arbitrary addresses.
- **`/daemon/*` (macOS, Windows).** Status, pairing and engine of the local daemon, plus
  ready-made privileged command strings (`/daemon/commands`) — the API never
  executes them: "sudo only in your own terminal" applies here too.
- **Service window parity.** The fields the Service window reads are in the
  API too: the passport paths and the reach error in `/daemon/status`, `restart` and
  `client_list` in `/daemon/commands`, `ssh`/`init_system`/`core_warn_ack`/`passport`
  in the machine entry (`ssh` and `init_system` are writable via `PATCH`), and
  `core_required`/`core_outdated` in `…/health`.
- **The `capabilities` manifest.** `GET /` reports which groups this build has:
  Windows 7 — no remote at all, Linux and Windows 7 — no `/daemon/*`.

---

## 6. Boundaries and requirements

- **Daemon mode: macOS and Windows 10/11 x64 / arm64.** Linux and Windows 7 have only
  Process.
- **The core must have the `lxd` command.** The core the launcher downloads has it. For a
  core of your own, `sing-box lxd --help` shows whether it does.
- **The protected copy needs a core not older than `1.14.1-lx.12` on macOS and
  `1.14.2-lx.2` on Windows.** With an older core, or one of an unknown version, the
  launcher offers no install or copy command and shows "Update the core to v… first:
  Local tab → Core" instead.
- **A remote config has no Clash API** by design — hence the gRPC sources for both
  the node list and the profiler.
