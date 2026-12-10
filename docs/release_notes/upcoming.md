# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **Tailscale devices:** the orange cloud of a relayed path is drawn whole; its top used to be cut off (seen on Windows 10).
- **Node editor:** a JSON edit that was not applied is no longer lost silently. Save, Cancel, closing the window or leaving the JSON tab now asks: **Apply and save** (or **Apply JSON** when leaving the tab), **Discard changes** or **Cancel**. Invalid JSON shows the usual error and keeps the window open. The same question covers an Origin edit that was not regenerated.
- **Windows 11 24H2:** subscription requests carry the real Windows version and device model again. Both are read from the registry; on 24H2, which ships without wmic, they used to go out as `unknown`.

### Technical / Internal
-

## RU
### Основное
- **Устройства Tailscale:** оранжевое облако у пути через ретранслятор рисуется целиком; раньше у него срезало верх (замечено на Windows 10).
- **Окно узла:** неприменённая правка JSON больше не пропадает молча. Save, Cancel, закрытие окна и уход с вкладки JSON теперь спрашивают: **Apply and save** (при уходе с вкладки — **Apply JSON**), **Discard changes** или **Cancel**. Неверный JSON показывает обычную ошибку, окно остаётся открытым. Тот же вопрос задаётся о правке Origin без Regen.
- **Windows 11 24H2:** запросы подписок снова передают настоящую версию Windows и модель устройства. Обе читаются из реестра; на 24H2, где нет wmic, раньше уходило `unknown`.

### Техническое / Внутреннее
-
