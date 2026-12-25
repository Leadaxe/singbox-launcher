# Синтаксис `wizard_template.json`

**🌐 Язык**: [English](WIZARD_TEMPLATE.md) | Русский

Справочник по формату шаблона визарда. Шаблон — один JSON-файл, описывающий
как из подписки и выбора пользователя собирается итоговый `config.json` sing-box.

- **Расположение:** `bin/wizard_template.json` в каталоге данных. Файл с тем же именем рядом с
  программой (в бандле macOS — `Contents/MacOS/bin/`) читается, если в каталоге данных его
  нет или если установщик положил его ровно под эту версию, а файл в каталоге данных старше.
  Действующий путь показывает **Settings → Storage → Template**.
- **Внутренние детали движка** (walker, build pipeline, формат stock-JSON):
  [`TEMPLATE_REFERENCE.ru.md`](TEMPLATE_REFERENCE.ru.md). Здесь — только синтаксис для автора шаблона.

---

## 1. Top-level структура

```json
{
  "parser_config": { ... },
  "config":        { ... },
  "dns_options":   { ... },
  "sections": [ ... ],
  "params":   [ ... ],
  "presets":  [ ... ],
  "group_templates": { ... }
}
```

| Ключ | Тип | Назначение |
|---|---|---|
| `parser_config` | object | Настройки парсера подписки + статические outbound-группы (selector/urltest). Сюда инжектятся ноды из подписки. |
| `config` | object | Базовый скелет конфига sing-box (`route`, `experimental`, `inbounds`, …), в который подставляются `@var` и применяются `params`. |
| `dns_options` | object | Вкладка DNS: `servers[]` — каталог шаблонных серверов, засевается в список состояния один раз; `rules[]` — правила по умолчанию. |
| `sections` | array | Разделы типизированных переменных шаблона (§3.5) → группы строк **Настроек** с заголовками; переменные — источники `@`-плейсхолдеров. |
| `vars` | array | Те же переменные плоским списком, без разделов — форма шаблонов, выпущенных до v2.4.4; по-прежнему читается. Шаблон несёт одну из двух форм, обе вместе — ошибка загрузки. |
| `params` | array | Патчи к `config` по dot-path с условиями (`#enable`) и режимом слияния. |
| `presets` | array | Пресеты для вкладки **Rules** (правила, rule_set, DNS, outbounds). |
| `group_templates` | object | Во что превращается Направление: тип группы, умолчания её автогруппы, теги прямого выхода и блокировки ([`TEMPLATE_REFERENCE.ru.md`](TEMPLATE_REFERENCE.ru.md), §4.6). |

> 🔀 Ключ `selectable_rules` старых шаблонов не читается: правила идут только через `presets[]`.

---

## 2. Плейсхолдеры `@var`

В `config`, `params[].value`, телах пресетов строка вида `"@name"` заменяется
значением переменной `name` из `vars[]` (или preset var в scope пресета).

- **Скаляр:** `"mtu": "@tun_mtu"` → значение (для int-вар — числом, не строкой).
- **Элемент списка:** `["@dns_list", ...]` где `dns_list` — `text_list` → его строки
  вливаются в родительский массив. Одноэлементный массив `["@name"]` **не** сворачивается в
  скаляр: скобки автора сохраняются, что встанет на место ссылки, решает только
  объявленный `type` — `["@tun_address"]` при `text`-переменной даёт `["172.16.0.1/30"]`.
- **Тип результата** определяется только объявленным `type`: `bool` → `true/false`,
  `text_list` → массив, `int` → число (clamp в [0, 65535]; не-число остаётся строкой, в отчёте
  сборки — предупреждение), остальные → строка. Зашитого списка числовых имён нет: порт или MTU,
  объявленные как `text`, подставляются строкой.
- `"@runtime.platform"` / `"@runtime.arch"` / `"@runtime.target"` разрешены в значениях
  `config`; неизвестное поле `@runtime.*` — ошибка загрузки.
- Имя после `@` не содержит пробелов; неизвестный `@var` в `config` → ошибка загрузки.

