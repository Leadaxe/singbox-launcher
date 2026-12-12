# TASKS 210

- [ ] 1. `bin/wizard_template.json`: `ipv6_enabled` (умолчание, без `#on_change`, подсказка); `dns_strategy` / `resolve_strategy` («не задано», подсказки); `config.dns` и правило `resolve` — `#if #notEmpty`.
- [ ] 2. `bin/wizard_template.json`: `force_ipv4` в `russian`, `ru-inside`, `games` (DNS-правило с пустым IPv6-ответом + `resolve ipv4_only`).
- [ ] 3. Вкладка DNS: подписи вариантов «Strategy» и пустое значение (`ui/configurator/presentation/presenter_sync.go`, `ui/configurator/tabs/dns_tab.go`).
- [ ] 4. Т5: `core/state` — отметка `meta.migrations`, перевод значений при разборе файла, запись отметки в `Save`.
- [ ] 5. Т6: `contract/registry/vars.json`, `contract/registry/presets.json`, `contract/corpus/template/on_change/multiple_targets.template.json`, `contract/VERSION`, `contract/README.md`, `contract/TASKS_LXBOX.md`; `docs/WIZARD_STATE*.md` (ключ `meta.migrations`).
- [ ] 6. Интеграционный тест `core/ip_version_default_test.go`; `sing-box check` конфигов по умолчанию.
- [ ] 7. `docs/release_notes/upcoming.md`, `IMPLEMENTATION_REPORT.md`.
