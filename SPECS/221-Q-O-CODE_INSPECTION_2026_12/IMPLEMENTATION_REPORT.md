# IMPLEMENTATION REPORT — SPEC 221

## R1. Старт, стоп и сборка вне потока окна

Находки [FINDINGS_CORE.md](FINDINGS_CORE.md) №3, №4, №8, №9 и [FINDINGS_UI.md](FINDINGS_UI.md) №1, №15 подтвердились по коду, исправлены все.

| Находка | Что сделано | Коммит |
|---|---|---|
| core №8 | Сборки идут по одной (`AppController.rebuildMu`). У каждого кандидата своё имя `config.json.candidate-*`; остатки старше часа убирает следующая проверка | `047bd730` |
| core №9 | `RebuildConfigIfDirty` возвращает `*ConfigRejectedError`. Старт продолжает на прежнем конфиге; «Switch to proxy mode», «Start without IPv6» и смена уровня лога останавливаются; второго диалога нет | `047bd730` |
| core №3, ui №1 | `LegacyBackend` запускает Start, Stop и Restart в фоне, повторный вызов отбрасывается. `StartAbortedFunc` зовётся на каждом выходе без запуска. Rebuild, Cmd/Ctrl+U и уровень лога ушли из UI-потока. `coreRejectDecide` в UI-потоке не ждёт | `44d2bb0b` |
| core №4 | Второй старт отсекает флаг `starting`; состояние пишется до ожидания процесса; запрос перезапуска снимают Start, Stop и неудачное убийство ядра; пауза автоперезапуска прерывается выходом | `44d2bb0b` |
| ui №15 | Два запроса удалены | `93baa04e` |

Решения:

- **`CmdMutex` не держится во время сборки и ввода пароля.** В находке №4 предложено выставлять состояние под мьютексом, взятым на весь запуск. Тогда выход из программы, который останавливает ядро в UI-потоке, ждал бы пароль. Второй запуск отсекает `starting`, мьютекс берётся на сам запуск процесса и запись состояния.
- **Stop отменяет запуск, который ещё готовится** (`stopGen`). Так же действует смена движка. Если Stop пришёл во время ввода пароля, ядро останавливается сразу после старта.
- **Обновление подписок** при отказе ядра показывает прежний итог: вид сообщения не менялся.

Проверено: `go build ./...`; `core` собирается под Windows и Linux с тегом `ci`; тесты `TestCoreRejectLoop*`, `TestRejectLoopNoPromoteLeavesConfigUntouched`, `TestProcessServiceStart_RebuildFailureDoesNotStartCore`, `TestSpec129RecordVarsKeepConfigByteIdentical`, `TestSetBackend*`, `TestSwitchBackendMode*` и новый `TestCoreRejectLoopConcurrentBuildKeepsOwnCandidate` под детектором гонок. Типизированный отказ, повторный старт и Stop во время сборки проверены временным тестом. Пакет `ui` под Windows и Linux без cgo не собирается, это проверит CI. Окна, пароль macOS и живой запуск ядра не проверялись.

Живая проверка:

1. Классический режим без TUN: Start, Stop, 🔄 → «Rebuild & restart sing-box». Окно всё время отвечает, статус доходит до Running или Stopped.
2. То же с TUN. Пока открыт запрос пароля, окно лаунчера отвечает, второе нажатие Start второго запроса не вызывает.
3. TUN, Start, отмена пароля: окно ошибки, кнопка Start сразу доступна.
4. TUN, работающее ядро, «Rebuild & restart sing-box», отмена пароля: статус возвращается в Running. Затем Stop: ядро остаётся остановленным.
5. Cmd+U при медленной подписке: вкладки переключаются, внизу идёт ход загрузки.
6. 🔄 → «Rebuild config only»: окно отвечает; пока сборка идёт, этот пункт меню недоступен.

## R2. Точечные дефекты окон

Находки [FINDINGS_UI.md](FINDINGS_UI.md) №4, №6, №7, №10, №16, №20 подтвердились по коду, исправлены все.

| Находка | Что сделано | Коммит |
|---|---|---|
| №4 | `cloneSource` и `deepCopySourceForFetch` копируют `Identity`, `ImportRules`, `ImportRulesEnabled` | `59409d74` |
| №6 | Ответ не выбранной уже группы выбрасывается и в загрузке, и в тихом обновлении | `01dea172` |
| №7 | Копирование ссылок всего списка берёт `effectiveNodeConfigPath` | `4052a840` |
| №10 | Сборка пула отделена от записи: `BuildNodePool` в фоне, `NodePoolBuild.Apply` в UI-потоке со сверкой `NodePoolGeneration`. Счётчики считаются в UI-потоке | `b9f2e71a` |
| №16 | Каналы журнала не закрываются, потребителей останавливает `done` | `01f05889` |
| №20 | Порт проверяется только при включении, галка снимается без повторного `OnChanged` | `256b035f` |

Решения:

- **№6, единственный ответ.** Перечитывание списка групп меняет группу и загрузку не запускает. Панель помнит группу последнего запроса: если устаревший ответ был последним, она сама запрашивает список выбранной группы.
- **№6, тихое обновление.** Если оно первым принесло список новой группы, прежние цифры запоминаются за прежней группой, порядок строк берётся из ответа.
- **№10, устаревшая сборка.** `rebuildNodePoolAsync` собирает пул заново, иначе окно просмотра осталось бы на «Loading...».
- **№4, следствие.** «Fetch now» до Save ходит с сохранёнными User-Agent и HWID. Так уже было у подписок без своих значений; у остальных несохранённая правка попадала в запрос через общий указатель.

