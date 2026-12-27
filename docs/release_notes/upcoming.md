# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **A MASQUE server written in the form of core 1.15** (`"type": "masque-client"`) is accepted: paste its JSON, a whole config or a subscription. It is kept as written. A core older than `1.15.0-lx.1-rc.6` does not know this type: the server is left out, the rest works.
- **A pasted JSON server that connects through another one is added even without it.** If the text has no server named in `detour` or `handshake_detour`, the link is removed. If it is there, both are added and stay linked; for WARP this is the **Handshake detour** of the server window. Subscriptions work as before.

### Technical / Internal
- `POST /state/servers` answers with `links_removed` when a link was removed from the pasted JSON. Servers that vanished without a word are now added or named: a `detour` to a group is removed, a circle of `detour` links loses the one that closes it, and a server whose `detour` cannot be read is listed in `skipped`.

## RU
### Основное
- **Сервер MASQUE в форме ядра 1.15** (`"type": "masque-client"`) принимается: вставьте его JSON, целый конфиг или подписку. Хранится как написан. Ядро старше `1.15.0-lx.1-rc.6` такого типа не знает: сервер не попадёт в конфиг, остальное работает.
- **Сервер из вставленного JSON, который подключается через другой, добавляется и без него.** Если сервера, названного в `detour` или `handshake_detour`, в тексте нет, ссылка убирается. Если он там есть, добавляются оба и остаются связаны; у WARP это **Handshake detour** в окне сервера. Подписки работают как раньше.

### Техническое / Внутреннее
- `POST /state/servers` называет в `links_removed` ссылки, убранные из вставленного JSON. Серверы, которые раньше пропадали молча, теперь добавляются или названы: `detour` на группу убирается, у кольца из `detour` убирается ссылка, которая его замкнула, а сервер, чей `detour` не удалось прочитать, виден в `skipped`.
