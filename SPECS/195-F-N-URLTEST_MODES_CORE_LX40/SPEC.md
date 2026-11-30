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

Сохранённые значения не переименовываются (решение владельца, вариант
«+ordered»): `least_test` | `round_robin` | `failover` (= держать до отказа,
как было) **+ новое `ordered`** — первый живой по порядку. Миграции нет:
старые state, бэкапы и L×Box не меняют смысла. Имена в состоянии описывают
выбор пользователя, имена ядра пишутся только в конфиг:

| `auto.mode` | config.json (ядро ≥ lx.40) |
|---|---|
| нет / `least_test` | `mode` не пишется |
| `round_robin` | `"mode": "balancer"`, `balancer{}`; `tolerance` снимается |
| `failover` | `"mode": "fastest"`, `"tolerance": false` |
| `ordered` | `"mode": "failover"`; `tolerance` снимается |

Контракт — бамп с правкой `direction.schema.json`, `backup-0.12.schema.json`,
корпуса `direction/*` и параграфом в `TASKS_LXBOX.md`.

## 3. Ядро исполнителя старше lx.40

Удалённая машина или служба со своей копией ядра. Когда версия известна и
младше `1.14.4-lx.40-rc.1`, группы `urltest` понижаются:
`fastest` → без `mode`; `fastest`+`tolerance:false` → `failover`;
`balancer` → `round_robin`; `failover` (по порядку) → прежний `failover`
(держать до отказа, решение владельца) с WARN в логе. Версия неизвестна —
не понижаем (политика гейта, как у `core_config.json`). Точки: сборка
(`core/build`, по `CoreVersionForTarget`) и готовый конфиг
(`GateConfigJSONForCore` — служба, черновик).

## 4. Экран

- Селект Mode формы автогруппы (Направление и «Группа» папки) — четвёртый
  пункт **first alive, in order**; Tolerance и пул скрыты; подсказка под
  селектом: «Order of nodes = preference; the last one is the reserve.»
  Порядок — порядок узлов (в своей папке перетаскивается).
- Подзаголовок группы (список серверов, превью): 🔢 **in order** (🪜 из
  Unicode 13 в цветном шрифте Fyne может не найтись) для
  `failover` нового ядра; `fastest`+`tolerance:false` и старый `failover` —
  📌 held; `balancer`/`round_robin` — ⭐ balanced; `fastest`/`least_test` — 🚩.
- Окно Info: строка Mode показывает те же подписи.

## 5. Вне рамок и оговорки

- `Group.selected_udp` в UI не показывается (proto синкнут, поле доступно).
- Подзаголовок читает `failover` по смыслу lx.40. Конфиг, понижённый под
  старое ядро машины, покажет там `failover` как «in order», хотя это
  «держать» — частный случай, версию ядра подзаголовок не знает.
- Живая проверка failover на настоящих узлах (отказ основного, возврат,
  резерв) — с владельцем.
