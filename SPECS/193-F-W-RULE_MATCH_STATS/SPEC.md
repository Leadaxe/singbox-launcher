# SPEC 193 — статистика срабатываний правил (ждёт выбора экрана владельцем)

Ядро sing-box-lx `1.14.4-lx.39` (SPEC 167 ядра) считает срабатывания каждого
правила `route.rules` и `dns.rules` и финала каждого списка с момента старта
ядра, у route-правил — ещё и трафик соединений правила.

## 1. Канал

| Режим | Канал | Счётчики |
|---|---|---|
| daemon (lxd), локально | gRPC `StartedService.GetRules` | есть (`index`, `matchCount`, `upload`, `download`, запись `final`) |
| удалённая машина | тот же gRPC по lxd | есть |
| classic (`sing-box run`, режим по умолчанию) | Clash API `GET /rules` | **нет**: `type/payload/proxy` только route-правил (`experimental/clashapi/rules.go` форка) |

Предложение ядру (не делается в этой задаче): добавить в Clash API `GET /rules`
поля `index`, `matchCount`, `upload`, `download`, DNS-правила и финалы — тогда
classic получит то же без gRPC.

Чтение уже есть: `core/services/rule_stats.go` (`RuleStatsRPC`,
`LxdRemoteTransport.RuleStats`, `daemonProxyTransport.RuleStats`). Ядро старее
lx.39 отдаёт нули без финалов — отличать только по версии ядра
(`RuleStatsMinCore`), не по нулям.

## 2. Варианты экрана (макет — `side-session-notes/…/launcher-rule-stats-mockup.md`)

- **Б (рекомендован): окно «Rule matches»** с вкладки Local (daemon) и у машины
  на Remote, рядом с профайлером: таблица ядра как есть — `#`, строка правила от
  ядра, действие, срабатывания, трафик; вкладки Route/DNS; финал внизу; фильтр
  «Never matched only» (финал в него не входит); опрос при открытии и раз в 5 с.
  Точно, без карты «индекс → правило», служебные правила видны.
- **А: числа в строках вкладок Rules и DNS визарда.** Нужна карта «индекс ядра →
  правило state» с финального массива после санитайзеров; служебные правила на
  вкладке не видны; правки без перезапуска расходятся с ядром.

Пустые состояния (оба варианта): VPN выключен — `Counts appear while the VPN is on.`;
classic — `Match counts need the daemon mode.`; ядро старее lx.39 —
`Update the core to see match counts.`; меньше минуты после старта — пометка,
что нули ещё мало значат.

## 3. Открытый вопрос владельцу

Вариант Б (отдельное окно, таблица ядра) или А (числа в визарде)? Код экрана —
после ответа.
