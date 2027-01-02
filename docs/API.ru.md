# Debug API

**🌐 Язык**: [English](API.md) | Русский

Локальный HTTP API на `127.0.0.1`, bearer-auth, выключен по умолчанию. **Самоописываемый** ([SPEC 078](../SPECS/078-F-C-API_SELF_DESCRIBE/SPEC.md)): `GET /` отдаёт манифест, `GET /help` — список эндпоинтов, так что агенту достаточно дать base URL + токен. Группы: discovery/info, state read, state write, actions, traffic profiler, snapshot. Используется для автоматизации (bash + curl), MCP-обёрток для AI-агентов, CI/CD-валидации шаблонов, headless-deployment и снятия полного снапшота для bug-report’а (`/debug/snapshot`).

> Source of truth: код `core/debugapi/`. Этот документ — generated-style сводка из реальных handler-ов; [SPEC 038](../SPECS/038-F-C-DEBUG_API/SPEC.md) описывает оригинальный дизайн и осталась как историческая референс.

---

## TL;DR

```bash
# 1. Включить в UI: Settings → Debug API (localhost) → ✓
# 2. Скопировать токен: тот же экран, кнопка "Copy token"
# 3. Записать в env
export TOKEN="<paste-here>"
export API="http://127.0.0.1:9263"

# 4. Проверить
curl -s "$API/ping"                                    # → {"ok":true}    (без auth)
curl -s -H "Authorization: Bearer $TOKEN" "$API/version"
# → {"launcher":"vX.Y.Z","singbox":"X.Y.Z-lx.N","api":"debugapi/v1"}
```

---

## Подключение

`bin/settings.json` ниже — в каталоге данных, а не рядом с программой: его показывает `GET /debug/paths`.

| Что | Где |
|---|---|
| Bind | `127.0.0.1:<port>` — **hard-coded loopback**, на LAN не вынесешь |
| Дефолтный порт | **9263** |
| Override порта | `bin/settings.json` → `debug_api_port` (1024–65535, `0` = дефолт) |
| Включить/выключить | `bin/settings.json` → `debug_api_enabled` (UI: Settings → checkbox) |
| Bearer-токен | `bin/settings.json` → `debug_api_token` (UI: Settings → Debug API → Copy token) |
| Регенерация токена | UI: **Settings → Debug API → «Regenerate»** (с подтверждением; ротирует токен и перезапускает listener). Альтернатива — удалить ключ из `settings.json` и перезапустить лаунчер |
| Comparison | `subtle.ConstantTimeCompare` (constant-time) |
| Header | `Authorization: Bearer <token>` |

Адрес виден в Settings → Debug API рядом с чекбоксом — копи-пейст готовой строки `127.0.0.1:<port>`.

---

## Обнаружение и справка

API **самоописываемый** ([SPEC 078](../SPECS/078-F-C-API_SELF_DESCRIBE/SPEC.md)): дайте агенту base URL и токен — дальше он прочитает поверхность сам.

| Метод | Путь | Auth | Ответ |
|---|---|---|---|
| GET | `/ping` | — | `{"ok":true}` |
| GET | `/` | ✓ | **Манифест** — `api`, `spec`, `launcher`, `core`, `auth`, `docs` (ссылка на этот файл, привязанная к версии), `hint`, `endpoints[]` (метод/путь/класс/описание). |
| GET | `/help` | ✓ | `{"endpoints":[{method,path,class,summary,auth}, …]}` — только список эндпоинтов, по записи на метод. |
| GET | `/help?format=json` | ✓ | Полная справка: `{api, spec, launcher, classes, endpoints:[{method, path, class, description, params, body, screens}]}`. Подробно — ниже. |
| GET | `/version` | ✓ | `{"launcher":"vX.Y.Z","singbox":"X.Y.Z-lx.N","api":"debugapi/v1"}` |

### Полная справка и классы команд

`GET /help?format=json` отдаёт по записи на каждый метод каждого пути:

- `description` — что делает вызов и что отвечает;
- `params` — `[{name, in, required, description}]`, `in` — `path` или `query`; если параметров нет, поля нет;
- `body` — `{description?, fields:[{name, type, required, description}], example}`; если тела нет, поля нет;
- `screens` — всегда `[]`: команд, открывающих экран, у лаунчера нет;
- `class` — что может сделать вызов:

| `class` | Смысл |
|---|---|
| `read` | Каждый `GET` и замеры, которые ничего не сохраняют: `/action/ping-all`, `/proxies/delay`, `/chains/{tag}/probe`, `/assistant/check-url`, `/assistant/check-exit`, `/diagnostics/*` и те же вызовы машины под `/remote/machines/{id}/…` |
| `change` | Пишет на этом компьютере: добавить сервер, правило, папку, подписку, запись DNS, включить или выключить одну вещь (`PATCH …/enabled`), изменить или передвинуть одну запись DNS, переключить выход, запустить и перезапустить ядро, пересобрать конфиг, снять снимок настроек; сюда же `/remote/machines/{id}/ui/connect` (переводит вкладку Servers на машину) и `/remote/machines/{id}/resources/{name}/download` (копирует с неё файл) |
| `dangerous` | Каждый `DELETE` и `/traffic/clear`; замена списка целиком (`PATCH /state/rules`, `/state/dns`, `/state/dns/rules`) и `/backup/import`; `/snapshots/{name}/restore`; `/state/saved/load`, `/state/new`, `/state/copy-from`; `/settings/storage`; `/taildrop/send`; `/action/stop`; любое изменение удалённой машины и сопряжение с ней; произвольные вызовы; сопряжение с локальной службой, его разрыв и её настройки; `/impair/*` |

Того, у кого есть токен, класс не ограничивает: он нужен вызывающему, который решает, спросить ли сначала человека. Команда, добавленная без класса, показывается как `dangerous`.

Авторизованный запрос к **неизвестному** пути возвращает `404` с указателем `docs` — агент, промахнувшийся с путём, возвращается к `/` и к этому файлу.

На экране Settings → Debug API есть кнопка **Copy API info**: она кладёт в буфер JSON-карточку подключения (`base_url`, `token`, `launcher`, `core`, `auth`, `docs`, `hint`) — передайте её агенту, и у него есть всё, чтобы подключиться с нуля.

```bash
curl -s "$API/ping"
curl -s -H "Authorization: Bearer $TOKEN" "$API/"       # manifest
curl -s -H "Authorization: Bearer $TOKEN" "$API/help"   # endpoint list
curl -s -H "Authorization: Bearer $TOKEN" "$API/help?format=json" \
  | jq '.endpoints[] | select(.path=="/state/rules" and .method=="POST")'   # как добавить правило
curl -s -H "Authorization: Bearer $TOKEN" "$API/version"
```

---

## Чтение состояния

| Метод | Путь | Назначение |
|---|---|---|
| GET | `/state` | Снимок рантайма: `{running, active_proxy, selected_group, singbox_version, subs_last_updated_unix}` |
| GET | `/proxies` | Список прокси (`[]api.ProxyInfo`) ядра этого компьютера: группа, выбранная на вкладке Servers. Машина, открытая на вкладке Remote, на него не влияет — её узлы в `/remote/machines/{id}/proxies` |
| GET | `/state/full` | Полный `state.json` (после load + миграций). Записи `warnings[]` узла несут `applied: false`, если правило реестра сообщено, но к написанному вручную узлу не применено (контракт 1.1.87, PARSING_PRINCIPLES §10); отсутствие = применено |
| GET | `/state/rules` | `{"rules":[]state.Rule}` — секция [SPEC 053](../SPECS/053-F-C-PRESET_BUNDLES/SPEC.md). `?brief=1` — по строке на правило: `{num, name? \| ref?, kind, enabled, goes_to:[], dns}` |
| GET | `/state/dns` | Вся секция `state.DNSOptions` ([SPEC 056](../SPECS/056-R-C-DNS_SCHEMA_REDESIGN/SPEC.md)). `final`, `strategy`, `default_domain_resolver` — значения, с которыми собирается конфиг: выбор пользователя или умолчание шаблона |
| GET | `/state/dns/rules` | `{"rules":[{key, index, kind, name?, enabled, record}], "text":"..."}` — все DNS-правила с адресами; `text` — **только USER**-правила как wizard-текст |
| GET | `/state/outbounds/resolved` | `{"outbounds": []Direction}` — merge'нутые после [SPEC 057](../SPECS/057-R-C-OUTBOUNDS_PRESET_BINDING/SPEC.md)/058 expansion (template + preset patches + user overrides); поля [SPEC 104](../SPECS/104-F-C-LAUNCHER_CHANNELS_MODEL/SPEC.md) `label`/`disabled`/`auto` включены |
| GET | `/state/log-level` | `{level, is_set, default, effective, allowed}` — `level` = сырое `vars[log_level]` (`""` если не задан), `effective` = что реально возьмёт sing-box (при пустом — `default`, т.е. `warn`) |

```bash
# Что сейчас выбрано
curl -s -H "Authorization: Bearer $TOKEN" "$API/state" | jq

# Полная конфигурация
curl -s -H "Authorization: Bearer $TOKEN" "$API/state/full" > backup.json
```

**Ошибки:** `401` (no/bad bearer), `404` (state.json не существует — fresh install), `500` (load/parse error).

---

## Запись состояния

Все patch-endpoint'ы возвращают `{"ok":true,"diff_summary":["..."]}` на успех. Запись синхронная и атомарная (`.tmp + Rename`); весь цикл load-modify-save идёт под **блокировкой файла** (`state.Update` для `/state/*`, `locale.UpdateSettings` для `/settings/*`), общей со всеми, кто пишет файл в приложении: Save Конфигуратора, обновление подписок, трей. Две одновременные правки не теряют друг друга. У каждой удалённой машины свой файл — правка двух разных машин не встаёт в очередь.

| Метод | Путь | Тело | Что делает |
|---|---|---|---|
| GET | `/state/servers` | — | `{"servers":[{tag, kind, type?, enabled, off_by?, off_reason?, folder_id?, folder?, in_config, config_tag?, not_in_config_because?}], config_stale}` — корневые `kind=server` и члены папок. По нему находят `tag` для `DELETE`. `?all=1` — ещё узлы подписок и отдельные цепочки и группы. Поля состояния — [ниже](#состояние-сервера). |
| POST | `/state/servers` | `{"input":"…", "folder"?:"…", "tag"?:"…", "detour"?:{"tag":"…", "folder"?:"…"}}` | Добавляет узлы так же, как поле добавления источника в Конфигураторе. `input` — ссылки по одной в строке; текст `.conf` WireGuard/AWG; текст одного профиля OpenVPN `.ovpn` (весь ввод — один узел); `vpn://`; JSON sing-box (один outbound, массив или документ с `outbounds`). Обычный адрес `http(s)://` с портом или логином — прокси, если он идёт в папку или если таковы все строки списка; одиночный в корне — подписка, пишите `proxy-http://` или `proxy-https://`. Ответ: `added:[{tag, folder_id?, type, warnings:[code]}]`, `skipped:[{line, tag?, reason}]`. `line` — номер строки ввода с 1 (`0` — запись из JSON); `reason` — `subscription_url` (подписки здесь **не** добавляются), `duplicate` (такая ссылка уже лежит корневым сервером), `unrecognized: …`, `unsupported outbound type: X` либо текст ошибки разбора. `tag` принимается, только если из ввода получился ровно один узел (иначе `422`). Тег уникализируется против корневого пространства имён (`X`, `X #2`, …), в папке — против состава папки. `folder` ищется по ULID, затем по имени (`kind=folder`; подписка → `422`). В документе sing-box запись, на которую другая ссылается через `detour` (например, Tailscale-endpoint), ложится своим узлом, а ссылающаяся получает на неё `detour` по итоговому тегу (`added[].detour`); если цель не легла, пропускаются и записи, идущие через неё. `detour` запроса ставится только узлам без своего detour — вставленная цепочка целиком идёт через него. Без `detour.folder` это корневое имя: узел, цепочка, Направление, тег свёртки или outbound шаблона (блокирующий → `422`); с `detour.folder` (ULID или имя папки **или** подписки) — узел этого контейнера по сырому тегу. Цели нет → `422`, `field: detour.tag` / `detour.folder`, ничего не добавляется. Ничего не добавлено → `200` с `added:[]`, состояние не сохраняется. |
| PATCH | `/state/servers?tag=&folder=` | `{"detour":{"tag":"…", "folder"?:"…"}\|null}` | Задаёт или снимает (`null`) detour одного сервера. Цель указывается как в `POST`. Ответ: `server:{tag, folder_id, detour, previous}`. С `handshake_detour` вместо `detour` — jump-сервер, через который открывается сервер WARP по MASQUE: дальше трафик идёт напрямую, а сайты видят страну jump-сервера. Нужно ядро `1.15.0-lx.1-rc.10` или новее там, где исполняется конфиг; Направление, где рядом с серверами есть Direct, принимается: пока в нём выбран Direct, WARP выходит в вашей стране, а новый выбор действует со следующего открытия WARP. То, с чем сервер выпал бы из конфига, отклоняется с `422`. Ответ: `server:{tag, folder_id, handshake_detour, previous}`. |
| DELETE | `/state/servers?tag=&folder=` | — | Удаляет корневой `kind=server` (без `folder`) или члена папки. Ответ: `deleted:{tag, folder_id?, links_removed:[], directions_updated:[], dangling:[]}`. Ссылки снимаются: `detour`, хопы цепочек, члены и `default` групп и (у корневого узла) списки `include` Направлений. Ссылки **по имени** (`outbound` и `download_detour` правил, `route_final`, `detour` DNS, `vars`, `options.default` Направления, его отбор по умолчанию и правки пользователя у Направления шаблона или пресета) не переписываются, а перечисляются в `dangling` (только у корневых узлов — у члена папки корневого имени нет) — как в Конфигураторе: сообщает, не чистит. У узла Tailscale удаляется и каталог состояния. |
| GET | `/state/folders` | — | `{"folders":[{id, name, enabled, nodes, replace?, tag_prefix?, tag_postfix?, detour?}]}`; `?folder=` — `{folder, record}` — все источники `kind=folder`, пустые тоже (`GET /state/servers` перечисляет узлы, пустой папки там нет); `nodes` — число членов, `replace` — тег свёртки. |
| POST | `/state/folders` | `{"name":"…", "enabled"?:bool}` | Создаёт пустую папку в конце списка источников, как **Add folder** в Конфигураторе (`enabled` по умолчанию `true`). `name` обязателен и не должен совпадать с именем папки или подписки (`422`, `field: name`) — API ищет папки и по имени, и вторая с тем же именем сделала бы `folder=<name>` неоднозначным. Ответ: `folder:{id, name, enabled, nodes}`; наполнять через `POST /state/servers` с `"folder":"<id или имя>"`. |
| DELETE | `/state/folders?folder=&with_nodes=` | — | Удаляет папку, найденную по ULID, затем по имени (подписка → `422`). Папка с узлами удаляется только с `with_nodes=1` (иначе `422`, `field: with_nodes`, ничего не меняется): её узлы уходят вместе с ней, а ссылки на них в других местах снимаются так же, как `DELETE /state/servers` снимает их для каждого узла. Тег `replace` свёрнутой папки (и его `-auto`) — корневое имя: ссылки и записи `include` Направлений на него снимаются, ссылки по имени перечисляются в `dangling`. Ответ: `deleted:{id, name, nodes_removed:[], links_removed:[], directions_updated:[], dangling:[]}`. |
| PATCH | `/state/rules` | `{"mode":"replace"\|"append", "rules":[]state.Rule}` | Заменяет / добавляет правила. Каждое валидируется через `r.DecodeBody()` (kind discriminator: preset/inline/srs). Если запрос добавил, удалил, включил или выключил пресет, DNS и Направления пресетов синхронизируются, как при добавлении и удалении одного пресета; иначе они не меняются. Пресет-голова, пропущенный в `replace`, вернётся при загрузке, поэтому его DNS-записи и Направления остаются. Правило без цели или с неизвестным `outbound` → `422`, `field: rules[i].body.outbound`, если его не было в списке раньше. Для одного правила — `PATCH /state/rule` и `POST /state/rules/move`. Новое правило проверяется, как у `POST`: занятое имя или нет условия → `422`, `field: rules[i].…`; стоявшие раньше не судятся. |
| POST | `/state/rules` | одна запись правила state v8: `kind`, `id?`, `ref?`, `name?`, `enabled?` (по умолчанию `true`), `num?`, `refs?`, `vars?`, `body?` | Добавляет одно правило. `inline`/`srs`: `body` — сырое правило sing-box, обязано нести `outbound` или `action`; неизвестный `outbound` → `422`, `field: body.outbound`. Прочие проверки — те же, что у `PATCH /state/rule`: занятое имя, нет условий, негодный DNS-сервер, файл набора или поле пресета. `preset`: `ref` — пресет шаблона, которого ещё нет среди правил. `num` не задан → следующий номер пользовательской зоны (inline/srs) или якорь пресета из шаблона (preset); список остаётся отсортированным. Ответ: `num`. Добавление пресета синхронизирует секции DNS и outbound, как Save в Конфигураторе. |
| DELETE | `/state/rules?num=\|name=\|ref=` | — | Удаляет ровно одно правило (один селектор). Ответ: `deleted:` запись правила. Совпало несколько → `409` с `nums:[…]` — повторить по `num`. Пресет-голова (несортируемый) → `422`. Удаление пресета синхронизирует DNS/outbound, как добавление. Направление, которое дал пресет, остаётся собственной записью вместе с правками пользователя, пока на него кто-то ссылается, — как в Конфигураторе. |
| PATCH | `/state/dns` | `state.DNSOptions` | Заменяет **всю** секцию `dns` (servers + rules; до state v8 ключ назывался `dns_options`). Каждый server/rule валидируется по `kind`. **Тело обязано содержать оба ключа — `servers` и `rules`** (пустой список — явный сброс); нет ключа → `422` с подсказкой про точки для одной записи, незнакомое поле, и внутри записи тоже → `400` с его именем; состояние не трогается. То, что вернул `GET`, принимается обратно без правок. `final`, `strategy` и `default_domain_resolver` меняются, только если присланы; пустая строка снимает выбор (`strategy` — не задана, у двух других — умолчание шаблона). `template_catalog` ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md)) — часть секции: передайте его как вернул `GET`, и шаблонные серверы, не попавшие в `servers`, останутся удалёнными; без него при сохранении каталог засевается заново и возвращаются все шаблонные серверы (`required` — всегда). Новые `final` и `default_domain_resolver` — только включённый DNS-сервер, новая `strategy` и переменная шаблонного сервера — из их значений, иначе `422`; то, что стояло раньше, не проверяется. В ответе `changed`: `false` — отличий нет, файл не переписан. |
| POST | `/state/dns/servers` | `{"kind"?:"user", "tag"?, "enabled"?, "body":{…}}` | Добавляет пользовательский DNS-сервер (только `kind=user`; template/preset → `422`). `tag` можно взять из `body.tag`; заданы оба и различаются → `422`, `field: body.tag`. Занятый тег (среди `dns.servers` или DNS-серверов шаблона) → `422`. `body.detour`, если есть, должен быть известной целью. Ответ: `tag`. |
| DELETE | `/state/dns/servers?tag=&target=` | — | Удаляет DNS-сервер, свой или шаблонный (сервер пресета и обязательный по шаблону → `422`); шаблонный возвращает `POST /state/dns/servers/template`. Ответ: `deleted:{tag, moved?:{target, refs}}`. Занятый сервер → `409` с `conflicts`, ничего не удалено; `target` переводит всё, что им пользуется, на указанный сервер (см. **Одна запись**). |
| PATCH | `/state/dns/rules` | `{"text":"..."}` | Заменяет **только USER** rules; preset-rules сохраняются. `""` (пустой текст) = wipe user rules. В ответе `changed`. |
| POST | `/state/dns/rules` | `{"rule":{…}}` | Дописывает одно пользовательское DNS-правило — один объект правила DNS sing-box (не массив) с `server` или `action`. Ответ: `index`, `key`. |
| DELETE | `/state/dns/rules?key=\|index=` | — | Удаляет одно пользовательское DNS-правило по `key` (из `GET /state/dns/rules`) или по `index` в `dns.rules`. Ответ: `deleted:` запись. Запись пресета → `422` (её можно выключить); такого правила нет → `404`. |
| PATCH | `/state/log-level` | `{"level":"trace"\|"debug"\|"info"\|"warn"\|"error"\|"fatal"\|"panic"}` | Пишет `vars[log_level]` → forced rebuild `config.json` → **restart sing-box** (активные соединения рвутся). Отвечает `202` + `{"ok":true,"level":"...","warning":"active connections reset"}`, а не общим `{"ok":true,"diff_summary":[...]}`. Поле `level` обязательно; невалидный уровень → `400` со списком `allowed` (ядро не трогается). |

