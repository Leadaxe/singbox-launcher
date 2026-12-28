# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- Subscription settings: the list of ready-made User-Agent values now has `Happ/4.13.0` instead of `Happ/3.3.6`. A value already saved for a subscription does not change.
- A new Direction with both `direct-out` and `block-out` starts with `block-out`: its traffic is blocked until you choose a server. Before, it went directly. A default server and auto-select still come first. Directions you already have and those of the template do not change.

### Technical / Internal
- Contract 1.1.282: `prefer_block` of a Direction. Preset `cn-direct` of L×Box is in the registry (1.1.281).

## RU
### Основное
- Настройки подписки: в списке готовых User-Agent теперь `Happ/4.13.0` вместо `Happ/3.3.6`. Значение, уже сохранённое у подписки, не меняется.
- Новое Направление, где есть и `direct-out`, и `block-out`, начинает с `block-out`: его трафик блокируется, пока вы не выберете сервер. Раньше он шёл напрямую. Сервер по умолчанию и автовыбор по-прежнему важнее. Уже созданные Направления и Направления шаблона не меняются.

### Техническое / Внутреннее
- Контракт 1.1.282: `prefer_block` у Направления. Пресет `cn-direct` из L×Box — в реестре (1.1.281).
