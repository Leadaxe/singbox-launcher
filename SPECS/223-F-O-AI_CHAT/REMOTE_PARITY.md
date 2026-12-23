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
| `GET /state/outbounds/resolved` | `GET …/state/outbounds/resolved` | есть |
| `GET /state/log-level` | `GET …/state/log-level` | добавлено, `read`: уровень из профиля машины |
| `PATCH /state/log-level` | — | не добавлено, нужна новая логика (1) |
| `POST /action/start` | `POST …/core/start` | есть |
| `POST /action/stop` | `POST …/core/stop` | есть |
| `POST /action/rebuild-config` | `POST …/config/rebuild` | есть |
| `POST /action/update-subs` | `POST …/auto-deploy/run` | есть; кроме обновления подписок собирает конфиг и, если изменились только узлы, отправляет его на машину |
| `POST /action/ping-all` | `POST …/proxies/delay` по одному узлу | не добавлено, нужна новая логика (2) |
| `GET /proxies` | `GET …/groups`, `GET …/proxies` | есть |
| `POST /proxies/switch` | `POST …/proxies/switch` | есть |
| `POST /proxies/delay` | `POST …/proxies/delay` | есть; своего адреса и срока не берёт (3) |
| `GET /logs` | `GET …/logs` | есть для журнала ядра; отбора по уровню и тексту нет (4). Журналы лаунчера и Clash API — только на этом компьютере |
| `GET /pool` | `GET …/pool` | есть |
| `GET /outbounds/{node}/config` | `GET …/outbounds/{node}/config` | добавлено, `read` |
| `GET /chains` | `GET …/chains` | добавлено, `read` |
| `POST /chains/{tag}/probe` | `POST …/chains/{tag}/probe` | добавлено, `read` |
| `GET /impair/{outbound}` | `GET …/impair/{outbound}` | добавлено, `read` |
| `POST /impair/{outbound}/set` | `POST …/impair/{outbound}/set` | добавлено, `dangerous` |
| `POST /impair/{outbound}/schedule` | `POST …/impair/{outbound}/schedule` | добавлено, `dangerous` |
| `GET /traffic/live` | `GET …/connections`, `GET …/dns/queries` | есть, в другом виде: снимок соединений и окно запросов DNS |
| `GET /traffic/processes` | `GET …/clients` | процессов чужого компьютера ядро роутера не видит; вместо них — устройства его сети |
| `GET /traffic/status`, `GET` `DELETE /traffic/sessions…`, `POST /traffic/start`, `/stop`, `/clear` | — | не добавлено: запись трафика ведёт лаунчер, для машины — внутри её окна (5) |
| `GET` `POST /traffic/verbose` | `GET …/state/log-level` | чтение есть; переключение — то же, что (1) |

## Чего не хватает и сколько это стоит

1. **Сменить уровень журнала машины.** Около 20 строк, если команда правит только профиль, а сборку и деплой помощница зовёт следом, как после любой правки машины. Одним вызовом, как на этом компьютере, — это ещё и деплой с перезапуском ядра машины.
2. **Замерить все узлы машины разом.** Около 60 строк: обход группы с ограничением числа одновременных замеров. Замеры сохраняются у ядра машины как задержки узлов.
3. **Свой адрес и срок в замере узла машины.** Около 20 строк; меняет существующую команду и её вызов службы.
4. **Отбор журнала машины по уровню и тексту.** Около 20 строк; меняет существующую команду.
5. **Запись трафика машины.** День работы: профайлер машины живёт в её окне, его надо вынести из окна в общий слой.
