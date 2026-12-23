# Template reference (wizard_template.json)

**🌐 Language**: English | [Русский](TEMPLATE_REFERENCE.ru.md)

An architectural summary: what lives in `bin/wizard_template.json` and where it
later surfaces in runtime / state / UI. For the template *syntax* reference see
[WIZARD_TEMPLATE.md](WIZARD_TEMPLATE.md). This file is a reference for launcher
developers and for understanding the template ↔ state relationship.

---

## 1. The file

- **`bin/wizard_template.json`** — one template for every OS.
  Platform-specific pieces come from the `params` section plus conditions over
  vars (`#enable`, `#if`, §9).
- **Pinned ref:** `internal/constants.RequiredTemplateRef` holds the SHA of the
  repository commit the launcher was built against. CI ldflags inject the real
  hash for a release; a dev build uses the source default (the last known-good
  merge commit).
- **Upgrade lifecycle:** `core/template_migration.go::RefreshTemplateIfStale`
  compares `Settings.LastTemplateLauncherVersion` (written by
  `MarkTemplateInstalled` after a successful download) against
  `constants.AppVersion`. On a mismatch it downloads the pinned template in the
  background and swaps it in atomically — the old `bin/wizard_template.json`
  stays until the new one has arrived and parsed; a failed download keeps it and
  the next launch retries. Config builds wait for this refresh, so the first
  core start after an upgrade is rebuilt from the new template.
  Dev builds (`v-local-test`, `unnamed-dev`, `*-dirty`) skip the check —
  otherwise local development would break on every run. See [SPEC 046](../SPECS/046-F-C-PINNED_CORE_AND_TEMPLATE/SPEC.md) (the
  mechanism) and [SPEC 067](../SPECS/067-F-C-TEMPLATE_EXPRESSIONS/SPEC.md) (the breaking template format — `#if` plus `@`-only
  outer `if[]` — triggered by the same `AppVersion` bump).
- **Formatting:** the file is kept in `tplfmt` form — two-space indent, an
  object or array on one line (`{"a": 1, "b": ["x", "y"]}`) when that line is
  at most 100 characters, otherwise one element per line, key order and number
  literals as written. After editing: `go run ./tools/tplfmt -w
  bin/wizard_template.json` (`-check` exits 1 if the file is off; the test
  `internal/jsonfmt` `TestWizardTemplateFormatted` guards it). The Preset tab of
  the preset window shows the preset in the same form.

---

## 2. Top-level shape

```jsonc
{
  "parser_config":   { ... },        // the ParserConfig wrapper for the subscription parser
  "config":          { ... },        // sing-box config skeleton (log/dns/inbounds/outbounds/route/experimental)
  "params":          [ ... ],        // platform-conditional patches over config (replace/prepend/append)
  "dns_options":     {               // dns tab library
    "servers": [ ... ],              // template DNS server entries (+ required:true for the local/direct resolver)
    "rules":   [ ... ]
  },
  "presets":         [ ... ],        // self-contained preset bundles
  "sections":        [ ... ],        // typed template variables grouped for the Settings tab: {id, name, description, vars[]}
  "group_templates": { ... }         // group shapes a Direction materializes into
}
```

A flat top-level `vars[]` instead of `sections[]` is still read
([SPEC 183](../SPECS/183-F-C-TEMPLATE_VAR_SECTIONS/SPEC.md)).

---

## 3. Per-section storage / usage

| Top-level key | Contains | Where it lands at runtime | UI tab it shows in |
|---------------|----------|--------------------------|------------------|
| `parser_config` | The default ParserConfig skeleton: outbounds (`proxy-out` with its `auto{}` twin, `vpn ①`, `vpn ②`) with top-level `required: true` markers (see §5). Since [SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md) it is the **live source of truth** for the bodies of referenced template outbounds (state holds only the thin `{tag, ref: "#TEMPLATE#"}`). | On a fresh install it goes into `model.ParserConfigJSON`. During LoadState the body of `ref="#TEMPLATE#"` entries is resolved from here on every render/build. | Directions tab (renders model.GlobalOutbounds) |
| `config` | The sing-box config skeleton: `log`, `dns`, `inbounds`, `outbounds`, `route`, `experimental`. Contains `@var` placeholders. | After `ApplyTemplateWithVars(runtime.GOOS)` → `TemplateData.Config` (per section). At build time it is merged with the state-derived sections. | None directly; previewed through the Edit dialog | 
| `params` | Conditional patches (`#enable`, `platforms` + `replace`/`prepend`/`append`) | Applied in `LoadTemplateData` (GetEffectiveConfig) — they produce the `Config` for the current runtime.GOOS | — |
| `dns_options.servers` | The **catalog** of template DNS servers (cloudflare, google, yandex, ...) plus the mandatory `required:true` entries (`local_dns_resolver`, `direct_dns_resolver`). Seeded into the state list once ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md)): a server the user deleted is not brought back; a new server of an updated template is added once | `TemplateData.DNSOptionsRaw` → `state.SeedDNSTemplateCatalog` seeds `kind=template` entries; `ResolveDNS` resolves their bodies and emits only listed servers (`required` — always) | DNS tab (renders kind=template entries; Del, "Add from template", "Add all defaults") |
| `dns_options.rules` | Default template DNS rules (optional) | An auxiliary fill for the DNS rules editor when state is empty | DNS tab |
| `presets` | Self-contained preset bundles: vars / rule_set / dns_servers / dns_rules / rules / outbounds ([SPEC 053](../SPECS/053-F-C-PRESET_BUNDLES/SPEC.md) + [SPEC 055](../SPECS/055-F-C-PRESET_OUTBOUNDS/SPEC.md) + [SPEC 057](../SPECS/057-R-C-OUTBOUNDS_PRESET_BINDING/SPEC.md); `rules` is a `[]map`, [SPEC 067](../SPECS/067-F-C-TEMPLATE_EXPRESSIONS/SPEC.md) Phase 9) | `TemplateData.Presets`. Enabling a preset creates `kind=preset` entries in `state.rules`, `state.dns.servers/rules` and `state.directions` through the Sync* functions; DNS records — on Save and on a build | Library dialog (add to Rules) → Rules tab (preset rows) |
| `sections` | Declarations of typed template variables by section (`name`, `type`, `default_value`, `options`, `wizard_ui`, `title`, `tooltip`, `#enable`, `platforms`) | `TemplateData.Vars` + `TemplateData.Sections`. The defaults apply when `state.vars[]` has no override. `@var` literals in `config`/`params` are substituted at build time. | Settings tab (auto-rendered) + the DNS scalars (`dns_*` hidden vars) |

