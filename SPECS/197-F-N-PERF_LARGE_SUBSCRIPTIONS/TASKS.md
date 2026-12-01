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
- [ ] CI `run_mode=tests` зелёный на трёх ОС
- [ ] Владелец: плавность списка Servers под массовым пингом на большой подписке; решение по трею
