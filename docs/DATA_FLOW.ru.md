# Потоки данных

**🌐 Язык**: [English](DATA_FLOW.md) | Русский

Сводные диаграммы load / save / build / preset-toggle для Configurator'а
и единственного пути сборки. Дополняет
[WIZARD_STATE.ru.md](WIZARD_STATE.ru.md) и [TEMPLATE_REFERENCE.ru.md](TEMPLATE_REFERENCE.ru.md)
(там — спецификация секций state и template; здесь — как они вместе
двигаются по времени).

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
     │   ApplyParams(runtime.GOOS) → effective Config sections
     │   SubstituteVarsInJSONCanonWarnings(target):
     │     · resolves "@var" placeholders во всём JSON-дереве
     │     · обрабатывает "#if" construct (map-spread + array-element),
     │       runtime globals @runtime.platform / @runtime.arch
     │   ParsePresets + filter platforms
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
     │     MigrateSettingsVarsFromConfigParams (one-shot)    │
     │     restoreConfigParams + restoreDNS                  │
     │     restoreCustomRules + restorePresetRefs            │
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
UI renders (Sources / Directions / Rules / DNS / Settings tabs)
```

Ключевой момент: `SyncOutboundsWithTemplate` на Load включает
**adopt-on-first-sync** — старый state (где preset-add outbounds
жили как обычные globals) получает корректный `Ref` без юзерского
вмешательства.

**[SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md) migration** работает в `presenter.LoadState`, прямо перед sync'ом; headless-пути
зовут ту же пару (`core/rebuild_snapshot.go`, `core/config_service.go`). Legacy [SPEC 057](../SPECS/057-R-N-OUTBOUNDS_PRESET_BINDING/SPEC.md)
state хранит template-derived outbound с пустым `ref` и snapshot'нутым
body — `MigrateOutboundsToReferencedShape` переводит такие entries в
referenced shape (`ref="#TEMPLATE#"` + diff поверх template defaults в
`updates[].patch` с `ref="#USER#"`). Migration идемпотентна; entries
без template match (true direct outbounds) остаются как есть.

---

## 2. Save flow

`model.WizardModel` → `state.json` (atomic write).

```
trigger: Save button / autosave hook
     │
     ▼
presenter.CreateStateFromModel(comment, id)
     │   SyncGUIToModel                       — flush GUI widget values into model
     │   build WizardStateFile                — canonical Sources / Directions (ParserConfig stays empty)
     │   extractConfigParams                  — always empty (the values live in state.vars)
     │
     │   ReconcileRuleOrder(model)            — collapse RuleOrder vs PresetRefs/CustomRules
     │   EmitStateRulesInAxisOrder + CarryRuleMetadata — produces state.Rules (UI order, keeps id/name)
     │
     │   ExtractTemplateDNSTags(TemplateData)
     │   ReconcileDNSRuleOrder + SyncDNSByOrderToState — DNS UI list → state.DNS.servers/rules
     │
     │   state.SyncDNSOptionsWithActivePresets — ensure kind=preset DNS entries match active preset-refs
     │     (state.Rules, &state.DNS, presetMap)
     │   applyPresetEnabledOverrides          — UI toggle for kind=preset → entry.Enabled
     │
     │   build.SyncOutboundsWithTemplate      — ONCE, on the canonical view
     │     state.Directions                    (ParserConfig — проекция, только Load)
     │
     ▼
state.State.Save(path)
     │   meta.version = 10                    — Save не читает ParserConfig
     │                                          (обратного синка нет; мутации — в canonical-поля)
     │   hasReferencedOutbounds(s) ? maybeBackupSPEC058(path) : skip
     │                                          ◄── one-shot copy state.json.pre-058.bak
     │                                          (на первом save после migration)
     │   marshalDisk                          — single canonical write path
     │                                          (meta.version=10, schema={name: sources_v10, min_reader: 10})
     │   keepPreV9File                        — разовая копия файла ниже v10 (.v9.bak / .v8.bak / …)
     │
     │   atomic write: open .tmp, write+fsync, Rename .tmp → path, fsync(dir)
     ▼
disk: <DataDir>/bin/wizard_states/state.json
```

**Почему sync один?** Save сериализует только canonical-поля. `ParserConfig`
— read-only проекция, которую один раз заполняет Load (`syncLegacyFromCanonical`);
Save её не читает, поэтому достаточно sync'а `state.Directions`, и устаревшая
view не перетирает свежие `updates[]`.

Save всегда пишет canonical v10 shape. Старые файлы (v2–v9) читает `Load`
(`load_router.go` → `parseV8` / `migrateV7DocToV8` / `parseV6Legacy` /
`parseV5Legacy` / `parseLegacyAndMigrate`) и нормализует в `State`; ближайший
Save перезаписывает их в v10 layout.

---

## 3. Build flow

`state` + `template` → `bin/config.json` (sing-box-compatible).

> **Инвариант одного писателя (ADR-070-4).** `config.json` пишет одна функция:
> `AppController.RebuildConfigIfDirty`. Собранный JSON попадает в свой файл `config.json.candidate-*`,
> его проверяет ядро, и только принятый кандидат переименовывается в `config.json`
> (`coreRejectLoop`, `core/rebuild_corereject.go`).
> `Start()` пересобирает конфиг перед запуском sing-box (dirty-маркеры,
> [SPEC 068](../SPECS/068-Q-N-CODE_THREAT_MODEL/SPEC.md)); `Update()` — после успешного обновления подписок;
> без маркеров и без принудительного запуска `RebuildConfigIfDirty` ничего не делает.
> Ни `Start`, ни `Update` не пишут `config.json` сами. См. [ARCHITECTURE.ru.md §6.3 / §7](ARCHITECTURE.ru.md).

```
trigger: app start / config dirty / explicit rebuild
     │
     ▼
