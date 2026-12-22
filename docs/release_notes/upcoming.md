# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- WARP MASQUE: a new node gets MTU 1300 instead of 1280 — at 1280 QUIC over IPv6 through WARP did not come up. Nodes you already have keep their MTU.
- An XHTTP node whose session id settings the core rejects (for example `Base62` with length 4) is now dropped from the subscription with a warning instead of stopping the whole config from starting.
- Subscription window: Cancel now discards edits of User-Agent and HWID; they used to stay and got written by the next Save.
- The node list no longer shows nodes of the previous group when you switch groups quickly on a slow machine.
- Remote: copying the share links of the whole list takes the nodes of the connected machine, not of this computer.
- Configurator: node counts next to sources no longer end up on the wrong rows after a source is deleted or moved.
- Debug API: a wrong port shows one error window instead of two.
- Closing the Logs window can no longer crash the app.

### Technical / Internal
-

## RU
### Основное
- WARP MASQUE: mtu 1300 по умолчанию для новых узлов вместо 1280 — при 1280 QUIC по IPv6 через WARP не поднимался. У уже добавленных узлов mtu не меняется.
- XHTTP-узел с настройками идентификатора сессии, которые ядро отвергает (например, `Base62` с длиной 4), теперь отбрасывается из подписки с предупреждением, а не роняет запуск всего конфига.
- Окно подписки: Cancel отменяет правку User-Agent и HWID; раньше она оставалась и записывалась ближайшим сохранением.
- Список узлов больше не показывает узлы прежней группы, если быстро переключить группу на медленной машине.
- Remote: копирование ссылок всего списка берёт узлы подключённой машины, а не этого компьютера.
- Конфигуратор: счётчики узлов больше не оказываются у чужих источников после удаления или перестановки.
- Debug API: при неверном порте окно ошибки появляется один раз, а не два.
- Закрытие окна логов больше не может уронить программу.

### Техническое / Внутреннее
-