`@var` как **ключ** объекта используется только в predicate'ах `#if` (§4), в обычном
JSON ключи не подставляются.

---

## 3. `vars[]` — переменные

Переменные объявляются в `sections[].vars[]` (§3.5) или, в старых шаблонах, в плоском
корневом `vars[]`. Каждый элемент описывает одну переменную (строку на вкладке
**Настройки**).

| Поле | Тип | Описание |
|---|---|---|
| `name` | string | Идентификатор (`[A-Za-z_][A-Za-z0-9_]*`). Имя `runtime` зарезервировано. |
| `type` | string | `text` \| `bool` \| `int` \| `enum` \| `text_list` \| `secret` \| `interface` \| `outbound` \| `dns_server`. |
| `default_value` | см. §3.2 | Значение по умолчанию (если нет в state). |
| `default_node` | string | Альтернатива: dot-path внутри шаблона, откуда взять дефолт. |
| `options` | array | Допустимые значения, `["a","b"]` или `[{"title","value"}]`; при любом типе, кроме `bool` (ошибка загрузки). Объектная форма тип не меняет. |
| `options_open` | bool | `true` — можно ввести значение вне `options` (комбобокс). Без `options` игнорируется. |
| `wizard_ui` | string | `edit` (по умолч.) \| `view` (read-only) \| `hidden` \| `fix` (правится в другом месте UI) \| `target` (строка вкладки **Target** у удалённой машины). |
| `platforms` | array | ОС, где переменная активна (пусто = все). |
| `title` | string | Подпись строки (пусто → `name`). |
| `tooltip` | string | Всплывающая подсказка. |
| `#enable` | условие | Когда строка активна (§3.3). |
| `#on_change` | object | `{"#set": {"@other": {"#if": …}}}` — когда пользователь меняет эту переменную, записать значение в другую. |

### 3.1 Типы

| Тип | Виджет | Подстановка |
|---|---|---|
| `text` | поле ввода | строка |
| `int` | поле ввода с проверкой числа | число, clamp в [0, 65535]; не-число остаётся строкой |
| `bool` | чекбокс | `true` / `false` |
| `enum` | = `text` с закрытыми `options` (читается бессрочно; в новых шаблонах писать `text` + `options`) | `value` выбранного варианта |
| `text_list` | многострочное поле | массив строк (по строкам) |
| `interface` | список сетевых интерфейсов машины | имя интерфейса |
| `outbound` | список Направлений и тегов шаблона | тег |
| `dns_server` | список DNS-серверов | тег |
| `secret` | masked-поле (точки) + глаз + кнопка регенерации; всегда предзаполнено случайным значением | строка |

`options` ортогональны `type`: `type` говорит, что уедет в JSON, `options` — какие
значения допустимы. С `options` строка — выпадающий список (объектная форма показывает `title`,
хранит `value`); при `options_open: true` — комбобокс со свободным вводом. `int` проверяется как
число и в обычном поле, и в комбобоксе.

### 3.2 `default_value` — три формы

```json
"default_value": "system"                              // 1. скаляр (строка/число/bool)
"default_value": {"win7": "gvisor", "default": "system"}  // 2. по платформе
"default_value": {"#if": { ... }}                      // 3. выражение #if
```

**По платформе** — перебор ключей: `win7` (только `windows`/`386`) → `<goos>`
(`windows`/`linux`/`darwin`) → `default`.

**`#if`** (§4) вычисляется в runtime; внутри разрешены `@runtime.*` globals и переменные,
объявленные **выше** этой. Умолчания вычисляются за один проход в порядке
объявления — разделы по порядку, внутри раздела переменные по порядку, — поэтому ссылка
на переменную, объявленную ниже, или на неизвестное имя — ошибка загрузки. Можно и в
платформенном ключе: `{"default": {"#if": {...}}}`.

### 3.3 `#enable` (условие строки)

```json
{"name": "tun_address", "type": "text", "#enable": ["@tun"]}
```

