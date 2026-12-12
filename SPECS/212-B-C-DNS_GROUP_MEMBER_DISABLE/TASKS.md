# TASKS 212

- [x] T1 `DNSServerDisableHolders` over the shared calculation
- [x] T2 presenter entry, DNS tab check uses it
- [x] T3 tests: holders split; real template with one and with all members off
- [x] T4 docs: architecture EN/RU, upcoming release notes, SPEC 173 report note
- [x] T5 `go build ./...`, touched tests by name
- [x] T6 CI on `develop` — run 48981994733, success (ubuntu, macOS, Windows)
- [x] T7 ⚠ mark and tooltip on an enabled group with no enabled members; marks before the member list; RU string; test
- [x] T8 the mark follows the build's own check (`build.EmptiedDNSGroups`), not the checks of the rows; strike-through of members uses the same calculation
- [x] T9 `route.default_domain_resolver` on a DNS server absent from the built config moves to the first server (full-build test on the real template)
- [x] T10 CI on `develop` for T7–T9 — runs 49011683690, 49012302895, 49012700755, success (ubuntu, macOS, Windows)
- [x] T11 `domain_resolver` of a node (outbounds, endpoints) on a DNS server absent from the built config moves to the config's default domain resolver, else the key is removed (the L×Box rule); reproduced by the full-build test first
- [x] T12 CI on `develop` for T11 — runs 49013866604, 49014062432, success (ubuntu, macOS, Windows)
- [x] T13 the replacement for a dangling `route.default_domain_resolver` is the template's default resolver, else the first server that is not `fakeip`/`hosts` (the L×Box rule)
- [x] T14 CI on `develop` for T13 — run 49015098476, success (ubuntu, macOS, Windows)