"UI tab it shows in" means where the user interacts with that section. Output
into `config.json` always goes through the build pipeline; no template section
reaches config.json directly without passing through `state + resolve*`.

---

## 4. Presets ([SPEC 053](../SPECS/053-F-C-PRESET_BUNDLES/SPEC.md) + [SPEC 055](../SPECS/055-F-C-PRESET_OUTBOUNDS/SPEC.md) + [SPEC 057-R-N](../SPECS/057-R-C-OUTBOUNDS_PRESET_BINDING/SPEC.md))

A preset is a parameterized, self-contained bundle. Each component has its own
referencing mechanism in state.

### 4.1 `presets[].outbounds[]` — [SPEC 055](../SPECS/055-F-C-PRESET_OUTBOUNDS/SPEC.md) + [SPEC 057-R-N](../SPECS/057-R-C-OUTBOUNDS_PRESET_BINDING/SPEC.md)

Entries carry a `mode` discriminator:

| `mode` | Effect on state | Effect on config.json |
|--------|------------------|------------------------|
| `add` (or omitted) | Enabling the preset adds an entry to `state.directions[]` with `ref = preset.id`. The body comes from the preset in the template on every build. | Emitted as an ordinary outbound by `GenerateOutboundsFromParserConfig`. |
| `update` | Enabling the preset pushes an `OutboundUpdate{ref, patch}` into `state.directions[<target_tag>].updates[]`. The target tag must exist in state (found by Tag; if missing → a warning and a no-op). | `MergeOutboundUpdatesInPlace` applies the patches before the generator runs (base + patches in order). |

Lifecycle: `core/build/sync_outbounds.go::SyncOutboundsWithTemplate`; a preset
toggle and the Debug API call it through `SyncPresetGroups`. Adopt-on-first-sync:
a Direction without a `ref` whose tag matches an expected preset add gets the
`ref`; what differs from the preset's body stays as the `#USER#` patch. A group of
a disabled preset that is still referred to is not removed: it becomes an own
Direction.

### 4.2 `presets[].dns_servers[]` — [SPEC 053](../SPECS/053-F-C-PRESET_BUNDLES/SPEC.md) + [SPEC 056-R-N](../SPECS/056-R-C-DNS_SCHEMA_REDESIGN/SPEC.md)

Bundled DNS server definitions with local tags. Enabling the preset makes
`SyncDNSOptionsWithActivePresets` create entries in `state.dns.servers[]`
with `kind=preset, ref="<preset_id>:<local_tag>"`. The body is resolved from the
template with `@var` substitution from the rule record's `vars` on every build/render.

The user can toggle individual servers (preserved in state.entries.Enabled).
Disabling the preset removes the entries (re-enabling gives fresh defaults).

### 4.3 `presets[].dns_rules` — [SPEC 053](../SPECS/053-F-C-PRESET_BUNDLES/SPEC.md)

An optional ordered list; the single object `dns_rule` is read as well and goes
before the list. Enabling the preset adds one entry to `state.dns.rules[]` with
`kind=preset, ref="<preset_id>"`: one switch for all DNS rules of the preset. The body is
resolved from the template plus vars plus the tag prefix (a `@dns_server` var may
reference a bundled `dns_servers[].tag`).

### 4.4 `presets[].rules` — [SPEC 053](../SPECS/053-F-C-PRESET_BUNDLES/SPEC.md) (`[]map`, [SPEC 067](../SPECS/067-F-C-TEMPLATE_EXPRESSIONS/SPEC.md) Phase 9)

A preset's routing rules — a slice (`[]map[string]interface{}`); every entry is a
separate routing rule with its own `#enable`. Enabling the preset creates one
entry in `state.rules[]` with `kind=preset, ref="<preset_id>"`. At build time
`mergePresetsIntoRouteNamed` (via `ResolveRouteTagged`) expands the ref into
`template.presets[id].rules`: substitute vars, prefix local rule_set
tags, resolves the sentinels (`reject` / `drop` → `action`) and emits every rule
into `route.rules[]` in order (preset entries keep the order they have in
`state.rules[]`). An empty / nil `rules` means a preset with no routing rule (just
rule_set / dns_servers / outbounds), which is valid.

Where the rule stands and what the user may do with it is set by three fields of
the preset:

| Field | Meaning |
|---|---|
| `num` | The starting position on the order axis; no field — 1000, the beginning of the user zone |
| `sortable: false` | The rule cannot be moved and is seeded again on every build even if it was removed from the state (stock preset `traffic-processing`, `num: 0`) |
| `locked: true` | The rule cannot be switched off or deleted |

### 4.5 `presets[].vars[]` — [SPEC 053](../SPECS/053-F-C-PRESET_BUNDLES/SPEC.md) + [SPEC 048](../SPECS/048-F-C-PARSER_CONFIG_VAR_SUBSTITUTION/SPEC.md)

A preset's typed local variables.

| `type` | UI control | Substitution value |
|--------|------------|--------------------|
| `outbound` | Dropdown: outbound tags + `reject` + `drop` (optionally whitelisted via `options`) | A tag string |
| `dns_server` | A grouped dropdown (3 sections) or a whitelist (`options`/`select`) | A tag string (the build prefixes bundled tags during substitution) |
| `enum` | A dropdown over `options[]` (objects `{title, value}`) | The `value` string |
| `text` | A text entry | A string |
| `text_list` | A multi-line entry, one value per line | A JSON array of the non-empty lines (`[]` when empty) |
| `number` | A numeric entry | A numeric string |
| `bool` | Checkbox | `"true"` / `"false"` |

