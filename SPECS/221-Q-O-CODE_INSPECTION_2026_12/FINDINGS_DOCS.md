# Сверка документации с кодом — список расхождений

Репозиторий `/Users/macbook/projects/singbox-launcher`, ветка develop, коммит `81bdf473`, 22.12.2026. В репозитории ничего не изменено.

**Как читать.** Номера строк — на этом коммите. «EN n / RU m» — строки в `NAME.md` и `NAME.ru.md`. Пометки: **факт** — утверждение ложно; **пробел** — важное не описано; **лишнее** — описано несуществующее. «Чем заменить» — смысл правки, не готовый текст. Все пути — от корня репозитория.

**Чем проверено.** Имена файлов, пакетов и идентификаторов из каждого документа сверены со списком файлов git и кодом скриптом; маршруты API — с `core/debugapi`; слои — с `go list`; ключи шаблона — с `bin/wizard_template.json`. Смысловые утверждения читались глазами в EN; в RU проверены те же места, разница длины и строки, названные ниже.

**Не проверено.** Поведение окон на экране (программа не запускалась). `TROUBLESHOOTING`, `SECURITY_MODEL`, `DIRECTION_FILTERS`, `RDP_OPENGL`, `WIN7_OPENGL`, `LICENSE_NOTICE` прошли только сверку имён (несуществующих имён кода в них нет), `PRODUCT_ANALYSIS` — первые 25 строк. Списки преобразований отдельных схем в `Protocols` со страницами реестра построчно не сверялись.

---

## 1. docs/ARCHITECTURE

### 1.1 Ложные утверждения

- **A1 факт** — EN 5–7, 14–15 / RU 5, 15. «Актуально на SPEC 070; §11 добавлен SPEC 096–099», ссылка «`state.json` v6 schema». В коде `SchemaVersion = SchemaVersionV10` (`core/state/state.go:45`), сам §5.1 документа говорит v10. Заменить на «схема v10», а строку статуса — на дату или версию последней сверки без номера SPEC.
- **A2 факт** — EN 53–56, 1286 / RU 54, 1066. Daemon-движок «только macOS». `daemonEngineAvailable()` возвращает nil и на macOS, и на Windows x64/arm64 (`core/daemon_manager_darwin.go:53`, `core/daemon_manager_windows.go:69`); служба Windows выпущена в v2.2.0 (`docs/release_notes/2-2-0.md:22`). Заменить на «macOS; Windows 10/11 x64 и arm64».
- **A3 факт** — EN 1294–1296 / RU 1074–1076. «`*_windows.go` — заглушки, движок закрыт, пока нет слоя службы и ядра v1.14.2-lx.2». `core/daemon_manager_windows.go` (494 строки), `core/classic_privileged_windows.go` (304), `internal/platform/winservice_windows.go` (619) — рабочий код. Описать: SCM, запуск через `platform.RunElevated`, автосопряжение по файлу приглашения, защищённая копия в Program Files, системный прокси ставит лаунчер (`core/daemon_sysproxy_windows.go`).
- **A4 факт** — EN 1539–1540 / RU 1235–1236. «Остаётся открытым: classic + TUN с правами исполняет `<Data>\bin\sing-box.exe`». `elevatedClassicStart` берёт путь из гейта `privilegedCoreCopyGate` — защищённую копию (`core/classic_privileged_windows.go:7-11, 58-65`). Удалить абзац, описать копию, `classic.log` и «Run anyway».
- **A5 факт** — EN 1490 / RU 1185. «TUN повышается только по явному действию». При включённом TUN лаунчер по умолчанию просит права сам при старте (`main.go:377`, `core/elevation.go:195-202`, настройка `elevate_on_start_for_tun`, `ui/settings_tab.go:295`). Добавить это поведение и настройку. README описывает верно.
- **A6 факт** — EN 162 (V5) / RU 164. «У `StateChanged` и `ConfigBuilt` ноль подписчиков». Подписчики есть: `StateChanged` — `ui/core_dashboard_tab.go:180`, `ui/configurator/configurator.go:947`; `ConfigBuilt` — `ui/core_dashboard_tab.go:228`, `ui/app.go:259`. Оставить в V5 только двойную доставку `VpnStateChanged` (шина и `UpdateCoreStatusFunc`).
- **A7 факт** — EN 197–202, 1206 / RU 200–206. «`events.go` определяет ровно три kind'а». Их четыре: добавлен `MachineAutoDeploy` (`core/events/events.go:45-59`). §11.9 этого же документа событие уже описывает.
- **A8 факт** — EN 204–210 / RU 208–214. Каталог событий устарел целиком. Издатели сейчас: `VpnStateChanged` — `core/controller.go:694`; `ConfigBuilt` — `core/rebuild.go:323, 389`; `StateChanged` — `core/services/state_service.go:207`, `presenter_save.go:195`, `core/debugapi_wiring.go:183`, `core/openconnect_certfix.go:178`, `core/machine_auto_deploy.go`; `ConfigBuilt` публикует и `ui/configurator/presentation/draft_reject.go:246`. Подписчики — A6, плюс `core/auto_update.go:72`, `ui/app.go:241`, `ui/machine_list_panel.go:213`. В `ConfigBuiltPayload` кроме `OK` есть `Warnings` и `DisabledNodes`. Переписать таблицу без номеров строк: они и состарились первыми.
- **A9 факт** — EN 216–231, 1129–1139, 1254 / RU 216–235, 939–949, 1034. «Консолидация событий ещё не сделана», `UpdateConfigStatusFunc` — основной механизм. Статус конфига доставляется шиной (комментарий `core/rebuild.go:403-409`); колбэк остался в двух местах: `core/rebuild.go:451`, `core/template_migration.go:277`. Статус ADR-070-3: «`ConfigBuilt`/`StateChanged` сделаны; остался колбэк `UpdateCoreStatusFunc`».
- **A10 факт** — EN 604–611, 664, 1148–1150 / RU 553–560, 602, 958. «Проверено: только `RebuildConfigIfDirty` вызывает `atomicWriteConfig(ConfigPath)`» (`core/rebuild.go:170`). Функции `atomicWriteConfig` нет. Файл пишется кандидатом `config.json.candidate`, проверяется ядром и переименовывается: `writeCandidate` / `promoteCandidate` (`core/rebuild_corereject.go:215, 228`) в цикле `coreRejectLoop` из `core/rebuild.go:264`. Инвариант «один писатель» для локального файла верен, механизм — нет. Заодно описать цикл «ядро отвергло узел → узел выключен → пересборка»: в архитектуре его нет вовсе.
- **A11 факт** — EN 782–787, 1152–1161, 1255 / RU 645–649, 962–971, 1035. `JSONBuilder` «существует и внедрён частично». Типа нет; в `core/config/outbound_jsonbuilder.go` две функции-помощника (`:16`, `:27`). Узлы эмитит `nodeflow.Emit` по таблицам реестра. ADR-070-5: часть про `JSONBuilder` пометить снятой, строку из §10.2 убрать.
- **A12 факт** — EN 1039–1044 / RU 857–862. Страж `tools/paths_guard` «запланирован, не реализован». Он есть (`tools/paths_guard/main.go`, `scan.go`) и стоит в CI (`.github/workflows/ci.yml:253`).
- **A13 факт** — EN 82, 83 (таблица слоёв), 138 / RU 83. «Сервисы и контейнер колбэков без Fyne». `core/uiservice/ui_service.go` импортирует пять пакетов Fyne и `systray`; `core/services/api_service.go:10` — `fyne.io/fyne/v2`; Fyne есть и в `core`.
- **A14 факт** — EN 69–75, 101–138, 150–152 / RU 70–76, 149–158. «Импорты только вниз». Фактические импорты вверх, которых нет ни в правилах, ни в таблице нарушений: `core/build` → `core/services` (L2→L3; `core/build/route_merge.go:9`, `rule_set_policy.go:14`); `core` и `core/services` → `api`, `core` → `core/debugapi` (L3→L4); `ui/configurator` → `ui/configurator/tabs`, `dialogs` (L5→L6); `internal/platform`, `internal/paths` (L0) → `constants`, `debuglog`, `process`, `srstag` (L1) — при этом схема обещает «L0: только stdlib». Либо добавить строками V6–V9, либо перенумеровать: `api` в L1/L2, `constants`/`debuglog`/`srstag` в L0, `configurator.go` в L6.
- **A15 факт** — EN 158 / RU 160 (V1). «`ui/traffic` сократил внутренние транзитивные зависимости до 8». Сейчас их больше 30 (`go list -deps ./ui/traffic`: через `core/uiservice` → `core/services`). Число убрать; верно, что пакета `core` среди них нет.
- **A16 факт** — EN 80 / RU 81. Профайлер `internal/traffic` — «только stdlib». Он импортирует `internal/daemonpb` и `internal/locale`.
- **A17 факт** — EN 303–309 / RU 307–313. «Вне `core/state` `CustomRules` читают только счётчики». Читают ещё сборка — `core/config_service_context.go:228` (когда `Rules` пусты), уборка наборов — `core/config_service.go:440`, и загрузка Конфигуратора — `presenter_state.go:399`.
- **A18 факт** — EN 591–593 / RU 540–543. Значок группы «⚖️ для `mode: round_robin`, 🎯 иначе». В коде: 🚦 balancer, 📌 hold, 🔻 failover, 🎯 fastest (`ui/servers_node_subtitle.go:374-400`).
- **A19 факт** — EN 1257 / RU 1037. Размеры и имена. `proxy_list_panel.go` 1701 → 2373; `add_rule_dialog.go` 568 → 954 (RU: 1154); `edit_dialog.go` 1095 → 1016. В RU файл назван `clash_api_tab.go` — такого нет.
- **A20 факт** — EN 1229–1236, 1258 / RU 1038. Числа строк: `outbound_generator.go` 694 → 1772, `wizard_dns.go` ~232 → 414, `presenter_state.go` ~325 → 451, `config_service.go` 538 → 580, `config_service_subscriptions.go` — 624. Рекомендация: убрать числа строк из документа совсем.
- **A21 лишнее** — EN 1209–1215. `buildTagSpec` → сейчас `buildTagSpecFromLegacy`; `sync_to_connections.go` удалён вместе с обратной синхронизацией. Пометить как историю или удалить с §10.1.
- **A22 лишнее** — EN 1092–1097. «Split-файлы SPEC 070 на месте: `sync_to_*`». Остался один `sync_to_legacy.go`.
- **A23 факт** — EN 33–40, 29–32 / RU 29–35. Список протоколов без Hysteria v1, HTTP, AnyTLS, MASQUE, TrustTunnel, OpenVPN, OpenConnect, Tailscale, хотя в `contract/registry/protocols` 18 схем подключений; «AmneziaWG 2.0» — разбираются и поля 3.x. Заменить списком-ссылкой на `contract/docs/generated/index.md`.
- **A24 факт** — EN 698 / RU 636. «Инвариант `Preset.ExecDir`». Поля нет, путь даёт раскладка `paths.Layout`. Удалить предложение.
- **A25 факт** — EN 1578, 1588, 1596 (в RU этого блока нет). «Ядро со SPEC 127», «SPEC 128» ведут на спеки лаунчера (state v8, интервал urltest). Это номера спек **ядра** sing-box-lx. Дать полный URL форка или убрать номер. То же самое ещё в трёх документах — см. раздел 21.
- **A26 факт** — EN 1544–1559 против 1600–1603. Таблица говорит «четыре вкладки» окна Service, ниже — «секции `widget.Accordion`». В коде аккордеон (`ui/service_window.go:135-152`). Привести к одному слову; то же в `DAEMON_AND_REMOTE` §2.3, §4.6.

