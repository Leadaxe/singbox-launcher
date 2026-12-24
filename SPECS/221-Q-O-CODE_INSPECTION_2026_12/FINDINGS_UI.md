# Инспекция: `ui/`, `internal/` (без `daemonpb`), `api/`, `main.go`

Ветка develop, 81bdf473. Только чтение кода; программа не запускалась, ни один сценарий вживую не воспроизведён. «Проверено» ниже значит: прочитаны код и все вызовы, на которые опирается вывод.

Итого 22 находки: **Д** 17, **А** 2, **Б** 2, смешанная **А/Б** 1, **В** 0. Там, где правка дефекта меняет видимое поведение, это сказано в самой находке и перечислено в конце.

---

## 1. Rebuild, Start и Cmd+U выполняются в UI-потоке: окно замирает, а при 10 отвергнутых узлах зависает навсегда — **Д**

**Место:** `ui/core_dashboard_tab.go:344-357` (Rebuild config only), `:294-302` и `:390` (Start/Stop, Rebuild & start), `ui/app.go:376-384` (Cmd+R/Cmd+U), `ui/traffic_verbose.go:35-42` (смена уровня лога), `core/tray_menu.go:60,68`; взаимная блокировка — `ui/core_rejected_notice.go:355-395`.

```go
// core_dashboard_tab.go — обработчик пункта меню, UI-поток
if err := ac.RebuildConfigIfDirty(true); err != nil {
// app.go — обработчик сочетания клавиш, UI-поток
a.window.Canvas().AddShortcut(updateSubs, func(fyne.Shortcut) { core.RunParserProcess() })
// core_rejected_notice.go — «зовётся из ФОНОВОЙ горутины»
answer := make(chan bool, 1)
fyne.Do(func() { ... d.Show() })
return <-answer
```

**Что не так.** `RebuildConfigIfDirty` синхронно ждёт докачку шаблона (до 20 с), при пустых узлах сам качает подписки, затем гоняет `sing-box check` по кругу. После 10 отвергнутых узлов (`coreRejectAskAfter`) цикл зовёт `decide`. Она ставит диалог в очередь UI-потока и ждёт ответа на канале. Если сборка сама идёт в UI-потоке, диалог не нарисуется, ответа не будет.
В classic-режиме тем же путём идёт Start: `LegacyBackend.StartVPN` → `ProcessService.Start` без горутины. В daemon-режиме Start и Restart уходят в `go b.applyCurrentConfig` и не задеты; Rebuild, Cmd+U и смена уровня лога задеты в обоих режимах. Кнопка ↻ зовёт `go core.RunParserProcess()`, а Cmd+U — без `go`.

**Что увидит человек.** Cmd+U: окно не отвечает всё время скачивания подписок. Start в classic: «Starting…» не успевает нарисоваться. Подписка с 10+ узлами, которые ядро не принимает: программа зависает, помогает только снятие процесса.

**Правка.**
1. В `core` дать одну точку запуска в фоне для Start / Restart / Update / Rebuild с защитой от повторного нажатия. Проще всего — `go` внутри `LegacyBackend.StartVPN/StopVPN/RestartVPN`, как у `DaemonBackend`. `OnAppExit` должен остаться синхронным: он зовёт `ProcessService.Stop` напрямую.
2. `doRebuildOnly`: сборка в горутине, ошибка и обновление статусов через `fyne.Do`, пункт меню на это время недоступен.
3. `app.go`: `go core.RunParserProcess()`.
4. `ConfirmAndApplyLogLevel`: применение в горутине.
5. Второй рубеж: `coreRejectDecide` не должна ждать, если вызвана из UI-потока.

Перед п. 1 проверить синхронных вызывающих: `core/elevation.go:288`, `core/ipv6_unavailable.go:125-128`, `core/classic_privileged_windows.go:258`.

**Размер:** средняя. **Риск:** порядок «погасить кнопки → старт → `StartAbortedFunc`» в classic; два быстрых нажатия подряд. **Уверенность:** проверено чтением всей цепочки.

---

## 2. Обновление подписок затирает настройки, сохранённые, пока оно шло — **Д** (потеря данных)

**Место:** `core/config_service.go:219-233, 358-369`, `core/config_service_subscriptions.go:102-107`; запись без общей блокировки — `ui/configurator/business/state_store.go:80-112`, `ui/core_dashboard_tab.go` `switchToNamedState`, `core/elevation.go:346-372`, `core/debugapi_wiring.go:121-131`, `core/tailscale_exit_save.go:243`.

```go
parserConfig, stateRef, err := svc.loadParserConfigForUpdate()  // state.json прочитан ЗДЕСЬ, без блокировки
...
ac.SubscriptionMu.Lock()
refreshSubscriptionsMetaAndCache(stateRef, layout.Data)          // сеть: подписки по очереди
ac.SubscriptionMu.Unlock()
// внутри, в конце:
if err := s.Save(statePath); err != nil {                         // пишется ВЕСЬ старый снимок
```

