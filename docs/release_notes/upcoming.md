# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- DNS tab: a server that belongs to a DNS group can be turned off with its check. Before, the check sprang back with "Locked: used by group:…", even when the group itself was off. The group simply skips servers that are off; a group with no enabled servers left is not written to the config. Such a group is marked ⚠ in the list, and the marks of a group row (🔒, ⚙, ⚠) now stand before its member list instead of being clipped at the end. If the default domain resolver or a server's own domain resolver pointed at such a group, the config now uses the template's default resolver (or the first DNS server able to return real addresses) instead of a reference the core rejects. Deleting a group member still requires deleting the group first.

### Technical / Internal
-

## RU
### Основное
- Вкладка DNS: сервер, входящий в DNS-группу, выключается галкой. Раньше галка возвращалась с подсказкой «Locked: used by group:…», даже когда сама группа выключена. Группа выключенные серверы пропускает; группа, в которой не осталось включённых серверов, в конфиг не попадает. Такая группа помечена в списке значком ⚠, а значки строки группы (🔒, ⚙, ⚠) стоят перед её составом и больше не обрезаются в конце строки. Если на такую группу указывал резолвер по умолчанию или собственный резолвер сервера, в конфиг вместо неё идёт резолвер по умолчанию из шаблона (или первый DNS-сервер, который отдаёт настоящие адреса), а не ссылка, которую ядро отвергает. Удалить участника группы по-прежнему можно только после удаления группы.

### Техническое / Внутреннее
-
