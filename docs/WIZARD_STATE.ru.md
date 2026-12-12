# Wizard state (state.json)

**🌐 Язык**: [English](WIZARD_STATE.md) | Русский

Декларативная модель Configurator: где лежит, как загружается, как сохраняется,
куда уходит при build. Файл переписан под schema v6 ([SPEC 053](../SPECS/053-F-N-PRESET_BUNDLES/SPEC.md) + [SPEC 056-R-N](../SPECS/056-R-N-DNS_SCHEMA_REDESIGN/SPEC.md)
+ [SPEC 057-R-N](../SPECS/057-R-N-OUTBOUNDS_PRESET_BINDING/SPEC.md) + [SPEC 058-R-N](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md)), v5 описан только в разделе «Миграции».

> **Схема v10 ([SPEC 195](../SPECS/195-F-C-URLTEST_MODES_CORE_LX40/SPEC.md)) — то, что лаунчер пишет сегодня** (с 2.4.6).
> От v9 она отличается только `auto.mode` Направлений и свёрнутых подписок:
> `fastest` (ключа нет), `balancer`, `hold` или `failover`. До v10 значения
> были `least_test`, `round_robin` или `failover`, и `failover` значил «держать
> до отказа»; в v10 это `hold`, а `failover` — первый живой узел по порядку
> списка. Различить их можно только по версии файла, поэтому версия мажорная.
> Первое сохранение файла v9 оставляет его копией `state.json.v9.bak`, как и
> миграции ниже.
>
> **Схема v9 ([SPEC 188](../SPECS/188-F-C-RULE_CONDITIONS_TREE/SPEC.md)).** От v8 она отличается
> в двух местах:
>
> - `meta.version` равен `9`, а `meta.schema` — **объект**
>   `{"name": "sources_v9", "min_reader": 9}` вместо строки. Сборки до v9 на
>   нём падают и отвергают файл целиком — а не читают его, молча теряя
>   srs-правила;
> - ссылки наборов правила `refs[]` лежат **внутри `body`**, рядом с прочими
>   условиями, в любом простом правиле дерева условий (у узла `type: logical`
>   `refs` нет). `refs` на записи — старая форма: читается и при загрузке
>   поднимается в тело; есть и там и там — главнее тело.
>
> Первое сохранение, превращающее файл старой схемы в v9, оставляет исходник
> рядом — `state.json.v8.bak` для файла v8 (`.v7.bak` / `.v6.bak` для более
> старых, имена копий миграций ниже). Прежний лаунчер файл v9 отвергает; чтобы
> вернуться, положите `.bak` на место `state.json`. То же — у состояния каждой
> удалённой машины (`wizard_states/remote/<id>/state.json`).
>
> **Схема v8 ([SPEC 127](../SPECS/127-F-N-ONE_NAMESPACE_V8/SPEC.md)).** Любая запись — это
> *метаданные приложения + `body` = объект sing-box как есть*: одно пространство
> имён у состояния лаунчера, состояния LxBox и файла бэкапа
> (`contract/docs/ONE_NAMESPACE.md`). Относительно v7:
>
> - `meta.version` равен `8`, `meta.schema` — `"sources_v8"`;
> - правила маршрута: `order_num` → `num`; `name`, `refs[]` (бывшие
>   `body.srs_url` + `body.srs_urls`) и `vars` (у пресета) вынесены из тела на
>   уровень записи; `body` — само правило sing-box: матчеры плюс цель в форме
>   `"outbound": …` или `"action": "reject"` (+ `"method": "drop"`).
>   `rule_set` по-прежнему не хранится: теги наборов вписывает сборка по `refs[]`;
> - DNS-серверы и DNS-правила: плоской формы больше нет, объект sing-box лежит
>   в `body`, тег сервера остаётся снаружи, в `tag`;
> - два корневых ключа переименованы: `dns_options` → `dns`,
>   `warp_accounts` → `warp`;
> - `id` у правила и `id`/`name` у DNS-правила — необязательные метаданные:
>   лаунчер их не генерирует и не читает, а провозит без потерь.
>
> Файлы v7 мигрируют сами при первом запуске; прежний файл остаётся рядом как
> `state.json.v7.bak`.
>
> **Схема v7 ([SPEC 118](../SPECS/118-F-N-STATE_V7/SPEC.md)).** Разделы ниже местами по-прежнему описывают **v6** и
> сохранены потому, что файлы v6 читаются и мигрируются всегда. v7 изменила
> форму так:
>
> - `meta.version` был `7`, `meta.schema` — `"sources_v7"`;
> - источники переехали на верхний уровень: `sources[]` вместо `connections.sources[]`,
>   Направления — `directions[]` вместо `connections.direction_outbounds[]`;
> - источник стал плоским юнионом с дискриминатором `kind` — `server`, `chain`,
>   `auto`, `folder`, `subscription`;
> - узлы контейнера хранятся явно в `nodes[]`, у каждого свои `tag`, `enabled`,
>   `origin` и готовое к эмиссии `body`. Тела подписок на сборке больше не
>   разбираются, кэш сырых ответов (`bin/subscriptions/*.raw`) упразднён;
> - отметка «выключен» живёт на самом узле (`enabled`), а не отдельной картой
>   `disabled_nodes` из хэш-ключей; ссылки (`detour`, хопы цепочек, члены групп) —
>   объекты `NodeLink` вида `{folder_id, tag}`;
> - у подписки своя идентификация запроса: `user_agent`, `hwid`, `send_hwid`,
>   `hash_device_model` и `relays_in_directions`.
>
> Файлы v6 мигрируют сами при первом запуске; прежний файл остаётся рядом
> как `state.json.v6.bak`.

---

## 1. Файлы и расположение

**Локальная машина** (исторический плоский layout, не менялся):

- **`bin/wizard_states/state.json`** — текущий снимок. Единственный файл,
  читаемый при старте Configurator'а и при headless rebuild config.json.
- **`bin/wizard_states/<id>.json`** — именованные снимки (Save As).
  Структурно идентичны `state.json`; при Read копируются поверх `state.json`.
  По умолчанию Save As делает снимок и текущим (пишет `state.json` и
  пересобирает `config.json`); чтобы не трогать текущее состояние, снимите
  чекбокс в диалоге. Без `state.json` чекбокс заблокирован во включённом
  положении.
- **`bin/subscriptions/<source_id>.raw`** — упразднённый raw-кэш тел v6 и старше.
  Его читает только миграция v6 → v7 и удаляет каждый файл, из которого получила узлы.
- **`bin/rule-sets/<tag>.srs`** (наборы исходного формата: `<имя>-<хеш>.json`) — копии наборов правил: скачанные по URL или скопированные по ссылке `file://` ([SPEC 187](../SPECS/187-F-C-RULE_SET_FILE_AND_JSON/SPEC.md)).

**Удалённая машина** ([SPEC 098](../SPECS/098-F-C-LOCAL_REMOTE_TABS/SPEC.md)): всё её имущество — под одной директорией,
где `<id>` = ID записи реестра `bin/remote-daemons.json`:

- **`bin/wizard_states/remote/<id>/state.json`** — её текущий снимок;
- **`bin/wizard_states/remote/<id>/<snap>.json`** — её именованные снимки;
- **`bin/wizard_states/remote/<id>/config.json`** — её собранный конфиг
  (именно этот файл отправляет Deploy в её строке);
- **`bin/wizard_states/remote/<id>/srs/`**, **`…/subscriptions/`** — её `.srs`
  и упразднённые raw-тела (их читает только миграция v6 → v7).

Машины не делят файлы: GC живых тегов и Source.ID считается по состояниям
**этой** машины и удаляет только в её каталогах. Удаление машины = удаление её
директории состояний плюс `bin/remote-daemons/<id>/` (клиентские ключи).

Пути резолвятся только через `internal/platform` (`GetWizardStatePathFor`,
`GetRemoteConfigPathFor`, `GetRuleSetsDirFor`, `GetSubscriptionsDirFor`) — не
собирайте их из строковых литералов.

ExecDir resolve описан в SPECS/022 (macOS app support directories). На macOS
release-сборке это `~/Library/Application Support/singbox-launcher/bin/...`,
в dev-сборке — рядом с бинарём.

---

## 2. Top-level schema v6 (canonical)

```jsonc
{
  "meta": {
    "version": 6,
    "schema":  "presets_v1",
    "comment": "...",
    "created_at": "RFC3339 UTC",
    "updated_at": "RFC3339 UTC"
  },

  "connections": {
    "sources":   [ ... ],     // per-source subscription / server entries
    "direction_outbounds": [ ... ],  // SPEC 104: Направления — цели, на которые ссылаются правила
                              // (в старых состояниях лежат под "outbounds"; читается бессрочно, не пишется)
    "defaults":  { "reload": "4h", "max_nodes": 3000 }
  },

  "rules": [
    { "kind": "preset", "ref": "...", "enabled": true, "num": 960, "vars": {} },
    { "kind": "inline", "name": "...", "enabled": true, "num": 1000,
      "body": { "domain_suffix": ["..."], "outbound": "..." } },
    { "kind": "srs", "name": "...", "enabled": true, "num": 1010,
      "refs": ["https://.../a.srs"], "body": { "action": "reject" } }
  ],

  "vars": [
    { "name": "tun",          "value": "true" },
    { "name": "dns_strategy", "value": "prefer_ipv4" },
    ...
  ],

  "dns": {
    "strategy":                "...",   // optional fallback; source of truth — vars[]
    "final":                   "...",
    "default_domain_resolver": "...",
    "servers": [
      { "kind": "template", "tag": "...",         "enabled": true },
      { "kind": "preset",   "ref": "<pid>:<tag>", "enabled": true },
      { "kind": "user",     "tag": "...", "enabled": true,
        "body": { "type": "https", "server": "..." } }
    ],
    "rules": [
      { "kind": "preset", "ref": "<pid>", "enabled": true },
      { "kind": "user",   "enabled": true, "body": { "domain_suffix": ["..."], "server": "..." } }
    ]
  },

  "warp": [ ... ]
}
```