**Что не так.** Файл прочитан до блокировки, затем идёт сеть, затем снимок пишется целиком. Save Конфигуратора эту блокировку не берёт. Комментарий у `SubscriptionMu` обещает, что конкурентные пути сериализуются. Для Save, смены состояния на Local, переключателей трея и Debug API это неправда.

**Что увидит человек.** Нажал ↻, пока грузится — открыл Конфигуратор, поправил правила, Save, «State Saved». Через полминуты правки исчезли без сообщения.

**Правка.** Один хелпер в `core` вида `UpdateLocalState(func(*state.State) error)`: блокировка → чтение → правка → запись. Все перечисленные записи перевести на него. Update после сети перечитывает файл под блокировкой и переносит только поля результата загрузки по ID источника. Такой перенос уже есть: `persistFetchResultForSource` (`core/config_service_subscriptions.go`) и `applyFetchResultFields` (`ui/configurator/business/fetch_writeback.go`). Держать блокировку на время сети нельзя, иначе Save будет ждать подписки.

**Размер:** средняя. **Риск:** порядок блокировок с `MachineStateLock`; Save нельзя ставить в ожидание сети в UI-потоке. **Тест:** один новый на `core` (запись между загрузкой и сохранением). Зона пересекается с инспекцией `core`. **Уверенность:** проверено; кто ещё пишет state.json в обход, стоит сверить с соседним списком.

---

## 3. `settings.json`: параллельные записи теряют правки, а сбой чтения стирает все настройки — **Д** (потеря данных)

**Место:** `internal/locale/settings.go:360-398`; 33 вызова `SaveSettings` вне пакета (19 в `ui`, 14 в `core`) плюс 8 внутри.

```go
data, err := os.ReadFile(path)
if err != nil { return s }                       // любая ошибка чтения = настройки по умолчанию
if err := json.Unmarshal(data, &s); err != nil {
    return Settings{Lang: "en"}                  // битый файл = настройки по умолчанию
}
...
tmp := path + ".tmp"                             // одно имя на всех пишущих
```

**Что не так.** Везде схема «прочитал → поменял поле → записал» без мьютекса, причём из разных горутин: таймеры полей Settings, загрузка подписок (HWID), демон, трей, Debug API. Два пишущих делят один `.tmp`. Если чтение не удалось, следующая галка записывает поверх файла умолчания.

**Что увидит человек.** Пропадают HWID (у провайдера появляется новое устройство), режим движка, токен Debug API, язык, умолчания подписок. Ошибка записи видна только в журнале, а галка на экране стоит.

**Правка.** `locale.UpdateSettings(binDir, func(*Settings)) error` под мьютексом пакета, с уникальным временным файлом. «Файла нет» отличать от «не прочитался»: во втором случае не перезаписывать, битый файл отложить рядом (`settings.json.bad`). Все вызовы перевести механически, `SaveSettings` сделать неэкспортируемой.

**Размер:** средняя, правка однотипная. **Риск:** внутри мутатора нельзя звать функции, которые сами пишут настройки. **Тесты:** `TestMarkTemplateInstalled_*` в `internal/locale` + один новый на параллельную запись. **Уверенность:** проверено.

---

## 4. Окно подписки: правка User-Agent и HWID остаётся после Cancel — **Д**

**Место:** `ui/configurator/tabs/source_edit_window.go:275-341` (`cloneSource`), `core/state/subscription_identity.go` (`editIdentity`).

```go
func cloneSource(src *wizardmodels.Source) wizardmodels.Source {
	c := *src            // Identity — указатель; ниже копируются Skip, TagPolicy, Update, Meta, Nodes… но не он
// core/state:
cur := s.Identity
if cur == nil { cur = &SubscriptionIdentity{} }
edit(cur)               // правка на месте
```

**Что не так.** Окно работает с «глубокой копией», но `Identity` у копии и модели общий. Каждый символ в полях идентификации сразу меняет модель. Проявляется у подписок, где свои UA/HWID уже заданы: у пустой заводится новый объект.

**Что увидит человек.** Поправил HWID, нажал Cancel, а ближайший Save другой правки записал новый HWID. Признак «есть изменения» при этом не ставится.

**Правка.** Сейчас: `c.Identity = src.Identity.Clone()` (метод есть) в `cloneSource` и `deepCopySourceForFetch`. Там же скопировать `ImportRules` и `ImportRulesEnabled`. Дальше — находка 13.

**Размер:** мелкая. **Риск:** минимальный. **Тест:** один новый рядом с `source_edit_apply_test.go`; из существующих `TestSaveKeepsRuntimeFieldsFromLiveRecord`. **Уверенность:** проверено.

---

## 5. Смена «Saved states» на Local не видна открытому Конфигуратору: его Save вернёт прежнее состояние — **Д**

