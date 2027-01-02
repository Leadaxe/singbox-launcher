# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **Linux/X11.** The launcher stays open if another app closes its clipboard request window before the launcher can reply.
- **Backup from L×Box.** A mixin that refers to a DNS server or a rule set of the Russian domains & IPs preset works after the backup is loaded: the preset has another name in the launcher, and the mixin used to point at a server that is not there.
- **The launcher shows what the service turned off.** The service does not let a config open SSH through Tailscale, run a program for the OpenConnect device check, set the system clock or start a Tor server until the administrator of the computer allows it. Until now only the log said so. Now there is a message on the Local tab and in the result of Deploy, with the command that allows it.

### Technical / Internal
- Contract 1.1.310: names of a paired preset in `mixins[]`, in the value and in the condition of the target.
- Debug API: `settings_refused` in the answers of `…/deploy` and `…/config/rebuild?deploy=1`.
- Daemon protocol stubs are taken in full from core 1.15.0-lx.1-rc.19.

## RU
### Основное
- **Linux/X11.** Лаунчер продолжает работать, если другое приложение закроет окно запроса буфера обмена до получения ответа.
- **Копия из L×Box.** Миксин, который ссылается на DNS-сервер или набор правил пресета «Russian domains & IPs», работает после загрузки копии. В лаунчере этот пресет называется иначе, и миксин указывал на сервер, которого нет.
- **Лаунчер показывает, что выключила служба.** Служба не даёт конфигу открыть SSH через Tailscale, запустить свою программу проверки устройства OpenConnect, перевести системные часы или поднять сервер Tor, пока это не разрешит администратор компьютера. Раньше об этом говорил только журнал. Теперь есть сообщение на вкладке Local и в итоге Deploy, с командой, которая разрешает.

### Техническое / Внутреннее
- Контракт 1.1.310: имена пресета-пары в `mixins[]`, в значении и в условии цели.
- Debug API: `settings_refused` в ответах `…/deploy` и `…/config/rebuild?deploy=1`.
- Стабы протокола демона целиком взяты из ядра 1.15.0-lx.1-rc.19.