Top-level keys, отсутствующие в v6 (vs предыдущих ревизий):
`id` (snapshot-имя живёт в имени файла), `config_params`, `custom_rules`,
`selectable_rule_states`, `rules_library_merged`, `dns_options.independent_cache`,
`foreign_backup_extensions` (механизм провоза `extensions` в LX Backup упразднён
контрактом 0.11.0 — см. `contract/docs/BACKUP_PRINCIPLES.md` П3: состояние после
импорта неотличимо от настроенного руками, и хранить нетронутым больше нечего).

---

## 3. Детальные схемы по секциям

### 3.1 `connections.sources[i]`

Дискриминатор `type`: `subscription` (URL → пачка нод) или `server` (один URI → один outbound).

**Порядок.** Записи хранятся в порядке массива `sources[]` — это же порядок, в котором они показаны на вкладке Sources. Кнопки ↑/↓ в строке переставляют элементы слайса (схема не меняется, `id` сохраняется); новый порядок уезжает в `state.json` на ближайшем Save.

| Поле | Тип | Когда | Описание |
|------|-----|-------|----------|
| `id` | string | всегда | ULID (Crockford-base32, 26 символов). Стабильный — переживает Save/Load. Упразднённый raw-кэш называл по нему файл `bin/subscriptions/<id>.raw`. |
| `type` | string | всегда | `subscription` \| `server` \| `chain` ([SPEC 110](../SPECS/110-F-N-CHAIN_MULTIHOP/SPEC.md)). |
| `enabled` | bool | всегда | Source активен. Disabled → его outbound'ы не попадают в финальный config. |
| `label` | string | опц. | Display name (для server обязательно для UX; для subscription — fallback из `meta.profile_title`). |
| `exclude_from_global` | bool | опц. | Исключить узлы из пула Направлений. **Только чтение ([SPEC 108](../SPECS/108-F-N-SUBSCRIPTION_GROUP_FOLD/SPEC.md)):** свёртка выставляет флаг сама на сборке, а UI его больше не показывает. Поле остаётся ради состояний, где узлы шли мимо общего списка БЕЗ каких-либо групп — свёрткой это не выражается. |
| `url` | string | subscription | URL подписки. |
| `skip` | `[]map[string]string` | subscription | Skip-rules (имена нод которые не парсить). |
| `tag` | `{prefix, postfix, mask}` | subscription | Преобразование tag'ов нод (BL: префиксы и т.п.). `mask` overrides prefix+postfix. |
| `outbounds` | `[]OutboundConfig` | subscription | Прежние per-source группы. **С [SPEC 108](../SPECS/108-F-N-SUBSCRIPTION_GROUP_FOLD/SPEC.md) не пишутся:** группы свёрнутой подписки разворачиваются на сборке из `fold`, а записи со старыми маркерами `WIZARD:*` удаляются при загрузке. |
| `expose_group_tags_to_global` | bool | subscription | Прежний флаг [SPEC 026](../SPECS/026-F-C-WIZARD_SOURCE_EDIT_LOCAL_OUTBOUNDS/SPEC.md). **Только чтение ([SPEC 108](../SPECS/108-F-N-SUBSCRIPTION_GROUP_FOLD/SPEC.md)):** при загрузке разворачивается в `fold`, обратно не пишется. |
| `fold` | `{mode, auto}` | subscription | **[SPEC 108](../SPECS/108-F-N-SUBSCRIPTION_GROUP_FOLD/SPEC.md)** — свёртка подписки в группу. Отсутствует — не свёрнута, узлы идут в Направления по отдельности. `mode`: `select` \| `auto` \| `select_auto`. `auto` — параметры автогруппы, форма общая с `outbounds[].auto` Направления. Сами группы (`<prefix>auto`, `<prefix>select`) в состоянии НЕ хранятся: они разворачиваются на каждой сборке, поэтому смена префикса подписки переименовывает их автоматически. |
| `chain` | `{hops, …}` | chain | **[SPEC 110](../SPECS/110-F-N-CHAIN_MULTIHOP/SPEC.md)** — цепочка хопов: `hops` (позиции в порядке ПАКЕТА), `interrupt_exist_connections` ([SPEC 124](../SPECS/124-F-N-CHAIN_RUNTIME_DIAG/SPEC.md), только `true`), `rewrite`; `idle_timeout`, `strip_evasion`, `strip` сняты [SPEC 189](../SPECS/189-F-N-CHAIN_DETOUR_REWRITE/SPEC.md) (ядро с [SPEC 165](../SPECS/165-B-C-MACHINE_REFRESH_PERSISTS_TO_LOCAL_STATE/SPEC.md) их отвергает) и при загрузке отбрасываются. Только у `type: chain`; у такого источника нет ни `url`, ни `uri`. Материализуется в ОДИН узел типа `chain`, тег которого берётся из `label`. Цепочка описывает МАРШРУТ, а Направление — выбор между маршрутами, поэтому она источник, а не Направление; в Направления она попадает узлом, наравне с серверами подписки. |
| `update` | `{interval_hours, auto_refresh}` | subscription | Per-source override default reload interval. |
| `max_nodes` | int | subscription | Per-source override `defaults.max_nodes`. |
| `meta` | `SubscriptionMeta` | subscription | Runtime данные (см. ниже), заполняется Update'ом. |
| `uri` | string | server | vless:// / vmess:// / wireguard:// / etc. — один сервер. |

**JSON example — subscription source:**
```jsonc
{
  "id": "01KQCTRQBSSF0CCYFD2WWTVY9R",
  "type": "subscription",
  "enabled": true,
  "url": "https://example.com/sub.txt",
  "tag": { "prefix": "BL:" },
  // Свёрнута в селектор с автогруппой: в Направления приезжает одна запись
  // BL:select, внутри неё умолчанием стоит BL:auto. Обе группы создаются на
  // сборке — в состоянии их нет.
  "fold": {
    "mode": "select_auto",
    "auto": { "interval": "5m", "tolerance": 100 }
  },
  "update": { "interval_hours": 4, "auto_refresh": true },
  "max_nodes": 3000,
  "meta": {
    "profile_title": "My VPN Pack",
    "url_at_fetch": "https://example.com/sub.txt",
    "last_fetched_at": "2026-05-24T13:56:25Z",
    "last_status": "ok",
    "http_status_code": 200,
    "raw_body_bytes": 46318,
    "nodes_count_fetched": 148,
    "userinfo": { "upload_bytes": 0, "download_bytes": 1024000, "total_bytes": 107374182400, "expire_unix": 1735689600 },
    "preview_nodes": [ "vless://...", "ss://...", "..." ]
  }
}
```

**JSON example — server source:**
```jsonc
{
  "id": "01KQCXYZ...",
  "type": "server",
  "enabled": true,
  "label": "My direct server",
  "uri": "vless://uuid@host:443?type=tcp&security=reality&pbk=...#MyServer"
}
```

**Drilldown — поле `meta` (subscription runtime данные):**

| Поле | Описание |
|------|----------|
| `profile_title` | Из `subscription-profile-title` header или inline `#profile_title:` в первой строке body. |
| `profile_update_interval_hours`, `support_url`, `profile_web_page_url`, `content_disposition_filename` | Headers (response + inline body). |
| `userinfo` | `{upload_bytes, download_bytes, total_bytes, expire_unix}` — раскрытый `subscription-userinfo` header (V2Board/Xboard). |
| `url_at_fetch`, `last_fetched_at`, `last_status`, `error_count`, `last_error_msg`, `http_status_code`, `raw_body_bytes` | Fetch history. |
| `nodes_count_fetched`, `truncated`, `preview_nodes` | Результат парсинга. `truncated` = обрезали по `max_nodes`. |

**Цепочка хопов (`type: chain`, [SPEC 110](../SPECS/110-F-N-CHAIN_MULTIHOP/SPEC.md)).** `hops` перечисляет позиции в
порядке ПАКЕТА: первая — ближайший к вам хоп, последняя — та, чей адрес
видит цель. У `detour` порядок обратный («кто через кого»), и перепутать их
значит собрать работающий, но не тот маршрут. Позицией может быть узел,
группа подписки, Направление, служебный тег шаблона или другая цепочка.

Цепочка становится узлом ПОСЛЕ загрузки всех источников: её позиции
ссылаются на теги, окончательные только тогда (префиксы подписок,
уникализация дублей). Для остального лаунчера она обычный узел — попадает в
пул, ловится фильтрами Направлений, переключается в Clash API.

