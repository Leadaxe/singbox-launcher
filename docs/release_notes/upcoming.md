# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **Network quality test.** The Diagnostics window has a third tab, **Network Quality**: the core measures idle latency, then loads the link down and up through a chosen node or group for about 20 s and shows download and upload speed in Mbps, download and upload RPM (round trips per minute under load) and idle latency; a number of low accuracy is marked. The Config field lists ready test configs (Apple by default, Cloudflare) and takes your own http(s) address. Stop cancels the test. Daemon mode and remote machines.
- **History of checks in Diagnostics.** URL check, STUN [UDP] and Network Quality keep the last 20 runs of each core in a **History** block at the bottom of the tab: a mark of the outcome, what was checked, the time and the result (`14:05 · HTTP 200 · 132 ms`, the external address and NAT type, the speeds). Tapping a row shows the saved result with its stage tree without a new request. The history lives until the launcher quits and is not saved to disk or the backup.
- **Diagnostics of a group.** The Diagnostics tab of an auto or manual group runs the URL check and STUN [UDP] through the group, like a node, instead of asking to check its members. The URL check shows which member the request **went through** (from the core's stages; a nested group as `inner group → node`); STUN, and an older core, show the group's **selection at start**.
- **Delays stay with their group.** Switching the Selector group on the Servers tab and back no longer turns measured delays into «Ping»: each group keeps its last figures (own ping and the core's) for every node until the launcher quits. A node in two Directions with different check URLs keeps a separate figure in each; a ping that finishes after a switch stays with the group where it started.
- Core 1.14.6-lx.43: NAT type detection of the STUN test through a node whose connection is not up yet takes about 10 s (was over 30 s and ended in a timeout).

### Technical / Internal
-

## RU
### Основное
- **Тест качества сети.** В окне Diagnostics третья вкладка **Network Quality**: ядро меряет задержку в покое, затем около 20 с нагружает канал вниз и вверх через выбранный узел или группу и показывает скорость вниз и вверх в Мбит/с, RPM вниз и вверх (круговых обменов в минуту под нагрузкой) и задержку в покое; цифра с низкой точностью помечена. В поле Config — готовые конфиги теста (по умолчанию Apple, ещё Cloudflare), можно вписать свой адрес http(s). Stop прерывает тест. Daemon-режим и удалённые машины.
- **История проверок в Diagnostics.** URL check, STUN [UDP] и Network Quality хранят последние 20 прогонов каждого ядра в блоке **History** внизу вкладки: значок итога, что проверяли, время и итог (`14:05 · HTTP 200 · 132 ms`, внешний адрес и тип NAT, скорости). Нажатие на строку показывает сохранённый результат с деревом этапов без нового запроса. История живёт до выхода из лаунчера, на диск и в бэкап не пишется.
- **Диагностика группы.** Вкладка Diagnostics у авто- и ручной группы запускает URL check и STUN [UDP] через группу, как у узла, вместо просьбы проверить участников. URL check показывает, через какой участник **прошёл** запрос (по стадиям ядра; вложенная группа — `внутренняя группа → узел`); STUN и старое ядро — **выбор группы на старте**.
- **Задержки остаются за своей группой.** Переключение Selector group на вкладке Servers туда и обратно больше не превращает замеры в «Ping»: каждая группа помнит последние цифры своих узлов (свой пинг и замер ядра) до выхода из лаунчера. У узла в двух Направлениях с разными URL проверки — своя цифра в каждом; пинг, закончившийся после переключения, остаётся за группой, где начат.
- Ядро 1.14.6-lx.43: определение типа NAT в STUN-тесте через узел, соединение которого ещё не поднято, занимает около 10 с (было больше 30 с и заканчивалось таймаутом).

### Техническое / Внутреннее
-
