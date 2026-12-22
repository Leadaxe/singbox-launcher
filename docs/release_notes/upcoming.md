# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- WARP MASQUE: a new node gets MTU 1300 instead of 1280 — at 1280 QUIC over IPv6 through WARP did not come up. Nodes you already have keep their MTU.
- An XHTTP node whose session id settings the core rejects (for example `Base62` with length 4) is now dropped from the subscription with a warning instead of stopping the whole config from starting.
- Subscription window: Cancel now discards edits of User-Agent and HWID; they used to stay and got written by the next Save.
- The node list no longer shows nodes of the previous group when you switch groups quickly on a slow machine; after a deploy that removed the group, the status line, filter chips and sorting follow the new group too.
- Remote: copying the share links of the whole list takes the nodes of the connected machine, not of this computer.
- Configurator: node counts next to sources no longer end up on the wrong rows after a source is deleted or moved.
- Debug API: a wrong port shows one error window instead of two.
- Closing the Logs window can no longer crash the app.
- The window no longer freezes in the classic engine while the VPN starts, stops or restarts, during **Rebuild config only**, when the log level is changed, and while subscriptions update from the keyboard (Cmd/Ctrl+U).
- The app no longer hangs for good when the core rejects more than 10 servers: the question whether to keep checking now appears and can be answered.
- When a start does not go through — the password prompt is cancelled, the config cannot be built — the Start button comes back at once instead of staying on "Starting…".
- "Starting…" stays for as long as the VPN is really starting, wherever the start came from (Start, **Rebuild & start sing-box**, the tray), and **Stop** cancels it.
- Quitting while the administrator password window is open closes the app at once, and the core does not start afterwards. The Portable switch and **Remove all data…** ask to stop the VPN first while it is still starting.
- A config change is no longer lost when it is saved while another config build is running.
- Debug API, classic engine: `/action/start` and `/action/stop` wait for the outcome and report the reason when the core did not start or stop.
- A cancelled restart no longer makes the core start again by itself after a later failure, and the core no longer comes up while the app is closing.
- **Switch to proxy mode**, **Start without IPv6** and a log level change no longer start the VPN on the old settings when the core rejects the new config.
- Debug API: when the core rejects the new config, the reply says `config_rebuilt: false` with the reason; it used to report success.
- Settings are no longer lost when the app changes several of them at once, for example when you tick a box while subscriptions update.
- A damaged settings file is no longer wiped: the app starts with default settings, tells you so in a window and keeps the old file next to the new one as `settings.json.bad`.
- When a setting cannot be saved, the app says so and the control goes back; it used to stay switched until the next start.
- The first update of a new subscription builds the config at once; it used to end with "no nodes parsed from any source" and work only on the second try.
- The result of a subscription update is honest: when no subscription answered, or the core rejected the new config, you see an error with the reason instead of a green "Subscriptions refreshed".
- A subscription that failed to update is tried again after 15 seconds, and if it still fails, every hour; it used to wait for its full update period, up to a day or more.
- Updating subscriptions by hand no longer switches **Auto-update subscriptions** back on after you switched it off.
- The order of remote machines, their ssh address and the auto-deploy box no longer reset by themselves when several parts of the app write the machine list at once.
- A failed attempt to pair a machine again no longer breaks its working connection.
- Rule sets no longer fail to download when the config is rebuilt at the same moment.
- The core downloaded for this computer is checked against the checksums of its release, as it already was for remote machines. On a mismatch it is not installed and the working core stays.
- A failed core installation no longer leaves the app without a core: the previous one comes back.
- Settings saved while subscriptions are updating are no longer lost. The same goes for servers you switch on or off at that moment, and for changes that several parts of the app make at once.
- Settings saved while the app checks servers one by one after the core rejected some of them are no longer rolled back when the check ends.
- Configurator: when you pick another saved state on **Local**, change the log level or save a Tailscale exit node while the window is open, it asks whether to reload the settings or keep its own; its Save used to bring the old settings back silently.
- Debug API: `POST /action/update-subs` answers with an error and the reason when the config could not be built after the update; it used to report success.
- OpenConnect: the certificate buttons find a server that lies in a folder with a name prefix; they used to answer "node is not found in the saved configuration" or could edit a server with the same name in another folder.
- Configurator: when the core rejects a chain or an auto group of your own, the **Final** tab turns it off and goes on; the check used to stop with an error.
- The list of servers turned off because the core rejected them names the folder or subscription each one comes from.
- Tailscale: **Save choice** no longer writes the exit node to your own server when the running node with that name comes from a subscription.
- The window no longer slows down or hangs when the installed core cannot start or does not answer: the core is asked once and in the background, the status shows “Core Status Checking...” meanwhile.
- Pairing a machine again no longer cuts it off if the app is closed or the disk fails halfway: the old keys stay until the new ones are recorded.
- The machine's file list no longer shows unfinished rule set downloads.
- The VPN starts from your own servers when the only subscription has never loaded; the build report warns about that subscription.
- Configurator: the **Final** tab now also names detours it removed and other build losses, the same as after Save.
- Configurator: a rule whose rule set is not downloaded is left out of the config, the same as when the VPN starts. For a remote machine, missing rule sets are downloaded before its config is built.
- A remote machine's config no longer keeps a rule aimed at a subscription node: the rule is left out, as on this computer.
- A config that has never been saved from the Configurator uses the template's final DNS server instead of the first one in the list.
- Configurator: Save no longer throws away servers that a subscription update brought while the window was open, and no longer switches back on the servers the core rejected in the meantime.
- Configurator: refreshing a subscription whose address you changed but have not saved no longer puts the servers of the new address under the old one.
- A subscription filter or server limit saved while the subscription is loading is applied at once, not at the next update.
- Remote: when you copy settings to a machine whose Configurator is open, it asks whether to reload them; its Save used to bring the old settings back.
- Remote, auto-deploy: new servers reach the machine even if another subscription of that machine fails or the machine was not ready at that moment; they used to wait for the next change. A failed subscription is tried again every hour.
- Windows: a subscription update, a changed setting or a newly built config is no longer lost when its file is being read at the same moment.
- Configurator: when a rule's target is a subscription node or no longer exists, the rule goes directly, and the **Final** tab now says so and names the old target; it used to change without a word.

