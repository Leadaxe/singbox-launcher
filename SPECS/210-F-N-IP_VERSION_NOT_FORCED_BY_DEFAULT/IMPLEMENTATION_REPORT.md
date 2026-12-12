# IMPLEMENTATION REPORT 210

Статус: реализовано в ветке `feat/210-ip-version` (база — origin/develop с пресетом `tg-ipv6`, контракт 1.1.217 → 1.1.218).

## По пунктам

- **Т1.** `ipv6_enabled`: умолчание `true`, `#on_change` снят, подсказка переписана.
- **Т2.** `dns_strategy`, `resolve_strategy`: умолчание пусто, первый вариант «Not set (default)». Ключ `strategy` не пишется: `config.dns` и общее правило `resolve` — map-spread `#if` с `#notEmpty` (расширение движка не понадобилось). Вкладка DNS показывает подписи вариантов и выбирает пустое значение (раньше брала сырые значения и пустое пропускала).
- **Т3.** `force_ipv4` (bool, true, «IPv4 only») у `russian`, `ru-inside`, `games`: DNS-правило `ip_version: 6` → `predefined` `NOERROR` и `resolve` + `ipv4_only` перед правилом пресета, только по доменным наборам. У `russian` одиночный `dns_rule` переведён в `dns_rules` [пустой IPv6-ответ, правило к Yandex DNS] — иначе пустой ответ стоял бы после правила к серверу и не срабатывал. У `ru-inside` и `games` появилось DNS-правило → на вкладке DNS у них появляется строка пресета.
- **Т4.** Поля стратегии в редакторе правил нет; не добавлялось. Правило пользователя с `resolve` + `strategy` (сырым JSON) попадает в конфиг ниже общего `resolve`, общий его не перебивает (проверено тестом).
- **Т5.** Хранение смешанное (`dns_strategy` хранится всегда после сохранения мастера, `resolve_strategy`/`ipv6_enabled` — после построения строки или каскада) → одноразовый перевод при разборе файла состояния, отметка — необязательный `meta.migrations` (Save пишет полный список), без подъёма версии схемы. Запись в журнал.
- **Т6.** `vars.json` — новые смыслы трёх переменных; `force_ipv4` — в заметках `presets.json` (шапка `vars.json` исключает переменные пресетов); корпус `on_change/multiple_targets` — только `_comment`; контракт 1.1.218, строка в README, §213 в `TASKS_LXBOX.md`, `go generate ./contract/...`.

## Проверка

- `TestIPVersionNotForcedByDefault` (`core/ip_version_default_test.go`): файл состояния → `state.Load` → путь сборки без мастера → `config.json` по настоящему шаблону; критерии 1–5, Т4, бэкап туда-обратно.
- `sing-box check` (ядро `1.14.7-lx.1` из `sing-box-lx`) конфигов по умолчанию без FakeIP и с FakeIP — принят.
- Золотые конфиги шаблона перегенерированы (`-update`), разница — только ожидаемая.
- Раннер корпуса контракта (`TestContractCorpusTemplate`, `TestContractCorpusDeps`), `TestPortableVarsMatchRegistry`, `TestCanonical*`, golden build — проходят.

## Не сделано / оставлено

- Описание `on_change` в `contract/docs/TEMPLATE_LANG.md` по-прежнему иллюстрируется примером с `ipv6_enabled` — как пример языка он верен, правка не делалась.
- Подсказка строки пресета на вкладке DNS берёт первое DNS-правило — у `russian` теперь это пустой IPv6-ответ, а не правило к Yandex DNS.
