# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **On core 1.15, a WARP server without a key no longer keeps the new config from being applied.** Such a server, for example from JSON written by hand, is switched off with the reason, and the rest work. On core 1.14 it was already so.
- **Handshake detour of a WARP server with an IPv6 address** works on core `1.15.0-lx.1-rc.13` or newer, installed by hand; the server needs an IPv6 address of its own.
- **AI chat and Debug API: a change of the default DNS server, of the DNS strategy or of the resolver of server addresses made with the whole DNS section now works.** Before, the answer was “done”, but the config kept the old choice if it had been saved in the Configurator. Reading the section now shows what the config is built with.
- **The assistant is told that importing a record of a subscription or a folder you already have replaces all its settings.** The example in its reference suggested a short record, which would erase the prefix, the update interval, the group and the HWID.
- **The AI chat can now create an auto group and change it**: its name, servers and their order, mode and settings — on this computer and on a connected machine. Before, it could only switch such a group on or off and delete it. The same is available to scripts through the [Debug API](../API.md#auto-groups).
- **The AI chat can now change one routing rule and move it**: name, conditions, Direction, DNS, IP version, rule set settings, the fields of a ready rule. Before, it had to replace the whole list, and a mistake in it touched the other rules. The new list as a whole is checked too: a rule that leads to a Direction or a server that does not exist is refused. The same is available to scripts through the [Debug API](../API.md#one-rule).
- **The AI chat can turn a ready rule into your own rules, add rules from a link and return DNS servers of the template.** For a link it first says what will be added and what clashes. It can also delete a DNS server of the template. A new rule is checked as in the rule window: a taken name or a rule without conditions is refused, for scripts of the [Debug API](../API.md) too.
- **A ready rule converted to your own rules gets a free name** if a rule with such a name is already there: “Games #2”. Before, there were two rules with one name.
- **An imported group in which the server is chosen by hand stays such a group** after Save in its window and keeps its default server. Before, Save turned it into an auto group. Its window no longer shows the auto-select settings.
- **An auto group can take the auto-select group of a Direction from the template**, for example `proxy-out-auto`: it is now in the list of members to add.

### Technical / Internal
- Contract 1.1.272.

## RU
### Основное
- **На ядре 1.15 сервер WARP без ключа больше не мешает применить новый конфиг.** Такой сервер, например из JSON, написанного руками, выключается с причиной, а остальные работают. На ядре 1.14 так было и раньше.
- **Handshake detour у сервера WARP с адресом IPv6** работает на ядре `1.15.0-lx.1-rc.13` или новее, поставленном руками; серверу нужен собственный адрес IPv6.
- **AI-чат и Debug API: смена сервера DNS по умолчанию, стратегии DNS или резолвера адресов серверов через раздел DNS целиком теперь действует.** Раньше ответ был «готово», а в конфиге оставался прежний выбор, если его сохранил Конфигуратор. Чтение раздела теперь показывает то, с чем собирается конфиг.
- **Помощница знает: импорт записи подписки или папки, которая у вас уже есть, заменяет все её настройки.** Пример в её справке подсказывал короткую запись, а с ней пропали бы префикс, период обновления, группа и HWID.
- **AI-чат теперь создаёт авто-группы и меняет их**: имя, серверы и их порядок, режим и настройки — на этом компьютере и на подключённой машине. Раньше он мог такую группу только включить, выключить или удалить. То же доступно скриптам через [Debug API](../API.ru.md#auto-groups).
- **AI-чат теперь меняет одно правило маршрутизации и передвигает его**: имя, условия, Направление, DNS, версию IP, настройки наборов, поля готового правила. Раньше ему приходилось заменять весь список, и ошибка в нём задевала остальные правила. Список целиком теперь тоже проверяется: правило, которое ведёт в несуществующее Направление или сервер, не принимается. То же доступно скриптам через [Debug API](../API.ru.md#one-rule).
- **AI-чат умеет превратить готовое правило в свои, добавить правила по ссылке и вернуть DNS-серверы шаблона.** Для ссылки он сначала говорит, что добавится и что конфликтует. Удалить DNS-сервер шаблона он тоже может. Новое правило проверяется как в окне правила: занятое имя и правило без условий не принимаются, у скриптов через [Debug API](../API.ru.md) тоже.
- **Готовое правило, превращённое в свои, получает свободное имя**, если правило с таким именем уже есть: «Games #2». Раньше выходило два правила с одним именем.
- **Импортированная группа, где сервер выбирают вручную, остаётся такой** после Save в её окне и сохраняет сервер по умолчанию. Раньше Save превращал её в авто-группу. Настроек автовыбора в её окне больше нет.
- **В авто-группу можно добавить группу автовыбора Направления из шаблона**, например `proxy-out-auto`: теперь она есть в списке при добавлении.

### Техническое / Внутреннее
- Контракт 1.1.272.
