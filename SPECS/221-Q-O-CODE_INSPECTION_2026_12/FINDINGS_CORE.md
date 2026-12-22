# Инспекция `core/` — ветка develop, 81bdf473, 22.12.2026

Репозиторий не менялся. Находки с пометкой «воспроизведено» проверены временным тестом через `go test -overlay` (исходники теста — в scratchpad/ov, в дерево репозитория ничего не клалось). Остальное проверено чтением вызовов; где проверка неполная, это сказано.

Классы: **Д** дефект, **А** без смены поведения, **Б** без смены поведения, но нужна живая проверка, **В** решение владельца.

Глубина просмотра неодинакова. Прочитаны: жизненный цикл ядра, сборка, обновление подписок, наборы правил, реестр машин, транспорты, правка состояния. Просмотрены по структуре и точечно, без построчного чтения: `linkmap/exec.go`, `nodeflow/sanitize.go`, `registry`, `core/backup`, миграции `core/state`, `core/template`, разбор `subscription`. Отсутствие находок в этих пакетах не значит, что их там нет.

---

## 1. Обновление подписок строит итог из узлов, загруженных ДО обновления — **Д**, воспроизведено

`core/config_service.go:220-264`
```go
parserConfig, stateRef, err := svc.loadParserConfigForUpdate()
...
ac.SubscriptionMu.Lock()
refreshSubscriptionsMetaAndCache(stateRef, layout.Data)
ac.SubscriptionMu.Unlock()
...
result, err := config.GenerateOutboundsFromParserConfig(parserConfig, tagCounts, ...)
```
`parserConfig` — проекция, снятая в `state.Load` (`core/state/sync_to_legacy.go`, `canonicalProjection` копирует узлы). Обновление меняет `stateRef.Sources`, проекция остаётся старой.

**Что видит пользователь** (тест):
- первое обновление подписки без узлов: узел на диск записан, но возвращается ошибка «no nodes parsed from any source», config.json не собирается; второе нажатие срабатывает;
- сервер подписки лежит: статус источника `err`, а сообщение — «Subscriptions refreshed (1 sources, 1 nodes)». Полный провал обновления выглядит успехом.

Тот же путь зовёт `RebuildConfigIfDirty`, когда узлов нет вовсе (`core/rebuild.go:168-177`): первый Start тогда тоже заканчивается ошибкой.

**Правка:** после обновления заново получить состояние и проекцию (`state.Load` либо пересчёт проекции из `stateRef.Sources`). Счётчики сообщения «успешно / не удалось» брать из `UpdateStatus` источников, а не из генератора. Файлы: `core/config_service.go`, `core/config_service_subscriptions.go`; один интеграционный тест на httptest-сервере (первое обновление + упавший сервер).
**Размер:** средняя. **Риск:** текст итогового сообщения при частичном провале станет другим (честным). **Уверенность:** проверено.

## 2. Одиночная запись состояния затирает правки, сделанные во время загрузки подписки — **Д**, воспроизведено

`core/config_service_subscriptions.go:494-515`
```go
svc.ac.SubscriptionMu.Lock()
defer svc.ac.SubscriptionMu.Unlock()
s, err := state.Load(statePath)
...
dirty := refreshOneSubscriptionSource(src, settings)   // сеть
if err := s.Save(statePath); err != nil {              // файл целиком
```
`SubscriptionMu` берут только пути подписок и правка сертификата. Без него тот же `state.json` целиком пишут: Save Конфигуратора (`ui/configurator/business/state_store.go:105`), Debug API под СВОИМ `stateMu` (`core/debugapi/state_endpoints.go`, `core/debugapi_wiring.go:121`), `setLocalStateVars` (`core/elevation.go`), выбор exit node (`core/tailscale_exit_save.go`), страховка отказа ядра (`core/rebuild_corereject.go:147`, `:685`). В `updateConfigFromSubscriptions` состояние вдобавок читается ДО взятия мьютекса. У машин то же: `MachineStateLock` не берут Save Конфигуратора и выбор exit node.

**Что видит пользователь:** нажал Save, пока фоново обновлялась подписка, — правки пропали без сообщения. Тест: переменная, записанная во время загрузки, после обновления исчезла. Окно — всё время сети, у `updateConfigFromSubscriptions` это все подписки подряд. Страховка отказа ядра держит состояние в памяти весь цикл проверок и перезаписывает им файл так же.

**Правка:** один вход записи файла состояния — `UpdateState(path, func(*state.State) error)` с мьютексом на путь (общий для local и машин). Сеть — вне мьютекса: скачать по снимку источника, затем коротко загрузить → наложить поля загрузки → сохранить. Образец уже есть — `persistFetchResultForSource`. На этот вход перевести всех писателей выше; Save Конфигуратора берёт тот же мьютекс. Тест: правка во время загрузки сохраняется.
**Размер:** крупная. **Риск:** взаимная блокировка при вызове изнутри уже взятого мьютекса; вызовы `RebuildConfigIfDirty` держать снаружи. **Уверенность:** проверено.

Отдельно: Save Конфигуратора пишет всю модель, и свежие узлы, пришедшие после открытия окна, он всё равно может перезаписать. Это соседний вопрос, мьютекс его не решает.

## 3. Start в классическом движке идёт в UI-потоке; диалог «продолжать проверку?» вешает программу — **Д**