**Место:** `ui/core_dashboard_tab.go:765-789, 951-1010` (`performStateSwitch`, `copyCurrentStateAs`, `switchToNamedState`), `ui/configurator/configurator.go:947-951`.

```go
// Конфигуратор слушает только два источника:
if !ok || (p.Source != events.StateSourceDebugAPI && p.Source != events.StateSourceNodeFix) { return }
// performStateSwitch поднимает флаги, но события с Source не публикует:
tab.controller.StateService.MarkCacheStale()
tab.controller.StateService.MarkConfigStale()
```

**Что не так.** Вкладка пишет `state.json` сырым копированием байт: мимо `StateStore`, без блокировки (находка 2), со своими правами 0644. Открытое окно остаётся на старой модели. Для «Switch to proxy mode» та же опасность учтена: кнопка гасится по `LocalWizardOpen()` (`core/elevation.go:135`). Здесь проверки нет. Так же молчат смена уровня лога (`core/log_level.go`) и Save choice у Tailscale.

**Что увидит человек.** Выбрал другое состояние, потом нажал Save в открытом Конфигураторе, и выбранное состояние перезаписано старым.

**Правка.** Перенести переключение и «сохранить как» в `core` (или `business.StateStore`), писать через хелпер находки 2, публиковать `StateChanged` с новым `Source`. Окно покажет уже существующий вопрос «Reload settings / Keep mine». Нужен новый текст вопроса с переводом. Проверку имени `ValidateStateID` поднять в `core/state` — это же закрывает нарушение V2 из ARCHITECTURE.md.

**Размер:** средняя. **Риск:** появится вопрос там, где его не было. **Уверенность:** проверено.

---

## 6. Список узлов: поздний ответ прежней группы ложится под новой — **Д**

**Место:** `ui/proxy_list_panel.go:421-546` (`onLoadAndRefreshProxies`), `ui/proxy_list_panel_autorefresh.go:232-264` (`silentRefreshProxies`).

```go
go func(group string) {
	gen := CurrentGeneration()                       // меняется только при смене МАШИНЫ
	proxies, now, err := transport.GroupProxies(group)
	fyne.Do(func() {
		if gen != CurrentGeneration() { return }     // смена ГРУППЫ не проверяется
		...
		loadedGroup = group
		ac.SetProxiesListIn(scope, reorderWithPinned(ac, scope, proxies))
```

**Что не так.** Быстрый выбор «A → B» при медленной машине: ответ A приходит вторым и заменяет список. Выпадашка показывает B, узлы из A, ▶ отправляет узел A в группу B. Тихое обновление на Remote (каждые 5 с) вдобавок не обновляет `loadedGroup`, поэтому цифры запоминаются не за той группой. В `core` такая защита есть (`AutoLoadGeneration`).

**Правка.** После ответа сверять группу с текущей: в загрузке — `group != selectedGroup`, в тихом обновлении — с `SelectedClashGroupIn(scope)`; устаревший ответ выбрасывать.

**Размер:** мелкая. **Риск:** не отбросить единственный ответ, когда группу сменило перечитывание списка групп (`reloader.apply` не всегда запускает загрузку). **Уверенность:** проверено чтением, гонка вживую не воспроизводилась.

---

## 7. Remote: «Copy» ссылок всего списка ищет узлы машины в конфиге этого компьютера — **Д**

**Место:** `ui/proxy_list_panel.go:1756`.

```go
cfgPath := ac.FileService.ConfigPath
go func() {
	lines, hasKey, err := config.BuildShareURILinesWithSecretForOutboundTags(cfgPath, tags)
```

**Что не так.** Панель одна на Local и Remote. Пункт «Copy server link» строки берёт `effectiveNodeConfigPath(ac, scope)`, а кнопка копирования всего списка — всегда локальный файл.

**Что увидит человек.** На Remote: «No share links could be built» при живом списке. Если тег есть и дома — ссылка на чужой сервер.

**Правка.** `cfgPath := effectiveNodeConfigPath(ac, scope)` и та же замена в проверке пустого пути (строка 1721).

**Размер:** мелкая. **Риск:** нет. **Уверенность:** проверено.

---

## 8. Окно профайлера: на каждое событие трафика читается и разбирается весь `config.json` — **Д** (подвисания)

**Место:** `ui/traffic/live_view.go:287-300, 338-361`, `ui/traffic_bootstrap.go:233-235` (`readFindProcessFromConfig`), `ui/traffic/per_process_view.go:354-360`.

```go
for e := range ch {
	...
	fyne.Do(func() {
		v.list.Refresh()
		updateStatus()
		rebuildBanners()   // → FindProcessEnabled → os.ReadFile(config.json) + jsonc + json.Unmarshal
	})
}
```

**Что не так.** Чтение и разбор файла идут в UI-потоке на каждое соединение и DNS-запрос. Плюс полная пересборка списка до 5000 событий и второй подписчик (Per-process), который тоже перерисовывается на каждое событие. Слияния кадров нет. На окне машины файл не читается (`FindProcessEnabled` = nil), остальное то же.

