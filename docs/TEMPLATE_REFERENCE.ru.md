# Template reference (wizard_template.json)

**🌐 Язык**: [English](TEMPLATE_REFERENCE.md) | Русский

Архитектурная сводка: что лежит в `bin/wizard_template.json`, где это потом
всплывает в runtime / state / UI. Справочник по синтаксису template'ов —
[WIZARD_TEMPLATE.md](WIZARD_TEMPLATE.md). Этот файл — reference
для разработчиков лаунчера и для понимания связи template ↔ state.

---

## 1. Файл

- **`bin/wizard_template.json`** — единственный template для всех ОС.
  Платформозависимые куски через секцию `params` + `if`/`if_or` поверх vars.
- **Pinned ref:** `internal/constants.RequiredTemplateRef` хранит SHA коммита
  в репозитории, под который собран launcher. CI ldflags инжектит реальный
  hash на релизе; в dev-сборке используется source-default (последний known-good
  merge commit).
- **Lifecycle на upgrade:** `core/template_migration.go::RefreshTemplateIfStale`
  сравнивает `Settings.LastTemplateLauncherVersion` (пишет
  `MarkTemplateInstalled` после успешного скачивания) с
  `constants.AppVersion`. При несовпадении в фоне скачивает pinned-шаблон и
  атомарно ставит его на место — старый `bin/wizard_template.json` лежит, пока
  новый не скачан и не разобран; при неудаче старый остаётся, следующий запуск
  пробует снова. Сборка конфига ждёт это обновление, поэтому первый старт ядра
  после апгрейда пересобирается уже из нового шаблона.
  Dev-сборки (`v-local-test`, `unnamed-dev`, `*-dirty`) проверку
  пропускают — иначе локальная разработка ломалась бы на каждом запуске.
  См. [SPEC 046](../SPECS/046-F-N-PINNED_CORE_AND_TEMPLATE/SPEC.md) (механизм) и [SPEC 067](../SPECS/067-F-N-TEMPLATE_EXPRESSIONS/SPEC.md) (breaking template format — `#if` +
  `@`-only outer `if[]` — триггерится тем же bump `AppVersion`).
- **Оформление:** файл держится в формате `tplfmt` — отступ два пробела,
  объект или массив в одну строку (`{"a": 1, "b": ["x", "y"]}`), если эта
  строка не длиннее 100 символов, иначе по элементу на строку; порядок ключей
  и литералы чисел — как написаны. После правки: `go run ./tools/tplfmt -w
  bin/wizard_template.json` (`-check` выходит с кодом 1, если файл оформлен
  не так; стережёт тест `internal/jsonfmt` `TestWizardTemplateFormatted`).
  Вкладка Preset окна пресета показывает пресет в том же виде.

---

## 2. Top-level shape

```jsonc
{
  "parser_config":   { ... },        // ParserConfig wrapper для subscription parser
  "config":          { ... },        // sing-box config skeleton (log/dns/inbounds/outbounds/route/experimental)
  "params":          [ ... ],        // platform-conditional patches на config (replace/prepend/append)
  "dns_options":     {               // dns tab library
    "servers": [ ... ],              // template DNS server entries (+ required:true для local/direct resolver)
    "rules":   [ ... ]
  },
  "selectable_rules":[ ... ],        // legacy rules library — kept for back-compat, replaced by presets[]
  "presets":         [ ... ],        // SPEC 053 self-contained preset bundles
  "vars":            [ ... ],         // typed template variables (UI Settings tab + @var substitution)
  "group_templates": { ... }         // SPEC 104: во что материализуется Направление
}
```

---

## 3. Per-section storage / usage

| Top-level key | Содержит | Куда попадает в runtime | UI tab где видно |
|---------------|----------|--------------------------|------------------|
| `parser_config` | Default ParserConfig skeleton: outbounds (`proxy-out` с двойником `auto{}`, `vpn ①`, `vpn ②`) с top-level `required: true` маркерами (см. §5). После [SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md) — **live source-of-truth** для body referenced template outbound'ов (state хранит только thin `{tag, ref: "#TEMPLATE#"}`). | На fresh install — в `model.ParserConfigJSON`. При LoadState body для `ref="#TEMPLATE#"` entries резолвится отсюда на каждый render/build. | вкладка Направлений (renders model.GlobalOutbounds) |
| `config` | Sing-box config skeleton: `log`, `dns`, `inbounds`, `outbounds`, `route`, `experimental`. Содержит `@var` плейсхолдеры. | После `applyParams(GOOS) + substitute @vars` → `TemplateData.Config` (по секциям). При build merge'ится с state-derived sections. | Никакая напрямую; преview через Edit dialog | 
| `params` | Platform-conditional patches (`if`/`if_or` + `replace`/`prepend`/`append`) | Применяются в `LoadTemplateData` (GetEffectiveConfig) — продьюсят `Config` под текущий runtime.GOOS | — |
| `dns_options.servers` | **Каталог** шаблонных DNS-серверов (cloudflare, google, yandex, ...) + обязательные `required:true` (`local_dns_resolver`, `direct_dns_resolver`). Засевается в список состояния один раз ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md)): удалённый пользователем сервер не возвращается, новый сервер обновлённого шаблона дописывается один раз | `TemplateData.DNSOptionsRaw` → `state.SeedDNSTemplateCatalog` засевает записи `kind=template`; `ResolveDNS` резолвит их тела и эмитит только серверы из списка (`required` — всегда) | DNS tab (записи kind=template; Del, «Добавить из шаблона», «Вернуть все шаблонные») |
| `dns_options.rules` | Default template DNS rules (опционально) | Auxiliary fill для DNS rules editor если state пустой | DNS tab |
| `selectable_rules` | **Legacy.** Library из v3+ времён. Полностью заменён `presets[]`. | Сохранено для back-compat: загружается в `TemplateData.SelectableRules`, фильтруется по platforms | Не показывается (Library показывает только `presets[]`) |
| `presets` | Self-contained preset bundles: vars / rule_set / dns_servers / dns_rule / rules / outbounds ([SPEC 053](../SPECS/053-F-N-PRESET_BUNDLES/SPEC.md) + 055 + 057; `rules` — `[]map`, [SPEC 067](../SPECS/067-F-N-TEMPLATE_EXPRESSIONS/SPEC.md) Phase 9) | `TemplateData.Presets`. На enable preset → создаются `kind=preset` entries в `state.rules`, `state.dns_options.servers/rules`, `state.connections.outbounds` через Sync* функции | Library dialog (add to Rules) → Rules tab (preset rows) |
| `vars` | Объявления типизированных template-переменных (`name`, `type`, `default_value`, `options`, `wizard_ui`, `title`, `tooltip`, `if`/`if_or`, `platforms`) | `TemplateData.Vars`. Дефолты применяются если в `state.vars[]` нет override. Литералы `@var` в `config`/`params` подставляются на build. Outer `if[]`/`if_or[]` — **только `@`-form** ([SPEC 067](../SPECS/067-F-N-TEMPLATE_EXPRESSIONS/SPEC.md)). | Settings tab (auto-rendered) + DNS scalars (`dns_*` hidden vars) |

