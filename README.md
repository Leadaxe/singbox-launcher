# Sing-Box Launcher — desktop sing-box GUI client for Windows, macOS and Linux (from source)

**🌐 Language**: English | [Русский](README.ru.md) | [简体中文](README.zh-CN.md)

[![Latest release](https://img.shields.io/github/v/release/Leadaxe/singbox-launcher?label=release)](https://github.com/Leadaxe/singbox-launcher/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/Leadaxe/singbox-launcher/total?label=downloads)](https://github.com/Leadaxe/singbox-launcher/releases)
[![Stars](https://img.shields.io/github/stars/Leadaxe/singbox-launcher?style=flat&label=stars)](https://github.com/Leadaxe/singbox-launcher)
[![License](https://img.shields.io/badge/license-GPLv3-blue.svg)](LICENSE)
[![Sponsor](https://img.shields.io/badge/Sponsor-%E2%9D%A4-ea4aaa?logo=githubsponsors&logoColor=white)](https://github.com/sponsors/Leadaxe)

**Sing-Box Launcher** is a free, open-source VPN and proxy client for the desktop with a graphical interface for [sing-box](https://sing-box.sagernet.org/). Paste a subscription URL or a server link, choose which traffic goes through which server, and press **Start**. It is for people who want sing-box without writing `config.json` by hand, and for those who need its routing and DNS rules in full. It runs on [sing-box-lx](https://github.com/Leadaxe/sing-box-lx), a sing-box fork with XHTTP, AmneziaWG, MASQUE, TrustTunnel, hop chains and [other features](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/README.md). It supports 18 protocols, including VLESS, VMess, Trojan, Shadowsocks, Hysteria2, TUIC, WireGuard / AmneziaWG, OpenVPN and Tailscale.

## Download

**[Download the latest release](https://github.com/Leadaxe/singbox-launcher/releases/latest)** and pick the file for your system:

| System | File or command |
| --- | --- |
| Windows 10 / 11 x64, installer (recommended) | `singbox-launcher-<version>-win64-setup.exe` |
| Windows 10 / 11 x64, portable | `…-win64-full.zip` (core included) or `…-win64.zip` (the core is downloaded from the app) |
| Windows 7 (x86 / x64) | `…-win7-32.zip` |
| macOS 12 and newer, Intel; macOS 13 and newer, Apple Silicon | `…-macos.zip` or the [install script](#macos-1) |
| macOS 10.13–11, Intel | `…-macos-catalina.zip` |
| macOS, [Homebrew](https://github.com/Leadaxe/homebrew-tap) | `brew install --cask leadaxe/tap/singbox-launcher` |
| Linux | no ready-made builds: [build from source](docs/BUILD_LINUX.md) |

The files are not signed with a developer certificate, so Windows and macOS may show a warning on first launch. What to do is described in [Installation](#installation).

## Ecosystem

- **[L×Box for Android](https://github.com/Leadaxe/LxBox)** — the phone client by the same author, on the same core: [Google Play](https://play.google.com/store/apps/details?id=com.leadaxe.lxbox) · [F-Droid](https://f-droid.org/packages/com.leadaxe.lxbox/) · [GitHub](https://github.com/Leadaxe/LxBox/releases/latest).
- **[sing-box-lx](https://github.com/Leadaxe/sing-box-lx)** — the core both apps run on.

Subscriptions, servers, rules and DNS settings move between the phone and the computer in one file: **Configurator → Final → Backup**.

---

![Sing-Box Launcher: Configurator and main window](docs/screenshots/01-hero-core-and-wizard.png)

*Left: the sources in the Configurator. Right: the main window.*

## What it is

- **Everyday use** — start and stop with one button, switch servers in a list with ping, turn routing rules on with checkboxes.
- **Your own routing** — the Configurator builds rules by domain, IP address, port, process and GeoIP / Geosite rule-sets, and sends DNS queries for chosen names to chosen servers.
- **Seeing the traffic** — the Traffic Profiler shows which process connects where and through which server.
- **Other machines** — the **Remote** tab manages the core on a router, a VPS or another Mac. Each machine has its own profile, config, Start / Stop and traffic profiler.
- **Automation** — a local HTTP API on `127.0.0.1`, protected by a token and off by default, reads and changes the state and runs actions.

## Features

### Connectivity

- **18 connection protocols** — vless, vmess, trojan, shadowsocks, hysteria, hysteria2, tuic, anytls, trusttunnel, masque, naive (https / quic), http, socks / socks5, ssh, wireguard / AmneziaWG, OpenVPN, OpenConnect, Tailscale, plus Amnezia `vpn://` profiles.
- **XHTTP transport** — `type=xhttp` on vless/vmess/trojan nodes is parsed, generated into `config.json`, and round-tripped back to share URIs (no longer degraded to httpupgrade). Runs on the bundled sing-box-lx core. The `headers` block of an XHTTP server (Xray JSON `xhttpSettings.headers` / `extra.headers`, or a link) reaches the core and stays in the shared link; a VMess link keeps all XHTTP settings.
- **AmneziaWG 1.x, 2.0 and 3.x** — obfuscation params on wireguard endpoints (`jc` / `jmin` / `jmax`, `s1`-`s4`, `h1`-`h4`, CPS packets `i1`-`i5`, and the [AWG 3.x fields](contract/docs/generated/protocols/wireguard.md)), parsed from both `wireguard://` and `awg://` URIs and emitted into `endpoints[]`. `h1`-`h4` accept AWG 2.0 randomization **ranges** (`lo-hi`) — the core picks a fresh in-range value on every handshake. AWG endpoint MTU is kept as written (1360 when absent).
- **Amnezia import** — paste an Amnezia `vpn://…` link (the `.vpn` file content) or the raw `[Interface]/[Peer]` text of a WireGuard/AmneziaWG `.conf` straight into Sources: the launcher decodes the profile / detects the conf blocks and imports them as regular WG/AWG endpoints. A `.conf` with several `[Peer]` sections becomes one node that keeps every peer in file order. A peer without `PublicKey` or `Endpoint`, or with a broken key, is left out on its own, and the node keeps the other peers.
- **OpenVPN profiles** — add an `.ovpn` file with **Add from file**, paste its text into Sources, or use a subscription that serves one: the profile becomes one server with its certificates, keys and backup servers. To enter a server by hand, open **Add server** → OpenVPN; **Load .ovpn file…** fills that form from a profile. The same fields are on the **Settings** tab of a server you already have. If a profile is refused, see [Troubleshooting](docs/TROUBLESHOOTING.md#an-openvpn-profile-ovpn-is-not-accepted).
- **Tailscale** — the launcher joins your tailnet as a node: **Add server → Tailscale** builds a `tailscale` endpoint (auth key, control URL, hostname, ephemeral, accept routes, exit node). The node runs inside the core; the Tailscale app is not needed. The auth key is one-off: it is consumed at first login, after which the node identity lives in the node's state directory: in classic mode under `bin/tailscale/`, named after the tag; in daemon mode the `lxd` daemon keeps each node in its own folder. Requires a core built with `with_tailscale` — `1.14.0-lx.31` or newer; on an older core such a node is dropped with a warning in the build report instead of failing the whole config.
  - **Preset "Tailscale networks"** serves every Tailscale node in the config, subscription nodes included: tailnet addresses go through the node, tailnet names are resolved by the node's own MagicDNS. A node is excluded by its **Skip Tailscale presets** switch.
  - **Exit node**: a node with `exit_node` set is an ordinary exit and can be picked in a Direction. A node without it gives access to the tailnet only.
  - **NETWORKS** — the last item of the group list above the servers — lists the nodes without an exit and shows their state: starting, running, sign-in needed, stopped.
  - **Network tab** of the node window: state, sign in and log out, this device, devices of the tailnet, exit node choice (**Save choice** writes it into your own node), ping of a device with the path (direct or relay).
  - **Taildrop and clipboard** — with **Allow Taildrop (send and receive files)** on in the node settings, the node's Network tab has a **Files** section: received files with their size and sender, **Save** to Downloads, **Delete**. A device's **…** menu has **Send file…** and **Send text…** (into that device's clipboard, or a link to open there). On the node's Settings tab, **Accept clipboard and links from my devices** and **Save received files to Downloads** control what comes in, and **Send double copy to** picks one device: copying the same text twice within a second sends it there (macOS and Windows; text from a password manager is not sent). Taildrop is off by default on every node.
  - NETWORKS and the Network tab commands work with the local daemon engine (the macOS daemon or the 64-bit Windows service) and with a connected Remote machine. On Remote, **Save choice** writes into that machine's own node and rebuilds its config; send it with **Deploy config**. The local classic engine has neither.
- **Add server forms** — Sources → ⋮ → **Add server** has a form for VLESS, Hysteria2, Trojan, WireGuard (AWG), Naive, MASQUE, TrustTunnel, SOCKS5, HTTP, OpenVPN, OpenConnect (SSL VPN) and Tailscale; the same form edits an existing node of these types. A node can also be pasted as sing-box or Xray JSON on the node's JSON tab. Comments (`//`, `#`, `/* */`) in JSON pasted on the JSON tab or into the **Origin** field stay in the node's origin as typed; **Regen** reads past them. A WireGuard node in Xray JSON whose `dialerProxy` points to a `freedom` outbound with `noises` gets AmneziaWG fields: `hex` noise becomes `i1`–`i5`, `rand` noise becomes `jc` / `jmin` / `jmax`. Delays, `str` and `base64` noise have no AmneziaWG equivalent; they are left out, and the node carries a warning.
- **OpenConnect** — FortiGate, Cisco AnyConnect, GlobalProtect, F5, Pulse and Juniper gateways. In daemon mode and on remote machines a gateway's code request opens a dialog with the gateway's own fields (**Not now**, **Request a new code**), and FortiGate browser (SAML) sign-in works through a link. A certificate error is named in the node row; the node's **Network** tab shows the certificate and offers **Trust intermediate certificate**, **Trust root certificate**, **Pin server certificate** or **Skip verification**. **Fetch from server** under the pinned fingerprint takes the server's certificate.
- **TrustTunnel links** — a `tt://` link from AdGuard TrustTunnel becomes a node, and **Copy link** gives it back; a TrustTunnel subscription URL is read like any other subscription.
- **Tunnel ingress protection** — connections that the server of a WireGuard, AWG, OpenVPN or OpenConnect node opens towards you are rejected by the **Tunnel ingress** preset (on by default). The node's Settings tab lets in only what you allow: **Allow access to this device**, **Expose local network**, **Allow as gateway**. **Only its own networks** on the same tab sends into the tunnel only the networks it announces (WireGuard allowed IPs, routes pushed by the OpenVPN or OpenConnect server); the **Tunnel routes** preset does this.
- **A tunnel without IPv6 refuses IPv6 at once** — if a WireGuard, AmneziaWG, OpenVPN or OpenConnect server has no IPv6 address, an app that tries IPv6 is refused at once and moves to IPv4 instead of hanging on a broken connection. TUN mode, core `1.14.10-lx.57` or newer; turned off by **Fast fail for unsupported traffic** in the Traffic Processing settings.
- **Get free WARP servers** — on an empty Sources list the Configurator offers a button that registers Cloudflare WARP accounts, checks candidate endpoints with a temporary core and puts the first working AmneziaWG and MASQUE nodes into a new `WARP` folder shown as an auto-select group. WARP nodes are built without `reserved` (the account's `client_id`): on some networks DPI recognises WARP by it and cuts the tunnel, so there is no "Bind to this device (reserved)" checkbox. A WARP node made before 2.4.5 keeps its `reserved` until you create it again with **Get WARP**; `reserved` in links and configs from elsewhere is kept as given. The step in progress shows a spinner; closing the window during the check asks **Stop getting WARP?** — if you stop, nothing is added, and accounts already registered stay saved.
- **Multiple sources per profile** — subscription URLs and direct links (`vless://`, `vmess://`, …) can be mixed in a single configuration.
- **Duplicate** — a server's menu has **Duplicate**: a copy right below the original, turned off, named "X #2" ("X #3" if taken; a copy of "X #4" is "X #5"). On a subscription server the item is **Duplicate to servers**: the copy becomes a standalone server below the subscription. To put a copy elsewhere, duplicate it, then **Move to…**. **Duplicate folder** names the copy "X #2" and gives it its own tag prefix the same way; both fields can be edited, and the servers in the copy keep their names. A system notification confirms the copy.
- **Every server has its own name: "X #2"** — a server name is unique across all folders, turned-off servers included. Saving a server under a taken name offers a free one; a server you add, paste, copy, move or import, and a server whose folder prefix makes its name taken, gets the next free number right away: "X" → "X #2", "X #4" → "X #5" (before 2.4.12 it was "X-2"). Servers of a subscription with repeated names get the same numbers after the next update.
- **New rows light up** — a server or folder that appears after Duplicate, Add by link, a new folder, Get WARP, a chain or a group gets an orange glow that shrinks and fades in a few seconds; with the window in the background the glow waits until you switch to it. Loading and subscription updates light nothing up.
- **Import rules for subscriptions** — the **Import rules** tab of a subscription's window: "if a node looks like this, replace a field, turn it off or turn it on". The rules run on every update, so a fix survives the provider sending the list again. Example: the provider forgot the server name — "`server_port` equals `52006` → `tls.server_name` = your host" fixes all such nodes. The rule window shows which nodes a rule matches and what changes before you save. With **Create the field if the node has none** off, a rule only replaces the field where it already exists. The rules are the same as in L×Box and travel in backups both ways; regular expressions without look-around and back-references (a rule from L×Box that uses them arrives but is skipped and marked).
- **Subscription provider compatibility** — first-class support for HWID-binding panels (Marzban, Marzneshin, Remnawave, NashVPN, V2Board / Xboard) via the canonical XTLS subscription-header protocol (`X-Hwid`, `X-Hwid-Limit`, `Announce`, `Subscription-Userinfo`).
- **Raw response and Copy headers** — **Raw response** on a subscription's Overview tab shows the body and the response headers, with a **Copy headers** button (only harmless values — server, date, content type, `X-Hwid-…`; for the rest, names only). When a panel answers `X-Hwid-Not-Supported` with a stub instead of servers, the subscription keeps its nodes and shows a note with the reason.
- **Nodes survive a failed fetch** — a subscription's nodes are stored in the state. A failed fetch, or a body where records fail and none parses, leaves them as they were, so the config still builds while the provider is down.
- **TUN inbound** — system-wide VPN driver on Windows / macOS / Linux with `auto-route`, `auto-redirect`, and `find_process` enabled by default.

### Core engines and remote machines

- **Two core engines behind one seam.** *Classic* (default, all platforms) spawns and supervises `sing-box run` and talks to it over the Clash API. *Daemon* (macOS; Windows 10/11 x64 and arm64) drives the core inside a long-lived system service (`sing-box lxd`) over gRPC + admin REST — the same in-process model the Android line uses. UI, tray, shortcuts and the Debug API all go through the active engine, so nothing above the seam knows which one is running.
- **Daemon mode benefits** — sudo once (on macOS the launcher prepares the install command for **your own** Terminal and does not run it itself; on Windows it runs the service commands after a UAC prompt), the VPN keeps running after you quit the launcher (opt-out toggle), config changes swap the core in place with subprocess validation and auto-rollback to the last working config, plus richer observability: live status, connections, core logs and a **balancer pool** view over gRPC.
- **Remote machines** — pair a router / VPS / another Mac over mTLS with a one-time invite (`address#fingerprint#code`). Each machine gets its own registry entry (name, platform, architecture, address), its own wizard profile and built `config.json`, and its own Start / Stop / Deploy — a config built for the router can no longer be deployed to the VPS. The settings in `bin/wizard_states/` are always this computer's profile; each machine's profile lives under `bin/wizard_states/remote/<id>/`. A remote-machine mark in this computer's file (for example, copied from a machine's profile) is dropped on the next Save.
- **Deploy delivers resources, not just JSON** — local rule-sets the machine's config references are shipped into its resource store alongside the config.
- **Auto-deploy subscription updates** — with the checkbox in a machine's ✎ window, the launcher refreshes that machine's subscriptions hourly, rebuilds its config and deploys it when it changed; a notification `Auto-deploy: <machine>` reports the result. The machine does not refresh subscriptions by itself — the launcher must be running ([details](docs/DAEMON_AND_REMOTE.md#44a-auto-deploy-subscription-updates)).
- **Host telemetry window** — per-machine CPU / memory / storage / network tables answering "why is the router slow" independently of the core's own traffic view.

### Routing & rules

- **Preset bundles** — community-maintained rule packs with typed variables, local SRS rule-sets, and conditional fragments (`if` / `if_or`). Toggle as checkboxes. The window of a preset that works per node (**Tunnel ingress**, **Tunnel routes**, **Tailscale networks**) starts with **Applies to nodes**: one node per line, followed by the node switches this preset reads that are on, for example **Allow access to this device** for Tunnel ingress.
- **User rules from conditions** — a rule is a stack of conditions joined by AND: **+ Condition** adds Destination / Rule sets, Port, Source, Source port, Process, Protocol, Network, Inbound or Wi-Fi, and the fields inside one condition mean "any of". **Rule group** nests a group with **all of** / **any of** and **Not**. A rule with a key the form does not know opens on the JSON tab. The Wi-Fi condition works on Windows and Linux.
- **DNS options of a rule** — the rule window's **DNS** tab: **Answer** sends the rule's DNS queries to a **Dedicated server** or answers them with a **Fixed IP** (one address per line, hosts-style); **Force IPv4 (drop AAAA)** answers AAAA queries empty; **Block HTTPS/SVCB records (no ECH)** keeps the site name of the rule's domains visible to domain rules. The options apply to the rule's domains on any port and protocol.
- **A server as a rule target** — a rule, a preset rule and a DNS server can go through a Direction or through one server from the root of Sources (a single server, a Tailscale node, a hop chain or an auto group), listed in the **Servers** section of the target list. The target list also has a branch for every folder, so a server inside a folder can be the target too; when you rename the server, change the folder prefix or move it, the rules and DNS servers follow it, and deleting it asks what to switch them to. If two of your servers have the same name, the rule is left out with a warning. Nodes of subscriptions are not offered: their tags change on update.
- **A rule whose target is gone is left out** — a rule that points at a Direction or a server missing from the config (deleted, switched off, renamed) is not written into the config, and the **Final** tab of the Configurator lists it with the missing target; its traffic follows the remaining rules and the default route. A rule aimed at a group that came out empty goes to the default route instead. **Default direction** aimed at a subscription node, a switched-off Direction or a missing target keeps your choice, marked ⚠, and its traffic goes to `proxy-out`; **Final** names the reason. If `proxy-out` is not available either, the config is not built and the previous one stays. A DNS server whose detour points at a target missing from the config is left out and listed on **Final**.
- **Detour picker** — the **Detour server (chain)** field on the Settings tab of a server, subscription, folder or auto group opens a tree: **(none — direct)** on top, then the **Directions**, **Replace groups** and **Nodes** branches; the branch with the current choice opens by itself. **Replace groups** lists the groups of other folded subscriptions and folders; a group whose own nodes connect through this entry is marked ⚠ **leads back here** and cannot be picked. A chosen target that is not in the config stays in the list with ⚠ **(missing)**.
- **An unavailable hop is removed, not the nodes** — when the detour target is not in the built config (the Direction is switched off; the node was deleted, renamed or left its subscription), the build removes the hop: the nodes stay in the config and connect directly, and the source row on **Sources** shows ⚠ with the target and the nodes. A detour onto the node itself and a loop of detours leave those nodes out; a hop chain with a missing position is left out whole.
- **Deleting a Direction** — Del on the Directions tab lists what refers to the Direction; **Switch to** (`proxy-out` by default) moves its rules, the default route and DNS servers to the chosen target.
- **Rules as a link** — the Rules tab has **Copy as link**: the rules you tick (none at first) go into one link of up to 4000 characters, with the DNS servers they use. **Paste rules** takes such a link from L×Box or the launcher, or the `https://` address of a rules file, and shows what comes in, what does not and why, and what is adjusted (a Direction that does not exist here becomes the main one, and the rule comes turned off) before anything changes. Presets are not imported; a rule whose name you already have comes in as "X #2".
- **Links that add a subscription or a server** — a click on `lxbox://sub/…` or `lxbox://node/…` on a web page opens the launcher and shows the full subscription address or the list of servers; nothing is added or downloaded until you press **Add**. `lxbox://rules/…` opens the preview of the rules. The same links can be pasted into the **Add** field on Sources. Where clicks work is set in [Settings → Connection](#lxbox-links). The format for those who make such links: [contract, section 13](contract/docs/BACKUP.md).
- **17+ matchers** — domain, IP CIDR, ports, network, protocol, process, package name, GeoSite / GeoIP via SRS, composite rules with `invert`.
- **Per-rule outbound chains** through selectors (urltest / failover).
- **Hop chains** — a route through several hops in a row (`you → hop 1 → hop 2 → the site`), added from the ⋮ menu on *Sources* as a third source kind next to a subscription and a single server. A position may be a node, a subscription group or a Direction, so switching a group changes the path without a restart. The chain then behaves like any other server: Directions pick it up and an auto-select group measures the whole multi-hop route. The **Info** window probes it layer by layer, so the `(+N)` delta names the hop that costs the latency. Needs a core built with `with_lx_chain`; on an older one the chain simply does not appear and the launcher says which core you have. A chain the build leaves out shows a banner on the **Local** tab: ⚠ **Hop chain "X" is not built**, the reason, and **Open chain**, which opens its editor; **Hide until the config changes** hides the banner. Three chains are named, the rest are counted in one line.
- **Directions** — a named routing target with its own node filter and an optional auto-select twin. A rule points at the Direction, not at a node tag: provider tags are regenerated on every subscription update, so a node-targeted rule breaks the moment the provider renames it.
- **Fold a subscription into a group** — one checkbox instead of the old four flags: a fifty-node subscription arrives as one entry (selector, auto-select, or a selector with an auto-select default).
- **Auto-select modes** — an auto-select group runs in one of four modes: **fastest node**, **load balance pool**, **hold until failure** (stays on a node until it stops answering) and **priority failover** (the first answering node of the list, back to the higher ones once they recover). In daemon mode and on a remote machine, the **Node info…** window (right-click the group in the server list) of a **load balance pool** group has a **Live balancer pool (gRPC)** section: while the core heals the pool, a line shows shifted keys, address problems and a freeze with its time left; under a node, **quarantine** and its connection and failure counts. ↻ re-reads the pool.
- **Load balance stickiness** — the `domain` checkbox of **Sticky hash** means the site, not the full host (`auth.site.com` and `api.site.com` go through one node); the tick `+ no domain → by app, no app → by address` (on by default) makes it `domain+`. A new group starts with `process` and `domain+`. Needs core `1.14.10-lx.58` / `1.15.0-lx.1-rc.7` or newer.
- **Add auto group** — Sources → ⋮ → **Add auto group** builds a group from links to existing nodes, folders, subscriptions and Directions instead of copies; the order of members is the priority in **priority failover**. The group window has a **Settings** tab (name and auto-select options) and a **Members · N** tab; a new empty group opens on Members. A folder or subscription member can take only the nodes that match a name filter: [the same filter in an auto group](docs/DIRECTION_FILTERS.md#the-same-filter-in-an-auto-group).
- **Rule-sets update themselves** — `.srs` and `.json` rule-sets are refreshed by the hourly loop that updates subscriptions: a file older than its interval (168 hours by default) is downloaded again and the running core picks it up without a restart. The **Rule-sets** section of the Settings tab sets **Rule-set mode** (Local: the launcher downloads; Remote: the core downloads), the update interval and the download route; the **Rule-set updates** block of a rule overrides them. A missing file is downloaded before the core starts; if that fails, the rule is left out and the core still starts.
- **Rule sets from a file** — the **Rule sets** list of a rule takes `.srs` and `.json` links and files from your disk (**Add file…** or a pasted path). The launcher keeps a copy of the file, so the core and remote machines read the copy; **⬇ upd** on the rule row re-reads it.

### DNS

- **DNS servers set up with a form, not raw JSON** — one form per kind that people actually use (UDP, TCP, DoT, DoH, DoQ, DoH3 and a group), with the fields that kind needs and nothing else. The channel a query travels through is picked from the list of Directions. Raw JSON stays on its own tab for the types without a form (hosts, fakeip, dhcp).
- **Template DNS servers are yours to delete** — the template's servers are added to your list once; **Del** removes one for good, **Add from template** brings back a deleted one or adds a copy of an existing one, **Add all defaults** returns all deleted ones. A server that something still uses cannot be deleted; its tooltip says what uses it.
- **DNS groups** — several resolvers behind one name: the group queries its members and takes the fastest answer, so one dead resolver no longer stalls name resolution.
- **Per-domain DNS rules** routing specific names to specific servers.
- **Resolve strategy**: `prefer_ipv4` / `prefer_ipv6` / `ipv4_only` / `ipv6_only`.

### Network observability

- **Traffic Profiler** — always-on capture with 60-second × 3000-event rolling buffer, per-process attribution, CNAME-chain reconstruction, DNS-to-IP inferred matching. A paired machine gets its own profiler instance and window (fed by its gRPC streams), so two machines can be watched side by side.
- **Issue classification** — `⚠ DnsTimeout` / `⚠ TcpRstEarly` surfacing concrete diagnostic signals.
- **Pre-session backfill** — last 60 seconds of matching events copied into a fresh recording session.
- **Three-stream Log Viewer** — Internal launcher logs / Core sing-box log file / Clash API client log, with level filter and log-rotation safety.
- **Diagnostics window** — one per core (Local tab and each remote machine), a list of tools: **Address check** (where a site goes, by which rule and server, and the core's stage tree when it is opened; daemon mode or a remote machine), **Which server opens it**, **Which rule set holds it**, **DNS and WHOIS**, **Network Quality**, **NAT and UDP** (STUN), **Exact time**, **WireGuard keys** and **UUID**.
- **Node and group diagnostics** — the **Diagnostics** tab of a node or group window runs the URL check and STUN [UDP] through that node or group; for a group the URL check shows which member the request went through.
- **Network Quality** — a Diagnostics tool that loads the link down and up for up to 20 s by the routing rules or through a node or group, and shows download/upload speed, RPM under load and idle latency. Needs daemon mode or a remote machine.
- **Diagnostics history** — the last 20 runs of the address check, STUN [UDP] and Network Quality per core in the **History** block; a row opens the saved result without a new request. Kept until the launcher quits.
- **Rule match counts** — the Traffic profiler's **By rule** tab lists every route and DNS rule of the running core with its matches and traffic, plus the final of each list; **Show never matched** adds the rules that never fired. Clicking a route rule opens Live filtered by it. Needs daemon mode or a remote machine.
- **Core runtime window** — **⋮ → Core runtime…** above the server list: the core's Directions, **Nodes** with every node's delay as the core measures it, Endpoints, and **Effective config** — the config as the core runs it. In the server list a delay measured by the core is shown muted with `~` until the launcher pings the node itself.
- **IP-check tools** — STUN (UDP) and HTTPS providers (2ip.ru, ip.wtf and others) for external IP verification; ip.wtf shows the exit address with its country, city and provider.

### Reliability

- **Core start errors shown at once** — a core that fails to start is not restarted; the launcher shows the core's own error. A core that stops while working is restarted once without a pop-up; if it stops again, you see the reason.
- **Atomic file writes** — `stage → rename` for config / state / settings; no half-written files on `kill -9` or power loss.
- **Power-event aware** — sleep / resume listener; HTTP requests don't hang after wake.
- **Configuration overlay** — state stores template references plus user diffs; template bumps deliver new defaults automatically while personal edits stay on top.
- **Auto-update subscriptions** — hourly heartbeat refreshes only stale sources; immediate retry on VPN-event with anti-storm cooldown.

### System integration

- **System tray** — start / stop, proxy switcher (when Clash API is on), open main window, exit. Active outbound mirrored in the tray. On Windows the left button opens the window, the right one the menu.
- **Keyboard shortcuts** — `⌘R` / `Ctrl+R` reconnect (kill sing-box for restart), `⌘U` / `Ctrl+U` update subscriptions, `⌘P` / `Ctrl+P` ping all proxies.
- **CLI flags** — `-start` (auto-start VPN on launch), `-tray` (start minimized to tray), `-paths`, `-purge-data`, `-autostart=on|off` ([all flags](#command-line-flags)). Useful for autostart, system services, and headless deployment.
- **Auto-loaders** — proxy list restored on every sing-box start; active outbound persists across restarts.
- **Share URI** — right-click any proxy in the server list (Local or Remote) → **Copy link** generates a share URI (`vless://`, `vmess://`, `trojan://`, `ss://`, `hysteria2://`, `wireguard://`) from the matching outbound in `config.json`.

### Power tools

- **L×Box chat** — news of the launcher and messages to a person, not an AI: a question, an idea, a complaint. No promo code or key is needed.
- **AI chat** — an optional assistant in the launcher: it finds why a site does not open, explains your rules and changes the settings, on this computer and on connected machines. It works with a promo code or with your own key: Google or any service with an API of the OpenAI format. [How it works](docs/AI_CHAT.md) · [AI Policy](docs/AI_POLICY.md)
- **Mixins** — your own edits of the finished config, applied last on every build: a path, an action and a JSON value. [Description](docs/MIXINS.md)
- **Debug API** — local HTTP API (about 70 local methods plus the `/remote/*` and `/daemon/*` groups; bearer-auth, off by default) for state read/write, action triggers, traffic capture control. See [Headless control plane](#headless-control-plane--debug-api).
- **Configurator** — visual editor with the tabs Sources / Directions / Rules / DNS / Settings / Mixins / Final, schema validation, named state snapshots and atomic save. The Configurator of a paired remote machine starts with a **Target** tab: the machine's OS, architecture and gateway mode.
- **LX Backup** — carry settings between the desktop launcher and LxBox on your phone: *Configurator → Final → Backup* exports subscriptions, servers, rules, DNS and portable variables into one file and imports one back. What the receiving side does not understand is left out with a warning. A server from the file whose name is taken here gets "#2", and the file's rules, DNS servers and detours follow it; if it is unclear which server a rule means, the rule comes in turned off with a warning.
- **Snapshot for support** — `GET /debug/snapshot` packages template + state + cache + config into a single JSON for bug reports.
- **Verbose toggle** — the **Verbose logs (debug)** checkbox in Traffic Profiler flips sing-box `log_level=debug` with atomic rebuild and revert.

### Distribution

- **Cross-platform** — Windows 10/11 (fully tested), Windows 7 via legacy build, macOS: Intel from 10.13, Apple Silicon from 13 (naive needs macOS 13+), Linux (build from source).
- **English and Russian UI** — the English text at the call site *is* the translation key, so English lives in the code and `bin/locale/ru.json` carries the Russian catalogue.
- **Self-update** — pinned sing-box version auto-downloaded on mismatch; launcher self-update check at startup with notification (no silent installation).

## Quick start

1. Download from [GitHub Releases](https://github.com/Leadaxe/singbox-launcher/releases) and install (see [Installation](#installation)).
2. Open the app → **Local** tab → click **Download** to fetch the matching `sing-box` binary (and `wintun.dll` on Windows). The core is the `sing-box-lx` fork from its GitHub Releases — on every platform, including the Windows 7 32-bit `legacy-windows-7` build (with a GitHub-proxy mirror fallback if GitHub is blocked). The list in the **Core** row also has core 1.15, a preview at your own risk; it adds [Handshake detour](https://github.com/Leadaxe/LxBox/blob/main/docs/explained/handshake-detour.md) for WARP servers.
3. Click **Configurator** → paste your subscription URL on the **Sources** tab → look through Directions / Rules / DNS / Settings / Final → **Save**. Which rule presets to tick: [what each preset does](#declarative-routing-with-preset-bundles).
4. Back on **Local** → **Start**. Servers are in the same tab's left column; monitor traffic via **Traffic profiler** at the bottom of the right column.

### Another version of the core, by hand

The **Core** row offers two versions; the launcher was checked with these only. Any other one you install yourself, at your own risk.

1. From [sing-box-lx releases](https://github.com/Leadaxe/sing-box-lx/releases) download the archive for your system: Windows — `windows-amd64.zip` (`windows-arm64.zip` on ARM, `windows-386-legacy-windows-7.zip` on Windows 7); macOS — `darwin-arm64.tar.gz` for Apple Silicon, `darwin-amd64.tar.gz` for Intel (`darwin-amd64-legacy-macos-10.13.tar.gz` below macOS 13); Linux — `linux-amd64.tar.gz` or `linux-arm64.tar.gz`. A core of the original sing-box will not do.
2. Press **Stop** and quit the launcher.
3. Put `sing-box` (`sing-box.exe` on Windows), `libcronet.*` and, on Windows, `wintun.dll`, if the archive has them, into the `bin` folder of the launcher data, over the old files. Since `1.15.0-lx.1-rc.16` TUN on Windows does not start without `wintun.dll` next to the core:

   | System | Folder |
   |---|---|
   | Windows, installer | `%LOCALAPPDATA%\singbox-launcher\bin` |
   | Windows, zip | `bin` next to `singbox-launcher.exe` |
   | macOS | `~/Library/Application Support/singbox-launcher/bin` |
   | Linux | `~/.local/share/singbox-launcher/bin` |

   To open the data folder from the app: **Settings → Storage → Data → Open**.
4. On macOS and Linux make the file executable; on macOS also lift the quarantine:
   ```bash
   chmod +x ~/"Library/Application Support/singbox-launcher/bin/sing-box"
   xattr -c ~/"Library/Application Support/singbox-launcher/bin/sing-box"
   ```
5. Start the launcher: the **Core** row shows the new version. In daemon mode the service runs a copy of its own, update it in the **Connection settings** window, the gear on the **Local** tab.

A core newer than the one in the list is kept: the row says *newer than …, kept*, and there is no update button. For an older one the row shows **Update**, and the button puts the version of the list back. Choosing the other version in the list also replaces your file.

**To go back to the usual core**, stop the VPN, quit the launcher, delete `sing-box` (`sing-box.exe`) and `libcronet.*` from that folder and start the launcher: press **Download** in the **Core** row. If the launcher was put in by the Windows installer, there is nothing to download, the core it came with is used.

### Command-line flags

```bash
singbox-launcher -start         # auto-start VPN on launch
singbox-launcher -tray          # start minimized to system tray
singbox-launcher -start -tray   # combined — headless autostart scenario
singbox-launcher -paths         # print where the program, data and logs are, and exit
singbox-launcher -purge-data    # list the data to remove; add -yes to remove it
singbox-launcher -autostart=on  # Windows: start at sign-in (on or off), and exit
```

Useful for OS-level autostart (`LaunchAgents` / `Task Scheduler` / `systemd --user`) and for running the launcher as a background service that drives sing-box without showing a window.

## Feature tour

### Multi-subscription management

![Directions in the Configurator and the server list of the main window](docs/screenshots/02-server-switching.png)

Add multiple subscription sources, each with its own update schedule; the nodes of each source are stored in the state. The **Local** tab's server column exposes selector groups (`proxy-out`, `vpn ①`, `ru VPN`, etc.) defined by your Directions and shows per-server latency with one-click switching. Active outbound is mirrored in the system tray for quick swaps without opening the main window. Each group keeps its last delays (the launcher's own ping and the core's) for every node until the launcher quits, so switching to another group and back does not reset them to **Ping**. A node in two Directions with different check URLs keeps a separate figure in each.

On the Configurator's **Sources** tab the rows of servers, auto groups, folders and folded subscriptions have a second line: a server shows its protocol, transport and security; an auto group shows its mode, the member count and the first four members; a folder says it is a folder; a folded folder or subscription names the groups it is folded into.

Per-source `SubscriptionMeta` surfaces upstream state — profile title, support URL, traffic usage (`UploadBytes` / `DownloadBytes` / `TotalBytes`), expiration date, last-fetch status, and provider announcements (`📢` on success-with-announce, `⚠` on error-with-announce — actionable URL in the UI).

**Share URI** — right-click any proxy row in the server list → first menu line shows the Clash API outbound type (lowercase: `vless`, `vmess`, `trojan`, `selector`, `direct`, …), then **Copy link** generates a share URI from the matching outbound in `config.json` (or from a WireGuard `endpoint[]` entry if the tag isn't an outbound). Convenient for moving a server to another device or sharing it with a teammate.

### Declarative routing with preset bundles

![Rules tab and the settings of the launcher with Subscription identification](docs/screenshots/03-rules-and-hwid.png)

Two-level rule model:

- **Preset bundles** (community-maintained template) — self-contained rule packs with typed variables (`enum`, `dns_server`, `outbound` with whitelists), local SRS rule-sets, conditional fragments (`if` / `if_or`), and DNS-server definitions. Toggle as checkboxes. The ready-made ones are in the table below.
- **User rules** — your own rules built from conditions (domains, IP/CIDR, rule sets, ports, source, process, protocol, network, inbound, Wi-Fi), with nested groups and raw JSON for the rest.

**What each preset does.** Configurator → **Rules** → **Add from library** adds a copy of a preset to your list; each rule has a checkbox and its own **Direction:**. Rules are checked top to bottom, and traffic that matches none goes to **Default direction:** at the bottom of the tab (`proxy-out` — the VPN — by default). Preset names, settings and hints come from the template and are in English in both UI languages.

| Preset | New profile | What it does (default direction) |
| --- | --- | --- |
| Traffic Processing | on | Detects protocol and domain, sends DNS into the tunnel; first in the list unless you allow moving it. Without it domain rules do not fire |
| Block HTTPS/SVCB records | off | Answers HTTPS/SVCB DNS queries empty for every domain, so Chrome does not use ECH and domain rules see the site name. The rule window has the same option for the rule's own domains |
| Tailscale networks, Tunnel ingress, Tunnel routes | on | Matter only with Tailscale or client-tunnel nodes (WireGuard, AWG, OpenVPN, OpenConnect) |
| Private IPs · Local/LAN domains | on | LAN addresses and `.local`/`.lan` names → `direct-out` |
| Block Ads (ads-all, soft) | on | Ad domains → `reject` |
| BitTorrent | on | Torrent traffic → `direct-out` |
| Russian domains & IPs | off | `.ru`/`.su`/`.рф`, Russian services and their CDNs, Russian IP ranges → `direct-out`, resolved through Yandex DNS. For "Russia direct, everything else through the VPN" |
| Russia-only services | off | The short list of services that work only from a Russian address (`geosite-ru-available-only-inside`) → the `ru VPN 🇷🇺` group (direct, or a Russian node if you have one) |
| Russian blocked resources | off | IP ranges of resources blocked in Russia → `proxy-out`. For the opposite setup: set **Default direction** to `direct-out`, and only blocked resources go through the VPN |
| China internet segment | off | Chinese sites, the Chinese servers of Microsoft, Apple and games, Chinese IP ranges → `direct-out`. A Chinese DNS server, AliDNS or DNSPod, resolves these sites and is asked directly |
| Israel-specific sites · AI services · Messengers | off | Israeli IPs; Claude, ChatGPT, Perplexity, Gemini; Telegram, WhatsApp, Discord, Signal, Zoom (domains and programs) → `proxy-out` |
| Games | off | Domains of game services (`geosite-category-games`) → `direct-out` |
| Gaming ports | off | Popular game ports and Steam's 27000–27100, TCP and UDP → `direct-out` |
| Stop HTTP/3 | off | Drops UDP 443 so browsers fall back to TCP; may slow Google/YouTube |
| FakeIP (faster connect) | off | Answers proxied lookups from a synthetic pool; keep it below the Russian/direct rules. IPv6 fake addresses come from `2001:2::/48` (was `fc00::/18`, which Chrome and Edge treat as a local network); a range you entered yourself stays |

The three Russian presets bring the `ru VPN 🇷🇺` group (nodes with 🇷🇺 in the name) and keep such nodes out of `proxy-out` / `auto-proxy-out`, so traffic meant for the VPN does not exit in Russia.

**Games.** Online games often connect by IP and to their own ports, so a domain rule alone (**Games**) misses part of the traffic. To keep a game off the VPN reliably, add a rule by program: **Add Rule** → **+ Condition** → **Process** → the game's process in **Name**, or the game folder in **Path regex** (`.*steam.*`) — every program inside it matches — then set its **Direction** to `direct-out`. **Gaming ports** covers popular ports on top of that.

Matchers cover the full sing-box surface: domain (4 variants), IP CIDR, ports, network, protocol, process, package name, GeoSite / GeoIP via SRS, composite rules with `invert`, per-rule outbound chains through selectors (urltest / failover).

The **Subscription identification** section (right side) implements the canonical XTLS / Remnawave [subscription-header protocol](SPECS/061-F-C-SUBSCRIPTION_HEADER_PROTOCOL/SPEC.md). Random per-installation HWID, opt-out toggle, optional hash-based device model. Regenerate at any time.

### DNS configuration

![DNS tab and the build report on the Final tab](docs/screenshots/04-dns-configuration.png)

Per-DNS-server enable/disable, multiple transports (UDP / DoH / local), strategy (`prefer_ipv4` / `prefer_ipv6` / `ipv4_only` / `ipv6_only`), per-domain DNS rules pointing to specific servers (e.g. `domain=mysite.ru → test server`), default DNS resolver selection. SRS-based domain rules supported via the same library as routing rules.

### TUN, diagnostics, and power tools

![TUN settings and the Diagnostics tab](docs/screenshots/05-tun-settings-and-diagnostics.png)

TUN inbound (system VPN driver), MTU, stack selection (system / gvisor; with core 1.15 — system / go), TLS root certificate store, URLTest target and interval, custom proxy-in inbound — all in the wizard, no JSON editing required.

The Configurator's Settings tab is split into sections: TUN, Local proxy, Network, TLS Fragmentation, Sniff guard, QUIC, WireGuard, Auto Proxy, General, Rule-sets, Clash API, DNS. Options that do not exist in plain sing-box:

- **TUN auto redirect (Linux)** — TCP enters the core through nftables/iptables rules instead of the `system` stack's local forwarder, so a host firewall such as firewalld does not block the VPN. On by default on this computer, off for remote machines.
- **Tunnel MTU alignment** (Network) — Clamp (default), Fill or Off.
- **Sniff guard** — **TLS method** and **QUIC method** keep a relay or router that reads the server name from the first handshake packet from redirecting a node; **Only nodes with a masked SNI** and **Remember relays across restarts** narrow it. Needs core `1.14.4-lx.34` or newer.
- **MASQUE idle timeout** (QUIC) — closes an idle MASQUE tunnel and reopens it on demand; off by default.
- **WireGuard** — **Datagrams per read**, **Connected socket** and **Send buffers by MTU (diagnostics)** for WireGuard and AmneziaWG tunnels without a detour; they take effect on Linux, routers included.

Tools of the main window (**Diagnostics** and **Local** tabs):

- **Log window** — three parallel streams (Internal launcher logs / Core sing-box log file / Clash API client log), level filter, log rotation safe.
- **Logs / Config folder** — one-click open in Finder/Explorer.
- **Kill Sing-Box** — force restart; the supervisor handles the rest.
- **Traffic Profiler** — see below.
- **IP check services** — STUN (UDP), HTTPS IP-check providers (2ip.ru, etc.).
- **Debug API** — toggle the local HTTP API; bearer token generated on first enable and preserved across off/on cycles.

### What the Diagnostics tools send

A request goes out when you press the button of a tool; **Exact time** also checks when its page opens.

| Tool | Who gets the request | What is in it |
|---|---|---|
| **Address check** | The DNS server the core has chosen and the site itself. With the **Route** depth the site is not opened | The name of the site; to the site, a request for the page with your headers, if there are any |
| **Which server opens it** | The site itself: up to 20 requests, from the address of every server tried, and one more directly, from the address of this computer or of the machine | A request for the page |
| **Which rule set holds it** | The DNS server of the system, or that of the core when the VPN is on and the request to the first would go past it. Nobody, if no set without the name has networks | The name of the site |
| **DNS and WHOIS** | The DNS server of the system, the DNS server of the core when the VPN is on, and the chosen server, Cloudflare by default (`https://1.1.1.1/dns-query`); for a machine, its core and the chosen server | The name of the site or an IP |
| The same press | The registry of the zone or of the network by RDAP, by WHOIS where there is none. IANA gives the list of registries | The domain or the IP |
| The same press, if the DNS answers differ | The addresses from the answers: whose certificate they show | The name of the site |
| **Network Quality** | The server of the chosen config, Apple by default | Data for measuring the speed |
| **NAT and UDP** | The chosen STUN server | A request for the external address |
| **Exact time** | `time.cloudflare.com`, `time.google.com`, `pool.ntp.org`; if they are silent, the sites of Cloudflare, Google and Yandex | A request for the time |
| **WireGuard keys**, **UUID** | Nobody: this computer makes them | — |

With the VPN on, the direct request of **Which server opens it** goes past it. The page says so before you press.

When TUN is off, all the requests of **DNS and WHOIS** but the one to the DNS of the core go past the VPN too: to the DNS server of the system, to the chosen server, to the registry, and the check of the certificate. On macOS with TUN on, the request to the DNS server of the system goes past it if that server is in the local network. The name of the site in these requests:

- the provider sees it with a DNS server without encryption (like `8.8.8.8`), with a registry asked by WHOIS and in the check of the certificate;
- the provider does not see it with an encrypted DNS server (`https://…`, `tls://…`) and with a registry asked by RDAP.

Without TUN the requests of **Exact time** go past the VPN too, they hold no name of a site.

The AI assistant makes the same checks. With the VPN on it does not open the site directly and does not ask the DNS server of the system past the VPN until you ask to compare with the network without the VPN. When TUN is off, its requests to the chosen DNS server and to the registry go past the VPN too, and in the classic mode, when it checks where a site goes, it takes the address from the DNS of the system.

The keys of the **WireGuard keys** screen are saved nowhere. A key made by the AI assistant is kept in the conversation on this computer: [what is kept on the computer](docs/AI_CHAT.md#what-is-kept-on-the-computer).

### Traffic Profiler

![Traffic Profiler, the Live tab](docs/screenshots/06-traffic-profiler.png)

Always-on background capture with a 60-second × 3000-event rolling buffer. Two data sources joined by connection ID. With the classic core they are Clash API `/connections` (per-process metadata from sing-box) and the sing-box log tail (DNS resolves, router matches, outbound dials); in daemon mode and on a remote machine both come over gRPC.

Per-process view has four sub-tabs:

- **Live** — newest-first event stream with color coding by kind.
- **Domains** — aggregated unique domains sorted by bytes; tap to see CNAME chain, all IPs, outbound chain, issues.
- **IPs** — useful for hostless connections (raw TCP without SNI sniff).
- **Connections** — per-connection timeline; tap to see rule, outbound, CNAME chain, issues.

Issue classification surfaces concrete problems: `DnsTimeout` (DNS resolver did not respond), `TcpRstEarly` (TCP closed <1s with 0/0 bytes — firewall RST / TLS fail / block). **Verbose logs (debug)** toggles `log_level=debug` with atomic config rebuild and revert. Pre-session backfill copies the last 60 seconds of matching events into a new session, so you don't lose the first seconds of the problem you started recording for.

### System tray

The tray icon stays visible after the main window is closed and provides:

- **Start / Stop** sing-box.
- **Proxy switcher** — when Clash API is on, the active group's proxies appear as a submenu with current selection marked. Switching from the tray triggers the same path as switching from the server list. On a large group the submenu shows the active node and the first 50 others, then **N more — in the Servers window…**, which opens the server list.
- **Show main window** / **Exit**.

Combined with `-tray` CLI flag, this is the headless-style operating mode: launcher starts hidden, you control everything from the tray, the main window opens only when you need to configure.

Keyboard shortcuts (work regardless of which tab is focused, unless a text field is consuming input):

| Shortcut | Action |
| --- | --- |
| `⌘R` / `Ctrl+R` | Reconnect (kill sing-box for restart — supervisor auto-recovers) |
| `⌘U` / `Ctrl+U` | Update subscriptions |
| `⌘P` / `Ctrl+P` | Ping all proxies (same as the **Test** button above the server list) |

### Headless control plane — Debug API

Local HTTP API on `127.0.0.1`, bearer-auth, off by default. About 70 local methods (plus the `/remote/*`, `/daemon/*` and `/chains/*` groups when their capability is on):

| Group | Coverage |
| --- | --- |
| **Health & info** | health-check (no auth), launcher / sing-box / API version |
| **State read** | running state, active proxy, group, proxy list, full state, resolved outbounds |
| **State write** | rules / DNS / DNS-rules with `replace` and `append` modes, schema-validated before commit, mutex per state path |
| **Actions** | start / stop / update-subs / ping-all / rebuild-config — synchronous triggers |
| **Logs & checks** | `/logs`, switching an exit, does a site open, country of an exit, one-call overview |
| **Traffic Profiler control** | start / stop / clear / live snapshot / sessions list / export / drop / processes / verbose toggle |
| **Snapshot & diagnostics** | `/debug/snapshot` — template + state + cache + config as one JSON for bug reports; `/debug/goroutines` — stack dump of every goroutine without stopping the process; `/debug/ui` — overlay stack and focus of every window, `/debug/ui/overlays/clear` unfreezes a window blocked by a stale overlay |

Use cases: automation scripts (`bash` + `curl`), MCP wrappers for AI agents, CI/CD validation of new templates, headless deployment, regression fixtures. No public, documented, scriptable HTTP API of this scope exists in any other desktop sing-box client.

**Full reference + curl cookbook:** [`docs/API.md`](docs/API.md). [Design notes](SPECS/038-F-C-DEBUG_API/SPEC.md).

Toggle in **Settings → Debug API (localhost)**.

### Auto-update and supervision

- **Process supervision** — a core that fails to start is not restarted, and its own error is shown at once; a core that stops while working is restarted once without a pop-up, and a second stop shows the reason. Graceful shutdown with a 2-second deadline.
- **Per-source heartbeat** (every hour) — refreshes only stale subscriptions, 15-second retry on failure, immediate retry on VPN-event with 5-second anti-storm cooldown.
- **Atomic writes** — `stage → rename` for config, state and settings. Kill -9 or power loss never leaves a half-written file. A failed fetch leaves the stored nodes of the subscription as they were.
- **Power-event aware** — sleep/resume listener; no HTTP request hangs after wake.
- **Self-update** — pinned sing-box version auto-downloaded on mismatch; launcher self-update checks once at startup with a popup notification.

## Subscription provider compatibility

Verified to work with the canonical subscription-header protocol used by these panels:

| Panel | Subscription URL format | [HWID-binding](SPECS/061-F-C-SUBSCRIPTION_HEADER_PROTOCOL/SPEC.md) |
| --- | --- | --- |
| **Marzban** | `https://panel.example.com/sub/<token>` | yes — `X-Hwid` + `X-Hwid-Limit` |
| **Marzneshin** | `https://panel.example.com/sub/<token>` | yes |
| **Remnawave** | `https://panel.example.com/sub/<token>` | yes — canonical XTLS-format announce headers |
| **NashVPN** | `https://sub.example.com/<token>` | yes — provider returns empty body without HWID headers |
| **V2Board / Xboard** | `https://panel.example.com/api/v1/client/subscribe?token=<...>` | partial — `subscription-userinfo` only |
| **3X-UI / X-UI** | direct vless/vmess/trojan URIs | n/a |
| **Sing-box subscription** | any compatible `sing-box export` source | n/a |

User Agent: `singbox-launcher/<version> (<os> <arch>)`. Privacy controls in Settings:

- **Send device ID** — opt-out toggle for `X-Hwid`. If disabled, HWID-binding panels may refuse to serve the subscription.
- **Hash device model** — sends `hash(model)` instead of plain model string.
- **Device ID (HWID)** — random UUIDv4, not derived from hardware. Regenerate at any time.

## Requirements

### Windows

- **Recommended:** Windows 10 / 11 (x64).
- **Legacy:** Windows 7 (x86/x64) via separate build `singbox-launcher-<version>-win7-32.zip` with the sing-box-lx fork core (32-bit `windows-386-legacy-windows-7` build — **XHTTP and AmneziaWG work on Win7 too**) and 32-bit `wintun.dll`.
- [sing-box-lx](https://github.com/Leadaxe/sing-box-lx/releases) — fork core, auto-downloaded via the Local tab on **all** Windows builds, including the Windows 7 32-bit `legacy-windows-7` asset.
- [WinTun](https://www.wintun.net/) (wintun.dll, MIT license) — auto-downloaded via the Local tab.

### macOS

- **Universal** (recommended): Apple Silicon and Intel, macOS 12 (Monterey) and newer. Apple Silicon needs macOS 13 (Ventura) for the core.
- **Intel-only legacy build** (`macos-catalina.zip`): Intel Macs on macOS 10.13 (High Sierra) to 11 (Big Sur).
- On an Intel Mac with macOS older than 13 the launcher installs the legacy core build (minimum macOS 10.13, as sing-box upstream), which has no naive protocol: naive nodes are left out of the config with a warning. On macOS 13 and newer every protocol is available.
- [sing-box-lx](https://github.com/Leadaxe/sing-box-lx/releases) — fork core, auto-downloaded via the Local tab.
- **Daemon mode** (optional; macOS, Windows 10/11 x64 and arm64) additionally needs a core built with the `lxd` subcommand (`with_lx_command`). The pinned `RequiredCoreVersion` ships it (the current value lives in `internal/constants/constants.go` — the single source of truth). See [docs/DAEMON_AND_REMOTE.md](docs/DAEMON_AND_REMOTE.md).

### Linux

Pre-built binaries are not distributed. Build from source — see [Building from source](#building-from-source). Help with testing on common distros is welcome — please open an issue with feedback.

## Installation

### Windows

#### Option 1: installer (recommended, Windows 10 / 11 x64)

1. Download `singbox-launcher-<version>-win64-setup.exe` from [Releases](https://github.com/Leadaxe/singbox-launcher/releases) and run it — one administrator prompt. The program goes to `C:\Program Files\singbox-launcher`, your data to `%LOCALAPPDATA%\singbox-launcher`; the core, `wintun.dll`, the template and Mesa3D are inside, nothing is downloaded on first launch.
2. Optional tasks: desktop shortcut, Start with Windows, software OpenGL (Mesa3D) for RDP / VMs without a GPU.
3. Open **Configurator** → paste your subscription URL → look through the tabs → **Save** → **Start**.

Installing a newer version over it keeps your data; Setup closes a running launcher by itself (the VPN is stopped cleanly). **Settings → Apps** uninstalls it and asks whether to remove your data as well. The installer is not code-signed yet: SmartScreen may show "Windows protected your PC" — **More info → Run anyway**.

#### Option 2: portable ZIP

1. Download from [Releases](https://github.com/Leadaxe/singbox-launcher/releases) — regular archive for Win 10/11, `singbox-launcher-<version>-win64-full.zip` if you want everything inside (core, `wintun.dll`, template, Mesa3D for RDP/VMs without a GPU — nothing is downloaded on first launch), `singbox-launcher-<version>-win7-32.zip` for Windows 7 (no installer there).
2. Extract to a folder your account can write to (e.g. `D:\Tools\singbox-launcher` or a folder in your profile): the zip ships `portable.txt`, so settings stay next to the program. `C:\Program Files\…` works too, but only administrators can write there, so the marker is ignored and data lives in `%LOCALAPPDATA%\singbox-launcher` (see [Where data lives](#where-data-lives)).
3. Run `singbox-launcher.exe`. It starts **without administrator rights**, with no UAC prompt.
4. **Local** tab → **Download** to fetch `sing-box.exe`, then **Download wintun.dll** if needed.
5. Open **Configurator** → paste your subscription URL → look through the tabs → **Save** → **Start**.

**TUN and administrator rights.** Proxy mode (`proxy-in` with the system proxy) needs no rights. TUN (the default) creates a network adapter and changes routes, which Windows allows only to administrators: **Start** without rights shows a dialog — **Restart as administrator** (one UAC prompt; the launcher restarts elevated, with the same data, and starts the VPN) or **Switch to proxy mode** (turns TUN off and the system proxy on). An elevated window has `(Administrator)` in its title. With TUN on, the launcher asks for these rights right at start (one UAC prompt, it keeps `-tray`/`-start`); turn this off in Settings → Connection → **Ask for administrator rights at start when TUN is enabled**.

**Start with Windows**: **Settings → Connection → Start with Windows** starts the launcher in the tray at sign-in (the `singbox-launcher` value in `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`); **Connect VPN at sign-in** also starts the VPN — in proxy mode directly, with TUN through the dialog above. Installers can set it with `singbox-launcher.exe -autostart=on|off`.

<a id="lxbox-links"></a>
**lxbox:// links**: the checkbox **Settings → Connection → Open lxbox:// links in this app** shows which program the system opens for them, and changes it.

- **Windows, installer:** on by default; Setup writes `HKLM\Software\Classes\lxbox`. Turning it off asks for administrator rights once, and an update does not turn it back on. The uninstaller removes the entry.
- **Windows, portable zip, and Linux:** off by default. **A click on a link needs this checkbox.** It creates `HKCU\Software\Classes\lxbox`, on Linux `~/.local/share/applications/singbox-launcher-links.desktop` and a line in `mimeapps.list`. Turning it off or **Remove all data…** deletes them. If you only delete the program folder, the entry stays; if you move the folder, tick the box again.
- **macOS:** the system does it itself while the app is installed.
- If the links are opened by another program, the line under the checkbox names it; tick the box to take them over. A choice made in Windows itself (Settings → Apps → Default apps) can only be changed there.

**Windows 7 (`win7-32`)** keeps the old model: it always runs as administrator (a UAC prompt on every start), so TUN works at once without the dialog above; data stays next to the program (`portable.txt` is honored even in `C:\Program Files\…`), with no installer, no daemon service and no Start with Windows.

Moving from a portable copy to the installer: in the old copy switch off **Settings → Storage → Portable mode** (the data moves to `%LOCALAPPDATA%\singbox-launcher`), then install — or carry the settings over with LX Backup. If the old copy is still around, **Open file…** in the configurator's **Read** dialog loads its `bin\wizard_states\state.json` (or any snapshot there), and **Import from file…** in the Remote tab's **+ Add** window brings its remote servers from `bin\remote-daemons.json`.

### macOS

#### Option 1: install script (recommended)

```bash
curl -fsSL https://raw.githubusercontent.com/Leadaxe/singbox-launcher/main/scripts/install-macos.sh | bash
```

Installs to `/Applications/`, removes quarantine attributes, fixes permissions, ensures compatibility with Apple Silicon and recent macOS. It puts the core into the data folder and the template into the bundle, so the first start downloads nothing. At the end it offers to create the protected core copy for TUN: TUN is the system-wide VPN mode, the core needs root, and the launcher starts only the copy at `/Library/PrivilegedHelperTools/sing-box-lxd` with root (one administrator password prompt; if you skip it, the launcher asks on the first TUN start). If the Mac clock is far behind, downloads fail with `curl: (60) … certificate is not yet valid` — turn on automatic date and time. For a specific version:

```bash
curl -fsSL https://raw.githubusercontent.com/Leadaxe/singbox-launcher/main/scripts/install-macos.sh | bash -s -- v1.1.0
```

#### Option 2: Homebrew

```bash
brew install --cask leadaxe/tap/singbox-launcher
```

The Cask lives in [Leadaxe/homebrew-tap](https://github.com/Leadaxe/homebrew-tap) and follows stable releases (updated within a few hours of a release); `brew upgrade --cask singbox-launcher` updates the app, data in `~/Library/Application Support/singbox-launcher` stays. It installs only the `.app` and clears its quarantine attribute, like the script; the core and template are downloaded on the first start. `brew uninstall --zap --cask singbox-launcher` also removes the data and logs.

#### Option 3: manual install

1. Download the macOS ZIP from [Releases](https://github.com/Leadaxe/singbox-launcher/releases) and extract it.
2. Remove quarantine:
   ```bash
   xattr -cr "singbox-launcher.app" && chmod +x "singbox-launcher.app/Contents/MacOS/singbox-launcher"
   ```
3. Double-click `singbox-launcher.app`, or `open singbox-launcher.app` from terminal. If macOS still blocks the app, allow it via **System Settings → Privacy & Security → Open Anyway**.

### Linux

Build from source ([Building from source](#building-from-source)), then:

```bash
chmod +x singbox-launcher
./singbox-launcher
```

`sing-box` is auto-downloaded on first launch into the data directory's `bin/` (see [Where data lives](#where-data-lives)). Search order: `SINGBOX_LAUNCHER_CORE` (explicit path) → downloaded/data `bin/sing-box` → a core shipped next to the binary → `PATH`. `PATH` is checked **last**, not first — a distro-packaged `sing-box` is almost never the `sing-box-lx` fork this launcher needs (XHTTP, AmneziaWG). Set `SINGBOX_LAUNCHER_CORE` to point at a specific binary if you need one from `PATH` anyway. Note: `setcap cap_net_admin+ep` does not stick on a home partition mounted `nosuid` — either run with `sudo` or move the binary to a partition without that flag.

## Where data lives

The launcher separates three roles instead of keeping everything next to the executable: the **program** (read-only: the binary, shipped template/locales/core), **data** (state, subscriptions, downloaded core/template, caches), and **logs**.

| Platform | Program (read-only) | Data | Logs |
|---|---|---|---|
| Linux | directory of the executable | `$XDG_DATA_HOME/singbox-launcher` (default `~/.local/share/singbox-launcher`) | `$XDG_STATE_HOME/singbox-launcher/logs` (default `~/.local/state/singbox-launcher/logs`) |
| macOS, installed as `.app` | `…app/Contents/MacOS` | `~/Library/Application Support/singbox-launcher` | `~/Library/Logs/singbox-launcher` |
| macOS, bare binary | directory of the executable | same as program (portable) | `<program>/logs` |
| Windows | directory of the `.exe` | `%LOCALAPPDATA%\singbox-launcher` | `%LOCALAPPDATA%\singbox-launcher\logs` |
| Any platform, **portable mode** | directory of the executable | same as program | `<program>/logs` |

Inside the data directory, the layout is the same `bin/…` tree previous versions kept next to the executable — `bin/config.json`, `bin/wizard_states/` (`state.json`, named snapshots, `remote/<machine-id>/` per paired machine), `bin/rule-sets/*.srs`, `bin/sing-box(.exe)`, `bin/wintun.dll` — it is a stable contract external tools (backup scripts, MCP servers, CI) can rely on.

**Portable mode** keeps everything next to the program folder — the classic "flash drive" layout. It is on by default in every Windows zip release (a `portable.txt` marker ships with it; the installer ships none and removes a leftover one); toggle it from **Settings → Storage → Portable mode**, which moves your data and restarts the app, or drop/remove `portable.txt` next to the executable yourself. It is unavailable on macOS `.app` builds and unnecessary on a bare macOS binary (already portable).

**Environment overrides** (for Flatpak wrappers, packaging, CI, or a non-default disk layout), each independent of the others:

- `SINGBOX_LAUNCHER_DATA_DIR` — where state/cache/downloaded core live.
- `SINGBOX_LAUNCHER_LOG_DIR` — where logs are written.
- `SINGBOX_LAUNCHER_CORE` — an explicit path to the `sing-box` binary to run, bypassing the search order above.

**See where things actually are**: **Settings → Storage** lists Mode/Program/Data/Logs/Core/Template with per-row **Open** buttons and a **Copy paths** button (paste the result into a bug report). On a machine where the window won't come up (e.g. NixOS without a working GL driver), run `singbox-launcher -paths` to print the same block to stdout and exit.

**Remove the launcher and its data**: the program folder itself (the executable, on macOS the `.app`) is yours to delete however you like — the launcher never touches it. To also remove data and logs cleanly, use **Settings → Storage → Remove all data…**, or run `singbox-launcher -purge-data` for a dry-run listing (add `-yes` to actually delete). The VPN must be stopped first either way. On Windows it also removes the **Start with Windows** entry if it points to this copy; on Windows and Linux, the [lxbox:// links](#lxbox-links) entry of this copy too. Without administrator rights, network cleanup (ghost adapters, firewall rules) and leftovers inside a protected program folder are skipped and marked *Requires administrator rights*. An old copy of the data left in `Program Files` is migrated into `%LOCALAPPDATA%` again on the next start; running `"<exe>" -purge-data -yes` from an administrator command prompt finishes the job.

**Upgrading on macOS**: if data used to live inside an older `.app` bundle, the first launch of a version with this data layout migrates it automatically into `~/Library/Application Support/singbox-launcher`. Dragging a new `.app` over the old one in Finder replaces the bundle (and anything still inside it) *before* the new binary ever runs, so migration cannot save data that way — **take a Backup first** (Configurator → Final → Backup) or update in place with `build/build_darwin.sh -i`, which only swaps the executable.

## Building from source

See platform-specific guides:

- **Windows** — [docs/BUILD_WINDOWS.md](docs/BUILD_WINDOWS.md) (Go 1.26+, GCC required, optional `rsrc` for icon)
- **macOS** — `./build/build_darwin.sh [universal|arm64|intel|legacy]` (`legacy` = Intel, macOS 10.13+, needs the Go from `build/setup_go_for_macos1013.sh`), optional `-i` to install/update in `/Applications`. With no build type it targets **this Mac's architecture** — the fast path for local work; pass `universal` for a release build
- **Linux** — [docs/BUILD_LINUX.md](docs/BUILD_LINUX.md) (Go 1.26+, OpenGL + X11 dev packages, or Docker build)

Quick reference:

```bash
git clone https://github.com/Leadaxe/singbox-launcher.git
cd singbox-launcher

# macOS — build for this Mac and install into /Applications
./build/build_darwin.sh -i

# macOS — universal binary (releases)
./build/build_darwin.sh -i universal

# Linux — build script with package check
./build/build_linux.sh

# Windows — see docs/BUILD_WINDOWS.md
build\build_windows.bat
```

## Tests

Use the centralized scripts in `build/` — they exclude GUI packages that require OpenGL on headless runners:

```bash
./build/test_linux.sh    # Linux
./build/test_darwin.sh   # macOS
build\test_windows.bat   # Windows
```

To run GUI tests locally, set `TEST_PACKAGE` manually inside the script or invoke `go test` directly on the desired path.

## Documentation

- **[docs/README.md](docs/README.md)** — index of every document in `docs/`.
- **[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)** — full project architecture map.
- **[SPECS/CONSTITUTION.md](SPECS/CONSTITUTION.md)** — architectural invariants.
- **[SPECS/](SPECS/)** — 200+ feature and task specs (HWID protocol, traffic profiler, debug API, preset bundles, state-as-template-diff, atomic writes, typed event bus, daemon core engine, remote machines, …).
- **[docs/API.md](docs/API.md)** — Debug API reference with a curl cookbook.
- **[docs/DAEMON_AND_REMOTE.md](docs/DAEMON_AND_REMOTE.md)** — daemon core engine, pairing, and remote-machine management.
- **[docs/SECURITY_MODEL.md](docs/SECURITY_MODEL.md)** — what runs with higher rights and by which rules; how to report a vulnerability — [SECURITY.md](SECURITY.md).
- **[docs/WIZARD_TEMPLATE.md](docs/WIZARD_TEMPLATE.md)** — `wizard_template.json` syntax reference for VPN providers shipping a custom template.
- **[contract/docs/generated/index.md](contract/docs/generated/index.md)** — the per-scheme field reference, generated from the shared registry: link parameters, body fields and the [degradation codes](contract/docs/generated/warnings.md) a node can carry.
- **[docs/Protocols.md](docs/Protocols.md)** — what the launcher reads besides plain links: Xray and sing-box JSON, `.conf`, `.ovpn`, Amnezia profiles; hop chains and share URIs.
- **[docs/DIRECTION_FILTERS.md](docs/DIRECTION_FILTERS.md)** — which nodes a Direction takes, name prefixes, the `skip` list.
- **[docs/TRAFFIC_PROFILER.md](docs/TRAFFIC_PROFILER.md)** — Traffic Profiler user guide.
- **[docs/TEMPLATE_REFERENCE.md](docs/TEMPLATE_REFERENCE.md)** — `wizard_template.json` schema reference.
- **[docs/BUILD_LINUX.md](docs/BUILD_LINUX.md)** — building and running on Linux.
- **[docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md)** — known problems by platform and where their solutions live.

## Troubleshooting

| Symptom | First check |
| --- | --- |
| sing-box won't start | **Local → Download** fetches the core. If Start still fails, open **Diagnostics → Log window → Core** and read the `FATAL` line — see [the core does not start](docs/TROUBLESHOOTING.md#the-core-does-not-start-the-log-says-fatal) (`default outbound not found`, `dependency[…] not found`, port 9090 in use). |
| Core / `wintun.dll` / translations do not download (GitHub blocked) | Mirrors are tried automatically; otherwise download by hand or use the Windows installer / `win64-full.zip`, which need no downloads — see [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md#downloading-the-core-wintundll-or-translations-hangs-or-fails). |
| `x509: …` certificate errors | Clock, antivirus HTTPS scanning, an IP sent as SNI — see [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md#x509-and-other-certificate-errors). |
| Configurator Save fails | Read the Internal tab of the **Log window**; the validation error is logged there. |
| Server list is empty / disabled | sing-box is not running (the list is intentionally inert until the engine is up). |
| Subscription returns empty / errors | Check **Subscription identification** in Settings — HWID-binding panels need `Send device ID` enabled. Look at the ⚠ badge tooltip for provider announce. |
| Windows: Start shows “TUN needs administrator rights” | The launcher runs without administrator rights; TUN needs them. Choose **Install service**, **Restart as administrator** or **Switch to proxy mode** — see [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md#start-shows-tun-needs-administrator-rights). |
| Windows: VPN fails with “set ipv6 address: Element not found” | **Enable IPv6** is on but IPv6 is turned off in Windows. The window offers **Start without IPv6**; if IPv6 is off in the registry, also **Turn on IPv6 in Windows…** (administrator rights, then a Windows restart). |
| Windows: SmartScreen or the antivirus blocks the launcher or `sing-box.exe` | The files are not code-signed; check the SHA-256 against `checksums.txt` and add exclusions — see [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md#the-antivirus-deletes-or-blocks-the-launcher-or-sing-boxexe). |
| Windows: VPN at sign-in | **Settings → Connection** — see [Start with Windows](docs/TROUBLESHOOTING.md#start-with-windows-and-connecting-at-sign-in); with TUN it needs the service or Task Scheduler. |
| Linux: TUN asks for capabilities on every start | `setcap` goes on the core, not the launcher; repeat it after every core update; it is ignored on a `nosuid` partition — see [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md#start-asks-for-linux-capabilities-again-and-again). |
| Linux: password asked on VPN start/stop or network change | `systemd-resolved` + Polkit authorize each `resolvectl` D-Bus action separately — see [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md#linux). |
| The interface is in English | **Settings → Language** → Русский; if it is not listed, press the download button next to it and restart. |
| Win7 32-bit: tray icon shows but window is blank / empty frame | OpenGL 2.0 vs Fyne's 2.1+ requirement — see [docs/WIN7_OPENGL.md](docs/WIN7_OPENGL.md) for the Mesa3D drop-in fix. |
| Subscription auto-update silent | Open **Settings → Subscriptions** — confirm `Auto-update subscriptions` is on. Heartbeat is hourly; immediate retry fires on VPN-event. |
| Need full state for a bug report | Debug API `GET /debug/snapshot` packages template + state + cache + config into one JSON (see [docs/API.md](docs/API.md)); otherwise attach the files from **Diagnostics → Logs folder**. |

## Contributing

For substantial features the project uses a spec-driven workflow — write a SPEC under `SPECS/` describing schema, phases, invariants, and acceptance criteria before code. See [AGENTS.md](AGENTS.md) (contributor guide) and [SPECS/README.md](SPECS/README.md) (closing-task checklist) for details.

Standard flow:

1. Fork the repository.
2. Branch off `develop` (`git checkout -b feature/your-feature`).
3. For non-trivial work, draft a SPEC and open it as a discussion first.
4. Commit, push, and open a Pull Request against `develop`.

Code style: `gofmt`, `golangci-lint`. Public functions should be documented. New paths should log start / success / error per `SPECS/CONSTITUTION.md §5`.

## License

GNU General Public License v3.0 — see [LICENSE](LICENSE).

Commercial licensing from Leadaxe is available for uses that are not compatible with GPLv3. Commercial terms are negotiated privately and are not published in this repository. Contact: [leadaxe@gmail.com](mailto:leadaxe@gmail.com). See [LICENSING.md](LICENSING.md).

## Acknowledgments

- [SagerNet/sing-box](https://github.com/SagerNet/sing-box) — the proxy engine.
- [Fyne](https://fyne.io/) — cross-platform UI framework.
- All project contributors.

## Sponsor

The launcher is free and developed in spare time. If it is useful to you, you can support the work on [GitHub Sponsors](https://github.com/sponsors/Leadaxe) — card payment, monthly or one-time.

## Support

- **Telegram channel** — [@singbox_launcher](https://t.me/singbox_launcher)
- **Issues** — [GitHub Issues](https://github.com/Leadaxe/singbox-launcher/issues)

---

*Independent project. Not affiliated with the upstream sing-box project.*
