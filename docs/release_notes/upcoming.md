# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **Xray noise on WireGuard nodes becomes AmneziaWG fields.** A WireGuard node in Xray JSON whose `dialerProxy` points to freedom with `noises` now imports with `i1…i5` (hex packets) and `jc`/`jmin`/`jmax` (rand). Anything that can't be carried over is reported as `xray_noise_partial`; values out of range — as `xray_noise_out_of_range`. Contract 1.1.202.
- Fixed: pasting a sing-box document where one outbound goes through another by `detour` (for example a Tailscale endpoint and an HTTP proxy that dials through it) lost the target without a word, and the proxy went direct. Every detour target now becomes its own node with the tag from the document, and the node that uses it gets the detour on it; two outbounds with a detour on the same entry share one node. In a folder with a taken tag the detour follows the new tag. If a target cannot be added, the nodes that go through it are not added either. A pasted Tailscale endpoint keeps its state directory (device enrollment) across rebuilds and renames. Same for the Debug API `POST /state/servers`.

### Technical / Internal
-

## RU
### Основное
- **Шум Xray у WireGuard-узла переносится в поля AmneziaWG.** WireGuard-узел из Xray JSON с `dialerProxy` на freedom с `noises` теперь импортируется с `i1…i5` (hex-пакеты) и `jc`/`jmin`/`jmax` (rand). Что перенести нельзя — предупреждение `xray_noise_partial`, значения вне границ — `xray_noise_out_of_range`. Контракт 1.1.202.
- Исправлено: вставка sing-box документа, где один outbound ходит через другой по `detour` (например, Tailscale-endpoint и HTTP-прокси через него), молча теряла цель, и прокси шёл напрямую. Теперь каждая цель detour ложится своим узлом с тегом из документа, а узел, который через неё ходит, получает на неё detour; два outbound'а с detour на одну запись делят один узел. В папке с занятым тегом detour идёт за новым тегом. Если цель добавить нельзя, не добавляются и узлы, которые идут через неё. Вставленный Tailscale-endpoint сохраняет каталог состояния (регистрацию устройства) при пересборке и переименовании. То же в Debug API `POST /state/servers`.

### Техническое / Внутреннее
-
