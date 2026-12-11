# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Before upgrading
- **Core 1.14.8-lx.53.** The launcher now downloads core `sing-box-lx 1.14.8-lx.53` (was 1.14.8-lx.52). The macOS and Windows service keeps its own copy of the core: on macOS it moves to lx.53 with Update on the Core tab of the service window, on Windows with Install or update service. Routers move with `lxd update` or the Update button of the machine.
- **Routers and other remote machines: group selections and the rule-set cache reset once.** The core of lx.53 works from its own folder, so the `cache.db` of a remote machine moves there and starts empty: the node picked by hand in a group goes back to the group's default once, and rule sets are read again. The macOS and Windows service of this computer is not affected: the launcher gives it the same `cache.db` as before.
- **A Tailscale node with its own `state_directory` may sign in again.** Only a node whose JSON sets `state_directory` by hand: the daemon now uses that path instead of moving the node into its own folder, and a relative path now counts from the core's folder. If such a node signed in with a one-time auth key, put a new key into the node. Nodes without `state_directory` keep their login.
- **Taildrop files you have not saved yet are not shown after the update.** Received files now go to the system temporary folder of the daemon (`/tmp/sing-box-lxd/taildrop` on macOS and routers, `C:\Windows\SystemTemp\sing-box-lxd\taildrop` on Windows), one folder per node; files received before the update stay in the old folder on the machine and no longer show in the node window. Save them before the update. On macOS and routers the temporary folder is emptied when the machine restarts, so a file not saved by then is lost: keep "Save received files to Downloads" on.
- **A daemon whose state directory is in a folder another user can write does not start on lx.53** (for example `sudo sing-box lxd` run from a home folder, or a USB disk writable by all), and `lxd update` does not roll this back: the control channel stays silent. Give the folder to root (`chown root <folder>`, `chmod go-w <folder>`) or run the daemon with another `--state-dir`. The default service folders on macOS, Windows, OpenWrt and Linux pass.

### Highlights
- **Core 1.14.8-lx.53** (base sing-box 1.14.8). No config changes are needed.
  - The `lxd` daemon no longer writes files to `/`: its core works from `<state dir>/core`. `daemon.json` is grouped by sections (`api`, `daemon`, `core`, `resources`, `tailscale`, `clients`, `commands`, `hooks`); the old flat file is read and rewritten by sections after the first core start, the old one is kept as `daemon.json.bak`.
  - Received Taildrop files under a root daemon belong to `nobody`. A folder another user can write turns off only the function that uses it, with a `WARN` in the daemon's log.
  - A core that does not close within 30 seconds ends the daemon, and the service starts it again with the last working config. Before, an apply hung and there was no tunnel until the service was restarted by hand.
  - WireGuard and AWG recover a dead path within about 15 seconds under constant traffic; closing a `tailscale` endpoint no longer hangs; UDP sessions from the tailnet close after `udp_timeout` (5 minutes by default).
- **Remote machine with a moved resource folder.** When `resources.dir` in the machine's `daemon.json` is set elsewhere (core lx.53), the launcher points rule sets there and uploads them there; it used to assume `<state dir>/resources`.
- **Service recipes for OpenWrt and systemd** (Service window → install from scratch) set the same restart and descriptor limits as the core's own installer: 10 exits within 10 minutes of a start stop the service; up to 1,000,000 open files.
- **Service window, Reference:** the `daemon.json` keys are named by sections for a daemon on lx.53 or newer (`api.listen`, `api.tls`, `api.secret`, `daemon.log.file`, `daemon.log.max_*`) and by their old names for an older one. Suggested commands: "Paste at the top level of daemon.json, not inside a section."
- **A deploy cut by a core that did not close** is reported as such. When the old core did not close in time and the daemon restarted, the Service window and the red dot on Configure say "The old core did not close within N s (apply); the daemon restarted with the last working config. The new config was not applied." instead of "the core rolled back". The launcher waits 45 s for a deploy instead of 30, so the daemon's own deadline (about 31 s) ends first.
- **Tailscale devices:** the orange cloud of a relayed path is drawn whole; its top used to be cut off (seen on Windows 10).
- **Node editor:** a JSON edit that was not applied is no longer lost silently. Save, Cancel, closing the window or leaving the JSON tab now asks: **Apply and save** (or **Apply JSON** when leaving the tab), **Discard changes** or **Cancel**. Invalid JSON shows the usual error and keeps the window open. The same question covers an Origin edit that was not regenerated.
- **Windows 11 24H2:** subscription requests carry the real Windows version and device model again. Both are read from the registry; on 24H2, which ships without wmic, they used to go out as `unknown`.

### Technical / Internal
-

