# Протоколы и форматы ссылок singbox-launcher

**🌐 Язык**: [English](Protocols.md) | Русский

## Справочник по схемам генерируется из реестра

Таблицы, которые жили здесь раньше — какие протоколы лаунчер понимает, какие
параметры читает у каждой ссылки и во что они превращаются в `config.json`, —
теперь **генерируются из `contract/registry/`**, реестра, общего с мобильным
приложением LxBox. Один источник, один набор правил, оба приложения.

📄 **[`contract/docs/generated/index.md`](../contract/docs/generated/index.md)** —
оглавление: каждая схема со своим `singbox_type`, источниками и наличием формы
ссылки, плюс общие суб-схемы (TLS/REALITY, транспорты, multiplex, dialer) и
лимиты контракта. У каждой схемы своя страница с двумя таблицами: параметры
ссылки (`uri.query.*` → путь в теле, куда параметр переводится) и поля тела
(тип, допустимые значения, дефолт, что санитайзер делает с негодным значением).

⚠️ **[`contract/docs/generated/warnings.md`](../contract/docs/generated/warnings.md)** —
коды деградации на узле: severity, текст, который показывает приложение, и
обратный индекс «какое поле какой схемы ставит этот код». Окно Info узла ведёт
прямо на якорь оттуда (`warnings.md#<code>`).

Оба файла пересобираются командой `go generate ./contract/...`, и CI-джоба
`Contract` сверяет их на каждом PR: **руками не править — менять надо реестр.**
Реестр нормативен; при расхождении с чем-либо на этой странице прав реестр.

Какие узлы берёт Направление и какие имена получают узлы —
[**`DIRECTION_FILTERS.ru.md`**](DIRECTION_FILTERS.ru.md).

## Что осталось описано здесь

Реестр описывает узел: его схемы, параметры и поля. Он не описывает **обвязку
лаунчера вокруг** узла — её и держит остаток этой страницы:

