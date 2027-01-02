# Debug API

**🌐 Language**: English | [Русский](API.ru.md)

A local HTTP API on `127.0.0.1`, bearer-auth, off by default. **Self-describing** ([SPEC 078](../SPECS/078-F-C-API_SELF_DESCRIBE/SPEC.md)): `GET /` returns a manifest and `GET /help` the endpoint list, so an agent only needs the base URL and a token. Groups: discovery/info, state read, state write, actions, traffic profiler, snapshot. Used for automation (bash + curl), MCP wrappers for AI agents, CI/CD template validation, headless deployment, and capturing a full snapshot for a bug report (`/debug/snapshot`).

> Source of truth: the code in `core/debugapi/`. This document is a generated-style summary of the real handlers; [SPEC 038](../SPECS/038-F-C-DEBUG_API/SPEC.md) describes the original design and remains as a historical reference.

---

## TL;DR

```bash
# 1. Enable it in the UI: Settings → Debug API (localhost) → ✓
# 2. Copy the token: same screen, the "Copy token" button
# 3. Put it in the environment
export TOKEN="<paste-here>"
export API="http://127.0.0.1:9263"

# 4. Check
curl -s "$API/ping"                                    # → {"ok":true}    (no auth)
curl -s -H "Authorization: Bearer $TOKEN" "$API/version"
# → {"launcher":"vX.Y.Z","singbox":"X.Y.Z-lx.N","api":"debugapi/v1"}
```

---

## Connecting

`bin/settings.json` below is relative to the data directory, not to the program: `GET /debug/paths` shows it.

| What | Where |
|---|---|
| Bind | `127.0.0.1:<port>` — **hard-coded loopback**, cannot be moved onto the LAN |
| Default port | **9263** |
| Port override | `bin/settings.json` → `debug_api_port` (1024–65535, `0` = default) |
| Enable/disable | `bin/settings.json` → `debug_api_enabled` (UI: Settings → checkbox) |
| Bearer token | `bin/settings.json` → `debug_api_token` (UI: Settings → Debug API → Copy token) |
| Token regeneration | UI: **Settings → Debug API → "Regenerate"** (with a confirmation; rotates the token and restarts the listener). The alternative is deleting the key from `settings.json` and restarting the launcher |
| Comparison | `subtle.ConstantTimeCompare` (constant-time) |
| Header | `Authorization: Bearer <token>` |

The address is shown in Settings → Debug API next to the checkbox — a ready-to-copy `127.0.0.1:<port>` string.

---

## Discovery & info

The API is **self-describing** ([SPEC 078](../SPECS/078-F-C-API_SELF_DESCRIBE/SPEC.md)): point an agent at the base URL with the token and it can read the surface itself.

| Method | Path | Auth | Response |
|---|---|---|---|
| GET | `/ping` | — | `{"ok":true}` |
| GET | `/` | ✓ | **Manifest** — `api`, `spec`, `launcher`, `core`, `auth`, `docs` (version-pinned link to this file), `hint`, `endpoints[]` (method/path/class/summary). |
| GET | `/help` | ✓ | `{"endpoints":[{method,path,class,summary,auth}, …]}` — just the endpoint list, one entry per method. |
| GET | `/help?format=json` | ✓ | Full reference: `{api, spec, launcher, classes, endpoints:[{method, path, class, description, params, body, screens}]}`. See below. |
| GET | `/version` | ✓ | `{"launcher":"vX.Y.Z","singbox":"X.Y.Z-lx.N","api":"debugapi/v1"}` |

### Full reference and command classes

`GET /help?format=json` has one entry per method of every path:

- `description` — what the call does and answers;
- `params` — `[{name, in, required, description}]`, `in` is `path` or `query`; absent when there are none;
- `body` — `{description?, fields:[{name, type, required, description}], example}`; absent when the call takes no body;
- `screens` — always `[]`: the launcher has no calls that open a screen;
- `class` — what the call may do:

| `class` | Meaning |
|---|---|
| `read` | Every `GET`, and the measurements that store nothing: `/action/ping-all`, `/proxies/delay`, `/chains/{tag}/probe`, `/assistant/check-url`, `/assistant/check-exit`, `/diagnostics/*`, and the same calls of a machine under `/remote/machines/{id}/…` |
| `change` | Writes something on this computer: adding a server, a rule, a folder, a subscription, a DNS entry, switching one thing on or off (`PATCH …/enabled`), changing or moving one DNS record, switching the exit, starting and restarting the core, rebuilding the config, taking a snapshot; also `/remote/machines/{id}/ui/connect` (points the Servers tab at a machine) and `/remote/machines/{id}/resources/{name}/download` (copies a file from it) |
| `dangerous` | Every `DELETE` and `/traffic/clear`; replacing a whole list (`PATCH /state/rules`, `/state/dns`, `/state/dns/rules`) and `/backup/import`; `/snapshots/{name}/restore`; `/state/saved/load`, `/state/new`, `/state/copy-from`; `/settings/storage`; `/taildrop/send`; `/action/stop`; every change of a remote machine and pairing with one; raw calls; pairing, unpairing and settings of the local service; `/impair/*` |

The class does not limit anyone who has the token: it is for a caller that decides whether to ask a person first. An endpoint added without a class is reported as `dangerous`.

An authed request to any **unknown** path returns `404` with a `docs` pointer, so an agent that guessed wrong is nudged back to `/` and this file.

The Settings → Debug API screen has a **Copy API info** button that puts a *connection card* JSON on the clipboard (`base_url`, `token`, `launcher`, `core`, `auth`, `docs`, `hint`) — hand it to an agent and it has everything to connect from scratch.

```bash
curl -s "$API/ping"
curl -s -H "Authorization: Bearer $TOKEN" "$API/"       # manifest
curl -s -H "Authorization: Bearer $TOKEN" "$API/help"   # endpoint list
curl -s -H "Authorization: Bearer $TOKEN" "$API/help?format=json" \
  | jq '.endpoints[] | select(.path=="/state/rules" and .method=="POST")'   # how to add a rule
curl -s -H "Authorization: Bearer $TOKEN" "$API/version"
```

---

## State read

| Method | Path | Purpose |
|---|---|---|
| GET | `/state` | Live runtime snapshot: `{running, active_proxy, selected_group, singbox_version, subs_last_updated_unix}` |
| GET | `/proxies` | Proxy list (`[]api.ProxyInfo`) of this computer's core: the group selected on the Servers tab. A machine opened on the Remote tab does not affect it — its nodes are under `/remote/machines/{id}/proxies` |
| GET | `/state/full` | The whole `state.json` (after load + migrations). Node `warnings[]` entries carry `applied: false` when a registry rule was reported but not applied to a hand-written node (contract 1.1.87, PARSING_PRINCIPLES §10); absent means applied |
| GET | `/state/rules` | `{"rules":[]state.Rule}` — the [SPEC 053](../SPECS/053-F-C-PRESET_BUNDLES/SPEC.md) section. `?brief=1` — one line for each: `{num, name? \| ref?, kind, enabled, goes_to:[], dns}` |
| GET | `/state/dns` | The whole `state.DNSOptions` section ([SPEC 056](../SPECS/056-R-C-DNS_SCHEMA_REDESIGN/SPEC.md)). `final`, `strategy`, `default_domain_resolver` — the values the config is built with: the user's choice or the template default |
| GET | `/state/dns/rules` | `{"rules":[{key, index, kind, name?, enabled, record}], "text":"..."}` — every DNS rule with its address; `text` — **USER rules only**, as wizard text |
| GET | `/state/outbounds/resolved` | `{"outbounds": []Direction}` — merged after [SPEC 057](../SPECS/057-R-C-OUTBOUNDS_PRESET_BINDING/SPEC.md)/058 expansion (template + preset patches + user overrides); [SPEC 104](../SPECS/104-F-C-LAUNCHER_CHANNELS_MODEL/SPEC.md) fields `label`/`disabled`/`auto` included |
| GET | `/state/log-level` | `{level, is_set, default, effective, allowed}` — `level` is the raw `vars[log_level]` (`""` when unset), `effective` is what sing-box will actually use (when empty — `default`, i.e. `warn`) |

```bash
# What is selected right now
curl -s -H "Authorization: Bearer $TOKEN" "$API/state" | jq

# The full configuration
curl -s -H "Authorization: Bearer $TOKEN" "$API/state/full" > backup.json
```

**Errors:** `401` (no/bad bearer), `404` (state.json does not exist — fresh install), `500` (load/parse error).

---

## State write

Every patch endpoint returns `{"ok":true,"diff_summary":["..."]}` on success. The write is synchronous and atomic (`.tmp + Rename`); the whole load-modify-save cycle runs under a **lock of that file** (`state.Update` for `/state/*`, `locale.UpdateSettings` for `/settings/*`), shared with every other writer in the app: the Configurator's Save, subscription updates, the tray. Two concurrent edits cannot lose one side. Each remote machine has its own file, so patching two different machines does not queue.

