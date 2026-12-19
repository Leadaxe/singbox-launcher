# PLAN 216

1. `internal/daemonpb` — стабы из ветки ядра с SPEC 189. Proto только дополнен, с ядром 1.14 совместим.
2. `internal/traffic/rejected.go`, новый — набор отказов: `RejectedStore` (применяет события 100 и 101), состояние поддержки, слияние с лентой по времени.
3. `internal/traffic/grpc_tracker.go` — `ApplyBatch`: один разбор кадра на своё ядро и на машину. Отказы уходят в набор, в снимок соединений не попадают.
4. `internal/traffic/types.go`, `profiler.go`, `session.go` — вид события `Rejected`, источник отказов у профайлера, отказы в записи программы (замена по id, а не дописывание).
5. `core/backend_daemon_traffic.go`, `core/backend.go`, `core/services/lxd_remote_transport.go`, `core/debugapi/remote_observe_endpoints.go`, `ui/traffic_bootstrap.go`, `ui/machine_profiler.go` — запрос `includeRefused` и передача набора профайлеру.
6. `ui/traffic/rejected_row.go`, новый; `live_view.go`, `window.go`, `per_process_view.go`, `event_detail.go`, `by_rule_view.go` — строка, галочка, карточка, переход с правила.
7. `bin/locale/ru.json`, `docs/TRAFFIC_PROFILER*.md`, `docs/ARCHITECTURE.md`, `docs/release_notes/upcoming.md`.

Окно читает набор раз в секунду (чаще ядро его не обновляет) и перерисовывается, только если номер версии набора сменился.