core.AppController.RebuildConfigIfDirty  (sole config.json writer; noop if clean & not forced)
     │   assembles BuildContext{Template, Vars, Cache, DNS, Route, Preset}
     │   via buildContextFromState
     ▼
core/build entry (BuildConfig)  — pure function over BuildContext
     │
     ├─► ResolveDNS(state, template, vars)        — pure func
     │     walk state.dns.servers[] kind switch
     │       template → resolve body из template.dns_options.servers[tag]
     │                  (каталог: эмитится, только если есть в списке; required — всегда)
     │       preset   → resolve body из template.presets[id].dns_servers[local_tag] + substitute vars
     │       user     → body уже flat в entry
     │     attach metadata: Source / Required / Locked / Active / Enabled
     │
     ├─► ResolveRouteTagged(state, template, …)   — pure func; ResolveRoute — обёртка
     │     с меньшим набором параметров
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
     │                      HasPresetUpdates / Required / PresetLabel
     │
     ├─► (headless paths only) ────────────────────────────────────
     │   MigrateOutboundsToReferencedShape + SyncOutboundsWithTemplate
     │     ensures parserCfg view синхронизирована (defensive — UI-paths
     │     уже sync'нули в CreateStateFromModel)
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
     │      │     route видит итоговое множество тегов. При ForPreview
     │      │     проход пропускается.
     │      └─ buildSection на каждый ключ:
     │            outbounds → ApplyTLSTransforms → эмиссия
     │            dns       → MergeDNSSection → MergePresetsIntoDNS
     │            route     → MergeRouteSection → MergePresetsIntoRoute
     │
     └─ 3. конкатенация секций в финальный JSON
     ▼
coreRejectLoop: config.json.candidate-* → sing-box check
     │   ядро назвало узел → выключить его в state.json, пересобрать, проверить снова
     │   принят → кандидат переименован в <DataDir>/bin/config.json
     │   отвергнут → остаётся прежний config.json, ConfigBuilt{OK: false},
     │              вызывающий получает ConfigRejectedError
```

Гейты под версию ядра, стек TUN, быстрый отказ, режимы автогрупп, циклы пресетов
по узлам и DNS-зеркала правил описаны в
[ARCHITECTURE.md](ARCHITECTURE.md), §7 (английская версия).

**Resolver pattern** — `ResolveDNS` / `ResolveRoute` (+ `MergeOutboundUpdates`
для outbounds) — pure funcs без I/O. UI render и build emit consume один и
тот же resolved view → нет divergence между preview и финальным config.

**Headless vs UI paths.** В UI-сессии `CreateStateFromModel` уже sync'нул
state перед Save, и build читает только. В headless path'ах
(`buildSnapshotFromState`, `UpdateConfigFromSubscriptions`, `ParseAndPreview`) —
state читается с диска, sync вызывается defensively, потом
`MergeOutboundUpdatesInPlace` для generator'а.

---

## 4. Preset toggle flow

User clicks checkbox на preset row в Rules tab → eager state mutation +
UI refresh без полного re-render.

```
UI: Rules tab — checkbox toggle на preset row
     │   handler в rules_unified_rows.go (one-liner после рефактора)
     ▼
mutate model:
     state.Rules = update Enabled flag
     PresetRefs[i].Enabled = new value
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
     ├─► build.SyncOutboundsWithTemplate — по model.GlobalOutbounds,
     │     затем model.BumpRevision: производные виды пересчитываются по ревизии
     │
     ├─► refresh Directions tab UI
     │     collectRowsForUI читает state directly
     │     preset rows показываются с 🔒 + preset label
     │     globals с обновлённой filters показывают «⚠ modified by N preset(s)»
     │
     └─► RefreshOutboundOptions
           rebuild per-rule outbound dropdown'ы в Rules tab
           (новые preset-add tag'и появляются; disabled — исчезают)

  ▲
  │
  MarkAsChanged → Save кнопка enable
```

Eager sync (а не lazy на Save) — потому что юзеру нужно сразу видеть
эффект: добавился DNS-сервер в список, появился новый outbound, выпадайки
правил обновились. Без eager sync DNS tab и Directions tab показывали бы
устаревшее состояние до Save.

---

## 5. Edit dialog flow ([SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md))

Outbound Edit dialog с [SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md) учитывает три класса entries (direct /
referenced template / referenced preset) и хранит USER edit как
field-level diff поверх merged base.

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
     │   case direct (ref=""):
     │     body перезаписывается напрямую (нет diff, нет USER patch)
     │
     ▼
MarkAsChanged → Save кнопка enable
```

`syncFormToRaw` / `syncRawToForm` критичны для two-tab UX: state хранит
thin shape, но юзер в Settings tab видит merged view. Re-merge на
переключение гарантирует, что form всегда показывает то, что попадёт в
emit, а не stale snapshot.

---

## 6. Cross-references

| Аспект | Документ |
|--------|----------|
| Что лежит в state.json, какие kind'ы, схема v10 | [WIZARD_STATE.md](WIZARD_STATE.md) |
| Что лежит в wizard_template.json, presets / vars / required | [TEMPLATE_REFERENCE.md](TEMPLATE_REFERENCE.md) |
| Справочник по синтаксису — preset / template var | [WIZARD_TEMPLATE.md](WIZARD_TEMPLATE.md) |
| Общая архитектура приложения (слои, события, ADR) | [ARCHITECTURE.md](ARCHITECTURE.md) |
| Per-package / per-file инвентарь (по слоям L0–L7) | [ARCHITECTURE_PACKAGES.md](ARCHITECTURE_PACKAGES.md) |
| Release notes v0.9.6 (терминология preset binding) | [release_notes/0-9-6.md](release_notes/0-9-6.md) |
