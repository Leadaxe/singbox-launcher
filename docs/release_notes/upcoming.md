# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- WARP MASQUE: a new node gets MTU 1300 instead of 1280 — at 1280 QUIC over IPv6 through WARP did not come up. Nodes you already have keep their MTU.
- An XHTTP node whose session id settings the core rejects (for example `Base62` with length 4) is now dropped from the subscription with a warning instead of stopping the whole config from starting.

### Technical / Internal
-

## RU
### Основное
- WARP MASQUE: mtu 1300 по умолчанию для новых узлов вместо 1280 — при 1280 QUIC по IPv6 через WARP не поднимался. У уже добавленных узлов mtu не меняется.
- XHTTP-узел с настройками идентификатора сессии, которые ядро отвергает (например, `Base62` с длиной 4), теперь отбрасывается из подписки с предупреждением, а не роняет запуск всего конфига.

### Техническое / Внутреннее
-
