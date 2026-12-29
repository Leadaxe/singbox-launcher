# Состояние визарда (state.json)

**🌐 Язык**: [English](WIZARD_STATE.md) | Русский

`state.json` хранит всё, что пользователь настроил в Конфигураторе: источники,
Направления, правила, переменные шаблона, DNS. Из него и из шаблона лаунчер
собирает `config.json`. Документ описывает схему v10 — единственную форму,
которую лаунчер пишет: какие записи есть в файле, что значат их поля, как
читаются старые файлы.

Для всего файла верны три свойства:

- **Запись — это метаданные приложения плюс `body`**, а `body` — объект sing-box
  как есть ([SPEC 127](../SPECS/127-F-C-ONE_NAMESPACE_V8/SPEC.md)). Файл бэкапа состоит из таких же записей:
  [ONE_NAMESPACE.md](../contract/docs/ONE_NAMESPACE.md), [BACKUP.md](../contract/docs/BACKUP.md).
- **Записи одного списка различает `kind`.** Незнакомый `kind` в `sources[]` или
  в `nodes[]` контейнера отвергает весь файл: его написала более новая сборка.
- **Пришедшее из шаблона хранится ссылкой**, а не копией: новый шаблон доходит до
  пользователя без правки состояния.

---

## 1. Файлы и раскладка

Пути даны от каталога данных (`DataDir`). Где он на каждой платформе —
[ARCHITECTURE.ru.md](ARCHITECTURE.ru.md), §7a; запущенная программа показывает его в
Settings → Storage.

**Эта машина:**

- `bin/wizard_states/state.json` — текущее состояние. Его открывает Конфигуратор
  и читает каждая сборка `config.json`.
- `bin/wizard_states/<id>.json` — именованные снимки (Save As) той же формы. По
  умолчанию Save As делает снимок текущим; чтобы оставить текущее состояние,
  снимите галку в диалоге. Без `state.json` галка стоит и не снимается.
- `bin/rule-sets/<tag>.srs` — копии наборов правил, скачанные или взятые по ссылке
  `file://`; набор в формате source — `<name>-<hash>.json`
  ([SPEC 187](../SPECS/187-F-C-RULE_SET_FILE_AND_JSON/SPEC.md)).
- `bin/subscriptions/<id>.raw` — тела подписок v6 и старше. Их читает только
  миграция и затем удаляет.

**Удалённая машина** ([SPEC 098](../SPECS/098-F-C-LOCAL_REMOTE_TABS/SPEC.md)) держит всё в
`bin/wizard_states/remote/<id>/`, где `<id>` — её запись в
`bin/remote-daemons.json`: `state.json`, именованные снимки `<snap>.json`,
собранный `config.json`, каталог `srs/`. Общих файлов у машин нет: уборка
ненужных наборов смотрит только состояния той же машины. Удаление машины удаляет
этот каталог и `bin/remote-daemons/<id>/` с её клиентскими ключами.

В коде пути дают функции `internal/platform`: `GetWizardStatePathFor`,
`GetRemoteConfigPathFor`, `GetRuleSetsDirFor`. Каталог старых тел подписок собирает
`core/state/load_router.go`.

---

## 2. Корень файла

```jsonc
{
  "meta": {
    "version": 10,
    "schema": { "name": "sources_v10", "min_reader": 10 },
    "created_at": "2026-12-20T10:00:00Z",
    "updated_at": "2026-12-22T09:30:00Z",
    "migrations": ["ip_version_not_forced", "ip_version_prefer_ipv4_unset"]
  },
  "sources":    [ … ],   // §3.1–3.4
  "directions": [ … ],   // §3.5
  "rules":      [ … ],   // §3.6
  "vars":       [ … ],   // §3.7
  "dns":        { … },   // §3.8
  "warp":       { … },   // §3.9, нет ключа, если нет аккаунтов
  "mixins":     [ … ]    // §3.10, без миксинов ключа нет
}
```

| Поле `meta` | Что значит |
|---|---|
| `version` | Мажор схемы. Файл с числом больше 10 не копируется между машинами и не правится через API (`CheckSchemaCompatible`). |
| `schema` | С v9 — объект. Прежние лаунчеры ждут здесь строку и отвергают файл целиком, а не читают его с потерями. |
| `comment` | Комментарий именованного снимка. |
| `created_at`, `updated_at` | RFC 3339, UTC. |
| `target`, `target_platform`, `target_arch` | Для какой машины конфиг: `remote` и GOOS / GOARCH этой машины. Нет `target` — для этой. |
| `late_presets_seeded` | Id пресетов, которые добавило в правила обновление шаблона: удалённый пресет второй раз не добавится. |
| `migrations` | Разовые миграции значений, уже применённые к файлу (§7). |

---

## 3. Секции

### 3.1 `sources[]` — виды записей

Порядок массива — порядок вкладки Sources.

