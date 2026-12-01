# SPEC 197 — задачи

- [x] `core/perf_stand_test.go` — стенд (фазы, профили, дампы A/B); корпуса вне git
- [x] Базовый замер M/L/XL × D1/D6, A/A на одном коммите — дампы совпали
- [x] `core/config/configtypes/matcher.go` — кэш регулярок
- [x] `core/config/clean_verdict_cache.go`, `node_build_gate.go`, `node_materialize.go` — кэш чистого вердикта
- [x] `core/template/node_loop.go`, `core/build/build.go`, `core/build/preset_expand.go` — область узла раз на сборку, `NodeFilterEval`
- [x] `core/state/load_router.go` — пробник версии один раз на `Load`
- [x] `core/services/api_service.go`, `core/controller.go`, `ui/proxy_list_panel.go` — список без копии, перенос задержек по карте
- [x] `internal/lxdclient/client.go` — `MaxCallRecvMsgSize` 64 МБ
- [x] A/B: все дампы шести случаев совпали побайтно; повторный замер
- [x] `docs/release_notes/upcoming.md`, `docs/ARCHITECTURE.md`
- [x] CI `run_mode=tests` волны 1 зелёный на трёх ОС (run 46548019848)
- [x] Волна 2: `core/config/parsed_body_memo.go`, `node_materialize.go`, `fetch_materialize.go` — тело один раз на разбор; A/B побайтно, XL parse 560 → 451 мс
- [x] Волна 2: `api/clash_proxy.go`, `core/services/proxy_transport.go`, `lxd_remote_transport.go`, `core/backend_daemon.go`, `ui/core_runtime_window.go` — один запрос групп
- [x] Волна 2: `ui/chain_banner.go` — чтение в фоне
- [x] Волна 2: `core/tray_menu.go`, `core/uiservice/ui_service.go`, `ui/app.go`, `bin/locale/ru.json` — трей 50 + «Ещё N»
- [x] Волна 2: `core/rebuild.go` — таймаут check отдельно от отказа (текст принят владельцем 01.12)
- [x] CI волны 2 зелёный на трёх ОС (run 46551159186)
- [x] Владелец: плавность списка Servers под массовым пингом на большой подписке — 01.12.2026, владелец: «кажется все работает»
