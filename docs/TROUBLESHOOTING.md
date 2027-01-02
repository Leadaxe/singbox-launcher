# Troubleshooting

Known problems and where their solutions live. Setting up from scratch — download,
the core, a subscription, Start — is the [README quick start](../README.md#quick-start);
quick first checks are in the [README troubleshooting table](../README.md#troubleshooting);
build problems on Linux are in [BUILD_LINUX.md](BUILD_LINUX.md#troubleshooting).

Most answers start with the logs. **Diagnostics → Log window** shows the launcher's
own log (**Internal**), the core's output (**Core**) and the Clash API client (**API**);
**Logs folder** opens the files themselves (`sing-box.log` is the core).

Russian version: [TROUBLESHOOTING.ru.md](TROUBLESHOOTING.ru.md).

## All platforms

### The window stops responding

After about 30 s of a frozen window the launcher writes `ui-freeze-<date-time>.txt` to the logs folder (Diagnostics → **Logs folder**).
Attach that file and the main log to the issue — it shows what the window was waiting for.

### The core does not start, the log says `FATAL`

Start fails, or the core stops right after it, and the **Core** tab of the log window
(or `sing-box.log`) has a line with `FATAL` or `start service:`. The text after it is
the cause; the frequent ones:

- **`default outbound not found: proxy-out`** (or `auto-proxy-out`, another group),
  **`dependency[X] not found for outbound[Y]`**, **`outbound detour not found`**.
  The config points at a group, node or server that is not in it. Typical
  causes: a group got no nodes at all (the subscription came back empty or failed, or
  a filter left nothing), a Direction or node that a rule or another node refers to was
  removed, or `config.json` was edited by hand or taken from another program. The launcher guards
  against all of these when it builds the config: a group's default
  that is not in its list is dropped, an empty Directions list is refilled from the
  template, a hop through a missing node is removed. So first update the launcher.
  Then open **Configurator**: check on **Sources** that the subscription brings
  nodes, on **Directions** that each group has members, and press **Save** — the
  config is rebuilt from your settings. Editing `config.json` by hand does not help:
  it is regenerated on every build.
- **`listen tcp 127.0.0.1:9090: bind: address already in use`** (on Windows:
  `Only one usage of each socket address … is normally permitted`). The Clash API port
  is taken — usually by another VPN client (Clash, v2rayN, Hiddify, another sing-box)
  or by a second copy of the launcher. Close it, or move the launcher to another
  port: Configurator → **Settings** → **Clash API address** (for example
  `127.0.0.1:9091`) → **Save**. The same error on `7890` is the local proxy port —
  **Proxy-in listen port** on the same tab.
- **`initialize outbound[…] <type>[<name>]: …`** — the core rejected one node. The
  launcher turns such nodes off by itself and starts without them: a banner
  `1 server disabled` with a **Show** button appears over the node list. If the
  banner keeps growing, the link format is not supported by this core — open an
  issue with the link (without the password/uuid).

If the line says something else, attach `sing-box.log` and the launcher log to an
issue.

### "The config was not built": Default direction is not available

The chosen Default direction cannot be used — it is a subscription node, switched off
or missing — and `proxy-out`, which would replace it, is switched off or missing too.
Switch `proxy-out` or the chosen Direction on (Configurator → **Directions**) or choose
another Default direction (**Rules**), then **Save**. Until then the previous
`config.json` is used; if there was none, the VPN does not start.

### `x509` and other certificate errors

A subscription does not update, nodes fail, and the log has a certificate error. What
the text says:

- **`certificate has expired or is not yet valid`** — almost always the clock. Turn on
  automatic time and time zone in the system; the date matters as much as the time.
- **`x509: certificate signed by unknown authority`** — the certificate is not
  trusted. Two causes:
  1. Something between you and the server substitutes certificates: HTTPS scanning in
     an antivirus (Kaspersky "Scan encrypted connections", ESET "SSL/TLS filtering"
     and the like) or a corporate proxy. Exclude `singbox-launcher` and `sing-box`
     from that scanning, or turn it off, and check again.
  2. The system's root certificates are outdated (an old Windows without updates).
     Configurator → **Settings** → **TLS root certificate store**: `mozilla` or
     `chrome` use the bundles built into the core instead of the system store. The
     default `system` is the right choice when the system is up to date, and it is
     the only one that accepts an antivirus' own certificates.
- **`x509: cannot validate certificate for 1.2.3.4 because it doesn't contain any IP
  SANs`**, **`certificate is valid for example.com, not 1.2.3.4`** — the node has no
  SNI, the server address is an IP, and that IP was sent as the server name. The link
  needs `sni=<domain from the server's certificate>` (`serverName` in Xray JSON); ask
  the provider for a corrected link, or add `sni=` to it and add the node again.
  `certificate is valid for A, not B` with a domain on both sides means the `sni` in
  the link is wrong. `insecure=1` (`allowInsecure=1`) in the link switches the check
  off — only if you accept that anyone in the middle can read the traffic.

REALITY nodes fail differently — see the next section.

### A REALITY node shows "Error", the core log says `reality verification failed`

The test of VLESS/Trojan nodes with `security=reality` shows "Error" while `direct-out`
answers. On the **Core** tab of the logs window there are lines like
`open connection to … using outbound/…: reality verification failed`, and they arrive
fast (hundreds of milliseconds), with no timeout.

What it means: the server is reachable and the TLS handshake completed, but the server
did not recognise the client as its own. REALITY does not drop the connection in that
case; it silently serves the real certificate of the camouflage site (`sni` from the
link) — by design, so the server cannot be told apart by the shape of its refusal.
That is why all the causes below look the same in the log.

**System certificates and the "TLS root certificate store" setting have nothing to do
with it.** For REALITY the core checks its own signature and verifies the camouflage
certificate against the OS system store regardless of that setting. Outdated system
certificates would give a different error — `x509: certificate signed by unknown
authority`. If the node started working after changing that setting, something else
helped: the launcher rebuilt the config and restarted the core, or a temporary network
state passed (see item 5).

What to check, in order:

1. **The node's fingerprint.** Xray v26.9.8 and later accept only a ClientHello carrying
   the post-quantum `X25519MLKEM768` key share. `chrome` (and every `chrome_*`) carries
   it, and with the core shipped in launcher 1.6.2+ (sing-box-lx ≥ 1.14.1-lx.3) so do
   `firefox` (Firefox 148) and `safari` (Safari 26.3). `ios`, `android`, `edge`, `360`,
   `qq` do not and are rejected by such servers; `random` and `randomized` pass only
   some of the time. Quick check — set the node to `chrome`: if it works, this is the
   cause.
2. **Launcher and core version.** On an old core the same symptom comes from
   `firefox`/`safari` (before 1.6.2) and from the client-version cutoff `minClientVer`,
   which Xray enables by default since v26.7.11. Update the launcher — the core ships
   with it.
3. **Link parameters.** `pbk` (public key) and `sid` (short id) must match the server.
   If the link was reissued, the old one fails exactly this way.
4. **Clock.** The server may reject clients whose time differs too much. Turn on
   automatic time and time zone in the system.
5. **Network.** Test the same node through another network, e.g. a phone hotspot. An
   ISP may temporarily (for 1–2 minutes) break connections to a given address after a
   series of failed attempts; frequent back-to-back tests prolong that state, so pause
   between checks.

If the link works for someone else on a current version and not for you, the cause is
on your side (items 1, 2, 4, 5), not on the server.

### A node through a `detour` does not work, the same server works directly

A node whose **Detour** is another node (a relay — a subscription node, WARP, any
selector) shows "Error", while nodes on the same server without a detour work, and so
does the relay itself. On the **Core** tab of the logs window there are lines like
`open connection to … using outbound/…[<node>]: context deadline exceeded` (after about
15 s) or `unexpected HTTP response status: 502` (a WebSocket relay behind a CDN).
Typical for REALITY and other nodes whose SNI is not their server's name (`sni` of a
camouflage site, a WARP SNI, an IP server with a name).

What it means: the relay sniffs the first handshake packet and sends the connection to
the host named by its SNI instead of the node's server — for REALITY that is the
camouflage site (`gateway.icloud.com:<node port>`), where nothing answers. This is a
relay-side setting (Xray sniffing with `destOverride` and no `routeOnly`), the node and
its server are fine.

The fix is the core's sniff guard (core `1.14.4-lx.34` and newer):
Configurator → **Settings** → section **Sniff guard**: **TLS method** — `Record fragment`
(the default) — and **QUIC method** for MASQUE, Hysteria2, TUIC and other QUIC nodes;
keep **Only nodes with a masked SNI** on. **Save** — the config is rebuilt and the core
restarted. Up to core `lx.33` the core split the ClientHello of such nodes by itself;
since `lx.34` only this block does, and a config without it leaves the node unprotected.

If there is no **Sniff guard** section on **Settings**, the template in use is older than
the launcher. After an update the template shipped with the launcher replaces the old
one on the first start; if the section is still missing (a dev build, a template put into
the data folder by hand), **Settings → Storage** shows which file is read: remove
`wizard_template.json` from the data folder's `bin/` and restart — the launcher takes
the shipped template or downloads a fresh one. Then reopen the Configurator and Save.

### Downloading the core, `wintun.dll` or translations hangs or fails

Everything the launcher downloads comes from GitHub (the core from
[sing-box-lx releases](https://github.com/Leadaxe/sing-box-lx/releases)); `wintun.dll`
comes from wintun.net. When the direct download fails, the core is retried through two
GitHub mirrors (`ghfast.top`, `gh-proxy.com`) and `wintun.dll` through this project's
repository — so a slow or stuck progress bar is often the mirrors being tried one by
one, each with its own timeout.

If it still fails, the dialog names the reason and shows a link and the folder the
file belongs in. A note about GitHub limiting anonymous requests means the current
VPN node's address has used up the limit: wait about an hour or switch nodes. To do it
by hand, on any network where GitHub opens:

- **Core** — the **Local** tab shows the version it needs (for example `Download v1.14.4-lx.35`).
  From that release take the archive for your system (`windows-amd64`,
  `darwin-arm64`, `linux-amd64`, …), unpack it and put `sing-box` (`sing-box.exe`)
  together with `libcronet.*`, if the archive has it, into the folder from the dialog.
- **`wintun.dll`** — the archive from wintun.net, the `bin/amd64/wintun.dll` file
  (`arm64` on ARM).
- **Windows: avoid downloads altogether.** The installer and the
  `singbox-launcher-<version>-win64-full.zip` archive already contain the core,
  `wintun.dll`, the template and Mesa3D — nothing is downloaded on first launch.

### The interface is in English

The Russian translation is a separate file downloaded from GitHub; English is built in.
**Settings → Language**: pick **Русский**. If the list has only English, press the download button
next to it (*Download translations*), then pick the language and restart the launcher.
After a launcher update the translation is refreshed by itself in the background on the
first start, and new strings appear after the next restart. If GitHub does not open, the
download dialog shows the link to `ru.json` and the folder to save it in.

Rule presets, template settings and their hints come from the template and stay in
English.

### Naive nodes are missing from the config

`naive+https://` / `naive+quic://` nodes are dropped from the built config, and the
launcher log has `sing-box core needs libcronet.dll next to the binary — re-download the
core to get it` (`libcronet.dylib` / `libcronet.so` on macOS / Linux). The naive
protocol needs the cronet library next to the core. **Local** → **Download** reinstalls
the core together with it; when copying the core by hand, copy `libcronet.*` from the
same archive too.

### A WireGuard / WARP `.conf` or an Amnezia `vpn://` link adds nothing

- **`.conf`** — paste the **text** of the file (the `[Interface]` and `[Peer]` blocks)
  into **Sources**, or use **Add from file**; a file path is not a link. WARP configs
  made by third-party generators are ordinary WireGuard configs and go the same way.
- **`vpn://`** — only the WireGuard / AmneziaWG part of an Amnezia profile is imported.
  A profile made for OpenVPN, Cloak or XRay has no such part, and the error lists the
  containers it does have; export a WireGuard/AmneziaWG profile from Amnezia instead.

Details: [Protocols.md — input forms that are not links](Protocols.md#input-forms-that-are-not-links).

### An OpenVPN profile (`.ovpn`) is not accepted

The error window names the reason; when the profile was opened with
**Load .ovpn file…**, its title is "The profile was not loaded". If the profile came from
a subscription, there is no window: the subscription shows an update error, its previous
servers stay, and the reason is on the **Overview** tab of the subscription's window, under
"Why nodes were rejected:", and on the **Final** tab.

| The message begins with | Why | What to do |
|---|---|---|
| `TAP profiles are not supported, only TUN` | The profile joins the remote network as if by cable (`dev tap`); the core carries IP traffic only | Ask the administrator for a TUN profile |
| `The profile refers to a separate file: …` | A certificate or key lies in a file next to the profile, not inside it | Open **Add server** → OpenVPN, enter the address and choose the files with **From file…** next to the certificate and key fields; or ask for a profile with the certificates inside |
| `The private key is protected by a passphrase` | The core cannot open such a key | Remove the passphrase: `openssl pkey -in client.key -out client-plain.key`, put the result into the `<key>` block of the profile and add it again |
| `PKCS#12 keys are not supported` | The certificate and key are packed into one `.p12` / `.pfx` file | Unpack it: `openssl pkcs12 -in client.p12 -nodes`, put the parts into the `<ca>`, `<cert>` and `<key>` blocks and remove the `pkcs12` line |
| `The profile uses XOR obfuscation (scramble)` | The server expects masked packets; the core does not support that | Ask the provider for a profile without `scramble` |
| `The profile asks for a one-time code` | The profile has `static-challenge`: a code on every connection, which the launcher cannot ask for | Ask the administrator for a profile without a one-time code |
| `This is a server profile, a client one is needed` | The server's own configuration file was taken | Take the client profile: it has the lines `client` and `remote` |
| `The profile has more than one of tls-auth, tls-crypt and tls-crypt-v2` | Only one of them can be used | Leave the block that the server uses, delete the rest |
| `The profile is damaged: line …` | A block or a quote is opened and never closed, usually because the file was cut short | Download or copy the profile again |
| `Required field ifconfig is missing` | A static key profile (`secret`) without the addresses of both sides | Ask for the full profile with the `ifconfig` line |
| `This file is not an OpenVPN profile.` | Another file was chosen in **Load .ovpn file…** | Choose the `.ovpn` file |

### An OpenVPN server asks for a username and password

The profile says that the server signs in by username and password but does not contain
them, or names a separate file with them. Such a profile is added with the warning "The
profile asks for a username and password"; the server will refuse the connection until
they are filled in.

- **The server is already added** — fill in **Username** and **Password** on the
  **Settings** tab of its window in **Sources**, then **Save**.
- **The server is in a subscription** — edits there last until the next update of the
  subscription. Choose **Duplicate to servers** in the server's menu, fill in the copy and
  turn it on.
- **You are filling in Add server → OpenVPN** — **Load .ovpn file…** shows "The profile
  asks for a username and password. Enter them below."

Many providers issue a separate username and password for manual setup, not the ones for
the account on their site.

Details: [Protocols.md — OpenVPN profile](Protocols.md#openvpn-profile-ovpn).

### Hand edits to `config.json` disappear

`config.json` is rebuilt from the Configurator's settings on every Save, subscription
update and rebuild, so edits made in the file are lost — and the **Final** tab shows the
result read-only for the same reason. Make the change where it lives: nodes in
**Sources**, groups in **Directions**, routing in **Rules** (the rule's **JSON** tab
takes any sing-box rule), DNS in **DNS**, the TUN, the local proxy inbound
(**Enable proxy-in**) and the ports in **Settings**. What the other tabs do
not offer goes to **Mixins** (since 2.5.0): your own edits of the finished config that
survive every rebuild — see [MIXINS.md](MIXINS.md).

## Linux

### A password is asked when the VPN starts, stops, or the network changes

Desktop with `systemd-resolved`: sing-box sets the DNS of the TUN interface through
`resolvectl`, and Polkit authorizes each D-Bus action separately — so the number of
prompts is not fixed. `CAP_NET_ADMIN` on the binary does not help — the check happens in
`systemd-resolved`. The core asks for six actions:

- `org.freedesktop.resolve1.set-dns-servers`
- `org.freedesktop.resolve1.set-domains`
- `org.freedesktop.resolve1.set-default-route`
- `org.freedesktop.resolve1.set-dns-over-tls` — on start (core `1.14.4-lx.37` and newer,
  from upstream sing-tun)
- `org.freedesktop.resolve1.revert` — on stop
- `org.freedesktop.resolve1.flush-caches` — on a network change (core `1.14.4-lx.24` and
  newer, from upstream sing-tun)

A user-contributed recipe (a dedicated group plus a narrow Polkit rule for exactly these
actions) is in [issue #126](https://github.com/Leadaxe/singbox-launcher/issues/126). A rule
made from the original four-action version keeps asking on network changes and on start until
`flush-caches` and `set-dns-over-tls` are added to its allowlist; Polkit reloads rules on its own, no new login is
needed. It is a system-level change made by the administrator; the launcher does not
install it, and the project has not verified it on other distributions.

### The VPN starts, TUN and routes are up, but nothing loads; `gvisor` works

Desktop with `firewalld` (or another host firewall with a default-deny `INPUT`
policy). The `system` TUN stack forwards TCP through a local listener: packets come in
from the synthetic TUN peer (`172.16.0.2`) to the TUN address (`172.16.0.1`), and the
firewall treats that as a new inbound connection and drops it. `gvisor` does not use the
host path, so it is unaffected. Confirmed on openSUSE in
[issue #129](https://github.com/Leadaxe/singbox-launcher/issues/129).

The narrow fix, as root (the addresses must match the TUN in your `config.json`):

```bash
firewall-cmd --permanent --zone=public \
  --add-rich-rule='rule family="ipv4" source address="172.16.0.2/32" destination address="172.16.0.1/32" protocol value="tcp" accept'
firewall-cmd --reload
```

`--reload` replaces runtime-only firewall settings; a runtime-only check without
`--permanent` and without `--reload` is enough to test.

Without touching the firewall: Wizard → Settings → "TUN auto redirect (Linux)". It emits
sing-box `auto_redirect`, which routes TCP into the core with nftables (or iptables) rules
instead of the local forwarder, so the firewall never sees that connection. It is on by
default for this computer (off for remote machines) and needs `auto_route` plus nftables or
iptables on the host; confirmed on the same openSUSE setup in issue #129. If it is off in
your profile, turn it on and press Start again. "TUN stack" → `gvisor` (`go` on core 1.15 and
newer) also works, at the cost of CPU and throughput.

### Start asks for Linux capabilities again and again

TUN on Linux needs the `cap_net_admin` and `cap_net_bind_service` capabilities **on the
core** (`sing-box` in the data folder's `bin/`), not on the launcher. When they are
missing, Start shows *Linux capabilities required* with the exact command — run it as
shown, the path in it is the one your install uses:

```bash
sudo setcap 'cap_net_admin,cap_net_bind_service=+ep' <path to the core>/sing-box
```

It has
to be repeated after every core update: writing a new file removes the capabilities.
If the command succeeds and the dialog comes back anyway, the core lies on a partition
mounted `nosuid` (often `/home`), where file capabilities are ignored. Then either run
the launcher with `sudo`, or point it at a core on another partition with the
`SINGBOX_LAUNCHER_CORE` environment variable (see
[README — where data lives](../README.md#where-data-lives)).

## macOS

### A server in the local network does not answer, other servers work

macOS 15 and later let a program reach the local network only with permission: **System
Settings → Privacy & Security → Local Network**. The core started by the launcher counts
as the launcher. Without the permission the connection breaks at once and nothing leaves
the Mac, although the same core started from Terminal connects: macOS does not restrict
programs started there.

1. Turn on **Sing-Box Launcher** in that list. If it is already on, turn it off and on
   again, quit the launcher and open it.
2. macOS does not restrict programs that run as root either. With TUN on, or through the
   launcher's service, the core runs as root and needs no permission.

### TUN is up, but DNS queries go past the tunnel

The system resolver (`mDNSResponder`) sends queries to the network's DNS servers through
a route scoped to the physical interface (`en0`), not through the routes `auto_route`
puts on the TUN. The queries never enter the TUN, so "DNS hijack" does not see them: they
go straight to the network's resolver (usually the router or the provider). Connections
themselves are routed into the TUN. What breaks: DNS leaks to the local resolver, DNS
rules and the fake-IP preset do not apply, and if that resolver answers blocked domains
with a stub address, the site does not open even with the VPN on. Domain rules keep
working only through "Protocol and domain detection" (sniffing).

This is how macOS treats a process without a Network Extension; the core cannot change it
from the routing table. Background:
[sing-box-lx#12](https://github.com/Leadaxe/sing-box-lx/issues/12).

Workaround: point the system DNS at an address inside the TUN subnet other than the TUN
address itself. There is no scoped route for it, so queries follow the TUN route and DNS
hijack picks them up. With the default TUN address `172.16.0.1/30` that is `172.16.0.2`.
Note the current DNS first, then switch:

```bash
networksetup -getdnsservers Wi-Fi
```

```bash
networksetup -setdnsservers Wi-Fi 172.16.0.2
```

When the VPN is off, put the DNS back, otherwise the Mac is left without name resolution.
`Empty` returns the DNS the network hands out; if `-getdnsservers` listed servers set by
hand, pass them instead:

```bash
networksetup -setdnsservers Wi-Fi Empty
```

Service names are listed by `networksetup -listallnetworkservices`; with both Wi-Fi and
Ethernet, set each one. The launcher does not change the system DNS by itself.

## Windows

### Start shows “TUN needs administrator rights”

The launcher runs without administrator rights (no UAC prompt at start), and TUN
creates a network adapter and changes routes, which Windows allows only to
administrators. The dialog offers:

- **Install service** (Windows 10/11 x64 and arm64) — one UAC prompt installs the
  `sing-box-lxd` system service and switches the launcher to the Daemon engine: the
  core runs in the service, and later starts need no rights at all. See
  [DAEMON_AND_REMOTE.md](DAEMON_AND_REMOTE.md).
- **Restart as administrator** — one UAC prompt; the launcher restarts elevated with
  the same data folder (the window title ends with `(Administrator)`) and starts the
  VPN. On a standard user account Windows asks for an administrator's password, and
  the launcher then runs under that account. Declining the prompt keeps the dialog
  open.
- **Switch to proxy mode** — turns TUN off and the local proxy with the system proxy
  on (port `proxy_in_listen_port`, 7890 by default): browsers and most apps go
  through the VPN, the rest connect directly. Unavailable while the configurator is
  open — close it first.

To start elevated every time, use a shortcut with “Run as administrator”; Start with
Windows (Settings → Connection) always starts the launcher without rights — see
[Start with Windows and connecting at sign-in](#start-with-windows-and-connecting-at-sign-in).

### "Windows protected your PC" or "Unknown publisher"

The installer and the launcher are not code-signed yet, so SmartScreen warns about a
new file from an unknown publisher. Click **More info → Run anyway**. Before that you
can check the file: the release has `checksums.txt`, and in PowerShell
`Get-FileHash .\singbox-launcher-<version>-win64-setup.exe` must print the same SHA-256.
Download only from [GitHub Releases](https://github.com/Leadaxe/singbox-launcher/releases).

### The antivirus deletes or blocks the launcher or `sing-box.exe`

Windows Defender (`Trojan:Win32/Wacatac`, `Sabsik` and similar "machine-learning"
verdicts), Kaspersky and others sometimes flag unsigned Go programs and VPN cores. Signs:
the launcher vanishes after unpacking, or the core disappears right after
**Download** and the **Local** tab asks to download it again.

1. Check that the file is genuine: compare its SHA-256 with `checksums.txt` of the
   launcher release (for the core — `SHA256SUMS` of the
   [core release](https://github.com/Leadaxe/sing-box-lx/releases)).
2. Restore it from quarantine and add exclusions for the program folder and the data
   folder (`%LOCALAPPDATA%\singbox-launcher`, or the folder of a portable copy —
   **Settings → Storage** shows it). The core lives in that data folder's `bin\`.
3. Report the false positive to the antivirus vendor — that is what removes the
   verdict for everyone.

HTTPS scanning in the same antivirus can also break connections — see
[`x509` and other certificate errors](#x509-and-other-certificate-errors).

### Start with Windows and connecting at sign-in

**Settings → Connection**:

- **Start with Windows** — the launcher starts minimized to the tray when you sign in.
- **Connect VPN at sign-in** — it also presses Start.

Both are per-user and change only in a normal (not elevated) launcher; in an
administrator window they are greyed out with *Change this in a normal start, not as
administrator*. The Windows 7 build has neither.

The launcher started at sign-in has no administrator rights, so with TUN on, Connect VPN
at sign-in ends in the *TUN needs administrator rights* dialog every time. Choose one:

- **Install service** in that dialog (Windows 10/11 x64 and arm64): the core moves into
  the `sing-box-lxd` system service — one UAC prompt now, none afterwards. Details:
  [DAEMON_AND_REMOTE.md](DAEMON_AND_REMOTE.md).
- **Proxy mode** — no TUN, no rights needed.
- **Task Scheduler** instead of Start with Windows: a task at sign-in with *Run with
  highest privileges*, the program `singbox-launcher.exe` with the arguments
  `-tray -start`, and a delay of 30–60 s (the launcher itself waits only about a second
  before Start, while the network may not be up yet). Turn Start with Windows off then,
  or two copies will start.

### “Sing-Box appears to be already running”, and Kill says it needs administrator rights

sing-box was started by an elevated launcher that is gone (closed in Task Manager or
crashed), and a launcher without rights cannot stop it. Choose **Restart as
administrator** in the message; in the elevated launcher the same warning appears,
and **Kill Process** stops the core. Network cleanup (ghost adapters, NLA profiles,
orphan firewall rules) also runs only in an elevated launcher: without rights it is
skipped and logged as one INFO line.

### Data is in `%LOCALAPPDATA%` although `portable.txt` lies next to the program

The program folder is under `Program Files` (or `Windows`), where only administrators
can write, so the marker is ignored — **Settings → Storage → Mode** shows
`portable.txt ignored`. Data from an older version kept next to the program was
copied to `%LOCALAPPDATA%\singbox-launcher` on the first start; the old copy stays in
place. To keep data next to the program, extract the zip to a folder your account can
write to. **Remove all data…** without rights skips the old copy in `Program Files`
(*Requires administrator rights*), and since that copy stays, the next start
migrates it into `%LOCALAPPDATA%` again. Run the cleanup as administrator —
`"<exe>" -purge-data -yes` from an administrator command prompt — to remove it.

## Remote machines

### Save and Deploy succeed, but the machine keeps running the old rules

Version 2.0.0 only. The Configurator of a remote machine saves the state, shows
"Remote config exported", Deploy succeeds — yet the new rules have no effect on the machine.

Cause: before writing, the config is checked by the local core, and the rule-set (`.srs`)
paths in a remote machine's config point into that machine's file system. The check failed
with "no such file", and the previous build silently stayed on disk instead of the new
config — that is what Deploy then sent.

How to confirm: `bin/wizard_states/remote/<id>/config.json` is older than your last Save,
and the launcher log has `corereject: the core error does not name a node of ours` next to
the Save.

Fixed in versions after 2.0.0: for the duration of the check the paths are swapped for the
local copies of the rule sets, and a core rejection is shown as an error instead of being
lost. Workaround for 2.0.0: rename the machine's old `config.json` and press Save again —
with no previous file the config gets written. This has to be repeated before every Save.

## Daemon

The daemon (`sing-box lxd`) is the system service that runs the core — on this computer
in Daemon mode and on every remote machine (a router, a VPS). When it misbehaves, open
the **Service** window: ⚙ in the machine's row on the Remote tab, or Servers → ⚙ →
Local for this computer. It opens the Troubleshooting section that needs attention (`✖ Not running`,
`⚠ Core`, `✖ Pairing`; Reference holds the paths) and fills in the commands below with
that machine's address and paths: ⧉ copies a command as is, ▶ opens Terminal with it —
for a remote machine wrapped in `ssh <target> '…'`. The SSH target is set in the
machine's Edit window (`root@<daemon host>` by default). The window's header turns green
by itself a few seconds after the daemon answers again.

This section holds the same recipes for when the launcher is not at hand.

**Let the daemon do it (core after lx.15).** A daemon whose `daemon.json` has a
`commands` key runs named commands on request — no ssh needed. The Service header then
shows a **Daemon command** row: pick a name, see the command text and its last outcome,
press **Run**, read the log. The launcher never passes anything to a command: no
arguments, no body — only `POST /admin/commands/<name>`. The ready-made set for an
OpenWrt router (paste at the top level of `daemon.json`, not inside a section, then restart the service;
the **Suggested commands** section of the window builds it with your paths):

```json
"commands": {
  "update":       "/usr/bin/sing-box lxd update",
  "update-rc":    "/usr/bin/sing-box lxd update --prerelease",
  "check-update": "/usr/bin/sing-box lxd update --dry-run",
  "restart":      "/etc/init.d/sing-box-lxd restart"
}
```

`update` is `sing-box lxd update` on the machine itself: it downloads the latest
release for the machine's platform, checks the sum, swaps the binary, restarts the
service and rolls back if the new core does not come up. The connection drops during
the restart — that is expected; the window waits up to 90 s, reconnects and reports
`Updated lx.15 → lx.16`, `Already up to date`, `Nothing changed` (exit 1) or `rolled
back` (exit 2). On systemd replace the paths with the ones the Reference section
shows and `restart` with `systemctl restart sing-box-lxd`. A bad command name keeps
the daemon from starting, so check the daemon log after editing. Without the key the
row says `not available` and the recipes below are the way.

> **These are default paths — yours may differ.** They are what the launcher assumes
> while the daemon has not reported its own. A hand-made OpenWrt install, for example,
> often keeps the binary in `/root/sing-box` (fork guide
> [§8.3](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lxd-daemon.md#83-openwrt--procd-routers)).
> The **Reference** section of the Service window shows the paths the daemon reported
> (`/admin/info`) and marks every assumed one `default` — trust those over this table.

The service is named `sing-box-lxd` everywhere (macOS launchd label
`com.leadaxe.sing-box-lxd`); the control channel listens on port `19091` unless
`daemon.json` says otherwise. On Linux the commands need root — as a non-root ssh user,
put `sudo` in front (the Service window does it for you). On Windows, run them in
PowerShell **as administrator**.

### Where things live

| | OpenWrt (procd) | Linux (systemd) | macOS (launchd) | Windows (SCM) |
|---|---|---|---|---|
| Core binary | `/usr/bin/sing-box` | `/usr/local/bin/sing-box` | `/Library/PrivilegedHelperTools/sing-box-lxd` | `C:\Program Files\sing-box-lxd\sing-box-lxd.exe` |
| Service | `/etc/init.d/sing-box-lxd` | `/etc/systemd/system/sing-box-lxd.service` | `/Library/LaunchDaemons/com.leadaxe.sing-box-lxd.plist` | SCM service `sing-box-lxd` |
| State dir | `/etc/sing-box-lxd/state` | `/var/lib/sing-box-lxd/state` | `/Library/Application Support/sing-box-lxd/state` | `C:\ProgramData\sing-box-lxd\state` |
| Log | `/tmp/lxd.log` | `/var/lib/sing-box-lxd/lxd.log` | `/Library/Application Support/sing-box-lxd/lxd.log` | `C:\ProgramData\sing-box-lxd\logs\lxd.log` |

Inside the state dir: `daemon.json` (settings), `last_good.json` (the last config that
started), `clients.json` (paired clients). On macOS and Windows the core binary is the
service's protected copy of the launcher's core, with its install record beside it
(`sing-box-lxd.install.json`); see [DAEMON_AND_REMOTE.md §2.1](DAEMON_AND_REMOTE.md#21-the-service-runs-a-root-owned-copy-of-the-core).

`daemon.json` keys (fork guide
[§3](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lxd-daemon.md#3-daemonjson--the-daemons-settings)),
by sections from core `1.14.8-lx.53`: `api.listen` (channel address, `"host:port"` or
`{"address": [...], "port": N}`), `api.tls` (mTLS on/off), `api.secret` (Bearer secret,
the only gate when `api.tls` is `false`), `daemon.log.file`,
`daemon.log.max_size_mb` / `max_backups` / `max_age_hours` (1 / 1 / 24 by default);
`commands` and `hooks` stay at the top level. An older core has the same keys without
sections (`listen`, `tls`, `secret`, `log_file`, `log_max_*`); lx.53 reads that file,
rewrites it by sections after its core has started and keeps the old one as
`daemon.json.bak`. The folders the daemon uses (`core_dir`, `resources_dir`,
`tailscale_dir`, `taildrop_dir`) are in `GET /admin/info`, and so is `path_problems`:
what the daemon turned off because of a folder another user can write. **Change a setting by editing the file and restarting the service — never by
reinstalling.** To read it: `cat <state dir>/daemon.json` (macOS: `sudo cat`, Windows:
`Get-Content`).

### The daemon does not come up

Symptoms: the machine's row shows `✖ …` and a red dot on ⚙; the local header says the
daemon is not answering; `connection refused`, `i/o timeout`, `no route to host`. Go from
cheap to expensive and stop as soon as the daemon answers again.

| Step | OpenWrt (procd) | Linux (systemd) | macOS | Windows |
|---|---|---|---|---|
| 1. Is it running? | `/etc/init.d/sing-box-lxd status` | `systemctl status sing-box-lxd --no-pager` | `launchctl print system/com.leadaxe.sing-box-lxd` | `sc.exe query sing-box-lxd` |
| 2. Restart it | `/etc/init.d/sing-box-lxd restart` | `systemctl restart sing-box-lxd` | `sudo launchctl kickstart -k system/com.leadaxe.sing-box-lxd` | `Restart-Service -Name sing-box-lxd -Force` |
| 3. Read why | `tail -n 100 /tmp/lxd.log` | `tail -n 100 /var/lib/sing-box-lxd/lxd.log` | `sudo tail -n 100 '/Library/Application Support/sing-box-lxd/lxd.log'` | `Get-Content -Tail 100 'C:\ProgramData\sing-box-lxd\logs\lxd.log'` |
| Follow the log | `tail -f /tmp/lxd.log` | `tail -f /var/lib/sing-box-lxd/lxd.log` | `sudo tail -f '…/lxd.log'` | `Get-Content -Wait -Tail 50 '…\lxd.log'` |
| Who holds the port | `netstat -lnp \| grep :19091` | `ss -ltnp \| grep :19091` | `sudo lsof -nP -i :19091` | `netstat -ano \| findstr :19091` |

macOS: if `launchctl print` says the service is not found, it is installed but not
loaded — load it instead of reinstalling:
`sudo launchctl bootstrap system /Library/LaunchDaemons/com.leadaxe.sing-box-lxd.plist`.

What the log says:

- `lxd: refusing to run as …` — the service runs from an unprotected binary (macOS,
  Windows). Reinstall it from a protected copy: step 5.
- `bind: address already in use` — something else holds the port; see "Who holds the
  port", or change `api.listen` (`listen` before lx.53) in `daemon.json`.
- A config error right after the core starts — go to step 4.

**4. The last config broke it?** Boot the last working one once, in the foreground —
the log stays on screen:

```sh
# OpenWrt
/etc/init.d/sing-box-lxd stop && /usr/bin/sing-box lxd --state-dir /etc/sing-box-lxd/state --config-force /etc/sing-box-lxd/state/last_good.json
# systemd
systemctl stop sing-box-lxd && /usr/local/bin/sing-box lxd --state-dir /var/lib/sing-box-lxd/state --config-force /var/lib/sing-box-lxd/state/last_good.json
# macOS
sudo launchctl bootout system/com.leadaxe.sing-box-lxd ; sudo /Library/PrivilegedHelperTools/sing-box-lxd lxd --state-dir '/Library/Application Support/sing-box-lxd/state' --config-force '/Library/Application Support/sing-box-lxd/state/last_good.json'
```

```powershell
# Windows (PowerShell as administrator)
sc.exe stop sing-box-lxd; & 'C:\Program Files\sing-box-lxd\sing-box-lxd.exe' lxd --state-dir 'C:\ProgramData\sing-box-lxd\state' --config-force 'C:\ProgramData\sing-box-lxd\state\last_good.json'
```

Then Ctrl-C and start the service again (`/etc/init.d/sing-box-lxd start`,
`systemctl start sing-box-lxd`, the macOS `bootstrap` command above, `sc.exe start
sing-box-lxd`).

**5. Nothing helps** — reinstall the core: [Updating the core on a
machine](#updating-the-core-on-a-machine) below (the same version is fine). Locally on
macOS and Windows: Service window → Core → **Install or update service**.

### Updating the core on a machine

When: the Service header says `Core 1.14.2-lx.11 (required 1.14.3-lx.14 ⚠)`, the machine's
⚙ has a yellow dot, or Deploy warns that the machine runs an older core. Such a core may
reject a config built for the newer one — it then rolls back to the last working config,
so the new rules simply do not take effect. Deploy only warns; it does not refuse.

**This computer (macOS, Windows).** Download the core on the dashboard's Core tab, then
run **Install or update service** (Service window → Core): it refreshes the protected
copy and restarts the service, keeping `daemon.json` and the paired clients.

**A remote macOS or Windows machine.** Run `lxd --service=install` on that machine itself
with the new core (fork guide
[§7](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lxd-daemon.md#7-macos--automatic-installation) /
[§7a](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lxd-daemon.md#7a-windows--automatic-installation)).

**A Linux machine (OpenWrt, systemd).** The recipe below has been run on an OpenWrt
router. The example is OpenWrt on `root@192.168.10.1`, `linux/arm64`, from
`1.14.2-lx.11` to `1.14.3-lx.14`; for systemd see the notes after it.

1. **Get the core for the machine's platform — on your computer, not the machine**
   (a router may lack the room to unpack it). Service window → Core → **Download**
   fetches the build for the machine's platform into
   `~/Downloads/sing-box-1.14.3-lx.14-linux-arm64` and checks it against the release's
   `SHA256SUMS`. By hand: download `sing-box-1.14.3-lx.14-linux-arm64.tar.gz` and
   `SHA256SUMS` from the [core release](https://github.com/Leadaxe/sing-box-lx/releases),
   compare `shasum -a 256` of the archive with its line in `SHA256SUMS`, unpack, and keep
   the `sing-box` binary. Asset names: `linux-arm64`, `linux-armv7`, `linux-amd64`,
   `linux-mips-softfloat`, `linux-mipsle-softfloat`.
2. **Upload it, streamed over ssh** — `scp` does not work on OpenWrt (there is no
   sftp-server):

   ```sh
   ssh root@192.168.10.1 'cat > /tmp/sing-box.new' < ~/Downloads/sing-box-1.14.3-lx.14-linux-arm64
   ```

   A non-standard ssh port: `ssh -p 2222 root@…`. `/tmp` is RAM; `df -h /tmp` shows
   whether the binary fits.

   From Windows run it in **Command Prompt (cmd)**, not PowerShell: PowerShell does not
   support the `<` redirection. cmd does not treat single quotes as quotes, so the remote
   command and the path go in double quotes:

   ```bat
   ssh root@192.168.10.1 "cat > /tmp/sing-box.new" < "C:\Users\me\Downloads\sing-box-1.14.3-lx.14-linux-arm64"
   ```
3. **Check it before swapping**, with the new binary against the current config:

   ```sh
   chmod +x /tmp/sing-box.new && sha256sum /tmp/sing-box.new && /tmp/sing-box.new version && /tmp/sing-box.new check -c /etc/sing-box-lxd/state/last_good.json && echo OK
   ```

   Expect the sha256 shown in step 1, the new version with `with_lxd` among the tags, and
   `OK` on the last line (`check` itself prints nothing when the config passes). No `OK` —
   stop here; the running service is untouched. Remove the upload, or it keeps about
   74 MB of the router's RAM in `/tmp`:

   ```sh
   rm -f /tmp/sing-box.new
   ```
4. **Back up, swap, restart:**

   ```sh
   cp /usr/bin/sing-box /root/sing-box.1.14.2-lx.11.bak && /etc/init.d/sing-box-lxd stop && mv /tmp/sing-box.new /usr/bin/sing-box && chmod 755 /usr/bin/sing-box && /etc/init.d/sing-box-lxd start && sleep 2 && /usr/bin/sing-box version | head -n 1 && /etc/init.d/sing-box-lxd status
   ```

   The last two lines are the new core's version and the service state, `running`. `mv`
   moves the upload, so nothing is left in `/tmp`. The backup goes to `/root` because `/tmp` does not survive a reboot. Router flash is
   small: delete the backup once the new core has proven itself.
5. **Check:** within a few seconds the Service header shows `1.14.3-lx.14 · started`;
   on the machine — `/etc/init.d/sing-box-lxd status`.
6. **Roll back** if the new core misbehaves:

   ```sh
   ls -l /root/sing-box.1.14.2-lx.11.bak && /etc/init.d/sing-box-lxd stop && cp /root/sing-box.1.14.2-lx.11.bak /usr/bin/sing-box && /etc/init.d/sing-box-lxd start
   ```

systemd: the binary is `/usr/local/bin/sing-box`, the service commands are
`systemctl stop|start|restart sing-box-lxd` (the swap ends with `systemctl is-active
sing-box-lxd`, expect `active`), the backup sits next to the binary
(`/usr/local/bin/sing-box.1.14.2-lx.11.bak`), the check uses
`/var/lib/sing-box-lxd/state/last_good.json`. The `version` step matters on routers: a
binary for the wrong architecture or a glibc build on a musl router will not start at all.

**No service yet** (a fresh machine): the init script / unit with the machine's paths is
under Service window → Core → *Install from scratch*, and in the fork guide
([§8.2 systemd](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lxd-daemon.md#82-systemd-a-regular-serverdesktop),
[§8.3 OpenWrt](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lxd-daemon.md#83-openwrt--procd-routers)).
Enable it with `chmod +x /etc/init.d/sing-box-lxd && /etc/init.d/sing-box-lxd enable &&
/etc/init.d/sing-box-lxd start` or `systemctl daemon-reload && systemctl enable --now
sing-box-lxd`. On OpenWrt add the binary, the init script and the state dir to
`/etc/sysupgrade.conf`, or a firmware upgrade wipes them. A VPN Wi-Fi over the daemon:
[openwrt-vpn-ssid](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/openwrt-vpn-ssid.md).

**Removing the service** keeps the state: `/etc/init.d/sing-box-lxd disable &&
/etc/init.d/sing-box-lxd stop && rm /etc/init.d/sing-box-lxd` or `systemctl disable --now
sing-box-lxd && rm /etc/systemd/system/sing-box-lxd.service && systemctl daemon-reload`.
`rm -r <state dir>` deletes the paired clients, keys and last-good config as well — every
launcher will have to pair again.

### Pairing

Re-pair when the launcher reports `certificate changed` (the daemon's certificate no
longer matches the pinned fingerprint), `not paired`, `bad certificate` or `403`, after
the service was reinstalled with a wiped state dir, or when the ⚙ window's Pairing tab is
marked `✖`. Fork guide:
[§9](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lxd-daemon.md#9-pairing-a-client-the-same-on-every-os).

1. **Mint an invite on the machine itself** — operator commands answer only on loopback:

   ```sh
   # OpenWrt (systemd: /usr/local/bin/sing-box and /var/lib/sing-box-lxd/state)
   /usr/bin/sing-box lxd client add --name singbox-launcher --state-dir /etc/sing-box-lxd/state
   # macOS (the state dir is found automatically)
   sudo /Library/PrivilegedHelperTools/sing-box-lxd lxd client add --name singbox-launcher
   ```

   On Windows: `& 'C:\Program Files\sing-box-lxd\sing-box-lxd.exe' lxd client add --name
   singbox-launcher` in PowerShell as administrator. It prints `address#fingerprint#code`.
2. **Paste it into the launcher**: Service window → Pairing → **Pair** (a remote machine
   also: Edit → Re-pair). If the address in the invite is loopback, replace it with one
   reachable from this computer (`192.168.10.1:19091`) and keep the fingerprint and code.

Gotchas, all seen on a real router:

- The code lives in the daemon's memory: restarting the daemon between `client add` and
  Pair kills it (`enroll: no active enrollment code`) — mint a fresh one.
- If `listen` is a single LAN address, loopback is not listened on and `client add`
  cannot reach the daemon. Use the object form with both addresses:
  `{"address": ["192.168.10.1", "127.0.0.1"], "port": 19091}`, then restart.
- Who is trusted: `… lxd client list --state-dir …`; revoke: `… lxd client remove
  <name-or-fingerprint> --state-dir …`. Removing a machine from the launcher's list does
  **not** revoke its access — only `client remove` on the machine does.
- Plain mode (`api.tls` `false`, loopback/dev only): the only credential is the Bearer
  `api.secret` from `daemon.json` (`tls` and `secret` before lx.53); enter it in the Pairing tab.

More on the Service window and the machine registry:
[DAEMON_AND_REMOTE.md](DAEMON_AND_REMOTE.md).