| `kind` | Что это | Свои поля |
|---|---|---|
| `server` | Один узел | `body`, `detour` |
| `chain` | Цепочка хопов ([SPEC 110](../SPECS/110-F-C-CHAIN_MULTIHOP/SPEC.md)) | `hops`, `body` с настройками |
| `auto` | Группа узлов ([SPEC 201](../SPECS/201-F-C-MANUAL_AUTO_GROUPS/SPEC.md)) | `group` |
| `folder` | Контейнер, который наполняет пользователь | `nodes[]` и поля контейнера (§3.3) |
| `subscription` | Контейнер, который наполняет провайдер | `nodes[]`, `url` и поля контейнера (§3.3) |

Внутри `nodes[]` виды — `server`, `chain`, `auto` и `unsupported`: запись
подписки, которую не удалось разобрать. Такой узел хранит своё место, исходный
текст (`origin`) и причину (`reason`); тела у него нет, и он всегда выключен.

Поле, незаконное для данного `kind`, при загрузке отбрасывается
(`normalizeSourceShape`).

### 3.2 Поля узла

| Поле | Когда | Что значит |
|---|---|---|
| `kind`, `tag`, `enabled` | всегда | `tag` — сырой тег, до префикса и постфикса контейнера. Он опознаёт узел внутри контейнера: на нём держатся обновления, отметки включения и ссылки. |
| `origin` | узел пришёл из текста | `{kind, raw, sub_url}`. `kind` — диалект: `uri`, `wg_ini`, `ovpn`, `singbox`, `xray`. `raw` — текст байт в байт. `sub_url` — подписка, из которой узел скопирован в папку. |
| `body` | `server`, `chain` | Outbound или endpoint sing-box без `tag` и `detour`. У цепочки — `type`, `interrupt_exist_connections`, `rewrite`; позиции лежат в `hops`. |
| `detour` | `server` | Через какой узел соединяться: NodeLink (§3.4). |
| `hops` | `chain` | NodeLink'и в порядке пакета: первый хоп ближе всех к вам, адрес последнего видит сайт. |
| `group` | `auto` | `{group_type, default, members, strategy}`. `group_type` — `selector` или `urltest`; `default` — один из членов, у селектора; `strategy` — объект из §3.5, поле `auto`. |
| `service` | релеи подписки | Узел приехал дозвонщиком внутри записи другого узла. Направления его не предлагают, пока у подписки не включено `relays_in_directions`. |
| `skip_tailscale_presets`, `allow_local`, `allow_lan`, `allow_gateway`, `own_routes` | свои серверы и члены папок | Флаги, которые пресеты шаблона читают как `@node.<поле>`. Хранится только `true`. |
| `warp_profile` | свои серверы и члены папок | Официальный формат сервера WARP по WireGuard (ключ ядра `profile: cloudflare`): `true`, `false` или нет поля — решает тело. Ключ пишет или убирает сборка, само `body` не меняется. |
| `disable_taildrop_commands`, `disable_taildrop_autosave` | узлы Tailscale | Не принимать буфер и ссылки; не сохранять принятые файлы без вопроса. |
| `state_dir_id` | узлы Tailscale | Имя каталога состояния tailnet. Пусто — каталог назван по финальному тегу. |
| `taildrop_double_copy` | узлы Tailscale | `{peer_id, peer_name}` — устройство, куда уходит скопированное дважды. |
| `warnings` | узел исправлен | `[{code, path, value, params, applied}]`, коды — из [warnings.json](../contract/registry/warnings.json). Данные производные: считаются заново при каждой загрузке. |
| `rule_tag`, `rule_changes`, `disabled_by_rule` | узлы подписки | Что сделали правила импорта: новое имя, список замен, узел выключен правилом ([SPEC 213](../SPECS/213-F-N-SUBSCRIPTION_IMPORT_RULES/SPEC.md)). |
| `reason` | `unsupported` | Почему запись не разобрана. |

Ключей тела цепочки `idle_timeout`, `strip_evasion` и `strip` в ядре больше нет;
при загрузке они отбрасываются ([SPEC 189](../SPECS/189-F-C-CHAIN_DETOUR_REWRITE/SPEC.md)).

### 3.3 Поля папки и подписки