- Значение — любое условие из §4.3; список значит, что истинны должны быть все его элементы.
- Старые шаблоны пишут то же через `if` (истинны все) и `if_or` (истинна хотя бы одна); они
  читаются. Элемент там — **`@имя_bool_var`**; голое `"tun"` — ошибка загрузки, `@runtime.*`
  не принимается.
- На вкладке **Настройки** строка остаётся видимой, но **поля отключены**, пока условие не выполнено.

### 3.4 Разделитель

```json
{"separator": true}
```
Горизонтальная линия между строками Настроек. Без `name`/`type`/`default_value`/прочего
(допускается только `platforms` и `wizard_ui: "hidden"`). Только в плоском корневом
`vars[]`; внутри раздела — ошибка загрузки: группу задаёт сам раздел.

### 3.5 `sections[]` — разделы

```json
"sections": [
  {
    "id": "sniff-guard",
    "name": "Sniff guard",
    "description": "Keeps a relay or router … from redirecting the connection.",
    "vars": [ { "name": "sniff_guard_tls", ... } ]
  }
]
```

| Поле | Тип | Описание |
|---|---|---|
| `id` | string | Обязательно. Стабильный идентификатор, kebab-case (`[a-z0-9]+(-[a-z0-9]+)*`), уникален в шаблоне. |
| `name` | string | Обязательно. Заголовок раздела на вкладке **Настройки**. |
| `description` | string | Текст под заголовком. |
| `chapter` | string | Экран-владелец раздела в LxBox (по умолчанию `core`); лаунчер читает и не использует. |
| `vars` | array | Обязательно. Объявления переменных (§3). |

- Заголовок рисуется над первой видимой строкой раздела; раздел, в котором для текущей
  цели и платформы нет ни одной видимой строки, не рисуется совсем.
- Тексты разделов приходят из шаблона и не переводятся — как подписи переменных.
- Порядок объявлений — разделы по порядку, внутри раздела переменные по порядку; имена
  переменных уникальны по всему шаблону.
- Контейнер общий с LxBox (контракт `TEMPLATE_LANG.md` §2.3); какие разделы есть и что в
  них лежит — у каждой стороны своё. Раздел с одним смыслом носит один `id` на обеих
  сторонах: `general`, `network`, `tun`, `dns`, `auto-proxy`, `dpi-bypass`,
  `sniff-guard`, `quic`.

---

## 4. `#if` — условные поля

Control-construct: включает/исключает поля или элементы по условию. Ключ `#if`
**не попадает** в выходной JSON.

### 4.1 Форма

Две формы, различаются типом JSON-значения тела `#if` (контракт 1.1.125):

```json
"#if": [ <cond>, <value> ]            // короткая форма — канон
"#if": [ <cond>, <value>, <else> ]

"#if": {                              // длинная форма — читается бессрочно
  "#and":   [ <predicate>, ... ],     // ИЛИ "#or" — ровно один из них
  "#value": <любой JSON>,             // подставляется при истинном условии
  "#else":  <любой JSON>              // опционально — при ложном
}
```

- Короткая форма: позиционно — элемент 0 — условие, 1 — значение, 2 — иначе.
  `cond` — голое условие (`"@flag"`, `{"@x": "#notEmpty"}`, `{"#not": …}`,
  `{"#and": [...]}`, `{"#or": [...]}`); список `["@a", "@b"]` в позиции
  условия — ошибка загрузки. 2 или 3 элемента; `null` в ветках — ошибка.
- Длинная форма: ровно один из `#and` / `#or` (оба или ни одного → ошибка).
  `#value` обязателен. Ключи без `#` (`and`, `or`, `value`, `else`) —
  легаси-написание, читается бессрочно.
- `and` — все predicate'ы `true`; `or` — хотя бы один. Иное тело (строка,
  число, объект без `#value`) — ошибка загрузки.

### 4.2 Два режима размещения