**Что увидит человек.** Подвисание окон при открытом профайлере на активном трафике. Чем больше подписка, тем заметнее.

**Правка.** Событие только кладёт данные и ставит флаг «есть новое»; перерисовка по таймеру 4–5 раз в секунду (готовый `newThrottled` лежит в `ui/servers_node_info.go`, его вынести в `internal/fynewidget` или рядом с `ctxutil`). Баннеры — по секундному тику; признак `find_process` кэшировать по времени и размеру файла.

**Размер:** мелкая–средняя. **Риск:** остановка таймера при закрытии окна. **Уверенность:** код проверен; величина подвисания не измерялась.

---

## 9. Модель Конфигуратора читают и пишут из нескольких потоков сразу — **Д** (гонка, возможное падение)

**Место:** `ui/configurator/presentation/presenter_save.go:125-150` → `presenter_state.go:88-91`; `presenter_methods.go:113-130`; `ui/configurator/business/parser.go:41-190`; `ui/configurator/business/node_pool.go:40-91`.

```go
go p.executeSaveOperation()          // фон
// → SaveCurrentState → CreateStateFromModel:
p.SyncGUIToModel()                   // читает виджеты и пишет модель вне UI-потока
...
p.model.SettingsVars["route_final"] = p.model.SelectedFinalOutbound   // запись в map
```

**Что не так.** У модели «нет внутренней синхронизации, только UI-поток» — так сказано в её же комментарии. Но Save, разбор подписок, пул узлов и таймер `RefreshOutboundOptions` читают и пишут её из горутин. Одновременная запись и обход map в Go — неперехватываемое падение. `MergeGUIToModelFromMainThread`, написанный ровно для этого случая, нигде не вызывается.

**Что увидит человек.** Редкое падение, если продолжать правку сразу после Save, либо снимок с наполовину применённой правкой.

**Правка (по шагам).**
1. Save: собрать `*state.State` в UI-потоке в `SaveConfig`, в горутину отдать готовый снимок только на запись.
2. `ScheduleRefreshOutboundOptionsDebounced`: тело таймера обернуть в `UpdateUI`.
3. `RebuildNodePool`, `ParseAndPreview`: вход снимать в UI-потоке, результат применять в UI-потоке со сверкой ревизии.

Шаги 1–2 небольшие и самостоятельные. Шаг 3 крупнее, отдельной работой.

**Размер:** 1–2 мелкая, 3 средняя. **Риск:** 1 — задержка в UI-потоке на больших состояниях: в окно уходит сборка снимка, диск остаётся в фоне. **Уверенность:** обращения из горутин проверены; падение вероятно, не воспроизводилось.

---

## 10. Счётчики и пул узлов: результат от старого состава записывается поверх нового — **Д**

**Место:** `ui/configurator/business/source_node_counts.go:24-56`, `node_pool.go:40-91`; лживый комментарий — `ui/configurator/models/wizard_model.go:210-215`.

```go
// NodePoolGeneration … Фоновый счёт (EnsureSourceNodeCounts) снимает значение до прохода и сверяет после
NodePoolGeneration int
// на деле:
if model == nil || model.SourceNodeCounts != nil { return false }
... // проход по model.Sources, поколение не читается
model.SourceNodeCounts = counts
```

**Что не так.** Поколение растёт при инвалидации, но ни счётчики, ни пул его не сверяют. Правка источника во время прохода сбрасывает кэш, а проход записывает старый результат. Ключи — индексы строк, поэтому после удаления или перестановки числа оказываются у чужих источников и держатся до следующей правки. Пул так же возвращает удалённые узлы в пикеры.

**Правка.** Снимать `NodePoolGeneration` до прохода, писать результат в UI-потоке только при совпадении. Счётчики — один проход по длинам, их можно считать прямо в UI-потоке и убрать обе горутины (`configurator.go:807`, `source_tab.go:1420`).

**Размер:** мелкая. **Риск:** низкий. **Тесты:** `TestSourceNodeCounts`, `TestSourceNodeCountsInvalidated`. **Уверенность:** проверено.

---

## 11. Клик в Конфигураторе машины поднимает Конфигуратор этого компьютера — **Д**

**Место:** `ui/components/click_redirect.go:54-70`, `ui/configurator/configurator.go:595`, `core/uiservice/ui_service.go:303-318`.

```go
entry, ok := w.ui.AnyWizardWindow()   // «локальное приоритетно, иначе любое открытое»
entry.Window.Show()
entry.Window.RequestFocus()
```

**Что не так.** Эта накладка лежит поверх вкладок каждого Конфигуратора, пока открыто его дочернее окно (источник, направление, правило). Должна поднимать дочернее окно СВОЕГО Конфигуратора, а берёт «любой, сначала локальный». Не обновили, когда окон стало несколько.