«UI tab где видно» — где юзер взаимодействует с этой секцией. Output в
`config.json` — это всегда build pipeline; ни одна секция template не идёт
в config.json напрямую без прохождения через `state + resolve*`.

---

## 4. Presets ([SPEC 053](../SPECS/053-F-N-PRESET_BUNDLES/SPEC.md) + [SPEC 055](../SPECS/055-F-S-PRESET_OUTBOUNDS/SPEC.md) + [SPEC 057-R-N](../SPECS/057-R-N-OUTBOUNDS_PRESET_BINDING/SPEC.md))

Preset — параметризованный self-contained bundle. Каждый компонент имеет
свой ref-механизм в state.

### 4.1 `presets[].outbounds[]` — [SPEC 055](../SPECS/055-F-S-PRESET_OUTBOUNDS/SPEC.md) + [SPEC 057-R-N](../SPECS/057-R-N-OUTBOUNDS_PRESET_BINDING/SPEC.md)

Entries с `mode` discriminator:

| `mode` | Эффект на state | Эффект на config.json |
|--------|------------------|------------------------|
| `add` (или omit) | На enable preset → entry в `state.connections.outbounds[]` с `ref = preset.id`. Body резолвится из entry. | Эмитится как обычный outbound через `GenerateOutboundsFromParserConfig`. |
| `update` | На enable preset → `OutboundUpdate{ref, patch}` push в `state.connections.outbounds[<target_tag>].updates[]`. Target tag должен существовать в state (find by Tag; не найден → warning, no-op). | `MergeOutboundUpdatesInPlace` применяет patches до generator'а (base + apply patches в order). |

Lifecycle: `core/build/sync_outbounds.go::SyncOutboundsWithActivePresets`.
Adopt-on-first-sync: pre-SPEC-057 globals без `Ref`, совпадающие по tag с
expected preset add — adopt'ятся (preserve body, add `Ref`).

### 4.2 `presets[].dns_servers[]` — [SPEC 053](../SPECS/053-F-N-PRESET_BUNDLES/SPEC.md) + [SPEC 056-R-N](../SPECS/056-R-N-DNS_SCHEMA_REDESIGN/SPEC.md)

Bundled DNS server defs с локальными tag'ами. На enable preset →
`SyncDNSOptionsWithActivePresets` создаёт entries в `state.dns_options.servers[]`
с `kind=preset, ref="<preset_id>:<local_tag>"`. Body резолвится из template
+ `@var` substitute из `preset.body.vars` каждый раз на build/render.

