# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **Linux: the VPN starts on Debian again.** TUN works on it and on other systems where `getcap` is not in the `PATH` of a usual user. Before, the launcher asked for `setcap` again and again and did not connect ([#184](https://github.com/Leadaxe/singbox-launcher/issues/184)).
- **Subscriptions and pasted configs in the new Xray form are read.** The address, the port and the keys stand right in `settings`, without `vnext` and `servers`; current Xray knows only this form. Before, such a subscription gave 0 servers with `empty server address`.
- **VLESS servers with Vision that the provider also marked `headerType=http` are added.** They have `flow=xtls-rprx-vision` over TLS or REALITY. Before, the launcher left them out, though they work: Vision does not use this mark.
- **Servers disguised as plain HTTP work** (`headerType=http` in Xray) when they have no TLS: VLESS, Trojan and VMess links and Xray configs; a link you copy keeps the disguise. Over TLS or REALITY without Vision such a server is left out with the reason: the core cannot disguise it there. A connection type that is not given is read as TCP, like in Xray.
- **Hysteria and Hysteria 2 links with the fingerprint of the certificate are read right** (`pinSHA256` in hex). Before, such a server never connected. Core 1.15 checks the fingerprint, and also that of VLESS, VMess and Trojan (`pcs` in a link, `pinnedPeerCertSha256` in an Xray config): a server with a self-signed certificate connects. Core 1.14 cannot check it: there such a server connects only with a certificate of a public authority, and the launcher says so at the server. Refresh the subscription or paste the link again.
- VMess links with `type: http` over WebSocket or gRPC keep their connection type. Before, they got the wrong one and did not connect.
- **A new ready-made rule: China internet segment.** Chinese sites, the Chinese servers of Microsoft, Apple and games, and Chinese IP ranges go directly, and a Chinese DNS server resolves these sites: AliDNS or DNSPod. Off until you turn it on in the rules. The same rule is in L×Box, a backup carries it over. Suggested by Cultsonfire.
- **Deploy to a machine shows what is going on:** a wheel and the step in the row of the machine, from building the config to applying it. The same is seen when a subscription update starts it. **Deploy**, **Stop** and restart wait for the end.
- **A WireGuard server that waits for the peer to connect works without an address.** Set **Listen port**, and the form no longer asks for **Server** and **Port**; a `.conf` with `ListenPort` and a `[Peer]` without `Endpoint` is accepted too. Suggested by Денис.
- **A line you opened in “Address check” no longer closes by itself.** What you opened or closed stays so while the check goes on and after it. Before, it closed in a second.
- **A new Direction blocks its traffic until you choose a server,** if it has both `direct-out` and `block-out`: it starts with `block-out`, and its traffic is blocked until you choose a server. Before, it went directly. A default server and auto-select still come first. Directions you already have and those of the template do not change.
- **A backup of L×Box keeps the ready-made rule for Russian sites.** It has another name there, and the launcher now reads it as its own `Russian domains & IPs`. Your rules, DNS groups and `DNS Final` that use its DNS servers and lists keep working too. Before, the rule came switched off, and the others lost their server or list.
- **The AI chat hides one more key:** a key of a WireGuard `.conf` written as `preshared_key`, with an underscore or a dash. Before, it went to the server of the chat if the assistant was allowed to see your config.
- **A server left out of a subscription says what it lacks in plain words:** `Server address is missing` instead of `Required field server is missing`. For Xray configs the reason is shown in the language of the window and once, not twice; a server with an unsupported transport is no longer said to be moved to another one.
- A subscription that answered with servers the launcher could not read no longer says `empty body` in the error window.
- **Happ in the list of ready-made User-Agent values is now 4.13.0:** `Happ/4.13.0` instead of `Happ/3.3.6`, in the settings of a subscription. A value already saved for a subscription does not change.

