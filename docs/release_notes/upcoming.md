# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **FakeIP hands out IPv6 addresses from `2001:2::/48`** instead of `fc00::/18`. Chrome and Edge treat `fc00::` addresses as a local network and blocked a site's images and scripts when the page came over a fake IPv4 address and the rest over a fake IPv6 one. A range you entered yourself stays as it is; the core forgets the old fake addresses once.

### Technical / Internal
-

## RU
### Основное
- **FakeIP раздаёт IPv6-адреса из `2001:2::/48`** вместо `fc00::/18`. Chrome и Edge считают адреса `fc00::` локальной сетью и блокировали картинки и скрипты сайта, если страница пришла по подменному IPv4-адресу, а остальное — по подменному IPv6. Свой диапазон, введённый вручную, остаётся как есть; ядро один раз забывает старые подменные адреса.

### Техническое / Внутреннее
-