Two declaration fields come from the shared template language (contract
1.1.119, `TEMPLATE_LANG.md` §2.1): `unique: true` (only on `text_list`) keeps
the value free of duplicates, first occurrence wins — the form drops duplicates
on Save, the build applies it to the stored value, the default and the values
collected over nodes; `wizard_ui: "internal"` marks a build-only variable —
no row in the form, the stored and backed-up value is ignored, only `#do` of a
node loop writes it.

The substitution mechanism: a build-time recursive walk over the `rules` /
`dns_rules` / `dns_servers` / `rule_set` fragments — every `"@name"` string is
replaced with `varsMap[name]`. A declared var without a value (among them one
switched off by `#enable`) removes the key or the array element that refers to it;
a fragment left incomplete is dropped with `template_fragment_dropped`, the rest
of the preset stays.

State stores **only the diff** against the template defaults in the rule record's `vars`
(an empty `vars: {}` means the preset runs on template defaults).

### 4.5.1 Node loops — `for_each_node` / `for_each_node_do` ([SPEC 166](../SPECS/166-F-C-TEMPLATE_NODE_LOOPS/SPEC.md))

A preset may walk the nodes of the built config (enabled, not dropped, in
config order); the node is `@node` (`@node.body.<path>`, record fields
`@node.<field>`), `#filter` selects nodes with an `#if` condition.
`for_each_node` repeats the preset body per node (stock preset `tailscale`);
`for_each_node_do` walks the nodes only to collect values —
`#do: {"@list": {"#append": "@node.body.server"}}` into the preset's own
`text_list` variables (an operation may be conditional:
`{"#if": ["@node.allow_lan", {"#append": "@node"}]}`), optional
`#final: {"@list": {"#unique": true, "#sort": true, "#limit": N}}` — and then
expands the body once (stock preset `tunnel-ingress`; another worked example —
TEMPLATE_LANG §6.7.4). The old `for_each` key (`node_type`, `as`) is a
load error: the preset is skipped. The norm is `contract/docs/TEMPLATE_LANG.md`
§6.5–6.7.

**Node record fields** (contract 1.1.126, TEMPLATE_LANG §6.6) — bool fields of
an own server or a folder member, stored only when `true`; a subscription node
has no record, so they are always false there. They are switched in the node
window:

| Field | Switch | Read by |
|---|---|---|
| `skip_tailscale_presets` | Skip Tailscale presets (Tailscale nodes only) | `tailscale`: the node gets no route / MagicDNS rules. Was `skip_presets` before 1.1.126 — the old key in `state.json` and in a backup is still read, only the new one is written |
| `allow_local` | Allow access to this device | `tunnel-ingress`: peers of this tunnel reach services on our tunnel address (they appear as `127.0.0.1`), through the preset's `allowed_out` (default `direct-out`) |
| `allow_lan` | Expose local network | `tunnel-ingress`: peers reach private networks (`ip_is_private`), through `allowed_out` |
| `allow_gateway` | Allow as gateway | `tunnel-ingress`: peers route anything through us, into the preset's `gateway_out` (default `proxy-out`); their DNS is not rejected |
| `own_routes` | Only its own networks | `tunnel-routes` (contract 1.1.161): only the networks the tunnel announces go into it — WireGuard allowed IPs, routes and domains pushed by an OpenVPN / OpenConnect server; everything else follows the rules below. Off by default; shown for `wireguard` (and AWG), `openvpn-client`, `openconnect` |

The `allow_*` switches are shown for `wireguard` (and AWG), `openvpn-client`
and `openconnect` nodes. The stock preset `tunnel-ingress`
(`num: 940`, on by default, added once to existing setups) collects the
endpoints of these types and rejects every connection arriving from their
tunnels except what the switches allow, plus a DNS reject for peers without
`allow_gateway`. Its lists are internal (collected at build time, not shown,
no hand-entered tags); the form has three settings: **Incoming from tunnels**
(`closed_out`, default `reject`; `drop` or an outbound instead — with an
outbound the DNS reject is not added), **Device and local network go to**
(`allowed_out`, default `direct-out`) and **Gateway traffic goes to**
(`gateway_out`, default `proxy-out`). Tailscale is not covered (contract
1.1.129): tailnet peers are the user's own devices, already limited by
Tailscale ACLs and the control-plane filter, which passes only our addresses
and what `advertise_routes` / `advertise_exit_node` announce. TEMPLATE_LANG
§6.5.2.

The stock preset `tunnel-routes` (`num: 943`, on by default, added once to
existing setups, sortable) walks the same three node types with
`for_each_node` and serves only nodes whose **Only its own networks** switch
is on: a route rule `preferred_by: [node] → node`, and for `openvpn-client` /
`openconnect` — while the preset's **DNS** setting is on — a `resolve` rule, a
DNS server of type `openvpn` / `openconnect` bound to the node and a DNS rule
`preferred_by: [<tag>-dns]`. Without the switch it emits nothing. A tunnel
that announces the default route (WireGuard `0.0.0.0/0`, OpenVPN
`redirect-gateway`) takes all traffic; while a tunnel is down its networks
follow the next rule. The core allows one DNS server per endpoint: an own DNS
server of type `openvpn` / `openconnect` on the same node conflicts with the
preset's DNS part. TEMPLATE_LANG §6.5.3.

---

### 4.6 `group_templates` — how a Direction materializes ([SPEC 104](../SPECS/104-F-C-LAUNCHER_CHANNELS_MODEL/SPEC.md))

The shape a Direction turns into is described **by the template**, not
hard-coded, so the launcher and LxBox read one description.

```jsonc
"group_templates": {
  "magic_nodes": {                                    // service options a Direction may offer
    "auto":   { "source": "generate", "tpl": "{parent_tag}-auto" },
    "direct": { "source": "preset",   "tag": "direct-out" },
    "block":  { "source": "preset",   "tag": "block-out"  }
  },
  "channel": { "type": "selector", "options": { "interrupt_exist_connections": true } },
  "auto":    { "type": "urltest",  "options": { "url": "@urltest_url", "interval": "@urltest_interval" } }
}
```

