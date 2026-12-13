# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- DNS tab: a server that belongs to a DNS group can be turned off with its check. Before, the check sprang back with "Locked: used by group:…", even when the group itself was off. The group simply skips servers that are off; a group with no enabled servers left is not written to the config. Such a group is marked ⚠ in the list, and the marks of a group row (🔒, ⚙, ⚠) now stand before its member list instead of being clipped at the end. If the default domain resolver or a server's own domain resolver pointed at such a group, the config now uses the template's default resolver (or the first DNS server able to return real addresses) instead of a reference the core rejects. Deleting a group member still requires deleting the group first.
- Directions: a detour that would leave the main direction (proxy-out) without servers is refused on Save, with a message that says so: every server in it would go through it. Keep at least one server in it that does not use it as detour.
- Sources: when a direction is left without servers because its servers go through it, the warning now says what happens instead of "nothing to do, the nodes keep working": the direction is blocked and so is the traffic of every server that goes through it, or the direction sends traffic directly and so do they. The mark is on every source whose servers go through such a direction (directly or through a group that holds only it), not only on the servers taken out of it. Which of the two is decided by where the direction's traffic actually goes: its default option, or its first option without one. The same warning now appears when a direction has no servers because its filter selects none and servers still go through it; before, those servers were marked nowhere. A direction without servers that nobody goes through keeps only the line about its filter.

### Technical / Internal
-

## RU
### Основное
- Вкладка DNS: сервер, входящий в DNS-группу, выключается галкой. Раньше галка возвращалась с подсказкой «Locked: used by group:…», даже когда сама группа выключена. Группа выключенные серверы пропускает; группа, в которой не осталось включённых серверов, в конфиг не попадает. Такая группа помечена в списке значком ⚠, а значки строки группы (🔒, ⚙, ⚠) стоят перед её составом и больше не обрезаются в конце строки. Если на такую группу указывал резолвер по умолчанию или собственный резолвер сервера, в конфиг вместо неё идёт резолвер по умолчанию из шаблона (или первый DNS-сервер, который отдаёт настоящие адреса), а не ссылка, которую ядро отвергает. Удалить участника группы по-прежнему можно только после удаления группы.
- Направления: detour, после которого в главном Направлении (proxy-out) не осталось бы серверов, отклоняется при сохранении с объяснением: все его серверы ходили бы через него самого. Оставьте в нём хотя бы один сервер, который не ходит через него.
- Источники: если Направление осталось без серверов, потому что его серверы ходят через него же, предупреждение больше не говорит «делать ничего не нужно, узлы работают», а называет, что произошло: Направление заблокировано, и трафик серверов, идущих через него, тоже; или Направление ведёт напрямую, и они тоже подключаются напрямую. Пометку получает каждый источник, чьи серверы ходят через такое Направление (прямо или через группу, где кроме него ничего нет), а не только вынутые из него серверы. Какой из двух случаев — решает, куда на самом деле идёт трафик Направления: выбранный вариант по умолчанию, а без него — первый. То же предупреждение теперь появляется, когда Направление без серверов потому, что его фильтр никого не отобрал, а серверы по-прежнему ходят через него; раньше такие серверы не были помечены нигде. Пустое Направление, через которое никто не ходит, по-прежнему даёт только строку про фильтр.

### Техническое / Внутреннее
-