**Что увидит человек.** Открыты Конфигураторы компьютера и роутера, у роутера открыто окно источника. Клик по окну роутера выносит вперёд окно компьютера.

**Правка.** `NewClickRedirect(onTap func())`; Конфигуратор передаёт свою `focusChildWindows`, выключенная накладка главного окна — прежнее поведение. Заодно `ui/components` перестаёт зависеть от `core/uiservice`.

**Размер:** мелкая. **Риск:** низкий. **Уверенность:** проверено.

---

## 12. Конфигуратор закрывается, его дочерние окна остаются, и их Save уходит в никуда — **Д**

**Место:** `ui/configurator/configurator.go:401-410` (OnClosed), `:1254-1321` (`handleCloseButton`); окна — `source_edit_window.go`, `edit_dialog.go`, `add_rule_dialog.go`.

```go
wizardWindow.SetOnClosed(func() {
	stopWatchingState()
	presenter.CancelDebouncedOutboundRefresh()
	fynetooltip.DestroyWindowToolTipLayer(wizardWindow.Canvas())
	ac.UIService.RemoveWizardWindow(windowKey)   // дочерние окна не закрываются и не проверяются
```

**Что не так.** Накладка закрывает содержимое, но системный крестик работает. Дочернее окно остаётся с моделью, которую уже никто не сохранит. Рядом та же слабость: окно источника помнит номер строки (`sourceIndex`), а не ID. Если за ним выбрать «Reload settings», строки могут сместиться, и Save запишет источник поверх другого: `srcRef` проверяет только границу списка.

**Правка.** В `handleCloseButton`: если открыто дочернее окно, поднять его и не закрывать Конфигуратор. Видимое изменение, рекомендую именно его. В окне источника искать строку по ID при каждом обращении к модели; так уже делают `refreshOneSourceFromUI` и `ApplyFetchSnapshot`.

**Размер:** мелкая (закрытие) + средняя (ID вместо номера: около 25 мест одного файла). **Риск:** у старых источников без ID нужен запасной путь. **Уверенность:** проверено.

---

## 13. Копирование узла написано в трёх местах и уже разошлось — **А**

**Место:** `ui/configurator/tabs/source_edit_window.go:197-226` (`cloneCanonicalNode`), `ui/configurator/business/node_move.go:808-841` (`cloneCanonicalNodeForMove`), `core/backup/export10.go:337-368` (`cloneNode`).

| Поле | окно источника | перенос узла | бэкап |
|---|---|---|---|
| Warnings вместе с картой Params | нет | нет | да |
| Group.Strategy (внутренние указатели) | да | да | нет |
| TaildropDoubleCopy | нет | нет | нет |

**Чем плохо.** Новое ссылочное поле надо вспомнить в трёх местах. Находка 4 — уже случившийся результат для уровня источника.

**Правка.** `func (n Node) Clone() Node` и `func (s Source) Clone() Source` в `core/state/record_clone.go`, туда же копию для загрузки. Три функции заменить; сброс `NodeRuleMarks` при переносе оставить у вызывающего. Подмножество `deepCopySourceForFetch` заменить полной копией.

**Размер:** средняя. **Риск:** nil против пустого списка влияет на байты state.json — сохранить nil. **Тесты:** `TestMoveNodeToFolder_*`, `TestCopyNodeToFolder_*`, `TestSaveKeepsRuntimeFieldsFromLiveRecord`, `TestWindowToggleSurvivesSaveAndFetch` + один новый, который через reflect проверяет, что у копии нет общих указателей. **Уверенность:** проверено.

---

## 14. Системный диалог выбора файла замораживает всю программу — **Д**

**Место:** `ui/configurator/tabs/source_tab.go:213`, `folder_add_nodes.go:154`, `settings_backup.go:90,153`, `ui/configurator/dialogs/rule_cond_refs.go:124`, `ui/configurator/configurator.go:1157`, `ui/machine_add_window.go:204`; ожидание — `internal/platform/file_dialog_darwin.go:14,34,136` (и windows/linux).

```go
addFromFileAction := func() {                      // UI-поток
	path, ok, err := platform.PickOpenFile(...)    // exec.Command("osascript", …).Output() — ждёт закрытия диалога
```

**Что не так.** Пока человек выбирает файл, UI-поток стоит: главное окно и все остальные не перерисовываются, статус VPN и трей не обновляются. Taildrop (`ui/servers_node_taildrop.go:235`) уже делает это из горутины.

**Правка.** Обёртка `pickFile(func() (string, bool, error), then func(...))` в `internal/fynewidget` или `internal/dialogs`: вызов в горутине, результат через `fyne.Do`, защита от второго диалога. Перевести семь мест.

**Размер:** средняя. **Риск:** за время выбора окно могли закрыть; Конфигуратор остаётся кликабельным, раньше его «блокировала» заморозка. **Уверенность:** проверено.

---

## 15. «Traffic profiler» машины ходит в сеть из UI-потока ради данных, которые выбрасывает — **Д**