| Поле | Где | Что значит |
|---|---|---|
| `id` | обе | ULID. Единственный идентификатор контейнера: ссылки называют его `folder_id`. У корневых узлов `id` тоже есть, но ссылки им не пользуются. |
| `name` | обе | Имя в списке. |
| `nodes` | обе | Узлы, готовые к сборке. Тела подписок сборка заново не разбирает. |
| `detour` | обе | Общий detour узлов контейнера. |
| `tag_policy` | обе | `{prefix, postfix}`. Финальный тег — префикс + сырой тег + постфикс. Переменные: `{$tag}`, `{$scheme}`, `{$protocol}`, `{$server}`, `{$port}`, `{$label}`, `{$comment}`, `{$num}`. |
| `replace` | обе | `{mode, tag, auto}` — контейнер входит в Направления одной группой. `mode` — `manual`, `auto` или `both`; `both` даёт селектор и `<tag>-auto`. Нет объекта — узлы входят поштучно. |
| `url` | подписка | Адрес подписки. |
| `identity` | подписка | Чем подписан запрос: `{user_agent, send_hwid, hwid, hash_device_model}`. Нет ключа — действует общая настройка приложения. `device_os`, `ver_os` и `device_model` принадлежат L×Box, лаунчер их не применяет. |
| `relays_in_directions` | подписка | Предлагать узлы `service` в Направлениях. |
| `skip` | подписка | Какие узлы не брать: [DIRECTION_FILTERS.ru.md](DIRECTION_FILTERS.ru.md). |
| `max_nodes` | подписка | Предел числа узлов этой подписки. |
| `import_rules`, `import_rules_enabled` | подписка | Правила, которые правят узлы при каждом обновлении, и общий тумблер; нет тумблера — включены. |
| `update` | подписка | `{interval_hours, auto_refresh}`. Нет `auto_refresh` — включено. |
| `meta` | подписка | Что прислал провайдер: `profile_title`, `profile_update_interval_hours`, `support_url`, `profile_web_page_url`, `content_disposition_filename`, `userinfo`, `provider_announce`. |
| `update_status` | подписка | Последнее обновление: `last_status`, `last_attempt_at`, `last_success_at`, `last_error_msg`, `http_status_code`, `nodes_count_fetched`, `truncated`, `warnings` и другие. |
| `pending_disabled` | подписка | Теги, которые надо выключить при первом удачном обновлении; их пишет импорт бэкапа, пока `nodes` пусты. |

Общего интервала обновления и общего предела узлов в состоянии нет: это
`default_subscription_reload` и `default_subscription_max_nodes` в
`bin/settings.json`.

```jsonc
{
  "kind": "subscription",
  "tag": "",
  "enabled": true,
  "id": "01KQCTRQBSSF0CCYFD2WWTVY9R",
  "name": "My VPN",
  "tag_policy": { "prefix": "BL:" },
  "nodes": [
    {
      "kind": "server",
      "tag": "Germany",
      "enabled": true,
      "origin": { "kind": "uri", "raw": "vless://…#Germany" },
      "body": { "type": "vless", "server": "de.example.com", "server_port": 443, "uuid": "…" }
    }
  ],
  // Одна группа вместо узлов: селектор "BL:select" и "BL:select-auto".
  "replace": { "mode": "both", "tag": "BL:select", "auto": { "interval": "5m" } },
  "url": "https://example.com/sub.txt",
  "identity": { "user_agent": "Happ/2.0" },
  "update": { "interval_hours": 4 }
}
```

### 3.4 Ссылки между узлами: NodeLink

`detour`, хопы цепочки, члены группы и её умолчание записаны одним объектом
([NODE_LINK.md](../contract/docs/NODE_LINK.md)):

| Поле | Что значит |
|---|---|
| `folder_id` | `id` контейнера. Пусто — ссылка называет корневой тег: корневой узел, Направление, тег шаблона. |
| `tag` | Сырой тег узла в контейнере либо финальный корневой тег. |
| `type` | Только у членов группы: `node`, `direction`, `folder` или `subscription`. Последние два берут контейнер целиком. |
| `filter`, `invert` | У членов-контейнеров: регулярное выражение по финальным тегам и «всё, кроме совпавшего». |

### 3.5 `directions[]`

Направление (Direction) — именованная цель правил ([SPEC 104](../SPECS/104-F-C-LAUNCHER_CHANNELS_MODEL/SPEC.md)). Сборка делает из
него `selector`, а если задано `auto` — ещё и `urltest` с именем `<tag>-auto`.
Двойник не хранится: он разворачивается на каждой сборке
(`core/config/direction_twins.go`).

| Поле | Что значит |
|---|---|
| `tag` | Единственное имя Направления. Переименование переписывает все ссылки на него (`ui/configurator/business/direction_rename.go`). |
| `disabled` | Не собирается и не предлагается целью. Живёт только в самой записи: `disabled: true` из правки старого файла переносится в неё при загрузке, `false` отбрасывается. |
| `type` | `selector`; на вкладке JSON можно задать `urltest`. |
| `options` | Опции группы sing-box. Ключи другого типа остаются в состоянии, но в конфиг не идут: `default` у `urltest`; `url`, `interval`, `tolerance`, `idle_timeout`, `mode`, `balancer` у `selector`. |
| `filters` | Какие узлы входят: `/re/i`, `!/re/i` по финальным тегам. |
| `preferredDefault` | Тот же язык; первый совпавший узел становится умолчанием. У `urltest` не действует. |
| `addOutbounds` | Дополнительные варианты: `direct-out`, `block-out`, Направления, стоящие выше в списке. |
| `auto` | Автовыбор. Нет объекта — нет двойника. |
| `prefer_block` | `true` — если в Направлении есть и `direct-out`, и `block-out`, двойника нет, а `preferredDefault` никого не поймал, умолчание — `block-out`. Нет поля — ядро берёт первую опцию. |
| `comment` | Комментарий для пользователя. |
| `required` | Направление нельзя удалить; отметка приходит из шаблона. |
| `ref`, `updates` | Связь с шаблоном или пресетом и правки поверх (§5). |

`auto`: `mode`, `url`, `interval`, `tolerance`, `idle_timeout`,
`interrupt_exist_connections`; у `balancer` ещё `pool`, `pool_tolerance`,
`sticky_hash`.