- **`magic_nodes`** — tags of the service options. `source: "preset"` takes the
  tag verbatim; `source: "generate"` builds it from `tpl` with `{parent_tag}`
  replaced by the Direction's own tag. The direct/block tags are read from here
  rather than assumed: they are not universal, and hard-coding them would break
  a custom template. The launcher also uses `block` for the fallback an empty
  Direction falls back to. The build uses the `block` and `direct` tags in place of
  a saved Default direction `reject`/`drop`/`block` and `direct`.
- **`auto.options`** — defaults of the paired urltest, landing in the emitted
  group as-is, **including `@var` references**: substitution is the template
  engine's job, and doing it here would be a second implementation of it. A
  Direction's own `auto` fields override these.
- **`channel`** — the key name is historical (the model was called "channels"
  during [SPEC 104](../SPECS/104-F-C-LAUNCHER_CHANNELS_MODEL/SPEC.md)'s first draft). The template language is shared with LxBox,
  and renaming the key would break templates already in the wild for no gain.

A template without this section still works: Directions are built from what
the user configured, just without template defaults.

Mobile-only: `default_channels` (the phone seeds its starting set from it; the
launcher seeds from `parser_config.outbounds`).

---

## 5. Template-owned vs user-editable

The `"required": true` marker ([SPEC 056-R-N](../SPECS/056-R-C-DNS_SCHEMA_REDESIGN/SPEC.md) Phase C/E) is a template-only flag
that state never persists. It applies to:

| Where | Effect in the UI |
|-----|-------------|
| `parser_config.outbounds[].required` | Directions tab: Up/Down + Edit + Reset; Delete is not rendered. The first such Direction is the main one: the build switches an unusable Default direction to it. Without it a build with an unusable Default direction stops |
| `dns_options.servers[].required` | DNS tab: enabled + locked (the toggle is blocked); Edit/Delete are blocked; the entry is re-seeded if missing ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md)). Other template servers can be deleted unless a reference holds them |

**Shape (since [SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md)):** `required` is a top-level field directly on the
outbound entry, not nested inside a wrapper:

```jsonc
"parser_config": {
  "outbounds": [
    { "tag": "proxy-out", "type": "selector", "required": true, "auto": { … } },
    { "tag": "vpn ①", "type": "selector", "auto": { … } },
    { "tag": "vpn ②", "type": "selector", "auto": { … } }
  ]
}
```

**DEPRECATED:** the old `{ "wizard": { "required": 1 } }` form is still parsed by
a legacy fallback in `td.RequiredOutboundTags()`, purely for backwards
compatibility with older template forks. New templates must use the top-level
`required: true`.

Read live on every UI render through helpers:
- `wizardbusiness.DNSTagLocked(model, tag)` — for DNS
- `templateRequiredTags(model)` → used by the UI render path (`collectRowsForUI` /
  `collectRows` in `ui/configurator/outbounds_configurator/configurator.go`) for
  outbounds

If a template author drops `required:true` in a new template version, the effect
is immediate (state remembers no stale value).

---

## 6. Data flow

```
bin/wizard_template.json (pinned via RequiredTemplateRef)
         │
         ▼
LoadTemplateData(paths.Layout)
         │   ResolveTemplate → which file to read (§8); read JSON
         │   ApplyTemplateWithVars(runtime.GOOS) → effective Config
         │     params, then @vars (using the TemplateData.Vars defaults)
         │   LoadPresets → []Preset (filtered by platform)
         ▼
model.TemplateData (in-memory, immutable)
         │
         ├──► UI render (Library dialog, DNS tab, Settings tab, Directions tab)
         │
         ├──► build pipeline:
         │     ResolveDNS(state, template, vars)
         │     ResolveRouteTagged(state, template, …)
         │     MergeOutboundUpdatesInPlace(parserCfg, template)
         │
         └──► presenter:
                preset toggle → SyncPresetDirections(model) → build.SyncPresetGroups
                Save → SyncDNSOptionsWithActivePresets(rules, &state.DNS, presets)
                     + SyncOutboundsWithTemplate(rules, &state.Directions, presets, template tags)
```

TemplateData is immutable after load. Every build reads the file again, so an edit
of the template takes effect with the next build; a Configurator window that is
already open keeps the template it was opened with.

**[SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md) — the template body as a live source.** Entries in
`state.directions[]` are stored as **thin refs**
(`{tag, ref: "#TEMPLATE#", updates: [...]}`) with no body. On every render/build
the body is resolved from `template.parser_config.outbounds[tag]` through
`MergeOutboundUpdates` / `MergeOutboundUpdatesInPlace`. The effect for a template
author: an edit to `parser_config.outbounds[].options` / `addOutbounds` /
`comment` in a new build reaches users automatically (no manual Reset on every
referenced entry). User edits are stored as a field-level diff in
`updates[].patch` with `ref="#USER#"`. See [SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md) and
[DATA_FLOW.md](DATA_FLOW.md) for the resolver pipeline in detail.

---

## 7. `vars` mechanism

**Declaration** (template) — the form of the stock `bin/wizard_template.json`:

```jsonc
"sections": [
  {
    "id": "tun",
    "name": "TUN",
    "description": "Virtual network interface",
    "vars": [
      {
        "name": "tun", "type": "bool", "wizard_ui": "edit",
        "platforms": ["windows", "linux", "darwin"],
        "title": "Enable TUN", "tooltip": "…",
        "default_value": {"windows": "true", "linux": "true", "darwin": "true", "default": "false"}
      },
      {
        "name": "tun_address", "type": "text", "wizard_ui": "edit",
        "title": "TUN interface address", "tooltip": "…",
        "default_value": "172.16.0.1/30",
        "#enable": ["@tun"]
      }
    ]
  }
]
```

**Preset-local vars** take the default from `default_value` as well; `default` is
read as its alias.

**Override** (state.json):
```jsonc
"vars": [
  { "name": "tun", "value": "false" }
]
```

