# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **AI chat uses the VPN without TUN too.** In proxy mode (**Enable TUN** off, **Enable proxy-in** on) the chat, your own model, its list of models and **Check connection** go through the VPN, like other programs; they used to go past it.
- **A WireGuard or AmneziaWG `.conf` with several `Address` lines is read in full.** IPv4 and IPv6 on separate lines, and repeated `AllowedIPs` and `DNS`, add up; only the last line used to count, and without IPv4 sites did not open. Add the file again or update the subscription: a server added earlier keeps what was read then.

### Technical / Internal
-

## RU
### Основное
- **AI-чат идёт через VPN и без TUN.** В режиме прокси (**Enable TUN** выключен, **Enable proxy-in** включён) чат, своя модель, список её моделей и **Проверить связь** идут через VPN, как другие программы; раньше они шли мимо него.
- **`.conf` WireGuard и AmneziaWG с несколькими строками `Address` читается целиком.** IPv4 и IPv6 отдельными строками, а также повторы `AllowedIPs` и `DNS` складываются; раньше действовала только последняя строка, и без IPv4 сайты не открывались.

### Техническое / Внутреннее
-
