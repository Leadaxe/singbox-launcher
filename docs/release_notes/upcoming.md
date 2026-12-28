# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **Core `sing-box-lx 1.14.11-lx.62`** (was lx.61). **Address check** on core 1.14 now also names the rule set the rule fired by and the other rule sets that hold the site. AmneziaWG servers with the `<c>` counter in `i1`–`i5` keep that line on core 1.14 too. The check of the config finds an error in an AmneziaWG server and names it. On OpenWrt the installer no longer unpacks the core into RAM.
- **WARP over WireGuard: the official format, a switch in the server window.** With it the server connects the way the Cloudflare app does. Off by default; needs core `1.15.0-lx.1-rc.15` or newer, on an older one the switch is inactive and says so. If WARP does not connect, turn it off.
- **A MASQUE server written in the form of core 1.15** (`"type": "masque-client"`) is accepted: paste its JSON, a whole config or a subscription. It is kept as written. A core older than `1.15.0-lx.1-rc.6` does not know this type: the server is left out, the rest works.
- **A pasted JSON server that connects through another one is added even without it.** If the text has no server named in `detour` or `handshake_detour`, the link is removed. If it is there, both are added and stay linked; for WARP this is the **Handshake detour** of the server window. Subscriptions work as before.
- **A folder or a subscription shown as one group can be the target of a rule and of a DNS server.** In the target window its row is picked like any other, the arrow on the left opens the servers of the folder. If you turn the group off or delete the folder while a rule, a DNS server or Default direction uses the group, the launcher asks where to send that traffic.
- **The target window is easier to read:** headings stand to the left of what can be picked, block-out, reject and drop share one line, and a subscription has an icon of its own.
- **macOS: the Configurator no longer gets lost behind the main window.** It opens a step lower and to the side, and when you return to the launcher from another program it comes to the front if the main window covers it.
- **Windows: a left click on the tray icon opens the launcher window,** the menu is on the right button. The left button used to open the menu too. **Open** in the menu now also brings back a minimized window.

### Technical / Internal
- `PATCH /state/servers` takes `warp_profile` (`true`, `false`, `null`); the answer has `warnings` when it is saved but will not work.
- `POST /state/servers` answers with `links_removed` when a link was removed from the pasted JSON. Servers that vanished without a word are now added or named: a `detour` to a group is removed, a circle of `detour` links loses the one that closes it, and a server whose `detour` cannot be read is listed in `skipped`.
- `GET /state/groups` lists the groups of folders and subscriptions too, with `replaces`. Taking such a group away (`PATCH … {"replace": null}`) or deleting its folder or subscription moves what led to it to `target`, by default to the main Direction; before, those rules were left without a target. The answer names them in `moved`.
- `GET /assistant/overview` has `sources`; every folder and subscription says its `rule_target`, the name for `outbound` of a rule, or `make_group`, the call that makes it one group.

## RU
### Основное
- **Ядро `sing-box-lx 1.14.11-lx.62`** (было lx.61). «Проверка адреса» на ядре 1.14 теперь называет и набор, по которому сработало правило, и другие наборы с этим сайтом. У серверов AmneziaWG со счётчиком `<c>` в `i1`–`i5` эта строка теперь остаётся и на ядре 1.14. Проверка конфига находит ошибку в сервере AmneziaWG и называет его. Установщик для OpenWrt больше не распаковывает ядро в оперативную память.
- **WARP по WireGuard: официальный формат, переключатель в окне сервера.** С ним сервер соединяется так же, как приложение Cloudflare. По умолчанию выключен; нужно ядро `1.15.0-lx.1-rc.15` или новее, на более старом переключатель неактивен и называет причину. Если WARP не подключается, выключите.
- **Сервер MASQUE в форме ядра 1.15** (`"type": "masque-client"`) принимается: вставьте его JSON, целый конфиг или подписку. Хранится как написан. Ядро старше `1.15.0-lx.1-rc.6` такого типа не знает: сервер не попадёт в конфиг, остальное работает.
- **Сервер из вставленного JSON, который подключается через другой, добавляется и без него.** Если сервера, названного в `detour` или `handshake_detour`, в тексте нет, ссылка убирается. Если он там есть, добавляются оба и остаются связаны; у WARP это **Handshake detour** в окне сервера. Подписки работают как раньше.
- **Папку или подписку, показанную одной группой, можно выбрать целью правила и DNS-сервера.** В окне выбора её строка нажимается, как любая другая, а стрелка слева раскрывает серверы папки. Если выключить группу или удалить папку, когда на группу ведёт правило, DNS-сервер или Default direction, лаунчер спросит, куда направить этот трафик.
- **Окно выбора цели легче читать:** заголовки стоят левее того, что можно выбрать, block-out, reject и drop собраны в одну строку, а у подписки свой значок.
- **macOS: Конфигуратор больше не теряется за главным окном.** Он открывается ступенькой ниже и в стороне, а при возвращении в лаунчер из другой программы встаёт вперёд, если главное окно его закрыло.
- **Windows: левая кнопка на значке возле часов открывает окно лаунчера,** меню — на правой. Раньше меню открывали обе. Пункт меню «Открыть» теперь разворачивает и свёрнутое окно.

### Техническое / Внутреннее
- `PATCH /state/servers` принимает `warp_profile` (`true`, `false`, `null`); в ответе есть `warnings`, если он сохранён, но не подействует.
- `POST /state/servers` называет в `links_removed` ссылки, убранные из вставленного JSON. Серверы, которые раньше пропадали молча, теперь добавляются или названы: `detour` на группу убирается, у кольца из `detour` убирается ссылка, которая его замкнула, а сервер, чей `detour` не удалось прочитать, виден в `skipped`.
- `GET /state/groups` показывает и группы папок и подписок, с полем `replaces`. Если такую группу снять (`PATCH … {"replace": null}`) или удалить её папку или подписку, всё, что на неё вело, переходит на `target`, по умолчанию на основное Направление; раньше такие правила оставались без цели. Ответ называет их в `moved`.
- В `GET /assistant/overview` есть `sources`; каждая папка и подписка называет `rule_target` — имя для `outbound` правила — или `make_group`, вызов, который сделает её одной группой.