`ui/core_dashboard_tab.go:294-297` → `core/controller.go:822` → `core/backend_legacy.go:23`
```go
func (b *LegacyBackend) StartVPN(skipRunningCheck ...bool) {
	b.ac.ProcessService.Start(skipRunningCheck...)
}
```
`Start` синхронно ждёт докачку шаблона (до 15 с), собирает конфиг (докачка наборов до 20 с, при пустых подписках — сеть), гоняет `sing-box check` (до 10 с на круг), на macOS ждёт пароль. Кнопка, трей и пункт меню зовут его из UI-потока. В daemon-движке то же место уходит в горутину (`core/backend_daemon.go:287`).

Хуже: страховка после 10 отвергнутых узлов спрашивает человека, `ui/core_rejected_notice.go:395`:
```go
	return <-answer
```
Комментарий там обещает «зовётся из ФОНОВОЙ горутины». При Start кнопкой это UI-поток: он ждёт ответа из диалога, который сам и должен обслужить, — программа виснет навсегда.

Ещё два синхронных входа: «Rebuild config only» (`ui/core_dashboard_tab.go`, `doRebuildOnly`) и Cmd/Ctrl+U — `core.RunParserProcess()` без `go` (`ui/app.go:383`; кнопка зовёт с `go`, `ui/core_dashboard_tab.go:516`), то есть загрузка всех подписок в UI-потоке.

**Правка:** `LegacyBackend.StartVPN` — `go ProcessService.Start(...)`, как в daemon; `doRebuildOnly` и Cmd+U — в горутину. На каждом выходе `Start` без запуска ядра звать `StartAbortedFunc` (сейчас — только в гейте TUN), иначе кнопка простоит в «Starting…» до таймаута. Делать вместе с №4.
**Размер:** средняя. **Риск:** порядок обновления кнопок. **Живая проверка:** Start/Stop/Restart в classic с TUN и без, отмена пароля, Cmd+U при медленной подписке — окно остаётся живым.
**Уверенность:** проверено чтением всей цепочки вызовов; само зависание не воспроизводилось.

## 4. Параллельный старт и залипший флаг Restart в классическом движке — **Д**

а) `core/process_service.go:403-431`, запуск с правами на macOS:
```go
	pidCh <- privilegedPids{Script: scriptPID, Singbox: singboxPID}
	...
	ac.CmdMutex.Lock()
	...
	ac.RunningState.Set(true)
```
«Работает» выставляет горутина, которой нужен `CmdMutex`, а его держит `Start` до выхода. Второй `Start` (Debug API, трей), вставший на мьютекс раньше горутины, проходит повторную проверку `IsRunning()` и запускает второе ядро. После правки №3 это станет достижимо двойным нажатием.

б) `core/process_service.go:744-756`: `RestartRequestedByUser = true` ставится до убийства ядра и при отказе (отменён пароль) не снимается. Не снимает его и `Stop`; ветка `actionStoppedByUser` тоже. Следующее падение или неудачный старт принимается за «пользователь нажал Restart»: ядро молча стартует ещё раз, ошибка показывается со второй попытки.

в) `core/process_service.go:502`, `:607`: пауза 2 с перед автоперезапуском не смотрит на выход (`ac.IsExiting()`), и ядро может стартовать во время закрытия лаунчера.

**Правка:** состояние и `RunningState` выставлять в самом `startSingBoxPrivileged` под уже взятым мьютексом, горутина только ждёт завершения; флаг снимать в `Start`, `Stop` и при ошибке убийства; паузу — через `ctxutil.SleepWithContext(ac.ctx, …)` и проверку `IsExiting()` в `Start`.
**Размер:** мелкая. **Риск:** порядок «выставили PID → процесс уже умер». **Живая проверка:** Restart с отменой пароля, затем Stop/Start.
**Уверенность:** проверено чтением, гонка не воспроизводилась.

## 5. Повтор через 15 секунд после неудачной загрузки не работает — **Д**, воспроизведено

`core/auto_update.go:215-225`
```go
_, changed, err := ac.ConfigService.refreshSingleSubscription(sourceID)
...
if err == nil {
	ac.cancelRetryTimer(sourceID)
	return
}
```
`refreshSingleSubscription` ошибку загрузки не возвращает: она лежит в `src.UpdateStatus`, а `err` равен nil. Тест: статус `err`, таймеров 0. Повтор срабатывает только на ошибку чтения state.json.

Вторая половина: `sourceIsStale` (`:169`) считает от `LastAttemptAt`, поэтому неудача сдвигает следующую попытку на полный период. При периоде 24 ч подписка после одного сбоя сети ждёт сутки (или события VPN); комментарий в шапке файла обещает «следующий heartbeat».

**Правка:** признаком неудачи считать `UpdateStatus.LastStatus == "err"`; источник в ошибке считать устаревшим на каждом часовом обходе. Файл `core/auto_update.go`.
**Размер:** мелкая. **Риск:** больше запросов к мёртвым подпискам — раз в час. Второе изменение заметно провайдеру, его показать AI PM как «было → стало». **Уверенность:** проверено.

## 6. Авто-деплой машины: повтор ничего не качает, а узлы, полученные вне обхода, не доезжают — **Д**, первая часть воспроизведена

