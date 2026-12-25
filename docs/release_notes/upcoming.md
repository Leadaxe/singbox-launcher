# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
-

### Technical / Internal
- A core 1.15 installed by hand, on this computer, in the service or on a machine, gets a config in its own form even when the config was built for another version: WARP servers, the TUN stack, rule sets the core downloads itself. Before a deploy the machine is always asked for its core version. When the service refuses a config, the server is looked up in the config that was sent.
- Rule sets the core downloads itself are written with `http_client` for core 1.15: with `download_detour` it stops at start, and `sing-box check` does not tell. `lx.wg.buffers` is not written for core `1.15.0-lx.1-rc.12` and newer.
- WireGuard on core `1.15.0-lx.1-rc.12` and newer: `allowed_ips` with all addresses of a single peer is no longer written, so the core does not warn about the deprecated key. Older cores get the key as before. Contract 1.1.268 (`default_when.omit`).

## RU
### Основное
-

### Техническое / Внутреннее
- Ядро 1.15, поставленное руками на компьютер, в службу или на машину, получает конфиг в своей форме, даже если он собран под другую версию: серверы WARP, стек TUN, наборы правил, которые качает само ядро. Перед отправкой у машины всегда спрашивается версия ядра. Если служба отклонила конфиг, сервер ищется в том конфиге, который ей отправлен.
- Наборы правил, которые качает само ядро, для ядра 1.15 пишутся с `http_client`: с `download_detour` оно останавливается при запуске, а `sing-box check` об этом молчит. `lx.wg.buffers` ядру `1.15.0-lx.1-rc.12` и новее не пишется.
- WireGuard на ядре `1.15.0-lx.1-rc.12` и новее: `allowed_ips` со всеми адресами у единственного пира больше не пишется, и ядро не предупреждает об устаревшем ключе. Старым ядрам ключ пишется как раньше. Контракт 1.1.268 (`default_when.omit`).
