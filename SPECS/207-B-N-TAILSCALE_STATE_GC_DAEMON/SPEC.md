# SPEC 207 — Tailscale state directories under the daemon

| Field | Value |
|---|---|
| Type | B (bug) |
| Status | N — in progress; macOS waits for core lx.51 |
| Core | `GET`/`DELETE /admin/tailscale-state` (sing-box-lx SPEC 176, lx.50); second root for the launcher's DataDir — lx.51 |

## 1. Problem

1. **Directories of deleted Tailscale nodes are never removed when the core runs under the daemon.** The daemon user (root, SYSTEM) creates `<root>/<name>`; the launcher can neither delete one (node removal, SPEC 122 norm 1) nor clean up orphans (norm 3). On macOS the log says `permission denied — GC skipped` on every build.
2. **A build for a remote machine cleaned up the LOCAL root.** `GCTailscaleStateDirs` ran unconditionally in the generator with the expected set of the build, and for a machine profile that set is the machine's nodes. On Windows and Linux in classic mode the directories of local nodes absent from the machine profile were deleted, and those devices re-enrolled. Present since SPEC 178/186.

## 2. Decision

- The cleanup of the local root runs only for a local build (`BuildTarget == nil`, no `TailscaleRemoteStateDirRoot`).
- The expected set of the last local build is kept (`config.LastTailscaleStateExpected`).
- After every successful apply to the local daemon, when the platform moves state directories under the daemon's root (Windows today), the launcher lists `GET /admin/tailscale-state` and deletes one by one the directories that are neither in the expected set nor `in_use`. A directory still held by the active or last-good config (409) goes on a later apply.
- After every successful Deploy to a remote machine — the same, with the expected set built from the machine's profile on disk (all stored Tailscale nodes, disabled ones included).
- A daemon older than lx.50 answers 404 on the list: skipped, logged at debug.

## 3. Out of scope / limits

- **macOS local daemon:** directories live in the launcher's DataDir, outside `<state_dir>/tailscale`; the core adds a second root in lx.51 (root-owned daemon config, no symlink following). Until then — unchanged.
- **macOS classic mode:** the core runs as root through the privileged script; nobody to ask. See IMPLEMENTATION_REPORT for the proposal.
- **A machine shared by two launchers:** each launcher's set covers only its own profile; a disabled node of the other launcher's profile is not protected by `in_use`. Not a supported setup today.
- The node-delete path (`RemoveTailscaleStateDir`) is not routed to the daemon: the directory is `in_use` until the next apply, and the post-apply cleanup removes it then.
