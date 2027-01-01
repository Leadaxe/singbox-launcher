# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **WARP over MASQUE: the HTTP version is next to the server and the port.** Auto, only HTTP/3 or only HTTP/2, for a ready server too; before, it was under **Advanced**, and a server in the form of core 1.15 did not have it. HTTP/2 does not work together with a handshake detour, and the window says so. The API field is `vhttp`. Servers you have do not change.
- **XHTTP servers with a session id of varying length, like `4-8`, are added.** Before, the launcher left them out, though they work in Xray: the core asks for longer ids. It now uses the longer part of the range, `6-8`; the server does not check the length.

### Technical / Internal
- Contract 1.1.305: `id_space.raised_code`, code `xhttp_session_length_raised`.

## RU
### Основное
- **WARP по MASQUE: версия HTTP рядом с сервером и портом.** Авто, только HTTP/3 или только HTTP/2, и у готового сервера тоже; раньше она была в **Дополнительно**, а у сервера в форме ядра 1.15 её не было. HTTP/2 не работает вместе с Handshake detour, окно об этом говорит. В API поле `vhttp`. Серверы, которые у вас есть, не меняются.
- **Серверы XHTTP с идентификатором сессии переменной длины, например `4-8`, добавляются.** Раньше лаунчер их отбрасывал, хотя в Xray они работают: ядру нужен идентификатор подлиннее. Теперь берётся длинная часть диапазона, `6-8`; сервер длину не проверяет.

### Техническое / Внутреннее
- Контракт 1.1.305: `id_space.raised_code`, код `xhttp_session_length_raised`.