Юзер может toggle per-server (preserve'ится в state.entries.Enabled).
На disable preset → entries удаляются (re-enable → свежие дефолты).

### 4.3 `presets[].dns_rule` — [SPEC 053](../SPECS/053-F-N-PRESET_BUNDLES/SPEC.md)

Опциональный объект (один на preset). На enable preset → entry в
`state.dns_options.rules[]` с `kind=preset, ref="<preset_id>"`. Body
резолвится из template + vars + tag-prefix (`@dns_server` var может
ссылаться на bundled `dns_servers[].tag`).

### 4.4 `presets[].rules` — [SPEC 053](../SPECS/053-F-N-PRESET_BUNDLES/SPEC.md) (`[]map`, [SPEC 067](../SPECS/067-F-N-TEMPLATE_EXPRESSIONS/SPEC.md) Phase 9)

Routing rules preset'а — slice (`[]map[string]interface{}`); каждая entry
— отдельный routing rule, у каждого свой `if`/`if_or`. На enable → одна
entry в `state.rules[]` с `kind=preset, ref="<preset_id>"`. На build
`MergePresetsIntoRoute` (через `ResolveRoute`) expand'ит ref в
`template.presets[id].rules`: substitute vars, prefix local rule_set
tag'и, resolve sentinels (`reject` / `drop` → `action`), эмитит каждый
rule в `route.rules[]` in-order (preset entries — в том же порядке, как в
`state.rules[]`). Empty / nil `rules` — preset без routing rule (только
rule_set / dns_servers / outbounds), валидно.

### 4.5 `presets[].vars[]` — [SPEC 053](../SPECS/053-F-N-PRESET_BUNDLES/SPEC.md) + [SPEC 048](../SPECS/048-F-C-PARSER_CONFIG_VAR_SUBSTITUTION/SPEC.md)

Типизированные локальные переменные preset'а.

| `type` | UI control | Substitution value |
|--------|------------|--------------------|
| `outbound` | Dropdown: outbound tags + `reject` + `drop` (опц. whitelist через `options`) | Tag-строка |
| `dns_server` | Grouped dropdown (3 секции) или whitelist (`options`/`select`) | Tag-строка (build prefix'ует bundled tag'и при substitute) |
| `enum` | Dropdown по `options[]` (object `{title, value}`) | `value`-строка |
| `text` | Text entry | Строка |
| `text_list` | Многострочное поле, по значению на строку | JSON-массив непустых строк (`[]`, если пусто) |
| `number` | Numeric entry | Строка-число |
| `bool` | Checkbox | `"true"` / `"false"` |

Два поля объявления — из общего языка шаблонов (контракт 1.1.119,
`TEMPLATE_LANG.md` §2.1): `unique: true` (только у `text_list`) держит значение
без дублей, порядок первого появления — форма снимает дубли при сохранении,
сборка применяет его к хранимому значению, умолчанию и собранному по узлам;
`wizard_ui: "internal"` — переменная только для сборки: строки в форме нет,
значение из состояния и бэкапа игнорируется, пишет её только `#do` обхода узлов.

Substitute механизм: build-time recursive walk по `rules` / `dns_rule` /
`dns_servers` / `rule_set` фрагментам — каждая строка `"@name"`
заменяется на `varsMap[name]`. Если var отфильтрована через `if`/`if_or`
— substitute её литерала фейлится → preset skip + warning.

State хранит **только diff** от template defaults в `rule.body.vars`
(пустой `vars: {}` = preset на template defaults).

### 4.5.1 Обход узлов — `for_each_node` / `for_each_node_do` ([SPEC 166](../SPECS/166-F-C-TEMPLATE_NODE_LOOPS/SPEC.md))

Пресет может обойти узлы собранного конфига (включённые, не снятые, в порядке
конфига); узел — `@node` (`@node.body.<путь>`, поля записи `@node.<поле>`),
`#filter` отбирает узлы условием языка `#if`. `for_each_node` повторяет тело
пресета на каждый узел (штатный пресет `tailscale`); `for_each_node_do` обходит
узлы только ради сбора значений — `#do: {"@list": {"#append": "@node.body.server"}}`
в `text_list`-переменные своего пресета (операция может быть условной:
`{"#if": ["@node.allow_lan", {"#append": "@node"}]}`), необязательный
`#final: {"@list": {"#unique": true, "#sort": true, "#limit": N}}` — и раскрывает
тело один раз (штатный пресет `tunnel-ingress`; ещё один разобранный пример —
TEMPLATE_LANG §6.7.4). Прежний ключ `for_each` (`node_type`, `as`) — ошибка
загрузки: пресет пропускается. Норма — `contract/docs/TEMPLATE_LANG.md` §6.5–6.7.

**Поля записи узла** (контракт 1.1.126, TEMPLATE_LANG §6.6) — bool своего
сервера и члена папки, хранятся только при `true`; у узла подписки записи нет,
там они всегда ложь. Переключаются в окне узла:

| Поле | Переключатель | Кто читает |
|---|---|---|
| `skip_tailscale_presets` | Skip Tailscale presets (только у узлов Tailscale) | `tailscale`: узлу не добавляются маршрут и MagicDNS. До 1.1.126 — `skip_presets`; старый ключ в `state.json` и в бэкапе читается, пишется только новый |
| `allow_local` | Allow access to this device | `tunnel-ingress`: пиры этого туннеля достают сервисы на нашем туннельном адресе (видны как `127.0.0.1`), через `allowed_out` пресета (по умолчанию `direct-out`) |
| `allow_lan` | Expose local network | `tunnel-ingress`: пиры видят частные сети (`ip_is_private`), через `allowed_out` |
| `allow_gateway` | Allow as gateway | `tunnel-ingress`: пиры ходят через нас куда угодно, в `gateway_out` пресета (по умолчанию `proxy-out`); их DNS не отбрасывается |
| `own_routes` | Only its own networks | `tunnel-routes` (контракт 1.1.161): в туннель идут только сети, которые он объявляет, — allowed IPs у WireGuard, маршруты и домены, присланные сервером OpenVPN / OpenConnect; остальное идёт дальше по правилам. По умолчанию выключено; показывается у `wireguard` (и AWG), `openvpn-client`, `openconnect` |

Переключатели `allow_*` показываются у узлов `wireguard` (и AWG),
`openvpn-client` и `openconnect`. Штатный пресет `tunnel-ingress`
(`num: 940`, включён по умолчанию, у существующих настроек появляется один раз)
собирает endpoint'ы этих типов и отклоняет всё, что приходит из их туннелей,
кроме разрешённого переключателями, плюс DNS-reject для пиров без
`allow_gateway`. Списки пресета служебные (собираются при сборке, в форме не
видны, ручного ввода тегов нет); в форме три настройки: **Incoming from
tunnels** (`closed_out`, по умолчанию `reject`; вместо него `drop` или outbound —
с outbound DNS-reject не добавляется), **Device and local network go to**
(`allowed_out`, по умолчанию `direct-out`) и **Gateway traffic goes to**
(`gateway_out`, по умолчанию `proxy-out`). Tailscale пресет не обслуживает (контракт
1.1.129): пиры tailnet — свои устройства пользователя, их уже ограничивают ACL
Tailscale и фильтр control-plane, пропускающий только наши адреса и
анонсированное `advertise_routes` / `advertise_exit_node`. TEMPLATE_LANG §6.5.2.

Штатный пресет `tunnel-routes` (`num: 943`, включён по умолчанию, у
существующих установок появляется один раз, сортируемый) обходит те же три
типа узлов через `for_each_node` и обслуживает только узлы с включённым
переключателем **Only its own networks**: правило маршрута
`preferred_by: [узел] → узел`, а у `openvpn-client` / `openconnect`, пока
включена настройка **DNS** пресета, — правило `resolve`, DNS-сервер типа
`openvpn` / `openconnect`, привязанный к узлу, и DNS-правило
`preferred_by: [<тег>-dns]`. Без переключателя пресет не выдаёт ничего.
Туннель, объявляющий маршрут по умолчанию (WireGuard с `0.0.0.0/0`, OpenVPN с
`redirect-gateway`), забирает весь трафик; пока туннель не поднят, трафик к
его сетям идёт по следующему правилу. Ядро допускает один DNS-сервер на
endpoint: свой DNS-сервер типа `openvpn` / `openconnect` на тот же узел
несовместим с DNS-частью пресета. TEMPLATE_LANG §6.5.3.

---

### 4.6 `group_templates` — во что материализуется Направление ([SPEC 104](../SPECS/104-F-N-LAUNCHER_CHANNELS_MODEL/SPEC.md))

Форма, которую принимает Направление, описана **шаблоном**, а не зашита в
код: лаунчер и LxBox читают одно описание.

```jsonc
"group_templates": {
  "magic_nodes": {                                    // служебные опции Направления
    "auto":   { "source": "generate", "tpl": "{parent_tag}-auto" },
    "direct": { "source": "preset",   "tag": "direct-out" },
    "block":  { "source": "preset",   "tag": "block-out"  }
  },
  "channel": { "type": "selector", "options": { "interrupt_exist_connections": true } },
  "auto":    { "type": "urltest",  "options": { "url": "@urltest_url", "interval": "@urltest_interval" } }
}
```

- **`magic_nodes`** — теги служебных опций. `source: "preset"` берёт тег как
  есть; `source: "generate"` строит его из `tpl`, подставляя вместо
  `{parent_tag}` тег самого Направления. Теги direct/block читаются отсюда, а
  не предполагаются: они не универсальны, и зашить их значило бы сломать
  чужой шаблон. Тег `block` лаунчер использует ещё и для запасного состава
  пустого Направления.
- **`auto.options`** — умолчания парной группы urltest; уезжают в конфиг как
  есть, **включая ссылки `@var`**: подстановка — задача движка шаблонов, и
  делать её здесь значило бы завести её вторую реализацию. Поля `auto` самого
  Направления перекрывают эти умолчания.
- **`channel`** — имя ключа историческое (в первой редакции [SPEC 104](../SPECS/104-F-N-LAUNCHER_CHANNELS_MODEL/SPEC.md) модель
  называлась «каналами»). Язык шаблона общий с LxBox, и переименование ключа
  сломало бы уже существующие шаблоны без всякой выгоды.

Шаблон без этой секции работает: Направления соберутся из того, что задал
пользователь, просто без шаблонных умолчаний.

Только для мобильного приложения: `default_channels` — телефон засевает из
него стартовый набор; лаунчер засевается из `parser_config.outbounds`.

---

## 5. Template-owned vs user-editable

Маркер `"required": true` ([SPEC 056-R-N](../SPECS/056-R-N-DNS_SCHEMA_REDESIGN/SPEC.md) Phase C/E) — template-only флаг,
state не персистит. Применим к:

| Где | Эффект в UI |
|-----|-------------|
| `parser_config.outbounds[].required` | вкладка Направлений: Up/Down + Edit + Reset; Del не рендерится |
| `dns_options.servers[].required` | DNS tab: enabled+lock (toggle blocked); Edit/Del заблокированы; запись засевается заново, если её нет ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md)). Остальные шаблонные серверы удаляются, если их не держит ссылка |

