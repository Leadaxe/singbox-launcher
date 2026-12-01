# SPEC 193 — статистика срабатываний правил: вкладка By rule в Traffic Profiler

Ядро sing-box-lx `1.14.4-lx.39` (SPEC 167 ядра) считает срабатывания каждого
правила `route.rules` и `dns.rules` и финала каждого списка с момента старта
ядра, у route-правил — ещё и трафик соединений правила. Решения владельца
29.11.2026: вкладка в окне профайлера (не отдельное окно), кнопка профайлера
перенесена из Diagnostics в блок Core Status вкладки Local, в classic — ничего.

## 1. Канал

| Режим | Канал | Вкладка By rule |
|---|---|---|
| daemon (lxd), локально | gRPC `StartedService.GetRules` + `GetStartedAt` | есть |
| удалённая машина | тот же gRPC по lxd | есть |
| classic (`sing-box run`) | Clash API `GET /rules` без счётчиков | **нет** (задачи ядру нет) |

Чтение — `core/services/rule_stats.go` (`RuleStatsRPC`, `RuleStatsSnapshot`),
транспорты — `daemonProxyTransport.RuleStats`, `LxdRemoteTransport.RuleStats`.
Ядро старее lx.39 отдаёт нули без записей финала; отсутствие финала —
признак версии (`Legacy`), а не нулевого счёта.

## 2. Где открывается

Кнопка `Traffic profiler` — справа в блоке Core Status вкладки Local (как у
машины на Remote); с вкладки Diagnostics кнопка убрана. Значок ⚡ — идёт запись.

## 3. Вкладка By rule

Local: `Live | Per-process | By rule`; машина: `Live | By client | By rule`.

- Шапка: `Since core start 14:02 (2 h 10 m)`; меньше минуты после старта —
  пометка, что нули пока мало что значат.
- Переключатель `Route` / `DNS`; по умолчанию видны только сработавшие правила
  и финал, флажок `Show never matched` добавляет правила с нулём (решение
  владельца 30.11.2026).
- Таблица: `#` (индекс в списке конфига ядра), `Rule` (строка правила от
  ядра), `Action`, `Matches`, `Traffic ↑/↓` (у DNS — «—»). Последняя строка —
  `Everything else (final)` с тегом финала в колонке Action. Нулевой счёт — серым.
- Нажатие на route-правило: вкладка Live с фильтром Rule по этому правилу
  (остальные фильтры Client/Outbound сбрасываются). `Connection.rule` и
  `payload` GetRules — один и тот же `rule.String()` ядра.
- Опрос: при открытии вкладки и раз в 5 с, пока она видна.

| Состояние | Строка статуса | Таблица |
|---|---|---|
| VPN выключен | `Counts appear while the VPN is on.` | пусто |
| ядро старее lx.39 | `Update the core to see match counts.` | пусто |
| ошибка канала | текст ошибки | прошлый снимок |

## 4. Не проверено вживую

На ядре lx.39 в daemon-режиме и на машине вкладка не открывалась; вид не
показан владельцу.