### Core
- **Core `sing-box-lx 1.14.12-lx.64`** (was 1.14.11-lx.62), on sing-box 1.14.12.
- **VMess over TLS connects to new Xray servers again**, v26.7.11 and later. The data is now encrypted twice, as in Xray, so on devices whose processor does not speed up AES (Raspberry Pi 4, some routers) it may be slower. If the server is sing-box or an older Xray, `"security": "zero"` in the server brings the former speed back.
- **XHTTP works with servers that answered `400` to every request**, and its requests look the same as those of Xray.
- XHTTP: when a site refuses a file in the middle of an upload, the program gets its answer and not a broken connection.
- **WARP through WARP opens sites**, and so does any chain of two WireGuard or AmneziaWG servers whose upper server is set by name. Before, the upper server usually did not connect at all.
- **Windows: TUN no longer corrupts data at high speed** and no longer hangs or crashes at the start. A connection left without an answer stays in TUN.
- **Hysteria 2 without a set speed, TUIC and TrustTunnel with `bbr` send faster.**
- Domain rules match a name with a dot at the end (`example.com.`). Rules by the program (`client`) tell QUIC of Chromium, Safari and Go programs apart better.
- A DNS rule by the address of a device with a rule set of addresses alone no longer prevents the start.
- A ping of an auto-select group by hand moves its next planned check by a full interval.

##### Core 1.15, if you want to try it
- **The preview in the list of versions is now `1.15.0-lx.1-rc.17`** (was rc.15). 1.14 stays the recommended one, nothing changes until you choose. The fixes of VMess and XHTTP above are in it too.
- **WARP through WARP no longer loses HTTPS**, and so does any chain of two WireGuard or AmneziaWG servers whose upper server is set by name. The connection starts over IPv4 and moves to IPv6 only without an answer.
- **A ping right after the start waits for the tunnel** of WARP, WireGuard, Tailscale, OpenVPN and OpenConnect. Before, it answered with an error, though a second later the server worked.
- **Uploads through these tunnels are faster**, most of all on lines with packet loss; downloads through MASQUE over HTTP/3 are faster on routers.
- **Windows: the core needs `wintun.dll` next to it.** The launcher puts it there itself. If you replace the core by hand, copy this file from the archive too. Launcher 2.5.4 and older does not start TUN on this version without the service.
- Two Tailscale servers with one state folder are a config error now.

### Technical / Internal
- Contract 1.1.294: `listen_port` in the WireGuard form, `required_unless` of a mapper entry and of the form.
- Contract 1.1.293: `gate_drops_with`: `tls.insecure` goes with the fingerprint a core does not know.
- Contract 1.1.292: `tls.certificate_sha256` from `pinnedPeerCertSha256`, `pcs` and `pinSHA256`; warning `cert_pin_core_unsupported`.
- Contract 1.1.291: texts of `xray_cert_chain_pin_unsupported`; `streamSettings.network` of hysteria is known.
- Contract 1.1.290: `read_as` of presets `ru-direct` and `russian`; references `<id>:<tag>` are translated on import.
- Contract 1.1.289: `headerType=http` without TLS is the `http` transport with a method; `emit_if` of a registry entry.
- Contract 1.1.288: a source that is not there equals an empty string for `in`.
- Contract 1.1.287: `ui.default_regions` of a preset, read by L×Box alone.
- Contract 1.1.286: `headerType=http` of a VLESS server with Vision is ignored.
- Contract 1.1.285: preset `cn-direct` in both apps.
- Contract 1.1.284: titles of `field_missing` by field.
- Contract 1.1.283: the flat form of Xray outbounds; `experiments` of VMess reaches `authenticated_length`.
- Contract 1.1.282: `prefer_block` of a Direction.