**Substitution** (build): the `"@tun"` literals in `config` / `params` / preset
fragments are replaced with the effective value (the state override OR the
template default). The **`#enable`** conditions on params/presets/vars are
evaluated against the same varsMap (§9.2.1). The old spelling `if`/`if_or` is read
too (§9.6).

**Scope**:
- Global template vars are visible in the top-level `config` / `params` and in the
  bodies of presets (`presetSubstitutionScope`).
- Preset-local vars (`preset.vars[]`) are visible only inside their own preset
  (rules/dns_rules/dns_servers/rule_set).

**Reserved names:** the `vars[].name` **`runtime`** is reserved (the namespace of
the `@runtime.*` runtime globals — §9.5; the
names `platform` / `arch` are free again).

**Special: DNS scalars.** `dns_strategy`, `dns_final`, `dns_default_domain_resolver`
are declared as hidden `dns_*` vars. The UI DNS tab writes into
`model.SettingsVars`, `SyncDNSModelToSettingsVars` copies them into `state.vars[]`
before Save, and the build substitutes the `@dns_*` literals in `config.dns`.
`route.default_domain_resolver` is the core's object form
`{"server": "@dns_default_domain_resolver", "disable_optimistic_cache": "@dns_resolver_no_stale"}`
([SPEC 166](../SPECS/166-F-C-TEMPLATE_NODE_LOOPS/SPEC.md) wave 3, TEMPLATE_LANG §6.9): the bool `dns_resolver_no_stale` (DNS tab
checkbox under the resolver) substitutes as a JSON `true`/`false`; the build
replaces only `server` when the DNS tab picks another resolver, the other fields
stay.

**Special: `route_final`.** The «Default direction» list on the Rules tab →
`model.SelectedFinalOutbound` → `SettingsVars["route_final"]` →
`state.vars[]`. The template carries `"final": "@route_final"` in `config.route`.
The build replaces an unusable target: [WIZARD_STATE.md](WIZARD_STATE.md), §3.7.

Implementation: `core/template/vars_resolve.go` + `core/template/substitute.go`.

---

## 8. Pinned templates

The template is a separate file; it is not embedded into the binary. An installer
may put it into `AppDir/bin`, a download puts it into `DataDir/bin`. Which of the
two is read is decided by `ResolveTemplate` (`core/template/resolve.go`): the one
in `AppDir` wins when it was shipped for exactly this launcher version and the
downloaded one is older; otherwise the one in `DataDir`; without it — the one in
`AppDir`. The path in use is shown in Settings → Storage → Template.

Every release build pins one specific commit of the template:

| Source | When it is used | Where |
|--------|---------------------|-------|
| **CI injection** | Release builds: GitHub Actions substitutes the merge commit's SHA via `-ldflags '-X singbox-launcher/internal/constants.RequiredTemplateRef=<sha>'` | `.github/workflows/ci.yml`, `build/build_*.sh`, `build/build_windows.bat` |
| **Source default** | Dev builds (`go build` without ldflags) | The `RequiredTemplateRef` variable in `internal/constants/constants.go`; the template itself comes from the build's own branch |

**The bump procedure** (on every release):
1. Merge `develop` → `main` (this creates a merge commit with the updated `bin/wizard_template.json`)
2. Tag merge commit (`vX.Y.Z`)
3. On `develop`, update the `RequiredTemplateRef` source default to the merge commit's SHA

**Lifecycle at launch**:
```
launcher start
     │
     ▼
StartTemplateRefresh → RefreshTemplateIfStale   (background, 15 s)
     │   compare Settings.LastTemplateLauncherVersion vs constants.AppVersion
     │   (dev AppVersion skip: v-local-test / unnamed-dev / *-dirty)
     │   stale → download from raw.githubusercontent.com at the pinned ref,
     │           parse, rename over bin/wizard_template.json
     │           + MarkTemplateInstalled → last_template_launcher_version = AppVersion
     │   download failed → the installed template stays, marker not stamped (retry next launch)
     │   no template and no state.json → nothing to refresh (the UI shows "Download Template")
     │   state.json exists → ConfigStale: the first start rebuilds config.json
     ▼
RebuildConfigIfDirty (every config.json write, incl. the pre-start hook)
     │   waits for the refresh; a still-missing template is downloaded here
     ▼
LoadTemplateData
```

A failed pre-start rebuild abandons the start with an error dialog instead of
running the previous `config.json` (`rebuildConfigBeforeStart`, both engines).

Implementation: `core/template_migration.go::RefreshTemplateIfStale` /
`StartTemplateRefresh` + `core/rebuild.go::loadTemplateForBuild` +
`core/template/download.go::DownloadTemplate` +
`internal/locale/settings.go::LastTemplateLauncherVersion` /
`MarkTemplateInstalled` + `core/template/loader.go::LoadTemplateData`.

Breaking template format changes ([SPEC 067](../SPECS/067-F-C-TEMPLATE_EXPRESSIONS/SPEC.md)'s `#if` + `@`-only outer `if[]`, for
instance) ride the same mechanism: after an `AppVersion` bump the new template
replaces the old one before the first core start.

---

## 9. `#if` construct ([SPEC 067](../SPECS/067-F-C-TEMPLATE_EXPRESSIONS/SPEC.md))

Template expressions v1 — declarative conditional field inclusion right inside the
template, with no post-substitution Go hooks. Implemented in
`core/template/substitute_canon.go` (the single canonical walker, entry point `SubstituteVarsInJSONCanonWarnings`, [SPEC 143](../SPECS/143-F-C-TEMPLATE_CANON_WALKER/SPEC.md)) and
`core/template/template_validate.go::validateIfConstruct` (load-time
validation). It covers cases of the form "one field inside an already-emitted
object depends on a bool var / the runtime platform".