`core/machine_auto_deploy.go:238`
```go
res, err := ac.ConfigService.refreshStaleSubscriptionsAt(statePath, ..., settings, false, time.Now().UTC())
```
`force=false`, а попытка была 15 с назад — подписка «свежая» и пропускается. Тест: счётчик ошибок не вырос, отказов 0; в лог уходит «subscriptions refreshed, 0 changed (deploy at next heartbeat)».

Обещание «deploy at next heartbeat» тоже неверно: обход деплоит, только если состав сменился В ЭТОМ обходе (`:153`, `len(res.Changed) == 0` → «subscriptions unchanged»). Если из двух подписок одна обновилась, а другая упала, ветка `:130-139` возвращает failed, новые узлы уже записаны в файл — и до следующей смены состава на машину не уедут.

**Правка:** в повторе качать источники со статусом `err`; решение «пора пересобирать» принимать не по `res.Changed`, а по признаку «состояние новее собранного конфига» (сохранить в записи машины или сравнивать sha после пересборки). Файлы: `core/machine_auto_deploy.go`, `core/config_service_subscriptions.go`, при необходимости поле записи в `core/services/lxd_remote_registry.go`.
**Размер:** средняя. **Риск:** нельзя нарушить правило SPEC 164 «не деплоить то, что пользователь собрал и не отправил» (`autoDeployDecision`) и «одна попытка на тик». **Уверенность:** повтор — воспроизведено; вторая часть — чтением.

## 7. Реестр машин: у каждого вызова свой мьютекс на один файл — **Д**, воспроизведено

`core/services/lxd_remote_registry.go:233-241`
```go
type RemoteRegistry struct {
	dataDir paths.DataDir
	mu      sync.Mutex
}
func NewRemoteRegistry(dataDir paths.DataDir) *RemoteRegistry {
	return &RemoteRegistry{dataDir: dataDir}
}
```
Экземпляры создаются в 15 местах (`core`, `ui`, `main.go`), каждый читает и переписывает `remote-daemons.json` целиком, да ещё через общий `remote-daemons.json.tmp`. Тест: два экземпляра меняют разные поля одновременно — потеряно 195 обновлений из 200.

**Что видит пользователь:** слетает порядок машин, ssh-цель, галка авто-деплоя, если в этот момент писал опрос машин или журнал авто-деплоя. Самое широкое окно — `PairWithAddr`/`RePair`: список прочитан до сетевого enroll, а записан после него, поэтому сопряжение может откатить всё, что изменилось за это время.

**Правка:** мьютекс на путь файла внутри пакета (`sync.Map` по пути или один экземпляр на dataDir). Обязательно одновременно вынести enroll из-под мьютекса и перечитать список перед записью: с общим мьютексом сеть под ним подвесит все чтения реестра.
**Размер:** средняя. **Риск:** сопряжение — одноразовый код, порядок «enroll → запись» сохранить. **Уверенность:** проверено.

## 8. Две сборки конфига одновременно работают через один файл-кандидат — **Д**

`core/rebuild_corereject.go:209`, `core/rebuild.go:122`
```go
func candidatePath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), filepath.Base(configPath)+candidateConfigSuffix)
}
```
`RebuildConfigIfDirty` не сериализован. Его зовут Start, Save Конфигуратора (горутина), обновление подписок, Debug API, exit node. Вкладка Final проверяет черновик через тот же путь `config.json.candidate` (`ui/configurator/presentation/draft_reject.go:58-60`).

**Чем плохо:** между `check` и `rename` одной сборки вторая перезаписывает кандидата: в config.json уходит непроверенный конфиг, а при вкладке Final — конфиг НЕсохранённого черновика. Либо `rename` падает с «no such file». Это ломает инвариант «в config.json попадает только принятое ядром».

**Правка:** мьютекс сборки в `AppController` вокруг тела `RebuildConfigIfDirty` (вложенный вызов `updateConfigFromSubscriptions(false)` в него не возвращается) и уникальное имя кандидата (`os.CreateTemp` в том же каталоге, уборка по маске на старте).
**Размер:** мелкая. **Риск:** Start держит `CmdMutex` и ждёт сборку — новый порядок захвата `CmdMutex → rebuildMu`, обратного в коде не найдено. Тесты: `TestCoreRejectLoop*`, `TestRejectLoopNoPromoteLeavesConfigUntouched`.
**Уверенность:** проверено чтением вызовов, гонка не воспроизводилась.

## 9. Конфиг, отвергнутый ядром, считается успешной сборкой — **Д**

`core/rebuild.go:332-334, 423-424`
```go
	// config.json не заменён: ConfigStale остаётся ... Без return — поток продолжается
...
debuglog.InfoLog("RebuildConfigIfDirty: config.json written (%d bytes)", len(res.ConfigJSON))
return nil
```
Функция возвращает nil и пишет в лог «written», хотя файл не заменён. Отсюда:
- Debug API: `POST /action/rebuild-config` → `{"ok":true}`, правки `/state/*` → `"config_rebuilt": true` (`core/debugapi/state_crud_endpoints.go:82`);
- «Switch to proxy mode», «Start without IPv6», смена уровня лога идут дальше и стартуют на СТАРОМ конфиге — с TUN или IPv6, которые человек только что выключил (`core/elevation.go:284`, `core/ipv6_unavailable.go:125`, `core/log_level.go:65`).

