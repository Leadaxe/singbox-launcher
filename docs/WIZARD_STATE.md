# Wizard state (state.json)

**🌐 Language**: English | [Русский](WIZARD_STATE.ru.md)

`state.json` holds everything the user set up in the Configurator: sources,
Directions, rules, template variables, DNS. The launcher builds `config.json`
from it and from the template. This document describes schema v10, the only
form the launcher writes: which records the file has, what their fields mean,
how older files are read.

Three properties hold for the whole file:

- **A record is application metadata plus `body`**, and `body` is the sing-box
  object as it is ([SPEC 127](../SPECS/127-F-C-ONE_NAMESPACE_V8/SPEC.md)). The backup file uses the same records:
  [ONE_NAMESPACE.md](../contract/docs/ONE_NAMESPACE.md), [BACKUP.md](../contract/docs/BACKUP.md).
- **`kind` tells the records of one list apart.** An unknown `kind` in
  `sources[]` or in a container's `nodes[]` rejects the whole file: a newer
  build wrote it.
- **What comes from the template is stored as a reference**, not as a copy: a
  new template reaches the user without editing the state.

---

## 1. Files and layout

Paths are relative to the data directory (`DataDir`). Where it is on each
platform — [ARCHITECTURE.md](ARCHITECTURE.md), §7a; the running program prints it in
Settings → Storage.

**This machine:**

- `bin/wizard_states/state.json` — the current state. The Configurator opens it,
  every `config.json` build reads it.
- `bin/wizard_states/<id>.json` — named snapshots (Save As), the same shape. By
  default Save As also makes the snapshot current; untick the checkbox in the
  dialog to keep the current state. Without a `state.json` the checkbox is
  locked on.
- `bin/rule-sets/<tag>.srs` — copies of rule sets, downloaded or taken from a
  `file://` link; a source-format set is `<name>-<hash>.json`
  ([SPEC 187](../SPECS/187-F-C-RULE_SET_FILE_AND_JSON/SPEC.md)).
- `bin/subscriptions/<id>.raw` — subscription bodies of v6 and older. Only the
  migration reads them and then deletes them.

**A remote machine** ([SPEC 098](../SPECS/098-F-C-LOCAL_REMOTE_TABS/SPEC.md)) keeps everything in
`bin/wizard_states/remote/<id>/`, where `<id>` is its record in
`bin/remote-daemons.json`: `state.json`, named snapshots `<snap>.json`, the built
`config.json`, the `srs/` directory. Machines share no files: cleanup of unused
rule sets looks only at the states of the same machine. Removing a machine
deletes this directory and `bin/remote-daemons/<id>/` with its client keys.

In code the paths come from `internal/platform`: `GetWizardStatePathFor`,
`GetRemoteConfigPathFor`, `GetRuleSetsDirFor`. The directory of old subscription
bodies is built in `core/state/load_router.go`.

---

## 2. The root of the file

```jsonc
{
  "meta": {
    "version": 10,
    "schema": { "name": "sources_v10", "min_reader": 10 },
    "created_at": "2026-12-20T10:00:00Z",
    "updated_at": "2026-12-22T09:30:00Z",
    "migrations": ["ip_version_not_forced", "ip_version_prefer_ipv4_unset"]
  },
  "sources":    [ … ],   // §3.1–3.4
  "directions": [ … ],   // §3.5
  "rules":      [ … ],   // §3.6
  "vars":       [ … ],   // §3.7
  "dns":        { … },   // §3.8
  "warp":       { … },   // §3.9, absent when there are no accounts
  "mixins":     [ … ]    // §3.10, absent when there are none
}
```

| `meta` field | Meaning |
|---|---|
| `version` | The major version of the schema. A file with a number above 10 is not copied between machines and not patched through the API (`CheckSchemaCompatible`). |
| `schema` | An object since v9. Older launchers expect a string here and refuse the whole file instead of reading it with losses. |
| `comment` | The comment of a named snapshot. |
| `created_at`, `updated_at` | RFC 3339, UTC. |
| `target`, `target_platform`, `target_arch` | Which machine the config is for: `remote` plus GOOS / GOARCH of that machine. No `target` means this machine. |
| `late_presets_seeded` | Ids of the presets that were added to the rules by a template update, so a deleted one is not added again. |
| `migrations` | One-time value migrations already applied to the file (§7). |

---

## 3. Sections

### 3.1 `sources[]` — kinds of records

The order of the array is the order of the Sources tab.

| `kind` | What it is | Own fields |
|---|---|---|
| `server` | One node | `body`, `detour` |
| `chain` | A chain of hops ([SPEC 110](../SPECS/110-F-C-CHAIN_MULTIHOP/SPEC.md)) | `hops`, `body` with the settings |
| `auto` | A group of nodes ([SPEC 201](../SPECS/201-F-C-MANUAL_AUTO_GROUPS/SPEC.md)) | `group` |
| `folder` | A container the user fills | `nodes[]` and the container fields (§3.3) |
| `subscription` | A container the provider fills | `nodes[]`, `url` and the container fields (§3.3) |

Inside `nodes[]` the kinds are `server`, `chain`, `auto` and `unsupported`: an
entry of the subscription that could not be parsed. An unsupported node keeps
its place, the source text (`origin`) and the `reason`; it has no body and is
always off.

A field that is not legal for the `kind` is dropped on load
(`normalizeSourceShape`).

### 3.2 Fields of a node