| `auto.mode` | Что делает группа |
|---|---|
| нет ключа (`fastest`) | Берёт самый быстрый узел с допуском `tolerance`. |
| `balancer` | Раскладывает соединения по пулу лучших узлов. |
| `hold` | Держит узел до отказа, затем берёт самый быстрый. |
| `failover` | Берёт первый живой узел по порядку списка и возвращается к верхнему. |

### 3.6 `rules[]`

Один список правил маршрута. Порядок задаёт `num`, а не место в массиве: место
решает только при равных номерах
([SPEC 106](../SPECS/106-F-C-PRESET_MODEL_UNIFICATION/SPEC.md)).

Правило может указывать на Направление, тег шаблона, корневой сервер, цепочку,
авто-группу и сервер в папке. Узлы подписок целью не бывают: провайдер меняет их
имена при обновлениях.

Если цель всё же узел подписки, выключена или пропала, правило остаётся в состоянии
с этой целью, а сборка его пропускает; Final называет такие правила. Правило на
группу, которая на сборке не собралась, идёт в `route.final`; правило из нескольких
частей и тогда пропускается.

| Поле | Тип | Когда | Описание |
|------|-----|-------|----------|
| `kind` | string | всегда | Discriminator: `preset` \| `inline` \| `srs`. |
| `id` | string | необязательно | Метаданные другой стороны (LxBox). Лаунчер их не генерирует и не читает — провозит без потерь. |
| `ref` | string | `kind=preset` | Ссылка на `template.presets[].id`. |
| `name` | string | `kind=inline` \| `srs` | Отображаемое имя. Источник `StableRuleID` — та же строка, что до v8 лежала в `body.name`. |
| `enabled` | bool | всегда | Общий toggle. |
| `num` | int | необязательно | Позиция на разреженной оси порядка ([SPEC 106](../SPECS/106-F-C-PRESET_MODEL_UNIFICATION/SPEC.md); до v8 — `order_num`). Нет ключа = правило не размечено, номер раздаёт `MarkRuleOrder` при ближайшей загрузке. |
| `refs` | string[] | старая форма, только чтение | До v9 — ссылки наборов правила (`http(s)://` или `file://`). С v9 живут в `body.refs` простого правила (ниже); `refs` записи при загрузке поднимается в корень тела и не пишется. |
| `vars` | object | `kind=preset`; `inline` из нескольких частей | Значения переменных пресета (до v8 — `body.vars`) — **только diff** от template-дефолтов. Пустая карта = всё дефолтное. Bump'нули template → юзер автоматически получает новые дефолты для var'ов, которые не трогал. |
| `srs_mode`, `update_interval_hours`, `download_detour` | string, int, string | `kind=srs` \| `preset`, необязательно | Настройки наборов правила ([SPEC 185](../SPECS/185-F-C-SRS_AUTO_UPDATE/SPEC.md)): кто качает наборы (`local` — лаунчер, `remote` — ядро), период обновления в часах (`0` — не обновлять) и выход, через который ядро качает в режиме remote. Нет поля — общее значение (переменные шаблона `srs_mode`, `srs_update_interval_hours`, `srs_download_detour`). |
| `body` | raw JSON | `kind=inline` \| `srs` | **Правило sing-box как есть**, деревом условий: простое правило (условия) или `type: logical` с `mode: and \| or`, `rules[]`, `invert`, вложенность не ограничена. Цель — `"outbound": "<tag>"` либо `"action": "reject"` (+ `"method": "drop"`) — только у корня. Простое правило может нести `refs` (свои ссылки наборов). У записи пресета тела нет — правило живёт в шаблоне. |
| `dns` | object | `kind=inline` \| `srs`, необязательно | DNS-опции правила ([SPEC 172](../SPECS/172-F-C-RULE_DNS_MIRROR/SPEC.md)): `enabled` и `serverTag` — какой сервер отвечает на имена правила; `forceIpv4` — пустой ответ на AAAA; `blockHttps` — пустой ответ на HTTPS/SVCB; `fixedIps` — отвечать этими адресами. DNS-правила выводит сборка, в `dns.rules` их нет. |
| `resolve` | object | `kind=inline` \| `srs`, необязательно | `{strategy}` — версия IP правила: `prefer_ipv4`, `prefer_ipv6`, `ipv4_only`, `ipv6_only`. |

**`kind` выводится** (с v9): `srs`, если хоть в одном простом правиле дерева
есть `refs`, иначе `inline`. Правило с группами условий хранится как
`logical and`: первым — обычные условия, следом каждая группа; одна группа без
других условий — сама группа.

**Правило из нескольких частей** (контракт 1.1.215): `body` записи `inline` может
быть массивом правил sing-box. Сборка выпускает их подряд на месте записи; `dns`,
`resolve` и настройки наборов на неё не действуют. Часть с
`"outbound": "@outbound"` идёт в Направление из `vars.outbound`.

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

### 3.7 `vars[]`

Значения переменных шаблона, которые изменил пользователь:
`[{ "name": …, "value": … }]`. Значение всегда строка, тип объявляет шаблон. Имя,
которого шаблон не объявляет, в Конфигуратор не загружается и обратно не пишется.