Ядро отвергает конфиг ЦЕЛИКОМ, если цепочка нарушает его условия, поэтому
они проверяются до эмиссии: минимум две позиции, ни одной пустой, без
ссылки на саму себя и без повторов. Позиция, не найденная среди узлов и
Направлений, убирает цепочку **целиком**: маршрут без хопа — это другой
маршрут.

Циклы исключены двумя разными способами: цепочка ссылается только на
цепочку, объявленную ВЫШЕ по списку источников (ссылки вперёд отвергаются),
а Направление не берёт в состав цепочку, которая через это же Направление
проходит — транзитивно.

`strip` снимает у звеньев односторонние приёмы обхода DPI; каталог закрыт
(`tls.fragment`, `multiplex.padding`, `xhttp.padding`, `tls.utls`),
неизвестный ключ — ошибка старта. `tls.utls` по умолчанию НЕ снимается и на
узлах с `reality` сниматься не должен: `sing-box check` этого не ловит —
конфиг проходит проверку и падает при запуске.

Ядро, собранное без `with_lx_chain`, типа не знает. Лаунчер проверяет теги
сборки заранее: неподдержанная цепочка не становится узлом вовсе — её
просто нет в пуле, как у выключенного источника, — а причина попадает в лог
и в строку источника.

---

### 3.2 `connections.outbounds[i]` — `OutboundConfig`

Top-level entry в global outbounds. **[SPEC 058-R-N](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md)** делит entries на два класса
по форме хранения:

- **Direct** — self-contained body живёт целиком в state. Поле `ref` отсутствует
  (`omitempty`). Юзерские outbounds, никуда не ссылающиеся — full ownership, Edit
  пишет body напрямую, никакого USER patch.
- **Referenced** — body живёт снаружи (в template или preset), в state только
  `tag + ref + updates[]`. Body-поля (`type`, `options`, `filters`, `addOutbounds`,
  …) **не пишутся** — `omitempty` на всех. Sync function strip'ает body при
  любом проходе для thin shape invariant.

Для referenced entries `ref` принимает одно из:
- `#TEMPLATE#` (константа `configtypes.RefTemplate`) — body live из
  `template.parser_config.outbounds[tag]`
- `<preset_id>` — body live из `template.presets[id].outbounds[mode=add]`

USER edit поверх referenced хранится как **field-level diff** в `updates[]`
с `ref="#USER#"` (константа `configtypes.RefUser`) — это патч поверх referenced,
не отдельный класс entry. Один на outbound, всегда последний в `updates[]`,
replace-not-append на каждый Save.

#### Sentinel constants

```go
// core/config/configtypes/types.go
const (
    RefTemplate = "#TEMPLATE#" // только в state.outbounds[].ref
    RefUser     = "#USER#"     // только в state.outbounds[].updates[].ref
)
```

Любое другое непустое `ref` интерпретируется как preset ID. Validation по
позиции:

| Позиция | Допустимо | Reject |
|---|---|---|
| `outbounds[].ref` (entry-level) | `""` / `#TEMPLATE#` / `<preset_id>` | `#USER#` (patch-level), мусор |
| `outbounds[].updates[].ref` (patch-level) | `#USER#` / `<preset_id>` | `""`, `#TEMPLATE#` |

Preset.id regex `^[a-z0-9_-]+$` by construction не пересекается с UPPERCASE+`#`
константами — collision невозможна. `sanitizeOutboundRefs` в `core/state/load_normalize.go`
дропает entries с невалидным `ref` на load.

#### Schema

| Поле | Тип | Описание |
|------|-----|----------|
| `tag` | string | Display tag, уникальный в рамках global outbounds. |
| `type` | string (**omitempty**) | sing-box type. Только в direct entries — у referenced пусто (body live из template/preset). |
| `options` | `map[string]interface{}` (omitempty) | sing-box options. Только в direct / USER patch. |
| `filters` | `map[string]interface{}` (omitempty) | UI/build-only: regex-фильтры по tag нод. |
| `addOutbounds` | `[]string` (omitempty) | UI/build-only: union с подходящими по filter нодами. |
| `preferredDefault` | `map[string]interface{}` (omitempty) | UI/build-only: метаданные default. |
| `comment` | string (omitempty) | UI/build-only: comment-prefix `// <comment>\n`. |
| `required` | bool (omitempty) | **[SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md).** Top-level флаг (раньше был в `wizard.required`). Template-level marker — UI lock Del. Источник истины — template; в state приходит миграцией legacy `wizard.required`. |
| `ref` | string (omitempty) | **[SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md).** `""` (direct) / `#TEMPLATE#` (referenced template) / `<preset_id>` (referenced preset add). |
| `updates` | `[]OutboundUpdate` (omitempty) | Стек patches: preset patches в rule order + опц. USER patch (всегда последний). |

**Удалено по [SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md):** поле `wizard interface{}` (раньше держало `{hide}` /
`{required}` map). `required` стал отдельным top-level `bool`; `hide`
не используется в state shape (template-only).

**`OutboundUpdate{ref, patch}`** — одна запись в `updates[]`:

| Поле | Тип | Описание |
|------|-----|----------|
| `ref` | string | `<preset_id>` (preset patch) или `#USER#` (user diff). |
| `patch` | `map[string]interface{}` | Поля для merge (filters / options / addOutbounds / preferredDefault / comment). `tag` и `type` immutable, не в patch'е. |

Merge semantics (`core/build/resolve_outbounds.go::applyOutboundUpdatePatch`
→ `core/build/preset_outbounds.go::applyOutboundUpdate`; diff —
`core/build/outbound_diff.go::OutboundFieldDiff`):
- `filters` — full replace если в patch
- `options.*` — per-key replace (не глубокий merge)
- `addOutbounds` — union с base (`unionStringList`), только если patch непустой
- `preferredDefault`, `comment` — replace

**Псевдо-поле `required` vs реальное:**
- В **template** — source of truth, читается live на каждый UI render.
- В **state** — теперь персистится (см. таблицу выше), но из template же
  и наполняется на миграции/sync. Изменение в template на следующем
  load корректно отразится в UI.

#### JSON examples — direct vs referenced

```jsonc
// 1. (direct) Self-contained — поля inline, ref отсутствует.
{
  "tag": "myProxy",
  "type": "selector",
  "options": { "default": "direct-out" },
  "addOutbounds": ["direct-out"]
}

// 2. (referenced, template) Чисто template-derived, юзер ничего не правил.
// Body на render берётся из template.parser_config.outbounds["auto-proxy-out"].
{ "tag": "auto-proxy-out", "ref": "#TEMPLATE#" }

// 3. (referenced, template) Template-derived с preset patches + USER patch.
// Финальный body = template + apply updates[] в order (USER всегда последний).
{
  "tag": "proxy-out",
  "ref": "#TEMPLATE#",
  "updates": [
    { "ref": "russian",   "patch": { "filters": { "tag": "!/(🇷🇺)/i" } } },
    { "ref": "ru-inside", "patch": { "filters": { "tag": "!/(🇷🇺)/i" }, "addOutbounds": ["ru-inside-out"] } },
    { "ref": "#USER#",    "patch": { "comment": "my custom" } }
  ]
}

// 4. (referenced, preset) Preset add — body live из template.presets["russian"].outbounds[mode=add].
// На disable preset "russian" → Sync удаляет entry. Без USER patch.
{ "tag": "ru VPN 🇷🇺", "ref": "russian" }

// 5. (referenced, preset) Preset add с USER patch — юзер открыл Edit и поправил addOutbounds.
{
  "tag": "ru VPN 🇷🇺",
  "ref": "russian",
  "updates": [
    { "ref": "#USER#", "patch": { "addOutbounds": ["direct-out", "myProxy"] } }
  ]
}
```

### 3.3 `connections.defaults`

| Поле | Тип | Default | Описание |
|------|-----|---------|----------|
| `reload` | string | `"4h"` | Default reload interval подписок (per-source override через `Source.Update.IntervalHours`). |
| `max_nodes` | int | `3000` | Default cap нод на subscription (per-source override через `Source.MaxNodes`). |

**JSON example:**
```jsonc
{ "reload": "4h", "max_nodes": 3000 }
```

### 3.4 `rules[i]` — `v6.Rule` ([SPEC 053](../SPECS/053-F-N-PRESET_BUNDLES/SPEC.md))

Дискриминатор `kind`: `preset` / `inline` / `srs`. Один упорядоченный массив; порядок = порядок эмита в `config.json::route.rules[]`.

