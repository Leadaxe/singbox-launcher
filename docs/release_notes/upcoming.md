# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **Network quality test.** The Diagnostics window has a third tab, **Network Quality**: the core measures idle latency, then loads the link down and up through a chosen node or group for about 20 s and shows download and upload speed in Mbps, download and upload RPM (round trips per minute under load) and idle latency; a number of low accuracy is marked. The Config field lists ready test configs (Apple by default, Cloudflare) and takes your own http(s) address. Stop cancels the test. Daemon mode and remote machines.
- **History of checks in Diagnostics.** URL check, STUN [UDP] and Network Quality keep the last 20 runs of each core in a **History** block at the bottom of the tab: a mark of the outcome, what was checked, the time and the result (`14:05 · HTTP 200 · 132 ms`, the external address and NAT type, the speeds). Tapping a row shows the saved result with its stage tree without a new request. The history lives until the launcher quits and is not saved to disk or the backup.
- **Diagnostics of a group.** The Diagnostics tab of an auto or manual group runs the URL check and STUN [UDP] through the group, like a node, instead of asking to check its members. The URL check shows which member the request **went through** (from the core's stages; a nested group as `inner group → node`); STUN, and an older core, show the group's **selection at start**.
- Core 1.14.6-lx.43: NAT type detection of the STUN test through a node whose connection is not up yet takes about 10 s (was over 30 s and ended in a timeout).
- **Auto groups you build yourself**: Sources → ⋮ → **Add auto group** creates a group whose members are links, not copies — a node stays where it is and the group points at it. A member can be a single node (a server, a hop chain, another group), a node inside a folder or subscription, a whole folder or subscription (its enabled nodes at build time), or a Direction. The order of members is the order the core gets, so in **priority failover** it is the priority; drag to reorder. Renaming or moving a node or renaming a Direction keeps the links; deleting one removes the link and names the groups. A broken link does not break the config: the member is dropped with a warning. A group that links to a Direction is not offered inside that Direction (they would contain each other), and the build report says so. Groups travel in the backup.
- Fixed: the auto-select mode of a group node (a provider group from a subscription) was not written to the config, so such a group always ran as fastest node.

### Technical / Internal
-

## RU
### Основное
- **Тест качества сети.** В окне Diagnostics третья вкладка **Network Quality**: ядро меряет задержку в покое, затем около 20 с нагружает канал вниз и вверх через выбранный узел или группу и показывает скорость вниз и вверх в Мбит/с, RPM вниз и вверх (круговых обменов в минуту под нагрузкой) и задержку в покое; цифра с низкой точностью помечена. В поле Config — готовые конфиги теста (по умолчанию Apple, ещё Cloudflare), можно вписать свой адрес http(s). Stop прерывает тест. Daemon-режим и удалённые машины.
- **История проверок в Diagnostics.** URL check, STUN [UDP] и Network Quality хранят последние 20 прогонов каждого ядра в блоке **History** внизу вкладки: значок итога, что проверяли, время и итог (`14:05 · HTTP 200 · 132 ms`, внешний адрес и тип NAT, скорости). Нажатие на строку показывает сохранённый результат с деревом этапов без нового запроса. История живёт до выхода из лаунчера, на диск и в бэкап не пишется.
- **Диагностика группы.** Вкладка Diagnostics у авто- и ручной группы запускает URL check и STUN [UDP] через группу, как у узла, вместо просьбы проверить участников. URL check показывает, через какой участник **прошёл** запрос (по стадиям ядра; вложенная группа — `внутренняя группа → узел`); STUN и старое ядро — **выбор группы на старте**.
- Ядро 1.14.6-lx.43: определение типа NAT в STUN-тесте через узел, соединение которого ещё не поднято, занимает около 10 с (было больше 30 с и заканчивалось таймаутом).
- **Авто-группы, собранные вручную**: Sources → ⋮ → **Add auto group** создаёт группу, члены которой — ссылки, а не копии: узел остаётся на своём месте, группа на него указывает. Членом может быть одиночный узел (сервер, цепочка хопов, другая группа), узел внутри папки или подписки, вся папка или подписка целиком (её включённые узлы на момент сборки) либо Направление. Порядок членов — тот, что получает ядро, поэтому в режиме **priority failover** это приоритет; порядок меняется перетаскиванием. Переименование и перенос узла, переименование Направления ссылки сохраняют; удаление снимает ссылку и называет группы. Сломанная ссылка конфиг не ломает: член выпадает с предупреждением. Группа, ссылающаяся на Направление, внутри этого Направления не предлагается (они содержали бы друг друга), и отчёт сборки об этом говорит. Группы едут в бэкапе.
- Исправлено: режим автовыбора у узла-группы (провайдерская группа из подписки) не писался в конфиг, и такая группа всегда работала как fastest node.

### Техническое / Внутреннее
-