| Field | When | Meaning |
|---|---|---|
| `kind`, `tag`, `enabled` | always | `tag` is the raw tag, before the container's prefix and postfix. It identifies the node inside its container: updates, on/off marks and links use it. |
| `origin` | the node came from text | `{kind, raw, sub_url}`. `kind` is the dialect: `uri`, `wg_ini`, `ovpn`, `singbox`, `xray`. `raw` is the text byte for byte. `sub_url` is the subscription a node in a folder was copied from. |
| `body` | `server`, `chain` | The sing-box outbound or endpoint without `tag` and `detour`. For a chain — `type`, `interrupt_exist_connections`, `rewrite`; the positions are in `hops`. |
| `detour` | `server` | Through which node to dial: a NodeLink (§3.4). |
| `hops` | `chain` | NodeLinks in packet order: the first hop is the closest to you, the last one is the address the site sees. |
| `group` | `auto` | `{group_type, default, members, strategy}`. `group_type` is `selector` or `urltest`; `default` is one of the members, for a selector; `strategy` is the object from §3.5, field `auto`. |
| `service` | relays from a subscription | The node arrived as a dialer inside another node's record. Directions do not offer it unless the subscription sets `relays_in_directions`. |
| `skip_tailscale_presets`, `allow_local`, `allow_lan`, `allow_gateway`, `own_routes` | own servers and folder members | Flags the template presets read as `@node.<field>`. Only `true` is stored. |
| `warp_profile` | own servers and folder members | The official format of a WARP server over WireGuard (the core key `profile: cloudflare`): `true`, `false`, or no field — the body decides. The build writes the key or takes it out; `body` itself does not change. |
| `disable_taildrop_commands`, `disable_taildrop_autosave` | Tailscale nodes | Do not accept the clipboard and links; do not save received files without asking. |
| `state_dir_id` | Tailscale nodes | The name of the tailnet state directory. Empty — the directory is named after the final tag. |
| `taildrop_double_copy` | Tailscale nodes | `{peer_id, peer_name}` — the device that receives what is copied twice. |
| `warnings` | the node was corrected | `[{code, path, value, params, applied}]`, codes from [warnings.json](../contract/registry/warnings.json). Derived data: recomputed on every load. |
| `rule_tag`, `rule_changes`, `disabled_by_rule` | nodes of a subscription | What the import rules did: the new name, the list of replacements, the node is off because of a rule ([SPEC 213](../SPECS/213-F-N-SUBSCRIPTION_IMPORT_RULES/SPEC.md)). |
| `reason` | `unsupported` | Why the entry was not parsed. |

The body keys of a chain `idle_timeout`, `strip_evasion` and `strip` are gone
from the core; they are dropped on load ([SPEC 189](../SPECS/189-F-C-CHAIN_DETOUR_REWRITE/SPEC.md)).

### 3.3 Fields of a folder and a subscription

| Field | Where | Meaning |
|---|---|---|
| `id` | both | ULID. The only identifier of the container: links use it as `folder_id`. Root nodes have an `id` as well, links do not use it. |
| `name` | both | The name in the list. |
| `nodes` | both | The nodes, ready for the build. The build does not parse subscription bodies again. |
| `detour` | both | The common detour of the container's nodes. |
| `tag_policy` | both | `{prefix, postfix}`. The final tag is prefix + raw tag + postfix. Variables: `{$tag}`, `{$scheme}`, `{$protocol}`, `{$server}`, `{$port}`, `{$label}`, `{$comment}`, `{$num}`. |
| `replace` | both | `{mode, tag, auto}` — the container goes into Directions as one group. `mode` is `manual`, `auto` or `both`; `both` gives a selector and `<tag>-auto`. No object — the nodes go in one by one. |
| `url` | subscription | The address of the subscription. |
| `identity` | subscription | What the request is signed with: `{user_agent, send_hwid, hwid, hash_device_model}`. A missing key means the app-wide setting. `device_os`, `ver_os` and `device_model` belong to L×Box, the launcher does not apply them. |
| `relays_in_directions` | subscription | Offer the `service` nodes to Directions. |
| `skip` | subscription | Which nodes not to take: [DIRECTION_FILTERS.md](DIRECTION_FILTERS.md). |
| `max_nodes` | subscription | The node limit of this subscription. |
| `import_rules`, `import_rules_enabled` | subscription | The rules that edit the nodes on every update, and the common switch; no switch means on. |
| `update` | subscription | `{interval_hours, auto_refresh}`. No `auto_refresh` means on. |
| `meta` | subscription | What the provider sent: `profile_title`, `profile_update_interval_hours`, `support_url`, `profile_web_page_url`, `content_disposition_filename`, `userinfo`, `provider_announce`. |
| `update_status` | subscription | The last update: `last_status`, `last_attempt_at`, `last_success_at`, `last_error_msg`, `http_status_code`, `nodes_count_fetched`, `truncated`, `warnings` and others. |
| `pending_disabled` | subscription | Tags to switch off on the first successful update; written by a backup import while `nodes` are still empty. |

The app-wide update interval and node limit are not in the state: they are
`default_subscription_reload` and `default_subscription_max_nodes` in
`bin/settings.json`.