**Правка:** вернуть типизированную ошибку `*ConfigRejectedError` (диалог показан). Старт её проглатывает — решение SPEC 132 §5А «работаем на прежнем конфиге» остаётся; три действия выше останавливаются; Debug API отдаёт `config_rebuilt:false` и текст. Строку лога писать только при замене.
**Размер:** мелкая. **Риск:** пройти всех вызывающих, чтобы не показать второй диалог. **Уверенность:** проверено.

## 10. «Правка сертификата» OpenConnect не находит сервер в папке с префиксом — **Д**, воспроизведено

`core/openconnect_certfix.go:63-93`, сравнение `src.Nodes[j].Tag != tag`. Снаружи приходит тег работающего ядра — финальный, с префиксом папки, а сравнивается сырой. Тест: папка с префиксом «W », узел «vpn» → «node is not found in the saved configuration»; по сырому имени находится. При совпадении сырого имени в другой папке правка ляжет не на тот сервер.

Соседний код делает верно: `ownTailscaleNodes` (`core/tailscale_exit_save.go`) через `state.NodeLinkFinalTag`.

**Правка:** общий поиск «свой узел по финальному тегу» в `core/state`, на него перевести certfix и tailscale. Тест — папка с префиксом.
**Размер:** мелкая. **Риск:** политика с переменными `{$num}` финального тега не даёт — тогда честный отказ, как у tailscale. **Уверенность:** проверено.

## 11. Ручное обновление включает автообновление, которое пользователь выключил — **Д**, воспроизведено

`core/services/state_service.go`, `ResumeAutoUpdate`, зовётся из `core/config_service.go:341`
```go
if !s.AutoUpdateEnabled {
	s.AutoUpdateEnabled = true
}
```
Один флаг значит и «пользователь выключил» (`main.go:473`, `ui/settings_tab.go:66`), и «конфига ещё нет» (`core/controller.go:423`). После любого успешного Update автообновление включено до перезапуска, а галка в настройках снята.

**Правка:** разделить: `resumeAutoUpdate` не включает, если в settings стоит `SubscriptionAutoUpdateDisabled`. Заодно удалить мёртвый счётчик `AutoUpdateFailedAttempts`: `IncrementAutoUpdateFailedAttempts` не зовёт никто.
**Размер:** мелкая. **Риск:** первый запуск без конфига должен по-прежнему включаться. **Уверенность:** проверено.

## 12. Сборка конфига собирается в двух местах, и они разошлись — **Д** + **Б**

`core/config_service_context.go:33` (`buildContextFromState`, Save/Start локального) и `ui/configurator/business/create_config.go:100` (`buildConfigWithExclusions`, превью, «Итог», конфиг машины). Второе описывает себя как «зеркало». Проверенные расхождения:

1. У пути Конфигуратора нет происхождения узлов: `inMemoryCacheFromModel` заполняет только `RecordFlags`, а боевой путь — ещё `NodeOrigins` (`core/rebuild_snapshot.go:114`). Запрет «узел подписки — не цель правила» (`core/build/target_not_root.go:37`) при пустой карте не действует: локальная сборка правило снимает, конфиг МАШИНЫ его оставляет.
2. Без происхождения записи «снят detour на недоступную цель» теряются (`core/build/outbound_graph_sanitize.go`, `stripDetour`: `src == ""` → return). И даже собранные, они в отчёт «Итога» не кладутся: там нет `FeedBuildReportFromDetourStripped` и `FeedBuildReportFromGraphWarnings`, которые есть в `core/rebuild.go:234-235`. «Итог» показывает чистую сборку там, где боевая предупредит.
3. Правило с нескачанным набором: боевой путь выбрасывает его (`DropUncachedSrsPaths`), путь Конфигуратора оставляет.

**Правка в два шага.** Шаг 1 (Д, средняя): отдать `NodeOrigins` из результата генератора в модель, одна функция `FeedBuildReportFromBuild(gen, res)` вместо перечня вызовов в двух местах. Шаг 2 (Б, крупная): одна функция сборки `BuildContext` из общего набора входов в `core`, обе стороны — переходники.
**Риск:** п. 1 меняет конфиг машины у тех, у кого такое правило есть, — до кода показать AI PM «было → стало». **Живая проверка:** «Итог» с detour на выключенное Направление; конфиг машины с правилом на узел подписки. Тесты: `TestRuleTargetFolderServer`, `TestFinalBuildContinuesParserAttempt`.
**Уверенность:** проверено чтением обоих путей.

## 13. Загрузка набора правил: общий временный файл, и сборка его удаляет — **Д**

`core/services/srs_downloader.go:206` — `tmpPath := destPath + ".tmp"`; `:540-556` — уборка удаляет из каталога всё неизвестное, включая `.tmp`.

Обход наборов длится до 5 минут; за это время Save запускает пересборку, та зовёт `DeleteOrphanRuleSets` и сносит недокачанный `.tmp` → «failed to save file», следующая попытка через час (`srsFailureBackoff`). Два одновременных обхода (часовой и по событию VPN) пишут в один `.tmp`; проверка смотрит только первые байты, поэтому на место рабочего файла может встать перемешанный.

**Правка:** `os.CreateTemp` в каталоге назначения; уборка пропускает временные файлы моложе, например, 10 минут.
**Размер:** мелкая. **Риск:** мусор от прерванных загрузок — закрыт возрастом. Тесты: `TestRefreshSRS`, `TestDeleteOrphanRuleSets_*` (`RemovesNonSRSGarbage` поправить). **Уверенность:** проверено чтением.

