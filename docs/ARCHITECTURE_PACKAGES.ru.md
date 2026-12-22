# Инвентарь по пакетам

**🌐 Язык**: [English](ARCHITECTURE_PACKAGES.md) | Русский

> Спутник **[ARCHITECTURE.ru.md](ARCHITECTURE.ru.md)** (§8). По одной строке
> ответственности на пакет плюс ключевые файлы с однострочным назначением,
> сгруппированные по слоям L0–L7. Отражает **текущую** раскладку файлов после
> [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) (разбиения монолитов уже внедрены). Тестовые файлы (`*_test.go`) в
> пофайловых списках опущены.

Легенда заголовков слоёв совпадает с ARCHITECTURE.ru.md §2.

---

## L0 — platform (`internal/platform`)

**Ответственность:** абстракция ОС за одним интерфейсом — sleep/wake, HWID-информация
об устройстве, перечисление процессов, чистка призрачных WinTun-адаптеров,
канонические геттеры путей файловой системы. Файлы с платформенными тегами
(`*_darwin.go`/`*_linux.go`/`*_windows.go`/`*_stub.go`); импортов вверх нет.

| Файл | Назначение |
|------|---------|
| `platform_common.go` | Общие геттеры путей (config.json, wizard_template.json, `bin/wizard_states`, rule-sets, subscriptions) — единый источник истины о раскладке файловой системы. |
| `platform_darwin.go` / `platform_linux.go` / `platform_windows.go` | Корни путей по ОС, особенности трея и Dock, отправка console-ctrl (Windows). |
| `power_darwin.go` / `power_linux.go` / `power_windows.go` / `power_stub.go` | Подписка на события sleep/wake (IOKit / logind DBus / WM_POWERBROADCAST) плюс состояние `IsSleeping`/`PowerContext`; заглушка — no-op. |
| `device_info_darwin.go` / `_linux.go` / `_windows.go` | Извлечение HWID (sw_vers / `/etc/os-release` / wmic), кешируется на процесс. |
| `proclist.go` + `proclist_darwin.go` / `_linux.go` / `_windows.go` | Кросс-платформенный интерфейс перечисления процессов и `ProcessEntry` (пикер профайлера трафика). |
| `wintun_cleanup.go` / `wintun_cleanup_other.go` | Общие константы режимов чистки призрачных адаптеров и чистый предикат `ghostTunDecision` (платформонезависимый, покрыт юнит-тестами). |
| `wintun_cleanup_windows_device.go` | [SPEC 065](../SPECS/065-B-C-CLEANUP_GHOST_WINTUN_ADAPTERS/SPEC.md): перечисление устройств через SetupAPI и `DIF_REMOVE` фантомных адаптеров. |
| `wintun_cleanup_windows_nla_profiles.go` / `_nla_sigs.go` | Чистка сетевых профилей и сигнатур NLA. |
| `wintun_cleanup_windows_syscall.go` | Ленивые привязки DLL и константы GUID, общие для файлов чистки. |
| `fs_unix.go` / `fs_windows.go` | Хелперы атомарной записи и fsync по ОС. |
| `dock_handler.go` / `dock_handler_stub.go` | Скрытие иконки в Dock на macOS; на остальных — заглушка. |
| `privileged_darwin.go` / `privileged_stub.go` | Привилегированное исполнение на macOS через AEWP ([SPEC 137](../SPECS/137-F-C-CLASSIC_TUN_ROOT_OWNED_CORE/SPEC.md)): старт TUN с root-owned копии ядра через `env -i` и постоянное тело `sh`, лог ядра `/Library/Logs/sing-box-lxd/classic.log` (каталог root, файл пользователя лаунчера `0600`), который готовит и ротирует то же тело (137.1), kill / pkill по абсолютным путям без шелла, флаг времени жизни авторизации `privilegedAuthReuse`; на остальных — заглушка. |
| `elevation.go` / `elevation_windows.go` / `elevation_other.go` | **[SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md).** `IsElevated` (`TokenElevation` или членство в Administrators, один раз на процесс), `ElevationAsksOtherAccount`, `AdminCleanupTasks`; `RunElevated` — `ShellExecuteExW` `runas`, возвращает `*ElevatedProcess` (pid, `Wait`, `Close`; его берёт [SPEC 141](../SPECS/141-F-C-DAEMON_MODE_WINDOWS/SPEC.md)), `ErrElevationCancelled`; `WaitForProcessExit` для `-handoff`. Вне Windows: `euid == 0` и «not supported». |
| `autostart.go` / `autostart_windows.go` / `autostart_other.go` | **[SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md) §8.** Значение `HKCU\…\Run\singbox-launcher`: формат `"<exe>" -tray [-start]` и разбор (общий файл), чтение/запись/удаление в реестре (Windows). |
| `singbox_exec_path.go` | Разрешение пути к исполняемому файлу sing-box: `SINGBOX_LAUNCHER_CORE` → `DataDir/bin` → `AppDir/bin` → `PATH` ([SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md) §3.3; порядок единый для всех платформ, `PATH` теперь последний везде — раньше был первым и только на Linux). |

### `internal/paths` ([SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md))

**Ответственность:** раскладка данных AppDir/DataDir/LogDir — лист-пакет (только
stdlib и `internal/constants`), лежит **ниже** `internal/platform` (тот его
импортирует), поэтому доступен из `main`, тестов и любого слоя без циклов.

| Файл | Назначение |
|------|---------|
| `paths.go` | Типы `AppDir`/`DataDir`/`LogDir`/`Mode`/`Layout`, `Resolve` (env → маркер `portable.txt` → детект legacy → платформенный дефолт), `AppDirUserWritable` (проба + защищённые каталоги Windows, [SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md) §7), `Layout.Handoff` / `ParseHandoff` (`-handoff`), `ProbeWritable`, `Executable` (`EvalSymlinks`), `IsAppBundle`, `Layout.LogLine()`, `PathsInfo` (блок для Settings/`-paths`/`/debug/paths`). |
| `copytree.go` | `CopyTree` — общий копировщик для миграции и переключателя Portable: временный `dst.migrating`, нормализация прав владельца (rwx/rw), пропуск нечитаемого со счётчиком, атомарное продвижение переименованием. |
| `migrate.go` | `MigrateLegacyData` — копирует `AppDir/bin` → `DataDir/bin` при первом старте, если раскладка system/env и `state.json` есть только в унаследованном месте; маркер `.migrated_from` пишется последним. |
| `switch.go` | `SwitchToPortable` / `SwitchToSystem` / `SystemDefault` для чекбокса Portable в Settings → Storage; `MovedBinPrefix` для остатков неудачного переключения. |
| `purge.go` | `BuildPurgePlan` / `ExecutePurge` для диалога «Remove all data…» и `-purge-data [-yes]`: что считается данными, а что поставляемым и не удаляется, поиск остатков, подсчёт байт/файлов; остатки под AppDir, куда процесс писать не может, — `NeedsAdmin` (пропуск, [SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md) §6). |

---

## L1 — shared-internal (листовые утилиты)

Каждый пакет самодостаточен и ни от чего не зависит (либо зависит только от `debuglog`/`constants`).

| Пакет | Ответственность | Ключевые файлы |
|---------|----------------|-----------|
| `internal/constants` | Константы уровня приложения (имена файлов, пины ядра и шаблона, строки UA, лимиты). | `constants.go` |
| `internal/debuglog` | Уровневое логирование (Off/Error/Warn/Info/Verbose/Trace), опциональный in-memory sink для вьюера логов, хелперы замера времени. | `debuglog.go`, `close.go` |
| `internal/locale` | i18n: английский встроен, внешние/удалённые JSON по языкам, поиск `T`/`Tf` с фоллбэком на английский. | `locale.go`, `settings.go` |
| `internal/traffic` | Развязанный профайлер трафика (только stdlib): сшивка Clash-поллера и хвоста лога (хвост умеет следовать за меняющимся путём — `StartFollowing`, [SPEC 137](../SPECS/137-F-C-CLASSIC_TUN_ROOT_OWNED_CORE/SPEC.md).1), кольцевой буфер, запись сессий, атрибуция по процессам. | `profiler.go`, `session.go`, `types.go`, `clash_connections.go`, `logtail.go`, `parser.go`, `http_client.go`, `singleton.go`, `inode_unix.go`/`inode_windows.go` |
| `internal/outboundutil` | Единый источник истины для маппинга литералов `reject`/`drop` → `action`/`method` правила (общий для сборки и UI). | `outbound.go` |
| `internal/srstag` | Контент-адресуемая генерация имён локальных SRS-файлов (`name-<hash8>`) для дедупликации. | `srstag.go` |
| `internal/urlsafe` | Allowlist URL-схем для кликабельных элементов (http/https/tg разрешены; javascript/file/data заблокированы). | `url.go` |
| `internal/urlredact` | Вырезание userinfo и чувствительных query-параметров из URL перед логированием. | `urlredact.go` |
| `internal/textnorm` | Нормализация UTF-8 и отображаемых символов в тегах прокси (например `❯ → >`), удаление ANSI. | `proxy_display.go`, `stripansi.go` |
| `internal/ctxutil` | Хелпер контекста, учитывающий сон системы. | `sleep.go` |
| `internal/process` | Тонкая обёртка над списком процессов для рантайм-проверок. | `process.go` |
| `internal/wizardsync` | Предикаты слияния GUI→модель без Fyne (`GuiTextAwaitingProgrammaticFill`, `FinalOutboundSelectReadLooksStale`) — тестируются без CGO/GL. | `guards.go` |
| `internal/dialogs` | Общие примитивы диалогов, не зависящие от `ui` (кастомный диалог, диалог неудачной загрузки, авто-скрывающееся уведомление, диалог «команда + Retry», список действий со строкой статуса — `ShowActions`, [SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md)). | `dialogs.go` |
| `internal/lxdclient` | mTLS-клиент демона `sing-box lxd` ([SPEC 096](../SPECS/096-F-C-DAEMON_CORE_ENGINE/SPEC.md)/097): вызовы admin REST, пиннинг сертификата (никогда не опционален), разбор одноразовых приглашений (`адрес#отпечаток#код`), клиентская идентичность на машину, определение канала, чтение телеметрии хоста и clients-info. Без состояния приложения. | `client.go`, `identity.go`, `invite.go`, `host.go` |
| `internal/daemonpb` | Сгенерированные protobuf/gRPC-стабы протокола демона `sing-box lxd`, вендорятся из форка sing-box-lx скриптом `scripts/sync_daemonpb.sh` (ревизия в `SYNC_REV`); руками не правятся. | `started_service*.pb.go`, `managed_service*.pb.go` |
| `internal/emojitag` | Эмодзи в именах узлов: поиск (флаг — пара regional indicator) и сборка/переключение OR-регулярки по ним; общий для пикера флагов Направления и окна фильтров серверов. | `emojitag.go` |
| `internal/jsonfmt` | Печать JSON в компактном каноне (короткие контейнеры в строку, длинные — по элементу на строку; порядок ключей сохраняется) и `StripComments`. | `jsonfmt.go`, `comments.go` |
| `internal/nodewarn` | Предупреждения узла на языке пользователя, один текст на все поверхности: тексты из реестра контракта (`registry.WarningText`), знаки, подзаголовки, тултип, Fyne-секция и инфо-иконка. Зависит от `core/state`, `core/config/registry` и Fyne. | `nodewarn.go`, `section.go`, `info_icon.go` |