**Map-spread** — `#if` как ключ внутри объекта; при истине поля ветви **мерджатся в родителя**:
```json
{"type": "tun", "tag": "tun-in",
 "#if": [{"@runtime.platform": {"#in": ["windows", "linux"]}}, {
   "interface_name": "singbox-tun0"
 }]}
```

**Array-element** — одиночный `{"#if": …}` как элемент массива; элемент
**заменяется** ветвью или **выбрасывается** (если ложь и нет ветки иначе):
```json
"inbound": [
  {"#if": ["@tun",             "tun-in"]},
  {"#if": ["@enable_proxy_in", "proxy-in"]}
]
```

Фрагмент пресета целиком (`rules[]`, `rule_set[]`, `dns_servers[]`) — тот же
случай элемента массива: `{"#if": ["@geoip_enabled", {"tag": "geoip-ru", …}]}`.
`#enable` остаётся гейтом объявлений переменных и `params[]`.

### 4.3 Predicate'ы (элементы `and` / `or`)

| Форма | Семантика |
|---|---|
| `"@var"` | bool var истинна (`scalar == "true"`) |
| `{"@var": "literal"}` | равенство: `trim(scalar) == "literal"` |
| `{"@var": "#notEmpty"}` | непусто (text: длина > 0; text_list: есть элементы; bool: true) |
| `{"@var": "#isEmpty"}` | инверсия `#notEmpty` |
| `{"@var": {"#in": ["a","b"]}}` | `scalar` в списке (список может быть `"@text_list_var"`) |
| `{"@var": {"#notIn": ["a","b"]}}` | `scalar` не в списке |
| `{"@var": {"#matches": "^re$"}}` | `scalar` матчит Go-regexp |
| `{"#not": <predicate>}` | отрицание любого predicate'а (рекурсивно) |

Аргументы (literal, элементы `#in`, regex `#matches`) могут содержать `@var` — подставляются до оценки.

### 4.4 Runtime globals — `@runtime.*`

Машина, для которой собирается конфиг. Поля работают в условиях и значениями в `config`; в
`vars` они не объявляются:

| Global | Источник | Значения |
|---|---|---|
| `@runtime.platform` | `runtime.GOOS` | `"darwin"`, `"windows"`, `"linux"` |
| `@runtime.arch` | `runtime.GOARCH` | `"amd64"`, `"arm64"`, `"386"` |
| `@runtime.target` | чей это конфиг | `"local"` — этой машины, `"remote"` — удалённой |

- Только text-predicate'ы (equality, `#in`, `#matches`, …); **голое** `"@runtime.platform"` в списке → ошибка.
- Win7 = `windows`+`386`: `{"and": [{"@runtime.platform": "windows"}, {"@runtime.arch": "386"}]}`.
- Namespace расширяемый; имя `runtime` в `vars[].name` зарезервировано.

### 4.5 Дисциплина именования

- `#` — control-constructs и predicate'ы (`#if`, `#in`, `#not`, `#notEmpty`, …); не попадают в выход.
- `@` — ссылки на переменные (`@var`) и runtime globals (`@runtime.*`).
- bare — обычные ключи данных и inner-ключи тела `#if` (`and`/`or`/`value`/`else`).
- Неизвестный `#*`-ключ → warn + drop (forward-compat для будущих constructs).

---

## 5. `params[]` — патчи `config`

Применяют `value` к секции `config` по dot-path при выполнении условия.

```json
{
  "name": "route.rules",
  "#enable": {"#or": ["@tun", "@enable_proxy_in"]},
  "mode": "prepend",
  "value": [ { ... } ]
}
```

| Поле | Описание |
|---|---|
| `name` | dot-path в `config` (`"inbounds"`, `"route.rules"`, `"dns.servers"`). |
| `value` | применяемое значение (любой JSON); поддерживает `@var` и `#if`. |
| `mode` | `replace` (по умолч.) \| `prepend` \| `append` (для массивов). |
| `platforms` | ОС применения (пусто = все). |
| `#enable` | условие на **всю** запись (§3.3). |

Порядок при загрузке: проверка `platforms` → `#enable` → слияние `value` по `mode`
→ подстановка `@var` → обход `#if`.