### Technical / Internal
-

## RU
### Основное
- WARP MASQUE: mtu 1300 по умолчанию для новых узлов вместо 1280 — при 1280 QUIC по IPv6 через WARP не поднимался. У уже добавленных узлов mtu не меняется.
- XHTTP-узел с настройками идентификатора сессии, которые ядро отвергает (например, `Base62` с длиной 4), теперь отбрасывается из подписки с предупреждением, а не роняет запуск всего конфига.
- Окно подписки: Cancel отменяет правку User-Agent и HWID; раньше она оставалась и записывалась ближайшим сохранением.
- Список узлов больше не показывает узлы прежней группы, если быстро переключить группу на медленной машине; если группу убрал Deploy, строка статуса, чипы фильтра и сортировка тоже переходят на новую группу.
- Remote: копирование ссылок всего списка берёт узлы подключённой машины, а не этого компьютера.
- Конфигуратор: счётчики узлов больше не оказываются у чужих источников после удаления или перестановки.
- Debug API: при неверном порте окно ошибки появляется один раз, а не два.
- Закрытие окна логов больше не может уронить программу.
- Окно больше не замирает в классическом режиме при запуске, остановке и перезапуске VPN, при **Rebuild config only**, при смене уровня лога и при обновлении подписок с клавиатуры (Cmd/Ctrl+U).
- Программа больше не зависает навсегда, когда ядро отвергло больше 10 серверов: вопрос, продолжать ли проверку, появляется, и на него можно ответить.
- Если запуск не состоялся — отменён ввод пароля, не собрался конфиг, — кнопка Start возвращается сразу, а не висит на «Starting…».
- «Starting…» держится, пока VPN действительно запускается, откуда бы запуск ни пришёл (Start, **Rebuild & start sing-box**, трей), и **Stop** его отменяет.
- Выход при открытом окне пароля администратора закрывает программу сразу, и ядро после этого не запускается. Переключатель Portable и **Remove all data…** просят сначала остановить VPN, если он ещё запускается.
- Настройка, сохранённая во время другой сборки конфига, больше не теряется.
- Debug API, классический режим: `/action/start` и `/action/stop` ждут исхода и называют причину, если ядро не запустилось или не остановилось.
- Отменённый перезапуск больше не приводит к тому, что ядро само стартует ещё раз после следующего сбоя; во время закрытия программы ядро больше не поднимается.
- **Switch to proxy mode**, **Start without IPv6** и смена уровня лога больше не запускают VPN на старых настройках, если ядро отвергло новый конфиг.
- Debug API: если ядро отвергло новый конфиг, ответ — `config_rebuilt: false` с причиной; раньше сообщалось об успехе.
- Настройки больше не теряются, когда программа меняет несколько сразу, например если переключить галку во время обновления подписок.
- Повреждённый файл настроек больше не стирается: программа запускается с настройками по умолчанию, сообщает об этом окном, а старый файл остаётся рядом как `settings.json.bad`.
- Если настройку не удалось сохранить, программа об этом говорит и возвращает переключатель назад; раньше он оставался переключённым до следующего запуска.
- Первое обновление новой подписки сразу собирает конфиг; раньше оно заканчивалось ошибкой «no nodes parsed from any source» и срабатывало только со второго раза.
- Итог обновления подписок честный: если ни одна подписка не ответила или ядро не приняло новый конфиг, видна ошибка с причиной, а не зелёное «Subscriptions refreshed».
- Подписка, которая не обновилась, запрашивается ещё раз через 15 секунд, а если снова неудача — каждый час; раньше она ждала полный период обновления — сутки и больше.
- Ручное обновление больше не включает обратно **Auto-update subscriptions**, если вы его выключили.
- Порядок удалённых машин, их ssh-адрес и галка авто-деплоя больше не сбрасываются сами, когда список машин одновременно пишут несколько частей программы.
- Неудачная попытка сопрячь машину заново больше не ломает рабочее подключение к ней.
- Загрузка наборов правил больше не срывается, если в этот момент пересобирается конфиг.
- Ядро, скачанное для этого компьютера, сверяется с контрольными суммами релиза; для удалённых машин так было и раньше. Если сумма не совпала, оно не ставится, а рабочее ядро остаётся.
- Неудачная установка ядра больше не оставляет программу без ядра: возвращается прежнее.
- Настройки, сохранённые во время обновления подписок, больше не теряются. То же с серверами, которые вы включили или выключили в этот момент, и с правками, которые одновременно делают разные части программы.
- Настройки, сохранённые, пока программа по одному проверяет серверы после отказа ядра, больше не откатываются по окончании проверки.
- Конфигуратор: если при открытом окне выбрать другое сохранённое состояние на **Local**, сменить уровень лога или сохранить exit node Tailscale, окно спросит, перечитать настройки или оставить свои; раньше его Save молча возвращал прежние.
- Debug API: `POST /action/update-subs` отвечает ошибкой с причиной, если после обновления не собрался конфиг; раньше сообщалось об успехе.
- OpenConnect: кнопки правки сертификата находят сервер, который лежит в папке с префиксом имени; раньше они отвечали «node is not found in the saved configuration» или могли поправить сервер с тем же именем в другой папке.
- Конфигуратор: если ядро отвергло вашу цепочку или авто-группу, вкладка **Final** выключает её и продолжает; раньше проверка останавливалась с ошибкой.
- В списке серверов, выключенных после отказа ядра, видно, из какой папки или подписки каждый из них.
- Tailscale: **Save choice** больше не записывает exit node в ваш сервер, если работающий узел с таким именем пришёл из подписки.
- Окно больше не тормозит и не зависает, если установленное ядро не запускается или не отвечает: ядро спрашивают один раз и в фоне, а в статусе тем временем написано «Статус ядра: Проверка...».
- Повторное сопряжение машины больше не лишает связи с ней, если программу закрыли или диск отказал на полпути: старые ключи остаются, пока не записаны новые.
- В списке файлов машины больше не видно недокачанных наборов правил.
- VPN запускается на своих серверах, если единственная подписка ещё ни разу не загрузилась; о самой подписке предупреждает отчёт сборки.
- Конфигуратор: вкладка **Final** теперь называет и снятые detour, и другие потери сборки — те же, что после Save.
- Конфигуратор: правило, чей набор правил не скачан, не попадает в конфиг — так же, как при запуске VPN. Для удалённой машины недостающие наборы скачиваются до сборки её конфига.
- В конфиге удалённой машины больше не остаётся правило, нацеленное на узел подписки: оно пропускается, как на этом компьютере.
- Если Конфигуратор ещё ни разу не сохраняли, последним DNS-сервером становится указанный в шаблоне, а не первый в списке.
- Конфигуратор: Save больше не выбрасывает серверы, которые принесло обновление подписки, пока окно было открыто, и не включает обратно серверы, которые за это время отвергло ядро.
- Конфигуратор: обновление подписки, адрес которой вы сменили, но не сохранили, больше не кладёт серверы нового адреса под старый.
- Фильтр и лимит серверов, сохранённые во время загрузки подписки, действуют сразу, а не со следующего обновления.
- Remote: если скопировать настройки на машину, чей Конфигуратор открыт, он спросит, перечитать ли их; раньше его Save возвращал прежние.
- Remote, авто-деплой: новые серверы доезжают до машины, даже если другая её подписка не отвечает или машина в тот момент была не готова; раньше они ждали следующего изменения. Подписка с ошибкой опрашивается каждый час.
- Windows: обновление подписки, изменённая настройка и новый конфиг больше не теряются, если их файл в этот момент кто-то читает.
- Конфигуратор: если цель правила — узел подписки или её больше нет, правило идёт напрямую, и вкладка **Final** теперь говорит об этом и называет прежнюю цель; раньше замена происходила молча.

### Техническое / Внутреннее
-