**Shape (после [SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md)):** `required` — top-level поле прямо на outbound
entry, не вложенное в обёртку:

```jsonc
"parser_config": {
  "outbounds": [
    { "tag": "auto-proxy-out", "type": "urltest", "required": true,
      "options": { "url": "@urltest_url", "interval": "@urltest_interval" } },
    { "tag": "proxy-out", "type": "selector", "required": true,
      "options": { "outbounds": ["auto-proxy-out", "direct-out"] } },
    { "tag": "direct-out", "type": "direct" }
  ]
}
```

**DEPRECATED:** старая форма `{ "wizard": { "required": 1 } }` всё ещё
парсится через legacy fallback в `td.RequiredOutboundTags()` —
исключительно для обратной совместимости со старыми template-форками.
Новые template'ы должны использовать top-level `required: true`.

Read live на каждый UI render через helpers:
- `wizardbusiness.DNSTagLocked(model, tag)` — для DNS
- `templateRequiredTags(model)` → используется UI render path (`collectRowsForUI` / `collectRows` в `ui/configurator/outbounds_configurator/configurator.go`) для outbound

Если template author снимает `required:true` в новой версии template'а —
эффект мгновенный (state не помнит stale значение).

---

## 6. Data flow

```
bin/wizard_template.json (pinned via RequiredTemplateRef)
         │
         ▼
LoadTemplateData(execDir)
         │   read JSON
         │   ApplyParams(runtime.GOOS) → effective Config
         │   Substitute @vars в Config (через TemplateData.Vars defaults)
         │   ParsePresets → []Preset (фильтр по platforms)
         │   ParseSelectableRules → []SelectableRule (legacy, фильтр platforms)
         ▼
model.TemplateData (in-memory, immutable)
         │
         ├──► UI render (Library dialog, DNS tab, Settings tab, Directions tab)
         │
         ├──► build pipeline:
         │     ResolveDNS(state, template, vars)
         │     ResolveRoute(state, template, vars)
         │     MergeOutboundUpdatesInPlace(parserCfg, template)
         │
         └──► presenter Sync* (на каждый preset toggle):
                SyncDNSOptionsWithActivePresets(rules, &state.DNS, presets)
                SyncOutboundsWithActivePresets(rules, &state.outbounds, presets)
```

TemplateData immutable после load; модификация template requires app restart.

**[SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md) — template body как live source.** Outbound entries в
`state.connections.outbounds[]` хранятся как **thin refs**
(`{tag, ref: "#TEMPLATE#", updates: [...]}`) — body отсутствует. На
каждый render/build body резолвится из `template.parser_config.outbounds[tag]`
через `MergeOutboundUpdates` / `MergeOutboundUpdatesInPlace`. Template-author эффект: правка
`parser_config.outbounds[].options` / `addOutbounds` / `comment` в новом
билде доезжает до юзера автоматически (без manual Reset на каждой
референсной entry). User edits хранятся как field-level diff в
`updates[].patch` с `ref="#USER#"`. См. [SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md) + [DATA_FLOW.md](DATA_FLOW.md)
для подробностей resolver pipeline'а.

---

## 7. `vars` mechanism

**Объявление** (template) — канонический вид из stock `bin/wizard_template.json`:

```jsonc
"vars": [
  {"name": "tun", "type": "bool", "wizard_ui": "edit",
    "platforms": ["windows", "linux", "darwin"],
    "title": "Enable TUN", "tooltip": "…",
    "default_value": {"windows": "true", "linux": "true", "darwin": "true", "default": "false"}
  },
  {"name": "tun_address", "type": "text", "wizard_ui": "edit",
    "title": "TUN interface address", "tooltip": "…",
    "default_value": "172.16.0.1/30",
    "if": ["@tun"]   // outer if — только @-prefixed bool var (§9.6)
  },
  {"separator": true}
]
```

**Preset-local vars** используют поле **`default`** (не `default_value`); та же дисциплина
`if`/`if_or` и оформление — §10.

**Override** (state.json):
```jsonc
"vars": [
  { "name": "tun", "value": "false" }
]
```

**Substitute** (build): литералы `"@tun"` в `config` / `params` / preset
фрагментах заменяются на эффективное значение (state override ИЛИ template
default). Условия **`if`/`if_or`** на params/presets/vars проверяются по тому
же varsMap; каждый элемент списка **обязан** быть `@var` (bare `"tun"` → loader
error, §9.6).