```jsonc
{
  "kind": "subscription",
  "tag": "",
  "enabled": true,
  "id": "01KQCTRQBSSF0CCYFD2WWTVY9R",
  "name": "My VPN",
  "tag_policy": { "prefix": "BL:" },
  "nodes": [
    {
      "kind": "server",
      "tag": "Germany",
      "enabled": true,
      "origin": { "kind": "uri", "raw": "vless://…#Germany" },
      "body": { "type": "vless", "server": "de.example.com", "server_port": 443, "uuid": "…" }
    }
  ],
  // One group instead of the nodes: selector "BL:select" and "BL:select-auto".
  "replace": { "mode": "both", "tag": "BL:select", "auto": { "interval": "5m" } },
  "url": "https://example.com/sub.txt",
  "identity": { "user_agent": "Happ/2.0" },
  "update": { "interval_hours": 4 }
}
```

### 3.4 Links between nodes: NodeLink

`detour`, chain hops, group members and a group's default use one object
([NODE_LINK.md](../contract/docs/NODE_LINK.md)):

| Field | Meaning |
|---|---|
| `folder_id` | The `id` of the container. Empty — the link names a root tag: a root node, a Direction, a template tag. |
| `tag` | The raw tag of the node in the container, or the final root tag. |
| `type` | Group members only: `node`, `direction`, `folder` or `subscription`. The last two take the whole container. |
| `filter`, `invert` | Members that are a whole container: a regular expression over the final tags, and "everything except the matches". |

### 3.5 `directions[]`

A Direction is a named target of rules ([SPEC 104](../SPECS/104-F-C-LAUNCHER_CHANNELS_MODEL/SPEC.md)). The build turns it into a
`selector` and, when `auto` is set, into a `urltest` named `<tag>-auto`. The
twin is not stored: it is expanded on every build
(`core/config/direction_twins.go`).

| Field | Meaning |
|---|---|
| `tag` | The only name of the Direction. Renaming rewrites every reference to it (`ui/configurator/business/direction_rename.go`). |
| `disabled` | Not built and not offered as a target. It lives only in the record itself: `disabled: true` in the edit of an older file moves there on load, `false` is dropped. |
| `type` | `selector`; the JSON tab may set `urltest`. |
| `options` | sing-box options of the group. Keys of another type stay in the state but do not go into the config: `default` for `urltest`; `url`, `interval`, `tolerance`, `idle_timeout`, `mode`, `balancer` for `selector`. |
| `filters` | Which nodes go in: `/re/i`, `!/re/i` over the final tags. |
| `preferredDefault` | The same language; the first matching node becomes the default. Has no effect for `urltest`. |
| `addOutbounds` | Extra options: `direct-out`, `block-out`, Directions that stand higher in the list. |
| `auto` | Auto-select. No object — no twin. |
| `prefer_block` | `true` — with both `direct-out` and `block-out` in the direction, no twin and no match of `preferredDefault`, the default is `block-out`. No field — the core takes the first option. |
| `comment` | A comment for the user. |
| `required` | The Direction cannot be deleted; the flag comes from the template. |
| `ref`, `updates` | The link to the template or a preset and the edits on top of it (§5). |

`auto`: `mode`, `url`, `interval`, `tolerance`, `idle_timeout`,
`interrupt_exist_connections`; for `balancer` also `pool`, `pool_tolerance`,
`sticky_hash`.

| `auto.mode` | What the group does |
|---|---|
| no key (`fastest`) | Takes the fastest node, with `tolerance`. |
| `balancer` | Spreads connections over a pool of the best nodes. |
| `hold` | Holds a node until it fails, then takes the fastest. |
| `failover` | Takes the first live node in list order and returns to the higher one. |

### 3.6 `rules[]`

One list of route rules. The order is set by `num`, not by the place in the
array: the place only decides between equal numbers
([SPEC 106](../SPECS/106-F-C-PRESET_MODEL_UNIFICATION/SPEC.md)).

A rule can point at a Direction, a template tag, a root server, a chain, an auto
group and a server in a folder. Nodes of subscriptions are not targets: the
provider renames them on updates.

If the target is a subscription node anyway, is switched off or is gone, the rule
stays in the state with that target and the build leaves it out; Final names such
rules. A rule on a group that did not come out of the build goes to `route.final`;
a rule of several parts is left out in that case too.

