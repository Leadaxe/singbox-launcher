# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **AI chat uses the VPN without TUN too.** In proxy mode (**Enable TUN** off, **Enable proxy-in** on) the chat, your own model, its list of models and **Check connection** go through the VPN, like other programs; they used to go past it.
- **The AI chat no longer stops answering after a link like `https://site#text` in a message.** Every message after it used to end with "The assistant did not answer" until a new conversation.
- **A WireGuard or AmneziaWG `.conf` with several `Address` lines is read in full.** IPv4 and IPv6 on separate lines, and repeated `AllowedIPs` and `DNS`, add up; only the last line used to count, and without IPv4 sites did not open. Add the file again or update the subscription: a server added earlier keeps what was read then.
- **Your own model through the L×Box server.** If Google refuses by country, the AI chat asks whether to send requests through the L×Box server; the same setting is on the **Own model** page, off by default. With it on, the server asks the service, and your key passes through it. It is there for OpenAI, OpenRouter and DeepSeek too, when their address is entered.
- **Own model: Connect checks the models first.** Those that do not fit are named with the reason, and the button becomes **Connect anyway**; it takes one request per model. A refusal in the chat names the model, a refusal by country also the path of the request.
- **Own model: the path of a request is the one it went by.** **Check connection** and the messages of the chat name the server when the core knows it, say when a routing rule leads past the VPN, and no longer say **via VPN** about a request that went past it.
- **The AI chat asks about a new link in your message.** Send it with the message or cut it out: a link that was cut out is not seen by the assistant, but can still be added to the launcher. There is no question with **Always trust** or **Bypass permissions** on (it is on from the start with a promo code): the link is sent whole. Keys and subscriptions the launcher already has are hidden as before.
- **Links to public sites are seen by the assistant whole:** GitHub, Wikipedia, Telegram, YouTube and others, also as a subscription address. Only a password and a key in them are hidden.
- **AI chat goes on reading after the launcher was closed.** When you open the chat again, interrupted reads continue by themselves if they are allowed without a question, and a line says so. Changes are never repeated.
- **AI chat: the deletion card says how many servers go away.** The launcher writes it itself for a folder and a subscription: "Folder “Work” and 12 servers in it".
- **Core `sing-box-lx 1.14.11-lx.61`** (was 1.14.10-lx.60). OpenVPN and OpenConnect servers no longer refuse requests right after the VPN is switched on: a connection waits for the tunnel, up to 15 seconds, and an auto group checks such a server again after 5, 15 and 30 seconds, not after 5 minutes. A WARP server over MASQUE says when its registration is deleted or the key is not its own. Hysteria2 through a narrow tunnel works again. Rules by domain now see the outer name of sites with ECH, for example `cloudflare-ech.com`: if such a site started to go the wrong way, add a rule by its IP addresses.
- **An HTTPS proxy pasted as `https://host:port` can be added in one click.** Such a link is still tried as a subscription first. If it has never loaded, its row offers "Add as HTTPS proxy". The dialog warns about a certificate that did not pass verification and leaves verification on unless you turn it off.
- **Subscriptions and lists with plain `http://` and `https://` proxies load.** A line is a proxy when it has a port or a username and neither a path nor parameters other than a single `sni`. Several such lines pasted into the add field at once become servers right away.
- **An HTTPS proxy is labeled HTTPS.** Its row and its window used to say HTTP. The Protocol filter still has one HTTP chip for both.
- **A server the core rejects no longer blocks the start.** The launcher turned the server off but built the config with it again, so the first start ended with an error, and with several such servers each start turned off only one. Now it turns them all off at once and starts with the rest.
- **Service window of a machine: the command under "Roll back if the new core misbehaves" works.** It copied the old core over the running one and stopped with "Text file busy"; now it stops the service first.

### Technical / Internal
- Contract 1.1.266: `append_keys` of the WireGuard `.conf` dialect. CI runs one request of the AI chat through a real core without TUN.

