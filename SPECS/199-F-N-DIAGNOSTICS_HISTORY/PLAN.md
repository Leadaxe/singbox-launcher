# PLAN 199

1. `ui/diagnostics_history.go`: `diagHistoryEntry{At, Title, Result, Level, Payload}`, `diagHistoryFor(tab, target)` (key = tab + scope + machine id), `add` (cap 20, newest first), `newDiagHistoryBlock(store, onPick)` with `refresh()` and `setEnabled(bool)`.
2. URL check: entry on end of run (window tab only, tag ""), replay fills fields, stages, response, saved caption, scroll to top.
3. STUN: entry for core paths and the path without the core; replay.
4. Network Quality: entry on result, error, Stopped; replay.
5. Locale, release notes, `go build ./...`, rebuild the launcher for the owner.
