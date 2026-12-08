# PLAN 208

1. Resync `internal/daemonpb` from the lx.51 commit.
2. `core/services/daemon_groups.go`: `GroupDetailSource`, `GroupFetcher`, the cut-group check.
3. `ProxyInfosFromGroups` takes a fetcher; remote and local transports pass `GetGroup`, snapshots read lazily.
4. Test; pin lx.51 when tagged.
