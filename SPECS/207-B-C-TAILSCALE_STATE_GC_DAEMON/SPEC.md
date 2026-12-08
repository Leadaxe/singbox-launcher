# SPEC 207 — Tailscale state directories under the daemon

| Field | Value |
|---|---|
| Type | B (bug) |
| Status | C — closed 2026-12-08 (core 1.14.8-lx.51) |
| Core | sing-box-lx SPEC 176: `GET`/`DELETE /admin/tailscale-state` (lx.50); path set by the daemon, auto-collection after 7 days of daemon uptime, `POST …/touch`, `DELETE ?tag=` (lx.51) |

## 1. Problem

1. **Directories of deleted Tailscale nodes are never removed when the core runs under the daemon.** The daemon user (root, SYSTEM) creates `<root>/<name>`; the launcher can neither delete one (node removal, SPEC 122 norm 1) nor clean up orphans (norm 3). On macOS the log says `permission denied — GC skipped` on every build.
2. **A build for a remote machine cleaned up the LOCAL root.** `GCTailscaleStateDirs` ran unconditionally in the generator with the expected set of the build, and for a machine profile that set is the machine's nodes. On Windows and Linux in classic mode the directories of local nodes absent from the machine profile were deleted, and those devices re-enrolled. Present since SPEC 178/186.

## 2. Decision

- The cleanup of the local root (SPEC 122 norm 3) runs only for a local build (`BuildTarget == nil`, no `TailscaleRemoteStateDirRoot`). Classic mode is otherwise unchanged.
- Under a daemon (local or a remote machine) the launcher names nodes by tag only; the daemon owns the directory names and collects directories unused for 7 days of its uptime by itself (core lx.51).
  - **Node deleted** in the wizard (or `DELETE /state/servers` of the local state): its final tag is queued for the target (`""` — this machine, else the machine id). After the next successful apply (local daemon) or Deploy (machine) the queue goes out as `DELETE /admin/tailscale-state?tag=`. 409 (still held by the active or last-good config) — the tag stays queued; 404 — nothing to remove; any other refusal — dropped, auto-collection takes it. The queue lives in memory: a tag lost on exit is collected by the daemon after a week.
  - **Stored nodes kept alive:** the tags of all stored Tailscale nodes, disabled ones included, go to `POST /admin/tailscale-state/touch` after every apply / Deploy, on every connection to the daemon (the first answer and the first answer after a gap) and at least once a day while the launcher runs; the VPN need not be up (local daemon: the daemon is polled every 10 minutes, tags from the last local build or, before one, from `state.json`; machine: from its health check while it answers).
  - The orphan sweep by directory names under the daemon (lx.50 routes) is removed: the names are the daemon's now.
- A profile delete in the wizard of a remote machine no longer removes a same-named LOCAL directory.
- Paths under the daemon — §4.

## 3. Out of scope / limits

- **macOS classic mode:** the core runs as root through the privileged script; old directories are not removed yet. Separate SPEC after 2.4.8.
- **A machine shared by two launchers:** each launcher touches only its own profile's nodes; a disabled node of the other launcher's profile expires after a week. Not a supported setup today.
- Debug API `DELETE /state/folders` does not queue tags (names only); auto-collection covers it.

## 4. Paths under the daemon (decision 2026-12-07: variant (a))

The owner dropped the "no new login" condition ("пусть зайдут заново"). Under the daemon (core lx.51) the daemon substitutes `state_directory` / `taildrop_directory` itself (`tailscale/<tag>-<hash8>`), so the launcher writes neither of them anywhere:

| Target | What the daemon gets |
|---|---|
| Local daemon, any OS (apply, step 4 of the config prepared for the daemon) | both keys dropped when the build put them under the launcher's root (DataDir) |
| Remote machine (profile build) | neither key is written |
| Classic mode (no daemon) | unchanged: `<launcher root>/<name>` as before |

- Every Tailscale node under the daemon logs in once after the update (macOS, Windows, routers).
- An explicit `state_directory` set by the user is passed as is; the daemon replaces it by its own rule.
- A node whose tag changes gets a new directory from the daemon (new login).
- Tests: `TestPrepareConfigForDaemonTailscalePaths`, `TestTailscaleStateDirRemoteRootWins`.