**Scope**:
- Глобальные template vars (`template.vars[]`) — видны в top-level `config`
  / `params` (НЕ видны внутри preset'а).
- Preset-local vars (`preset.vars[]`) — видны только внутри своего preset'а
  (rule/dns_rule/dns_servers/rule_set). Cross-scope доступ запрещён —
  preset должен быть self-contained.

**Reserved names:** `vars[].name` **`runtime`** зарезервировано (namespace
runtime-globals `@runtime.*` в `#if` predicates only — §9.5; имена `platform` /
`arch` снова свободны).

**Special: DNS scalars.** `dns_strategy`, `dns_final`, `dns_default_domain_resolver`
объявлены как hidden vars `dns_*`. UI DNS tab пишет в `model.SettingsVars`,
`SyncDNSModelToSettingsVars` копирует в `state.vars[]` перед Save. Build
substitute'ит `@dns_*` литералы в `config.dns`.
`route.default_domain_resolver` — объектная форма ядра
`{"server": "@dns_default_domain_resolver", "disable_optimistic_cache": "@dns_resolver_no_stale"}`
([SPEC 166](../SPECS/166-F-C-TEMPLATE_NODE_LOOPS/SPEC.md) волна 3, TEMPLATE_LANG §6.9): bool `dns_resolver_no_stale` (галка на
вкладке DNS под резолвером) подставляется JSON-`true`/`false`; когда вкладка DNS
выбирает другой резолвер, сборка меняет только `server`, остальные поля остаются.

**Special: `route_final`.** UI Rules tab dropdown «Final outbound» →
`model.SelectedFinalOutbound` → `SettingsVars["route_final"]` →
`state.vars[]`. Template имеет `"final": "@route_final"` в `config.route`.

**Оформление JSON** bundled template — §10 (editorial style, не контракт loader'а).

Реализация: `core/template/vars_resolve.go` + `core/template/substitute.go`.

---

## 8. Pinned templates

Template вшит в репозиторий → embedded в бинарь → распакован в `bin/` на
first run. Каждая релизная сборка пиннит конкретный commit:

| Source | Когда используется | Where |
|--------|---------------------|-------|
| **CI inject** | Release сборка: GitHub Actions подставляет SHA merge commit'а через `-ldflags '-X singbox-launcher/internal/constants.RequiredTemplateRef=<sha>'` | `.github/workflows/release.yml` |
| **Source default** | Dev-сборка (`go build` без ldflags) | `internal/constants/constants.go::RequiredTemplateRef` константа |

**Bump процесс** (на каждом релизе):
1. Merge `develop` → `main` (создаётся merge commit с обновлённым `bin/wizard_template.json`)
2. Tag merge commit (`vX.Y.Z`)
3. На `develop` обновить source-default `RequiredTemplateRef` на SHA merge commit'а

**Lifecycle на launch**:
```
launcher start
     │
     ▼
StartTemplateRefresh → RefreshTemplateIfStale(execDir)   (в фоне, 15 с)
     │   compare Settings.LastTemplateLauncherVersion vs constants.AppVersion
     │   (dev AppVersion skip: v-local-test / unnamed-dev / *-dirty)
     │   stale → скачать с raw.githubusercontent.com под pinned ref,
     │           разобрать, переименовать поверх bin/wizard_template.json
     │           + MarkTemplateInstalled → last_template_launcher_version = AppVersion
     │   скачать не вышло → установленный шаблон остаётся, маркер не ставится (повтор на следующем запуске)
     │   нет ни шаблона, ни state.json → обновлять нечего (UI показывает «Download Template»)
     │   state.json есть → ConfigStale: первый старт пересобирает config.json
     ▼
RebuildConfigIfDirty (любая запись config.json, включая pre-start хук)
     │   ждёт обновление; шаблон, которого так и нет, докачивается здесь
     ▼
LoadTemplateData
```

Проваленная pre-start пересборка отменяет старт с диалогом ошибки, а не
запускает прежний `config.json` (`rebuildConfigBeforeStart`, оба движка).

Реализация: `core/template_migration.go::RefreshTemplateIfStale` /
`StartTemplateRefresh` + `core/rebuild.go::loadTemplateForBuild` +
`core/template/download.go::DownloadTemplate` +
`internal/locale/settings.go::LastTemplateLauncherVersion` /
`MarkTemplateInstalled` + `core/template/loader.go::LoadTemplateData`.

Breaking template format changes (например [SPEC 067](../SPECS/067-F-N-TEMPLATE_EXPRESSIONS/SPEC.md) — `#if` + `@`-only outer
`if[]`) едут этим же механизмом: после bump `AppVersion` новый шаблон встаёт
на место старого до первого старта ядра.

---

## 9. `#if` construct ([SPEC 067](../SPECS/067-F-N-TEMPLATE_EXPRESSIONS/SPEC.md))

Template expressions v1 — declarative conditional field inclusion прямо в
шаблоне, без post-substitute Go-хуков. Реализован в
`core/template/substitute_canon.go` (единственный канонический обходчик, точка входа `SubstituteVarsInJSONCanonWarnings`, [SPEC 143](../SPECS/143-F-C-TEMPLATE_CANON_WALKER/SPEC.md)) и
`core/template/template_validate.go::validateIfConstruct` (load-time
validation). Покрывает кейсы вида «одно поле внутри уже эмиченного объекта
зависит от bool var / runtime platform».

> **Паритет с мобильным ([SPEC 103](../SPECS/103-F-O-LX_SHARED_CONTRACT/SPEC.md)):** `#if` реализован с обеих сторон — в
> лаунчере (`core/template/substitute.go`) и в LxBox
> (`app/lib/services/builder/if_engine.dart`); нормативное описание общего языка
> живёт в `contract/docs/TEMPLATE_LANG.md`. При расхождении этого справочника с
> контрактом прав контракт. Остальные `#*`-конструкции (например,
> потенциальный `#include`) остаются desktop-only, пока не появятся в LxBox;
> обход узлов (`for_each_node` / `for_each_node_do`, §4.5.1) — часть общего
> контракта.

**Именованные условия.** Ключ условия может нести любой суффикс: `"#if"`,
`"#if1"`, `"#if 2"`, `"#if tun-only"` равнозначны. Это нужно потому, что JSON
оставляет только последний из двух одинаковых ключей — второй обычный `"#if"` на
том же объекте молча затёр бы первый; суффикс позволяет повесить на один объект
несколько независимых условий и заодно служит понятной подписью. Несколько
`#if…` одного объекта применяются в порядке сортировки ключей (одинаково в обоих
движках). Элементу массива (§9.4) и скалярному `#if` по-прежнему нужен ровно
один такой ключ — с любым суффиксом.

### 9.1 Naming discipline — `#` vs `@` vs данные

**Правило языка одной фразой ([SPEC 107](../SPECS/107-F-O-ENABLE_REACTIVE_CONDITIONS/SPEC.md), D-073):**

> `#` — ключевое слово движка. `@` — ссылка на переменную. Всё остальное — данные.

| Префикс | Что это | Примеры |
|---------|---------|---------|
| `#` | ключевое слово движка: конструкции, операторы условия, ветки | `#if`, `#enable`, `#and`, `#or`, `#not`, `#value`, `#else`, `#in`, `#notIn`, `#matches`, `#notEmpty`, `#isEmpty`, `#on_change`, `#set` |
| `@` | ссылка на переменную из `vars[]` либо runtime-global | `@tun`, `@tun_mtu`, `@runtime.platform` |
| без префикса | данные — поля sing-box и значения | `outbound`, `rule_set`, `server`, `options[].value` |

Первый символ ключа самодостаточен: разборщику не нужен контекст, а автору
шаблона — помнить, внутри какой конструкции он находится.

**Легаси-формы читаются бессрочно.** До [SPEC 107](../SPECS/107-F-O-ENABLE_REACTIVE_CONDITIONS/SPEC.md) правило выполнялось
наполовину: `#not`/`#in`/`#matches` были помечены, а `and`/`or`/`value`/`else`/
`on_change`/`set` — нет, хотя интерпретирует их тот же движок. Непомеченные
формы остаются валидными, существующие шаблоны не ломаются; смешанная запись
(канон снаружи, легаси внутри) тоже валидна.

Forward compatibility: неизвестный ключ, начинающийся с `#`, движок логирует
и удаляет (graceful degradation) — новые конструкции можно добавлять без
поломки старых лаунчеров. Побочный эффект помеченного канона: опечатка вида
`#adn` теперь ловится этим же механизмом.

### 9.2 Форма

Тело `#if…` читается **по типу JSON-значения** ([SPEC 169](../SPECS/169-F-C-TEMPLATE_IF_SHORT_FORM/SPEC.md), контракт 1.1.125,
D-133):

| Тело | Форма | Статус |
|---|---|---|
| массив `[cond, V]` / `[cond, V, E]` | короткая тернарная | **канон** |
| объект с `#value` (легаси `value`) | длинная `{"#and"\|"#or": […], "#value": V, "#else": E}` | читается бессрочно |
| иное (строка, число, bool, null, объект без `#value`) | — | ошибка загрузки; толерантный рантайм — ветка не выбрана + warning |

**Короткая форма (канон)** — так написан штатный шаблон:

```jsonc
"#if": [<cond>, <V>]          // если cond, то V
"#if": [<cond>, <V>, <E>]     // если cond, то V, иначе E
```

* Чтение позиционное: элемент 0 — условие, 1 — значение, 2 — иначе.
  `["@a", "@b"]` значит «если `a`, то строка `"@b"`» (с подстановкой), а не
  «`a` и `b`».
* `cond` — условие **без обёртки**, та же грамматика, что у `#filter` и тела
  `#enable`: `"@flag"`, `{"@x": "#notEmpty"}`, `{"#not": …}`, `{"#and": [...]}`,
  `{"#or": [...]}`, вложение любой глубины. Одиночный предикат в `#and` **не**
  оборачивается.
* `cond` никогда не массив: сахар-список `["@a", "@b"]`, допустимый у
  `#enable`, здесь ошибка загрузки (`[["@a", "@b"], V]`) — иначе условие
  нельзя отличить от значения. Несколько предикатов — `{"#and": [...]}` /
  `{"#or": [...]}`.
* 2 или 3 элемента; `null` на месте V или E — ошибка загрузки.

```jsonc
"#if": ["@ipv6_enabled", {"strategy": "prefer_ipv4"}, {"strategy": "ipv4_only"}]
"#if": [{"#or": ["@tun", {"#and": [{"@runtime.platform": "windows"}, "@enable_proxy_in"]}]}, { "...": "..." }]
```

**Длинная форма (читается бессрочно):**

```jsonc
"#if": {
  "#or":    [<cond>, <cond>, ...],   // взаимоисключающе с "#and"
  "#and":   [<cond>, <cond>, ...],   // взаимоисключающе с "#or"
  "#value": <any JSON>,               // обязателен, then-ветка
  "#else":  <any JSON>                // опционально, else-ветка
}
```

* Ровно один из `#and` / `#or` с непустым списком. Нет / оба → ошибка
  загрузки. `#value` обязателен; `null` в `#value`/`#else` — ошибка загрузки.
* Легаси-написание тех же ключей без `#` (`and`, `or`, `value`, `else`)
  поддерживается бессрочно.

Обе формы: элемент `#and`/`#or` — предикат **или вложенный cond-obj**, глубина
не ограничена; `#not` отрицает любое условие, включая `#and`/`#or`. Формы
можно смешивать (короткий `#if` внутри длинной ветки и наоборот); семантика
одна, общий корпус проверяет её парными кейсами. Невалидная форма в
толерантном рантайме → **ветка не выбрана** + warning (fail-closed): опечатка
в условии не должна молча включить узел. `#enable` (§9.2.1) остаётся
единственной формой гейта: плоский гейт `{"#if": cond, …}` отвергнут (D-133);
условный фрагмент пресета пишется элементом массива
`{"#if": [cond, фрагмент]}`.

### 9.2.1 `#enable` — гейт существования узла

Плоский ключ среди полей узла: не подставляет значение, а решает, существует
ли узел вообще.

```jsonc
{
  "tag": "geoip-ru",
  "type": "remote",
  "#enable": ["@geoip_enabled"],
  "url": "https://example.com/geoip-ru.srs"
}
```

* Значение — любое условие (§9.2), включая сахар-список: `["@a", "@b"]` ≡
  `{"#and": ["@a", "@b"]}`.
* false → узел выпадает: ключ исчезает из объекта, элемент — из массива.
  Внутренности при этом **не вычисляются вовсе**.
* Вычисляется **первым**, до `#if` того же узла.
* Носители: объекты дерева `config`, фрагменты пресета (`rule_set[]`,
  `rules[]`, `dns_servers[]`, `dns_rule(s)`, `outbounds[]`), объявления
  переменных (гасит строку Settings), `params[]` (блок не применяется).
* Легаси-эквиваленты: `if` (≡ `#and`-список), `if_or` (≡ `#or`-список),
  в LxBox `enabled: "@var"` — читаются бессрочно.

Отличие от `#if`: `#if` — подстановка с ветками `#value`/`#else`;
`#enable` — булев гейт без веток.

### 9.3 Два режима размещения

**Map-spread mode** — `#if` как ключ внутри объекта:

```jsonc
{
  "type": "mixed", "tag": "proxy-in",
  "listen": "@proxy_in_listen",
  "listen_port": "@proxy_in_listen_port",
  "set_system_proxy": "@proxy_in_set_system_proxy",
  "#if": ["@proxy_in_auth_enabled", {
    "users": [{
      "username": "@proxy_in_username",
      "password": "@proxy_in_password"
    }]
  }]
}
```

* condition true → ветка значения обязана быть объектом; её поля мерджатся в
  родительский объект (collision → branch overrides). Ключ `#if` удаляется.
* condition false: при наличии ветки else мерджатся её поля; без неё
  ключ просто удаляется (parent unchanged).

**Array-element mode** — `#if` как единственный ключ объекта-элемента
массива:

```jsonc
"options": [
  "always",
  {"#if": ["@dark_mode", "extra-dark", "extra-light"]},
  "regular"
]
```

* condition true → элемент заменяется на ветку значения (любой тип).
* condition false: при наличии ветки else — заменяется на неё; без неё
  — элемент **удаляется** из массива (длина -1).
* ветка-массив вливается в родительский массив на один уровень (`[[…]]`
  оставляет вложенный массив).
* тело `#if` элемента — массив (короткая форма) или объект (длинная форма);
  `{"#if": {"and": ["@dark_mode"], "value": "extra-dark", "else": "extra-light"}}`
  читается так же.

Detection rule: элемент — `#if` wrapper, если это объект из РОВНО одного
ключа `#if`. Иначе обычный элемент (с возможным spread-mode `#if` внутри).

### 9.4 Expression language — predicates

Каждый элемент `and` / `or` — predicate. Восемь форм:

| Форма | Семантика |
|---|---|
| `"@var"` | bool template var → `scalar == "true"` (только bool var; **не** `@runtime.platform` / `@runtime.arch`) |
| `{"@var": "literal"}` | equality: `trim(scalar) == "literal"` (literal **не** начинается с `#`) |
| `{"@var": "#notEmpty"}` | text → `len(trim(scalar)) > 0`; text_list → `len(list) > 0`; bool → `scalar == "true"` |
| `{"@var": "#isEmpty"}` | инверсия `#notEmpty` |
| `{"@var": {"#in":      ["a","b","c"]}}` | `trim(scalar)` присутствует в списке (`["..."]` или `@text_list_var`) |
| `{"@var": {"#notIn":   ["a","b","c"]}}` | `trim(scalar)` отсутствует в списке |
| `{"@var": {"#matches": "^[a-z]+$"}}` | `trim(scalar)` match'ит Go-regexp |
| `{"#not": <predicate>}` | унарная негация (recursive inner predicate) |

Substitution внутри predicate args: literal в equality, элементы `#in` /
`#notIn`, regex pattern в `#matches` могут содержать `@var` — walker
substitute'ит их **до** оценки predicate. ИСКЛЮЧЕНИЕ: bare `"@var"` в
predicate list и ключ `"@var"` в single-key object'е walker не
substitute'ит (иначе var-reference потеряется).

Пример:

```jsonc
"and": [
  "@flag_a",                                       // bool true
  {"#not": "@flag_b"},                             // bool false
  {"@runtime.platform": {"#in": ["darwin", "linux"]}},     // runtime GOOS
  {"@runtime.arch": "amd64"},                              // runtime GOARCH
  {"@protocol": {"#in": ["vless", "trojan"]}},
  {"#not": {"@hostname": {"#matches": "^test-"}}}
]
```

### 9.5 Runtime globals — namespace `@runtime.*`

Namespace `@runtime.*` — pseudo-var'ы, доступные **только** в `#if.and` /
`#if.or` predicates (расширяемый — новые поля добавляются под `@runtime.`):

| Global | Runtime source | Значения |
|---|---|---|
| `@runtime.platform` | `runtime.GOOS` | `"darwin"`, `"windows"`, `"linux"` |
| `@runtime.arch` | `runtime.GOARCH` | `"amd64"`, `"arm64"`, `"386"` |

Семантика — те же predicate-формы, что у text-var (equality, `#in`,
`#notIn`, `#matches`, `#notEmpty` / `#isEmpty`). Bare `"@runtime.platform"` /
`"@runtime.arch"` в predicate list (bool-form) → validation error: они не bool.

Case-sensitive lower-case (как `runtime.GOOS` / `runtime.GOARCH`).
**Reserved:** `vars[].name == "runtime"` → loader error (collision с namespace
`@runtime.*`; `platform` / `arch` снова свободны как имена vars). **Outer
`if` / `if_or`** runtime globals
**не принимают** — там только bool template vars; platform-gate на уровне
param по-прежнему через `params[].platforms[]`.

Win7-сборка (`windows/386`): `{"@runtime.platform": "windows"}` + `{"@runtime.arch": "386"}`
в одном `and` — эквивалент «только win7-bin».

### 9.6 Outer `if` / `if_or` — канонический `@`-only

`params[].if` / `params[].if_or`, `vars[].if` / `vars[].if_or`,
`presets[].if` / `presets[].if_or` принимают **только** `@`-prefixed
var-ref'ы. Bare `"tun"` → loader error на template load:

```
template: params[N].if has bare var-ref "tun" in if[]; use canonical "@tun" form
```

Var должна существовать в `vars[]` и иметь `type: "bool"`. Runtime globals
(`@runtime.platform` / `@runtime.arch`) в outer `if[]` **запрещены** — только в `#if`
predicates.

### 9.7 Реальный пример — TUN inbound без дублирования

Было (две `params[].name="inbounds"` entries, различающиеся **только**
наличием `interface_name`):

```jsonc
{ "name": "inbounds", "platforms": ["windows", "linux"], "if": ["@tun"],
  "value": [{ "type": "tun", "tag": "tun-in", "interface_name": "singbox-tun0",
              "address": ["@tun_address"], "mtu": "@tun_mtu",
              "auto_route": true, "strict_route": "@strict_route",
              "stack": "@tun_stack" }] },
{ "name": "inbounds", "platforms": ["darwin"], "if": ["@tun"],
  "value": [{ "type": "tun", "tag": "tun-in",
              "address": ["@tun_address"], "mtu": "@tun_mtu",
              "auto_route": true, "strict_route": "@strict_route",
              "stack": "@tun_stack" }] }
```

Стало (одна entry, platform-conditional поле инкапсулировано в map-spread
`#if`):

```jsonc
{
  "name": "inbounds",
  "if": ["@tun"],
  "value": [{
    "type": "tun", "tag": "tun-in", "auto_route": true,
    "address": ["@tun_address"],
    "mtu": "@tun_mtu",
    "strict_route": "@strict_route",
    "stack": "@tun_stack",
    "#if": {"and": [{"@runtime.platform": {"#in": ["windows", "linux"]}}], "value": {
      "interface_name": "singbox-tun0"
    }}
  }]
}
```

**route.rules** с динамическим `inbound[]` (array-element `#if`, скалярные `value`):

```jsonc
{
  "name": "route.rules",
  "if_or": ["@tun", "@enable_proxy_in"],
  "mode": "prepend",
  "value": [
    {"inbound": [{"#if": {"and": ["@tun"], "value": "tun-in"}}, {"#if": {"and": ["@enable_proxy_in"], "value": "proxy-in"}}], "action": "resolve", "strategy": "@resolve_strategy"}
  ]
}
```

Подробности и edge cases — `SPECS/067-F-N-TEMPLATE_EXPRESSIONS/SPEC.md`.

---

### 9.8 `default_value` поддерживает `#if` (runtime-only)

`vars[].default_value` может быть `#if`-выражением — дефолт вычисляется в runtime
по `@runtime.*` globals. Обобщает per-platform ключи (`win7` / `<goos>` /
`default`): вместо именованных ключей — условия (`and`/`or`, `#in`, `#matches`, …).

**Только `@runtime.*`:** ссылки на другие `vars[]` внутри `default_value`-`#if`
**запрещены** (loader error) — на этапе resolve дефолтов остальные vars ещё не
разрешены, порядок не гарантирован. Globals от порядка резолва не зависят.

Две формы:

```jsonc
// top-level: всё default_value — это #if (короткая форма; длинная читается так же)
"default_value": {"#if": [{"#and": [{"@runtime.platform": "windows"}, {"@runtime.arch": "386"}]}, "gvisor", "system"]}

// per-platform: значение ключа платформы — #if-дерево (можно мешать со строками)
"default_value": {"default": {"#if": [{"@runtime.target": "remote"}, "lxd-tun0", "singbox-tun0"]}}
```

Выбранная ветвь рекурсивно разрешается до скаляра (строка / число / bool →
строка); condition false без `else` → пустой дефолт. Реализация —
`VarDefaultValue.ForPlatform` (`core/template/vars_default.go`), валидация —
`validateDefaultValueIf` (пустой `varByName` → любой user-var ref = «unknown var»).

## 10. Formatting style (stock `bin/wizard_template.json`)

Editorial conventions for the **bundled** template. Порядок ключей и переносы
**не влияют** на loader — это readability для maintainers. Кастомные шаблоны
могут игнорировать §10, но semantic rules (§9) обязательны.

### 10.1 Общий принцип

**Компактно** — литералы и мелкие metadata-объекты. **Развёрнуто** — выражения
(`@…`, `#if`, outer `if[]`) и длинные списки.

### 10.2 Top-level `vars[]` и `presets[].vars[]`

| Часть | Оформление |
|-------|------------|
| «Шапка» | **Строка 1:** `name`, `type`, `wizard_ui`, `title`, `tooltip`, `platforms`, `comment`, `select`, … |
| `default_value` / `default` | **Отдельная строка** с отступом |
| `options[]` | **Multiline:** каждый элемент на своей строке (`{title,value}` — по элементу) |
| outer `if` / `if_or` | **Отдельная строка**, **в конце** объекта (после metadata) |
| `{"separator": true}` | **Одна строка** |
| Простые preset vars (`out`, …) | **Одна строка** целиком |

Пример conditional var:

```jsonc
{"name": "tun_mtu", "type": "text", "wizard_ui": "edit",
  "title": "TUN MTU", "tooltip": "…",
  "default_value": "1492",
  "if": ["@tun"]
},
```

### 10.3 JSON payload (`config`, `params[].value`, `parser_config`)

| Контекст | Правило |
|----------|---------|
| Поля с `@` | **Одно поле — одна строка** |
| Литералы (`type`, `tag`, `auto_route`, …) | Можно на одной строке между собой |
| `options` **с** `@`-полями | **Multiline object** (не одна строка) |
| `options` / `filters` / `addOutbounds` **без** `@` | **Одна строка** |
| Мелкие struct'ы из литералов (≤2–3 поля) | **Одна строка** (`direct-out`, hijack-dns, `mode:update`) |
| Крупные объекты (`dns_options.servers[]`, preset `dns_servers[]`, полный `mode:add`) | **Multiline** — одно поле на строку |

Пример urltest `options`:

```jsonc
"options": {
  "url": "@urltest_url",
  "interval": "@urltest_interval",
  "tolerance": "@urltest_tolerance",
  "interrupt_exist_connections": true
},
```

### 10.4 `#if` construct

| `V` / `E` | Оформление |
|------------------|------------|
| **Скаляр** | `"#if": [cond, "…", "…"]` — одна строка |
| **Объект** | `"#if": [cond, {` на строке 1; тело объекта ниже; закрытие `}]` |

Пример map-spread (короткая форма — канон с [SPEC 169](../SPECS/169-F-C-TEMPLATE_IF_SHORT_FORM/SPEC.md)):

```jsonc
"#if": [{"@runtime.platform": {"#in": ["windows", "linux"]}}, {
  "interface_name": "singbox-tun0"
}]
```

### 10.5 Presets

| Секция | Оформление |
|--------|------------|
| `rules`, `dns_rule`, простые `vars[]` | одна строка |
| `rule_set[]` (inline и remote) | строка 1: metadata (`tag`/`type`/`format`/**`if`/`if_or`**); строка 2: `rules` / `url` |
| `rule_set[]` inline, длинные suffix | одна строка если влезает; очень длинные — переносы в массивах |
| `outbounds[]` `mode:update` | одна строка на entry |
| `outbounds[]` `mode:add` (полный) | multiline-объект; `options` / `filters` — одна строка |
| `params[]` route.rules (скалярные `#if`) | правило целиком в одну строку |

> У **condensed**-объектов с metadata в одну строку (`rule_set[]`) `if`/`if_or` ставится **на той же строке** (в отличие от `vars[]`, где `if` — отдельной строкой в конце).

### 10.6 Шпаргалка

| | Одна строка | Multiline |
|---|-------------|-----------|
| var metadata (строка 1) | ✓ | — |
| `default_value` / `default` | — | ✓ |
| `options[]` elements | — | ✓ |
| outer `if[]` в vars | — | ✓ (в конце) |
| `@` в payload | — | ✓ (по полю) |
| `#if` + object `value` | условие | тело |
| `#if` + scalar | ✓ | — |
| `filters`, literal `options` | ✓ | — |

---

## 11. Где лежит реализация

| Файл | Что |
|------|-----|
| `core/template/loader.go` | `LoadTemplateData` (entry point) + `TemplateData` struct |
| `core/template/preset_loader.go` | `LoadPresets` + validation |
| `core/template/preset_types.go` | Preset / PresetVar / PresetRuleSet / PresetDNSServer / PresetOutbound types |
| `core/template/preset_lite.go` | `PresetLite` interface + `PresetLiteMap` (для sync_dns без cyclic deps) |
| `core/template/vars_resolve.go` | varsMap build + outer `if`/`if_or` eval (strict `@`-prefix, [SPEC 067](../SPECS/067-F-N-TEMPLATE_EXPRESSIONS/SPEC.md)) |
| `core/template/substitute.go` | recursive `@var` substitution + `#if` walker / predicate engine / runtime globals `@runtime.platform`/`@runtime.arch` ([SPEC 067](../SPECS/067-F-N-TEMPLATE_EXPRESSIONS/SPEC.md)) |
| `core/template/template_validate.go` | template-side validation (uniqueness, refs resolvable, `#if` construct + outer `@`-only refs — [SPEC 067](../SPECS/067-F-N-TEMPLATE_EXPRESSIONS/SPEC.md)) |
| `internal/constants/constants.go` | `RequiredTemplateRef` + `WizardTemplateFileName` |
| `core/template_migration.go` | `RefreshTemplateIfStale` / `StartTemplateRefresh` (обновление устаревшего шаблона до первого старта ядра) |
| `core/build/preset_expand.go` | preset expand at build time (substitute + tag prefix + filter) |

См. также: [WIZARD_STATE.md](WIZARD_STATE.md) — как state взаимодействует
с template, формат `state.json` v6, lifecycle Sync*. [DATA_FLOW.md](DATA_FLOW.md)
— расширенные load/save/build/toggle диаграммы. [WIZARD_TEMPLATE.md](WIZARD_TEMPLATE.md)
— туториал для авторов preset'ов и template-vars (§10 здесь — editorial style
для maintainers bundled template).
