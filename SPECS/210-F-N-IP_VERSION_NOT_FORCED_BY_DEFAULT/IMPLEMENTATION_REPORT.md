# IMPLEMENTATION REPORT 210

Статус: реализовано в ветке `feat/210-ip-version`, входит в 2.4.10 (база — origin/develop с пресетом `tg-ipv6`, контракт 1.1.217 → 1.1.218).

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

## Доработка после приёмки (12.12.2026)

- «Не задано» у `dns_strategy` хранится явной пустой строкой, когда шаблон предлагает пустой вариант (запись вкладки DNS перед сохранением). Раньше ключ снимался, и место «не задано» занимал дубль `dns.strategy` (из старого состояния или импорта бэкапа) или значение из бэкапа.
- Дубль `dns.strategy` читается только при отсутствии ключа (сборка конфига уже так делала; то же в общем разборе DNS).
- Перевод Т5 пишет `dns_strategy` = пустая строка вместо снятия ключа; `resolve_strategy` по-прежнему снимается (дубля у него нет).
- Мастер дубль не сохраняет: раздел DNS состояния при сохранении собирается заново без `strategy`. Дубль живёт в несохранённом старом состоянии и после импорта бэкапа.
- Тест идёт путём вкладки DNS: выбор «не задано» при дубле `prefer_ipv6` → сборка без `dns.strategy`; бэкап с «не задано» → восстановление на профиль с `ipv4_only` (и тем же дублем) → «не задано», в конфиге поля нет.

## Версия IP у своего правила (решение владельца 12.12.2026)

- Окно правила, вкладка DNS: галка «Force IPv4 (drop AAAA)» заменена на том же месте списком «IP version»: Not set (default) / IPv4 only / IPv6 only / Prefer IPv4 / Prefer IPv6. Как галка, список недоступен в режиме Fixed IP; от Dedicated server и Block HTTPS не зависит (и раньше не зависел).
- Хранение: в памяти `RuleDNS.Strategy`; в файле состояния и бэкапе — поле записи `resolve.strategy`, как у L×Box (`RuleResolve`, `strategy` нет — не задано). При `ipv4_only` пишется и `dns.forceIpv4: true` для сборок без `resolve.strategy`. Сохранённый `dns.forceIpv4` без `resolve.strategy` читается как `ipv4_only`. Прочие ключи `resolve` L×Box лаунчер не читает и не пишет (как и раньше).
- Сборка: перед правилом маршрута — `resolve` с тем же условием (ключи действия сняты) и `strategy`; правила идут парой (снимаются вместе). `ipv4_only` — пустой ответ на запрос IPv6 (`ip_version: 6`, как галка), `ipv6_only` — на запрос IPv4 (`ip_version: 4`), по доменным условиям через то же DNS-зеркало. `prefer_*` — только `resolve`. В DNS-правила `strategy` не пишется.
- Следствие: у правил с включённой галкой теперь добавляется `resolve` `ipv4_only` перед правилом маршрута (так задано для «IPv4 only»); корпус `rule_tree` (два случая с галкой) дополнен этим правилом.
- Контракт 1.1.219: BACKUP.md §2 (строка `resolve`), backup.schema.json (`rule.resolve.strategy`), README, TASKS_LXBOX.md §214.
- Debug API: `POST /state/rules` встраивал `state.Rule`; у записи теперь свой разбор JSON, который перекрыл бы поле `enabled` запроса — разбор запроса сделан явным.
- Тест `TestIPVersionNotForcedByDefault/rule_ip_version`: ipv6_only / ipv4_only / prefer_ipv6 / не задано, сохранённая галка, запись `resolve.strategy` + `dns.forceIpv4`, бэкап туда и обратно.

## Перевод Т5: prefer_ipv4 всегда «не задано» (12.12.2026)

- Случай с живого профиля: `dns_strategy` и `resolve_strategy` = `prefer_ipv4`, `ipv6_enabled` нет (старое умолчание false). Первая версия перевода считала это ручным выбором и оставляла.
- Новое правило: `prefer_ipv4` → «не задано» при любом `ipv6_enabled`; `ipv4_only` → «не задано» при выключенном или отсутствующем `ipv6_enabled`; `ipv6_enabled=false` снимается. Отсутствующий `ipv6_enabled` после перевода остаётся без ключа — галка включена умолчанием шаблона (`true`), тест это проверяет по адресу туннеля.
- Отметки: `ip_version_not_forced` (как было) и новая `ip_version_prefer_ipv4_unset`. Файл без отметок получает полный перевод; файл с одной старой отметкой (сохранён сборкой с первой версией) — только шаг про `prefer_ipv4`, его `ipv4_only` и `ipv6_enabled` уже переведены и дальше считаются выбором пользователя. Несохранённые профили отметки не имеют — к ним применяется новое правило целиком.
- Удалённые машины: их `wizard_states/remote/<id>/state.json` читается тем же `state.Load` (сборка конфига машины, обновление подписок и наборов, Debug API, окно мастера) → `parseWithContextSniffed` → `applyStateMigrations`; другого пути чтения состояния нет.
- Фикстура `v7_roundtrip.json` / `v8_roundtrip.json`: значение `dns.strategy` сменено с `prefer_ipv4` на `prefer_ipv6` — фикстура проверяет перевод v7→v8 байт в байт, а `prefer_ipv4` теперь снимал бы новый перевод.
- Тесты: `existing_prefer_ipv4_ipv6_absent`, `old_migration_mark`.

## Стратегия resolve в пресете Traffic Processing (12.12.2026)

- Шаблон: переменная `resolve_strategy` снята из секции Network и объявлена в vars пресета `traffic-processing` сразу после `resolve_enabled`: enum, умолчание "", варианты «Not set (default)» / prefer_ipv4 / prefer_ipv6 / ipv4_only / ipv6_only, `#enable: ["@resolve_enabled"]`, подпись «Resolve strategy». Тело правила resolve не менялось (`@resolve_strategy` теперь берётся из пресета — локальная сильнее глобали). В Network остались auto_detect_interface, bind_interface, mtu_align, route_final.
- Перенос (по образцу отменённого коммита с переносом в пресет, без Auto): `state.MoveResolveStrategyToPreset` — при каждом чтении состояния после перевода версии IP; при импорте бэкапа — `importRootResolveStrategy` до `importVars`, с правилом Т5 по `ipv6_enabled` файла. Корневой ключ снимается всегда; в записи пресета своё значение сильнее. В `portable_vars` имя снято, в реестре `portable: false` — экспорт его не пишет.
- Золотые конфиги не изменились (умолчание то же — «не задано»).
- Тест `resolve_strategy_preset`: значение пресета → strategy общего resolve; «Not set» — без ключа; старое состояние с корневой prefer_ipv6 → значение в пресете, route и dns те же, корневой ключ не пишется; бэкап с корневой ipv6_only → в пресете, с prefer_ipv4 → «не задано», экспорт корневое имя не пишет. Подтесты explicit и backup переведены на значение пресета.
- Контракт 1.1.220: registry/vars.json (терпимая форма), registry/presets.json (переменная пресета), README, TASKS_LXBOX.md §215.
- l10n: орфан «Force IPv4 (drop AAAA)» снят из ru.json; подписи списка версии IP в окне правила — прямые `locale.T("…")` литералы (проверка видит их). l10n_check, hardcoded_check, paths_guard — проходят.