| Поле | Тип | Когда | Описание |
|------|-----|-------|----------|
| `kind` | string | всегда | Discriminator: `preset` \| `inline` \| `srs`. |
| `id` | string | необязательно | Метаданные другой стороны (LxBox). Лаунчер их не генерирует и не читает — провозит без потерь. |
| `ref` | string | `kind=preset` | Ссылка на `template.presets[].id`. |
| `name` | string | `kind=inline` \| `srs` | Отображаемое имя. Источник `StableRuleID` — та же строка, что до v8 лежала в `body.name`. |
| `enabled` | bool | всегда | Общий toggle. |
| `num` | int | необязательно | Позиция на разреженной оси порядка ([SPEC 106](../SPECS/106-F-C-PRESET_MODEL_UNIFICATION/SPEC.md); до v8 — `order_num`). Нет ключа = правило не размечено, номер раздаёт `MarkRuleOrder` при ближайшей загрузке. |
| `refs` | string[] | старая форма, только чтение | До v9 — ссылки наборов правила (`http(s)://` или `file://`). С v9 живут в `body.refs` простого правила (ниже); `refs` записи при загрузке поднимается в корень тела и не пишется. |
| `vars` | object | `kind=preset` | Значения переменных пресета (до v8 — `body.vars`) — **только diff** от template-дефолтов. Пустая карта = всё дефолтное. Bump'нули template → юзер автоматически получает новые дефолты для var'ов, которые не трогал. |
| `srs_mode`, `update_interval_hours`, `download_detour` | string, int, string | `kind=srs` \| `preset`, необязательно | Настройки наборов правила ([SPEC 185](../SPECS/185-F-O-SRS_AUTO_UPDATE/SPEC.md)): кто качает наборы (`local` — лаунчер, `remote` — ядро), период обновления в часах (`0` — не обновлять) и выход, через который ядро качает в режиме remote. Нет поля — общее значение (переменные шаблона `srs_mode`, `srs_update_interval_hours`, `srs_download_detour`). |
| `body` | raw JSON | `kind=inline` \| `srs` | **Правило sing-box как есть**, деревом условий: простое правило (условия) или `type: logical` с `mode: and \| or`, `rules[]`, `invert`, вложенность не ограничена. Цель — `"outbound": "<tag>"` либо `"action": "reject"` (+ `"method": "drop"`) — только у корня. Простое правило может нести `refs` (свои ссылки наборов). У записи пресета тела нет — правило живёт в шаблоне. |

**`kind` выводится** (с v9): `srs`, если хоть в одном простом правиле дерева
есть `refs`, иначе `inline`. Правило с группами условий хранится как
`logical and`: первым — обычные условия, следом каждая группа; одна группа без
других условий — сама группа.

**Теги наборов — от имени правила** (контракт §6.13, [SPEC 188](../SPECS/188-F-C-RULE_CONDITIONS_TREE/SPEC.md)). Сборка обходит
дерево: каждая ссылка `refs` — запись `rule_set`, а доменные и адресные ключи
простого правила со ссылками (`domain*`, `ip_cidr`) уходят в его собственный
inline-набор. Теги: `B` — имя правила с обрезанными краями (пустое — `unnamed`),
одинаковые имена по оси разводятся `B (2)`, `B (3)`, …; каждая ссылка —
`B:<stem>`, stem — имя файла из пути ссылки без `.srs` / `.json` (контракт
1.1.182: `Ai:geosite-google`); две ссылки правила с одним stem — `B:<stem>-<h8>`
у обеих (h8 — первые 8 hex sha256 ссылки), ссылка без имени файла — `B:<h8>`;
inline-набор корня — сам `B`, листа дерева — `B:inline:<путь>`. Выпущенное
правило получает `rule_set: [рукописные…, ссылки…, inline]`. Прежние теги
(`user:<id>` / `user:<id>:N` и промежуточные `B`, `B:<h8>`, `B:inline`)
рукописный `rule_set` внутри тел правил и своих DNS-правил переписывается при
первой загрузке; в шаблоне — править вручную. Рукописный `rule_set` на невыпущенный набор
снимает правило, а не роняет ядро. Имя файла копии — от ссылки, не от тега:
ничего не перекачивается.

**Кто читает и кто пишет тело.** Читатель один — `DecodeBody()`: он отдаёт *вид*
(`PresetBody` / `InlineBody` / `SrsBody`), собранный из полей записи и тела, где
`Outbound` вычисляется из тела (`action: reject` → `"reject"`, `+ method: drop` →
`"drop"`, иначе `body.outbound`). Пишут тело только `NewPresetRule` /
`NewInlineRule` / `NewSrsRule` и `(*Rule).SetOutbound`, который переписывает цель,
не трогая остальные ключи и их порядок.

**JSON examples — три kind'а:**
```jsonc
// 1. Preset-ref правило (вся семантика в template.presets["russian"])
{
  "kind": "preset",
  "ref": "russian",
  "enabled": true,
  "num": 960,
  "vars": { "out": "proxy-out" }   // только переопределённые vars; тела нет
}

// 2. Inline user rule — тело есть само правило sing-box
{
  "kind": "inline",
  "name": "BitTorrent direct",
  "enabled": true,
  "num": 1000,
  "body": {
    "protocol": "bittorrent",
    "outbound": "direct-out"
  }
}

// 3. Правило с наборами — ссылки внутри тела, рядом с другими условиями
{
  "kind": "srs",                       // выводится: в дереве есть refs
  "name": "Streaming",
  "enabled": true,
  "num": 1010,
  "body": {
    "refs": ["https://example.com/netflix.srs"],   // тег "Streaming:netflix", `rule_set` вписывает сборка
    "domain_suffix": ["nflxvideo.net"],            // уходит в inline-набор "Streaming"
    "port": [443],
    "outbound": "direct-out"
  },
  "dns": { "enabled": true, "serverTag": "cf" }
}

// 4. Дерево: «порт 443 И (любое из: набор рекламы, приватный источник)»
{
  "kind": "srs",
  "name": "Ads on 443",
  "enabled": true,
  "num": 1020,
  "body": {
    "type": "logical", "mode": "and",
    "rules": [
      { "port": [443] },
      { "type": "logical", "mode": "or", "rules": [
          { "refs": ["https://example.com/oisd.srs"] },
          { "source_ip_is_private": true } ] }
    ],
    "action": "reject"
  }
}
```

### 3.5 `vars[i]`

Простой KV-список — overrides для всех template-объявленных vars.

| Поле | Тип | Описание |
|------|-----|----------|
| `name` | string | Имя из `template.vars[].name`. |
| `value` | string | User-overrides (значение всегда строка; типизация — на template-стороне через `vars[].type`). |

Типичные ключи (определяются template'ом):
- `tun` (bool-as-string: `"true"`/`"false"`) — TUN mode toggle
- `route_final` — выбор final outbound в Rules tab
- `dns_strategy`, `dns_final`, `dns_default_domain_resolver` — DNS scalars
- `clash_secret` — автогенерируемый bearer для Debug API
- Любые user-определённые в template

Записи без `name` (template `{separator: true}`) НЕ попадают в state. Сироты (имена не из текущего template) НЕ грузятся в model и НЕ пишутся обратно.

**JSON example:**
```jsonc
[
  { "name": "tun", "value": "true" },
  { "name": "route_final", "value": "proxy-out" },
  { "name": "dns_strategy", "value": "prefer_ipv4" },
  { "name": "dns_final", "value": "cloudflare_udp" },
  { "name": "dns_default_domain_resolver", "value": "cloudflare_udp" },
  { "name": "clash_secret", "value": "<auto-generated bearer>" }
]
```

### 3.6 `dns` (до v8 — `dns_options`)

| Поле | Тип | Описание |
|------|-----|----------|
| `strategy` | string (omitempty) | Fallback дубль `vars["dns_strategy"]` для in-memory. Source of truth — `vars`. На диск не пишется если == zero. |
| `final` | string (omitempty) | То же, дубль `vars["dns_final"]`. |
| `default_domain_resolver` | string (omitempty) | То же, дубль `vars["dns_default_domain_resolver"]`. |
| `servers` | `[]DNSServer` | Энтрии с `kind` discriminator (см. ниже). Список принадлежит пользователю: шаблонные серверы засеваются в него один раз ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md), ниже). |
| `rules` | `[]DNSRule` | Энтрии с `kind` discriminator. |
| `template_catalog` | `[]string` (omitempty) | **[SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md), контракт 1.1.135.** Теги `template.dns_options.servers[]`, которыми список уже засеян, в порядке шаблона. Нет поля — список ни разу не засевался (состояние до 173; первая загрузка засевает). В файле бэкапа то же поле — каталог источника. |

**`servers[i]` — `v6.DNSServer` ([SPEC 056-R-N](../SPECS/056-R-N-DNS_SCHEMA_REDESIGN/SPEC.md)):**

| Поле | Тип | Описание |
|------|-----|----------|
| `kind` | `DNSServerKind` | `template` \| `preset` \| `user`. |
| `tag` | string | Для `kind=template` (lookup ключ в `template.dns_options.servers[tag]`) и `kind=user` (display tag в финальном `config.dns.servers[].tag`). Пуст для `preset`. |
| `ref` | string | Только для `kind=preset`, формат `"<preset_id>:<local_tag>"`. Пуст для остальных. |
| `enabled` | bool | Toggle. Build pipeline пропускает entry если `false`. |
| `vars` | `map[string]string` (omitempty) | Только для `kind=template` ([SPEC 129](../SPECS/129-F-N-DNS_TEMPLATE_VARS/SPEC.md)) — значения переменных самого сервера по локальным именам его записи в шаблоне (`outbound`, `dns_ip`, …). Только объявленные имена, только значения, отличные от умолчания шаблона, хранятся подрезанными; нет ключа — «следовать шаблону». |
| `body` | `map[string]interface{}` | Только для `kind=user` — **DNS-сервер sing-box как есть** (type / server / server_port / tls / detour / ...), **без `tag`**: тег — метаданные, в эмитируемое тело его вписывает сборка. Для `template` / `preset` — nil (body резолвится из template). До v8 эти поля лежали плоско рядом с `kind`. |

