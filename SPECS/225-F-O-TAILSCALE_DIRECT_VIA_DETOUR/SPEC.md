# SPEC 225 — Tailscale: прямые соединения через detour

Решение владельца 02.01.2027: один переключатель под Detour, по умолчанию выключен; отдельный сервер для
ретранслятора — только в JSON; одинаково в L×Box и лаунчере. Общая спека —
[L×Box 828](https://github.com/Leadaxe/LxBox/blob/develop/docs/spec/tasks/828-tailscale-direct-path-via-detour.md),
контракт 1.1.306 и 1.1.307.

## Зачем

Detour узла Tailscale ведёт через выбранный сервер вход и ретрансляторы. Прямые соединения между устройствами идут мимо:
человек поставил узел за прокси, а устройства tailnet всё равно видят адрес его компьютера. Ядро 1.15 умеет вести и их
(`wireguard_dialer`), но в JSON, с повтором тега detour.

## Окно

Строка сразу под Detour, видна у своего узла Tailscale, когда detour есть — свой или папки.

- **Direct connections via detour** / «Прямые соединения через detour»
- Off: devices connect to each other directly, bypassing the detour server. On: all Tailscale traffic goes through it.

| Случай | Переключатель | Пояснение |
|---|---|---|
| В теле `listen_port` или `relay_server_port` | серый, выключен | Not available with a listening port |
| В теле свой `wireguard_dialer.detour` | серый, включён | Set in JSON |
| Ядро старше `1.15.0-lx.1-rc.12` или неизвестно | серый, выключен | Not available: needs VPN core … Devices connect to each other directly, bypassing the detour server. |

Строка для старого ядра есть только в лаунчере: у него на выбор два ядра.

## Запись и сборка

Поле записи `direct_via_detour`, в теле его нет. Сборка пишет `wireguard_dialer.detour` с тем же тегом, что в `detour`;
правила и случаи — в общей спеке, код — `core/config/direct_via_detour.go`.

## API

`direct_via_detour` в `PATCH /state/servers`: `true`, `false` или `null`. Рядом с портом, со своим сервером в теле и не у
Tailscale — отказ с той же причиной, что в окне. Без detour и на старом ядре сохраняется, `warnings` говорит, что не
действует: поле заработает, когда они сменятся. Суждение одно — `stateedit.DirectDetourOf`.

## Путь до устройства

Прямой путь подписан `direct via detour <адрес>` в Ping, во вкладке Network, в Diagnostics и под узлом в списке, когда
`wireguard_dialer.detour` есть у узла в **работающем** ядре, а не в записи: правка действует после перезапуска. Ядро
само этого не сообщает: контроллер спрашивает у него конфиг узла и помечает устройства (`core/tailscale_via_detour.go`).

## Не проверено

Сам путь через прокси на живых устройствах: известен по коду ядра.
