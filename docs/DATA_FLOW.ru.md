# Потоки данных

**🌐 Язык**: [English](DATA_FLOW.md) | Русский

Сводные схемы Конфигуратора: загрузка, сохранение, сборка, переключение пресета.
Дополняет
[WIZARD_STATE.ru.md](WIZARD_STATE.ru.md) и [TEMPLATE_REFERENCE.ru.md](TEMPLATE_REFERENCE.ru.md)
(там — разделы состояния и шаблона; здесь — как они работают вместе по времени).

---

## 1. Load flow

`state.json` + `wizard_template.json` → `model.WizardModel` (in-memory) → UI.

```
launcher start
     │
     ▼
AppController.StartTemplateRefresh → RefreshTemplateIfStale   (в фоне)
     │   compare Settings.LastTemplateLauncherVersion vs constants.AppVersion
     │   старее → скачать запиненный шаблон и атомарно заменить файл в DataDir;
     │           при неудаче остаётся установленный
     │           (dev AppVersion — пропуск; шаблон, поставленный ровно под эту
     │           версию, остаётся без скачивания)
     │   сборка его ждёт: awaitTemplateRefresh
     ▼
core/template.LoadTemplateData(paths.Layout)
     │   ResolveTemplate: DataDir/bin или AppDir/bin (TEMPLATE_REFERENCE.ru.md §8)
     │   read JSON
     │   ValidateWizardTemplate (включая #if construct и outer @-only)
     │   ApplyTemplateWithVars(runtime.GOOS) → effective Config sections
     │   SubstituteVarsInJSONCanonWarnings(target):
     │     · resolves "@var" placeholders во всём JSON-дереве
     │     · обрабатывает "#if" construct (map-spread + array-element),
     │       runtime globals @runtime.platform / @runtime.arch
     │   LoadPresets + filterPresetsByPlatform
     ▼
model.TemplateData (неизменен; каждая сборка и каждое окно Конфигуратора читают файл заново)
     │
     ▼─── path A: state.json exists ─────────────────────────┐
     │                                                       │
     │   core/state.Load(path)                               │
     │     probe meta.version                                │
     │     parseV8 / migrateV7DocToV8 → parseV8              │
     │     parseV6Legacy / parseV5Legacy /                   │
     │       parseLegacyAndMigrate                           │
     │     legacyDevDNSToOptions (if dev-shape `dns.{...}`)  │
     │   → State {Sources, Directions, Rules, DNS, Vars}     │
     │                                                       │
     │   presenter.LoadState(stateFile)                      │
     │     restoreParserConfig (Sources, GlobalOutbounds)    │
     │     SourcesBase = источники, как в файле              │  ◄── для Save, §2
     │     MigrateSettingsVarsFromConfigParams (one-shot)    │
     │     restoreConfigParams + restoreDNS                  │
     │     restoreCustomRules + restorePresetRefs            │
     │       цели правил остаются как в файле; правило на    │
     │       узел подписки или пропавшую цель снимает        │
     │       сборка, Final его называет                      │
     │       route.final тоже остаётся, и на выключенном     │
     │       Направлении; такую цель сборка переводит на     │
     │       обязательное Направление шаблона (proxy-out),   │
     │       reject, drop и block — на block-out, direct —   │
     │       на direct-out; Final её называет; негодна и     │
     │       замена — сборка останавливается                 │
     │     build.MigrateOutboundsToReferencedShape           │  ◄── one-shot
     │       (&model.GlobalOutbounds, Rules, template)       │      empty Ref + tag in template
     │     build.SyncOutboundsWithTemplate                   │  ◄── adopt-on-first-sync
     │       (Rules, &model.GlobalOutbounds, presets, tags)  │      legacy → preset-bound
     │     model.BumpRevision                                │
     │                                                       │
     │   model.WizardModel populated                         │
     │                                                       │
     ▼─── path B: state.json missing (fresh install) ───────┤
     │                                                       │
     │   business.LoadConfigFromFile                         │
     │     template.parser_config only                       │
     │   initializeWizardContent                             │
     │     InitializeTemplateState                           │
     │     ApplyWizardDNSTemplate (if DNS empty)             │
     │                                                       │
     ▼───────────────────────────────────────────────────────┘
     │
     ▼
SyncModelToGUI + RefreshOutboundOptions
     │
     ▼
UI renders (Sources / Directions / Rules / DNS / Settings / Final tabs)
```