## RU
### Основное
- **Linux: VPN снова запускается на Debian.** TUN работает и там, и в других системах, где у обычного пользователя нет `getcap` в `PATH`. Раньше лаунчер снова и снова просил `setcap` и не подключался ([#184](https://github.com/Leadaxe/singbox-launcher/issues/184)).
- **Читаются подписки и вставленные конфиги в новой записи Xray.** Адрес, порт и ключи стоят прямо в `settings`, без `vnext` и `servers`; нынешний Xray знает только её. Раньше такая подписка давала 0 серверов с ошибкой `empty server address`.
- **Добавляются серверы VLESS с Vision, у которых провайдер указал ещё и `headerType=http`.** У них `flow=xtls-rprx-vision` поверх TLS или REALITY. Раньше лаунчер их отбрасывал, хотя они работают: Vision эту пометку не использует.
- **Работают серверы с маскировкой под обычный HTTP** (`headerType=http` в Xray), если у них нет TLS: ссылки VLESS, Trojan и VMess и конфиги Xray; скопированная ссылка маскировку сохраняет. Поверх TLS или REALITY без Vision такой сервер отбрасывается с причиной: там ядро маскировать не умеет. Если тип соединения не указан, это TCP, как в самом Xray.
- **Ссылки Hysteria и Hysteria 2 с отпечатком сертификата читаются верно** (`pinSHA256` в hex). Раньше такой сервер не подключался никогда. Ядро 1.15 отпечаток проверяет, и так же у VLESS, VMess и Trojan (`pcs` в ссылке, `pinnedPeerCertSha256` в конфиге Xray): сервер с самоподписанным сертификатом подключается. Ядро 1.14 проверять его не умеет: там такой сервер подключится только с сертификатом публичного центра, и лаунчер пишет об этом у сервера. Обновите подписку или вставьте ссылку заново.
- Ссылки VMess с `type: http` поверх WebSocket или gRPC сохраняют свой тип соединения. Раньше они получали не тот и не подключались.
- **Новое готовое правило China internet segment.** Китайские сайты, китайские серверы Microsoft, Apple и игр и китайские диапазоны IP идут напрямую, а имена этих сайтов определяет китайский DNS-сервер: AliDNS или DNSPod. Выключено, пока вы не включите его в правилах. Такое же есть в L×Box, резервная копия его переносит. Предложил Cultsonfire.
- **При отправке конфига на машину видно, что происходит:** в строке машины крутится колесо и назван шаг, от сборки конфига до применения. То же видно, если отправку начало обновление подписки. **«Отправить»**, **«Стоп»** и перезапуск ждут конца.
- **Сервер WireGuard, к которому пир подключается сам, работает без адреса.** Задайте **«Порт для входящих»**, и форма больше не требует «Сервер» и «Порт»; `.conf` с `ListenPort` и `[Peer]` без `Endpoint` тоже принимается. Подсказал Денис.
- **Строка, раскрытая в «Проверке адреса», больше не сворачивается сама.** Что вы раскрыли или свернули, таким и остаётся, пока идёт проверка и после неё. Раньше строка сворачивалась через секунду.
- **Новое Направление блокирует свой трафик, пока вы не выберете сервер,** если в нём есть и `direct-out`, и `block-out`: оно начинает с `block-out`. Раньше он шёл напрямую. Сервер по умолчанию и автовыбор по-прежнему важнее. Уже созданные Направления и Направления шаблона не меняются.
- **Копия из L×Box сохраняет готовое правило для российских сайтов.** Там оно называется иначе, и лаунчер теперь читает его как своё `Russian domains & IPs`. Ваши правила, DNS-группы и `DNS Final`, которые берут из него DNS-серверы и списки, тоже продолжают работать. Раньше само правило приезжало выключенным, а остальные теряли сервер или список.
- **AI-чат скрывает ещё один ключ:** ключ из `.conf` WireGuard, записанный как `preshared_key`, с подчёркиванием или дефисом. Раньше он уходил на сервер чата, если помощнику разрешено видеть ваш конфиг.
- **У сервера, который не вошёл из подписки, причина названа понятнее:** «Не указан адрес сервера» вместо «Нет обязательного поля server». Для конфигов Xray причина написана на языке окна и один раз, а не два; о сервере с неподдержанным транспортом больше не говорится, что он переведён на другой.
- Если подписка прислала серверы, которые лаунчер не смог прочесть, окно ошибки больше не говорит `empty body`.
- **Happ в списке готовых User-Agent теперь версии 4.13.0:** `Happ/4.13.0` вместо `Happ/3.3.6`, в настройках подписки. Значение, уже сохранённое у подписки, не меняется.

### Ядро
- **Ядро `sing-box-lx 1.14.12-lx.64`** (было 1.14.11-lx.62), на sing-box 1.14.12.
- **VMess с TLS снова подключается к новым серверам Xray**, v26.7.11 и новее. Данные теперь шифруются дважды, как в самом Xray, поэтому на устройствах, чей процессор не ускоряет AES (Raspberry Pi 4, часть роутеров), может стать медленнее. Если сервер — sing-box или Xray старше, прежнюю скорость возвращает `"security": "zero"` в настройках сервера.
- **XHTTP работает с серверами, которые отвечали `400` на каждый запрос**, и его запросы выглядят так же, как у Xray.
- XHTTP: если сайт отказывается от файла посреди отправки, программа получает его ответ, а не обрыв соединения.
- **WARP через WARP открывает сайты**, как и любая цепочка из двух серверов WireGuard или AmneziaWG, где верхний задан именем. Раньше верхний сервер обычно не подключался вовсе.
- **Windows: TUN больше не портит данные на большой скорости**, не зависает и не падает при запуске. Соединение, оставшееся без ответа, не уходит мимо TUN.
- **Hysteria 2 без заданной скорости, TUIC и TrustTunnel с `bbr` отправляют быстрее.**
- Правила по домену срабатывают на имя с точкой на конце (`example.com.`). Правила по программе (`client`) точнее различают QUIC Chromium, Safari и программ на Go.
- DNS-правило по адресу устройства с набором из одних адресов больше не мешает запуску.
- Ручной пинг группы автовыбора отодвигает её следующую плановую проверку на полный интервал.

##### Ядро 1.15, если хотите попробовать
- **На выбор в списке версий теперь `1.15.0-lx.1-rc.17`** (была rc.15). Рекомендуемой остаётся 1.14, пока вы не выберете сами, ничего не меняется. Исправления VMess и XHTTP из списка выше есть и в ней.
- **WARP через WARP больше не теряет HTTPS**, как и любая цепочка из двух серверов WireGuard или AmneziaWG, где верхний задан именем. Соединение начинается по IPv4 и уходит на IPv6, только если ответа нет.
- **Пинг сразу после запуска ждёт, пока поднимется туннель** WARP, WireGuard, Tailscale, OpenVPN или OpenConnect. Раньше он отвечал ошибкой, хотя через секунду сервер работал.
- **Отдача через эти туннели быстрее**, больше всего на линиях с потерями; скачивание через MASQUE по HTTP/3 быстрее на роутерах.
- **Windows: ядру нужен файл `wintun.dll` рядом.** Лаунчер кладёт его сам. Если меняете ядро руками, скопируйте из архива и этот файл. Лаунчер 2.5.4 и старше без службы не запускает TUN на этой версии.
- Два сервера Tailscale с одной папкой состояния — теперь ошибка конфига.

### Техническое / Внутреннее
- Контракт 1.1.294: `listen_port` в форме WireGuard, `required_unless` у записи маппера и у формы.
- Контракт 1.1.293: `gate_drops_with`: `tls.insecure` снимается вместе с отпечатком, которого ядро не знает.
- Контракт 1.1.292: `tls.certificate_sha256` из `pinnedPeerCertSha256`, `pcs` и `pinSHA256`; предупреждение `cert_pin_core_unsupported`.
- Контракт 1.1.291: тексты `xray_cert_chain_pin_unsupported`; `streamSettings.network` у hysteria известен.
- Контракт 1.1.290: `read_as` у пресетов `ru-direct` и `russian`; ссылки `<id>:<тег>` переводятся при загрузке копии.
- Контракт 1.1.289: `headerType=http` без TLS — транспорт `http` с методом; `emit_if` у записи реестра.
- Контракт 1.1.288: отсутствующий источник для `in` равен пустой строке.
- Контракт 1.1.287: `ui.default_regions` у пресета, читает только L×Box.
- Контракт 1.1.286: `headerType=http` у VLESS с Vision не учитывается.
- Контракт 1.1.285: пресет `cn-direct` в обоих приложениях.
- Контракт 1.1.284: заголовки `field_missing` по полям.
- Контракт 1.1.283: плоская запись outbound'ов Xray; `experiments` у VMess доходит до `authenticated_length`.
- Контракт 1.1.282: `prefer_block` у Направления.