## 14. Установка ядра может оставить без ядра; скачанное ядро не сверяется с суммами — **Д** + **В**

`core/core_downloader.go:811-832`: рабочий файл переименован в `.old`, а дальше `os.Open`/`os.Create` при ошибке просто возвращают её — откат есть только у `io.Copy`. Воспроизведено: установка с ошибкой, `sing-box` на месте нет. На Windows это антивирус или занятый файл.

Рядом: загрузка ядра для ДРУГОЙ машины сверяет архив с `SHA256SUMS` (`core/core_download_target.go`), а для этого компьютера — нет (`DownloadCore`), хотя оба берут архив и с зеркал из `GitHubDownloadMirrors`, а ядро потом работает с правами root.

**Правка:** Д (мелкая) — откат `.old` на всех путях ошибки, копия через временный файл. В (средняя) — `DownloadCore` на общий код с `downloadCoreForTarget`: та же сверка; суммы недоступны — продолжать с записью в лог, как там.
**Риск:** на Windows работающий exe можно переименовать, но не перезаписать, — порядок `.old` сохранить. Тесты: `TestExtractZip_*`, `TestExtractTarGz_*`. **Уверенность:** проверено.

## 15. Страховка в «Итоге» не выключает корневую цепочку и авто-группу — **Д**

`core/rebuild_corereject.go:176-193` подписан «Зеркалит FindNodeByLink (та же адресация)», но принимает Server, Chain и Auto:
```go
case state.SourceKindServer, state.SourceKindChain, state.SourceKindAuto:
```
а `ui/configurator/models/node_link_lookup.go:18` — только Server. Ядро отвергло корневую цепочку: боевая сборка её выключит, «Итог» и конфиг машины остановятся с ошибкой. `savedStateDisabler.Label` (`:157`) тоже знает только Server — в списке выключенных цепочка без имени источника.

**Правка:** одна функция `state.FindNodeByLink(sources []Source, link)` в `core/state`; оба места и `Label` — на неё.
**Размер:** мелкая. **Риск:** низкий. Тест: `TestSavedStateDisablerAddressesNodes` плюс случай с цепочкой. **Уверенность:** проверено чтением.

## 16. Версия ядра: три пробы, без таймаута, неудача не запоминается — **Д** + **А**

`core/core_version.go:26` (`GetInstalledCoreVersion`), `core/core_capabilities.go` (`CoreBuildTags`), `core/core_chain_capability.go` (`CoreSupportsChain`) — каждая сама запускает `sing-box version`, у каждой свой кэш и мьютекс по одному и тому же признаку «время и размер файла».
```go
v, err := coreVersionAt(ac.FileService.SingboxPath)
if err != nil {
	return "", err          // в кэш не попадает
}
```
`exec.Command` без контекста. `GetVPNButtonState` зовёт это из UI-потока на каждом обновлении трея и панели (`core/tray_menu.go:57`, `ui/core_dashboard_tab_status.go:125`). С ядром, которое не запускается (не та macOS, битый файл), каждое обновление окна заново запускает процесс в UI-потоке; зависшее ядро вешает окно.

**Правка:** один `coreBinaryInfo` (версия, теги, поддержка chain, ошибка) за один запуск с таймаутом 5–10 с; ошибка кэшируется под тем же признаком. Три функции становятся чтением из него. Из `AppController` уходят 3 мьютекса и 4 поля.
**Размер:** средняя. **Риск:** `libcronet` проверяется отдельно от бинаря — его наличие в кэш не класть. Тесты: `TestBuildTagsFromVersionOutput`, `TestChainVerdict_*`. **Уверенность:** проверено.

## 17. Настройки: чтение-правка-запись без общего мьютекса — **Д**

`internal/locale/settings.go`: 42 вызова `SaveSettings`, все по схеме `LoadSettings → поле → SaveSettings`, мьютекса нет (`settingsMu` есть только внутри Debug API). Из `core` пишут фоновые горутины: отметка версии ядра после каждой сборки (`core/rebuild.go:348`), HWID при первой загрузке (`core/config_service.go:58`), сопряжение демона, системный прокси. Одновременное переключение галки в окне теряется.

Вторая часть: при ошибке разбора `LoadSettings` возвращает умолчания, и следующий `SaveSettings` записывает их поверх. Опечатка при ручной правке файла стирает все настройки, включая сопряжение с демоном.

**Правка:** `locale.UpdateSettings(binDir, func(*Settings))` под мьютексом пакета, все `Mark*` и вызывающие — на него; нечитаемый файл перед перезаписью сохранять рядом копией.
**Размер:** средняя, много мест, правка однотипная. **Риск:** низкий; часть файлов в зоне `ui/` — согласовать с исполнителем той зоны. **Уверенность:** проверено чтением.

## 18. Локальный демон и удалённая машина: 34 одинаковых метода в двух реализациях — **А**

