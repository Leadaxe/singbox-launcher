# SPEC 211 — Accept routes for an existing Tailscale node

| Field | Value |
|---|---|
| Type | F (feature) |
| Status | N — implemented in branch `feat/tailscale-accept-routes`, waits for the owner's word on merging |
| Source | Telegram support chat, 12.12.2026: `accept_routes` is offered only in Add server → Tailscale; skipped there, it can be turned on later only by editing JSON |
| Owner decision | 12.12.2026: a switch next to Exit node, in L×Box and the launcher, saved like Exit node |
| L×Box pair | task 807, «Accept routes switch on the Tailscale Network tab» |

## 1. Problem

Add server → Tailscale has the check **Accept routes advertised by other
nodes**. The node's Settings form (the Tailscale block of
[SPEC 157](../157-F-N-TAILSCALE_EXIT_NODE_SETTINGS/SPEC.md)) edits the exit node,
Advertise and Taildrop of an existing node, but not this field. A user who
skipped it when adding the node has to edit the JSON body.

## 2. Decision

The Tailscale block gets the same check, right under the Exit node row:

- text — the add dialog's «Accept routes advertised by other nodes» (already
  translated);
- on — `accept_routes: true` in the node body; off — the key is removed (the
  core default is off), as the add dialog writes it;
- written by the block's existing path (`applyTailscaleRole` →
  `writeTailscaleBody`): sanitizer and emitter, the JSON source becomes the
  edited body, the change lives in the working copy until Save of the window;
- independent of the exit role: a node may both use an exit node and accept
  subnet routes, and an exit node may accept them too.

The node Network tab of the node window is not changed: it shows only the
live exit choice and works only with a running core, while the block works
with the VPN off and for a remote machine's node.

## 3. Acceptance

1. Own Tailscale node, Settings: the check is under Exit node, its state
   follows `accept_routes` of the body.
2. On → the body and the JSON source hold `"accept_routes": true`; off → the
   key is gone from both; other body keys are untouched.
3. Test `TestApplyTailscaleRole_AcceptRoutes`.