### 1.2 Модель слоёв §2: пакеты

Названные в таблице пакеты существуют все. **Не названы ни в одном слое (пробел):**

| Пакет | Куда по импортам |
|---|---|
| `core/config/linkmap`, `core/config/nodeflow`, `core/config/registry`, `core/config/importrules` | L2 |
| `core/backup`, `core/warp`, `core/certpin`, `core/corereject`, `core/netiface`, `core/maintenance` | L2 |
| `internal/daemonpb`, `internal/emojitag`, `internal/jsonfmt` | L1 |
| `internal/dialogs`, `internal/nodewarn` | L7 или отдельная строка: оба с Fyne, `nodewarn` тянет `core/state` |
| `ui/configurator/autogroupform`, `ui/configurator/treepick`, `ui/configurator/tailscaledoc` | L6 |
| `contract` (встроенный реестр), корневой `main` | вне слоёв, назвать отдельно |
| `contract/tools/gendocs`, `tools/*` | инструменты, назвать одной строкой |

В RU строка L2 (RU 82) не называет ещё и `core/stateedit`. `core/main.go` в строке L3 (EN 82 / RU 83) не существует: точка входа — корневой `main.go`.

### 1.3 ADR

| ADR | Состояние |
|---|---|
| 070-1 слои | действует; проверки импортов в CI нет — верно; список нарушений неполон (A14) |
| 070-2 канон | верно, легаси-поля на месте |
| 070-3 события | статус устарел (A9) |
| 070-4 один писатель | инвариант верен, механизм другой (A10) |
| 070-5 резолвер | `JSONBuilder` не существует (A11) |
| 070-6 билдеры | верно помечен заменённым |
| 070-7 контроллер | верно; `controller.go` сейчас 1066 строк, решение «кто что делает после падения» вынесено в `core/crash_handler.go` — это часть цели про `CrashHandler` (EN 1252 / RU 1032) уже сделана |

### 1.4 Чего нет в русской копии (пробел)

RU короче на 331 строку. Заголовки совпадают (54 и 54), потери внутри разделов:

- **§6.1** (EN 493–573 / RU 490–522) — пять шагов сжаты в три абзаца: нет имён стадий и функций, правил импорта подписки (SPEC 213), `HWIDNotSupportedNotice`, проверочной генерации. Плюс **факт**: RU 494–496 говорит, что префикс/постфикс/маска применяются до дедупа; маски больше нет, а префикс ставится на эмиссии (EN 515–516, `EmitCanonicalSource`).
- **§7** (EN 615–844 / RU 564–664) — самая большая потеря. Нет абзацев: циклы по узлам пресета; большие подписки и три мемо; правила ссылкой; поля записи узла и пресеты `tunnel-ingress` / `tunnel-routes`; единый обходчик шаблона; предупреждения шаблона в отчёте сборки; гейты версии ядра (`GateConfigForCore`), стек TUN `go`, быстрый отказ, гейт правил, режимы `urltest`. В схеме нет зеркал DNS и слота пресета по оси.
- **§7a.3** (EN 963–970) — нет пункта о контейнере переменных `sections[]`.
- **§8** (EN 1092–1097) — нет абзаца о раскладке после SPEC 133.
- **§10.1** (EN 1203–1241) — стадии сжаты, стоит отсылка «подробный список — в английской версии».
- **§11.1** (EN 1301–1335) — нет всего о Taildrop, `state_dir_id` и каталогах Tailscale под демоном.
- **§11.2** (EN 1350–1389) — нет: урезанные списки групп и `GetGroup`; heartbeat владеет gRPC-сокетом; «область, а не видимая вкладка» с `CoreTarget`.
- **§11.5** (EN 1451–1456) — нет абзаца об отказах правил `reject`.
- **§11.8** (EN 1576–1604) — нет блока о `/admin/commands`, паспорте как источнике платформы, `packed`, сворачиваемых разделах; в таблице не назван `ui/service_commands.go`.

### 1.5 Не описано ни в одной версии (пробел)

- Страховка «ядро отвергло узел» (`core/rebuild_corereject.go`, `core/corereject`, `ui/core_rejected_notice.go`, `draft_reject.go`).
- Ошибка запуска ядра без перезапусков и окно IPv6 на Windows (`core/core_start_failure.go`, `core/ipv6_unavailable.go`).
- Отметки версий и `core/maintenance`, `core/ui_watchdog.go`.
- LX Backup (`core/backup`, 17 файлов) — нет в тексте архитектуры, только в инвентаре.
- §10 не знает о новой инспекции: дать ссылку на `SPECS/221-Q-O-CODE_INSPECTION_2026_12/SPEC.md`.

---

## 2. docs/ARCHITECTURE_PACKAGES

RU сдвинут на 2 строки (EN 251 = RU 253), содержание совпадает. Номера ниже — EN.

### 2.1 Файлы, которых нет в коде (лишнее)

| Строка EN | Написано | На деле |
|---|---|---|
| 251 | `core/config/subscription/hysteria2_ports.go` | удалён; диапазоны портов читает `core/config/linkmap` |
| 290 | `core/template/rule_utils.go` (`HasOutbound`, `GetDefaultOutbound`, `CloneRuleRaw`) | файла и функций нет — строку удалить |
| 486 | `business/source_local_wizard.go`, маркеры `WIZARD:` | удалён вместе с механикой |
| 491 | `business/preview_cache.go` | удалён; пул узлов — `node_pool.go` |
| 516 | `utils/comparison.go` | удалён; остались `constants.go`, `truncate.go` |
| 540–541 | `ui/clash_api_tab.go`, `_helpers`, `_render`, `_autorefresh` | `ui/proxy_list_panel.go`, `…_helpers.go`, `…_render.go`, `…_autorefresh.go`, `…_selector_reload.go` |
| 546 | `connection_local_daemon_darwin.go` | `connection_local_daemon.go` + `connection_local_daemon_stub.go` |
| 553 | `ui/settings_window.go` | нет; настройки — вкладка (`ui/app.go:89`) |
| 572 | `tabs/files_tab.go`, вкладка Files | нет; есть `final_tab.go` и вкладка Final |

### 2.2 Ложные описания (факт)

- **P1** — 7. «Отражает текущую раскладку» и ссылка на post-SPEC-070: из 876 файлов Go (без тестов) названы 494.
- **P2** — 189. `JSONBuilder{parts}`, `AppendField` — нет (см. A11).
- **P3** — 190. `FilterNodesExcludeFromGlobal` — нет.
- **P4** — 194. `ChainUnstripRequired` — нет; `strip` снят из ядра (`core/config/configtypes/chain_body.go:23, 57`), строка о «ключе `strip`, который требует тело» — лишняя.
- **P5** — 318. «Fyne-free» — см. A13. 334: «чтобы `core/services` не импортировал Fyne» — импортирует.
- **P6** — 322. `ExecDir` → раскладка `paths.Layout`. 335: `FocusOpenChildWindows` и одиночные окна визарда → реестр окон по цели, `WizardWindowEntry.FocusChildWindows` (`core/uiservice/ui_service.go:274-343`).
- **P7** — 340–341. «3 kinds» → 4, в `payloads.go` ещё `MachineAutoDeployPayload`.
- **P8** — 360, 388, 540, 601. Числа строк: 827 → 1066; 538 → 580; 1701 → 2373; 975 → 1016. Убрать.
- **P9** — 368, 369. «`_windows.go`: заглушки, движок закрыт / служба не установлена» — см. A3.
- **P10** — 390. «Sole writer» верно, добавить `rebuild_corereject.go` как место записи.
- **P11** — 446–449. `core/debugapi` описан пятью файлами из 23. Нет: `remote_*` (5 файлов), `daemon_*`, `chain_`, `backup_`, `raw_`, `impair_`, `ui_`, `state_crud_`, `log_level_endpoint`, `manifest`, `mutation_log`, `goroutines`, `pathparam_*`.
- **P12** — 457, 461–462. «v5-canonical», «Persisted v6 state schema + `MigrateCustomRules`, `MigrateSelectableRuleStates`, `NewWizardStateFile`». Функций нет; `WizardStateFile` — псевдоним `core/state.State` (`wizard_state_file.go:28`), схема v10. Полей `ParserConfig` и `Defaults` в `restoreParserConfig` тоже больше не заполняют.
- **P13** — 482, 489. `parseTemplateDNSOptions`, `EnsureRequiredOutbounds` — нет; есть `ExtractTemplateDNSTags`. 489: `LoadConfigFromFile` «предпочитает config.json» — читает только шаблон (первый параметр не используется, `business/loader.go:39`).
- **P14** — 532. «Главные вкладки: Core dashboard, Clash API…» → Local / Remote / Settings / Diagnostics / Help (`ui/app.go:78-99`).
- **P15** — 562. «… / Settings / Generate / Files» → Sources / Directions / Rules / DNS / Settings / Final, у машины ещё Target (`configurator.go:579-628`).
- **P16** — 65. «stdlib only» — см. A16; нет `grpc_tracker.go`, `rejected.go`.
- **P17** — 644, 649: в `ui/icons` нет `cloud.svg`; в `ui/components` — `wheel_forwarder.go`.
- **P18** — 630–639. Из 25 файлов `internal/fynewidget` названо 7. Нет `json_editor*.go`, `drag_reorder.go`, `list_panel.go`, `chip.go`, `flow.go`, `notice_bar.go`, `badge_dot.go`, `copy_button.go`, `clipboard.go`, `window_focus*.go`, `share_uri_secret_confirm.go`, `center_on_screen*.go`, `category_row.go`.

### 2.3 Пакеты, которых в инвентаре нет (пробел)