**Место:** `ui/machine_profiler.go:113-125`, вызов из кнопки — `ui/machine_list_panel.go:508`.

```go
// нужны, чтобы расшифровать Connection.rule и звенья цепочки
if rules, rErr := transport.Rules(); rErr == nil {
	debuglog.DebugLog("machine profiler: %q rules=%d", d.ID, len(rules))
```

**Что не так.** Два последовательных gRPC-запроса с ожиданием ответа. Результат уходит только в отладочный журнал, комментарий про расшифровку неправда.

**Что увидит человек.** При недоступной машине программа замирает на срок ожидания двух запросов.

**Правка.** Удалить оба запроса с комментарием.

**Размер:** мелкая. **Риск:** нет. **Уверенность:** проверено.

---

## 16. Закрытие окна логов может уронить программу — **Д**

**Место:** `ui/log_viewer_window.go:374-388, 417-429`, `internal/debuglog/debuglog.go:84-110`.

```go
// debuglog: указатель взят под блокировкой, вызов — уже после неё
sink := internalLogSink
internalLogSinkMu.RUnlock()
...
sink(level, lineWithTime)
// окно:
clearSinks()
close(internalCh)      // запись в закрытый канал — panic, `default` в select не спасает
```

**Что не так.** Горутина, которая пишет в журнал в момент закрытия окна, держит старый приёмник и попадает в закрытый канал. У журнала API (`api/clash_log.go:50-56`) вызов под блокировкой, там чисто.

**Правка.** Каналы не закрывать; добавить `done`, который читают обе горутины-потребителя.

**Размер:** мелкая. **Риск:** нет. **Уверенность:** проверено; окно гонки очень узкое.

---

## 17. Мёртвый код — **А**

Проверено `deadcode .` (сборка macOS) и поиском имён по `ui`, `internal`, `core`, `api`, `main.go`.

- **Подключение к чужому Clash API по адресу:** `SetRemoteOverride`, `ClearRemoteOverride`, `NormalizeHost` (`ui/clash_remote.go:83-101, 290-330`) никто не вызывает. Значит, всегда ложны и ветки `GetRemoteOverride` в `EffectiveClashAPIConfigIn` и `EffectiveProxyTransportIn`. `CurrentGeneration` и `OnOverrideChanged` **живые** (выбор машины), их оставить.
- **`SwitchConfigTarget`** (`ui/configurator/presentation/presenter_target.go:51`) со своими `targetSpecFor`, `sameTarget`: вызовов нет. Внутри дефект: после неудачного сохранения модель всё равно заменяется.
- **`updateClashAPITabState`** (`ui/app.go`): пустая заглушка, вызывается из трёх мест.
- **Только для тестов или никем:** `ShowCustom` (`ui/dialogs.go`), `visibleProxiesAfterNameSort`, `EffectiveProxyTransport`, `MergeGUIToModelFromMainThread`, `finalReportText`, `previewRowsInfoOnly`, `BuildPreviewConfig`, `DetourOptions`, `DuplicateFolder`, `SourceByLink`, `LinkOfRootSource`, `LinkOfContainerNode`, `NewStateStore`, пять `Validate*` в `validator.go:177-223`, `HasIssue`, `SubtitleMark`, `SplitNodes`, `NewHoverForwardButton`, `NewHoverForwardSelect`, `StripANSI`, `RecordWire`, `GetSubscriptionsDirFor`, `GetSubscriptionsDir`, методы `.object` полей `rule_cond_frame.go`, накладка главного окна за постоянным `wizardOverlayEnabled = false`.
- **Не трогать, несмотря на отчёт:** `callGoDockCallback`, `launcherQuitRequested`, `finishQuitRequest`, `goPowerCallback` (зовутся из Objective-C), `ps*` в `file_dialog_ps.go`, `gl*`, `parseSingTunFirewallRule`, `ghostTunDecision` (Windows). `Invalidate*Cache` удалять после проверки, что кэши сверяют время и размер файла: сейчас сверяют.

**Правка.** Удалить списком вместе с тестами, которые проверяют только удаляемое (`clash_remote_test.go` частично, `servers_filter_sort_test.go`).

**Размер:** средняя (~500 строк удаления). **Риск:** сборки Windows/Linux и `cgo_export` — подтверждает CI. **Уверенность:** проверено для macOS; для Windows и Linux `deadcode` не запускался.

---

## 18. Цепочка «источники изменились» скопирована шесть раз и отличается по составу — **Б**

**Место:** эталон `applySourceMutation` — `ui/configurator/tabs/source_tab.go:1395-1430`; копии — `source_tab.go:158-165, 315-323, 342-350, 378-386, 1801-1819`, `source_edit_window.go:505-519, 3055-3066`.

```go
// Keeping all source mutations on this one helper is deliberate — the chain
// drifted before … Add new source mutations here, not as a fresh inline copy.
```

