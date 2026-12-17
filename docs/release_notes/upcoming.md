# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **FakeIP hands out IPv6 addresses from `2001:2::/48`** instead of `fc00::/18`. Chrome and Edge treat `fc00::` addresses as a local network and blocked a site's images and scripts when the page came over a fake IPv4 address and the rest over a fake IPv6 one. A range you entered yourself stays as it is; the core forgets the old fake addresses once.
- **The settings of this computer no longer turn into a remote machine's settings.** If the local settings file carried a remote-machine mark (for example, copied from a machine's profile), Save in the Configurator wrote to the remote machines folder and failed with "Connect to this machine first", and `config.json` was built without the Clash API. The settings in `bin/wizard_states/` are now always this computer's; the mark is dropped on the next Save.

### Technical / Internal
-

## RU
### Основное
- **FakeIP раздаёт IPv6-адреса из `2001:2::/48`** вместо `fc00::/18`. Chrome и Edge считают адреса `fc00::` локальной сетью и блокировали картинки и скрипты сайта, если страница пришла по подменному IPv4-адресу, а остальное — по подменному IPv6. Свой диапазон, введённый вручную, остаётся как есть; ядро один раз забывает старые подменные адреса.
- **Настройки этого компьютера больше не превращаются в настройки удалённой машины.** Если в локальном файле настроек стояла пометка удалённой машины (например, файл скопировали из профиля машины), Save в Конфигураторе писал в каталог удалённых машин и падал с «Connect to this machine first», а `config.json` собирался без Clash API. Теперь настройки в `bin/wizard_states/` всегда считаются настройками этого компьютера; пометка уходит при следующем Save.

### Техническое / Внутреннее
-
