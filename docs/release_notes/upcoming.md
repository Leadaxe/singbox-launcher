# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **On core 1.15, a WARP server without a key no longer keeps the new config from being applied.** Such a server, for example from JSON written by hand, is switched off with the reason, and the rest work. On core 1.14 it was already so.
- **Handshake detour of a WARP server with an IPv6 address** works on core `1.15.0-lx.1-rc.13` or newer, installed by hand; the server needs an IPv6 address of its own.
- **AI chat and Debug API: a change of the default DNS server, of the DNS strategy or of the resolver of server addresses made with the whole DNS section now works.** Before, the answer was “done”, but the config kept the old choice if it had been saved in the Configurator. Reading the section now shows what the config is built with.
- **The assistant is told that importing a record of a subscription or a folder you already have replaces all its settings.** The example in its reference suggested a short record, which would erase the prefix, the update interval, the group and the HWID.
- **The AI chat can now create an auto group and change it**: its name, servers and their order, mode and settings — on this computer and on a connected machine. Before, it could only switch such a group on or off and delete it. The same is available to scripts through the [Debug API](../API.md#auto-groups).
- **The AI chat and scripts can now get WARP**, as the **Get WARP** button does: automatically, with a check of the addresses, or by hand — WireGuard or MASQUE, a WARP+ license, an obfuscation preset, a folder. Works for a connected machine too. The automatic way needs the VPN off, as in the window. See the [Debug API](../API.md#warp-warp).
- **A WARP+ license entered in the Get WARP window works when a WARP registration is already saved**: it is registered anew with this license. Before, the key was ignored and a free server was added. Servers added earlier stay as they were. If Cloudflare does not accept the key, the window says so.
- **Idle timeout and Keep-alive of a MASQUE server in the Get WARP window now work.** Before, whatever you entered, the server got 5 minutes and 30 seconds; an empty field still means these. 0 switches it off.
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
- **AI-чат и скрипты теперь могут получить WARP**, как кнопка **Get WARP**: автоматически, с проверкой адресов, или вручную — WireGuard или MASQUE, лицензия WARP+, пресет обфускации, папка. Работает и для подключённой машины. Для автоматического способа VPN должен быть выключен, как и в окне. Подробнее — [Debug API](../API.ru.md#warp-warp).
- **Лицензия WARP+ в окне Get WARP действует и тогда, когда регистрация WARP уже сохранена**: с ней делается новая регистрация. Раньше ключ пропадал, и добавлялся бесплатный сервер. Добавленные раньше серверы остаются как были. Если Cloudflare ключ не принял, окно об этом говорит.
- **Idle timeout и Keep-alive сервера MASQUE в окне Get WARP теперь действуют.** Раньше, что ни введи, сервер получал 5 минут и 30 секунд; пустое поле и сейчас значит их. 0 выключает.
- **Импортированная группа, где сервер выбирают вручную, остаётся такой** после Save в её окне и сохраняет сервер по умолчанию. Раньше Save превращал её в авто-группу. Настроек автовыбора в её окне больше нет.
- **В авто-группу можно добавить группу автовыбора Направления из шаблона**, например `proxy-out-auto`: теперь она есть в списке при добавлении.

### Техническое / Внутреннее
- Контракт 1.1.272.