**Что не так.** Копии уже отличаются: у части вместо немедленного `RefreshOutboundOptions` отложенный вызов, у добавления цепочки и группы его нет вовсе, счётчики в фоне пересчитывает только эталон.

**Чем мешает.** Каждая новая правка источника рискует забыть один сброс кэша: известный источник «0 nodes».

**Правка.** Свести в `presenter.SourcesChanged(opts)`; отличия — явным параметром (обновить выпадашки сразу или отложенно, перерисовать DNS). Делать после находок 9–10.

**Проверить в программе:** добавить ссылку, цепочку, группу, папку; переименовать узел; снять галку; изменить направление. После каждого: числа узлов на строках, список целей на Rules, выбор на DNS, горит ли Save.

**Размер:** средняя. **Риск:** порядок `MarkAsChanged` и обновлений. **Уверенность:** проверено.

---

## 19. Около 25 надписей профайлера и обновления подписок не переводятся; проверка в CI их не видит — **Д**

**Место и число:** `ui/traffic/live_view.go` 3 (106, 293, 296), `by_client_view.go` 2 (187, 189), `per_process_view.go` 3 (155, 226, 310), `toolbar.go` 3 (292 — заголовок, кнопка и весь текст справки), `process_picker.go` 3 (95), `event_detail.go` 2 (85), `ui/traffic_verbose.go` 2 (34-35), `ui/proxy_list_panel.go` 3 (392, 400, 458 — «Error: »), `ui/configurator/tabs/dns_user_rules.go` 3 (640, 659), `ui/configurator/dialogs/source_error_dialog.go` 1 (232), `ui/core_dashboard_tab.go` 1 («Config template download failed»). Из `core` на экран: `controller.go:369`, `config_service.go:84, 222, 254`, `config_service_subscriptions.go:94` и соседние тексты прогресса. Русских литералов в интерфейсе нет: семь русских строк в `ui/service_guides.go` — якоря русской документации.

```go
v.statusL.SetText("Events in buffer: " + itoa(n) + "  (newest first)")
d := dialog.NewCustom("Traffic Profiler", "Close", body, win)
```

**Что не так.** `tools/l10n/hardcoded_check` сообщает 0: `NewCustom` и `NewCustomConfirm` нет в `display_positions.json`, а склейку строк и `fmt.Sprintf` проверка не разбирает.

**Правка.** Обернуть в `locale.T/Tf`, добавить переводы в `bin/locale/ru.json`; добавить `NewCustom*`, `ShowAutoHideInfo`, `buildBanner` в позиции и научить проверку смотреть литералы внутри `+` и `Sprintf`.

**Размер:** средняя. **Риск:** ужесточённая проверка может найти новые места. **Уверенность:** проверено; число — нижняя оценка.

---

## 20. Debug API: при неверном порте окно ошибки появляется дважды — **Д**

**Место:** `ui/settings_tab.go:855-878`.

```go
check.OnChanged = func(enabled bool) {
	...
	if err != nil || p < 1024 || p > 65535 {
		dialog.ShowInformation(...)
		check.SetChecked(false)      // снова вызывает OnChanged(false) → та же проверка → второе окно
		return
	}
```

**Правка.** Порт проверять только при `enabled == true`; галку возвращать приёмом `setChecked` из `buildAutostartBlock` (там OnChanged на время снимается).

**Размер:** мелкая. **Риск:** нет. **Уверенность:** проверено (`Check.SetChecked` в Fyne 2.8.4 вызывает OnChanged при смене значения).

---

## 21. Монолиты: где можно резать переносом — **А/Б**

Чистый перенос объявлений, проверяется сборкой (**А**):

- `source_edit_window.go` (3248): строки 76-570 (копирование, слияние, применение правок, виды) → `source_edit_model.go`; 3041-3248 (перепись ссылок, диалоги) → `source_edit_dialogs.go`. Останется построитель ~2400.
- `source_tab.go` (1966): 1395-1965 → `source_mutation.go`, `source_delete_dialogs.go`, `source_preview_all.go`; `CreateDirectionsTab` — в свой файл.
- `machine_list_panel.go` (1407): `cornerDotLayout`, `dotLayout`, `revealBox` → `machine_list_widgets.go`; Deploy (1075-1185) → `machine_deploy.go`. Хвосты `togglePower` и `restartCore` одинаковы — в одну функцию.
- `core_dashboard_tab.go`: блок сохранённых состояний (670-1010) → `core_dashboard_states.go`, после находки 5.
- `dns_tab.go`: 604-1397 → `dns_server_list.go`, `dns_server_dialog.go`.

