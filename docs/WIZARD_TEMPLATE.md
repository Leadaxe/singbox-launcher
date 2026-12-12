# `wizard_template.json` syntax

**🌐 Language**: English | [Русский](WIZARD_TEMPLATE.ru.md)

Reference for the wizard template format. A template is a single JSON file describing
how the final sing-box `config.json` is assembled from the subscription and the user's
choices.

- **Location:** `<binary_dir>/bin/wizard_template.json`. For a macOS `.app` —
  `Contents/MacOS/bin/wizard_template.json` inside the bundle (not the file from the repo).
- **Engine internals** (walker, build pipeline, stock-JSON format):
  [`TEMPLATE_REFERENCE.md`](TEMPLATE_REFERENCE.md). This file covers only the syntax for the template author.

---

## 1. Top-level structure

```json
{
  "parser_config": { ... },
  "config":        { ... },
  "dns_options":   { ... },
  "sections": [ ... ],
  "params":   [ ... ],
  "presets":  [ ... ]
}
```

| Key | Type | Purpose |
|---|---|---|
| `parser_config` | object | Subscription parser settings + static outbound groups (selector/urltest). Subscription nodes are injected here. |
| `config` | object | Base sing-box config skeleton (`route`, `experimental`, `inbounds`, …) into which `@var` are substituted and `params` are applied. |
| `dns_options` | object | DNS tab: `servers[]` — the template server catalog, seeded into the state list once ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md)); `rules[]` — default rules. |
| `sections` | array | Sections of typed template variables (§3.5) → headed groups of **Settings** rows; the variables are the sources for `@`-placeholders. |
| `vars` | array | The same variables as a flat list, without sections — the form of templates shipped before [SPEC 183](../SPECS/183-F-C-TEMPLATE_VAR_SECTIONS/SPEC.md); still read. A template carries one of the two, both together is a load error. |
| `params` | array | Patches to `config` by dot-path with conditions (`if`) and a merge mode. |
| `presets` | array | Presets for the **Rules** tab (rules, rule_set, DNS, outbounds). |

> Deprecated: the `selectable_rules` key was removed ([SPEC 053](../SPECS/053-F-N-PRESET_BUNDLES/SPEC.md)) — rules go only through `presets[]`.

---

## 2. `@var` placeholders

