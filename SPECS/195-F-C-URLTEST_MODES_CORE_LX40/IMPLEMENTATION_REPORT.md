# SPEC 195 — отчёт

Сделано по SPEC: коммиты 279029c8, 0544a8ca, 9660fc48, d958dcfc, 8c253acd, 30cadeff.

- Ядро запинено на `1.14.4-lx.40`, позже поднято до `1.14.6-lx.41` (d5a145fd). `internal/daemonpb` взят с тега.
- `auto.mode`: fastest (без ключа) | balancer | hold | failover. Для hold пишется
  `mode fastest` + `tolerance:false`; у balancer и failover tolerance не пишется.
- Ядро цели старше lx.40-rc.1 получает прежние имена. Это делает
  `nodeflow.DowngradeGroupModesRaw` при сборке и `GateConfigJSONForCore`;
  failover там превращается в hold и пишется в лог. Если версия ядра неизвестна,
  balancer пишется как round_robin.
- state v10, LX Backup 4, контракт 1.1.190. Файлы прежних форматов при чтении
  переводятся: least_test → fastest, round_robin → balancer, failover → hold.
- Форма: подписи как в L×Box, подсказка под Mode. Tolerance виден только в fastest.
  Значки в подзаголовках: 🚩 ⭐ 📌 🔢.
- Тест: `core/build` `TestBuildConfig_GroupModesFollowTargetCore` (lx.40 / lx.39 / неизвестная версия).
- Приёмка: владелец 01.12.2026 проверил вживую (priority failover на узлах) — «кажется все работает».
