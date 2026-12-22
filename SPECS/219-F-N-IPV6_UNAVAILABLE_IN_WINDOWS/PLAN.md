# PLAN 219

1. `internal/platform/ipv6_windows.go`, `ipv6_other.go`, новые — чтение `DisabledComponents`, удаление (напрямую или `reg.exe` через UAC).
2. `core/ipv6_unavailable.go`, новый — узнавание ошибки, окно, «Start without IPv6», «Turn on IPv6 in Windows…».
3. `core/backend_daemon.go` (`applyOnce`), `core/core_start_failure.go` (`showCoreStopped`) — перехват.
4. `bin/locale/ru.json`, тест `TestIPv6AddressErrorRecognized`, `docs/release_notes/upcoming.md`, строка в аудите команд [SPEC 137](../137-F-C-CLASSIC_TUN_ROOT_OWNED_CORE/SPEC.md) §12.
