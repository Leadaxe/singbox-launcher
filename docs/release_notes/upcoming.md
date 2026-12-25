# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **AI chat: links to public sites — GitHub, Wikipedia, Telegram, YouTube and others — are sent whole,** also as a subscription address. In your messages and subscription addresses only a password, a key in the parameters and a link to another site in them are hidden; in Telegram links the parameters are all visible.
- **Core `sing-box-lx 1.14.11-lx.61`** (was 1.14.10-lx.60). OpenVPN and OpenConnect servers no longer refuse requests right after the VPN is switched on: a connection waits for the tunnel, up to 15 seconds, and an auto group checks such a server again after 5, 15 and 30 seconds, not after 5 minutes. A WARP server over MASQUE says when its registration is deleted or the key is not its own. Hysteria2 through a narrow tunnel works again. Rules by domain now see the outer name of sites with ECH, for example `cloudflare-ech.com`: if such a site started to go the wrong way, add a rule by its IP addresses.

### Technical / Internal
-

## RU
### Основное
- **AI-чат: ссылки на открытые сайты — GitHub, Википедия, Telegram, YouTube и другие — уходят целиком,** в том числе адрес подписки. В ваших сообщениях и адресах подписок скрываются только пароль, ключ в параметрах и вложенная ссылка на другой сайт; в ссылках Telegram параметры видны все.
- **Ядро `sing-box-lx 1.14.11-lx.61`** (было 1.14.10-lx.60). Серверы OpenVPN и OpenConnect больше не отказывают сразу после включения VPN: соединение ждёт туннель, до 15 секунд, а автогруппа перепроверяет такой сервер через 5, 15 и 30 секунд, а не через 5 минут. Сервер WARP через MASQUE говорит, если его регистрация удалена или ключ не от неё. Hysteria2 через узкий туннель снова работает. Правила по домену теперь видят внешнее имя сайтов с ECH, например `cloudflare-ech.com`: если такой сайт пошёл не туда, добавьте правило по его IP-адресам.

### Техническое / Внутреннее
-