Дальше модель читают и правят только в UI-потоке; фоновая работа берёт её снимок
([ARCHITECTURE.ru.md](ARCHITECTURE.ru.md), §6.2). Если, пока окно открыто, это же
состояние записали мимо него, окно спрашивает «Reload settings / Keep mine».

Ключевой момент: `SyncOutboundsWithTemplate` при загрузке выполняет
**adopt-on-first-sync** — старое состояние, где outbound'ы пресетов жили как обычные
глобальные, получает верный `Ref` без участия пользователя. То же происходит, когда
пресет включают, а его группа живёт собственным Направлением. Отличия от тела пресета
остаются поверх USER-патчем (`bindDirectionToBase`, общее правило с миграцией).

**Миграция [SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md)** работает в `presenter.LoadState`, прямо перед sync;
пути без окна зовут ту же пару. Состояние [SPEC 057](../SPECS/057-R-C-OUTBOUNDS_PRESET_BINDING/SPEC.md) хранит outbound шаблона с
пустым `ref` и снимком тела — `MigrateOutboundsToReferencedShape` переводит такие
записи в форму со ссылкой (`ref="#TEMPLATE#"` и разница с умолчаниями шаблона в
`updates[].patch` с `ref="#USER#"`). Миграция идемпотентна; записи без пары в шаблоне
(настоящие собственные outbound'ы) остаются как есть.

---

## 2. Save flow

`model.WizardModel` → `state.json`. Состояние собирается и возвращается в модель в
UI-потоке; в фоне идёт только запись.

```
Кнопка Save                                   (UI-поток)
     │   SyncGUIToModel, проверка DNS и источников
     ▼
presenter.prepareSave
     │   CreateStateFromModel:
     │     канонические Sources / Directions     ParserConfig остаётся пустым
     │     ReconcileRuleOrder + EmitStateRulesInAxisOrder → state.Rules
     │     ReconcileDNSRuleOrder + SyncDNSByOrderToState  → state.DNS
     │     state.SyncDNSOptionsWithActivePresets          DNS-записи пресетов
     │     build.SyncOutboundsWithTemplate                outbound'ы пресетов, один раз
     │     state.ApplyRecordVars                          переменные записей без умолчаний
     │   + SourcesBase: источники, какими их прочитало окно
     ▼
pendingSave.write                             (в фоне)
     │   state.SaveOver(path, state, base) — под блокировкой файла:
     │     прочитать файл, какой он сейчас
     │     свежие узлы, статусы, вердикты ядра → из файла
     │     правки пользователя                 → из окна
     │     base == nil → окно пишется как есть
     │     marshalDisk (meta.version = 10)
     │     разовые копии: state.json.pre-058.bak, <state>.vN.bak
     │     временный файл → fsync → rename
     ▼
presenter.finishSave                          (UI-поток)
     │   модель получает записанное; новые узлы → разбор заново
     │   правка, сделанная во время записи, остаётся; окно не сохранено
     ▼
этот компьютер                         машина
     │  отметки «устарел», StateChanged     │  модель, как записано: узлы из файла
     │  RebuildConfigIfDirty                │  недостающие наборы, сборка, проверка ядром
     ▼                                      ▼
bin/config.json (§3)                   config.json машины, ждёт Deploy
```

Save As пишет именованное состояние и `config.json` не трогает. Как ведут себя
остальные писатели состояния и в каком порядке берутся блокировки —
[ARCHITECTURE.ru.md](ARCHITECTURE.ru.md), §5.3.

**Почему sync один?** Сохраняются только канонические поля. `ParserConfig` —
проекция, которую один раз заполняет Load; Save её не читает, поэтому устаревшая
копия не затирает свежие `updates[]`.

Старые файлы (v2–v9) читает `Load`, ближайший Save делает их v10.

---

## 3. Build flow

`state` + `template` → `bin/config.json`.

> У локального `config.json` один писатель — `AppController.RebuildConfigIfDirty`.
> Почему сборки идут по одной, как проверяется кандидат и что происходит, когда ядро
> отвергает узел, — [ARCHITECTURE.ru.md](ARCHITECTURE.ru.md), §6.3.

```
повод: Save / Update / Start / Rebuild
     │
     ▼
AppController.RebuildConfigIfDirty    (не из UI-потока; без отметок и без принуждения — ничего,
     │                                 если config.json на месте, шаблон не скачан только что
     │                                 и узлы не пришлось загружать)
     │   awaitTemplateRefresh; rebuildGate.enter — сборки идут по одной
     │   state.Load, шаблон
     │   buildSnapshotFromState — outbound'ы из nodes[], без сети
     │     ни у одной включённой подписки нет узлов → сначала Update
     │   ensureMissingRuleSets — докачать недостающие наборы, не дольше 20 с
     │   StartBuildReportFromNodes — новая попытка отчёта с потерями узлов
     │   stateBuildInputs → build.Inputs; BuildConfigReported → build.Build
     │   Inputs.Context → BuildContext{Template, Vars, Cache, DNS, Route, Preset}
     ▼
Резолверы  — чистые функции над состоянием и шаблоном
     │
     ├─► ResolveDNS(state, template, vars)        — pure func
     │     walk state.dns.servers[] kind switch
     │       template → resolve body из template.dns_options.servers[tag]
     │                  (каталог: эмитится, только если есть в списке; required — всегда)
     │       preset   → resolve body из template.presets[id].dns_servers[local_tag] + substitute vars
     │       user     → body уже flat в entry
     │     attach metadata: Source / Required / Locked / Active / Enabled
     │
     ├─► ResolveRouteTagged(state, template, …)   — pure func
     │     walk state.rules[] kind switch
     │       preset → resolve через template.presets[id].rules (expand + tag prefix)
     │       inline, srs → emitUserRule (rule_tree_emit.go): body — дерево
     │                условий; каждый `refs` внутри него становится тегами
     │                `rule_set`, по одному набору на файл; + outbound
     │
     ├─► MergeOutboundUpdates(ob, template)       — pure func
     │     per-entry resolver (UI preview / dialog Edit); build runtime
     │     зовёт MergeOutboundUpdatesInPlace ниже на весь parserCfg
     │     для каждой outbound entry: lookup base by Ref (resolveBaseBody)
     │       ref=""           → direct entry, body inline в state
     │       ref="#TEMPLATE#" → template.parser_config.outbounds[tag]
     │       ref=<preset_id>  → template.presets[id].outbounds (mode=add)
     │     applyUpdatesToBase(base, Updates[]) → merged body
     │       preset patches в rule order, USER patch (ref="#USER#") последним
     │     attach metadata: IsDirect / IsTemplate / IsPreset / HasUserPatch /
     │                      Required / PresetLabel
     │
     ├─► PrepareOutboundsForGenerator ─────────────────────────────
     │   MigrateOutboundsToReferencedShape + SyncOutboundsWithTemplate
     │     приводит parserCfg к шаблону и включённым пресетам
     │   MergeOutboundUpdatesInPlace(parserCfg, template)
     │     для referenced entries резолвит template body,
     │     для direct берёт inline; затем apply Updates[] стек в order
     │     (preset patches → USER patch). Generator не знает ни Ref, ни Updates.
     │
     ▼
GenerateOutboundsFromParserConfig
     │     consume merged parserCfg.Outbounds[]
     │     проход 0: двойники Направлений — `auto` разворачивается в
     │             `<tag>-auto` (core/config/direction_twins.go);
     │             пустое Направление получает запас [block, direct]
     │     EmitSources (core/config/final_node_tags.go) раздаёт финальные теги
     │             одним проходом: свёртки занимают имена первыми, затем узлы
     │             по порядку источников, тёзка получает «Имя #2»; тем же
     │             кодом имена узнаёт Конфигуратор
     │     `@имя` в опциях групп → значения Settings, когда все группы уже
     │             развёрнуты (DirectionBuildOptions.Vars); негодное значение
     │             заменяется умолчанием шаблона и попадает в отчёт
     │     resolve filters / addOutbounds / preferredDefault
     │     append per-source proxies (from materialized nodes[])
     │     источники-цепочки материализуются в ОДИН узел `type: chain`
     │             каждый (core/config/chain_nodes.go); цепочка,
     │             не прошедшая ChainEmitError, не становится узлом вовсе —
     │             ядро отвергает весь конфиг из-за одной битой цепочки
     ▼
BuildConfig (core/build/build.go) — три шага, чистая функция над BuildContext
     │
     ├─ 1. effectiveConfig(template, vars, target)
     │      GetEffectiveConfigFor; при неудаче — fallback на прекеш
     │      td.Config/td.ConfigOrder плюс warning в Result.Validation;
     │      затем gateConfigForTargetCore снимает ключи, которых не знает ядро цели
     │
     ├─ 2. buildOrderedSections(ctx, cfg, order)
     │      ├─ sanitizeOutboundGraph(ctx.Cache, finalOutboundTags)
     │      │     ОДИН проход по всем видам рёбер (участник группы /
     │      │     detour / позиция цепочки) ДО обхода секций: `endpoints`
     │      │     идёт в шаблоне раньше `outbounds`, и чистка внутри одной
     │      │     секции не увидела бы ссылку из другой. Висячие ссылки,
     │      │     кольца через рёбра разных видов, опустевшие группы и
     │      │     инварианты цепочек деградируют ОДИН элемент с warning,
     │      │     вместо того чтобы отдать ядру конфиг, который оно
     │      │     отвергнет целиком. finalOutboundTags мутируется — секция
     │      │     route видит итоговое множество тегов.
     │      └─ buildSection на каждый ключ:
     │            outbounds → ApplyTLSTransforms → эмиссия
     │            dns       → MergeDNSSection → MergePresetsIntoDNS
     │            route     → MergeRouteSection → mergePresetsIntoRouteNamed
     │                        → healRouteFinal → снятие правил без цели;
     │                        негодны и цель, и замена — RouteFinalUnavailableError,
     │                        config.json остаётся прежним
     │
     └─ 3. конкатенация секций в финальный JSON
     ▼
coreRejectLoop: config.json.candidate-* → sing-box check
     │   ядро назвало узел → выключить его, пересобрать, проверить снова;
     │     выключенные узлы записываются в текущий state.json по адресу
     │   принят → кандидат переименован в <DataDir>/bin/config.json,
     │              ClearConfigStaleSince, ConfigBuilt{OK: true}
     │   отвергнут → остаётся прежний config.json, ConfigBuilt{OK: false},
     │              вызывающий получает ConfigRejectedError
```

Конфигуратор собирает теми же функциями («Итог», конфиг машины), но по снимку своей
модели: `SnapshotForBuild` → разбор → `modelBuildInputs` → `BuildConfigReported`.
Конфиг и отчёт двух источников сравнивает `TestBothBuildPathsAgree`. Отчёт последней
сборки у этого компьютера и у каждой машины свой (`StartBuildReportFor`,
`BuildReportFor`).

**Входы сборки** (`build.Inputs`) — что заполняют два источника:

| Вход | Файл состояния (`stateBuildInputs`) | Модель окна (`modelBuildInputs`) |
|---|---|---|
| Цель | `meta` состояния | цель окна, у машины — с её папками |
| Значения Settings | `vars` состояния | `SettingsVars` со скалярами вкладки DNS |
| Узлы | эмиссия из `nodes[]`, без комментариев | последний разбор модели, имена узлов остаются комментариями |
| Правила, DNS-записи | состояние, приведённое в памяти к нормам записей | модель, переведённая так же, как при Save |
| Default direction, резолвер по умолчанию | приходят переменными | выбор, сделанный в окне |
| Папка наборов правил для ядра | нет: своя у лаунчера | `ResourceDir` машины |

Всё, что из них выводится, — пресеты под ОС цели, недостающие секреты, объявления
переменных, DNS-библиотека шаблона, скачанные наборы, выключенные Направления —
считается один раз, в `Inputs.Context`.

**Резолверы** — `ResolveDNS`, `ResolveRouteTagged` и `MergeOutboundUpdates` — чистые
функции без I/O. UI и сборка берут одно разрешённое представление, поэтому
предпросмотр не расходится с конфигом.

**Направления для генератора.** `buildSnapshotFromState`,
`UpdateConfigFromSubscriptions` и разбор в Конфигураторе готовят их одной
`build.PrepareOutboundsForGenerator`, на одноразовой копии: стек правок в ней
теряется, поэтому в состояние и модель результат не возвращается. Пустой список
заполняется из шаблона.

### 3.1 DNS-серверы шаблона ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md))

`dns_options.servers` шаблона — **каталог**, а не список.

- **Посев.** `state.SeedDNSTemplateCatalog` работает везде, где состояние встречается
  с шаблоном. Тег, которого `state.DNS.TemplateCatalog` ещё не видел, получает запись
  `{kind: template, tag, enabled}`; `required`-сервер получает запись обратно всякий
  раз, когда её нет.
- **Удаление.** Дальше тег каталога без записи значит «удалён пользователем»: сборка
  его пропускает, Конфигуратор строку не восстанавливает.
- **Кто держит сервер.** `state.DNSServerHolders` отвечает, кому он нужен: final,
  резолвер по умолчанию, DNS-правило, `rules[].dns`, группа, `domain_resolver`,
  включённый пресет, `required`. По нему вкладка DNS запрещает удаление, а импорт
  бэкапа решает, что снять. `state.DNSServerDisableHolders` — тот же перечень без
  групп: участника группы можно выключить, сборка уберёт его из состава, а опустевшую
  группу не выпустит.
- **Бэкап.** Файл несёт `dns.template_catalog`. Импорт снимает шаблонную запись, чей
  тег есть в каталоге файла, но не в его списке, если её никто не держит; сбрасывает
  висячие `final` и резолвер по умолчанию; выключает ввезённую группу без участников.
  Файл без каталога только сливается.

### 3.2 Пресеты с циклом по узлам ([SPEC 166](../SPECS/166-F-C-TEMPLATE_NODE_LOOPS/SPEC.md))

Пресет с `for_each_node` или `for_each_node_do` разворачивает
`build.ExpandPresetForNodes` по узлам, оставшимся после санитайзера графа
(`CollectPresetNodes`). Узлы отбирает `#filter`. `for_each_node` повторяет тело на
каждый узел; `for_each_node_do` собирает значения в собственные `text_list`-переменные
пресета и разворачивает тело один раз, поэтому правило с пустым списком выпадает.
Конфигуратор зовёт те же функции на узлах последней эмиссии. Старый ключ `for_each` —
ошибка загрузки: пресет пропускается.

### 3.3 Поля записи, которые видят пресеты

`skip_tailscale_presets`, `allow_local`, `allow_lan`, `allow_gateway`, `own_routes` своего
сервера едут одной структурой `configtypes.NodeRecordFlags`: запись состояния →
`CanonicalNode` → `ParsedNode` → результат генерации → `template.PresetNode.Record` →
`@node.<поле>` в шаблоне. У узлов подписки эти поля пустые.

- `tunnel-ingress` читает `allow_*` и отклоняет входящие соединения из туннелей
  ([SPEC 170](../SPECS/170-F-C-TUNNEL_INGRESS/SPEC.md)).
- `tunnel-routes` отдаёт узлу с `own_routes` сети и DNS, которые объявил его сервер
  ([SPEC 180](../SPECS/180-F-C-TUNNEL_ROUTES/SPEC.md)).

### 3.4 Язык шаблона и его предупреждения ([SPEC 143](../SPECS/143-F-C-TEMPLATE_CANON_WALKER/SPEC.md))

Любая подстановка идёт через `template.SubstituteVarsInJSONCanonWarnings`: основной
конфиг, `on_change.set`, тела пресетов, DNS-серверы шаблона. Правила — в
`contract/docs/TEMPLATE_LANG.md`. Числом значение становится только по объявленному
`type: int`.

После подстановки фрагмент, потерявший смысл, выбрасывается с кодом
`template_fragment_dropped`: правило маршрута без `outbound` и `action`, DNS-правило
без `server` и `action`, `rule_set` без источника, DNS-сервер без адреса, правило без
условий.

Предупреждения обходчика попадают в отчёт сборки как `template_degraded` и стоят
первыми: сломанная настройка объясняет всё, что ниже. Save они не блокируют.
Предупреждения `on_change.set` и подстановки в `parser_config` идут только в журнал.

### 3.5 Конфиг под ядро цели

Конфиг собирается под то ядро, которое его исполнит: для этого компьютера —
установленное, для машины — версия из её паспорта (`build.CoreVersionForTarget`). Те
же гейты срабатывают ещё раз перед отправкой демону (`config.GateConfigJSONForCore`),
версия при этом спрашивается заново. Если версия неизвестна, не снимается ничего,
кроме случаев, названных ниже.

| Что | Правило |
|---|---|
| ключи вне тел узлов | `nodeflow.GateConfigForCore` снимает ключи новее ядра, по `contract/registry/core_config.json` |
| ключи внутри тел узлов | `nodeflow.GateForCore`, по `min_core` и `platform` реестра; узел, который ядро не исполнит вовсе, выбрасывается (`NodeCoreRefusal`) |
| стек TUN ([SPEC 215](../SPECS/215-F-N-TUN_STACK_GO/SPEC.md)) | для ядра 1.15 и новее `gvisor`, `mixed` и пустое значение пишутся как `go`; ядро 1.14 `go` не получает никогда. В состоянии остаётся `gvisor`: его понимают оба |
| быстрый отказ | `lx.fast_fail` и `tcp_lookahead` правила `sniff` пишутся и снимаются только парой, для ядер lx не старше `nodeflow.FastFailMinCore`; при неизвестной версии нет ни того, ни другого |
| правила | у `reject` и `route-options` снимаются чужие ключи; сниффер Tailscale получает имя, которое знает ядро; из `fragment` + `record_fragment` ядру, которое отвергает пару, уходит только `record_fragment` |
| WARP MASQUE ([SPEC 217](../SPECS/217-F-N-WARP_MASQUE_CLIENT/SPEC.md)) | в состоянии — outbound `masque`; ядру с `1.15.0-lx.1-rc.6` последний шаг над узлами пишет его в `endpoints[]` как `masque-client` (`nodeflow.PromoteNodes`, таблица `successor` реестра). Настройка без замены снимается со строкой в логе, узел остаётся; узел, который таблицей не выразить, выбрасывается (`masque_core_unsupported`): старого типа это ядро не знает. Перед отправкой ядру старше или неизвестной версии та же таблица читается обратно (`nodeflow.DemoteNodes`) |
| режимы `urltest` ([SPEC 195](../SPECS/195-F-C-URLTEST_MODES_CORE_LX40/SPEC.md)) | в состоянии — `fastest`, `balancer`, `hold`, `failover`; `hold` пишется как `fastest` + `tolerance: false`; старое ядро получает свои имена (`nodeflow.DowngradeGroupModesRaw`); при неизвестной версии только `balancer` становится `round_robin` — это имя знают оба ядра |

Сохранённое правило и сохранённая настройка не меняются. `config_core_version` в
`settings.json` — ядро, под которое собран `config.json`: другое ядро при старте
означает пересборку. После Deploy собранный конфиг машины заменяется отправленным,
чтобы контрольные суммы сошлись.

**Корневые секции без своего сборщика** (`log`, `certificate`, `experimental`, блок
форка `lx`) идут из шаблона как есть, после подстановки; опустевшая секция не
пишется. Это единственный канал для `lx.masque.*` и `lx.wg.*`. Ключи сна WireGuard
не пишутся никогда: десктопные ядра собраны без них и отвергают их на старте
([SPEC 138](../SPECS/138-F-C-LX_WG_IDLE_KEYS/SPEC.md)).

### 3.6 Большие подписки ([SPEC 197](../SPECS/197-F-C-PERF_LARGE_SUBSCRIPTIONS/SPEC.md))

Сборку на тысячах узлов держат дешёвой три кэша в памяти процесса; на результат они
не влияют:

- тело узла, которое проверка по реестру нашла чистым, второй раз не проверяется
  (`core/config/clean_verdict_cache.go`); запоминается только исход «чисто»;
- регулярные выражения фильтров компилируются один раз;
- поля узла для `@node` вычисляются один раз за сборку (`template.MemoizeNodeScopes`).

Список серверов читает список прокси без копирования (`APIService.ProxiesViewIn`):
этот список только заменяют целиком, на месте его не правят.

### 3.7 Ссылки lxbox:// ([SPEC 220](../SPECS/220-F-N-RULE_LINKS/SPEC.md))

`core/backup/rules_link.go` читает и пишет файл правил и ссылку `lxbox://rules/`.
`PlanRulesImport` решает, что войдёт, тем же путём записи, что импорт бэкапа;
`core.FetchRulesFile` скачивает форму `https://` (5 МБ, 30 секунд). Вкладка Rules
показывает план и только потом добавляет правила в модель.

`core/lxboxlink` делит любую ссылку `lxbox://` на действие и данные и читает `sub`
(адрес подписки и имя) и `node` (текст для разбора источников); норма —
`contract/docs/BACKUP.md` §13. Нажатая ссылка приходит в процесс событием Apple
Event (macOS) или флагом `-link` нового процесса, который отдаёт текст запущенному
лаунчеру (`internal/linkscheme`) и выходит. `core.LinkInbox` держит её, пока окно
не готово; `ui/configurator.OpenLink` открывает или поднимает локальный
Конфигуратор, не трогая несохранённые правки. Дальше к `AppendNamedSources`, пути
кнопки Add, ведёт только окно подтверждения (`source_link_dialog.go`); ссылка,
вставленная в поле Add, идёт через него же.

---

## 4. Preset toggle flow

Пользователь снимает или ставит галку пресета на вкладке Rules: модель меняется сразу,
окно обновляется без полной перерисовки.

```
UI: Rules tab — checkbox toggle на preset row
     │   обработчик в rules_unified_rows.go
     ▼
правка модели:
     PresetRefs[i].Enabled = новое значение
     │
     ▼
presenter.RefreshAfterPresetToggle()
     │
     ├─► RefreshDNSListAndSelects
     │     re-render DNS tab list (если открыт): показываются DNS-серверы и
     │     правила включённых пресетов; сами записи создаёт и удаляет Save
     │     (state.SyncDNSOptionsWithActivePresets)
     │     refresh DNS dropdown'ы (Final / DefaultDomainResolver / per-rule server)
     │
     ├─► business.SyncPresetDirections — по model.GlobalOutbounds,
     │     затем model.BumpRevision и InvalidateNodePool: группа пресета занимает
     │     имя раньше узлов, поэтому номера «#2» и список Sources пересчитываются
     │
     ├─► refresh Directions tab UI
     │     collectRowsForUI читает state directly
     │     preset rows показываются с 🔒 + preset label
     │     записи по ссылке с правкой пользователя показывают ✏
     │
     └─► RefreshOutboundOptions
           rebuild per-rule outbound dropdown'ы в Rules tab
           (новые preset-add tag'и появляются; disabled — исчезают)

  ▲
  │
  MarkAsChanged → Save кнопка enable
```

Sync идёт сразу, а не при Save, потому что результат должен быть виден тут же: в списке
появился DNS-сервер, появился новый outbound, обновились выпадающие списки правил. Без
этого вкладки DNS и Directions до Save показывали бы прежнее.

---

## 5. Edit dialog flow ([SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md))

Окно правки outbound'а различает три вида записей (собственная / со ссылкой на шаблон /
со ссылкой на пресет) и хранит правку пользователя как разницу полей с собранной
основой.