**Рискованно, отдельными работами (Б):** гигантские построители с общими переменными замыкания — `showSourceEditWindowAt` 2394 строки, `CreateProxyListPanel` 2150, `CreateSourcesTab` 1323, `ShowEditDialog` 974, `ShowAddRuleDialog` 695, `main` 686, `CreateDNSTab` 532. Путь — превратить переменные замыкания в поля структуры, по одной вкладке за раз. Первый кандидат — вкладка JSON окна источника (2197-2608): у неё свой редактор и узкий вход. Проверить в программе: JSON у сервера, цепочки, папки, подписки; Apply, Reset, Regen; уход с вкладки с неприменённой правкой.

**Размер:** переносы средние, построители крупные. **Риск:** переносы мешают параллельным правкам тех же файлов — делать последними. **Уверенность:** проверено.

---

## 22. Диалоги: `ui/dialogs.go` — копия `internal/dialogs`, используются три способа — **Б**

**Место:** `ui/dialogs.go:12-45`, `internal/dialogs/dialogs.go:165-170, 440-466`.

**Что не так.** Пять функций совпадают дословно. В `ui` вперемешку: `dialog.ShowError` 126 вызовов, `dialogs.ShowError` 14, `ShowError` пакета `ui` 56. Различие не косметическое: прямой `dialog.*` из горутины — ошибка потока, обёртка это прячет.

**Правка.** Удалить `ui/dialogs.go`, вызовы перевести на `internal/dialogs`. Прямые `dialog.ShowError` в UI-потоке не менять массово.

**Проверить в программе:** ошибка скачивания переводов, ошибка порта Debug API, подтверждение смены HWID.

**Размер:** средняя, механическая. **Риск:** низкий. **Уверенность:** проверено.

---

# Отложенное в июньском аудите

| Пункт | Состояние |
|---|---|
| Поля контроллера (113 полей / 4 mutex) | Цифры устарели: сейчас около 50 полей и 12–13 мьютексов. Часть состояния ушла в `uiservice` и `services`, но мьютексов втрое больше. Дробить ради дробления незачем; польза в одном: владелец записи `state.json` (находка 2). Поля процесса под `CmdMutex` не разделены. |
| Уход от колбэков к событиям | Частично. `ConfigBuilt` и `StateChanged` подписчиков получили (Local, Конфигуратор, список машин). `UpdateCoreStatusFunc` и `UpdateConfigStatusFunc` живы и наслаиваются цепочкой в `app.go:223`, `core_dashboard_tab.go:165`. Срочного вреда нет. ARCHITECTURE.md §3 V5 («zero subscribers») неверна. |
| `click_redirect` → `core` | Закрыто: зависит от `core/uiservice`. Но логика устарела, находка 11. |
| `core_dashboard_tab` → `ui/configurator/models` | Открыто, `ValidateStateID` в двух местах. Закрывается находкой 5. |
| Две правды о состоянии (ADR-070-2) | Открыто: `CustomRules`/`DNSOptions` рядом с `Rules`/`DNS`, `CreateStateFromModel` заполняет обе. Без живой проверки не трогать. |
| Проверка импортов в CI | Нет. Импортов `core`/`internal`/`api` → `ui` не найдено. `internal/nodewarn` импортирует `core/state` и Fyne; в документации это записано, потребители только в `ui`. |

# Как объединить в работы

Один исполнитель на строку; работы одной волны файлами не пересекаются.

**Волна 1**
1. **Запуск действий вне UI-потока** — 1, 15. Файлы: `core_dashboard_tab.go`, `app.go`, `traffic_verbose.go`, `core/backend_legacy.go`, `core_rejected_notice.go`, `machine_profiler.go`.
2. **Окно источника и копии записей** — 4, 13, 12 (ID вместо номера). Файлы: `source_edit_window.go`, `node_move.go`, `core/state`, `core/backup/export10.go`.
3. **Настройки приложения** — 3, 20. Файлы: `internal/locale/settings.go`, `settings_tab.go`, однострочные замены в `core`. В `proxy_list_panel.go` и `connection_local*.go` по одному вызову: передать работе 4 или сделать после неё.
4. **Панель узлов** — 6, 7. Файлы: `proxy_list_panel.go`, `proxy_list_panel_autorefresh.go`.
5. **Профайлер и окно логов** — 8, 16, часть 19 (`ui/traffic`). Файлы: `ui/traffic/*`, `traffic_bootstrap.go`, `log_viewer_window.go`.

**Волна 2**
6. **Один писатель `state.json`** — 2, 5. После работы 1 (общий `core_dashboard_tab.go`) и согласованно с зоной `core`.
7. **Модель Конфигуратора в одном потоке** — 9, 10, затем 18. После работы 2.
8. **Окна Конфигуратора** — 11, 12 (закрытие), 14. Файлы: `configurator.go`, `click_redirect.go`, места выбора файла. `source_tab.go` пересекается с работой 7: выполнять после неё.

**Волна 3 (по одной, без параллельных правок):** 17, 22, остаток 19, переносы из 21.

**Нужно слово владельца до кода:** 5 (вопрос «перечитать / оставить» при смене состояния), 12 (Конфигуратор не закрывается, пока открыто его дочернее окно).