## RU
### Основное
- **AI-чат идёт через VPN и без TUN.** В режиме прокси (**Enable TUN** выключен, **Enable proxy-in** включён) чат, своя модель, список её моделей и **Проверить связь** идут через VPN, как другие программы; раньше они шли мимо него.
- **AI-чат больше не замолкает после ссылки вида `https://сайт#текст` в сообщении.** Раньше на каждое следующее сообщение приходило «AI-помощь не ответила», пока не начнёшь новый разговор.
- **`.conf` WireGuard и AmneziaWG с несколькими строками `Address` читается целиком.** IPv4 и IPv6 отдельными строками, а также повторы `AllowedIPs` и `DNS` складываются; раньше действовала только последняя строка, и без IPv4 сайты не открывались. Добавьте файл заново или обновите подписку: сервер, добавленный раньше, остаётся таким, каким был прочитан тогда.
- **Своя модель через сервер L×Box.** Если Google отказал из-за страны, AI-чат спросит, отправлять ли запросы через сервер L×Box; такая же галка есть на странице **Своя модель**, по умолчанию она выключена. С ней сервис спрашивает сервер, и ваш ключ проходит через него. Есть она и у OpenAI, OpenRouter и DeepSeek, если вписан их адрес.
- **Своя модель: «Подключить» сначала проверяет модели.** Неподошедшие названы с причиной, а кнопка становится **Всё равно подключить**; на это уходит по запросу на модель. Отказ в чате называет модель, а отказ по стране — и путь запроса.
- **Своя модель: путь запроса — тот, которым он шёл.** **Проверить связь** и сообщения чата называют сервер, если его знает ядро, говорят, когда правило маршрутизации ведёт мимо VPN, и больше не пишут **через VPN** о запросе, который прошёл мимо.
- **AI-чат спрашивает о новой ссылке в вашем сообщении.** Её можно отправить с сообщением или вырезать: вырезанную AI-помощь не увидит, но добавить в лаунчер сможет. С «Всегда доверять» или «Не спрашивать разрешений» (по промокоду включено с начала) вопроса нет, ссылка уходит целиком. Ключи и подписки, которые уже есть в лаунчере, скрыты, как раньше.
- **Ссылки на открытые сайты AI-помощь видит целиком:** GitHub, Википедия, Telegram, YouTube и другие, в том числе как адрес подписки. Скрываются только пароль и ключ в них.
- **AI-чат продолжает чтение, прерванное закрытием лаунчера.** Когда вы снова откроете чат, оно пойдёт дальше само, если разрешено без вопроса, и об этом скажет строка. Изменения сами не повторяются никогда.
- **AI-чат: карточка удаления говорит, сколько серверов пропадёт.** Лаунчер сам пишет это для папки и подписки: «Папка «Работа» и 12 серверов в ней».
- **Ядро `sing-box-lx 1.14.11-lx.61`** (было 1.14.10-lx.60). Серверы OpenVPN и OpenConnect больше не отказывают сразу после включения VPN: соединение ждёт туннель, до 15 секунд, а автогруппа перепроверяет такой сервер через 5, 15 и 30 секунд, а не через 5 минут. Сервер WARP через MASQUE говорит, если его регистрация удалена или ключ не от неё. Hysteria2 через узкий туннель снова работает. Правила по домену теперь видят внешнее имя сайтов с ECH, например `cloudflare-ech.com`: если такой сайт пошёл не туда, добавьте правило по его IP-адресам.
- **HTTPS-прокси, вставленный как `https://адрес:порт`, добавляется одним нажатием.** Сначала такая ссылка по-прежнему проверяется как подписка. Если она ни разу не загрузилась, в её строке появляется «Добавить как HTTPS-прокси». Окно предупреждает о сертификате, не прошедшем проверку, и не отключает проверку без вас.
- **Загружаются подписки и списки с обычными прокси `http://` и `https://`.** Строка считается прокси, если в ней есть порт или логин и нет ни пути, ни параметров, кроме единственного `sni`. Несколько таких строк, вставленных разом в поле добавления, сразу становятся серверами.
- **HTTPS-прокси подписан как HTTPS.** Раньше в его строке и окне стояло HTTP. В фильтре «Протокол» для обоих по-прежнему одна кнопка HTTP.
- **Сервер, который не принимает ядро, больше не мешает запуску.** Лаунчер выключал такой сервер, но снова собирал конфиг вместе с ним: первый запуск кончался ошибкой, а если таких серверов несколько, каждый запуск выключал только один. Теперь он выключает сразу все и запускается с остальными.
- **Окно Service у машины: команда отката на прежнее ядро работает.** Она копировала старое ядро поверх работающего и кончалась ошибкой «Text file busy»; теперь сначала останавливает службу.

### Техническое / Внутреннее
- Контракт 1.1.266: `append_keys` диалекта `.conf` WireGuard. CI прогоняет запрос AI-чата через настоящее ядро без TUN.