Проверено: `go build ./...`; тесты `TestCancelKeepsModelIdentityAndImportRules` (новый), `TestSaveKeepsRuntimeFieldsFromLiveRecord`, `TestSourceNodeCounts`, `TestSourceNodeCountsInvalidated`. Отказ записать устаревший пул проверен временным тестом. Гонки №6 и №16 и сами окна вживую не проверялись.

## D2. Правка документов по списку

Разделы 3–17 и 21 [FINDINGS_DOCS.md](FINDINGS_DOCS.md) пройдены. Код не менялся.

| Документ | Что сделано |
|---|---|
| `DATA_FLOW` | Раздел 3; учтены изменения сборки из R1 |
| `WIZARD_STATE` | Написан заново по схеме v10 |
| `TEMPLATE_REFERENCE`, `WIZARD_TEMPLATE` | Разделы 5, 6; убраны разделы о форматировании файла |
| `API` | Раздел 7; часть правок вошла в коммит R1 `047bd730` |
| `DAEMON_AND_REMOTE` | Раздел 8; документ пользовательский, добавлена служба Windows |
| `TEST_README`, `BUILD_*`, `RELEASE_PROCESS`, README рабочих процессов | Разделы 9–11 |
| `TRAFFIC_PROFILER` | Раздел 12; описана вкладка By client |
| `Protocols`, `DIRECTION_FILTERS`, `ParserConfig` | Разделы 13, 14; `ParserConfig` — указатель, полезное перенесено в два других |
| `README`, `bin/README.md` | Раздел 17; `bin/README.md` сокращён |
| `SECURITY_MODEL`, `RDP_OPENGL` | Номера спек заменены названиями; русская модель безопасности дополнена строками про WARP |
| `SPECS/README`, `IMPLEMENTATION_PROMPT`, `CONSTITUTION`, `AGENTS` | Раздел 15; список задач удалён, проверки и Git — по `AGENTS.md` §3 |
| `SPECS/features/*` | Раздел 16 |
| `PRODUCT_ANALYSIS`, `ARCHITECTURE` | Только ссылки из раздела 21 |

Не сделано и почему:

- **M1** — значок версии в README уже динамический.
- **Комментарий `core/debugapi/server.go`** (раздел 7) — уже исправлен в коде.
- **C13** — типы и статусы описаны, папки не переименованы.
- **C4** — `IMPLEMENTATION_PROMPT` теперь ссылается на правило конституции о языке комментариев; само правило прежнее, хотя большая часть комментариев русские.
- **`RELEASE_NOTES.md`** и голые номера в `ARCHITECTURE` (раздел 21) — вне задания.
- **`PRODUCT_ANALYSIS`** — факты из раздела 18 (число путей API, перезапуски, Copy snapshot) не правились.

Проверено скриптом: относительные ссылки и якоря в документах вне папок задач, число и уровни заголовков в парах EN/RU. Сборка и тесты не запускались.

Остатки в коде:

- Кнопка документации в форме Направления (`ui/configurator/outbounds_configurator/edit_dialog.go:294`) ведёт на раздел `ParserConfig.md`, которого больше нет: перевести на `DIRECTION_FILTERS.md`. Ссылка о форматах прямых ссылок (`ui/configurator/tabs/source_tab.go:62`) ведёт на старый коммит того же документа: перевести на `Protocols.md`.
- Устаревшие комментарии: `core/state/state.go:44`, `core/debugapi/state_endpoints.go:132, 154`.

### Решения владельца 22.12: файлы и правило конституции

Удалены шесть файлов: `docs/analytics/COMPETITIVE_ANALYSIS_RU.md`, `bin/config.example.json`, `scripts/l10n_migrate.py`, `scripts/l10n_collisions.json`, `scripts/l10n_long_sites.txt`, `scripts/format_wizard_template.py`. Сборка, CI и `tools/` их не используют. Ссылки были в `docs/README.ru.md` и `bin/README.md`, убраны. Упоминания в закрытых спеках 001 и 111 оставлены: это история.

Правило «UI не обращается к `core/`» в `CONSTITUTION.md` §2.5 заменено двумя. Старое цитировал только `PRODUCT_ANALYSIS`, он поправлен; в `AGENTS.md`, `IMPLEMENTATION_PROMPT.md` и `ARCHITECTURE` его не было.

**Логика Конфигуратора не зависит от Fyne** — прямых импортов нет, правило держится. Через пакет `core`, который сам импортирует Fyne, библиотека всё равно попадает в сборку `ui/configurator/business`.

**UI не ходит в сеть и не пишет файлы сам** — держится не везде:

| Место | Что делает |
|---|---|
| `ui/diagnostics_tab.go:78-126` | сеть: STUN напрямую и через SOCKS5 |
| `ui/configurator/dialogs/get_free_dialog.go:92-122` | сеть и запись: качает `get_free.json` |
| `ui/traffic_bootstrap.go:38` | создаёт HTTP-клиент; опрашивает им `internal/traffic` |
| `ui/core_dashboard_tab.go:970-974, 996-1000` | запись: копирует файлы состояний |
| `ui/configurator/presentation/presenter_save.go:413, 439` | запись: конфиг удалённой машины |
| `ui/configurator/presentation/draft_reject.go:65` | создаёт каталог конфига |
| `ui/configurator/tabs/settings_tun_darwin.go:68` | удаляет остатки TUN |
| `ui/configurator/business/state_store.go:64, 255` | создаёт каталог состояний, удаляет снимок |

Экспорт записи профайлера (`ui/traffic/toolbar.go:233, 371`) пишет в файл, который человек выбрал в окне сохранения. Настройки окна сохраняют через `internal/locale`: это правилу не противоречит.