> Замечание: и `internal/dialogs`, и `internal/fynewidget` зависят от Fyne.
> `dialogs` отнесён сюда как листовая утилита (без внутренних перекрёстных
> зависимостей); `fynewidget` отнесён к L7 как пакет виджетного яруса. Оба
> переиспользуются во всех слоях UI.
> `internal/nodewarn` тоже не листовой: он импортирует Fyne, `core/state` и
> `core/config/registry`; он здесь, потому что общий для всех слоёв UI.

---

## L2 — core-domain (состояние + сборка + конфиг + шаблон)

Чистый домен. Ни Fyne, ни `AppController`.

### `core/state` — схема состояния, загрузка/сохранение, миграции

**Ответственность:** канонический `State` (Sources с материализованными `nodes[]` /
Directions / Rules / DNS / Vars / WARP), загрузка v2–v10 с миграцией вперёд, атомарное
сохранение (всегда v10), read-only легаси-проекция `ParserConfig`, ULID и идентичность,
слияние узлов подписки.

| Файл | Назначение |
|------|---------|
| `state.go` | Корневая структура `State` (идентичность + канонические `Sources`/`Directions`/`Rules`/`Vars`/`DNS`/`WarpAccounts` + read-only легаси-проекция `ParserConfig`) и хелперы доступа. |
| `sources_v7.go` | Каноническое дерево источников: `Source` (плоский юнион с дискриминатором `kind`: server / chain / auto / folder / subscription), `Node`, `NodeLink`, `Origin`, `TagPolicy`, `SubMeta`. |
| `subscription_identity.go` | `SubscriptionIdentity`: user agent, HWID и модель устройства, которыми подписка представляется провайдеру. |
| `subscription_merge.go` | `MergeSubscriptionNodes` / `MergeFolderNodesFromSubscription`: слияние свежего разбора в материализованные `nodes[]` по сырому тегу; недостоверный ответ `nodes[]` не трогает. |
| `node_enabled.go` | Единый сеттер «включить/выключить узел» и хранимая причина, когда узел выключило приложение, а не пользователь (`SetCoreRejected`). |
| `authored.go` | `Node.Authored` (тело узла — авторское) и `MigrateLegacyOriginKinds`. |
| `tags.go` | `TakenRootTags` / `UniqueTag`: занятость корневого пространства финальных тегов. |
| `nodelink_normalize.go` | Терпимое чтение `NodeLink`, записанных старыми сборками; `NormalizeNodeLinks`, `NodeLinkFinalTag`. |
| `rule_order.go` | Числовая ось порядка правил ([SPEC 106](../SPECS/106-F-C-PRESET_MODEL_UNIFICATION/SPEC.md)): ленивый сдвиг до первой дырки, re-seed несортируемых (номер шаблона, если в записи нет `vars.move_enabled`), нормализация состояний, записанных до появления оси. |
| `rule_types.go` | `Rule` (kind = preset/inline/srs), тело — правило sing-box как есть; `DecodeBody` и конструкторы. |
| `rule_tree.go` | Тело правила как дерево условий (простое или `type: logical`). |
| `rule_tags.go` | `RuleTags`: одна раздача тегов собственных наборов правил на сборку и миграцию ссылок на теги. |
| `rule_set_options.go` | `RuleSetOptions`: кто качает `.srs` и как часто он обновляется. |
| `rule_identity.go` | Чистая функция `StableRuleID` (preset→Ref, inline/srs→очищенное имя); идентичность вычисляется, а не хранится. `CarryRuleMetadata` / `CarryDNSRuleMetadata`. |
| `record_vars.go` | Переменные записей шаблонных DNS-серверов и пресетов правил; `SeedDNSTemplateCatalog`. |
| `record_clone.go` | `CloneRule` / `CloneDNSServer` / `CloneDNSRule` для тех, кто уносит записи за пределы состояния (экспорт бэкапа). |
| `dns_options.go` | Записи DNS: дискриминатор kind (template/preset/user) и `body` (state v8; плоской формы v6 с собственными Marshal/Unmarshal больше нет). [SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md): `TemplateCatalog` (засевает `SeedDNSTemplateCatalog` в `record_vars.go`), `DNSServerHolders` (кто держит сервер, `used_by` контракта). |
| `sync_dns.go` | `SyncDNSOptionsWithActivePresets` (идемпотентное добавление и удаление DNS-записей пресета при переключении правила). |
| `save.go` | Память→диск: `marshalDisk` (раскладка v10, только канонические поля; `ParserConfig` не читается), `keepPreV9File` (`.vN.bak` перед первой перезаписью в v10), атомарные fsync+rename, бэкап [SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md); `MarshalV8` для отладочных поверхностей. |
| `schema_gate.go` | `SchemaVersionOfFile` / `CheckSchemaCompatible`: мажор схемы без загрузки и миграции. |
| `window_save.go` | `SaveOver`: Save Конфигуратора поверх файла, который изменился после чтения окном. Свежие загрузки подписок и вердикты ядра берутся из файла, остальное из окна; третья точка — `SourcesBase`, записи, какими их прочитало окно. |
| `update.go` | Единственный вход записи файлов состояния: `Update`/`UpdateOrCreate` (чтение → правка → атомарная запись под блокировкой пути), `WriteFile` для копии байтами; порядок захвата блокировок и что нельзя звать из мутатора. `Save` берёт ту же блокировку. |
| `load_router.go` | `Load`/`Parse`: определение схемы (top-level против `meta.version`), маршрутизация в `parseV8` (v8+), миграцию документа v7 или парсеры v6/v5/v2-v4. |
| `disk_v8.go` | `diskStateV8` (форма записи: `meta`, `sources`, `directions`, `rules`, `vars`, `dns`, `warp`), `SchemaVersionV10` / `SchemaMetaV10`, `parseV8`. |
| `disk_v8_flat_identity.go` | Терпимое чтение ранних файлов v8 с плоскими ключами идентичности подписки. |
| `disk_v7.go` | Константы v7; файл v7 читает `migration_v7_to_v8.go`. |
| `disk_v6.go` | Константы v6, `MetaSection`, типы аккаунтов WARP. |
| `load_v6.go` | `parseV6Legacy`, фоллбэк `legacyDevDNSToOptions` и `legacyCustomRulesFromV6` / `RebuildLegacyRuleView` (вывод легаси-представления). |
| `load_v5.go` | `parseV5Legacy` и `deriveV6FromLegacy` (добивание BUG1 для headless-путей). |
| `load_v2_v3_v4.go` | `parseLegacyAndMigrate` (v2/v3/v4 → v5 → канонический). |
| `load_normalize.go` | `normalizeNilSlices`, `sanitizeOutboundRefs` (выбрасывает записи с недопустимым для позиции `ref`), `normalizeNodeRecordFlags`. |
| `sync_to_legacy.go` | `syncLegacyFromCanonical` (путь Load: заполняет read-only проекцию `ParserConfig` из `Sources`/`Directions`). |
| `adapter_source.go` | `Source.ToProxySourceV4`: канонический источник в форме, которую читает конвейер сборки. |
| `connections.go` | `ConnectionsSection` и `adoptConnectionsV6`: приватная форма `connections` схем v2–v6, её читают только парсеры и миграция; `adoptLegacyDirections` переносит ключ `outbounds`, оставшийся от версий до [SPEC 104](../SPECS/104-F-C-LAUNCHER_CHANNELS_MODEL/SPEC.md). |
| `connections_helpers.go` | `buildTagSpecFromLegacy` для перевода легаси → канон на Load. |
| `migration_v7_to_v8.go` | `migrateV7DocToV8` — проход v7 → v8 по сырому документу. |
| `migration_v6_to_v7.go` | `migrateLegacyStateToV7`: разовая миграция v2–v6 → v7 в восемь шагов (материализация узлов, цепочки, детуры, свёртки, переименования, зачистка). |
| `migration_hooks.go` | `SetMigrationHooks`: хуки парсера и эмиттера, нужные миграции без цикла импорта. |
| `migration_legacy_source.go` / `migration_legacy_v4_proxy.go` | Входы миграции: легаси-поля источника v6 и форма `parser_config.proxies[]` схем v2–v4. |
| `migration_raw_cache.go` | `readLegacyRawBody` / `legacyRawPath` — только чтение упразднённого кэша `bin/subscriptions/<id>.raw`, нужно лишь миграции v6 → v7. |
| `migration_report.go` | `MigrationReport`: все потери миграции одним списком предупреждений; сохраняется и показывается пользователю. |
| `migration_v5_to_v6.go` | Хелперы v5→v6 (эвристика kind в `migrateCustomRule`, `migrateDNS`). |
| `legacy_migration.go` | Миграция v2/v3/v4→v5 (`migrateV4ToV5`, `migrateLegacySources`). |
| `legacy_types.go` / `legacy_v4.go` | Легаси-типы v4 в памяти и на диске (прослойки только на чтение). |
| `source_fold_migrate.go` / `auto_mode_migrate.go` / `node_warnings_migration.go` | Разовые проходы загрузки: старые флаги подписки → свёртка, `auto.mode` → форма v10, пересчёт кодов предупреждений узлов. |
| `diff.go` | Обнаружение изменений: `CacheStale` (влияние на парсер) / `ConfigStale` (влияние на шаблон). |
| `ulid.go` | Монотонный генератор ULID в Crockford-base32. |
| `provider_announce.go` | Разобранные announce-заголовки ([SPEC 061](../SPECS/061-F-C-SUBSCRIPTION_HEADER_PROTOCOL/SPEC.md)): статус HWID-привязки, лимит устройств. |

### `core/snapshot`

**Ответственность:** сборка «только на чтение» шаблона + состояния + кеша + конфига в один JSON для диагностики и bug-report'ов.
- `snapshot.go` — `Snapshot.Build`: обход спецификаций файлов, обработка отсутствующего и битого JSON, отчёт `Files`/`Missing`/`Errors`.

### `core/build` — пайплайн config-to-JSON (чистый)

**Ответственность:** `BuildConfig` оркеструет отрисовку по секциям через чистые
обработчики секций и резолверы `ResolveDNS`/`ResolveRouteTagged`/`ExpandPresetForNodes`.