`core/config/importrules` (3 файла, 1066 строк), `ui/configurator/tailscaledoc`, `contract/tools/gendocs` (10 файлов, 3644 строки), `tools/l10n/hardcoded_check`, `tools/l10n/l10n_check`, `tools/paths_guard`, `tools/tplfmt`, `tools/win7guard`, `build/win7stub/go-fyne-pretty-view`.

### 2.4 Крупные файлы (больше 300 строк), которых нет в инвентаре (пробел)

Сгенерированные `internal/daemonpb/*.pb.go` не перечислены. Файл `core/config_service_subscriptions.go` назван сокращением `_subscriptions.go`.

- **core/** — `classic_privileged_windows.go` 304, `daemon_manager_windows.go` 494, `daemon_service_state_darwin.go` 333 (названы только суффиксом).
- **core/backup/** — `import10.go` 738, `rules_link.go` 580, `legacy_read_0x.go` 523, `file_keys_10.go` 310.
- **core/build/** — `dns_detour_sanitize.go` 529, `rule_tree_emit.go` 499, `rule_dns_mirror.go` 314.
- **core/config/** — `nodelink_resolve.go` 1096, `migrate_materialize.go` 576, `canonical_emit.go` 513, `node_materialize.go` 418, `tailscale_state_dir.go` 400, `build_report.go` 378, `node_build_gate.go` 310, `node_document.go` 304; `linkmap/tlv.go` 598, `linkmap/records.go` 367; `subscription/singbox_import.go` 437; `importrules/json.go` 358, `importrules/apply.go` 315.
- **core/debugapi/** — `remote_endpoints.go` 972, `state_crud_endpoints.go` 622, `remote_observe_endpoints.go` 584, `chain_endpoints.go` 495, `backup_endpoints.go` 454, `raw_endpoints.go` 448.
- **core/state**, **core/template** — `rule_parts.go` 361; `node_loop.go` 950.
- **internal/** — `platform/glprobe_windows.go` 955, `platform/winservice_windows.go` 619, `platform/glstate.go` 481, `fynewidget/drag_reorder.go` 605.
- **ui/** — `proxy_list_panel.go` 2373, `servers_node_diagnostics_tab.go` 978, `service_commands.go` 840, `servers_node_network_tab.go` 679, `servers_filter_window.go` 623, `service_tabs.go` 597, `servers_filter.go` 596, `service_source_local.go` 585, `service_window.go` 582, `diagnostics_tools.go` 560, `servers_node_info_wireguard.go` 528, `servers_openconnect_auth.go` 507, `servers_node_taildrop.go` 461, `servers_node_info_chain.go` 446, `service_model.go` 441, `core_runtime_window.go` 432, `core_rejected_notice.go` 420, `proxy_list_panel_autorefresh.go` 395, `core_dashboard_tab_status.go` 393, `servers_openconnect_certfix.go` 391, `connection_local_daemon.go` 373, `machine_edit_window.go` 363, `settings_storage.go` 333, `machine_heartbeat.go` 326, `diagnostics_network_quality.go` 313.
- **ui/configurator/business/** — `node_form_model.go` 999, `node_move.go` 841, `root_name_refs.go` 621, `node_form_labels.go` 463, `detour.go` 440, `config_nodes.go` 403, `folder_server_targets.go` 388, `direction_delete.go` 351, `source_input.go` 337.
- **ui/configurator/dialogs/**, **presentation/** — `add_server_dialog.go` 647, `warp_quickstart.go` 618, `warp_dialog.go` 592, `node_form_view.go` 523; `presenter_target.go` 303.
- **ui/configurator/tabs/** — `source_folder_drilldown.go` 1210, `source_group_tab.go` 924, `source_awg_edit.go` 597, `preview_node_ops.go` 587, `final_tab.go` 572, `source_tailscale_edit.go` 510, `rule_link_dialogs.go` 453, `settings_interface_pick.go` 453, `source_import_rule_editor.go` 403, `copy_highlight.go` 388, `source_body_edit.go` 361, `source_import_rules_tab.go` 352, `folder_add_nodes.go` 350, `source_identity_block.go` 350.
- **ui/traffic/** — `by_client_view.go` 562 (и `by_rule_view.go`).
- **contract/tools/gendocs/** — `scheme.go` 893, `warnings.go` 374, `linkparams.go` 337.

---

## 3. docs/DATA_FLOW

- **D1 факт** — EN 366 / RU ~365. «schema v6» → v10.
- **D2 лишнее** — EN 19–28 / RU 19–28. `InvalidateTemplateIfStale` («stale → unlink, UI покажет Download Template») и `extractEmbeddedTemplate`. Обеих функций нет, шаблон в бинарь не встроен. На деле `RefreshTemplateIfStale` качает закреплённый шаблон в фоне и подменяет атомарно (`core/template_migration.go:82, 219`), чтение — `template.ResolveTemplate(layout)` (`core/template/resolve.go:45`). `TEMPLATE_REFERENCE` §8 описывает верно — взять оттуда.
- **D3 факт** — EN 30 / RU 30. `LoadTemplateData(execDir)` → принимает `paths.Layout` (`core/template/loader.go:271`).
- **D4 лишнее** — EN 62, 66, 289 / RU 62, 66, 288. `ApplyRulesLibraryMigration`, `RefreshDerivedParserConfig` — функций нет; модель держит один список `GlobalOutbounds` и ревизию (`BumpRevision`). Строку «sync over both views ×1/×2» заменить одной записью (`presenter_sync.go:242-262`).
- **D5 факт** — EN 50, 64 / RU те же. `MigrateOutboundsToReferencedShape` нарисован внутри `state.Load`; он вызывается в `presenter.LoadState` (`presenter_state.go:429`), следом `SyncOutboundsWithTemplate` (`:430`), а не `SyncOutboundsWithActivePresets`. То же имя заменить в §4 (EN 287).
- **D6 факт** — EN 72–74 / RU те же. «`LoadConfigFromFile` предпочитает блок `@ParserConfig` из config.json». Читает только шаблон (`business/loader.go:39`).
- **D7 факт** — EN 160–165 / RU 160–165. `atomicWriteConfig(ConfigPath)` — см. A10.
- **D8 факт** — EN 283 / RU 282. `v6.SyncDNSOptionsWithActivePresets` — пакета `v6` нет, это `core/state`.
- **D9 факт** — EN 188–189 / RU те же. Правила: `body.match`, «набор на каждый `refs[]`». С v9 тело — дерево условий, ссылки внутри `body`; эмиссия — `core/build/rule_tree_emit.go`; сборку ведёт `ResolveRouteTagged` (`core/build/resolve_route.go:204`), `ResolveRoute` — обёртка с меньшим набором параметров.
- **D10 пробел** — §3: нет гейтов под версию ядра (`GateConfigForCore`, быстрый отказ, стек TUN, режимы групп), циклов по узлам пресета, проверки кандидата ядром, зеркал DNS. Есть в EN ARCHITECTURE §7 — достаточно ссылки.
- **D11** — EN 6, 373–381: номера спек без ссылок (см. раздел 21); таблицу «Source SPEC» можно удалить — история.

---

## 4. docs/WIZARD_STATE

- **W1 факт** — EN 120 / RU 120. Заголовок «Top-level schema v6 (canonical)». Канон — v10: корень `meta, sources, directions, rules, vars, dns, warp` (`core/state/disk_v8.go:80-88`), `meta.schema` — объект. Пример под заголовком смешивает v6 (`version: 6`, `connections`) с формами v8 (`dns`, `warp`, `num`). Нужен новый раздел с формой v10, v6 — в приложение «читается миграцией».
- **W2 факт** — EN 185–250, 299, 427–437, 697, 737–739 / RU 183–, 422, 730. Разделы §3.1–3.3, §3.7 и таблица §4 описывают `connections.sources / outbounds / defaults / direction_outbounds` как действующее хранение. Их нет с v7. Писать по `core/state/sources_v7.go`.
- **W3 пробел** — полей действующей схемы в документе нет: у узла `origin{kind,raw,sub_url}`, `body`, `detour` (NodeLink), `hops`, `group{group_type,default,members,strategy}`, `service`, `state_dir_id`, `taildrop_double_copy`, `reason`, `warnings`, `rule_tag`, `rule_changes`, `disabled_by_rule`; у источника `tag_policy`, `replace`, `identity{user_agent,send_hwid,hwid,device_os,ver_os,device_model,hash_device_model}`, `relays_in_directions`, `import_rules`, `import_rules_enabled`, `update_status`, `pending_disabled` (`sources_v7.go:300-661`, `subscription_identity.go:29-35`); у правила `dns{enabled,serverTag,forceIpv4,blockHttps,fixedIps}` и `resolve` (`rule_types.go:138-206`) — в таблице §3.4 их нет, хотя в примере `dns` есть.
- **W4 факт** — EN 72–73 / RU ~72. `user_agent`, `hwid`, `send_hwid`, `hash_device_model` названы полями подписки. Они лежат в объекте `identity`; плоская форма только читается (`disk_v8_flat_identity.go`).
- **W5 факт** — EN 714 / RU 705. Режимы `auto.mode`: `least_test | round_robin`. Сейчас `fastest` (ключа нет) `| balancer | hold | failover` — сам документ говорит это в шапке (EN 8–15).
- **W6 факт** — EN 1045 / RU 1029. «Save пишет текущую форму — сегодня v9» и цепочка «v5 → … → v9» → v10.
- **W7 пробел** — EN 1032–1043 / RU 1016–1027. В таблице миграций нет строки v9 → v10 (`core/state/auto_mode_migrate.go`; копия `state.json.v9.bak`, `core/state/save.go:195-245`).
- **W8 факт** — EN 1035, 829 / RU 1019, 816. Копия «`state.json.v5.bak`» и «по аналогии с `.v5.bak`». Для v2–v6 суффикс один — `.v6.bak` (`core/state/load_router.go:264`), и пишется он до миграции, а не «при первом preset-правиле». Строка v2–v4 «копии нет» тоже неверна.
- **W9 факт** — EN 114–116 / RU 114–116. «ExecDir… в dev-сборке рядом с бинарём», ссылка на SPEC 022. Пути дают AppDir/DataDir/LogDir (`internal/paths/paths.go`). Заменить ссылкой на ARCHITECTURE §7a.
- **W10 факт** — EN 556, 571 / RU 549, 562. `clash_secret` — «bearer для Debug API». Это секрет Clash API; токен Debug API — `debug_api_token` в `settings.json`.
- **W11 факт** — EN 862–864 / RU 848–850. «Удалять можно только `user`-серверы DNS». Шаблонные удаляются, кроме `required` и удерживаемых ссылкой (`state.DNSServerHolders`; §3.6 того же документа, EN 608–617).
- **W12 факт** — EN 905–911 / RU 893–897. Таблица §7: у `inline` «id (ULID), `body.name`, `body.match`, `body.outbound`», у `preset` — `body.vars`. С v8 `name`, `vars` на записи, тело — правило sing-box.
- **W13 лишнее** — EN 286–290, 204 / RU ~203. Каталог `strip` цепочки. Поле снято и отбрасывается при чтении (`sources_v7.go:818, 855`); строка 204 это уже говорит, абзац ниже — противоречит.
- **W14 лишнее** — EN 427–437: `defaults.reload` / `max_nodes` живут в настройках приложения; `State.Defaults` только читается из старых файлов (`core/state/state.go:117-122`).
- **W15 лишнее** — EN 817, 949, 953 / RU 804, 934, 938. `ApplyPresetOutboundsToParserConfig`, `ApplyRulesLibraryMigration`, `RefreshDerivedParserConfig` — функций нет.
- **W16 лишнее** — EN 1063, 1069, 1071 / RU 1047, 1053, 1055. `diskStateV6`, `migrateV5ToV6`, `isV5`, `isV6`, `parseV4File` — нет. 1064: константы — `SchemaVersionV10`, `SchemaMetaV10`.
- **W17 пробел** — §11 не называет `sources_v7.go`, `migration_v6_to_v7.go`, `rule_tree.go`, `rule_tags.go`, `subscription_merge.go`, `schema_gate.go`, `auto_mode_migrate.go`.
- **W18 факт** — EN 439, 586, 597: «`v6.Rule`», «`v6.DNSServer`» — пакет `v6` слит в `core/state`.
- **W19 факт** — EN 698–701 / RU ~690. «Правила не могут указывать на узел». Уже могут на корневой сервер, цепочку, авто-группу и сервер папки (v2.4.7 и v2.4.12, `core/state/folder_targets.go`); нельзя только на узлы подписок. EN 707 «тег Направления неизменяем» — переименование есть (`business/direction_rename.go`).
- **W20** — EN 204: «ядро со SPEC 165» ведёт на спеку лаунчера (раздел 21).

---

## 5. docs/TEMPLATE_REFERENCE

- **T1 факт** — EN 43–59, 74, 341–359 / RU 43–57, 73, 339–355. Верхний уровень: `selectable_rules`, плоский `vars`. В поставляемом шаблоне ключи `parser_config, sections, config, dns_options, presets, params, group_templates`: переменные в 12 разделах `sections[]` (53 штуки), `selectable_rules` нет.
- **T2 лишнее** — EN 72, 310 / RU 71, 303. «`selectable_rules` загружается в `TemplateData.SelectableRules`», `ParseSelectableRules`. Поля и функции нет (`core/template/loader.go:73`). `WIZARD_TEMPLATE` (EN 38) говорит правильно — ключ удалён.
- **T3 факт** — EN 412–413 / RU 403–404. «Шаблон вшит в бинарь и извлекается в `bin/`». Директивы `go:embed` для шаблона нет: он поставляется файлом в AppDir или скачивается в DataDir.
- **T4 факт** — EN 417 / RU 408. `.github/workflows/release.yml` — такого файла нет; ссылка вставляется в `build/build_darwin.sh:232`, `build_linux.sh:137`, `build_windows.bat:200` и `.github/workflows/ci.yml:596`.
- **T5 факт** — EN 418. «Константа `RequiredTemplateRef`» — переменная (иначе `-ldflags -X` не сработал бы).
- **T6 факт** — EN 378–383 / RU 370–375. «Глобальные переменные внутри пресета не видны, доступ между областями запрещён». Тело пресета видит и переменные шаблона: `presetSubstitutionScope(presetVars, globalDecls, …)` (`core/build/preset_expand.go:759-776`).
- **T7 факт** — EN 153–154. «Переменная отфильтрована `if` → подстановка падает → пресет пропущен». Сейчас ключ или элемент выпадает, а неполный фрагмент снимается с `template_fragment_dropped` (`preset_expand.go:745-757`).
- **T8 факт** — EN 688–694 / RU 681–684. `@runtime.*`: только `platform` и `arch`, только в предикатах. Есть третье поле `target` (`local`/`remote`, `core/template/substitute.go:80, 511`), и все три разрешены значениями в `config`.
- **T9 факт** — EN 780–806 / RU 770–792. «В `default_value` с `#if` ссылки на другие `vars[]` запрещены». Разрешены переменные, объявленные выше (`core/template/template_validate.go:325-333`, `vars_default.go:40-50`). Функция `ForPlatform` → `ForTarget` / `ForTargetIn`.
- **T10 факт** — EN 271–281 / RU 264–274. Пример с `auto-proxy-out` как обязательным. В шаблоне такого тега нет: `proxy-out` (`required`, со своим `auto`), `vpn ①`, `vpn ②`. Строка EN 67 верна.
- **T11 факт** — EN 73, 93–94, 103, 113, 156, 329 / RU те же разделы. `state.connections.outbounds`, `state.dns_options.*`, `rule.body.vars` → `directions`, `dns.*`, `vars` записи (с v7/v8).
- **T12 факт** — EN 344–358, 710–718, 727–773, 816–900 / RU 339–, 699–, 794–. Каноническая форма условия показана ключом `if`/`if_or`. В поставляемом шаблоне `if` не встречается ни разу, `#enable` — 37 раз. Сделать канонической `#enable`, `if` назвать читаемой старой формой.
- **T13 лишнее** — §10 «Formatting style» (EN 808–901 / RU 794–887) спорит с §1 (EN 33–39): вид файла определяет `tools/tplfmt` и проверяет `TestWizardTemplateFormatted`. Правила «`default_value` отдельной строкой», «шапка одной строкой» утилита не выполняет. Удалить §10, оставить команду. То же §8 в `WIZARD_TEMPLATE`.
- **T14 факт** — EN 832–838: `tun_mtu` показан `text` со значением `1492`; в шаблоне — `int`.
- **T15 факт** — EN 326. «`TemplateData` неизменен, правка шаблона требует перезапуска». Каждая пересборка читает файл заново (`core/rebuild.go:438, 520`, `core/config_service.go:557`); перезапуск нужен только уже открытому Конфигуратору.
- **T16 пробел** — EN 82–127, 905–918: нет полей пресета `num`, `sortable`, `locked`, `dns_rules` (в шаблоне используется именно оно, `dns_rule` — ни разу); нет файлов `substitute_canon.go`, `node_loop.go`, `var_sections.go`, `resolve.go`, `target.go`, `cond_deps.go`.
- **T17 факт** — EN 921: «`state.json` v6 format» → v10. EN 912: интерфейс `PresetLite` живёт в `core/state`, а не в `preset_lite.go`.

---

## 6. docs/WIZARD_TEMPLATE

- **S1 факт** — EN 8–10, 501–502 / RU 8–9, 500–501. Расположение `<каталог бинаря>/bin/…`, в бандле. Читается пара DataDir → AppDir (`core/template/resolve.go:45`); правка файла в бандле при наличии скачанного в DataDir не действует. Подсказать: путь видно в Settings → Storage → Template.
- **S2 пробел** — EN 19–38: в списке ключей нет `group_templates`.
- **S3 пробел** — EN 72–83, 86–95 / RU 74–79. Типы: нет `interface` и `outbound` (в шаблоне есть, `ui/configurator/tabs/settings_tab.go:855, 927`). `wizard_ui`: нет `target` (вкладка Target машины, `core/template/target.go:84`). Нет ключа `#enable` и формы `on_change`.
- **S4 факт** — EN 319 (врезка под §6.1) / RU 318. «`text_list` в переменных пресета не поддерживается». Поддерживается (`core/template/preset_loader.go:375`), им пользуется `tunnel-ingress`. Не поддерживается только `secret`.
- **S5 пробел** — §6 (EN ~290–306 / RU 288–304). Нет `num`, `sortable`, `locked`, `dns_rules` (список), `for_each_node`, `for_each_node_do` (`core/template/preset_types.go:28-120`); у `PresetVar` нет `default_value`, `ref`, `required`, `unique`, `wizard_ui: "internal"`; у DNS-сервера — `inet4_range` / `inet6_range` для `fakeip`; у outbound — `auto`, `disabled`.
- **S6 факт** — EN 239–250, 499 / RU 239–249, 498. `@runtime.*` — «только `platform`/`arch`», «только в предикатах» → плюс `target`; §2 этого же документа (EN 57–59) говорит верно.
- **S7 факт** — §7 (EN 351 / RU 350). «Узлы вставляются между маркерами». Маркеров нет с v2.4.6: конфиг — чистый JSON (`b9260048`).
- **S8 факт** — §6 «своя область видимости» — см. T6.
- **S9 лишнее** — §8, стиль — см. T13.

---

## 7. docs/API

Маршруты: 102 пути из `core/debugapi` сверены с документом; каждый описан, включая зеркала `/remote/machines/{id}/…` в сокращённой записи. Лишних путей в документе нет.

- **I1 факт** — EN 459–461 / RU 457–459. «Локальный демон (macOS)», «группа только в darwin-сборке». Группа собирается и для Windows x64/arm64 (`core/debugapi_wiring_daemon.go`).
- **I2 факт** — EN 366–367 / RU 366. «не-macOS — без `/daemon/*`» → «Linux и Windows 7 — без».
- **I3 факт** — EN 109. Русские слова в английском тексте: «state v8 — до v8 ключ назывался `dns_options`».
- **I4 факт** — EN 484, 518 / RU те же строки таблицы. «core SPEC 165», «core SPEC 164» ведут на спеки лаунчера (раздел 21).
- **I5 факт** — EN 618 / RU 612. «Логи — в `bin/logs/`» → LogDir, `log_dir` из `GET /debug/paths`; этот же документ пишет правильно в EN 186. Для машины есть `GET …/logs`.
- **I6 факт** — EN 34–36, 623 / RU те же: `bin/settings.json` — относительно каталога данных, а не программы. Добавить «в каталоге данных».
- **I7 факт** — EN 23, 54, 349: примеры `v2.4.7` / `1.14.8-lx.51`; выпущена v2.4.12, пин `1.14.10-lx.59` (`internal/constants/constants.go:200`). Поставить условные версии, чтобы не обновлять каждый раз.
- **I8 пробел** — «capabilities» (EN 365): названы `remote`/`daemon`/`raw_grpc`, есть ещё `ui` (`core/debugapi/server.go:166-172`).
- **I9 пробел** — таблица файлов (EN 625–642 / RU 619–636): нет `remote_*.go`, `daemon_*.go`, `chain_endpoints.go`, `raw_endpoints.go`, `impair_endpoints.go`, `settings_endpoints.go`, `manifest.go`.
- Рядом, не документ: комментарий `core/debugapi/server.go:475` обещает `rebuilt`, ответ его не содержит; документ об этом честно пишет (EN 271). Исправить комментарий и убрать примечание.

---

## 8. docs/DAEMON_AND_REMOTE

- **R1 факт** — EN 30 / RU 30. Платформы демона: «только macOS (Windows — SPEC 141, с ядром v1.14.2-lx.2)» → «macOS; Windows 10/11 x64 и arm64».
- **R2 факт** — EN 49–52 / RU 49–51. «`*_windows.go` — заглушки, движок закрыт» — см. A3.
- **R3 факт** — EN 536–540 / RU 524–526. «Daemon — пока только macOS».
- **R4 факт** — EN 71–75 / RU 71–73. «Лаунчер никогда не выполняет привилегированные операции сам». Верно для macOS; на Windows исполняет через одно окно UAC (`DaemonOpsElevated = true`, `core/daemon_manager_windows.go`).
- **R5 факт** — EN 520, 529–530 / RU 508, 517. `/daemon/*` «darwin», «вне darwin — без» — см. I1.
- **R6 пробел** — весь §2: нет описания Windows — установка из окна «TUN needs administrator rights», служба SCM `sing-box-lxd`, защищённая копия в Program Files, состояние в ProgramData, автосопряжение, системный прокси, `classic.log`. Отдельные упоминания есть только в §2.3.
- **R7 факт** — EN 35 (строка «Привилегии») — только про macOS; EN 81–83: команды `sudo`, для Windows — PowerShell с правами администратора.
- **R8 факт** — EN 193–215, 470–478: «вкладки» окна Service → сворачиваемые разделы (A26).
- **R9 пробел** — EN 310–323: в таблице записи машины нет `auto_deploy_subscriptions`, `last_auto_deploy`, `state_dir` (последнее поле названо только в тексте).
- **R10 факт** — EN 535–551: порог копии «lx.12+» записан без линии ядра; читателю с ядром 1.14.10 непонятно. Писать полной версией `1.14.1-lx.12`.
- **R11** — документ стоит в разделе «для пользователей» индекса, но на треть состоит из имён функций и build-тегов (EN 39–56, 443–449). См. решения, п. 6.

---

## 9. docs/TEST_README

- **E1 факт** — EN 19–57 / RU те же. «Рекомендуется запускать `./build/test_*.sh`», примеры `go test ./core/... ./internal/... ./api/...`. Правила проекта (`AGENTS.md:51-56`, `SPECS/CONSTITUTION.md:150`) это запрещают: локально только `go build ./...` и свой тест по имени, полный прогон — `gh workflow run ci.yml --ref develop -f run_mode=tests`. Документ о CI молчит. Добавить раздел «что запускать»; скрипты назвать входом CI (`ci.yml:222-245`).
- **E2 факт** — EN 65–73 / RU 60–70. Счётчики: `subscription` 34/240 → 53/285; `core/config` 53/335 → 138/605; `core/build` 20/141 → 64/244; `core/state` 13/72 → 34/164; `core/services` 9/48 → 18/62; `internal` 23/79 → 39/127; `ui` 40/181 → 126/486; `api` 3/4 → 4/5. Нет `core/debugapi` 19/83, `core/template` 23/174, `core/backup` 22/111, `core` 34/97. Вступление само говорит, что числа врут, — колонки убрать.
- **E3 факт** — EN 82–91 / RU 77–86. Корпус: `uri` «282», `template` «94» — сейчас 895 и 603 файла; нет каталогов `authored`, `form`, `node_edit`, `rule_dns`, `rule_link`, `rule_tree`.
- **E4 факт** — EN 121 / RU 121. `TestAllKeysPresent` — такого теста нет; полноту перевода проверяет `tools/l10n/l10n_check` в CI (`ci.yml:248-252`).
- **E5 факт** — EN 68. «`core/state`: загрузка v2–v6» → v2–v10.

---

## 10. docs/BUILD_WINDOWS, docs/BUILD_LINUX

- **B1 факт** — BUILD_LINUX EN 127 / RU 127. «Если `sing-box` есть в `PATH`, берётся он, иначе `bin/sing-box`». Порядок обратный: `SINGBOX_LAUNCHER_CORE` → DataDir → AppDir → `PATH` последним (`internal/platform/singbox_exec_path.go:32-90`). Каталог `bin/` — в `~/.local/share/singbox-launcher`, а не рядом с программой.
- **B2 факт** — BUILD_LINUX EN 129 / RU 129. «TUN — в README, раздел про capabilities». Подробности — в `TROUBLESHOOTING.md#linux`; `setcap` ставится на ядро.
- **B3 пробел** — BUILD_WINDOWS, «Manual build»: без `-ldflags -X …AppVersion / RequiredTemplateRef` собирается dev-версия, которая не обновляет шаблон (`isDevAppVersion`, `core/template_migration.go:315`). Скрипт их ставит. Одной строкой; то же для ручной сборки в BUILD_LINUX.
- **B4 пробел** — BUILD_WINDOWS, установщик: «`/DDaemonService` (after SPEC 141)». SPEC 141 выпущена, но в релизный установщик задача не входит: CI только компилирует вариант на заглушках (`ci.yml:727`). Написать прямо.
- Требование Go 1.26 в обоих документах верно (`go.mod:3`), неверно в README (M2).

---

## 11. docs/RELEASE_PROCESS и .github/workflows/README.md

Режимы, джобы, состав файлов и правило «тег отдельным push» с `ci.yml` совпадают.

- **L1 пробел** — нигде нет Homebrew: после релиза обновляется cask в `Leadaxe/homebrew-tap` (тело релиза в `ci.yml:1001-1007` его обещает, README тоже). Добавить пункт в §1.6 и чеклист §4.
- **L2 факт** — EN 144, 285. `gh release view --json isLatest,…` падает: «Unknown JSON field: "isLatest"» (проверено командой). Последний релиз смотреть через `gh release list` или `gh api repos/…/releases/latest`; из JSON оставить `isPrerelease,isDraft`.
- **L3 факт** — EN 129 (§1.5): совет `git reset --hard` + `--force-with-lease` для `develop` спорит с запретом `reset` в `AGENTS.md` (правила общей копии). Удалить абзац.
- **L4 факт** — EN 24. Пример `docs/release_notes/0-8-7-1-g50c7352-prerelease.md` — пометить как пример (файла нет).
- **L5 факт** — `.github/workflows/README.md:58`. `ui/clash_api_tab_helpers.go` → `ui/proxy_list_panel_helpers.go`.
- **L6 пробел** — `.github/workflows/README.md`: не названы `contract.yml` (сам запускается на push в `develop`) и `claude.yml`; нет шагов l10n и `paths_guard`.

---

## 12. docs/TRAFFIC_PROFILER

RU короче из-за переноса строк: содержание совпадает, абзацы те же.

- **F1 пробел** — вкладка **By client** у машины (`ui/traffic/window.go:196`) описана только намёком «per-client».
- **F3 факт** — EN 7–8 / RU 7–8: пользовательский документ начинается с путей `SPECS/059…`, `SPECS/099…`. Убрать.
- Пределы (5 сессий, 50 000 событий, 3 часа; окно 60 с × 3000) совпадают с `internal/traffic/session.go:10-12`, `profiler.go:16-17`.

---

## 13. docs/Protocols

- **O1 факт** — EN 58–72, 84–85 / RU 62–70, 79–. «Массив в формате sing-box не разбирается (016, не реализовано)». Разбирается: одиночный outbound, массив, целый конфиг, массив конфигов (`core/config/subscription/body_classify.go:21-28`, `singbox_import.go:101`). Описать четыре формы, упоминания 016 убрать.
- **O2 факт** — EN 82–85 / RU 79. «Звено `dialerProxy` — только `socks` и `vless`, иначе узла нет». Звено ведёт тот же движок, что и узел; отвергаются служебные протоколы (`core/config/subscription/xray_json_array.go:921-941`).
- **O3 факт** — EN 72. «Массив даёт по одному узлу на элемент». Элемент с балансировщиком даёт группу (`xray_balancer.go`); одиночный объект Xray тоже принимается (`BodyKindXrayConfig`, `body_classify.go:41-53`).
- **O4 факт** — EN 46 / RU 46. «Апстрим плюс ровно две клиентские фичи». У форка их больше: MASQUE, `chain`, TrustTunnel, OpenConnect, DNS-группа, `lxd` и другие (см. `AGENTS.md` форка). Дать ссылку на индекс фич.
- **O5 факт** — EN 54 / RU 54. AWG «2.0» с полями `jc…i5`. Реестр ведёт и AWG 3.x (`contract/registry/protocols/wireguard.json`). Добавить; порог `1.13.13-lx.6` исторический.
- **O6 факт** — EN 95–97 / RU 96. `ParsedNode.Warnings []string` → `[]Warning{code, path, value, params}` (`core/config/configtypes/types.go:1056-1070`).
- **O7 факт** — EN 122 / RU 122. «Этот файл (`docs/ParserConfig.md`)» — строка перенесена из другого документа.
- **O8 лишнее** — EN 156 / RU 153. `GetEndpointMapByTag` — функции нет.
- **O9 факт** — EN 177–179 / RU 175. «`http` в ссылку не кодируется». Кодируется, как и `hysteria` (`contract/registry/protocols/http.json`, `hysteria.json`: `emit.share_uri: true`). В таблице поддержанных нет обоих; `socks` выдаёт и `socks4://`, `socks4a://`.
- **O10 лишнее** — EN 183 / RU 179. «Вкладка Servers», ключи `servers.menu_context_type_unknown`, `servers.menu_copy_link`, `servers.copy_link_*`. Таких ключей нет: ключ — английский текст. Список серверов — слева на Local и Remote.
- **O11 факт** — EN 209, 224 / RU ~204. «MTU clamp как у `vpn://`». MTU сохраняется как написано (EN 203 говорит верно).
- **O12 факт** — таблица EN 161–175, строка `ssh`: «встроенный `private_key` в ссылку не кодируется». Кодируется: параметр есть в реестре (`contract/registry/protocols/ssh.json`, `emit.param_order`; страница `ssh.md:57`), а ссылка с ключом выдаётся после подтверждения (`core/config/subscription/share_uri_secret.go`). Для пользователя это вопрос безопасности — написать про подтверждение.
- **O13** — ссылки на спеки кодом вместо ссылок — 12 мест (раздел 21).

---

## 14. docs/ParserConfig

Документ помечен устаревшим (EN 5–17). Ложно почти всё, что в нём ещё осталось своего: схема «v6» и хранение в `connections` (EN 19, 70, 88), ключ `parser_config` в `state.json`, `tag_mask` (снята), `fold` (сейчас `replace`), `disabled_nodes`, `exclude_from_global`, каталог `strip`, режимы `least_test`/`round_robin`, маркеры `@ParserSTART` и запись между ними (раздел «The marker section», шаг 8), скачивание через `proxies[].source`, кнопка «Update Config» на вкладке «Core», «не поддерживаются Hysteria 1» (EN 39), `config.PrepareSourceFolds` (EN 251, функции нет), «14 протоколов» (RU 244 — «13 схем»).

**Рекомендация: удалить.** Уникального и верного — три куска, их перенести:

1. переменные `{$tag} {$scheme} {$protocol} {$server} {$port} {$label} {$comment} {$num}` с примерами → пользовательский документ (в `SPECS/features/sources.md` они есть одной строкой);
2. ключи и вид шаблонов `skip` (`tag`, `host`, `label`, `scheme`, `fragment`, `comment`; `literal`, `!literal`, `/re/i`) → `DIRECTION_FILTERS.md`;
3. ограничения цепочек (`chain_detour_conflict` и соседние) → страница `contract/docs/generated/protocols/chain.md` или новый раздел о цепочках.

Ссылки, которые надо переставить: `AGENTS.md`, `README.md`/`.ru.md`, `bin/README.md`, `docs/README`, `ARCHITECTURE`, `Protocols`, `WIZARD_TEMPLATE` (обе версии), комментарии в `ui/configurator/tabs/source_tab.go`, `ui/configurator/outbounds_configurator/edit_dialog.go`, `core/config/outbound_filter.go`; в старых спеках (около 55 файлов) — оставить файл-указатель на 5 строк, чтобы ссылки не порвались.

---

## 15. SPECS/README, CONSTITUTION, IMPLEMENTATION_PROMPT, AGENTS.md

**Противоречия между собой:**

- **C1 факт** — проверки. `SPECS/README.md:51` (чеклист закрытия, п. 1) и `SPECS/IMPLEMENTATION_PROMPT.md` («Контракт выхода» п. 4; «Definition of Done») требуют локально `go test ./...` и `go vet ./...`; `AGENTS.md:51-56, 94` и `CONSTITUTION.md:150` это запрещают. Править первые два.
- **C2 факт** — тесты. `IMPLEMENTATION_PROMPT.md` §6: «на нетривиальную логику — юнит-тесты, happy path + 1–2 крайних»; `AGENTS.md:56`, `CONSTITUTION.md:152`: только data-критичные, один на волну.
- **C3 факт** — Git. `IMPLEMENTATION_PROMPT.md` («Работа с Git»): коммиты только по прямому указанию; правила общей копии в конце `AGENTS.md` исходят из того, что исполнитель коммитит свои файлы. Свести к `AGENTS.md`.
- **C4 факт** — язык комментариев. `CONSTITUTION.md:166` — «на английском, длинные пояснения на русском»; `IMPLEMENTATION_PROMPT.md` — «русский и английский». На деле большая часть комментариев русские.
- **C5 факт** — `AGENTS.md:43` запрещает упоминать агентов в документах; `IMPLEMENTATION_PROMPT.md` — раздел «Контракт выхода (что должен вернуть Cursor)», и сам `AGENTS.md:1` — «(Cursor, Codex и др.)».

**С кодом:**

- **C6 факт** — `AGENTS.md:47`. `ui/wizard/business` → `ui/configurator/business`. `core/network_utils` — файл `core/network_utils.go`, а не пакет (так же `IMPLEMENTATION_PROMPT.md:147`).
- **C7 факт** — `AGENTS.md:3`: репозиторий назван **singbox-launch**.
- **C8 факт** — `CONSTITUTION.md:64`. «Пути строятся от `ExecDir`» → AppDir / DataDir / LogDir (`internal/paths`). Строки 62–63: `bin/`, `logs/` — внутри DataDir и LogDir.
- **C9 факт** — `CONSTITUTION.md:35`. Инвариант «UI не обращается к `core/` напрямую, только через контроллер/сервисы». 291 вхождение: столько файлов `ui/` (с тестами) импортируют пакеты `core/…` напрямую. Правило не действует; ближе к делу «UI не ходит в сеть сам, `business` не импортирует Fyne» — нужно решение (п. 5).
- **C10 лишнее** — `IMPLEMENTATION_PROMPT.md:200` и список ниже. Переменная `SINGBOX_DEBUG` — в коде нет; уровень ставит сборка (`internal/debuglog/debuglog.go:66`).
- **C11 факт** — `IMPLEMENTATION_PROMPT.md`, §16: `debuglog.LogTextFragment` — функции нет; §«Язык комментариев»: пример `LoadTemplateData(templatePath string)` — сигнатура другая, `selectable_rules` нет.
- **C12 факт** — `CONSTITUTION.md` — нумерация подразделов сдвинута: в разделе 2 — 1.1–1.5, в 3 — 2.x, в 4 — 3.x. Ссылка `AGENTS.md` «разделы 5, 8.2, 11» верна.
- **C13 факт** — `SPECS/README.md:9-22`. Таблица типов F/B/Q и статусов N/W/O/C. На деле есть тип **R** (5 папок) и статусы **M** (063, 072), **S** (055), а в 029 и 031 буква **С кириллическая**. Описать или привести папки к таблице.
- **C14 факт** — `SPECS/README.md:64-138`, «Текущий список». 103 папки в списке не упомянуты вовсе (077–079, 081–082, 091–092, 100–119, 121–134, 142, 146–149, 155, 162–163, 166–187, 189–221), о 037–072 сказано «список не вёлся». Букве папки противоречат 018 («в плане», папка F-C) и 086 (F-N, папка F-O). Статусы 135–141 («ждёт CI», «в ветке») описывают сентябрь — всё выпущено в v2.1.0 и v2.2.0. Рекомендация — удалить список (решения, п. 4).
- **C15 факт** — `AGENTS.md:79`: «протоколы и форматы ссылок — `docs/Protocols.md`, конфиг парсера — `docs/ParserConfig.md`» — второе помечено устаревшим.

---

## 16. SPECS/features

- **G1 факт** — `sources.md:45-67, 100-105`. Узел «Server может нести `sections`» с `@self`. Упразднено (SPEC 144): в `core/state` поля нет, код не знает `@self`. Удалить оба места; вместо связки — пресет `tailscale` и циклы по узлам.
- **G2 факт** — `sources.md:68-70`, `state.md:174-176`. Тело цепочки: `idle_timeout`, `strip_evasion`, `strip`. Сняты, при чтении отбрасываются (`core/state/sources_v7.go:818, 855`). Остались `interrupt_exist_connections`, `rewrite`.
- **G3 факт** — `state.md:25-28`. «Плоский корень v8» → v10. Формы v9 (дерево условий, `refs` в теле) и v10 (режимы авто) не описаны (**пробел**).
- **G4 факт** — `state.md:213-247`. «Формат бэкапа — контракт 0.11», конвертеры 0.11, «`folders[]` — будущий трек». Пишется формат 1.0 (`core/backup/export10.go`, маркеры `lx_backup` 2–4 — `backup10.go:34-59`), 0.x только читается (`legacy_read_0x.go`), папки едут. Раздел переписать по `contract/docs/BACKUP.md`.
- **G5 факт** — `state.md:251`. «Debug API отдаёт форму v7» → текущую (v10).
- **G6 факт** — `directions.md:12-13, 203` и `sources.md:467`. «Битый detour — fail-closed», «висячая цель роняет узел». Действует `directions.md:172-175`: хоп снимается с ⚠, узел остаётся; fail-closed — у цепочек, detour на себя и колец (`detour_unavailable`, контракт 1.1.171). Документ спорит сам с собой.
- **G7 факт** — `directions.md:55-58`. «Узлы напрямую целями правил не предлагаются», 5–6 — то же обещание. Корневой сервер, цепочка, авто-группа и сервер папки предлагаются (`core/state/folder_targets.go`, `business/rule_targets.go`). Не предлагаются только узлы подписок.
- **G9 факт** — `sources.md:144`: `kind` = `wgIni` → в файле `wg_ini` (так пишет и `subscriptions.md:150`); `tagPolicy`, `subUrl`, `folderId` → `tag_policy`, `sub_url`, `folder_id`.
- **G10 пробел** — `sources.md`: нет Import rules (они в `subscriptions.md`, нужна ссылка), полей записи узла `allow_*`, `own_routes`, `state_dir_id`.
- `subscriptions.md` расхождений не показал.

---

## 17. README.md / README.ru.md

- **M1 факт** — EN 8 / RU 8. Значок `version-1.4.2` — выпущена v2.4.12. Поставить динамический значок релиза GitHub.
- **M2 факт** — EN 442, 444 / RU 450, 452. «Go 1.24+» → 1.26 (`go.mod:3`; значок в EN 7 верен).
- **M3 факт** — EN 134, раздел «Debug API» / RU 142, 297. Кнопка **Copy snapshot** в Diagnostics — в `ui/` её нет; остались комментарии (`core/snapshot/snapshot.go:6`, `core/debugapi/snapshot.go:12`). Оставить `GET /debug/snapshot`. Строка таблицы «Need full state for a bug report» уже верна.
- **M4 факт** — EN 135, 252 / RU 143, 260. Кнопка `🔬 dbg` → галка **Verbose logs (debug)** (`ui/traffic/toolbar.go:41`).
- **M5 факт** — EN 133 / RU 141. LX Backup: «чего нет на другой стороне, проезжает нетронутым». Механизм снят: непонятное отбрасывается с предупреждением (`contract/docs/BACKUP_PRINCIPLES.md` П3; `core/backup/file.go:23-27`). Обещание пользователю прямо ложное.
- **M6 факт** — EN 63 / RU то же место. «Лаунчер никогда не запускает ничего привилегированного сам» — верно для macOS; на Windows команды службы идут через UAC (R4).
- **M7 факт** — EN 422 / RU 430. `bin/subscriptions/<id>.raw` в «устойчивом контракте» каталога данных. Тела подписок не хранятся с v7; каталог читает только миграция.
- **M8 факт** — EN 180 / RU 188. Пресеты «`ru-direct`, `ads-all`» — таких id нет: `russian`, `block-ads`. Сослаться на таблицу ниже.
- **M9 факт** — EN 10, 35, 146, «Requirements» / RU те же. Форк = «XHTTP + AmneziaWG 2.0» — устарело (O4, O5).
- **M10 факт** — EN 243 / RU то же место. «Два источника: Clash API и хвост лога» — только classic; у демона и машин gRPC.
- **M11 пробел** — EN 220. Стек TUN «system / gvisor» — для ядра 1.15 добавлен `go` (`core/build/tun_stack.go`).
- **M12 факт** — EN 125, 150–156: «CLI flags — `-start`, `-tray`»; есть ещё `-paths`, `-purge-data [-yes]`, `-autostart=on|off` (первые два описаны ниже в README).
- Число «18 протоколов» совпадает с реестром (20 файлов без `chain` и `group`). Платформы, пути установки, Homebrew, каталоги данных — верны.

**bin/README.md** (лежит в git, на неё ссылаются сборки) — **факт**: «Config Wizard» с вкладками «Files», `sing-box` со страницы SagerNet (нужен форк), «sing-box автоматически перезагрузит конфигурацию», ключ `selectable_rules`, вкладка «Core». Сократить до 10 строк или удалить.

---

## 18. Рядом, вне задания

- `docs/PRODUCT_ANALYSIS` EN 17, 21, 23 / RU те же: «28 путей API» (в `core/debugapi` 102), «Auto-restart 3 попытки × 180 с» (сейчас один перезапуск при падении в работе, при ошибке старта — ни одного: SPEC 218), кнопка Copy snapshot. Документ целиком не сверялся.
- Комментарии кода с устаревшими именами: `core/state/state.go:44` («Save всегда пишет v9»), `core/rebuild_corereject.go:73, 76` (`backend_daemon_darwin.go`, `atomicWriteConfig`).

---

## 19. Статусы папок SPECS

105 папок из 215 — не C. Буква **C** ниже значит «работа выпущена». Версия — первый стабильный тег, содержащий коммит с кодом (`git tag --contains`), если не сказано иное. Пометка «нет отметки приёмки» — в TASKS остался только показ владельцу или живая проверка; на доске проекта часть таких работ ждёт его взгляда.

| Папка | Сейчас | Предлагаю | Основание |
|---|---|---|---|
| 012 update-reload-clash-config | B-O | C | отчёт: «реализована и закрыта»; отчёт вошёл в v0.8.7 |
| 029 SUBSCRIPTION_PARSER_CLASH_CONVERTOR_PARITY | Q-С | C (латинская) | v0.8.7; буква «С» кириллическая |
| 030 WINDOWS_FOREGROUND_FOCUS_LOSS | B-N | не ясно | 0 из 8 задач, отчёт пуст, кода нет; поиск причины не начат |
| 031 LINUX_SINGBOX_LOOKPATH | F-С | C (латинская) | задачи 8/8, отчёт «реализовано»; буква кириллическая; порядок поиска потом изменён SPEC 135 |
| 033 SUBSCRIPTION_XRAY_JSON_ARRAY | F-N | C | задачи 18/18; массив Xray разбирается (`xray_json_array.go`) |
| 045 STATE_CONFIG_DECOUPLING | F-N | C | v0.9.0, остатки доделаны к v2.4.6 (маркеры сняты); задачи не отмечены (65/109) |
| 046 PINNED_CORE_AND_TEMPLATE | F-N | C | v0.9.0; закреплённые ядро и шаблон работают; задачи не отмечены (0/44) |
| 047 TYPED_EVENT_BUS | F-N | C | v0.9.0; шина с подписчиками; задачи не отмечены (0/14); остаток — `UpdateCoreStatusFunc` |
| 049 SINGBOX_PACKET_ENCODING_PANIC | Q-O | не ясно | своя сторона исправлена в v0.9.0 (#68); отправлен ли отчёт в апстрим — следов нет |
| 050 DEBUG_API_STATE_MUTATIONS | F-N | C | v0.9.7 |
| 053 PRESET_BUNDLES | F-N | C | v0.9.6; отчёт COMPLETE |
| 054 XRAY_JSON_PREVIEW_NODES_BLOAT | B-N | C | v0.9.6; отчёт COMPLETE |
| 055 PRESET_OUTBOUNDS | F-S | C | v0.9.6; буквы S нет в таблице статусов |
| 056 DNS_SCHEMA_REDESIGN | R-N | C | v0.9.6 |
| 057 OUTBOUNDS_PRESET_BINDING | R-N | C | v0.9.6 |
| 058 STATE_AS_TEMPLATE_DIFF | R-N | C | v0.9.7 |
| 059 TRAFFIC_PROFILER | F-N | C | v0.9.7 |
| 060 STATE_NAMESPACE_COLLAPSE | R-N | C | v0.9.7; пакет `v6` слит в `core/state` |
| 061 SUBSCRIPTION_HEADER_PROTOCOL | F-N | C | v0.9.8 |
| 062 WIZARD_DNS_RULES_UNIFIED_ORDER | F-N | C | v0.9.8 |
| 063 RULE_IDENTITY_COMPUTED | R-M | C | заметки v0.9.8.1; буквы M нет в таблице |
| 064 SERVERS_TAB_REMOTE_ENDPOINT | F-N | C | v0.9.9 |
| 065 CLEANUP_GHOST_WINTUN_ADAPTERS | B-N | C | v0.9.9, доработки v1.0.0 |
| 067 TEMPLATE_EXPRESSIONS | F-N | C | v1.0.0; в шапке «выполнено» |
| 068 CODE_THREAT_MODEL | Q-N | C | v1.0.0: 10 находок исправлены |
| 069 CODE_CLEANUP_AUDIT | Q-N | C | v1.0.0–v1.1.0 |
| 070 ARCHITECTURE_REFACTOR | Q-N | C | v1.0.0; отложенное перечислено в ARCHITECTURE §10.2 и продолжено в SPEC 221 |
| 071 XHTTP_TRANSPORT | F-N | C | v1.1.0 |
| 072 CORE_SWITCH_SINGBOX_LX | F-M | C | v1.1.0, Win7 — v1.1.1; буквы M нет в таблице |
| 073 AMNEZIAWG_PARAMS | F-N | C | v1.1.0–v1.1.4 |
| 078 API_SELF_DESCRIBE | F-N | C | v1.1.6, задачи 12/12 |
| 079 ADD_SOURCE_FROM_FILE | F-N | C | v1.1.6, задачи 7/7 |
| 082 NATIVE_FILE_PICKER | F-N | C | v1.2.0, задачи 10/10 |
| 083 RUTRACKER_SSL_RECORD_TOO_LONG | B-W | не ясно | диагностика закончена, кода нет; ждёт решения владельца с 12.07.2026 |
| 084 WARP_GENERATOR | F-O | C | v1.2.0 |
| 085 FAKEIP | F-O | C | v1.2.0 вместе с 085.1; диапазон IPv6 сменён SPEC 214 |
| 086 MASQUE_WARP_INTEGRATION | F-O | C | v1.2.0 |
| 088 LOADBALANCING | F-O | C | v1.2.0 с формой; режимы переименованы SPEC 195 |
| 089 DEEP_RULES | F-N | C (поглощена 188) | сама не делалась; редактор условий выпущен SPEC 188 в v2.4.5 |
| 092 TLS_ANTIDPI_TRANSFORMS | F-O | C | v1.2.0 |
| 103 LX_SHARED_CONTRACT | F-O | C | v1.5.0, задачи 59/61, две отменены решением; контракт живёт дальше |
| 104 LAUNCHER_CHANNELS_MODEL | F-N | C | v1.5.0; Направления работают; задачи L1–L4 не отмечены |
| 105 LAUNCHER_DNS_GROUPS | F-N | C | v1.5.0; группы DNS выпущены; «выравнивание формы» сделано SPEC 127 |
| 107 ENABLE_REACTIVE_CONDITIONS | F-O | C | v1.5.0; открыта только задача стороны LxBox |
| 108 SUBSCRIPTION_GROUP_FOLD | F-N | C | v1.5.0; свёртка с v7 — `replace` |
| 109 DNS_FULL_CONFIGURATOR | F-N | C | v1.5.0; нет отметки приёмки |
| 110 CHAIN_MULTIHOP | F-N | C | v1.5.0; нет отметки приёмки |
| 111 L10N_NATURAL_KEYS | F-N | C | v1.5.0; задачи 79/83, осталось переименование папки |
| 116 FOLDERS | F-N | C | v1.5.4; нет отметки приёмки |
| 118 STATE_V7 | F-N | C | v1.5.4, задачи 110/110 |
| 119 WG_INI_ORIGIN_REGEN | F-N | C | v1.5.4; в шапке и отчёте «C, обе фазы» |
| 121 NODE_SECTIONS | F-N | C (отменена 144) | v1.5.6; секции узла затем упразднены SPEC 144 |
| 122 TAILSCALE | F-N | C | v1.5.6 – v1.6.0; узел Tailscale работает |
| 123 AWG3 | F-N | C | v1.5.6 |
| 124 CHAIN_RUNTIME_DIAG | F-N | C | v1.5.6 |
| 126 TAILSCALE_LXBOX | F-N | C | задачи лаунчера закрыты; часть про секции отменена SPEC 144 |
| 127 ONE_NAMESPACE_V8 | F-N | C | v1.6.0, задачи 55/55 |
| 129 DNS_TEMPLATE_VARS | F-N | C | v1.6.0, задачи 10/10 |
| 130 TAILSCALE_RUNTIME_STATUS | F-N | C | v2.0.0 |
| 131 UNIFIED_NODE_PIPELINE | F-O | C | v2.0.0, задачи 52/54 |
| 132 CORE_REJECTED_NODE_AUTO_DISABLE | F-N | O | волны 1–5 выпущены в v2.0.0; «отказ демона на Deploy» отмечен несделанным |
| 133 REGISTRY_DRIVEN_LINK_MAPPER | F-N | C | v2.0.0; движок `core/config/linkmap`; задачи не отмечены (0/72) |
| 134 PRE_RELEASE_TAILS | Q-N | C | хвосты перед v2.0.0; SPEC.md в папке нет |
| 135 DATA_DIR_LAYOUT | F-N | C | v2.1.0; страж `paths_guard` в CI |
| 136 DAEMON_SERVICE_ROOT_OWNED_CORE | F-N | C | v2.1.0 |
| 137 CLASSIC_TUN_ROOT_OWNED_CORE | F-N | C | v2.1.0; Windows-часть — v2.2.0 |
| 138 LX_WG_IDLE_KEYS | F-N | C | v2.2.0 |
| 139 WINDOWS_ASINVOKER_ELEVATION | F-N | C | v2.2.0 |
| 140 WINDOWS_INSTALLER | F-N | C | v2.2.0; установщик в каждом релизе |
| 141 DAEMON_MODE_WINDOWS | F-N | C | v2.2.0; служба Windows выпущена; задачи не отмечены (12/52) |
| 151 MACOS_PRIVILEGED_SHELL_NOT_ROOT | B-O | C | v2.3.4 (#138); в TASKS нет отметки приёмки |
| 155 UI_FREEZE | B-N | не ясно | баг Б (окно после сна) исправлен в v2.4.1; исправления бага А (фриз Live) в журнале `live_view.go` не нашёл |
| 156 XRAY_BALANCER_ROUND_ROBIN | F-N | N — оставить | кода нет: `xray_balancer.go` стратегию не читает |
| 157 TAILSCALE_EXIT_NODE_SETTINGS | F-N | C | v2.3.6, задачи 10/10 |
| 158 TAILSCALE_PEER_PATH | F-N | C | v2.3.6, задачи 9/9 |
| 159 XHTTP_PATH_QUERY_VERBATIM | B-O | C | v2.3.8; нет отметки приёмки |
| 168 NODE_FORMS | F-O | C | v2.4.0 (`node_form_model.go`); задачи 13/14, осталось «слияние» |
| 175 TAILDROP_FILES | F-N | C | v2.4.1, задачи 10/10 |
| 176 TAILDROP_SERVICE_FILES | F-N | C | v2.4.1, задачи 7/7 |
| 177 TAILDROP_DOUBLE_COPY | F-N | C | v2.4.1; нет отметки приёмки |
| 179 TAILSCALE_NODE_SETTINGS | F-N | C | v2.4.2; нет отметки приёмки |
| 180 TUNNEL_ROUTES | F-N | C | v2.4.2; нет отметки приёмки |
| 181 BLOCK_HTTPS_RECORDS | F-N | C | v2.4.4; нет отметки приёмки |
| 182 DETOUR_REPLACE_GROUPS | F-N | C | v2.4.4, задачи 7/7 |
| 185 SRS_AUTO_UPDATE | F-O | C | v2.4.5; нет отметки приёмки |
| 186 REMOTE_BUILD_TARGET_INPUTS | B-O | C | v2.4.5; нет отметки приёмки |
| 189 CHAIN_DETOUR_REWRITE | F-N | C | v2.4.5, задачи 6/6; на доске «реализована» |
| 192 NODE_DIAGNOSTICS_REPLY | F-N | C | v2.4.6; владелец ещё не смотрел |
| 198 NETWORK_QUALITY_TEST | F-N | C | v2.4.7; владелец ещё не смотрел |
| 199 DIAGNOSTICS_HISTORY | F-N | C | v2.4.7; владелец ещё не смотрел |
| 200 GROUP_DIAGNOSTICS | F-N | C | v2.4.7; владелец ещё не смотрел |
| 202 GROUP_DELAYS_KEPT_PER_GROUP | B-N | C | v2.4.7; владелец ещё не смотрел |
| 203 DIRECTION_DELETE_REPLACEMENT | F-N | C | v2.4.7; владелец ещё не смотрел |
| 205 RULE_TARGET_SERVER | F-N | C | v2.4.7; на доске «реализована» |
| 209 AUTOGROUP_CHECK_STATUS | F-N | C | v2.4.8; дизайн принят 07.12; на доске «реализована» |
| 210 IP_VERSION_NOT_FORCED_BY_DEFAULT | F-N | C | v2.4.10 (отчёт и заметки); на доске «реализована» |
| 211 TAILSCALE_ACCEPT_ROUTES_SETTING | F-N | C | v2.4.10; владелец ещё не смотрел |
| 213 SUBSCRIPTION_IMPORT_RULES | F-N | O → C после проверки | v2.4.12; на доске условие закрытия — сценарий #169 руками |
| 214 FAKEIP_IPV6_PUBLIC_RANGE | F-N | C | v2.4.12, задачи 4/4; на доске «реализована» |
| 215 TUN_STACK_GO | F-N | O | код в v2.4.12, на ядре 1.15 не проверено |
| 216 REJECTED_IN_PROFILER | F-N | O | код в v2.4.12, виден только на ядре 1.15 |
| 218 CORE_START_FAILURE_NO_RESTART | B-N | O → C после проверки | v2.4.12; ждёт проверки владельца |
| 219 IPV6_UNAVAILABLE_IN_WINDOWS | F-N | O → C после проверки | v2.4.12; ждёт живой проверки на Windows |
| 220 RULE_LINKS | F-N | O → C после проверки | v2.4.12; ждёт проверки окон |
| 221 CODE_INSPECTION_2026_12 | Q-O | O — оставить | текущая инспекция, начата 22.12.2026 |

**Цена переименования.** На папки с буквами N/O/W/M/S ссылаются 130 файлов репозитория (документы, спеки, код, `contract/`). Переименовывать надо вместе с заменой ссылок одним коммитом; опубликованные заметки к релизам на GitHub с полными URL на `blob/main/SPECS/…-F-N-…` порвутся.

---

## 20. Мусор и лишнее в git

| Что | В git? | Вывод |
|---|---|---|
| `docs/night-reports/` (4 файла) | нет, в `.gitignore:96` | локальное; удалять можно, на репозиторий не влияет |
| `px.log` (31 байт), `temp/`, `dist/`, `singbox-launcher` (54 МБ) в корне | нет, игнорируются | локальные остатки сборок |
| `cmd/` в корне | нет (пустой каталог) | локальный остаток |
| `docs/analytics/COMPETITIVE_ANALYSIS_RU.md` | да | перекрыт `PRODUCT_ANALYSIS`; ссылка только из `docs/README.ru.md:55` — кандидат на удаление |
| `docs/examples/xray_subscription_array_sample.json` | да | нужен: ссылаются `Protocols` и спека 033 |
| `bin/config.example.json` | да | инструкция про блок `@ParcerConfig`, снятый до v1; ссылка только из `bin/README.md` — кандидат на удаление |
| `scripts/l10n_migrate.py`, `l10n_collisions.json`, `l10n_long_sites.txt` | да | разовая миграция SPEC 111, выполнена в v1.5.0 — кандидаты |
| `scripts/format_wizard_template.py` | да | заменён `tools/tplfmt` — кандидат |
| `assets/app.jpg`, `assets/convert-to-icns.sh` | да | исходник значка; использует только сам скрипт — оставить или убрать парой |
| `SPECS/069…/findings.json`, `070…/synthesis.json`, `zone_maps.json`, `131…/core_schema.draft.json`, `131…/tools/*` | да | рабочие материалы закрытых задач |
| `SPECS/003…/config_template.json` | да | приложение к закрытой спеке |

---

## 21. Сводные записи по правилу текстов

**Номера SPEC голым текстом** (без ссылки). Пользовательским документам номер не положен вовсе, даже ссылкой.

| Файл | Голым «SPEC NNN» | Путём `SPECS/…` без ссылки | Ссылкой |
|---|---|---|---|
| RELEASE_NOTES.md | 36 | 0 | 4 |
| SPECS/README.md | 13 | 49 | 0 |
| docs/DATA_FLOW (EN и RU, в каждом) | 11 | 7 | 6 |
| docs/ARCHITECTURE EN / RU | 7 / 3 | 0 | 99 / 74 |
| docs/WIZARD_STATE (в каждом) | 4 | 0 | 64 / 70 |
| docs/ParserConfig (в каждом) | 2 | 4 | 27 / 24 |
| docs/TEMPLATE_REFERENCE (в каждом) | 2 | 1 | 39 |
| docs/Protocols (в каждом) | 0 | 12 | 5 |
| docs/PRODUCT_ANALYSIS (в каждом) | 0 | 6 | 30 |
| docs/API (в каждом) | 0 | 1 | 27 / 26 |
| SPECS/features/*.md | 8 на четыре файла | 0 | 1 |
| SPECS/CONSTITUTION.md | 2 | 0 | 0 |
| .github/workflows/README.md | 1 | 0 | 0 |

Номера ссылкой в **пользовательских** документах (политика — не писать совсем): README 5 (в каждой версии), DAEMON_AND_REMOTE 17, Protocols 5, SECURITY_MODEL 11 / 10, RDP_OPENGL 1, WIZARD_TEMPLATE 8 (для провайдеров); TRAFFIC_PROFILER — 2 строки путей в шапке.

**Номер спеки ядра ведёт на спеку лаунчера (факт, читателя уводит не туда).** Ссылки проставлены по номеру без учёта репозитория: `ARCHITECTURE.md:1578` (127), `:1588, 1596` (128); `API.md:484` (165), `:518` (164); `WIZARD_STATE.md:204` (165); `ParserConfig.md` — 2 места (165); те же места в RU. Правильный адрес — `https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/NNN-NAME/SPEC.md`. Проверка «ссылки целы» такие не ловит.

---

## 22. Требует решения владельца

1. **Удалить `docs/ParserConfig` (обе версии).** Рекомендация — да: перенести три куска (раздел 14), на месте оставить указатель на 5 строк, чтобы не порвать старые ссылки.
2. **`docs/WIZARD_STATE` переписать, а не править.** Рекомендация — да: описание схемы v10 по коду, миграции одной таблицей, v6 убрать. Точечные правки оставят смесь трёх схем.
3. **Русская `ARCHITECTURE`: догнать английскую или сократить обе.** Рекомендация — сократить обе: убрать §10.1 (история), числа строк и номера строк кода, подробности §7 вынести в `DATA_FLOW`, после этого перевести остаток полностью.
4. **Список задач в `SPECS/README`.** Рекомендация — удалить раздел «Текущий список»: статус несёт имя папки, в списке нет 103 папок. Вести его скриптом — второй вариант.
5. **Правило «UI не обращается к `core/`» в конституции.** Рекомендация — заменить на то, что держится: UI не ходит в сеть и не пишет файлы сам; `business` без Fyne. Конституция объявлена неизменяемой, поэтому решение ваше.
6. **`DAEMON_AND_REMOTE` — кому он.** Рекомендация — пользователю: имена функций и build-теги убрать (они есть в ARCHITECTURE §11), добавить раздел про Windows.
7. **Инвентарь `ARCHITECTURE_PACKAGES`.** 382 файла не названы, 9 строк — о несуществующем. Рекомендация — вести по строке на пакет, а не на файл: назначение файла и так стоит в его первом комментарии.
8. **Переименовать 92 папки SPECS.** Рекомендация — да, одним коммитом со скриптовой заменой ссылок; в заметках на GitHub старые ссылки порвутся. Дешевле — договориться, что статус живёт в шапке SPEC.md, а не в имени папки, и больше не переименовывать.
9. **Удаление файлов из git** — `docs/analytics`, `bin/config.example.json`, разовые скрипты локализации, `format_wizard_template.py`. Рекомендация — удалить все; история останется в git.
