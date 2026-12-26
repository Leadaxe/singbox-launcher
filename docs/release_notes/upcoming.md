# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **On core 1.15, a WARP server without a key no longer keeps the new config from being applied.** Such a server, for example from JSON written by hand, is switched off with the reason, and the rest work. On core 1.14 it was already so.
- **Handshake detour of a WARP server with an IPv6 address** works on core `1.15.0-lx.1-rc.13` or newer, installed by hand; the server needs an IPv6 address of its own.
- **AI chat and Debug API: a change of the default DNS server, of the DNS strategy or of the resolver of server addresses made with the whole DNS section now works.** Before, the answer was “done”, but the config kept the old choice if it had been saved in the Configurator. Reading the section now shows what the config is built with.
- **The assistant is told that importing a record of a subscription or a folder you already have replaces all its settings.** The example in its reference suggested a short record, which would erase the prefix, the update interval, the group and the HWID.
- **The AI chat can now create an auto group and change it**: its name, servers and their order, mode and settings — on this computer and on a connected machine. Before, it could only switch such a group on or off and delete it. The same is available to scripts through the [Debug API](../API.md#auto-groups).
- **The AI chat can now create a Direction and change it**: its name, node filter, default node, extra options and auto-select — on this computer and on a connected machine. A Direction of the template keeps following the template in everything you did not change, and Reset is available too. Before, a Direction could only be switched on or off, moved and deleted there. The same is available to scripts through the [Debug API](../API.md#direction-body).
- **An imported group in which the server is chosen by hand stays such a group** after Save in its window and keeps its default server. Before, Save turned it into an auto group. Its window no longer shows the auto-select settings.
- **An auto group can take the auto-select group of a Direction from the template**, for example `proxy-out-auto`: it is now in the list of members to add.
- **AI chat and Debug API can change what only the windows could.** For this computer and for a remote machine: the address, update interval, prefix, group, detour, identity and import rules of a subscription; the name, prefix, group and detour of a folder; the order of sources, servers in a folder and Directions; the Default direction; deleted Directions of the template; the settings of WireGuard, OpenVPN, OpenConnect and Tailscale servers, a saved Tailscale exit node, the certificate of an OpenConnect server; a download of rule sets now; clearing the DNS cache. The assistant can also read the built config of this computer, with labels instead of the keys. Rules and chains follow a renamed group, as in the window.
- **Common settings through the Debug API:** auto-update and defaults of subscriptions, device ID, ping test, language and translations, Dock icon, start with Windows, stop of the VPN on quit, a download of the template. For machines — their order, secret and import from another copy of the launcher.
- **A system or architecture of a machine changed through the Debug API now reaches its config.** Before, the build kept the one saved in the settings of the machine.
- **Configurator: a name such as `proxy-out-auto`, used by the auto-select of a Direction of the template, is now refused as taken.** Before, a Direction with that name was saved and clashed in the config.
- **The Direction window no longer saves a node filter or a default node with a broken regular expression**: it says what is wrong. Before, it was saved silently, and the Direction took every server. A broken expression saved earlier stays in the field until you correct it.

### Technical / Internal
- Contract 1.1.272.

## RU
### Основное
- **На ядре 1.15 сервер WARP без ключа больше не мешает применить новый конфиг.** Такой сервер, например из JSON, написанного руками, выключается с причиной, а остальные работают. На ядре 1.14 так было и раньше.
- **Handshake detour у сервера WARP с адресом IPv6** работает на ядре `1.15.0-lx.1-rc.13` или новее, поставленном руками; серверу нужен собственный адрес IPv6.
- **AI-чат и Debug API: смена сервера DNS по умолчанию, стратегии DNS или резолвера адресов серверов через раздел DNS целиком теперь действует.** Раньше ответ был «готово», а в конфиге оставался прежний выбор, если его сохранил Конфигуратор. Чтение раздела теперь показывает то, с чем собирается конфиг.
- **Помощница знает: импорт записи подписки или папки, которая у вас уже есть, заменяет все её настройки.** Пример в её справке подсказывал короткую запись, а с ней пропали бы префикс, период обновления, группа и HWID.
- **AI-чат теперь создаёт авто-группы и меняет их**: имя, серверы и их порядок, режим и настройки — на этом компьютере и на подключённой машине. Раньше он мог такую группу только включить, выключить или удалить. То же доступно скриптам через [Debug API](../API.ru.md#auto-groups).
- **AI-чат теперь создаёт Направления и меняет их**: имя, отбор серверов, сервер по умолчанию, дополнительные варианты и автовыбор — на этом компьютере и на подключённой машине. Направление шаблона во всём, чего вы не меняли, по-прежнему следует шаблону; есть и Reset. Раньше там можно было только включить, выключить, переставить или удалить Направление. То же доступно скриптам через [Debug API](../API.ru.md#direction-body).
- **Импортированная группа, где сервер выбирают вручную, остаётся такой** после Save в её окне и сохраняет сервер по умолчанию. Раньше Save превращал её в авто-группу. Настроек автовыбора в её окне больше нет.
- **В авто-группу можно добавить группу автовыбора Направления из шаблона**, например `proxy-out-auto`: теперь она есть в списке при добавлении.
- **AI-чат и Debug API умеют менять то, что раньше меняли только окна.** На этом компьютере и на удалённой машине: адрес, период обновления, префикс, группу, detour, идентификацию и правила импорта подписки; имя, префикс, группу и detour папки; порядок источников, серверов в папке и Направлений; Default direction; удалённые Направления шаблона; настройки серверов WireGuard, OpenVPN, OpenConnect и Tailscale, сохранённый выход Tailscale, сертификат сервера OpenConnect; загрузку наборов правил сейчас; сброс кэша DNS. Помощница может и прочитать собранный конфиг этого компьютера, с метками вместо ключей. Правила и цепочки идут за переименованной группой, как в окне.
- **Общие настройки через Debug API:** автообновление и умолчания подписок, ID устройства, проверка серверов, язык и переводы, значок в Dock, запуск вместе с Windows, остановка VPN при выходе, загрузка шаблона. У машин — их порядок, секрет и перенос из другой копии лаунчера.
- **Система или архитектура машины, изменённая через Debug API, теперь доходит до её конфига.** Раньше сборка брала прежнюю из настроек машины.
- **Конфигуратор: имя вроде `proxy-out-auto`, которое носит автовыбор Направления из шаблона, теперь считается занятым.** Раньше Направление с таким именем сохранялось, и в конфиге имена сталкивались.
- **Окно Направления больше не сохраняет отбор узлов и узел по умолчанию с негодным регулярным выражением**: оно говорит, что не так. Раньше выражение сохранялось молча, и Направление брало все серверы. Негодное выражение, сохранённое раньше, остаётся в поле, пока вы его не исправите.

### Техническое / Внутреннее
- Контракт 1.1.272.