| Method | Path | Body | What it does |
|---|---|---|---|
| GET | `/state/servers` | — | `{"servers":[{tag, kind, type?, enabled, off_by?, off_reason?, folder_id?, folder?, in_config, config_tag?, not_in_config_because?}], config_stale}` — root `kind=server` entries and folder members. Use it to find the `tag` for `DELETE`. `?all=1` adds the nodes of subscriptions and separate chains and groups. The fields of the state are [below](#server-state). |
| POST | `/state/servers` | `{"input":"…", "folder"?:"…", "tag"?:"…", "detour"?:{"tag":"…", "folder"?:"…"}}` | Adds nodes the way the Configurator's add-source field does. `input` is: share links, one per line; WireGuard/AWG `.conf` text; the text of one OpenVPN `.ovpn` profile (the whole input is one node); `vpn://`; sing-box JSON (one outbound, an array, or a document with `outbounds`). A plain `http(s)://` address with a port or a login is a proxy when it goes to a folder or when every one of several lines is such; a single one in the root is a subscription, write `proxy-http://` or `proxy-https://`. Reply: `added:[{tag, folder_id?, type, warnings:[code]}]`, `skipped:[{line, tag?, reason}]`. `line` is the 1-based input line (`0` for a record out of JSON); `reason` is `subscription_url` (subscriptions are **not** added here), `duplicate` (the same link is already a root server), `unrecognized: …`, `unsupported outbound type: X`, or the parse error text. `tag` is accepted only when the input yields exactly one node (else `422`). A tag is made unique against the root namespace (`X`, `X #2`, …), inside a folder against the folder's nodes. `folder` is looked up by ULID, then by name (`kind=folder`; a subscription → `422`). In a sing-box document, an entry another entry reaches by `detour` (e.g. a Tailscale endpoint) is added as its own node, and the entry that uses it gets `detour` on it with the final tag (`added[].detour`); if the target cannot be added, the entries going through it are skipped too. `detour` of the request sets the dial-through target of every added node that has no detour of its own (so a pasted chain dials through it as a whole; it shows up as `added[].detour`): without `detour.folder` it is a root name — a root node, chain, Direction, fold tag or template outbound (the block outbound is not a dialer → `422`); with `detour.folder` (ULID or name of a folder **or** subscription) it is a node of that container by its raw tag. A target that does not exist → `422`, `field: detour.tag` / `detour.folder`, nothing is added. Nothing added → `200` with `added:[]`, the state is not saved. |
| PATCH | `/state/servers?tag=&folder=` | `{"detour":{"tag":"…", "folder"?:"…"}\|null}` | Sets or clears (`null`) the detour of one server. The target is given as in `POST`. Reply: `server:{tag, folder_id, detour, previous}`. With `handshake_detour` instead of `detour` — the jump server a WARP server over MASQUE is opened through: the traffic then goes directly, and websites see the country of the jump server. Needs core `1.15.0-lx.1-rc.10` or newer where the config runs; a Direction with Direct next to servers is accepted: while Direct is selected in it, WARP exits in your country, and a new choice takes effect the next time WARP opens. What would leave the server out of the config is refused with `422`. Reply: `server:{tag, folder_id, handshake_detour, previous}`. |
| DELETE | `/state/servers?tag=&folder=` | — | Deletes a root `kind=server` (no `folder`) or a folder member. Reply: `deleted:{tag, folder_id?, links_removed:[], directions_updated:[], dangling:[]}`. Link references are removed — `detour`, chain hops, group members and `default`, and (for a root node) the Directions' `include` lists. References **by name** (rule `outbound` and `download_detour`, `route_final`, DNS `detour`, `vars`, a Direction's `options.default`, its default node filter and the user's changes to a template or preset Direction) are not rewritten, only listed in `dangling` (root nodes only — a folder member has no root name to refer to) — same as the Configurator, which reports and does not clean. A Tailscale node also loses its state directory. |
| GET | `/state/folders` | — | `{"folders":[{id, name, enabled, nodes, replace?, tag_prefix?, tag_postfix?, detour?}]}`; `?folder=` — `{folder, record}` — every `kind=folder` source, empty ones included (`GET /state/servers` lists nodes, so an empty folder is not there); `nodes` is the member count, `replace` the fold tag. |
| POST | `/state/folders` | `{"name":"…", "enabled"?:bool}` | Creates an empty folder at the end of the sources list, like the Configurator's **Add folder** (`enabled` defaults to `true`). `name` is required and must not already name a folder or subscription (`422`, `field: name`) — the API finds folders by name too, and a second one with the same name would make `folder=<name>` ambiguous. Reply: `folder:{id, name, enabled, nodes}`; fill it with `POST /state/servers` and `"folder":"<id or name>"`. |
| DELETE | `/state/folders?folder=&with_nodes=` | — | Deletes a folder found by ULID, then by name (a subscription → `422`). A folder that still holds nodes is deleted only with `with_nodes=1` (else `422`, `field: with_nodes`, nothing changes): its nodes go with it, and links to them elsewhere are removed the way `DELETE /state/servers` removes them for each node. A folded folder's `replace` tag (and its `-auto`) is a root name: links and Directions' `include` entries to it are removed, references by name are listed in `dangling`. Reply: `deleted:{id, name, nodes_removed:[], links_removed:[], directions_updated:[], dangling:[]}`. |
| PATCH | `/state/rules` | `{"mode":"replace"\|"append", "rules":[]state.Rule}` | Replaces / appends rules. Each is validated via `r.DecodeBody()` (kind discriminator: preset/inline/srs). If the request adds, deletes, switches on or switches off a preset, DNS and Directions of the presets are synced as for a single added or deleted preset; otherwise they do not change. A fixed head preset left out of `replace` comes back on load, so its DNS records and Directions stay. A rule without a target or with an unknown `outbound` → `422`, `field: rules[i].body.outbound`, unless it stood in the list before. A new rule is checked as by `POST`: a taken name or no condition → `422`, `field: rules[i].…`; rules that stood before are not judged. For one rule — `PATCH /state/rule` and `POST /state/rules/move`. |
| POST | `/state/rules` | one state v8 rule record: `kind`, `id?`, `ref?`, `name?`, `enabled?` (default `true`), `num?`, `refs?`, `vars?`, `body?` | Adds one rule. `inline`/`srs`: `body` is the raw sing-box rule and must carry `outbound` or `action`; an unknown `outbound` → `422`, `field: body.outbound`. The other checks are those of `PATCH /state/rule`: a taken name, no conditions, a wrong DNS server, rule set file or preset field. `preset`: `ref` must be a template preset that is not in the rules yet. `num` omitted → the next number in the user zone (inline/srs) or the preset's template anchor (preset); the list stays sorted. Reply: `num`. Adding a preset also syncs the DNS and outbound sections, as the Configurator's Save does. |
| DELETE | `/state/rules?num=\|name=\|ref=` | — | Deletes exactly one rule (one selector). Reply: `deleted:` the rule record. Several matches → `409` with `nums:[…]` — repeat with `num`. A fixed head preset (not sortable) → `422`. Deleting a preset syncs DNS/outbounds like the add. A Direction the preset added stays as an own record, with the user's changes, while something still refers to it — as in the Configurator. |
| PATCH | `/state/dns` | `state.DNSOptions` | Replaces the **whole** `dns` section (servers + rules; named `dns_options` before state v8). Every server/rule is validated by its `kind`. **The body must contain both `servers` and `rules`** (an empty list is an explicit clear); a missing key → `422` with a hint to the single-entry endpoints, an unknown field, in a record too → `400` with its name; the state is left untouched. What `GET` returned is accepted back as is. `final`, `strategy` and `default_domain_resolver` change only when sent; an empty string drops the choice (`strategy` — not set, the other two — the template default). `template_catalog` ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md)) is part of the section: send it as `GET` returned it to keep template servers left out of `servers` deleted; without it the catalog is seeded anew on save and every template server comes back (`required` ones always do). A new `final` or `default_domain_resolver` must be a DNS server that is on, a new `strategy` or variable of a template server — one of its values, else `422`; what stood before is not checked. Reply: `changed` — `false` when nothing differs, then nothing is written. |
| POST | `/state/dns/servers` | `{"kind"?:"user", "tag"?, "enabled"?, "body":{…}}` | Adds a user DNS server (only `kind=user`; template/preset kinds → `422`). `tag` may come from `body.tag`; both set and different → `422`, `field: body.tag`. A tag that is taken (among `dns.servers` or the template's DNS servers) → `422`. `body.detour`, if set, must be a known target. Reply: `tag`. |
| DELETE | `/state/dns/servers?tag=&target=` | — | Deletes a DNS server, a user or a template one (preset ones and those the template requires → `422`); a template one comes back with `POST /state/dns/servers/template`. Reply: `deleted:{tag, moved?:{target, refs}}`. A server in use → `409` with `conflicts` and nothing is deleted; `target` moves everything that uses it to that server (see **One thing at a time**). |
| PATCH | `/state/dns/rules` | `{"text":"..."}` | Replaces **USER rules only**; preset rules are preserved. `""` (empty text) wipes the user rules. Reply: `changed`. |
| POST | `/state/dns/rules` | `{"rule":{…}}` | Appends one user DNS rule — a single sing-box DNS rule object (not an array) with `server` or `action`. Reply: `index`, `key`. |
| DELETE | `/state/dns/rules?key=\|index=` | — | Deletes one user DNS rule by `key` (from `GET /state/dns/rules`) or by `index` in `dns.rules`. Reply: `deleted:` the record. A preset entry → `422` (it can be switched off); no such rule → `404`. |
| PATCH | `/state/log-level` | `{"level":"trace"\|"debug"\|"info"\|"warn"\|"error"\|"fatal"\|"panic"}` | Writes `vars[log_level]` → forces a `config.json` rebuild → **restarts sing-box** (active connections are dropped). Responds `202` + `{"ok":true,"level":"...","warning":"active connections reset"}` rather than the generic `{"ok":true,"diff_summary":[...]}`. The `level` field is required; an invalid level → `400` with the `allowed` list (the core is left alone). |

Every `POST`/`DELETE` and `PATCH /state/servers` above ([SPEC 160](../SPECS/160-F-C-STATE_API_CRUD/SPEC.md)) answers `{"ok":true,"diff_summary":["…"], …}` plus the operation's own field, and works like the Configurator's buttons: after the save the local `config.json` is rebuilt — `config_rebuilt:true`, or `config_rebuilt:false` with `config_rebuild_error` when the rebuild failed (the edit is already on disk, do not repeat the call). The `/remote/machines/{id}/state/*` mirrors do not rebuild the machine's config (`config_rebuilt` is always `false`): build it with `POST /remote/machines/{id}/config/rebuild` once the edits are done (see **Remote machines**).

<a id="core-check"></a>**Checked by the core before the save.** Every `POST` and `PATCH` under `/state` of this computer, and `POST /warp`: the config with the change is built in memory and shown to `sing-box check`. The core rejects it, or a server or a chain in it, and accepted the config before → `422` with its words, the file is untouched. A new server that the core does not take is not added, the others are: it is in `skipped` with the reason. A folder or a subscription is switched on without such servers, they stay off: `core_rejected:[{tag, reason}]`. The change is saved as usual when the previous config was rejected too, there is no core or it does not answer, or the config cannot be built (no servers). The rebuild after the save does not run the core again for the same config. Not checked: a deletion, a switch-off, `dry_run`, a new order (`…/move`, `…/reorder`); `POST /state/subscriptions/refresh` — the build switches off the nodes the core rejects; `POST /state/saved/load`, `/state/new`, `/state/copy-from` and `/backup/import` — they bring a whole ready set, the answer tells about the build; `PATCH /state/log-level` — a closed list. For `/remote/machines/{id}/state/*` there is no core here: the checks of the fields only.

No single-record command, `…/enabled` included, saves a circle — a server, chain, group or Direction whose path comes back to it. The answer is `422` naming every step (`"A" goes through "B", and "B" already goes through "A": …`), and nothing changes. A circle that was in the settings before does not block other edits. A server through a Direction whose filter takes that server is not a circle: the build does not offer the server inside that Direction. The same when the Direction leads back through another one: `vpn ①` offers `proxy-out`, and `proxy-out` takes every server — servers sent through `vpn ①` are not offered inside `proxy-out`. A folder or a subscription shown as one group cannot go straight through that group or its `-auto`, in whichever order you set it: the group would be left without servers, and they would connect past the VPN. One of its servers can, while another one stays in the group. Through a Direction or a group that has this group (`proxy-out` too) it can: the edit is saved, and `warnings` of the answer says what the build does — the group does not get into the config or into that Direction, its servers connect through it, or directly if nothing else is left there.

The same `422`, with nothing changed, is the answer when a new link would send traffic the wrong way:

- the `detour` of a server leads to a chain: `"A" cannot go through "C": "C" is a chain, and a server cannot go through a chain. …` — the build would drop the link, and the server would connect directly, past the VPN;
- the `detour` leads to a target that is off, or to a group with no servers;
- the main Direction (`proxy-out`) would be left without servers because all of them go through it, directly or through a Direction that offers it;
- a chain is switched on whose server or group is already used by another chain: one of the two would not get into the config.

Switching a target off or on is not refused for the servers that lead to it: they connect directly while it is off, and the build report says so. `POST /backup/import` and `POST /snapshots/{snapshot}/restore` do not check this.

```bash
# Add one node by link — the rest of the setup (rules, DNS) is not touched
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/servers" \
  -d '{"input":"vless://UUID@host.example:443?security=reality&sni=example.com&pbk=KEY&sid=ab#My%20node"}'
# → {"ok":true,"added":[{"tag":"My node","type":"vless","warnings":[]}],"skipped":[],"config_rebuilt":true,…}

# Into a folder, with an explicit tag
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/servers" -d '{"input":"vless://…","folder":"Work","tag":"work-1"}'

# List servers, then delete one
curl -s -H "Authorization: Bearer $TOKEN" "$API/state/servers" | jq
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" "$API/state/servers?tag=My%20node" | jq .deleted
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" "$API/state/servers?tag=work-1&folder=Work"

# A test folder: create it, put a copy of a node there that dials through
# the root node "hop", then delete the folder together with its nodes
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/folders" -d '{"name":"lx-test"}' | jq .folder.id
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/servers" -d '{"input":"vless://…#copy","folder":"lx-test","detour":{"tag":"hop"}}'
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" "$API/state/folders?folder=lx-test&with_nodes=1" | jq .deleted

# Add an inline routing rule (state v8 record: name/vars/refs are record fields,
# body is the raw sing-box rule), then delete it by name
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/rules" \
  -d '{"kind":"inline","name":"Work","body":{"domain_suffix":["corp.example"],"outbound":"Work"}}'
# → {"ok":true,"num":101,…}
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" "$API/state/rules?name=Work"
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" "$API/state/rules?num=101"

# Add a preset rule from the template
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/rules" -d '{"kind":"preset","ref":"ru-direct"}'

# Replace all rules with a single preset ref
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/rules" \
  -d '{"mode":"replace","rules":[{"kind":"preset","ref":"ru-direct","enabled":true}]}'

# Add / delete a DNS server
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/dns/servers" \
  -d '{"tag":"cf-doh","body":{"type":"https","server":"1.1.1.1"}}'
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" "$API/state/dns/servers?tag=cf-doh" | jq .deleted

# Add / delete a DNS rule (index = position in dns.rules from GET /state/dns)
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/dns/rules" -d '{"rule":{"domain_suffix":["corp.example"],"server":"cf-doh"}}'
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" "$API/state/dns/rules?index=3"

# Patch the DNS rules text (same as the UI's Raw mode)
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/dns/rules" \
  -d '{"text":"{\"rules\":[{\"domain\":\"example.com\",\"server\":\"cf\"}]}"}'

# Raise logging to trace (drops active connections — the core restarts)
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/log-level" -d '{"level":"trace"}'
```

> `POST /traffic/verbose` is the boolean special case of the same handler: it only knows `debug` (`true`) and `warn` (`false`). For any other level use `PATCH /state/log-level`.

#### One thing at a time

Switch on or off, read, change, move or delete one record; the others stay as they are. The address is the same as in the `DELETE` of the same thing, the body of every `…/enabled` is `{"enabled": true}` or `{"enabled": false}`. With `dry_run=1` in the query `…/enabled` writes nothing: `{"ok", "dry_run": true, "changed", …}` says whether the thing would change, a refusal is the same as without it.

| Method | Path | Body | What it does |
|---|---|---|---|
| PATCH | `/state/rules/enabled?num=\|name=\|ref=` | `{"enabled":bool}` | One routing rule. A preset also adds or removes its DNS records and Directions. The fixed head preset → `422` |
| GET | `/state/rule?num=\|name=\|ref=` | — | One routing rule: `{rule, can_move, preset?}`. `preset` — for a preset rule: `{title, always_on, rule_sets, dns_rule?, vars:[{name, title, type, value, default, options?, off_because?}]}`, every field of its window |
| PATCH | `/state/rule?num=\|name=\|ref=` | `{"name"?, "enabled"?, "body"?, "vars"?, "dns"?, "resolve"?, "srs_mode"?, "update_interval_hours"?, "download_detour"?}` | Changes one rule, see [below](#one-rule). Reply: `rule` |
| POST | `/state/rules/move` | `{"rule":<num>\|"<name or ref>", "after":<num>\|"<name or ref>"\|null}` | Puts the rule right after another; `null` — to the first place it may take. The numbers change as after a drag in the Configurator. Reply: `order:[{num, name? \| ref?}]`. A preset fixed at the head → `422` |
| POST | `/state/rules/convert?ref=\|num=` | — | Turns a preset rule into your own rules on its place; template updates no longer reach them. Reply: `converted:{preset, rules, not_carried:[]}` — what the preset also gave and the rules do not. `?dry_run=1` — the same answer, nothing is written. A preset that cannot be converted → `422` with the reason |
| POST | `/state/rules/import/preview` | `{"link":"lxbox://rules/…"\|"https://…"}` | What a rules link would add, nothing is written: `{plan, rules, dns_servers, dns_rules}`, each row `{index, name, added_as?, skipped?, warnings?, record?}` |
| POST | `/state/rules/import` | `{"link", "plan", "pick"?:{"rules":[], "dns_servers":[], "dns_rules":[]}}` | Adds what the preview showed; `pick` — indexes, a list left out means all that are not skipped. The file or the settings changed since → `409`. Reply: `added` |
| PATCH | `/state/servers/enabled?tag=&folder=` | `{"enabled":bool}` | A root server, a folder member or a node of a subscription (`folder` — id or name of the folder or subscription) |
| POST | `/state/servers/copy?tag=&folder=` | optional `{"name":"…", "to":"<folder>"\|null}` | Copies one server like **Duplicate** in the Configurator; no link or key in the request or the reply. The copy is the next row, off, named `X #2` or as given; a subscription node is copied as a single root server. `201`: `{ok, from, tag, folder?, enabled:false}` — `tag` is the name of the copy, `folder` the id of the folder it is in. With `to` the copy goes to another folder or, with `null`, out of folders: it is on when the original is and keeps its name if it is free |
| PATCH | `/state/servers?tag=&folder=` | `{"tag":"…"}` | Renames a server, a root one or a member of a folder; sent alone. Reply: `server`, `previous`, `affected`, `dangling` |
| PATCH | `/state/servers?tag=&folder=` | `{"body":{…}, "replace_body"?:bool, "force"?:bool}` or `{"raw":"…", "force"?:bool}` | Changes what is [inside a server](#server-body) without deleting it. Reply: `server`, `warnings?`, `removed?`, `raw_extras_dropped?` |
| POST | `/state/servers/move?tag=&folder=` | `{"to":"<folder>"\|null}` | Moves a server, a chain or a group of yours to a folder (`folder` in the query is where it is now) or, with `null`, out of folders. Reply: `from`, `tag` — the name in the new place, `folder?`, `affected`, `dangling` |
| PATCH | `/state/folders/enabled?folder=` | `{"enabled":bool}` | A whole folder |
| POST | `/state/folders/copy?folder=` | optional `{"name":"…", "tag_prefix":"…"}` | Copies a folder with its servers like **Duplicate…**: the next row, off; name and prefix with `#2` or as given. Links between its servers lead to the copies; chains and the fold are not copied. `201`: `{ok, from, folder, name, tag_prefix, servers, enabled:false}` — `folder` is the id of the copy, `servers` how many were copied. A subscription → `422` |
| DELETE | `/state/folders?folder=&keep_servers=1` | — | Deletes a folder and leaves its servers in the root, like **Move nodes to root**. Reply: `deleted`, `moved:[{from, tag}]`, `affected` |
| POST | `/state/folders/fill?folder=` | `{"subscription":"<id or name>"}` | Like **Fill from subscription…**: puts the nodes of the subscription into the folder; repeated, it refreshes them. Reply: `folder`, `added`, `warnings?` |
| GET | `/state/subscriptions` | — | `{"subscriptions":[{id, name, url, enabled, nodes, nodes_enabled, tag_prefix?, tag_postfix?, replace?, update_interval_hours?, detour?, identity?, relays_in_directions, import_rules?, import_rules_enabled, last_status?, last_success_at?, last_error?}]}`; `?subscription=<id or name>` — `{subscription, nodes:[{tag, kind, type?, enabled, off_by?, off_reason?, in_config, config_tag?, not_in_config_because?}], record, config_stale}` |
| POST | `/state/subscriptions` | `{"url":"…", "name"?, "tag_prefix"?, "update_interval_hours"?, "enabled"?}` | Adds a subscription at the end of the list. Its nodes come with `POST /state/subscriptions/refresh`. Not an http(s) address, an address or a name already in the list → `422` |
| POST | `/state/subscriptions/refresh?subscription=&wait=` | — | Downloads one subscription again, like the refresh button of its row; a switched off one too. The others are not touched. Reply: `{ok, changed, subscription, added:[…], removed:[…], config_rebuilt}` — tags of the nodes that came and went; `changed:false` — the provider sent the same. Not downloaded → `502` `{error, subscription}`, the previous nodes stay. `wait` — seconds, 1..60: later than that → `504` `{"error":{"code":"still_loading","message"}}`, the download goes on; without `wait` the reply comes when it is over |
| DELETE | `/state/subscriptions?subscription=` | — | Deletes a subscription with its nodes; links to them are removed as in `DELETE /state/folders` |
| PATCH | `/state/subscriptions/enabled?subscription=` | `{"enabled":bool}` | A whole subscription |
| GET | `/state/chains`, `/state/groups` | — | Saved chains `{"chains":[{tag, enabled, folder_id?, folder?, hops, interrupt_exist_connections, rewrite?, warnings?, used_by}]}` and auto groups `{"groups":[{…, group_type, members, strategy, broken_members?, used_by}]}`; `?tag=&folder=` — one, with its `record`. `broken_members` — members that will not get into the config, with `reason` |
| POST | `/state/chains` | `{"tag":"…", "hops":[…], "enabled"?, "interrupt_exist_connections"?, "rewrite"?}` | Adds a chain to the end of the list, see [below](#chains-body). Reply: `chain` |
| PATCH | `/state/chains?tag=&folder=` | any of the same fields | Changes one chain; `hops` and `rewrite` are replaced as a whole. A new `tag` takes the references along: rules, other chains, Directions, groups, DNS servers. Reply: `chain` |
| POST | `/state/groups` | `{"tag":"…", "members":[…], "enabled"?, "strategy"?}` | Adds an auto group of your own to the end of the list, see [below](#auto-groups). Reply: `group` |
| PATCH | `/state/groups?tag=` | any of the same fields | Changes one group; `members` is replaced as a whole, `strategy` merges field by field. A new `tag` takes the references along: rules, chains, Directions, other groups, DNS servers. A group inside a folder or a subscription → `422`. Reply: `group` |
| DELETE | `/state/chains?tag=&folder=&target=`, `/state/groups?…` | — | Deletes one; rules, `route_final` and DNS servers that led to it move to `target` |
| PATCH | `/state/chains/enabled?tag=&folder=`, `/state/groups/enabled?…` | `{"enabled":bool}` | A chain, an auto group |
| GET | `/state/directions` | — | `{"directions":[{tag, enabled, type, source, preset?, main?, auto, include?, changed_fields?, warnings?, used_by, exit_count, exits_from, exits}], config_stale}`; `?tag=` — `{direction, body}`, the body after the template and presets are merged in |
| POST | `/state/directions` | `{"tag"?, "enabled"?, "filters"?, "preferredDefault"?, "addOutbounds"?, "auto"?, "options"?, "type"?, "comment"?}` | Adds a Direction to the end of the list, see [below](#direction-body); without `tag` — the first free `vpn-N`. Reply: `direction`, `body` |
| PATCH | `/state/directions?tag=` | any of the same fields and `"reset":true` | Changes the fields sent of one Direction. A new `tag` takes the references along: rules, chains, groups, DNS servers, other Directions (`affected`); the name of a Direction of the template or of a preset does not change → `422`. Reply: `direction`, `body` |
| DELETE | `/state/directions?tag=&target=` | — | Deletes a Direction with its `-auto`; what led to it moves to `target` |
| PATCH | `/state/directions/enabled?tag=` | `{"enabled":bool}` | A Direction |
| GET | `/state/vars` | — | The fields of the **Settings**, **Target** and **DNS** tabs, see [below](#settings-vars): `{"vars":[…], "warning"?}`; `?name=` — `{var}` |
| PATCH | `/state/vars` | `{"vars":{"tun_mtu":"1400","strict_route":null}}` | Changes several fields at once, all or nothing; `null` — the default |
| GET | `/state/mixins` | — | List in the order they are applied; `?id=` — `{mixin}` |
| POST | `/state/mixins` | `{name?, enabled?, target, op, value}` | Adds to the end; 422 — path syntax, `op` or `value` |
| PATCH | `/state/mixins?id=` | any of the same fields | Changes one mixin |
| DELETE | `/state/mixins?id=` | — | Deletes it |
| POST | `/state/mixins/reorder` | `{"order":[id]}` — all the ids, each once | `{ok, order}` |
| GET | `/state/mixins/preview?id=` | — | What the mixin does to the config: `{id, matches, issue, fragment}`; this computer only |
| GET | `/state/dns/servers` | — | `{"servers":[{tag, index, kind, enabled, off_by?, required?, used_by:[{kind, name?}], turn_off_needs_target, record}]}`; `?tag=` — `{server}`. A preset server is `<preset>:<tag>` |
| GET | `/state/dns/servers/template` | — | `{"servers":[{tag, title, listed}]}` — DNS servers the template offers; `listed:false` — deleted from the list |
| POST | `/state/dns/servers/template` | `{"tags":[…]}` or `{"all":true}`, `"copy"?` | Brings deleted ones back with the template's defaults; `copy:true` adds a listed one as your own copy, `<tag>_2`. Reply: `servers` |
| PATCH | `/state/dns/servers?tag=&target=` | `{"enabled"?, "tag"?, "body"?, "vars"?}` | Changes the fields sent. `body` (kind `user`) and `vars` (kind `template`) merge key by key, `null` removes a key. A new `tag` (kind `user`) takes the references with it. The `record` of `GET` is accepted back (`kind`, `ref` must be the same). A value a variable does not take → `422`, `field: vars.<name>`. Reply: `changed`, `server` |
| PATCH | `/state/dns/servers/enabled?tag=&target=` | `{"enabled":bool}` | A DNS server of any kind. A group switches its members on too (`also_enabled`) |
| GET | `/state/dns/rule?key=` | — | `{"rule":{key, index, kind, name?, enabled, record}}` |
| PATCH | `/state/dns/rule?key=` | `{"enabled"?, "name"?, "body"?}` | Changes one DNS rule; `body` merges key by key. The reply carries its new `key`. The `record` of `GET` is accepted back. `changed:false` — nothing is written |
| PATCH | `/state/dns/rules/enabled?key=\|index=` | `{"enabled":bool}` | A DNS rule, a preset one too |
| POST | `/state/dns/rules/move` | `{"rule":"<key>", "after":"<key>"\|null}` | Puts the rule right after another; `null` — first. Reply: `order:[key]` |

After a rename and a move, `affected` lists where links were changed and `dangling` those by name that still hold the old one: `route_final`, Directions and `download_detour` cannot name a server of a folder. A taken name, a missing folder, a node of a subscription, a circle → `422` with `field`; nothing is changed.

<a id="one-rule"></a>**The body of one rule** — the fields of its record; only those sent are changed, `null` is the default:

- `body` (`inline`, `srs`) merges key by key, a list inside is replaced whole. `outbound` takes the place of `action` and the other way round. A rule of several parts is sent as the whole list; a list turns an ordinary rule into one.
- `dns` merges field by field; a server of its own (`enabled`, `serverTag`) and `fixedIps` take the place of each other. The IP version is `resolve.strategy`.
- `vars` — the fields of a preset rule by name; an own rule of several parts has only `outbound`. `off_because` in `GET` — the field does nothing until another one is on, and sending it → `422`.
- `srs_mode`, `update_interval_hours`, `download_detour` — only for a rule with rule sets. New sets are not downloaded by this call.
- `kind`, `ref`, `id`, `num` are accepted only unchanged, so a rule that was read may be sent back.

The checks are those of the rule window: an unknown outbound or DNS server, a rule set file that does not exist, no conditions, a taken name, a field the preset does not have → `422` with `field`. An outbound that was lost before does not get in the way of other changes.

```bash
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  "$API/state/rule?name=Work" -d '{"body":{"outbound":"direct-out"}}' | jq .rule
```

<a id="server-body"></a>**Inside a server** — `body` or `raw` of `PATCH /state/servers`, sent without other settings. The name, place, detour, switches and links stay; the name after `#` in a link is not taken. It is what the window of the server does: the fields of its form, **Apply JSON**, **Origin** with **Regen**, AmneziaWG and the role in Tailscale.

- Read first: `GET /state/servers?tag=&folder=` → `record.body` — the content, `record.origin.raw` — the link, `.conf` or JSON it was made from, `editable.fields` — `[{path, type, values?, required?, min?, max?, when?}]`, `editable.note` — for a node of a subscription: the change lasts until its next update.
- `{"body":{…}}` — the fields to change: an object is merged, a list (`peers`) is replaced whole, `null` removes a field. Another `transport.type` starts the transport anew. Obfuscation of AmneziaWG goes off with `null` on each of its fields. `advertise_exit_node: true` of a Tailscale server removes its `exit_node`.
- `{"body":{…}, "replace_body":true}` — the whole body as sent; a key the app does not know stays and is named in `warnings`.
- `{"raw":"…"}` — a new share link, `.conf`, `.ovpn` or JSON; the body is made from it. The same `raw` again drops the edits made since.

After a change of `body` a server of yours no longer keeps its link or `.conf`, as in the window. `warnings` — what the app thinks of the new body; `removed` — other fields its rules took out with this change; `raw_extras_dropped` — parts of a document that do not belong to the server were not kept. A value that does not suit → `422` with the reason, nothing is changed; another type of server → `409`, unless `"force":true`.

```bash
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  "$API/state/servers?tag=NL" -d '{"body":{"server":"new.example.com","tls":{"server_name":"www.example.com"}}}' | jq .server
```

#### Change a source, the order, the default Direction

Only the fields sent are changed, `null` brings back the default; a field the command does not know → `400` with its name. What the Configurator window does on **Save** happens here too: rules, chains, detours and DNS servers follow a renamed group or server, `affected` lists where links were changed.

| Method | Path | Body | What it does |
|---|---|---|---|
| PATCH | `/state/subscriptions?subscription=` | `{"url"?, "name"?, "update_interval_hours"?, "tag_prefix"?, "tag_postfix"?, "replace"?, "detour"?, "identity"?, "relays_in_directions"?, "import_rules"?, "import_rules_enabled"?}` | Changes a subscription; its nodes stay, a new address too. `identity` — `{user_agent, hwid, send_hwid, hash_device_model}`, `replace` — `{mode, tag, auto}`: both merge key by key, `auto` too — its fields are checked as `strategy` of `PATCH /state/groups` (`422`, `field: replace.auto.<name>`). `import_rules` replaces the list; `warnings` names the rules that do nothing |
| PATCH | `/state/folders?folder=` | `{"name"?, "tag_prefix"?, "tag_postfix"?, "replace"?, "detour"?}` | Changes a folder. A group tag used by something else → `422`, `field: replace.tag`; the name `<Direction>-auto` is saved with a line in `warnings`, as in the window |
| PATCH | `/state/servers?tag=&folder=` | `{"allow_local"?, "allow_lan"?, "allow_gateway"?, "own_routes"?, "skip_tailscale_presets"?, "disable_taildrop_commands"?, "disable_taildrop_autosave"?, "taildrop_double_copy"?, "exit_node"?, "warp_profile"?, "server"?, "port"?, "vhttp"?, "handshake_detour_mode"?, "direct_via_detour"?}` | Settings of a server of yours, on and off. A setting this kind of server does not have → `422`. `warp_profile` is for WARP over WireGuard: `true`, `false` or `null` (as in the body of the server); `warnings` says why it is saved but will not work. `direct_via_detour` — Tailscale: direct connections between devices go through its detour too; refused next to a listening port and when the body names its own server, `warnings` says why it is saved but has no effect. `server` and `port` are the address of a Cloudflare WARP server, one or both: the rest of the server stays, the known ones are in `GET /warp/servers`. `detour` and `handshake_detour` are sent alone, and for them `folder` may be a subscription |
| PATCH | `/state/servers/certificate?tag=&folder=` | one of `{"trust_pem"}`, `{"pin"}`, `{"server_name"}`, `{"insecure":true}` | Fixes the certificate of an OpenConnect server |
| GET | `/state/sources` | — | `{"sources":[{id, kind, name, enabled}]}` — the Sources tab in its order |
| POST | `/state/sources/reorder`, `/state/folders/reorder?folder=`, `/state/directions/reorder` | `{"order":[…]}` | Order of the sources (ids), of the members of a folder (tags), of Directions (tags); every one exactly once |
| POST | `/state/directions/restore?tag=` | — | Brings back deleted Directions of the template: one or, without `tag`, all. Reply: `restored:[tag]`, `skipped:[{tag, reason}]` — those whose auto-select name is taken; asked for by `tag` → `422` |
| GET/PATCH | `/state/route` | `{"final":"<tag>"\|null}` | The **Default direction**; `GET` also gives `choices`. The one already in effect → `changed:false` |
| POST | `/state/rules/update-sets` | — | Downloads the rule sets of the rules again now. Reply: `total`, `added`, `updated`, `failed:[{url, error}]` |
| POST | `/state/dns/cache/clear` | — | Drops the DNS cache of the running core; `409` with the reason |

<a id="auto-groups"></a>**The body of an auto group** — the same fields in `GET`, `POST` and `PATCH`:

- `members` — the whole list; the order counts in mode `failover`. `{"type":"node","tag"}` — a separate server, a chain, another group or `direct-out`; with `folder_id` — a server of a folder or a subscription; `{"type":"direction","tag"}`; `{"type":"folder"|"subscription","folder_id","filter"?,"invert"?}` — all its servers or those whose name fits the regular expression; `/NL|DE/i` and `!/NL|DE/i`, the form of Directions, are taken too and saved as `filter` and `invert`.
- `strategy` — `mode` (`failover`, `fastest`, `hold`, `balancer`), `url`, `interval`, `tolerance`, `idle_timeout`, `interrupt_exist_connections`; only for `balancer` — `pool`, `pool_tolerance`, `sticky_hash` (`[]` — off). `null` returns a field to the value of a new group in the Configurator: mode `failover`, the check from the common settings.

A target that is gone or off, a repeated member, an empty list, a taken `tag`, a group that would lead back to itself → `422` with `field` and the reason; an unknown field → `400`.

```bash
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  "$API/state/groups" -d '{"tag":"Backup path","members":[{"type":"node","tag":"NL"},{"type":"node","tag":"DE"}]}' | jq .group
```

<a id="settings-vars"></a>**A field of the settings** in `/state/vars`:

- `name`, `title`, `section`, `type` (`bool`, `int`, `text`, `interface`, `secret`, `outbound`, `text_list`), `options` with `other_values_allowed`; `tab` — where it stands: `Settings`, `Target` (a machine only) or `DNS`.
- `value` — the saved choice, `null` — none; `effective` — what the config is built with; `default` — for this computer or machine. All values are strings, a list is one string with an item per line.
- `visible: false` — this computer or machine has no such field; `enabled: false` — it cannot be changed now, for example while TUN is off. `why` says the reason. With `?name=` also `tooltip` and, for a field with a Direction or a DNS server, the tags to choose from.

`PATCH` answers `vars` — the fields sent, `also_changed` — other fields whose value changed with them, `now_enabled` and `now_disabled`, `warning` — neither TUN nor the local proxy is on. A field that is off can be sent together with the one that switches it on. `null` on a secret makes a new random one. A wrong value, an unknown name, a field that is off or absent → `422` with `field: "vars.<name>"`, a value that is not a string → `400`. Addresses and times are judged by the core of this computer (see [above](#core-check)); for a connected machine they are not checked, as in the window. On macOS `tun` is not switched off while the core of this computer works.

`/state/log-level` and the scalars of `/state/dns` are the same fields; only `PATCH /state/log-level` restarts the core.

<a id="direction-body"></a>**The body of a Direction** — the same fields in `POST`, `PATCH` and `body` of `GET /state/directions?tag=`:

- `filters` — which servers it takes. `{"tag":"/NL|DE/i"}` — the name fits the regular expression, `"!/NL|DE/i"` — all the others, without slashes — exactly this name. The name is the one in the config, with the prefix of the subscription. Other keys: `label`, `host`, `scheme`, `comment`, `flow`. The object merges key by key; `{"tag":null}` — every server.
- `preferredDefault` — the default server, in the same form; only for `selector`.
- `addOutbounds` — what is offered besides servers, the whole list: `direct-out`, `block-out`, Directions above it in the list, the name of a folder shown as one server.
- `auto` — auto-select, the paired group `<tag>-auto`: `null` — off, `{}` — on with the usual settings. The fields are those of `strategy` of an [auto group](#auto-groups), only a new one has mode `fastest`; they merge one by one.
- `options` — keys of the group as they are: `interrupt_exist_connections`, `default`; merged, `null` removes a key. `type` — `selector` or `urltest`. `comment`.
- `prefer_block` — read only: `true` — while nothing else is chosen, the Direction starts with `block-out`, not `direct-out`. A new Direction gets it by itself; one from the template or created before has no such field.

`null` in place of a field returns it to the template or the preset, for a Direction of your own — to the value of a new one (`auto: null` switches auto-select off). `reset: true` drops all the changes of a Direction of the template or of a preset, as Reset in the window does, and then applies the other fields of the request. `changed_fields` in `direction` — what is changed over the template.

`warnings` in `direction` — which settings do not work: an expression saved earlier that cannot be read, or `filters` and `preferredDefault` that name a server of a folder or a subscription shown as one group. Such servers are not offered one by one: sending them now → `422`.

The name `<tag>-auto` belongs to the auto-select of the Direction even while that is off: no Direction, group, chain or server can take it. A folder or a subscription shown as one group can, with a warning. While something has this name, switching auto-select on → `422` until that is renamed.

A wrong regular expression that is already there does not prevent other changes of the Direction; a new one → `422`.

What was read can be sent back as it is: `body` with `required`, `ref` and `disabled` too. A value that is already there is not a change and is not checked again (`changed:false`); this holds for folders, subscriptions and groups as well.

A taken `tag`, a wrong regular expression, a server or an unknown name in `addOutbounds`, a Direction below in the list, a circle → `422` with `field` and the reason; an unknown field → `400`. The main one and the only one that is on cannot be switched off → `409`.

```bash
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  "$API/state/directions?tag=proxy-out" -d '{"filters":{"tag":"!/RU/i"},"auto":{"mode":"hold"}}' | jq .body

<a id="chains-body"></a>**The body of a chain** — the same fields in `GET`, `POST` and `PATCH`:

- `hops` — the whole list, the hop nearest to this computer first, at least two. `{"tag"}` — a separate server, a Direction, a group or `direct-out`; `{"folder_id","tag"}` — a server of a folder or a subscription. Another chain can only be the first hop.
- `interrupt_exist_connections` — break the live connections when a hop is switched.
- `rewrite` — options of servers changed inside the chain, from the second hop on: `{"vless":{"packet_encoding":null}}`; `null` as a value removes the option. `detour` cannot be changed.

Fewer than two hops, a hop twice, the chain itself, a target that is gone or off, a chain not as the first hop, a taken `tag`, a circle, a server or a group already used by another chain → `422` with `field` and the reason: such a chain would not work, and the core could refuse the whole config. An unknown field → `400`. What does not prevent saving comes in `warnings` of the reply: for example, the first hop has a detour of its own and the path is longer than shown.

```bash
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  "$API/state/chains" -d '{"tag":"Two hops","hops":[{"tag":"NL"},{"tag":"DE"}]}' | jq .chain
```

<a id="server-state"></a>**The state of a server** — the same fields in `/state/servers`, the nodes of a subscription, chains and auto groups, and for a machine:

- `enabled` — is it really on: itself and its folder or subscription. `off_by` — what is off: `server`, `source` (the folder or the subscription), `both`. `off_reason` — why it was switched off not by the person: the words of the core or of the parser. `enabled` in `record` is only the mark of the server itself.
- `in_config` — is it in the last built `config.json`: `true`, `false`; `null` — there is no built config. `config_tag` — its name in the config when it differs from `tag`. `not_in_config_because` — why one that is on did not get there; the reason lives in the report of the build, after a restart of the launcher there is none until the next build.
- `config_stale: true` — the settings were changed after that build, and `in_config` is about the settings before; `false` — the config is built from the present settings; `null` — there is no built config. The answer is the same after a restart of the launcher: the build records what it was made from. A refresh of a subscription that brought no new servers does not make the config stale. A stale config is rebuilt before the next start of the VPN.

**The exits of a Direction** — `exit_count` and `exits_from` in `/state/directions` and `/assistant/overview`: `core` — said by the running core, `config` — by the last built config. `null` with an empty `exits_from` — not known, `0` — there are really none. `exits` — the names, up to 50 for each Direction, up to 1000 with `?tag=`. `/state/directions` of a machine takes the exits only from the config built for it here.

Every change answers `{ok, changed, diff_summary?, config_rebuilt}` and the record after it. `changed:false` — it was so already: the file is not written and the config is not rebuilt.

- **`used_by`** names what leads to the thing. Switching off a server, a chain, a group or a Direction leaves those links in place: a rule with such a target is left out of the config until it is on again.
- **`target`** at chains, groups and Directions is a Direction that is on or `direct-out`; omitted — the main Direction. Anything else → `422`.
- **Copies**: a taken `name` or `tag_prefix` → `409`, an empty or non-string `name` → `400`, `503` — the launcher window is not ready yet.
- **A DNS server in use** (`final`, the default resolver, a DNS rule, a rule's DNS option, another server's resolver, a preset; for `DELETE` also a group) is not switched off or deleted without `target`: `409` with `conflicts:[{kind, name?}]`. With `target` everything moves to that server and `moved:{target, refs}` lists it.
- **The key of a DNS rule** is computed from its content without `enabled`: edits and moves of other rules do not change it. A name works too while only one rule has it.
- **`409` without `conflicts`**: the main Direction and the only one that is on; for `DELETE` also a Direction required by the template or brought by a preset; a DNS server required by the template.

**Errors:** `400` (malformed JSON / unknown mode; for `DELETE` a missing or malformed query parameter), `404` (the target of a `DELETE` or a folder does not exist), `409` (the state file is written by a newer schema major — `schema_found`, `schema_supported`; or a `DELETE /state/rules` selector matched several rules — `nums`; or the thing cannot be switched off or deleted now — with `conflicts` when something uses it), `422` (semantic validation: `{error, field}` — unknown rule kind, unknown DNS server kind, body decode failure, unknown `body.outbound`, a taken DNS tag, `PATCH /state/dns` without both keys), `500` (load/save), `405` (method).

**Mutation log.** Every `POST`/`PATCH`/`PUT`/`DELETE` leaves one line in the launcher log (`singbox-launcher.log` in the logs dir — `~/Library/Logs/singbox-launcher/` on macOS; `GET /debug/paths` shows `log_dir`): `debugapi: <METHOD> <path?query> → <status> <first 400 chars of the response>`. Request bodies are never logged (links carry secrets); `GET` is not logged.

---

## Settings

`bin/settings.json` holds launcher-level preferences (a namespace separate from `state.json`). Changes are picked up on the fly: the subscription fetcher reads `LoadSubscriptionSettingsFunc` on every request, so a sing-box restart is NOT needed.

| Method | Path | What it does |
|---|---|---|
| GET | `/settings/user-agent` | `{user_agent, default, effective}` — `user_agent` as stored (may be empty), `default` is what `BuildSubscriptionUserAgent()` returns, `effective` is what the next fetch will actually send |
| PATCH | `/settings/user-agent` | `{"user_agent":"..."}` — store a custom UA. `{"user_agent":""}` resets to the default. The field is required (omitting it → `400`) — otherwise a truncated request could wipe the value by accident |
| GET | `/settings/core` | `{version, installed, available, default, preview, update_available, install:{running, version, progress, error}}` — core of this computer: `version` — the chosen line (`1.14` or `1.15`), `installed` — the exact version (`null` — no core), `available` — what the launcher installs for each line |
| PATCH | `/settings/core` | `{"version":"1.14"\|"1.15"}` — downloads that core and puts it in place of the present one; the same version updates or reinstalls it. `202` at once, the result is in `install`; a failure keeps the previous core. The VPN goes on with the old core until a restart; the service is updated by the person. `409` — a download is going on |
| GET | `/settings` | `{"settings":{…}}` — the common settings as they act now, and `languages`; a setting this system does not have is absent |
| PATCH | `/settings` | Any of `subscription_auto_update_disabled`, `default_subscription_reload`, `default_subscription_max_nodes`, `auto_ping_after_connect_disabled`, `subscription_send_hwid`, `hwid`, `subscription_device_model_hashed`, `ping_test_url`, `ping_test_all_concurrency`, `ping_test_timeout_ms`, `daemon_stop_vpn_on_exit`, `lang`, `hide_app_from_dock` (macOS), `elevate_on_start_for_tun`, `autostart`, `autostart_connect` (64-bit Windows). `ping_test_url` begins with `http://` or `https://`. One refused — nothing is changed, `422` names the field |
| POST | `/settings/translations/download` | Downloads the translations; reply: `downloaded`, `languages` |
| GET | `/settings/storage` | `{"storage":{portable, can_change, reason?, data, move_to?, leftover?, last_error?}}` — where the data is and whether portable mode can be changed now; `last_error` — why the change asked for here failed |
| PATCH | `/settings/storage` | `{"portable":true\|false}` — portable mode, like **Portable** on the Settings tab. The data moves and **the launcher restarts**: `202` `{ok, changed, restarting:true, from, to}` comes before that, then the API does not answer for a while. Afterwards `GET /settings/storage` shows the new mode or `last_error`. Not possible now (macOS, the VPN is on, the program folder is read-only, administrator rights) → `409` with the reason |
| POST | `/action/download-template` | Downloads the config template; it acts from the next build |

```bash
# Read the current value + default + effective
curl -s -H "Authorization: Bearer $TOKEN" "$API/settings/user-agent" | jq

# Set the UA to v2rayN (for providers that reject our default)
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/settings/user-agent" \
  -d '{"user_agent":"v2rayN/7.5.0"}'

# Reset to the default
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/settings/user-agent" \
  -d '{"user_agent":""}'
```

**Errors:** `400` (malformed JSON / missing `user_agent` field), `500` (saving settings.json), `405` (method).

---

## Backup / transfer ([SPEC 127](../SPECS/127-F-C-ONE_NAMESPACE_V8/SPEC.md))

The same thing the **Final** tab of the Configurator does with its *Export…* / *Import…* buttons: take a portable snapshot of the settings and apply one somewhere else. The payload is the LX Backup file itself — save the response to disk and the launcher or LxBox opens it unchanged.

Export writes **format 1.0** only: the file is the launcher state, so per-node rules, DNS sections and folders travel too. LxBox reads and writes the same format starting with 2.24.0, released together with launcher 1.6.0. **Import reads both 1.0 and the older 0.x files** (0.12 and before), and the caller never states the format.

| Method | Path | Purpose |
|---|---|---|
| GET | `/backup/formats` | `{"reads":[1,2],"writes":["1.0"],"default":"1.0"}` — `reads` are the `lx_backup` markers import understands, `writes` the format names `?format=` accepts |
| GET | `/backup/export` | The backup file (format 1.0) as the response body. Directions carry their merged body — template or preset plus patches, the same as `/state/outbounds/resolved`. `?format=` may be omitted or `1.0`; `?format=0.12` answers `400` (`format 0.12 is no longer written; import still reads it`). `?envelope=1` wraps the file as `{format, file_name, file, warnings}` |
| POST | `/backup/import` | Body = a backup file of format 1.0 or 0.x. Merges it into the state, saves, then rebuilds `config.json`. A running core is not restarted and keeps the previous config: call `/action/reconnect`. Reply: `{ok, format, warnings, applied, config_rebuilt}`; `applied` counts what was taken by kind, `vars` — the settings written, the default Direction among them |

Export losses are never silent: without the envelope the codes travel in the `X-Backup-Warnings` header as a JSON array; with `?envelope=1` they are the `warnings` field. The plain response also carries `Content-Disposition` with the same suggested filename the UI offers.

`POST /backup/import` **merges** — it does not replace (BACKUP.md §9): subscriptions match by URL, servers by what they connect to, folders by name, chains and Directions by tag. Routing rules are the one exception — **when the file carries the `rules` key** (even as `[]`), the file's rules replace this machine's wholesale, and the rules that were removed are counted in the `backup_rules_replaced` warning. A file **without** the `rules` key leaves the rules alone (contract 1.1.116). So a partial file — one node, one new folder — is safe to import; before 1.1.116 it wiped every routing rule and answered `applied.rules: 0` with no warning. **A subscription or a folder that already exists takes all its settings from its record in the file**: a tag prefix or postfix, an update interval, a group (`replace`), a detour, a User-Agent or HWID the record leaves out are erased (the nodes stay). Do not write such a record by hand: take it from `GET /backup/export`, change it and send it back whole. For one setting use `PATCH /state/subscriptions` or `PATCH /state/folders`: they leave the rest alone. To add a single node you do not need a backup file at all: see `POST /state/servers` under **State write**. The response reports what actually landed:

```json
{"ok":true,"format":"1.0","warnings":[{"code":"backup_unknown_outbound","detail":"Work → vpn-de"}],
 "applied":{"rules":7,"rules_replaced":true,"replaced_rules":5,"sources":4,"directions":1,"added_subscriptions":1,"updated_subscriptions":0,
            "added_servers":2,"skipped_servers":0,"added_folders":1,"updated_folders":0,
            "added_chains":1},
 "config_rebuilt":true}
```

```bash
# Snapshot this machine
curl -s -H "Authorization: Bearer $TOKEN" "$API/backup/export" -o lx-backup.json

# Codes of anything the format could not carry
curl -sD- -o /dev/null -H "Authorization: Bearer $TOKEN" "$API/backup/export" | grep -i x-backup-warnings

# Apply it on the other machine
curl -s -X POST -H "Authorization: Bearer $TOKEN" --data-binary @lx-backup.json "$API/backup/import" | jq
```

Machines paired through `/remote/*` mirror export and import: `GET /remote/machines/{id}/backup/export` (the same 1.0-only rule for `?format=`) and `POST /remote/machines/{id}/backup/import` act on that machine's wizard profile. A remote import returns `config_rebuilt:false` — the machine's `config.json` is not touched; build it with `POST /remote/machines/{id}/config/rebuild` (add `?deploy=1` to deploy it in the same call).

On a **fresh install** (no `state.json` yet) import still works: the file describes the whole setting, so it is merged into a clean state and saved. Export in the same situation answers `404` — there is nothing to snapshot, and an empty file would misreport the machine.

**Errors:** `400` (`?format=` other than `1.0`, empty body, not an LX Backup file, `lx_backup` newer than this build reads), `409` (the state file is written by a different schema major — [SPEC 118](../SPECS/118-F-C-STATE_V7/SPEC.md) gate, the same as a `PATCH /state/*`), `422` (the file parsed but could not be merged), `404` (export only: no `state.json`), `500` (export only: the template could not be read — without it a Direction that refers to the template has no body to write), `405` (method).

---

## Actions

All are `POST`-only (`GET` → 405) and synchronous (they block until done). Success = `{"ok":true}`.

A command that has only query parameters (`wait` here, `deploy`, `force_refresh`, the parameters of `DELETE /state/*`) takes them in the address or in a JSON body: `?wait=30` and `{"wait":30}` are the same. The value in the address wins; an unknown field or a wrong value answers `400`, and the command does not run.

| Method | Path | What it does |
|---|---|---|
| POST | `/action/update-subs` | `ConfigService.UpdateConfigFromSubscriptions` — a re-fetch of every subscription; waits for the end of the download and the build. `{"ok":true,"refreshed":N,"failed":[{"id","name","error"}]}`: `failed` lists the subscriptions that were not updated and kept their old nodes, `[]` — none; `ok` is `true` when at least one was updated. `500 {"error","refreshed","failed"}` with the reason when none of them could be refreshed, or when the config was not rebuilt afterwards (the subscriptions are updated then) |
| POST | `/action/start?wait=` | Starts sing-box. `already_running` — it was on before the call: nothing is started and a changed config is not applied; `already_connecting` — the call joined a start on its way. `wait=1..60` (seconds), both engines: `connected`, `waited_ms` when the VPN is up; `504 {"error":{"code":"not_connected","message"},"state","reason","waited_ms"}` when it is not. Without `wait`, classic engine: waits up to 60 s, `500 {"error":"…"}` — the core is not running, with the reason, or the start goes on; service engine: replies at once |
| POST | `/action/reconnect?wait=` | Restarts sing-box on the saved settings; a stopped one is started. `wait` as in `/action/start`, but a new start of the core counts, not the previous one. Without `wait` replies at once |
| POST | `/action/stop?wait=` | Stops sing-box; a start that is still being prepared is cancelled. Waits until the core has stopped, up to 10 s, `wait=1..60` changes the limit: `{"ok":true,"already_stopped","waited_ms"}`. `504 {"error":{"code":"not_stopped","message"},"state","reason","waited_ms"}` — it still runs, or a password prompt is open |
| POST | `/action/ping-all` | Latency-tests every proxy. **Caveat:** a silent no-op when UIService is not initialized (a headless edge case) |
| POST | `/action/rebuild-config` | Rebuilds `config.json` when the state has changed since the last build or the file is missing. `{"ok":true}` — built, or nothing to rebuild; `500 {"error":"…","config_rebuilt":false}` — the build failed, no Default direction is usable, or the core rejected the new config; the previous `config.json`, if there was one, stays on disk |
| GET | `/config/built` | The built `config.json` of this computer as it is; a running core works with the one it was started with. `404` — nothing is built yet. For a machine — `/remote/machines/{id}/config/built` |

```bash
# Refresh subscriptions and rebuild the config
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/action/update-subs"
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/action/rebuild-config"

# Restart sing-box
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/action/stop"
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/action/start"
```

---

## WARP `/warp`

The **Get WARP** window without the window. The work is done by this computer, for `/remote/machines/{id}/warp…` too: the registration, the test and the VPN that has to be off are its own, only the servers go to the profile of the machine.

| Method | Path | What it does |
|---|---|---|
| POST | `/warp/quick?wait=` | The **Auto** tab: registers WireGuard and MASQUE (saved registrations are used again), tests up to 15 addresses of each with a temporary core, keeps the first that answers, puts the servers into a new folder `WARP` with automatic selection. Then adds up to three servers with another exit country, through public NAT64 gateways. `{"retry":"awg"\|"masque"}` repeats one of them into the folder of the last run. Waits up to 180 s (`wait=0..180`), then `202` with `running:true`; the run goes on |
| GET | `/warp/quick` | Progress or result of the last run |
| POST | `/warp/quick/stop` | Stops the run: no server is added, registrations already made stay |
| POST | `/warp` | The **Manual** tab: one server with your own parameters, without a test; `201` |
| GET | `/warp/servers?tag=&folder=` | The lists **Server** and **Port** of the window of a WARP server: `wireguard` and `masque`, each `{direct[], blocks[], nat64_list[], ports, fallback_ports?, nat64_ports}`, and `network_ipv6` (`null` for a machine). With `tag` — the lists of this server, its `server`, `port`, `nat64` (the gateway or `null`) and `detour_hint:{kind, text, warning, use_as_detour?}`; for a MASQUE server by `tag` also `vhttp` and `handshake_detour_mode` (`auto`, `h3`, `h2`). `blocks:[{block}]` — send a block as `server`, a random address of it is written; `zero_trust` — the network of the Zero Trust client, not for the WARP registered here, at MASQUE in `direct` too and without `handshake_detour`: not checked; by `tag` also `ipv6_warning` — the address needs IPv6, the network has none and there is no detour. MASQUE: `http` and `handshake_detour` in `direct` and `blocks` — what works on the address, `handshake_detour_udp_only` — a handshake detour works there only through a jump server that carries UDP, `needs_ipv6` — an IPv6 address or block, `reliable_ports` — the most reliable first, over HTTP/3 the other ports do not open on every network; `site_names` — the names offered for SNI (MASQUE, `body.tls.server_name`) and the masquerade domain (WireGuard, `body.id` with `body.ip`); by `tag` only what suits the `vhttp` of the server |
| GET | `/warp/last-attempt` | The last registration with Cloudflare, host by host; this computer only |

- `outcome` of a quick start: `ready`, `partly_ready`, `no_working_server`, `check_not_started` (the test core did not start, `hint` has the reason; the network is not at fault), `could_not_register`, `vpn_running`, `failed`, `stopped`. `transports[].tested` lists what was tried, `kept` and `kept_tag` — what was added. The run itself is not an error, so the code is `200`; only `vpn_running` is `409`: turn off the VPN first, nothing was changed.
- `nat64[]` of a quick start: `{name, added, tag?, in_auto?, gateway?, loc?, colo?, delay_ms?, reason?, message?, tried?}`. `wireguardNat64` and `masqueNat64` send all their traffic through the gateway: automatic selection leaves them out, and the folder becomes a list to choose from with the group `WARP auto` first. `masqueHandshake` only opens through a gateway, then goes directly and keeps the country; it needs core 1.15. A server that did not work is not added, `reason` says why; without all three the run is still `ready`.
- Without a working server nothing is added. A new registration is saved anyway, so that the next try does not ask Cloudflare again; `changed` is `true` then.
- Fields of `POST /warp`, all optional: `transport` (`wireguard` by default, `masque`), `folder`, `forceNew`, `endpoint` (host or `host:port`; without a port — 2408, for MASQUE 443; a NAT64 gateway from `GET /warp/servers` too, for MASQUE also a block); WireGuard — `licenseKey`, `obfuscate` (`true`), `preset`, `quicParams:{ip, sni, ib, jc, jmin, jmax}`; MASQUE — `vhttp`, `sni`, `idle_timeout` (`5m`; `0s` — never), `keep_alive_period` (`30s`; `-1s` — off; not with `h2`). Core 1.15 has one sleep time for all MASQUE servers: the longest of theirs, none if one of them never sleeps; it cannot switch keep-alive off. Omitted ones are what the window opens with. A field of the other transport → `422`.
- `licenseKey` with a saved registration that does not have it makes a new registration. If Cloudflare does not accept the key, the server is added with free WARP, and `warning` says so.
- While WARP is being set up, by a call or in the window, another call → `409` with `running:true`. `502` — Cloudflare did not register; `registration.attempts` say where it broke.

```bash
# WARP with one call, then what it has done
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/warp/quick" | jq '{outcome, folder, transports: [.transports[] | {name, kept_tag, tested}]}'

# One MASQUE server over HTTP/2 into a folder
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/warp" -d '{"transport":"masque","vhttp":"h2","folder":"Work"}' | jq .server
```

---

## Snapshots `/snapshots`

The settings of this computer under a name and the way back to them without restarting the launcher.

| Method | Path | What it does |
|---|---|---|
| GET | `/snapshots` | `{"snapshots":[{"name","saved_at","expires_at","vpn_up","size_bytes"}]}`, newest first |
| POST | `/snapshots` | `{"name"}` — take a snapshot, `201` with the list. The name — up to 50 characters of `A-Z a-z 0-9 - _`; a taken one → `409` |
| POST | `/snapshots/{name}/restore` | Put the settings back: `{"ok","restored","vpn_up","vpn_error"?}`. `vpn_up` — was the VPN on in the snapshot; `vpn_error` — the settings are back, something else is not, with the reason. The snapshot stays |
| DELETE | `/snapshots/{name}` | Delete a snapshot, answers with the list |

- In a snapshot: `state.json` byte for byte, the subscription User-Agent, the nodes chosen in groups, VPN on or off.
  `config.json` and the rule set files are not kept: a restore rebuilds the config the way an edit does.
- Everything changed after the snapshot is lost. Not returned: changes on remote machines, cleared traffic records.
- Service engine: a restore brings the VPN to what it was, up to 60 s, with one restart when the core runs on another
  config. Classic engine: the VPN is not touched, because the system may ask for a password; `vpn_error` says what to do.
- Files: `bin/snapshots/<name>.json` in the data folder, with the keys, like `state.json`. The launcher deletes a
  snapshot a day after it was taken: by a timer, and at the next start if it was closed.
- `ai_step` and `ai_start` belong to the AI chat: they are listed and restored, not made or deleted (`409`).

<a id="saved-states"></a>
## Saved states, New and Clone from `/state/saved`

**Save State**, **Load State**, **New** and **Clone from** of the Configurator. Every call also works for a machine, under
`/remote/machines/{id}/state/…`; a machine has its own saved states.

| Method | Path | Body | What it does |
|---|---|---|---|
| GET | `/state/saved` | — | `{"saved":[{name, comment?, created_at, updated_at}], "current":{comment?, created_at, updated_at}\|null}`, newest first |
| POST | `/state/saved` | `{"name":"…", "comment"?, "overwrite"?}` | Saves the current settings under a name, `201` with the list. A taken name without `overwrite:true` → `409` |
| DELETE | `/state/saved?name=` | — | Deletes a saved state, answers with the list |
| POST | `/state/saved/load` | `{"name":"…", "save_current_as"?}` | Replaces **all** the settings with a saved state. Reply: `loaded`, `saved_as?` |
| POST | `/state/new` | optional `{"save_current_as":"…"}` | Replaces **all** the settings with the ones of the template: no servers, no subscriptions, no WARP registrations. Reply: `saved_as?` |
| POST | `/state/copy-from` | `{"from":"local"\|"<machine id>", "save_current_as"?}` | Replaces **all** the settings with a copy of the ones of this computer or of a machine. What belongs to the hardware stays its own: the outbound interface, gateway mode and its LAN interfaces, the Clash API address and secret. Reply: `copied:{subscriptions, servers, chains, directions, rules, vars}`, `not_copied:[…]`, `saved_as` |

- `save_current_as` saves the settings that were here first; a taken name → `409`, nothing is changed. Loading a state and
  **New** lose them without it. A copy always saves them, by itself under `before-clone-<date>`.
- A saved state and a [snapshot](#snapshots-snapshots) are different things. A saved state stays until it is deleted, a
  machine can have it too, and it holds only the settings of the Configurator. A snapshot lives a day, only on this
  computer, and also returns the VPN, the chosen nodes and the User-Agent.
- An open Configurator of the same computer or machine offers to read the new settings.

---

## Logs, exits and checks

| Method | Path | What it does |
|---|---|---|
| GET | `/logs?source=&level=&tail=&q=` | Log entries, **newest first**: `[{ts, level, source, message}]`. `source` — `launcher` (or `app`), `core`, `api` (calls to the Clash API); without it — the launcher log, then the core log, each up to `tail`. `level` — comma-separated list of levels to keep: `error`, `warning`, `info`, `debug`, `trace`. `tail` — default 200, at most 1500 (`limit` is accepted too). `q` — text in the message, case-insensitive. `ts` is UTC; it is empty for the core run as a service, which writes seconds since its start inside `message`. Lines without a header of their own (a stack trace) stay in the message of the entry above |
| POST | `/proxies/switch` | `{"group","name"}` — select a member of a selector group in this computer's running core, the same as **▶** on a server of the Local tab. Answers `{ok, group, name, previous, changed}`. `409` — the core is not running, `404` — the group has no such member, `502` — the core refused or does not answer |
| POST | `/assistant/check-url` | `{"url", "outbound"?}` — does the address open; `outbound` — a Direction, a group or a node. How it is checked depends on the engine, `method` in the answer names it, see below |
| POST | `/assistant/check-exit` | `{"outbound"}` — the address and country sites see behind this exit: the core opens `https://1.1.1.1/cdn-cgi/trace` through it. Answers `200` with `{outcome, country, ip, exit, error}`. Only with the core run as a service, else `501` |
| GET | `/assistant/overview` | One-call summary: `launcher`, `core`, `engine` (`classic` or `daemon`), `vpn_status`, `selected_group`, `active_proxy`, `default_route`, `directions[]` (`tag`, `name`, `enabled`, `exit_count`, `exits_from`, `current_exit`), `counts` (`subscriptions`, `folders`, `servers`, `servers_enabled`, `chains`, `nodes`, `nodes_enabled`, `rules`, `rules_enabled`, `dns_servers`, `dns_rules`), `config_stale`, `build_checked` and `build_errors[]` of the last build since the launcher started, `subs_last_updated_unix` |

`POST /assistant/check-url` in the two engines (`engine` in `/assistant/overview`):

| | Service (`daemon`) | Classic (`classic`) |
|---|---|---|
| `method` | `connection_test` — the check behind **Address check** in the Diagnostics window | `clash_delay` — the delay measurement of the Clash API with this address |
| Without `outbound` | by the routing rules, like ordinary traffic | through `route.final` of `config.json`; the rules are not applied |
| Answer | `outcome` (`ok`, `failed`, `timeout`, `busy`), `failed_stage` (`dns`, `route`, `tunnel`, `connect`, `tls`, `http`), `error`, `http_status`, `elapsed_ms`, `route:{direction, exit, direct, blocked}`, `findings`, `advice` | `outcome` (`ok`, `failed`, `timeout`), `error`, `elapsed_ms`, `route:{direction, exit}`, `rules_applied:false`, `exit_works`, `advice` |
| `ok` means | the server answered with `http_status` | the server answered over HTTPS; the status is unknown |
| Addresses | http and https | only https; http → `501`, because the core would measure its own test address instead |

While the core is off both engines answer `outcome: vpn_off` without `method`. In the classic engine an unknown `outbound` → `404`. The core stores the measured delay as the delay of the node, and a failed measurement erases it, so an auto-select group may move for a moment; right after the check the launcher pings the node at the usual address, which puts its delay back. That ping is also what `exit_works` reports: `false` — the exit answers neither address.

`POST /assistant/check-exit` has no classic counterpart: the Clash API reports the time of an answer, not its text, and the country is in the text.

```bash
# What went wrong lately
curl -s -H "Authorization: Bearer $TOKEN" "$API/logs?level=error,warning&tail=20" | jq

# Does a site open, and through which exit
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/assistant/check-url" -d '{"url":"https://youtube.com"}' | jq '{outcome, route, advice}'

# Switch the exit and see which country it is
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/proxies/switch" -d '{"group":"proxy-out","name":"JP-01"}'
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/assistant/check-exit" -d '{"outbound":"proxy-out"}' | jq .country
```

---

## Diagnostics `/diagnostics/*`

The network and key tools of the Diagnostics screen. All of them only read: no settings and no selected server change. A check that failed is still `200`: the reason is in `outcome` (`ok`, `failed`, `timeout`, `busy`, `vpn_off`, `unsupported`, `not_asked`) and `error`. `null` means "not known". `400` — a bad request, `404` — no such Direction or server. The names of the fields are the same in L×Box.

| Method | Path | What it does |
|---|---|---|
| GET | `/diagnostics/time?server=` | Is the clock of this computer right: `device_time`, `exact_time`, `offset_ms` (below zero the clock is slow), `precision_ms`, `source` (`ntp` or `https`), `server`, `zone`, `zone_offset_s`, `limit_ms`, `within_limit`, `advice`. Over 30 seconds a part of the servers does not connect. The clock is not changed |
| POST | `/diagnostics/keys` | `{"kind":"wireguard"}` → `private_key`, `public_key`; with `private_key` in the body — only its `public_key`; `{"kind":"uuid"}` → `uuid`. Nothing is saved, and the answer is not written to the log |
| POST | `/diagnostics/rule-sets` | `{"target"}` — a domain or an IP. `matches[]`: `rule_set`, `updated_at`, `matched_by` (`domain` or `ip`), `ip`, `conditional`, `rules[]` (`name`, `enabled`, `action`, `direction`). `not_checked[]` with `reason` (`not_downloaded`, `unreadable`), `checked`, `dns_error` |
| POST | `/diagnostics/dns` | `{"name", "types"?, "server"?, "system"?}` — the records by the system, by the core and by the chosen server side by side: `answers[]` (`source`, `server`, `outcome`, `elapsed_ms`, `intercepted`, `records[]`, `empty[]`, `failed[]`), `verdict`, `signs[]` |
| POST | `/diagnostics/whois` | `{"target"}` — the owner of a domain (`registered`, `owner`, `registrar`, `created`, `updated`, `expires`, `name_servers`, `status`) or of an IP (`owner`, `network`, `range`, `country`) |
| POST | `/diagnostics/route` | `{"url", "app"?, "source_ip"?, "udp"?}` — where an address goes, without opening it: `dns`, `rule` (`index`, `text`, `action`, `final`), `rule_set`, `rule_sets`, `route` (`direction`, `exit`, `direct`, `blocked`), `path[]`, `findings[]` |
| POST | `/diagnostics/exits` | `{"url", "direction"?, "exits"?, "limit"?, "wait"?, "direct"?}` — through which servers a site opens: `direct`, `results[]` (`exit`, `outcome`, `failed_stage`, `error`, `http_status`, `elapsed_ms`), `summary`, `not_checked[]`, `complete`. `limit` 1–100, default 20; `wait` 1–60 seconds, default 25 |

- **A rule set.** The answer comes from the downloaded files: it says that the address is in the set, not that the rule fires. `conditional: true` — the set also asks for a port, a protocol, a network or a program. A domain is looked for by its name; its addresses are asked only for the sets with networks that do not hold the name. With the VPN on they are not asked past it: then the core is asked, and with the classic engine nobody, `dns_error` says so.
- **DNS.** `different` is usual for big sites and proves nothing. `suspicious` needs a sign: a private or a stub address where others give a public one, or a foreign certificate at the address. `server` takes `https://…`, `tls://name`, `IP` and `IP:port`; default `https://1.1.1.1/dns-query`, because with TUN the core takes over plain requests to port 53. Such answers have `intercepted: true`. With the VPN on the DNS server of the system is asked only if that request goes through the VPN too; if it goes past it (no TUN, or on macOS a DNS server in the local network), the answer of `system` is `not_asked`. `"system": true` asks it anyway: the provider sees the name.
- **Route.** A rule the core could not decide on is in `findings`: `rule_not_evaluated: <reason>: <rule>`. `rule.index` is the place in the core config, not in the list of rules. `rule_set` is the set the rule fired by; `rule_sets` are all the sets that hold the address, `null` with a core that does not tell them. Whether the site opens at all is the question for `/assistant/check-url`.
- **Exits.** The core opens the site through three servers at once, the selected one first, then by the known delay. When `wait` is over, `complete` is `false` and what is ready is returned. `summary` counts `opened`, `refused` and `failed`: `refused` — the site has answered with 403, 407, 429, 451 or 5xx, such a result still has `outcome: ok`; any other answer (200, 301, 401, 404) is `opened`. With the VPN on the direct way is not tried, `direct.outcome` is `not_asked`; `"direct": true` opens the site past the VPN too: the provider sees its name.

What is left without the core run as a service:

| | VPN off | Classic engine |
|---|---|---|
| `dns` | no answer of the core | no answer of the core |
| `route` | only the addresses given by the system, `vpn_off` | the same, `unsupported` |
| `exits` | only `direct`, `vpn_off` | only https; no `failed_stage` and `http_status`; an Auto group may change the server by itself for a moment |

Who gets the address you ask about:

| Call | Who is asked |
|---|---|
| `time` | Cloudflare, Google and `pool.ntp.org` by NTP; if none answers, the sites of Cloudflare, Google and Yandex. No address is sent |
| `dns` | the DNS server of the system (with the VPN on — see `system`), the DNS server of the core, the chosen server |
| `whois` | the registry of the zone or of the network, named in `server`; IANA gives the list of registries |
| `rule-sets`, `route` | DNS, as for any program |
| `exits` | the site itself, from the address of every server; directly — with the VPN off or `"direct": true` |

```bash
# Is the clock right
curl -s -H "Authorization: Bearer $TOKEN" "$API/diagnostics/time" | jq '{offset_ms, within_limit, advice}'

# Where a site goes and through which servers it opens
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/diagnostics/route" -d '{"url":"youtube.com"}' | jq '{rule, path}'
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/diagnostics/exits" -d '{"url":"chatgpt.com","limit":10}' | jq '.summary, .results[0]'
```

---

## Traffic Profiler ([SPEC 059](../SPECS/059-F-C-TRAFFIC_PROFILER/SPEC.md))

Control over the live DNS/TCP/UDP capture session and a view into the rolling buffer (the last 60 seconds; the `last` parameter is clamped to 10 minutes). The same subsystem as the **Traffic Profiler** window in Diagnostics.

| Method | Path | Purpose |
|---|---|---|
| GET | `/traffic/status` | State of the active session (recording, target, events_dropped, etc.) |
| GET | `/traffic/live?last=60s` | A snapshot of the rolling buffer. `last` is a Go duration (≤ 10 minutes, > 0). Returns `{events, cutoff_ts}` |
| POST | `/traffic/start` | Body `{"target":"<process_path>","verbose":<bool>}`. An empty target means system-wide. `verbose` only marks the recording; to switch detailed logs on, call `POST /traffic/verbose` first. **409** if a session is already active |
| POST | `/traffic/stop` | Finalizes the active session. **404** when there is none |
| POST | `/traffic/clear` | Wipes every completed session. Returns `{"cleared":N}` |
| GET | `/traffic/sessions` | Every session (completed + the active one, flagged `active:true`) |
| GET | `/traffic/sessions/{id}` | A full event dump for the session |
| DELETE | `/traffic/sessions/{id}` | Delete one. **409** if that session is active |
| GET | `/traffic/processes` | The distinct processes in the rolling buffer (for the UI dropdown) |
| GET | `/traffic/verbose` | The current sing-box `log_level` |
| POST | `/traffic/verbose` | Body `{"enabled":<bool>}`. Toggles `log_level=debug/warn`. **202 Accepted** (needs a sing-box reload); response: `{"ok":true,"level":"debug","warning":"active connections reset"}` |

```bash
# Record everything Firefox does for 10 seconds
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/traffic/start" -d '{"target":"/Applications/Firefox.app/Contents/MacOS/firefox","verbose":true}'
sleep 10
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/traffic/stop" | jq .session.id
# → "01J…"

# Fetch the full session log
curl -s -H "Authorization: Bearer $TOKEN" "$API/traffic/sessions/01J…" > firefox_session.json

# A live snapshot of the last 30 seconds (without recording)
curl -s -H "Authorization: Bearer $TOKEN" "$API/traffic/live?last=30s" | jq '.events | length'
```

---

## Snapshot

| Method | Path | Purpose |
|---|---|---|
| GET | `/debug/snapshot` | `core.snapshot.Build()` — template + state + cache + config.json in a single JSON. Ideal for a bug report |
| GET | `/debug/paths` | Data layout ([SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md)): `mode`, `env_source`, `app_dir`, `data_dir`, `log_dir`, the core in use (`core_path`, `core_source`, `core_version`, `shadowed_core`), the template (`template_path`, `template_source`), `wintun_path`/`wintun_found` (Windows) and `text` — the same block as Settings → Storage → Copy paths and `singbox-launcher -paths` |
| POST | `/debug/notify` | Show a test system notification through the same path the launcher uses for its own notifications. Body `{"title"?, "body"?}`; empty fields fall back to `singbox-launcher` and `Test notification from the debug API`. Response: `{"ok":true,"via":"system"\|"fyne","title":"…","body":"…"}` — `system` on macOS (the launcher's own notification path, falling back to `osascript`), `fyne` on other platforms (Fyne's notification). Checks whether notifications reach the notification centre (on macOS the app needs the permission) |
| GET | `/debug/goroutines` | `runtime.Stack(all)` — stack dump of every goroutine as `text/plain`, the same text Go prints on SIGQUIT, without stopping the process. Header `X-Goroutines` carries the count. For a frozen UI: `goroutine 1` is the Fyne/GLFW main loop |
| GET | `/debug/ui` | Fyne windows: canvas size, content type, focused widget and the **overlay stack** of each window (type, position, size, children). Capability `ui`. Fyne routes every click to the top overlay only, so a stale overlay makes a window ignore input while the process stays alive: this is where you see it |
| POST | `/debug/ui/overlays/clear` | Remove every canvas overlay in every window — unfreezes a window blocked by a stale overlay without restarting. Also closes any open dialog/popup. `504 ui loop unresponsive` means the Fyne main loop itself is blocked |

```bash
# Save a full snapshot for a bug report
curl -s -H "Authorization: Bearer $TOKEN" "$API/debug/snapshot" > snapshot-$(date +%Y%m%d-%H%M%S).json

# UI hung but the process is alive: dump goroutines, look at what goroutine 1 is waiting on
curl -s -H "Authorization: Bearer $TOKEN" "$API/debug/goroutines" > goroutines-$(date +%Y%m%d-%H%M%S).txt

# Window ignores clicks but the process is alive: is an overlay stuck on the canvas?
curl -s -H "Authorization: Bearer $TOKEN" "$API/debug/ui" | jq '.windows[] | {title, focused, overlays}'
# Yes → drop it and get the window back without a restart
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/debug/ui/overlays/clear"
```

Response shape:
```json
{
  "captured_at": "2026-05-28T12:00:00Z",
  "launcher_version": "vX.Y.Z",
  "singbox_version": "X.Y.Z-lx.N",
  "files": { "state.json": "...", "config.json": "...", "wizard_template.json": "..." },
  "missing": ["cache.json"],
  "errors": { "config.json": "read: permission denied" }
}
```

`missing` is an array, `errors` an object of `{file: message}`; empty fields are omitted entirely (omitempty).

---

## Remote machines ([SPEC 100](../SPECS/100-F-C-REMOTE_API_COVERAGE/SPEC.md))

Full API wrapper over the remote lxd-machines registry ([SPEC 096](../SPECS/096-F-C-DAEMON_CORE_ENGINE/SPEC.md)–099). Every
call addresses a machine explicitly — `/remote/machines/{id}/…`; there is no
"active machine" notion in the API. The `GET /` manifest carries
`capabilities` (`remote`/`daemon`/`raw_grpc`/`ui`) so an agent knows up front which
groups this build exposes (Win7 builds ship without the remote group,
Linux and Win7 without `/daemon/*`).

**Registry:**

| Method | Path | What it does |
|---|---|---|
| GET/POST | `/remote/machines` | List / pair `{invite, name?, addr?, secret?}` (invite is `addr#fingerprint#code`) |
| POST | `/remote/machines/reorder` | `{"order":[id]}` — all the machines, each once; `[]` — the order they were added in |
| POST | `/remote/machines/import` | `{"path":"…/bin/remote-daemons.json"}` — the machines of another copy of the launcher with their keys and settings; an address already here is passed over. Reply: `added`, `machines` |
| GET/PATCH/DELETE | `/remote/machines/{id}` | Get / update `{name?,addr?,goos?,goarch?,ssh?,init_system?,secret?,auto_deploy_subscriptions?}` / remove (response warns: access is NOT revoked on the daemon side). `ssh` — `user@host[:port]` for the Service window's commands, `""` resets to `root@<host of addr>`; `init_system` — `""` (default by architecture) \| `systemd` \| `procd`; a value that does not parse → `400` |
| POST | `/remote/machines/{id}/repair` | Re-pair `{invite, addr?, secret?}` with a fresh client key; the machine's profile is kept |
| POST | `/remote/machines/{id}/profile/copy-from` | Copy wizard profile `{source_id, overwrite?}`; existing state without `overwrite=true` → `409`. Copies what belongs to the hardware too; a copy that leaves it, also from this computer — [`…/state/copy-from`](#saved-states) |

A machine entry (list, `GET`, `PATCH`, pairing) also carries the Service window fields ([SPEC 161](../SPECS/161-F-C-MACHINE_SERVICE_WINDOW/SPEC.md)), each omitted while empty: `ssh`, `init_system`, `core_warn_ack` (the core version for which Deploy no longer warns that the core is older than required) and `passport` — the last daemon passport cached in the registry (`version`, `executable`, `log_path`, `listen`, `tls`, `seen_at`), so the paths are known while the daemon is down. The state dir stays in `state_dir`.
[SPEC 164](../SPECS/164-F-C-MACHINE_SUBSCRIPTION_AUTO_DEPLOY/SPEC.md) adds `auto_deploy_subscriptions` (bool, always present) and `last_auto_deploy`
(`{at, result, sha?, note?, code?}`, omitted until the machine has been considered by the
auto-deploy sweep; `result` ∈ `applied | skipped | failed | build_failed | unreachable | not_configured`).

**Core & deploy:**

| Method | Path | What it does |
|---|---|---|
| GET | `/remote/machines/{id}/health` | `{reachable, core_status, active_sha, last_good_sha, …}` — comparing SHAs is the honest "did it land" check. Also the rest of the passport — `executable`, `log_path`, `listen`, `tls`, `uptime_seconds` (`null` when the daemon did not answer `/admin/info`) — and `core_required` (the core version this launcher builds configs for) with `core_outdated` (`true` only when `version` is provably older; an unparsable version → `false`) |
| POST | `/remote/machines/{id}/core/start` \| `stop` \| `rollback` | Core control (stop drops the VPN of the machine's clients — the API does not ask for confirmation) |
| GET | `/remote/machines/{id}/config/active` \| `built` | Running config fetched from the machine / locally built one |
| POST | `/remote/machines/{id}/config/rebuild` | Builds the machine's `config.json` from its current profile — the same step as Save in the machine's wizard, so profile edits made through the API reach the config without the UI. Answers `{ok, path, config_sha, changed, deployed}`; `config_sha` is the sha256 of the built file, `changed` — whether the build changed it. `check_error` — the file is written but the launcher's bundled core rejected it (the machine's core may be newer). `?deploy=1` then deploys it through the same chain as `…/deploy` (also when `check_error` is set — the machine's daemon decides) and adds `resources_uploaded`, `resources_kept`, `resources_rejected`, `settings_refused`, `deployed_sha`; a failed deploy answers its own status (`422`, `502`, …) with `ok:false`, `error` and the build fields. `404` — the machine has no profile yet; `422` — the build failed; `503` — headless launcher (the builder lives in the wizard) |
| POST | `/remote/machines/{id}/deploy` | Resources → config (the same chain as the Deploy button). Optional body `{config:{…}}`. Answers `{ok, resources_uploaded, resources_kept, resources_rejected, settings_refused, config_sha}`; `resources_kept` — changed rule-sets the daemon refused to overwrite because the machine's active or last-good config references them: they stay at the previous version and the config is applied anyway; `resources_rejected` — rule-sets whose content the daemon did not accept (entries `name: reason`), the previous files stay; `settings_refused` — settings the daemon turned off until the administrator of the machine allows them (entries `{node, name}`), the rest of the config works. `422` = daemon rejected the config, running instance untouched |
| POST | `/remote/machines/{id}/auto-deploy/run` | [SPEC 164](../SPECS/164-F-C-MACHINE_SUBSCRIPTION_AUTO_DEPLOY/SPEC.md): consider the machine by the auto-deploy sweep right now, regardless of its flag — refresh the stale subscriptions of its profile (`force_refresh=1`, in the address or in the body, refreshes all of them), rebuild its config and, when the built sha256 matched the active one before the refresh and changed after it, deploy through the same chain as the button. Answers `{result, sha_before?, sha_after?, deployed, note?, code?}`; `code` `core_rejected` — the core rejected the new config, the previous file is back; a deploy that happened is already applied (the machine's core restarted). `503` when the launcher runs headless |

**State (mirrors of `/state/*`):** `GET /remote/machines/{id}/state/full`,
`GET/PATCH …/state/rules`, `…/state/dns`, `…/state/dns/rules`,
`GET …/state/outbounds/resolved` — same contracts as the local endpoints. The
single-entry edits are mirrored too: `GET/POST/PATCH/DELETE …/state/servers`,
`GET/POST/DELETE …/state/folders`, `POST/DELETE …/state/dns/servers`,
everything from **One thing at a time**, and
`POST`/`DELETE` on `…/state/rules` and `…/state/dns/rules`.
PATCH, POST and DELETE update the machine's state only — every remote mutation
answers `config_rebuilt:false`, and the machine's `config.json` stays as the last
build left it. After a batch of edits run `POST …/config/rebuild` (the wizard's
Save step), then `POST …/deploy` — or both at once with `…/config/rebuild?deploy=1`.

**Backup (mirrors of `/backup/*`):** `GET /remote/machines/{id}/backup/export`,
`POST /remote/machines/{id}/backup/import` — the same contracts as the local
endpoints, acting on that machine's profile. Like the state mirrors, a remote
import answers `config_rebuilt:false`; follow it with `…/config/rebuild`.

**Observability:** `GET …/groups`, `GET …/proxies?group=`,
`POST …/proxies/switch {group,name}`, `POST …/proxies/delay {name, url?, timeout_ms?}`,
`GET …/pool?group=`, `GET …/rules`, `GET …/outbounds`, `GET …/status`,
`GET/DELETE …/connections`, `DELETE …/connections/{conn_id}`,
`GET …/taildrop/devices?tag=`, `POST …/taildrop/send` ([Taildrop](#taildrop)),
`GET …/dns/queries?duration=5s&max=200`, `GET …/logs?duration=&max=&level=&q=&tail=`,
`GET …/host`, `GET …/host/interfaces`, `GET …/clients`,
`PUT/DELETE …/clients/{key}/label`. Stream sources are served as windows
(`duration` ≤ 60s, `max` ≤ 5000) — no SSE subscriptions in v1.
`level` and `q` of the log work as in `/logs`; `tail` (≤ 1500) returns the last lines of the
window and replaces `max`, which stops at the oldest ones.

**Checks and diagnostics (mirrors of the local calls):** the machine's own core does the work, the bodies and the answers are those of the local endpoints.

| Method | Path | What it does |
|---|---|---|
| POST | `/remote/machines/{id}/assistant/check-url` | `{"url", "outbound"?}` — does the address open from the machine. The answer is always of the `connection_test` kind. Core not running → `200` with `outcome: vpn_off` |
| POST | `/remote/machines/{id}/assistant/check-exit` | `{"outbound"}` — the address and country sites see behind an exit of the machine. Core not running → `200` with `outcome: vpn_off` |
| POST | `/remote/machines/{id}/diagnostics/…` | `rule-sets`, `dns`, `route`, `exits` — as on [this computer](#diagnostics-diagnostics). `rule-sets` reads the settings of the machine and the copies on this computer. In `dns` the server must be `https://…`, the core of the machine asks it; there is no answer of its system. `time`, `keys` and `whois` do not depend on a machine |
| GET | `/remote/machines/{id}/assistant/overview` | The fields of `/assistant/overview` plus `machine:{id, name}`, `reachable`, `error`, `last_error`. An unreachable machine → `200` with `reachable:false`, `vpn_status:"unknown"` and what the launcher keeps in the profile. `state_error` — there is no profile or it cannot be read: `counts`, `directions` and `default_route` are `null` then. `build_checked` and `build_errors[]` are about the last build of this machine's config |
| GET | `/remote/machines/{id}/state/log-level` | The log level saved in the profile; `404` — no profile yet |
| PATCH | `/remote/machines/{id}/state/log-level` | `{"level"}` — save it in the profile. Answers `{ok, level, config_rebuilt:false}`; the core takes it after `…/config/rebuild?deploy=1` |
| POST | `/remote/machines/{id}/action/ping-all` | `{"group"?}` — measure every node of a group from the machine, by default of the first one. Waits up to 4 minutes and answers `{ok, group, results:[{name, delay_ms, error}], failed, not_measured}`. `404` — no such group, `409` — the core is not running |
| GET | `/remote/machines/{id}/outbounds/{node}/config` | One node as the machine's core runs it |
| GET, POST | `/remote/machines/{id}/chains`, `…/chains/{tag}/probe` | Chains of the running core and the layer-by-layer probe |
| GET, POST | `/remote/machines/{id}/impair/{outbound}`, `…/set`, `…/schedule` | Control of an `impair` test outbound |

An unreachable machine answers `502` to all of them except `overview`.

**Resource store:** `GET …/resources` (local vs machine overview),
`POST …/resources/sync`, `GET/PUT/DELETE …/resources/{name}`,
`POST …/resources/{name}/download`. `409` = the name is referenced by the
machine's active or last-good config (single-file `PUT`/`DELETE`); `sync`
skips such names instead and lists them in `kept`.

**UI-override (the Remote tab's Connect/Disconnect buttons):** regular remote
calls never touch the UI selection — these three endpoints control which
machine the launcher's Servers tab is pointed at.

| Method | Path | What it does |
|---|---|---|
| GET | `/remote/ui` | `{connected, machine_id, machine_name}`; `connected:false` = local core |
| POST | `/remote/machines/{id}/ui/connect` | Point the Servers tab at the machine. Health gate before switching: unreachable machine → `502`, override untouched. An idle core is not a failure (the response carries a `warning`) |
| POST | `/remote/ui/disconnect` | Return the Servers tab to the local core. Idempotent |

`503` on all three — the launcher runs headless or the UI is not created yet.

**Group errors:** `404` unknown machine / no built config; `409` conflict;
`422` config rejected by the daemon; `502` machine unreachable; `504` call
timeout.

```bash
# Pair with a router and list its nodes
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/remote/machines" -d '{"invite":"192.168.10.1:19091#3f9c…#Q7PLM2","name":"RouteRich"}'
curl -s -H "Authorization: Bearer $TOKEN" "$API/remote/machines/routerich/proxies?group=proxy-out" | jq

# Deploy and verify it landed
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/remote/machines/routerich/deploy" | jq .config_sha
curl -s -H "Authorization: Bearer $TOKEN" "$API/remote/machines/routerich/health" | jq .active_sha

# Edit the machine's profile, then build its config the way wizard Save does and deploy it
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/remote/machines/routerich/state/servers" -d '{"input":"vless://…#copy","folder":"lx-test","detour":{"tag":"hop"}}'
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/remote/machines/routerich/config/rebuild?deploy=1" | jq '{changed, deployed, deployed_sha}'
```

---

## Local daemon `/daemon/*` (macOS, Windows)

The group exists on macOS and on Windows x64 / arm64 (see `capabilities.daemon`). Core
start/stop under the daemon engine goes through the shared
`/action/start|stop` (the `CoreBackend` seam) — no dedicated endpoints.

| Method | Path | What it does |
|---|---|---|
| GET | `/daemon/status` | Pairing, service, reachability, core status, daemon passport; `service_state` (`not_installed`\|`unsafe`\|`stale`\|`not_running`\|`process_stale`\|`ok`\|`core_too_old`), `service_path`, `service_detail` — the service classifier ([SPEC 136](../SPECS/136-F-C-DAEMON_SERVICE_ROOT_OWNED_CORE/SPEC.md)); with `core_too_old` (launcher core below lx.12) `/daemon/commands` returns an empty `install`. The Service window fields ([SPEC 161](../SPECS/161-F-C-MACHINE_SERVICE_WINDOW/SPEC.md)): `reach_error` — why `/admin/status` did not answer; the passport paths `executable`, `log_path`, `listen`, `tls` (`null` — no passport this session), `passport_seen_at`; `passport_cached: true` — the daemon is silent and these come from the session cache (no `uptime_seconds` then) |
| POST | `/daemon/pair` | `{invite, secret?}` — pair with the local daemon |
| POST | `/daemon/unpair` | Forget the pairing (keys, pin, secret) |
| PATCH | `/daemon/settings` | `{addr?, secret?}` |
| GET/POST | `/daemon/engine` | Core engine: `{"mode":"classic"\|"daemon"}`; POST while the VPN runs → `409` |
| GET | `/daemon/commands` | Ready-to-run sudo commands (install/uninstall/repair/kickstart/show_secret/restart/client_list). `restart` — macOS: the `kickstart` command, Windows: `Restart-Service` for an elevated PowerShell; `client_list` — who the daemon trusts. **The API never executes them** — the "sudo only in your terminal" principle |

---

## Chains `/chains/*` ([SPEC 110](../SPECS/110-F-C-CHAIN_MULTIHOP/SPEC.md))

Gated exactly like `/daemon/*` — the group is registered only when the local
daemon is wired in (`capabilities.daemon`), because the layered probe rides the
daemon's gRPC plane.

| Method | Path | What it does |
|---|---|---|
| GET | `/chains` | Chain runtime state: positions, the node each one currently resolves to, toggles and dial errors ([chains in the core](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/015-CHAIN/FEATURE.md): chain tags from the running config, state by `GetChainStatus`) |
| POST | `/chains/{tag}/probe` | Layer-by-layer latency probe of one chain |

**Probe body** — `{repeat?, timeout_ms?, link?}`. Defaults and clamps:
`repeat` = 2 (max 10), `timeout_ms` = 15000 (max 120000), `link` falls back to
the UI's own ping URL so debug numbers stay comparable with the Servers tab.

`repeat` defaults to **2, not 1**: the first run brings the tunnels up (WG
handshake, QUIC session) and is inflated several-fold. The response marks it
`warm_up` rather than hiding it, so the discrepancy is explained instead of
looking like jitter. `timeout_ms` is **per position**, not for the whole run —
the point is to let a slow hop answer and show its real cost instead of being
cut off together with the rest.

**Response** carries `runs[]` (each with `layers[]`: `pos`, `tag`, `probe_tag`,
`transparent`, `delay_ms`, `error`), the per-hop `deltas[]`, and `worst`.

> **`probe_tag` is authoritative — do not reconstruct it.** A chain reserves the
> service tags `<chain>#<i>` for its own links (`config.ChainLayerTag`): `T#0` is
> the path up to and including position 0, `T#1` up to position 1, and so on.
> These exist only inside the running core — they are deliberately absent from
> `GetOutbounds` and the Clash API. Chain tags contain emoji and hashes, so the
> response hands you the exact string rather than a naming rule to re-implement.

**Status codes** map the core's gRPC errors: `501` — the core was built without
`with_lx_command` (the single most common cause), `502` Unavailable, `504`
DeadlineExceeded, `422` FailedPrecondition / InvalidArgument.

Layered probing also works for a **remote** machine
(`/remote/machines/{id}/chains/{tag}/probe`) — measured **on the router's side**, not from
this host, so the numbers describe the router's channel to each hop.

---

## Impair `/impair/*` ([core SPEC 164](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/164-IMPAIR_OUTBOUND/SPEC.md))

For tests only — the launcher UI has no impair (owner decision 26.11.2026). Gated
like `/daemon/*`; the calls go to the local daemon's gRPC (`SetImpair`,
`ScheduleImpair`, `GetImpairStatus`, core 1.14.4-lx.37-rc.1 or newer). Requests
and the status are JSON in the core's config schema (sing-box-lx
`docs-lx/lx-impair.md`) and are passed through as is.

| Method | Path | What it does |
|---|---|---|
| GET | `/impair/{outbound}` | Status: `tag`, `link_params`, `counters`, `sublinks`, `schedule` |
| POST | `/impair/{outbound}/set` | Body — one schedule entry without `at`: `{"link_params":{…}}` or `{"sublinks":[…]\|false}`; applied now |
| POST | `/impair/{outbound}/schedule` | Body `{"entries":[…], "start":""\|"now"\|"first_use", "repeat":""\|"60s"}`; `entries: []` stops the schedule and restores the config's link |

Core errors map to HTTP: no such outbound — 404, not an impair outbound or
invalid JSON — 400, core not running — 409, core without impair control — 501.

<a id="taildrop"></a>
## Taildrop `/taildrop/*`

Files and text for the devices of a tailnet, like **Send file…** and **Send text…** in the window of a Tailscale server. Daemon mode of this computer; for a machine — `/remote/machines/{id}/taildrop/…`, the file is still the one of this computer.

| Method | Path | What it does |
|---|---|---|
| GET | `/taildrop/devices?tag=` | `{tag, can_share_files, devices:[{id, name, os?, user?, online, can_send}]}`; `tag` — `config_tag` of a running Tailscale server |
| POST | `/taildrop/send` | `{"tag":"…", "to":"<id or name>", …}` and exactly one of `path` — the full path of a file, `text` — for the clipboard of the device, `url` — a link to open there. Reply when it is delivered: `{ok, to:{id, name}, name?, size?}` |

Class `dangerous`: what is sent cannot be taken back. Text and links need this launcher or L×Box on the other side. `422` names the field: the device is offline or does not take files, the path is not full or leads to a folder, the text is empty or too large. Several devices with one name → `409`, repeat with the `id`. Not delivered → `502`.

### Measurements of the local core and the test scenario

Daemon mode, same gating: `POST /proxies/delay` `{"name", "url"?, "timeout_ms"?}` —
URL-test one outbound (`delay_ms`, `error`); `GET /pool?group=` — balancer pool of a
urltest group (`slots[]` with `quarantined`, `connections`, `confirmed_failures`;
`shifted_keys`, `marked_keys`, `frozen`, `frozen_seconds`); `GET /outbounds/{node}/config`
— the node as the core runs it (`original`, `effective`, `changes`). To route a node
through an impair outbound: `PATCH /state/servers?tag=&folder=` with
`{"detour":{"tag":"imp"}}`, `{"detour":null}` clears it. A full scenario script —
[SPEC 190](../SPECS/190-F-C-IMPAIR_DEBUG_API/SPEC.md) §3.

## AI chat `/aichat/*`

Drives the AI chat without its window, to check it on a second copy of the
launcher. The group is served only over the port: the chat's assistant does not
see these calls in its reference and cannot make them. The device token, the
promo code and the keys of the own model are never returned.

| Method | Path | What it does |
|---|---|---|
| GET | `/aichat/state` | Activation and the conversation on the screen: `chat` — its number in `/aichat/chats`, `read_only` — why it cannot be continued (`old` — over 30 days, `gone` — the server does not have it, `code` — begun with another code or key, `broken` — its file cannot be read), `state` — `open` or `finished`, is it busy, status line, `can_write`, `can_stop`, `phase` (`checking`, `waiting_network`, `restoring` — the launcher checks the link after changes or undoes them, `in_line` — the changes wait for another conversation), `can_undo`, `undo_since`, `has_promo`, `own_model` (does it answer, `service`, `address`, its level, `levels` with their models, `checks` — the last outcome of every model, the usage), the entries of the conversation with their `id` and the state of their cards |
| GET | `/aichat/chats` | The conversations of this computer, the newest first: `id`, `title` — the beginning of the first question, `last` — the last message, `on_screen`, `unseen`, `busy`, `waits` — a card waits for a decision, `read_only`, `state` — `open` or `finished`, `can_finish`, `compressing`, `compress_block` — why it cannot be compressed (`read_only`, `busy`, `card`, `unsent`, `short`; absent — it can), `wrote` — there is an unseen message of the L×Box team: in the name of `team` or `assistant` |
| POST | `/aichat/chats` | `{"action", "id"}` — `open` puts the conversation on the screen: the other commands of the group are about it, and the previous one goes on by itself; `compress` compresses it: the assistant reads a summary from then on, here the conversation stays whole, the end is an entry of the kind `compressed`, `/aichat/stop` drops it; `finish` finishes it: the server counts it as finished, a new message opens it again; `delete` erases it on this computer, a change that has begun is finished and checked. `409` — no such conversation or it cannot be finished or compressed now |
| POST | `/aichat/activate` | `{"code"}` — activate a promo code; it stays with this device. `409` — the code was not accepted, `502` — no connection to the chat server |
| GET | `/aichat/own-model` | The screen of the own model: `services`, `service` (`google`, `custom`), `name`, `address`, `has_key`, `connected`, `level`, `models` by level, `default_models` — the models are those of the service, `via_server` — **Go through the L×Box server**, `server_name` — the name of the service when the L×Box server can ask it, `checks` — the last outcome of every model since the start of the launcher |
| POST | `/aichat/own-model` | `{"action", "service"?, "address"?, "key"?, "level"?, "models"?, "default_models"?, "via_server"?}` — the own model; what is left out stays as saved. `models` — `{"low": [], "medium": [], "high": []}`, `low` needs one. A key belongs to its service and to the scheme, host and port of its address: with another one the key saved for that place is used, or none. `list` asks the service for its models with the key: `state` — `received`, `none`, `key_refused`, `no_connection`, `address` — the one that answered, `models` with `tools` and `context` (tokens) when the service says them. `save` keeps what is entered without connecting, `connect` turns it on (and the chat, if it is off), `level` — `low`, `medium` or `high`, `on` and `off` — who answers, it or the promo code, `delete` erases the key: with `service` and `address` — the one saved for them, the connected model and the chat stay; without them — the key of the connected model; without a promo code that turns the chat off. `409` — not done, `502` — no connection to the chat server |
| POST | `/aichat/check` | `{"model"?}` — **Check connection**: `server` (`ok`, `backup`, `took_ns`, `path`) and, with `"model":true`, the own model as saved: `models` — for every model `state` (`answers`, `refused`, `no_connection`, `failed`), `tools`, `model`, `path`, `stops` — the reason is the key, the connection or the chat server, and the models after it were not asked; `model` — the one the check stopped at, the first that fits or the last one. `path` — `vpn`, `direct`, `proxy`, `outside`, `vpn_off`, `server` (the L×Box server asked the service), `unknown`; `exit` with `vpn` — `server`, `direction`, `pool` when the core named them. `ask_server` — the service refused by country and can be asked through the L×Box server. The check spends a request of the key for every model |
| POST | `/aichat/message` | `{"text"}` — send a message. `{"ok":true}` means it was taken; the answer appears in `/aichat/state`. `409` — the chat does not take messages now (`can_write`) |
| POST | `/aichat/decision` | `{"id", "action"}` — decide on an entry: `approve` or `decline` a card, `disable` — switch the thing off instead of the only deletion of the card (its entry has `can_disable`; the state is read again first), `report` an answer, `good` or `bad` — rate the conversation. `approve` runs the calls of the card. `409` — no such entry in this state |
| POST | `/aichat/stop` | The **Stop** button: the request is dropped at once, the call that runs is finished, the next ones do not begin, a waiting card is closed. Nothing is undone; the server learns of it with the next message. `409` — nothing to stop (`can_stop`) |
| POST | `/aichat/undo` | `{"what"}` — `all`: the **Undo all** button, `step`: **Undo changes** of a notice about a lost connection. The work goes on after the answer: `phase` in `/aichat/state` is empty when it is over. `409` — nothing to undo (`can_undo`) or the chat is busy |
| POST | `/aichat/new` | Start a new conversation; the current one stays in `/aichat/chats` and goes on |
| GET | `/aichat/lxbox` | The L×Box chat, there without the AI chat too. `lines`: `news` (`title`, `text`, `buttons`), `user` — a message of the person (`sent`, `sending`, `can_retry`, `error` — a refusal in the words of the server, `note` — the message was rewritten, `text` is what was sent), `message` — an answer of L×Box (`letter`, `started`, `about` — what conversation it is about). `agreed` — the consent is given, `closed` — one cannot write: `off` — nobody, `muted` — not from this device; `unseen` |
| POST | `/aichat/lxbox` | `{"action", "text"?}` — **writes to a living person**. `open` — the chat is opened; `check` — may one write; `agree` — the consent; `send` — send `text`, up to 2000 characters, only after `agree`, its fate is in `lines`; `retry` — send again what was not sent; `stop` — stop the correspondence; `seen` — everything is read. `409` — not done |
| POST | `/aichat/off` | Turn the chat off: the code is freed, all the conversations are erased on this computer, the L×Box chat stays. `409` — no connection to the chat server, nothing has changed |

---

## Raw passthrough

A tunnel to a **paired** daemon — a remote machine or the local one. Channel,
pin and credentials come from the registry/settings; these endpoints cannot
reach arbitrary addresses.

| Method | Path |
|---|---|
| POST | `/remote/machines/{id}/raw/rest` \| `/daemon/raw/rest` |
| POST | `/remote/machines/{id}/raw/grpc` \| `/daemon/raw/grpc` |
| GET | `/grpc/methods` — discovery of all `daemon.*` methods (kind, input, output) |

**REST:** body `{"method":"GET","path":"/admin/status","body":{…}|"body_base64":"…","content_type":"…"}`.
`path` must start with `/`; `body` and `body_base64` are mutually exclusive.
Response is `{"status":<daemon code>,"content_type":…,"body":{…}|"body_base64":"…"}`;
our HTTP status is always 200 — the daemon's status is data (otherwise you
could not tell "our" 404 from the daemon's 404).

**gRPC:** body `{"method":"/daemon.StartedService/URLTest","request":{…},"timeout":"15s","duration":"5s","max_events":100}`.
The method is resolved by name via protoregistry (no hand-written table — new
RPCs are picked up automatically after `internal/daemonpb` updates), JSON ↔
proto via protojson. Unary → `{"response":{…}}`; server-stream → a window
`{"events":[…],"truncated":bool}`; client/bidi streams → `501`.
Units follow the proto, not one convention: `URLTestOutbound`'s `timeout` is a
`uint32` in **milliseconds** (`10000` = 10 s), while the `interval` of the
`Subscribe*` requests is an `int64` in nanoseconds; a value of the wrong kind
fails with a proto error.

```bash
# Any admin-REST request to a machine
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/remote/machines/routerich/raw/rest" -d '{"method":"GET","path":"/admin/info"}' | jq .body

# Any gRPC: URL-test a node on the machine's side
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/remote/machines/routerich/raw/grpc" \
  -d '{"method":"/daemon.StartedService/URLTestOutbound","request":{"outbound_tag":"JP-01","link":"https://cp.cloudflare.com","timeout":10000}}' | jq

# Core-log window over the stream
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/remote/machines/routerich/raw/grpc" \
  -d '{"method":"/daemon.StartedService/SubscribeLog","duration":"3s","max_events":200}' | jq '.events | length'
```

---

## General rules

- **Auth header:** `Authorization: Bearer <token>` is required everywhere except `GET /ping`.
- **Content-Type:** `application/json` for every PATCH/POST that carries a body.
- **Errors:** `401` — missing/invalid bearer; `404` — resource not found; `405` — method not allowed; `409` — state conflict (traffic session, newer state schema, ambiguous `DELETE` selector); `422` — semantic validation failure; `500` — internal error.
- **Mutation log:** every `POST`/`PATCH`/`PUT`/`DELETE` writes one line to `singbox-launcher.log` — method, path with query, status, first 400 chars of the response. Request bodies and `GET`s are not logged.
- **Concurrency:** state writes go through an atomic `.tmp + Rename`, and the load-modify-save cycle runs under a lock of the file that every writer in the app shares (remote state: one file per machine). Concurrent PATCHes to the same resource queue rather than overwrite each other.
- **Open Configurator window:** when the Configurator window is open, every state write through the API (local or for the machine that window edits) makes it show a prompt to reload the saved settings or keep its own copy; before, an open window silently overwrote API edits on its next Save.
- **Versioning:** the `api` field in `/version` is currently fixed at `debugapi/v1`. Breaking changes are planned as a `v2` namespace (`/v2/...`), with no auto-discovery for now.

---

## Use cases

- **Bash + curl scripts** — a health check in a systemd unit, a periodic subscription refresh from cron, asserting `running=true` after a deploy.
- **MCP wrappers for AI agents** — Claude / GPT / others can read `/state/full`, issue PATCHes, and trigger a rebuild. See [SPEC 038 §6.5](../SPECS/038-F-C-DEBUG_API/SPEC.md).
- **CI/CD template validation** — drop in a `wizard_template.json`, run the launcher headless, PATCH the state through the API, wait for the rebuild, read the generated `config.json`, run sing-box check over it.
- **Regression fixtures** — capture `/debug/snapshot` before and after a change and diff them.
- **Live observability** — `/traffic/live?last=10s` + `jq` is a realtime tail of connections without opening the UI.

---

## Limitations

- **Loopback only.** No TLS, no CORS, no LAN bind. For remote access use an ssh tunnel: `ssh -L 9263:127.0.0.1:9263 user@host`.
- **No streaming endpoints** (WebSocket / SSE). `/traffic/live?last=...` is a snapshot, not a subscription. For long-tail polling, take the rolling buffer in chunks.
- **`/logs` sees one file** — entries that were rotated out are only in the logs directory: `log_dir` in `GET /debug/paths`. For a machine there is `GET /remote/machines/{id}/logs`.
- **Toggling verbose** restarts sing-box — active TCP connections are dropped. The response says so (`"warning":"active connections reset"`).
- **Token rotation** — the **Settings → Debug API → "Regenerate"** button (with a confirmation; rotates the token and restarts the listener). Without the UI: stop the launcher → delete `debug_api_token` from `bin/settings.json` → start the launcher → the token is regenerated on first enable.

---

## Source

| File | What's inside |
|---|---|
| `core/debugapi/server.go` | Routing (the listener and the in-process `Handler`), auth middleware, `/ping`, `/version`, `/state`, `/proxies`, `/action/*`, `/debug/notify` |
| `core/debugapi/state_endpoints.go` | `/state/full`, `/state/rules`, `/state/dns`, `/state/dns/rules`, `/state/outbounds/resolved` |
| `core/debugapi/state_crud_endpoints.go` | [SPEC 160](../SPECS/160-F-C-STATE_API_CRUD/SPEC.md): `GET/POST/DELETE /state/servers` and `/state/folders`, `POST/DELETE` on `/state/rules`, `/state/dns/servers`, `/state/dns/rules` (shared tail: schema gate → mutex → load → edit → save → rebuild) |
| `core/debugapi/state_item_endpoints.go` | One record of `/state/*`: `…/enabled`, subscriptions, chains, groups, Directions, one DNS server or rule; every row also under `/remote/machines/{id}` |
| `core/debugapi/state_vars_endpoints.go` | `/state/vars`; the rules shared with the Configurator are in `core/stateedit/vars.go` and `core/template/settings_rows.go` |
| `core/debugapi/state_body_endpoints.go` | `PATCH /state/servers` with `body` or `raw`; the edit is `core/stateedit/node_body.go`, the writing of a body, one with the window of the server, is `core/stateedit/body_write.go` |
| `core/debugapi/state_copy_endpoints.go` | `POST /state/servers/copy`, `/state/folders/copy`; the copying itself is the Configurator's code (`ui/configurator/business/state_copy.go`), set by the UI through `AppController.StateCopies` |
| `core/debugapi/state_move_endpoints.go` | Rename and move of a server, deletion of a folder with its servers kept, `/state/folders/fill`; the code is `ui/configurator/business/state_node_move.go` through `AppController.StateCopies` |
| `core/debugapi/state_direction_endpoints.go` | `POST` and `PATCH /state/directions`. The rules are in `core/stateedit/direction_edit.go` and `direction_names.go`; the Direction window calls the same ones |
| `core/debugapi/state_container_endpoints.go`, `state_order_endpoints.go`, `state_server_endpoints.go` | `PATCH` of a subscription, a folder and server settings, order, `/state/route`, restored Directions. What follows a rename is the Configurator's code (`ui/configurator/business/state_container.go`), set through `AppController.StateEdits` |
| `core/debugapi/launcher_endpoints.go`, `remote_registry_endpoints.go` | `/settings`, `/config/built`, downloads of the template, translations and rule sets, DNS cache; order and import of machines |
| `core/debugapi/warp_endpoints.go` | `/warp`, `/warp/quick`, `/warp/servers`, `/warp/last-attempt` and the mirrors of a machine; the work itself is `core/warp/quickrun.go` and `getwarp.go`, shared with the **Get WARP** window |
| `core/debugapi/mutation_log.go` | The mutation log: one launcher-log line per `POST`/`PATCH`/`PUT`/`DELETE` |
| `core/stateedit/` | State edit operations behind the endpoints: `servers.go` (add from input with an optional detour, delete with link cleanup), `folders.go` (create, delete with or without nodes), `rules.go`, `dns.go`, `dns_records.go` (one DNS record), `nodes.go`, `directions.go`, `subscriptions.go` |
| `core/debugapi/backup_endpoints.go` | `/backup/export`, `/backup/import`, `/backup/formats` and their `/remote/machines/{id}/backup/*` mirrors |
| `core/debugapi/log_level_endpoint.go` | `/state/log-level` (level validation + core restart via `core.ApplyLogLevelAndReloadCore`) |
| `core/debugapi/traffic_endpoints.go` | All of `/traffic/*` |
| `core/debugapi/snapshot.go` | `/debug/snapshot`, `/debug/paths` |
| `core/debugapi/goroutines.go` | `/debug/goroutines` |
| `core/debugapi/ui_endpoints.go` + `core/debugapi_ui.go` | `/debug/ui`, `/debug/ui/overlays/clear` (Fyne inspector lives in core; wired via `EnableUI`) |
| `core/debugapi/manifest.go` | `GET /` and `GET /help`: the manifest and the links to this file |
| `core/debugapi/help.go`, `help_docs.go` | `GET /help?format=json`: command classes, parameters and bodies |
| `core/debugapi/assistant_endpoints.go` | `/proxies/switch`, `/assistant/*` |
| `core/debugapi/clash_url_check.go` | `/assistant/check-url` with the classic engine |
| `core/debugapi/logs_endpoint.go` | `/logs` |
| `core/debugapi/aichat_endpoints.go` | `/aichat/*` |
| `core/debugapi/core_wait.go`, `core/core_run.go` | `/action/start`, `/action/reconnect`, `/action/stop` |
| `core/debugapi/snapshots_endpoints.go`, `core/settings_snapshots.go` | `/snapshots` |
| `core/debugapi/saved_states_endpoints.go`, `core/state/saved.go` | `/state/saved`, `/state/new`, `/state/copy-from` |
| `core/debugapi/storage_endpoints.go`, `taildrop_endpoints.go` | `/settings/storage`, `/taildrop/*` |
| `core/debugapi/settings_endpoints.go` | `/settings/*` |
| `core/debugapi/remote_endpoints.go` | `/remote/machines`, pairing, deploy, commands of a machine |
| `core/debugapi/remote_assistant_endpoints.go` | `/remote/machines/{id}/assistant/*`, `chains`, `impair`, `outbounds/{node}/config`, `state/log-level` |
| `core/debugapi/remote_state_endpoints.go` | `/remote/machines/{id}/state/*` |
| `core/debugapi/remote_observe_endpoints.go` | Status, connections, DNS and logs of a machine |
| `core/debugapi/remote_resources_endpoints.go` | Rule-set files of a machine |
| `core/debugapi/daemon_endpoints.go`, `daemon_observe_endpoints.go` | `/daemon/*` |
| `core/debugapi/chain_endpoints.go` | `/chains/*` |
| `core/debugapi/raw_endpoints.go` | Raw REST and gRPC calls to a paired daemon |
| `core/debugapi/impair_endpoints.go` | `/impair/*` |
| `core/debugapi_wiring.go` | The bridge between Server and the controller (StartSingBox, StopSingBox, Update, Rebuild, PingAll) |
| `internal/locale/settings.go` | `debug_api_enabled`, `debug_api_port`, `debug_api_token` |
| `ui/settings_tab.go` | UI toggle / Copy token / port entry |

Design history (optional reading): [SPEC 038](../SPECS/038-F-C-DEBUG_API/SPEC.md), [IMPLEMENTATION_REPORT](../SPECS/038-F-C-DEBUG_API/IMPLEMENTATION_REPORT.md).