| Field | Type | When | Description |
|------|-----|-------|----------|
| `kind` | string | always | Discriminator: `preset` \| `inline` \| `srs`. |
| `id` | string | optional | Metadata of the other side (LxBox). The launcher neither generates nor reads it — it carries it through without loss. |
| `ref` | string | `kind=preset` | A reference to `template.presets[].id`. |
| `name` | string | `kind=inline` \| `srs` | The display name. The source of `StableRuleID` — the same string that lived in `body.name` before v8. |
| `enabled` | bool | always | The common toggle. |
| `num` | int | optional | The position on the sparse order axis ([SPEC 106](../SPECS/106-F-C-PRESET_MODEL_UNIFICATION/SPEC.md); `order_num` before v8). Absent = not yet placed — `MarkRuleOrder` assigns a number on the next load. |
| `refs` | string[] | old form, read only | Before v9 — the rule's set links (`http(s)://` or `file://`). Since v9 they live in `body.refs` of a simple rule (below); a record `refs` is lifted into the root of the body on load and never written. |
| `vars` | object | `kind=preset`; `inline` of several parts | Preset var values (`body.vars` before v8) — **the diff only** against the template defaults. An empty map means everything is default. Bump the template → the user automatically gets the new defaults for vars they never touched. |
| `srs_mode`, `update_interval_hours`, `download_detour` | string, int, string | `kind=srs` \| `preset`, optional | Rule-set settings of the rule ([SPEC 185](../SPECS/185-F-C-SRS_AUTO_UPDATE/SPEC.md)): who downloads the sets (`local` — the launcher, `remote` — the core), the refresh interval in hours (`0` — never) and the outbound the core downloads through in remote mode. Absent = the global value (template vars `srs_mode`, `srs_update_interval_hours`, `srs_download_detour`). |
| `body` | raw JSON | `kind=inline` \| `srs` | **The sing-box route rule as it is**, as a condition tree: a simple rule (conditions) or `type: logical` with `mode: and \| or`, `rules[]`, `invert`, nested without limit. The target — `"outbound": "<tag>"`, or `"action": "reject"` (+ `"method": "drop"`) — sits at the root only. A simple rule may carry `refs` (its set links). A preset record has no body — its rule lives in the template. |
| `dns` | object | `kind=inline` \| `srs`, optional | DNS options of the rule ([SPEC 172](../SPECS/172-F-C-RULE_DNS_MIRROR/SPEC.md)): `enabled` and `serverTag` — which server answers for the names of the rule; `forceIpv4` — an empty answer to AAAA; `blockHttps` — an empty answer to HTTPS/SVCB; `fixedIps` — answer with these addresses. The build derives the DNS rules, they are not stored in `dns.rules`. |
| `resolve` | object | `kind=inline` \| `srs`, optional | `{strategy}` — the IP version of the rule: `prefer_ipv4`, `prefer_ipv6`, `ipv4_only`, `ipv6_only`. |

**`kind` is derived** (since v9): `srs` when any simple rule of the tree has
`refs`, `inline` otherwise. A rule with condition groups is stored as
`logical and`: plain conditions first, then each group; a single group with no
other conditions is the group itself.

**A rule of several parts** (contract 1.1.215): `body` of an `inline` record may be an
array of sing-box rules. The build emits them one after another in the place of
the record; `dns`, `resolve` and the rule-set settings do not apply to it. A part
with `"outbound": "@outbound"` goes to the Direction from `vars.outbound`.

**Rule-set tags come from the rule name** (contract §6.13, [SPEC 188](../SPECS/188-F-C-RULE_CONDITIONS_TREE/SPEC.md)). The build
walks the tree: each link of `refs` becomes a `rule_set` entry, and the domain
and address keys of a simple rule that has links (`domain*`, `ip_cidr`) go into
the rule's own inline set. Tags: `B` = the rule name with edges trimmed
(`unnamed` if empty), deduplicated along the axis as `B (2)`, `B (3)`, …; every
link is `B:<stem>`, the stem being the file name from the link path without
`.srs` / `.json` (contract 1.1.182: `Ai:geosite-google`); two links of a rule
with the same stem get `B:<stem>-<h8>` both (first 8 hex of sha256 of the
link), a link without a file name `B:<h8>`; the inline set of the root is `B`
itself, of a tree leaf `B:inline:<path>`. The emitted rule gets
`rule_set: [handwritten…, links…, inline]`. A handwritten `rule_set` pointing
at earlier tags (`user:<id>` / `user:<id>:N` and the interim `B`, `B:<h8>`,
`B:inline`) inside rule bodies and your own DNS rules is rewritten on first
load; a template has to be updated by hand. A handwritten `rule_set` naming a set that is not emitted drops
the rule instead of failing the core. Copy file names follow the link, not the
tag, so nothing is downloaded again.

**Reading and writing the body.** `DecodeBody()` is the only reader: it returns a
*view* (`PresetBody` / `InlineBody` / `SrsBody`) assembled from the record fields
and the body, where `Outbound` is derived from the body (`action: reject` →
`"reject"`, `+ method: drop` → `"drop"`, otherwise `body.outbound`). The only
writers are `NewPresetRule` / `NewInlineRule` / `NewSrsRule` and
`(*Rule).SetOutbound`, which rewrites the target without touching the other keys
or their order.

**JSON examples — the three kinds:**
```jsonc
// 1. A preset-ref rule (all the semantics live in template.presets["russian"])
{
  "kind": "preset",
  "ref": "russian",
  "enabled": true,
  "num": 960,
  "vars": { "out": "proxy-out" }   // only the overridden vars; no body
}

// 2. Inline user rule — body is the sing-box rule itself
{
  "kind": "inline",
  "name": "BitTorrent direct",
  "enabled": true,
  "num": 1000,
  "body": {
    "protocol": "bittorrent",
    "outbound": "direct-out"
  }
}

// 3. Rule-set user rule — links inside the body, next to other conditions
{
  "kind": "srs",                       // derived: the tree has refs
  "name": "Streaming",
  "enabled": true,
  "num": 1010,
  "body": {
    "refs": ["https://example.com/netflix.srs"],   // tag "Streaming:netflix", `rule_set` is written by the build
    "domain_suffix": ["nflxvideo.net"],            // goes into the inline set "Streaming"
    "port": [443],
    "outbound": "direct-out"
  },
  "dns": { "enabled": true, "serverTag": "cf" }
}

// 4. A tree: "port 443 AND (any of: ads set, private source)"
{
  "kind": "srs",
  "name": "Ads on 443",
  "enabled": true,
  "num": 1020,
  "body": {
    "type": "logical", "mode": "and",
    "rules": [
      { "port": [443] },
      { "type": "logical", "mode": "or", "rules": [
          { "refs": ["https://example.com/oisd.srs"] },
          { "source_ip_is_private": true } ] }
    ],
    "action": "reject"
  }
}
```

