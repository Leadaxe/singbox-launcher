# SPEC 213 — Import rules of a subscription

| Field | Value |
|---|---|
| Type | F (feature) |
| Status | N — spec agreed by the owner 17.12.2026 («all as in L×Box»); code written 19.12.2026, waits for the owner's check of §8.1 |
| Source | issue [Leadaxe/singbox-launcher#169](https://github.com/Leadaxe/singbox-launcher/issues/169): 61 of 90 nodes of a subscription do not work, the provider sends no SNI, a manual edit is wiped by the next update |
| Owner decision | 17.12.2026: bring L×Box import rules to the launcher |
| L×Box source | `docs/spec/features/001-SUBSCRIPTIONS/FUNCTIONS/import-rules.md`, `app/lib/models/import_rule.dart`, `app/lib/services/subscription/import_rules.dart`, `app/lib/widgets/import_rule_editor.dart` |
| Contract | `import_rules`, `import_rules_enabled` of a subscription — [BACKUP.md §2](../../contract/docs/BACKUP.md), `$defs/sourceSubscription` of `contract/schema/backup.schema.json` |

## 1. Problem

A subscription node belongs to the provider: every update replaces its body.
Since 2.4.10 the node window says so («This server comes from a subscription.
Edits last until the next subscription update…»). There is no way to fix a
provider mistake for good.

#169: the provider sends vless nodes with a bare IP and no `sni`. The core
checks the certificate against the IP and rejects it. In L×Box the same user
fixes it with one import rule «port 52006 → set `tls.server_name`». In the
launcher the only workaround is to copy each node as an own server.

The backup format already carries the rules (L×Box writes them), the
launcher ignores them on import and does not write them on export.

## 2. Was → becomes

| | Was | Becomes |
|---|---|---|
| Fix a field of subscription nodes | edit each node; lost on the next update | one rule on the subscription; applied on every update |
| Turn off nodes by a pattern | by hand, node by node (marks survive while the tag lives) | Disable rule; Enable rule turns them back on |
| Backup from L×Box with rules | rules dropped silently | rules arrive and work |
| Backup from the launcher | no rules | rules written in the L×Box form |
| Subscription without rules | — | nothing changes |

## 3. Behaviour (same as L×Box)

### 3.1. Rule

```
if  <conditions, joined by AND | OR>
then Disable | Enable | Replace <path> = <value>
```

- **Condition** — `<path> <op> <pattern>`:
  - `path` — dotted path in the node JSON (the outbound/endpoint body as it
    goes to config.json): `tag`, `server_port`, `tls.server_name`,
    `transport.headers.Host`, `peers.0.address`. Empty — the whole node as
    compact JSON («find anywhere»). A path to a non-leaf compares as compact
    JSON;
  - `op` — `contains` (default) / `equals` / `matches` (regular expression);
  - `negate` — invert; `case_sensitive` — default off;
  - a missing path is false (with `negate` — true).
- **Match** — `all` (default) or `any`.
- **Action**:
  - `disable` / `enable` — turn the node off / on. Rules run top to bottom,
    the last matched enable/disable wins: «disable all» + point Enables make a
    whitelist and vice versa. The result overrides the manual mark.
  - `replace` — `target_path`, `replacement` with pockets `$1…$9` (groups of
    a `matches` condition on the same path; `$$` = `$`):
    - `replace_mode: set` (default) — write the whole value; the path is
      created if absent (`tls.server_name` on a node without it);
      with `create_missing: false` (checkbox «Create the field if the node has
      none», on by default) a node without the field is left unchanged;
    - `replace_mode: substitute` — replace only what is found inside the
      value: `substitute` — plain text (as the L×Box code does), empty — the
      pattern of the condition on the same path (a regex for `matches`); empty `target_path` — in every leaf of the node.
  - The value keeps the type of the old one (port stays a number, `true`
    stays bool).
- Replace changes the node JSON, the next rule sees the changed form.
- `enabled` per rule; `import_rules_enabled` — the switch of the whole set.

### 3.2. When rules run

- On every **trusted** subscription update, after parsing the body and
  before merging into the state, on the fresh (clean) node bodies. The body
  stored in the state is already the fixed one; the build takes it as is.
- Each run starts from the clean provider body, so repeating does not
  accumulate replacements.
- An untrusted answer (network error, empty body) touches nothing, as now.
- Changing the rules does not recompute nodes at once: the tab shows
  «Rules changed. Update the subscription to apply them.» with the button
  **Update now** (the same fetch as the subscription's update button).
- Only server nodes of the subscription. Provider groups and service nodes
  (relays of another node's route) are not touched, as in L×Box: «disable
  all» would otherwise cut the route of a node a later Enable turned on.
- An `enable` does not turn on a node the core rejected on the same body: the
  core would reject it again and every update would break the next build. A
  changed body clears the verdict (§3.3). L×Box has no such verdicts.
- The patched body passes the registry rules like any body. A body no node can
  be built from is not taken: the node stays as the provider sent it, the
  reason goes to the update warnings.
- Not applied to folders (including folders filled from a subscription) and
  to own servers — as in L×Box. A folder filled from a subscription copies its
  current nodes, so it gets the already fixed bodies under the raw tags; the
  rules themselves do not run on the folder.
- Merge key of a node is its raw tag from the provider; rules do not change
  it. A Replace on `tag` renames the node as L×Box does (its task 400): the
  new name goes to config.json and the lists, the node's identity — merge,
  links from directions, groups and detour, on/off marks — stays the raw
  provider tag, so a renaming rule breaks no reference. Name collisions are
  resolved by the existing tag uniquification.

### 3.3. What the user sees on the node

- The rule result is the body: JSON tab and Preview show the fixed body.
- The node window of a subscription node shows, under the existing note, the
  line «Changed by import rules:» and the trail
  «`tls.server_name`: (none) → `example.com`». No trail — no line.
- A node turned off by a rule shows the reason «Disabled by import rule»
  in the node list tooltip (as other disable reasons).
- Core verdict (SPEC 132) is tied to the body: a fixed body clears the old
  verdict «certificate rejected», the node turns on and is checked again by
  the next build. This is what makes #169 work for nodes the core already
  turned off.

### 3.4. Invalid rules

Skipped, marked «invalid pattern — skipped» in the list; the editor does not
save them: no usable condition; empty pattern; a regex Go cannot compile;
`set` without a target; whole-node substitute without a pattern; a target
path segment empty or starting with `//`. A target `tag` is allowed (§3.2).

Go regex is RE2: no look-around and back-references. A rule from L×Box with
such a regex arrives but is invalid here as a whole (L×Box skips only the
broken condition; here that would widen a rule that works on the phone); it is kept as is (export returns it
unchanged), marked invalid, and the import warns `backup_import_rule_invalid`
with the subscription label and rule number (§5).

## 4. Window

The subscription window (Sources → subscription → edit) gets the tab
**Import rules** after Settings. Layout follows the neighbouring tabs of the
same window and the Filters tab of L×Box.

```
┌ Settings │ Import rules │ Preview │ Overview │ JSON ──────────────────┐
│ [✓] Enable import rules                                               │
│     Rules change subscription nodes on every update.                  │
│                                                                       │
│ ⚠ Rules changed. Update the subscription to apply them.  [Update now] │
│                                                                       │
│ [✓] server_port equals 52006 → tls.server_name = example.com  ✎ ↑ ↓ ✕ │
│ [✓] tag contains ⚡ → Disable                                  ✎ ↑ ↓ ✕ │
│ [ ] * matches (?i)test → Disable   invalid pattern — skipped   ✎ ↑ ↓ ✕ │
│                                                                       │
│ [+ Add rule]                                                          │
└───────────────────────────────────────────────────────────────────────┘
```

- The row is the rule summary of L×Box: conditions joined by AND / OR, `*`
  for an empty path, then `→` and the action.
- Check — the rule on/off; ✎ opens the editor; ↑ ↓ move; ✕ deletes with the
  usual confirm.
- The banner appears after any change of the rules or the switch and stays
  until the next trusted update.
- The tab changes the working copy; Save of the window writes it, like other
  tabs. **Update now** writes the rules to the Configurator's model at once:
  the update reads the model.

### 4.1. Rule editor (a separate window)

```
┌ Import rule ───────────────────────────────────────────────────────┐
│ Rule │ Matches (12)                                                │
│                                                                    │
│ If [all ▾] of these conditions match:                              │
│  [server_port      ▾] [equals ▾] [52006        ] [ ]not [ ]Aa  ✕  │
│  [+ Condition]                                                     │
│                                                                    │
│ Then [Replace ▾]                                                   │
│  Target path  [tls.server_name   ▾]                                │
│  Mode         (•) Set whole value  ( ) Substitute part             │
│  Find inside  [                  ]   (Substitute only)             │
│  New value    [example.com       ]   $1…$9 — regex groups          │
│                                                                    │
│                                          [Cancel]  [Save]          │
└────────────────────────────────────────────────────────────────────┘
```

- Path fields are editable selects: typed text or a path from the current
  nodes of the subscription, frequent first (`jsonFieldPaths` of L×Box).
- **Matches** — preview on the current nodes: node tag and, for Replace,
  «path: before → after». Same engine as the update, so the preview equals
  the result.
- Save is disabled while the rule is invalid, the reason is shown above the
  buttons. Closing with changes — the common «Unsaved changes» dialog.

All UI strings are English via `locale.T`, translated in `bin/locale/ru.json`.

## 5. Backup

- **Import** (format 1.x): `import_rules` and `import_rules_enabled` of
  `subscriptions[]` go to the subscription in the state. The legacy form
  without `conditions` (`{pattern, is_regex?, case_sensitive?, action,
  replacement?}`) is converted as L×Box does: a condition on `tag`, replace on
  `tag` in substitute mode. Unknown keys of a rule are kept (round trip).
  Absent key in the file — the receiver's value stays (as other L×Box-side
  fields, BACKUP.md §2). Merge import: the file's rules replace the
  receiver's rules of the same subscription (rules are one list, not merged
  item by item).
- No `backup_local_only_dropped` and no silent drop for these keys.
- **Export**: written in the contract form, `import_rules_enabled` only when
  `false`; a subscription without rules writes nothing.
- Contract: the keys become «Support: both»; `contract/VERSION` bump,
  changelog line, paragraph in `contract/TASKS_LXBOX.md` (L×Box keeps its
  form; it learns the new warning code). Corpus `v10_lxbox_fields`: the
  launcher expectation now holds the rules. New warning code
  `backup_import_rule_invalid` in `registry/backup_warnings.json`.

## 6. State

- New fields of a subscription source in `state.json`: `import_rules`
  (array, contract form), `import_rules_enabled` (bool, absent = true). No
  state version bump: fields are additive, an old launcher ignores them.
- Trail of replacements, the new name and the «disabled by rule» reason are
  stored on the node (`rule_changes []string`, `rule_tag string`,
  `disabled_by_rule bool`) — local, not in the
  backup; recomputed on every update.
- `update_status.import_rules_applied` — fingerprint of the rules the current
  nodes were fetched with; the banner compares it with the rules of the tab.

## 7. Edge cases

| Case | Behaviour |
|---|---|
| Existing user, no rules | nothing changes, no new keys in state |
| Rule on `tls.server_name` for a node without `tls` | `tls` object is created with the one key; the core then sees TLS without `enabled`. Rule for #169 targets nodes that already have `tls.enabled` (vless reality/tls) — the preview shows the result before saving |
| Node manually turned off, no disable/enable rule matched | stays off (manual mark survives, as now) |
| Node manually turned on, a Disable rule matched | off on the next update (rule wins, as in L×Box) |
| Rules switched off as a set | next update gives clean bodies, rule marks removed; manual marks are kept |
| Truncated update (cap) | rules run on what was parsed; nodes kept beyond the cap keep their last body |
| Unsupported node (kind unsupported) | rules do not run on it — it has no body |
| Replace makes the body invalid for the core | node is built as any provider node; the core verdict turns it off with the reason, as today |
| Path with a number on an object key | treated as a key, on a list — as an index; index out of range — not written |
| Remote machine (daemon) | rules live in the state of the machine being edited, fetch there applies them |

## 8. Acceptance

1. #169 scenario: subscription with vless nodes `server_port: 52006`, no
   `server_name`; rule `server_port equals 52006 → Replace
   tls.server_name = <host>`; after Update now the nodes in config.json hold
   `"server_name": "<host>"`; after one more update — still there.
2. Disable all + Enable `tag contains NL` → only NL nodes on.
3. Rule change → banner; Update now → banner gone, bodies changed.
4. Backup from L×Box with rules → rules in the tab, no warning for them;
   export → the same rules in the file.
5. Test (one, data path): body → fetch materialize → rules → merge → built
   outbound holds the field; repeated run does not accumulate.

## 9. Owner decisions (17.12.2026: «all as in L×Box»)

1. **Replace on `tag`** is allowed and renames the node as in L×Box; the
   identity stays the raw tag (§3.2). Legacy L×Box rules on `tag` work.
2. **Rule wins over the manual on/off**, last matched enable/disable wins —
   as in L×Box (§3.1).
3. Everything else — L×Box behaviour; the only forced difference is the
   regex dialect (Go RE2, §3.4).