**`rules[i]` — `v6.DNSRule` ([SPEC 056-R-N](../SPECS/056-R-N-DNS_SCHEMA_REDESIGN/SPEC.md)):**

| Поле | Тип | Описание |
|------|-----|----------|
| `kind` | `DNSRuleKind` | `preset` \| `user`. |
| `id` | string | Необязательные метаданные другой стороны (LxBox). Лаунчер их провозит. |
| `ref` | string | Только для `kind=preset`, формат `"<preset_id>"` (один dns_rule на preset). |
| `name` | string | Необязательное отображаемое имя. Лаунчер его не заполняет, провозит. |
| `enabled` | bool | Toggle. |
| `body` | `map[string]interface{}` | Только для `kind=user` — **DNS-правило sing-box как есть** (rule_set / server / domain_* / ip_cidr / port / network / ...), `server` внутри. nil для preset. До v8 эти поля лежали плоско рядом с `kind`. |

**Шаблонные серверы — каталог ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md)).** `template.dns_options.servers[]` —
каталог, а не список. `state.SeedDNSTemplateCatalog` дописывает запись
`{kind: template, tag, enabled: <умолчание шаблона>}` каждому тегу каталога,
которого нет в `template_catalog` (новый сервер шаблона, а при первом посеве —
все; это же миграция старых состояний), и `required`-серверу без записи, затем
выставляет `template_catalog`. Дальше тег каталога без записи `kind=template`
значит **удалён пользователем**: сборка его не эмитит, Конфигуратор не
возвращает, вкладка DNS возвращает кнопками «Добавить из шаблона» / «Вернуть все
шаблонные». `required`-серверы и удерживаемые ссылкой (`state.DNSServerHolders`)
не удаляются.

**Записи шаблона: две формы ([SPEC 109](../SPECS/109-F-N-DNS_FULL_CONFIGURATOR/SPEC.md)).** `template.dns_options.servers[]`
принимает запись в двух видах — плоском (наш) и вложенном
`{description, enabled, vars[], server{}}` (LxBox). Вложенная разворачивается
в плоскую при загрузке шаблона (`template.NormalizeDNSOptions`), поэтому в
`state.json` и в остальном коде запись всегда плоская.

Объявленные записью `vars[]` остаются при сервере ([SPEC 129](../SPECS/129-F-N-DNS_TEMPLATE_VARS/SPEC.md)):
`TemplateData.DNSServerVars[tag]` с локальными именами, а тело держит
`@outbound`, `@dns_ip`. Значения живут в записи сервера в состоянии —
`dns.servers[kind=template].vars`, той же, что едет в файле бэкапа и хранится
у мобильного приложения. Правятся в окне самого сервера, не на вкладке
Settings. Плейсхолдер тела обязан быть объявлен сервером или, расширением
лаунчера, переменной шаблона верхнего уровня; иначе шаблон не проходит
валидацию.

До [SPEC 129](../SPECS/129-F-N-DNS_TEMPLATE_VARS/SPEC.md) эти переменные склеивались в переменные шаблона с именем
`dns_<tag>_<var>` и хранились в корневых `vars[]` состояния. Такие имена
по-прежнему читаются: загрузка, сборка, экспорт и импорт переносят их в запись
сервера (при неоднозначности тега с подчёркиванием выигрывает самый длинный),
и следующая запись их уже не несёт. Значение, равное умолчанию шаблона, запись
не хранит.

**Состав группы (`type: group`) чистится на сборке.** Участник, которого нет
в итоговом списке серверов — выключен пользователем или объявлен неактивным
пресетом, — исключается из состава, а группа без участников не эмитится
вовсе. Ссылка на неэмитнутый тег роняет ВЕСЬ конфиг
(`dependency[x] not found for server[group]`), поэтому «оставить как есть»
не вариант; «включить недостающих за пользователя» — тоже: трафик пошёл бы
через серверы, которых он не выбирал.

**Удалено:**
- `independent_cache` — deprecated в sing-box 1.14.0 (cache всегда per-transport). Legacy state с этим ключом парсится без ошибок (unknown field ignored), новые saves не пишут.
- `extra_servers[]`, `extra_rules[]`, `template_servers` map — старая dev-схема [SPEC 053](../SPECS/053-F-N-PRESET_BUNDLES/SPEC.md), заменена flat-list'ом с kind discriminator ([SPEC 056-R-N](../SPECS/056-R-N-DNS_SCHEMA_REDESIGN/SPEC.md)).

**JSON example — полный `dns` блок:**
```jsonc
{
  // strategy/final/default_domain_resolver — fallback дубль; source of truth в vars[]
  // (на диск пишутся только если не zero)

  "servers": [
    // template: ссылка на template.dns_options.servers[tag="cloudflare_udp"]
    { "kind": "template", "tag": "cloudflare_udp", "enabled": true },

    // template: required entry от template'а; локально disabled юзером
    { "kind": "template", "tag": "google_doh", "enabled": false },

    // preset: bundled от russian preset, local_tag="yandex_doh"
    { "kind": "preset", "ref": "russian:yandex_doh", "enabled": true },

    // user: полностью user-defined DNS-сервер с inline body
    {
      "kind": "user",
      "tag": "my-pihole",
      "enabled": true,
      "body": { "type": "udp", "server": "192.168.1.10", "server_port": 53 }
    }
  ],

  "rules": [
    // preset: один dns_rule на preset, тело резолвится из template
    { "kind": "preset", "ref": "russian", "enabled": true },

    // user: полное sing-box dns rule body
    {
      "kind": "user",
      "enabled": true,
      "body": {
        "rule_set": "ru-domains",
        "server": "yandex_doh"
      }
    }
  ]
}
```

---

### 3.7 `connections.direction_outbounds[i]` — Направления ([SPEC 104](../SPECS/104-F-N-LAUNCHER_CHANNELS_MODEL/SPEC.md))

**Направление** — именованная цель, на которую ссылаются правила. Ссылаться
прямо на узел подписки нельзя: его тег создаётся заново при каждом
обновлении, и правило разваливалось бы само собой. На сборке Направление
материализуется в `selector` и, если включён автовыбор, в парную группу
`urltest` с именем `<tag>-auto`.

| Поле | Тип | Значение |
|------|-----|----------|
| `tag` | string | Идентификатор, на который ссылаются правила. Неизменяем после создания: переименование сломало бы все ссылки. Выдаваемые автоматически имеют вид `vpn-1`; шаблонные и пресетные — произвольные (`proxy-out`, `ru VPN 🇷🇺`). |
| `label` | string | Отображаемое имя. Пусто — показываем тег. Правится свободно: на имя никто не ссылается. |
| `disabled` | bool | Не собирается и не предлагается целью правил. Именно `disabled`, а не `enabled`: нулевое значение bool обязано означать «включено», иначе запись без ключа читалась бы выключенной. |
| `type` | string | `selector` у Направления; `urltest` — у самостоятельных auto-групп шаблона (`auto-proxy-out`) |
| `filters` | object | Отбор узлов на общем языке паттернов (`/re/i`, `!/re/i`). Форма показывает только **тело** и галку инверсии; флаг `i` пишется всегда. |
| `preferredDefault` | object | Тот же язык; первый совпавший узел становится `default` селектора. |
| `addOutbounds` | array | Дополнительные опции: `direct-out`, `block-out` и Направления, стоящие **выше** по списку. Парный `<tag>-auto` — никогда: он опция только внутри своего Направления. |
| `auto` | object \| null | Параметры двойника: `mode` (`least_test` \| `round_robin`), `url`, `interval`, `tolerance`, `idle_timeout`, `interrupt_exist_connections`, плюс `pool` / `pool_tolerance` / `sticky_hash` для round-robin. **null означает, что двойника нет вовсе.** |
| `options`, `comment`, `required`, `ref`, `updates` | | Как раньше ([SPEC 057](../SPECS/057-R-N-OUTBOUNDS_PRESET_BINDING/SPEC.md)/058): привязка к шаблону и пресетам, стек патчей. |

**Двойник не хранится.** `<tag>-auto` разворачивается на каждой сборке из
`auto`. Держать его в состоянии значило бы завести вторую сущность, которую
пользователь обязан вручную поддерживать в согласии с первой.

**Старый ключ читается бессрочно.** Состояние, записанное до [SPEC 104](../SPECS/104-F-N-LAUNCHER_CHANNELS_MODEL/SPEC.md),
хранит Направления под ключом `connections.outbounds`; при загрузке они
переносятся и обратно уже не пишутся. При наличии обоих ключей побеждает
канонический — иначе состояние, потроганное старой версией после новой,
склеило бы два набора с дублирующимися тегами.

Форма: `core/config/configtypes/types.go`. Материализация:
`core/config/direction_twins.go` и трёхпроходный генератор. Хелперы отбора:
`core/config/configtypes/direction_filter.go`.

---

## 4. Per-block storage rules