```jsonc
[
  { "name": "tun", "value": "true" },
  { "name": "route_final", "value": "proxy-out" },
  { "name": "dns_final", "value": "cloudflare_doh" },
  { "name": "clash_secret", "value": "…" }
]
```

`route_final` — направление по умолчанию. Оно меняется, когда пользователь выбирает
другое, когда это Направление переименовали или удалили с выбором замены. Ни
открытие Конфигуратора, ни сборка его не меняют. Пока цель — выключенное
Направление, узел подписки или то, чего больше нет, сборка пишет в конфиг
обязательное Направление шаблона (`proxy-out`), вместо сохранённых `reject`,
`drop` и `block` — `block-out`, вместо `direct` — `direct-out`. Если замена тоже выключена или отсутствует, сборка
останавливается, а `config.json` остаётся прежним.

`clash_secret` — секрет Clash API в `config.json`; его генерирует лаунчер. Токена
Debug API здесь нет: это `debug_api_token` в `bin/settings.json`.

Переменные пресета лежат в записи правила (`rules[].vars`), переменные шаблонного
DNS-сервера — в записи сервера (`dns.servers[].vars`).

### 3.8 `dns`

| Поле | Тип | Описание |
|------|-----|----------|
| `strategy` | string (omitempty) | Fallback дубль `vars["dns_strategy"]` для in-memory. Source of truth — `vars`. На диск не пишется если == zero. |
| `final` | string (omitempty) | То же, дубль `vars["dns_final"]`. |
| `default_domain_resolver` | string (omitempty) | То же, дубль `vars["dns_default_domain_resolver"]`. |
| `servers` | `[]DNSServer` | Энтрии с `kind` discriminator (см. ниже). Список принадлежит пользователю: шаблонные серверы засеваются в него один раз ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md), ниже). |
| `rules` | `[]DNSRule` | Энтрии с `kind` discriminator. Вкладка DNS пишет DNS-части пресетов подряд, в порядке `num` их правил; `user` — выше или ниже них. `enabled` у `preset` — «DNS-часть правила» в окне пресета. |
| `template_catalog` | `[]string` (omitempty) | **[SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md), контракт 1.1.135.** Теги `template.dns_options.servers[]`, которыми список уже засеян, в порядке шаблона. Нет поля — список ни разу не засевался (состояние, записанное до появления каталога; первая загрузка засевает). В файле бэкапа то же поле — каталог источника. |

**`servers[i]` — `DNSServer` ([SPEC 056-R-N](../SPECS/056-R-C-DNS_SCHEMA_REDESIGN/SPEC.md)):**

| Поле | Тип | Описание |
|------|-----|----------|
| `kind` | `DNSServerKind` | `template` \| `preset` \| `user`. |
| `tag` | string | Для `kind=template` (lookup ключ в `template.dns_options.servers[tag]`) и `kind=user` (display tag в финальном `config.dns.servers[].tag`). Пуст для `preset`. |
| `ref` | string | Только для `kind=preset`, формат `"<preset_id>:<local_tag>"`. Пуст для остальных. |
| `enabled` | bool | Toggle. Build pipeline пропускает entry если `false`. |
| `vars` | `map[string]string` (omitempty) | Только для `kind=template` ([SPEC 129](../SPECS/129-F-C-DNS_TEMPLATE_VARS/SPEC.md)) — значения переменных самого сервера по локальным именам его записи в шаблоне (`outbound`, `dns_ip`, …). Только объявленные имена, только значения, отличные от умолчания шаблона, хранятся подрезанными; нет ключа — «следовать шаблону». |
| `body` | `map[string]interface{}` | Только для `kind=user` — **DNS-сервер sing-box как есть** (type / server / server_port / tls / detour / ...), **без `tag`**: тег — метаданные, в эмитируемое тело его вписывает сборка. Для `template` / `preset` — nil (body резолвится из template). До v8 эти поля лежали плоско рядом с `kind`. |

**`rules[i]` — `DNSRule` ([SPEC 056-R-N](../SPECS/056-R-C-DNS_SCHEMA_REDESIGN/SPEC.md)):**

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

**Записи шаблона: две формы ([SPEC 109](../SPECS/109-F-C-DNS_FULL_CONFIGURATOR/SPEC.md)).** `template.dns_options.servers[]`
принимает запись в двух видах — плоском (наш) и вложенном
`{description, enabled, vars[], server{}}` (LxBox). Вложенная разворачивается
в плоскую при загрузке шаблона (`template.NormalizeDNSOptions`), поэтому в
`state.json` и в остальном коде запись всегда плоская.

Объявленные записью `vars[]` остаются при сервере ([SPEC 129](../SPECS/129-F-C-DNS_TEMPLATE_VARS/SPEC.md)):
`TemplateData.DNSServerVars[tag]` с локальными именами, а тело держит
`@outbound`, `@dns_ip`. Значения живут в записи сервера в состоянии —
`dns.servers[kind=template].vars`, той же, что едет в файле бэкапа и хранится
у мобильного приложения. Правятся в окне самого сервера, не на вкладке
Settings. Плейсхолдер тела обязан быть объявлен сервером или, расширением
лаунчера, переменной шаблона верхнего уровня; иначе шаблон не проходит
валидацию.