## RU
### Перед обновлением
- **Ядро 1.14.8-lx.53.** Лаунчер теперь скачивает ядро `sing-box-lx 1.14.8-lx.53` (было 1.14.8-lx.52). Служба macOS и Windows держит свою копию ядра: на macOS она переходит на lx.53 кнопкой Update на вкладке Core окна службы, на Windows — через Install or update service. Роутеры — через `lxd update` или кнопку Update машины.
- **Роутеры и другие удалённые машины: выбор узлов в группах и кеш наборов правил один раз сбросятся.** Ядро lx.53 работает из своей папки, `cache.db` удалённой машины переезжает туда и начинается пустым: выбранный вручную узел группы один раз вернётся к узлу по умолчанию, наборы правил прочитаются заново. Служба macOS и Windows на этом компьютере не затронута: лаунчер отдаёт ей тот же `cache.db`, что и раньше.
- **Узлу Tailscale со своим `state_directory` может понадобиться новый вход.** Только узлу, у которого в JSON `state_directory` задан руками: демон теперь берёт этот путь, а не переносит узел в свою папку, а относительный путь считается от папки ядра. Если такой узел входил одноразовым ключом, впишите в узел новый ключ. Узлы без `state_directory` вход сохраняют.
- **Несохранённые файлы Taildrop после обновления не видны.** Входящие файлы теперь ложатся во временную папку системы демона (`/tmp/sing-box-lxd/taildrop` на macOS и роутерах, `C:\Windows\SystemTemp\sing-box-lxd\taildrop` на Windows), по папке на узел; файлы, принятые до обновления, остаются в старой папке на машине и в окне узла больше не показываются. Сохраните их до обновления. На macOS и роутерах временная папка очищается при перезагрузке машины, и несохранённый к тому времени файл пропадает: оставьте включённым «Save received files to Downloads».
- **Демон, чей каталог состояния лежит в папке, куда может писать другой пользователь, на lx.53 не стартует** (например, `sudo sing-box lxd`, запущенный из домашней папки, или USB-диск с записью для всех), и `lxd update` это не откатывает: канал управления молчит. Отдайте папку root (`chown root <папка>`, `chmod go-w <папка>`) или запустите демон с другим `--state-dir`. Папки служб по умолчанию на macOS, Windows, OpenWrt и Linux проверку проходят.

### Основное
- **Ядро 1.14.8-lx.53** (база sing-box 1.14.8). Правка конфига не нужна.
  - Демон `lxd` больше не пишет файлы в `/`: его ядро работает из `<state dir>/core`. `daemon.json` сгруппирован по секциям (`api`, `daemon`, `core`, `resources`, `tailscale`, `clients`, `commands`, `hooks`); старый плоский файл читается и после первого старта ядра переписывается по секциям, старый сохраняется как `daemon.json.bak`.
  - Файлы Taildrop, принятые под демоном от root, принадлежат `nobody`. Папка, куда может писать другой пользователь, выключает только ту функцию, которая ею пользуется, с `WARN` в журнале демона.
  - Ядро, которое не закрылось за 30 секунд, завершает демон, и служба поднимает его с последним рабочим конфигом. Раньше применение конфига зависало, и туннеля не было до ручного перезапуска службы.
  - WireGuard и AWG при постоянном трафике восстанавливают мёртвый путь примерно за 15 секунд; закрытие endpoint'а `tailscale` больше не виснет; UDP-сессии из tailnet закрываются после `udp_timeout` (по умолчанию 5 минут).
- **Удалённая машина с перенесённой папкой ресурсов.** Если в `daemon.json` машины `resources.dir` указывает в другое место (ядро lx.53), лаунчер ставит наборы правил туда и заливает их туда; раньше он считал, что папка — `<state dir>/resources`.
- **Рецепты службы для OpenWrt и systemd** (окно Service → установка с нуля) ставят те же лимиты перезапуска и дескрипторов, что и установщик ядра: 10 выходов в первые 10 минут после старта останавливают службу; до 1 000 000 открытых файлов.
- **Окно Service, Reference:** ключи `daemon.json` у демона на lx.53 и новее названы по секциям (`api.listen`, `api.tls`, `api.secret`, `daemon.log.file`, `daemon.log.max_*`), у старого — прежними именами. Suggested commands: «Вставьте на верхний уровень daemon.json, не внутрь секции».
- **Отправка конфига, оборванная незакрывшимся ядром,** так и называется. Если старое ядро не закрылось в срок и демон перезапустился, окно Service и красная точка на Configure пишут «Старое ядро не закрылось за N с (apply); демон перезапустился с последним рабочим конфигом. Новый конфиг не применён.» вместо «ядро откатилось». Лаунчер ждёт отправку 45 с вместо 30, чтобы раньше истёк собственный срок демона (около 31 с).
- **Устройства Tailscale:** оранжевое облако у пути через ретранслятор рисуется целиком; раньше у него срезало верх (замечено на Windows 10).
- **Окно узла:** неприменённая правка JSON больше не пропадает молча. Save, Cancel, закрытие окна и уход с вкладки JSON теперь спрашивают: **Apply and save** (при уходе с вкладки — **Apply JSON**), **Discard changes** или **Cancel**. Неверный JSON показывает обычную ошибку, окно остаётся открытым. Тот же вопрос задаётся о правке Origin без Regen.
- **Windows 11 24H2:** запросы подписок снова передают настоящую версию Windows и модель устройства. Обе читаются из реестра; на 24H2, где нет wmic, раньше уходило `unknown`.

### Техническое / Внутреннее
-
