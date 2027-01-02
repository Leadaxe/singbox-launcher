# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **WARP over MASQUE: the HTTP version is next to the server and the port.** Auto, only HTTP/3 or only HTTP/2, for a ready server too; before, it was under **Advanced**, and a server in the form of core 1.15 did not have it. HTTP/2 does not work together with a handshake detour, and the window says so. The API field is `vhttp`. Servers you have do not change.
- **WARP over MASQUE: the address list says which HTTP version works where.** `162.159.198.2` and `162.159.199.2` have both, the `.1` addresses only HTTP/3, and the other addresses of the two blocks only HTTP/2: pick a block, and a random address of it is set. Addresses without the chosen version are not in the list; if the server already has one, the window says so and offers another. Ports 443, the most reliable, and 8443, reliable, come first and are marked so. In the API a block is accepted as `server` and `endpoint`.
- **WARP: the lists of addresses follow the [published check of Cloudflare addresses](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/warp-servers-2027-01.md).** WireGuard: thirteen blocks to take a random address from, two of them IPv6; `162.159.193.1` is last and marked unreliable. MASQUE: two IPv6 addresses, and a mark on the ports that do not open over HTTP/3 on every network; the random choice takes 443 or 8443 there. The Chicago gateway is no longer marked slower: that depends on where you are. Any other address and port can still be typed in, and the servers you have do not change. In the API a WireGuard block is accepted as `server` and `endpoint` too.
- **The window of a server: type a value or pick it from the list.** A WARP server has such fields for the address, the port and, over MASQUE, the name of a website (SNI); a wrong value is not saved, and the reason is shown under the field. In **AmneziaWG obfuscation** of any WireGuard server there is now the protocol of the masquerade, or none, and a list of domains. Before, editing the obfuscation always set `quic`, also where the server came with another protocol.
- **XHTTP servers with a session id of varying length, like `4-8`, are added.** Before, the launcher left them out, though they work in Xray: the core asks for longer ids. It now uses the longer part of the range, `6-8`; the server does not check the length.

### Technical / Internal
- Contract 1.1.305: `id_space.raised_code`, code `xhttp_session_length_raised`.

## RU
### Основное
- **WARP по MASQUE: версия HTTP рядом с сервером и портом.** Авто, только HTTP/3 или только HTTP/2, и у готового сервера тоже; раньше она была в **Дополнительно**, а у сервера в форме ядра 1.15 её не было. HTTP/2 не работает вместе с Handshake detour, окно об этом говорит. В API поле `vhttp`. Серверы, которые у вас есть, не меняются.
- **WARP по MASQUE: в списке адресов видно, где какая версия HTTP работает.** У `162.159.198.2` и `162.159.199.2` есть обе, у адресов `.1` только HTTP/3, у остальных адресов двух блоков только HTTP/2: выберите блок, и подставится случайный адрес из него. Адресов без выбранной версии в списке нет; если такой уже стоит у сервера, окно скажет об этом и предложит другой. Первыми стоят порты 443 (самый надёжный) и 8443 (надёжный), с такими же пометками. API принимает блок в `server` и `endpoint`.
- **WARP: списки адресов по [опубликованной проверке адресов Cloudflare](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/warp-servers-2027-01.ru.md).** WireGuard: тринадцать блоков, из которых берётся случайный адрес, два из них IPv6; `162.159.193.1` стоит последним с пометкой «ненадёжный». MASQUE: два адреса IPv6 и пометка у портов, которые по HTTP/3 открываются не в каждой сети; случайный выбор берёт там 443 или 8443. У шлюза Chicago больше нет пометки «медленнее»: это зависит от того, где вы находитесь. Любой другой адрес и порт по-прежнему можно вписать, а серверы, которые у вас есть, не меняются. API принимает блок WireGuard в `server` и `endpoint`.
- **Окно сервера: значение можно вписать или выбрать из списка.** У сервера WARP так устроены адрес, порт, а у MASQUE и имя сайта (SNI); неверное значение не сохраняется, причина видна под полем. В **Обфускации AmneziaWG** у любого сервера WireGuard теперь выбирается протокол маскировки или её отсутствие, а домен берётся из списка. Раньше правка обфускации всегда ставила `quic`, даже если сервер пришёл с другим протоколом.
- **Серверы XHTTP с идентификатором сессии переменной длины, например `4-8`, добавляются.** Раньше лаунчер их отбрасывал, хотя в Xray они работают: ядру нужен идентификатор подлиннее. Теперь берётся длинная часть диапазона, `6-8`; сервер длину не проверяет.

### Техническое / Внутреннее
- Контракт 1.1.305: `id_space.raised_code`, код `xhttp_session_length_raised`.