### 3.7 `vars[]`

Values of template variables the user changed: `[{ "name": …, "value": … }]`. The
value is always a string, the type is declared by the template. A name the
template does not declare is not loaded into the Configurator and is not written
back.

```jsonc
[
  { "name": "tun", "value": "true" },
  { "name": "route_final", "value": "proxy-out" },
  { "name": "dns_final", "value": "cloudflare_doh" },
  { "name": "clash_secret", "value": "…" }
]
```

`route_final` is the default direction. It changes when the user picks another one,
when that Direction is renamed, or when it is deleted and a replacement is
picked. Neither opening the Configurator nor a build changes it. While the target
is a switched-off Direction, a subscription node or something that no longer
exists, the build puts the template's required Direction (`proxy-out`) in the
config instead; for a saved `reject`, `drop` or `block` it puts `block-out`, for
`direct` — `direct-out`. If the replacement is switched off or missing too, the
build stops and `config.json` stays as it was.

`clash_secret` is the secret of the Clash API in `config.json`; the launcher
generates it. The token of the Debug API is not here: it is `debug_api_token` in
`bin/settings.json`.

Variables of a preset are in the rule record (`rules[].vars`), variables of a
template DNS server — in the server record (`dns.servers[].vars`).

### 3.8 `dns`

| Field | Type | Description |
|------|-----|----------|
| `strategy` | string (omitempty) | An in-memory fallback duplicate of `vars["dns_strategy"]`. `vars` is the source of truth. Not written to disk when zero. |
| `final` | string (omitempty) | The same, duplicating `vars["dns_final"]`. |
| `default_domain_resolver` | string (omitempty) | The same, duplicating `vars["dns_default_domain_resolver"]`. |
| `servers` | `[]DNSServer` | Entries with a `kind` discriminator (see below). The list belongs to the user: template servers are seeded into it once ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md), below). |
| `rules` | `[]DNSRule` | Entries with a `kind` discriminator. The DNS tab writes the DNS parts of presets in a row, in the order of `num` of their rules; `user` ones stand above or below. `enabled` of a `preset` is “DNS part of the rule” in the window of the preset. |
| `template_catalog` | `[]string` (omitempty) | **[SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md), contract 1.1.135.** The tags of `template.dns_options.servers[]` the list has already been seeded with, in template order. Absent — the list was never seeded (a state written before the catalog appeared; the first load seeds it). The backup file carries the same field as the source's catalog. |

**`servers[i]` — `DNSServer` ([SPEC 056-R-N](../SPECS/056-R-C-DNS_SCHEMA_REDESIGN/SPEC.md)):**

| Field | Type | Description |
|------|-----|----------|
| `kind` | `DNSServerKind` | `template` \| `preset` \| `user`. |
| `tag` | string | For `kind=template` (the lookup key in `template.dns_options.servers[tag]`) and `kind=user` (the display tag in the final `config.dns.servers[].tag`). Empty for `preset`. |
| `ref` | string | For `kind=preset` only, shaped `"<preset_id>:<local_tag>"`. Empty otherwise. |
| `enabled` | bool | Toggle. The build pipeline skips the entry when `false`. |
| `vars` | `map[string]string` (omitempty) | For `kind=template` only ([SPEC 129](../SPECS/129-F-C-DNS_TEMPLATE_VARS/SPEC.md)) — the values of the server's own variables, by the local names its template entry declares (`outbound`, `dns_ip`, …). Only declared names, only values that differ from the template default, stored trimmed; no key means "follow the template". |
| `body` | `map[string]interface{}` | For `kind=user` only — **the sing-box DNS server as it is** (type / server / server_port / tls / detour / ...), **without `tag`**: the tag is metadata and is written back into the emitted body by the build. nil for `template` / `preset` (the body resolves from the template). Before v8 these fields lay flat next to `kind`. |

**`rules[i]` — `DNSRule` ([SPEC 056-R-N](../SPECS/056-R-C-DNS_SCHEMA_REDESIGN/SPEC.md)):**

| Field | Type | Description |
|------|-----|----------|
| `kind` | `DNSRuleKind` | `preset` \| `user`. |
| `id` | string | Optional metadata of the other side (LxBox). The launcher carries it through. |
| `ref` | string | For `kind=preset` only, shaped `"<preset_id>"` (one dns_rule per preset). |
| `name` | string | Optional display name. The launcher does not fill it in, it carries it through. |
| `enabled` | bool | Toggle. |
| `body` | `map[string]interface{}` | For `kind=user` only — **the sing-box dns rule as it is** (rule_set / server / domain_* / ip_cidr / port / network / ...), `server` inside. nil for preset. Before v8 these fields lay flat next to `kind`. |

**Template servers are a catalog ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md)).** `template.dns_options.servers[]`
is the catalog, not the list. `state.SeedDNSTemplateCatalog` adds a
`{kind: template, tag, enabled: <template default>}` entry for every catalog tag
missing from `template_catalog` (a new template server, or every server on the
first seed — this is also the migration of older states) and for a `required`
server without an entry, then sets `template_catalog`. After that a catalog tag
without a `kind=template` entry means **deleted by the user**: the build does not
emit it, the Configurator does not bring it back, and the DNS tab returns it with
"Add from template" / "Add all defaults". `required` servers and servers held by
a reference (`state.DNSServerHolders`) cannot be deleted.

