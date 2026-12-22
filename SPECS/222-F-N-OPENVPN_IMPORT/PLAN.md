# PLAN 222

Код начинается после ответа владельца на вопросы SPEC §8.

1. **Контракт.** Запись `openvpn-client.json`, вид источника, пространство `ovpn` в схемах, коды, словари, корпус тела и формы; `go generate ./contract/...`; `VERSION`, `README.md`, `TASKS_LXBOX.md`, `docs/MAPPER_ENGINE.md`, `docs/BACKUP.md`.
2. **Разбор.** Лексер пространства `ovpn` в `core/config/linkmap` (без имён схем и директив в коде), предикат опознания; вид тела в `core/config/subscription`; происхождение `ovpn` в материализации и пересборке.
3. **Импорт.** `ovpn` в фильтрах `ui/configurator/tabs/source_tab.go` и `folder_add_nodes.go`; поле добавления и Source; переход в форму при нехватке логина или файла.
4. **Форма.** Многострочное поле, кнопка From file…, Backup servers, Load .ovpn file… в `ui/configurator/dialogs`; подписи в `business/node_form_labels.go`; `bin/locale/ru.json`. Вкладка узла берёт ту же форму.
5. **Проверка.** Раннеры корпуса по имени, `sing-box check` на телах корпуса, сборка, живой проход.
6. **Документы.** `docs/Protocols.md` и `.ru.md`, `docs/ARCHITECTURE.md`, `docs/release_notes/upcoming.md`.
