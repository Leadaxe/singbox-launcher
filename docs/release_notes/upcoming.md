# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **Older Macs.** Intel Macs run the VPN from macOS 10.13 (High Sierra), for example a 2016 MacBook Pro on Monterey. The Intel legacy launcher build (`macos-catalina.zip`) now targets macOS 10.13 with Go patched the way sing-box upstream does it; the universal build states its real minimum, macOS 12. On an Intel Mac with macOS older than 13 the launcher downloads the fork's legacy core (`darwin-amd64-legacy-macos-10.13`), which has no naive protocol: naive nodes are left out of the config with a warning in the build report, the rest builds as usual; the core help (?) on the Core tab says so. On Apple Silicon with macOS older than 13 the core download explains that macOS 13 is needed. Needs the core release with the legacy build.

### Technical / Internal
-

## RU
### Основное
- **Старые маки.** Intel-маки поднимают VPN начиная с macOS 10.13 (High Sierra), например MacBook Pro 2016 года на Monterey. Intel legacy-сборка лаунчера (`macos-catalina.zip`) теперь нацелена на macOS 10.13 и собирается Go с патчами, как у апстрима sing-box; universal-сборка объявляет свой настоящий минимум, macOS 12. На Intel-маке с macOS ниже 13 лаунчер скачивает legacy-ядро форка (`darwin-amd64-legacy-macos-10.13`), в нём нет протокола naive: узлы naive снимаются из конфига с предупреждением в отчёте сборки, остальное собирается как обычно; об этом говорит справка ядра (?) на вкладке Core. На Apple Silicon с macOS ниже 13 загрузка ядра объясняет, что нужна macOS 13. Нужен релиз ядра с legacy-сборкой.

### Техническое / Внутреннее
-
