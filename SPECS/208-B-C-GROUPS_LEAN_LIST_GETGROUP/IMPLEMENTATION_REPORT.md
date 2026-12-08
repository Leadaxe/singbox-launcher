# IMPLEMENTATION REPORT 208

Status: implemented, 08.12.2026, on core `1.14.8-lx.51`. Commits on `develop`: `e16c9d8a`, `be7f51d2`, `b298dc12` (pin, `SYNC_REV` 2d5babc2).

## What changed

1. `internal/daemonpb` synced: `GetGroup`, `GetGroupRequest`, `items_total`, `pool_size`.
2. `core/services/daemon_groups.go` — `GroupDetailSource`, `GroupFetcher`, `FetchGroup` (falls back to `GetGroups` on `Unimplemented`).
3. `ProxyInfosFromGroups` reads a cut group whole; a failed read is an error. Both gRPC transports (`LxdRemoteTransport`, `daemonProxyTransport`): `GroupProxies`, `GroupsSnapshot`, `GroupDetail`.
4. Docs: SPEC, `docs/ARCHITECTURE.md` §11.2, release notes 2.4.8.

## Verification

- `go build ./...`; `go test ./core/services -run TestProxyInfosFromGroupsExpandsTruncated`.
- CI `ci.yml` tests + build green on `5b8dfb5c`.

## Risks and limits

- The telemetry UI on `GroupDetail` is a separate session's work.
- On a core older than lx.51 `GroupDetail` returns the list's group: no penalties and check state in the new form.
