# Sing-Box Launcher

**🌐 Язык**: [English](README.md) | Русский

[![GitHub](https://img.shields.io/badge/GitHub-Leadaxe%2Fsingbox--launcher-blue)](https://github.com/Leadaxe/singbox-launcher)
[![License](https://img.shields.io/badge/License-GPLv3-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.26%2B-blue)](https://golang.org/)
[![Version](https://img.shields.io/badge/version-1.4.2-blue)](https://github.com/Leadaxe/singbox-launcher/releases)

**Десктоп-платформа сетевой маршрутизации и анализа трафика. 18 протоколов соединений, глубина настроек и API уровня Enterprise. Поверх форка [sing-box-lx](https://github.com/Leadaxe/sing-box-lx) (upstream sing-box + XHTTP + AmneziaWG 2.0) как execution-engine — на всех платформах, включая Windows 7 32-бит. Управляет своим ядром и — по взаимно аутентифицированному каналу — ядрами удалённых машин (роутер, VPS), у каждой свой конфиг.**

**Репозиторий**: [https://github.com/Leadaxe/singbox-launcher](https://github.com/Leadaxe/singbox-launcher)

> **⚠️ Важное предупреждение**
>
> Данный инструмент является профессиональным программным обеспечением, предназначенным для сетевых администраторов и IT-специалистов с целью администрирования и управления сетевыми подключениями в корпоративных и профессиональных средах.
>
> Использование данного инструмента любым нелегальным образом запрещено. Разработчики не несут ответственности за неправомерное использование и призывают соблюдать действующее законодательство.

---

![Главное окно и Configurator](docs/screenshots/01-hero-core-and-wizard.png)

## Что это

Кросс-платформенный десктоп-клиент (Windows, macOS, Linux), который оборачивает sing-box и добавляет вокруг него всю поверхность управления: визуальный конфигуратор, работу с несколькими подписками, переключение серверов с пингом, сетевую observability, декларативную маршрутизацию через preset bundles, локальный HTTP API и self-healing supervision.

Четыре слоя, которые вместе определяют продукт:

- **Пользовательский слой** — старт/стоп одной кнопкой, поток «subscription URL → работающий VPN», переключение серверов с пингом, правила маршрутизации через чекбоксы, окно Traffic Profiler с per-process атрибуцией.
- **Power-слой** — Configurator с полной семантикой правил sing-box (CIDR, regex доменов, process matching, sniff, GeoIP/Geosite через SRS), preset bundles с условиями `if` / `if_or`, выбор DNS-серверов с условными правилами.
- **Флот-слой** — вкладка **Удалённые** управляет другими машинами (роутер, VPS, другой Mac), где ядро работает демоном: у каждой свой профиль визарда и собранный конфиг, свои Start/Stop и Deploy, свой профайлер трафика и окно телеметрии хоста.
- **Headless-слой** — bearer-auth Debug API на `127.0.0.1`, ~30 локальных эндпоинтов: чтение и запись state, action-триггеры, управление capture трафика, snapshot endpoint для support workflows.

## Возможности

### Подключение

- **18 протоколов соединений** — vless, vmess, trojan, shadowsocks, hysteria, hysteria2, tuic, anytls, trusttunnel, masque, naive (https / quic), http, socks / socks5, ssh, wireguard / AmneziaWG, OpenVPN, OpenConnect, Tailscale, плюс профили Amnezia `vpn://`.
- **XHTTP-транспорт** — `type=xhttp` ноды (VLESS / VMess / Trojan) парсятся, генерируются в `config.json` и round-trip'ятся обратно в share URI (без деградации в httpupgrade). Работает на bundled-ядре sing-box-lx.
- **AmneziaWG 2.0 (AWG2)** — обфускация на wireguard-endpoint'ах: параметры `jc`/`jmin`/`jmax`, `s1`–`s4`, `h1`–`h4` и CPS-пакеты `i1`–`i5`, парсятся из `wireguard://` и `awg://` URI; `h1`–`h4` принимают **диапазоны** рандомизации AWG 2.0 (`lo-hi`) — ядро само выбирает свежее значение на каждый handshake (ядро ≥ `1.14.0-lx.1-rc.17`); MTU AWG-endpoint авто-клампится до 1280.
- **Импорт Amnezia** — вставьте ссылку Amnezia `vpn://…` (содержимое `.vpn`-файла) или голый `[Interface]/[Peer]`-текст из `.conf` WireGuard/AmneziaWG прямо в Sources: лаунчер сам декодирует профиль / распознаёт conf-блоки и импортирует их как обычные WG/AWG-узлы.
- **Tailscale** — лаунчер входит в вашу tailnet как узел: **Add server → Tailscale** собирает endpoint `tailscale` (auth key, control URL, hostname, ephemeral, accept routes, exit node). Узел работает внутри ядра, приложение Tailscale не нужно. Ключ одноразовый: расходуется при первом входе, дальше идентичность узла держит его каталог состояния: в классическом режиме — в `bin/tailscale/`, названный по тегу; в режиме демона каждый узел хранит в своей папке демон `lxd`. Нужно ядро с тегом `with_tailscale` — `1.14.0-lx.31` или новее; на старом ядре такой узел выбрасывается с предупреждением в отчёте сборки, а не валит весь конфиг.
  - **Пресет «Tailscale networks»** обслуживает все узлы Tailscale в конфиге, включая узлы подписок: адреса tailnet идут через узел, имена tailnet резолвит MagicDNS самого узла. Узел исключается переключателем **Skip Tailscale presets**.
  - **Exit node**: узел с `exit_node` — обычный выход, его можно выбрать в Направлении. Узел без него даёт доступ только к tailnet.
  - **NETWORKS** — последний пункт списка групп на вкладке Servers — перечисляет узлы без выхода и показывает их состояние: запуск, работает, нужен вход, остановлен.
  - **Вкладка Network** в окне узла: состояние, вход и выход, это устройство, устройства tailnet, выбор exit node (**Save choice** записывает его в свой узел), пинг устройства с путём (напрямую или через relay).
  - **Taildrop и буфер обмена** — если в настройках узла включено **Allow Taildrop (send and receive files)**, во вкладке Network узла есть раздел **Files**: принятые файлы с размером и отправителем, **Save** в Downloads, **Delete**. В меню **…** устройства есть **Send file…** и **Send text…** (в буфер обмена этого устройства или ссылка, которая там откроется). На вкладке Settings узла **Accept clipboard and links from my devices** и **Save received files to Downloads** решают, что принимается, а **Send double copy to** выбирает одно устройство: тот же текст, скопированный дважды за секунду, уходит туда (macOS и Windows; текст из менеджера паролей не отправляется). По умолчанию Taildrop на каждом узле выключен.
  - NETWORKS и команды вкладки Network работают с локальным демоном (движок daemon: демон macOS или 64-битная служба Windows) и с подключённой удалённой машиной (Remote). У Remote **Save choice** пишет в собственный узел этой машины и пересобирает её конфиг; на машину он уходит кнопкой **Deploy config**. В локальном классическом движке нет ни того, ни другого.
- **Формы Add server** — Sources → ⋮ → **Add server** даёт форму для VLESS, Hysteria2, Trojan, WireGuard (AWG), Naive, MASQUE, TrustTunnel, SOCKS5, HTTP, OpenConnect (SSL VPN) и Tailscale; та же форма редактирует существующий узел этих типов. Узел можно и вставить как JSON sing-box или Xray во вкладку JSON узла.
- **OpenConnect** — шлюзы FortiGate, Cisco AnyConnect, GlobalProtect, F5, Pulse и Juniper. В режиме демона и на удалённых машинах запрос кода от шлюза открывает окно с полями самого шлюза (**Not now**, **Request a new code**), вход FortiGate через браузер (SAML) идёт по ссылке. Ошибка сертификата названа в строке узла; вкладка **Network** узла показывает сертификат и предлагает **Trust intermediate certificate**, **Trust root certificate**, **Pin server certificate** или **Skip verification**. **Fetch from server** под закреплённым отпечатком берёт сертификат с сервера.
- **Ссылки TrustTunnel** — ссылка `tt://` из AdGuard TrustTunnel становится узлом, **Copy link** отдаёт её обратно; адрес подписки TrustTunnel читается как любая подписка.
- **Защита от входящих из туннеля** — соединения, которые сервер узла WireGuard, AWG, OpenVPN или OpenConnect открывает в вашу сторону, отклоняет пресет **Tunnel ingress** (включён по умолчанию). Вкладка Settings узла впускает только разрешённое: **Allow access to this device**, **Expose local network**, **Allow as gateway**. **Only its own networks** на той же вкладке направляет в туннель только сети, которые он объявляет (allowed IPs WireGuard, маршруты от сервера OpenVPN или OpenConnect); это делает пресет **Tunnel routes**.
- **Get free WARP servers** — на пустом списке Sources Configurator предлагает кнопку, которая регистрирует аккаунты Cloudflare WARP, проверяет кандидатов временным ядром и кладёт первые рабочие узлы AmneziaWG и MASQUE в новую папку `WARP`, показанную группой автовыбора.
- **Несколько источников в одном профиле** — subscription URL и direct links (`vless://`, `vmess://`, …) можно смешивать в одной конфигурации.
- **Совместимость с VPN-провайдерами** — first-class поддержка HWID-binding панелей (Marzban, Marzneshin, Remnawave, NashVPN, V2Board / Xboard) через канонический XTLS subscription-header протокол (`X-Hwid`, `X-Hwid-Limit`, `Announce`, `Subscription-Userinfo`).
- **Узлы переживают сбой загрузки** — узлы подписки хранятся в состоянии. Неудачная загрузка или тело, в котором записи не разобрались и нет ни одного узла, оставляют их как были, и конфиг собирается, пока провайдер недоступен.
- **TUN inbound** — системный VPN-драйвер на Windows / macOS / Linux с `auto-route`, `auto-redirect` и `find_process` по умолчанию.

### Движки ядра и удалённые машины

- **Два движка ядра за одним швом.** *Classic* (по умолчанию, все платформы) спавнит и супервизит `sing-box run` и говорит с ним по Clash API. *Daemon* (macOS; Windows 10/11 x64 и arm64) управляет ядром внутри долгоживущей системной службы (`sing-box lxd`) по gRPC + admin REST — та же модель «ядро внутри процесса», что и в Android-линии. UI, трей, горячие клавиши и Debug API ходят к ядру только через активный движок, поэтому ничто выше шва не знает, какой из них работает.
- **Что даёт daemon-режим** — sudo один раз (лаунчер готовит команду установки для **вашего** терминала и сам ничего привилегированного не запускает), выход из лаунчера может оставлять VPN работать (отключаемо галочкой), смена конфига подменяет ядро на месте с валидацией сабпроцессом и автооткатом на последний рабочий конфиг, плюс богатая наблюдаемость: живой статус, соединения, логи ядра и экран **пула балансировщика** по gRPC.
- **Удалённые машины** — роутер / VPS / другой Mac сопрягаются по mTLS одноразовым приглашением (`адрес#отпечаток#код`). У каждой машины своя запись в реестре (имя, платформа, архитектура, адрес), свой профиль визарда и собранный `config.json`, свои Start / Stop / Deploy — конфиг, собранный для роутера, больше нельзя задеплоить на VPS.
- **Deploy везёт не только JSON** — локальные rule-set'ы, на которые ссылается конфиг машины, уезжают в её ресурсное хранилище вместе с конфигом.
- **Окно телеметрии хоста** — таблицы CPU / память / хранилище / сеть по каждой машине: отвечает на вопрос «почему тормозит роутер» отдельно от картины трафика ядра.

Подробности: [docs/DAEMON_AND_REMOTE.md](docs/DAEMON_AND_REMOTE.md).

### Маршрутизация и правила

- **Preset bundles** — community-maintained rule-pack'и с типизированными переменными, локальными SRS rule-sets, условными фрагментами (`if` / `if_or`). Включаются чекбоксами.
- **Правила из условий** — правило — стопка условий, соединённых через И: **+ Condition** добавляет Destination / Rule sets, Port, Source, Source port, Process, Protocol, Network, Inbound или Wi-Fi, а поля внутри одного условия значат «любое из». **Rule group** вкладывает группу с **all of** / **any of** и **Not**. Правило с ключом, которого форма не знает, открывается на вкладке JSON. Условие Wi-Fi работает на Windows и Linux.
- **DNS-настройки правила** — вкладка **DNS** окна правила: **Answer** отправляет DNS-запросы правила на **Dedicated server** или отвечает на них адресом **Fixed IP** (по адресу на строку, как в hosts); **Force IPv4 (drop AAAA)** отвечает на AAAA пустым ответом; **Block HTTPS/SVCB records (no ECH)** оставляет имя сайта для доменов правила видимым доменным правилам. Настройки действуют на домены правила на любом порту и протоколе.
- **Сервер как цель правила** — правило, правило пресета и DNS-сервер могут идти через Направление или через один сервер из корня Sources (одиночный сервер, узел Tailscale, цепочку хопов или авто-группу) из раздела **Servers** списка целей. Узлы подписок и папок не предлагаются: их теги меняются при обновлении.
- **Удаление Направления** — Del на вкладке Directions перечисляет всё, что ссылается на Направление; **Switch to** (по умолчанию vpn-1) переводит его правила, маршрут по умолчанию и DNS-серверы на выбранную цель.
- **17+ matchers** — domain, IP CIDR, ports, network, protocol, process, package name, GeoSite / GeoIP через SRS, composite rules с `invert`.
- **Per-rule outbound chains** через селекторы (urltest / failover).
- **Цепочки хопов** — маршрут через несколько хопов подряд (`вы → хоп 1 → хоп 2 → сайт`), добавляется из меню ⋮ на вкладке *Sources* третьим типом источника рядом с подпиской и одиночным сервером. Позицией может быть узел, группа подписки или Направление, поэтому переключение внутри группы меняет путь без перезапуска. Дальше цепочка ведёт себя как обычный сервер: её подхватывают Направления, а автовыбор сравнивает весь многохоповый маршрут по задержке. Окно **Info** меряет её послойно, и дельта `(+N)` называет хоп, который стоит этой задержки. Нужно ядро с `with_lx_chain`: на старом цепочка просто не появится, а лаунчер скажет, какое ядро стоит.
- **Направления** — именованная цель маршрутизации со своим отбором узлов и опциональным двойником-автовыбором. Правило целится в Направление, а не в тег узла: теги провайдера пересоздаются на каждом обновлении подписки, и правило на узел ломается при первом же переименовании.
- **Свёртка подписки в группу** — одна галка вместо прежних четырёх флагов: подписка на полсотни узлов приезжает одной записью (селектор, автовыбор или селектор с автогруппой по умолчанию).
- **Режимы автовыбора** — группа автовыбора работает в одном из четырёх режимов: **fastest node**, **load balance pool**, **hold until failure** (держится за узел, пока он отвечает) и **priority failover** (первый ответивший узел списка, возврат к верхним, когда они оживают).
- **Add auto group** — Sources → ⋮ → **Add auto group** собирает группу из ссылок на существующие узлы, папки, подписки и Направления, а не из копий; порядок членов — приоритет в режиме **priority failover**.
- **Наборы правил обновляются сами** — наборы `.srs` и `.json` обновляет тот же ежечасный цикл, что и подписки: файл старше своего интервала (по умолчанию 168 часов) скачивается заново, и работающее ядро подхватывает его без перезапуска. Раздел **Rule-sets** вкладки Settings задаёт **Rule-set mode** (Local: скачивает лаунчер; Remote: скачивает ядро), интервал обновления и маршрут загрузки; блок **Rule-set updates** правила переопределяет их. Недостающий файл скачивается до старта ядра; если не удалось, правило выпадает из конфига, а ядро всё равно стартует.
- **Наборы правил из файла** — список **Rule sets** правила принимает ссылки на `.srs` и `.json` и файлы с диска (**Add file…** или вставленный путь). Лаунчер хранит копию файла, и ядро и удалённые машины читают копию; **⬇ upd** в строке правила перечитывает её.

### DNS

- **DNS-серверы настраиваются формой, а не сырым JSON** — на каждый востребованный вид (UDP, TCP, DoT, DoH, DoQ, DoH3 и группа) своя форма с нужными полями и без лишних. Канал, которым идёт запрос, выбирается из списка Направлений. Сырой JSON остался на своей вкладке — только через него доступны типы без формы (hosts, fakeip, dhcp).
- **Шаблонные DNS-серверы можно удалять** — серверы шаблона добавляются в ваш список один раз; **Del** удаляет сервер насовсем, **Add from template** возвращает удалённый или добавляет копию существующего, **Add all defaults** возвращает все удалённые. Сервер, которым что-то пользуется, удалить нельзя; подсказка называет, что именно.
- **Группы DNS** — несколько резолверов под одним именем: группа опрашивает участников и берёт самый быстрый ответ, так что один мёртвый сервер больше не вешает разрешение имён.
- **Per-domain DNS-правила** — направление конкретных имён на конкретные серверы.
- **Resolve strategy**: `prefer_ipv4` / `prefer_ipv6` / `ipv4_only` / `ipv6_only`.

### Сетевая observability

- **Traffic Profiler** — always-on capture с rolling buffer 60 с × 3000 events, per-process атрибуция, реконструкция CNAME-цепочек, inferred matching по DNS-IP. У сопряжённой машины — свой экземпляр профайлера и своё окно (питается её gRPC-стримами), поэтому две машины можно смотреть рядом.
- **Issue classification** — `⚠ DnsTimeout` / `⚠ TcpRstEarly` поднимают конкретные диагностические сигналы.
- **Pre-session backfill** — last 60s matching events копируются в новую recording-сессию.
- **Three-stream Log Viewer** — Internal логи лаунчера / Core лог-файл sing-box / Clash API клиент, фильтр по уровню, rotation-safe.
- **Окно Diagnostics** — своё у каждого ядра (вкладка Local и каждая удалённая машина): **URL check** по правилам маршрутизации с деревом этапов ядра (daemon-режим или удалённая машина) и **STUN [UDP]** с этого компьютера, через выбранный узел или по правилам маршрутизации.
- **Диагностика узла и группы** — вкладка **Diagnostics** в окне узла или группы запускает URL check и STUN [UDP] через этот узел или группу; у группы URL check показывает, через какого участника прошёл запрос.
- **Network Quality** — вкладка Diagnostics: до 20 с нагружает канал вниз и вверх по правилам маршрутизации или через узел или группу и показывает скорость вниз и вверх, RPM под нагрузкой и задержку в покое. Нужен daemon-режим или удалённая машина.
- **История проверок** — последние 20 прогонов URL check, STUN [UDP] и Network Quality каждого ядра в блоке **History**; строка открывает сохранённый результат без нового запроса. Хранится до выхода из лаунчера.
- **Счётчики правил** — вкладка **By rule** окна Traffic profiler перечисляет каждое правило маршрутизации и DNS работающего ядра с числом срабатываний и трафиком и финал каждого списка; **Show never matched** добавляет правила, которые ни разу не сработали. Щелчок по правилу маршрутизации открывает Live с фильтром по нему. Нужен режим демона или удалённая машина.
- **Окно Core runtime** — кнопка **⇄** над списком серверов: Направления ядра, **Nodes** с задержкой каждого узла по замеру ядра, Endpoints и **Effective config** — конфиг в том виде, в каком его исполняет ядро. В списке серверов задержка, измеренная ядром, показана бледной и с `~`, пока лаунчер не пропингует узел сам.
- **IP-check tools** — STUN (UDP) и HTTPS-провайдеры (2ip.ru и др.) для внешней проверки IP.

### Надёжность

- **Auto-restart with stability window** — 3 попытки × 180 с, счётчик сбрасывается после стабильной работы; UI показывает `[restart 2/3]` во время recovery.
- **Atomic file writes** — `stage → rename` для config / state / settings; нет полузаписанных файлов при `kill -9` или потере питания.
- **Power-event aware** — sleep/resume listener; HTTP-запросы не висят после wake.
- **Configuration overlay** — state хранит ссылки на template + diff пользовательских изменений; bump шаблона приносит обновления автоматически, персональные правки остаются сверху.
- **Auto-update подписок** — heartbeat раз в час обновляет только просроченные источники; immediate retry на VPN-event с anti-storm cooldown.

### Системная интеграция

- **System tray** — start / stop, переключатель прокси (когда Clash API on), открыть главное окно, выход. Активный outbound отражается в трее.
- **Keyboard shortcuts** — `⌘R` / `Ctrl+R` reconnect (kill sing-box для restart), `⌘U` / `Ctrl+U` обновить подписки, `⌘P` / `Ctrl+P` пинг всех прокси.
- **CLI флаги** — `-start` (auto-start VPN при запуске), `-tray` (старт минимизированным в трей). Удобно для автозапуска, system services, headless deployment.
- **Auto-loaders** — список прокси восстанавливается при каждом старте sing-box; активный outbound сохраняется между перезапусками.
- **Share URI** — правый клик на любой прокси в списке серверов (Локально или Удалённые) → **Copy link** генерирует share URI (`vless://`, `vmess://`, `trojan://`, `ss://`, `hysteria2://`, `wireguard://`) из соответствующего outbound в `config.json`.

### Power-инструменты

- **Debug API** — локальный HTTP API (~30 локальных эндпоинтов плюс группы `/remote/*` и `/daemon/*`, bearer-auth, off by default) для чтения/записи state, action-триггеров, управления capture трафика. См. [Headless control plane](#headless-control-plane--debug-api).
- **Configurator** — 7-tab визуальный редактор (Target / Sources / Directions / Rules / DNS / Settings / Files) со schema validation, named state snapshots, атомарным save. Вкладка **Target** решает, для какой машины собирается конфиг — для этой или для сопряжённой удалённой со своей ОС/архитектурой и опциональной ролью gateway.
- **LX Backup** — перенос настроек между десктопным лаунчером и LxBox на телефоне: *Settings → Backup* экспортирует подписки, серверы, правила, DNS и переносимые переменные в один файл и импортирует обратно. То, чему на другой стороне нет места, едет нетронутым — бэкап, побывавший на телефоне, не возвращается обеднённым.
- **Snapshot для support** — `GET /debug/snapshot` или кнопка **Copy snapshot** упаковывает template + state + cache + config в один JSON для bug-report.
- **Verbose toggle** — `🔬 dbg` кнопка в Traffic Profiler переключает `log_level=debug` с atomic rebuild и revert.

### Дистрибуция

- **Кросс-платформенность** — Windows 10/11 (полностью протестировано), Windows 7 через legacy-сборку, macOS: Intel от 10.13, Apple Silicon от 13 (naive — на macOS 13+), Linux (сборка из исходников).
- **Английский и русский интерфейс** — английский текст в месте вызова *и есть* ключ перевода ([SPEC 111](SPECS/111-F-N-L10N_NATURAL_KEYS/SPEC.md)): английский живёт в коде, русский каталог — `bin/locale/ru.json`.
- **Self-update** — pinned версия ядра (форк sing-box-lx с XHTTP + AmneziaWG, на всех платформах включая Win7/386) автоматически перекачивается при mismatch; проверка self-update лаунчера при старте с уведомлением (без тихой установки).

## Быстрый старт

1. Скачайте релиз с [GitHub Releases](https://github.com/Leadaxe/singbox-launcher/releases) и установите (см. [Установка](#установка)).
2. Откройте приложение → вкладка **Локально** → кнопка **Download** скачает `sing-box` (и `wintun.dll` на Windows). Если GitHub недоступен, работает fallback на GitHub-зеркала.
3. Кнопка **⚙️ Конфигуратор** → вставьте адрес подписки на вкладке **Источники** → просмотрите Направления / Правила / DNS / Настройки / Итог → **Сохранить**. Какие пресеты правил включить: [что делает каждый пресет](#декларативная-маршрутизация-через-preset-bundles).
4. Назад на **Локально** → **Start**. Серверы — в левой колонке той же вкладки; за трафиком наблюдайте через кнопку **Traffic profiler** под Start/Stop.

### Флаги командной строки

```bash
singbox-launcher -start         # авто-старт VPN при запуске
singbox-launcher -tray          # старт минимизированным в системный трей
singbox-launcher -start -tray   # комбинация — headless autostart-сценарий
```

Удобно для OS-level автозапуска (`LaunchAgents` / `Task Scheduler` / `systemd --user`) и для запуска лаунчера как background-сервиса, который управляет sing-box без показа окна.

## Тур по возможностям

### Управление несколькими подписками

![Переключение серверов между подписками](docs/screenshots/02-server-switching.png)

Подключайте несколько источников подписок, у каждой — свой график обновления; узлы каждого источника хранятся в состоянии. Список серверов вкладки **Локально** показывает selector-группы (`proxy-out`, `vpn ①`, `ru VPN` и т. д.), определённые в ParserConfig, и пинг каждого сервера с переключением в один клик. Активный outbound отражается в трее — быстрая смена без открытия главного окна.

`SubscriptionMeta` каждой подписки раскрывает состояние провайдера — название профиля, support URL, использование трафика (`UploadBytes` / `DownloadBytes` / `TotalBytes`), дата окончания, статус последнего fetch, announce-сообщения от провайдера (`📢` при success-with-announce, `⚠` при error-with-announce — actionable URL в UI).

**Share URI** — правый клик на любую строку прокси в списке серверов → первая строка меню показывает Clash API outbound type (lowercase: `vless`, `vmess`, `trojan`, `selector`, `direct`, …), затем **Copy link** генерирует share URI из соответствующего outbound в `config.json` (или из записи WireGuard `endpoint[]`, если tag не является outbound). Удобно для переноса сервера на другое устройство или передачи коллеге.

### Декларативная маршрутизация через preset bundles

![Rules tab и Subscription identification](docs/screenshots/03-rules-and-hwid.png)

Двухуровневая модель правил:

- **Preset bundles** (community-maintained template) — самодостаточные rule-pack'и с типизированными переменными (`enum`, `dns_server`, `outbound` с whitelist'ами), локальными SRS rule-sets, условными фрагментами (`if` / `if_or`), и определениями DNS-серверов. Включаются чекбоксами. В комплекте готовые наборы: `ru-direct` (российский трафик → direct), `ads-all` (ad-block через SRS), маршрутизация Telegram, разделение BitTorrent и др.
- **User rules** — ваши собственные правила из условий (домены, IP/CIDR, наборы правил, порты, источник, процесс, протокол, сеть, входящий, Wi-Fi), с вложенными группами и сырым JSON для остального.

**Что делает каждый пресет.** Конфигуратор → **Правила** → **📚 Добавить из библиотеки** добавляет в список копию пресета; у каждого правила есть галочка и своё **Направление:**. Правила проверяются сверху вниз, а трафик, не попавший ни в одно, уходит в **Направление по умолчанию:** внизу вкладки (по умолчанию `proxy-out`, то есть VPN). Названия пресетов, их настройки и подсказки приходят из шаблона и остаются английскими в обоих языках интерфейса.

| Пресет | В новом профиле | Что делает (направление по умолчанию) |
| --- | --- | --- |
| Traffic Processing | вкл. | Определяет протокол и домен, заворачивает DNS в туннель; всегда первый. Без него доменные правила не срабатывают |
| Block HTTPS/SVCB records | выкл. | Отвечает пустым ответом на DNS-запросы HTTPS/SVCB для всех доменов, чтобы Chrome не включал ECH и доменные правила видели имя сайта. В окне правила есть та же настройка для доменов самого правила |
| Tailscale networks, Tunnel ingress, Tunnel routes | вкл. | Нужны только с узлами Tailscale или клиентскими туннелями (WireGuard, AWG, OpenVPN, OpenConnect) |
| Private IPs · Local/LAN domains | вкл. | Адреса локальной сети и имена `.local`/`.lan` → `direct-out` |
| Block Ads (ads-all, soft) | вкл. | Рекламные домены → `reject` |
| BitTorrent | вкл. | Торрент-трафик → `direct-out` |
| Russian domains & IPs | выкл. | `.ru`/`.su`/`.рф`, российские сервисы и их CDN, российские диапазоны IP → `direct-out`, имена резолвятся через Яндекс DNS. Для схемы «Россия напрямую, остальное через VPN» |
| Russia-only services | выкл. | Короткий список сервисов, которые работают только с российского адреса (`geosite-ru-available-only-inside`) → группа `ru VPN 🇷🇺` (напрямую или через российский узел, если он есть) |
| Russian blocked resources | выкл. | Диапазоны IP ресурсов, заблокированных в России → `proxy-out`. Для обратной схемы: поставьте **Направление по умолчанию** `direct-out`, и через VPN пойдут только заблокированные ресурсы |
| Israel-specific sites · AI services · Messengers | выкл. | Израильские IP; Claude, ChatGPT, Perplexity, Gemini; Telegram, WhatsApp, Discord, Signal, Zoom (домены и программы) → `proxy-out` |
| Games | выкл. | Домены игровых сервисов (`geosite-category-games`) → `direct-out` |
| Gaming ports | выкл. | Популярные игровые порты и диапазон Steam 27000–27100, TCP и UDP → `direct-out` |
| Stop HTTP/3 | выкл. | Отбрасывает UDP 443, и браузеры переходят на TCP; может замедлить Google/YouTube |
| FakeIP (faster connect) | выкл. | Отвечает на проксируемые DNS-запросы адресами из синтетического пула; держите его ниже российских и «прямых» правил |

Три российских пресета добавляют группу `ru VPN 🇷🇺` (узлы с 🇷🇺 в имени) и убирают такие узлы из `proxy-out` / `auto-proxy-out`, чтобы трафик, предназначенный для VPN, не выходил в России.

**Игры.** Онлайн-игры часто подключаются по IP и на свои порты, поэтому одно доменное правило (**Games**) ловит не весь трафик. Чтобы надёжно пустить игру мимо VPN, добавьте правило по программе: **➕ Добавить правило** → **+ Условие** → **Процесс** → имя процесса игры в поле **Имя** или папку игры в поле **Regex пути** (`.*steam.*`) — подойдёт любая программа внутри неё, — затем поставьте **Направление** `direct-out`. **Gaming ports** дополнительно покрывает популярные порты.

Matchers покрывают полную поверхность sing-box: domain (4 варианта), IP CIDR, порты, network, protocol, process, package name, GeoSite / GeoIP через SRS, composite rules с `invert`, per-rule outbound chain через селекторы (urltest / failover).

Секция **Subscription identification** (справа) реализует [SPEC 061](SPECS/061-F-N-SUBSCRIPTION_HEADER_PROTOCOL/SPEC.md) — канонический XTLS / Remnawave subscription-header протокол. Random per-installation HWID, opt-out toggle, опциональный hash-based device model. Можно перегенерировать в любой момент.

### Настройка DNS

![Настройка DNS и About](docs/screenshots/04-dns-configuration.png)

Включение/отключение каждого DNS-сервера, разные транспорты (UDP / DoH / local), стратегия (`prefer_ipv4` / `prefer_ipv6` / `ipv4_only` / `ipv6_only`), per-domain DNS-правила, направляющие на конкретные серверы (например, `domain=mysite.ru → test server`), выбор default DNS resolver. SRS-based domain rules поддерживаются через ту же библиотеку, что и правила маршрутизации.

### TUN, диагностика и power-инструменты

![TUN настройки и диагностика](docs/screenshots/05-tun-settings-and-diagnostics.png)

TUN inbound (системный VPN-драйвер), MTU, выбор стека (system / gvisor), TLS root certificate store, URLTest target и интервал, кастомный proxy-in inbound — всё в визарде, без редактирования JSON.

Вкладка Settings конфигуратора разбита на разделы: TUN, Local proxy, Network, TLS Fragmentation, Sniff guard, QUIC, WireGuard, Auto Proxy, General, Rule-sets, Clash API, DNS. Настройки, которых нет в обычном sing-box:

- **TUN auto redirect (Linux)** — TCP попадает в ядро через правила nftables/iptables, а не через локальный форвардер стека `system`, поэтому межсетевой экран хоста вроде firewalld не блокирует VPN. На этом компьютере включено по умолчанию, у удалённых машин выключено.
- **Tunnel MTU alignment** (Network) — Clamp (по умолчанию), Fill или Off.
- **Sniff guard** — **TLS method** и **QUIC method** не дают посреднику или роутеру, который читает имя сервера из первого пакета рукопожатия, перенаправить узел; **Only nodes with a masked SNI** и **Remember relays across restarts** сужают защиту. Нужно ядро `1.14.4-lx.34` или новее.
- **MASQUE idle timeout** (QUIC) — закрывает простаивающий туннель MASQUE и открывает его снова по запросу; по умолчанию выключено.
- **WireGuard** — **Datagrams per read**, **Connected socket** и **Send buffers by MTU (diagnostics)** для туннелей WireGuard и AmneziaWG без detour; действуют на Linux, включая роутеры.

Power-инструменты справа:

- **Log window** — три параллельных потока (Internal лог лаунчера / Core лог sing-box / Clash API клиент), фильтр по уровню, rotation-safe.
- **Logs / Config folder** — открыть папку в Finder/Explorer одним кликом.
- **Kill Sing-Box** — force restart, supervisor подхватит.
- **Traffic Profiler** — см. ниже.
- **IP check services** — STUN (UDP), HTTPS IP-check провайдеры (2ip.ru и др.).
- **Debug API** — переключатель локального HTTP API; bearer token генерируется при первом включении и сохраняется между off/on.

### Traffic Profiler

![Traffic Profiler — event detail](docs/screenshots/06-traffic-profiler.png)

Always-on фоновый capture с rolling buffer 60 секунд × 3000 events. Два источника, объединённые по conn-id: Clash API `/connections` (метаданные процесса от sing-box) и tail sing-box-лога (DNS resolves, router matches, outbound dials).

Per-process view с четырьмя суб-вкладками:

- **Live** — newest-first stream events с цветовой кодировкой по kind.
- **Domains** — aggregated уникальные домены, отсортированные по байтам; tap раскрывает CNAME chain, все IPs, outbound chain, issues.
- **IPs** — полезно для hostless connections (raw TCP без SNI sniff).
- **Connections** — per-connection timeline; tap раскрывает rule, outbound, CNAME chain, issues.

Issue classification — конкретные проблемы: `DnsTimeout` (DNS resolver не ответил), `TcpRstEarly` (TCP закрылся <1с с 0/0 байт — firewall RST / TLS fail / block). Verbose mode (🔬 dbg) переключает `log_level=debug` с atomic config rebuild и revert. Pre-session backfill копирует last 60s matching events в новую сессию — не теряете первые секунды проблемы, ради которой начинали recording.

### Системный трей

Tray-иконка остаётся видимой после закрытия главного окна и даёт:

- **Start / Stop** sing-box.
- **Переключатель прокси** — при включённом Clash API прокси активной группы появляются как submenu с отмеченным текущим выбором. Переключение из трея запускает тот же путь, что и переключение в списке серверов.
- **Показать главное окно** / **Exit**.

В сочетании с CLI флагом `-tray` это режим headless-стиля: лаунчер стартует скрытым, всем управляете из трея, главное окно открываете только когда нужна настройка.

Keyboard shortcuts (работают независимо от текущей активной вкладки, кроме случая, когда фокус в текстовом поле):

| Шорткат | Действие |
| --- | --- |
| `⌘R` / `Ctrl+R` | Reconnect (kill sing-box для restart — supervisor авто-восстанавливает) |
| `⌘U` / `Ctrl+U` | Обновить подписки |
| `⌘P` / `Ctrl+P` | Пинг всех прокси (то же, что кнопка ping-all над списком серверов) |

### Headless control plane — Debug API

Локальный HTTP API на `127.0.0.1`, bearer-auth, off by default. ~30 локальных эндпоинтов в пяти группах (плюс группы `/remote/*`, `/daemon/*` и `/chains/*`, когда включена их capability):

| Группа | Что покрывает |
| --- | --- |
| **Health & info** | health-check (без авторизации), версия лаунчера / sing-box / API |
| **State read** | running state, активный прокси, группа, список прокси, full state, resolved outbounds |
| **State write** | rules / DNS / DNS-rules с режимами `replace` и `append`, schema-validation перед commit'ом, mutex per state path |
| **Actions** | start / stop / update-subs / ping-all / rebuild-config — синхронные триггеры |
| **Traffic Profiler control** | start / stop / clear / live snapshot / sessions list / export / drop / processes / verbose toggle |
| **Snapshot и диагностика** | `/debug/snapshot` — template + state + cache + config одним JSON для bug-report; `/debug/goroutines` — дамп стеков всех горутин без остановки процесса; `/debug/ui` — стек overlay-ев и фокус каждого окна, `/debug/ui/overlays/clear` размораживает окно, заблокированное забытым overlay-ем |

Use cases: скрипты автоматизации (`bash` + `curl`), MCP-обёртки для AI-агентов, CI/CD валидация новых шаблонов, headless deployment, регрессионные фикстуры. Публичного, документированного, скриптуемого HTTP API такого охвата нет ни у одного другого desktop sing-box клиента.

**Полный референс + curl-cookbook:** [`docs/API.md`](docs/API.md). Дизайн-нотации: [SPEC 038](SPECS/038-F-C-DEBUG_API/SPEC.md).

Включается в **Settings → Debug API (localhost)**. Тот же `snapshot.Build()` дёргает кнопка **Copy snapshot** в Diagnostics — один клик упаковывает полный стейт для bug-report.

### Auto-update и supervision

- **Process supervision** — 3 попытки restart, окно стабильности 180 секунд сбрасывает счётчик, graceful shutdown с deadline 2 секунды. UI показывает `[restart 2/3]` во время recovery. Тот же паттерн, что у `systemd RestartSec` + `StartLimitBurst`.
- **Per-source heartbeat** (раз в час) — обновляются только просроченные подписки, retry через 15 секунд при failure, immediate retry на VPN-event с cooldown 5 секунд против шторма.
- **Atomic writes** — `stage → rename` для config, state и settings. Kill -9 или потеря питания никогда не оставит полузаписанный файл. Неудачная загрузка оставляет сохранённые узлы подписки как были.
- **Power-event aware** — sleep/resume listener; HTTP-запросы не висят после wake.
- **Self-update** — pinned версия ядра-форка sing-box-lx (Leadaxe/sing-box-lx, с XHTTP + AmneziaWG) автоматически перекачивается при mismatch ([SPEC 046](SPECS/046-F-N-PINNED_CORE_AND_TEMPLATE/SPEC.md)); self-update лаунчера проверяется один раз при старте, popup при новой версии.

## Совместимость с VPN-провайдерами

Подтверждённая работа с каноническим subscription-header протоколом для следующих панелей:

| Панель | Формат subscription URL | HWID-binding ([SPEC 061](SPECS/061-F-N-SUBSCRIPTION_HEADER_PROTOCOL/SPEC.md)) |
| --- | --- | --- |
| **Marzban** | `https://panel.example.com/sub/<token>` | да — `X-Hwid` + `X-Hwid-Limit` |
| **Marzneshin** | `https://panel.example.com/sub/<token>` | да |
| **Remnawave** | `https://panel.example.com/sub/<token>` | да — канонические XTLS-format announce headers |
| **NashVPN** | `https://sub.example.com/<token>` | да — провайдер отдаёт пустое тело без HWID-headers |
| **V2Board / Xboard** | `https://panel.example.com/api/v1/client/subscribe?token=<...>` | частично — только `subscription-userinfo` |
| **3X-UI / X-UI** | прямые vless/vmess/trojan URI | n/a |
| **Sing-box subscription** | любой совместимый источник `sing-box export` | n/a |

User Agent: `singbox-launcher/<version> (<os> <arch>)`. Контроли приватности в Settings:

- **Send device ID** — opt-out для `X-Hwid`. При отключении HWID-binding панели могут отказать в выдаче подписки.
- **Hash device model** — отправляет `hash(model)` вместо чистой строки модели.
- **Device ID (HWID)** — random UUIDv4, не выводится из железа. Перегенерировать в любой момент.

## Требования

### Windows

- **Рекомендуется:** Windows 10 / 11 (x64).
- **Legacy:** Windows 7 (x86/x64) через отдельную сборку `singbox-launcher-<version>-win7-32.zip` с форк-ядром sing-box-lx (32-bit `windows-386-legacy-windows-7` — **XHTTP + AmneziaWG 2.0 работают и на Win7**) и 32-bit `wintun.dll`.
- [sing-box-lx](https://github.com/Leadaxe/sing-box-lx/releases) — форк-ядро (XHTTP + AmneziaWG), авто-загрузка через вкладку Локально на **всех** Windows-сборках, включая Win7 32-bit (`legacy-windows-7`).
- [WinTun](https://www.wintun.net/) (wintun.dll, лицензия MIT) — авто-загрузка через вкладку Локально.

### macOS

- **Universal** (рекомендуется): Apple Silicon и Intel, macOS 12 (Monterey) и новее. На Apple Silicon ядру нужна macOS 13 (Ventura).
- **Intel-only legacy build** (`macos-catalina.zip`): Intel-маки на macOS от 10.13 (High Sierra) до 11 (Big Sur).
- На Intel-маке с macOS ниже 13 лаунчер ставит legacy-сборку ядра (минимум macOS 10.13, как у апстрима sing-box), в ней нет протокола naive: узлы naive снимаются из конфига с предупреждением. На macOS 13 и новее доступны все протоколы.
- **Daemon-режим** (опционально; macOS, Windows 10/11 x64 и arm64) дополнительно требует ядра, собранного с сабкомандой `lxd` (`with_lx_command`). Пин `RequiredCoreVersion` её включает (актуальное значение — в `internal/constants/constants.go`, единственный источник истины). См. [docs/DAEMON_AND_REMOTE.md](docs/DAEMON_AND_REMOTE.md).
- [sing-box-lx](https://github.com/Leadaxe/sing-box-lx/releases) — форк-ядро (XHTTP + AmneziaWG), авто-загрузка через вкладку Локально.

### Linux

Готовые сборки не распространяются. Сборка из исходников — см. [Сборка из исходников](#сборка-из-исходников). Помощь с тестированием на популярных дистрибутивах приветствуется — открывайте issue с feedback.

## Установка

### Windows

#### Вариант 1: установщик (рекомендуется, Windows 10 / 11 x64)

1. Скачайте `singbox-launcher-<version>-win64-setup.exe` с [GitHub Releases](https://github.com/Leadaxe/singbox-launcher/releases) и запустите — один запрос прав администратора. Программа ставится в `C:\Program Files\singbox-launcher`, данные — в `%LOCALAPPDATA%\singbox-launcher`; ядро, `wintun.dll`, шаблон и Mesa3D уже внутри, первый запуск ничего не качает.
2. Задачи по желанию: ярлык на рабочем столе, «Запускать вместе с Windows», программный OpenGL (Mesa3D) для RDP / ВМ без видеокарты.
3. Откройте **Wizard** → вставьте subscription URL → пройдите вкладки → **Save** → **Start**.

Установка новой версии поверх сохраняет данные; работающий лаунчер установщик закрывает сам (VPN останавливается штатно). Удаление — через **Параметры → Приложения**, с вопросом, удалять ли данные. Установщик пока не подписан: SmartScreen может показать «Windows защитила ваш компьютер» — **Подробнее → Выполнить в любом случае**.

#### Вариант 2: portable-архив

1. Скачайте релиз с [GitHub Releases](https://github.com/Leadaxe/singbox-launcher/releases) — обычный архив для Win 10/11, `singbox-launcher-<version>-win64-full.zip`, если нужно всё сразу (ядро, `wintun.dll`, шаблон, Mesa3D для RDP/ВМ без GPU — первый запуск ничего не качает), `singbox-launcher-<version>-win7-32.zip` для Windows 7 (установщика для неё нет).
2. Распакуйте в папку, куда может писать ваша учётная запись (например, `D:\Tools\singbox-launcher` или папку в профиле): в архиве лежит `portable.txt`, и настройки остаются рядом с программой. `C:\Program Files\…` тоже подойдёт, но писать туда может только администратор, поэтому маркер там не учитывается, и данные живут в `%LOCALAPPDATA%\singbox-launcher` (см. [Где лежат данные](#где-лежат-данные)).
3. Запустите `singbox-launcher.exe`. Он стартует **без прав администратора**, без запроса UAC.
4. Вкладка **Локально** → **Download** скачает `sing-box.exe`, затем **Download wintun.dll** при необходимости.
5. Откройте **Wizard** → вставьте subscription URL → пройдите вкладки → **Save** → **Start**.

**TUN и права администратора.** Режиму прокси (`proxy-in` с системным прокси) права не нужны. TUN (по умолчанию) создаёт сетевой адаптер и меняет маршруты — Windows разрешает это только администраторам: **Start** без прав показывает диалог — **Перезапустить от имени администратора** (один запрос UAC; лаунчер перезапустится с правами, с теми же данными, и поднимет VPN) или **Перейти в режим прокси** (выключает TUN и включает системный прокси). У окна с правами в заголовке — `(Администратор)`. При включённом TUN лаунчер запрашивает эти права сразу при старте (один запрос UAC, `-tray`/`-start` сохраняются); выключается в Settings → Connection → **Запрашивать права администратора при старте, если включён TUN**.

**Автозапуск**: **Settings → Connection → Запускать вместе с Windows** запускает лаунчер в трее при входе (значение `singbox-launcher` в `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`); **Подключать VPN при входе** заодно поднимает VPN — в режиме прокси сразу, с TUN через диалог выше. Установщику — `singbox-launcher.exe -autostart=on|off`.

**Windows 7 (`win7-32`)** остаётся в прежней модели: всегда работает от имени администратора (запрос UAC при каждом запуске), поэтому TUN работает сразу, без диалога выше; данные лежат рядом с программой (`portable.txt` учитывается и в `C:\Program Files\…`), без установщика, службы и автозапуска.

Переход с portable-копии на установщик: в старой копии снимите **Settings → Storage → Portable mode** (данные переедут в `%LOCALAPPDATA%\singbox-launcher`), затем ставьте — или перенесите настройки через LX Backup. Если старая копия ещё на диске, **Открыть файл…** в диалоге **Загрузить** (Read) конфигуратора загрузит её `bin\wizard_states\state.json` (или любой снапшот оттуда), а **Импорт из файла…** в окне **+ Добавить** на вкладке Remote добавит её удалённые серверы из `bin\remote-daemons.json`.

### macOS

#### Вариант 1: install-скрипт (рекомендуется)

```bash
curl -fsSL https://raw.githubusercontent.com/Leadaxe/singbox-launcher/main/scripts/install-macos.sh | bash
```

Устанавливает в `/Applications/`, снимает quarantine, чинит permissions, обеспечивает совместимость с Apple Silicon и свежими macOS. Ядро кладёт в папку данных, шаблон — в бандл, так что первый запуск ничего не качает. В конце предлагает создать защищённую копию ядра для TUN: TUN — режим системного VPN, ядру нужны права root, и от root лаунчер запускает только копию в `/Library/PrivilegedHelperTools/sing-box-lxd` (один запрос пароля администратора; можно отказаться — тогда лаунчер попросит её при первом старте с TUN). Если часы Mac сильно отстают, скачивание падает с `curl: (60) … certificate is not yet valid` — включите автоматическую установку времени. Для конкретной версии:

```bash
curl -fsSL https://raw.githubusercontent.com/Leadaxe/singbox-launcher/main/scripts/install-macos.sh | bash -s -- v1.1.0
```

#### Вариант 2: Homebrew

```bash
brew install --cask leadaxe/tap/singbox-launcher
```

Cask лежит в [Leadaxe/homebrew-tap](https://github.com/Leadaxe/homebrew-tap) и идёт за стабильными релизами (обновляется в течение нескольких часов после релиза); `brew upgrade --cask singbox-launcher` обновляет приложение, данные в `~/Library/Application Support/singbox-launcher` остаются. Ставится только `.app` и, как и в скрипте, с него снимается атрибут карантина; ядро и шаблон скачиваются при первом запуске. `brew uninstall --zap --cask singbox-launcher` удаляет заодно данные и логи.

#### Вариант 3: ручная установка

1. Скачайте macOS ZIP с [Releases](https://github.com/Leadaxe/singbox-launcher/releases) и распакуйте.
2. Снимите quarantine:
   ```bash
   xattr -cr "singbox-launcher.app" && chmod +x "singbox-launcher.app/Contents/MacOS/singbox-launcher"
   ```
3. Дважды кликните `singbox-launcher.app` или `open singbox-launcher.app` из терминала. Если macOS блокирует, разрешите через **System Settings → Privacy & Security → Open Anyway**.

### Linux

Соберите из исходников ([Сборка из исходников](#сборка-из-исходников)), затем:

```bash
chmod +x singbox-launcher
./singbox-launcher
```

`sing-box` авто-скачивается при первом запуске в `bin/` каталога данных (см. [Где лежат данные](#где-лежат-данные)). Порядок поиска: `SINGBOX_LAUNCHER_CORE` (явный путь) → скачанный/каталог данных `bin/sing-box` → ядро рядом с бинарём (если положено) → `PATH`. `PATH` проверяется **последним**, а не первым — дистрибутивный `sing-box` почти никогда не форк `sing-box-lx`, который нужен лаунчеру (XHTTP, AmneziaWG). Если всё же нужен бинарь из `PATH`, укажите его явно через `SINGBOX_LAUNCHER_CORE`. Заметка: `setcap cap_net_admin+ep` не срабатывает на домашнем разделе, смонтированном с `nosuid`, — либо запускайте через `sudo`, либо перенесите бинарь на раздел без этого флага.

## Где лежат данные

Лаунчер разделяет три роли вместо того, чтобы держать всё рядом с исполняемым файлом: **программа** (только чтение: бинарь, поставляемые шаблон/локали/ядро), **данные** (состояние, подписки, скачанные ядро/шаблон, кэши) и **логи**.

| Платформа | Программа (только чтение) | Данные | Логи |
|---|---|---|---|
| Linux | каталог бинаря | `$XDG_DATA_HOME/singbox-launcher` (по умолчанию `~/.local/share/singbox-launcher`) | `$XDG_STATE_HOME/singbox-launcher/logs` (по умолчанию `~/.local/state/singbox-launcher/logs`) |
| macOS, установлен как `.app` | `…app/Contents/MacOS` | `~/Library/Application Support/singbox-launcher` | `~/Library/Logs/singbox-launcher` |
| macOS, голый бинарь | каталог бинаря | совпадает с программой (portable) | `<программа>/logs` |
| Windows | каталог `.exe` | `%LOCALAPPDATA%\singbox-launcher` | `%LOCALAPPDATA%\singbox-launcher\logs` |
| Любая платформа, **portable-режим** | каталог бинаря | совпадает с программой | `<программа>/logs` |

Внутри каталога данных раскладка — та же структура `bin/…`, что раньше лежала рядом с исполняемым файлом: `bin/config.json`, `bin/wizard_states/` (`state.json`, именованные снапшоты, `remote/<machine-id>/` на сопряжённую машину), `bin/subscriptions/<id>.raw`, `bin/rule-sets/*.srs`, `bin/sing-box(.exe)`, `bin/wintun.dll` — это стабильный контракт, на который могут полагаться внешние инструменты (backup-скрипты, MCP-серверы, CI).

**Portable-режим** держит всё рядом с папкой программы — классическая раскладка «на флешке». Включён по умолчанию во всех zip-релизах для Windows (маркер `portable.txt` идёт вместе с архивом; установщик маркера не ставит и удаляет оставшийся); переключается из **Settings → Storage → Portable mode** (переносит данные и перезапускает приложение), либо маркер `portable.txt` рядом с бинарём можно положить/удалить руками. Недоступен на macOS-сборках `.app` и не нужен для голого бинаря macOS (он и так portable).

**Переменные окружения** (для Flatpak-обёрток, упаковки, CI или нестандартной раскладки дисков), каждая независимо:

- `SINGBOX_LAUNCHER_DATA_DIR` — где лежат состояние, кэш, скачанное ядро.
- `SINGBOX_LAUNCHER_LOG_DIR` — куда пишутся логи.
- `SINGBOX_LAUNCHER_CORE` — явный путь к бинарю `sing-box`, в обход порядка поиска выше.

**Посмотреть, где что лежит**: **Settings → Storage** показывает Mode/Program/Data/Logs/Core/Template с кнопками **Open** у каждой строки и кнопкой **Copy paths** (вставьте результат в bug report). На машине, где окно не поднимается (например, NixOS без рабочего GL-драйвера), запустите `singbox-launcher -paths` — тот же блок печатается в stdout, и процесс выходит.

**Удалить лаунчер и его данные**: саму папку программы (исполняемый файл, на macOS — `.app`) удаляйте как угодно — лаунчер её не трогает. Чтобы аккуратно удалить ещё и данные с логами, используйте **Settings → Storage → Remove all data…** либо `singbox-launcher -purge-data` для просмотра плана (добавьте `-yes`, чтобы выполнить). В обоих случаях VPN должен быть остановлен. На Windows заодно удаляется запись **автозапуска**, если она указывает на эту копию. Без прав администратора сетевая очистка (призрачные адаптеры, правила брандмауэра) и остатки в защищённой папке программы пропускаются с пометкой «Нужны права администратора». Оставшаяся в `Program Files` старая копия данных при следующем запуске снова скопируется в `%LOCALAPPDATA%`; `"<exe>" -purge-data -yes` из командной строки администратора доделает очистку.

**Обновление на macOS**: если данные раньше лежали внутри старого `.app`, первый запуск версии с новой раскладкой переносит их автоматически в `~/Library/Application Support/singbox-launcher`. Перетаскивание нового `.app` поверх старого в Finder заменяет бандл (и всё, что ещё было внутри) *до* первого запуска нового бинаря, так что перенести в этом случае уже нечего — **сделайте бэкап заранее** (Settings → Backup → LX Backup) или обновляйтесь на месте через `build/build_darwin.sh -i`, который меняет только исполняемый файл.

## Сборка из исходников

См. платформо-специфичные гайды:

- **Windows** — [docs/BUILD_WINDOWS.md](docs/BUILD_WINDOWS.md) (Go 1.24+, требуется GCC, опционально `rsrc` для иконки)
- **macOS** — `./build/build_darwin.sh [universal|arm64|intel|legacy]` (`legacy` — Intel, macOS 10.13+, нужен Go из `build/setup_go_for_macos1013.sh`), опционально `-i` для установки/обновления в `/Applications`. Без типа сборки собирает **под архитектуру этого Mac** — быстрый путь для локальной работы; для релизной сборки передайте `universal`
- **Linux** — [docs/BUILD_LINUX.md](docs/BUILD_LINUX.md) (Go 1.24+, OpenGL + X11 dev-пакеты, или Docker-сборка)

Quick reference:

```bash
git clone https://github.com/Leadaxe/singbox-launcher.git
cd singbox-launcher

# macOS — сборка под этот Mac и установка в /Applications
./build/build_darwin.sh -i

# macOS — universal binary (релизы)
./build/build_darwin.sh -i universal

# Linux — сборочный скрипт с проверкой пакетов
./build/build_linux.sh

# Windows — см. docs/BUILD_WINDOWS.md
build\build_windows.bat
```

## Тесты

Используйте централизованные скрипты в `build/` — они исключают GUI-пакеты, требующие OpenGL на headless-runner'ах:

```bash
./build/test_linux.sh    # Linux
./build/test_darwin.sh   # macOS
build\test_windows.bat   # Windows
```

Чтобы запустить GUI-тесты локально, задайте `TEST_PACKAGE` в скрипте или вызовите `go test` напрямую на нужном пути.

## Документация

- **[docs/README.ru.md](docs/README.ru.md)** — оглавление всех документов из `docs/`.
- **[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)** — полная карта архитектуры проекта.
- **[SPECS/CONSTITUTION.md](SPECS/CONSTITUTION.md)** — архитектурные инварианты.
- **[SPECS/](SPECS/)** — 200+ спецификаций фич и задач (HWID protocol, traffic profiler, debug API, preset bundles, state-as-template-diff, atomic writes, typed event bus, daemon-режим ядра, удалённые машины, …).
- **[docs/API.md](docs/API.md)** — референс Debug API с curl-рецептами.
- **[docs/DAEMON_AND_REMOTE.md](docs/DAEMON_AND_REMOTE.md)** — daemon-режим ядра, сопряжение, управление удалёнными машинами.
- **[docs/SECURITY_MODEL.ru.md](docs/SECURITY_MODEL.ru.md)** — что исполняется с высокими правами и по каким правилам; как сообщить об уязвимости — [SECURITY.md](SECURITY.md).
- **[docs/WIZARD_TEMPLATE.ru.md](docs/WIZARD_TEMPLATE.ru.md)** — справочник по синтаксису `wizard_template.json` (для VPN-провайдеров, поставляющих собственный шаблон).
- **[contract/docs/generated/index.md](contract/docs/generated/index.md)** — справочник полей по схемам, генерируется из общего реестра: параметры ссылки, поля тела и [коды деградации](contract/docs/generated/warnings.md) на узле.
- **[docs/Protocols.ru.md](docs/Protocols.ru.md)** — обвязка лаунчера вокруг узла: теги сборки, JSON-массивы Xray, share URI и входные формы, которые не являются ссылками.
- **[docs/ParserConfig.ru.md](docs/ParserConfig.ru.md)** — справочник по настройке парсера подписок.
- **[docs/TRAFFIC_PROFILER.md](docs/TRAFFIC_PROFILER.md)** — внутренности и использование Traffic Profiler.
- **[docs/TEMPLATE_REFERENCE.md](docs/TEMPLATE_REFERENCE.md)** — справочник схемы `wizard_template.json`.
- **[docs/BUILD_LINUX.ru.md](docs/BUILD_LINUX.ru.md)** — сборка и запуск на Linux.
- **[docs/TROUBLESHOOTING.ru.md](docs/TROUBLESHOOTING.ru.md)** — известные проблемы по платформам и где лежат их решения.

## Решение проблем

| Симптом | Что проверить первым |
| --- | --- |
| sing-box не стартует | **Локально → Скачать** ставит ядро. Если Start всё равно не работает, откройте **🔍 Диагностика → Окно логов → Ядро** и прочитайте строку `FATAL` — см. [ядро не запускается](docs/TROUBLESHOOTING.ru.md#ядро-не-запускается-в-логе-fatal) (`default outbound not found`, `dependency[…] not found`, занят порт 9090). |
| Не скачиваются ядро / `wintun.dll` / переводы (GitHub заблокирован) | Зеркала пробуются автоматически; иначе скачайте руками или возьмите установщик для Windows / `win64-full.zip`, которым загрузки не нужны — см. [docs/TROUBLESHOOTING.ru.md](docs/TROUBLESHOOTING.ru.md#скачивание-ядра-wintundll-или-переводов-зависает-или-падает). |
| Ошибки сертификатов `x509: …` | Часы, проверка HTTPS в антивирусе, IP вместо SNI — см. [docs/TROUBLESHOOTING.ru.md](docs/TROUBLESHOOTING.ru.md#ошибки-x509-и-другие-ошибки-сертификатов). |
| Конфигуратор не сохраняет | Вкладка «Внутренний» в **Окне логов** — там записана ошибка проверки. |
| Список серверов пуст / неактивен | sing-box не запущен (список намеренно неактивен, пока движок не поднят). |
| Подписка возвращает пусто / ошибки | Проверьте **Subscription identification** в Settings — HWID-binding панели требуют `Send device ID` включённым. Смотрите tooltip ⚠ badge — там announce от провайдера. |
| Windows: Start показывает «Для TUN нужны права администратора» | Лаунчер работает без прав администратора, а TUN они нужны. Выберите **Установить службу**, **Перезапустить от имени администратора** или **Перейти в режим прокси** — см. [docs/TROUBLESHOOTING.ru.md](docs/TROUBLESHOOTING.ru.md#start-показывает-для-tun-нужны-права-администратора). |
| Windows: SmartScreen или антивирус блокирует лаунчер или `sing-box.exe` | Файлы не подписаны; сверьте SHA-256 с `checksums.txt` и добавьте исключения — см. [docs/TROUBLESHOOTING.ru.md](docs/TROUBLESHOOTING.ru.md#антивирус-удаляет-или-блокирует-лаунчер-или-sing-boxexe). |
| Windows: VPN при входе в систему | **⚙️ Настройки → Подключение** — см. [запуск вместе с Windows](docs/TROUBLESHOOTING.ru.md#запуск-вместе-с-windows-и-подключение-при-входе); с TUN нужна служба или Планировщик заданий. |
| Linux: TUN просит capabilities при каждом старте | `setcap` ставится на ядро, а не на лаунчер; повторять после каждого обновления ядра; на разделе с `nosuid` не действует — см. [docs/TROUBLESHOOTING.ru.md](docs/TROUBLESHOOTING.ru.md#start-снова-и-снова-просит-linux-capabilities). |
| Linux: пароль спрашивают при старте/остановке VPN или смене сети | `systemd-resolved` + Polkit авторизуют каждое действие `resolvectl` по D-Bus отдельно — см. [docs/TROUBLESHOOTING.ru.md](docs/TROUBLESHOOTING.ru.md#linux). |
| Интерфейс на английском | **⚙️ Настройки → Язык** → Русский; если его нет в списке, нажмите **⬇** рядом и перезапустите лаунчер. |
| Win7 32-bit: иконка в трее есть, окно пустое / без виджетов | OpenGL 2.0 против требования Fyne 2.1+ — см. [docs/WIN7_OPENGL.md](docs/WIN7_OPENGL.md), drop-in фикс через Mesa3D. |
| Auto-update подписок молчит | Откройте **Settings → Subscriptions** — убедитесь, что `Auto-update subscriptions` включён. Heartbeat раз в час; immediate retry срабатывает на VPN-event. |
| Нужен полный state для bug-report | Debug API `GET /debug/snapshot` упакует template + state + cache + config одним JSON (см. [docs/API.ru.md](docs/API.ru.md)); иначе приложите файлы из **🔍 Диагностика → Папка логов**. |

## Вклад в проект

Для значимых фич проект использует spec-driven workflow — пишется SPEC в `SPECS/`, описывающий схему, фазы, инварианты и acceptance criteria до кода. См. [AGENTS.md](AGENTS.md) (contributor guide) и [SPECS/README.md](SPECS/README.md) (closing-task checklist).

Стандартный flow:

1. Форк репозитория.
2. Ветка от `develop` (`git checkout -b feature/your-feature`).
3. Для нетривиальной работы — сначала draft SPEC и обсуждение.
4. Коммит, push, Pull Request в `develop`.

Code style: `gofmt`, `golangci-lint`. Публичные функции должны быть задокументированы. Новые пути должны логировать start / success / error по `SPECS/CONSTITUTION.md §5`.

## Лицензия

GNU General Public License v3.0 — см. [LICENSE](LICENSE).

Коммерческое лицензирование от Leadaxe доступно для использований, несовместимых с GPLv3. Коммерческие условия согласуются приватно и не публикуются в репозитории. Контакт: [leadaxe@gmail.com](mailto:leadaxe@gmail.com). См. [LICENSING.md](LICENSING.md).

## Благодарности

- [SagerNet/sing-box](https://github.com/SagerNet/sing-box) — proxy-движок.
- [Fyne](https://fyne.io/) — кросс-платформенный UI-фреймворк.
- Всем контрибьюторам проекта.

## Поддержка

- **Telegram-канал** — [@singbox_launcher](https://t.me/singbox_launcher)
- **Issues** — [GitHub Issues](https://github.com/Leadaxe/singbox-launcher/issues)

---

*Независимый проект. Не аффилирован с проектом sing-box.*