Каждый `POST`/`DELETE` и `PATCH /state/servers` выше ([SPEC 160](../SPECS/160-F-C-STATE_API_CRUD/SPEC.md)) отвечает `{"ok":true,"diff_summary":["…"], …}` плюс собственное поле операции и работает как кнопки Конфигуратора: после сохранения локальный `config.json` пересобирается — `config_rebuilt:true`, либо `config_rebuilt:false` с `config_rebuild_error`, если пересборка не удалась (правка уже на диске, вызов не повторять). Зеркала `/remote/machines/{id}/state/*` не пересобирают конфиг машины (`config_rebuilt` всегда `false`): его собирает `POST /remote/machines/{id}/config/rebuild` по окончании правок (см. **Удалённые машины**).

<a id="core-check"></a>**Проверка ядром до записи.** Каждый `POST` и `PATCH` под `/state` этого компьютера и `POST /warp`: конфиг с правкой собирается в памяти и показывается `sing-box check`. Ядро отвергло его либо сервер или цепочку в нём, а прежний конфиг принимало → `422` с его словами, файл не тронут. Новый сервер, которого ядро не принимает, не добавляется, остальные добавляются: он в `skipped` с причиной. Папка или подписка включается без таких серверов, они остаются выключенными: `core_rejected:[{tag, reason}]`. Правка сохраняется как обычно, если прежний конфиг тоже отвергался, ядра нет или оно не ответило, конфиг не собирается (нет серверов). Пересборка после записи тот же конфиг ядру второй раз не показывает. Без проверки: удаление, выключение, `dry_run`, новый порядок (`…/move`, `…/reorder`); `POST /state/subscriptions/refresh` — негодные узлы выключит сборка; `POST /state/saved/load`, `/state/new`, `/state/copy-from` и `/backup/import` — приносят готовый набор целиком, о сборке скажет ответ; `PATCH /state/log-level` — закрытый список. Для `/remote/machines/{id}/state/*` ядра рядом нет: проверяются только поля.

Ни одна команда над одной записью, включая `…/enabled`, не сохраняет круг — сервер, цепочку, группу или Направление, путь от которых возвращается к ним же. Ответ — `422` со всеми звеньями по порядку (`"A" goes through "B", and "B" already goes through "A": …`), ничего не меняется. Круг, который был в настройках раньше, другим правкам не мешает. Сервер через Направление, чей фильтр берёт этот сервер, — не круг: сборка просто не предлагает сервер внутри этого Направления. То же, когда Направление ведёт обратно через другое: `vpn ①` предлагает `proxy-out`, а `proxy-out` берёт все серверы — серверы, пущенные через `vpn ①`, внутри `proxy-out` не предлагаются. Папка или подписка, показанная одной группой, не идёт прямо через эту группу или её `-auto`, в каком бы порядке это ни задавали: в группе не осталось бы серверов, и они подключались бы мимо VPN. Один её сервер — может, пока в группе остаётся другой. Через Направление или группу, куда эта группа входит (и через `proxy-out`), — может: правка сохраняется, а `warnings` в ответе говорит, что сделает сборка: группа не попадёт в конфиг или в это Направление, её серверы подключаются через него, а если там больше ничего не остаётся — напрямую.

Тот же `422` без изменений приходит, когда новая ссылка увела бы трафик не туда:

- `detour` сервера ведёт на цепочку: `"A" cannot go through "C": "C" is a chain, and a server cannot go through a chain. …` — сборка сняла бы ссылку, и сервер подключался бы напрямую, мимо VPN;
- `detour` ведёт на выключенную цель или на группу без серверов;
- в основном Направлении (`proxy-out`) не осталось бы серверов: все ходили бы через него самого — прямо или через Направление, которое его предлагает;
- включается цепочка, чей сервер или группу уже использует другая цепочка: одна из двух не попала бы в конфиг.

Выключение и включение самой цели отказа из-за серверов, которые на неё ведут, не получает: пока она выключена, они подключаются напрямую, и об этом пишет отчёт сборки. `POST /backup/import` и `POST /snapshots/{snapshot}/restore` этого не проверяют.

```bash
# Добавить один узел ссылкой — остальные настройки (правила, DNS) не трогаются
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/servers" \
  -d '{"input":"vless://UUID@host.example:443?security=reality&sni=example.com&pbk=KEY&sid=ab#My%20node"}'
# → {"ok":true,"added":[{"tag":"My node","type":"vless","warnings":[]}],"skipped":[],"config_rebuilt":true,…}

# В папку, с явным тегом
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/servers" -d '{"input":"vless://…","folder":"Work","tag":"work-1"}'

# Список серверов и удаление
curl -s -H "Authorization: Bearer $TOKEN" "$API/state/servers" | jq
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" "$API/state/servers?tag=My%20node" | jq .deleted
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" "$API/state/servers?tag=work-1&folder=Work"

# Тестовая папка: создать, положить туда копию узла, идущую через
# корневой узел "hop", затем удалить папку вместе с узлами
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/folders" -d '{"name":"lx-test"}' | jq .folder.id
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/servers" -d '{"input":"vless://…#copy","folder":"lx-test","detour":{"tag":"hop"}}'
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" "$API/state/folders?folder=lx-test&with_nodes=1" | jq .deleted

# Inline-правило маршрута (запись state v8: name/vars/refs — поля записи,
# body — сырое правило sing-box), затем удаление по имени
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/rules" \
  -d '{"kind":"inline","name":"Work","body":{"domain_suffix":["corp.example"],"outbound":"Work"}}'
# → {"ok":true,"num":101,…}
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" "$API/state/rules?name=Work"
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" "$API/state/rules?num=101"

# Добавить правило-пресет из шаблона
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/rules" -d '{"kind":"preset","ref":"ru-direct"}'

# Заменить все правила одним preset-ref'ом
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/rules" \
  -d '{"mode":"replace","rules":[{"kind":"preset","ref":"ru-direct","enabled":true}]}'

# Добавить / удалить DNS-сервер
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/dns/servers" \
  -d '{"tag":"cf-doh","body":{"type":"https","server":"1.1.1.1"}}'
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" "$API/state/dns/servers?tag=cf-doh" | jq .deleted

# Добавить / удалить DNS-правило (index — позиция в dns.rules из GET /state/dns)
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/dns/rules" -d '{"rule":{"domain_suffix":["corp.example"],"server":"cf-doh"}}'
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" "$API/state/dns/rules?index=3"

# Patch DNS rules text (как в UI Raw-режиме)
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/dns/rules" \
  -d '{"text":"{\"rules\":[{\"domain\":\"example.com\",\"server\":\"cf\"}]}"}'

# Поднять логи до trace (рвёт активные соединения — ядро перезапускается)
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/state/log-level" -d '{"level":"trace"}'
```

> `POST /traffic/verbose` — булев частный случай этой же ручки: умеет только `debug` (`true`) и `warn` (`false`). Для остальных уровней используйте `PATCH /state/log-level`.

#### Одна запись

Включить, выключить, прочитать, изменить, передвинуть или удалить одну запись; остальные не меняются. Адрес — тот же, что в `DELETE` той же вещи, тело у каждого `…/enabled` — `{"enabled": true}` или `{"enabled": false}`. С `dry_run=1` в запросе `…/enabled` ничего не пишет: `{"ok", "dry_run": true, "changed", …}` говорит, изменится ли вещь, а отказ — тот же, что без него.