| Файл | Назначение |
|------|---------|
| `build.go` | `BuildConfig`-оркестратор: валидация шаблона, `GetEffectiveConfig`, диспетчеризация по секциям, конкатенация финального JSON (чистая). |
| `sections.go` | `BuildOutboundsSection`/`BuildEndpointsSection` — отрисовка outbound'ов и endpoint'ов с маркерами парсера и обрезкой для предпросмотра. |
| `format.go` | Хелперы отступов и форматирования JSON (`Indent`, `FormatSectionJSON`). |
| `dns_merge.go` | `MergeDNSSection` — наложение DNS-серверов, правил, final и strategy поверх DNS шаблона; вырезание полей, нужных только визарду. |
| `route_merge.go` | `MergeRouteSection` — наложение `final` и `default_domain_resolver` на route шаблона; правила добавляет `mergePresetsIntoRouteNamed`. |
| `preset_merge.go` | `mergePresetsIntoRouteNamed`/`MergePresetsIntoDNS` ([SPEC 053](../SPECS/053-F-C-PRESET_BUNDLES/SPEC.md)) — второй проход, добавляющий фрагменты из пресетов через резолверы; дедупликация по тегу. |
| `preset_expand.go` | `ExpandPresetForNodes` — подстановка `@vars`, вычисление `if`/`if_or`, префиксы тегов, чистка висячих ссылок rule_set → `PresetFragments`. (Единый `evalIf` — стадия 3b [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md).) |
| `preset_outbounds.go` | Раскрытие outbound'ов пресета (режимы add/update, [SPEC 055](../SPECS/055-F-C-PRESET_OUTBOUNDS/SPEC.md)/057). |
| `resolve_dns.go` | Чистый резолвер `ResolveDNS`: сведение template/preset/user DNS с метаданными Active/Enabled/Locked. |
| `resolve_route.go` | Чистый резолвер `ResolveRouteTagged`: сведение маршрутизации preset/inline/srs из `state.Rules`. |
| `resolve_outbounds.go` | Резолвер outbound'а по записи (слияние `Ref`/`Updates`, [SPEC 057](../SPECS/057-R-C-OUTBOUNDS_PRESET_BINDING/SPEC.md)/058). |
| `rules_pipeline.go` | Хелперы пайплайна порядка правил, общие для разрешения маршрутов. |
| `sync_outbounds.go` | `SyncOutboundsWithTemplate` (adopt-on-first-sync; жизненный цикл outbound'ов, привязанных к пресетам). |
| `migrate_outbounds_spec058.go` | `MigrateOutboundsToReferencedShape` — одноразовая миграция outbound'ов v5→v6. |
| `outbound_diff.go` | Хелпер `OutboundFieldDiff` (вычисление USER-патча для диалога правки). |
| `outbound_graph_sanitize.go` | **Финальный проход по графу зависимостей.** Один обход всех видов рёбер (участник группы / detour / позиция цепочки) до фикспойнта: висячие ссылки, кольца через рёбра разных видов, опустевшие группы, `default` вне состава и инварианты цепочек, которые ядро проверяет только на `run`. Деградирует один элемент с warning, вместо того чтобы отдать ядру конфиг, который оно отвергнет целиком. **Новый вид ребра добавляется сюда, а не четвёртой частной проверкой.** |
| `tls_transforms.go` | **[SPEC 092](../SPECS/092-F-C-TLS_ANTIDPI_TRANSFORMS/SPEC.md).** Опциональные анти-DPI TLS-преобразования (fragment / record fragment / смешанный регистр SNI) для outbound'ов первого хопа перед эмиссией. |
| `sync_dns.go` | Синхронизация списка DNS между UI-моделью и каноническим состоянием. |
| `parsed_cache.go` | Кеш разобранных узлов в памяти, используемый сборкой. |
| `secrets.go` | Материализация и редакция секретных полей во время сборки. |

### `core/config` — генерация подписка→outbound'ы и чтение конфига

**Ответственность:** оркестрация пайплайна подписка→разбор→JSON outbound'ов (трёхпроходная проверка валидности и фильтрация селекторов); чтение живого `config.json`.

| Файл | Назначение |
|------|---------|
| `outbound_generator.go` | Оркестратор `GenerateOutboundsFromParserConfig` и `GenerateSelectorWithFilteredAddOutbounds`. |
| `node_emit.go` | JSON одного узла: `GenerateNodeJSON`/`GenerateEndpointJSON`, `EmitNodeJSONsFor` (хопы, группы, сырые тела). |
| `node_detour_cycles.go` | `sanitizeNodeDetours` — кольца detour между узлами, до сборки селекторов. |
| `outbound_validity.go` | Трёхпроходный алгоритм: `buildOutboundsInfo` → `computeOutboundValidity` (топологическая сортировка, детект циклов) → `generateSelectorJSONs`. |
| `outbound_jsonbuilder.go` | `JSONBuilder{parts}` с безопасным по порядку вставки `AppendField` (заменяет связку `fmt.Sprintf`+`strings.Join`). |
| `outbound_filter.go` | Фильтрация узлов для селекторов (`filterNodesForSelector`, `FilterNodesExcludeFromGlobal`, синтетический узел expose, хелперы предпросмотра). Ключ фильтра с некорректной регуляркой отбрасывается как отсутствующий: опечатка не должна лишать пользователя всех узлов, а чинить это в `MatchesPattern` нельзя — тот же матчер обслуживает skip-фильтры подписок, где «битый = совпало всё» выбросил бы все узлы разом. |
| `direction_twins.go` | Проход 0 генератора ([SPEC 104](../SPECS/104-F-C-LAUNCHER_CHANNELS_MODEL/SPEC.md)): выкидывает выключенные Направления, разворачивает `auto` в парную группу `<tag>-auto`, содержит запасной состав пустого Направления (`[block, direct]`, умолчание — block) и предупреждение «отбор никого не поймал». Двойники существуют только на сборке: хранить их значило бы держать две сущности в ручном согласии. |
| `chain_nodes.go` | **[SPEC 110](../SPECS/110-F-C-CHAIN_MULTIHOP/SPEC.md).** Источники-цепочки превращаются в узлы здесь, когда весь пул уже загружен: позиции ссылаются на теги, окончательные только после разбора всех источников. Цепочка ссылается лишь на цепочку, объявленную ВЫШЕ, — так циклы невозможны по построению. Не прошедшая проверку цепочка не становится узлом вовсе. |
| `chain_generator.go` | Эмиссия объекта `type: chain` (позиции в порядке пакета, `strip`, `rewrite`, `idle_timeout`). |
| `chain_validate.go` | Инварианты, которые `sing-box check` не ловит (падает только `run`): ключ `strip`, который тело звена требует (`ChainUnstripRequired` — `on_hop_required` реестра, судит `nodeflow.StripBlocked`; `tls.utls` у REALITY-звена не снимается, цепочка собирается), вложенная цепочка не на позиции 0. Плюс `ChainLayerTag` — схема служебного тега `<chain>#<i>` для послойной пробы. |
| `chain_cycle.go` / `detour_group_cycle.go` | Кольца «Направление ↔ цепочка» и «узел ↔ группа, через которую он ходит»: элемент выпадает из СОСТАВА группы, а не роняет конфиг. Detour при этом **не снимается** — узел остаётся в конфиге и продолжает ходить своим переходом ([SPEC 113](../SPECS/113-F-C-AUDIT_FIXES/SPEC.md)-B: снятие ключа = тихий прямой дозвон, запрещено). Недоступная цель detour разбирается отдельно: ключ снимается с предупреждением `detour_unavailable`, узел остаётся (контракт 1.1.171). |
| `folder_replaces.go` | **[SPEC 118](../SPECS/118-F-C-STATE_V7/SPEC.md).** Разворачивание свёртки папки/подписки (`replace {mode: manual\|auto\|both, tag, auto?}`) в локальные группы на сборке — селектор, автогруппа или селектор с двойником `<tag>-auto` (тот же суффикс, что у твинов Направлений); в состоянии они не хранятся. Тег свёртки, уже объявленный Направлением, свёрткой выше или тегом шаблона, не собирается (`replace_tag_conflict`); теги построенных свёрток занимаются в счётчике финальных тегов раньше узлов, и узел-тёзка получает `-2`. |
| `outbound_share.go` | Поиск share-URI по записанному `config.json` (`GetOutboundMapByTag`, `ShareProxyURIForOutboundTag`). |
| `config_loader.go` | Чтение `config.json` (с поддержкой JSONC): группы селекторов, имя TUN-интерфейса, `experimental.cache_file`. |
| `varsubst.go` | `SubstituteParserConfigPlaceholders` — разрешение плейсхолдеров `@name` в опциях outbound'а (дефолты шаблона + override состояния). |
| `models.go` | Псевдонимы типов → `configtypes` для обратной совместимости (`config.ParsedNode` и т. п.). |

### `core/config/configtypes`

**Ответственность:** общие типы парсера в отдельном пакете, чтобы разорвать цикл импортов (`subscription` импортирует `configtypes`, а не `config`).
- `types.go` — `ParserConfig`, `ProxySource`, `OutboundConfig`, `ParsedNode`, `NormalizeParserConfig`.
- `matcher.go` — pattern/filter matching (`MatchesPattern`).

### `core/config/parser`

**Ответственность:** извлечение и нормализация блока `ParserConfig` из `config.json`.
- `factory.go` — `ExtractParserConfig`, `NormalizeParserConfig`, duplicate-tag stats.

### `core/config/registry`

**Ответственность:** читает реестр контракта (`contract/registry/*.json`) и отдаёт его санитайзеру и эмиттеру узла в разрешённом виде (`ref` подставлены, `__dialer` влит, вариантные транспорты собраны). Только загрузка и индексы; ни одной схемы по имени код не знает.
- `registry.go` — `Registry`, `Get`; `schema.go` — типы схемы тела; `load.go` — чтение файлов и подстановка `ref`; `query.go` — вопросы к реестру; `form.go` — атрибут `form` для форм узлов; `mapper.go`; `rule_conditions.go` — таблица условий для формы правила.

### `core/config/nodeflow`

**Ответственность:** ядро конвейера узла: санитайзер по реестру, тупой эмиттер и гейт сборки по версии ядра и платформе. Ветвлений `if scheme == …` нет; предупреждения идут в порядке `body.order`.
- `sanitize.go` — обход тела; `relations.go`, `constraints.go`, `implies.go`, `repairs.go`, `values.go` — его правила; `coerce.go`, `emit.go`, `gate.go` / `config_gate.go` / `group_mode_gate.go` / `fast_fail_gate.go` / `rule_core_gate.go`, `authored.go`.

### `core/config/linkmap` — движок разбора источников узла

**Ответственность:** перевести сырой текст источника (share-ссылка, элемент JSON-массива Xray, секция wg-quick `.conf`) в тело узла в форме sing-box — по таблицам `mappers.*` реестра `contract/registry`. **Имён схем и протоколов в движке нет**, и это сторожит греп-страж (`no_scheme_names_test.go`): каждое такое имя было бы второй копией правила, уже объявленного данными.

Устройство — стадии конвейера, пространство источников, порядок исполнения, обратный ход — общий документ контракта **`contract/docs/MAPPER_ENGINE.md`**; он источник истины, и здесь не пересказывается.

| Файл | Назначение |
|------|------------|
| `plan.go` | Секция, скомпилированная в план исполнения: развёрнуты `include`-блоки, подставлен `$base`, записи разложены на проход A (селекторы) и проход B, собрано множество объявленных имён параметров. Строится один раз на процесс (`Planes()`). |
| `select.go` / `detect.go` | Какая секция и какая форма ведёт этот текст — по предикатам `detect` реестра (`SelectURI`, `SelectKind`); ветка `default` с настоящим предикатом не конкурирует. |
| `space.go` | Пространство источников: собственный лексер authority (multi-port, голый IPv6, последний `@`), разбор query с сохранением порядка, адресация `json.<путь>` и `ini.<секция>.<ключ>`. |
| `exec.go` | Исполнение таблицы над одной записью: проходы A/B, `applyEntry`, наборы схемы, подпись. |
| `exec_source.go`, `exec_convert.go`, `exec_when.go` | Откуда берётся значение (userinfo, списки, `extract`), как преобразуется (`split_into`, `value_map`, `normalize`), когда запись действует. |
| `exec_defaults.go`, `exec_write.go`, `path.go` | `sets`/`implies`, `defaults` секции — последними и только в незанятый путь; спор за путь по `priority`/`merge`; пути тела. |
| `exec_each.go`, `exec_unknown.go`, `reject.go` | Секции с `each`; незнакомые параметры; отказ и его код. |
| `emit.go` | Обратный ход по ТОЙ ЖЕ таблице: `maps_to⁻¹`, `value_map⁻¹`, `sets` сопоставлением, `compose`, `emit.form_from`. |
| `parse.go` / `element.go` | Точки входа для текста и для уже разобранного объектного элемента. |
| `trace.go` | Необязательная трасса в JSON Lines (по умолчанию выключена) для механической сверки Go↔Dart диффом. |

### `core/config/subscription` — приём источников, загрузка и share-ссылки

**Ответственность:** транспорт подписок (загрузка, декодирование, метаданные), решения УРОВНЯ ДОКУМЕНТА об источнике (что становится узлом, что звеном цепочки, что группой) и обратное направление — сборка share-ссылки. Перевода источника в тело узла здесь **нет**: его ведёт `core/config/linkmap` по таблицам реестра.

| Файл | Назначение |
|------|---------|
| `source_loader.go` | Штамповка идентичности (`StampNodeIdentity`, `MakeIdentityUnique`), `MakeTagUnique`, помощники старой тег-машины для миграции. Сам разбор тела — `parse_body.go` (`ParseSubscriptionBody`). |
| `fetcher.go` | HTTP-загрузка `FetchSubscriptionWithMeta` (заголовки HWID/UA, лимит 10 МБ) и декодирование announce-заголовков. |
| `meta.go` | Разбор метаданных из заголовков и inline-`#comment` (Profile-Title, Subscription-Userinfo, интервал обновления), announce провайдера при пустом теле. |
| `decoder.go` | `DecodeSubscriptionContent` (определение base64 / JSON-массива Xray). |
| `node_parser_core.go` | `ParseNode` — три ветки: профиль Amnezia `vpn://`, движок реестра и «схема не поддержана» для текста, который не опознала ни одна секция. Плюс общие хелперы (`extractTagAndComment`, `generateDefaultTag`, `normalizeFlagTag`, `IsDirectLink` — ссылкой узла считается то, что опознаёт `detect` секции `uri` реестра, плюс контейнер Amnezia `vpn://` — skip-фильтры). |
| `node_parser_engine.go` | Единственный вход в движок: `parseURIByEngine` отдаёт `core/config/linkmap` СЫРОЙ ТЕКСТ; какая секция ведёт ссылку, решает `detect` реестра, а не список имён здесь. `ParseWGConfByEngine` / `…Hint` — пара для входа, который приезжает файлом wg-quick `.conf` (секция `mappers.conf`; вызывающий может передать имя, которого в самом тексте нет). |
| `hysteria2_ports.go` | Диапазоны multi-port hysteria2 — таблицы, нужные и обратному ходу, и hysteria v1. |
| `node_parser_amnezia.go` | Импорт профиля Amnezia `vpn://`: декодирование base64url + qCompress → контейнер WG/AWG (`last_config`) → текст wg-quick, который дальше ведёт секция `mappers.conf` ([SPEC 075](../SPECS/075-F-C-AMNEZIA_VPN_IMPORT/SPEC.md)). |
| `wgconf_text.go` | Вставленный текст конфига `[Interface]/[Peer]`: выемка блоков и узел на каждый блок (`ExtractWGConfBlocks`, `WGConfBodyToConvertedBlocks`, `WGConfBodyToURIs`). Промежуточная ссылка `wireguard://` больше не строится — блок несёт СВОЙ узел, потому что обратный перевод терял то, чего в ссылке нет по построению: код `wgconf_dns_ignored` и метку из комментария `[Peer]` ([SPEC 076](../SPECS/076-F-C-WGCONF_PASTE_IMPORT/SPEC.md), 133). |
| `xray_json_array.go` / `xray_element_engine.go` / `xray_outbound_convert.go` / `xray_protocols.go` / `xray_balancer.go` | JSON-массив Xray на уровне ДОКУМЕНТА: какой элемент становится узлом, какой звеном цепочки (`xrayChainHopFromOutbound`; звено переводит та же секция движка, что и узел), какой группой-балансером; `remarks`→Label, slug-теги, владение сервером. Сам элемент переводит движок (`parseXrayElementByEngine`). |
| `share_uri.go` | `ShareURIFromOutbound` / `ShareURIFromWireGuardEndpoint` — обратное направление: тело узла в форме `config.json` → share-ссылка (`contract/docs/MAPPER_ENGINE.md` §9). |
| `share_uri_secret.go` | `ShareURICarriesPrivateKey` — один предикат на все точки выдачи ссылки: ссылка с ПРИВАТНЫМ КЛЮЧОМ отдаётся только после явного подтверждения. Судим по телу узла и схеме, а не грепом по готовой ссылке. |
| `utf8_utils.go` | Сведённые воедино валидация и починка UTF-8 (`FixUTF8*`, `HasControlChars`) — дедупликация [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md). |
| `encoding_utils.go` | Сведённое воедино декодирование base64 в нескольких вариантах — дедупликация [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md). |

### `core/backup` — LX Backup v1 (переносимый обмен настройками)

**Ответственность:** экспорт и импорт настроек в формате, общем с мобильным
приложением LxBox ([SPEC 103](../SPECS/103-F-C-LX_SHARED_CONTRACT/SPEC.md), фаза 4). Схема — `contract/schema/backup.schema.json`,
семантика — `contract/docs/BACKUP.md`.

| Файл | Назначение |
|------|------------|
| `types.go` | Форма файла: подписки, серверы, цепочки, Направления, правила, DNS, переносимые переменные. Механизма `extensions` нет (контракт 0.11.0): файл — сериализация состояния и ничего кроме. |
| `export.go` / `export10.go` | `State` → бэкап формата 1.0 (единственный писатель с v1.6.0, D-110), **чистая функция состояния**: поля источника (skip-фильтры, detour, id, тег узла, свёртка `replace {mode, tag, auto?}`) — обычные необязательные ключи записи. Два неотличимых состояния обязаны давать байт-идентичные файлы, поэтому следов «откуда взялось» в файле не бывает. |
| `import.go` | Бэкап → `State`. Правило, чья цель здесь не существует, импортируется **выключенным**, а не теряется и не включается: включённое правило с мёртвой целью заставляет ядро отвергнуть весь конфиг. Всё, чего импортёр не понимает, отбрасывается с warning'ом и никуда не провозится — состояние после импорта неотличимо от настроенного руками. |
| `portable_vars.go` | Сгенерирован из `contract/registry/vars.json` (portable=true) и сверяется с ним тестом: разъехавшийся список либо потеряет настройку, либо утащит на чужую машину значение, которое там значит другое. |
| `file.go` | Атомарная запись с правами 0600 (в файле лежат секреты открытым текстом), потолок размера и default-deny отчёт о неизвестных ключах корня. |

---

### `core/template` — загрузка шаблона, пресеты и язык выражений

**Ответственность:** загрузка `wizard_template.json`, применение платформенных params, извлечение пресетов ([SPEC 053](../SPECS/053-F-C-PRESET_BUNDLES/SPEC.md)), подстановка `@var`/`#if` ([SPEC 067](../SPECS/067-F-C-TEMPLATE_EXPRESSIONS/SPEC.md)), валидация.

| Файл | Назначение |
|------|---------|
| `loader.go` | `LoadTemplateData`: чтение и валидация шаблона, применение params по GOOS, извлечение пресетов, возврат `TemplateData`. |
| `template_validate.go` | `ValidateWizardTemplate` (уникальность, ссылки, тело `#if`, внешний `@`-only). |
| `substitute.go` | `SubstituteVarsInJSONCanonWarnings` (обходчик в `substitute_canon.go`): единственная подстановка `@var` и walker `#if` (map-spread / array-element) для главного конфига, `on_change.set`, тел пресетов и шаблонных DNS-серверов; runtime-глобалы `@runtime.platform`/`@runtime.arch`/`@runtime.target`; `CastIntValue` (int по объявленному `type`, clamp [0, 65535]). Предупреждения возвращаются как `[]TemplateWarning{Code, Params}` ([SPEC 143](../SPECS/143-F-C-TEMPLATE_CANON_WALKER/SPEC.md)). |
| `ifexpr.go` | Формы вычисления предикатов `#if` (равенство, `#in`/`#matches`/`#not`, короткое замыкание AND/OR). |
| `vars_resolve.go` / `vars_default.go` | Разрешение переменных (`VarAppliesOnGOOS`, `ParamBoolVarTrue`) и выбор объектного `default_value` (GOOS/win7/default). |
| `preset_loader.go` / `preset_types.go` / `preset_outbounds.go` | Разбор пресетов и типы (rules / dns / outbounds / vars). |
| `cond_deps.go` | Статическое извлечение зависимостей условия ([SPEC 107](../SPECS/107-F-C-ENABLE_REACTIVE_CONDITIONS/SPEC.md)) — индекс, на котором стоит построчное обновление Settings; сам по себе часть общего контракта. |
| `preset_lite.go` | Адаптер, реализующий интерфейс `state.PresetLite` (сам интерфейс живёт в `core/state`, чтобы разорвать цикл импортов), и `PresetLiteMap` для `state.SyncDNSOptionsWithActivePresets`. |
| `rule_utils.go` | Хелперы правил (`HasOutbound`, `GetDefaultOutbound`, `CloneRuleRaw`). |

### `core/corereject`

**Ответственность:** чистый разбор отказа ядра: по тексту ошибки ядра и финальным тегам собранного конфига говорит, назван ли узел и какой. Две формы: ошибка outbound'а с тегом и ошибка декодирования конфига. Ни файлов, ни состояния, ни UI.
- `parse.go` — `Parse`, `TagsOf`; `decode.go` — `ParseSent`, `SentConfigFromJSON`.

### `core/certpin`

**Ответственность:** закрепление и диагностика сертификата узла: TCP+TLS к `server` узла, отпечаток листа `pin-sha256:<base64 SHA-256 от SPKI>`; класс ошибки сертификата, присланная сервером цепочка, докачка издателя по AIA.
- `certpin.go` — `Fetch`, `FetchChain`, `PinOf`; `diagnose.go` — `ClassifyText`, `Diagnose`, `FetchIssuer`.

### `core/netiface`

**Ответственность:** перечисляет сетевые интерфейсы машины для исходящего аплинка (`bind_interface` / `default_interface`) и выбора LAN; нужен и выпадашке UI, и проверке сохранённого значения на сборке. Отличает свои туннели от чужих.
- `interfaces.go` — `List`, `Exists`, `Fitness`, `ListLANCandidates`, `FromRemote`; `own_tun.go`; `friendly_darwin.go` / `friendly_other.go` — понятные имена.

### `core/warp`

**Ответственность:** регистрирует аккаунты Cloudflare WARP (пара ключей создаётся на устройстве, наружу уходит только публичный) и строит из них узлы sing-box WireGuard / MASQUE; списки endpoint'ов, пресеты обфускации, быстрый старт (поиск рабочего endpoint'а). HTTP-клиент внедряется; от контроллера не зависит.
- `account.go`, `client.go`, `masque.go`, `endpoints.go` / `endpoints_asset.go`, `obfuscation.go`, `presets.go`, `quickstart.go`, `regdiag.go`, `cache.go`.