```
Open Edit dialog (Directions tab → Edit button)
     │
     ▼
ResolveMergedOutbound(state, template, tag)
     │   case ref="":          merged_base = body inline в state
     │   case ref="#TEMPLATE#": merged_base = template.parser_config.outbounds[tag]
     │                                       + apply все active preset patches
     │   case ref=<preset_id>: merged_base = template.presets[id].outbounds(tag)
     │                                       + apply все active preset patches
     │   displayBody = merged_base + apply existing USER patch (если есть)
     ▼
populate form fields из displayBody
     │
     │   юзер правит filters / options / addOutbounds / ...
     │
     ▼
[Settings tab ↔ JSON tab переключение]
     │   syncFormToRaw(): показывает save-shape (thin для referenced —
     │     только diff-ные поля; full body для direct)
     │   syncRawToForm(): берёт raw JSON, re-merge с template body для
     │     referenced entries → form populate показывает merged view
     │
     ▼
Save → applyEditedConfig
     │   form_value = собранный body из формы
     │   case referenced (ref != ""):
     │     USER_patch = field_diff(form_value, merged_base)
     │     if diff пуст → drop existing USER patch (no-op Save)
     │     else replace USER patch в updates[] (всегда один, всегда последний)
     │     удалённый ключ options пишется как null; переименованная запись
     │     становится собственной
     │   case direct (ref=""):
     │     body перезаписывается напрямую; у группы пресета, ставшей собственной,
     │     удалённые ключи options и полная очистка остаются отметкой #USER#
     │     в updates[]
     │
     ▼
MarkAsChanged → Save кнопка enable
```

`syncFormToRaw` и `syncRawToForm` нужны двум вкладкам окна: состояние хранит тонкую
форму, а вкладка Settings показывает собранную. Повторная сборка при каждом
переключении гарантирует, что форма показывает то, что уйдёт в конфиг.

---

## 6. Cross-references

| Что | Документ |
|--------|----------|
| Что лежит в state.json, какие виды записей, схема v10 | [WIZARD_STATE.ru.md](WIZARD_STATE.ru.md) |
| Что лежит в wizard_template.json, пресеты / переменные / required | [TEMPLATE_REFERENCE.ru.md](TEMPLATE_REFERENCE.ru.md) |
| Справочник по синтаксису пресетов и переменных шаблона | [WIZARD_TEMPLATE.ru.md](WIZARD_TEMPLATE.ru.md) |
| Архитектура приложения (слои, события, ADR) | [ARCHITECTURE.ru.md](ARCHITECTURE.ru.md) |
| Инвентарь пакетов (по слоям L0–L7) | [ARCHITECTURE_PACKAGES.ru.md](ARCHITECTURE_PACKAGES.ru.md) |
| Заметки к v0.9.6 (термины привязки пресетов) | [release_notes/0-9-6.md](release_notes/0-9-6.md) |