> **Mobile parity ([SPEC 103](../SPECS/103-F-C-LX_SHARED_CONTRACT/SPEC.md)):** `#if` is implemented on both sides — the
> launcher (`core/template/substitute.go`) and LxBox
> (`app/lib/services/builder/if_engine.dart`) — and the normative description of
> the shared language lives in `contract/docs/TEMPLATE_LANG.md`. Where this
> reference and the contract disagree, the contract wins. Other `#*` constructs
> (e.g. a potential `#include`) remain desktop-only until they land in LxBox as
> well; node loops (`for_each_node` / `for_each_node_do`, §4.5.1) are part of
> the shared contract.

**Named conditions.** A condition key may carry any suffix: `"#if"`, `"#if1"`,
`"#if 2"`, `"#if tun-only"` are all equivalent. This exists because JSON keeps
only the last of two identical keys — a second plain `"#if"` on the same object
would silently overwrite the first — so a suffix is what lets one object carry
several independent conditions, and it doubles as a readable label. Several
`#if…` keys on one object are applied in sorted key order (identical in both
engines). An array element (§9.3) and a scalar `#if` still need exactly one such
key — with any suffix.

### 9.1 Naming discipline — `#` vs `@` vs data

**The rule in one sentence ([SPEC 107](../SPECS/107-F-C-ENABLE_REACTIVE_CONDITIONS/SPEC.md), D-073):**

> `#` marks an engine keyword. `@` marks a variable reference. Everything else is data.

| Prefix | What it is | Examples |
|--------|-----------|----------|
| `#` | engine keyword: constructs, condition operators, branches | `#if`, `#enable`, `#and`, `#or`, `#not`, `#value`, `#else`, `#in`, `#notIn`, `#matches`, `#notEmpty`, `#isEmpty`, `#on_change`, `#set` |
| `@` | reference to a `vars[]` entry or a runtime global | `@tun`, `@tun_mtu`, `@runtime.platform` |
| no prefix | data — sing-box fields and values | `outbound`, `rule_set`, `server`, `options[].value` |

The first character of a key is self-describing: the parser needs no context,
and the template author needs not remember which construct they are inside.

**Legacy spellings are read indefinitely.** Before [SPEC 107](../SPECS/107-F-C-ENABLE_REACTIVE_CONDITIONS/SPEC.md) the rule held only
half the time: `#not`/`#in`/`#matches` were marked, while `and`/`or`/`value`/
`else`/`on_change`/`set` were not — although the same engine interprets them.
Unmarked forms stay valid, existing templates keep working, and a mixed
spelling (canonical outside, legacy inside) is valid too.

Forward compatibility: an unknown key starting with `#` is logged and dropped
(graceful degradation), so new constructs can be added without breaking older
launchers. A side benefit of the marked canon: a typo such as `#adn` is now
caught by that same mechanism.

### 9.2 Shape

The body of `#if…` is read **by its JSON type** ([SPEC 169](../SPECS/169-F-C-TEMPLATE_IF_SHORT_FORM/SPEC.md), contract 1.1.125,
D-133):

| Body | Form | Status |
|---|---|---|
| array `[cond, V]` / `[cond, V, E]` | short ternary | **canonical** |
| object with `#value` (legacy `value`) | long `{"#and"\|"#or": […], "#value": V, "#else": E}` | read indefinitely |
| anything else (string, number, bool, null, object without `#value`) | — | load error; tolerant runtime: no branch + warning |

**Short form (canonical)** — the stock template is written this way:

```jsonc
"#if": [<cond>, <V>]          // if cond then V
"#if": [<cond>, <V>, <E>]     // if cond then V else E
```

* Reading is positional: element 0 is the condition, 1 the value, 2 the else.
  `["@a", "@b"]` means "if `a`, then the string `"@b"`" (substituted), not
  "`a` and `b`".
* `cond` is a condition **without a wrapper** — the same grammar as `#filter`
  and the body of `#enable`: `"@flag"`, `{"@x": "#notEmpty"}`, `{"#not": …}`,
  `{"#and": [...]}`, `{"#or": [...]}`, nested to any depth. A single predicate
  is **not** wrapped into `#and`.
* `cond` is never an array: the list shorthand `["@a", "@b"]` allowed in
  `#enable` is a load error here (`[["@a", "@b"], V]`) — otherwise the
  condition could not be told apart from the value. Several predicates go
  into `{"#and": [...]}` / `{"#or": [...]}`.
* 2 or 3 elements; `null` as V or E is a load error.

```jsonc
"#if": ["@ipv6_enabled", {"strategy": "prefer_ipv4"}, {"strategy": "ipv4_only"}]
"#if": [{"#or": ["@tun", {"#and": [{"@runtime.platform": "windows"}, "@enable_proxy_in"]}]}, { "...": "..." }]
```

**Long form (read indefinitely):**

```jsonc
"#if": {
  "#or":    [<cond>, <cond>, ...],   // mutually exclusive with "#and"
  "#and":   [<cond>, <cond>, ...],   // mutually exclusive with "#or"
  "#value": <any JSON>,               // required, then-branch
  "#else":  <any JSON>                // optional, else-branch
}
```

* Exactly one of `#and` / `#or` with a non-empty list. Neither or both → load
  error. `#value` is required; `null` in `#value`/`#else` is a load error.
* The same keys spelled without `#` (`and`, `or`, `value`, `else`) are
  supported indefinitely.

Both forms: an element of `#and`/`#or` is a predicate **or a nested cond-obj**,
depth unlimited; `#not` negates any condition, including `#and`/`#or`. Forms
may be mixed (a short `#if` inside a long branch and vice versa); the
semantics are identical and the shared corpus checks it with paired cases.
An invalid shape evaluates to **no branch** plus a warning at runtime
(fail-closed): a typo in a condition must never silently enable a node.
`#enable` (§9.2.1) stays the only gate form: a flat `{"#if": cond, …}` gate was
rejected (D-133); a conditional preset fragment is written as an array
element `{"#if": [cond, fragment]}`.

### 9.2.1 `#enable` — node existence gate

A flat key among the node's own fields: it substitutes nothing and instead
decides whether the node exists at all.

```jsonc
{
  "tag": "geoip-ru",
  "type": "remote",
  "#enable": ["@geoip_enabled"],
  "url": "https://example.com/geoip-ru.srs"
}
```

