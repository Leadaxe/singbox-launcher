# SPEC 195 — ядро lx.40: режимы авто-группы fastest / balancer / failover

Повод: ядро `v1.14.4-lx.40` (SPEC 168 форка, `docs-lx/lx-urltest.ru.md`)
переименовало режимы `urltest` и сменило смысл `failover`. Решения владельца
30.11.2026 — ниже, §2–§4.

## 1. Что поменялось в ядре

| Было (≤ lx.39) | Стало (lx.40) |
|---|---|
| `mode` нет / `least_test` | `fastest` (умолчание) |
| `round_robin` | `balancer` |
| `failover` — держать узел до отказа | `fastest` + `"tolerance": false` |
| — | `failover` — первый живой по порядку `outbounds` |

- Старые `least_test`/`round_robin` lx.40 принимает с предупреждением, `failover`
  принимает, но уже в новом смысле — поэтому «держать» обязано писаться новой
  формой одновременно со сменой пина.
- Ядро ≤ lx.39 не знает `fastest`/`balancer` (`unknown urltest mode`) и не
  принимает `tolerance: false` (поле `uint16`) — конфиг для него пишется
  старыми именами (§3).
- `tolerance` вне `fastest` не используется (предупреждение на старте) —
  у `balancer` и `failover` не пишется.
- `Group.mode` — новые имена; `Group.selected_udp` — узел UDP в `fastest`,
  если отличается от `selected`.
- `URLTestOutbound` больше не пишет задержку в историю ядра — она только в
  ответе вызова. Лаунчер берёт свой пинг из ответа; замер ядра (`~`) идёт
  своим путём — ничего не ломается.

## 2. Состояние и контракт (`auto.mode`)

Решение владельца 30.11.2026 (текстом): «прежние имена не использовать,
сделать как в ядре + hold». Контракт 1.1.190 (заменяет форму 1.1.189 с
`ordered`). Значения `auto.mode` Направлений, свёрток и групп `kind: auto`:

| `auto.mode` | смысл | config.json (ядро ≥ lx.40) |
|---|---|---|
| нет ключа (`fastest`) | самый быстрый с допуском | `mode` не пишется |
| `balancer` | пул из N лучших | `"mode": "balancer"`, `balancer{}`; `tolerance` снимается |
| `hold` | держать до отказа, потом самый быстрый | `"mode": "fastest"`, `"tolerance": false` |
| `failover` | первый живой по порядку, возврат наверх | `"mode": "failover"`; `tolerance` снимается |

Старый `failover` значил «держать» — различает версия формата:
`state.json` v10 (v9 и ниже переводятся на чтении) и `lx_backup: 4`
(1–3 переводятся): `least_test` → `fastest`, `round_robin` → `balancer`,
`failover` → `hold`. Явный `fastest` хранится отсутствием ключа: форма
Конфигуратора сравнивает себя с шаблонной базой. Схема и корпус —
`contract/README.md` 1.1.190, `TASKS_LXBOX.md` §193.

## 3. Ядро исполнителя старше lx.40

Удалённая машина или служба со своей копией ядра. Когда версия известна и
младше `1.14.4-lx.40-rc.1`, группы `urltest` понижаются:
`fastest` → без `mode`; `fastest`+`tolerance:false` → `failover`;
`balancer` → `round_robin`; `failover` (по порядку) → прежний `failover`
(держать до отказа, решение владельца) с WARN в логе. Версия неизвестна
(машина без паспорта, ядро не установлено) — только `balancer` →
`round_robin`: это имя грузят оба ядра, а `balancer` старое отвергло бы
вместе со всем конфигом; «держать» и «по порядку» общей записи не имеют и
остаются в форме lx.40. Точки: сборка
(`core/build`, по `CoreVersionForTarget`) и готовый конфиг
(`GateConfigJSONForCore` — служба, черновик).

## 4. Экран

Подписи (решение владельца, одинаковые с L×Box): **fastest node**,
**load balance pool**, **hold until failure**, **priority failover**. Под
селектом, в колонке полей, — строка курсивом о том, как работает выбранный
режим (EN):

- fastest node — «Lowest-delay node. Switches when another one is faster by more than the tolerance.»
- load balance pool — «Connections are spread over a pool of the N lowest-delay nodes.»
- hold until failure — «Keeps the selected node until it fails, then takes the fastest. Only the selected node is probed.»
- priority failover — «First alive node in list order. Returns to a higher node once it recovers. Last = reserve.»

Tolerance скрыт у hold и priority failover, пул — только у balancer.
Подзаголовок группы (список серверов, превью): 🚩 fastest, ⭐ balancer,
📌 hold, 🔢 failover — по телу группы, обе пары имён ядра. 🔢 вместо 🪜:
Unicode 13 в цветном шрифте Fyne может не найтись. Окно Info: Selection
mode — имя ядра, у hold — «fastest, tolerance: false».

## 5. Вне рамок и оговорки

- `Group.selected_udp` в UI не показывается (proto синкнут, поле доступно).
- Подзаголовок читает `failover` по смыслу lx.40. Конфиг, понижённый под
  старое ядро машины, покажет там `failover` как «in order», хотя это
  «держать» — частный случай, версию ядра подзаголовок не знает.
- Старый config.json на диске с `failover` в смысле «держать» не доживает
  до ядра lx.40: смена версии лаунчера ставит ConfigStale
  (`core/template_migration.go`), первый старт пересобирает конфиг.
  Удалённая машина, ядро которой обновили в обход лаунчера, получит новую
  форму со следующей сборкой под её паспорт.
- Живая проверка failover на настоящих узлах (отказ основного, возврат,
  резерв) — с владельцем.
