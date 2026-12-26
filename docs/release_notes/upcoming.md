# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **On core 1.15, a WARP server without a key no longer keeps the new config from being applied.** Such a server, for example from JSON written by hand, is switched off with the reason, and the rest work. On core 1.14 it was already so.
- **Handshake detour of a WARP server with an IPv6 address** works on core `1.15.0-lx.1-rc.13` or newer, installed by hand; the server needs an IPv6 address of its own.

### Technical / Internal
- Contract 1.1.272.

## RU
### Основное
- **На ядре 1.15 сервер WARP без ключа больше не мешает применить новый конфиг.** Такой сервер, например из JSON, написанного руками, выключается с причиной, а остальные работают. На ядре 1.14 так было и раньше.
- **Handshake detour у сервера WARP с адресом IPv6** работает на ядре `1.15.0-lx.1-rc.13` или новее, поставленном руками; серверу нужен собственный адрес IPv6.

### Техническое / Внутреннее
- Контракт 1.1.272.
