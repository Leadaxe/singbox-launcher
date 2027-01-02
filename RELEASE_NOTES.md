# Release Notes

Полный черновик следующего релиза: [docs/release_notes/upcoming.md](docs/release_notes/upcoming.md) · последний релиз — [v2.5.6](docs/release_notes/2-5-6.md)

---

### Выжимка (RU) — v2.5.6

Выпуск после v2.5.5, **ядро `sing-box-lx 1.14.13-lx.66`** (было 1.14.12-lx.65), контракт 1.1.309 (был 1.1.304). **WARP:** новые списки адресов для WireGuard и MASQUE, версия HTTP рядом с сервером и портом, Handshake detour по UDP (нужно ядро 1.15). **Окно сервера:** адрес, порт и имя сайта можно вписать или выбрать из списка, у AmneziaWG выбирается протокол маскировки. **Tailscale за другим сервером:** прямые соединения тоже можно пустить через него (нужно ядро 1.15). **Исправлено:** серверы XHTTP с идентификатором сессии переменной длины добавляются, отпечаток сертификата, который ядро не принимает, больше не мешает запустить VPN. **Ядро 1.15 по выбору** теперь rc.19. Полный список: [2-5-6.md](docs/release_notes/2-5-6.md).

### Highlights (EN) — v2.5.6

A release after v2.5.5, **core `sing-box-lx 1.14.13-lx.66`** (was 1.14.12-lx.65), contract 1.1.309 (was 1.1.304). **WARP:** new lists of addresses for WireGuard and MASQUE, the HTTP version next to the server and the port, a handshake detour over UDP (needs core 1.15). **The window of a server:** the address, the port and the name of a website can be typed in or picked from a list, AmneziaWG has a choice of the masquerade protocol. **Tailscale behind another server:** direct connections can go through it too (needs core 1.15). **Fixed:** XHTTP servers with a session id of varying length are added, a certificate fingerprint the core does not accept no longer stops the VPN. **Core 1.15, if you choose it,** is now rc.19. Full list: [2-5-6.md](docs/release_notes/2-5-6.md).

### Выжимка (RU) — v2.5.5

Выпуск после v2.5.4, **ядро `sing-box-lx 1.14.12-lx.65`** (было 1.14.11-lx.62), контракт 1.1.304 (был 1.1.280). **Linux:** VPN снова запускается на Debian. **Подписки:** читается новая запись Xray, работают серверы с `headerType=http` и ссылки Hysteria с отпечатком сертификата. **Ядро:** WARP через WARP открывает сайты, VMess с TLS подключается к новым серверам Xray, TUN на Windows не портит данные на большой скорости. **WARP:** выбор сервера и порта, шлюзы NAT64 с другой страной выхода, до пяти серверов в «Авто». **Удалённая машина:** при отправке конфига виден каждый шаг. **WireGuard:** сервер, к которому пир подключается сам, работает без адреса. **Новое готовое правило** China internet segment. Полностью: [2-5-5.md](docs/release_notes/2-5-5.md).

### Highlights (EN) — v2.5.5

A release after v2.5.4, **core `sing-box-lx 1.14.12-lx.65`** (was 1.14.11-lx.62), contract 1.1.304 (was 1.1.280). **Linux:** the VPN starts on Debian again. **Subscriptions:** the new Xray form is read, servers with `headerType=http` and Hysteria links with the fingerprint of the certificate work. **Core:** WARP through WARP opens sites, VMess over TLS connects to new Xray servers, TUN on Windows does not corrupt data at high speed. **WARP:** a choice of the server and the port, NAT64 gateways with another exit country, up to five servers in Auto. **Remote machine:** a deploy shows each of its steps. **WireGuard:** a server the peer connects to works without an address. **A new ready-made rule,** China internet segment. Full list: [2-5-5.md](docs/release_notes/2-5-5.md).

### Выжимка (RU) — v2.5.4

Выпуск после v2.5.3, **ядро `sing-box-lx 1.14.11-lx.62`** (было lx.61), контракт 1.1.280 (был 1.1.277). **Папку или подписку, показанную одной группой,** можно выбрать целью правила и DNS-сервера. **Вставленный JSON-сервер, который подключается через другой,** больше не теряется. **Ядро 1.15 по выбору** теперь rc.15: с ним WARP может соединяться в официальном формате Cloudflare (выключено по умолчанию), а WireGuard и WARP быстрее пробуют другой порт. **Windows:** левая кнопка на значке возле часов открывает окно. Полный список: [2-5-4.md](docs/release_notes/2-5-4.md).

### Highlights (EN) — v2.5.4

A release after v2.5.3, **core `sing-box-lx 1.14.11-lx.62`** (was lx.61), contract 1.1.280 (was 1.1.277). **A folder or a subscription shown as one group** can be the target of a rule and of a DNS server. **A pasted JSON server that connects through another one** is no longer lost. **Core 1.15, if you choose it,** is now rc.15: WARP can connect in the official Cloudflare format (off by default), WireGuard and WARP try another port sooner. **Windows:** a left click on the tray icon opens the window. Full list: [2-5-4.md](docs/release_notes/2-5-4.md).

### Выжимка (RU) — v2.5.3

Выпуск после v2.5.2, **ядро прежнее, `sing-box-lx 1.14.11-lx.61`**, контракт 1.1.277 (был 1.1.276). **WARP по MASQUE:** новый сервер получает имя сайта, привычного в вашей стране, автоматическая настройка пробует до 15 серверов вместо 10. **AI-чат:** свой адрес модели можно подключить без ключа. **Исправлено:** кнопки внизу окна сервера больше не уходят за край низкого экрана. Полный список: [2-5-3.md](docs/release_notes/2-5-3.md).

### Highlights (EN) — v2.5.3

A release after v2.5.2, **core `sing-box-lx 1.14.11-lx.61`, as before**, contract 1.1.277 (was 1.1.276). **WARP over MASQUE:** a new server gets the name of a website usual in your country, the automatic setup tries up to 15 servers instead of 10. **AI chat:** a custom address of a model works without a key. **Fixed:** the buttons at the bottom of a server window no longer go below the edge of a low screen. Full list: [2-5-3.md](docs/release_notes/2-5-3.md).

### Выжимка (RU) — v2.5.2

Выпуск после v2.5.1, **ядро прежнее, `sing-box-lx 1.14.11-lx.61`**, контракт 1.1.276 (был 1.1.271). **AI-чат и Debug API** теперь меняют то же, что вы меняете в окнах: настройки Конфигуратора, правила, Направления, серверы, подписки, папки, цепочки, WARP, — на этом компьютере и на подключённой машине; правка, которую ядро не примет, получает отказ до сохранения. **Проверьте свои настройки:** лицензия WARP+ и таймауты MASQUE в окне Get WARP могли пропасть. **Ядро 1.15** можно попробовать на этом компьютере, на свой страх и риск. Полный список: [2-5-2.md](docs/release_notes/2-5-2.md).

### Highlights (EN) — v2.5.2

A release after v2.5.1, **core `sing-box-lx 1.14.11-lx.61`, as before**, contract 1.1.276 (was 1.1.271). **The AI chat and the Debug API** now change what you change in the windows: settings of the Configurator, rules, Directions, servers, subscriptions, folders, chains, WARP, on this computer and on a connected machine; a change the core would reject is refused before it is saved. **Check your settings:** the WARP+ license and the MASQUE timeouts entered in Get WARP could be lost. **Core 1.15** can be tried on this computer, at your own risk. Full list: [2-5-2.md](docs/release_notes/2-5-2.md).

### Выжимка (RU) — v2.5.1

Выпуск после v2.5.0, **ядро `sing-box-lx 1.14.11-lx.61`** (было lx.60), контракт 1.1.271 (был 1.1.265). **Новый вид:** главный экран, настройки блоками, одинаковые строки списков, линейные значки; окна помещаются на небольшой экран. **Чаты** — своя вкладка: чат «L×Box», где отвечает человек, и несколько разговоров с AI сразу. **Диагностика** — одно окно со списком инструментов: «Проверка адреса», «Через какой сервер открывается» и другие. **Настройки Конфигуратора** в русском интерфейсе переведены. **Запуск:** сервер, который не принимает ядро, больше не мешает включить VPN, а настройки, сохранённые перед закрытием, применяются при следующем запуске. **Процессор:** вкладка «Удалённые» и закрытый Конфигуратор его больше не занимают. **HTTPS-прокси** добавляется ссылкой `https://адрес:порт`, а `.conf` с несколькими строками `Address` читается целиком. Полный список — [2-5-1.md](docs/release_notes/2-5-1.md).

### Highlights (EN) — v2.5.1

A release after v2.5.0, **core `sing-box-lx 1.14.11-lx.61`** (was lx.60), contract 1.1.271 (was 1.1.265). **A new look:** the main screen, settings in blocks, one kind of row in all lists, line icons; windows fit a small screen. **Chats** is a tab of its own: the L×Box chat, where a person answers, and several AI conversations at once. **Diagnostics** is one window with a list of tools: **Address check**, **Which server opens it** and others. **Settings of the Configurator** are translated in the Russian interface. **Start:** a server the core rejects no longer blocks the VPN, and settings saved before the launcher was closed are applied at the next start. **Processor:** the Remote tab and a closed Configurator no longer keep it busy. **An HTTPS proxy** is added by a link `https://host:port`, and a `.conf` with several `Address` lines is read in full. Full list: [2-5-1.md](docs/release_notes/2-5-1.md).

### Выжимка (RU) — v2.5.0

Большой выпуск после v2.4.12, **ядро `sing-box-lx 1.14.10-lx.60`** (было lx.59), контракт 1.1.265 (был 1.1.246). **AI-чат:** напишите, что не работает или что настроить, — AI-помощь проверит и изменит настройки, на этом компьютере и на подключённых машинах; каждое действие видно, **Откатить всё** возвращает настройки этого компьютера. Нужен промокод или свой ключ: Google либо любой сервис с API формата OpenAI. **Миксины:** ваши правки готового конфига, применяются последними при каждой сборке. **Запуск и остановка VPN** не подвешивают окно, а настройки, которые отвергло ядро, не запускают VPN незаметно на прежних. **Круг из серверов** и недопустимая ссылка называются при сохранении. Как чат обращается с данными — [Политика работы с ИИ](docs/AI_POLICY.ru.md). Полностью — [docs/release_notes/2-5-0.md](docs/release_notes/2-5-0.md).

### Highlights (EN) — v2.5.0

A big release after v2.4.12, **core `sing-box-lx 1.14.10-lx.60`** (was lx.59), contract 1.1.265 (was 1.1.246). **AI chat:** write what does not work or what to set up, and the assistant checks and changes the settings, on this computer and on connected machines; every action is visible, **Undo all** brings back the settings of this computer. It needs a promo code or your own key: Google or any service with an API of the OpenAI format. **Mixins:** your own edits of the finished config, applied last on every build. **Starting and stopping the VPN** no longer freeze the window, and settings the core rejected do not quietly start the VPN on the old ones. **A ring of servers** and a link that is not allowed are named when you save. How the chat treats your data — [AI Policy](docs/AI_POLICY.md). Full notes — [docs/release_notes/2-5-0.md](docs/release_notes/2-5-0.md).

### Выжимка (RU) — v2.4.12