* The value is any condition (§9.2), including the list shorthand:
  `["@a", "@b"]` ≡ `{"#and": ["@a", "@b"]}`.
* false → the node drops out: the key disappears from its object, the element
  from its array. Its contents are **not evaluated at all**.
* Evaluated **first**, before any `#if` on the same node.
* Carriers: objects in the `config` tree, preset fragments (`rule_set[]`,
  `rules[]`, `dns_servers[]`, `dns_rule(s)`, `outbounds[]`), variable
  declarations (greys out the Settings row), `params[]` (block not applied).
* Legacy equivalents: `if` (≡ `#and` list), `if_or` (≡ `#or` list), and in
  LxBox `enabled: "@var"` — all read indefinitely.

Difference from `#if`: `#if` substitutes one of the `#value`/`#else` branches;
`#enable` is a boolean gate with no branches.

### 9.3 The two placement modes

**Map-spread mode** — `#if` as a key inside an object:

```jsonc
{
  "type": "mixed", "tag": "proxy-in",
  "listen": "@proxy_in_listen",
  "listen_port": "@proxy_in_listen_port",
  "set_system_proxy": "@proxy_in_set_system_proxy",
  "#if": ["@proxy_in_auth_enabled", {
    "users": [{
      "username": "@proxy_in_username",
      "password": "@proxy_in_password"
    }]
  }]
}
```

* condition true → the value branch must be an object; its fields are merged
  into the parent object (on a collision the branch wins). The `#if` key is
  removed.
* condition false: with an else branch, its fields are merged; without one the
  key is simply removed (the parent is unchanged).

**Array-element mode** — `#if` as the sole key of an object that is an array
element:

```jsonc
"options": [
  "always",
  {"#if": ["@dark_mode", "extra-dark", "extra-light"]},
  "regular"
]
```

* condition true → the element is replaced with the value branch (of any type).
* condition false: with an else branch it is replaced with it; without one the
  element is **removed** from the array (length −1).
* a branch that is an array is spliced into the parent array one level deep
  (`[[…]]` keeps a nested array).

Detection rule: an element is an `#if` wrapper when it is an object with EXACTLY
one key, `#if…` — its body may be an array (short form) or an object (long
form). Otherwise it is an ordinary element (possibly containing a spread-mode
`#if` inside). The long form reads the same in both modes:
`{"#if": {"and": ["@dark_mode"], "value": "extra-dark", "else": "extra-light"}}`.

### 9.4 Expression language — predicates

Every element of `and` / `or` is a predicate. Eight forms:

| Form | Semantics |
|---|---|
| `"@var"` | A bool template var → `scalar == "true"` (bool vars only; **not** `@runtime.platform` / `@runtime.arch`) |
| `{"@var": "literal"}` | Equality: `trim(scalar) == "literal"` (the literal must **not** start with `#`) |
| `{"@var": "#notEmpty"}` | text → `len(trim(scalar)) > 0`; text_list → `len(list) > 0`; bool → `scalar == "true"` |
| `{"@var": "#isEmpty"}` | The inverse of `#notEmpty` |
| `{"@var": {"#in":      ["a","b","c"]}}` | `trim(scalar)` is present in the list (`["..."]` or `@text_list_var`) |
| `{"@var": {"#notIn":   ["a","b","c"]}}` | `trim(scalar)` is absent from the list |
| `{"@var": {"#matches": "^[a-z]+$"}}` | `trim(scalar)` matches the Go regexp |
| `{"#not": <predicate>}` | Unary negation (a recursive inner predicate) |

Substitution inside predicate arguments: the literal in an equality, the elements
of `#in` / `#notIn`, and the regex pattern in `#matches` may contain `@var` — the
walker substitutes them **before** evaluating the predicate. EXCEPTION: a bare
`"@var"` in a predicate list and the `"@var"` key of a single-key object are not
substituted (that would lose the var reference).

Example:

```jsonc
"and": [
  "@flag_a",                                       // bool true
  {"#not": "@flag_b"},                             // bool false
  {"@runtime.platform": {"#in": ["darwin", "linux"]}},     // runtime GOOS
  {"@runtime.arch": "amd64"},                              // runtime GOARCH
  {"@protocol": {"#in": ["vless", "trojan"]}},
  {"#not": {"@hostname": {"#matches": "^test-"}}}
]
```

### 9.5 Runtime globals — namespace `@runtime.*`

The `@runtime.*` namespace describes the machine the config is built for: this one
or a remote one. Its fields work in conditions and as values in `config`:

| Global | For this machine | Values |
|---|---|---|
| `@runtime.platform` | `runtime.GOOS` | `"darwin"`, `"windows"`, `"linux"` |
| `@runtime.arch` | `runtime.GOARCH` | `"amd64"`, `"arm64"`, `"386"` |
| `@runtime.target` | whose config it is | `"local"`, `"remote"` |

The semantics are the same predicate forms as for a text var (equality, `#in`,
`#notIn`, `#matches`, `#notEmpty` / `#isEmpty`). Bare `"@runtime.platform"` /
`"@runtime.arch"` in a predicate list (the bool form) → a validation error: they are not bools.

Case-sensitive lower case (like `runtime.GOOS` / `runtime.GOARCH`).
**Reserved:** `vars[].name == "runtime"` → a loader error (it collides with the
`@runtime.*` namespace; `platform` / `arch` are free again as var names). **The outer
`if` / `if_or`** runtime globals
**do not accept them** — only bool template vars there; platform gating at the
param level still goes through `params[].platforms[]`.

The Win7 build (`windows/386`): `{"@runtime.platform": "windows"}` +
`{"@runtime.arch": "386"}` in one `and` is the equivalent of "win7 binary only".

### 9.6 The old gate form: `if` / `if_or`

The canonical gate is `#enable` (§9.2.1); the stock template uses only it. `if`
(all are true) and `if_or` (at least one is true) are read in old templates.