---

## L3 — сервисы и жизненный цикл

### `core/services`

**Ответственность:** реализации сервисов с состоянием, развязанные с `AppController` и не зависящие от Fyne.

| Файл | Назначение |
|------|---------|
| `file_service.go` | Пути (`ExecDir`, `ConfigPath`, `SingboxPath`, `WintunPath`), открытие/закрытие/ротация логов, бэкапы. |
| `api_service.go` | Интеграция с Clash API, состояние списка прокси и активного прокси, хранение последней ошибки пинга. |
| `state_service.go` | Dirty-маркеры (`MarkConfigStale`/`ClearCacheStale`), настройки (включено ли авто-обновление, кешированная версия лаунчера); публикует `StateChanged`. |
| `srs_downloader.go` | HTTP-загрузка удалённых rule-set'ов (.srs) и групповая загрузка для вкладки Rules; пути с учётом таргета (локальные против `srs/` машины). |
| `proxy_transport.go` | Шов `ProxyTransport`: операции с группами прокси (список, выбор, тест задержки, пул балансировщика) резолвятся **по области** — Clash HTTP для локального ядра, gRPC для демона или выбранной машины. |
| `lxd_remote_registry.go` | Реестр машин (`bin/remote-daemons.json`): записи `RemoteDaemon` (id / имя / адрес / отпечаток / GOOS / GOARCH), порядок, правка, удаление с чисткой каталогов. |
| `lxd_remote_pairing.go`, `lxd_remote_profile.go`, `lxd_remote_health.go`, `lxd_remote_admin.go` | Сопряжение и каталоги клиентских ключей машины; перенос профиля между машинами; health и паспорт; вызовы демона машины. |
| `lxd_remote_transport.go` | gRPC-транспорт к выбранной машине (подключение/отключение, стримы, admin-вызовы). |
| `lxd_remote_resources.go` | `CollectDeployResources` — собирает локальные rule-set'ы, на которые ссылается конфиг машины, чтобы Deploy отправил их вместе с конфигом. Без виджетов, поэтому покрыт юнит-тестами. |
| `lxd_remote_migration.go` | Одноразовая миграция singleton-профиля до [SPEC 098](../SPECS/098-F-C-LOCAL_REMOTE_TABS/SPEC.md) в директорию машины-владельца; при нескольких сопряжённых машинах отказывается работать с предупреждением. |

