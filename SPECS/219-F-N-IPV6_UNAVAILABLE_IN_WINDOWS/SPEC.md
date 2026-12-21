# SPEC 219 — Windows не дала туннелю IPv6: окно с выходом

Статус: New. Вид окна — второй вариант, показанный владельцу 21.12.2026; принят AI PM по поручению владельца («короче сам докручивай задачи»). Первый вариант владелец отклонил: «оно не оставляет возможности включить в винде v6».

## Проблема

С версии 2.4.10 галка Enable IPv6 включена по умолчанию, и у прежних пользователей тоже. Если IPv6 выключен в реестре Windows (`DisabledComponents`), туннель не получает IPv6-адрес, и VPN не запускается: `configure tun interface: set ipv6 address: Element not found.` Человек видит общее окно ошибки и не понимает, что делать. Разбор причины — в заметке сессии `ipv6-tun-element-not-found.md`.

## Как узнаём ошибку

По части текста, которую пишет ядро: `set ipv6 address`. Окончание — системный текст Windows, на другом языке он приходит переведённым. Только Windows.

Где перехватывается:
- служба: ответ службы на отправку конфига (`applyOnce`), вместо окна «Failed to start sing-box»;
- без службы: текст FATAL из журнала этого запуска ([SPEC 218](../218-B-N-CORE_START_FAILURE_NO_RESTART/SPEC.md)), вместо того же окна.

Служба при старте Windows, когда лаунчер закрыт, окна не покажет: она, как и раньше, вернётся к прошлому конфигу.

## Окно

Лаунчер читает `HKLM\SYSTEM\CurrentControlSet\Services\Tcpip6\Parameters\DisabledComponents` (права не нужны). IPv6 считается выключенным, если стоит бит `0x10` (его несут `0x10`, `0xff`, `0xffffffff`); `0x20` (предпочитать IPv4) — нет.

| Реестр | Заголовок | Кнопки |
|---|---|---|
| IPv6 выключен | IPv6 is turned off in Windows | Cancel / Turn on IPv6 in Windows… / **Start without IPv6** |
| IPv6 включён | The tunnel could not get an IPv6 address | Cancel / **Start without IPv6** |
| прочитать не удалось | The tunnel could not get an IPv6 address (без фразы, что IPv6 включён) | Cancel / **Start without IPv6** |

- **Start without IPv6** — `ipv6_enabled=false` в state, пересборка, запуск через активный движок. При открытом конфигураторе недоступна с подсказкой (его Save вернул бы галку), как «Switch to proxy mode».
- **Turn on IPv6 in Windows…** — удаляет `DisabledComponents`: у повышенного лаунчера напрямую, иначе `reg.exe delete` из системного каталога через окно UAC. Отказ в UAC и ошибка — строка в окне. Успех — окно «IPv6 is turned on in Windows. Restart Windows, then start the VPN.» Компьютер лаунчер не перезагружает, галку Enable IPv6 не трогает.

## Риски

- IPv6 часто выключают нарочно; на рабочих машинах групповая политика может вернуть параметр после перезагрузки. Решение за человеком, по кнопке.
- Если ядро сменит текст `set ipv6 address`, окно перестанет появляться: тест `TestIPv6AddressErrorRecognized`.
- Без IPv6 IPv6-трафик через другой адаптер идёт мимо VPN при выключенном `strict_route` — как в 2.4.9 с умолчаниями.
