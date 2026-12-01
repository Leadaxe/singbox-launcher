# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **Network quality test.** The Diagnostics window has a third tab, **Network Quality**: the core measures idle latency, then loads the link down and up through a chosen node or group for about 20 s and shows download and upload speed in Mbps, download and upload RPM (round trips per minute under load) and idle latency; a number of low accuracy is marked. The Config field lists ready test configs (Apple by default) and takes your own http(s) address. Stop cancels the test. Daemon mode and remote machines.
- Core 1.14.6-lx.43: NAT type detection of the STUN test through a node whose connection is not up yet takes about 10 s (was over 30 s and ended in a timeout).

### Technical / Internal
-

## RU
### Основное
- **Тест качества сети.** В окне Diagnostics третья вкладка **Network Quality**: ядро меряет задержку в покое, затем около 20 с нагружает канал вниз и вверх через выбранный узел или группу и показывает скорость вниз и вверх в Мбит/с, RPM вниз и вверх (круговых обменов в минуту под нагрузкой) и задержку в покое; цифра с низкой точностью помечена. В поле Config — готовые конфиги теста (по умолчанию Apple), можно вписать свой адрес http(s). Stop прерывает тест. Daemon-режим и удалённые машины.
- Ядро 1.14.6-lx.43: определение типа NAT в STUN-тесте через узел, соединение которого ещё не поднято, занимает около 10 с (было больше 30 с и заканчивалось таймаутом).

### Техническое / Внутреннее
-