`core/backend_daemon*.go` (`DaemonBackend` + `daemonProxyTransport`) и `core/services/lxd_remote_*.go` (`LxdRemoteTransport`) говорят с одним сервисом gRPC. По именам совпадают 34 метода: `GroupProxies`, `GroupsSnapshot`, `Delay`, `SwitchProxy`, `ChainStatus`, `ProbeLayer`, `SetPositionEnabled`, `PoolState`, `OutboundConfig`, `EffectiveConfig`, `Tailscale*`, `OpenConnect*`, `Endpoint*` и др. Разница — откуда берётся соединение, срок (15 и 25 с) и префикс текста ошибки. Повторный выбор источника стоит и в `core/backend.go` (`ChainFor`, `ProbeChainLayer`, `DaemonPoolState`…). Каждый новый RPC ядра пишется дважды и дважды правится; два разных `ErrChainToggleUnsupported` уже сводятся вручную (`core/backend.go:535`).

**Правка:** тип `services.CoreRPC` поверх «дай соединение + контекст + срок» с общими методами; `LxdRemoteTransport` и транспорт демона встраивают его и оставляют себе только своё (сокеты, переподключение, supervisor). `core/backend.go` тогда выбирает один интерфейс по цели. Стримы (`supervise*` с нарастающей паузой и `runResilientStream` с постоянной) — вторым шагом.
**Размер:** крупная, минус ~400–500 строк (оценка). **Риск:** сроки и тексты ошибок сохранить параметрами. Тесты: `TestLocalProxyTransportIgnoresMachineOverride`, `TestWireTransport*`, `TestLxdRemoteTransportCloseWithoutDial`. Сборка нужна для darwin, windows и linux (build-теги). **Уверенность:** список методов проверен, тела сверены выборочно (~12).

## 19. Обход и чистка ссылок на узел написаны дважды — **А**

`core/stateedit/servers.go:733` (`dropNodeLinks`) и `:696` (`dropContainerLinks`) повторяют `ui/configurator/business/node_move.go:565` (`editNodeLinks`, назван в комментарии «ЕДИНЫЙ обход»). `freeServerTag` (`servers.go:252`) повторяет `ServerNames.Free`. Обе стороны работают с одним типом `[]state.Source`, поэтому причина дубля — только запрет импортировать `ui/*`. Новый вид ссылки надо добавить в оба места, иначе удаление через Debug API оставит висячую.

**Правка:** перенести обход в `core/state` (`EditNodeLinks(sources, edit)`), `stateedit` и `business` — вызовы. Вместе с №10 и №15 получается один файл адресации узлов.
**Размер:** средняя. **Риск:** формы ответа различаются (места и имена источников) — оставить у вызывающих. Тесты: `TestStateEditIncidentScenario`, `TestSetServerDetourImpairScenario`, `TestRepointContainerNodeLinks_*`, `TestClearContainerNodeLinks_DropsRefsToDeletedNode`, `TestRootNameRefs_RenameAndDeleteFollowEveryLink`. **Уверенность:** проверено.

## 20. Старая ветка маршрута (правила v5) недостижима, но собирается — **А**

`core/config_service_context.go:223-243` строит `RouteConfig.Rules` из `s.CustomRules`, только когда `s.Rules` пуст. Но `CustomRules` при загрузке сами выводятся из `Rules` (`core/state/disk_v8.go:165`, `load_v6.go:206`), а v5 переводится в `Rules` тут же (`load_v5.go:77`): пустые `Rules` означают пустые `CustomRules`. В Конфигураторе то же: при непустых правилах `ctx.Route.Rules = nil`. Значит, цикл по `cfg.Rules` в `MergeRouteSection` и `convertRuleSetToLocalRequired` (`core/build/route_merge.go:104-150, 175-270`) в программе не исполняются. Вторая, расходящаяся версия превращения набора в локальный (жёстко `format: binary`, JSON-набор она бы испортила) живёт только ради тестов. `deadcode` это не видит.

**Правка:** убрать `RouteRule`, `RouteConfig.Rules`, цикл, `convertRuleSetToLocalRequired`, `routeConfigFromModel` в части правил и тесты на них (`TestConvertRuleSetToLocalRequired_*`, `TestMergeRouteSection_RejectAction`). Ветку DNS v5 (`:187-199`) — отдельно: вероятно, мертва так же, но её доказывать на файлах v5.
**Размер:** средняя, минус ~250 строк с тестами (оценка). **Риск:** низкий; прогнать `TestGoldenScenarios`, `TestGoldenV8ScenarioMatchesV7Expectation`. **Уверенность:** правила — проверено, DNS — вероятно.

## 21. Мёртвые функции — **А**

`deadcode ./...` (darwin): 103 функции в `core`, 897 строк. Не используются ни программой, ни тестами, можно удалять сразу: `GetControllerOrPanic`, `directAssetNameFor`+`DirectAssetURLFor`, `ResolveRoute`, `FolderReplaceGroupTags`, `Space.INISections`, `StripBlocked`, `Registry.QueryAliases`, `Registry.RuleConditionOfKey`, `Registry.RuleDNSKeys`, `ParseFailureReasons.AddAll`, `FixUTF8Bytes`, `RuleSRSPathFor`+`SRSFileExistsFor`, `AllSRSDownloadedForEntries`, `DownloadSRSGroup`, `SchemaMetaV9`, `RuleNodeInvert`, `BodyRefsNested`, `NewAutoSource`, `NormalizeGateJSON`, `EvalNodeFilter`, `DisplaySettingValue`. Плюс невидимые для `deadcode`: `AppController.RunHidden`, `StateService.ApplyDiff` + `core/state/diff.go`, `Get/IncrementAutoUpdateFailedAttempts`.