**Template entries: two shapes ([SPEC 109](../SPECS/109-F-C-DNS_FULL_CONFIGURATOR/SPEC.md)).** `template.dns_options.servers[]`
accepts an entry in two forms — flat (ours) and nested
`{description, enabled, vars[], server{}}` (LxBox). The nested one is expanded
into the flat one when the template loads (`template.NormalizeDNSOptions`), so
in `state.json` and everywhere downstream an entry is always flat.

The `vars[]` an entry declares stay with the server ([SPEC 129](../SPECS/129-F-C-DNS_TEMPLATE_VARS/SPEC.md)):
`TemplateData.DNSServerVars[tag]`, with the local names, and the body keeps
`@outbound`, `@dns_ip`. Their values live in the server's state record,
`dns.servers[kind=template].vars` — the same record the backup file carries and
the phone app keeps. They are edited in the server's own window, not on the
Settings tab. A placeholder in the body must be declared by the server or, as a
launcher extension, by the template's top-level `vars`; anything else fails
template validation.

Before [SPEC 129](../SPECS/129-F-C-DNS_TEMPLATE_VARS/SPEC.md) these variables were glued into template variables named
`dns_<tag>_<var>` and stored in the state's root `vars[]`. Such names are still
read: loading, building, exporting and importing move them into the server's
record (the longest tag wins when a tag with underscores makes the name
ambiguous), and the next write no longer carries them. The record never stores
a value equal to the template default.

**A group's members are pruned at build time.** A member missing from the final
server list — switched off by the user, or declared by an inactive preset — is
dropped from the group, and a group left with no members is not emitted at all.
A reference to a tag that was not emitted brings down the WHOLE config
(`dependency[x] not found for server[group]`), so "leave it and hope" is not an
option; neither is "enable the missing ones for them" — traffic would then go
through servers they never picked.

References to a server that did not reach the config are cleaned too: `dns.final` is
replaced with the first emitted server, a DNS rule with such a `server` is dropped,
`domain_resolver` is removed, both as a string and as the object `{"server": "tag"}`.

**Removed:**
- `independent_cache` — deprecated in sing-box 1.14.0 (the cache is always per-transport). A legacy state carrying this key still parses (the unknown field is ignored); new saves don't write it.
- `extra_servers[]`, `extra_rules[]`, the `template_servers` map — the old [SPEC 053](../SPECS/053-F-C-PRESET_BUNDLES/SPEC.md) dev schema, replaced by a flat list with a kind discriminator ([SPEC 056-R-N](../SPECS/056-R-C-DNS_SCHEMA_REDESIGN/SPEC.md)).

**JSON example — a complete `dns` block:**
```jsonc
{
  // strategy/final/default_domain_resolver — a fallback duplicate; vars[] is the source of truth
  // (written to disk only when non-zero)

  "servers": [
    // template: a reference to template.dns_options.servers[tag="cloudflare_udp"]
    { "kind": "template", "tag": "cloudflare_udp", "enabled": true },

    // template: switched off by the user
    { "kind": "template", "tag": "google_doh", "enabled": false },

    // preset: bundled by the russian preset, local_tag="yandex_doh"
    { "kind": "preset", "ref": "russian:yandex_doh", "enabled": true },

    // user: a fully user-defined DNS server with an inline body
    {
      "kind": "user",
      "tag": "my-pihole",
      "enabled": true,
      "body": { "type": "udp", "server": "192.168.1.10", "server_port": 53 }
    }
  ],

  "rules": [
    // preset: one dns_rule per preset; the body resolves from the template
    { "kind": "preset", "ref": "russian", "enabled": true },

    // user: a full sing-box dns rule body
    {
      "kind": "user",
      "enabled": true,
      "body": {
        "rule_set": "ru-domains",
        "server": "yandex_doh"
      }
    }
  ]
}
```

### 3.9 `warp`

Cached WARP registrations: `wg` for WireGuard, `masque` for MASQUE. They hold
the keys, the addresses and the device token, so a node can be generated again
without a new registration.

---

### 3.10 `mixins[]`

Edits of the finished config in the order they are applied; absent when there are
none. `id` (ULID), `name`, `enabled`, `target`, `op`, `value` — see
[MIXINS.md](MIXINS.md). A record without `enabled` is on, a record without `id` or
with a repeated one gets a new one on load.

## 4. Who writes and who reads

| Section | Written by | Read by |
|---|---|---|
| `sources` | The Sources tab; subscription updates (`nodes`, `meta`, `update_status`); the guard that switches off a node the core rejected | The build, the server list, Directions |
| `directions` | The Directions tab, `SyncOutboundsWithTemplate` | The build, the lists of rule targets |
| `rules` | The Rules tab | The build, the DNS tab (presets bring DNS servers and rules) |
| `vars` | The Settings, DNS and Rules (`route_final`) tabs | Template substitution |
| `dns` | The DNS tab, `SyncDNSOptionsWithActivePresets`, `SeedDNSTemplateCatalog` | The build |
| `warp` | The WARP dialogs | The WARP dialogs |
| `mixins` | The Mixins tab, `/state/mixins`, backup import | The build, last step |

A backup import and the Debug API write any section.

---

## 5. Directions from the template and presets

### 5.1 Two shapes of a record

