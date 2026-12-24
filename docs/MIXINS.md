# Mixins — your own edits of the finished config

**🌐 Language**: English | [Русский](MIXINS.ru.md)

A mixin is a stored edit of the config the launcher builds for the core: a path
to what is changed, an action and a JSON value. It puts into the config what the
other tabs do not offer: an extra inbound, a field of a server, a core setting.
You need to know the [sing-box config format](https://sing-box.sagernet.org/configuration/).

Editing `config.json` by hand lasts only until the next build. Mixins are
applied as the last step of every build, so they survive subscription updates and
changed settings. The record format, the path language and the actions are the
same as in L×Box on Android, and mixins move between them in LX Backup.

## The Mixins tab

**Configurator → Mixins**, between Settings and Final.

- Mixins are applied from top to bottom; each one sees the result of those
  above it. Drag a row to change the order.
- The checkbox switches a mixin on and off.
- The buttons of a row: duplicate, edit, delete. A copy is switched off until
  you enable it: a second identical mixin usually adds a duplicate tag.
- On entering the tab the launcher builds the config in memory and marks the
  mixins that cannot be applied.
- Mixins take effect after **Save** on the **Final** tab, like everything else in the
  Configurator; **Save** in the mixin window only puts the mixin on the list. A running
  VPN takes the edit after a restart.

Every machine has its own list: mixins of a remote machine are in its
Configurator. Copying the settings of one machine to another copies the mixins too.

## The mixin window

- **Target** — the path. Under it are suggestions for the place of the cursor:
  keys, fields of list elements, their values. The eye button hides them. Below is
  the number of matches or the reason the path does not work.
- **Action** — what to do with the target.
- **Value** — JSON. For `remove` — **Whole node** or **Keys** separated by commas.
- **Preview** — what the target's surroundings become: `+` added, `~` changed,
  `-` removed. Click a line to see its full JSON.

**Save** is off while the path or the value is wrong.

## Record format

The Debug API and LX Backup store a mixin as a JSON object:

```json
{"id": "…", "name": "DNS listener", "enabled": true,
 "target": "inbounds", "op": "append", "value": {"type": "direct", "tag": "dns-in"}}
```

| Field | Type | Meaning | In the form |
|---|---|---|---|
| `id` | string | Assigned by the app, cannot be changed | — |
| `name` | string | Free text; may be empty, then the list shows `target → op` | Name |
| `enabled` | bool | A disabled mixin is skipped by the build | Checkbox in the list |
| `target` | string | Path in the [path language](#path-language) | Target |
| `op` | string | One of `append`, `prepend`, `before`, `after`, `set`, `merge`, `remove` | Action |
| `value` | JSON | The value for the action; `remove` takes `true` or a list of keys | Value, or Keys for `remove` |

LX Backup saves mixins in the `mixins` section without `id`. Import appends
them to the end of the list and assigns new `id`s; a mixin with the same
`target`, `op` and `value` as an existing one is skipped.

The form's Value field accepts comments and trailing commas; on Save the
value is stored as plain JSON.

## Path language

The path syntax is the app's own, not JSONPath. A path denotes a set of nodes,
not the first match: `outbounds[type=vless]` is every VLESS outbound.

### Grammar

```
path       = "" | segment ("." segment)*
segment    = name | name "[" N "]" | name "[" conditions "]"
conditions = condition ("," condition)*
condition  = field "=" value
field      = name ("." name)*
```

### Matching rules

- Segments are joined by `.`: `route.rules`, `dns.servers`, `log.level`.
- An empty path is the root of the config. In messages it is shown as
  `(root)`.
- `name[0]` is a list element by index; `name.0` means the same. An index past
  the end of the list matches nothing.
- `name[k=v]` is every element of the list `name` whose field `k` equals `v`.
  Several conditions are joined by commas, and all of them must hold.
- The field in a condition may go deeper into the element:
  `outbounds[tls.enabled=true]`. An element without that field does not
  match.
- Comparison: a number with a number (`5` equals `5.0`), `true`/`false` with a
  bool, a string with a string, case-sensitive. An object or `null` in the
  field matches nothing.
- If the element's field is a list, `=` means "contains":
  `route.rules[rule_set=Ads]` matches a rule with
  `"rule_set": ["Ads", "Trackers"]`.
- The value runs up to `,` or `]`. Spaces inside are kept, so tags with
  spaces are written as they are: `outbounds[tag=Home Fastest]`. Spaces around
  the field, around `=` and at the ends of the value are dropped.
- A value cannot contain `,`, `]` or `[`. A key name cannot contain spaces or
  any of `. [ ] , =`.
- There are no regular expressions, no `!=` and no `or`.
- A path starting with `$` is reserved and is a syntax error.

### Path examples

The tags below are from a typical config; the tags in your config differ, and
Target suggestions in the form show the real ones.

| Path | What it points at |
|---|---|
| (empty) | The root of the config |
| `log.level` | The log level field |
| `inbounds` | The list of inbounds |
| `inbounds[tag=tun-in]` | The TUN inbound |
| `outbounds[0]`, `outbounds.0` | The first outbound |
| `outbounds[type=vless]` | Every VLESS outbound |
| `outbounds[tag=DE-1]` | The outbound tagged `DE-1` |
| `outbounds[tag=Home Fastest]` | The urltest group `Home Fastest` |
| `outbounds[tls.enabled=true]` | Every outbound with TLS on |
| `route.rules[action=hijack-dns]` | The DNS hijack rule |
| `route.rules[action=resolve,strategy=ipv4_only]` | Resolve rules with the `ipv4_only` strategy |
| `route.rules[rule_set=Ads]` | Every rule whose `rule_set` is `Ads` or contains it |
| `route.rules[inbound=tun-in]` | Every rule whose `inbound` list contains `tun-in` |
| `dns.servers[tag=google_udp]` | The DNS server `google_udp` |
| `dns.servers[tag=ru-direct:yandex_udp]` | A colon in the value is allowed |

## Actions

### What each action does

| Action | Target | Effect |
|---|---|---|
| `append` | One list | Puts the value at the end; a list value adds each element in turn |
| `prepend` | One list | The same at the start; the order of the value is kept |
| `before` | List elements | Puts the value (or each element of a list value, in order) at the same level before the **first** match |
| `after` | List elements | The same after the **last** match |
| `set` | Any node | Replaces the node whole: scalar, list or object. At the root — an object only |
| `merge` | Object(s) | Deep merge: keys of the value are added or replace their own, other keys stay; object into object recursively; a list inside the value replaces the target's list whole. The value must be an object |
| `remove`, Whole node (value `true`) | Any node | Removes the node: a list element drops out, an object key disappears. The root cannot be removed |
| `remove`, Keys (value `["key", "a.b"]`) | Object(s) | Removes only the named keys; a dotted key goes inside the element; a missing key is not an error |

`merge` adds new keys at the end of the object; the core ignores key order.

### Number of matches

| Action | 0 matches | 1 match | Several matches |
|---|---|---|---|
| `set`, `merge`, `remove` | Error | Applied | Applied to each, with the same value |
| `before` | Error | Before it | Before the first |
| `after` | Error | After it | After the last |
| `append`, `prepend` | Error | Into this list | Error |

### Target type errors

| Action | Target that fails | Reason |
|---|---|---|
| `append`, `prepend` | Not a list, or several matches | `needs a single list` |
| `before`, `after` | An object key, not a list element (`inbounds`, `log.level`) | `not a list element` |
| `merge`, `remove` with Keys | Not an object | `not an object` |
| `merge` | Value is not an object | `merge needs an object value` |
| `set` | Root, value is not an object | `the root can only be set to an object` |
| `remove`, Whole node | Root | `cannot remove the root` |

## Examples

In the form `target` is Target, `op` is Action, `value` is Value.

**1. DNS listener for another program.** Another program on this computer or
in the local network sends its DNS queries to the launcher's core, which
answers them by your DNS rules. Two mixins, in this order:

```json
{"name": "DNS listener", "target": "inbounds", "op": "append",
 "value": {"type": "direct", "tag": "dns-in", "listen": "127.0.0.1",
           "listen_port": 5354, "override_address": "1.1.1.1", "override_port": 53}}
{"name": "Hijack DNS from dns-in", "target": "route.rules[action=hijack-dns]", "op": "before",
 "value": {"inbound": ["dns-in"], "action": "hijack-dns"}}
```

The first adds the inbound. The second puts a rule before the existing
`hijack-dns` rule: everything that arrives at `dns-in` goes to the DNS
module. Any free port works. To answer the local network, put `0.0.0.0` in
`listen`. A check:

```bash
dig @127.0.0.1 -p 5354 example.com
```

The pair is meant to be turned on and off together.

**2. A local domain goes direct.** The rule goes right after the resolve rule
with the `ipv4_only` strategy, ahead of the template's routing rules:

```json
{"name": "NAS direct", "target": "route.rules[action=resolve,strategy=ipv4_only]", "op": "after",
 "value": {"domain_suffix": [".nas.home"], "outbound": "direct-out"}}
```

**3. A field on every VLESS outbound:**

```json
{"name": "TFO on VLESS", "target": "outbounds[type=vless]", "op": "merge",
 "value": {"tcp_fast_open": true}}
```

**4. Group settings the form does not offer:**

```json
{"name": "Fastest: check every minute", "target": "outbounds[tag=Home Fastest]", "op": "merge",
 "value": {"interval": "1m", "tolerance": 100}}
```

**5. Remove keys from one node.** In the form: Action `remove`, Keys,
`tcp_fast_open, tls.utls`:

```json
{"name": "DE-1 without uTLS", "target": "outbounds[tag=DE-1]", "op": "remove",
 "value": ["tcp_fast_open", "tls.utls"]}
```

**6. Remove a whole rule:**

```json
{"name": "No ad blocking", "target": "route.rules[rule_set=Ads]", "op": "remove", "value": true}
```

**7. Replace a scalar and add a top-level key:**

```json
{"name": "Quiet log", "target": "log.level", "op": "set", "value": "warn"}
{"name": "Empty services", "target": "", "op": "merge", "value": {"services": []}}
```

## Errors

A mixin that cannot be applied stops the build. The app shows the reason, the
**Final** tab shows it too, and the mixin's row gets a `⚠️ <reason>` line.
The previously built `config.json` stays in use, and the VPN starts on it. The
mixin stays enabled: fix it or switch it off. The mixins below a failed one are
still applied, so one build can report several errors.

| Text | Cause |
|---|---|
| `Mixin "<name>": <target>: syntax: <message>` | The path does not parse |
| `Mixin "<name>": <target>: no match` | Nothing matches the path |
| `Mixin "<name>": <target>: needs a single list` | `append`/`prepend` on a non-list or on several matches |
| `Mixin "<name>": <target>: not a list element` | `before`/`after` on an object key (`inbounds`, `log.level`) |
| `Mixin "<name>": <target>: not an object` | `merge` or `remove` with Keys on a non-object |
| `Mixin "<name>": <target>: merge needs an object value` | The `merge` value is not an object |
| `Mixin "<name>": (root): the root can only be set to an object` | `set` at the root with a non-object value |
| `Mixin "<name>": (root): cannot remove the root` | `remove` Whole node at the root |
| `Mixin "<name>": <target>: remove expects true or a list of keys` | The `remove` value is neither `true` nor a list of strings |
| `Mixin "<name>": duplicate tag "x" in outbounds` | The mixin added an element whose tag is already in the list |

`<name>` is the mixin's name, or `target → op` when the name is empty. An
empty target is shown as `(root)`.

Tags are checked for uniqueness after each mixin, separately in `inbounds`,
in `outbounds` together with `endpoints` (one name space, as in the core) and
in `dns.servers`. The error names the mixin that introduced the duplicate.

A path that matched yesterday can stop matching after a subscription update
renames a node; the build then fails with `no match`.

## Limits and interaction

- **The value is not checked against the core's schema.** The launcher checks
  the path, the types and duplicate tags. An unknown field or a wrong type is
  rejected by the core during the check after the build; the previous config stays.
- **A server changed by a mixin is not switched off** when the core rejects it:
  the mixin may be the cause. The core's error is shown as it is.
- **A rule aimed at an outbound that a mixin adds** stays in the config.
- **`prepend` on `route.rules`** puts a rule before sniff and hijack-dns; such a
  rule sees connections before sniffing.
- **Comments with server names** are absent from `config.json` while at least one
  mixin is on.

## Debug API

`/state/mixins` and, for a remote machine, `/remote/machines/{id}/state/mixins`:
see the [Debug API](API.md). `GET /state/mixins/preview?id=` answers the same as
the mixin window.
