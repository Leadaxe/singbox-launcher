# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **AI chat uses the VPN without TUN too.** In proxy mode (**Enable TUN** off, **Enable proxy-in** on) the chat, your own model, its list of models and **Check connection** go through the VPN, like other programs; they used to go past it.
- **The AI chat no longer stops answering after a link like `https://site#text` in a message.** Every message after it used to end with "The assistant did not answer" until a new conversation.
- **A WireGuard or AmneziaWG `.conf` with several `Address` lines is read in full.** IPv4 and IPv6 on separate lines, and repeated `AllowedIPs` and `DNS`, add up; only the last line used to count, and without IPv4 sites did not open. Add the file again or update the subscription: a server added earlier keeps what was read then.
- **AI chat: links to public sites — GitHub, Wikipedia, Telegram, YouTube and others — are sent whole,** also as a subscription address. In your messages and subscription addresses only a password, a key in the parameters and a link to another site in them are hidden; in Telegram links the parameters are all visible.
- **AI chat goes on reading after the launcher was closed.** When you open the chat again, interrupted reads continue by themselves if they are allowed without a question, and a line says so. Changes are never repeated.
- **AI chat: the deletion card says how many servers go away.** The launcher writes it itself for a folder and a subscription: "Folder “Work” and 12 servers in it".
- **Core `sing-box-lx 1.14.11-lx.61`** (was 1.14.10-lx.60). OpenVPN and OpenConnect servers no longer refuse requests right after the VPN is switched on: a connection waits for the tunnel, up to 15 seconds, and an auto group checks such a server again after 5, 15 and 30 seconds, not after 5 minutes. A WARP server over MASQUE says when its registration is deleted or the key is not its own. Hysteria2 through a narrow tunnel works again. Rules by domain now see the outer name of sites with ECH, for example `cloudflare-ech.com`: if such a site started to go the wrong way, add a rule by its IP addresses.

### Technical / Internal
- Contract 1.1.266: `append_keys` of the WireGuard `.conf` dialect. CI runs one request of the AI chat through a real core without TUN.

## RU
### Основное
- **AI-чат идёт через VPN и без TUN.** В режиме прокси (**Enable TUN** выключен, **Enable proxy-in** включён) чат, своя модель, список её моделей и **Проверить связь** идут через VPN, как другие программы; раньше они шли мимо него.
- **AI-чат больше не замолкает после ссылки вида `https://сайт#текст` в сообщении.** Раньше на каждое следующее сообщение приходило «AI-помощь не ответила», пока не начнёшь новый разговор.
- **`.conf` WireGuard и AmneziaWG с несколькими строками `Address` читается целиком.** IPv4 и IPv6 отдельными строками, а также повторы `AllowedIPs` и `DNS` складываются; раньше действовала только последняя строка, и без IPv4 сайты не открывались. Добавьте файл заново или обновите подписку: сервер, добавленный раньше, остаётся таким, каким был прочитан тогда.
- **AI-чат: ссылки на открытые сайты — GitHub, Википедия, Telegram, YouTube и другие — уходят целиком,** в том числе адрес подписки. В ваших сообщениях и адресах подписок скрываются только пароль, ключ в параметрах и вложенная ссылка на другой сайт; в ссылках Telegram параметры видны все.
- **AI-чат продолжает чтение, прерванное закрытием лаунчера.** Когда вы снова откроете чат, оно пойдёт дальше само, если разрешено без вопроса, и об этом скажет строка. Изменения сами не повторяются никогда.
- **AI-чат: карточка удаления говорит, сколько серверов пропадёт.** Лаунчер сам пишет это для папки и подписки: «Папка «Работа» и 12 серверов в ней».
- **Ядро `sing-box-lx 1.14.11-lx.61`** (было 1.14.10-lx.60). Серверы OpenVPN и OpenConnect больше не отказывают сразу после включения VPN: соединение ждёт туннель, до 15 секунд, а автогруппа перепроверяет такой сервер через 5, 15 и 30 секунд, а не через 5 минут. Сервер WARP через MASQUE говорит, если его регистрация удалена или ключ не от неё. Hysteria2 через узкий туннель снова работает. Правила по домену теперь видят внешнее имя сайтов с ECH, например `cloudflare-ech.com`: если такой сайт пошёл не туда, добавьте правило по его IP-адресам.

### Техническое / Внутреннее
- Контракт 1.1.266: `append_keys` диалекта `.conf` WireGuard. CI прогоняет запрос AI-чата через настоящее ядро без TUN.