- **Own** — `ref` is empty, the whole body is in the state.
- **By reference** — the state holds `tag`, `ref` and `updates[]`; the body is
  taken from the source on every build ([SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md)).

| Position | Values |
|---|---|
| `directions[].ref` | empty; `#TEMPLATE#` — `parser_config.outbounds[tag]` of the template; `<preset_id>` — the preset's outbound with `mode: add` |
| `directions[].updates[].ref` | `<preset_id>` — a patch of a preset; `#USER#` — the user's edit |

A record with another value of `ref` is dropped on load (`sanitizeOutboundRefs`).

`updates[]` is a stack of patches: presets in rule order, the user's edit last.
The user's edit is one per record; each save of the form replaces it. How a
patch is applied (`applyOutboundUpdatePatch`):

| Field of the patch | Effect |
|---|---|
| `filters`, `preferredDefault`, `comment` | replaced |
| `options` | replaced key by key; `null` in the user's edit with `explicit: true` deletes the key |
| `type` | only the user's edit changes it |
| `addOutbounds` | a preset adds to the list, the user's edit replaces it |
| `auto` | the key itself matters: `auto: null` switches the twin off |

On the JSON tab a record by reference is shown as it is stored. A field written
there next to `ref` replaces the field of the source as a whole, the same as in
an own record. That goes for `options`, `filters`, `addOutbounds`,
`preferredDefault`, `comment` and `auto`: empty or `null` clears the field, for
`auto` `null` switches the twin off. `type` is replaced only by a non-empty value.
A field that is not written stays as it was. Inside `updates[]` the
table above applies.

```jsonc
// Own Direction.
{ "tag": "streaming", "type": "selector", "filters": { "tag": "/DE|NL/i" }, "auto": { "interval": "15m" } }

// From the template, unchanged.
{ "tag": "vpn ①", "ref": "#TEMPLATE#" }

// From the template, with a patch of a preset and the user's edit.
{
  "tag": "proxy-out",
  "ref": "#TEMPLATE#",
  "updates": [
    { "ref": "russian", "patch": { "filters": { "tag": "!/🇷🇺/i" } } },
    { "ref": "#USER#",  "patch": { "comment": "main" } }
  ]
}

// Added by a preset.
{ "tag": "ru VPN 🇷🇺", "ref": "russian" }
```

### 5.2 Synchronisation: `SyncOutboundsWithTemplate`

The function brings the list in line with the enabled presets and the template.
It runs when the Configurator loads a state, when a preset is switched, before
Save and before a build without the Configurator. A second call changes nothing.

1. Records of disabled or missing presets are removed.
2. A `#TEMPLATE#` record whose tag is gone from the template is removed, unless
   it has the user's edit.
3. The body of a record by reference is stripped: only `tag`, `ref`, `updates`
   and the flags stay.
4. An own record whose tag matches an outbound of an enabled preset becomes a
   record by reference; the differences of its body become the user's edit.
   A record with nothing but the tag and `type` has no edits: the whole body comes
   from the preset. That is what the import of a launcher backup made before v1.6.0
   gives. A record cleared by the user, or one that a newer backup carries empty,
   has the mark `{"ref": "#USER#", "patch": {}, "explicit": true}` in `updates[]`.
   The mark means that the body is exactly as written: every node, no extra
   options, and nothing is taken from the preset, `options` included.
5. Patches of disabled presets leave `updates[]`, missing ones are added, the
   stack is put in order.
6. Missing outbounds of presets are added.

In the Configurator and the Debug API a record from step 1 is not removed while a rule, another
Direction, another preset, a DNS server, a detour or `route.final` refers to its
tag: it becomes an own record with the same body (`SyncPresetGroups`). The
`options` keys the user deleted stay in its `updates[]` as `null`, so that the
preset, switched on again, does not bring them back.

Deleted template Directions do not come back on their own: the button with the
arrow on the Directions tab restores them.

### 5.3 Applying the patches

The generator of outbounds knows neither `ref` nor `updates`. Before it,
`MergeOutboundUpdatesInPlace` takes the body by reference and applies the
patches; the form and the preview use `MergeOutboundUpdates` for one record.

---

## 6. DNS servers and rules of presets

`SyncDNSOptionsWithActivePresets` (`core/state/sync_dns.go`) creates and removes
records of `kind: preset`. An enabled preset gives one record per server of its
`dns_servers[]` and one record for its DNS rules; both are on by default. A
disabled preset removes them. If the user switched off one server of a preset,
the mark survives.

The function runs before Save and before a build. In between, the DNS tab shows
the servers and rules of the enabled presets without records in the state.

---

## 7. Migrations

`Load` reads v2–v10 and turns any of them into the same structure in memory
(`core/state/load_router.go`). A file of v7 and older is rewritten in v10 at
once; v8 and v9 — by the next save. A copy of the original stays next to the
file; an existing copy is not overwritten. To return to an older launcher, put
the copy in place of `state.json`. States of remote machines are migrated the
same way.