Живут только ради тестов: `ExpandPreset`, `MergePresetsIntoRoute`, `SyncOutboundsWithActivePresets`, `ParseNodesFromXrayJSONArray`, `DedupParsedNodes`, `SubstituteVarsInJSONCanon`, `VarUISatisfied`, `Param*Satisfied`, `EmitNodeJSONs`. Их — вторым заходом: тест перевести на боевую функцию. `linkmap/trace.go` (печать трассы) — средство тестов движка, не трогать.

**Проверить до удаления:** `extractZip`/`extractTarGz`, `prepareConfigForDaemon` и всё с build-тегами — `GOOS=windows deadcode`.
**Размер:** средняя, механическая. **Риск:** низкий. **Уверенность:** нулевые ссылки проверены поиском по `core`, `ui`, `internal`, `api`, `tools`, `main.go`.

## 22. `core/build` импортирует `core/services` — импорт вверх по слоям — **А**

`core/build` — слой L2 («чистый»), `core/services` — L3 (в нём Fyne и gRPC). Нужны три функции: `NormalizeSRSURL`, `SRSFileExists`, `RuleSRSPath` (`core/build/rule_set_policy.go:94,142`, `route_merge.go:242-246`). Из-за них сборка конфига тянет Fyne.

**Правка:** `NormalizeSRSURL` — в `internal/srstag`; остальные две уйдут с №20 либо заменяются `platform.GetRuleSetPath`. Затем сторож: тест на `go list`, что `core/build`, `core/config/...`, `core/state`, `core/template` не импортируют `core/services`, `core`, `ui`, — это обещанная в ADR-070-1 проверка слоёв.
**Размер:** мелкая. **Риск:** низкий. Тесты: `TestCollectSrsCachedPaths_*`, `TestRuleSetRemoteEmission`. **Уверенность:** проверено по `go list`.

## 23. Умолчание переменной шаблона вычисляется двумя способами — **А**

`core/config/varsubst.go`, `readVarDefaultValue`:
```go
if v, ok := obj["default"]; ok { return readVarDefaultValue(v) }
for _, v := range obj { return readVarDefaultValue(v) }   // случайный ключ карты
```
Основной путь — `template.VarDefaultValue.ForTargetIn`: выбор по ОС и архитектуре цели, `#if`. Для опций Направлений работает упрощённый: `default` побеждает ветку своей ОС, без `default` берётся случайная, `#if` не вычисляется. Заодно он перечитывает с диска шаблон и state.json, которые вызывающий уже загрузил (`core/rebuild_snapshot.go:71`).

Сегодня незаметно: в опциях используются только `@urltest_*` со скалярными умолчаниями. Первая же переменная с умолчанием по ОС даст разные значения в разных частях одного конфига.

**Правка:** подстановщик строить из уже загруженных `TemplateData` и переменных через `template`; чтение с диска оставить там, где шаблона на руках нет.
**Размер:** средняя. **Риск:** три жёстко записанных запасных значения `@urltest_*` сохранить. Тесты: `TestGoldenScenarios`, `TestMissingVarTakesTemplateDefaultInPresetsAndInbounds`. **Уверенность:** проверено, расхождение пока скрытое.

## 24. Контроллер: 52 поля и 13 мьютексов, часть выносится без риска — **А**/**Б**

`core/controller.go:47-201`. Полный разбор (ADR-070-7) не нужен. Самостоятельные группы полей, которые ничего не делят с жизненным циклом ядра:
- версия и возможности бинаря — уходят с №16;
- автообновление: `autoUpdateRetryTimers`, `autoUpdateEventLastFetch`, `sourceNotice` + 2 мьютекса → `autoUpdater` (рядом уже лежит глобальный `srsTracker` с тем же смыслом);
- замки файлов состояния: `SubscriptionMu`, `machineStateMus` → хранилище состояния из №2;
- 14 методов-пересылок `X`/`XIn` (`controller.go:709-817`) — пересылка в `APIService`; вызывающим в `ui/` брать `ac.APIService` напрямую.

`SingboxCmd…StoppedByUser` и `CmdMutex` — перенести в `ProcessService`, но только после №3–4 и с живой проверкой (Б).
**Размер:** средняя, по одной группе за заход. **Риск:** низкий у первых четырёх. Тесты: `TestTemplate*`/`TestBackend*` по именам, основное — сборка. **Уверенность:** состав полей проверен.

## 25. Большие файлы: где резать — **А**

Чистый перенос объявлений внутри пакета, проверка — сборка и корпус (`TestEngineVsConfCorpus`, `TestEngineVsXrayCorpus`, `TestNoSchemeNamesInEngine`, `TestSanitize*`, `TestRemoteRegistry*`).