| Секция | Содержит | Источник истины | Кто пишет | Кто читает |
|--------|----------|-----------------|-----------|------------|
| `connections.sources` | Source entries (subscription URL или server URI), per-source meta (profile_title, userinfo, last_status), update spec | state | UI Sources tab (`source_tab`), Update flow (после fetch) | parser pipeline, UI dashboard, build |
| `connections.direction_outbounds` | Направления — selector/urltest entries, в т.ч. preset-bound (`ref`) и preset-patched (`updates[]`). Ключ `connections.outbounds` (до [SPEC 104](../SPECS/104-F-N-LAUNCHER_CHANNELS_MODEL/SPEC.md)) по-прежнему читается. | state | UI вкладка Направлений, `SyncOutboundsWithTemplate`, presenter `CreateStateFromModel` | build (`MergeOutboundUpdatesInPlace`; UI preview — `MergeOutboundUpdates`), UI render |
| `connections.defaults` | reload interval, max_nodes per source default | state | UI Settings/Sources | parser pipeline |
| `rules` | Routing rules через kind discriminator (preset/inline/srs) — единый упорядоченный массив | state | UI Rules tab (drag, library add, edit) | build (`MergeRouteSection` + `MergePresetsIntoRoute`), UI render |
| `vars` | Overrides для всех объявленных в template vars: tun, route_final, dns_*, clash_secret, etc. | state (значения) + template (объявления) | UI Settings tab, скрытые синхронизаторы (`SyncDNSModelToSettingsVars`) | build (`@var` substitute) |
| `dns.servers` | Entries kind=template / preset / user; body для template/preset резолвится из template, у user лежит в `body` записи | state (что включено) + template (тело) | UI DNS tab, `SyncDNSOptionsWithActivePresets`, presenter | build (`ResolveDNS` → `MergeDNSSection`), UI render |
| `dns.rules` | Entries kind=preset / user. preset = thin ref на `template.presets[].dns_rule`, у user правило лежит в `body` | state + template | UI DNS tab, lifecycle sync, presenter | build (`ResolveDNS`), UI render |

«Источник истины» = откуда берётся семантика записи. «Кто пишет» = в каких
точках кода mutates state. «Кто читает» = consumers при build/render.

---

## 5. Outbound preset/template binding lifecycle ([SPEC 057-R-N](../SPECS/057-R-N-OUTBOUNDS_PRESET_BINDING/SPEC.md) + [SPEC 058-R-N](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md))

Outbound entries в `connections.outbounds[]` живут в одной из двух форм
(см. §3.2): **direct** (body inline, ref пуст) или **referenced**
(body external, в state только `tag + ref + updates[]`). [SPEC 057](../SPECS/057-R-N-OUTBOUNDS_PRESET_BINDING/SPEC.md) ввёл
preset binding через `ref=<preset_id>`; [SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md) расширил эту же модель на
template entries через `ref=#TEMPLATE#` и formalize'нул USER edit как
field-level diff в `updates[]` с `ref=#USER#`.

### 5.1 Schema (см. §3.2 для полной таблицы)

Ключевое для lifecycle:
- `ref=""` → direct, lifecycle вручную (Edit / Del — full ownership)
- `ref=#TEMPLATE#` → referenced template, lifecycle через «Restore missing» / drop on missing tag
- `ref=<preset_id>` → referenced preset add, lifecycle через preset toggle в Rules tab
- `updates[].ref=<preset_id>` → preset mode=update patch, lifecycle через preset toggle
- `updates[].ref=#USER#` → USER diff, один на outbound, replace на каждый Save, всегда последний

### 5.2 Lifecycle: `SyncOutboundsWithActivePresets`

Единая точка добавления/удаления referenced entries. Idempotent.

Вызывается:
- На Load, в `LoadState` презентера
- На каждый preset toggle в Rules tab (через `RefreshAfterPresetToggle`)
- Перед Save в `CreateStateFromModel` — один раз, по каноническим
  `state.Directions`; Save сериализует их как есть и ничего не копирует
  обратно из легаси-представления `ParserConfig`
- В headless runtime path'ах: `buildSnapshotFromState` (`core/rebuild_snapshot.go`),
  `UpdateConfigFromSubscriptions`, `ParseAndPreview`

Семантика (см. `core/build/sync_outbounds.go`):

1. Walk `state.outbounds`, для каждого:
   - Drop preset entries (`ref=<preset_id>`) если owner preset disabled/missing
   - Strip body (`type`/`options`/`filters`/`addOutbounds`/`preferredDefault`/`comment`)
     для всех referenced entries — **thin shape invariant**
   - Direct entries (`ref=""`) не трогаем
   - Из `updates[]` drop preset patches от disabled preset; USER patch сохраняем
2. Append missing preset add entries как thin `{tag, ref: preset.id}` (body live из preset)
3. Append expected preset update patches (`mode=update`) в `updates[]` target'а
4. **Re-order `updates[]`:** preset patches в rule order (по `activeRulesOrder`),
   stale preset patches (preset disabled но patch ещё есть) после ordered, USER
   patch — всегда последний. Реализация — `reorderUpdates` в том же файле.
5. **Adopt-on-first-sync:** direct entry с tag, совпадающим с expected preset add,
   конвертируется в referenced preset (`ref=preset.id`, strip body).

Template entries (`ref=#TEMPLATE#`) в sync function **не дропаются** на missing
tag — это handled через resolver fallback на render/build (silent drop). Adding
template entries — отдельно через UI «Restore missing» button (не автоматом
в sync, чтобы юзер сам контролировал какие template tags у него в state).

### 5.3 Migration legacy state — `MigrateOutboundsToReferencedShape` ([SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md))

One-shot на первом load после апгрейда: [SPEC 057](../SPECS/057-R-N-OUTBOUNDS_PRESET_BINDING/SPEC.md) хранил template-derived
entries с пустым `ref` и snapshot'нутым body — migration переводит их в
referenced shape. См. `core/build/migrate_outbounds_spec058.go`.

Для каждого direct entry (`ref=""`):

- Если `tag` совпадает с `template.parser_config.outbounds[tag]`:
  1. `merged_base` = template body + apply активных preset `mode=update` patches
     для этого tag (важно: эти patches УЖЕ были materialized в legacy body через
     `ApplyPresetOutboundsToParserConfig`, diff'ить надо против них, а не против
     чистого template — иначе preset patches атрибутируются как USER edits)
  2. `diff = OutboundFieldDiff(ob, merged_base)`
  3. Set `ob.ref = "#TEMPLATE#"`, upsert USER patch с `diff` (если non-empty), strip body
- Иначе если `tag` совпадает с preset add — set `ref=<preset_id>` + diff против
  preset body → USER patch + strip body
- Иначе → настоящий direct entry, leave as-is

**Идемпотентно:** повторный запуск на уже мигрированном state — no-op (loop
пропускает уже-referenced entries).