| Метод | Путь | Тело | Что делает |
|---|---|---|---|
| PATCH | `/state/rules/enabled?num=\|name=\|ref=` | `{"enabled":bool}` | Одно правило маршрута. Пресет вместе с собой добавляет или убирает свои DNS-записи и Направления. Закреплённый пресет в начале списка → `422` |
| GET | `/state/rule?num=\|name=\|ref=` | — | Одно правило маршрута: `{rule, can_move, preset?}`. `preset` — у правила-пресета: `{title, always_on, rule_sets, dns_rule?, vars:[{name, title, type, value, default, options?, off_because?}]}`, все поля его окна |
| PATCH | `/state/rule?num=\|name=\|ref=` | `{"name"?, "enabled"?, "body"?, "vars"?, "dns"?, "resolve"?, "srs_mode"?, "update_interval_hours"?, "download_detour"?}` | Меняет одно правило, см. [ниже](#one-rule). Ответ: `rule` |
| POST | `/state/rules/move` | `{"rule":<num>\|"<имя или ref>", "after":<num>\|"<имя или ref>"\|null}` | Ставит правило сразу после другого; `null` — на первое место, какое ему можно занять. Номера меняются, как после перетаскивания в Конфигураторе. Ответ: `order:[{num, name? \| ref?}]`. Пресет, закреплённый в начале, → `422` |
| POST | `/state/rules/convert?ref=\|num=` | — | Превращает правило-пресет в свои правила на его месте; обновления шаблона до них больше не доходят. Ответ: `converted:{preset, rules, not_carried:[]}` — что пресет давал ещё и чего у правил нет. `?dry_run=1` — тот же ответ, ничего не записано. Пресет, который не превращается, → `422` с причиной |
| POST | `/state/rules/import/preview` | `{"link":"lxbox://rules/…"\|"https://…"}` | Что добавит ссылка на правила, ничего не записано: `{plan, rules, dns_servers, dns_rules}`, строка — `{index, name, added_as?, skipped?, warnings?, record?}` |
| POST | `/state/rules/import` | `{"link", "plan", "pick"?:{"rules":[], "dns_servers":[], "dns_rules":[]}}` | Добавляет то, что показал предпросмотр; `pick` — номера, пропущенный список — всё, что переносится. Файл или настройки с тех пор изменились → `409`. Ответ: `added` |
| PATCH | `/state/servers/enabled?tag=&folder=` | `{"enabled":bool}` | Корневой сервер, член папки или узел подписки (`folder` — id или имя папки либо подписки) |
| POST | `/state/servers/copy?tag=&folder=` | необязательное `{"name":"…", "to":"<папка>"\|null}` | Копирует один сервер, как **Duplicate** в Конфигураторе; ни ссылки, ни ключа нет ни в запросе, ни в ответе. Копия — следующая строка, выключена, имя `X #2` или заданное; узел подписки копируется одиночным корневым сервером. `201`: `{ok, from, tag, folder?, enabled:false}` — `tag` — имя копии, `folder` — id папки, в которой она лежит. С `to` копия ложится в другую папку или, с `null`, вне папок: она включена, если включён оригинал, и сохраняет имя, если оно свободно |
| PATCH | `/state/servers?tag=&folder=` | `{"tag":"…"}` | Переименовывает сервер, корневой или в папке; шлётся отдельно. Ответ: `server`, `previous`, `affected`, `dangling` |
| PATCH | `/state/servers?tag=&folder=` | `{"body":{…}, "replace_body"?:bool, "force"?:bool}` или `{"raw":"…", "force"?:bool}` | Меняет [содержимое сервера](#server-body), не удаляя его. Ответ: `server`, `warnings?`, `removed?`, `raw_extras_dropped?` |
| POST | `/state/servers/move?tag=&folder=` | `{"to":"<папка>"\|null}` | Переносит ваш сервер, цепочку или группу в папку (`folder` в адресе — где он сейчас) или, с `null`, из папки в корень. Ответ: `from`, `tag` — имя на новом месте, `folder?`, `affected`, `dangling` |
| PATCH | `/state/folders/enabled?folder=` | `{"enabled":bool}` | Папка целиком |
| POST | `/state/folders/copy?folder=` | необязательное `{"name":"…", "tag_prefix":"…"}` | Копирует папку с её серверами, как **Duplicate…**: следующая строка, выключена; имя и префикс с `#2` или заданные. Ссылки между её серверами ведут на копии; цепочки и свёртка не копируются. `201`: `{ok, from, folder, name, tag_prefix, servers, enabled:false}` — `folder` — id копии, `servers` — сколько серверов скопировано. Подписка → `422` |
| DELETE | `/state/folders?folder=&keep_servers=1` | — | Удаляет папку, а её серверы оставляет в корне, как **Move nodes to root**. Ответ: `deleted`, `moved:[{from, tag}]`, `affected` |
| POST | `/state/folders/fill?folder=` | `{"subscription":"<id или имя>"}` | Как **Fill from subscription…**: кладёт узлы подписки в папку; повтор обновляет их. Ответ: `folder`, `added`, `warnings?` |
| GET | `/state/subscriptions` | — | `{"subscriptions":[{id, name, url, enabled, nodes, nodes_enabled, tag_prefix?, tag_postfix?, replace?, update_interval_hours?, detour?, identity?, relays_in_directions, import_rules?, import_rules_enabled, last_status?, last_success_at?, last_error?}]}`; `?subscription=<id или имя>` — `{subscription, nodes:[{tag, kind, type?, enabled, off_by?, off_reason?, in_config, config_tag?, not_in_config_because?}], record, config_stale}` |
| POST | `/state/subscriptions` | `{"url":"…", "name"?, "tag_prefix"?, "update_interval_hours"?, "enabled"?}` | Добавляет подписку в конец списка. Узлы приходят с `POST /state/subscriptions/refresh`. Не http(s)-адрес, адрес или имя уже есть в списке → `422` |
| POST | `/state/subscriptions/refresh?subscription=&wait=` | — | Загружает одну подписку заново, как кнопка обновления в её строке; выключенную тоже. Остальные не трогает. Ответ: `{ok, changed, subscription, added:[…], removed:[…], config_rebuilt}` — теги узлов, которые появились и пропали; `changed:false` — провайдер прислал то же самое. Не загрузилась → `502` `{error, subscription}`, прежние узлы остаются. `wait` — секунды, 1..60: дольше → `504` `{"error":{"code":"still_loading","message"}}`, загрузка идёт дальше; без `wait` ответ приходит, когда она кончилась |
| DELETE | `/state/subscriptions?subscription=` | — | Удаляет подписку вместе с узлами; ссылки на них снимаются, как в `DELETE /state/folders` |
| PATCH | `/state/subscriptions/enabled?subscription=` | `{"enabled":bool}` | Подписка целиком |
| GET | `/state/chains`, `/state/groups` | — | Сохранённые цепочки `{"chains":[{tag, enabled, folder_id?, folder?, hops, interrupt_exist_connections, rewrite?, warnings?, used_by}]}` и авто-группы `{"groups":[{…, group_type, members, strategy, broken_members?, used_by}]}`; `?tag=&folder=` — одна, с её `record`. `broken_members` — члены, которых не будет в конфиге, с причиной `reason` |
| POST | `/state/chains` | `{"tag":"…", "hops":[…], "enabled"?, "interrupt_exist_connections"?, "rewrite"?}` | Добавляет цепочку в конец списка, см. [ниже](#chains-body). Ответ: `chain` |
| PATCH | `/state/chains?tag=&folder=` | любые из тех же полей | Меняет одну цепочку; `hops` и `rewrite` заменяются целиком. За новым `tag` идут ссылки: правила, другие цепочки, Направления, группы, DNS-серверы. Ответ: `chain` |
| POST | `/state/groups` | `{"tag":"…", "members":[…], "enabled"?, "strategy"?}` | Добавляет свою авто-группу в конец списка, см. [ниже](#auto-groups). Ответ: `group` |
| PATCH | `/state/groups?tag=` | любые из тех же полей | Меняет одну группу; `members` заменяется целиком, `strategy` сливается по полям. За новым `tag` идут ссылки: правила, цепочки, Направления, другие группы, DNS-серверы. Группа внутри папки или подписки → `422`. Ответ: `group` |
| DELETE | `/state/chains?tag=&folder=&target=`, `/state/groups?…` | — | Удаляет одну; правила, `route_final` и DNS-серверы, которые на неё вели, переходят на `target` |
| PATCH | `/state/chains/enabled?tag=&folder=`, `/state/groups/enabled?…` | `{"enabled":bool}` | Цепочка, авто-группа |
| GET | `/state/directions` | — | `{"directions":[{tag, enabled, type, source, preset?, main?, auto, include?, changed_fields?, warnings?, used_by, exit_count, exits_from, exits}], config_stale}`; `?tag=` — `{direction, body}`, тело после слияния с шаблоном и пресетами |
| POST | `/state/directions` | `{"tag"?, "enabled"?, "filters"?, "preferredDefault"?, "addOutbounds"?, "auto"?, "options"?, "type"?, "comment"?}` | Добавляет Направление в конец списка, см. [ниже](#direction-body); без `tag` — первый свободный `vpn-N`. Ответ: `direction`, `body` |
| PATCH | `/state/directions?tag=` | любые из тех же полей и `"reset":true` | Меняет присланные поля одного Направления. За новым `tag` идут ссылки: правила, цепочки, группы, DNS-серверы, другие Направления (`affected`); у Направления шаблона или пресета имя не меняется → `422`. Ответ: `direction`, `body` |
| DELETE | `/state/directions?tag=&target=` | — | Удаляет Направление вместе с его `-auto`; всё, что на него вело, переходит на `target` |
| PATCH | `/state/directions/enabled?tag=` | `{"enabled":bool}` | Направление |
| GET | `/state/vars` | — | Поля вкладок **Settings**, **Target** и **DNS**, см. [ниже](#settings-vars): `{"vars":[…], "warning"?}`; `?name=` — `{var}` |
| PATCH | `/state/vars` | `{"vars":{"tun_mtu":"1400","strict_route":null}}` | Меняет несколько полей сразу, всё или ничего; `null` — умолчание |
| GET | `/state/mixins` | — | Список в порядке применения; `?id=` — `{mixin}` |
| POST | `/state/mixins` | `{name?, enabled?, target, op, value}` | Добавляет в конец; 422 — синтаксис пути, `op` или `value` |
| PATCH | `/state/mixins?id=` | любые из тех же полей | Меняет один миксин |
| DELETE | `/state/mixins?id=` | — | Удаляет |
| POST | `/state/mixins/reorder` | `{"order":[id]}` — все id, каждый один раз | `{ok, order}` |
| GET | `/state/mixins/preview?id=` | — | Что миксин делает с конфигом: `{id, matches, issue, fragment}`; только этот компьютер |
| GET | `/state/dns/servers` | — | `{"servers":[{tag, index, kind, enabled, off_by?, required?, used_by:[{kind, name?}], turn_off_needs_target, record}]}`; `?tag=` — `{server}`. Сервер пресета — `<пресет>:<тег>` |
| GET | `/state/dns/servers/template` | — | `{"servers":[{tag, title, listed}]}` — DNS-серверы, которые предлагает шаблон; `listed:false` — удалён из списка |
| POST | `/state/dns/servers/template` | `{"tags":[…]}` или `{"all":true}`, `"copy"?` | Возвращает удалённые с умолчаниями шаблона; `copy:true` добавляет имеющийся своей копией, `<тег>_2`. Ответ: `servers` |
| PATCH | `/state/dns/servers?tag=&target=` | `{"enabled"?, "tag"?, "body"?, "vars"?}` | Меняет только присланные поля. `body` (kind `user`) и `vars` (kind `template`) сливаются по ключам, `null` убирает ключ. За новым `tag` (kind `user`) идут ссылки. Запись `record` из `GET` принимается обратно (`kind` и `ref` должны совпасть). Значение, которого переменная не принимает → `422`, `field: vars.<имя>`. В ответе `changed`, `server` |
| PATCH | `/state/dns/servers/enabled?tag=&target=` | `{"enabled":bool}` | DNS-сервер любого вида. Вместе с группой включаются её участники (`also_enabled`) |
| GET | `/state/dns/rule?key=` | — | `{"rule":{key, index, kind, name?, enabled, record}}` |
| PATCH | `/state/dns/rule?key=` | `{"enabled"?, "name"?, "body"?}` | Меняет одно DNS-правило; `body` сливается по ключам. В ответе — новый `key`. Запись `record` из `GET` принимается обратно. `changed:false` — файл не переписан |
| PATCH | `/state/dns/rules/enabled?key=\|index=` | `{"enabled":bool}` | DNS-правило, пресетное тоже |
| POST | `/state/dns/rules/move` | `{"rule":"<key>", "after":"<key>"\|null}` | Ставит правило сразу после другого; `null` — первым. Ответ: `order:[key]` |

После переименования и переноса `affected` называет, где переписаны ссылки, а `dangling` — ссылки по имени, оставшиеся на прежнем: `route_final`, Направления и `download_detour` сервер папки назвать не могут. Занятое имя, нет папки, узел подписки, круг → `422` с `field`; ничего не меняется.

<a id="one-rule"></a>**Тело одного правила** — поля его записи; меняются только присланные, `null` — умолчание:

- `body` (`inline`, `srs`) сливается по ключам, список внутри заменяется целиком. `outbound` встаёт вместо `action`, и наоборот. Правило из нескольких частей присылают всем списком; список делает таким и обычное правило.
- `dns` сливается по полям; свой сервер (`enabled`, `serverTag`) и `fixedIps` вытесняют друг друга. Версия IP — `resolve.strategy`.
- `vars` — поля правила-пресета по именам; у своего правила из нескольких частей — только `outbound`. `off_because` в `GET` — поле не действует, пока не включено другое; прислать его → `422`.
- `srs_mode`, `update_interval_hours`, `download_detour` — только у правила с наборами. Новые наборы этот вызов не скачивает.
- `kind`, `ref`, `id`, `num` принимаются только прежними: прочитанное правило можно прислать обратно.

Проверки — те же, что у окна правила: неизвестный выход или DNS-сервер, файла набора нет, условий нет, имя занято, у пресета нет такого поля → `422` с `field`. Выход, который пропал раньше, другим правкам не мешает.

```bash
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  "$API/state/rule?name=Work" -d '{"body":{"outbound":"direct-out"}}' | jq .rule
```

<a id="server-body"></a>**Содержимое сервера** — `body` или `raw` у `PATCH /state/servers`, без других настроек в том же запросе. Имя, место, detour, флаги и ссылки остаются; имя после `#` в ссылке не берётся. Это то, что делает окно сервера: поля формы, **Apply JSON**, **Origin** с кнопкой **Regen**, AmneziaWG и роль в Tailscale.

- Сначала чтение: `GET /state/servers?tag=&folder=` → `record.body` — содержимое, `record.origin.raw` — ссылка, `.conf` или JSON, из которых оно собрано, `editable.fields` — `[{path, type, values?, required?, min?, max?, when?}]`, `editable.note` — у узла подписки: правка живёт до её обновления.
- `{"body":{…}}` — поля, которые меняются: объект сливается, список (`peers`) заменяется целиком, `null` убирает поле. Другой `transport.type` начинает транспорт заново. Обфускация AmneziaWG снимается `null` у каждого её поля. `advertise_exit_node: true` у сервера Tailscale убирает его `exit_node`.
- `{"body":{…}, "replace_body":true}` — тело целиком как прислано; незнакомый приложению ключ остаётся и назван в `warnings`.
- `{"raw":"…"}` — новая ссылка, `.conf`, `.ovpn` или JSON; тело собирается из неё. Тот же `raw` ещё раз сбрасывает сделанные с тех пор правки.

После правки `body` ваш сервер больше не хранит ссылку или `.conf`, как и в окне. `warnings` — что приложение думает о новом теле; `removed` — другие поля, которые правила сняли вместе с этой правкой; `raw_extras_dropped` — части документа, которые к серверу не относятся, не сохранены. Негодное значение → `422` с причиной, ничего не меняется; другой тип сервера → `409`, если нет `"force":true`.

```bash
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  "$API/state/servers?tag=NL" -d '{"body":{"server":"new.example.com","tls":{"server_name":"www.example.com"}}}' | jq .server
```

#### Изменить источник, порядок, маршрут по умолчанию

Меняются только присланные поля, `null` возвращает умолчание; поле, которого команда не знает, → `400` с его именем. Происходит то же, что по **Save** в окне Конфигуратора: правила, цепочки, detour и DNS-серверы идут за переименованной группой или сервером, `affected` называет, где переписаны ссылки.

| Метод | Путь | Тело | Что делает |
|---|---|---|---|
| PATCH | `/state/subscriptions?subscription=` | `{"url"?, "name"?, "update_interval_hours"?, "tag_prefix"?, "tag_postfix"?, "replace"?, "detour"?, "identity"?, "relays_in_directions"?, "import_rules"?, "import_rules_enabled"?}` | Меняет подписку; узлы остаются, и при новом адресе тоже. `identity` — `{user_agent, hwid, send_hwid, hash_device_model}`, `replace` — `{mode, tag, auto}`: оба сливаются по ключам, `auto` тоже — его поля проверяются как `strategy` у `PATCH /state/groups` (`422`, `field: replace.auto.<имя>`). `import_rules` заменяет список; `warnings` называет правила, которые ничего не делают |
| PATCH | `/state/folders?folder=` | `{"name"?, "tag_prefix"?, "tag_postfix"?, "replace"?, "detour"?}` | Меняет папку. Тег группы занят → `422`, `field: replace.tag`; имя `<Направление>-auto` сохраняется со строкой в `warnings`, как в окне |
| PATCH | `/state/servers?tag=&folder=` | `{"allow_local"?, "allow_lan"?, "allow_gateway"?, "own_routes"?, "skip_tailscale_presets"?, "disable_taildrop_commands"?, "disable_taildrop_autosave"?, "taildrop_double_copy"?, "exit_node"?, "warp_profile"?, "server"?, "port"?, "vhttp"?, "handshake_detour_mode"?, "direct_via_detour"?}` | Настройки своего сервера, в обе стороны. Настройка, которой у сервера этого вида нет, → `422`. `warp_profile` — для WARP по WireGuard: `true`, `false` или `null` (как в теле сервера); `warnings` называет, почему он сохранён, но не подействует. `direct_via_detour` — Tailscale: прямые соединения между устройствами тоже идут через его detour; отказ рядом с портом прослушивания и когда свой сервер уже назван в теле, `warnings` называет, почему поле сохранено, но не подействует. `server` и `port` — адрес сервера Cloudflare WARP, один или оба: остальное в сервере не меняется, известные адреса — в `GET /warp/servers`. `detour` и `handshake_detour` шлются отдельно, и для них `folder` может быть подпиской |
| PATCH | `/state/servers/certificate?tag=&folder=` | одно из `{"trust_pem"}`, `{"pin"}`, `{"server_name"}`, `{"insecure":true}` | Исправляет сертификат сервера OpenConnect |
| GET | `/state/sources` | — | `{"sources":[{id, kind, name, enabled}]}` — вкладка Sources в её порядке |
| POST | `/state/sources/reorder`, `/state/folders/reorder?folder=`, `/state/directions/reorder` | `{"order":[…]}` | Порядок источников (id), членов папки (теги), Направлений (теги); каждый ровно один раз |
| POST | `/state/directions/restore?tag=` | — | Возвращает удалённые Направления шаблона: одно или, без `tag`, все. Ответ: `restored:[tag]`, `skipped:[{tag, reason}]` — те, чьё имя автовыбора занято; названное в `tag` → `422` |
| GET/PATCH | `/state/route` | `{"final":"<тег>"\|null}` | **Default direction**; `GET` отдаёт ещё `choices`. Тот, что уже действует, → `changed:false` |
| POST | `/state/rules/update-sets` | — | Качает наборы правил заново сейчас. Ответ: `total`, `added`, `updated`, `failed:[{url, error}]` |
| POST | `/state/dns/cache/clear` | — | Сбрасывает кэш DNS работающего ядра; `409` с причиной |

<a id="auto-groups"></a>**Тело авто-группы** — поля одни у `GET`, `POST` и `PATCH`:

- `members` — весь список; порядок значим в режиме `failover`. `{"type":"node","tag"}` — отдельный сервер, цепочка, другая группа или `direct-out`; с `folder_id` — сервер папки или подписки; `{"type":"direction","tag"}`; `{"type":"folder"|"subscription","folder_id","filter"?,"invert"?}` — все её серверы или те, чьё имя подходит под регулярное выражение; форма Направлений `/NL|DE/i` и `!/NL|DE/i` тоже принимается и сохраняется как `filter` и `invert`.
- `strategy` — `mode` (`failover`, `fastest`, `hold`, `balancer`), `url`, `interval`, `tolerance`, `idle_timeout`, `interrupt_exist_connections`; только у `balancer` — `pool`, `pool_tolerance`, `sticky_hash` (`[]` — выключено). `null` возвращает поле к значению новой группы в Конфигураторе: режим `failover`, проверка из общих настроек.

Цели нет или она выключена, член повторяется, список пуст, `tag` занят, группа привела бы обратно к себе → `422` с `field` и причиной; незнакомое поле → `400`.

```bash
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  "$API/state/groups" -d '{"tag":"Backup path","members":[{"type":"node","tag":"NL"},{"type":"node","tag":"DE"}]}' | jq .group
```

<a id="settings-vars"></a>**Поле настроек** в `/state/vars`:

- `name`, `title`, `section`, `type` (`bool`, `int`, `text`, `interface`, `secret`, `outbound`, `text_list`), `options` и `other_values_allowed`; `tab` — где поле стоит: `Settings`, `Target` (только у машины) или `DNS`.
- `value` — сохранённый выбор, `null` — его нет; `effective` — с чем собирается конфиг; `default` — умолчание этого компьютера или машины. Все значения — строки, список — одна строка, по пункту на строке.
- `visible: false` — у этого компьютера или машины такого поля нет; `enabled: false` — сейчас его не изменить, например пока выключен TUN. Причина — в `why`. С `?name=` — ещё `tooltip`, а у поля с Направлением или DNS-сервером — теги, из которых выбирают.

Ответ `PATCH`: `vars` — присланные поля, `also_changed` — другие поля, чьё значение сменилось вслед за ними, `now_enabled` и `now_disabled`, `warning` — выключены и TUN, и локальный прокси. Погасшее поле можно прислать вместе с тем, которое его включает. `null` у секрета придумывает новый случайный. Негодное значение, незнакомое имя, погасшее или отсутствующее поле → `422` с `field: "vars.<имя>"`, значение не строкой → `400`. Адреса и сроки судит ядро этого компьютера (см. [выше](#core-check)); у подключённой машины они не проверяются, как и в окне. На macOS `tun` не выключается, пока работает ядро этого компьютера.

`/state/log-level` и скаляры `/state/dns` — те же поля; ядро перезапускает только `PATCH /state/log-level`.

<a id="direction-body"></a>**Тело Направления** — поля одни у `POST`, `PATCH` и `body` в `GET /state/directions?tag=`:

- `filters` — какие серверы берёт. `{"tag":"/NL|DE/i"}` — имя подходит под регулярное выражение, `"!/NL|DE/i"` — все остальные, без косых черт — ровно это имя. Имя — как в конфиге, с префиксом подписки. Другие ключи: `label`, `host`, `scheme`, `comment`, `flow`. Объект сливается по ключам; `{"tag":null}` — все серверы.
- `preferredDefault` — сервер по умолчанию, в той же форме; только для `selector`.
- `addOutbounds` — что предлагается кроме серверов, весь список: `direct-out`, `block-out`, Направления, стоящие в списке выше, имя папки, показанной одним сервером.
- `auto` — автовыбор, парная группа `<tag>-auto`: `null` — выключен, `{}` — включён с обычными настройками. Поля — те же, что у `strategy` [авто-группы](#auto-groups), только режим новой — `fastest`; сливаются по одному.
- `options` — ключи группы как есть: `interrupt_exist_connections`, `default`; сливаются, `null` убирает ключ. `type` — `selector` или `urltest`. `comment`.
- `prefer_block` — только чтение: `true` — пока не выбрано другое, Направление начинает с `block-out`, а не с `direct-out`. Новое Направление получает его само; у шаблонных и созданных раньше такого поля нет.

`null` вместо поля возвращает его к шаблону или пресету, у своего Направления — к значению нового (`auto: null` выключает автовыбор). `reset: true` снимает все изменения Направления шаблона или пресета, как Reset в окне, а потом применяет остальные поля запроса. `changed_fields` в `direction` — что изменено поверх шаблона.

`warnings` в `direction` — какие настройки не действуют: сохранённое раньше выражение не читается либо `filters` или `preferredDefault` называют сервер папки или подписки, показанной одной группой. Такие серверы по одному не предлагаются: прислать их теперь → `422`.

Имя `<tag>-auto` принадлежит автовыбору Направления и пока он выключен: его не взять ни Направлению, ни группе, ни цепочке, ни серверу. Папке или подписке, показанной одной группой, — можно, с предупреждением. Пока такое имя что-то носит, включить автовыбор → `422`.

Негодное регулярное выражение, которое уже стоит, другим правкам Направления не мешает; новое → `422`.

Прочитанное можно прислать обратно как есть, и `body` с `required`, `ref` и `disabled` тоже. Значение, которое уже стоит, — не правка и заново не проверяется (`changed:false`); так же у папок, подписок и групп.

Занятый `tag`, негодное регулярное выражение, сервер или незнакомое имя в `addOutbounds`, Направление ниже по списку, круг → `422` с `field` и причиной; незнакомое поле → `400`. Основное и единственное включённое не выключаются → `409`.

```bash
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  "$API/state/directions?tag=proxy-out" -d '{"filters":{"tag":"!/RU/i"},"auto":{"mode":"hold"}}' | jq .body

<a id="chains-body"></a>**Тело цепочки** — поля одни у `GET`, `POST` и `PATCH`:

- `hops` — весь список, ближняя к этому компьютеру позиция первой, не меньше двух. `{"tag"}` — отдельный сервер, Направление, группа или `direct-out`; `{"folder_id","tag"}` — сервер папки или подписки. Другая цепочка бывает только первой позицией.
- `interrupt_exist_connections` — рвать живые соединения, когда переключают позицию.
- `rewrite` — опции серверов, изменённые внутри цепочки, со второй позиции: `{"vless":{"packet_encoding":null}}`; `null` вместо значения убирает опцию. `detour` изменить нельзя.

Меньше двух позиций, повтор, сама цепочка, цели нет или она выключена, цепочка не на первой позиции, занятый `tag`, круг, сервер или группа, которые уже заняты другой цепочкой → `422` с `field` и причиной: такая цепочка работать не будет, а ядро может отвергнуть весь конфиг. Незнакомое поле → `400`. Что сохранить не мешает, приходит в `warnings` ответа: например, у первой позиции свой detour, и путь длиннее показанного.

```bash
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  "$API/state/chains" -d '{"tag":"Two hops","hops":[{"tag":"NL"},{"tag":"DE"}]}' | jq .chain
```

<a id="состояние-сервера"></a>**Состояние сервера** — одни поля у `/state/servers`, узлов подписки, цепочек и авто-групп, и те же у машины:

- `enabled` — включён ли на деле: он сам и его папка или подписка. `off_by` — что выключено: `server`, `source` (папка или подписка), `both`. `off_reason` — почему его выключил не человек: слова ядра или разбора. `enabled` в `record` — только отметка самого сервера.
- `in_config` — есть ли он в последнем собранном `config.json`: `true`, `false`; `null` — собранного конфига нет. `config_tag` — его имя в конфиге, если оно не равно `tag`. `not_in_config_because` — почему включённый не вошёл; причина живёт в отчёте сборки, после перезапуска лаунчера её нет до новой сборки.
- `config_stale: true` — настройки изменены после этой сборки, и `in_config` говорит о прежних; `false` — конфиг собран из нынешних настроек; `null` — собранного конфига нет. После перезапуска лаунчера ответ тот же: сборка записывает, из чего она сделана. Обновление подписки, которое не принесло новых серверов, конфиг не старит. Устаревший конфиг собирается заново перед следующим запуском VPN.

**Выходы Направления** — `exit_count` и `exits_from` в `/state/directions` и `/assistant/overview`: `core` — сказало работающее ядро, `config` — последний собранный конфиг. `null` и пустой `exits_from` — неизвестно, `0` — выходов действительно нет. `exits` — имена, до 50 у каждого Направления, с `?tag=` до 1000. `/state/directions` машины берёт выходы только из конфига, собранного для неё здесь.

Любое изменение отвечает `{ok, changed, diff_summary?, config_rebuilt}` и записью после него. `changed:false` — так уже и было: файл не записан, конфиг не пересобран.

- **`used_by`** называет, что ведёт на эту вещь. Выключение сервера, цепочки, группы или Направления эти ссылки не снимает: правило с такой целью не попадает в конфиг, пока её не включат снова.
- **`target`** у цепочек, групп и Направлений — включённое Направление или `direct-out`; не задан — основное Направление. Иное → `422`.
- **Копии**: занятые `name` или `tag_prefix` → `409`, пустое `name` или не строка → `400`, `503` — окно лаунчера ещё не готово.
- **Занятый DNS-сервер** (`final`, резолвер по умолчанию, DNS-правило, DNS-опция правила, резолвер другого сервера, пресет; для `DELETE` ещё и группа) без `target` не выключается и не удаляется: `409` с `conflicts:[{kind, name?}]`. С `target` всё переходит на этот сервер, а `moved:{target, refs}` перечисляет, что перешло.
- **Ключ DNS-правила** считается от его содержимого без `enabled`: правки и перестановки других правил его не меняют. Годится и имя, пока его носит одно правило.
- **`409` без `conflicts`**: основное Направление и единственное включённое; для `DELETE` ещё Направление, обязательное в шаблоне или пришедшее с пресетом; DNS-сервер, обязательный в шаблоне.

**Ошибки:** `400` (битый JSON / неизвестный mode; у `DELETE` — нет или битый параметр query), `404` (цели `DELETE` или папки нет), `409` (файл состояния записан схемой более нового мажора — `schema_found`, `schema_supported`; либо селектор `DELETE /state/rules` совпал с несколькими правилами — `nums`; либо вещь сейчас нельзя выключить или удалить — с `conflicts`, если ею кто-то пользуется), `422` (semantic validation: `{error, field}` — unknown rule kind, unknown DNS server kind, body decode fail, неизвестный `body.outbound`, занятый тег DNS, `PATCH /state/dns` без обоих ключей), `500` (load/save), `405` (метод).

**Журнал мутаций.** Каждый `POST`/`PATCH`/`PUT`/`DELETE` оставляет одну строку в логе лаунчера (`singbox-launcher.log` в каталоге логов — `~/Library/Logs/singbox-launcher/` на macOS; `GET /debug/paths` показывает `log_dir`): `debugapi: <МЕТОД> <путь?query> → <статус> <первые 400 символов ответа>`. Тело запроса не пишется никогда (ссылки несут секреты); `GET` не журналируется.

---

## Настройки

`bin/settings.json` — launcher-level preferences (отдельный namespace от `state.json`). Изменения подхватываются на лету: subscription fetcher читает `LoadSubscriptionSettingsFunc` на каждом запросе, sing-box restart НЕ нужен.

| Метод | Путь | Что делает |
|---|---|---|
| GET | `/settings/user-agent` | `{user_agent, default, effective}` — `user_agent` raw stored (может быть пустой), `default` — что отдаст `BuildSubscriptionUserAgent()`, `effective` — что реально уйдёт в следующий fetch |
| PATCH | `/settings/user-agent` | `{"user_agent":"..."}` — записать кастомный UA. `{"user_agent":""}` = reset к default. Поле обязательно (пропуск = `400`) — иначе truncated request мог бы случайно стереть значение |
| GET | `/settings/core` | `{version, installed, available, default, preview, update_available, install:{running, version, progress, error}}` — ядро этого компьютера: `version` — выбранная линия (`1.14` или `1.15`), `installed` — точная версия (`null` — ядра нет), `available` — что лаунчер ставит для каждой линии |
| PATCH | `/settings/core` | `{"version":"1.14"\|"1.15"}` — скачивает это ядро и ставит вместо нынешнего; та же версия — обновление или переустановка. Ответ `202` сразу, итог — в `install`; сбой оставляет прежнее ядро. VPN до перезапуска работает на старом ядре; службу обновляет человек. `409` — скачивание уже идёт |
| GET | `/settings` | `{"settings":{…}}` — общие настройки, как они действуют сейчас, и `languages`; настройки, которой в этой системе нет, нет и в ответе |
| PATCH | `/settings` | Любые из `subscription_auto_update_disabled`, `default_subscription_reload`, `default_subscription_max_nodes`, `auto_ping_after_connect_disabled`, `subscription_send_hwid`, `hwid`, `subscription_device_model_hashed`, `ping_test_url`, `ping_test_all_concurrency`, `ping_test_timeout_ms`, `daemon_stop_vpn_on_exit`, `lang`, `hide_app_from_dock` (macOS), `elevate_on_start_for_tun`, `autostart`, `autostart_connect` (64-битная Windows). `ping_test_url` начинается с `http://` или `https://`. Одно не принято — не меняется ничего, `422` называет поле |
| POST | `/settings/translations/download` | Качает переводы; ответ: `downloaded`, `languages` |
| GET | `/settings/storage` | `{"storage":{portable, can_change, reason?, data, move_to?, leftover?, last_error?}}` — где лежат данные и можно ли сейчас сменить переносимый режим; `last_error` — почему не удалась смена, о которой попросили здесь |
| PATCH | `/settings/storage` | `{"portable":true\|false}` — переносимый режим, как **Portable** на вкладке Settings. Данные переезжают, и **лаунчер перезапускается**: `202` `{ok, changed, restarting:true, from, to}` приходит до этого, затем API какое-то время не отвечает. После `GET /settings/storage` покажет новый режим или `last_error`. Сейчас нельзя (macOS, VPN включён, папка программы только для чтения, права администратора) → `409` с причиной |
| POST | `/action/download-template` | Качает шаблон конфига; действует со следующей сборки |

```bash
# Прочитать текущий + default + effective
curl -s -H "Authorization: Bearer $TOKEN" "$API/settings/user-agent" | jq

# Установить UA как v2rayN (для провайдеров, которые режут наш default)
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/settings/user-agent" \
  -d '{"user_agent":"v2rayN/7.5.0"}'

# Сбросить на default
curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/settings/user-agent" \
  -d '{"user_agent":""}'
```

**Ошибки:** `400` (битый JSON / отсутствует `user_agent` поле), `500` (save settings.json), `405` (метод).

---

## Перенос настроек ([SPEC 127](../SPECS/127-F-C-ONE_NAMESPACE_V8/SPEC.md))

То же, что делают кнопки *Экспорт…* / *Импорт…* на вкладке «Итог» Конфигуратора: снять переносимый слепок настроек и применить его в другом месте. Телом ответа едет сам файл LX Backup — сохранив его на диск, вы получаете файл, который лаунчер и LxBox откроют без распаковки.

Экспорт пишет только **формат 1.0**: файл = состояние лаунчера, поэтому едут и правила узлов, и их DNS-секции, и папки. LxBox читает и пишет тот же формат начиная с 2.24.0, который выходит вместе с лаунчером 1.6.0. **Импорт читает и 1.0, и прежние файлы 0.x** (0.12 и раньше) — формат вызывающему называть не нужно.

| Метод | Путь | Назначение |
|---|---|---|
| GET | `/backup/formats` | `{"reads":[1,2],"writes":["1.0"],"default":"1.0"}` — `reads` это маркеры `lx_backup`, которые понимает импорт, `writes` — имена форматов, которые принимает `?format=` |
| GET | `/backup/export` | Файл бэкапа (формат 1.0) телом ответа. Направления едут телом после слияния — шаблон или пресет плюс патчи, как в `/state/outbounds/resolved`. `?format=` можно не указывать или указать `1.0`; `?format=0.12` отвечает `400` (`format 0.12 is no longer written; import still reads it`). `?envelope=1` заворачивает файл в `{format, file_name, file, warnings}` |
| POST | `/backup/import` | Тело — файл бэкапа формата 1.0 или 0.x. Слияние в состояние, `Save`, затем пересборка `config.json`. Работающее ядро не перезапускается и остаётся на прежнем конфиге: вызовите `/action/reconnect`. Ответ: `{ok, format, warnings, applied, config_rebuilt}`; `applied` считает взятое по видам, `vars` — записанные настройки, в том числе Default direction |

Потери экспорта не молчаливы: без конверта коды едут заголовком `X-Backup-Warnings` JSON-массивом, с `?envelope=1` — полем `warnings`. У простого ответа есть и `Content-Disposition` с тем же предлагаемым именем файла, что показывает UI.

`POST /backup/import` **сливает**, а не замещает (BACKUP.md §9): подписки сходятся по URL, серверы — по телу, папки — по имени, цепочки и Направления — по тегу. Правила маршрута единственное исключение — **когда в файле есть ключ `rules`** (пусть и `[]`), правила файла замещают правила этой машины целиком, а снятые считаются в предупреждении `backup_rules_replaced`. Файл **без** ключа `rules` правила не трогает (контракт 1.1.116). Поэтому частичный файл — один узел, одна новая папка — импортируется безопасно; до 1.1.116 он стирал все правила маршрутизации и отвечал `applied.rules: 0` без предупреждения. **Подписка или папка, которая уже есть, берёт все настройки из своей записи в файле**: префикс и постфикс тегов, период обновления, группа (`replace`), detour, User-Agent и HWID, которых в записи нет, стираются (узлы остаются). Не пишите такую запись руками: возьмите её из `GET /backup/export`, поменяйте нужное и отправьте целиком. Для одной настройки есть `PATCH /state/subscriptions` и `PATCH /state/folders`: остальное они не трогают. Чтобы добавить один узел, файл бэкапа не нужен вовсе: см. `POST /state/servers` в разделе **Запись состояния**. В ответе — что именно применилось:

```json
{"ok":true,"format":"1.0","warnings":[{"code":"backup_unknown_outbound","detail":"Work → vpn-de"}],
 "applied":{"rules":7,"rules_replaced":true,"replaced_rules":5,"sources":4,"directions":1,"added_subscriptions":1,"updated_subscriptions":0,
            "added_servers":2,"skipped_servers":0,"added_folders":1,"updated_folders":0,
            "added_chains":1},
 "config_rebuilt":true}
```

```bash
# Снять слепок этой машины
curl -s -H "Authorization: Bearer $TOKEN" "$API/backup/export" -o lx-backup.json

# Коды того, что формат увезти не смог
curl -sD- -o /dev/null -H "Authorization: Bearer $TOKEN" "$API/backup/export" | grep -i x-backup-warnings

# Применить на другой машине
curl -s -X POST -H "Authorization: Bearer $TOKEN" --data-binary @lx-backup.json "$API/backup/import" | jq
```

У машин, сопряжённых через `/remote/*`, есть зеркала экспорта и импорта: `GET /remote/machines/{id}/backup/export` (то же правило `?format=` — только 1.0) и `POST /remote/machines/{id}/backup/import` работают с профилем визарда этой машины. Удалённый импорт отвечает `config_rebuilt:false` — `config.json` машины не трогается; его собирает `POST /remote/machines/{id}/config/rebuild` (с `?deploy=1` — и деплоит тем же вызовом).

На **свежей установке** (файла `state.json` ещё нет) импорт всё равно работает: файл описывает настройку целиком, поэтому он сливается в чистое состояние и сохраняется. Экспорт в той же ситуации отвечает `404` — снимать нечего, и пустой файл был бы враньём о содержимом машины.

**Ошибки:** `400` (`?format=` не `1.0`, пустое тело, не файл LX Backup, `lx_backup` новее, чем эта сборка читает), `409` (файл состояния написан другим мажором схемы — гейт [SPEC 118](../SPECS/118-F-C-STATE_V7/SPEC.md), тот же, что у `PATCH /state/*`), `422` (файл разобран, но слить не удалось), `404` (только экспорт: нет `state.json`), `500` (только экспорт: не прочитан шаблон — без него у Направления, ссылающегося на шаблон, нет тела для файла), `405` (метод).

---

## Действия

Все `POST`-only (`GET` → 405). Synchronous (блокируют до завершения). Success = `{"ok":true}`.

Команда, у которой есть только параметры запроса (здесь — `wait`, ещё `deploy`, `force_refresh`, параметры `DELETE /state/*`), берёт их из адреса или из JSON-тела: `?wait=30` и `{"wait":30}` — одно и то же. Значение в адресе важнее; неизвестное поле или неверное значение — `400`, команда не выполняется.

| Метод | Путь | Что делает |
|---|---|---|
| POST | `/action/update-subs` | `ConfigService.UpdateConfigFromSubscriptions` — заново загружает все подписки; ждёт конца загрузки и сборки. `{"ok":true,"refreshed":N,"failed":[{"id","name","error"}]}`: в `failed` — подписки, которые не обновились и остались с прежними узлами, `[]` — таких нет; `ok` — `true`, если обновилась хоть одна. `500 {"error","refreshed","failed"}` с причиной, если не обновилась ни одна или после обновления не собрался конфиг (подписки при этом обновлены) |
| POST | `/action/start?wait=` | Запускает sing-box. `already_running` — ядро работало и до вызова: ничего не запущено, изменённый конфиг не применён; `already_connecting` — вызов присоединился к идущему запуску. `wait=1..60` (секунды), оба режима: `connected`, `waited_ms`, когда VPN поднялся; `504 {"error":{"code":"not_connected","message"},"state","reason","waited_ms"}` — не поднялся. Без `wait` классический режим ждёт до 60 с, `500 {"error":"…"}` — ядро не работает, с причиной, либо запуск ещё идёт; режим службы отвечает сразу |
| POST | `/action/reconnect?wait=` | Перезапускает sing-box на сохранённых настройках; остановленный — запускает. `wait` — как у `/action/start`, но считается новый подъём ядра, а не прежний. Без `wait` отвечает сразу |
| POST | `/action/stop?wait=` | Останавливает sing-box; запуск, который ещё готовится, отменяет. Ждёт остановки до 10 с, `wait=1..60` меняет срок: `{"ok":true,"already_stopped","waited_ms"}`. `504 {"error":{"code":"not_stopped","message"},"state","reason","waited_ms"}` — ядро ещё работает либо открыто окно пароля |
| POST | `/action/ping-all` | Запускает ping всех прокси. **Caveat:** silent no-op если UIService не инициализирован (headless edge-case) |
| POST | `/action/rebuild-config` | Пересобирает `config.json`, если состояние менялось после прошлой сборки или файла нет. `{"ok":true}` — собран либо пересобирать нечего; `500 {"error":"…","config_rebuilt":false}` — сборка не удалась, Default direction использовать нельзя либо ядро отвергло новый конфиг; прежний `config.json`, если он был, остаётся на диске |
| GET | `/config/built` | Собранный `config.json` этого компьютера как есть; работающее ядро остаётся на том, с которым запущено. `404` — ещё ничего не собрано. У машины — `/remote/machines/{id}/config/built` |

```bash
# Обновить подписки и пересобрать config
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/action/update-subs"
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/action/rebuild-config"

# Рестарт sing-box
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/action/stop"
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/action/start"
```

---

## WARP `/warp`

Окно **Get WARP** без окна. Работу делает этот компьютер, для `/remote/machines/{id}/warp…` тоже: регистрация, проверка и VPN, который должен быть выключен, — его, в профиль машины уходят только серверы.

| Метод | Путь | Что делает |
|---|---|---|
| POST | `/warp/quick?wait=` | Вкладка **Auto**: регистрирует WireGuard и MASQUE (сохранённые регистрации берёт снова), проверяет до 15 адресов каждого временным ядром, оставляет первый ответивший и кладёт серверы в новую папку `WARP` с автовыбором. Затем добавляет до трёх серверов с другой страной выхода, через публичные шлюзы NAT64. `{"retry":"awg"\|"masque"}` повторяет один из них в папку прошлого прогона. Ждёт до 180 с (`wait=0..180`), дальше `202` с `running:true`; прогон продолжается |
| GET | `/warp/quick` | Ход или итог последнего прогона |
| POST | `/warp/quick/stop` | Останавливает прогон: серверов не добавляет, уже сделанные регистрации остаются |
| POST | `/warp` | Вкладка **Manual**: один сервер со своими параметрами, без проверки; `201` |
| GET | `/warp/servers?tag=&folder=` | Списки **Server** и **Port** окна сервера WARP: `wireguard` и `masque`, каждый — `{direct[], blocks[], nat64_list[], ports, fallback_ports?, nat64_ports}`, и `network_ipv6` (у машины `null`). С `tag` — списки этого сервера, его `server`, `port`, `nat64` (шлюз или `null`) и `detour_hint:{kind, text, warning, use_as_detour?}`; у сервера MASQUE по `tag` ещё `vhttp` и `handshake_detour_mode` (`auto`, `h3`, `h2`). `blocks:[{block}]` — блок шлётся как `server`, пишется случайный адрес из него; `zero_trust` — сеть клиента Zero Trust, не для WARP, который регистрируется здесь, у MASQUE и в `direct` и без `handshake_detour`: не проверяли; по `tag` ещё `ipv6_warning` — адресу нужен IPv6, в сети его нет и detour не выбран. MASQUE: `http` и `handshake_detour` в `direct` и `blocks` — что работает на адресе, `handshake_detour_udp_only` — Handshake detour работает там только через jump-сервер, который пропускает UDP, `needs_ipv6` — адрес или блок IPv6, `reliable_ports` — самый надёжный первым, остальные порты по HTTP/3 открываются не в каждой сети; `site_names` — имена, которые предлагаются для SNI (MASQUE, `body.tls.server_name`) и домена маскировки (WireGuard, `body.id` вместе с `body.ip`); по `tag` — только то, что подходит к `vhttp` сервера |
| GET | `/warp/last-attempt` | Последняя регистрация в Cloudflare по хостам; только этот компьютер |

- `outcome` быстрого старта: `ready`, `partly_ready`, `no_working_server`, `check_not_started` (пробное ядро не запустилось, причина в `hint`; сеть ни при чём), `could_not_register`, `vpn_running`, `failed`, `stopped`. В `transports[].tested` — что пробовалось, `kept` и `kept_tag` — что добавлено. Сам прогон не ошибка, поэтому код `200`; только `vpn_running` — `409`: сначала выключите VPN, ничего не изменилось.
- `nat64[]` быстрого старта: `{name, added, tag?, in_auto?, gateway?, loc?, colo?, delay_ms?, reason?, message?, tried?}`. У `wireguardNat64` и `masqueNat64` через шлюз идёт весь трафик: автовыбор их не берёт, а папка становится списком для ручного выбора, где первой стоит группа `WARP auto`. `masqueHandshake` через шлюз только открывается, дальше идёт напрямую и держит страну; ему нужно ядро 1.15. Не заработавший сервер не добавляется, причина — в `reason`; без всех трёх прогон всё равно `ready`.
- Без рабочего сервера ничего не добавляется. Новая регистрация сохраняется всё равно, чтобы следующая попытка не ходила за ней в Cloudflare; `changed` тогда `true`.
- Поля `POST /warp`, все необязательные: `transport` (`wireguard` по умолчанию, `masque`), `folder`, `forceNew`, `endpoint` (адрес или `адрес:порт`; без порта — 2408, у MASQUE 443; шлюз NAT64 из `GET /warp/servers` тоже годится, у MASQUE ещё и блок); WireGuard — `licenseKey`, `obfuscate` (`true`), `preset`, `quicParams:{ip, sni, ib, jc, jmin, jmax}`; MASQUE — `vhttp`, `sni`, `idle_timeout` (`5m`; `0s` — никогда), `keep_alive_period` (`30s`; `-1s` — выключить; не с `h2`). У ядра 1.15 срок сна один на все серверы MASQUE: наибольший из их сроков, а если один из них не засыпает — его нет; выключить keep-alive оно не умеет. Не присланное — то, с чем открывается окно. Поле другого транспорта → `422`.
- `licenseKey` при сохранённой регистрации без этой лицензии делает новую регистрацию. Не принял Cloudflare ключ — сервер добавляется с бесплатным WARP, об этом говорит `warning`.
- Пока WARP настраивается, вызовом или в окне, другой вызов → `409` с `running:true`. `502` — Cloudflare не зарегистрировал; где сорвалось, видно в `registration.attempts`.

```bash
# WARP одним вызовом и что получилось
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/warp/quick" | jq '{outcome, folder, transports: [.transports[] | {name, kept_tag, tested}]}'

# Один сервер MASQUE по HTTP/2 в папку
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/warp" -d '{"transport":"masque","vhttp":"h2","folder":"Work"}' | jq .server
```

---

## Снимки настроек `/snapshots`

Настройки этого компьютера под именем и возврат к ним без перезапуска лаунчера.

| Метод | Путь | Что делает |
|---|---|---|
| GET | `/snapshots` | `{"snapshots":[{"name","saved_at","expires_at","vpn_up","size_bytes"}]}`, новые первыми |
| POST | `/snapshots` | `{"name"}` — снять снимок, `201` со списком. Имя — до 50 знаков `A-Z a-z 0-9 - _`; занятое → `409` |
| POST | `/snapshots/{name}/restore` | Вернуть настройки: `{"ok","restored","vpn_up","vpn_error"?}`. `vpn_up` — был ли VPN включён в снимке; `vpn_error` — настройки вернулись, что-то другое нет, с причиной. Снимок остаётся |
| DELETE | `/snapshots/{name}` | Удалить снимок, в ответ — список |

- В снимке: `state.json` байт в байт, User-Agent подписок, выбранные в группах узлы, включён ли VPN. `config.json` и
  файлы наборов правил не хранятся: возврат пересобирает конфиг так же, как правка.
- Всё, что изменили после снимка, теряется. Не возвращаются изменения на удалённых машинах и очищенные записи трафика.
- Режим службы: возврат приводит VPN к прежнему состоянию, до 60 с, с одним перезапуском, если ядро работает на другом
  конфиге. Классический режим: VPN не трогается, потому что система может спросить пароль; что сделать — в `vpn_error`.
- Файлы — `bin/snapshots/<имя>.json` в каталоге данных, с ключами, как и `state.json`. Через сутки после снятия снимок
  удаляет сам лаунчер: по таймеру, а если был закрыт — при следующем запуске.
- `ai_step` и `ai_start` ведёт AI-чат: их видно и можно вернуть, создать и удалить нельзя (`409`).

<a id="saved-states"></a>
## Сохранённые состояния, New и Clone from `/state/saved`

**Save State**, **Load State**, **New** и **Clone from** Конфигуратора. Каждый вызов есть и у машины, под
`/remote/machines/{id}/state/…`; сохранённые состояния у машины свои.

| Метод | Путь | Тело | Что делает |
|---|---|---|---|
| GET | `/state/saved` | — | `{"saved":[{name, comment?, created_at, updated_at}], "current":{comment?, created_at, updated_at}\|null}`, новые первыми |
| POST | `/state/saved` | `{"name":"…", "comment"?, "overwrite"?}` | Сохраняет текущие настройки под именем, `201` со списком. Занятое имя без `overwrite:true` → `409` |
| DELETE | `/state/saved?name=` | — | Удаляет сохранённое состояние, в ответ — список |
| POST | `/state/saved/load` | `{"name":"…", "save_current_as"?}` | Заменяет **все** настройки сохранённым состоянием. Ответ: `loaded`, `saved_as?` |
| POST | `/state/new` | необязательное `{"save_current_as":"…"}` | Заменяет **все** настройки начальными из шаблона: без серверов, подписок и регистраций WARP. Ответ: `saved_as?` |
| POST | `/state/copy-from` | `{"from":"local"\|"<id машины>", "save_current_as"?}` | Заменяет **все** настройки копией настроек этого компьютера или машины. Привязанное к железу остаётся своим: исходящий интерфейс, режим шлюза и его LAN-интерфейсы, адрес и секрет Clash API. Ответ: `copied:{subscriptions, servers, chains, directions, rules, vars}`, `not_copied:[…]`, `saved_as` |

- `save_current_as` сначала сохраняет прежние настройки; занятое имя → `409`, ничего не меняется. Без него загрузка
  состояния и **New** их теряют. Копирование сохраняет их всегда, само — под именем `before-clone-<дата>`.
- Сохранённое состояние и [снимок](#снимки-настроек-snapshots) — разные вещи. Состояние лежит, пока его не удалят, есть и
  у машины и хранит только настройки Конфигуратора. Снимок живёт сутки, бывает только у этого компьютера и возвращает
  ещё VPN, выбранные узлы и User-Agent.
- Открытый Конфигуратор того же компьютера или машины предложит перечитать настройки.

---

## Журналы, выходы и проверки

| Метод | Путь | Что делает |
|---|---|---|
| GET | `/logs?source=&level=&tail=&q=` | Записи журналов, **новые первыми**: `[{ts, level, source, message}]`. `source` — `launcher` (или `app`), `core`, `api` (вызовы Clash API); без него — журнал лаунчера, затем журнал ядра, каждый до `tail`. `level` — нужные уровни через запятую: `error`, `warning`, `info`, `debug`, `trace`. `tail` — по умолчанию 200, не больше 1500 (принимается и `limit`). `q` — текст в сообщении, без учёта регистра. `ts` — UTC; у ядра-службы пусто: она пишет в `message` секунды от своего старта. Строки без своего начала (стек) остаются в сообщении записи над ними |
| POST | `/proxies/switch` | `{"group","name"}` — выбрать участника группы-селектора в работающем ядре этого компьютера, как кнопкой **▶** у сервера на вкладке Local. Ответ `{ok, group, name, previous, changed}`. `409` — ядро не запущено, `404` — такого участника в группе нет, `502` — ядро отказало или не отвечает |
| POST | `/assistant/check-url` | `{"url", "outbound"?}` — открывается ли адрес; `outbound` — Направление, группа или узел. Способ проверки зависит от режима ядра, его называет поле `method`, см. ниже |
| POST | `/assistant/check-exit` | `{"outbound"}` — какой адрес и страну видят сайты за этим выходом: ядро открывает через него `https://1.1.1.1/cdn-cgi/trace`. Ответ `200` с `{outcome, country, ip, exit, error}`. Только при ядре-службе, иначе `501` |
| GET | `/assistant/overview` | Сводка одним вызовом: `launcher`, `core`, `engine` (`classic` или `daemon`), `vpn_status`, `selected_group`, `active_proxy`, `default_route`, `directions[]` (`tag`, `name`, `enabled`, `exit_count`, `exits_from`, `current_exit`), `counts` (`subscriptions`, `folders`, `servers`, `servers_enabled`, `chains`, `nodes`, `nodes_enabled`, `rules`, `rules_enabled`, `dns_servers`, `dns_rules`), `config_stale`, `build_checked` и `build_errors[]` последней сборки с запуска лаунчера, `subs_last_updated_unix` |

`POST /assistant/check-url` в двух режимах (`engine` в `/assistant/overview`):

| | Служба (`daemon`) | Обычный (`classic`) |
|---|---|---|
| `method` | `connection_test` — проверка инструмента **Проверка адреса** окна «Диагностика» | `clash_delay` — замер задержки Clash API с этим адресом |
| Без `outbound` | по правилам маршрутизации, как обычный трафик | через `route.final` из `config.json`; правила не применяются |
| Ответ | `outcome` (`ok`, `failed`, `timeout`, `busy`), `failed_stage` (`dns`, `route`, `tunnel`, `connect`, `tls`, `http`), `error`, `http_status`, `elapsed_ms`, `route:{direction, exit, direct, blocked}`, `findings`, `advice` | `outcome` (`ok`, `failed`, `timeout`), `error`, `elapsed_ms`, `route:{direction, exit}`, `rules_applied:false`, `exit_works`, `advice` |
| Что значит `ok` | сервер ответил с кодом `http_status` | сервер ответил по HTTPS; код неизвестен |
| Адреса | http и https | только https; http → `501`: ядро измерило бы вместо него свой проверочный адрес |

При выключенном ядре оба режима отвечают `outcome: vpn_off` без `method`. В обычном режиме неизвестный `outbound` → `404`. Ядро записывает измеренную задержку узлу как его собственную, а неудачный замер её стирает, поэтому группа с автовыбором может на мгновение сменить узел; сразу после проверки лаунчер пингует узел по обычному адресу и возвращает ему задержку. Итог этого пинга и есть `exit_works`: `false` — через выход не отвечает ни тот, ни другой адрес.

У `POST /assistant/check-exit` замены в обычном режиме нет: Clash API сообщает время ответа, а не его текст, а страна — в тексте.

```bash
# Что недавно пошло не так
curl -s -H "Authorization: Bearer $TOKEN" "$API/logs?level=error,warning&tail=20" | jq

# Открывается ли сайт и через какой выход
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/assistant/check-url" -d '{"url":"https://youtube.com"}' | jq '{outcome, route, advice}'

# Переключить выход и узнать его страну
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/proxies/switch" -d '{"group":"proxy-out","name":"JP-01"}'
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/assistant/check-exit" -d '{"outbound":"proxy-out"}' | jq .country
```

---

## Диагностика `/diagnostics/*`

Инструменты сети и ключей с экрана «Диагностика». Все только читают: ни настройки, ни выбранный сервер не меняются. Проваленная проверка — тоже `200`: причина в `outcome` (`ok`, `failed`, `timeout`, `busy`, `vpn_off`, `unsupported`, `not_asked`) и `error`. `null` — «неизвестно». `400` — неверный запрос, `404` — нет такого Направления или сервера. Имена полей те же, что в L×Box.

| Метод | Путь | Что делает |
|---|---|---|
| GET | `/diagnostics/time?server=` | Верны ли часы этого компьютера: `device_time`, `exact_time`, `offset_ms` (меньше нуля — часы отстают), `precision_ms`, `source` (`ntp` или `https`), `server`, `zone`, `zone_offset_s`, `limit_ms`, `within_limit`, `advice`. При разнице больше 30 секунд часть серверов не подключится. Часы не переводятся |
| POST | `/diagnostics/keys` | `{"kind":"wireguard"}` → `private_key`, `public_key`; с `private_key` в теле — только его `public_key`; `{"kind":"uuid"}` → `uuid`. Ничего не сохраняется, ответ в журнал не пишется |
| POST | `/diagnostics/rule-sets` | `{"target"}` — домен или IP. `matches[]`: `rule_set`, `updated_at`, `matched_by` (`domain` или `ip`), `ip`, `conditional`, `rules[]` (`name`, `enabled`, `action`, `direction`). `not_checked[]` с `reason` (`not_downloaded`, `unreadable`), `checked`, `dns_error` |
| POST | `/diagnostics/dns` | `{"name", "types"?, "server"?, "system"?}` — записи от системы, от ядра и от выбранного сервера рядом: `answers[]` (`source`, `server`, `outcome`, `elapsed_ms`, `intercepted`, `records[]`, `empty[]`, `failed[]`), `verdict`, `signs[]` |
| POST | `/diagnostics/whois` | `{"target"}` — владелец домена (`registered`, `owner`, `registrar`, `created`, `updated`, `expires`, `name_servers`, `status`) или IP (`owner`, `network`, `range`, `country`) |
| POST | `/diagnostics/route` | `{"url", "app"?, "source_ip"?, "udp"?}` — куда пойдёт адрес, сам сайт не открывается: `dns`, `rule` (`index`, `text`, `action`, `final`), `rule_set`, `rule_sets`, `route` (`direction`, `exit`, `direct`, `blocked`), `path[]`, `findings[]` |
| POST | `/diagnostics/exits` | `{"url", "direction"?, "exits"?, "limit"?, "wait"?, "direct"?}` — через какие серверы сайт открывается: `direct`, `results[]` (`exit`, `outcome`, `failed_stage`, `error`, `http_status`, `elapsed_ms`), `summary`, `not_checked[]`, `complete`. `limit` 1–100, без него 20; `wait` 1–60 секунд, без него 25 |

- **Набор правил.** Ответ берётся из скачанных файлов: он говорит, что адрес есть в наборе, а не что правило сработает. `conditional: true` — набор требует ещё порт, протокол, сеть или программу. Домен ищется по имени; его адреса запрашиваются, только если есть набор с сетями, в котором имени нет. При включённом VPN мимо него они не запрашиваются: отвечает ядро, а с классическим движком никто, об этом говорит `dns_error`.
- **DNS.** `different` для больших сайтов обычно и ничего не доказывает. Для `suspicious` нужен признак: частный или заглушечный адрес там, где другие дают публичный, либо чужой сертификат по этому адресу. `server` — `https://…`, `tls://имя`, `IP` или `IP:порт`; без него `https://1.1.1.1/dns-query`, потому что при TUN обычные запросы на порт 53 перехватывает ядро. У таких ответов `intercepted: true`. При включённом VPN DNS-сервер системы спрашивается, только если и этот запрос идёт через VPN; если он идёт мимо (нет TUN, или на macOS DNS-сервер стоит в локальной сети), у ответа `system` стоит `not_asked`. `"system": true` спрашивает его всё равно: имя видит провайдер.
- **Куда пойдёт.** Правило, исход которого ядро не вычислило, стоит в `findings`: `rule_not_evaluated: <причина>: <правило>`. `rule.index` — место в конфиге ядра, не в списке правил. `rule_set` — набор, по которому сработало правило; `rule_sets` — все наборы, где есть адрес, `null` у ядра, которое их не называет. Открывается ли сайт вообще, говорит `/assistant/check-url`.
- **Серверы.** Ядро открывает сайт через три сервера сразу: сначала выбранный, дальше по известной задержке. Вышел срок `wait` — `complete: false` и то, что успело. В `summary` — `opened`, `refused` и `failed`: `refused` — сайт ответил 403, 407, 429, 451 или 5xx, у такого результата по-прежнему `outcome: ok`; любой другой ответ (200, 301, 401, 404) — `opened`. При включённом VPN прямой путь не проверяется, `direct.outcome` — `not_asked`; `"direct": true` открывает сайт и мимо VPN: имя видит провайдер.

Что остаётся без ядра-службы:

| | VPN выключен | Классический движок |
|---|---|---|
| `dns` | нет ответа ядра | нет ответа ядра |
| `route` | только адреса от системы, `vpn_off` | то же, `unsupported` |
| `exits` | только `direct`, `vpn_off` | только https; нет `failed_stage` и `http_status`; группа Auto может ненадолго сменить сервер сама |

Кто получает адрес, о котором вы спрашиваете:

| Вызов | Кого спрашивают |
|---|---|
| `time` | Cloudflare, Google и `pool.ntp.org` по NTP; не ответил никто — сайты Cloudflare, Google и Яндекса. Адреса в запросе нет |
| `dns` | DNS-сервер системы (при включённом VPN — см. `system`), DNS-сервер ядра, выбранный сервер |
| `whois` | реестр зоны или сети, он назван в `server`; список реестров даёт IANA |
| `rule-sets`, `route` | DNS, как у любой программы |
| `exits` | сам сайт, с адреса каждого сервера; напрямую — при выключенном VPN или с `"direct": true` |

```bash
# Верны ли часы
curl -s -H "Authorization: Bearer $TOKEN" "$API/diagnostics/time" | jq '{offset_ms, within_limit, advice}'

# Куда пойдёт сайт и через какие серверы открывается
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/diagnostics/route" -d '{"url":"youtube.com"}' | jq '{rule, path}'
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/diagnostics/exits" -d '{"url":"chatgpt.com","limit":10}' | jq '.summary, .results[0]'
```

---

## Traffic Profiler ([SPEC 059](../SPECS/059-F-C-TRAFFIC_PROFILER/SPEC.md))

Контроль за live DNS/TCP/UDP capture session'ом и просмотр rolling buffer'а (последние 60 секунд; параметр `last` клампится до 10 минут). Та же подсистема, что окно **Traffic Profiler** в Diagnostics.

| Метод | Путь | Назначение |
|---|---|---|
| GET | `/traffic/status` | Состояние активной сессии (recording, target, events_dropped, etc.) |
| GET | `/traffic/live?last=60s` | Snapshot rolling buffer'а. `last` — Go duration (≤ 10 минут, > 0). Возвращает `{events, cutoff_ts}` |
| POST | `/traffic/start` | Body `{"target":"<process_path>","verbose":<bool>}`. Пустой target = system-wide. `verbose` только помечает запись; подробный журнал включает `POST /traffic/verbose`, его зовут заранее. **409** если сессия уже активна |
| POST | `/traffic/stop` | Финализирует активную сессию. **404** если нет активной |
| POST | `/traffic/clear` | Стирает все завершённые сессии. Возвращает `{"cleared":N}` |
| GET | `/traffic/sessions` | Список всех сессий (completed + active с `active:true`) |
| GET | `/traffic/sessions/{id}` | Полный dump событий сессии |
| DELETE | `/traffic/sessions/{id}` | Удалить одну. **409** если сессия активна |
| GET | `/traffic/processes` | Список distinct-процессов в rolling buffer'е (для UI dropdown'а) |
| GET | `/traffic/verbose` | Текущий sing-box `log_level` |
| POST | `/traffic/verbose` | Body `{"enabled":<bool>}`. Toggle `log_level=debug/warn`. **202 Accepted** (требует sing-box reload); response: `{"ok":true,"level":"debug","warning":"active connections reset"}` |

```bash
# Записать всё что происходит в Firefox 10 секунд
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/traffic/start" -d '{"target":"/Applications/Firefox.app/Contents/MacOS/firefox","verbose":true}'
sleep 10
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/traffic/stop" | jq .session.id
# → "01J…"

# Получить полный лог сессии
curl -s -H "Authorization: Bearer $TOKEN" "$API/traffic/sessions/01J…" > firefox_session.json

# Live snapshot последних 30 секунд (без записи)
curl -s -H "Authorization: Bearer $TOKEN" "$API/traffic/live?last=30s" | jq '.events | length'
```

---

## Снапшот

| Метод | Путь | Назначение |
|---|---|---|
| GET | `/debug/snapshot` | `core.snapshot.Build()` — template + state + cache + config.json в одном JSON-е. Идеально для bug-report'а |
| GET | `/debug/paths` | Раскладка данных ([SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md)): `mode`, `env_source`, `app_dir`, `data_dir`, `log_dir`, ядро в работе (`core_path`, `core_source`, `core_version`, `shadowed_core`), шаблон (`template_path`, `template_source`), `wintun_path`/`wintun_found` (Windows) и `text` — тот же блок, что Settings → Storage → Copy paths и `singbox-launcher -paths` |
| POST | `/debug/notify` | Тестовое системное уведомление тем же путём, каким лаунчер шлёт свои. Тело `{"title"?, "body"?}`; пустые поля заменяются на `singbox-launcher` и `Test notification from the debug API`. Ответ: `{"ok":true,"via":"system"\|"fyne","title":"…","body":"…"}` — `system` на macOS (собственный путь уведомлений лаунчера, при отказе — через `osascript`), `fyne` на остальных платформах (уведомление Fyne). Нужен, чтобы проверить, доходят ли уведомления до центра уведомлений (на macOS приложению нужно разрешение) |
| GET | `/debug/goroutines` | `runtime.Stack(all)` — дамп стеков всех горутин как `text/plain`, тот же текст, что Go печатает по SIGQUIT, но без остановки процесса. Заголовок `X-Goroutines` — их число. При зависшем UI: `goroutine 1` — главный цикл Fyne/GLFW |
| GET | `/debug/ui` | Окна Fyne: размер канваса, тип контента, виджет в фокусе и **стек overlay-ев** каждого окна (тип, позиция, размер, дети). Capability `ui`. Fyne отдаёт любой клик только верхнему overlay-у, поэтому забытый overlay делает окно глухим к вводу при живом процессе — здесь это видно |
| POST | `/debug/ui/overlays/clear` | Снять все overlay-и во всех окнах — размораживает окно, заблокированное забытым overlay-ем, без перезапуска. Закроет и открытые диалоги/попапы. `504 ui loop unresponsive` = заблокирован сам главный цикл Fyne |

```bash
# Сохранить полный snapshot для bug-report'а
curl -s -H "Authorization: Bearer $TOKEN" "$API/debug/snapshot" > snapshot-$(date +%Y%m%d-%H%M%S).json

# UI завис, процесс жив: снять горутины и посмотреть, на чём стоит goroutine 1
curl -s -H "Authorization: Bearer $TOKEN" "$API/debug/goroutines" > goroutines-$(date +%Y%m%d-%H%M%S).txt

# Окно не реагирует на клики, процесс жив: не застрял ли overlay на канвасе?
curl -s -H "Authorization: Bearer $TOKEN" "$API/debug/ui" | jq '.windows[] | {title, focused, overlays}'
# Да → снять и вернуть окно без перезапуска
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/debug/ui/overlays/clear"
```

Форма ответа:
```json
{
  "captured_at": "2026-05-28T12:00:00Z",
  "launcher_version": "vX.Y.Z",
  "singbox_version": "X.Y.Z-lx.N",
  "files": { "state.json": "...", "config.json": "...", "wizard_template.json": "..." },
  "missing": ["cache.json"],
  "errors": { "config.json": "read: permission denied" }
}
```

`missing` — массив, `errors` — объект `{файл: сообщение}`; пустые поля опускаются целиком (omitempty).

---

## Удалённые машины ([SPEC 100](../SPECS/100-F-C-REMOTE_API_COVERAGE/SPEC.md))

Полная обёртка над реестром удалённых lxd-машин ([SPEC 096](../SPECS/096-F-C-DAEMON_CORE_ENGINE/SPEC.md)–099). Каждый вызов
адресует машину явно — `/remote/machines/{id}/…`; понятия «активная машина» в
API нет. Манифест `GET /` несёт `capabilities` (`remote`/`daemon`/`raw_grpc`/`ui`) —
по ним агент видит, какие группы есть в этой сборке (Win7 — без remote-группы,
Linux и Win7 — без `/daemon/*`).

**Реестр:**

| Метод | Путь | Что делает |
|---|---|---|
| GET/POST | `/remote/machines` | Список / сопряжение `{invite, name?, addr?, secret?}` (приглашение `адрес#отпечаток#код`) |
| POST | `/remote/machines/reorder` | `{"order":[id]}` — все машины, каждая один раз; `[]` — порядок добавления |
| POST | `/remote/machines/import` | `{"path":"…/bin/remote-daemons.json"}` — машины другой копии лаунчера с их ключами и настройками; адрес, который уже есть, пропускается. Ответ: `added`, `machines` |
| GET/PATCH/DELETE | `/remote/machines/{id}` | Запись / правка `{name?,addr?,goos?,goarch?,ssh?,init_system?,secret?,auto_deploy_subscriptions?}` / удаление (ответ предупреждает: доступ на стороне демона не отозван). `ssh` — `user@host[:port]` для команд окна Service, `""` — сброс к `root@<хост addr>`; `init_system` — `""` (дефолт по архитектуре) \| `systemd` \| `procd`; неразборчивое значение → `400` |
| POST | `/remote/machines/{id}/repair` | Пере-сопряжение `{invite, addr?, secret?}` с перевыпуском ключа; профиль машины сохраняется |
| POST | `/remote/machines/{id}/profile/copy-from` | Копия настроек `{source_id, overwrite?}`; существующий state без `overwrite=true` → `409`. Копирует и привязанное к железу; копия, которая его не трогает, в том числе с этого компьютера, — [`…/state/copy-from`](#saved-states) |

Запись машины (список, `GET`, `PATCH`, сопряжение) несёт и поля окна Service ([SPEC 161](../SPECS/161-F-C-MACHINE_SERVICE_WINDOW/SPEC.md)), каждое опускается, пока пустое: `ssh`, `init_system`, `core_warn_ack` (версия ядра, для которой Deploy больше не предупреждает, что ядро старее требуемого) и `passport` — последний паспорт демона из кэша реестра (`version`, `executable`, `log_path`, `listen`, `tls`, `seen_at`), чтобы пути были известны и когда демон лёг. State dir — по-прежнему в `state_dir`.
Запись машины несёт и поля автодеплоя: `auto_deploy_subscriptions` (bool, есть всегда)
и `last_auto_deploy` (`{at, result, sha?, note?, code?}`, опускается, пока машина не прошла
через обход автодеплоя; `result` ∈ `applied | skipped | failed | build_failed | unreachable | not_configured`).

**Ядро и деплой:**

| Метод | Путь | Что делает |
|---|---|---|
| GET | `/remote/machines/{id}/health` | `{reachable, core_status, active_sha, last_good_sha, …}` — сверка SHA = проверка «доехало». Плюс остальной паспорт — `executable`, `log_path`, `listen`, `tls`, `uptime_seconds` (`null`, если демон не ответил на `/admin/info`), — и `core_required` (версия ядра, под которую лаунчер собирает конфиги) с `core_outdated` (`true` только при доказуемо старшей `version`; неразборчивая версия → `false`) |
| POST | `/remote/machines/{id}/core/start` \| `stop` \| `rollback` | Управление ядром машины (stop рвёт VPN её клиентов — подтверждения на стороне API нет) |
| GET | `/remote/machines/{id}/config/active` \| `built` | Работающий конфиг с машины / локально собранный |
| POST | `/remote/machines/{id}/config/rebuild` | Собирает `config.json` машины из её текущего профиля — тот же шаг, что Save в визарде машины, поэтому правки профиля через API доходят до конфига без UI. Ответ `{ok, path, config_sha, changed, deployed}`; `config_sha` — sha256 собранного файла, `changed` — изменила ли его сборка. `check_error` — файл записан, но встроенное ядро лаунчера его отвергло (ядро машины может быть новее). `?deploy=1` затем деплоит его той же цепочкой, что `…/deploy` (и при `check_error` — решает демон машины), и добавляет `resources_uploaded`, `resources_kept`, `resources_rejected`, `settings_refused`, `deployed_sha`; неудачный деплой отвечает своим статусом (`422`, `502`, …) с `ok:false`, `error` и полями сборки. `404` — у машины ещё нет профиля; `422` — сборка не удалась; `503` — лаунчер работает headless (сборщик живёт в визарде) |
| POST | `/remote/machines/{id}/deploy` | Ресурсы → конфиг (та же цепочка, что кнопка Deploy). Body `{config:{…}}` опционален. Ответ `{ok, resources_uploaded, resources_kept, resources_rejected, settings_refused, config_sha}`; `resources_kept` — изменившиеся наборы, которые демон отказался перезаписать, потому что на них ссылается активный или last-good конфиг машины: они остаются прежней версии, конфиг всё равно применяется; `resources_rejected` — наборы, содержимое которых демон не принял (записи «имя: причина»), на машине прежние файлы; `settings_refused` — настройки, которые демон выключил до разрешения администратора машины (записи `{node, name}`), остальной конфиг работает. `422` = демон отклонил конфиг, инстанс не тронут |
| POST | `/remote/machines/{id}/auto-deploy/run` | [SPEC 164](../SPECS/164-F-C-MACHINE_SUBSCRIPTION_AUTO_DEPLOY/SPEC.md): прогнать машину через обход автодеплоя прямо сейчас, независимо от её флага — обновить устаревшие подписки её профиля (`force_refresh=1` в адресе или в теле обновляет все), пересобрать конфиг и, если собранный sha256 до обновления совпадал с активным, а после изменился, задеплоить той же цепочкой, что кнопка. Ответ `{result, sha_before?, sha_after?, deployed, note?, code?}`; `code` `core_rejected` — ядро отвергло новый конфиг, на диске снова прежний файл; состоявшийся деплой уже применён (ядро машины перезапущено). `503`, если лаунчер работает headless |

**Состояние (зеркала `/state/*`):** `GET /remote/machines/{id}/state/full`,
`GET/PATCH …/state/rules`, `…/state/dns`, `…/state/dns/rules`,
`GET …/state/outbounds/resolved` — те же контракты, что у локальных ручек.
Правки по одной записи зеркалятся тоже: `GET/POST/PATCH/DELETE …/state/servers`,
`GET/POST/DELETE …/state/folders`, `POST/DELETE …/state/dns/servers`, всё из раздела **Одна запись**, `POST`/`DELETE` на `…/state/rules` и
`…/state/dns/rules`.
PATCH, POST и DELETE меняют только state машины — каждая удалённая мутация
отвечает `config_rebuilt:false`, и `config.json` машины остаётся таким, каким его
оставила последняя сборка. После серии правок конфиг собирает `POST …/config/rebuild` (шаг
Save визарда), доставляет `POST …/deploy`; оба сразу — `…/config/rebuild?deploy=1`.

**Перенос настроек (зеркала `/backup/*`):** `GET /remote/machines/{id}/backup/export`,
`POST /remote/machines/{id}/backup/import` — те же контракты, что у локальных
ручек, но над профилем этой машины. Как и зеркала состояния, удалённый
импорт отвечает `config_rebuilt:false`; конфиг после него собирает `…/config/rebuild`.

**Наблюдаемость:** `GET …/groups`, `GET …/proxies?group=`,
`POST …/proxies/switch {group,name}`, `POST …/proxies/delay {name, url?, timeout_ms?}`,
`GET …/pool?group=`, `GET …/rules`, `GET …/outbounds`, `GET …/status`,
`GET/DELETE …/connections`, `DELETE …/connections/{conn_id}`,
`GET …/taildrop/devices?tag=`, `POST …/taildrop/send` ([Taildrop](#taildrop)),
`GET …/dns/queries?duration=5s&max=200`, `GET …/logs?duration=&max=&level=&q=&tail=`,
`GET …/host`, `GET …/host/interfaces`, `GET …/clients`,
`PUT/DELETE …/clients/{key}/label`. Стримовые источники отдаются окнами
(`duration` ≤ 60s, `max` ≤ 5000) — SSE-подписок в v1 нет.
`level` и `q` у журнала — как в `/logs`; `tail` (≤ 1500) отдаёт последние строки окна
и заменяет `max`, который останавливается на самых старых.

**Проверки и диагностика (зеркала локальных вызовов):** работу делает ядро самой машины, тела и ответы — как у локальных команд.

| Метод | Путь | Что делает |
|---|---|---|
| POST | `/remote/machines/{id}/assistant/check-url` | `{"url", "outbound"?}` — открывается ли адрес с машины. Ответ всегда вида `connection_test`. Ядро не запущено → `200` с `outcome: vpn_off` |
| POST | `/remote/machines/{id}/assistant/check-exit` | `{"outbound"}` — какой адрес и какую страну видят сайты за выходом машины. Ядро не запущено → `200` с `outcome: vpn_off` |
| POST | `/remote/machines/{id}/diagnostics/…` | `rule-sets`, `dns`, `route`, `exits` — как у [этого компьютера](#диагностика-diagnostics). `rule-sets` читает настройки машины и копии наборов на этом компьютере. В `dns` сервер только `https://…`, его спрашивает ядро машины; ответа её системы нет. `time`, `keys` и `whois` от машины не зависят |
| GET | `/remote/machines/{id}/assistant/overview` | Поля `/assistant/overview` и ещё `machine:{id, name}`, `reachable`, `error`, `last_error`. Машина недоступна → `200` с `reachable:false`, `vpn_status:"unknown"` и тем, что лаунчер хранит в профиле. `state_error` — профиля нет или он не читается: `counts`, `directions` и `default_route` тогда `null`. `build_checked` и `build_errors[]` — о последней сборке конфига этой машины |
| GET | `/remote/machines/{id}/state/log-level` | Уровень журнала из профиля; `404` — профиля ещё нет |
| PATCH | `/remote/machines/{id}/state/log-level` | `{"level"}` — сохранить его в профиле. Ответ `{ok, level, config_rebuilt:false}`; ядро получит уровень после `…/config/rebuild?deploy=1` |
| POST | `/remote/machines/{id}/action/ping-all` | `{"group"?}` — замерить с машины каждый узел группы, по умолчанию первой. Ждёт до 4 минут и отвечает `{ok, group, results:[{name, delay_ms, error}], failed, not_measured}`. `404` — такой группы нет, `409` — ядро не запущено |
| GET | `/remote/machines/{id}/outbounds/{node}/config` | Узел, как его исполняет ядро машины |
| GET, POST | `/remote/machines/{id}/chains`, `…/chains/{tag}/probe` | Цепочки работающего ядра и послойная проба |
| GET, POST | `/remote/machines/{id}/impair/{outbound}`, `…/set`, `…/schedule` | Управление тестовым outbound'ом `impair` |

Недоступная машина отвечает `502` на все, кроме `overview`.

**Ресурс-стор:** `GET …/resources` (сводка local vs machine),
`POST …/resources/sync`, `GET/PUT/DELETE …/resources/{name}`,
`POST …/resources/{name}/download`. `409` = на имя ссылается активный или
last-good конфиг машины (`PUT`/`DELETE` одного файла); `sync` такие имена
пропускает и перечисляет в `kept`.

**UI-override (кнопки Connect/Disconnect вкладки Remote):** обычные
remote-вызовы выбор в UI не трогают — эти три ручки управляют именно тем, на
какую машину смотрит вкладка Servers лаунчера.

| Метод | Путь | Что делает |
|---|---|---|
| GET | `/remote/ui` | `{connected, machine_id, machine_name}`; `connected:false` = локальное ядро |
| POST | `/remote/machines/{id}/ui/connect` | Перевести вкладку Servers на машину. Health-гейт до переключения: недоступная машина → `502`, override не тронут. Ядро в idle — не отказ (в ответе `warning`) |
| POST | `/remote/ui/disconnect` | Вернуть вкладку Servers к локальному ядру. Идемпотентен |

`503` на всех трёх — лаунчер запущен headless либо UI ещё не создан.

**Ошибки группы:** `404` неизвестная машина / нет built-конфига; `409`
конфликт; `422` демон отклонил конфиг; `502` машина недоступна; `504` таймаут.

```bash
# Сопрячься с роутером и посмотреть его узлы
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/remote/machines" -d '{"invite":"192.168.10.1:19091#3f9c…#Q7PLM2","name":"RouteRich"}'
curl -s -H "Authorization: Bearer $TOKEN" "$API/remote/machines/routerich/proxies?group=proxy-out" | jq

# Деплой и проверка «доехало»
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/remote/machines/routerich/deploy" | jq .config_sha
curl -s -H "Authorization: Bearer $TOKEN" "$API/remote/machines/routerich/health" | jq .active_sha

# Правка профиля машины, затем сборка её конфига, как это делает Save визарда, и деплой
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/remote/machines/routerich/state/servers" -d '{"input":"vless://…#copy","folder":"lx-test","detour":{"tag":"hop"}}'
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$API/remote/machines/routerich/config/rebuild?deploy=1" | jq '{changed, deployed, deployed_sha}'
```

---

## Локальный демон `/daemon/*` (macOS, Windows)

Группа есть на macOS и на Windows x64 / arm64 (см. `capabilities.daemon`).
Start/stop ядра при daemon-движке идут через общие `/action/start|stop`
(шов `CoreBackend`) — отдельных ручек нет.

| Метод | Путь | Что делает |
|---|---|---|
| GET | `/daemon/status` | Сопряжение, служба, доступность, статус ядра, паспорт демона; `service_state` (`not_installed`\|`unsafe`\|`stale`\|`not_running`\|`process_stale`\|`ok`\|`core_too_old`), `service_path`, `service_detail` — классификатор службы ([SPEC 136](../SPECS/136-F-C-DAEMON_SERVICE_ROOT_OWNED_CORE/SPEC.md)); при `core_too_old` (ядро лаунчера ниже lx.12) `/daemon/commands` отдаёт `install` пустым. Поля окна Service ([SPEC 161](../SPECS/161-F-C-MACHINE_SERVICE_WINDOW/SPEC.md)): `reach_error` — почему `/admin/status` не ответил; пути паспорта `executable`, `log_path`, `listen`, `tls` (`null` — паспорта за сессию не было), `passport_seen_at`; `passport_cached: true` — демон молчит, значения из кэша сессии (`uptime_seconds` тогда нет) |
| POST | `/daemon/pair` | `{invite, secret?}` — сопряжение с локальным демоном |
| POST | `/daemon/unpair` | Забыть сопряжение (ключи, пин, секрет) |
| PATCH | `/daemon/settings` | `{addr?, secret?}` |
| GET/POST | `/daemon/engine` | Движок ядра: `{"mode":"classic"\|"daemon"}`; POST при работающем VPN → `409` |
| GET | `/daemon/commands` | Готовые sudo-команды (install/uninstall/repair/kickstart/show_secret/restart/client_list). `restart` — macOS: команда `kickstart`, Windows: `Restart-Service` для PowerShell от администратора; `client_list` — кому демон доверяет. **API их не исполняет** — принцип «sudo только в вашем терминале» |

---

## Цепочки `/chains/*` ([SPEC 110](../SPECS/110-F-C-CHAIN_MULTIHOP/SPEC.md))

Группа гейтится ровно как `/daemon/*` — регистрируется только когда подключён
локальный демон (`capabilities.daemon`): послойная проба идёт по его
gRPC-плоскости.

| Метод | Путь | Что делает |
|---|---|---|
| GET | `/chains` | Рантайм-состояние цепочек: позиции, в какой узел каждая резолвится сейчас, выключатели и отказы дозвона ([цепочки в ядре](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/015-CHAIN/FEATURE.ru.md): теги цепочек — из работающего конфига, состояние — `GetChainStatus`) |
| POST | `/chains/{tag}/probe` | Послойный замер задержки одной цепочки |

**Тело пробы** — `{repeat?, timeout_ms?, link?}`. Умолчания и границы:
`repeat` = 2 (максимум 10), `timeout_ms` = 15000 (максимум 120000), пустой
`link` заменяется на тот же URL пинга, что у UI, — иначе цифры debug-пробы
несопоставимы с колонкой на вкладке серверов.

`repeat` по умолчанию **2, а не 1**: первый прогон поднимает туннели
(WG-хендшейк, QUIC-сессия) и завышен в разы. В ответе он помечен `warm_up`, а
не спрятан, — расхождение объясняется, а не выглядит случайным разбросом.
`timeout_ms` — **на позицию**, а не на весь прогон: смысл как раз в том, чтобы
медленный хоп дождался ответа и показал свою цену, а не выпал по общему
дедлайну вместе с остальными.

**Ответ** несёт `runs[]` (в каждом `layers[]`: `pos`, `tag`, `probe_tag`,
`transparent`, `delay_ms`, `error`), поштучные `deltas[]` и `worst`.

> **`probe_tag` — источник истины, не собирайте его сами.** Цепочка резервирует
> под свои звенья служебные теги `<chain>#<i>` (`config.ChainLayerTag`): `T#0` —
> путь до позиции 0 включительно, `T#1` — до позиции 1, и так далее. Эти теги
> существуют только внутри работающего ядра — их намеренно нет ни в
> `GetOutbounds`, ни в Clash API. Теги цепочек содержат эмодзи и хеши, поэтому
> ответ отдаёт готовую строку, а не правило именования для повторной реализации.

**Коды ответа** отображают gRPC-ошибки ядра: `501` — ядро собрано без
`with_lx_command` (самая частая причина), `502` Unavailable, `504`
DeadlineExceeded, `422` FailedPrecondition / InvalidArgument.

Послойная проба работает и для **удалённой** машины
(`/remote/machines/{id}/chains/{tag}/probe`) — меряется **сторона роутера**, а не этот
хост: цифры описывают канал роутера до каждого хопа.

---

## Impair `/impair/*` ([SPEC 164 ядра](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/164-IMPAIR_OUTBOUND/SPEC.ru.md))

Только для тестов — в UI лаунчера impair нет (решение владельца 26.11.2026).
Группа включается как `/daemon/*`; вызовы идут в gRPC локального демона
(`SetImpair`, `ScheduleImpair`, `GetImpairStatus`, ядро 1.14.4-lx.37-rc.1 и
новее). Запросы и статус — JSON в схеме конфига ядра (sing-box-lx
`docs-lx/lx-impair.md`), передаются как есть.

| Метод | Путь | Что делает |
|---|---|---|
| GET | `/impair/{outbound}` | Статус: `tag`, `link_params`, `counters`, `sublinks`, `schedule` |
| POST | `/impair/{outbound}/set` | Тело — одна запись расписания без `at`: `{"link_params":{…}}` или `{"sublinks":[…]\|false}`; применяется сразу |
| POST | `/impair/{outbound}/schedule` | Тело `{"entries":[…], "start":""\|"now"\|"first_use", "repeat":""\|"60s"}`; `entries: []` останавливает расписание и возвращает линию из конфига |

Ошибки ядра → HTTP: нет такого outbound — 404, не impair или неверный JSON —
400, ядро не запущено — 409, ядро без управления impair — 501.

<a id="taildrop"></a>
## Taildrop `/taildrop/*`

Файлы и текст устройствам tailnet, как **Send file…** и **Send text…** в окне сервера Tailscale. Режим службы этого компьютера; для машины — `/remote/machines/{id}/taildrop/…`, файл и тогда берётся с этого компьютера.

| Метод | Путь | Что делает |
|---|---|---|
| GET | `/taildrop/devices?tag=` | `{tag, can_share_files, devices:[{id, name, os?, user?, online, can_send}]}`; `tag` — `config_tag` работающего сервера Tailscale |
| POST | `/taildrop/send` | `{"tag":"…", "to":"<id или имя>", …}` и ровно одно из: `path` — полный путь файла, `text` — в буфер обмена устройства, `url` — ссылка, которая там откроется. Ответ приходит, когда доставлено: `{ok, to:{id, name}, name?, size?}` |

Класс `dangerous`: посланное не вернуть. Тексту и ссылке на той стороне нужен этот лаунчер или L×Box. `422` называет поле: устройство не в сети или не принимает файлы, путь неполный или ведёт к папке, текст пустой или слишком большой. Несколько устройств с одним именем → `409`, повторите с `id`. Не доставлено → `502`.

### Замеры своего ядра и сценарий теста

Режим демона, то же условие: `POST /proxies/delay` `{"name", "url"?, "timeout_ms"?}` —
URL-тест одного узла (`delay_ms`, `error`); `GET /pool?group=` — пул urltest-группы
(`slots[]` с `quarantined`, `connections`, `confirmed_failures`; `shifted_keys`,
`marked_keys`, `frozen`, `frozen_seconds`); `GET /outbounds/{node}/config` — узел, как
его исполняет ядро (`original`, `effective`, `changes`). Повесить узел на impair:
`PATCH /state/servers?tag=&folder=` с `{"detour":{"tag":"imp"}}`, `{"detour":null}` —
снять. Сценарий целиком — [SPEC 190](../SPECS/190-F-C-IMPAIR_DEBUG_API/SPEC.md) §3.

## AI-чат `/aichat/*`

Управление AI-чатом без окна, чтобы проверить его на втором экземпляре
лаунчера. Группа отдаётся только через порт: помощница этих команд в своей
справке не видит и вызвать их не может. Токен устройства, промокод и ключ
своей модели не возвращаются никогда.

| Метод | Путь | Что делает |
|---|---|---|
| GET | `/aichat/state` | Активация и разговор на экране: `chat` — его номер в `/aichat/chats`, `read_only` — почему его нельзя продолжить (`old` — больше 30 дней, `gone` — на сервере его нет, `code` — начат с другим кодом или ключом, `broken` — файл не читается), `state` — `open` или `finished`, занят ли он, строка состояния, `can_write`, `can_stop`, `phase` (`checking`, `waiting_network`, `restoring` — лаунчер проверяет связь после изменений или отменяет их, `in_line` — изменения ждут другой разговор), `can_undo`, `undo_since`, `has_promo`, `own_model` (она ли отвечает, её уровень и модели, расход), записи разговора с их `id` и состоянием карточек |
| GET | `/aichat/chats` | Разговоры этого компьютера, новые первыми: `id`, `title` — начало первого вопроса, `last` — последнее сообщение, `on_screen`, `unseen`, `busy`, `waits` — карточка ждёт решения, `read_only`, `state` — `open` или `finished`, `can_finish` — его можно закончить, `compressing` — он сжимается, `compress_block` — почему сжать нельзя (`read_only`, `busy`, `card`, `unsent`, `short`; поля нет — можно), `wrote` — есть непрочитанное сообщение команды L×Box: от имени `team` или `assistant` |
| POST | `/aichat/chats` | `{"action", "id"}` — `open` ставит разговор на экран: остальные команды группы относятся к нему, а прежний продолжается сам; `compress` сжимает его: AI-помощь дальше читает выжимку, здесь переписка остаётся целиком, итог — запись вида `compressed`, прерывает `/aichat/stop`; `finish` заканчивает его: сервер считает его законченным, новое сообщение открывает его снова; `delete` стирает его на этом компьютере, начатое изменение доделывается и проверяется. `409` — такого разговора нет или его сейчас нельзя закончить либо сжать |
| POST | `/aichat/activate` | `{"code"}` — активировать промокод; он остаётся за этим устройством. `409` — код не принят, `502` — нет связи с сервером чата |
| POST | `/aichat/own-model` | `{"action", "key"?, "level"?, "via_server"?}` — своя модель (ключ Google; `via_server` — **Ходить через сервер L×Box**): `save` сохраняет введённое без подключения, `connect` включает её (и чат, если он выключен), `level` — `low`, `medium` или `high`, `on` и `off` — кто отвечает, она или промокод, `delete` стирает ключ; без промокода это выключает чат. `409` — не сделано, `502` — нет связи с сервером чата |
| POST | `/aichat/check` | `{"model"?}` — **Проверить связь**: `server` (`ok`, `backup`, `took_ns`, `path`) и, с `"model":true`, своя модель, как сохранена: `state` (`answers`, `refused`, `no_connection`, `failed`), `tools`, `model`, `path`. `path` — `vpn`, `direct`, `proxy`, `outside`, `vpn_off`, `server` (сервис спросил сервер L×Box), `unknown`; `exit` при `vpn` — `server`, `direction`, `pool`, если ядро их назвало. `ask_server` — сервис отказал по стране, и его можно спросить через сервер L×Box. Проверка модели тратит запросы ключа |
| POST | `/aichat/message` | `{"text"}` — отправить сообщение. `{"ok":true}` значит, что оно принято; ответ появится в `/aichat/state`. `409` — сейчас чат сообщений не принимает (`can_write`) |
| POST | `/aichat/decision` | `{"id", "action"}` — решение по записи: `approve` или `decline` карточку, `disable` — выключить вещь вместо единственного удаления на карточке (у записи есть `can_disable`; состояние перед этим перечитывается), `report` на ответ, `good` или `bad` — оценка разговора. `approve` исполняет вызовы карточки. `409` — такой записи в этом состоянии нет |
| POST | `/aichat/stop` | Кнопка **Stop**: запрос обрывается сразу, начатый вызов доделывается, следующие не начинаются, ждущая карточка закрывается. Ничего не откатывается; сервер узнаёт об этом со следующим сообщением. `409` — останавливать нечего (`can_stop`) |
| POST | `/aichat/undo` | `{"what"}` — `all`: кнопка **Undo all**, `step`: **Undo changes** на плашке о пропавшей связи. Работа идёт и после ответа: она кончилась, когда `phase` в `/aichat/state` пуст. `409` — отменять нечего (`can_undo`) либо чат занят |
| POST | `/aichat/new` | Начать новый разговор; текущий остаётся в `/aichat/chats` и продолжается |
| GET | `/aichat/lxbox` | Чат «L×Box», есть и без AI-чата. `lines`: `news` — новость (`title`, `text`, `buttons`), `user` — сообщение человека (`sent`, `sending`, `can_retry`, `error` — отказ словами сервера, `note` — сообщение переписано, `text` — то, что отправлено), `message` — ответ L×Box (`letter`, `started`, `about` — о каком разговоре). `agreed` — согласие дано, `closed` — писать нельзя: `off` — никому, `muted` — с этого устройства; `unseen` |
| POST | `/aichat/lxbox` | `{"action", "text"?}` — **пишет живому человеку**. `open` — чат открыт; `check` — можно ли писать; `agree` — согласие; `send` — отправить `text`, до 2000 знаков, только после `agree`, итог виден в `lines`; `retry` — повторить неотправленное; `stop` — прекратить переписку; `seen` — всё прочитано. `409` — не сделано |
| POST | `/aichat/off` | Выключить чат: код освобождается, все разговоры на этом компьютере стираются, чат «L×Box» остаётся. `409` — нет связи с сервером чата, ничего не изменилось |

---

## Произвольные вызовы (raw passthrough)

Туннель к **сопряжённому** демону — удалённой машине или локальному. Канал,
пин и мандат берутся из реестра/настроек; запрос на произвольный адрес через
эти ручки сделать нельзя.

| Метод | Путь |
|---|---|
| POST | `/remote/machines/{id}/raw/rest` \| `/daemon/raw/rest` |
| POST | `/remote/machines/{id}/raw/grpc` \| `/daemon/raw/grpc` |
| GET | `/grpc/methods` — discovery всех `daemon.*` методов (kind, input, output) |

**REST:** body `{"method":"GET","path":"/admin/status","body":{…}|"body_base64":"…","content_type":"…"}`.
`path` начинается с `/`; `body` и `body_base64` взаимоисключающие. Ответ —
`{"status":<код демона>,"content_type":…,"body":{…}|"body_base64":"…"}`; наш
HTTP-статус всегда 200, статус демона — данные (иначе не отличить «нашу» 404
от 404 демона).

**gRPC:** body `{"method":"/daemon.StartedService/URLTest","request":{…},"timeout":"15s","duration":"5s","max_events":100}`.
Метод резолвится по имени через protoregistry (ручной таблицы нет — новые RPC
после обновления `internal/daemonpb` подхватываются сами), JSON ↔ proto через
protojson. Unary → `{"response":{…}}`; server-stream → окно
`{"events":[…],"truncated":bool}`; client/bidi-stream → `501`.

```bash
# Любой admin-REST запрос к машине
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/remote/machines/routerich/raw/rest" -d '{"method":"GET","path":"/admin/info"}' | jq .body

# Любой gRPC: URL-тест узла на стороне машины
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/remote/machines/routerich/raw/grpc" \
  -d '{"method":"/daemon.StartedService/URLTestOutbound","request":{"outbound_tag":"JP-01","link":"https://cp.cloudflare.com","timeout":10000}}' | jq

# Окно лога ядра машины через стрим
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  "$API/remote/machines/routerich/raw/grpc" \
  -d '{"method":"/daemon.StartedService/SubscribeLog","duration":"3s","max_events":200}' | jq '.events | length'
```

---

## Общие правила

- **Auth header:** `Authorization: Bearer <token>` обязателен везде кроме `GET /ping`.
- **Content-Type:** `application/json` для всех PATCH/POST с body.
- **Errors:** `401` — нет/неверный bearer; `404` — ресурс не найден; `405` — метод не разрешён; `409` — конфликт состояния (traffic session, схема state новее, неоднозначный селектор `DELETE`); `422` — semantic validation fail; `500` — внутренняя ошибка.
- **Журнал мутаций:** каждый `POST`/`PATCH`/`PUT`/`DELETE` пишет одну строку в `singbox-launcher.log` — метод, путь с query, статус, первые 400 символов ответа. Тела запросов и `GET` не журналируются.
- **Concurrency:** state-write через atomic `.tmp + Rename`, а цикл load-modify-save идёт под блокировкой файла, общей для всех, кто пишет его в приложении (remote-состояние — файл на машину). Одновременные PATCH одного ресурса встают в очередь, а не перетирают друг друга.
- **Открытое окно Конфигуратора:** если окно Конфигуратора открыто, каждая запись состояния через API (локального или той машины, которую окно правит) показывает в нём запрос — перечитать сохранённые настройки или оставить свою копию; раньше открытое окно молча перезаписывало правки API при следующем Save.
- **Versioning:** header `api` в `/version` сейчас фиксирован `debugapi/v1`. Breaking changes планируются как `v2`-namespace (`/v2/...`), пока без авто-discovery.

---

## Сценарии использования

- **Bash + curl скрипты** — health-check в systemd-юните, регулярный refresh подписок из cron, валидация что `running=true` после deploy.
- **MCP-обёртки для AI-агентов** — Claude / GPT / прочие могут читать `/state/full`, делать PATCH'и, триггерить rebuild. См. [SPEC 038 §6.5](../SPECS/038-F-C-DEBUG_API/SPEC.md).
- **CI/CD валидация шаблонов** — `wizard_template.json` подложить, запустить лаунчер headless, PATCH-нуть state через API, дождаться rebuild, прочитать generated `config.json`, прогнать sing-box-check.
- **Regression-фикстуры** — снимать `/debug/snapshot` до/после изменения, diff'ить.
- **Live observability** — `/traffic/live?last=10s` + `jq` = realtime tail соединений без открытия UI.

---

## Ограничения

- **Loopback-only.** Нет TLS, нет CORS, нет LAN-bind. Для удалённого доступа — ssh-tunnel: `ssh -L 9263:127.0.0.1:9263 user@host`.
- **Нет streaming endpoint'ов** (WebSocket / SSE). `/traffic/live?last=...` — snapshot, не subscribe. Для long-tail polling берите rolling buffer чанками.
- **`/logs` видит один файл** — записи, ушедшие при ротации, есть только в каталоге логов: `log_dir` в `GET /debug/paths`. Для машины есть `GET /remote/machines/{id}/logs`.
- **Toggle verbose** рестартит sing-box — активные TCP-соединения дропаются. Response предупреждает (`"warning":"active connections reset"`).
- **Token rotation** — кнопка **Settings → Debug API → «Regenerate»** (с подтверждением; ротирует токен и перезапускает listener). Альтернатива без UI: stop launcher → удалить `debug_api_token` из `bin/settings.json` → start launcher → токен будет регенерирован при первом включении.

---

## Исходники

| Файл | Что внутри |
|---|---|
| `core/debugapi/server.go` | Routing (слушатель и `Handler` внутри процесса), auth middleware, `/ping`, `/version`, `/state`, `/proxies`, `/action/*`, `/debug/notify` |
| `core/debugapi/state_endpoints.go` | `/state/full`, `/state/rules`, `/state/dns`, `/state/dns/rules`, `/state/outbounds/resolved` |
| `core/debugapi/state_crud_endpoints.go` | [SPEC 160](../SPECS/160-F-C-STATE_API_CRUD/SPEC.md): `GET/POST/DELETE /state/servers` и `/state/folders`, `POST/DELETE` на `/state/rules`, `/state/dns/servers`, `/state/dns/rules` (общий хвост: гейт схемы → мьютекс → load → правка → save → пересборка) |
| `core/debugapi/state_item_endpoints.go` | Одна запись `/state/*`: `…/enabled`, подписки, цепочки, группы, Направления, один DNS-сервер или правило; каждая строка есть и под `/remote/machines/{id}` |
| `core/debugapi/state_vars_endpoints.go` | `/state/vars`; правила, общие с Конфигуратором, — `core/stateedit/vars.go` и `core/template/settings_rows.go` |
| `core/debugapi/state_body_endpoints.go` | `PATCH /state/servers` с `body` или `raw`; правка — `core/stateedit/node_body.go`, запись тела, общая с окном сервера, — `core/stateedit/body_write.go` |
| `core/debugapi/state_copy_endpoints.go` | `POST /state/servers/copy`, `/state/folders/copy`; копирует код Конфигуратора (`ui/configurator/business/state_copy.go`), который UI ставит через `AppController.StateCopies` |
| `core/debugapi/state_move_endpoints.go` | Имя и место сервера, удаление папки с сохранением серверов, `/state/folders/fill`; код — `ui/configurator/business/state_node_move.go` через `AppController.StateCopies` |
| `core/debugapi/state_direction_endpoints.go` | `POST` и `PATCH /state/directions`. Правила — `core/stateedit/direction_edit.go` и `direction_names.go`, их же зовёт окно Направления |
| `core/debugapi/state_container_endpoints.go`, `state_order_endpoints.go`, `state_server_endpoints.go` | `PATCH` подписки, папки и настроек сервера, порядок, `/state/route`, возврат Направлений. Что идёт за переименованием — код Конфигуратора (`ui/configurator/business/state_container.go`), он подключается через `AppController.StateEdits` |
| `core/debugapi/launcher_endpoints.go`, `remote_registry_endpoints.go` | `/settings`, `/config/built`, загрузка шаблона, переводов и наборов правил, кэш DNS; порядок и перенос машин |
| `core/debugapi/warp_endpoints.go` | `/warp`, `/warp/quick`, `/warp/servers`, `/warp/last-attempt` и зеркала машины; сам ход — `core/warp/quickrun.go` и `getwarp.go`, общий с окном **Get WARP** |
| `core/debugapi/mutation_log.go` | Журнал мутаций: строка в логе лаунчера на каждый `POST`/`PATCH`/`PUT`/`DELETE` |
| `core/stateedit/` | Операции правки состояния за точками: `servers.go` (добавление из ввода, удаление со снятием ссылок), `rules.go`, `dns.go`, `dns_records.go` (одна запись DNS), `nodes.go`, `directions.go`, `subscriptions.go` |
| `core/debugapi/backup_endpoints.go` | `/backup/export`, `/backup/import`, `/backup/formats` и их зеркала `/remote/machines/{id}/backup/*` |
| `core/debugapi/log_level_endpoint.go` | `/state/log-level` (валидация уровня + core restart через `core.ApplyLogLevelAndReloadCore`) |
| `core/debugapi/traffic_endpoints.go` | Все `/traffic/*` |
| `core/debugapi/snapshot.go` | `/debug/snapshot`, `/debug/paths` |
| `core/debugapi/goroutines.go` | `/debug/goroutines` |
| `core/debugapi/ui_endpoints.go` + `core/debugapi_ui.go` | `/debug/ui`, `/debug/ui/overlays/clear` (инспектор Fyne живёт в core, подключается через `EnableUI`) |
| `core/debugapi/manifest.go` | `GET /` и `GET /help`: манифест и ссылки на этот файл |
| `core/debugapi/help.go`, `help_docs.go` | `GET /help?format=json`: классы команд, параметры и тела |
| `core/debugapi/assistant_endpoints.go` | `/proxies/switch`, `/assistant/*` |
| `core/debugapi/clash_url_check.go` | `/assistant/check-url` в обычном режиме |
| `core/debugapi/logs_endpoint.go` | `/logs` |
| `core/debugapi/aichat_endpoints.go` | `/aichat/*` |
| `core/debugapi/core_wait.go`, `core/core_run.go` | `/action/start`, `/action/reconnect`, `/action/stop` |
| `core/debugapi/snapshots_endpoints.go`, `core/settings_snapshots.go` | `/snapshots` |
| `core/debugapi/saved_states_endpoints.go`, `core/state/saved.go` | `/state/saved`, `/state/new`, `/state/copy-from` |
| `core/debugapi/storage_endpoints.go`, `taildrop_endpoints.go` | `/settings/storage`, `/taildrop/*` |
| `core/debugapi/settings_endpoints.go` | `/settings/*` |
| `core/debugapi/remote_endpoints.go` | `/remote/machines`, сопряжение, деплой, команды машины |
| `core/debugapi/remote_assistant_endpoints.go` | `/remote/machines/{id}/assistant/*`, `chains`, `impair`, `outbounds/{node}/config`, `state/log-level` |
| `core/debugapi/remote_state_endpoints.go` | `/remote/machines/{id}/state/*` |
| `core/debugapi/remote_observe_endpoints.go` | Статус, соединения, DNS и логи машины |
| `core/debugapi/remote_resources_endpoints.go` | Файлы наборов правил машины |
| `core/debugapi/daemon_endpoints.go`, `daemon_observe_endpoints.go` | `/daemon/*` |
| `core/debugapi/chain_endpoints.go` | `/chains/*` |
| `core/debugapi/raw_endpoints.go` | Произвольные вызовы REST и gRPC к сопряжённому демону |
| `core/debugapi/impair_endpoints.go` | `/impair/*` |
| `core/debugapi_wiring.go` | Bridge между Server и controller (StartSingBox, StopSingBox, Update, Rebuild, PingAll) |
| `internal/locale/settings.go` | `debug_api_enabled`, `debug_api_port`, `debug_api_token` |
| `ui/settings_tab.go` | UI toggle / Copy token / port entry |

История дизайна (необязательно к чтению): [SPEC 038](../SPECS/038-F-C-DEBUG_API/SPEC.md), [IMPLEMENTATION_REPORT](../SPECS/038-F-C-DEBUG_API/IMPLEMENTATION_REPORT.md).
