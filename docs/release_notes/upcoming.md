# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **On core 1.15, a WARP server without a key no longer keeps the new config from being applied.** Such a server, for example from JSON written by hand, is switched off with the reason, and the rest work. On core 1.14 it was already so.
- **Handshake detour of a WARP server with an IPv6 address** works on core `1.15.0-lx.1-rc.13` or newer, installed by hand; the server needs an IPv6 address of its own.
- **AI chat and Debug API: a change of the default DNS server, of the DNS strategy or of the resolver of server addresses made with the whole DNS section now works.** Before, the answer was “done”, but the config kept the old choice if it had been saved in the Configurator. Reading the section now shows what the config is built with.
- **The assistant is told that importing a record of a subscription or a folder you already have replaces all its settings.** The example in its reference suggested a short record, which would erase the prefix, the update interval, the group and the HWID.
- **AI chat and Debug API can change what only the windows could.** For this computer and for a remote machine: the address, update interval, prefix, group, detour, identity and import rules of a subscription; the name, prefix, group and detour of a folder; the order of sources, servers in a folder and Directions; the Default direction; deleted Directions of the template; the settings of WireGuard, OpenVPN, OpenConnect and Tailscale servers, a saved Tailscale exit node, the certificate of an OpenConnect server; a download of rule sets now; clearing the DNS cache. The assistant can also read the built config of this computer, with labels instead of the keys. Rules and chains follow a renamed group, as in the window.
- **Common settings through the Debug API:** auto-update and defaults of subscriptions, device ID, ping test, language and translations, Dock icon, start with Windows, stop of the VPN on quit, a download of the template. For machines — their order, secret and import from another copy of the launcher.
- **A system or architecture of a machine changed through the Debug API now reaches its config.** Before, the build kept the one saved in the settings of the machine.
- **The AI chat can now create an auto group and change it**: its name, servers and their order, mode and settings — on this computer and on a connected machine. Before, it could only switch such a group on or off and delete it. The same is available to scripts through the [Debug API](../API.md#auto-groups).
- **The AI chat can now change one routing rule and move it**: name, conditions, Direction, DNS, IP version, rule set settings, the fields of a ready rule. Before, it had to replace the whole list, and a mistake in it touched the other rules. The new list as a whole is checked too: a rule that leads to a Direction or a server that does not exist is refused. The same is available to scripts through the [Debug API](../API.md#one-rule).
- **An imported group in which the server is chosen by hand stays such a group** after Save in its window and keeps its default server. Before, Save turned it into an auto group. Its window no longer shows the auto-select settings.
- **An auto group can take the auto-select group of a Direction from the template**, for example `proxy-out-auto`: it is now in the list of members to add.
- **The AI chat and the Debug API can rename and move your servers**: to a folder, out of it, between folders, and copy one to another folder; rules, groups, chains and detours follow. They can also delete a folder and keep its servers, and fill a folder from a subscription — on this computer and on a remote machine.
- **The AI chat can now read and change the settings of the Configurator**: TUN and its fields, the local proxy, IPv6, MTU, TLS fragmentation, rule sets, Clash API, DNS cache and the rest of the Settings, Target and DNS tabs — on this computer and on a connected machine. Before, it could change only the log level. The same is available to scripts through the [Debug API](../API.md#settings-vars).

### Technical / Internal
- Contract 1.1.272.

## RU
### Основное
- **На ядре 1.15 сервер WARP без ключа больше не мешает применить новый конфиг.** Такой сервер, например из JSON, написанного руками, выключается с причиной, а остальные работают. На ядре 1.14 так было и раньше.
- **Handshake detour у сервера WARP с адресом IPv6** работает на ядре `1.15.0-lx.1-rc.13` или новее, поставленном руками; серверу нужен собственный адрес IPv6.
- **AI-чат и Debug API: смена сервера DNS по умолчанию, стратегии DNS или резолвера адресов серверов через раздел DNS целиком теперь действует.** Раньше ответ был «готово», а в конфиге оставался прежний выбор, если его сохранил Конфигуратор. Чтение раздела теперь показывает то, с чем собирается конфиг.
- **Помощница знает: импорт записи подписки или папки, которая у вас уже есть, заменяет все её настройки.** Пример в её справке подсказывал короткую запись, а с ней пропали бы префикс, период обновления, группа и HWID.
- **AI-чат и Debug API умеют менять то, что раньше меняли только окна.** На этом компьютере и на удалённой машине: адрес, период обновления, префикс, группу, detour, идентификацию и правила импорта подписки; имя, префикс, группу и detour папки; порядок источников, серверов в папке и Направлений; Default direction; удалённые Направления шаблона; настройки серверов WireGuard, OpenVPN, OpenConnect и Tailscale, сохранённый выход Tailscale, сертификат сервера OpenConnect; загрузку наборов правил сейчас; сброс кэша DNS. Помощница может и прочитать собранный конфиг этого компьютера, с метками вместо ключей. Правила и цепочки идут за переименованной группой, как в окне.
- **Общие настройки через Debug API:** автообновление и умолчания подписок, ID устройства, проверка серверов, язык и переводы, значок в Dock, запуск вместе с Windows, остановка VPN при выходе, загрузка шаблона. У машин — их порядок, секрет и перенос из другой копии лаунчера.
- **Система или архитектура машины, изменённая через Debug API, теперь доходит до её конфига.** Раньше сборка брала прежнюю из настроек машины.
- **AI-чат теперь создаёт авто-группы и меняет их**: имя, серверы и их порядок, режим и настройки — на этом компьютере и на подключённой машине. Раньше он мог такую группу только включить, выключить или удалить. То же доступно скриптам через [Debug API](../API.ru.md#auto-groups).
- **AI-чат теперь меняет одно правило маршрутизации и передвигает его**: имя, условия, Направление, DNS, версию IP, настройки наборов, поля готового правила. Раньше ему приходилось заменять весь список, и ошибка в нём задевала остальные правила. Список целиком теперь тоже проверяется: правило, которое ведёт в несуществующее Направление или сервер, не принимается. То же доступно скриптам через [Debug API](../API.ru.md#one-rule).
- **Импортированная группа, где сервер выбирают вручную, остаётся такой** после Save в её окне и сохраняет сервер по умолчанию. Раньше Save превращал её в авто-группу. Настроек автовыбора в её окне больше нет.
- **В авто-группу можно добавить группу автовыбора Направления из шаблона**, например `proxy-out-auto`: теперь она есть в списке при добавлении.
- **AI-чат и Debug API умеют переименовывать и переносить ваши серверы**: в папку, из неё, между папками, а ещё копировать в другую папку; правила, группы, цепочки и detour идут следом. Могут и удалить папку, оставив её серверы, и наполнить папку из подписки — на этом компьютере и на удалённой машине.
- **AI-чат теперь читает и меняет настройки Конфигуратора**: TUN и его поля, локальный прокси, IPv6, MTU, фрагментацию TLS, наборы правил, Clash API, кэш DNS и остальное на вкладках Settings, Target и DNS — на этом компьютере и на подключённой машине. Раньше он мог сменить только уровень журнала. То же доступно скриптам через [Debug API](../API.ru.md#settings-vars).

### Техническое / Внутреннее
- Контракт 1.1.272.
