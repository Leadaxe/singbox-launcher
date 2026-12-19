# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **Import rules for subscriptions.** A subscription's window has a new tab, **Import rules**: "if a node looks like this, replace a field, turn it off or turn it on". The rules run on every update of the subscription, so a fix no longer disappears when the provider sends the list again. Example: the provider forgot the server name — the rule "`server_port` equals `52006` → `tls.server_name` = your host" fixes all such nodes at once. The rule window shows which nodes a rule matches and what will change before you save it. The rules are the same as in L×Box and travel in backups both ways. Regular expressions do not support look-around and back-references: a rule from L×Box that uses them arrives, but is skipped and marked.
- **FakeIP hands out IPv6 addresses from `2001:2::/48`** instead of `fc00::/18`. Chrome and Edge treat `fc00::` addresses as a local network and blocked a site's images and scripts when the page came over a fake IPv4 address and the rest over a fake IPv6 one. A range you entered yourself stays as it is; the core forgets the old fake addresses once.
- **The settings of this computer no longer turn into a remote machine's settings.** If the local settings file carried a remote-machine mark (for example, copied from a machine's profile), Save in the Configurator wrote to the remote machines folder and failed with "Connect to this machine first", and `config.json` was built without the Clash API. The settings in `bin/wizard_states/` are now always this computer's; the mark is dropped on the next Save.
- **The MTU of an AmneziaWG server is no longer lowered.** A value from a link, a `.conf`, a `vpn://` profile or a subscription used to be replaced with 1280. Now it is used as written, for saved servers too; above 1360 the server gets a warning. A server without an MTU gets 1360 instead of 1280. Plain WireGuard is not affected. If an AmneziaWG server connects but no data goes through after the update, set its MTU to 1360, and if that does not help, to 1280.

### Technical / Internal
-

## RU
### Основное
- **Правила импорта для подписок.** В окне подписки появилась вкладка **«Правила импорта»**: «если узел такой — заменить поле, выключить или включить его». Правила срабатывают при каждом обновлении подписки, поэтому исправление больше не пропадает, когда провайдер присылает список заново. Пример: провайдер забыл имя сервера — правило «`server_port` равно `52006` → `tls.server_name` = ваш хост» исправит все такие узлы сразу. Окно правила до сохранения показывает, какие узлы оно затронет и что в них изменится. Правила те же, что в L×Box, и переносятся в бэкапе в обе стороны. Регулярные выражения не поддерживают просмотр вперёд и назад и обратные ссылки: правило из L×Box с ними приедет, но будет пропускаться с пометкой.
- **FakeIP раздаёт IPv6-адреса из `2001:2::/48`** вместо `fc00::/18`. Chrome и Edge считают адреса `fc00::` локальной сетью и блокировали картинки и скрипты сайта, если страница пришла по подменному IPv4-адресу, а остальное — по подменному IPv6. Свой диапазон, введённый вручную, остаётся как есть; ядро один раз забывает старые подменные адреса.
- **Настройки этого компьютера больше не превращаются в настройки удалённой машины.** Если в локальном файле настроек стояла пометка удалённой машины (например, файл скопировали из профиля машины), Save в Конфигураторе писал в каталог удалённых машин и падал с «Connect to this machine first», а `config.json` собирался без Clash API. Теперь настройки в `bin/wizard_states/` всегда считаются настройками этого компьютера; пометка уходит при следующем Save.
- **MTU сервера AmneziaWG больше не урезается.** Раньше значение из ссылки, `.conf`, профиля `vpn://` или подписки заменялось на 1280, теперь оно остаётся как написано, в том числе у сохранённых серверов; выше 1360 сервер получает предупреждение. Сервер без MTU получает 1360 вместо 1280. Обычный WireGuard не меняется. Если после обновления сервер AmneziaWG подключается, а данные не идут, поставьте ему MTU 1360, а если не поможет — 1280.

### Техническое / Внутреннее
-