### `core/uiservice`

**Ответственность:** состояние UI и контейнер колбэков в отдельном пакете, чтобы `core/services` не импортировал Fyne.
- `ui_service.go` — singleton windows (wizard, settings), tray-menu state, icon resources, callback fields (`UpdateCoreStatusFunc`, `UpdateConfigStatusFunc`, `RefreshAPIFunc`, `ShowSubsResultFunc`, …, `FocusOpenChildWindows`); no callback *implementations*.

### `core/events`

**Ответственность:** типизированная синхронная шина событий ([SPEC 047](../SPECS/047-F-C-TYPED_EVENT_BUS/SPEC.md)) — см. ARCHITECTURE.ru.md §4.
- `events.go` — `EventKind` enum (3 kinds) + `Event`/`Handler`/`Cancel` + `Bus` interface.
- `payloads.go` — `StateChangedPayload`, `ConfigBuiltPayload`, `VpnStateChangedPayload`.
- `memory_bus.go` — `MemoryBus`: `RWMutex`-guarded handler map, panic-isolated sync `Publish`.

### `core/stateedit`

**Ответственность:** правка `state.State` так же, как это делает Конфигуратор, — добавить и удалить сервер, папку, правило, DNS-сервер и DNS-правило — для Debug API, которому `ui/*` недоступен. Использует те же функции разбора core, что и ветки UI.
- `servers.go`, `folders.go`, `rules.go`, `dns.go`.

### `core/maintenance`

**Ответственность:** крючок для сервисных работ по событиям «обновился лаунчер» и «обновилось ядро» (`OnLauncherVersionChanged`, `OnCoreVersionChanged`); смена версии пишется в лог как WARN. Списки работ пусты намеренно.
- `versions.go`.

### `core` (жизненный цикл приложения, процесса и конфига)

**Ответственность:** оркестрация жизненного цикла приложения, супервизия процесса, пайплайн обновления конфига, загрузчики. Владелец DI-разводки и EventBus.

