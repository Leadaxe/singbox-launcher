# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **You can try core 1.15 on this computer**: Local tab → **Core** row → the list with versions. 1.14 stays the recommended one and nothing changes until you choose; 1.15 (`1.15.0-lx.1-rc.13`) is a preview, at your own risk. The way back is the same list. The VPN goes on until you press Restart, and the config is written for the chosen core. If the VPN runs through the service, the launcher then shows the command that updates it.
  - **Handshake detour** of a WARP server works with core 1.15: the server opens its tunnel through a jump server, and the traffic then goes directly. [What it is and when it helps](https://github.com/Leadaxe/LxBox/blob/main/docs/explained/handshake-detour.md). On 1.14 the row says where to choose the core, and a server with this setting is left out of the VPN.
  - Known differences of 1.15: the TUN stack is `go` instead of `gvisor`; the WireGuard settings “Datagrams per read” and “Send buffers by MTU” do nothing.
  - The AI chat and the Debug API read the choice and change it: [`/settings/core`](../API.md); the chat always asks first.
- **Roll back of the core on a router or server works after a swap** (Service window → Core). Before, the command looked for a copy under a wrong name and stopped.
- **If you install core 1.15 on a router or server yourself, the launcher says when Deploy is needed**: the machine's row shows “press Deploy”, and the config is written for the core that answers.
- **On core 1.15, a WARP server without a key no longer keeps the new config from being applied.** Such a server, for example from JSON written by hand, is switched off with the reason, and the rest work. On core 1.14 it was already so.
- **Handshake detour of a WARP server with an IPv6 address** works on core 1.15; the server needs an IPv6 address of its own.
- **AI chat and Debug API: a change of the default DNS server, of the DNS strategy or of the resolver of server addresses made with the whole DNS section now works.** Before, the answer was “done”, but the config kept the old choice if it had been saved in the Configurator. Reading the section now shows what the config is built with.
- **The assistant is told that importing a record of a subscription or a folder you already have replaces all its settings.** The example in its reference suggested a short record, which would erase the prefix, the update interval, the group and the HWID.
- **The AI chat can now create an auto group and change it**: its name, servers and their order, mode and settings — on this computer and on a connected machine. Before, it could only switch such a group on or off and delete it. The same is available to scripts through the [Debug API](../API.md#auto-groups).
- **An imported group in which the server is chosen by hand stays such a group** after Save in its window and keeps its default server. Before, Save turned it into an auto group. Its window no longer shows the auto-select settings.
- **An auto group can take the auto-select group of a Direction from the template**, for example `proxy-out-auto`: it is now in the list of members to add.

### Technical / Internal
- Contract 1.1.272.

## RU
### Основное
- **На этом компьютере можно попробовать ядро 1.15**: вкладка «Локально» → строка **Ядро** → список версий. Рекомендуем по-прежнему 1.14, и без вашего выбора ничего не меняется; 1.15 (`1.15.0-lx.1-rc.13`) — пробное, на свой страх и риск. Вернуться можно тем же списком. VPN работает дальше, пока вы не нажмёте «Перезапуск», а конфиг запишется под выбранное ядро. Если VPN работает через службу, лаунчер затем покажет команду, которая её обновит.
  - **Handshake detour** у сервера WARP работает на ядре 1.15: сервер открывает туннель через jump-сервер, а дальше трафик идёт напрямую. [Что это и когда помогает](https://github.com/Leadaxe/LxBox/blob/main/docs/explained/handshake-detour.ru.md). На 1.14 строка подсказывает, где выбрать ядро, а сервер с этой настройкой в VPN не попадает.
  - Что на 1.15 иначе: стек TUN — `go` вместо `gvisor`; настройки WireGuard «Датаграмм за одно чтение» и «Буферы отправки по MTU» ничего не делают.
  - AI-чат и Debug API читают этот выбор и меняют его: [`/settings/core`](../API.ru.md); чат всегда сначала спрашивает.
- **Откат ядра на роутере или сервере работает и после замены** (окно Service → Core). Раньше команда искала копию не под тем именем и останавливалась.
- **Если вы сами поставили на роутер или сервер ядро 1.15, лаунчер скажет, когда нужен Deploy**: в строке машины появится «нажмите Deploy», и конфиг запишется под то ядро, которое отвечает.
- **На ядре 1.15 сервер WARP без ключа больше не мешает применить новый конфиг.** Такой сервер, например из JSON, написанного руками, выключается с причиной, а остальные работают. На ядре 1.14 так было и раньше.
- **Handshake detour у сервера WARP с адресом IPv6** работает на ядре 1.15; серверу нужен собственный адрес IPv6.
- **AI-чат и Debug API: смена сервера DNS по умолчанию, стратегии DNS или резолвера адресов серверов через раздел DNS целиком теперь действует.** Раньше ответ был «готово», а в конфиге оставался прежний выбор, если его сохранил Конфигуратор. Чтение раздела теперь показывает то, с чем собирается конфиг.
- **Помощница знает: импорт записи подписки или папки, которая у вас уже есть, заменяет все её настройки.** Пример в её справке подсказывал короткую запись, а с ней пропали бы префикс, период обновления, группа и HWID.
- **AI-чат теперь создаёт авто-группы и меняет их**: имя, серверы и их порядок, режим и настройки — на этом компьютере и на подключённой машине. Раньше он мог такую группу только включить, выключить или удалить. То же доступно скриптам через [Debug API](../API.ru.md#auto-groups).
- **Импортированная группа, где сервер выбирают вручную, остаётся такой** после Save в её окне и сохраняет сервер по умолчанию. Раньше Save превращал её в авто-группу. Настроек автовыбора в её окне больше нет.
- **В авто-группу можно добавить группу автовыбора Направления из шаблона**, например `proxy-out-auto`: теперь она есть в списке при добавлении.

### Техническое / Внутреннее
- Контракт 1.1.272.