---

## 6. `presets[]` — пресеты вкладки Rules

Наборы правил/наборов-правил/DNS/outbound'ов. `@name` внутри пресета ищется сначала в его
`vars[]`, затем среди переменных шаблона. Снаружи пресета его переменная не видна.

| Поле | Тип | Описание |
|---|---|---|
| `id` | string | Стабильный slug (`[a-z0-9_-]+`), на него ссылается state. |
| `label` | string | Название в UI. |
| `description` | string | Описание (tooltip / карточка). |
| `default_enabled` | bool | Рекомендация: включён ли на fresh install. |
| `num` | int | Место правила в списке: меньше число — выше. Нет поля — 1000. |
| `sortable` | bool | `false` — правило нельзя двигать, и оно возвращается, если его убрать из состояния. По умолчанию `true`. |
| `locked` | bool | `true` — правило нельзя выключить и удалить. |
| `platforms` | array | ОС доступности (пусто = все). |
| `vars` | array | Локальные переменные (`PresetVar`, §6.1). |
| `rules` | array | Routing rules (массив объектов; `@var`, `rule_set`-ссылки, свой `#enable`). |
| `rule_set` | array | Определения rule_set (`PresetRuleSet`, §6.2). |
| `dns_servers` | array | Bundled DNS-серверы (`PresetDNSServer`, §6.3). |
| `dns_rules` | array | DNS-правила по порядку, у каждого свой `#enable`. Одно правило можно записать объектом `dns_rule`. |
| `for_each_node`, `for_each_node_do` | object | Повторить пресет для каждого узла конфига или собрать значения с узлов ([`TEMPLATE_REFERENCE.ru.md`](TEMPLATE_REFERENCE.ru.md), §4.5.1). |
| `outbounds` | array | Добавление/патч outbound'ов (`PresetOutbound`, §6.4). |

### 6.1 `PresetVar`

| Поле | Описание |
|---|---|
| `name` | локальное имя; `@name` в телах пресета. |
| `type` | `outbound` \| `dns_server` \| `enum` \| `text` \| `number` \| `bool` \| `text_list`. |
| `default_value` | умолчание (строка; для bool — `"true"`/`"false"`). `default` читается как то же поле. |
| `required` | `true` — правило, которое ссылается на пустую переменную, выпадает с предупреждением. |
| `ref` | имя переменной шаблона: пресет показывает её в своей форме, значение остаётся общим. |
| `unique` | для `text_list`: без повторов. |
| `wizard_ui` | `internal` — переменная только для сборки: в форме её нет. |
| `title` / `tooltip` | UI. |
| `options` | `enum` → `[{title,value}]`; `outbound`/`dns_server` → `["tag", …]` (whitelist). |
| `select` | для `dns_server`: `"local"` (только bundled пресета) \| `"global"` (все доступные, по умолч.). |
| `#enable` | условие активности. |

Пресет с переменной другого типа (`secret`, `int`, `interface`) не загружается.

### 6.2 `PresetRuleSet`

```json
{"tag": "geoip-ru", "type": "remote", "format": "binary", "url": "https://…/geoip-ru.srs", "#enable": ["@geoip_enabled"]}
{"tag": "messengers", "type": "inline", "format": "domain_suffix", "rules": [ { ... } ]}
```
`tag` локальный (при build → `<preset_id>:<tag>`). `type`: `inline` (с `rules`) или `remote` (с `url`). Свой `#enable`.

### 6.3 `PresetDNSServer`

```json
{"tag": "yandex", "type": "https", "server": "dns.yandex", "detour": "@outbound", "#enable": ["@use_dns_override"]}
```
`type`: `udp`/`https`/`tls`/`h3`/`fakeip`. Поля `server`, `server_port`, `path`, `tls`, `detour` (может быть `@var`),
`description`; у `fakeip` — `inet4_range`, `inet6_range`. В config попадает, только если выбран через
`@dns_server`-var или упомянут в `server` DNS-правила пресета.

### 6.4 `PresetOutbound`