| Файл | Назначение |
|------|---------|
| `controller.go` | Синглтон `AppController`: `NewAppController` (теперь **единственный** конструктор — полусобранный фоллбэк `GetController` удалён) плюс `GetController`; держит сервисы, EventBus и UI-колбэки; публикует `VpnStateChanged`; идемпотентный `GracefulExit` (`sync.Once`). (Всё ещё ~827 строк; извлечение полей и блокировок отложено — ADR-070-7.) |
| `backend.go` | `CoreBackend` — шов движка, которым пользуются все вызывающие сверху вместо прямого обращения к процесс-менеджеру или Clash-клиенту. |
| `backend_legacy.go` | `LegacyBackend` — классический движок: спавн и супервизия `sing-box run`, управляющая плоскость Clash HTTP. |
| `backend_daemon.go` (+ `_dns`, `_traffic`, `_tailscale`) | `DaemonBackend` — движок lxd: управляющая плоскость gRPC, структурные стримы DNS, соединений и tailnet для профайлера. Daemon-платформы: `darwin \|\| (windows && !386)` ([SPEC 141](../SPECS/141-F-C-DAEMON_MODE_WINDOWS/SPEC.md)). |
| `backend_daemon_openconnect.go` | Стрим статуса OpenConnect локального демона и ответы на челленджи второго фактора / SSO; переподписка с бэкоффом, остановка насовсем, если ядро собрано без `with_openconnect`. |
| `chain_probe.go` | **[SPEC 110](../SPECS/110-F-C-CHAIN_MULTIHOP/SPEC.md).** Общее для послойной пробы цепочки. Живёт в `core`, а не в одном из транспортов: локальный демон и удалённая машина спрашивают ядро одними и теми же RPC, и расхождение в том, какой тег отправлен или как истолкован ответ, дало бы разные диагнозы на одной и той же цепочке. |
| `core_chain_capability.go` | `CoreSupportsChain` — есть ли у установленного ядра outbound `chain` (тег сборки `with_lx_chain`), по выводу `sing-box version`; ядро без него отвергает весь конфиг. |
| `backend_daemon_stub.go` (+ `debugapi_wiring_daemon_stub.go`, `purge_other.go`) | Заглушки для Linux и Win7 (`!darwin && (!windows \|\| 386)`), чтобы остальной код компилировался без движка (именно они держат сборку под Win7 чистой). |
| `daemon_manager.go` (+ `_darwin.go`, `_windows.go`) | Жизненный цикл демона со стороны лаунчера: строки команд, которые он отдаёт пользователю (`--service=install` / `=uninstall [--purge]` / `lxd client add`), сопряжение, паспорт демона (`GET /admin/info`), подготовка конфига, диалог после обновления ядра. `_darwin.go`: метка и plist launchd, bootstrap / kickstart, рендер sudo, Terminal; `_windows.go`: заглушки точек расширения, движок закрыт ([SPEC 141](../SPECS/141-F-C-DAEMON_MODE_WINDOWS/SPEC.md)). Сам ничего привилегированного не запускает. |
| `daemon_service_state.go` (+ `_darwin.go`, `_windows.go`) | **[SPEC 136](../SPECS/136-F-C-DAEMON_SERVICE_ROOT_OWNED_CORE/SPEC.md).** Классификатор службы: читает plist launchd, проверяет root-owned копию ядра и цепочку владения (`/Library` → `PrivilegedHelperTools` → плоский файл копии), сверяет sha256 с ядром лаунчера (кэш по dev/inode/size/mtime) и с паспортом работающего демона. Вердикты: не установлена / небезопасна / устарела / процесс устарел / в порядке и «ядро лаунчера ниже lx.12» — команды install и copy гейтятся версией ядра лаунчера (≥ 1.14.1-lx.12, включая его rc). Только чтение, без sudo. Общее: состояния, гейт версий, вердикты sha и процесса, кэши хэшей и версий; `_darwin.go`: раскладка `/Library`, plist, звено цепочки по uid (`Stat_t`), ключ кэша, launchd; `_windows.go`: заглушки (служба «не установлена»). |
| `daemon_sysproxy_darwin.go` (+ `_windows.go`) | Системный прокси в daemon-режиме: на macOS его ставит ядро; на Windows лаунчер сам ставит и снимает WinINet-прокси пользователя с меткой владения в `settings.json`. |
| `daemon_tailscale_gc.go` | `syncTailscaleState` — каталоги узлов tailnet под локальным демоном: удаления из очереди и продление каталогов узлов этой машины, включая выключенные; `startTailscaleTouchLoop` повторяет это при каждом подключении к демону и раз в сутки и освежает паспорт демона. |
| `service_recipes.go` | Рецепты обслуживания службы демона: команды status / restart / лог / last-good / замена ядра / сопряжение под init-систему, ssh-обёртка и классификатор ошибки связи с демоном. Чистые функции; нужны и локальной службе, и удалённым машинам. |
| `tailscale_status.go` | Состояние tailnet у работающего ядра из стрима демона `SubscribeTailscaleStatus` (один стрим на процесс, все tailscale-endpoint'ы); команды tailnet (exit node, logout) уходят в то ядро, чьи устройства на экране. |
| `saved_states.go` | Именованные состояния этого компьютера: сохранить текущее под именем, сделать именованное текущим; `publishStateWritten` извещает открытый Конфигуратор о записи мимо него. |
| `tailscale_exit_save.go` | Save choice на вкладке Network: пишет действующий exit node в `exit_node` тела узла в профиле показанной области (Local или удалённая машина) и пересобирает конфиг; только свои узлы (свободные серверы, члены папок). |
| `taildrop.go` | Файлы Taildrop узла tailnet у ядра цели (локальный демон или выбранная машина): подписка, отправка, скачивание, удаление, отмена. У classic-ядра нет gRPC и нет Taildrop. |
| `taildrop_autosave.go` | Сохраняет принятые файлы Taildrop в `~/Downloads` по Save и автоматически, если узел это не выключил; тот же фоновый поток разбирает служебные файлы своего ядра и уведомляет о принятых. |
| `taildrop_service.go` | Служебные файлы Taildrop на этом компьютере: настройки из записи узла, разбор кадра входящих своего ядра, выполнение `clipboard` / `open_url`, отправка текста устройству. |
| `taildrop_double_copy.go` | Двойное копирование: текст, скопированный дважды подряд, уходит служебным файлом `clipboard` на устройство из настроек узла; содержимое, помеченное ОС как чувствительное, не отправляется никогда. |
| `openconnect_status.go` | Состояние endpoint'ов OpenConnect у работающего ядра из стрима `SubscribeOpenConnectStatus` и ответы на челленджи второго фактора / SSO; только gRPC-пути (локальный демон, транспорт удалённой машины). |
| `openconnect_sso_callback.go` | Временный слушатель на `127.0.0.1` для SSO OpenConnect в callback-режиме: ловит редирект шлюза после входа в браузере и передаёт URL ядру; живёт, пока открыт диалог входа. |
| `openconnect_certfix.go` | Кнопки для ошибки сертификата OpenConnect: правка `tls` узла в состоянии цели и применение (этот компьютер — пересборка и перезапуск; удалённая машина — пересборка и деплой). |
| `dns_cache.go` | `ClearDNSCache` — очистка кэша DNS работающего ядра через gRPC демона (своё ядро в daemon-режиме или удалённая машина); `DNSCacheRPCAvailable` говорит, подходит ли этот путь. |
| `classic_privileged.go` (+ `_darwin.go`, `_windows.go`, `_other.go`) | **[SPEC 137](../SPECS/137-F-C-CLASSIC_TUN_ROOT_OWNED_CORE/SPEC.md).** Гейт привилегированного старта classic (TUN): root-owned копия ядра есть, проходит цепочку владения и совпадает с ядром лаунчера по sha256 (функции и кэш хэшей `daemon_service_state.go`); тексты диалога — в `_darwin.go`; иначе — диалог с одной sudo-командой (`lxd --service=copy`, при установленной службе — `--service=install`) и Retry; WARN после скачивания ядра, если копия отстала. Только чтение, без sudo. |
| `process_service.go` | `ProcessService`: `Start`/`Stop`/`Monitor`, машина состояний crash/restart, обработка выхода привилегированного шелла (старт TUN — через гейт копии, [SPEC 137](../SPECS/137-F-C-CLASSIC_TUN_ROOT_OWNED_CORE/SPEC.md)), чистка TUN и фантомных адаптеров перед стартом ([SPEC 065](../SPECS/065-B-C-CLEANUP_GHOST_WINTUN_ADAPTERS/SPEC.md)). |
| `crash_handler.go` | `decideCrashAction` — единое решение, что делать после завершения sing-box (обычный и privileged пути); чистая логика по флагам и счётчику перезапусков, побочные эффекты остаются у вызывающих. |
| `process_detect_darwin.go` (+ `process_detect_stub.go`) | Ищет запущенный `sing-box run` по полной командной строке (`pgrep -f`), поэтому демон `sing-box lxd` и `sing-box check` не совпадают; заглушка уводит остальные платформы на скан по имени и на Windows находит повышенную копию ядра в сессии пользователя. |
| `own_tun_names.go` | `refreshOwnTunNames` — передаёт в `netiface` точные имена TUN-интерфейсов из свежесобранного `config.json`, чтобы чужой системный туннель оставался законным аплинком для `bind_interface`. |
| `config_service.go` (+ `_context.go`, `_subscriptions.go`) | `ConfigService`: `RunParserProcess`, `UpdateConfigFromSubscriptions` (пайплайн обновления кеша), `buildContextFromState`, обновление по источникам. Разбит с 1066 до ~538 строк; поднятие отпочковавшихся файлов до настоящих швов `SubscriptionFetcher` / `ConfigContextBuilder` пока отложено. |
| `source_identity.go` | `SourceIdentityOf` — переопределения идентификации подписки (`state.Source`) в её запросе fetch; общий для конвейера обновления и диагностического Reload в окне источника. |
| `rebuild.go` | `RebuildConfigIfDirty` — **единственный писатель `config.json`** (ADR-070-4); валидация через `sing-box check`; публикует `ConfigBuilt`; `cleanupLegacyOutboundsCache`. |
| `rebuild_snapshot.go` | `buildSnapshotFromState` — эмиссия outbound'ов из материализованных `nodes[]` без сети и без разбора тел; `ErrNoMaterializedNodes` запускает авто-Update. |
| `rebuild_corereject.go` | Ядро отвергло узел → приложение выключает этот узел, пересобирает и снова зовёт `sing-box check` (`RunRejectLoop`, `DisableNodeNamedByCore`). |
| `build_report_feed.go` | Переводит итоги конвейера (парсер, статус загрузки, санитайзер, срезанные detour'ы, предупреждения графа) в записи отчёта сборки; общий для боевой сборки (`rebuild.go`) и сборки в памяти конфигуратора (`ui/configurator/business`). |
| `auto_update.go` | Событийное авто-обновление по источникам ([SPEC 052](../SPECS/052-F-C-CONNECTIONS_REDESIGN/SPEC.md)): цикл heartbeat, таймеры повторов, подписка на `VpnStateChanged`. |
| `auto_updater.go` | `autoUpdater` — память автообновления в `AppController`: ожидающие повторы и паузы между VPN-событиями у подписок и наборов правил, плашка «обновились». |
| `srs_refresh.go` | Обновление локальных наборов правил (`.srs`): часовой цикл `auto_update.go` перекачивает файлы с истёкшим периодом, сборка и старт ядра докачивают только отсутствующие; свежесть — время изменения файла. |
| `machine_auto_deploy.go` | Автообновление подписок удалённых машин и автодеплой, когда изменились только узлы: идёт после локального обхода по машинам с `AutoDeploySubscriptions`; `AutoDeployMachine` обслуживает запуск через Debug API. |
| `log_level.go` | Headless-применение уровня логов (Load→мутация→Save). |
| `elevation.go` | **[SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md).** Права по требованию на Windows: гейт TUN в `ProcessService.Start` и его диалог (Restart as administrator / Switch to proxy mode), `RestartAsAdministrator` (аргументы из `flag.Visit` + `-handoff`, `platform.RunElevated`, затем `GracefulExit`), `SwitchToProxyMode`, Kill ядра повышенного экземпляра без прав, `setLocalStateVars` (общий с `log_level.go`), строка INFO о пропущенных без прав очистках. |
| `autostart.go` | **[SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md) §8.** Автозапуск с Windows: состояние для Settings, `SetAutostart`, `AutostartCLI` (`-autostart=on|off`), удаление в Remove all data / `-purge-data` — только если значение указывает на этот exe. |
| `paths_info.go` | `PathsInfo` — блок путей раскладки для Settings → Storage, Copy paths и `GET /debug/paths`; `PathsInfoFor` собирает его до контроллера (флаг `-paths`). |
| `storage_switch.go` | Переключатель Portable в Settings → Storage: доступность по платформе и раскладке, цель переключения, остатки, `SwitchPortable` и перезапуск в новой раскладке. |
| `purge.go` (+ `purge_daemon.go`) | Удаление всех данных: план и выполнение для Settings → Storage и флага `-purge-data`; очистка сети; подсказка удалить службу демона, если она установлена. |
| `core_downloader.go` / `core_version.go` | Загрузка sing-box и версия (пин через `constants.RequiredCoreVersion`); проверка самообновления лаунчера. |
| `core_build.go` | Версии ядра форка (`X.Y.Z-lx.N[-rcM]`) и их сравнение (`CompareCoreVersion`); без build-тега, нужен классификатору локальной службы и обслуживанию удалённых машин. |
| `core_binary_info.go` | Сведения об установленном ядре из одного запуска `sing-box version` с таймаутом: версия, теги сборки, поддержка `chain`; кэш по файлу бинаря, неудача тоже запоминается (перепроверка в фоне). Их читают `core_version.go`, `core_capabilities.go` и `core_chain_capability.go`. |
| `core_capabilities.go` | Факты об установленном бинаре ядра для узлового гейта сборки: теги сборки из `sing-box version`, библиотека cronet, пригодность ядра для текущей macOS. |
| `core_download_target.go` | Ядро под платформу удалённой машины: скачивает архив релиза форка под её GOOS/GOARCH, сверяет sha256 с `SHA256SUMS`, распаковывает бинарь в `~/Downloads`; своё ядро лаунчера не трогается. |
| `version_marks.go` | `CheckVersionMarks` — версии лаунчера и ядра, виденные в прошлый раз (отметки в `settings.json`), и события смены по ним. |
| `wintun_downloader.go` | Загрузка wintun.dll (Windows). |
| `warp_probe.go` | `ProbeWARPCandidate` — проверка WARP-кандидата быстрого старта при выключенном VPN: временное ядро без TUN и входящих, только узел кандидата и Clash API на свободном порту loopback, URL-тест, затем ядро гасится, каталог удаляется. |
| `template_migration.go` | `RefreshTemplateIfStale` — подтягивает шаблон визарда до закреплённого за этой версией лаунчера, когда отметка `LastTemplateLauncherVersion` старее; устаревший файл остаётся на месте, пока не скачан новый; для dev-сборок пропускается. |
| `tray_menu.go` | Построение меню в системном трее. |
| `network_utils.go` | Общий HTTP-клиент, классификация сетевых ошибок и редакция URL. |
| `error_handler.go` | Единая точка вывода ошибок в UI. |
| `debugapi_wiring.go` | Разводка `ControllerFacade` для Debug API к `AppController`. |
| `debugapi_wiring_daemon.go` | `debugAPIDaemonWiring` — адаптер `AppController` к `debugapi.DaemonFacade`; nil на платформах без daemon-движка, тогда группа `/daemon/*` не регистрируется. |
| `debugapi_ui.go` | `fyneUIInspector` — `debugapi.UIInspector` поверх работающего приложения Fyne: снимок дерева виджетов, дерево минимальных размеров, оверлеи; любое обращение к канвасу — через `fyne.DoAndWait`. |
| `ui_watchdog.go` | `StartUIWatchdog` — пингует главный цикл Fyne и пишет полный дамп горутин в `<LogDir>/ui-freeze-*.txt`, когда цикл перестаёт отвечать. |
| `tls_roots_darwin.go` (+ `tls_roots_other.go`) | Совместимость с macOS 11: свой пул корневых сертификатов для TLS, потому что верификатор Go на darwin зовёт API, которого нет до macOS 12; на других платформах ничего не делает. |

---

## L4 — api / удалённое управление

### `api` — клиент Clash API

**Ответственность:** исходящий HTTP-клиент Clash API (список прокси / переключение / задержка). Разбит по зонам ответственности в [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md).

| Файл | Назначение |
|------|---------|
| `clash_config.go` | `LoadClashAPIConfig` (базовый URL и токен из конфига). |
| `clash_transport.go` | Жизненный цикл HTTP-клиента и `ResetClashHTTPTransport` (после выхода из сна). |
| `clash_log.go` | Sink и файл `api.log`, простановка временных меток в `writeLog`. |
| `clash_error.go` | `classifyRequestError`/`normalizeRequestError` (сетевая ошибка → сообщение пользователю, с учётом сна). |
| `clash_proxy.go` | `GetProxiesInGroup` и `ProxyInfo` (сырое `Name` против нормализованного `DisplayName`, `DisplayOrName`). |
| `clash_switch.go` | `SwitchProxy` (PUT, экранированная в пути группа и имя в JSON). |
| `clash_delay.go` | `GetDelay`, `TestAPIConnection` и настройки URL и параллелизма пинг-тестов. |
| `clash.go` | Оставшиеся общие объявления и разводка пакета. |

### `core/debugapi` — входящий Debug HTTP API

**Ответственность:** интроспекция и управление приложением через интерфейс `ControllerFacade` (без конкретного импорта вверх).

| Файл | Назначение |
|------|---------|
| `server.go` | Каркас HTTP-сервера: Bearer-аутентификация, таблица маршрутов, фасад к `AppController`. |
| `state_endpoints.go` | Эндпоинты `/state/*` на чтение и атомарные мутации (правила, DNS-правила, уровень логов). |
| `settings_endpoints.go` | Чтение и запись `/settings/*`. |
| `traffic_endpoints.go` | `/traffic/*` (статус/live/сессии) поверх `internal/traffic` ([SPEC 059](../SPECS/059-F-C-TRAFFIC_PROFILER/SPEC.md)). |
| `snapshot.go` | Эндпоинт `/snapshot` поверх `core/snapshot.Build`. |

---

## L5 — ui-presentation (MVP конфигуратора)

### `ui/configurator/models` — чистые данные

**Ответственность:** `WizardModel` (канонические Sources/GlobalOutbounds/Defaults), порядок слотов правил и DNS, состояние preset-ссылок и схема сохраняемого файла состояния. Без зависимостей от GUI.

| Файл | Назначение |
|------|---------|
| `wizard_model.go` | Центральная модель: Sources (канонические v5), GlobalOutbounds, Defaults; производные представления `ParserConfig`/JSON; `TemplateData`, `RuleOrder`, `DNSRuleOrder`. |
| `wizard_state_file.go` | Схема сохраняемого состояния v6 и миграции (`MigrateCustomRules`, `MigrateSelectableRuleStates`), `ValidateStateID` и `NewWizardStateFile`. |
| `rule_slot.go` / `dns_rule_slot.go` | Контейнеры порядка правил и DNS-правил (чередование строк пресетов и пользователя по порядку). |
| `rule_state.go` / `rule_state_utils.go` | Состояние правил маршрутизации и хелперы эффективного outbound'а. |
| `rule_conditions.go` | Модель стопки условий формы правила ([SPEC 188](../SPECS/188-F-C-RULE_CONDITIONS_TREE/SPEC.md)): `StackFromBody` / `Body`, при неизменной стопке сохраняет исходное тело. |
| `preset_ref_state.go` / `preset_ref_sync.go` | Жизненный цикл preset-ссылок (`SyncDNSByOrderToState`, `ReconcileDNSRuleOrder`, kind=preset против user). |
| `dns_state.go` / `dns_user_rule.go` / `dns_vars.go` | Состояние модели DNS, типизированная структура пользовательского правила (текст↔JSON) и DNS-переменные. |
| `wizard_settings_migrate.go` | Миграция переменных настроек из легаси `ConfigParams`. |

### `ui/configurator/business` — чистая логика (без Fyne)

**Ответственность:** разбор ParserConfig, схема DNS и outbound'ов, интерполяция шаблона, жизненный цикл состояния, валидация — за интерфейсом `UIUpdater`; никогда не импортирует Fyne или presentation.

| Файл | Назначение |
|------|---------|
| `parser.go` | `ParseAndPreview`, `ApplyURLToParserConfig` (классификация строк, построение ProxySource, восстановление префикса/постфикса тега). |
| `create_config.go` | `BuildPreviewConfig`/`BuildTemplateConfig`, конфиг маршрутов из модели, материализация секретов (предпросмотр против продакшена). |
| `wizard_dns.go` | Публичный API DNS (`ApplyWizardDNSTemplate`, `LoadPersistedWizardDNS`, `DNSTagLocked`, `DNSTagFromTemplate`). |
| `reconcilers.go` | Согласование DNS-серверов (вынесено из `wizard_dns.go`, стадия F [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md)). |
| `fillers.go` | Вспомогательное заполнение DNS и выбор дефолтов (вынесено, стадия F [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md)). |
| `validators.go` | Валидация DNS (`ValidateDNSModel`) (вынесено, стадия F [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md)). |
| `dns_helpers.go` | Вынесенные `parseTemplateDNSOptions`/`extractTemplateDNSTags` (убирают дубль из-за цикла импортов). |
| `template_helpers.go` | Объединённый `effectiveTemplate` (были `effectiveWizardConfig` + `effectiveTemplateConfig`). |
| `dns_settings_vars.go` / `preset_bundled_dns.go` | Скалярные DNS-переменные (strategy/final/resolver) и материализация DNS из пресетов. |
| `outbound.go` | `GetAvailableOutbounds` (с мемоизацией), `ResolveMergedOutbound`, принудительная простановка дефолтного тега. |
| `source_local_wizard.go` | Локальные групповые маркеры `WIZARD:` (auto/selector), флаги expose, переименование тегов при смене префикса. |
| `sources.go` | Хелперы списка источников. |
| `validator.go` | Валидация ввода (ParserConfig/URL/URI/outbound'ы/размер JSON). |
| `loader.go` | `LoadTemplateData`: чтение и валидация шаблона, применение params по GOOS, извлечение пресетов, возврат `TemplateData`. |
| `state_store.go` | Тонкая обёртка над `core/state.Save`/`Load` (атомарная). |
| `preview_cache.go` | Кеш outbound'ов предпросмотра и присвоение `SourceIndex`. |
| `interfaces.go` / `ui_updater.go` | Интерфейс `UIUpdater` (мост business↔presentation). |
| `config_service.go` / `template_loader.go` / `file_service_adapter.go` | Адаптеры к сервисам `core` (`ConfigService`, `TemplateLoader`, `FileService`). |

### `ui/configurator/presentation` — презентер MVP (оркестрация)

**Ответственность:** синхронизация GUI ↔ модель через `WizardPresenter`; диспетчеризация `fyne.Do`; оркестрация save/load и асинхронных операций.

| Файл | Назначение |
|------|---------|
| `presenter.go` | База `WizardPresenter`, `SafeFyneDo`, слоты дочерних окон и DI для пересоздания вкладки правил. |
| `gui_state.go` | Чистый контейнер состояния GUI (только виджеты Fyne), `ChildWindowsOverlay` и `RuleWidget`. |
| `presenter_sync.go` | Двунаправленная синхронизация модель↔GUI (`SyncModelToGUI`/`SyncGUIToModel`/`MergeGUIToModel`) с защитой от устаревших чтений. |
| `presenter_state.go` | `CreateStateFromModel`, `SaveCurrentState`/`SaveStateAs`, `LoadState` (восстановление в 9 шагов), синхронизация порядка правил и DNS. |
| `presenter_state_helpers.go` | Хелперы восстановления, вынесенные из `presenter_state.go` (стадия F [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md)). |
| `presenter_save.go` | Пайплайн сохранения (после [SPEC 045](../SPECS/045-F-C-STATE_CONFIG_DECOUPLING/SPEC.md) — только состояние): валидация → GUI→модель → `state.Save` → публикация `StateChanged` → авто-пересборка → диалог успеха. |
| `presenter_methods.go` | `SetSaveState`, `RefreshOutboundOptions` (с дебаунсом ~300 мс), `InitializeTemplateState`. |
| `presenter_async.go` | `TriggerParseForPreview`, `UpdateTemplatePreviewAsync`. |
| `presenter_thread.go` | Модель принадлежит UI-потоку: `InUI` выполняет в нём функцию и ждёт её; фоновая работа берёт через него снимок `WizardModel.Snapshot` и так же применяет результат. |
| `presenter_sources_changed.go` | `SourcesChanged` — единственная цепочка обновлений после правки источников или Направлений. |
| `presenter_rules.go` | Обновление вкладки правил (включая пересоздание после `LoadState` через DI). |
| `presenter_ui_updater.go` | Реализация `UIUpdater` (мост со стороны business). |
| `preset_ref_helpers.go` | `extractTemplateDNSTags` (различение DNS-тегов шаблона для `CreateStateFromModel`). |

### `ui/configurator/configurator.go` + `ui/configurator/utils`

- `configurator.go` — `ShowConfigWizard` entry: singleton check, model/GUI/presenter creation, template load, state.json→config.json fallback, window lifecycle.
- `utils/comparison.go`, `utils/constants.go`, `utils/truncate.go` — struct comparison, timeout/limit constants, text truncation.

---

## L6 — ui-views (вкладки / диалоги / корень)

### `main` (корень репозитория)

**Ответственность:** точка входа программы; лежит в корне репозитория, не в `core`.

| Файл | Назначение |
|------|---------|
| `main.go` | Точка входа: флаги командной строки, на которые ответ даётся до контроллера (`-paths`, `-purge-data`, `-autostart`, `-gl-probe`), `core.NewAppController`, загрузка настроек и локали, уведомления первого запуска и найденных данных, `ui.NewApp`, сторож UI, колбэк power-resume. |

### `ui` (корневые вкладки и основные представления)

**Ответственность:** корневая полоса вкладок и главные вкладки (Локально, Удалённые, диагностика, настройки, справка), резолвер удалённого Clash API и bootstrap профайлера трафика.

| Файл | Назначение |
|------|---------|
| `app.go` | Корневой контейнер вкладок (Локально / Удалённые / Диагностика / Настройки / Справка); подписан на `VpnStateChanged`. |
| `local_remote_tabs.go` | Двухколоночная композиция, общая для обеих главных вкладок: слева список прокси, справа управление ([SPEC 098](../SPECS/098-F-C-LOCAL_REMOTE_TABS/SPEC.md)). |
| `core_dashboard_tab.go` | Дашборд ядра: статус sing-box, блоки версии/загрузки/wintun, статус конфига, селектор состояния, панель тостов подписок. |
| `core_dashboard_tab_helpers.go` / `_status.go` / `core_dashboard_subs_status.go` | Суб-билдеры дашборда, обновление статусов и панель статуса подписок (разбиение [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md)). |
| `clash_api_tab.go` | Список прокси, общий для обеих вкладок: сортировка/фильтрация/пинг, отслеживание активного прокси, дропдаун селектора, экспорт share-URI, пул балансировщика. (Всё ещё ~1701 строка; декомпозиция отложена.) |
| `clash_api_tab_helpers.go` / `_render.go` / `_autorefresh.go` | Хелперы списка прокси, отрисовка строк, цикл авто-обновления. |
| `clash_remote.go` | Резолвер эндпоинта удалённого Clash API ([SPEC 064](../SPECS/064-F-C-SERVERS_TAB_REMOTE_ENDPOINT/SPEC.md)). |
| `lxd_remote_override.go` | Резолвинг remote-override с учётом области, чтобы Локально продолжало говорить с локальным ядром, а Удалённые следовали за выбранной машиной. |
| `machine_list_panel.go` | Правая колонка вкладки Удалённые: по строке на машину (имя, платформа, адрес, состояние ядра) с кнопками «Настроить» / Start-Stop / Deploy / правка / удаление и блоком «Ещё». |
| `machine_add_window.go` | Окно добавления машины (вставка приглашения, сопряжение). |
| `connection_window.go` / `connection_local.go` / `connection_local_daemon_darwin.go` / `_stub.go` | Окно настроек подключения: вкладка **Remote** — Clash-override [SPEC 064](../SPECS/064-F-C-SERVERS_TAB_REMOTE_ENDPOINT/SPEC.md), вкладка **Local** — движок ядра (радио Process / Daemon, команды установки и сопряжения). |
| `command_row.go` (+ `_darwin.go`) | Строка, отдающая привилегированную команду пользователю — копировать или открыть в Терминале, без собственного привилегированного запуска. |
| `machine_profiler.go` | Экземпляр профайлера трафика и окно на машину ([SPEC 099](../SPECS/099-F-C-REMOTE_TRAFFIC_PROFILER/SPEC.md)); по одному на машину, гаснет вместе с каналом. |
| `machine_host_window.go` / `machine_host_format.go` | Окно телеметрии хоста (CPU, load, память, температура, файловые дескрипторы, диски, интерфейсы) с табличным форматированием фиксированной ширины. |
| `machine_resources_window.go` | Ресурсное хранилище машины (rule-set'ы). |
| `servers_node_subtitle.go` / `servers_node_info.go` / `servers_row_layout.go` | Подзаголовок узла, окно информации и раскладка строки ([SPEC 095](../SPECS/095-F-C-NODE_SUBTITLE_AND_INFO/SPEC.md)). |
| `diagnostics_tab.go` | Тесты STUN/DNS, аварийное завершение sing-box, сохранение настроек. |
| `settings_tab.go` / `settings_window.go` | UI настроек (язык, уровень логов, …) в отдельном окне. |
| `help_tab.go` | Вкладка справки. |
| `log_viewer_window.go` | Встроенный вьюер логов (читает sink debuglog). |
| `dialogs.go` | Общие диалоги (`ShowError`/`ShowInfo`/`ShowConfirm`/`ShowCustom`) с `fyne.Do`. |
| `traffic_bootstrap.go` / `traffic_verbose.go` | Разводка и открытие окна профайлера трафика плюс тумблер verbose. |
| `wizard_overlay.go` | Константа `wizardOverlayEnabled` и переключение кликового оверлея главного окна. |

### `ui/configurator/tabs`

**Ответственность:** представления вкладок визарда (Sources / Directions / Rules / DNS / Settings / Generate / Files, плюс Target для удалённой машины) и окно правки источника.

| Файл | Назначение |
|------|---------|
| `source_tab.go` | Вкладка источников: ввод URL, список источников, запуск окна предпросмотра всех узлов. |
| `source_edit_window.go` + `source_edit_overview.go` / `_raw.go` / `_misc.go` | Окно правки источника (настройки / предпросмотр / сырой JSON; маркеры exclude и expose). |
| `source_meta_format.go` / `source_support_link.go` | Форматирование метаданных источника, ссылка на поддержку и веб-страницу. |
| `source_replace_tab.go` | **[SPEC 118](../SPECS/118-F-C-STATE_V7/SPEC.md).** Вкладка «Группа» окна источника: свёртка (`replace`) — селектор / автогруппа / селектор с автогруппой по умолчанию, плюс явный тег замены (позиционного тега больше нет). |
| `source_chain_tab.go` / `source_chain_hops.go` / `source_chain_rewrite.go` | **[SPEC 110](../SPECS/110-F-C-CHAIN_MULTIHOP/SPEC.md).** Форма цепочки хопов: позиции в порядке пакета (перетаскивание), пикер кандидатов (узел / группа / Направление / служебный тег), таблица `rewrite` (протокол · ключ · JSON-значение, `null` удаляет). Форма отвергает комбинации, которые ядро отвергает только на `run`, — здесь она единственный рубеж. |
| `target_tab.go` | Вкладка Target удалённой машины ([SPEC 097](../SPECS/097-F-C-REMOTE_CONFIG_TARGET/SPEC.md)): режим gateway и LAN-интерфейсы. |
| `files_tab.go` | Вкладка Files: сборка `config.json` в файл, просмотр в отдельном окне только для чтения. |
| `settings_reactive.go` | **[SPEC 107](../SPECS/107-F-C-ENABLE_REACTIVE_CONDITIONS/SPEC.md).** Точечный пересчёт гейтов на вкладке Settings: статический индекс зависимостей обновляет только те строки, чьё условие реально изменилось. |
| `settings_backup.go` | UI экспорта и импорта LX Backup ([SPEC 103](../SPECS/103-F-C-LX_SHARED_CONTRACT/SPEC.md), фаза 4). |
| `dns_server_form.go` / `dns_template_vars.go` | **[SPEC 109](../SPECS/109-F-C-DNS_FULL_CONFIGURATOR/SPEC.md).** Формы DNS-сервера по видам (UDP/TCP/DoT/DoH/группа) и параметры шаблонного сервера. |
| `rules_tab.go` / `rules_unified_rows.go` | Список правил маршрутизации (добавление/правка/удаление, авто-загрузка SRS, выбор outbound'а на правило). |
| `dns_tab.go` / `dns_unified_rules.go` / `dns_user_rules.go` / `dns_preset_bundled.go` | DNS-серверы и единый редактор правил (пресетные и пользовательские). |
| `settings_tab.go` + `settings_tun_darwin.go` / `settings_tun_stub.go` | Настройки переменных шаблона; чистка root-owned остатков при выключении TUN на darwin правами лаунчера (без AEWP, [SPEC 137](../SPECS/137-F-C-CLASSIC_TUN_ROOT_OWNED_CORE/SPEC.md).1). |
| `preset_ref_edit_dialog.go` / `preset_ref_convert.go` / `preset_ref_srs.go` | Правка, конвертация и обработка SRS для preset-ссылок. |
| `library_rules_dialog.go` | Пикер библиотеки пресетов шаблона (Add selected → CustomRules). |
| `tight_vbox.go` / `tight_hbox.go` | Компактные хелперы раскладки vbox/hbox (`tight_hbox.go` пакует иконки строки с отрицательным зазором `rowIconGap`). |
| `row_scaffold.go` | Общий каркас строки для переупорядочиваемых списков Rules/DNS/Sources: `buildRowLeftLead` (↑/↓ и чекбокс), `buildRowEditDelCluster` (иконки правки/удаления), `newRowLabelToggleTap` (переключение по тапу на подпись), `finalizeRow` (сборка Border + HoverRow + hover подсказки). Сводит отступы иконок в одно место, чтобы они не разъезжались от билдера к билдеру. |

### `ui/configurator/dialogs`

| Файл | Назначение |
|------|---------|
| `add_rule_dialog.go` | Окно добавления и правки правила маршрутизации ([SPEC 188](../SPECS/188-F-C-RULE_CONDITIONS_TREE/SPEC.md)): имя, выход, вкладки Form / JSON / DNS / Preview, сохранение; JSON ↔ форма через модель стопки условий. |
| `rule_cond_stack.go` / `rule_cond_frame.go` / `rule_cond_group.go` / `rule_cond_refs.go` | Форма правила — стопка условий по таблице реестра (`contract/registry/rule_conditions.json`): стопка с «AND» и «+ Condition», рамка условия (поля по виду, «any of»), группа правил (all of / any of, Not, вложенные правила), поле наборов (URL или файл). |
| `rule_dialog_dns.go` / `rule_dialog_preview.go` / `rule_process_picker.go` / `rule_set_options.go` | Вкладка DNS правила (опции, ⚠ при пустом зеркале), Preview, пикер процессов, настройки наборов (режим / период / маршрут загрузки). |
| `rule_dialog.go` | Хелперы полей (`ParseLines`). |
| `load_state_dialog.go` / `save_state_dialog.go` | Диалоги загрузки и сохранения состояния визарда. |
| `get_free_dialog.go` | Диалог импорта бесплатного VPN-конфига. |
| `srs_tag.go` | Хелпер SRS-тегов для диалогов правил. |

### `ui/configurator/outbounds_configurator`

| Файл | Назначение |
|------|---------|
| `configurator.go` / `configurator_helpers.go` | UI списка outbound'ов (добавление/правка/удаление/сброс, глобальная область против источника, значок preset-ссылки). |
| `edit_dialog.go` / `edit_dialog_helpers.go` | Окно создания и правки outbound'а (тег/тип/комментарий, опции urltest, селектор области, слияние ref и пресета). (Всё ещё ~1095 строк; декомпозиция отложена.) |
| `flag_picker.go` | Пикер флагов стран. |

### `ui/configurator/autogroupform`

**Ответственность:** форма настроек автогруппы (`configtypes.DirectionAuto`), общая для вкладки автовыбора Направления и вкладки «Группа» свёрнутой подписки: виджеты, разметка, чтение и запись.
- `form.go`.

### `ui/configurator/treepick`

**Ответственность:** выбор цели двухуровневым деревом (кнопка + попап): detour источника, цель правила, detour DNS-сервера. Вынесен из `tabs`, чтобы им пользовалось и окно правила (`dialogs`).
- `picker.go`.

### `ui/traffic`

| Файл | Назначение |
|------|---------|
| `window.go` | Координатор окна профайлера трафика (раскладка, вкладки live и по процессам, тулбар). |
| `live_view.go` | Список пакетов (пауза/продолжение, сортировка, клик к деталям). |
| `per_process_view.go` | Агрегация с группировкой по процессам. |
| `event_detail.go` | Развёрнутая панель деталей события. |
| `process_picker.go` / `toolbar.go` | Выбор процесса, фильтры и сортировка тулбара. |

---

## L7 — ui-виджеты / ассеты

### `internal/fynewidget`

**Ответственность:** переиспользуемые самодостаточные строительные блоки Fyne. Без внутренних зависимостей.

| Файл | Назначение |
|------|---------|
| `hover_row.go` | `HoverRow`: фон при наведении и опциональная подсветка выбора; `WireTooltipLabelHover`. |
| `check_with_content.go` | `CheckWithContent`: чекбокс и контент, переключающий его по нажатию. |
| `hover_forward.go` | `HoverForwardButton`/`Select`/`TTButton`: проброс наведения с дочернего элемента на родительскую строку. |
| `tap_wrap.go` / `secondary_tap_wrap.go` | Обёртки обычного и контекстного нажатия с захватом модификаторов. |
| `tooltip.go` | Хелпер `SetToolTipSafe` (сведённое воедино приведение типа тултипа, дедупликация [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md)). |
| `doc.go` | Документация пакета: правила встраивания, паттерны проброса наведения. |

### `ui/icons`

**Ответственность:** встроенные ресурсы SVG-иконок.
- `icons.go` — `bolt.svg` (Core tab), `telegram.svg`, `link.svg` as Fyne static resources.

### `ui/components`

**Ответственность:** общие компоненты UI.
- `scroll_gutter.go` — `NewScrollGutter` / `WrapInScrollWithGutter` (scrollbar spacing).
- `click_redirect.go` — оверлей `ClickRedirect`, пробрасывающий клики в окно визарда для подъёма фокуса. Принимает `*uiservice.UIService` (листовой пакет) — нарушение слоистости V1 устранено.
