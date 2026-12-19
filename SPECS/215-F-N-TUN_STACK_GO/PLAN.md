# PLAN 215

1. `core/build/tun_stack.go` — значение стека под версию ядра цели (`CoreVersionForTarget`), применяется в `BuildConfig` до подстановки переменных.
2. `ui/configurator/tabs/settings_tab.go` — строка «TUN stack» для цели с ядром 1.15+: два варианта, подсказка, прежний `mixed` показан как `go`.
3. `bin/locale/ru.json` — перевод подсказки.
4. `docs/ARCHITECTURE.md`, `docs/TROUBLESHOOTING*.md`, `docs/release_notes/upcoming.md`.

Шаблон `bin/wizard_template.json` не меняется: он описывает ядро 1.14.