До [SPEC 129](../SPECS/129-F-C-DNS_TEMPLATE_VARS/SPEC.md) эти переменные склеивались в переменные шаблона с именем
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

Так же чистятся ссылки на сервер, не попавший в конфиг: `dns.final` заменяется первым
выпущенным сервером, DNS-правило с таким `server` выпадает, `domain_resolver`
снимается — и строкой, и объектом `{"server": "тег"}`.

**Удалено:**
- `independent_cache` — deprecated в sing-box 1.14.0 (cache всегда per-transport). Legacy state с этим ключом парсится без ошибок (unknown field ignored), новые saves не пишут.
- `extra_servers[]`, `extra_rules[]`, `template_servers` map — старая dev-схема [SPEC 053](../SPECS/053-F-C-PRESET_BUNDLES/SPEC.md), заменена flat-list'ом с kind discriminator ([SPEC 056-R-N](../SPECS/056-R-C-DNS_SCHEMA_REDESIGN/SPEC.md)).

**JSON example — полный `dns` блок:**
```jsonc
{
  // strategy/final/default_domain_resolver — fallback дубль; source of truth в vars[]
  // (на диск пишутся только если не zero)

  "servers": [
    // template: ссылка на template.dns_options.servers[tag="cloudflare_udp"]
    { "kind": "template", "tag": "cloudflare_udp", "enabled": true },

    // template: выключен пользователем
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

### 3.9 `warp`

Сохранённые регистрации WARP: `wg` для WireGuard, `masque` для MASQUE. В них
ключи, адреса и токен устройства, поэтому узел можно сгенерировать заново без
новой регистрации.

---

### 3.10 `mixins[]`

Правки готового конфига в порядке применения; без миксинов ключа нет. `id` (ULID),
`name`, `enabled`, `target`, `op`, `value` — см. [MIXINS.ru.md](MIXINS.ru.md).
Запись без `enabled` включена; запись без `id` или с повторённым получает новый при
чтении.

## 4. Кто пишет и кто читает

| Секция | Кто пишет | Кто читает |
|---|---|---|
| `sources` | Вкладка Sources; обновление подписок (`nodes`, `meta`, `update_status`); страховка, выключающая узел, который отверг ядро | Сборка, список серверов, Направления |
| `directions` | Вкладка Directions, `SyncOutboundsWithTemplate` | Сборка, списки целей правил |
| `rules` | Вкладка Rules | Сборка, вкладка DNS (пресеты приносят DNS-серверы и правила) |
| `vars` | Вкладки Settings, DNS и Rules (`route_final`) | Подстановка шаблона |
| `dns` | Вкладка DNS, `SyncDNSOptionsWithActivePresets`, `SeedDNSTemplateCatalog` | Сборка |
| `warp` | Диалоги WARP | Диалоги WARP |
| `mixins` | Вкладка Mixins, `/state/mixins`, импорт бэкапа | Сборка, последний шаг |

Импорт бэкапа и Debug API пишут любую секцию.

---

## 5. Направления из шаблона и пресетов

### 5.1 Две формы записи

- **Своя** — `ref` пуст, тело целиком в состоянии.
- **По ссылке** — в состоянии `tag`, `ref` и `updates[]`; тело берётся из
  источника на каждой сборке ([SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md)).

| Место | Значения |
|---|---|
| `directions[].ref` | пусто; `#TEMPLATE#` — `parser_config.outbounds[tag]` шаблона; `<preset_id>` — outbound пресета с `mode: add` |
| `directions[].updates[].ref` | `<preset_id>` — патч пресета; `#USER#` — правка пользователя |

Запись с другим значением `ref` при загрузке отбрасывается (`sanitizeOutboundRefs`).

`updates[]` — стек патчей: пресеты в порядке правил, правка пользователя
последней. Правка пользователя у записи одна; каждое сохранение формы её
заменяет. Как применяется патч (`applyOutboundUpdatePatch`):

| Поле патча | Действие |
|---|---|
| `filters`, `preferredDefault`, `comment` | заменяется |
| `options` | заменяется по ключам; `null` в правке пользователя с `explicit: true` удаляет ключ |
| `type` | меняет только правка пользователя |
| `addOutbounds` | пресет дополняет список, правка пользователя заменяет его |
| `auto` | значим сам ключ: `auto: null` выключает двойника |

На вкладке JSON запись по ссылке показана так, как хранится. Поле, дописанное там
рядом с `ref`, заменяет поле источника целиком, как в своей записи. Так ведут себя
`options`, `filters`, `addOutbounds`, `preferredDefault`, `comment` и `auto`: пустое
значение или `null` очищает поле, у `auto` `null` выключает двойника. `type` заменяет
только непустое значение. Не названное поле остаётся прежним.
Внутри `updates[]` действует таблица выше.