- **`core/config/linkmap/exec.go` (3750):** `reject.go` — причины отказа (147–256); `exec_each.go` — секции INI (331–486); `exec_source.go` — источники и списки (1611–2000); `exec_convert.go` — `convert`, `buildList`, `decodeValue`, `normalize*` (2045–2480, 3137–3480); `exec_when.go` — условия (2483–2700); `exec_unknown.go` — незнакомые параметры (2797–3050); `path.go` — `setPath/getPath/delPath` (3484–3610). В `exec.go` остаются `Exec`, `execOne`, `applyEntry`.
- **`core/config/nodeflow/sanitize.go` (2795):** `relations.go` — связи полей (1170–1530, 1795–2000); `constraints.go` — ограничения, форматы, `IDSpaceSufficient` (949–1110, 2164–2293, 2412–2580); `implies.go` — отложенные дописывания (2586–2690); `repairs.go`, `values.go` — хвост.
- **`core/config/registry/registry.go` (2290):** `schema.go` — типы (25–806); `load.go` — загрузка и ссылки (836–1440); `query.go` — вопросы к реестру (1441–2290).
- **`core/config/outbound_generator.go` (1772):** `EmitNodeJSONsFor` и эмиттеры тела (780–855, 1325–1617) → `node_emit.go`; `sanitizeNodeDetours` (1641–1765) → `node_detour_cycles.go`. Сам `GenerateOutboundsFromParserConfig` — 460 строк одной функцией; деление на проходы — отдельная работа с golden-тестами.
- **`core/services/lxd_remote_registry.go` (1542):** сопряжение, перенос профиля, health — по файлам, но после №7.

**Размер:** крупная по диффу, механическая. **Риск:** конфликты с параллельной работой: резать, когда файл никто не правит. **Уверенность:** границы сняты по списку объявлений, номера строк приблизительны.

---

## Отложенное в июне — статус на сегодня

| Пункт | Статус |
|---|---|
| Двойное состояние (dual-state) | **Наполовину снято.** Запись идёт одной формой, обратного синка нет. Поля `CustomRules`, `DNSOptions`, `SelectableRuleStates`, `RulesLibraryMerged` остались как проекция загрузки; в `core` их реальный потребитель — только мёртвая ветка №20, остальные в `ui/`. |
| Разбор контроллера (было 113 полей / 4 мьютекса) | **Актуален, но меньше по полям:** 52 поля и 13 мьютексов. Резать группами — №24; полный разбор не нужен. |
| Уход от колбэков к событиям | **Частично сделано.** `ConfigBuilt` и `StateChanged` теперь имеют подписчиков (`ui/core_dashboard_tab.go:180,228`, `ui/app.go:259`, `ui/configurator/configurator.go:947`), появился `MachineAutoDeploy`. Колбэки `UpdateCoreStatusFunc`/`UpdateConfigStatusFunc` живы — 66 упоминаний. Дефектов из-за двойной доставки не найдено, срочности нет. |
| JSONBuilder | **Не актуален.** Построчного эмиттера протоколов больше нет, типа `JSONBuilder` в коде нет. |
| Разрез `UpdateConfigFromSubscriptions` | **Актуален** — №1 и №2 это он и есть. |
| Проверка слоёв в CI | **Не сделана** — предложена в №22. |
| Объединение transport/TLS | Закрыто движком `linkmap`. |

`docs/ARCHITECTURE.md` в этих местах врёт: §3 (V5), §4.1–4.2 и §10.2 говорят, что у `ConfigBuilt`/`StateChanged` нет подписчиков, видов событий ровно три, а JSONBuilder существует; §6.3 называет writer'ом `atomicWriteConfig`. Поправить вместе с работой A.

Правило «в движке нет имён схем» в `core/config/linkmap` соблюдено (есть сторож `TestNoSchemeNamesInEngine`); нарушений не найдено.

---

## Как сгруппировать в работы, чтобы исполнители не сталкивались

- **A. Состояние и подписки:** №1, 2, 5, 6, 11. Файлы: `config_service.go`, `config_service_subscriptions.go`, `auto_update.go`, `machine_auto_deploy.go`, `state_service.go`, `debugapi/state_endpoints.go`, `elevation.go`, `tailscale_exit_save.go`. Одному исполнителю; порядок 1 → 5 → 11 → 6 → 2.
- **B. Старт, стоп, сборка:** №3, 4, 8, 9, затем 16. Файлы: `process_service.go`, `backend_legacy.go`, `controller.go`, `rebuild.go`, `rebuild_corereject.go`, `core_version.go`, `core_capabilities.go`, `core_chain_capability.go`. Нужна живая проверка владельцем. Точка соприкосновения с A — `rebuild_corereject.go` (запись состояния): B раньше A.2.
- **C. Адресация узлов:** №10, 15, 19. Файлы: `core/state` (новый файл), `openconnect_certfix.go`, `stateedit/*`, `ui/configurator/business/node_move.go`. После B (общий `rebuild_corereject.go`).
- **D. Сборщик конфига:** №12, 20, 22, 23. Файлы: `core/build/*`, `config_service_context.go`, `rebuild_snapshot.go`, `varsubst.go`, `ui/configurator/business/create_config.go`. №12 шаг 1 — первым.
- **E. Загрузки и машины:** №7, 13, 14, потом 18. Файлы: `core/services/*`, `core_downloader.go`, `backend_daemon*.go`.
- **F. Настройки:** №17 — отдельно, много мест в `ui/`; согласовать с зоной `ui/`.
- **G. Механика в конце:** №21, 24, 25 — когда A–E влиты.

A и B — первыми, но №2 из A — после B. Параллельно можно E; пересечение с A одно — №6 трогает запись машины в `lxd_remote_registry.go`, её делать после №7. D — параллельно, кроме №12 шаг 1: он меняет вызовы отчёта в `rebuild.go`, поэтому после B.