- [Транспорт xhttp и AmneziaWG](#транспорт-xhttp-и-amneziawg) — что добавляет ядро форка
- [JSON-массив полных конфигов Xray/V2Ray](#json-массив-полных-конфигов-xrayv2ray) — вид тела подписки
- [Цепочки хопов](#цепочки-хопов-что-проверяет-лаунчер) — из-за чего цепочка не собирается
- [Коды деградации на узле](#коды-деградации-на-узле) — как код попадает на узел и где живёт
- [Share URI из outbound](#share-uri-из-outbound-и-wireguard-endpoint-обратно-к-ссылке) — обратное направление, из `config.json` снова в ссылку
- [Документы и исходный код парсера URI](#документы-и-исходный-код-парсера-uri)
- [Голый `.conf`-текст, Amnezia `vpn://`, OpenVPN `.ovpn`, добавление из файла](#amnezia-vpn) — входные формы, которые не являются ссылками
- [Ссылки `lxbox://`](#ссылки-lxbox) — подписка, серверы или правила одной ссылкой

## Транспорт xhttp и AmneziaWG

Лаунчер скачивает и запускает ядро **[sing-box-lx](https://github.com/Leadaxe/sing-box-lx)**: sing-box и фичи форка — XHTTP, AmneziaWG, MASQUE, VLESS-шифрование, TrustTunnel, OpenConnect, цепочки хопов, DNS-группы и другие ([полный список](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/README.ru.md)). Стоковый sing-box отвергает конфиг с их полями при загрузке, с явной ошибкой.

**XHTTP.** `type=xhttp` в ссылках VLESS и Trojan и `net=xhttp` в VMess дают транспорт `xhttp` со всеми его полями, и те же поля уходят обратно в ссылку. Работает с TLS и REALITY; XTLS Vision с ним не допускает сам протокол. `httpupgrade` — отдельный транспорт. Поля и умолчания — [транспорты](../contract/docs/generated/index.md) и [описание ядра](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lx-config.md).

**AmneziaWG 1.x, 2.0 и 3.x.** Узел WireGuard может нести поля AmneziaWG: `jc` / `jmin` / `jmax`, `s1`–`s4`, `h1`–`h4` (число или диапазон `lo-hi`), `i1`–`i5`; с 3.0 — `headerprotectionkey`, `contentpaddingaddition` и таймеры; с 3.1 — `randomtrailers`, `disablecookies`. Источники: ссылки `wireguard://` и `awg://`, [профили Amnezia `vpn://`](#amnezia-vpn), [текст `.conf`](#голый-conf-текст-interfacepeer). Узел без этих полей — обычный WireGuard. Каждое поле с пределами и нужной версией ядра — [`wireguard`](../contract/docs/generated/protocols/wireguard.md).

## JSON-массив полных конфигов Xray/V2Ray

Подписка может ответить не списком ссылок, а JSON. Лаунчер читает два диалекта и различает их по записям: у записи Xray есть `protocol`, у записи sing-box — `type`.

| Тело | Что получится |
|---|---|
| Массив конфигов Xray или один конфиг Xray | узлы каждого конфига |
| Один outbound sing-box: `{"type": "vless", …}` | один узел |
| Массив outbound'ов sing-box | узел на каждый |
| Конфиг sing-box или массив конфигов | узлы из `outbounds` и `endpoints`; группы `selector` и `urltest` приходят группами |

Берутся только узлы. `dns`, `routing` / `route`, `inbounds` и прочие секции чужого конфига в ваш не попадают.

**Имена.** Конфиг Xray с одним узлом даёт ему имя из `remarks`; без `remarks` — `xray-<номер>`. Если узлов в конфиге несколько, к имени добавляется собственный тег outbound'а. Префикс и постфикс контейнера применяются после этого.

**Балансировщик.** Конфиг Xray с `routing.balancers` даёт свои узлы и группу над ними под именем из `remarks`.

**`dialerProxy`.** Outbound, который соединяется через другой (`streamSettings.sockopt.dialerProxy`), даёт два узла: сам узел и хоп `<имя>_jump_server`; узел получает `detour` на хоп. Хопом может быть любой протокол, который бывает узлом. Если хопа в конфиге нет или это служебный outbound, узел пропускается, а у подписки появляется предупреждение. Два случая хопом не являются:

- `dialerProxy` на `freedom` с `settings.fragment` — TLS-фрагментация самого узла;
- `dialerProxy` у **WireGuard** на `freedom` с `settings.noises` — шум становится полями AmneziaWG узла: элементы `hex` идут в `i1`–`i5`, элементы `rand` дают `jc`, `jmin`, `jmax`. То, чему нет аналога, отмечается кодом `xray_noise_partial`, значения вне границ — `xray_noise_out_of_range`.

Пример такой подписки с вымышленными данными: [xray_subscription_array_sample.json](examples/xray_subscription_array_sample.json).

## Цепочки хопов: что проверяет лаунчер

Цепочка хопов (**Sources → Add hop chain**) — это маршрут `вы → хоп 1 → хоп 2 → … → сайт`. Хопы перечислены в порядке пакета: первый ближе всех к вам, адрес последнего видит сайт. `detour` читается наоборот — «через кого соединяется этот узел». Хопом может быть узел, группа, Направление или другая цепочка; переключение группы меняет маршрут без перезапуска. Для остального лаунчера цепочка — узел: Направления берут её своими фильтрами.

Из-за одной неверной цепочки ядро отвергает весь конфиг, поэтому лаунчер проверяет цепочки сам. Редактор не сохраняет цепочку с ошибкой; на сборке такая цепочка выпадает с кодом из [предупреждений](../contract/docs/generated/warnings.md):

| Что не так | Код |
|---|---|
| Меньше двух хопов, пустой хоп, повтор, цепочка ссылается на себя | `chain_invalid` |
| Хопа нет в конфиге. Выпадает вся цепочка: маршрут без хопа — другой маршрут | `chain_hop_missing` |
| Другая цепочка стоит не первой | `chain_nested_position` |
| Узел или группа после первой позиции уже заняты другой цепочкой или стоят в двух местах. Сделайте копию узла | `chain_detour_conflict` |
| Узел стоит на входе и внутри группы дальше | `chain_detour_ring` |
| Собственный detour нижнего хопа ведёт в более поздний | `chain_detour_ring_detour` |
| У узла после первой позиции фиксированный локальный порт | `chain_hop_local_port` |
| Другой узел носит имя `<цепочка>#<номер>`, которое ядро даёт хопам | `chain_hop_tag_taken` |
| `rewrite` цепочки меняет `detour` | `chain_rewrite_detour` |
| Ядро не знает цепочек | `chain_unsupported_by_core` |

Направление не берёт в состав цепочку, которая сама идёт через это Направление: иначе трафик пошёл бы по кругу; код — `chain_cycle_through_direction`.

## Коды деградации на узле

Ссылка из публичной подписки сплошь и рядом кривая не по вине пользователя:
мусорный `fp=`, `packet_encoding` вне allowlist, неизвестный ядру тип обфускации.
Правило парсера — **деградируй узел, а не конфиг**: одно битое значение не должно
заставлять `sing-box check` отвергнуть весь файл и оставить пользователя без VPN.

Но деградация, доехавшая только до `debuglog`, невидима: UI и LxBox показывают
узел как ни в чём не бывало. Поэтому выживший узел несёт машиночитаемые коды
всего, что было молча подправлено:

- В коде это `configtypes.ParsedNode.Warnings []Warning`: код, путь поля, прежнее
  значение и параметры текста. На пару «код и путь» — одна запись.
- Нормативный словарь — **`contract/registry/warnings.json`**, общий с LxBox:
  обе стороны сообщают об одном событии одним именем.
- Go-константы живут в `core/config/subscription/parse_warnings.go`.

Коды делятся на два вида, и деление осознанное:

| Вид | Severity | Где живёт |
|---|---|---|
| Узел **выжил**, значение подправлено | `info` / `warning` | на узле, в `Warnings[]` |
| Узел **отброшен** на разборе | `error` | в причине отброса — объекта `ParsedNode` не существует |

📄 **Сами коды — все до одного, с обоими текстами и полем, которое их ставит, —
в [`contract/docs/generated/warnings.md`](../contract/docs/generated/warnings.md).**
Эта страница генерируется из реестра, поэтому отстать от правил не может; здесь
объясняется только, как код попадает на узел, а не какие коды бывают.

Тест-страж (`registry_sync_test.go`) держит обе стороны честными: каждый Go-код
обязан быть в реестре, а код, который никогда не вешается на узел, обязан быть
объявлен как `severity: error`.

## Документы и исходный код парсера URI

Для разработчика:

| Документ / место | Содержание |
|---|---|
| [`contract/registry/protocols/`](../contract/registry/protocols/) | Нормативный справочник полей, общий с LxBox: параметры каждой схемы, алиасы, допустимые значения, правила деградации. При расхождении этой страницы с реестром прав реестр. |
| [`PARSING_PRINCIPLES.md`](../contract/docs/PARSING_PRINCIPLES.md), [`IDENTITY.md`](../contract/docs/IDENTITY.md) | Как разобранный узел приводится к канону и что его опознаёт. |
| [`MAPPER_ENGINE.md`](../contract/docs/MAPPER_ENGINE.md) | Как разбирается источник: стадии, порядок записей реестра, обратный ход в ссылку. |
| [`contract/corpus/`](../contract/corpus/README.md) | Тестовые случаи, которые гоняют оба приложения. |
| [Подписки](../SPECS/features/subscriptions.md), [источники](../SPECS/features/sources.md) | Виды тела подписки, модель источников и узлов. |
| `core/config/linkmap` | Движок: один путь на все источники, по таблицам `mappers.*`. Имён схем и протоколов в нём нет. |
| `core/config/subscription` | `body_classify.go` — что за тело; `parse_body.go` — его разбор; `xray_json_array.go`, `xray_balancer.go`, `xray_element_engine.go` — JSON Xray; `singbox_import.go` — JSON sing-box; `wgconf_text.go`, `node_parser_amnezia.go` — `.conf` и `vpn://`; `share_uri.go` — обратно в ссылку. |

## Share URI из outbound и WireGuard endpoint (обратно к ссылке)

Лаунчер умеет превратить узел обратно в ссылку, даже если исходной у него нет: узел из `.conf`, из JSON или созданный руками. В списке серверов на вкладках **Local** и **Remote** щёлкните по серверу правой кнопкой → **Copy server link**. У сервера с хопом есть ещё **Copy jump server link**. Ссылка собирается из работающего `config.json` по тем же таблицам реестра, которыми ссылки читаются.

### Принцип и соответствие форматам

Ссылка описывает один узел. Здесь и в L×Box она читается обратно в тот же узел. Ссылки нет у `selector`, `urltest`, `direct`, `block`, `openvpn-client`, `openconnect`, `tailscale` и у WireGuard с несколькими пирами.

> ⚠️ В ссылке есть всё, что нужно для подключения: пароль, UUID, а у SSH, WireGuard и MASQUE — приватный ключ. У кого ссылка, у того и доступ.

### Поддерживаемые типы `outbound.type`

| `type` в JSON | Схема URI | Замечания |
|---|---|---|
| `vless` | `vless://` | `encryption=none`, transport/TLS как в подписках |
| `vmess` | `vmess://` + base64 | Контейнер JSON в base64 |
| `trojan` | `trojan://` | Пароль в userinfo |
| `shadowsocks` | `ss://` | SIP002, base64(`method:password`) |
| `socks` | `socks5://`, `socks4://`, `socks4a://` | По полю `version`; пользователь и пароль при наличии |
| `http` | `proxy-http://`, `proxy-https://` | Пользователь и пароль в userinfo; `proxy-https`, если у узла есть TLS |
| `hysteria` | `hysteria://` | Поля — [`hysteria`](../contract/docs/generated/protocols/hysteria.md) |
| `hysteria2` | `hysteria2://` | TLS SNI, `mport`, obfs и т.д. по возможности |
| `tuic` | `tuic://` | `uuid:password`; `congestion_control`, `udp_relay_mode`, `zero_rtt_handshake`, `heartbeat`; `alpn`/`sni`/`insecure` из TLS |
| `ssh` | `ssh://` | ⚠️ Ссылка несёт приватный ключ, если он есть в узле. Такую ссылку лаунчер отдаёт только после подтверждения |
| `naive` | `naive+https://` / `naive+quic://` | HTTP/2 (`naive+https`) или QUIC (`naive+quic`); user/pass в userinfo; `extra-headers` в query с `\r\n`-разделёнными парами (см. [`naive`](../contract/docs/generated/protocols/naive.md)). Требует sing-box **≥ 1.13.0** с build tag `with_naive_outbound` (ядро форка `1.14.0-lx.4+`). |
| `trusttunnel` | `tt://?` + base64url | Глубокая ссылка AdGuard TrustTunnel: двоичный контейнер (см. [`trusttunnel`](../contract/docs/generated/protocols/trusttunnel.md)). Настройки, которые есть только у клиента, не пишутся. Требует ядро `1.14.3-lx.21+`. |
| `anytls` | `anytls://` | Пароль в userinfo; TLS-блок обязателен; поля session-пула, если заданы |
| `masque` | `masque://` | Ключи base64(DER) в userinfo/`publickey=`, `ip`/`ipv6` склеиваются в `address=`; `vhttp` и `tls.server_name` → `vhttp=`/`sni=`. Требует ядро `1.14.0-lx.26+`. Узел, записанный как `masque-client` (конфиг для ядра с `1.15.0-lx.1-rc.6`), даёт ту же ссылку `masque://`, без полей, которых в новой форме нет. Ссылка несёт приватный ключ: лаунчер просит подтверждение. |
| `wireguard` | `wireguard://` | Обычно узел только в `endpoints[]`; формат и query — на странице [`wireguard`](../contract/docs/generated/protocols/wireguard.md). **Один URI ↔ один удалённый peer:** при нескольких элементах в `peers[]` кодирование не поддерживается. Ссылка несёт приватный ключ: лаунчер просит подтверждение. |

### API в коде

| Функция | Файл | Назначение |
|---|---|---|
| `ShareURIFromOutbound` | `core/config/subscription/share_uri.go` | Ссылка из JSON outbound'а; для `type: wireguard` зовёт `ShareURIFromWireGuardEndpoint` |
| `ShareURIFromWireGuardEndpoint` | тот же файл | Ссылка `wireguard://` из endpoint'а с одним пиром |
| `ShareProxyURIForOutboundTag` | `core/config/outbound_share.go` | Ссылка по тегу в `config.json`: сначала outbound, затем `endpoints[]` |
| `ShareURICarriesPrivateKey` | `core/config/subscription/share_uri_secret.go` | Несёт ли ссылка приватный ключ: поле реестра с ролью `private_key` |

`ErrShareURINotSupported` — узел нельзя записать одной ссылкой. Тесты: `share_uri_encode_test.go`, `core/config/outbound_share_test.go`.

## Входные формы, которые не являются ссылками

Узел приезжает не всегда в виде URI. Текст wg-quick `.conf` читает секция реестра
`mappers.conf`; профиль Amnezia распаковывается в такой же текст `.conf` и читается той
же секцией. Профиль OpenVPN ведёт секция `mappers.ovpn`.

### Amnezia (`vpn://`)

Ссылки **`vpn://…`**, которые экспортирует Amnezia VPN / AmneziaWG 2.0 (файл `.vpn` — это одна такая ссылка), принимаются напрямую: вставьте ссылку в поле Add вкладки Sources. Формат (эталон — `amnezia-vpn/config-decoder`): `vpn://` + base64url без padding, внутри qCompress (4 байта big-endian длины + zlib), под ним JSON всего профиля Amnezia.

Из профиля импортируется **только WireGuard/AmneziaWG-контейнер** (OpenVPN/Cloak/XRay-контейнеры пропускаются): сначала пробуется `defaultContainer`, затем остальные по порядку. Найденный `[Interface]/[Peer]`-конфиг уезжает в секцию `mappers.conf` реестра (набор полей — на странице [`wireguard`](../contract/docs/generated/protocols/wireguard.md)), поэтому применяются те же правила, что и у вставленного `.conf`: нормализация голых IP до CIDR, promote AWG-полей `Jc`/`Jmin`/`Jmax`/`S1`–`S4`/`H1`–`H4`/`I1`–`I5` в корень endpoint и **MTU AWG-эндпоинта как написан** (без него 1360); выше 1360 узел получает предупреждение: `MTU = 1420` из амнезиевского конфига может ломать передачу данных (`sendmsg: message too long`). Имя профиля (`description`, затем `hostName`, затем имя контейнера) едет источником `hint`, а **куда его поставить в цепочке метки, решает секция**, а не вызывающий: комментарий под `[Peer]` его перебивает, хост `Endpoint` — последнее звено.

Лимиты: ссылка до 512 КБ, распакованный профиль до 8 МБ (защита от zlib-бомб). Профиль без WG/AWG-контейнера даёт ошибку с перечислением контейнеров. Реализация: `core/config/subscription/node_parser_amnezia.go`; [формат профиля](../SPECS/075-F-C-AMNEZIA_VPN_IMPORT/SPEC.md); референс-декодер для отладки: `scripts/decode_amnezia_vpn.py`.

### Голый `.conf`-текст (`[Interface]/[Peer]`)

Содержимое `.conf`-файла WireGuard/AmneziaWG можно вставить в поле Add вкладки Sources **как есть** — классификатор сам выделяет `[Interface]`-блоки из вставленного текста до построчного разбора, и каждый блок ведёт секция `mappers.conf` реестра. Несколько блоков за одну вставку → несколько узлов, а несколько секций `[Peer]` внутри одного блока остаются в узле этого блока в порядке файла: секция без `PublicKey` или `Endpoint` пропускается одна (`wgconf_peer_dropped`), пир с битым ключом снимается один (`wg_peer_dropped`). Ссылки в том же тексте продолжают работать. Имя узла — комментарий сразу под `[Peer]`, если провайдер его написал (в `.conf` это единственное человекочитаемое имя), иначе имя файла, если конфиг добавлен файлом, иначе хост из `Endpoint`. AWG-поля и MTU читаются как у `vpn://` выше. Невалидный блок пропускается с предупреждением в лог, не срывая вставку. Реализация: `core/config/subscription/wgconf_text.go` + врезка в `classifyInputLines` (`ui/configurator/business/parser.go`).

### Профиль OpenVPN (`.ovpn`)

Профиль добавляется файлом, вставкой текста в поле Add или подпиской, которая его отдаёт. Один профиль — один узел `openvpn-client`: несколько `remote` становятся списком серверов, которые ядро перебирает само. Адресом узла лаунчер показывает первый; форма правит его в полях **Server** и **Port**, остальные лежат в **Backup servers**, по одному в строке: адрес, порт, протокол. Директивы читает секция `mappers.ovpn` файла [`openvpn-client.json`](../contract/registry/protocols/openvpn-client.json); поля узла — на странице [`openvpn-client`](../contract/docs/generated/protocols/openvpn-client.md). Имя узла — `setenv FRIENDLY_NAME`, иначе имя файла, иначе адрес сервера.

Сертификаты и ключи должны лежать внутри файла. Профиль, который ссылается на отдельные файлы, заводится формой «Add server» → OpenVPN, файлы выбираются в ней. Профиль без логина и пароля добавляется с предупреждением, их вписывают на вкладке Settings узла. Не принимаются: TAP, ключ под паролем, PKCS#12, XOR-обфускация (`scramble`), одноразовый код, профиль сервера. Скрипты из профиля не запускаются, прокси и DNS из него не берутся. DNS и сети, которые присылает сервер, работают с переключателем **Only its own networks**.

### Подписка, отдающая `.conf`, `.ovpn` или профиль `vpn://`

Выше описано то, что пользователь может **вставить** руками. Но подписка по
ссылке может и *отдавать* такое тело. Эти формы распознаются как отдельные виды тела:

- **wg-quick `.conf`** (`BodyKindWGConf`) — каждый блок `[Interface]` ведёт та
  же секция `mappers.conf`, что и вставленный `.conf`, поэтому AWG-поля, MTU
  как написан и все секции `[Peer]` остаются в узле, а сам блок становится его
  исходником. Несколько секций `[Interface]` в одном файле дают несколько
  узлов; блок без `[Peer] Endpoint` становится отбракованной записью на своей
  позиции, а не обнуляет подписку целиком.
- **Профиль OpenVPN** (`BodyKindOvpn`) — тело целиком даёт один узел; отвергнутый
  профиль становится отбракованной записью с кодом причины.
- **Amnezia `vpn://`** (`BodyKindVPNLink`) — распознаётся раньше base64-эвристики
  (`:` не входит в base64-алфавит). Импортируются **все** WG/AWG-контейнеры
  профиля, а не только дефолтный: профиль с несколькими локациями — штатный
  случай Amnezia. Порядок детерминирован (дефолтный контейнер первым), а метка
  узла дополняется именем контейнера — иначе `MakeTagUnique` превратил бы
  локации в «… #2»/«… #3», и отличить их было бы нечем. Несжатые профили (голый
  base64-JSON, который Amnezia тоже экспортирует) принимаются наравне с
  qCompress-формой.

Реализация: `core/config/subscription/body_classify.go`, `wgconf_text.go`
(`WGConfBodyToConvertedBlocks`), `node_parser_amnezia.go` (`ParseAmneziaVPNLinkAll`).
Фикстуры: `contract/corpus/body/`.


### Ссылки `lxbox://`

Поле Add принимает `lxbox://sub/…` (подписка) и `lxbox://node/…` (серверы): лаунчер показывает содержимое и добавляет его только после **Add**. `lxbox://rules/…` открывает предпросмотр правил. Формат — [BACKUP.md](../contract/docs/BACKUP.md), §12 (правила) и §13. Реализация: `core/lxboxlink`.

### Добавление из файла (Add from file)

Конфиги WG/AmneziaWG и профили OpenVPN часто раздают файлом — кнопка **«Add from file»** на вкладке Sources (рядом с Get free) открывает **нативное системное окно** выбора файла (`.conf` / `.ovpn` / `.vpn` / `.txt`) и прогоняет его содержимое через тот же путь, что и поле Add: `.conf` → WG/AWG-узел, `.ovpn` → узел OpenVPN, `.vpn` → профиль Amnezia, текст со ссылками → узлы. Лимит файла — 1 МБ. Нативный диалог: `osascript` (macOS), PowerShell `OpenFileDialog` (Windows), `zenity`/`kdialog` (Linux); если на Linux ни того, ни другого нет — fallback на встроенный Fyne-диалог. Реализация: `platform.PickOpenFile` + `business.ReadSourceFileText` в `ui/configurator/tabs/source_tab.go`.