```jsonc
// Своё Направление.
{ "tag": "streaming", "type": "selector", "filters": { "tag": "/DE|NL/i" }, "auto": { "interval": "15m" } }

// Из шаблона, без правок.
{ "tag": "vpn ①", "ref": "#TEMPLATE#" }

// Из шаблона, с патчем пресета и правкой пользователя.
{
  "tag": "proxy-out",
  "ref": "#TEMPLATE#",
  "updates": [
    { "ref": "russian", "patch": { "filters": { "tag": "!/🇷🇺/i" } } },
    { "ref": "#USER#",  "patch": { "comment": "main" } }
  ]
}

// Добавлено пресетом.
{ "tag": "ru VPN 🇷🇺", "ref": "russian" }
```

### 5.2 Синхронизация: `SyncOutboundsWithTemplate`

Функция приводит список в соответствие с включёнными пресетами и шаблоном. Она
работает, когда Конфигуратор загружает состояние, при переключении пресета, перед
Save и перед сборкой без Конфигуратора. Повторный вызов ничего не меняет.

1. Записи выключенных и пропавших пресетов удаляются.
2. Запись `#TEMPLATE#`, чьего тега в шаблоне больше нет, удаляется, если в ней нет
   правки пользователя.
3. У записи по ссылке снимается тело: остаются `tag`, `ref`, `updates` и флаги.
4. Своя запись, чей тег совпал с outbound'ом включённого пресета, становится
   записью по ссылке; отличия её тела становятся правкой пользователя.
   Запись, где есть только тег и `type`, правок не несёт: всё тело берётся из пресета.
   Такую даёт импорт бэкапа лаунчера, сделанного до v1.6.0. У записи, которую очистил
   человек или которая пустой приехала в более новом бэкапе, в `updates[]` стоит
   отметка `{"ref": "#USER#", "patch": {}, "explicit": true}`. Она значит, что
   тело именно такое, как записано: все узлы, без включений, — и из пресета не берётся
   ничего, `options` тоже.
5. Патчи выключенных пресетов уходят из `updates[]`, недостающие добавляются, стек
   выстраивается по порядку.
6. Добавляются недостающие outbound'ы пресетов.

В Конфигураторе и Debug API запись из пункта 1 не удаляется, пока на её тег ссылаются правило,
другое Направление, другой пресет, DNS-сервер, detour или `route.final`: она
становится своей записью с тем же телом (`SyncPresetGroups`). Ключи `options`,
которые человек удалил, остаются в её `updates[]` со значением `null`: включённый
снова пресет их не вернёт.

Удалённые Направления шаблона сами не возвращаются: их восстанавливает кнопка со
стрелкой на вкладке Directions.

### 5.3 Применение патчей

Генератор outbound'ов не знает ни `ref`, ни `updates`. Перед ним
`MergeOutboundUpdatesInPlace` берёт тело по ссылке и применяет патчи; форма и
превью зовут `MergeOutboundUpdates` для одной записи.

---

## 6. DNS-серверы и правила пресетов

`SyncDNSOptionsWithActivePresets` (`core/state/sync_dns.go`) создаёт и удаляет
записи `kind: preset`. Включённый пресет даёт по записи на каждый сервер своего
`dns_servers[]` и одну запись на свои DNS-правила; те и другие по умолчанию
включены. Выключенный пресет их убирает. Если пользователь выключил один из
серверов пресета, отметка сохраняется.

Функция работает перед Save и перед сборкой. Между ними вкладка DNS показывает
серверы и правила включённых пресетов без записей в состоянии.

---

## 7. Миграции

`Load` читает v2–v10 и приводит любую из них к одной структуре в памяти
(`core/state/load_router.go`). Файл v7 и старше переписывается в v10 сразу; v8 и
v9 — при ближайшем сохранении. Рядом с файлом остаётся копия исходника;
существующая копия не перезаписывается. Чтобы вернуться на прежний лаунчер,
положите копию на место `state.json`. Состояния удалённых машин мигрируют так же.

| Из | Что меняется | Копия |
|---|---|---|
| v5 | `custom_rules[]` становятся `rules[]` с `kind`, `dns_options` тоже получает `kind`; дальше — все шаги ниже. v2–v4 сначала приводятся к v5. | `.v6.bak` |
| v6 → v7 | `connections.sources` → `sources`, `connections.direction_outbounds` (или `outbounds`) → `directions`. Тела подписок из `bin/subscriptions/*.raw` становятся `nodes[]`; ссылки — NodeLink'ами; карта выключенных узлов — полем `enabled`; `fold` — полем `replace`; `defaults` переезжают в `bin/settings.json` ([SPEC 118](../SPECS/118-F-C-STATE_V7/SPEC.md)). | `.v6.bak` |
| v7 → v8 | Единая форма записи: `name`, `refs`, `vars` выходят из тела правила, `body` — правило sing-box; тела DNS уходят в `body`; `order_num` → `num`, `dns_options` → `dns`, `warp_accounts` → `warp`; плоские ключи подписки → `identity` ([SPEC 127](../SPECS/127-F-C-ONE_NAMESPACE_V8/SPEC.md)). | `.v7.bak` |
| v8 → v9 | `refs` переходят в тело правила; ссылки `rule_set` на `user:<id>` становятся тегами от имени правила; `meta.schema` становится объектом ([SPEC 188](../SPECS/188-F-C-RULE_CONDITIONS_TREE/SPEC.md)). | `.v8.bak` |
| v9 → v10 | `auto.mode` Направлений, контейнеров и групп: `least_test` → нет ключа, `round_robin` → `balancer`, `failover` → `hold`. Новый `failover` значит другое, поэтому различает их только версия файла ([SPEC 195](../SPECS/195-F-C-URLTEST_MODES_CORE_LX40/SPEC.md)). | `.v9.bak` |