Патч после v2.4.11, **ядро `sing-box-lx 1.14.10-lx.59`** (было lx.56), контракт 1.1.246 (был 1.1.225). **Правила ссылкой:** Copy as link и Paste rules на вкладке Rules, с предпросмотром перед импортом. **Правила импорта подписки:** замена поля, выключение и включение узлов при каждом обновлении. **Запуск:** если ядро не стартовало, сразу видна его ошибка, без трёх перезапусков; на Windows без IPv6 окно предлагает Start without IPv6. **Правило и DNS-сервер через сервер из папки**, у каждого сервера своё имя, **Дублировать** сервер и папку (копия называется «X #2»), новые строки подсвечиваются, импорт бэкапа не путает одноимённые серверы. **Балансировка** держит весь сайт на одном узле. MTU AmneziaWG больше не урезается, заголовки XHTTP не теряются, FakeIP раздаёт IPv6 из `2001:2::/48`. Полностью — [docs/release_notes/2-4-12.md](docs/release_notes/2-4-12.md).

### Highlights (EN) — v2.4.12

A patch release after v2.4.11, **core `sing-box-lx 1.14.10-lx.59`** (was lx.56), contract 1.1.246 (was 1.1.225). **Rules as a link:** Copy as link and Paste rules on the Rules tab, with a preview before import. **Subscription import rules:** replace a field, turn nodes off or on at every update. **Start:** when the core does not start, its own error shows at once, without three restarts; on Windows without IPv6 a window offers Start without IPv6. **A rule and a DNS server can go through a server in a folder**, every server has its own name, **Duplicate** for a server and a folder (the copy is named "X #2"), new rows light up, a backup import no longer mixes up servers with the same name. **Load balance** keeps a whole site on one node. The AmneziaWG MTU is no longer lowered, XHTTP headers are no longer lost, FakeIP hands out IPv6 from `2001:2::/48`. Full notes — [docs/release_notes/2-4-12.md](docs/release_notes/2-4-12.md).

### Выжимка (RU) — v2.4.11

Патч после v2.4.10, **ядро `sing-box-lx 1.14.9-lx.56`** (было lx.54), контракт 1.1.225 (был 1.1.220). **Ядро:** сертификат OpenVPN из файла с переводами строк Windows больше не мешает старту, старт не виснет на ленивых WireGuard/AWG-узлах в автогруппе, полузакрытые TCP-соединения не копятся в памяти, около 30 исправлений из основного sing-box. **DNS:** сервер из DNS-группы выключается галкой, группа без включённых серверов помечена ⚠ и в конфиг не попадает. **Направления:** detour, который оставил бы главное Направление без серверов, не сохраняется; предупреждение про опустевшее Направление честно говорит, что трафик заблокирован или идёт напрямую. Полностью — [docs/release_notes/2-4-11.md](docs/release_notes/2-4-11.md).

### Highlights (EN) — v2.4.11

A patch release after v2.4.10, **core `sing-box-lx 1.14.9-lx.56`** (was lx.54), contract 1.1.225 (was 1.1.220). **Core:** an OpenVPN certificate from a file with Windows line endings no longer stops the start, the start no longer hangs on lazy WireGuard/AWG nodes in an auto group, half-closed TCP connections no longer pile up in memory, about 30 fixes from upstream sing-box. **DNS:** a server in a DNS group can be turned off with its check; a group with no enabled servers is marked ⚠ and left out of the config. **Directions:** a detour that would leave the main Direction without servers is refused on Save; the warning about an emptied Direction says plainly that the traffic is blocked or goes directly. Full notes — [docs/release_notes/2-4-11.md](docs/release_notes/2-4-11.md).

### Выжимка (RU) — v2.4.10

Патч после v2.4.9, ядро `sing-box-lx 1.14.9-lx.54` то же, контракт 1.1.220 (был 1.1.214). **IPv6 больше не отрезан по умолчанию:** у туннеля есть IPv6-адрес, общие стратегии DNS и resolve — «Not set (default)», «IPv4 only» теперь галка в пресетах российского трафика и игр (включена), а **версию IP можно задать у своего правила** («IP version» на вкладке DNS). «Resolve strategy» переехала в пресет Traffic Processing. **Пресет «Tg => ipv6»** ведёт Telegram по IPv6 через выбранное Направление — там, где по IPv4 он через WARP не отвечает. **Одно правило может держать несколько правил ядра** (массив на вкладке JSON, часть с `@outbound` идёт в Direction правила). **Выбор цели открывается окном с поиском**, Направления в нём — в порядке вкладки Directions. **Папки:** имя при создании, Rename…, Duplicate… с серверами. У готового узла **Tailscale** в настройках появилась галка «Accept routes advertised by other nodes». **Порядок удалённых машин** задаётся перетаскиванием. Настройки версии IP переводятся при первом запуске сами, подробности — в разделе «Что изменится после обновления». Полностью — [docs/release_notes/2-4-10.md](docs/release_notes/2-4-10.md).

### Highlights (EN) — v2.4.10

A patch release after v2.4.9, core `sing-box-lx 1.14.9-lx.54` unchanged, contract 1.1.220 (was 1.1.214). **IPv6 is no longer cut off by default:** the tunnel has an IPv6 address, the shared DNS and resolve strategies are "Not set (default)", "IPv4 only" is now an option in the presets for Russian traffic and games (on), and **a rule of your own can set its IP version** ("IP version" on the DNS tab). "Resolve strategy" moved into the Traffic Processing preset. **Preset "Tg => ipv6"** sends Telegram over IPv6 through the chosen Direction — for WARP, where it does not answer over IPv4. **One rule can hold several core rules** (an array on the JSON tab; a part with `@outbound` goes to the rule's Direction). **Target pickers open as a window with search**, with Directions in the order of the Directions tab. **Folders:** a name on creation, Rename…, Duplicate… with servers. An existing **Tailscale** node gets the "Accept routes advertised by other nodes" check in its Settings. **Order of remote machines** is set by dragging. IP version settings are converted on the first start; see "Migration notes". Full notes — [docs/release_notes/2-4-10.md](docs/release_notes/2-4-10.md).

### Выжимка (RU) — v2.4.9

Патч после v2.4.8, ядро `sing-box-lx 1.14.9-lx.54` (было 1.14.8-lx.52, база sing-box 1.14.9), контракт 1.1.214. **Демон lxd** работает из своей папки и сам называет, что выключил из-за непригодной папки: строки в окне Service, причина выключенного Taildrop в окне узла, красная точка у машины. **REALITY** — версия клиента на узле (`tls.reality.client_version`). **Отчёт AdGuard VPN**, вставленный целиком, даёт сервер TrustTunnel. **Detour из папки**, крутящийся индикатор и «Overdue» в строке Next check авто-группы, неприменённая правка JSON узла больше не теряется, Windows 11 24H2 снова передаёт версию системы в запросах подписок. Перед обновлением прочитайте раздел «Перед обновлением»: выбор узлов в группах на роутерах сбрасывается один раз, несохранённые файлы Taildrop не видны. Полностью — [docs/release_notes/2-4-9.md](docs/release_notes/2-4-9.md).

### Highlights (EN) — v2.4.9

A patch release after v2.4.8, core `sing-box-lx 1.14.9-lx.54` (was 1.14.8-lx.52, base sing-box 1.14.9), contract 1.1.214. **The lxd daemon** works from its own folder and names what it turned off because of an unusable folder: lines in the Service window, the reason for Taildrop being off in the node window, a red dot on the machine. **REALITY** client version per node (`tls.reality.client_version`). **An AdGuard VPN report** pasted whole becomes a TrustTunnel server. **Detour from a folder**, a spinner and "Overdue" in the auto group's Next check line, an unapplied node JSON edit is no longer lost, Windows 11 24H2 sends the system version in subscription requests again. Read "Before upgrading" first: group selections on routers reset once, unsaved Taildrop files are not shown. Full notes — [docs/release_notes/2-4-9.md](docs/release_notes/2-4-9.md).

### Выжимка (RU) — v2.4.8

Патч после v2.4.7, ядро `sing-box-lx 1.14.8-lx.52` (было 1.14.7-lx.46, база sing-box 1.14.8), контракт 1.1.204. **Группа fastest** уходит с мёртвого узла за одну пробу, а не через минуты; ошибка соединения даёт вторую попытку через другой узел и штраф вместо «узел мёртв». **Неотвеченный DNS-запрос** по UDP повторяется через 1, 2 и 4 с, а не ждёт 10 с. Испорченное состояние одного Tailscale-узла больше не роняет ядро; uTLS-отпечаток Chrome без `h2` не шлёт ALPS с `h2`; masque с неприменимыми ключами `tls` (`utls`, `reality`, `ech` и др.) больше не роняет ядро. **Tailscale под демоном:** состояние узлов держит демон, папки удалённых узлов убираются; **каждый Tailscale-узел под демоном один раз попросит вход** на всех системах. Группы больше 10 узлов показываются целиком на новом ядре. **Вставка sing-box документа с detour** больше не теряет цель (L×Box #242). Шум Xray у WireGuard-узла переносится в поля AmneziaWG. **Окно авто-группы** показывает последнюю и следующую проверку, задержки и штрафы участников; узел REALITY с ML-DSA-65 получает предупреждение, что эта подпись не проверяется. **Бэкап L×Box** больше не выключает правило «Private IPs» (трафик в локальную сеть шёл через прокси); у Cloudflare DNS появился выбор выхода, как у Google DNS. **Автообновление подписок и наборов правил** сообщает о себе синей строкой с крестиком, только когда что-то изменилось; 🔄 больше не синеет, если загрузка не удалась или список тот же. **Служба macOS обновляет ядро сама** — кнопка «Обновить» на вкладке Core (после одной переустановки службы); балансер больше не теряет слот пула посреди проверки. Известное ограничение: в classic-режиме на macOS каталоги удалённых Tailscale-узлов пока не удаляются. Полностью — [docs/release_notes/2-4-8.md](docs/release_notes/2-4-8.md).

### Highlights (EN) — v2.4.8

A patch release after v2.4.7, core `sing-box-lx 1.14.8-lx.52` (was 1.14.7-lx.46, base sing-box 1.14.8), contract 1.1.204. **A fastest group** leaves a dead node within one probe instead of minutes; a failed connection gets a second attempt through another node and a penalty instead of marking the node dead. **An unanswered DNS query** over UDP is retried after 1, 2 and 4 s instead of waiting 10 s. A corrupt state of one Tailscale node no longer stops the core; a Chrome uTLS fingerprint without `h2` no longer sends ALPS for `h2`; masque with `tls` keys it does not apply (`utls`, `reality`, `ech` and others) no longer stops the core. **Tailscale under the daemon:** the daemon keeps the node state and removes the folders of deleted nodes; **every Tailscale node under the daemon asks for a login once** on every system. Groups of more than 10 nodes show in full on the new core. **Pasting a sing-box document with a detour** no longer loses the target (L×Box #242). Xray noise on WireGuard nodes becomes AmneziaWG fields. **The auto group window** shows the last and next check, member delays and penalties; a REALITY node with ML-DSA-65 gets a warning that this signature is not checked. **An L×Box backup** no longer switches off the "Private IPs" rule (local network traffic went through the proxy); Cloudflare DNS gets the outbound choice, like Google DNS. **Automatic subscription and rule-set updates** report themselves with a blue line with a close button, only when something changed; 🔄 no longer turns blue when the download failed or the list is the same. **The macOS service updates its core itself** — the Update button on the Core tab (after one reinstall of the service); a balancer no longer loses a pool slot mid-check. Known limitation: in macOS classic mode the state directories of deleted Tailscale nodes are not removed yet. Full notes — [docs/release_notes/2-4-8.md](docs/release_notes/2-4-8.md).

### Выжимка (RU) — v2.4.7

Патч после v2.4.6, ядро `sing-box-lx 1.14.7-lx.46` (было 1.14.6-lx.42, база sing-box 1.14.7), контракт 1.1.201. **Авто-группы, собранные вручную:** члены — ссылки на узлы, папки, подписки и Направления, порядок — приоритет в failover; у папки и подписки — фильтр узлов по имени; окно группы — вкладки Settings и Members. **Удаление Направления и группы** спрашивает и переводит правила, маршрут по умолчанию и DNS на одну цель (по умолчанию vpn-1). **Правило без цели не входит в конфиг**, как в L×Box, и видно в отчёте сборки. **Network Quality** — новая вкладка Diagnostics, по умолчанию по правилам маршрутизации (RPM там на 21–38 % ниже, чем через узел, — это ожидаемо). Диагностика группы называет узел, через который прошёл запрос; история проверок; задержки остаются за своей группой. Инструкция замены ядра на удалённой машине: команда для cmd на Windows, OK после проверки, версия и состояние службы после замены. Outbound network interface пишется в конфиг только при выключенном автоопределении интерфейса — как и показывает экран Settings. **Clear DNS cache** работает в daemon-режиме и у удалённой машины (#158). **Старые маки:** Intel — с macOS 10.13 (legacy-сборки лаунчера и ядра, без naive), Apple Silicon — с macOS 13 (#162). DNS hijack ловит и порт 53 — DNS-правила работают при выключенном sniff. **Сервер как цель:** правило и DNS-сервер могут идти через конкретный корневой сервер, Tailscale-узел, цепочку или авто-группу — раздел Servers в списке целей. Полностью — [docs/release_notes/2-4-7.md](docs/release_notes/2-4-7.md).

### Highlights (EN) — v2.4.7

A patch release after v2.4.6, core `sing-box-lx 1.14.7-lx.46` (was 1.14.6-lx.42, base sing-box 1.14.7), contract 1.1.201. **Auto groups you build yourself:** members are links to nodes, folders, subscriptions and Directions; their order is the failover priority; a folder or subscription member can filter its nodes by name; the group window has Settings and Members tabs. **Deleting a Direction or a group** asks first and moves rules, the default route and DNS to one target (vpn-1 by default). **A rule whose target is gone is left out**, as in L×Box, and listed in the build report. **Network Quality** — a new Diagnostics tab, by the routing rules by default (RPM there is 21–38 % lower than through a node, as expected). Group diagnostics name the node the request went through; history of checks; delays stay with their group. Replacing the core on a remote machine: a cmd command on Windows, OK after the check, the version and service state after the swap. The Outbound network interface goes into the config only with interface auto-detection off — as the Settings screen shows. **Clear DNS cache** works in daemon mode and for a remote machine (#158). **Older Macs:** Intel from macOS 10.13 (legacy launcher and core builds, no naive), Apple Silicon from macOS 13 (#162). DNS hijack also catches port 53 — DNS rules work with sniffing off. **A server as a target:** a rule or a DNS server can go through a root server, Tailscale node, chain or auto group — the Servers section of the target list. Full notes — [docs/release_notes/2-4-7.md](docs/release_notes/2-4-7.md).

### Выжимка (RU) — v2.4.6

Патч после v2.4.5, ядро `sing-box-lx 1.14.6-lx.42` (было 1.14.4-lx.37), контракт 1.1.190. **Режимы автовыбора как в ядре:** fastest node, load balance pool, hold until failure и новый **priority failover** — первый ответивший узел списка с возвратом наверх, последний — резерв. **Окно Diagnostics** для каждого ядра: URL check по правилам маршрутизации с правкой заголовков и STUN — в том числе по правилам, со стадиями маршрута, со списком серверов. **Диагностика узла** с STUN через узел. **WARP одной кнопкой** на пустом Sources. **Счётчики правил** во вкладке By rule. **OpenConnect:** ошибка сертификата чинится кнопкой, Fetch from server, вкладка Network. **Большие подписки** грузятся и собираются вдвое быстрее, Servers не тормозит под Ping all. `state.json` v10 и бэкап `lx_backup: 4` старые версии не читают; прежнее состояние остаётся как `state.json.v9.bak`. Полностью — [docs/release_notes/2-4-6.md](docs/release_notes/2-4-6.md).

### Highlights (EN) — v2.4.6

A patch release after v2.4.5, core `sing-box-lx 1.14.6-lx.42` (was 1.14.4-lx.37), contract 1.1.190. **Auto-select modes named as in the core:** fastest node, load balance pool, hold until failure and the new **priority failover** — the first node of the list that answers, going back up once the nodes above recover; the last is the reserve. **A Diagnostics window** per core: URL check by the routing rules with editable headers, and STUN — also by the routing rules, with route stages and a server list. **Node diagnostics** with STUN through the node. **WARP in one press** on an empty Sources list. **Rule match counts** on the By rule tab. **OpenConnect:** a certificate error is fixed with a button, Fetch from server, a Network tab. **Large subscriptions** load and build about twice as fast, Servers stays smooth during Ping all. `state.json` v10 and backup `lx_backup: 4` are not read by older versions; the previous state is kept as `state.json.v9.bak`. Full notes — [docs/release_notes/2-4-6.md](docs/release_notes/2-4-6.md).

### Выжимка (RU) — v2.4.5

Патч после v2.4.4, ядро `sing-box-lx 1.14.4-lx.37` (было 1.14.4-lx.35), контракт 1.1.184. **Цепочки под новое ядро:** узел внутри цепочки ходит её путём везде, без копий; кольцо или конфликт цепочек редактор не даёт сохранить и подсказывает, что скопировать, сборка такую цепочку исключает, а вкладка ядра показывает баннер «Цепочка не собрана» с кнопкой перехода в редактор. **JSON узла в окне Info** — как его исполняет ядро, с переключателем на форму конфига. **Пул round_robin** показывает карантин, счётчики и заморозку. **Правило из условий:** вместо выбора одного типа правило собирается из условий — домены и наборы, порт, источник, процесс, протокол, сеть, входящий, Wi-Fi — связанных «И», плюс группы «all of / any of» с «Not». Теги наборов — имя правила и имя файла набора (`Ai:geosite-google`), свои домены — `Ai`. DNS-опции идут по дереву условий, ⚠ — если DNS их не видит. `state.json` v9 и бэкап `lx_backup: 3` старые версии не читают; прежнее состояние остаётся рядом как `state.json.v8.bak`. Бэкап нового формата читает LxBox с контрактом 1.1.181.

### Highlights (EN) — v2.4.5

A patch release after v2.4.4, core `sing-box-lx 1.14.4-lx.37` (was 1.14.4-lx.35), contract 1.1.184. **Hop chains for the new core:** a node inside a chain goes the chain's path everywhere, without copies; a ring or conflict of chains cannot be saved in the editor, which says what to copy, the build leaves such a chain out, and the Core tab shows a "Hop chain is not built" banner with a button to its editor. **Node JSON in the Info window** — as the core runs it, with a switch to the config form. **The round_robin pool** shows quarantine, counters and the freeze. **Rules built from conditions:** instead of picking one type, a rule is a stack of conditions — domains and rule sets, port, source, process, protocol, network, inbound, Wi-Fi — joined by AND, plus "all of / any of" groups with "Not". Rule-set tags are the rule name plus the set file name (`Ai:geosite-google`), your own domains `Ai`. DNS options follow the condition tree, with ⚠ when DNS cannot see them. `state.json` v9 and backup `lx_backup: 3` are not read by older versions; the previous state is kept as `state.json.v8.bak`. A new-format backup is read by LxBox with contract 1.1.181.

### Выжимка (RU) — v2.4.4

Патч после v2.4.3, ядро `sing-box-lx 1.14.4-lx.35` (без изменений), контракт 1.1.176. **TrustTunnel:** ссылки `tt://` читаются и пишутся, ссылка с одним адресом подписки и адрес подписки TrustTunnel становятся подпиской, в Add server — тип TrustTunnel с формой. **Правила по доменам на сайтах Cloudflare с ECH:** пресет Block HTTPS/SVCB records и галка в окне правила. **DNS-настройки правила** работают с портами, протоколами и network. **Detour:** источник с недоступным хопом больше не выбрасывается, узлы идут напрямую с предупреждением; свёрнутый в группу источник можно выбрать как detour. **Settings** сгруппированы под заголовками. Комментарии в JSON-исходнике узла сохраняются; DNS-сервер пресета можно выбрать как Final DNS. Полностью — [docs/release_notes/2-4-4.md](docs/release_notes/2-4-4.md).

### Highlights (EN) — v2.4.4

A patch release after v2.4.3, core `sing-box-lx 1.14.4-lx.35` (unchanged), contract 1.1.176. **TrustTunnel:** `tt://` links are read and written, a link carrying only a subscription address and a TrustTunnel subscription URL become a subscription, Add server has a TrustTunnel type with a form. **Domain rules on Cloudflare sites with ECH:** the Block HTTPS/SVCB records preset and a checkbox in the rule window. **A rule's DNS options** work with ports, protocols and network. **Detour:** a source whose hop is unavailable is no longer dropped, its nodes connect directly with a warning; a source folded into a group can be picked as a detour. **Settings** are grouped under headings. Comments in a node's JSON source are kept; a preset DNS server can be chosen as Final DNS. Full notes — [docs/release_notes/2-4-4.md](docs/release_notes/2-4-4.md).

### Выжимка (RU) — v2.4.3

Патч после v2.4.2, ядро `sing-box-lx 1.14.4-lx.35` (было 1.14.4-lx.33), контракт 1.1.170. **Защита от сниффинга вместо QUIC-приманки:** в Settings — **Sniff guard: TLS** и **Sniff guard: QUIC** (обе включены), **only masked SNI** и **remember relays**; в конфиг пишется блок ядра `lx.sniff_guard`, четыре настройки **Anti-sniff decoy** убраны. Блок действует с ядром `1.14.4-lx.34` — после обновления поставьте новое ядро из Core Dashboard. **XHTTP:** `sessionIDTable` / `sessionIDLength` из Xray доезжают до узла. **Подписки Xray:** элемент с включённым `mux` импортируется без mux и соединяется. Подробно — [docs/release_notes/2-4-3.md](docs/release_notes/2-4-3.md).

### Highlights (EN) — v2.4.3

A patch release after v2.4.2, core `sing-box-lx 1.14.4-lx.35` (was 1.14.4-lx.33), contract 1.1.170. **Sniff guard replaces the QUIC decoy:** Settings has **Sniff guard: TLS** and **Sniff guard: QUIC** (both on), **only masked SNI** and **remember relays**; the config carries the core's `lx.sniff_guard` block, and the four **Anti-sniff decoy** options are gone. The block takes effect with core `1.14.4-lx.34` — install the new core from the Core Dashboard after the upgrade. **XHTTP:** Xray `sessionIDTable` / `sessionIDLength` reach the node. **Xray subscriptions:** an element with `mux` turned on imports without mux and connects. Details — [docs/release_notes/2-4-3.md](docs/release_notes/2-4-3.md).

### Выжимка (RU) — v2.4.2

Патч после v2.4.1, ядро `sing-box-lx 1.14.4-lx.33` (было 1.14.4-lx.30), контракт 1.1.167. **Несколько туннелей, каждый для своих сетей:** переключатель **Only its own networks** у узла WireGuard, AWG, OpenVPN и OpenConnect и пресет **Tunnel routes** — в туннель идут только объявленные им сети. **Узел из Xray JSON:** вкладка JSON и поле Origin окна узла принимают Xray-конфиг, источник хранится в своём диалекте. **Anti-sniff decoy** (бывшая QUIC sniff decoy) приведена к ядру `lx.33`: Decoy sending, Decoy node types, Decoy relay types; по умолчанию Off. Ядро старше `lx.33` работает без обманки — службе и удалённым машинам нужно обновить ядро. **Окна по цели:** Конфигуратор и Профайлер трафика для Local и для машины открываются одновременно. **Taildrop:** настройки принадлежат узлу и переносятся с бэкапом, двойное копирование — на одно выбранное устройство. Исправлено: служба с ядром старше ядра лаунчера больше не отвергает весь конфиг; каталог tailnet машины не попадает в локальный конфиг; переименование узла Tailscale не регистрирует новое устройство. Подробно: [docs/release_notes/2-4-2.md](docs/release_notes/2-4-2.md)

### Highlights (EN) — v2.4.2

A patch release after v2.4.1, core `sing-box-lx 1.14.4-lx.33` (was 1.14.4-lx.30), contract 1.1.167. **Several tunnels, each for its own networks:** the **Only its own networks** switch on WireGuard, AWG, OpenVPN and OpenConnect nodes and the **Tunnel routes** preset — only the networks a tunnel announces go into it. **A node from Xray JSON:** the JSON tab and the Origin field of the node window accept an Xray config, the source keeps its dialect. **Anti-sniff decoy** (was QUIC sniff decoy) follows core `lx.33`: Decoy sending, Decoy node types, Decoy relay types; Off by default. A core older than `lx.33` runs without the decoy — update the core of a service or a remote machine. **A window per target:** Configurator and Traffic Profiler for Local and for a machine open side by side. **Taildrop:** settings belong to the node and travel with its backup, double copy goes to one chosen device. Fixed: a service with a core older than the launcher's no longer rejects the whole config; a machine's tailnet directory no longer leaks into the local config; renaming a Tailscale node no longer registers a new device. Details: [docs/release_notes/2-4-2.md](docs/release_notes/2-4-2.md)

### Выжимка (RU) — v2.4.1

Патч после v2.4.0, ядро `sing-box-lx 1.14.4-lx.30` (было 1.14.3-lx.21), контракт 1.1.156. **Taildrop на десктопе:** у узла Tailscale секция Files — приём, Save в «Загрузки», автосохранение, Send file… через Finder/Проводник; Taildrop по умолчанию выключен, включается галкой Allow Taildrop. **Буфер и ссылки с LxBox:** Send text…, разрешения Accept clipboard / Accept links на устройство, а двойное копирование (Cmd+C дважды) отправляет текст на отмеченный телефон; пароли из менеджеров паролей не уходят. **DNS:** шаблонные серверы удаляются, бэкап переносит удаления; ответ DNS фиксированным IP в правиле. **Linux:** TUN auto redirect против firewalld. **WireGuard:** все `[Peer]` из `.conf`. **TrustTunnel** разбирается реестром. TUN MTU по умолчанию 9000. Полностью — [docs/release_notes/2-4-1.md](docs/release_notes/2-4-1.md).

### Highlights (EN) — v2.4.1

A patch release after v2.4.0, core `sing-box-lx 1.14.4-lx.30` (was 1.14.3-lx.21), contract 1.1.156. **Taildrop on the desktop:** a Tailscale node's Files section — receive, Save to Downloads, auto-save, Send file… through Finder/Explorer; Taildrop is off by default, the Allow Taildrop checkbox turns it on. **Clipboard and links with LxBox:** Send text…, per-device Accept clipboard / Accept links, and a double copy (Cmd+C twice) sends the text to a marked phone; password-manager copies are never sent. **DNS:** template servers can be deleted and backups carry the deletions; a rule can answer DNS with a fixed IP. **Linux:** TUN auto redirect against firewalld. **WireGuard:** every `[Peer]` of a `.conf` is kept. **TrustTunnel** nodes are parsed by the registry. TUN MTU defaults to 9000. Full notes — [docs/release_notes/2-4-1.md](docs/release_notes/2-4-1.md).

### Выжимка (RU) — v2.4.0

Минорный релиз после v2.3.10, ядро `sing-box-lx 1.14.3-lx.21` (было 1.14.3-lx.18), контракт 1.1.130. **Защита от входящих из туннеля:** новый пресет **Tunnel ingress** (включён по умолчанию) не даёт пирам WireGuard/AWG, OpenVPN и OpenConnect открыть соединение к роутеру, в LAN или в интернет через вас; в окне узла — **Allow access to this device**, **Expose local network**, **Allow as gateway**; «Skip presets» стал **Skip Tailscale presets**. **DNS следует за правилом:** вкладки DNS и Preview в окне своего правила — DNS-запросы правила на отдельный сервер и «только IPv4», как в LxBox. **«Add server»:** формы по реестру для VLESS, Hysteria2, Trojan, WireGuard (AWG), Naive, MASQUE, SOCKS5, HTTP; **OpenConnect** (FortiGate, AnyConnect, GlobalProtect, F5, Pulse, NC) со вторым фактором и входом через браузер под демоном. **DNS:** DoQ и DoH3; редактор DNS-правил больше не теряет `rule_set`. **Detour:** выбор деревом «Направления / Узлы». **Изменено:** собственные SRS-правила стоят на своём месте в порядке правил (раньше всплывали выше всех — проверьте список после обновления); пресет «Split all traffic 50/50» снят. **Ядро lx.19–lx.21:** Update демона больше не откатывается, сборки linux/386 и riscv64, сжатые UPX копии для роутеров с маленьким флешем. **macOS:** `brew install --cask leadaxe/tap/singbox-launcher`. Подробнее: [docs/release_notes/2-4-0.md](docs/release_notes/2-4-0.md).

### Highlights (EN) — v2.4.0

A minor release after v2.3.10, core `sing-box-lx 1.14.3-lx.21` (was 1.14.3-lx.18), contract 1.1.130. **Tunnel ingress protection:** the new **Tunnel ingress** preset (on by default) stops peers of WireGuard/AWG, OpenVPN and OpenConnect nodes from opening connections to your router, your LAN or the internet through you; the node window gets **Allow access to this device**, **Expose local network**, **Allow as gateway**; "Skip presets" became **Skip Tailscale presets**. **DNS follows the rule:** DNS and Preview tabs in your own rule's window — the rule's DNS queries to a dedicated server and forced IPv4, as in LxBox. **Add server:** registry-driven forms for VLESS, Hysteria2, Trojan, WireGuard (AWG), Naive, MASQUE, SOCKS5, HTTP; **OpenConnect** (FortiGate, AnyConnect, GlobalProtect, F5, Pulse, NC) with second factor and browser sign-in under the daemon. **DNS:** DoQ and DoH3; the DNS rule editor no longer drops `rule_set`. **Detour:** a Directions / Nodes tree picker. **Changed:** your SRS rules keep their place in the rule order (they used to jump above everything — check the list after updating); the "Split all traffic 50/50" preset is gone. **Core lx.19–lx.21:** the daemon's Update no longer rolls back, linux/386 and riscv64 builds, UPX-packed copies for small-flash routers. **macOS:** `brew install --cask leadaxe/tap/singbox-launcher`. Details: [docs/release_notes/2-4-0.md](docs/release_notes/2-4-0.md).

### Выжимка (RU) — v2.3.10

Патч после v2.3.9, ядро `sing-box-lx 1.14.3-lx.18` и контракт 1.1.119 без изменений. **Tailscale → Network:** список устройств оформлен как список серверов — имя и IPv4, ОС и IPv6, третьей строкой путь (зелёная молния — direct, оранжевое облако — relay, `no traffic yet`) с подсказкой при наведении; раскрытие `+N` и копирование любого адреса у устройства с несколькими адресами. Пока вкладка открыта, она раз в 3 с спрашивает у ядра живой статус, так что путь актуален. **macOS:** скрипт установки сразу отказывается работать не на macOS. Подробнее: [docs/release_notes/2-3-10.md](docs/release_notes/2-3-10.md).

### Highlights (EN) — v2.3.10

A patch after v2.3.9, core `sing-box-lx 1.14.3-lx.18` and contract 1.1.119 unchanged. **Tailscale → Network:** the device list looks like the server list — name and IPv4, OS and IPv6, the path on the third line (green bolt = direct, orange cloud = relay, `no traffic yet`) with an explanation on hover; a `+N` expander and copying any address for a device with several addresses. While open, the tab asks the core for the live status every 3 s, so the path is current. **macOS:** the install script refuses to run on anything but macOS up front. Details: [docs/release_notes/2-3-10.md](docs/release_notes/2-3-10.md).

### Выжимка (RU) — v2.3.9

Патч после v2.3.8, ядро `sing-box-lx 1.14.3-lx.18` (было 1.14.3-lx.14), контракт 1.1.119. **Удалённые машины:** галка **Авто-деплой обновлений подписок** — лаунчер раз в час сам обновляет подписки машины и отправляет конфиг, если изменились только узлы (SPEC 164); строка машины показывает, доехал ли конфиг (оранжевая точка на **Deploy**, красная на **Configure** при откате). **Окно Service** (⚙ в строке машины и Servers → ⚙ → Local) — раннбук обслуживания демона: не поднимается, обновить ядро под платформу машины, сопряжение, пути и `daemon.json` (SPEC 161); строка **Daemon command** — демон с `commands` в `daemon.json` обновляет ядро сам (`update`), а паспорт демона называет платформу и init-систему машины (SPEC 162). **DNS:** шифрованные DoT/DoH-серверы шаблона по умолчанию идут напрямую; новая галка «Never serve stale answers for node hostnames» (включена) — `route.default_domain_resolver` теперь объект. **Правила:** вкладка **Preset** в Edit Rule показывает пресет как он записан в шаблоне; циклы шаблона `for_each_node` / `for_each_node_do` (SPEC 166, контракт 1.1.119). **Исправлено:** узлы удалённой машины больше не попадают на вкладку Local; Refresh подписки в Конфигураторе машины больше не пишет в локальное состояние (SPEC 165). **macOS:** прогресс скачивания ядра в скрипте установки, прозрачные углы иконки на macOS 11–15. Подробнее: [docs/release_notes/2-3-9.md](docs/release_notes/2-3-9.md).

### Highlights (EN) — v2.3.9

A patch after v2.3.8, core `sing-box-lx 1.14.3-lx.18` (was 1.14.3-lx.14), contract 1.1.119. **Remote machines:** an **Auto-deploy subscription updates** checkbox — the launcher refreshes the machine's subscriptions hourly and deploys when only the nodes changed (SPEC 164); the machine row shows whether its config is on the machine (orange dot on **Deploy**, red on **Configure** after a rollback). **Service window** (⚙ in a machine's row and Servers → ⚙ → Local) — a runbook for keeping the daemon running: not running, updating the core for the machine's platform, pairing, paths and `daemon.json` (SPEC 161); a **Daemon command** row — a daemon with `commands` in `daemon.json` updates its core itself (`update`), and the daemon's passport names the machine's platform and init system (SPEC 162). **DNS:** the template's encrypted DoT/DoH servers go direct by default; a new "Never serve stale answers for node hostnames" checkbox (on) — `route.default_domain_resolver` is now an object. **Rules:** a **Preset** tab in Edit Rule shows the preset as written in the template; template loops `for_each_node` / `for_each_node_do` (SPEC 166, contract 1.1.119). **Fixed:** remote nodes no longer show up on the Local tab; Refresh of a subscription in a machine's Configurator no longer writes to the local state (SPEC 165). **macOS:** core download progress in the install script, transparent icon corners on macOS 11–15. Details: [docs/release_notes/2-3-9.md](docs/release_notes/2-3-9.md).

### Выжимка (RU) — v2.3.8

Патч после v2.3.7, ядро `sing-box-lx 1.14.3-lx.14` (было 1.14.2-lx.12), контракт 1.1.116. **Исправлено:** путь XHTTP сохраняет хвост `?query` (`/?proxyip=…` у релеев Cloudflare Worker вроде edgetunnel) — ядро шлёт его query запроса, как Xray; узлы, различающиеся только этим хвостом, больше не схлопываются; импорт бэкапа без секции `rules` больше не стирает правила маршрутизации. **Новое:** debug API правит состояние по одной записи, как Конфигуратор (узлы, правила, DNS-серверы и DNS-правила, с зеркалами для удалённых машин), пишет журнал мутаций в лог, а открытое окно Конфигуратора узнаёт о такой правке. **Ядро:** `lx.mtu_align` для узлов поверх IP-туннеля (hysteria2 через WARP на IPv6), `vhttp: auto` не залипает на h2, QUIC-приманка AmneziaWG на каждый хендшейк. Подробнее: [docs/release_notes/2-3-8.md](docs/release_notes/2-3-8.md).

### Highlights (EN) — v2.3.8

A patch after v2.3.7, core `sing-box-lx 1.14.3-lx.14` (was 1.14.2-lx.12), contract 1.1.116. **Fixed:** the XHTTP path keeps its `?query` tail (`/?proxyip=…` of Cloudflare Worker relays such as edgetunnel) — the core sends it as the request query, like Xray; nodes that differ only in that tail are no longer merged; importing a backup without a `rules` section no longer wipes the routing rules. **New:** the debug API edits the state one entry at a time like the Configurator (nodes, rules, DNS servers and DNS rules, mirrored for remote machines), logs every mutating call, and an open Configurator window learns about such an edit. **Core:** `lx.mtu_align` for nodes over an IP tunnel (hysteria2 over WARP to IPv6), `vhttp: auto` no longer sticks to h2, the AmneziaWG QUIC decoy is regenerated per handshake. Details: [docs/release_notes/2-3-8.md](docs/release_notes/2-3-8.md).

### Выжимка (RU) — v2.3.7

Патч после v2.3.6, ядро `sing-box-lx 1.14.2-lx.12` и контракт 1.1.114 без изменений. **Исправлено:** SRS-правило с 8+ ссылками больше не падает с ошибкой загрузки на медленном канале (лимит времени теперь растёт с числом файлов, окно ошибки называет ту ссылку, что не скачалась); список Rules в Мастере не прыгает в начало после перетаскивания, правки или удаления правила. Подробнее: [docs/release_notes/2-3-7.md](docs/release_notes/2-3-7.md).

### Highlights (EN) — v2.3.7

A patch after v2.3.6, core `sing-box-lx 1.14.2-lx.12` and contract 1.1.114 unchanged. **Fixed:** an SRS rule with 8+ URLs no longer fails to download on a slow connection (the time limit now grows with the number of files, and the error dialog names the URL that failed); the wizard's Rules list no longer jumps to the top after drag-and-drop, edit or delete. Details: [docs/release_notes/2-3-7.md](docs/release_notes/2-3-7.md).

### Выжимка (RU) — v2.3.6

Патч после v2.3.5, ядро `sing-box-lx 1.14.2-lx.12` (было 1.14.2-lx.11), контракт 1.1.114. **Tailscale:** видно, как достижимо каждое устройство (direct / peer relay / DERP), путь до выхода — в подзаголовке узла, живая секция «Tailnet» на Diagnostics, блок настроек Tailscale (выход, exit node, локальная сеть) в окне узла. **WireGuard/AWG:** пиры в окне узла с адресом, хендшейком и трафиком; серверный узел WG больше не ругается на пустой адрес пира. **Окно узла:** новый вид без рамок, вкладка Diagnostics как в LxBox (GET через узел). **Автогруппы:** режим «держаться до отказа» (`failover`). **Мастер:** отчёт сборки объясняет узлы, не взятые в группу из-за detour, у предупреждений карточка «что / почему / что делать». **JSON:** настоящий редактор с подсветкой, свёрткой и поиском во всех JSON-полях. **Исправлено:** после сна больше не копятся окна «Ошибка» — ошибки идут в журнал; на macOS загрузка подписки больше не падает с `malformed HTTP response`; окно Мастера снова сжимается. Подробнее: [docs/release_notes/2-3-6.md](docs/release_notes/2-3-6.md).

### Highlights (EN) — v2.3.6

A patch after v2.3.5, core `sing-box-lx 1.14.2-lx.12` (was 1.14.2-lx.11), contract 1.1.114. **Tailscale:** how each device is reached (direct / peer relay / DERP), the path to the exit in the node subtitle, a live "Tailnet" section on Diagnostics, a Tailscale settings block (exit, exit node, local network) in the node window. **WireGuard/AWG:** peers in the node window with address, handshake and traffic; a WG server node no longer complains about an empty peer address. **Node window:** a borderless look, a Diagnostics tab as in LxBox (GET through the node). **Auto-select groups:** a "hold until it fails" mode (`failover`). **Wizard:** the build report explains nodes left out of a group because of their detour; warnings get a "what / why / what to do" card. **JSON:** a real editor with highlighting, folding and search in every JSON field. **Fixed:** no more piles of error dialogs after sleep — errors go to a journal; on macOS subscription fetch no longer fails with `malformed HTTP response`; the wizard window shrinks again. Details: [docs/release_notes/2-3-6.md](docs/release_notes/2-3-6.md).

### Выжимка (RU) — v2.3.5

Патч после v2.3.4, ядро `sing-box-lx 1.14.2-lx.11` без изменений, контракт 1.1.108. **Установка на macOS (скрипт 0.5):** ядро кладётся в папку данных, где лаунчер v2.3+ ищет его первым, — раньше старое ядро оттуда перекрывало свежее; при обновлении с установки до v2.3 старое ядро больше не переносится; в конце скрипт предлагает одной командой `sudo` создать защищённую копию ядра для TUN. Под `sudo bash` данные теперь достаются вызвавшему пользователю, а не root; сбой скачивания из-за сбитых часов Mac распознаётся и объясняется. **Первый запуск:** уведомление на чистой установке стало приветствием «Welcome» вместо пугающего «Данные предыдущей версии не найдены». Подробнее: [docs/release_notes/2-3-5.md](docs/release_notes/2-3-5.md).

### Highlights (EN) — v2.3.5

A patch after v2.3.4, core `sing-box-lx 1.14.2-lx.11` unchanged, contract 1.1.108. **macOS install (script 0.5):** the core now goes to the data folder, where a v2.3+ launcher looks first — before, an older core there shadowed the fresh one; upgrading from a pre-2.3 install no longer carries the old core over; at the end the script offers to create the root-owned core copy for TUN with one `sudo`. Under `sudo bash` the data now belongs to the user who invoked it rather than root, and a download failing because of a Mac clock far behind is recognised and explained. **First start:** the notice on a clean install is now a "Welcome" message instead of the alarming "No previous data found". Details: [docs/release_notes/2-3-5.md](docs/release_notes/2-3-5.md).

### Выжимка (RU) — v2.3.4

Патч после v2.3.3, ядро `sing-box-lx 1.14.2-lx.11` (было 1.14.2-lx.4), контракт 1.1.107. **Tailscale:** маршрут в tailnet и MagicDNS даёт новый пресет «Tailscale networks» вместо собственных секций узла; узлы без `exit_node` видны в группе NETWORKS на вкладке Servers; новая вкладка Network в окне узла — вход и выход, устройства сети с Ping, выбор exit node; правила по доменам работают для клиентов этой машины как exit node (#139). **DNS:** настройки кэша (размер, ответ из устаревшего кэша, сохранение после перезапуска) и кнопка «Clear DNS cache». **Узлы:** написанный вручную sing-box JSON уходит в ядро как написан; принимаются узлы OpenVPN в виде JSON; повторы одного сервера в подписке видны пометкой на узле; пул Xray-балансировщика собирается по `selector`. **Правила шаблона:** правило с не скачанным набором правил или с вложенным правилом без условий больше не отправляет весь трафик в свой outbound. **Исправлено:** classic TUN без службы на macOS снова стартует (#138); окно узла с панели Local всегда говорит с локальным ядром. Подробнее: [docs/release_notes/2-3-4.md](docs/release_notes/2-3-4.md).

### Highlights (EN) — v2.3.4

A patch after v2.3.3, core `sing-box-lx 1.14.2-lx.11` (was 1.14.2-lx.4), contract 1.1.107. **Tailscale:** the tailnet route and MagicDNS come from the new "Tailscale networks" preset instead of per-node sections; nodes without `exit_node` show up in a NETWORKS group on the Servers tab; a new Network tab in the node window offers sign-in and log-out, the network's devices with Ping and the exit node choice; domain rules work for clients using this machine as an exit node (#139). **DNS:** cache settings (size, serve stale answers, keep after restart) and a "Clear DNS cache" button. **Nodes:** hand-written sing-box JSON goes to the core as written; OpenVPN nodes are accepted as JSON; repeats of one server in a subscription are shown as a note on the node; an Xray balancer pool is built by its `selector`. **Template rules:** a rule with a rule set not yet downloaded, or with a logical sub-rule that lost its conditions, no longer sends all traffic to its outbound. **Fixed:** classic TUN without the service starts again on macOS (#138); a node window opened from the Local panel always talks to the local core. Details: [docs/release_notes/2-3-4.md](docs/release_notes/2-3-4.md).

### Выжимка (RU) — v2.3.3

Хотфикс v2.3.2 для Windows: лаунчер с правами администратора больше не отказывается запускать ядро из-за прав на системную папку `C:\ProgramData`. Проверки прав повышенного старта теперь предупреждают: диалог показывает причину, риск, команду исправления и кнопку Run anyway. Подробнее: [docs/release_notes/2-3-3.md](docs/release_notes/2-3-3.md).

### Highlights (EN) — v2.3.3

A Windows hotfix for v2.3.2: a launcher run as administrator no longer refuses to start the core because of the permissions of the system folder `C:\ProgramData`. Permission checks of the elevated start now warn: the dialog shows the reason, the risk, a fix command and a Run anyway button. Details: [docs/release_notes/2-3-3.md](docs/release_notes/2-3-3.md).

### Выжимка (RU) — v2.3.2

Патч-релиз после v2.3.1, ядро `sing-box-lx 1.14.2-lx.4` без изменений, контракт 1.1.84. **Подписки Xray:** фрагментация ClientHello в форме `finalmask.tcp` (`type: fragment`) теперь включает фрагментацию TLS узла, как старая форма `dialerProxy` → freedom; пустой `tcpSettings` и дубли `mode`/`path`/`host` в `extra` у XHTTP больше не дают пометок «неизвестное поле». **Исправлено:** узел за хопом или в цепочке больше не несёт собственную фрагментацию TLS (она отключала встроенное разбиение записей ядра и добавляла паузы); фрагментация вместе с движком TLS `apple`/`windows` больше не мешает ядру стартовать; поля, уступающие хопу (`listen_port` у WireGuard), теперь действительно снимаются в `config.json`; правило пресета без условий выпадает, а не ловит весь трафик. Принимаются ссылки `wg://`. Подробнее: [docs/release_notes/2-3-2.md](docs/release_notes/2-3-2.md).

### Highlights (EN) — v2.3.2

A patch release after v2.3.1, core `sing-box-lx 1.14.2-lx.4` unchanged, contract 1.1.84. **Xray subscriptions:** ClientHello fragmentation in the `finalmask.tcp` form (`type: fragment`) now turns on the node's TLS fragmentation, like the older `dialerProxy` → freedom form; an empty `tcpSettings` and `mode`/`path`/`host` repeated inside XHTTP `extra` no longer produce "unknown field" notes. **Fixed:** a node behind a hop or in a chain no longer carries its own TLS fragmentation (it turned off the core's built-in record splitting and added pauses); fragmentation together with the `apple`/`windows` TLS engine no longer stops the core from starting; fields that give way to a hop (WireGuard `listen_port`) are now really removed in `config.json`; a preset rule with no conditions is dropped instead of matching all traffic. `wg://` links are accepted. Details: [docs/release_notes/2-3-2.md](docs/release_notes/2-3-2.md).

### Выжимка (RU) — v2.3.1

Хотфикс v2.3.0 для Windows: лаунчер с правами администратора больше не отказывается запускать ядро с ошибкой «classic.log: rotate … being used by another process», когда лог ядра перерос 2 МиБ. Подробнее: [docs/release_notes/2-3-1.md](docs/release_notes/2-3-1.md).

### Highlights (EN) — v2.3.1

A Windows hotfix for v2.3.0: a launcher run as administrator no longer refuses to start the core with “classic.log: rotate … being used by another process” once the core log has grown over 2 MiB. Details: [docs/release_notes/2-3-1.md](docs/release_notes/2-3-1.md).

### Выжимка (RU) — v2.3.0

Минорный релиз после v2.2.0, ядро `sing-box-lx 1.14.2-lx.4` (было 1.14.2-lx.2), контракт 1.1.80 (было 1.1.53). Релиз про узлы. **WireGuard / AmneziaWG вживую:** в списке **Servers** подзаголовок строки показывает состояние узла в ядре (`up` / `sleep` / `freed` / `starting` / `off`), выключенный вручную узел — серое `off` вместо красного Error, пункт меню **Disable / Enable WireGuard** гасит и поднимает узел без правки конфига, а в окне **Info** появилась секция WireGuard с состоянием, временем с последнего трафика и кнопкой **Выключить / Включить**; работает в daemon-режиме и на удалённых машинах, нужно ядро lx.4 — лаунчер предложит его обновить. **Правила об узлах — только из реестра (SPEC 142):** ссылки, подписки, конфиги sing-box и Xray и бэкапы судятся одинаково на любом входе, и многие узлы, из-за которых ядро раньше отвергало весь конфиг (REALITY без uTLS, AmneziaWG с `jmin` > `jmax`, WireGuard с портом прослушивания за хопом, XHTTP с placement без mode), теперь чинятся с понятным предупреждением; предупреждения, прежде доходившие только до лога, видны в списке узлов (⚠) и в отчёте сборки. **Шаблон конфигурации (SPEC 143):** ошибки в настройках шаблона видны первыми строками «Итога» отчёта сборки, в **Settings** — выпадающие списки и проверка чисел; в своих шаблонах, где MTU или порт объявлены `type: text`, объявите `type: int`. **Amnezia `vpn://`:** Origin узла теперь полный `.conf` с MTU и DNS профиля — пересборка не требует ссылки; строка `vpn://` внутри списка ссылок даёт все контейнеры профиля, как подписка из одной этой ссылки. Битые байты в имени узла (cp1251) больше не стоят узла — имя получает `�`. Свёртка папки и подписки едет в бэкапе той же формой `replace`, что в состоянии; старые бэкапы со свёрткой формы `fold` её теряют — свёртку настраивают заново. Исправлено: пресетные DNS-серверы Yandex при выключенном DNS override больше не попадают в конфиг, вкладка Overview у узла в папке описывает сам узел. Подробнее: [docs/release_notes/2-3-0.md](docs/release_notes/2-3-0.md).

### Highlights (EN) — v2.3.0

A minor release after v2.2.0, core `sing-box-lx 1.14.2-lx.4` (was 1.14.2-lx.2), contract 1.1.80 (was 1.1.53). The release is about nodes. **WireGuard / AmneziaWG live:** in **Servers** the row subtitle shows the node's state in the core (`up` / `sleep` / `freed` / `starting` / `off`), a node switched off by hand shows a grey `off` instead of a red Error, the **Disable / Enable WireGuard** menu item switches the node off and on without editing the config, and the **Info** window has a WireGuard section with the state, the time since the last traffic and a **Disable / Enable** button; works in daemon mode and on remote machines, needs core lx.4 — the launcher offers to update it. **Node rules come only from the registry (SPEC 142):** links, subscriptions, sing-box and Xray configs and backups are judged the same way on every input, and many nodes that used to make the core refuse the whole config (REALITY without uTLS, AmneziaWG with `jmin` > `jmax`, WireGuard with a listening port behind a hop, XHTTP placement without a mode) are now fixed up with a clear notice; warnings that used to reach only the log show up in the node list (⚠) and the build report. **Config template (SPEC 143):** problems in the template settings are listed first in the build report Summary, **Settings** gets dropdowns and number checks; in custom templates that declare MTU or a port as `type: text`, declare `type: int`. **Amnezia `vpn://`:** a node's Origin is now a complete `.conf` with the profile's MTU and DNS — rebuilding it no longer needs the link; a `vpn://` line inside a list of links gives every container of the profile, like a subscription made of that one link. A broken byte in a node name (cp1251) no longer costs the node — the name gets `�`. The fold of a folder or subscription travels in the backup in the same `replace` form as in the state; older backups with a fold in the `fold` form lose it — the fold has to be set up again. Fixed: the preset's Yandex DNS servers no longer reach the config with DNS override off, and the Overview tab of a node in a folder describes the node itself. Details: [docs/release_notes/2-3-0.md](docs/release_notes/2-3-0.md).

### Выжимка (RU) — v2.2.0

Минорный релиз после v2.1.0, ядро `sing-box-lx 1.14.2-lx.2` (было 1.14.1-lx.12), контракт 1.1.53. Релиз про Windows. **Без прав администратора по умолчанию (#99):** лаунчер больше не спрашивает UAC на каждом старте, режиму прокси права не нужны. **TUN** их требует: при включённом TUN лаунчер один раз запрашивает права сразу при старте (выключается в Settings → Connection), а Start без прав предлагает **Перезапустить от имени администратора** или **Перейти в режим прокси**. Появился **автозапуск**: Settings → Connection → «Запускать вместе с Windows» и «Подключать VPN при входе». **Распаковывайте zip в папку, куда вы можете писать** (не в `Program Files`): там `portable.txt` теперь не учитывается, и данные живут в `%LOCALAPPDATA%\singbox-launcher` (данные старой версии копируются туда сами). **Установщик** `singbox-launcher-<версия>-win64-setup.exe` для Windows 10/11 x64: один запрос прав администратора, программа — в `C:\Program Files\singbox-launcher`, данные — в `%LOCALAPPDATA%\singbox-launcher`; ядро, `wintun.dll`, шаблон и Mesa3D внутри, первый запуск ничего не качает. Установка новой версии поверх сохраняет данные и сама закрывает работающий лаунчер; удаление спрашивает, удалить ли и данные. Установщик пока не подписан — SmartScreen может попросить «Подробнее → Выполнить в любом случае». **Daemon-режим на Windows:** служба `sing-box-lxd` держит VPN без прав у лаунчера и до входа в систему; **Установить службу** в диалоге «Для TUN нужны права администратора» ставит её одним запросом UAC и сопрягается сама. **Windows 7** (`win7-32`) остаётся в прежней модели: запрос UAC при каждом запуске, только portable, без установщика, службы и автозапуска. Чтобы забрать настройки из старой portable-копии, в диалоге **Загрузить** конфигуратора есть **Открыть файл…** (`state.json` из другой папки данных), а в окне **+ Добавить** вкладки Remote — **Импорт из файла…** (машины из другого `remote-daemons.json`). Подробнее: [docs/release_notes/2-2-0.md](docs/release_notes/2-2-0.md); установка — [README.ru.md — Установка → Windows](README.ru.md#windows-1), проблемы — [docs/TROUBLESHOOTING.ru.md](docs/TROUBLESHOOTING.ru.md#windows).

### Highlights (EN) — v2.2.0

A minor release after v2.1.0, core `sing-box-lx 1.14.2-lx.2` (was 1.14.1-lx.12), contract 1.1.53. The release is about Windows. **No administrator rights by default (#99):** the launcher no longer asks for UAC on every start, and proxy mode needs no rights. **TUN** does: with TUN on, the launcher asks for rights once, right at start (turned off in Settings → Connection), and Start without rights offers **Restart as administrator** or **Switch to proxy mode**. **Start with Windows** is new: Settings → Connection → “Start with Windows” and “Connect VPN at sign-in”. **Extract the zip to a folder you can write to** (not `Program Files`): there `portable.txt` is now ignored and data lives in `%LOCALAPPDATA%\singbox-launcher` (an older version's data is copied there automatically). **An installer**, `singbox-launcher-<version>-win64-setup.exe` for Windows 10/11 x64: one administrator prompt, the program goes to `C:\Program Files\singbox-launcher`, your data to `%LOCALAPPDATA%\singbox-launcher`; the core, `wintun.dll`, the template and Mesa3D are inside, so the first start downloads nothing. Installing a newer version over it keeps the data and closes a running launcher by itself; uninstall asks whether to remove the data too. The installer is not code-signed yet — SmartScreen may ask for *More info → Run anyway*. **Daemon mode on Windows:** the `sing-box-lxd` service runs the VPN without administrator rights for the launcher and before sign-in; **Install service** in the “TUN needs administrator rights” dialog installs it with one UAC prompt and pairs automatically. **Windows 7** (`win7-32`) keeps the old model: a UAC prompt on every start, portable only, no installer, service or Start with Windows. To bring settings over from an old portable copy, the configurator's **Read** dialog has **Open file…** (a `state.json` from another data folder), and the Remote tab's **+ Add** window has **Import from file…** (machines from another `remote-daemons.json`). Details: [docs/release_notes/2-2-0.md](docs/release_notes/2-2-0.md); installation — [README.md — Installation → Windows](README.md#windows-1), troubleshooting — [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md#windows).

### Выжимка (RU) — v2.1.0

Минорный релиз после v2.0.2, ядро `sing-box-lx 1.14.1-lx.12` (было lx.8), контракт 1.1.52. **Данные уехали из папки программы (#85):** на Linux — в `~/.local/share` и `~/.local/state` (установки на NixOS, Guix, Flatpak и snap стартуют), на macOS — в `~/Library`, на Windows — в `%LOCALAPPDATA%`; при первом запуске данные переносятся сами. **Portable-режим стал явным:** файл `portable.txt` рядом с программой оставляет всё рядом с ней, как раньше, и он лежит во всех zip для Windows. Новый раздел **Settings → Storage**: все пути с кнопками Open и Copy paths, переключатель Portable и «Remove all data…» для полного удаления (то же из командной строки: `-paths`, `-purge-data`). **На macOS перед обновлением сделайте LX Backup** (Settings → Backup) или обновляйтесь через `build_darwin.sh -i` — он меняет только исполняемый файл и теперь сам перезапускает лаунчер; перетаскивание нового `.app` поверх старого стирает данные до переноса. **Безопасность на macOS:** служба демона и ядро с TUN в classic-режиме запускаются от root только из копии ядра, принадлежащей root (`/Library/PrivilegedHelperTools/sing-box-lxd`), а не из файла, который может изменить ваша учётная запись. Лаунчер попросит выполнить одну команду с sudo (и снова — после обновления ядра); лог ядра с TUN — `/Library/Logs/sing-box-lxd/classic.log`, снятие TUN — без пароля. Закрыто на macOS; Windows — следующим. **Windows:** системные диалоги файлов больше не зависят от кавычек в подписях — подпись из перевода не может стать частью команды PowerShell в лаунчере с правами администратора. **Ядро lx.12** нужно для копии под root и попутно чинит пул XHTTP и 5-секундную задержку первого рукопожатия WireGuard/AWG с сервером по доменному имени. Кнопка Copy в диалогах с командой копирует только команду. Linux: системный `sing-box` из `PATH` теперь проверяется последним (`SINGBOX_LAUNCHER_CORE` задаёт бинарь явно). Подробнее: [docs/release_notes/2-1-0.md](docs/release_notes/2-1-0.md); пути — [README.ru.md — Где лежат данные](README.ru.md#где-лежат-данные), служба и TUN на macOS — [docs/DAEMON_AND_REMOTE.ru.md §2.1–2.2](docs/DAEMON_AND_REMOTE.ru.md).

### Highlights (EN) — v2.1.0

A minor release after v2.0.2, core `sing-box-lx 1.14.1-lx.12` (was lx.8), contract 1.1.52. **Data moved out of the program folder (#85):** on Linux to `~/.local/share` and `~/.local/state` (NixOS, Guix, Flatpak and snap installs start), on macOS to `~/Library`, on Windows to `%LOCALAPPDATA%`; data is moved automatically on the first start. **Portable mode is explicit:** a `portable.txt` file next to the program keeps everything next to it, as before, and every Windows zip ships with it. A new **Settings → Storage** section: every path with Open and Copy paths buttons, the Portable switch and “Remove all data…” for a clean uninstall (the same from the command line: `-paths`, `-purge-data`). **On macOS, make an LX Backup before updating** (Settings → Backup) or update with `build_darwin.sh -i` — it replaces only the executable and now restarts the launcher itself; dragging a new `.app` over the old one wipes the data before it can be moved. **macOS security:** the daemon service and the core with TUN in classic mode run as root only from a copy of the core owned by root (`/Library/PrivilegedHelperTools/sing-box-lxd`), never from a file your user account can modify. The launcher asks you to run one sudo command (and again after a core update); the core log with TUN is `/Library/Logs/sing-box-lxd/classic.log`, and turning TUN off asks no password. Closed on macOS; Windows comes next. **Windows:** the native file dialogs no longer depend on quoting their captions — a caption from a translation cannot become part of the PowerShell command in a launcher that runs as administrator. **Core lx.12** is needed for the root-owned copy and also fixes the XHTTP connection pool and the 5-second delay on the first WireGuard/AWG handshake with a server given by a domain name. Copy in command dialogs copies only the command. Linux: a system `sing-box` on `PATH` is now checked last (`SINGBOX_LAUNCHER_CORE` forces a binary). Details: [docs/release_notes/2-1-0.md](docs/release_notes/2-1-0.md); paths — [README.md — Where data lives](README.md#where-data-lives), the service and TUN on macOS — [docs/DAEMON_AND_REMOTE.md §2.1–2.2](docs/DAEMON_AND_REMOTE.md).

### Выжимка (RU) — v2.0.0

Мажорный релиз после v1.6.3, ядро `sing-box-lx 1.14.1-lx.8`, контракт 1.1.46. **Начало единой экосистемы с LxBox:** один реестр правил (`contract/registry` + corpus), разбор ссылок / Xray JSON / wg-quick `.conf` и сборка share-ссылок — общим движком; одинаковое поведение на одних подписках (LxBox v2.25.0 на 1.1.37, лаунчер на 1.1.46 — разница аддитивная). **Страховка «ядро отвергло узел»:** негодный узел отключается с причиной, VPN поднимается без него. Новые предупреждения: неизвестный параметр ссылки, неизвестное поле JSON, пустой пароль. Порт Shadowsocks по умолчанию 8388. Исправления: hysteria2 port+mport, двойная base64-обёртка, splithttp в ссылке, Xray-подписки с фрагментацией через freedom, негодный ключ REALITY и элемент списка портов больше не роняют весь конфиг. Подробнее: [docs/release_notes/2-0-0.md](docs/release_notes/2-0-0.md).

### Highlights (EN) — v2.0.0

A major release after v1.6.3, core `sing-box-lx 1.14.1-lx.8`, contract 1.1.46. **Start of a unified ecosystem with LxBox:** one rule registry (`contract/registry` + corpus), share links / Xray JSON / wg-quick `.conf` parsing and share-link emission through a single engine; the same behaviour on the same subscriptions (LxBox v2.25.0 on 1.1.37, launcher on 1.1.46 — additive gap). **"Core rejected node" insurance:** a bad node is turned off with a reason, the VPN starts without it. New warnings: unknown link parameter, unknown JSON field, empty password. Shadowsocks default port 8388. Fixes: hysteria2 port+mport, double base64 wrap, splithttp in links, Xray subscriptions with fragmentation via freedom, a bad REALITY key and a bad port-list element no longer take down the whole config. Details: [docs/release_notes/2-0-0.md](docs/release_notes/2-0-0.md).

### Выжимка (RU) — v1.6.3

Патч после v1.6.2, ядро `sing-box-lx 1.14.1-lx.4`. **Импорт sing-box JSON больше не теряет поля TLS:** массив outbound'ов, целый конфиг и подписка в этом формате шли через эмиттер, знавший семь ключей, — у `naive` терялся `tls.certificate`, у любых схем `alpn`, пины, `min_version`/`max_version`, `cipher_suites`, `client_*` и `fragment`. **Узел `naive` с чужим ключом TLS больше не роняет конфиг целиком:** ядро naive принимает ровно четыре ключа, остальные валят старт, и теперь эмиттер пишет только их. В ссылках REALITY читается `key_share=hybrid|classical` (нужен серверам Xray старше v26.9.8). Ядро lx.4: `tls.reality.key_share` из JSON-тела доезжает до ядра, а флаги фрагментации TLS из шаблона теперь применяются и к REALITY-узлам. Подробнее: [docs/release_notes/1-6-3.md](docs/release_notes/1-6-3.md).

### Highlights (EN) — v1.6.3

A patch after v1.6.2, core `sing-box-lx 1.14.1-lx.4`. **Importing sing-box JSON no longer drops TLS fields:** an outbound array, a whole config and a subscription in that format ran through an emitter that knew seven keys — `tls.certificate` was lost on `naive`, and `alpn`, pins, `min_version`/`max_version`, `cipher_suites`, `client_*` and `fragment` on every scheme. **A `naive` node with a foreign TLS key no longer takes down the whole config:** the naive core accepts exactly four keys and fails the start on any other, so the emitter now writes only those. REALITY links accept `key_share=hybrid|classical` (needed by Xray servers older than v26.9.8). Core lx.4: `tls.reality.key_share` from a node's JSON body reaches the core, and the template's TLS fragmentation flags now apply to REALITY nodes too. Details: [docs/release_notes/1-6-3.md](docs/release_notes/1-6-3.md).

### Выжимка (RU) — v1.6.2

Патч после v1.6.1, ядро `sing-box-lx 1.14.1-lx.3`. **REALITY-узлы с отпечатками `firefox` и `safari` подключаются к серверам Xray 26.9.8+:** такие серверы требуют постквантовый key share, а в uTLS ядра он был только у chrome-пресетов, и узел с `fp=firefox` молча уходил на камуфляжный сайт. Ядро переводит `firefox` на Firefox 148, `safari` на Safari 26.3, подсказка «попробуйте chrome» с этих узлов снята и остаётся у `ios`/`android`/`edge`/`360`/`qq`. **Ссылки `awg://` с целым `.conf` в base64** (так панели раздают AmneziaWG 3.x) импортируются вместо пустого источника. Traffic Profiler больше не пишет `connection refused` раз в секунду при остановленном ядре. Подробнее: [docs/release_notes/1-6-2.md](docs/release_notes/1-6-2.md).

### Highlights (EN) — v1.6.2

A patch after v1.6.1, core `sing-box-lx 1.14.1-lx.3`. **REALITY nodes with the `firefox` and `safari` fingerprints connect to Xray 26.9.8+ servers:** such servers require a post-quantum key share that the core's uTLS carried only in the Chrome presets, so an `fp=firefox` node was silently forwarded to the camouflage site. The core moves `firefox` to Firefox 148 and `safari` to Safari 26.3; the "try chrome" hint is gone from those nodes and stays on `ios`/`android`/`edge`/`360`/`qq`. **`awg://` links wrapping a whole base64 `.conf`** (how panels hand out AmneziaWG 3.x) now import instead of leaving an empty source. The Traffic Profiler no longer writes `connection refused` once a second while the core is stopped. Details: [docs/release_notes/1-6-2.md](docs/release_notes/1-6-2.md).

### Выжимка (RU) — v1.6.1

Патч после v1.6.0. **REALITY-узлы снова сохраняют отпечаток провайдера:** с v1.5.6 лаунчер заменял `firefox` и прочие отпечатки вне chrome-семейства на `chrome`, отменяя выбор подписки, и у части провайдеров узлы переставали подключаться. Теперь лаунчер делает так, как велит подписка: `chrome` ставится только вместо пустого отпечатка. DNS-сервер с выпавшим резолвером берёт следующий подходящий сервер. Парный выпуск телефона — LxBox 2.24.0. Подробнее: [docs/release_notes/1-6-1.md](docs/release_notes/1-6-1.md).

### Highlights (EN) — v1.6.1

A patch after v1.6.0. **REALITY nodes keep the provider's fingerprint again:** since v1.5.6 the launcher replaced `firefox` and other non-Chrome fingerprints with `chrome`, overriding the subscription's choice, and some providers' nodes stopped connecting. The launcher now does what the subscription says: `chrome` is written only in place of an empty fingerprint. A DNS server whose resolver dropped out falls back to the next suitable server. The paired phone release is LxBox 2.24.0. Details: [docs/release_notes/1-6-1.md](docs/release_notes/1-6-1.md).

### Выжимка (RU) — v1.6.0

Минорный релиз после v1.5.6, ядро `sing-box-lx 1.14.0-lx.39`. **Состояние переходит на схему v8:** при первом запуске `state.json` конвертируется сам, исходный файл остаётся рядом как `state.json.v7.bak`, а собранный `config.json` остаётся байт-в-байт прежним. Шаг односторонний: лаунчер 1.5.x файл v8 правильно не прочтёт, и вернуться на него можно только из `.v7.bak`. **Tailscale:** одно правило маршрута теперь ловит и имена `*.ts.net` (при FakeIP они молча уходили мимо tailnet), и IPv6-подсеть tailnet. Голый узел получает связку сам, а каталог состояния переезжает вместе с узлом при переименовании и переносе, так что устройство в tailnet остаётся тем же. **Бэкап пишется только в формате 1.0** и переносит всё состояние, включая секции узлов и папки; телефон читает и пишет его с LxBox 2.24.0, который выйдет следом (до обновления телефона бэкап с десктопа в LxBox не импортируется), а импорт по-прежнему открывает и старые файлы 0.12. **Ядро lx.39:** переключение вложенного Направления больше не может заморозить все новые соединения до перезапуска ядра, а SOCKS5-прокси, отвечающие на UDP ASSOCIATE адресом `0.0.0.0`, теперь носят UDP. **Обновление больше не удаляет шаблон конфигурации:** шаблон новой версии скачивается до первого старта ядра, старый работает до замены, а пересборка, упавшая перед стартом, показывает диалог вместо молчаливого запуска прежнего `config.json`. Подписки Xray JSON с VLESS Encryption подключаются (#121). Подробнее: [docs/release_notes/1-6-0.md](docs/release_notes/1-6-0.md).

### Highlights (EN) — v1.6.0

A minor release after v1.5.6, core `sing-box-lx 1.14.0-lx.39`. **The state moves to schema v8:** on the first start `state.json` converts itself, the original file stays next to it as `state.json.v7.bak`, and the built `config.json` stays byte-for-byte the same. The step is one-way: a 1.5.x launcher cannot read a v8 file correctly, and the only way back to it is `.v7.bak`. **Tailscale:** one route rule now catches both `*.ts.net` names (with FakeIP they silently went past the tailnet) and the tailnet's IPv6 range. A bare node gets its bundle by itself, and the state directory moves with the node on rename and move, so the tailnet keeps seeing the same device. **Backups are written in format 1.0 only** and carry the whole state, node sections and folders included; the phone reads and writes it from LxBox 2.24.0, which follows shortly (until the phone is updated, a desktop backup will not import into LxBox), and import still opens older 0.12 files. **Core lx.39:** switching a nested Direction can no longer freeze every new connection until the core restarts, and SOCKS5 proxies that answer UDP ASSOCIATE with `0.0.0.0` now carry UDP. **Upgrading no longer deletes the config template:** the new version's template is downloaded before the first core start, the old one keeps working until it is replaced, and a rebuild that fails before a start shows a dialog instead of silently running the previous `config.json`. Xray JSON subscriptions with VLESS Encryption now connect (#121). Details: [docs/release_notes/1-6-0.md](docs/release_notes/1-6-0.md).

### Выжимка (RU) — v1.5.6

Патч к v1.5.5, ядро `sing-box-lx 1.14.0-lx.36`. **REALITY на обновлённых серверах Xray (≥ v26.9.8) снова работает:** такой сервер принимает только chrome-подобный ClientHello, а лаунчер по умолчанию слал `random` — узел выглядел живым, но интернета не было. Теперь на сборке конфига отпечаток у REALITY-узла всегда из chrome-семейства, а отличие от ссылки видно предупреждением в строке источника. **Mesa3D больше не ставится сама:** на домашнем ПК с рабочей видеокартой зависшая проверка OpenGL считалась «видеокарты нет», рядом с exe молча копировался программный рендерер, и лаунчер падал при старте без единой строки в логе. Проверка теперь отличает «не ответила» от «нет OpenGL», Mesa ставится только по явному согласию и работает через llvmpipe, переключиться туда и обратно можно из Диагностики — лаунчер сам перезапустится. Лаунчер стал разговорчивее: версия сборки первой строкой каждого лога, `logs/native-stderr.log` ловит то, что раньше пропадало (падения в драйверах и Mesa). Узлы Tailscale и AmneziaWG 3.x, узел с собственными DNS/route-фрагментами, правка обфускации AWG у готового узла — подробнее в заметках. Подробнее: [docs/release_notes/1-5-6.md](docs/release_notes/1-5-6.md).

### Highlights (EN) — v1.5.6

A patch on top of v1.5.5, core `sing-box-lx 1.14.0-lx.36`. **REALITY against updated Xray servers (≥ v26.9.8) works again:** such a server only accepts a Chrome-like ClientHello, while the launcher defaulted to `random` — the node looked alive with no traffic behind it. The fingerprint of a REALITY node is now always from the Chrome family when the config is built, and the difference from the link shows up as a warning on the source row. **Mesa3D no longer installs itself:** on a home PC with a working GPU a stalled OpenGL probe was read as "no GPU", the software renderer was silently copied next to the exe, and the launcher died at start without a single log line. The probe now tells "did not answer" from "no OpenGL", Mesa is installed only after explicit consent and runs through llvmpipe, and you can switch either way from Diagnostics — the launcher restarts itself. The launcher is also more talkative: the build version is the first line of every log, and `logs/native-stderr.log` catches what used to vanish (crashes inside drivers and Mesa). Tailscale and AmneziaWG 3.x nodes, a node carrying its own DNS/route fragments, editing AWG obfuscation on an existing node — see the notes. Details: [docs/release_notes/1-5-6.md](docs/release_notes/1-5-6.md).

### Выжимка (RU) — v1.5.5

Патч к v1.5.4. Правило из ссылки на SRS больше не «теряет srs» при переоткрытии Конфигуратора: раньше после перезахода у правила пропадала кнопка скачивания, а вкладка «Итог» отказывалась собирать конфиг и не пускала к Save. Ссылки XHTTP разбираются как в самом Xray: `host`, `path` и `mode` берутся из плоских параметров, а несовместимая пара `mode` / `uplink_data_placement` выправляется до ядра — одна битая запись больше не роняет весь конфиг, и правка видна предупреждением в строке источника. В Settings появилось поле «TUN route exclude addresses»: перечисленные CIDR-префиксы `auto_route` оставляет вне туннеля на уровне маршрутов ОС. В daemon-режиме у строки Core Status теперь цветной кружок связи с демоном, как у машин на Remote, а «служба не запущена» перестало быть модальным окном. Подробнее: [docs/release_notes/1-5-5.md](docs/release_notes/1-5-5.md).

### Highlights (EN) — v1.5.5

A patch on top of v1.5.4. A rule built from an SRS URL no longer "loses its srs" when the Configurator is reopened: previously the download button disappeared after a reopen and the Summary tab refused to build the config, blocking Save. XHTTP links are parsed the way Xray itself does: `host`, `path` and `mode` come from the flat parameters, and an incompatible `mode` / `uplink_data_placement` pair is corrected before the core sees it — one bad entry no longer brings down the whole config, and the correction shows up as a warning on the source row. Settings gained a "TUN route exclude addresses" field: the CIDR prefixes listed there are left outside the tunnel by `auto_route` at the OS routing level. In daemon mode the Core Status row now carries a coloured link indicator, like machines on the Remote tab, and "service is not started" is no longer a modal dialog. Details: [docs/release_notes/1-5-5.md](docs/release_notes/1-5-5.md).

### Выжимка (RU) — v1.5.4

**Папки — свои контейнеры для узлов.** Заводите папку, наполняйте её вставкой ссылок, импортом файлов или заливкой из подписки — и правьте состав как хотите: выключенный узел останется выключенным, а повторная заливка сливает, а не переписывает. Узел, который провайдер прислал, но мы не разобрали, больше не исчезает: он виден на своём месте с причиной и исходной строкой. Запись источника из «Copy JSON» вставляется обратно в поле Add, а сама кнопка Add теперь всегда отчитывается об итоге.

**Модель источников переписана (схема v7).** Узлы подписки хранятся явно, а не разбираются заново из кэша ответа на каждой сборке; отметки «выключен» и ссылки живут на самих узлах. Состояние мигрирует само при первом запуске, прежний файл остаётся рядом как `state.json.v6.bak`, а отчёт миграции называет поимённо всё, что не удалось перенести один-в-один.

**Подписки провайдеров.** У каждой подписки теперь свои User-Agent и идентификатор устройства (провайдеры ветвят выдачу по клиенту и считают устройства по HWID). Промежуточные socks5-релеи провайдера стали видимыми узлами, через которые дозванивается владелец. Вставленный конфиг wg-quick хранится в исходном виде, а имя узла берётся из комментария пира. Detour у WireGuard-узла больше не пропадает молча между настройками и конфигом.

Подробнее: [docs/release_notes/1-5-4.md](docs/release_notes/1-5-4.md).

### Highlights (EN) — v1.5.4

**Folders — your own containers for nodes.** Create a folder, fill it by pasting links, importing files or copying from a subscription — and edit it freely: a node you turned off stays off, and re-filling merges instead of overwriting. An entry the provider sent that we could not parse no longer disappears: it stays on its position with the reason and the original line. A source record from "Copy JSON" pastes back into the Add field, and the Add button now always reports its outcome.

**The source model was rebuilt (schema v7).** A subscription's nodes are stored explicitly instead of being re-parsed from a cached response on every build; on/off marks and links live on the nodes themselves. State migrates automatically on first launch, the previous file is kept as `state.json.v6.bak`, and a migration report names everything that could not be carried over one-to-one.

**Provider subscriptions.** Each subscription now has its own User-Agent and device ID (providers branch their response by client and count devices by HWID). A provider's intermediate socks5 relays became visible nodes that their owner dials through. A pasted wg-quick config is stored as it came, and the node's name is taken from the peer comment. A detour on a WireGuard node no longer vanishes silently between the settings and the config.

Details: [docs/release_notes/1-5-4.md](docs/release_notes/1-5-4.md).

### Выжимка (RU) — v1.5.3

Хотфикс к v1.5.2. Дубли записей подписки снова схлопываются: подписка, перечисляющая один сервер 32 раза с разным только `#именем`, опять даёт один узел — при этом разные SNI или транспорты одного сервера остаются разными узлами, потому что это разные схемы обхода. Порядок правил наконец переживает перезаход в Мастер: перетаскивание записывает номера на ось порядка, системные правила остаются закреплёнными, а безымянные inline-правила не уезжают в конец. Stop в daemon-режиме больше не зависает на «Stopping…». Источник, выпавший из конфига из-за ненайденного detour-хопа, перестал молчать: пометка ⚠ с причиной в строке источника и уведомление на вкладке Local. Подробнее: [docs/release_notes/1-5-3.md](docs/release_notes/1-5-3.md).

### Highlights (EN) — v1.5.3

Hotfix on top of v1.5.2. Duplicate subscription entries collapse again: a subscription listing one server 32 times, differing only in the `#name`, yields one node — while different SNI or transports on the same server stay separate, since those are different DPI-evasion paths. Rule order finally survives reopening the Wizard: dragging writes numbers onto the order axis, system rules stay pinned, and unnamed inline rules keep their place. Stop no longer hangs on "Stopping…" in daemon mode. A source dropped from the config over an unresolvable detour hop is no longer silent: a ⚠ mark with the reason on its row, plus a toast on the Local tab. Details: [docs/release_notes/1-5-3.md](docs/release_notes/1-5-3.md).

### Выжимка (RU) — v1.5.2

**Идентичность узла — тег, а не хеш содержимого (SPEC 112).** Отметки выключения и цепочки-через-узел (detour) больше не отваливаются от ротации IP у провайдера или смены формы хранения: ссылка хранится объектом (id источника + тег), финальный тег вычисляется на каждой сборке, старые состояния мигрируют сами — включая уже протухшие ссылки («включённый источник пропал из селектора»). Переименование узла сбрасывает ссылки на него явно, с окном-предупреждением; неразрешённая ссылка по-прежнему fail-closed, но ошибка называет подписку и узел по именам. Плюс переработанная форма сервера (типы селектором, вкладка JSON, клонирование), привязка к сетевому интерфейсу, честное превью Направлений (#91) и цепочки в LX Backup. Подробнее: [docs/release_notes/1-5-2.md](docs/release_notes/1-5-2.md).

### Highlights (EN) — v1.5.2

**Node identity is the tag, not a content hash (SPEC 112).** Disabled marks and chain-through-node (detour) links no longer detach on a provider IP rotation or a storage-form change: a link is stored as an object (source id + tag), the final tag is computed on every build, and old states migrate themselves — including already-rotted links (the "enabled source missing from the selector" case). Renaming a node resets links to it explicitly, with a dialog; an unresolved link still fails closed, but the error names the subscription and the node. Plus a reworked server form (type selector, JSON tab, cloning), network-interface pinning, a truthful Direction preview (#91), and chains in LX Backup. Details: [docs/release_notes/1-5-2.md](docs/release_notes/1-5-2.md).

### Выжимка (RU) — v1.5.1

Хотфикс. Бесконечный цикл обновления подписок: источник со стабильно падающим fetch и без локального кэша раскручивал взаимную рекурсию Update↔Rebuild — лаунчер перефетчивал подписки раз в секунду, а `config.json` не собирался вовсе; теперь такой источник деградирует с предупреждением, конфиг строится из остальных. macOS-скрипт установки при обновлении терял настройки (включая идентификатор устройства и режим движка), сопряжение с демоном, remote-машины и кэши подписок — теперь переносит весь каталог данных. Подробнее: [docs/release_notes/1-5-1.md](docs/release_notes/1-5-1.md).

### Highlights (EN) — v1.5.1

Hotfix. Infinite subscription-refresh loop: a persistently failing source with no local cache armed mutual Update↔Rebuild recursion — the launcher re-fetched subscriptions once a second and `config.json` never got built; such a source now degrades with a warning and the config builds from the rest. The macOS install script lost settings (device id, engine mode), daemon pairing, remote machines and subscription caches on update — it now migrates the whole data directory. Details: [docs/release_notes/1-5-1.md](docs/release_notes/1-5-1.md).

### Выжимка (RU) — v1.5.0

**Маршрут через несколько хопов подряд (цепочки).** Цепочка добавляется из меню ⋮ на вкладке *Sources* третьим типом источника рядом с подпиской и одиночным сервером: выбираете две позиции или больше, и трафик идёт через них по очереди. Позицией может быть узел, группа подписки или Направление, поэтому переключение внутри группы меняет путь без перезапуска. Дальше цепочка ведёт себя как обычный сервер: её подхватывают Направления, а автовыбор сравнивает весь многохоповый маршрут по задержке. Окно **Info** меряет её послойно, и дельта `(+N)` называет хоп, который стоит этой задержки. Нужно ядро с `with_lx_chain`.

**Направления вместо каналов.** Правило целится в именованную цель со своим отбором узлов, а не в тег узла: теги провайдера пересоздаются на каждом обновлении подписки, и правило на узел ломалось при первом же переименовании. Пустое Направление теперь блокирует трафик, а не выпускает его мимо VPN.

**DNS настраивается формами, а не сырым JSON**, подписка сворачивается в группу одной галкой вместо четырёх, а настройки переносятся между десктопом и телефоном одним файлом (**LX Backup**).

**Аудит всего цикла:** 21 исправленный дефект. Среди них несколько такого класса, при котором ядро отвергало конфиг целиком и пользователь оставался без VPN: висячая ссылка или кольцо в графе зависимостей теперь деградируют один элемент, а не весь файл.

**Полный список изменений:** [docs/release_notes/1-5-0.md](docs/release_notes/1-5-0.md).

### Highlights (EN) — v1.5.0

**A route can go through several hops in a row (chains).** Added from the ⋮ menu on *Sources* as a third source kind next to a subscription and a single server. A position may be a node, a subscription group or a Direction, so switching a group changes the path without a restart. The chain then behaves like any other server — Directions pick it up and an auto-select group measures the whole multi-hop route. The **Info** window probes it layer by layer, so the `(+N)` delta names the hop that costs the latency. Needs a core built with `with_lx_chain`.

**Directions replace channels.** A rule points at a named target with its own node filter instead of a node tag: provider tags are regenerated on every subscription update, so a node-targeted rule used to break the moment the provider renamed it. An empty Direction now blocks traffic instead of quietly letting it out past the VPN.

**DNS is configured with forms rather than raw JSON**, a subscription folds into a group with one checkbox instead of four, and settings travel between desktop and phone in a single file (**LX Backup**).

**A full-cycle audit:** 21 defects fixed, several of the class where the core rejected the whole config and left the user without a VPN — a dangling reference or a dependency cycle now degrades one element instead of the entire file.

**Full changelog:** [docs/release_notes/1-5-0.md](docs/release_notes/1-5-0.md).

---

### Выжимка (RU) — v1.4.2

**Окно открывается по RDP и на серверах без GPU** (issue #105). RDP-сессия на Windows Server без GPU отдаёт только OpenGL 1.1, а UI лаунчера нужен 2.1 — окно молча не отрисовывалось. Теперь лаунчер проверяет версию OpenGL до старта UI и при нехватке предлагает в один клик скачать программный рендерер Mesa3D (~24 МБ, зеркало в релизе `mesa3d-26.2.0`, фолбэк через ghproxy); DLL распаковываются рядом с exe, окно открывается сразу, без перезапуска. Откат — удалить три DLL; отключение проверки — `SINGBOX_LAUNCHER_NO_MESA=1`. Подробности: `docs/RDP_OPENGL.ru.md`.

**Полный список изменений:** [docs/release_notes/1-4-2.md](docs/release_notes/1-4-2.md).

### Highlights (EN) — v1.4.2

**The window opens over RDP and on GPU-less servers** (issue #105). An RDP session on Windows Server without a GPU only provides OpenGL 1.1, while the launcher UI needs 2.1 — the window silently failed to render. The launcher now probes the OpenGL version before starting the UI and, when it falls short, offers a one-click download of the Mesa3D software renderer (~24 MB, mirrored in the `mesa3d-26.2.0` release, ghproxy fallback); the DLLs are extracted next to the exe and the window opens immediately, no restart. Rollback — delete the three DLLs; disable the probe with `SINGBOX_LAUNCHER_NO_MESA=1`. Details: `docs/RDP_OPENGL.md`.

**Full changelog:** [docs/release_notes/1-4-2.md](docs/release_notes/1-4-2.md).

---

### Выжимка (RU) — v1.4.1

**Debug API покрывает весь remote-функционал.** Сопряжение и здоровье машин, start/stop/rollback ядра, deploy (ресурсы + конфиг одним вызовом), зеркала состояния визарда per-machine, наблюдаемость (узлы, соединения, DNS, телеметрия хоста) и ресурс-стор; на macOS — группа `/daemon/*`; произвольные REST/gRPC-вызовы к сопряжённому демону с discovery методов. Манифест API объявляет `capabilities`, чтобы агент заранее знал, что умеет сборка.

**Detour через одиночный сервер и ручной config_json.** Пикер «Detour server» предлагает не только группы, но и другие server-источники: хоп адресуется identity-хешем узла и переживает переименования; пропавший хоп выкидывает зависимые ноды из конфига, а не пускает их напрямую. Источник может нести готовый sing-box JSON-объект вместо share-URI — для протоколов без URI-схемы.

**Один битый элемент больше не валит весь конфиг.** Невалидные WireGuard-ключи (например, маскированный `*****` у Proton), осиротевшие ссылки на шаблон после переименования группы и висячие detour-теги деградируют поэлементно с warning в логе — вместо `sing-box check`-отказа всего конфига или отвергнутого деплоя.

**Вкладка Remote пережила перезапуски ядра.** gRPC-подписки (соединения, DNS, статус) переподписываются сами после Deploy/Start/Stop, список серверов восстанавливается без Disconnect/Connect, профайлер показывает путь пакета двумя честными строками `Outbound:`/`Via:`, у машины появилась кнопка Restart (↻).

**Полный список изменений:** [docs/release_notes/1-4-1.md](docs/release_notes/1-4-1.md).

### Highlights (EN) — v1.4.1

**Debug API now covers the whole remote feature set.** Machine pairing and health, core start/stop/rollback, deploy (resources + config in one call), per-machine wizard-state mirrors, observability (nodes, connections, DNS, host telemetry) and the resource store; the `/daemon/*` group on macOS; raw REST/gRPC passthrough to any paired daemon with method discovery. The API manifest advertises `capabilities` so an agent knows up front what the build exposes.

**Detour through a single server, and manual config_json sources.** The "Detour server" picker now offers other single-server sources alongside groups: the hop is referenced by node identity hash and survives renames; a vanished hop drops the dependent nodes from the config instead of silently dialing direct. A source can carry a ready sing-box JSON object instead of a share URI — for protocols without a URI scheme.

**One broken element no longer kills the whole config.** Invalid WireGuard keys (e.g. Proton's masked `*****`), template references orphaned by a group rename, and dangling detour tags now degrade per-element with a warning — instead of a wholesale `sing-box check` failure or a rejected deploy.

**The Remote tab survives core restarts.** gRPC subscriptions (connections, DNS, status) resubscribe on their own after Deploy/Start/Stop, the server list recovers without Disconnect/Connect, the traffic profiler shows the packet path as two honest `Outbound:`/`Via:` lines, and the machine row gained a Restart (↻) button.

**Full changelog:** [docs/release_notes/1-4-1.md](docs/release_notes/1-4-1.md).

---

### Выжимка (RU) — v1.4.0

**У каждой удалённой машины теперь свой конфиг.** Профиль был один на всех: настройка второй машины молча затирала первую, а Deploy отправлял то, что записалось последним, — роутер мог получить конфиг, собранный для VPS. Теперь у каждой машины своя директория: состояние визарда, снапшоты, собранный `config.json`, rule-set'ы и тела подписок. Существующие настройки переезжают автоматически, если сопряжена ровно одна машина.

**Управление машинами собрано в одном месте — вкладки Local и Remote.** Они заменяют Core и Servers: слева список прокси, справа управление. В строке машины видно имя, платформу, адрес и состояние ядра, там же «Настроить», Start/Stop, Deploy, правка и удаление. Кнопка «Настроить» открывает визард на профиле именно этой машины, а Deploy в той же строке отправляет её собственный конфиг — промах «собрал для одной, задеплоил на другую» стал невозможен по конструкции.

**Daemon-режим ядра (macOS).** Ядро VPN может жить внутри долгоживущей системной службы (`sing-box lxd`), а не спавниться лаунчером: sudo один раз при установке, выход из лаунчера может оставлять VPN работать, смена конфига идёт без перезапуска процесса с авто-откатом на последний рабочий. Наблюдаемость (группы, тесты задержки, статус, соединения, логи) — по gRPC. Классический движок остаётся по умолчанию.

**Сломанное сопряжение чинится без потери настроек.** Пере-сопряжение по свежему приглашению меняет пин и клиентский ключ, сохраняя всё имущество машины; настройки можно скопировать с другой машины, не собирая то же самое второй раз.

**Полный список изменений:** [docs/release_notes/1-4-0.md](docs/release_notes/1-4-0.md).

### Highlights (EN) — v1.4.0

**Every remote machine now has its own config.** A single profile used to be shared by all of them: configuring a second machine silently overwrote the first, and Deploy sent whichever config was written last — a router could receive a config built for a VPS. Each machine now owns a directory with its wizard state, snapshots, built `config.json`, rule sets and subscription bodies. Existing setups migrate automatically when exactly one machine is paired.

**Machine management moved into one place: the new Local and Remote tabs.** They replace Core and Servers — proxy list on the left, management on the right. Each machine row shows name, platform, address and core status, with Configure / Start-Stop / Deploy / edit / remove right there. Configure opens the wizard rooted on that machine's profile, and Deploy on the same row sends that machine's own config, so "built for one, deployed to another" is impossible by construction.

**Daemon mode for the core (macOS).** The VPN core can run inside a long-lived system service (`sing-box lxd`) instead of being spawned by the launcher: sudo once at install time, quitting the launcher can keep the VPN up, and config changes swap in-process with an auto-rollback to the last working config. Observability (groups, latency tests, status, connections, logs) flows over gRPC. The classic engine remains the default.

**A broken pairing is repairable without losing the setup.** Re-pairing with a fresh invite swaps the pin and client key while keeping everything the machine owns, and settings can be copied from another machine instead of being built twice.

**Полный список изменений:** [docs/release_notes/1-4-0.md](docs/release_notes/1-4-0.md).

---

### Выжимка (RU) — v1.3.1

**Переключение группы селектора чинится для ядра, запущенного не лаунчером.** Выбор другой группы перезагружал список узлов только если sing-box поднял сам лаунчер. При ядре, запущенном вручную, или при подключении к внешнему Clash API статус менялся, а список продолжал показывать узлы предыдущей группы — сколько бы раз группу ни переключали. Теперь условие — доступность Clash API, а не принадлежность процесса. Заодно устранена гонка: retry-цикл живёт до ~100 секунд, и его поздний ответ затирал список уже выбранной группы.

**Строки групп показывают, какой узел работает прямо сейчас.** Подзаголовок читается как `🚩 [11] fastest ‣ AL:🇫🇷-Франция` — режим, размер пула и текущий выбор ядра. Данные берутся из ответа `/proxies`, который лаунчер и так запрашивает, поэтому дополнительных запросов нет.

**Полный список изменений:** [docs/release_notes/1-3-1.md](docs/release_notes/1-3-1.md).

### Highlights (EN) — v1.3.1

**Selector group switching now works with an externally started core.** Picking a different group reloaded the node list only when sing-box had been launched by the launcher itself. With a manually started core, or when pointed at a remote Clash API endpoint, the status line updated but the list kept showing the previous group's nodes — no matter how many times you switched. The reload is now gated on Clash API reachability rather than process ownership. A related race is fixed too: the retry loop runs for up to ~100 seconds, and its late response used to clobber the list of the newly selected group.

**Group rows show which node is in use right now.** The subtitle reads `🚩 [11] fastest ‣ AL:🇫🇷-Франция` — mode, pool size, and the core's current pick. It comes from the `/proxies` response the launcher already fetches, so there are no extra requests.

**Full changelog:** [docs/release_notes/1-3-1.md](docs/release_notes/1-3-1.md).

---

### Выжимка (RU) — v1.3.0

**Подписка теперь может быть целым конфигом sing-box, а не только списком ссылок.** Раньше любое тело, начинающееся с `{`, давало ноль нод: парсер отвергал его ещё до разбора. Теперь принимаются все четыре формы — одиночный outbound, массив outbound'ов, целый конфиг и массив конфигов, — а вместе с узлами приезжают цепочки `detour` (до 8 хопов, с разрывом колец) и группы `selector`/`urltest`. Группы становятся обычными узлами списка, а не каналами вкладки Outbounds: правила роутинга на них не ссылаются, состав пользователь не редактирует.

**Xray-подписки перестали терять большинство узлов.** Разбирался только VLESS и только один узел на элемент массива — провайдер, отдающий vmess/trojan/shadowsocks/hysteria2 или несколько серверов в одном элементе, терял их целиком. Теперь берутся все узлы и все эти протоколы, распознаются транспорты `xhttp` и `httpupgrade`, а цепочки dialerProxy разворачиваются на любую глубину через любой поддерживаемый протокол. Отдельно решена задача имён: провайдеры намеренно переиспользуют один сервер и как «🇩🇪 Германия», и внутри пула «Авто | Лучший сервер» с техническими тегами — право назвать сервер достаётся элементу с наименьшим числом узлов, поэтому в списке остаются страны, а не `proxy-45-195-228-192-direct`. Пул с балансировщиком при этом становится отдельным узлом-группой, а не пятнадцатью строками.

**Каждый узел подписан, и его можно выключить.** Под тегом — «протокол·транспорт·защита» (`vless·tcp·Reality+Vision`), у групп вместо этого режим и размер пула (`⚖️ [37] по кругу`). Задержка стала цветным кликабельным значением вместо кнопки. По правому клику открывается окно с полной карточкой узла и точным JSON. Отдельные ноды выключаются чекбоксом; выбор привязан к хешу идентичности и переживает обновление подписки, перезапуск и переименование узла провайдером.

**Ядро перепиннуто.** Соединения через тихо умерший путь отваливаются за 15 секунд вместо ~127 секунд молчания — группа узлов наконец видит отказ и перестаёт слать трафик в мёртвый узел.

**Полный список изменений:** [docs/release_notes/1-3-0.md](docs/release_notes/1-3-0.md).

### Highlights (EN) — v1.3.0

**A subscription can now be a whole sing-box config, not just a list of links.** Any body starting with `{` used to yield zero nodes — the parser rejected it before parsing. All four shapes are now accepted (single outbound, outbound array, whole config, array of configs), and `detour` chains (up to 8 hops, with cycles broken) plus `selector`/`urltest` groups come across with the nodes. Groups arrive as ordinary entries in the node list rather than channels in the Outbounds tab: routing rules never reference them and their membership is not user-editable.

**Xray subscriptions stopped losing most of their nodes.** Only VLESS was parsed, and only one node per array element — a provider shipping vmess/trojan/shadowsocks/hysteria2, or several servers in one element, lost them entirely. Every node and all of those protocols are now imported, `xhttp` and `httpupgrade` transports are recognised, and dialerProxy chains follow to any depth through any supported protocol. Naming was solved separately: providers deliberately reuse one server both as «🇩🇪 Germany» and inside an «Auto | Best server» pool full of technical tags — the right to name a server goes to the element with the fewest nodes, so the list keeps countries instead of `proxy-45-195-228-192-direct`. A pool with a balancer becomes a single group node rather than fifteen rows.

**Every node says what it is, and can be switched off.** Under each tag sits «protocol·transport·security» (`vless·tcp·Reality+Vision`); groups show their selection mode and pool size instead (`⚖️ [37] balanced`). Latency became a coloured, clickable value rather than a button. Right-click opens a full node card with the exact outbound JSON. Individual nodes are switched off with a checkbox; the choice is bound to an identity hash and survives subscription updates, restarts and provider-side renames.

**Core re-pinned.** Connections through a silently dead path now fail in 15 seconds instead of hanging ~127 seconds — so a node group actually sees the failure and stops routing into a dead node.

**Full changelog:** [docs/release_notes/1-3-0.md](docs/release_notes/1-3-0.md).

---

### Выжимка (RU) — v1.2.7

**Одна нода с `fp=HelloChrome_120` больше не роняет весь конфиг.** Некоторые списки кладут в `fp=` Go-идентификатор из библиотеки uTLS вместо короткого имени, которое ждёт sing-box. Лаунчер только приводил строку к нижнему регистру, и `hellochrome_120` уезжал в `config.json` как есть — а ядро сверяет это поле с фиксированным набором и на всём остальном прекращает загрузку: `initialize outbound[26]: unknown uTLS fingerprint`. Отказ был не по одной ноде, а по всему конфигу — из-за битого outbound #26 не поднимались и outbound'ы #0–25, то есть VPN не стартовал вовсе. Теперь значение проверяется по набору, который ядро действительно принимает (включая пять неочевидных вариантов Chrome ClientHello — список взят из исходников sing-box, а не по памяти), сырые uTLS-идентификаторы отображаются на своё семейство браузера (`HelloChrome_120` → `chrome`), а нераспознанное отбрасывается — нода деградирует вместо того, чтобы портить конфиг. Ядро без изменений — `1.14.0-lx.5`. Миграция не нужна.

**Полный список изменений:** [docs/release_notes/1-2-7.md](docs/release_notes/1-2-7.md).

### Highlights (EN) — v1.2.7

**A single node with `fp=HelloChrome_120` no longer takes down the whole config.** Some lists ship the uTLS library's Go identifier in `fp=` instead of the short name sing-box expects. The launcher only lowercased it, so `hellochrome_120` landed in `config.json` verbatim — and the core validates that field against a fixed set, aborting on anything else: `initialize outbound[26]: unknown uTLS fingerprint`. The failure was not scoped to that node but to the entire config — outbound #26 being bad meant outbounds #0–25 never started either, so the VPN did not come up at all. The value is now checked against the set the core actually accepts (including five non-obvious Chrome ClientHello variants — the list was taken from sing-box's source, not from memory), raw uTLS identifiers are mapped onto their browser family (`HelloChrome_120` → `chrome`), and anything unrecognised is dropped so the node degrades instead of poisoning the config. Core unchanged — `1.14.0-lx.5`. No migration needed.

**Full changelog:** [docs/release_notes/1-2-7.md](docs/release_notes/1-2-7.md).

---

### Выжимка (RU) — v1.2.6

**Подписки с WebSocket Early Data (`?ed=`) наконец подключаются.** Xray кодирует early data прямо в путь — `"path": "/api/v2/channel?ed=2560"` — вместо отдельного поля. Лаунчер копировал строку как есть, а в sing-box такого соглашения нет: он считал её буквальным путём, сервер не находил маршрута и отвечал `404`. Ноды при этом импортировались нормально и выглядели правильно в интерфейсе — не подключались, и всё. Теперь хвост отделяется в `max_early_data` и `early_data_header_name: "Sec-WebSocket-Protocol"` (именно этот заголовок обязателен: с пустым sing-box шлёт early data в путь по соглашению V2Ray, и Xray-сервер этого не понимает). Отдельно стоит отметить: `sing-box check` такой конфиг всегда принимал — строка с `?ed=` синтаксически законна, поломка была только в рантайме. Ядро без изменений — `1.14.0-lx.5`. Миграция не нужна. (issue #96, спасибо @Septdir за разбор)

**Полный список изменений:** [docs/release_notes/1-2-6.md](docs/release_notes/1-2-6.md).

### Highlights (EN) — v1.2.6

**Subscriptions with WebSocket Early Data (`?ed=`) finally connect.** Xray encodes early data into the path itself — `"path": "/api/v2/channel?ed=2560"` — rather than using a dedicated field. The launcher copied that string straight through, and sing-box has no such convention: it treated the whole thing as a literal path, so the server matched no route and answered `404`. The nodes imported fine and looked correct in the UI — they just would not connect. The tail is now split into `max_early_data` and `early_data_header_name: "Sec-WebSocket-Protocol"` (that exact header is required: left empty, sing-box appends early data to the path per the V2Ray convention, which an Xray server does not understand). Worth noting: `sing-box check` always accepted the broken config — a string containing `?ed=` is syntactically legal, and the failure only ever appeared at runtime. Core unchanged — `1.14.0-lx.5`. No migration needed. (issue #96, thanks @Septdir for the diagnosis)

**Full changelog:** [docs/release_notes/1-2-6.md](docs/release_notes/1-2-6.md).

---

### Выжимка (RU) — v1.2.5

**Вкладки больше не прячутся под заголовком окна при разворачивании из трея (Windows).** Разворачивание перерисовывало окно, пока канва ещё росла до размера контента: GL-viewport брался из размера канвы, а не реального фреймбуфера, кадр рендерился выше буфера, и лишнее срезалось сверху — полоса вкладок уходила под заголовок. Дальше окно догоняло размер, но эта подгонка не ставила dirty-флаг, поэтому битый кадр висел, пока что-нибудь ещё не вызовет перерисовку — отсюда «закономерности нет, проходит само». Теперь после показа окна принудительно ставится перерисовка. На macOS не воспроизводилось. Ядро без изменений — `1.14.0-lx.5`. Миграция не нужна. (issue #92)

Остальное — обслуживание: Fyne 2.7.4 → 2.8.0 (тянет GLFW 3.3 → 3.4; `minos` на macOS остался 11.0 Big Sur+, новых системных зависимостей нет), x/sys 0.45 → 0.47, плюс починка CI — Wayland-заголовки для GLFW 3.4 и пин golangci-lint. Пользовательского поведения это не меняет.

**Полный список изменений:** [docs/release_notes/1-2-5.md](docs/release_notes/1-2-5.md).

### Highlights (EN) — v1.2.5

**The tab strip no longer hides under the title bar when restoring from tray (Windows).** Un-hiding repainted the window while the canvas was still growing to the content's size: the GL viewport came from the canvas size rather than the real framebuffer, so the frame rendered taller than the buffer and the overflow was clipped off the top — taking the tab strip under the caption with it. The window then caught up in size, but that resize left no dirty flag, so the broken frame persisted until something else triggered a repaint — hence "no pattern, clears on its own". A repaint is now forced after the window is shown. Never reproduced on macOS. Core unchanged — `1.14.0-lx.5`. No migration needed. (issue #92)

Everything else is maintenance: Fyne 2.7.4 → 2.8.0 (pulls GLFW 3.3 → 3.4; macOS `minos` stays at 11.0 Big Sur+, no new system dependencies), x/sys 0.45 → 0.47, plus CI repairs — Wayland headers for GLFW 3.4 and a golangci-lint pin. No user-facing behaviour changes.

**Full changelog:** [docs/release_notes/1-2-5.md](docs/release_notes/1-2-5.md).

---

### Выжимка (RU) — v1.2.4

**`null` в urltest-опциях больше не ломает конфиг — и уже испорченный state чинится сам.** Лаунчер мог записать в auto/urltest-outbound `"interval": null, "tolerance": null, "url": null`, после чего ядро отказывалось принимать конфиг целиком: `invalid duration ""`. Хуже того, `null` залипал в `state.json` и переживал перезапуски — «новая версия при старте собирает новый конфиг» не спасало, потому что конфиг пересобирался из уже испорченного состояния, а срабатывало это без единой правки руками. Теперь `null`-оверрайд читается как «оверрайда нет — берём значение из базы», и нода получает обратно свои шаблонные `interval: 5m` / `tolerance: 100` / `url` на первом же чтении. Ядро без изменений — `1.14.0-lx.5`. Миграция не нужна: просто запустите новую версию. (issue #91)

**Полный список изменений:** [docs/release_notes/1-2-4.md](docs/release_notes/1-2-4.md).

### Highlights (EN) — v1.2.4

**`null` in urltest options no longer breaks the config — and a state file already poisoned with it heals itself.** The launcher could write `"interval": null, "tolerance": null, "url": null` into an auto/urltest outbound, after which the core rejected the whole config: `invalid duration ""`. Worse, the `null` stuck in `state.json` and survived restarts — "the new version builds a fresh config at startup" did not help, because the fresh config was rebuilt from the already-poisoned state, and no user edit was needed to trigger it. A `null` override now reads as "no override — take the value from the base", so the node gets its template `interval: 5m` / `tolerance: 100` / `url` back on the very next read. Core unchanged — `1.14.0-lx.5`. No migration needed: just launch the new version. (issue #91)

**Full changelog:** [docs/release_notes/1-2-4.md](docs/release_notes/1-2-4.md).

---

### Выжимка (RU) — v1.2.3

**MASQUE-ноды получили SNI + кеш регистраций WARP.** MASQUE-нода из визарда создавалась с **пустым SNI** и из-за этого не пропускала трафик: туннель вставал, DNS резолвился — нода выглядела живой, но данные не шли и в списке висел `-1`. Теперь поле заранее заполнено случайным именем из пула (🎲 перевыбирает), а пустой SNI перестал быть достижимым состоянием. Второе: **«Add WARP» больше не регистрирует новое устройство на каждый клик** — регистрации кешируются в `state.json` (секция `warp_accounts`, WG и MASQUE раздельно), поэтому H2 и H3 сидят на одном ключе, как в LxBox на Android; галочка «Создать новые ключи» (снята по умолчанию) идёт за свежей регистрацией. Ядро без изменений — `1.14.0-lx.5`. Миграция не нужна. Существующие MASQUE-ноды не переписываются — пересоздайте через Add WARP. Транспорт `h3` не пропускает трафик независимо от SNI (и на десктопе, и на Android) — это открытая проблема на стороне ядра.

**Полный список изменений:** [docs/release_notes/1-2-3.md](docs/release_notes/1-2-3.md).

### Highlights (EN) — v1.2.3

**MASQUE nodes get an SNI + WARP registration cache.** A wizard-generated MASQUE node came out with an **empty SNI** and could not pass traffic: the tunnel established and DNS resolved — the node looked healthy, but no data flowed and it read `-1` in the list. The field is now pre-filled with a random name from the pool (🎲 re-rolls), and an empty SNI is no longer a reachable state. Second: **«Add WARP» no longer enrolls a new device on every click** — registrations are cached in `state.json` (`warp_accounts`, WG and MASQUE separately), so H2 and H3 share one key just like LxBox on Android; the **Create new keys** checkbox (unchecked by default) goes for a fresh one. Core unchanged — `1.14.0-lx.5`. No migration needed. Existing MASQUE nodes are not rewritten — re-add them via Add WARP. The `h3` transport fails to pass traffic regardless of SNI (on desktop and Android alike) — an open core-side problem.

**Full changelog:** [docs/release_notes/1-2-3.md](docs/release_notes/1-2-3.md).

---

### Выжимка (RU) — v1.2.2

**Ядро lx.5 («энергетическая ревизия») + починка паролей из подписок + глубокая ревизия кода.** Ядро запинено на **sing-box-lx 1.14.0-lx.5**: приостановленные WG/AWG-туннели больше не воскресают от выключения экрана или смены сети, idle-suspend не рвёт активные передачи, покинутая urltest-группа перестаёт будить свои ноды (плюс opt-in `route.lx_idle_suspend_reachable` и `urltest.passive_check`). На стороне лаунчера — результат глубокой ревизии: парсер больше **не портит пароли** (двойное декодирование превращало `+` в пробел у trojan/hysteria2/tuic/ssh/socks/naive; сильнее всех страдали SSH-ключи), **одна битая нода больше не валит весь конфиг** (порт вне диапазона и мусорный REALITY-ключ из Xray-JSON деградируют ноду, а не `sing-box check`), выключенное автообновление уважается при старте, а неудачное обновление ядра откатывается на `.old` вместо обрезанного бинаря. Обновить ядро: Core Dashboard → Download/Reinstall. Миграция не нужна.

**Полный список изменений:** [docs/release_notes/1-2-2.md](docs/release_notes/1-2-2.md).

### Highlights (EN) — v1.2.2

**Core lx.5 (energy revision) + subscription-credential fixes + deep code review.** Core pinned to **sing-box-lx 1.14.0-lx.5**: suspended WG/AWG tunnels are no longer resurrected by a screen-off/on or a network change, idle-suspend no longer cuts live transfers, and an abandoned urltest group stops waking its members (plus the opt-in `route.lx_idle_suspend_reachable` and `urltest.passive_check`). On the launcher side, the outcome of a deep review: the parser **no longer corrupts passwords** (a double decode turned `+` into a space for trojan/hysteria2/tuic/ssh/socks/naive; inline SSH keys suffered most), **one bad node no longer breaks the whole config** (an out-of-range port and a junk REALITY key from Xray-JSON now degrade the node instead of failing `sing-box check`), the auto-update opt-out is honoured at startup, and a failed core update rolls back to `.old` instead of leaving a truncated binary. Pull the core via Core Dashboard → Download/Reinstall. No migration needed.

**Full changelog:** [docs/release_notes/1-2-2.md](docs/release_notes/1-2-2.md).

---

### Выжимка (RU) — v1.2.1

**Hotfix: MASQUE / AnyTLS / SSH-ноды теряли поля в config.json.** Генератор конфига (`GenerateNodeJSON`) не имел веток эмиссии для этих трёх схем — всё, что парсер клал в outbound, молча выпадало, доезжали только `tag/type/server/server_port`. Для **WARP (MASQUE) из мастера** это ломало конфиг целиком (`sing-box check`: `masque: at least one of ip/ipv6 is required` — репорт из Telegram); **AnyTLS** терял пароль, **SSH** — все учётные данные. Исправлено + эмиссионные тесты на все три схемы. Данные целы: источники хранили полный URI, после обновления достаточно Update/Rebuild. Миграция не нужна.

**Полный список изменений:** [docs/release_notes/1-2-1.md](docs/release_notes/1-2-1.md).

### Highlights (EN) — v1.2.1

**Hotfix: MASQUE / AnyTLS / SSH nodes lost their fields in config.json.** The config generator (`GenerateNodeJSON`) had no emit branches for these three schemes — everything the parser put into the outbound was silently dropped, leaving only `tag/type/server/server_port`. For **wizard-generated WARP (MASQUE)** this broke the whole config (`sing-box check`: `masque: at least one of ip/ipv6 is required` — reported via Telegram); **AnyTLS** lost its password, **SSH** lost all credentials. Fixed + emission tests for all three schemes. Your data is intact: sources kept the full URI all along — just Update/Rebuild after updating. No migration needed.

**Full changelog:** [docs/release_notes/1-2-1.md](docs/release_notes/1-2-1.md).

---

### Выжимка (RU) — v1.2.0

**Встроенный Cloudflare WARP + рабочий NaiveProxy «из коробки» + FakeIP + loadbalance + AnyTLS + anti-DPI TLS.** Кнопка **Add WARP** на Sources регистрирует WARP-аккаунт и выдаёт готовый AmneziaWG-endpoint; полный конфигуратор открывает все AWG-поля, пресеты обфускации и MASQUE. Ядро запинено на **sing-box-lx 1.14.0-lx.4** — naive работает на всех десктопных платформах (на Windows лаунчер сам ставит `libcronet.dll` при установке ядра), а на ядрах без поддержки naive-ноды деградируются с предупреждением, не ломая конфиг. Плюс FakeIP-пресет, тип outbound `loadbalance` (round-robin + sticky), протокол AnyTLS, anti-DPI TLS-трансформации (fragment / record_fragment / mixed-case SNI) и родное системное окно выбора файла. Миграция не нужна.

**Полный список изменений:** [docs/release_notes/1-2-0.md](docs/release_notes/1-2-0.md).

### Highlights (EN) — v1.2.0

**Cloudflare WARP built in + NaiveProxy working out of the box + FakeIP + loadbalance + AnyTLS + anti-DPI TLS.** The **Add WARP** button on Sources registers a WARP account and produces a ready AmneziaWG endpoint; the full configurator exposes every AWG field, obfuscation presets, and MASQUE. Core pinned to **sing-box-lx 1.14.0-lx.4** — naive works on every desktop platform (on Windows the launcher installs `libcronet.dll` itself during core install), and cores without naive support degrade such nodes with a warning instead of breaking the whole config. Plus the FakeIP preset, the `loadbalance` outbound type (round-robin + sticky), the AnyTLS protocol, anti-DPI TLS transforms (fragment / record_fragment / mixed-case SNI), and a native system file picker. No migration needed.

**Full changelog:** [docs/release_notes/1-2-0.md](docs/release_notes/1-2-0.md).

---

### Выжимка (RU) — v1.1.6

**Фикс запуска на macOS 11 Big Sur + «Добавить источник из файла» + самоописываемый debug API.** Релиз падал при запуске на Big Sur (Go 1.25 проверял TLS через системный API только для macOS 12+) — теперь лаунчер берёт корни из системного keychain и собирается с `minos 11.0`; **проверено на реальном маке Big Sur 11.7.11**. Заодно окно визарда больше не вылезает за маленькие экраны (1280×800). Плюс кнопка **«Добавить из файла»** (`.conf`/`.vpn`/`.txt`) на вкладке Sources и самоописываемый debug API (`GET /` манифест, `GET /help`, кнопка «Копировать инфо API»). Миграция не нужна.

**Полный список изменений:** [docs/release_notes/1-1-6.md](docs/release_notes/1-1-6.md).

### Highlights (EN) — v1.1.6

**macOS 11 Big Sur launch fix + Add source from file + self-describing debug API.** Release builds crashed on launch on Big Sur (Go 1.25 verified TLS via a macOS 12+ system API) — the launcher now loads roots from the system keychain and builds with `minos 11.0`; **verified on a real Mac running Big Sur 11.7.11**. The config wizard window also no longer overflows small (1280×800) screens. Plus an **Add from file** button (`.conf`/`.vpn`/`.txt`) on the Sources tab and a self-describing debug API (`GET /` manifest, `GET /help`, a "Copy API info" button). No migration needed.

**Full changelog:** [docs/release_notes/1-1-6.md](docs/release_notes/1-1-6.md).

---

### Выжимка (RU) — v1.1.5

**Цепочки прокси (detour) + фиксы VLESS flow и User-Agent.** В настройках сервера/подписки появился выбор **Detour-сервера** — все узлы источника идут через выбранную ручную прокси-группу (цепочка клиент → хоп → узел), самоссылки и циклы разрываются автоматически. Плюс два бага, из-за которых узел мог не загрузиться: (1) VLESS `flow` теперь на выходе только `""` или `xtls-rprx-vision` — лишний flow при транспорте и мусорные значения (`none` от x3-ui, deprecated direct/origin/splice) сбрасываются; (2) User-Agent сменён на `LxBox/<v> (desktop; <os>)`, чтобы панели не отдавали JSON-конфиг вместо подписки. Миграция не нужна.

**Полный список изменений:** [docs/release_notes/1-1-5.md](docs/release_notes/1-1-5.md).

### Highlights (EN) — v1.1.5

**Proxy chains (detour) + VLESS flow / User-Agent fixes.** Server/subscription settings now have a **Detour server** picker — every node of a source dials through the chosen manual proxy group (chain: client → hop → node), with self-references and cycles broken automatically. Plus two load-blocking fixes: (1) VLESS `flow` now only ever emits `""` or `xtls-rprx-vision` — a stray flow over a transport and junk values (`none` from x3-ui, the removed direct/origin/splice) are dropped; (2) the User-Agent is now `LxBox/<v> (desktop; <os>)` so panels stop serving a JSON config instead of the subscription. No migration needed.

**Full changelog:** [docs/release_notes/1-1-5.md](docs/release_notes/1-1-5.md).

---

### Выжимка (RU) — v1.1.4

**Диапазонные magic-заголовки AmneziaWG 2.0.** Реальные экспорты AWG 2.0 задают `H1–H4` диапазонами (`43613244-384550127`) — раньше парсер молча выбрасывал все четыре, и handshake не сходился. Теперь диапазоны идут в ядро один в один (`"h1": "N-M"`), ядро выбирает свежее значение на каждый handshake; одиночные значения — числами, как раньше. Плюс warn-диагностика мусора и пересечений заголовков при импорте. **Требуется ядро `1.13.13-lx.6`** — обновите через Core Dashboard → Download/Reinstall.

**Полный список изменений:** [docs/release_notes/1-1-4.md](docs/release_notes/1-1-4.md).

### Highlights (EN) — v1.1.4

**AmneziaWG 2.0 ranged magic headers.** Real AWG 2.0 exports set `H1–H4` as ranges (`43613244-384550127`) — previously the parser silently dropped all four and the handshake never matched. Ranges now flow to the core 1:1 (`"h1": "N-M"`), the core picks a fresh in-range value per handshake; single values stay numbers as before. Plus import-time warnings for garbage and overlapping headers. **Requires core `1.13.13-lx.6`** — update via Core Dashboard → Download/Reinstall.

**Full changelog:** [docs/release_notes/1-1-4.md](docs/release_notes/1-1-4.md).

---

### Выжимка (RU) — v1.1.3

**Импорт Amnezia: `vpn://`-ссылки и голый `.conf`-текст.** Оба формата, которые экспортирует Amnezia VPN / AmneziaWG 2.0, теперь вставляются напрямую: `vpn://…` (содержимое `.vpn`-файла) декодируется в WG/AWG-узел с параметрами обфускации AWG 2.0, а `[Interface]/[Peer]`-текст из `.conf` распознаётся прямо в поле Add (несколько блоков → несколько узлов, ссылки рядом продолжают работать). `MTU = 1420` из амнезиевских конфигов для AWG клампится до безопасного 1280. Миграция не нужна.

**Полный список изменений:** [docs/release_notes/1-1-3.md](docs/release_notes/1-1-3.md).

### Highlights (EN) — v1.1.3

**Amnezia import: `vpn://` links and raw `.conf` text.** Both formats exported by Amnezia VPN / AmneziaWG 2.0 now paste directly: a `vpn://…` link (the `.vpn` file content) decodes into a WG/AWG endpoint with AWG 2.0 obfuscation params, and the raw `[Interface]/[Peer]` text of a `.conf` is recognized right in the Add field (several blocks → several nodes, links pasted alongside keep working). The `MTU = 1420` from Amnezia configs is clamped to a safe 1280 for AWG. No migration needed.

**Full changelog:** [docs/release_notes/1-1-3.md](docs/release_notes/1-1-3.md).

---

### Выжимка (RU) — v1.1.2

**TUIC v5 + фиксы парсинга WireGuard/AmneziaWG.** Добавлен протокол **TUIC v5** — `tuic://`-ссылки парсятся, генерируют рабочий sing-box `tuic` outbound (uuid/password, congestion_control, udp_relay_mode, zero-RTT, heartbeat, обязательный TLS с ALPN/SNI/insecure/uTLS) и делятся обратно в URI. Плюс два бага WG/AWG из v1.1.1: (1) сырой `/` в base64-приватном ключе ломал разбор — узел был в Sources, но пропадал из Preview; (2) голый адрес без `/32` (`172.16.0.2`, как в стандартных конфигах AmneziaWG) не давал ядру стартовать (`netip.ParsePrefix: no '/'`). Оба исправлены. Миграция не нужна.

**Полный список изменений:** [docs/release_notes/1-1-2.md](docs/release_notes/1-1-2.md).

### Highlights (EN) — v1.1.2

**TUIC v5 + WireGuard/AmneziaWG parse fixes.** Adds the **TUIC v5** protocol — `tuic://` links are parsed, generate a working sing-box `tuic` outbound (uuid/password, congestion_control, udp_relay_mode, zero-RTT, heartbeat, mandatory TLS with ALPN/SNI/insecure/uTLS), and round-trip back to a URI. Plus two WG/AWG bugs from v1.1.1: (1) a raw `/` in a base64 private key broke parsing — the node sat in Sources but vanished from Preview; (2) a bare address with no `/32` (`172.16.0.2`, as in standard AmneziaWG configs) blocked the core from starting (`netip.ParsePrefix: no '/'`). Both fixed. No migration needed.

**Full changelog:** [docs/release_notes/1-1-2.md](docs/release_notes/1-1-2.md).

---

### Выжимка (RU) — v1.1.1

**Windows 7 переходит на форк-ядро — XHTTP + AmneziaWG 2.0 на всех платформах.** Форк [`sing-box-lx`](https://github.com/Leadaxe/sing-box-lx) начал собирать сборку для **Windows 7 (32-бит, `windows-386-legacy-windows-7`)**, поэтому Win7 больше не откатывается на upstream SagerNet `1.13.12` — лаунчер качает на Win7 то же форк-ядро, что и везде. Win7-пользователи впервые получают **XHTTP** и обфускацию **AmneziaWG 2.0**. Удалена ставшая мёртвой legacy/SourceForge-машинерия (`Win7LegacyVersion`, `SingboxLegacyRepo`, SF-фоллбэк). Ядро запиннено на `v1.13.13-lx.5`. Обновить: Core Dashboard → Download/Reinstall.

**Полный список изменений:** [docs/release_notes/1-1-1.md](docs/release_notes/1-1-1.md).

### Highlights (EN) — v1.1.1

**Windows 7 joins the fork core — XHTTP + AmneziaWG 2.0 on every platform.** The [`sing-box-lx`](https://github.com/Leadaxe/sing-box-lx) fork now publishes a **Windows 7 (32-bit, `windows-386-legacy-windows-7`)** build, so Win7 no longer falls back to upstream SagerNet `1.13.12` — the launcher downloads the same fork core on Win7 as everywhere else. Win7 users get **XHTTP** and **AmneziaWG 2.0** obfuscation for the first time. The now-dead legacy/SourceForge download machinery (`Win7LegacyVersion`, `SingboxLegacyRepo`, the SF fallback) is removed. Core pinned to `v1.13.13-lx.5`. Pull it from Core Dashboard → Download/Reinstall.

**Full changelog:** [docs/release_notes/1-1-1.md](docs/release_notes/1-1-1.md).

---

### Выжимка (RU) — v1.1.0

**Большое обновление: форк-ядро, XHTTP и AmneziaWG.** Лаунчер переключился с upstream-ядра SagerNet на **форк [`sing-box-lx`](https://github.com/Leadaxe/sing-box-lx) (v1.13.13-lx.3)**, который собирает `with_xhttp` + `with_awg` и потому запускает две клиентские фичи, недоступные в upstream. **XHTTP** (чинит тихую регрессию): узлы `type=xhttp` больше не деградируют в `httpupgrade` — честно парсятся, эмитятся в `config.json` и round-trip'ятся в share-URI (VLESS/VMess/Trojan), плюс исправлена путаница `httpupgrade ⇄ xhttp`. **AmneziaWG 2.0**: WireGuard-узлы несут `jc/jmin/jmax`, `s1`–`s4`, `h1`–`h4` и CPS-пакеты `i1`–`i5` из `wireguard://`/`awg://`, эмитятся в `endpoints[]`; **MTU AWG клампится до 1280**, иначе S3/S4-паддинг ломает данные при сохранённом handshake. **Debug API**: кнопка «Перегенерировать токен». **Windows 7 (32-бит)** остаётся на upstream `1.13.12` (без XHTTP/AWG) — не ломается. Обновить ядро: Core Dashboard → Download/Reinstall.

**Полный список изменений:** [docs/release_notes/1-1-0.md](docs/release_notes/1-1-0.md).

### Highlights (EN) — v1.1.0

**Big update: fork core, XHTTP & AmneziaWG.** The launcher switched off the upstream SagerNet core onto the **[`sing-box-lx`](https://github.com/Leadaxe/sing-box-lx) fork (v1.13.13-lx.3)**, which builds `with_xhttp` + `with_awg` and therefore runs two client features upstream can't. **XHTTP** (fixes a silent regression): `type=xhttp` nodes no longer degrade to `httpupgrade` — they're parsed, generated into `config.json`, and round-tripped to share URIs (VLESS/VMess/Trojan); the `httpupgrade ⇄ xhttp` mislabeling is fixed. **AmneziaWG 2.0**: WireGuard nodes carry `jc/jmin/jmax`, `s1`–`s4`, `h1`–`h4` and CPS packets `i1`–`i5` from `wireguard://`/`awg://`, generated into `endpoints[]`; **AWG MTU is clamped to 1280**, or the S3/S4 padding breaks data while the handshake still succeeds. **Debug API**: a "Regenerate token" button. **Windows 7 (32-bit)** stays on upstream `1.13.12` (no XHTTP/AWG) — nothing breaks. Pull the new core via Core Dashboard → Download/Reinstall.

**Full changelog:** [docs/release_notes/1-1-0.md](docs/release_notes/1-1-0.md).

---

### Выжимка (RU) — v1.0.0

**Первый стабильный релиз — выходим из тестирования.** После долгого 0.x-цикла конфигуратор, пайплайн подписок/пресетов/outbound/DNS/правил, Debug API и сборки macOS + Windows (вкл. Win7) считаются production-ready. Содержимое накопилось с v0.9.9. **Template engine получил `#if`** (SPEC 067) — условное включение полей по выражениям с предикатами (`#in`/`#not`/`#notEmpty`/`#matches`…) и namespace `@runtime.*`; это разблокировало multi-rule presets и аутентификацию **proxy-in по логину/паролю**. **Аудит безопасности** (SPEC 068) закрыл 10 верифицированных находок (в т.ч. critical-баг с потерей rules/DNS при headless-Save на legacy state). **Архитектурный рефактор** (SPEC 070): `docs/ARCHITECTURE.md` переписан вокруг 8-слойной модели с ADR + крупная уборка кода (SPEC 069, 304 находки). UX: **подписки и серверы можно переупорядочивать** (↑/↓, сохраняется), **ссылка на поддержку провайдера** в строке источника, **«Fetch now»** для выключенных подписок, **очистка неиспользуемых `.srs`**, **маскированные поля для `type:"secret"`**. Починены DNS-скаляры/template-серверы на Save/reopen; усилена очистка NLA/ghost-TUN на Windows. **Breaking (только кастомные шаблоны):** outer `if`/`if_or` теперь требуют `@`-префикс — bundled-шаблон мигрирован автоматически.

**Полный список изменений:** [docs/release_notes/1-0-0.md](docs/release_notes/1-0-0.md).

### Highlights (EN) — v1.0.0

**First stable release — out of testing.** After an extended 0.x cycle, the configurator, the subscription/preset/outbound/DNS/rules pipeline, the Debug API, and the macOS + Windows (incl. Win7) builds are considered production-ready. Contents accumulated since v0.9.9. **The template engine gained `#if`** (SPEC 067) — conditional field inclusion via an expression language (`#in`/`#not`/`#notEmpty`/`#matches`…) and a `@runtime.*` namespace; this unblocked multi-rule presets and **proxy-in username/password authentication**. A **threat-model audit** (SPEC 068) fixed 10 verified findings (incl. a critical bug that dropped rules/DNS on a headless Save of a legacy state). An **architecture refactor** (SPEC 070): `docs/ARCHITECTURE.md` rewritten around an 8-layer model with ADRs, plus a large code-cleanup pass (SPEC 069, 304 findings). UX: **subscriptions and servers can be reordered** (↑/↓, persisted), a **provider support link** per source row, **"Fetch now"** for disabled subscriptions, **unused `.srs` cleanup**, and **masked fields for `type:"secret"`**. DNS scalars/template-servers now persist correctly on Save/reopen; NLA/ghost-TUN cleanup hardened on Windows. **Breaking (custom templates only):** outer `if`/`if_or` now require an `@`-prefix — the bundled template is migrated automatically.

**Full changelog:** [docs/release_notes/1-0-0.md](docs/release_notes/1-0-0.md).

---

### Выжимка (RU) — v0.9.9

Большой UX-релиз. Settings переехали в отдельное окно, открываемое кликом по табу `⚙️` — таб работает как кнопка; внутри Subscriptions / Language / Идентификация устройства / Debug API в одной полосе скролла. Servers tab подключается к удалённым Clash API (sing-box на роутере, mihomo на VPS, другой инстанс лаунчера) — кнопка ⚙ в шапке таба, badge `🏠 Local` / `🌐 host:port`. Подписки получили кастомное User-Agent поле для провайдеров, режущих наш default. В Outbound Edit диалоге появился picker эмодзи-флагов для построения фильтр-regex'а с live-preview node-list. На Windows 7 phantom TUN адаптеры теперь автоматически чистятся. SPEC 066 убрала фантомный `tun_builtin` toggle. Новый Debug API endpoint `GET/PATCH /settings/user-agent`, документация API доступна в `docs/API.md`.

**Полный список изменений:** [docs/release_notes/0-9-9.md](docs/release_notes/0-9-9.md).

### Highlights (EN) — v0.9.9

Major UX release. Settings moved to a separate window opened from the `⚙️` tab — the tab acts as a button; inside, Subscriptions / Language / Subscription identification / Debug API live on one scrollable column. Servers tab can now connect to remote Clash API endpoints (sing-box on a router, mihomo on a VPS, another launcher instance) — gear button in the tab header, `🏠 Local` / `🌐 host:port` badge. Subscriptions got a custom User-Agent field for providers that reject our default. The Outbound Edit dialog gained an emoji flag picker for building filter regexes with a live preview of which nodes match. Windows 7 phantom TUN adapters are now auto-cleaned. SPEC 066 dropped the phantom `tun_builtin` toggle. New Debug API endpoint `GET/PATCH /settings/user-agent`; full API reference docs available at `docs/API.md`.

**Full changelog:** [docs/release_notes/0-9-9.md](docs/release_notes/0-9-9.md).

---

### Выжимка (RU) — v0.9.8.1

Hotfix поверх v0.9.8 — пользовательские SRS-правила теперь работают end-to-end. До этого релиза user-добавленное SRS-правило либо теряло скачанный `.srs` файл при следующем rebuild (orphan GC мисматчил filename), либо — после file-name фикса в v0.9.8 — при повторном открытии диалога редактирования молча переключалось в "Custom JSON" с пустым body. Оба пути закрыты; других изменений поведения нет.

**Полный список изменений:** [docs/release_notes/0-9-8-1.md](docs/release_notes/0-9-8-1.md).

### Highlights (EN) — v0.9.8.1

Hotfix on top of v0.9.8 — user-defined SRS rules now actually work end-to-end. Before this release a user-added SRS rule would either lose its downloaded `.srs` file at the next rebuild (orphan GC mismatched filename), or — after the file-name fix in v0.9.8 — reopen the rule editor and find the type silently switched to "Custom JSON" with an empty body. Both paths are closed; no other behavior changes.

**Full changelog:** [docs/release_notes/0-9-8-1.md](docs/release_notes/0-9-8-1.md).

---

### Выжимка (RU) — v0.9.8

Plumbing + quality релиз поверх v0.9.7: **sing-box обновлён до 1.13.12** на modern и Win7-legacy сборках, **Win7-релиз теперь корректно показывает версию** (раньше шёл с `v-local-test` из-за бага в CI ldflags), задокументирован **workaround OpenGL через Mesa3D** для старого Win7-железа (Intel HD 1xxx-2xxx), **главное окно теперь работает параллельно с конфигуратором** (был невидимый overlay, который перехватывал клики), **вкладка DNS Rules стала единым ordered списком** с drag ↑↓ (preset 🔗 и user → правила можно перемешивать). За кулисами: **README переписан** вокруг platform-level позиционирования с 6 hero-скриншотами + 3 независимых CI-бага найдены и исправлены (Win7 ldflags инжектил в несуществующий символ, Windows test-фейлы молча проглатывались `set ERRORLEVEL` трапом, Linux/macOS падал на `.gitignore`-проглоченной фикстуре).

**Полный список изменений:** [docs/release_notes/0-9-8.md](docs/release_notes/0-9-8.md).

### Highlights (EN) — v0.9.8

Plumbing + quality release on top of v0.9.7: **sing-box bumped to 1.13.12** on both modern and Win7-legacy builds, **Win7 release now reports the correct version** (was shipping with `v-local-test` due to a CI ldflags bug), **Mesa3D OpenGL workaround documented** for legacy Win7 hardware (Intel HD 1xxx-2xxx), **main window now usable in parallel with the configurator** (an invisible overlay was intercepting clicks), **DNS Rules tab is now a single ordered list** with drag ↑↓ (preset 🔗 and user → rules can be freely interleaved). Behind the scenes: **README rewrite** around platform-level positioning with 6 hero screenshots + 3 independent CI bugs found and fixed (Win7 ldflags injecting into a non-existent symbol, Windows test failures silently swallowed by a `set ERRORLEVEL` trap, Linux/macOS failing on a `.gitignore`-swallowed fixture).

**Full changelog:** [docs/release_notes/0-9-8.md](docs/release_notes/0-9-8.md).

---

### Выжимка (RU) — v0.9.7

Quality-of-life релиз поверх v0.9.6: появился **Профайлер трафика** (новое окно с вкладки Diagnostics — live DNS/TCP/UDP события с привязкой к процессам, per-process recording, verbose toggle). Починили две неприятные регрессии — user-добавленные **DNS-серверы и правила** больше не пропадают после reopen configurator'а, и dropdown «Saved states» на главном экране теперь спрашивает перед перезаписью текущего state.json (раньше тихо стирал). **Правила** стали понятнее: preset-правила из библиотеки префиксованы 🔗, а если у enabled preset'а .srs файл не скачан — появляется ⚠ и launcher тихо скачивает в фоне. Debug API получил ~15 новых endpoint'ов по SPEC 053–059 для скриптинга/автоматизации.

**Полный список изменений:** [docs/release_notes/0-9-7.md](docs/release_notes/0-9-7.md).

### Highlights (EN) — v0.9.7

Quality-of-life release on top of v0.9.6: **Traffic Profiler** ships (new window from the Diagnostics tab — live DNS/TCP/UDP events with process attribution, per-process recording, verbose toggle). Two nasty regressions fixed — user-added **DNS servers and rules** no longer vanish after reopening the configurator, and the **Saved-states** dropdown on the main screen now prompts before overwriting the current state.json (previously silent wipe). **Rules tab** got clearer: preset-library rules are prefixed with 🔗, and if an enabled preset's .srs file isn't downloaded yet a ⚠ badge appears while the launcher silently fetches it in the background. Debug API gains ~15 new endpoints covering SPEC 053–059 for scripting and automation.

**Full changelog:** [docs/release_notes/0-9-7.md](docs/release_notes/0-9-7.md).

---

### Выжимка (RU) — v0.9.6

Пресеты теперь делают всё сразу: один клик — и preset настраивает DNS, добавляет правила маршрутизации, добавляет нужные outbound'ы и патчит существующие. Выключаешь preset — всё чисто исчезает. Правила в твоей конфигурации больше не копии, а ссылки на template — обновления template приходят к тебе автоматически. Outbounds стали гибче: удалять можно любой кроме одного защищённого (`proxy-out` 🔒), а случайно удалённые template-outbound'ы возвращаются одним кликом по кнопке «Restore missing». DNS почищен — убран мёртвый чекбокс `independent_cache` (sing-box 1.14 deprecation) и лишние дефолтные DNS-серверы.

**Полный список изменений:** [docs/release_notes/0-9-6.md](docs/release_notes/0-9-6.md).

### Highlights (EN) — v0.9.6

Presets now do everything at once: one click and a preset sets up DNS, adds routing rules, adds the outbounds it needs, and patches existing ones. Disable the preset and all of it cleanly disappears. Rules in your config are no longer copies but references to the template — template updates flow through automatically. Outbounds got more flexible: you can delete any outbound except one protected one (`proxy-out` 🔒), and accidentally deleted template outbounds come back in one click via the new «Restore missing» button. DNS is cleaner — removed the dead `independent_cache` checkbox (sing-box 1.14 deprecation) and stale default DNS servers.

**Full changelog:** [docs/release_notes/0-9-6.md](docs/release_notes/0-9-6.md).

---

### Выжимка (RU) — v0.9.5

Точечный фикс — продолжение чистки последствий двойного хранилища из SPEC 045/052. Configurator → Outbounds: добавление нового outbound со Scope ≠ "For All" или edit с переключением Scope теперь сохраняются при Save (раньше запись пропадала). Корень тот же что у v0.9.4 `route.final` — Outbounds tab был единственным surface, мутирующим legacy ParserConfig напрямую без обратной sync в canonical `Sources[i].Outbounds`. Аудит остальных tabs показал что больше дыр того же класса нет. Миграция не нужна — баг был строго на write-side, существующие state.json грузятся корректно. Спасибо Michael M за очередной точный репорт.

**Полный список изменений:** [docs/release_notes/0-9-5.md](docs/release_notes/0-9-5.md).

### Highlights (EN) — v0.9.5

Single-fix point release — continuing cleanup of dual-storage residue from SPEC 045/052. Configurator → Outbounds: adding a new outbound with Scope ≠ "For All", or editing existing with a Scope switch, now persists on Save (previously vanished from list). Root cause same family as v0.9.4 `route.final` — Outbounds tab was the only surface mutating legacy ParserConfig directly without back-sync to canonical `Sources[i].Outbounds`. Audit of other tabs confirms no other dual-book patterns remain. No migration needed — the bug was strictly write-side, existing state.json files load fine. Thanks Michael M for another precise report.

**Full changelog:** [docs/release_notes/0-9-5.md](docs/release_notes/0-9-5.md).

---

### Выжимка (RU) — v0.9.4

Два фикса. **`route.final` из Configurator → Rules → Final outbound теперь действительно применяется** — раньше выбор пользователя молча игнорировался и весь не-матченный трафик уходил через template-default `proxy-out` (репорт от Michael M). Корень: presenter писал в `config_params`, build pipeline имел TODO на чтение этого поля, плюс template хардкодил `final` вместо substitution `@route_final`. Унифицировано через template-var канал (как `dns_final`); существующие state.json мигрируются автоматически на первом Save. **Новый dropdown «TLS root certificate store»** в Configurator → Settings (System / Mozilla CA bundle / Chrome Root Store) — однокликовый escape от сломанного Windows cert store ([sing-box `certificate.store`](https://sing-box.sagernet.org/configuration/certificate/)). Default `system` сохраняет текущее поведение.

**Полный список изменений:** [docs/release_notes/0-9-4.md](docs/release_notes/0-9-4.md).

### Highlights (EN) — v0.9.4

Two fixes. **`route.final` from Configurator → Rules → Final outbound is now actually applied** — previously the user's choice was silently ignored and all unmatched traffic went via template default `proxy-out` (reported by Michael M). Root cause: presenter wrote to `config_params`, build pipeline had a TODO for reading it, plus the template hardcoded `final` instead of using `@route_final` substitution. Unified via the template-var channel (matching `dns_final`); existing state.json files migrate silently on first Save. **New «TLS root certificate store» dropdown** in Configurator → Settings (System / Mozilla CA bundle / Chrome Root Store) — one-click escape from broken Windows cert stores ([sing-box `certificate.store`](https://sing-box.sagernet.org/configuration/certificate/)). Default `system` keeps current behavior.

**Full changelog:** [docs/release_notes/0-9-4.md](docs/release_notes/0-9-4.md).

---

### Выжимка (RU) — v0.9.3

Точечный релиз с одним фиксом: **NaïveProxy outbound'ы теперь авторизуются** ([#69](https://github.com/Leadaxe/singbox-launcher/issues/69), [PR #67](https://github.com/Leadaxe/singbox-launcher/pull/67)). На v0.8.8 — v0.9.2 `GenerateNodeJSON` не эмитил `username` / `password` / `quic` / `extra_headers` для naive — sing-box молча получал outbound без credentials и не подключался. Добавлен emit-блок по образцу vless/trojan/hysteria. Спасибо [@hippus](https://github.com/hippus) за отчёт и PR.

**Полный список изменений:** [docs/release_notes/0-9-3.md](docs/release_notes/0-9-3.md).

### Highlights (EN) — v0.9.3

Single-fix point release: **NaïveProxy outbounds now actually authenticate** ([#69](https://github.com/Leadaxe/singbox-launcher/issues/69), [PR #67](https://github.com/Leadaxe/singbox-launcher/pull/67)). On v0.8.8 — v0.9.2, `GenerateNodeJSON` had no naive case-block — sing-box silently received a credential-less outbound and refused to connect. Adds the missing emit branch mirroring vless / trojan / hysteria patterns. Thanks to [@hippus](https://github.com/hippus) for the report and the PR.

**Full changelog:** [docs/release_notes/0-9-3.md](docs/release_notes/0-9-3.md).

---

### Выжимка (RU) — v0.9.2

Hotfix-релиз. SRS rule-sets снова попадают в `config.json` только как `type: local` — восстановлено поведение v0.8.x, потерянное в v0.9.0/v0.9.1 рефакторе. На cold-start v0.9.x sing-box падал с `FATAL: start service: initialize rule-set ... v2ray-http-upgrade: unexpected status: 404` потому что пытался скачивать remote rule-sets через VPN-прокси. Build pipeline теперь эмитит local-only (с проверкой существования файла, error если нет), UI gate блокирует enable rule до успешного download. **Auto-rebuild после Save / Update**: убран toggle `Auto Rebuild on Change` и дублирующая кнопка `Refresh & Rebuild` — обычный Update делает оба прохода. **Content-addressed SRS tag** для user-added rules (`<filename>-<hash8(URL)>`), коллизии невозможны. **Orphan GC** для `bin/rule-sets/` после каждого rebuild с union тегов из всех `wizard_states/*.json`. Существующие сломанные установки лечатся автоматически на следующем Save.

**Полный список изменений:** [docs/release_notes/0-9-2.md](docs/release_notes/0-9-2.md).

### Highlights (EN) — v0.9.2

Hotfix release. SRS rule-sets are once again emitted into `config.json` strictly as `type: local` — restoring v0.8.x behavior that v0.9.0/v0.9.1 architecture refactor accidentally broke. On cold-start v0.9.x, sing-box died with `FATAL: start service: initialize rule-set ... v2ray-http-upgrade: unexpected status: 404` because it tried to fetch remote rule-sets through the VPN proxy. The build pipeline now emits local-only (with file-existence check, error if missing); UI gate blocks rule enable until the SRS file is present. **Auto-rebuild after Save / Update**: the `Auto Rebuild on Change` toggle and the duplicate `Refresh & Rebuild` button are gone — the regular Update does both passes. **Content-addressed SRS tag** for user-added rules (`<filename>-<hash8(URL)>`), collisions impossible. **Orphan GC** for `bin/rule-sets/` after every rebuild, scanning the union of tags across all `wizard_states/*.json`. Existing broken installs heal automatically on the next Save.

**Full changelog:** [docs/release_notes/0-9-2.md](docs/release_notes/0-9-2.md).

---

### Выжимка (RU) — v0.9.1

Hotfix к v0.9.0. Чистая инсталляция (без `state.json`) ловила `FATAL: default outbound not found: proxy-out` от sing-box и неинформативный «Refresh failed: load state: state: file not found» с per-source кнопки Refresh. Корни: (1) `loadConfigFromFile` при загрузке шаблона заполнял только `model.ParserConfigJSON`, но не canonical `model.GlobalOutbounds` → state.json уезжал с пустыми outbounds → config.json без `proxy-out` / `auto-proxy-out` селекторов; (2) `RefreshSingleSubscription` делал `state.Load` до мутации, на cold-start падал. Двойной фикс: канонический `GlobalOutbounds` теперь seed'ится из template, плюс heal-on-empty в `restoreParserConfig` лечит уже сломанный state. Новый `RefreshSourceInPlace(*Source)` работает с in-memory указателем без обращения к state.json (правильное per-source decoupling per SPEC 052). Cold-start `[ERROR]` шум в логе (`LoadClashAPIConfig`, `clash_api_tab`) демонтирован до DEBUG для `os.IsNotExist`. Текст диалога «Configuration Not Found» обновлён во всех 11 локалях под актуальный SPEC 045/052 поток.

**Полный список изменений:** [docs/release_notes/0-9-1.md](docs/release_notes/0-9-1.md).

### Highlights (EN) — v0.9.1

Hotfix for v0.9.0. Clean installs (no prior `state.json`) hit `FATAL: default outbound not found: proxy-out` from sing-box and the unfriendly `Refresh failed: load state: state: file not found` from the per-source Refresh button. Root causes: (1) `loadConfigFromFile` populated only `model.ParserConfigJSON` from the template but not canonical `model.GlobalOutbounds` → state.json saved with empty outbounds → config.json missing `proxy-out` / `auto-proxy-out` selectors; (2) `RefreshSingleSubscription` did `state.Load` before mutating, failed on cold start. Two-part fix: canonical `GlobalOutbounds` is now seeded from the template, plus heal-on-empty in `restoreParserConfig` repairs already-broken state. New `RefreshSourceInPlace(*Source)` works on in-memory pointers without touching `state.json` (the proper per-source decoupling per SPEC 052). Cold-start `[ERROR]` log noise (`LoadClashAPIConfig`, `clash_api_tab`) demoted to DEBUG for `os.IsNotExist`. The "Configuration Not Found" dialog text was refreshed in all 11 locales for the current SPEC 045 / 052 flow.

**Full changelog:** [docs/release_notes/0-9-1.md](docs/release_notes/0-9-1.md).

---

### Выжимка (RU) — v0.9.0

Кратко: **переработан слой подписок** — `state.json` v5 c per-source метаданными (`profile_title`, квота, expire, last_fetched_at, статус, ошибки, превью), сырые тела в `bin/subscriptions/<id>.raw`, `bin/outbounds.cache.json` ушёл, Rebuild парсит `.raw` напрямую без сети, авто-миграция v2-v4. **Авто-обновление переписано на события**: per-source 1ч heartbeat, 15с retry, immediate retry по `VpnStateChanged`/`ProxyActiveChanged`, 5с cooldown на источник, state-level mutex на load→mutate→save. **Pinned-ядро и шаблон** ([SPEC 046](SPECS/046-F-C-PINNED_CORE_AND_TEMPLATE/SPEC.md)): `RequiredCoreVersion`, `RequiredTemplateRef` (через `-ldflags`), нет больше «Update to vX.Y.Z» от GitHub-poll'а; на апгрейде шаблон инвалидируется. **Один in-place toast подписок под Exit** вместо попап-диалогов; per-source прогресс «Fetching N/M». **Soft-cap 150 нод** для авто-пинга после connect/wake (порог через `auto_ping_after_connect_max_proxies`). **`GET /debug/snapshot`**, **типизированная event-шина** (`core/events`). **Фикс [issue #68](https://github.com/Leadaxe/singbox-launcher/issues/68)**: VLESS `packetEncoding` теперь allow-list (`xudp`/`packetaddr`), `none` молча дропается — sing-box больше не падает с `panic: unknown value` ([SPEC 049](SPECS/049-Q-O-SINGBOX_PACKET_ENCODING_PANIC/SPEC.md)). **Multi-stage GC** теперь видит все `bin/wizard_states/*.json` — `.raw` соседних стейджей не съедаются. Спеки: [**052** connections redesign](SPECS/052-F-C-CONNECTIONS_REDESIGN/SPEC.md), [**046** pinned core+template](SPECS/046-F-C-PINNED_CORE_AND_TEMPLATE/SPEC.md), [**047** typed event bus](SPECS/047-F-C-TYPED_EVENT_BUS/SPEC.md), [**049** packet_encoding panic](SPECS/049-Q-O-SINGBOX_PACKET_ENCODING_PANIC/SPEC.md), [**038 SUB_SPEC_SNAPSHOT**](SPECS/038-F-C-DEBUG_API/SUB_SPEC_SNAPSHOT.md), [**039 §1.3** auto-ping cap](SPECS/039-F-C-SETTINGS_TAB_PREFERENCES/SPEC.md).

**Полный список изменений:** [docs/release_notes/0-9-0.md](docs/release_notes/0-9-0.md).

### Highlights (EN) — v0.9.0

In short: **subscription layer reworked** — `state.json` v5 with per-source metadata (`profile_title`, quota, expire, `last_fetched_at`, status, error count, preview), raw bodies cached at `bin/subscriptions/<id>.raw`, `bin/outbounds.cache.json` retired, Rebuild parses `.raw` directly with no network round-trip, v2-v4 auto-migration. **Auto-update rewritten as event-driven**: per-source 1h heartbeat, 15s retry, immediate retry on `VpnStateChanged`/`ProxyActiveChanged`, 5s per-source cooldown, state-level mutex on load→mutate→save. **Pinned core and template** ([SPEC 046](SPECS/046-F-C-PINNED_CORE_AND_TEMPLATE/SPEC.md)): `RequiredCoreVersion`, `RequiredTemplateRef` (via `-ldflags`), no more "Update to vX.Y.Z" GitHub-poll nudges; template invalidated on launcher upgrade. **Single in-place subscription status toast under Exit** replaces popup dialogs; per-source progress "Fetching N/M". **150-node soft cap** for auto-ping after connect/wake (tunable via `auto_ping_after_connect_max_proxies`). **`GET /debug/snapshot`**, **typed event bus** (`core/events`). **[Issue #68](https://github.com/Leadaxe/singbox-launcher/issues/68) fix**: VLESS `packetEncoding` is now allow-listed (`xudp`/`packetaddr`), `none` silently dropped — sing-box no longer panics with `unknown value` ([SPEC 049](SPECS/049-Q-O-SINGBOX_PACKET_ENCODING_PANIC/SPEC.md)). **Multi-stage GC** now scans all `bin/wizard_states/*.json` so neighbouring stages' `.raw` files survive. Specs: [**052** connections redesign](SPECS/052-F-C-CONNECTIONS_REDESIGN/SPEC.md), [**046** pinned core+template](SPECS/046-F-C-PINNED_CORE_AND_TEMPLATE/SPEC.md), [**047** typed event bus](SPECS/047-F-C-TYPED_EVENT_BUS/SPEC.md), [**049** packet_encoding panic](SPECS/049-Q-O-SINGBOX_PACKET_ENCODING_PANIC/SPEC.md), [**038 SUB_SPEC_SNAPSHOT**](SPECS/038-F-C-DEBUG_API/SUB_SPEC_SNAPSHOT.md), [**039 §1.3** auto-ping cap](SPECS/039-F-C-SETTINGS_TAB_PREFERENCES/SPEC.md).

**Full changelog:** [docs/release_notes/0-9-0.md](docs/release_notes/0-9-0.md).

---

### Выжимка (RU) — v0.8.8

Кратко: **поддержка NaïveProxy** в парсере подписок и share-URI энкодере (`naive+https://` / `naive+quic://`, требует sing-box ≥ 1.13.0 со сборкой `with_naive_proxy`); **macOS wake-from-sleep re-sync** через IOKit `IORegisterForSystemPower` — закрытие SPEC 011 на всех платформах. **Честный тост Update**: при failures показывает `2/3 source(s) succeeded (1 failed)` вместо общего «successfully»; «молчаливый ноль» считается failure. **Tooltips на Update / Restart** показывают горячие клавиши (Cmd/Ctrl + U/R). **Фикс шаблона визарда**: object-форма `options: [{title, value}]` теперь принудительно даёт `type: "enum"` (строгий дропдаун) — лечит баг URLTest, когда подпись «5m (default)» уезжала в config вместо значения `5m`. URLTest-vars в `bin/wizard_template.json` приведены в порядок: `urltest_url` plain-string options + combo, `urltest_interval/tolerance` явно `enum`. **CI**: per-version release-notes файл обязателен, новый runbook `docs/RELEASE_PROCESS.md`. `FallbackVersion` 1.13.6 → 1.13.11. Заведены спеки на v0.9.x: [**045** state/config decoupling](SPECS/045-F-C-STATE_CONFIG_DECOUPLING/SPEC.md) (по образцу LxBox), [**046** pinned core + template](SPECS/046-F-C-PINNED_CORE_AND_TEMPLATE/SPEC.md).

**Полный список изменений:** [docs/release_notes/0-8-8.md](docs/release_notes/0-8-8.md).

### Highlights (EN) — v0.8.8

In short: **NaïveProxy support** in the subscription parser and share-URI encoder (`naive+https://` / `naive+quic://`, requires sing-box ≥ 1.13.0 with `with_naive_proxy`); **macOS wake-from-sleep re-sync** via IOKit `IORegisterForSystemPower` — closes SPEC 011 on all platforms. **Honest Update toast**: on failures shows `2/3 source(s) succeeded (1 failed)` instead of a blanket "successfully"; silent-empty is failure. **Tooltips on Update / Restart** reveal keyboard shortcuts (Cmd/Ctrl + U/R). **Wizard template fix**: object-form `options: [{title, value}]` is now force-normalized to `type: "enum"` (strict dropdown) — fixes the URLTest bug where the label "5m (default)" leaked into the config instead of the value `5m`. URLTest vars in `bin/wizard_template.json` cleaned up: `urltest_url` plain-string options + combo; `urltest_interval / tolerance` explicit `enum`. **CI**: per-version release-notes file required, new `docs/RELEASE_PROCESS.md` runbook. `FallbackVersion` 1.13.6 → 1.13.11. SPEC groundwork for v0.9.x: [**045** state/config decoupling](SPECS/045-F-C-STATE_CONFIG_DECOUPLING/SPEC.md) (LxBox-style), [**046** pinned core + template](SPECS/046-F-C-PINNED_CORE_AND_TEMPLATE/SPEC.md).

**Full changelog:** [docs/release_notes/0-8-8.md](docs/release_notes/0-8-8.md).

---

### Выжимка (RU) — v0.8.7

Кратко: новая вкладка **⚙️ Settings** (язык, автообновление подписок, автопинг после подключения); data-loss баг языка починен (load-mutate-save). Локальный **Debug API** `127.0.0.1:9269` (off by default, Bearer-токен, read/action-эндпоинты) — backing-service для MCP-обёрток, чтобы AI-агенты могли читать и дёргать лаунчер. В визарде — **переключатель ON/OFF для каждой подписки** (не удаляя URL). **URLTest-параметры** (url/interval/tolerance) выведены из `auto-proxy-out` в шаблонные `vars` с preset-дропдаунами; `vars[].options` теперь поддерживает форму `{title, value}`. Горячие клавиши `Cmd/Ctrl+R / U / P`. **Wake-from-sleep re-sync** (Windows + Linux: `systemd-logind PrepareForSleep`, macOS пока stub) — после резюма сбрасываются соединения Clash API, список прокси обновляется, пинг освежается. **Атомарные записи** `config.json` и `settings.json` (stage+rename). **Лимит 100 МБ** на загрузку sing-box core. **Расшифровка HTTP-кодов** в ошибках подписок (401 → «token may have expired» и т.д.). **Подсказка «(подписки: X ч назад)»** и **dirty-marker `*`** на кнопке Update. **Редакция токена Clash API** в debug-логах. Расширены кириллические TLD в `ru-domains` (`.рус / .москва / .дети / .сайт / .орг / .ком` и др.). Спеки: [**037** — toggle подписки](SPECS/037-F-C-SUBSCRIPTION_SOURCE_TOGGLE/SPEC.md), [**038** — Debug API](SPECS/038-F-C-DEBUG_API/SPEC.md), [**039** — Settings-tab](SPECS/039-F-C-SETTINGS_TAB_PREFERENCES/SPEC.md), [**040** — option titles + URLTest](SPECS/040-F-C-WIZARD_TEMPLATE_OPTION_TITLES/SPEC.md), [**041** — атомарные записи](SPECS/041-F-C-ATOMIC_FILE_WRITES/SPEC.md), [**042** — keyboard shortcuts](SPECS/042-F-C-KEYBOARD_SHORTCUTS/SPEC.md), [**043** — dirty-marker](SPECS/043-F-C-DIRTY_CONFIG_MARKER/SPEC.md); расширена [**011** — wake-from-sleep](SPECS/011-B-C-launcher-freeze-after-sleep/SPEC.md).

**Полный список изменений:** [docs/release_notes/0-8-7.md](docs/release_notes/0-8-7.md).

### Highlights (EN) — v0.8.7

New **⚙️ Settings** tab (language, subscription auto-update, auto-ping on connect); latent data-loss bug in language handler fixed (load-mutate-save). Local **Debug API** on `127.0.0.1:9269` (off by default, Bearer auth, read/action endpoints) — designed as a backing service for MCP wrappers so AI agents can introspect and drive the launcher. Wizard Sources get **per-row on/off toggle** (disabled sources stay in file). **URLTest parameters** (url/interval/tolerance) hoisted from `auto-proxy-out` into template `vars` with preset dropdowns; `vars[].options` now accepts `{title, value}` form. Keyboard shortcuts `Cmd/Ctrl+R / U / P`. **Wake-from-sleep re-sync** (Windows + Linux via `systemd-logind PrepareForSleep`; macOS still stub) — resume resets Clash API transport, refreshes proxies list, re-pings nodes. **Atomic writes** for `config.json` and `settings.json` (stage+rename). **100 MB cap** on sing-box core downloads. **HTTP status humanization** in subscription errors (401 → "token may have expired", etc.). **"(subs: Xh ago)"** freshness hint and **dirty-marker `*`** on the Update button. **Clash API token redaction** in debug logs. Expanded Cyrillic TLDs in `ru-domains` (`.рус / .москва / .дети / .сайт / .орг / .ком` et al.). Specs: [**037**](SPECS/037-F-C-SUBSCRIPTION_SOURCE_TOGGLE/SPEC.md), [**038**](SPECS/038-F-C-DEBUG_API/SPEC.md), [**039**](SPECS/039-F-C-SETTINGS_TAB_PREFERENCES/SPEC.md), [**040**](SPECS/040-F-C-WIZARD_TEMPLATE_OPTION_TITLES/SPEC.md), [**041**](SPECS/041-F-C-ATOMIC_FILE_WRITES/SPEC.md), [**042**](SPECS/042-F-C-KEYBOARD_SHORTCUTS/SPEC.md), [**043**](SPECS/043-F-C-DIRTY_CONFIG_MARKER/SPEC.md); extended [**011**](SPECS/011-B-C-launcher-freeze-after-sleep/SPEC.md).

**Full changelog:** [docs/release_notes/0-8-7.md](docs/release_notes/0-8-7.md).

---

### Выжимка (RU) — v0.8.6

Кратко: визард — вкладка **«Настройки»** (`vars`, плейсхолдеры **`@name`**, опциональные разделители); скаляры DNS в **`state.vars`** (**`dns_*`**, плейсхолдеры **`@dns_*`**, в **`dns_options`** — только servers/rules, миграция со старых файлов); **`state.json`** версия **4** при сохранении (чтение 2–4). На **macOS** переключатель **TUN** перенесён с **«Правил»** на **«Настройки»**; запрет снять TUN при работающем ядре/процессе sing-box, честный **Stop**, по запросу удаление кеша в **`bin/`** и логов после остановки. **Win7 x86** — общий с Windows/Linux блок TUN в **`params`**, **`default_value`** по платформам (в т.ч. **`gvisor`** по умолчанию), исправлена загрузка **`wizard_template.json`** без вложенного **`inbounds.stack`**. **Linux** — приоритет **`sing-box`** из **`PATH`**, иначе локальный **`bin/`**. Исходящий HTTP — **`HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY`**, единый транспорт, скрытие **`user:password@`** в ошибках, при сбое загрузки **SRS** — предупреждение в лог на вкладке **Rules**. Подписки **Hysteria2** — разбор портов и нормализация **`server_ports`** под sing-box ([#58](https://github.com/Leadaxe/singbox-launcher/issues/58)). Спеки: [**032** — Settings](SPECS/032-F-C-WIZARD_SETTINGS_TAB/), [**034** — HTTP proxy](SPECS/034-F-C-HTTP_ENV_PROXY/), [**019** — Win7](SPECS/019-F-C-WIN7_ADAPTATION/); документация [**035** — VLESS `flow` / sing-box](SPECS/035-Q-C-VLESS_SINGBOX_FLOW_FIELD/SPEC.md).

**Полный список изменений:** [docs/release_notes/0-8-6.md](docs/release_notes/0-8-6.md).

### Highlights (EN) — v0.8.6

Wizard **Settings** tab (`vars`, **`@name`** placeholders, optional row separators); DNS scalars in **`state.vars`** (**`dns_*`**, **`@dns_*`** in template, **`dns_options`** holds servers/rules only, migration on load); wizard **`state.json`** version **4** on save (reads **2–4**). On **macOS**, **TUN** moved from **Rules** to **Settings**; guards (no TUN off while core/sing-box is up), honest **Stop**, optional post-stop cleanup of **`bin/`** cache and **logs**. **Win7 x86** shares the Windows/Linux **`params`** TUN block, platform **`default_value`** (default **`gvisor`** on 32-bit), fixed **`wizard_template.json`** fetch without nested **`inbounds.stack`**. **Linux:** use **`sing-box`** from **`PATH`** if present, else **`bin/`**. Outbound HTTP: **`HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY`**, shared transport, credential redaction in errors, **SRS** download failures log a **warning** on **Rules**. **Hysteria2** subscription ports → sing-box **`server_ports`** normalization ([#58](https://github.com/Leadaxe/singbox-launcher/issues/58)). Specs: [**032**](SPECS/032-F-C-WIZARD_SETTINGS_TAB/), [**034**](SPECS/034-F-C-HTTP_ENV_PROXY/), [**019**](SPECS/019-F-C-WIN7_ADAPTATION/); [**035** VLESS `flow` notes](SPECS/035-Q-C-VLESS_SINGBOX_FLOW_FIELD/SPEC.md).

**Full changelog:** [docs/release_notes/0-8-6.md](docs/release_notes/0-8-6.md).

---

### Выжимка (RU) — v0.8.5

Кратко: визард (DNS, Rules v3, Sources, gutter, hover-строки, правка источника, несохранённое), парсер и генерация (лимит узлов 3000, URI/UTF-8/sing-box check), вкладка Servers (ПКМ, share URI, фильтр ошибок пинга, мультивыбор, ScrollToTop), Clash API (кодирование имён), настройки пинга, сборка Linux/macOS, шаблон DNS и sing-box 1.13+.

**Полный список изменений:** [docs/release_notes/0-8-5.md](docs/release_notes/0-8-5.md).

### Draft highlights (EN) — v0.8.5

Wizard (DNS tab, Rules v3, Sources, scroll gutters, row hover, per-source edit, unsaved flow), parser and config generation (3000 nodes cap, URI edge cases, `sing-box check`), Servers tab (context menu, share URI, ping-error filter, multi-select, scroll after switch), Clash API path encoding, launcher ping settings, Linux/macOS build notes, wizard template DNS and sing-box 1.13+ mixed inbound.

**Full changelog:** [docs/release_notes/0-8-5.md](docs/release_notes/0-8-5.md).

*Черновик следующего релиза:* [docs/release_notes/upcoming.md](docs/release_notes/upcoming.md)

---

## Последний релиз / Latest release

| Версия | Описание |
|--------|----------|
| **v2.5.0** | [docs/release_notes/2-5-0.md](docs/release_notes/2-5-0.md) |
| **v2.4.12** | [docs/release_notes/2-4-12.md](docs/release_notes/2-4-12.md) |
| **v2.4.11** | [docs/release_notes/2-4-11.md](docs/release_notes/2-4-11.md) |
| **v2.4.10** | [docs/release_notes/2-4-10.md](docs/release_notes/2-4-10.md) |
| **v2.4.9** | [docs/release_notes/2-4-9.md](docs/release_notes/2-4-9.md) |
| **v2.4.8** | [docs/release_notes/2-4-8.md](docs/release_notes/2-4-8.md) |
| **v2.4.7** | [docs/release_notes/2-4-7.md](docs/release_notes/2-4-7.md) |
| **v2.4.6** | [docs/release_notes/2-4-6.md](docs/release_notes/2-4-6.md) |
| **v2.4.5** | [docs/release_notes/2-4-5.md](docs/release_notes/2-4-5.md) |
| **v2.4.4** | [docs/release_notes/2-4-4.md](docs/release_notes/2-4-4.md) |
| **v2.4.3** | [docs/release_notes/2-4-3.md](docs/release_notes/2-4-3.md) |
| **v2.4.2** | [docs/release_notes/2-4-2.md](docs/release_notes/2-4-2.md) |
| **v2.4.1** | [docs/release_notes/2-4-1.md](docs/release_notes/2-4-1.md) |
| **v2.4.0** | [docs/release_notes/2-4-0.md](docs/release_notes/2-4-0.md) |
| **v2.3.10** | [docs/release_notes/2-3-10.md](docs/release_notes/2-3-10.md) |
| **v2.3.9** | [docs/release_notes/2-3-9.md](docs/release_notes/2-3-9.md) |
| **v2.3.8** | [docs/release_notes/2-3-8.md](docs/release_notes/2-3-8.md) |
| **v2.3.7** | [docs/release_notes/2-3-7.md](docs/release_notes/2-3-7.md) |
| **v2.3.6** | [docs/release_notes/2-3-6.md](docs/release_notes/2-3-6.md) |
| **v2.3.5** | [docs/release_notes/2-3-5.md](docs/release_notes/2-3-5.md) |
| **v2.3.4** | [docs/release_notes/2-3-4.md](docs/release_notes/2-3-4.md) |
| **v2.3.3** | [docs/release_notes/2-3-3.md](docs/release_notes/2-3-3.md) |
| **v2.3.2** | [docs/release_notes/2-3-2.md](docs/release_notes/2-3-2.md) |
| **v2.3.1** | [docs/release_notes/2-3-1.md](docs/release_notes/2-3-1.md) |
| **v2.3.0** | [docs/release_notes/2-3-0.md](docs/release_notes/2-3-0.md) |
| **v2.2.0** | [docs/release_notes/2-2-0.md](docs/release_notes/2-2-0.md) |
| **v2.1.0** | [docs/release_notes/2-1-0.md](docs/release_notes/2-1-0.md) |
| **v2.0.2** | [docs/release_notes/2-0-2.md](docs/release_notes/2-0-2.md) |
| **v2.0.1** | [docs/release_notes/2-0-1.md](docs/release_notes/2-0-1.md) |
| **v2.0.0** | [docs/release_notes/2-0-0.md](docs/release_notes/2-0-0.md) |
| **v1.6.3** | [docs/release_notes/1-6-3.md](docs/release_notes/1-6-3.md) |
| **v1.6.2** | [docs/release_notes/1-6-2.md](docs/release_notes/1-6-2.md) |
| **v1.6.1** | [docs/release_notes/1-6-1.md](docs/release_notes/1-6-1.md) |
| **v1.6.0** | [docs/release_notes/1-6-0.md](docs/release_notes/1-6-0.md) |
| **v1.5.6** | [docs/release_notes/1-5-6.md](docs/release_notes/1-5-6.md) |
| **v1.5.5** | [docs/release_notes/1-5-5.md](docs/release_notes/1-5-5.md) |
| **v1.5.4** | [docs/release_notes/1-5-4.md](docs/release_notes/1-5-4.md) |
| **v1.5.3** | [docs/release_notes/1-5-3.md](docs/release_notes/1-5-3.md) |
| **v1.5.2** | [docs/release_notes/1-5-2.md](docs/release_notes/1-5-2.md) |
| **v1.5.1** | [docs/release_notes/1-5-1.md](docs/release_notes/1-5-1.md) |
| **v1.5.0** | [docs/release_notes/1-5-0.md](docs/release_notes/1-5-0.md) |
| **v1.4.2** | [docs/release_notes/1-4-2.md](docs/release_notes/1-4-2.md) |
| **v1.4.1** | [docs/release_notes/1-4-1.md](docs/release_notes/1-4-1.md) |
| **v1.4.0** | [docs/release_notes/1-4-0.md](docs/release_notes/1-4-0.md) |
| **v1.3.1** | [docs/release_notes/1-3-1.md](docs/release_notes/1-3-1.md) |
| **v1.3.0** | [docs/release_notes/1-3-0.md](docs/release_notes/1-3-0.md) |
| **v1.2.7** | [docs/release_notes/1-2-7.md](docs/release_notes/1-2-7.md) |
| **v1.2.6** | [docs/release_notes/1-2-6.md](docs/release_notes/1-2-6.md) |
| **v1.2.5** | [docs/release_notes/1-2-5.md](docs/release_notes/1-2-5.md) |
| **v1.2.4** | [docs/release_notes/1-2-4.md](docs/release_notes/1-2-4.md) |
| **v1.2.3** | [docs/release_notes/1-2-3.md](docs/release_notes/1-2-3.md) |
| **v1.2.2** | [docs/release_notes/1-2-2.md](docs/release_notes/1-2-2.md) |
| **v1.2.1** | [docs/release_notes/1-2-1.md](docs/release_notes/1-2-1.md) |
| **v1.2.0** | [docs/release_notes/1-2-0.md](docs/release_notes/1-2-0.md) |
| **v1.1.7** | [docs/release_notes/1-1-7.md](docs/release_notes/1-1-7.md) |
| **v1.1.6** | [docs/release_notes/1-1-6.md](docs/release_notes/1-1-6.md) |
| **v1.1.5** | [docs/release_notes/1-1-5.md](docs/release_notes/1-1-5.md) |
| **v1.1.4** | [docs/release_notes/1-1-4.md](docs/release_notes/1-1-4.md) |
| **v1.1.3** | [docs/release_notes/1-1-3.md](docs/release_notes/1-1-3.md) |
| **v1.1.2** | [docs/release_notes/1-1-2.md](docs/release_notes/1-1-2.md) |
| **v1.1.1** | [docs/release_notes/1-1-1.md](docs/release_notes/1-1-1.md) |
| **v1.1.0** | [docs/release_notes/1-1-0.md](docs/release_notes/1-1-0.md) |
| **v1.0.0** | [docs/release_notes/1-0-0.md](docs/release_notes/1-0-0.md) |
| **v0.9.9** | [docs/release_notes/0-9-9.md](docs/release_notes/0-9-9.md) |
| **v0.9.8.1** | [docs/release_notes/0-9-8-1.md](docs/release_notes/0-9-8-1.md) |
| **v0.9.8** | [docs/release_notes/0-9-8.md](docs/release_notes/0-9-8.md) |
| **v0.9.7** | [docs/release_notes/0-9-7.md](docs/release_notes/0-9-7.md) |
| **v0.9.6** | [docs/release_notes/0-9-6.md](docs/release_notes/0-9-6.md) |
| **v0.9.5** | [docs/release_notes/0-9-5.md](docs/release_notes/0-9-5.md) |
| **v0.9.4** | [docs/release_notes/0-9-4.md](docs/release_notes/0-9-4.md) |
| **v0.9.3** | [docs/release_notes/0-9-3.md](docs/release_notes/0-9-3.md) |
| **v0.9.2** | [docs/release_notes/0-9-2.md](docs/release_notes/0-9-2.md) |
| **v0.9.1** | [docs/release_notes/0-9-1.md](docs/release_notes/0-9-1.md) |
| **v0.9.0** | [docs/release_notes/0-9-0.md](docs/release_notes/0-9-0.md) |
| **v0.8.8** | [docs/release_notes/0-8-8.md](docs/release_notes/0-8-8.md) |
| **v0.8.7** | [docs/release_notes/0-8-7.md](docs/release_notes/0-8-7.md) |
| **v0.8.6** | [docs/release_notes/0-8-6.md](docs/release_notes/0-8-6.md) |
| **v0.8.5** | [docs/release_notes/0-8-5.md](docs/release_notes/0-8-5.md) |
| **v0.8.4** | [docs/release_notes/0-8-4.md](docs/release_notes/0-8-4.md) |
| **v0.8.3** | [docs/release_notes/0-8-3.md](docs/release_notes/0-8-3.md) |
| **v0.8.2** | [docs/release_notes/0-8-2.md](docs/release_notes/0-8-2.md) |
| **v0.8.1** | [docs/release_notes/0-8-1.md](docs/release_notes/0-8-1.md) |
| **v0.8.0** | [docs/release_notes/0-8-0.md](docs/release_notes/0-8-0.md) |

Полное описание каждой версии — по ссылке в таблице (full details in linked files).