| From | What changes | Copy |
|---|---|---|
| v5 | `custom_rules[]` become `rules[]` with `kind`, `dns_options` gets `kind` as well; then all the steps below. v2–v4 are first brought to v5. | `.v6.bak` |
| v6 → v7 | `connections.sources` → `sources`, `connections.direction_outbounds` (or `outbounds`) → `directions`. Subscription bodies from `bin/subscriptions/*.raw` become `nodes[]`; links become NodeLinks; the map of disabled nodes becomes `enabled`; `fold` becomes `replace`; `defaults` move to `bin/settings.json` ([SPEC 118](../SPECS/118-F-C-STATE_V7/SPEC.md)). | `.v6.bak` |
| v7 → v8 | One form of a record: `name`, `refs`, `vars` leave the rule body, `body` is the sing-box rule; DNS bodies move into `body`; `order_num` → `num`, `dns_options` → `dns`, `warp_accounts` → `warp`; flat keys of a subscription → `identity` ([SPEC 127](../SPECS/127-F-C-ONE_NAMESPACE_V8/SPEC.md)). | `.v7.bak` |
| v8 → v9 | `refs` move into the rule body; `rule_set` references to `user:<id>` become tags made from the rule name; `meta.schema` becomes an object ([SPEC 188](../SPECS/188-F-C-RULE_CONDITIONS_TREE/SPEC.md)). | `.v8.bak` |
| v9 → v10 | `auto.mode` of Directions, containers and groups: `least_test` → no key, `round_robin` → `balancer`, `failover` → `hold`. The new `failover` means something else, so only the version of the file tells them apart ([SPEC 195](../SPECS/195-F-C-URLTEST_MODES_CORE_LX40/SPEC.md)). | `.v9.bak` |

The copies are named `state.json.v6.bak` and so on. For v7 and older the copy
appears on load, before the migration; for v8 and v9 — on the save that rewrites
the file. What a migration could not carry over is written to a report, and the
Configurator shows it.

Three migrations do not depend on the version of the schema:

| What | When |
|---|---|
| Directions with a full body whose tag is in the template or a preset → records by reference, the difference goes into the `#USER#` patch (`MigrateOutboundsToReferencedShape`, [SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md)) | When the Configurator loads a state and on a build. The first save keeps `state.json.pre-058.bak`. |
| IP version is not forced ([SPEC 210](../SPECS/210-F-C-IP_VERSION_NOT_FORCED_BY_DEFAULT/SPEC.md)): `prefer_ipv4`, and `ipv4_only` with IPv6 off, in `dns_strategy`, `resolve_strategy`, `dns.strategy` become "not set"; `ipv6_enabled=false` is dropped | Once per file: the names go into `meta.migrations`. A backup import does not pass through it. |
| Root `resolve_strategy` → `vars.resolve_strategy` of the `traffic-processing` preset record | On every load that finds the root name. |

---

## 8. What the user cannot delete or edit

| Record | Edit | Delete |
|---|---|---|
| Own | the whole body | yes |
| From the template | the edit goes into the `#USER#` patch; Reset clears it | yes, can be restored |
| From the template, `required` | the same | no |
| Added by a preset | the same | no: switch the preset off |
| Template DNS server | variables of the server | yes, unless `required` or held by a reference (`state.DNSServerHolders`) |
| DNS server of a preset | on/off | no: switch the preset off |

---

## 9. Where the implementation lives

Files of `core/state` unless another path is given.

| File | What |
|---|---|
| `state.go` | `State` — the structure in memory; `SchemaVersion` |
| `disk_v8.go` | `diskStateV8` — the root of the file, `parseV8`, `SchemaVersionV10`, `SchemaMetaV10` |
| `disk_v6.go` | `MetaSection`, `WarpAccountsSection` |
| `sources_v7.go` | `Source`, `Node`, `NodeLink`, `AutoGroup`, `FolderReplace`, `SubMeta`, `SubUpdateStatus`, the checks of the shape |
| `subscription_identity.go` | `SubscriptionIdentity` |
| `subscription_merge.go` | Merging an update into the nodes of a subscription or a folder |
| `rule_types.go`, `rule_tree.go`, `rule_parts.go`, `rule_tags.go` | A rule, its tree of conditions, a rule of several parts, tags of rule sets |
| `rule_order.go` | The order axis |
| `dns_options.go`, `sync_dns.go` | DNS records, holders of servers, sync with presets |
| `record_vars.go` | Values of variables inside records, seeding the catalog of DNS servers |
| `folder_targets.go` | Servers in folders as targets of rules |
| `save.go` | `Save`, `marshalDisk`, copies of old files |
| `load_router.go` | `Load`, `Parse`, choosing the reader by version |
| `load_v2_v3_v4.go`, `load_v5.go`, `load_v6.go`, `legacy_migration.go`, `migration_v5_to_v6.go` | Readers of old schemas |
| `migration_v6_to_v7.go`, `migration_v7_to_v8.go`, `auto_mode_migrate.go`, `vars_migrate.go` | The migrations from §7 |
| `migration_report.go` | The report of a migration |
| `schema_gate.go` | `CheckSchemaCompatible` |
| `sync_to_legacy.go` | `ParserConfig` — the view of sources for the generator; filled on load, not saved |
| `core/config/configtypes/types.go` | `Direction`, `DirectionAuto`, `NodeRecordFlags` |
| `core/build/sync_outbounds.go`, `core/build/resolve_outbounds.go`, `core/build/outbound_diff.go`, `core/build/migrate_outbounds_spec058.go` | §5 |
| `ui/configurator/presentation/presenter_state.go` | `LoadState`, `CreateStateFromModel` |

Diagrams of loading, saving and building — [DATA_FLOW.md](DATA_FLOW.md). The
template — [TEMPLATE_REFERENCE.md](TEMPLATE_REFERENCE.md).
