# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- Subscription settings: the list of ready-made User-Agent values now has `Happ/4.13.0` instead of `Happ/3.3.6`. A value already saved for a subscription does not change.
- A new Direction with both `direct-out` and `block-out` starts with `block-out`: its traffic is blocked until you choose a server. Before, it went directly. A default server and auto-select still come first. Directions you already have and those of the template do not change.

### Core 1.15, if you want to try it
- **The preview in the list of versions is now `1.15.0-lx.1-rc.16`** (was rc.15). 1.14 stays the recommended one, nothing changes until you choose.
- **WARP through WARP no longer loses HTTPS**, and so does any chain of two WireGuard or AmneziaWG servers whose upper server is set by name. The connection starts over IPv4 and moves to IPv6 only without an answer.
- **A ping right after the start waits for the tunnel** of WARP, WireGuard, Tailscale, OpenVPN and OpenConnect. Before, it answered with an error, though a second later the server worked.
- **Uploads through these tunnels are faster**, most of all on lines with packet loss; downloads through MASQUE over HTTP/3 are faster on routers.
- **Windows: the core needs `wintun.dll` next to it.** The launcher puts it there itself. If you replace the core by hand, copy this file from the archive too. Launcher 2.5.4 and older does not start TUN on rc.16 without the service.
- Two Tailscale servers with one state folder are a config error now.

### Technical / Internal
- Contract 1.1.282: `prefer_block` of a Direction. Preset `cn-direct` of L×Box is in the registry (1.1.281).

## RU
### Основное
- Настройки подписки: в списке готовых User-Agent теперь `Happ/4.13.0` вместо `Happ/3.3.6`. Значение, уже сохранённое у подписки, не меняется.
- Новое Направление, где есть и `direct-out`, и `block-out`, начинает с `block-out`: его трафик блокируется, пока вы не выберете сервер. Раньше он шёл напрямую. Сервер по умолчанию и автовыбор по-прежнему важнее. Уже созданные Направления и Направления шаблона не меняются.

### Ядро 1.15, если хотите попробовать
- **На выбор в списке версий теперь `1.15.0-lx.1-rc.16`** (была rc.15). Рекомендуемой остаётся 1.14, пока вы не выберете сами, ничего не меняется.
- **WARP через WARP больше не теряет HTTPS**, как и любая цепочка из двух серверов WireGuard или AmneziaWG, где верхний задан именем. Соединение начинается по IPv4 и уходит на IPv6, только если ответа нет.
- **Пинг сразу после запуска ждёт, пока поднимется туннель** WARP, WireGuard, Tailscale, OpenVPN или OpenConnect. Раньше он отвечал ошибкой, хотя через секунду сервер работал.
- **Отдача через эти туннели быстрее**, больше всего на линиях с потерями; скачивание через MASQUE по HTTP/3 быстрее на роутерах.
- **Windows: ядру нужен файл `wintun.dll` рядом.** Лаунчер кладёт его сам. Если меняете ядро руками, скопируйте из архива и этот файл. Лаунчер 2.5.4 и старше без службы не запускает TUN на rc.16.
- Два сервера Tailscale с одной папкой состояния — теперь ошибка конфига.

### Техническое / Внутреннее
- Контракт 1.1.282: `prefer_block` у Направления. Пресет `cn-direct` из L×Box — в реестре (1.1.281).