```json
{"mode": "add",    "tag": "auto", "type": "urltest", "options": { ... }, "#enable": ["@flag"]}
{"mode": "update", "tag": "proxy-out", "options": { ... }}
```
`mode`: `add` (новый, нужен `type`) \| `update` (патч существующего по `tag`). Поля зеркалят
Направление (`options`, `filters`, `addOutbounds`, `preferredDefault`, `comment`, `auto`). Свой `#enable`.

---

## 7. `parser_config` / `config` / `dns_options`

- **`parser_config`** — настройки парсера подписки (`reload`, …) + статические outbound-группы
  (`selector`/`urltest` через `addOutbounds`/`filters`). Узлы подписок попадают в секции `outbounds` и
  `endpoints` конфига; какие из них берёт группа, решает `filters`. `required: true` у Направления
  запрещает его удалить; первое такое — основное, на него переводится негодный Default direction.
- **`config`** — скелет sing-box: `route` (rules, rule_set, final, …), `experimental` (clash_api, cache),
  `inbounds`, `log` и т.д. Принимает `@var`, патчится `params`, обходится `#if`.
- **`dns_options`** — `servers[]` (каталог: засевается в список состояния один раз, пользователь удаляет
  шаблонные серверы и возвращает их из каталога) и `rules[]` (дефолты DNS-вкладки). Скаляры DNS задаются переменными
  `vars` с `wizard_ui: "fix"` (`dns_strategy` → `config.dns.strategy`, `dns_final` → `config.dns.final`,
  `dns_default_domain_resolver` → `config.route.default_domain_resolver.server`,
  `dns_resolver_no_stale` → `config.route.default_domain_resolver.disable_optimistic_cache`).

> 📖 Подробнее: фильтры узлов — [`DIRECTION_FILTERS.ru.md`](DIRECTION_FILTERS.ru.md); хранение в state
> (`vars`, `dns`, правила) — [`WIZARD_STATE.ru.md`](WIZARD_STATE.ru.md); движок и формат
> stock-JSON — [`TEMPLATE_REFERENCE.ru.md`](TEMPLATE_REFERENCE.ru.md), §1.

---

## 8. Ошибки загрузки (частые)

| Симптом | Причина |
|---|---|
| `bare var-ref "x" in if[]; use "@x"` | элемент `if`/`if_or` без `@`. |
| `vars[].name "runtime" is reserved` | имя занято namespace'ом `@runtime.*`. |
| `@x is not declared in vars` | `@var` в `config`/`params` без объявления в `vars`. |
| `template sets both sections and vars` | переменные объявляются в одном контейнере: `sections[]` или плоский `vars[]`. |
| `sections[N]: empty id` / `invalid id` / `sections: duplicate id` | разделу нужен уникальный `id` в kebab-case. |
| `sections[<id>]: empty name` / `vars is required` | разделу нужны `name` и `vars`. |
| `separator is not allowed inside a section` | уберите разделитель — группу задаёт раздел. |
| `#if has both "and" and "or"` | в теле длинной формы `#if` оба — допустим один. |
| `#if missing "value"` | в теле длинной формы `#if` нет обязательного `value`. |
| `#if: array form needs 2 or 3 elements` | короткая форма `#if` с одним элементом или с четырьмя и более. |
| `#if: condition (element 0) must not be an array` | список в позиции условия — нужен `{"#and": [...]}`. |
| `predicate key "x" must start with @ or be #not` | неверная форма predicate'а (var — это ключ `@var`, предикат — значение). |
| `unknown runtime global @runtime.x` | поле namespace вне `platform`/`arch`/`target`. |

Чтобы попробовать изменённый шаблон, замените файл, путь к которому показывает
**Settings → Storage → Template**, и выберите **Rebuild config only** или **Rebuild & restart sing-box** в меню **⋮** строки **Configurator** на вкладке **Local**. Уже открытое окно Конфигуратора нужно
открыть заново. После обновления лаунчера файл в каталоге данных заменяется шаблоном новой
версии.