`params[].if` / `params[].if_or`, `vars[].if` / `vars[].if_or`,
`presets[].if` / `presets[].if_or` accept **only** `@`-prefixed var refs. A bare
`"tun"` → a loader error at template load:

```
template: params[N].if has bare var-ref "tun" in if[]; use canonical "@tun" form
```

The var must exist in `vars[]` and have `type: "bool"`. The runtime globals
(`@runtime.platform` / `@runtime.arch`) are **forbidden** in the outer `if[]` — they
belong in `#if`
predicates.

### 9.7 A real example — the TUN inbound without duplication

Before (two `params[].name="inbounds"` entries differing **only** in whether
`interface_name` is present):

```jsonc
{ "name": "inbounds", "platforms": ["windows", "linux"], "#enable": ["@tun"],
  "value": [{ "type": "tun", "tag": "tun-in", "interface_name": "singbox-tun0",
              "address": ["@tun_address"], "mtu": "@tun_mtu",
              "auto_route": true, "strict_route": "@strict_route",
              "stack": "@tun_stack" }] },
{ "name": "inbounds", "platforms": ["darwin"], "#enable": ["@tun"],
  "value": [{ "type": "tun", "tag": "tun-in",
              "address": ["@tun_address"], "mtu": "@tun_mtu",
              "auto_route": true, "strict_route": "@strict_route",
              "stack": "@tun_stack" }] }
```

After (a single entry, with the platform-conditional field encapsulated in a map-spread
`#if`):

```jsonc
{
  "name": "inbounds",
  "#enable": ["@tun"],
  "value": [{
    "type": "tun", "tag": "tun-in", "auto_route": true,
    "address": ["@tun_address"],
    "mtu": "@tun_mtu",
    "strict_route": "@strict_route",
    "stack": "@tun_stack",
    "#if": [{"@runtime.platform": {"#in": ["windows", "linux"]}}, {
      "interface_name": "singbox-tun0"
    }]
  }]
}
```

**route.rules** with a dynamic `inbound[]` (an array-element `#if` with scalar values):

```jsonc
{
  "name": "route.rules",
  "#enable": {"#or": ["@tun", "@enable_proxy_in"]},
  "mode": "prepend",
  "value": [
    {"inbound": [{"#if": ["@tun", "tun-in"]}, {"#if": ["@enable_proxy_in", "proxy-in"]}], "action": "sniff"}
  ]
}
```

Details and edge cases — [SPEC 067](../SPECS/067-F-C-TEMPLATE_EXPRESSIONS/SPEC.md).

---

### 9.8 `default_value` supports `#if`

`vars[].default_value` may be an `#if` expression — the default is computed at
runtime. It generalizes the per-platform keys
(`win7` / `<goos>` / `default`): conditions (`and`/`or`, `#in`, `#matches`, …)
instead of named keys.

The condition may use `@runtime.*` and the variables declared **above** this one:
defaults are resolved in declaration order. A reference to a variable below or to
an unknown name is a loader error.

Two forms:

```jsonc
// top-level: the whole default_value is an #if (short form; the long form reads the same)
"default_value": {"#if": [{"#and": [{"@runtime.platform": "windows"}, {"@runtime.arch": "386"}]}, "gvisor", "system"]}

// per-platform: a platform key's value is an #if tree (mixable with plain strings)
"default_value": {"default": {"#if": [{"@runtime.target": "remote"}, "lxd-tun0", "singbox-tun0"]}}
```

The chosen branch is resolved recursively down to a scalar (string / number /
bool → string); a false condition without an `else` yields an empty default.
Implementation — `VarDefaultValue.ForTargetIn` (`core/template/vars_default.go`);
validation — `validateDefaultValueIf` (`core/template/template_validate.go`).

---

## 10. Where the implementation lives

| File | What |
|------|-----|
| `core/template/loader.go` | `LoadTemplateData` (entry point) + `TemplateData` struct |
| `core/template/preset_loader.go` | `LoadPresets` + validation |
| `core/template/preset_types.go` | Preset / PresetVar / PresetRuleSet / PresetDNSServer / PresetOutbound types |
| `core/template/preset_lite.go` | `PresetLiteMap` — presets as `state.PresetLite` (the interface lives in `core/state/sync_dns.go`, so that `state` does not import `template`) |
| `core/template/resolve.go` | `ResolveTemplate` — which file to read |
| `core/template/target.go` | `TargetSpec` — the machine the config is built for, `@runtime.*` |
| `core/template/var_sections.go` | Reading `sections[]` and the flat `vars[]` |
| `core/template/node_loop.go` | `for_each_node` / `for_each_node_do` (§4.5.1) |
| `core/template/cond_deps.go` | Which variables a condition depends on |
| `core/template/vars_resolve.go` | varsMap build + gate evaluation |
| `core/template/substitute_canon.go` | The walker: `@var` substitution, `#if`, `#enable`, warnings ([SPEC 143](../SPECS/143-F-C-TEMPLATE_CANON_WALKER/SPEC.md)) |
| `core/template/substitute.go` | Predicate engine, `@runtime.*` ([SPEC 067](../SPECS/067-F-C-TEMPLATE_EXPRESSIONS/SPEC.md)) |
| `core/template/template_validate.go` | template-side validation (uniqueness, refs resolvable, `#if` construct + outer `@`-only refs — [SPEC 067](../SPECS/067-F-C-TEMPLATE_EXPRESSIONS/SPEC.md)) |
| `internal/constants/constants.go` | `RequiredTemplateRef` + `WizardTemplateFileName` |
| `core/template_migration.go` | `RefreshTemplateIfStale` / `StartTemplateRefresh` (stale template refresh before the first core start) |
| `core/build/preset_expand.go` | preset expand at build time (substitute + tag prefix + filter) |

See also: [WIZARD_STATE.md](WIZARD_STATE.md) — how state interacts with the
template, the `state.json` v10 format, the Sync* lifecycle.
[DATA_FLOW.md](DATA_FLOW.md) — extended load/save/build/toggle diagrams.
[WIZARD_TEMPLATE.md](WIZARD_TEMPLATE.md) — a tutorial for preset and template-var
authors.