**Backup:** `state.json.pre-058.bak` на первом save после migration через
`maybeBackupSPEC058` в `core/state/save.go` (по аналогии с [SPEC 053](../SPECS/053-F-N-PRESET_BUNDLES/SPEC.md)'s `.v5.bak`).
Lossless rollback гарантирован.

### 5.4 Runtime merge: `MergeOutboundUpdatesInPlace`

Native generator (`GenerateOutboundsFromParserConfig`) не знает про
`Updates` и `Ref`. Перед его вызовом build pipeline вызывает
`MergeOutboundUpdatesInPlace(parserCfg)` — walks `parserCfg.Outbounds[]`,
для каждой entry:
- **Referenced (`ref != ""`):** lookup base body из template/preset, apply
  `updates[]` стек (preset patches + USER) в order, write merged в entry
- **Direct (`ref == ""`):** apply `updates[]` (если есть) к inline body

Mutates in-place (через deep-copy на сайт-edge, model не trash'ится). UI-preview
flow разделяет unmerged (для model save) и merged (`parserConfigForGen` —
generator получает flat'нутую копию).

---

## 6. DNS preset binding lifecycle ([SPEC 056-R-N](../SPECS/056-R-N-DNS_SCHEMA_REDESIGN/SPEC.md))

Симметрично outbound binding. `dns.servers[]` и `dns.rules[]` (до v8 — `dns_options.*`)
— flat array с `kind` discriminator.

### 6.1 `dns.servers[]` — kind

| `kind` | Identity | Body |
|--------|----------|------|
| `template` | `tag` (ссылка в `template.dns_options.servers[tag]`) | резолвится из template на build/render |
| `preset` | `ref = "<preset_id>:<local_tag>"` (ссылка на `template.presets[id].dns_servers[local_tag]` + `vars` substitute) | резолвится из template + apply preset vars |
| `user` | `tag` + flat body (type/server/server_port/tls/...) — полная sing-box DNS server spec | self-contained |

Toggle `enabled` доступен для всех трёх kind'ов; edit body — только для user;
delete — только для user (template/preset управляются template'ом и preset
toggle'ом).

### 6.2 `dns.rules[]` — kind

| `kind` | Identity | Body |
|--------|----------|------|
| `preset` | `ref = "<preset_id>"` (один dns_rule на preset максимум) | резолвится из `template.presets[id].dns_rule` |
| `user` | flat body (rule_set/server/domain_*/ip_cidr/port/network/...) | self-contained |

### 6.3 Lifecycle: `SyncDNSOptionsWithActivePresets`

Единая точка lifecycle для kind=preset entries. Аналогично outbound sync.

Вызывается из presenter'а на тех же триггерах: Load, preset toggle, перед Save.
Семантика: enable preset → создаются entries `{kind:preset, ref}` для каждого
`template.presets[id].dns_servers[]` + (если есть) `dns_rule`. Default
`Enabled=true`. Disable preset → все entries с ref на этот preset удаляются.
Per-server toggle внутри активного preset (юзер может скрыть отдельный
сервер из bundle) преserve'ится при sync.

Реализация: `core/state/sync_dns.go::SyncDNSOptionsWithActivePresets`.

### 6.4 Required entries (template)

`template.dns_options.servers[]` может пометить entry как `"required": true`
(например, `local_dns_resolver` / `direct_dns_resolver`). Render показывает
галку enabled + lock на toggle/edit/del; build всегда эмитит. Флаг — template-only,
state не персистит — читается live на каждый render через
`wizardbusiness.DNSTagLocked(model, tag)`.

### 6.5 Удалённые поля (sing-box 1.14)

`independent_cache` — deprecated в sing-box 1.14 (кэш теперь всегда
per-transport). Legacy state c этим ключом парсится без ошибок (silently
dropped через `_ = raw.IndependentCache` в `legacyDevDNSToOptions`),
новые saves поле не пишут.

---

## 7. Rule preset binding lifecycle ([SPEC 053](../SPECS/053-F-N-PRESET_BUNDLES/SPEC.md))

`rules[]` — единый упорядоченный массив через `kind` discriminator.

| `kind` | Header | Body |
|--------|--------|------|
| `preset` | `{ref, enabled}` (ref = `<preset_id>`) | `{vars: {<name>: <value>, ...}}` — только diff от template defaults; пустой map = всё дефолтное |
| `inline` | `{id (ULID), enabled}` | `{name, match (sing-box match-объект), outbound (tag|"reject"|"drop")}` |
| `srs` | `{kind, name, enabled, num}` | дерево условий с `refs` внутри + `{outbound}` \| `{action}` у корня |

Order = order рендера в UI Rules tab (включая drag-reordering) = order эмита
в `config.json::route.rules[]`. Сохраняется через
`EmitStateRulesInAxisOrder(model.RuleOrder, ...)` в `CreateStateFromModel` после
`ReconcileRuleOrder`; `CarryRuleMetadata` сохраняет метаданные существующих
записей, результат пишется в `state.Rules`.

Match-поля и rule_set'ы для kind=preset живут **в template** — bump
`RequiredTemplateRef` → юзеры автоматически получают новые match-поля.
Body хранит только diff vars; пустой `vars: {}` = preset на template defaults.

См. `core/state/rule_types.go` (DecodeBody dispatcher) +
`core/build/preset_expand.go` (build-time substitute + tag-prefix).

---

## 8. Data flow

### 8.1 Load: `state.json` → model

```
disk: bin/wizard_states/state.json
        │
        ▼
core/state.Load(path)
        │   probe meta.version  →  parseV8 (v7: migrateV7DocToV8 → parseV8;
        │     v2–v6: parseV6Legacy / parseV5Legacy / parseLegacyAndMigrate)
        │   legacyDevDNSToOptions if старый dev-shape `dns.{template_servers,extras}`
        │   sanitizeOutboundRefs (SPEC 058: reject невалидные ref по позиции)
        ▼
state.State{Sources, Directions, Rules, DNS, Vars, ...}
        │
        ▼
presenter.LoadState(stateFile)
        │   restoreParserConfig (legacy view)
        │   restoreConfigParams + restoreDNS
        │   ApplyRulesLibraryMigration (legacy v3→v5 idempotent)
        │   restoreCustomRules + restorePresetRefs (kind=preset)
        │   MigrateOutboundsToReferencedShape (SPEC 058: direct→referenced + USER patch, idempotent)
        │   SyncOutboundsWithActivePresets(model.GlobalOutbounds)   ← adopt-on-first-sync + strip referenced body
        │   RefreshDerivedParserConfig
        ▼
model.WizardModel  (Sources, GlobalOutbounds, CustomRules, PresetRefs,
                    DNSServers, DNSRulesText, SettingsVars, RuleOrder)
        │
        ▼
SyncModelToGUI + RefreshOutboundOptions
```

### 8.2 Save: model → `state.json`

```
model.WizardModel
        │
        ▼
presenter.CreateStateFromModel(comment, id)
        │   SyncGUIToModel
        │   build WizardStateFile (канонические Sources / Directions; ParserConfig пуст)
        │   ReconcileRuleOrder + EmitStateRulesInAxisOrder + CarryRuleMetadata  → state.Rules
        │   ReconcileDNSRuleOrder + SyncDNSByOrderToState                  → state.DNS
        │   state.SyncDNSOptionsWithActivePresets(state.Rules, &state.DNS, presets)
        │   applyPresetEnabledOverrides (UI toggle → entry.Enabled)
        │   build.SyncOutboundsWithTemplate(state.Rules, &state.Directions, …)  ◄── один раз, только canonical
        ▼
state.State.Save(path)
        │   maybeBackupSPEC058 (SPEC 058: .pre-058.bak на первом save после migration)
        │   marshalDisk (единственная форма записи: meta.version = 10; старые формы — только чтение)
        │   keepPreV9File (копия файла схемы ниже v10 перед первой перезаписью в v10)
        │   atomic write (.tmp + Rename) + fsync
        ▼
disk: bin/wizard_states/state.json
```

Обратного синка на Save нет: `ParserConfig` — read-only проекция, которую
заполняет Load (`syncLegacyFromCanonical`); Save её не читает, и стеки
`updates[]`, вычисленные на `state.Directions`, уходят на диск без изменений.

### 8.3 Build/Emit: state → `bin/config.json`

```
state.State (после Load или после CreateStateFromModel)
        │
        ▼
core/build (entry: BuildConfig)
        │   ResolveDNS(state, template, vars)        ◄── pure func
        │   ResolveRoute(state, template, vars)      ◄── pure func
        │   MergeOutboundUpdatesInPlace(parserCfg)   ◄── материализует Updates[] (preset + USER patches) в body для generator'а
        │   GenerateOutboundsFromParserConfig
        │   MergeDNSSection + MergeRouteSection
        │   MergePresetsIntoRoute (per-preset expand: substitute + tag prefix)
        ▼
disk: bin/config.json (sing-box-compatible)
```

Resolve* функции — single source of truth для UI и build (нет divergence
между preview и финальным config).

---

## 9. Required vs preset-locked entries

Три класса entries в UI с разной семантикой управления:

| Класс | Где маркер | Толкование | UI controls |
|-------|------------|------------|-------------|
| **Required (template)** | `template.*.entries[].required = true`. Для outbounds: top-level `required bool` в state ([SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md), наполняется из template на load/sync); для DNS — live read из template на render. | Mandatory entry — нельзя toggle/del. Body editable через USER patch (referenced) или inline (direct). | Reset (clear USER patch, откат к template defaults), Edit. **Del не рендерится.** |
| **Referenced template** ([SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md)) | `ref == "#TEMPLATE#"` | Body live из `template.parser_config.outbounds[tag]`. Юзер может наложить USER patch через Edit (field-level diff в `updates[]`). | Edit (открывает merged_base view, Save вычисляет diff), Reset (clear USER patch — disabled если patch отсутствует), Del (удаляет entry — восстанавливается через «Restore missing») |
| **Preset-locked** | `entry.ref` = `<preset_id>` (для outbounds) или `kind=preset` (для DNS/rules) | Entry создан preset'ом, body резолвится из template/preset. | Toggle enabled (юзер может скрыть отдельный bundle item), View (read-only modal) либо Edit с USER patch. **Del не рендерится** — lifecycle через preset toggle в Rules tab. |
| **Direct** | `ref == ""` (поле отсутствует) + tag отсутствует в template/preset | Полный контроль, self-contained body. | Toggle, Edit (пишет body напрямую, никакого USER patch), Up/Down, Del |

«Required» — про **lock на удаление**; «preset-locked» — про **lock на edit body**;
«referenced template» — promote'нутый класс ([SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md)), где edit идёт через USER
patch поверх template body, что даёт template auto-upgrade автоматически.

---

## 10. Миграции

| From → To | Что мигрирует | Backup |
|-----------|---------------|--------|
| v2/v3/v4 → v5 | `selectable_rule_states` + `custom_rules` → единый `custom_rules[]` (rules library merge); `parser_config` wrapped → simplified; `enable_tun_macos` → `vars["tun"]`; `route.default_domain_resolver` → `vars["dns_default_domain_resolver"]` | нет (in-memory; пишется v5 при первом Save) |
| v5 → v6 | `custom_rules[]` → `rules[]` (kind=inline/srs derive из rule_set type); `dns_options.servers/rules` legacy → `dns_options.servers/rules` flat kind discriminator; meta bump | **`state.json.v5.bak`** на первом upgrade (когда появляется хотя бы один kind=preset rule) |
| v6 dev-shape → v6 flat | `dns.{template_servers, extra_servers, extra_rules}` ([SPEC 053](../SPECS/053-F-N-PRESET_BUNDLES/SPEC.md) промежуточный shape) → `dns_options.servers[]/rules[]` flat ([SPEC 056-R-N](../SPECS/056-R-N-DNS_SCHEMA_REDESIGN/SPEC.md)) | нет (lossless, dev-only, не релизился) |
| [SPEC 057](../SPECS/057-R-N-OUTBOUNDS_PRESET_BINDING/SPEC.md) outbounds → [SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md) | Direct entries с full body, совпадающим по `tag` с template/preset → referenced thin entries (`ref=#TEMPLATE#` / `ref=<preset_id>`) + USER patch с field-level diff против merged_base. Идемпотентно, lossless. Также: legacy `wizard.required` map → top-level `required bool`; поле `wizard interface{}` удалено из struct. | **`state.json.pre-058.bak`** на первом save после migration |
| sing-box 1.14 | `dns_options.independent_cache` silently dropped (legacy state читается, новый не пишется) | нет |
| v6 → v7 | источники на верхний уровень, контейнеры с `nodes[]`, ссылки как `{folder_id, tag}`, `enabled` на самом узле ([SPEC 118](../SPECS/118-F-N-STATE_V7/SPEC.md)) | **`state.json.v6.bak`** перед первой записью v7 |
| v7 → v8 | Одно пространство имён ([SPEC 127](../SPECS/127-F-N-ONE_NAMESPACE_V8/SPEC.md)): правила — `order_num` → `num`, `name` / `refs[]` / `vars` из тела на уровень записи, `body` = само правило sing-box (цель как `outbound` \| `action`); DNS — плоское тело в `body`, `tag` остаётся снаружи; корень `dns_options` → `dns`, `warp_accounts` → `warp`; `sections` узлов — по тем же правилам. Проход идёт по сырому документу, поэтому ключи матчеров и их порядок доживают байт-в-байт. | **`state.json.v7.bak`** перед первой записью v8 |
| v8 → v9 | [SPEC 188](../SPECS/188-F-C-RULE_CONDITIONS_TREE/SPEC.md): `refs` записи → `body.refs` корневого простого правила (корень `logical` оборачивается в `and`); `meta.schema` — объект `{name: "sources_v9", min_reader: 9}`; рукописные ссылки `rule_set` на старые теги `user:<id>` в телах правил → теги от имени правила. | **`state.json.v8.bak`** при первом сохранении v9 |
| Версия IP не навязывается ([SPEC 210](../SPECS/210-F-N-IP_VERSION_NOT_FORCED_BY_DEFAULT/SPEC.md)) | Разово, при загрузке файла без `ip_version_not_forced` в `meta.migrations` (необязательный список; Save всегда пишет все известные ему переводы, версия схемы не меняется): `dns_strategy` / `resolve_strategy` / `dns.strategy`, равные `prefer_ipv4` (при любом `ipv6_enabled`) или `ipv4_only` при выключенном либо отсутствующем IPv6, становятся «не задано» — `dns_strategy` явной пустой строкой (так пишет вкладка DNS, и дубль `dns.strategy` не встаёт на её место), остальные снятием ключа; `ipv6_enabled=false` снимается — умолчание теперь `true`. Иные значения остаются. Файл, уже отмеченный `ip_version_not_forced` первой версией (она оставляла `prefer_ipv4` при выключенном IPv6), получает только шаг про `prefer_ipv4` с отметкой `ip_version_prefer_ipv4_unset`. В памяти до ближайшего Save; импорт бэкапа через перевод не проходит. | нет |
| Стратегия resolve в пресете Traffic Processing (контракт 1.1.220) | При каждой загрузке, после перевода версии IP: корневая `resolve_strategy` (в шаблоне больше не объявлена; терпимая форма чтения) снимается, а непустое значение переезжает в `vars.resolve_strategy` записи пресета `traffic-processing`, если у записи своего нет. Импорт бэкапа делает то же с корневым значением файла, предварительно читая `prefer_ipv4`, а также `ipv4_only` при выключенном или отсутствующем в файле `ipv6_enabled`, как «не задано». Save и экспорт корневое имя не пишут. | нет |

Save всегда пишет текущую форму — сегодня v9 ([SPEC 060](../SPECS/060-R-N-STATE_NAMESPACE_COLLAPSE/SPEC.md) давно убрал dual write
path). Любой более старый файл читается своим парсером, мигрирует по цепочке
v5 → v6 → v7 → v8 → v9 и переписывается ближайшим Save; лежавший на диске файл
остаётся рядом как `.bak` своей версии.

---

## 11. Где лежит реализация

| Файл | Что |
|------|-----|
| `core/state/load_router.go` | `Load` / `Parse` / `parseWithContext` (определяет версию схемы и передаёт разбор парсеру этой версии) |
| `core/state/load_v6.go` | `parseV6Legacy` / `legacyDevDNSToOptions` |
| `core/state/load_v5.go` | `parseV5Legacy` |
| `core/state/load_v2_v3_v4.go` | `parseLegacyAndMigrate` |
| `core/state/load_normalize.go` | `sanitizeOutboundRefs` ([SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md): drops entries с невалидным `ref` по позиции) |
| `core/state/save.go` | `Save` / `marshalDisk` (единственная форма записи, `meta.version = 10`) / `keepPreV9File` (копия `.vN.bak` перед первой перезаписью в v10) / `maybeBackupSPEC058` ([SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md): `.pre-058.bak` на первом save после referenced-shape migration) |
| `core/state/sync_to_legacy.go` | `syncLegacyFromCanonical` (при загрузке заполняет read-only легаси-проекцию `ParserConfig.Proxies` из canonical-источников) |
| `core/state/disk_v6.go` | `diskStateV6` (private write-shape) + `MetaSection` + `SchemaVersionV6` |
| `core/state/disk_v8.go` | `diskStateV8` (текущая форма записи: `meta`, `sources`, `directions`, `rules`, `vars`, `dns`, `warp`) + `SchemaVersionV8` / `SchemaNameV8` + `parseV8` |
| `core/state/migration_v7_to_v8.go` | `migrateV7DocToV8` — проход v7 → v8 по **сырому документу** ([SPEC 127](../SPECS/127-F-N-ONE_NAMESPACE_V8/SPEC.md)) |
| `core/state/rule_types.go` | `Rule` + виды `PresetBody`/`InlineBody`/`SrsBody` + `DecodeBody` (единственный читатель) + `NewPresetRule`/`NewInlineRule`/`NewSrsRule`/`SetOutbound` (единственные писатели) |
| `core/state/dns_options.go` | `DNSServer` + `DNSRule` — обычные struct-теги, объект sing-box в `body` (плоские `MarshalJSON`/`UnmarshalJSON` v6/v7 удалены в v8) |
| `core/state/sync_dns.go` | `SyncDNSOptionsWithActivePresets` |
| `core/state/migration_v5_to_v6.go` | `migrateV5ToV6` (private helper) + `isV5`/`isV6` detection |
| `core/state/legacy_migration.go` | `migrateV4ToV5` (private) + `IDGenerator` |
| `core/state/legacy_v4.go` | `v4File` (private) + `parseV4File` |
| `core/state/legacy_types.go` | `LegacyDNSOptionsV5` (для backward-compat parse path и UI `PersistedDNSState`) |
| `core/state/connections.go` | `ConnectionsSection`/`Source`/`Defaults`/`TagSpec`/`SubscriptionMeta`/`UserInfo` |
| `core/state/migration_raw_cache.go` | `readLegacyRawBody` / `legacyRawPath` — только чтение упразднённого raw-кэша подписок, нужно лишь миграции v6 → v7 |
| `core/state/ulid.go` | `MakeULID` |
| `core/build/sync_outbounds.go` | `SyncOutboundsWithActivePresets` (lifecycle) + `stripReferencedBody` + `reorderUpdates` + `outboundConfigToPatchMap` |
| `core/build/migrate_outbounds_spec058.go` | **[SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md).** `MigrateOutboundsToReferencedShape` — one-shot direct→referenced + USER patch на первом load |
| `core/build/outbound_diff.go` | **[SPEC 058](../SPECS/058-R-N-STATE_AS_TEMPLATE_DIFF/SPEC.md).** `OutboundFieldDiff` (field-level diff против merged_base) + `UpsertUserPatch` |
| `core/build/resolve_outbounds.go` | `resolveBaseBody` (учитывает `ref` для base lookup) + `MergeOutboundUpdates` / `MergeOutboundUpdatesInPlace` (runtime helpers) + `applyUpdatesToBase` + `applyOutboundUpdatePatch` (map-patch → `preset_outbounds.go::applyOutboundUpdate`) |
| `core/build/resolve_dns.go` | `ResolveDNS` (pure DNS view для UI + build) |
| `core/build/resolve_route.go` | `ResolveRoute` (pure route view) |
| `core/template/loader.go` | `LoadTemplateData` + `TemplateData` struct |
| `core/template/preset_types.go` | Preset / PresetVar / PresetRuleSet / PresetDNSServer / PresetOutbound |
| `ui/configurator/presentation/presenter_state.go` | `LoadState` + `CreateStateFromModel` (entry points для save/load) |
| `ui/configurator/presentation/presenter_sync.go` | `RefreshAfterPresetToggle` (presenter-level eager sync после Rules toggle) |

См. также: [TEMPLATE_REFERENCE.md](TEMPLATE_REFERENCE.md) — что лежит в
`wizard_template.json` и куда оно попадает в state/runtime/UI.
[DATA_FLOW.md](DATA_FLOW.md) — расширенные диаграммы load/save/build/toggle.
[WIZARD_TEMPLATE.md](WIZARD_TEMPLATE.md) — справочник по синтаксису
template'ов (формат preset'ов, vars, substitute, if/if_or).
