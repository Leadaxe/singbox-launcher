# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **Backup from L×Box.** A mixin that refers to a DNS server or a rule set of the Russian domains & IPs preset works after the backup is loaded: the preset has another name in the launcher, and the mixin used to point at a server that is not there.
- **The launcher shows what the service turned off.** The service does not let a config open SSH through Tailscale, run a program for the OpenConnect device check, set the system clock or start a Tor server until the administrator of the computer allows it. Until now only the log said so. Now there is a message on the Local tab and in the result of Deploy, with the command that allows it.
- **Linux: the launcher no longer exits because of the clipboard.** After a copy in the launcher, another program could ask for the clipboard and close its window before the answer; on X11 that ended the launcher ([#187](https://github.com/Leadaxe/singbox-launcher/issues/187)).
- **WARP over MASQUE: more addresses for Zero Trust.** The **Server** list has five lines for them, IPv6 too, each with the HTTP versions that work there. They open only with a Zero Trust registration.
- **macOS: the app is signed as a whole.** Releases carried only the signature of the program file, without the name of the app, and macOS might not tie the core to the launcher's **Local Network** permission. The signature has no Apple certificate, so the first start asks the same as before.

### Technical / Internal
- Contract 1.1.310: names of a paired preset in `mixins[]`, in the value and in the condition of the target.
- Debug API: `settings_refused` in the answers of `…/deploy` and `…/config/rebuild?deploy=1`.
- Daemon protocol stubs are taken in full from core 1.15.0-lx.1-rc.19.

## RU
### Основное
- **Копия из L×Box.** Миксин, который ссылается на DNS-сервер или набор правил пресета «Russian domains & IPs», работает после загрузки копии. В лаунчере этот пресет называется иначе, и миксин указывал на сервер, которого нет.
- **Лаунчер показывает, что выключила служба.** Служба не даёт конфигу открыть SSH через Tailscale, запустить свою программу проверки устройства OpenConnect, перевести системные часы или поднять сервер Tor, пока это не разрешит администратор компьютера. Раньше об этом говорил только журнал. Теперь есть сообщение на вкладке Local и в итоге Deploy, с командой, которая разрешает.
- **Linux: лаунчер больше не закрывается из-за буфера обмена.** После копирования в лаунчере другая программа могла запросить буфер и закрыть своё окно, не дождавшись ответа; на X11 это завершало лаунчер ([#187](https://github.com/Leadaxe/singbox-launcher/issues/187)).
- **WARP по MASQUE: больше адресов для Zero Trust.** В списке **Server** их пять строк, есть и IPv6; у каждой указано, какие версии HTTP там работают. Открываются они только с регистрацией Zero Trust.
- **macOS: приложение подписано целиком.** В выпусках подписан был только файл программы, без имени приложения, и macOS могла не связать ядро с разрешением лаунчера **Локальная сеть**. Сертификата Apple в подписи нет, поэтому при первом запуске система спросит то же, что и раньше.

### Техническое / Внутреннее
- Контракт 1.1.310: имена пресета-пары в `mixins[]`, в значении и в условии цели.
- Debug API: `settings_refused` в ответах `…/deploy` и `…/config/rebuild?deploy=1`.
- Стабы протокола демона целиком взяты из ядра 1.15.0-lx.1-rc.19.
