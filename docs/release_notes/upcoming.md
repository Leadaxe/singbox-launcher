# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **The launcher installs core 1.15** (`1.15.0-lx.1-rc.13`; before, 1.14.11). After the update of the launcher press **Update** next to the core on the Local tab; the config is written anew for it at the next Start. If the VPN runs through the service, then also **⚙ → LOCAL → Core → Install or update the service**. On macOS and Windows alike, Windows 7 and macOS 10.13 included.
  - **Handshake detour now works out of the box**: a WARP server opens its tunnel through another server, and the traffic then goes directly.
  - **Address check asks the core itself which rule fires**, with the rule set that matched; daemon mode and machines with core 1.15.
  - The built-in TUN stack is `go` instead of `gvisor`; your setting is carried over.
  - WireGuard settings “Datagrams per read” and “Send buffers by MTU” do nothing on this core: it fits the buffers to the packets by itself.
- **Routers and servers with core 1.14 keep working as before**: their configs are the same byte for byte, automatic Deploy goes on, and the launcher does not change their core. To move a machine to 1.15, open its Service window → Core → **Move to core…** and press Deploy right after the swap.
- **Roll back of the core on a router or server works after a swap.** Before, the command looked for a copy under a wrong name and stopped.
- **On core 1.15, a WARP server without a key no longer keeps the new config from being applied.** Such a server, for example from JSON written by hand, is switched off with the reason, and the rest work. On core 1.14 it was already so.
- **Handshake detour of a WARP server with an IPv6 address** works now too; the server needs an IPv6 address of its own.
- **AI chat and Debug API: a change of the default DNS server, of the DNS strategy or of the resolver of server addresses made with the whole DNS section now works.** Before, the answer was “done”, but the config kept the old choice if it had been saved in the Configurator. Reading the section now shows what the config is built with.
- **The assistant is told that importing a record of a subscription or a folder you already have replaces all its settings.** The example in its reference suggested a short record, which would erase the prefix, the update interval, the group and the HWID.
- **The AI chat can now create an auto group and change it**: its name, servers and their order, mode and settings — on this computer and on a connected machine. Before, it could only switch such a group on or off and delete it. The same is available to scripts through the [Debug API](../API.md#auto-groups).
- **An imported group in which the server is chosen by hand stays such a group** after Save in its window and keeps its default server. Before, Save turned it into an auto group. Its window no longer shows the auto-select settings.
- **An auto group can take the auto-select group of a Direction from the template**, for example `proxy-out-auto`: it is now in the list of members to add.

### Technical / Internal
- Contract 1.1.272.

## RU
### Основное
- **Лаунчер ставит ядро 1.15** (`1.15.0-lx.1-rc.13`; было 1.14.11). После обновления лаунчера нажмите **Update** у ядра на вкладке Local; конфиг запишется для него заново при следующем запуске. Если VPN работает через службу, то ещё **⚙ → LOCAL → Core → Install or update the service**. Так на macOS и на Windows, включая Windows 7 и macOS 10.13.
  - **Handshake detour теперь работает сразу**: сервер WARP открывает туннель через другой сервер, а дальше трафик идёт напрямую.
  - **Проверка адреса спрашивает у самого ядра, какое правило сработает**, и называет набор, который совпал; в режиме службы и на машинах с ядром 1.15.
  - Встроенный стек TUN — `go` вместо `gvisor`; ваша настройка переносится.
  - Настройки WireGuard «Датаграмм за одно чтение» и «Буферы отправки по MTU» на этом ядре ничего не делают: оно само берёт буфер по размеру пакета.
- **Роутеры и серверы с ядром 1.14 работают как прежде**: их конфиги те же байт в байт, автоотправка продолжается, ядро на них лаунчер не меняет. Чтобы перевести машину на 1.15, откройте её окно Service → Core → **Move to core…** и сразу после замены нажмите Deploy.
- **Откат ядра на роутере или сервере работает и после замены.** Раньше команда искала копию не под тем именем и останавливалась.
- **На ядре 1.15 сервер WARP без ключа больше не мешает применить новый конфиг.** Такой сервер, например из JSON, написанного руками, выключается с причиной, а остальные работают. На ядре 1.14 так было и раньше.
- **Handshake detour у сервера WARP с адресом IPv6** теперь тоже работает; серверу нужен собственный адрес IPv6.
- **AI-чат и Debug API: смена сервера DNS по умолчанию, стратегии DNS или резолвера адресов серверов через раздел DNS целиком теперь действует.** Раньше ответ был «готово», а в конфиге оставался прежний выбор, если его сохранил Конфигуратор. Чтение раздела теперь показывает то, с чем собирается конфиг.
- **Помощница знает: импорт записи подписки или папки, которая у вас уже есть, заменяет все её настройки.** Пример в её справке подсказывал короткую запись, а с ней пропали бы префикс, период обновления, группа и HWID.
- **AI-чат теперь создаёт авто-группы и меняет их**: имя, серверы и их порядок, режим и настройки — на этом компьютере и на подключённой машине. Раньше он мог такую группу только включить, выключить или удалить. То же доступно скриптам через [Debug API](../API.ru.md#auto-groups).
- **Импортированная группа, где сервер выбирают вручную, остаётся такой** после Save в её окне и сохраняет сервер по умолчанию. Раньше Save превращал её в авто-группу. Настроек автовыбора в её окне больше нет.
- **В авто-группу можно добавить группу автовыбора Направления из шаблона**, например `proxy-out-auto`: теперь она есть в списке при добавлении.

### Техническое / Внутреннее
- Контракт 1.1.272.
