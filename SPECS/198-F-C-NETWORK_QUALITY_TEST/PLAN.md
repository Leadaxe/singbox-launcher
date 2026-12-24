# PLAN 198

1. `core/services/network_quality_rpc.go` (new): `NetworkQualityProgress`, `NetworkQualityTestSource`, `NetworkQualityTestRPC` (stream → callbacks, empty tag refused, `Unimplemented` → «update the core»), `NetworkQualityTestTimeout`, `DefaultNetworkQualityConfigURL()` (first `network_quality_configs` entry of the asset, parsed in `diagnostics_targets_asset.go`), `NetworkQualityMaxRuntime`; method on `LxdRemoteTransport`.
2. `core/backend_daemon.go`: `daemonProxyTransport.NetworkQualityTest`.
3. `ui/diagnostics_network_quality.go` (new): tab content; `ui/diagnostics_tools.go`: third tab, window close cancels the test, header comment.
4. `bin/locale/ru.json`: keys from SPEC.
5. `docs/release_notes/upcoming.md` EN/RU.
6. `go build ./...`; no tests (UI).
