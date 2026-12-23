# Picking nodes for a Direction

A **Direction** is a named routing target your rules point at. Which nodes end
up inside it is decided by one field: the **node filter**.

The filter is a regular expression matched against the node's **final tag** —
exactly the text you see in the node list, after any prefix the subscription
adds. Leave it empty and the Direction takes every node.

## What you type

Type the **body** of the expression only. No slashes, no flags:

| You want | You type |
|---|---|
| German nodes, tagged `🇩🇪 Frankfurt` | `🇩🇪` |
| German **or** Dutch | `🇩🇪\|🇳🇱` |
| Tags starting with `DE-` | `^DE-` |
| Tags ending in `-premium` | `-premium$` |
| Everything **except** Russia | `🇷🇺` + tick **Invert** |

**Case never matters.** `de-` matches `DE-Frankfurt`. This is not a setting:
subscription tags arrive in whatever case the provider felt like, and matching
on case would break the moment they change it.

**Emoji work.** Country flags are the most reliable thing in a subscription
tag — providers rename cities, rarely flags.

## The pieces you'll actually use

| Piece | Means | Example |
|---|---|---|
| plain text | contains this text | `Frankfurt` |
| `\|` | either side | `🇩🇪\|🇳🇱\|🇧🇪` |
| `^` | start of the tag | `^AL:` |
| `$` | end of the tag | `2$` |
| `.` | any one character | `DE-.` |
| `.*` | any text, including none | `DE.*prem` |
| `[abc]` | one of these characters | `[0-9]` |
| `\.` | a literal dot | `example\.com` |

Everything else follows [Go's RE2 syntax](https://github.com/google/re2/wiki/Syntax);
look-behind and backreferences are the notable omissions.

## Invert

Ticking **Invert** keeps the nodes that do **not** match. It is the honest way
to say "everything but": writing a regex that excludes something is a puzzle,
ticking a box is not.

Invert does nothing when the filter is empty — "everything except nothing" is
still everything.

## Default node

The **default node** field is a second regular expression, matched the same
way. The first node that matches becomes the Direction's starting choice. Leave
it empty and the core picks the first node in the list.

If the Direction also has auto-select on, its `<tag>-auto` group becomes the
default instead — unless this field matched something, in which case your
explicit choice wins.

A group of type `urltest` (the type is set on the JSON tab) has no default: the
field is unavailable.

## When nothing matches

A filter that matches no nodes leaves the Direction empty, and an empty
Direction **blocks** the traffic of the rules pointing at it (with a direct
option available to switch to by hand). This is deliberate: silently sending
that traffic outside the VPN would be worse. The launcher warns you when this
happens and names the Direction.

A **broken** expression — an unclosed bracket, a stray `(` — is ignored
entirely, as if the field were empty, so a typo never costs you every node.

## The same filter in an auto group

A group built with **Add auto group** on the Sources tab can take a folder or a
subscription as a member, and the member can take only some of its nodes. Adding
such a member, or the edit button on its row, opens **Nodes from <name>**:

- **Regex** takes the same expression as a Direction's filter, matched the same
  way; empty takes every node;
- **!** inverts it, like **Invert** above;
- 🌐 picks flags from the nodes of that folder or subscription;
- the list shows the matching nodes, and the line above it counts them:
  `matched: N / M nodes`.

The same folder can be added again with another filter. New nodes that match
join the group on every rebuild.

Unlike a Direction, a member with a broken expression is not read as empty: its row
shows ⚠ and **Invalid filter**, and the member is left out of the config. A member
that matches nothing shows ⚠ and **No nodes match now** and is left out too.

## Names of nodes: prefix and postfix

The filter sees the node's name together with the prefix and the postfix of its
subscription or folder. They are set in the **Tag prefix** and **Tag postfix** fields of the
source's **Edit** window and may contain variables:

| Variable | What it puts in | Example |
|---|---|---|
| `{$tag}` | the node's own name | `🇩🇪 Frankfurt` |
| `{$server}` | the address | `de.example.com` |
| `{$port}` | the port; `0` for a server without one | `443` |
| `{$scheme}`, `{$protocol}` | the protocol | `vless` |
| `{$label}` | the name from the link, the text after `#` | `Germany \| fast` |
| `{$comment}` | the part of that name after `\|`; without `\|` — the whole name | `fast` |
| `{$num}` | the number of the node in the source, from 1 | `7` |

The prefix `{$num} {$protocol}: ` turns `🇩🇪 Frankfurt` into `1 vless: 🇩🇪 Frankfurt`. If two
nodes end up with the same name, the second one gets a number: `Name #2`. A group that
replaces a folder or a subscription takes its name first: a node with the same name gets
`#2`.

A new prefix renames every node of the source, so check the filters that rely on the old
one.

## Nodes a subscription never takes

A subscription can leave out some of its nodes on every update. This is its `skip` list in
`state.json`; the Configurator has no field for it.

```json
"skip": [
  { "tag": "/🇷🇺/i" },
  { "scheme": "trojan", "host": "/test\\./i" }
]
```

A node is left out when at least one entry matches it; inside an entry all keys must match.
The example leaves out Russian nodes and Trojan nodes on `test.` hosts.

| Key | What is compared |
|---|---|
| `tag` | the node's name, without the prefix and the postfix |
| `host` | the address |
| `scheme` | the protocol: `vless`, `vmess`, `trojan`, `hysteria2`… |
| `label`, `fragment` | the name from the link, the text after `#` |
| `comment` | the part of that name after `\|` |

| Value | Matches |
|---|---|
| `text` | exactly this text, case matters |
| `!text` | anything but this text |
| `/regex/i` | the expression, case does not matter; `/regex/` — it does |
| `!/regex/i` | everything the expression does not match |