Копии называются `state.json.v6.bak` и так далее. Для v7 и старше копия
появляется при загрузке, до миграции; для v8 и v9 — при сохранении, которое
переписывает файл. Что миграция перенести не смогла, попадает в отчёт, и
Конфигуратор его показывает.

Три миграции от версии схемы не зависят:

| Что | Когда |
|---|---|
| Направления с полным телом, чей тег есть в шаблоне или пресете → записи по ссылке, разница уходит в патч `#USER#` (`MigrateOutboundsToReferencedShape`, [SPEC 058](../SPECS/058-R-C-STATE_AS_TEMPLATE_DIFF/SPEC.md)) | При загрузке в Конфигуратор и на сборке. Первое сохранение оставляет `state.json.pre-058.bak`. |
| Версия IP не навязывается ([SPEC 210](../SPECS/210-F-C-IP_VERSION_NOT_FORCED_BY_DEFAULT/SPEC.md)): `prefer_ipv4`, а при выключенном IPv6 и `ipv4_only`, в `dns_strategy`, `resolve_strategy`, `dns.strategy` становятся «не задано»; `ipv6_enabled=false` снимается | Один раз на файл: имена уходят в `meta.migrations`. Импорт бэкапа через неё не проходит. |
| Корневой `resolve_strategy` → `vars.resolve_strategy` записи пресета `traffic-processing` | При каждой загрузке, нашедшей корневое имя. |

---

## 8. Что пользователь не может удалить или изменить

| Запись | Правка | Удаление |
|---|---|---|
| Своя | тело целиком | да |
| Из шаблона | правка уходит в патч `#USER#`; Reset его снимает | да, можно восстановить |
| Из шаблона, `required` | так же | нет |
| Добавлена пресетом | так же | нет: выключите пресет |
| Шаблонный DNS-сервер | переменные сервера | да, кроме `required` и удерживаемых ссылкой (`state.DNSServerHolders`) |
| DNS-сервер пресета | включить и выключить | нет: выключите пресет |

---

## 9. Где лежит реализация

Файлы `core/state`, если не указан другой путь.

| Файл | Что |
|---|---|
| `state.go` | `State` — структура в памяти; `SchemaVersion` |
| `disk_v8.go` | `diskStateV8` — корень файла, `parseV8`, `SchemaVersionV10`, `SchemaMetaV10` |
| `disk_v6.go` | `MetaSection`, `WarpAccountsSection` |
| `sources_v7.go` | `Source`, `Node`, `NodeLink`, `AutoGroup`, `FolderReplace`, `SubMeta`, `SubUpdateStatus`, проверки формы |
| `subscription_identity.go` | `SubscriptionIdentity` |
| `subscription_merge.go` | Слияние обновления с узлами подписки или папки |
| `rule_types.go`, `rule_tree.go`, `rule_parts.go`, `rule_tags.go` | Правило, его дерево условий, правило из нескольких частей, теги наборов |
| `rule_order.go` | Ось порядка |
| `dns_options.go`, `sync_dns.go` | Записи DNS, удерживающие ссылки, синхронизация с пресетами |
| `record_vars.go` | Значения переменных в записях, посев каталога DNS-серверов |
| `folder_targets.go` | Серверы папок как цели правил |
| `save.go` | `Save`, `marshalDisk`, копии старых файлов |
| `load_router.go` | `Load`, `Parse`, выбор читателя по версии |
| `load_v2_v3_v4.go`, `load_v5.go`, `load_v6.go`, `legacy_migration.go`, `migration_v5_to_v6.go` | Читатели старых схем |
| `migration_v6_to_v7.go`, `migration_v7_to_v8.go`, `auto_mode_migrate.go`, `vars_migrate.go` | Миграции из §7 |
| `migration_report.go` | Отчёт миграции |
| `schema_gate.go` | `CheckSchemaCompatible` |
| `sync_to_legacy.go` | `ParserConfig` — вид источников для генератора; заполняется при загрузке, не сохраняется |
| `core/config/configtypes/types.go` | `Direction`, `DirectionAuto`, `NodeRecordFlags` |
| `core/build/sync_outbounds.go`, `core/build/resolve_outbounds.go`, `core/build/outbound_diff.go`, `core/build/migrate_outbounds_spec058.go` | §5 |
| `ui/configurator/presentation/presenter_state.go` | `LoadState`, `CreateStateFromModel` |

Схемы загрузки, сохранения и сборки — [DATA_FLOW.ru.md](DATA_FLOW.ru.md). Шаблон —
[TEMPLATE_REFERENCE.ru.md](TEMPLATE_REFERENCE.ru.md).
