# 223 — команды помощницы: этот компьютер и подключённая машина

Дата: 2026-12-23. Подключённая машина — роутер или сервер, которым лаунчер управляет через службу lxd. Команда машины начинается с `/remote/machines/{id}`; в таблице вместо этого стоит `…`.

Класс двойника: чтение и проверка, которая ничего не меняет на машине, — `read`; всё, что меняет машину или её профиль, — `dangerous`, даже если на этом компьютере та же команда `change`.

## Сверка

| Этот компьютер | Подключённая машина | Исход |
|---|---|---|
| `POST /assistant/check-url` | `POST …/assistant/check-url` | добавлено, `read` |
| `POST /assistant/check-exit` | `POST …/assistant/check-exit` | добавлено, `read` |
| `GET /assistant/overview` | `GET …/assistant/overview` | добавлено, `read` |
| `GET /state` | `GET …/status`, `GET …/health` | есть |
| `GET /state/full` | `GET …/state/full` | есть |
| `GET` `POST` `PATCH` `DELETE /state/rules` | `…/state/rules` | есть |
| `GET` `PATCH /state/dns` | `…/state/dns` | есть |
| `POST` `DELETE /state/dns/servers` | `…/state/dns/servers` | есть |
| `GET` `POST` `PATCH` `DELETE /state/dns/rules` | `…/state/dns/rules` | есть |
| `GET` `POST` `PATCH` `DELETE /state/servers` | `…/state/servers` | есть |
| `GET` `POST` `DELETE /state/folders` | `…/state/folders` | есть |
| `PATCH /state/{rules,servers,folders,subscriptions,chains,groups,directions}/enabled` | `…/state/…/enabled` | добавлено 24.12, `dangerous` |
| `POST /state/servers/copy`, `POST /state/folders/copy` | `…/state/servers/copy`, `…/state/folders/copy` | добавлено 24.12, `dangerous` |
| `GET` `POST` `DELETE /state/subscriptions`; `GET` `DELETE /state/chains`, `/state/groups`, `/state/directions` | `…/state/…` | добавлено 24.12: чтение — `read`, остальное — `dangerous` |
| `POST` `PATCH /state/chains` | `…/state/chains` | добавлено 26.12, `dangerous` |
| `POST` `PATCH /state/groups` | `…/state/groups` | добавлено 26.12, `dangerous` |
| `GET` `PATCH /state/vars` | `…/state/vars` | добавлено 26.12: чтение — `read`, изменение — `dangerous` |
| `POST` `PATCH /state/directions` | `…/state/directions` | добавлено 26.12, `dangerous` |
| `GET` `PATCH /state/dns/servers`, `GET` `PATCH /state/dns/rule`, `PATCH /state/dns/{servers,rules}/enabled`, `POST /state/dns/rules/move` | `…/state/dns/…` | добавлено 24.12: чтение — `read`, остальное — `dangerous` |
| `GET /state/outbounds/resolved` | `GET …/state/outbounds/resolved` | есть |
| `GET /state/log-level` | `GET …/state/log-level` | добавлено, `read`: уровень из профиля машины |
| `PATCH /state/log-level` | `PATCH …/state/log-level` | добавлено, `dangerous`: меняет профиль; до ядра уровень доходит с `…/config/rebuild?deploy=1` |
| `POST /action/start` | `POST …/core/start` | есть |
| `POST /action/stop` | `POST …/core/stop` | есть |
| `POST /action/rebuild-config` | `POST …/config/rebuild` | есть |
| `POST /action/update-subs` | `POST …/auto-deploy/run` | есть; кроме обновления подписок собирает конфиг и, если изменились только узлы, отправляет его на машину |
| `POST /action/ping-all` | `POST …/action/ping-all` | добавлено, `read`: замеры — в ответе, на машине не сохраняются |
| `GET /proxies` | `GET …/groups`, `GET …/proxies` | есть |
| `POST /proxies/switch` | `POST …/proxies/switch` | есть |
| `POST /proxies/delay` | `POST …/proxies/delay` | есть; свой адрес и срок добавлены |
| `GET /logs` | `GET …/logs` | есть для журнала ядра; добавлены отбор по уровню и тексту и последние строки. Журналы лаунчера и Clash API — только на этом компьютере |
| `GET /pool` | `GET …/pool` | есть |
| `GET /outbounds/{node}/config` | `GET …/outbounds/{node}/config` | добавлено, `read` |
| `GET /chains` | `GET …/chains` | добавлено, `read` |
| `POST /chains/{tag}/probe` | `POST …/chains/{tag}/probe` | добавлено, `read` |
| `GET /impair/{outbound}` | `GET …/impair/{outbound}` | добавлено, `read` |
| `POST /impair/{outbound}/set` | `POST …/impair/{outbound}/set` | добавлено, `dangerous` |
| `POST /impair/{outbound}/schedule` | `POST …/impair/{outbound}/schedule` | добавлено, `dangerous` |
| `GET /traffic/live` | `GET …/connections`, `GET …/dns/queries` | есть, в другом виде: снимок соединений и окно запросов DNS |
| `GET /traffic/processes` | `GET …/clients` | процессов чужого компьютера ядро роутера не видит; вместо них — устройства его сети |
| `GET /traffic/status`, `GET` `DELETE /traffic/sessions…`, `POST /traffic/start`, `/stop`, `/clear` | — | не добавлено: запись трафика ведёт лаунчер, для машины — внутри её окна, см. ниже |
| `GET` `POST /traffic/verbose` | `GET` `PATCH …/state/log-level` | есть |

## Чего не хватает

**Записи трафика подключённой машины.** Профайлер машины живёт в её окне: чтобы им управляла команда, его надо вынести из окна в общий слой. Цена — около дня работы. Решение 23.12: в этой задаче не делается. Замена — `…/connections` и `…/dns/queries`.