In `config`, `params[].value`, and preset bodies, a string of the form `"@name"` is
replaced with the value of variable `name` from `vars[]` (or a preset var in the preset's scope).

- **Scalar:** `"mtu": "@tun_mtu"` → the value (for an int var — as a number, not a string).
- **List element:** `["@dns_list", ...]` where `dns_list` is `text_list` → its strings are
  spliced into the parent array. A single-element array `["@name"]` is **not** collapsed into a
  scalar ([SPEC 143](../SPECS/143-F-C-TEMPLATE_CANON_WALKER/SPEC.md)): the author's brackets stay, only the declared `type` decides what replaces
  the reference — `["@tun_address"]` with a `text` var gives `["172.16.0.1/30"]`.
- **Result type** is determined only by the declared var `type`: `bool` → `true/false`,
  `text_list` → array, `int` → number (clamped to [0, 65535]; a non-number stays a string and
  the build report shows a warning), the rest → string. There is no hard-coded list of numeric
  var names: a port or MTU declared as `text` is substituted as a string.
- `"@runtime.platform"` / `"@runtime.arch"` / `"@runtime.target"` are allowed as values in
  `config` ([SPEC 143](../SPECS/143-F-C-TEMPLATE_CANON_WALKER/SPEC.md)); an unknown `@runtime.*` field is a load error.
- The name after `@` contains no spaces; an unknown `@var` in `config` → load error.

`@var` as an object **key** is used only in `#if` predicates (§4); in ordinary JSON keys
are not substituted.

---

## 3. `vars[]` — variables

Variables are declared in `sections[].vars[]` (§3.5) or, in older templates, in the flat
root `vars[]`. Each element describes one variable (a row on the **Settings** tab).

| Field | Type | Description |
|---|---|---|
| `name` | string | Identifier (`[A-Za-z_][A-Za-z0-9_]*`). The name `runtime` is reserved. |
| `type` | string | `text` \| `bool` \| `int` \| `enum` \| `text_list` \| `secret`. |
| `default_value` | see §3.2 | Default value (when absent from state). |
| `default_node` | string | Alternative: dot-path inside the template to take the default from. |
| `options` | array | Allowed values, `["a","b"]` or `[{"title","value"}]`; any type except `bool` (load error). The object form does not change the type. |
| `options_open` | bool | `true` — a value outside `options` may be typed in (combo box). Without `options` it is ignored. |
| `wizard_ui` | string | `edit` (default) \| `view` (read-only) \| `hidden` \| `fix` (edited elsewhere in the UI). |
| `platforms` | array | OSes where the variable is active (empty = all). |
| `title` | string | Row label (empty → `name`). |
| `tooltip` | string | Hover hint. |
| `if` / `if_or` | array | Row-activity condition — `@bool_var` (§3.3). |

### 3.1 Types

| Type | Widget | Substitution |
|---|---|---|
| `text` | input field | string |
| `int` | input field checked as a number | number, clamped to [0, 65535]; a non-number stays a string |
| `bool` | checkbox | `true` / `false` |
| `enum` | = `text` with closed `options` (read forever; new templates should write `text` + `options`) | `value` of the selected option |
| `text_list` | multiline field | array of strings (by line) |
| `secret` | masked field (dots) + eye + regenerate button; always pre-filled with a random value | string |

`options` are orthogonal to `type` ([SPEC 143](../SPECS/143-F-C-TEMPLATE_CANON_WALKER/SPEC.md)): `type` says what goes into JSON, `options` —
which values are allowed. With `options` the row is a dropdown (the object form shows `title`,
stores `value`); with `options_open: true` it is a combo box with free input. `int` is checked as
a number in both the plain field and the combo box.

### 3.2 `default_value` — three forms

```json
"default_value": "system"                              // 1. scalar (string/number/bool)
"default_value": {"win7": "gvisor", "default": "system"}  // 2. by platform
"default_value": {"#if": { ... }}                      // 3. #if expression
```

**By platform** — key lookup order: `win7` (only `windows`/`386`) → `<goos>`
(`windows`/`linux`/`darwin`) → `default`.

**`#if`** (§4) is evaluated at runtime; inside it `@runtime.*` globals and variables
declared **above** this one are allowed ([SPEC 097](../SPECS/097-F-C-REMOTE_CONFIG_TARGET/SPEC.md)). Defaults are resolved in one pass in
declaration order — sections in order, variables in order inside a section — so a
reference to a variable declared below, or to an unknown name, is a load error. It may
also appear in a platform key: `{"default": {"#if": {...}}}`.

### 3.3 `if` / `if_or` (outer condition)

```json
{"name": "tun_address", "type": "text", "if": ["@tun"]}
```

- Each element is **`@bool_var_name`** (the `@` prefix is required; bare `"tun"` → load error).
- `if` — active if **all** listed are `true`; `if_or` — if **at least one** is. Mutually exclusive.
- On the **Settings** tab the row stays visible, but the **fields are disabled** until the condition is met.
- Runtime globals (`@runtime.*`) in an outer `if`/`if_or` are **forbidden** — only in `#if`.

### 3.4 Separator

```json
{"separator": true}
```
A horizontal line between Settings rows. No `name`/`type`/`default_value`/etc.
(only `platforms` and `wizard_ui: "hidden"` are allowed). Only in the flat root `vars[]`;
inside a section it is a load error — the section itself is the group.

### 3.5 `sections[]` — sections

```json
"sections": [
  {
    "id": "sniff-guard",
    "name": "Sniff guard",
    "description": "Keeps a relay or router … from redirecting the connection.",
    "vars": [ { "name": "sniff_guard_tls", ... } ]
  }
]
```

| Field | Type | Description |
|---|---|---|
| `id` | string | Required. Stable identifier, kebab-case (`[a-z0-9]+(-[a-z0-9]+)*`), unique in the template. |
| `name` | string | Required. Section heading on the **Settings** tab. |
| `description` | string | Text under the heading. |
| `chapter` | string | Owner screen of the section in LxBox (default `core`); the launcher reads and ignores it. |
| `vars` | array | Required. Variable declarations (§3). |

- The heading is drawn above the first visible row of the section; a section with no
  visible row for the current target and platform is not drawn at all.
- Section texts come from the template and are not translated, like variable titles.
- Declaration order is sections in order, variables in order inside a section; variable
  names are unique across the whole template.
- The container is shared with LxBox (contract `TEMPLATE_LANG.md` §2.3); which sections
  exist and what they hold is each side's own. A section with the same meaning carries
  the same `id` on both sides: `general`, `network`, `tun`, `dns`, `auto-proxy`,
  `dpi-bypass`, `sniff-guard`, `quic`.

---

## 4. `#if` — conditional fields

A control construct: includes/excludes fields or elements by condition. The `#if` key
**does not appear** in the output JSON.

### 4.1 Form

Two forms, told apart by the JSON type of the `#if` body (contract 1.1.125):

```json
"#if": [ <cond>, <value> ]            // short form — the canon
"#if": [ <cond>, <value>, <else> ]

"#if": {                              // long form — read indefinitely
  "#and":   [ <predicate>, ... ],     // OR "#or" — exactly one of them
  "#value": <any JSON>,               // substituted when the condition is true
  "#else":  <any JSON>                // optional — when false
}
```

- Short form: positional — element 0 is the condition, 1 the value, 2 the
  else. `cond` is a bare condition (`"@flag"`, `{"@x": "#notEmpty"}`,
  `{"#not": …}`, `{"#and": [...]}`, `{"#or": [...]}`); a list `["@a", "@b"]`
  in the condition position is a load error. 2 or 3 elements; `null` branches
  are an error.
- Long form: exactly one of `#and` / `#or` (both or neither → error). `#value`
  is required. The keys without `#` (`and`, `or`, `value`, `else`) are legacy
  spellings, read indefinitely.
- `and` — all predicates `true`; `or` — at least one. Anything else as the
  body (a string, a number, an object without `#value`) is a load error.

### 4.2 Two placement modes

**Map-spread** — `#if` as a key inside an object; when true the branch fields are **merged into the parent**:
```json
{"type": "tun", "tag": "tun-in",
 "#if": [{"@runtime.platform": {"#in": ["windows", "linux"]}}, {
   "interface_name": "singbox-tun0"
 }]}
```

**Array-element** — a lone `{"#if": …}` as an array element; the element is
**replaced** by the branch or **dropped** (if false and there is no else):
```json
"inbound": [
  {"#if": ["@tun",             "tun-in"]},
  {"#if": ["@enable_proxy_in", "proxy-in"]}
]
```

A preset fragment as a whole (`rules[]`, `rule_set[]`, `dns_servers[]`) is the
same array-element case: `{"#if": ["@geoip_enabled", {"tag": "geoip-ru", …}]}`.
`#enable` stays the gate for variable declarations and `params[]`.

### 4.3 Predicates (elements of `and` / `or`)

| Form | Semantics |
|---|---|
| `"@var"` | bool var is true (`scalar == "true"`) |
| `{"@var": "literal"}` | equality: `trim(scalar) == "literal"` |
| `{"@var": "#notEmpty"}` | non-empty (text: length > 0; text_list: has elements; bool: true) |
| `{"@var": "#isEmpty"}` | inverse of `#notEmpty` |
| `{"@var": {"#in": ["a","b"]}}` | `scalar` is in the list (the list may be `"@text_list_var"`) |
| `{"@var": {"#notIn": ["a","b"]}}` | `scalar` is not in the list |
| `{"@var": {"#matches": "^re$"}}` | `scalar` matches a Go regexp |
| `{"#not": <predicate>}` | negation of any predicate (recursive) |

Arguments (literal, `#in` elements, `#matches` regex) may contain `@var` — substituted before evaluation.

### 4.4 Runtime globals — `@runtime.*`

Pseudo-variables available **only** in `#if` predicates (not declared in `vars`):

| Global | Source | Values |
|---|---|---|
| `@runtime.platform` | `runtime.GOOS` | `"darwin"`, `"windows"`, `"linux"` |
| `@runtime.arch` | `runtime.GOARCH` | `"amd64"`, `"arm64"`, `"386"` |

- Only text predicates (equality, `#in`, `#matches`, …); **bare** `"@runtime.platform"` in a list → error.
- Win7 = `windows`+`386`: `{"and": [{"@runtime.platform": "windows"}, {"@runtime.arch": "386"}]}`.
- The namespace is extensible; the name `runtime` in `vars[].name` is reserved.

### 4.5 Naming discipline

- `#` — control constructs and predicates (`#if`, `#in`, `#not`, `#notEmpty`, …); not emitted to the output.
- `@` — variable references (`@var`) and runtime globals (`@runtime.*`).
- bare — ordinary data keys and inner keys of an `#if` body (`and`/`or`/`value`/`else`).
- An unknown `#*` key → warn + drop (forward-compat for future constructs).

---

## 5. `params[]` — `config` patches

Apply `value` to a section of `config` by dot-path when the condition holds.

```json
{
  "name": "route.rules",
  "if_or": ["@tun", "@enable_proxy_in"],
  "mode": "prepend",
  "value": [ { ... } ]
}
```

| Field | Description |
|---|---|
| `name` | dot-path in `config` (`"inbounds"`, `"route.rules"`, `"dns.servers"`). |
| `value` | the value to apply (any JSON); supports `@var` and `#if`. |
| `mode` | `replace` (default) \| `prepend` \| `append` (for arrays). |
| `platforms` | OSes to apply on (empty = all). |
| `if` / `if_or` | condition on the **whole** entry — `@bool_var` (§3.3). |

Load order: check `platforms` → `if`/`if_or` → merge `value` by `mode`
→ substitute `@var` → walk `#if`.

---

## 6. `presets[]` — Rules-tab presets

Self-contained sets of rules/rule-sets/DNS/outbounds. A preset's variables have a
**local scope** (`@name` inside a preset resolves against its `vars[]`).

| Field | Type | Description |
|---|---|---|
| `id` | string | Stable slug (`[a-z0-9_-]+`), referenced by state. |
| `label` | string | UI name. |
| `description` | string | Description (tooltip / card). |
| `default_enabled` | bool | Recommendation: enabled on a fresh install? |
| `platforms` | array | OS availability (empty = all). |
| `vars` | array | Local variables (`PresetVar`, §6.1). |
| `rules` | array | Routing rules (array of objects; `@var`, `rule_set` references, their own `if`). |
| `rule_set` | array | rule_set definitions (`PresetRuleSet`, §6.2). |
| `dns_servers` | array | Bundled DNS servers (`PresetDNSServer`, §6.3). |
| `dns_rule` | object | The preset's DNS rule (its own `if`). |
| `outbounds` | array | Add/patch outbounds (`PresetOutbound`, §6.4). |

### 6.1 `PresetVar`

| Field | Description |
|---|---|
| `name` | local name; `@name` in preset bodies. |
| `type` | `outbound` \| `dns_server` \| `enum` \| `text` \| `number` \| `bool`. |
| `default` | required default (string; for bool — `"true"`/`"false"`). |
| `title` / `tooltip` | UI. |
| `options` | `enum` → `[{title,value}]`; `outbound`/`dns_server` → `["tag", …]` (whitelist). |
| `select` | for `dns_server`: `"local"` (only the preset's bundled) \| `"global"` (all available, default). |
| `if` / `if_or` | activity condition (`@bool_var`). |

> The `secret` / `text_list` types are **not** supported in preset vars (only top-level `vars`).

### 6.2 `PresetRuleSet`

```json
{"tag": "geoip-ru", "type": "remote", "format": "binary", "url": "https://…/geoip-ru.srs", "if": ["@geoip_enabled"]}
{"tag": "messengers", "type": "inline", "format": "domain_suffix", "rules": [ { ... } ]}
```
`tag` is local (at build → `<preset_id>:<tag>`). `type`: `inline` (with `rules`) or `remote` (with `url`). Own `if`/`if_or`.

### 6.3 `PresetDNSServer`

```json
{"tag": "yandex", "type": "https", "server": "dns.yandex", "detour": "@outbound", "if": ["@use_dns_override"]}
```
`type`: `udp`/`https`/`tls`/`h3`. Fields `server`, `server_port`, `path`, `tls`, `detour` (may be `@var`),
`description`. Reaches the config only if selected via a `@dns_server` var or referenced in `dns_rule.server`.

### 6.4 `PresetOutbound`

```json
{"mode": "add",    "tag": "auto", "type": "urltest", "options": { ... }, "if": ["@flag"]}
{"mode": "update", "tag": "proxy-out", "options": { ... }}
```
`mode`: `add` (new, requires `type`) \| `update` (patch an existing one by `tag`). Fields mirror a
sing-box outbound (`options`, `filters`, `addOutbounds`, `preferredDefault`, `comment`). Own `if`/`if_or`.

---

## 7. `parser_config` / `config` / `dns_options`

- **`parser_config`** — subscription parser settings (`reload`, …) + static outbound groups
  (`selector`/`urltest` via `addOutbounds`/`filters`). Subscription nodes are injected between markers.
- **`config`** — the sing-box skeleton: `route` (rules, rule_set, final, …), `experimental` (clash_api, cache),
  `inbounds`, `log`, etc. Accepts `@var`, is patched by `params`, is walked for `#if`.
- **`dns_options`** — `servers[]` (the catalog: seeded into the state list once, the user deletes template
  servers and returns them from the catalog — [SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md)) and `rules[]` (DNS-tab defaults). DNS scalars are set by
  `vars` with `wizard_ui: "fix"` (`dns_strategy` → `config.dns.strategy`, `dns_final` → `config.dns.final`,
  `dns_default_domain_resolver` → `config.route.default_domain_resolver.server`,
  `dns_resolver_no_stale` → `config.route.default_domain_resolver.disable_optimistic_cache`).

> More: subscription parser — [`ParserConfig.md`](ParserConfig.md); state storage
> (`vars`, `dns_options`, rules) — [`WIZARD_STATE.md`](WIZARD_STATE.md); engine and
> stock-JSON format — [`TEMPLATE_REFERENCE.md`](TEMPLATE_REFERENCE.md).

---

## 8. Formatting style (bundled template)

Layout rules for the **shipped** `bin/wizard_template.json`. Key order and line breaks
**do not affect** loading — this is about readability for maintainers and clean diffs.
Custom templates may ignore §8, but the syntax (§1–§7) is mandatory.

**Principle:** *compact* — literals and small metadata objects; *expanded* —
expressions (`@…`, `#if`, outer `if[]`) and long lists.

### 8.1 `vars[]` and `presets[].vars[]`

| Part | Layout |
|---|---|
| "Header" (`name`, `type`, `wizard_ui`, `title`, `tooltip`, `platforms`, `comment`, `select`, …) | line 1 |
| `default_value` / `default` (in expanded form) | its own line |
| `options[]` | multiline — each element on its own line |
| outer `if` / `if_or` | its own line, **at the end** of the object |
| `{"separator": true}` | one line |
| section — `id`, `name`, `description` | each on its own line, then `vars` |
| simple preset var (`outbound`, …) — whole thing (including `default`) | one line |

```jsonc
{"name": "tun_mtu", "type": "text", "wizard_ui": "edit",
  "title": "TUN MTU", "tooltip": "…",
  "default_value": "1492",
  "if": ["@tun"]
},
```

### 8.2 JSON payload (`config`, `params[].value`, `parser_config`)

| Context | Rule |
|---|---|
| fields with `@` | one field — one line |
| literals (`type`, `tag`, `auto_route`, …) | may go together on one line |
| `options` **with** `@`-fields | multiline object |
| `options` / `filters` / `addOutbounds` **without** `@` | one line |
| small literal structs (≤2–3 fields: `direct-out`, hijack-dns, `mode:update`) | one line |
| large objects (`dns_options.servers[]`, preset `dns_servers[]`, a full `mode:add` outbound) | multiline — one field per line |

```jsonc
"options": {
  "url": "@urltest_url",
  "interval": "@urltest_interval",
  "tolerance": "@urltest_tolerance",
  "interrupt_exist_connections": true
},
```

### 8.3 `#if`

| branches | Layout |
|---|---|
| scalar | one line: `"#if": [cond, "…", "…"]` |
| object | `"#if": [cond, {` on line 1; body below; closing `}]` (with else → `}, {` … `}]`) |

A scalar branch (array-element) — one line:
```jsonc
"inbound": [
  {"#if": ["@tun", "tun-in"]},
  {"#if": ["@enable_proxy_in", "proxy-in"]}
]
```

An object branch (map-spread) — condition + `{` on the first line, body below:
```jsonc
"#if": [{"@runtime.platform": {"#in": ["windows", "linux"]}}, {
  "interface_name": "singbox-tun0"
}]
```

With an else branch (both branches are objects); value arrays are written **as is**, without column alignment:
```jsonc
{"#if": [{"@runtime.platform": "windows"}, {
  "process_name": ["Telegram.exe", "Discord.exe", "WhatsApp.exe", "Signal.exe", "Zoom.exe"]
}, {
  "process_name": ["Telegram", "Discord", "WhatsApp", "Signal", "zoom.us"]
}]}
```

### 8.4 Presets

| Section | Layout |
|---|---|
| `rules[]`, `dns_rule` | one line |
| `rule_set[]` (inline and remote) | line 1: metadata (`tag`, `type`, `format`, **`if`/`if_or`**); line 2: `rules` / `url` |
| `rule_set[].rules` inline | one line if it fits; very long suffix lists — an array with line breaks |
| `outbounds[]` `mode:update` | one line per entry |
| `outbounds[]` `mode:add` (full outbound) | multiline object; `options` / `filters` — one line |
| `params[]` route.rules (scalar `#if`) | the whole rule on one line |

> Unlike `vars[]` (where `if` is on its own line at the end), for **condensed** objects with metadata on one line (`rule_set[]`) `if`/`if_or` goes **on that same line**.

```jsonc
{"tag": "geoip-ru", "type": "remote", "format": "binary", "if": ["@geoip_enabled"],
  "url": "https://…/geoip-ru.srs"}
```

### 8.5 Cheat sheet

| | One line | Multiline |
|---|---|---|
| var "header" | ✓ | — |
| simple preset var (incl. `default`) | ✓ | — |
| `default_value` / `default` (expanded form) | — | ✓ |
| `options[]` elements | — | ✓ |
| outer `if[]` in vars | — | ✓ (at the end) |
| `rule_set[]` metadata (incl. `if`) | ✓ | `rules` / `url` below |
| `@` in payload | — | ✓ (per field) |
| small literal struct (≤2–3 fields) | ✓ | — |
| large config object (`dns_servers[]`, `mode:add`) | — | ✓ |
| `#if` + object `value` | condition | body |
| `#if` + scalar | ✓ | — |
| `filters`, literal `options` | ✓ | — |

---

## 9. Load errors (common)

| Symptom | Cause |
|---|---|
| `bare var-ref "x" in if[]; use "@x"` | an `if`/`if_or` element without `@`. |
| `vars[].name "runtime" is reserved` | name taken by the `@runtime.*` namespace. |
| `@x is not declared in vars` | `@var` in `config`/`params` without a declaration in `vars`. |
| `template sets both sections and vars` | variables are declared in one container: `sections[]` or the flat `vars[]`. |
| `sections[N]: empty id` / `invalid id` / `sections: duplicate id` | a section needs a unique kebab-case `id`. |
| `sections[<id>]: empty name` / `vars is required` | a section needs `name` and `vars`. |
| `separator is not allowed inside a section` | drop the separator — the section is the group. |
| `#if has both "and" and "or"` | both present in a long-form `#if` body — only one allowed. |
| `#if missing "value"` | no required `value` in a long-form `#if` body. |
| `#if: array form needs 2 or 3 elements` | a short-form `#if` with one element or four and more. |
| `#if: condition (element 0) must not be an array` | a list in the condition position — use `{"#and": [...]}`. |
| `predicate key "x" must start with @ or be #not` | wrong predicate form (the var is the `@var` key, the predicate is the value). |
| `unknown runtime global @runtime.x` | a namespace field other than `platform`/`arch`. |

After editing the template in the repo — rebuild/reinstall the app or copy the file into
`Contents/MacOS/bin/`, otherwise the changes will not be picked up.
