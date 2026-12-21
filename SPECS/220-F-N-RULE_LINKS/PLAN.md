# PLAN 220

1. Контракт: BACKUP.md §12, `schema/rules_file.schema.json`, корпус
   `corpus/rule_link/`, VERSION, строка в README, параграф в TASKS_LXBOX.
2. `core/backup/rules_link.go` — кодек ссылки, разбор файла правил, план
   импорта (путь записи бэкапа: `readRuleBody`, `decode10Rule`), сборка файла
   для ссылки; `core/rule_link_fetch.go` — скачивание по https с пределами.
3. UI: `ui/configurator/tabs/rule_link_dialogs.go` — окна вставки,
   предпросмотра и «Copy as link»; кнопки в `rules_tab.go`; перенос в модель
   через `LegacyCustomRulesFromRules` → `PersistedCustomRuleToRuleState`.
4. Строки — `bin/locale/ru.json`; заметки — `docs/release_notes/upcoming.md`.
