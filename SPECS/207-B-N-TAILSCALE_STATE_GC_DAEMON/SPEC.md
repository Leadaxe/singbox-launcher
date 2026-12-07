# SPEC 207 — Tailscale state directories under the daemon

| Field | Value |
|---|---|
| Type | B (bug) |
| Status | N — in progress; waits for core lx.51 |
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

## 4. Paths under the daemon (decision 2026-12-07: variant (b))

Owner's condition: routers and Windows driven by the current launcher keep working without a new login; a new login is acceptable on macOS only.

Under the daemon (core lx.51) the daemon substitutes `state_directory` / `taildrop_directory` itself (`tailscale/<tag>-<hash8>`) and keeps any path already inside `<state_dir>/tailscale`. The launcher therefore writes the path only for a node whose directory already exists under the daemon:

| Target | Directory `<root>/<name>` in `GET /admin/tailscale-state` | List unknown (not read yet, error, old core) |
|---|---|---|
| Windows local daemon (apply, step 4 of the config prepared for the daemon) | present → path moved to `<StateDir>/tailscale/<name>` as before; absent → both keys dropped | path moved as before |
| Remote machine (profile build) | present → `<root>/<name>` as before; absent → no path | path written as before |
| macOS local daemon | never written: old directories are in the launcher's DataDir, outside the daemon's zone; one new login | same |

- `<name>` is the launcher's own directory name of the node: `state_dir_id`, else the sanitized final tag (SPEC 122/179). Windows compares names case-insensitively.
- Local: the list is read right before each apply. Machine: read after every Deploy and on the first health check of the session, then daily with `touch`; kept in memory per machine root (two machines with the same root path share the union).
- An explicit `state_directory` outside the launcher's root is passed as is; the daemon replaces it by its own rule.
- A renamed node keeps its directory while its `state_dir_id` holds the name; a node without one gets a new directory from the daemon (new login), as in the daemon's own rule.
- Test: `TestPrepareConfigForDaemonTailscaleExisting`.
