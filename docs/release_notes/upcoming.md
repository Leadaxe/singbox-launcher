# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **Xray noise on WireGuard nodes becomes AmneziaWG fields.** A WireGuard node in Xray JSON whose `dialerProxy` points to freedom with `noises` now imports with `i1…i5` (hex packets) and `jc`/`jmin`/`jmax` (rand). Anything that can't be carried over is reported as `xray_noise_partial`; values out of range — as `xray_noise_out_of_range`. Contract 1.1.202.

### Technical / Internal
-

## RU
### Основное
- **Шум Xray у WireGuard-узла переносится в поля AmneziaWG.** WireGuard-узел из Xray JSON с `dialerProxy` на freedom с `noises` теперь импортируется с `i1…i5` (hex-пакеты) и `jc`/`jmin`/`jmax` (rand). Что перенести нельзя — предупреждение `xray_noise_partial`, значения вне границ — `xray_noise_out_of_range`. Контракт 1.1.202.

### Техническое / Внутреннее
-
