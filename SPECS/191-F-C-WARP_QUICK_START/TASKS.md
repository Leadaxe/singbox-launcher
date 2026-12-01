# SPEC 191 — задачи

- [x] `core/warp/client.go`, `masque.go` — хост API настраивается (`WithBase`)
- [x] `core/warp/regdiag.go` — перебор хостов, стадии DNS/TCP/TLS/HTTP/Response, круг с разбиением ClientHello
- [x] `core/warp/quickstart.go` — 10 кандидатов на транспорт, поиск по очереди, транспорты параллельно, строки итога
- [x] `core/warp/assets/warp_endpoints.json`, `endpoints_asset.go` — умолчания быстрого старта и пулы MASQUE
- [x] `core/warp/account.go` — keepalive у WireGuard-ссылки
- [x] `core/warp_probe.go` — проверка кандидата временным ядром без TUN
- [x] `ui/configurator/business/warp_folder.go` — папка WARP с видом Auto
- [x] `ui/configurator/dialogs/warp_quickstart.go`, `warp_dialog.go` — вкладки Auto/Manual, строка условий, диагностика в Manual
- [x] `ui/configurator/tabs/source_tab.go`, `folder_add_nodes.go` — кнопка пустого списка, пункт меню
- [x] Тест `TestWarpQuickStartRegistrationAndCandidates`
- [x] Прогон вживую (владелец): пустой Sources → кнопка → Ready; папка WARP в виде Auto; Save → старт — 01.12.2026, владелец: «кажется все работает»
