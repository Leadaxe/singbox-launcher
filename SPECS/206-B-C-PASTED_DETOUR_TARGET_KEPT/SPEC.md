# SPEC 206 — A pasted sing-box document keeps the detour target as its own node

Status: N (new). Parity with L×Box issue [#242](https://github.com/Leadaxe/LxBox/issues/242) (fixed there in task 794, `05f481de6`), from AI PM, 07.12.2026.

## Issue

One sing-box document: a Tailscale endpoint `State-Record-Probe` and an `http` outbound `State-Proxy-Probe` with `detour: "State-Record-Probe"`. In L×Box the endpoint lost its state directory on a stopped rebuild, and a one-time auth key could not enroll it again.

## Reproduction in the launcher (code 573846d4)

The hypothesis of the brief (state scan does not see the link, GC deletes its directory) does not hold here. The launcher has another defect on the same document, and a worse one.

| Input | What lands in the state | Result |
|---|---|---|
| Configurator: Add to the root, Add to a folder (`parseSourceInput`) | one server `State-Proxy-Probe`, body `{"type":"http",…}`, **no detour** | the endpoint is lost without a word; the proxy goes **direct** |
| Debug API `POST /state/servers` (`stateedit.AddServers`) | the same | the same |
| Subscription / file source (`MaterializeSubscriptionBody`) | `State-Proxy-Probe` with `detour → State-Proxy-Probe · relay`, and a service node `State-Proxy-Probe · relay` with the tailscale body | correct: endpoint emitted, state directory kept across a stopped rebuild |
| Add server dialog (`ParseNodeDocument`) | refused: "exactly one node" | explicit error, nothing lost |

Cause: both copies of `carveSingboxJSON` (`ui/configurator/business/sources_json.go`, `core/stateedit/servers.go`) take `ParsedNode.Outbound` of every top-level node and ignore `ParsedNode.Chain`. The parser (`subscription/detour_chain.go`) does not make a detour target a top-level node — it is a hop of the owner's chain. Materialization strips `detour` from the body. So the hop vanishes and the owner loses its route.

Checked and not a defect here:

- `CollectTailscaleStateDirNames` / `GCTailscaleStateDirs`: a hop that reaches the state is an ordinary stored `server` node (subscription path), and the second pass of the collector sees it. A stopped rebuild keeps its directory.
- `generateWithDetourYield` with a Tailscale hop (emission as an outbound without `state_directory`): unreachable in a build. The canonical build never fills `ParsedNode.Chain`; hops of the state are separate nodes linked by `detour`.

## Decision

A pasted document is stored the way a subscription stores relays: every hop of a detour chain becomes its own server node, and its owner gets `detour` on it (NodeLink). One shared function in `core/config` does this for all paste inputs.

- The hop keeps **its own tag from the document** (`State-Record-Probe`), not `<owner> · relay`: the user wrote that name, and rules or detours may refer to it. It is an ordinary node, not a service one.
- Two owners with `detour` on the same entry share **one** node (one Tailscale device, not two). Equal tag with a different body or a different rest of the chain (an array of configs) gets a unique tag `X-2`.
- A node of the paste and its detour are placed together: after the caller makes tags unique in the target container, the detour follows the final tag. In a folder the link carries the folder id.
- Fail-closed: if a hop cannot be materialized, its owner (and every earlier hop of the chain) is not added, with the reason. The owner never goes direct instead of through the hop.
- `detour` of the debug API request applies only to nodes without a detour of their own (the last hop and standalone nodes): the chain keeps its route and the whole chain dials through the requested detour.
- A Tailscale node gets `state_dir_id` at insert (SPEC 179, already done by the callers). Its directory survives a rename and a move; removing the node removes its directory; GC keeps it while the node is stored.

No adoption of an old directory is needed (L×Box 794 adopts the final-tag directory of a link that had no record). Before this fix a paste did not create the endpoint at all, so there is no enrollment to carry over; the subscription relay already had a stored node and keeps its directory as before.

UX change: pasting such a document adds two nodes instead of one. This is the workaround the issue reporter verified by hand, made the default.

## Out of scope

- Subscription relays keep `<owner> · relay` tags. A change of the relay count (`X · relay` → `X · relay 1`) renames the relay and starts a new Tailscale device; subscription nodes never had `state_dir_id` (SPEC 179). Not touched.
- The Add server dialog and the node JSON tab edit one node; a two-node document stays an explicit refusal / "the rest is not kept".
- Contract: the parse canon (`chain[]` inside the owner, PARSING_PRINCIPLES §2.1–2.2) does not change; materialization into separate nodes is the launcher state model (D-085). No contract bump.
