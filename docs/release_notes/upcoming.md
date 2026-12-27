# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **WARP over MASQUE:** a new server gets the name of a website usual in your country, told by the time zone of the computer: in Russia `2gis.com`, in China `www.baidu.com`; Belarus, Kazakhstan, Iran and Turkey have their own too, elsewhere it is `www.apple.com`. It used to be a random one. The automatic setup tries up to 15 servers instead of 10: well-known names first, then the names of your country. The name can be changed in Get WARP; servers you already have stay as they are.
- **AI chat, your own model:** a custom address may be used without an API key, for example a model on your computer. Requests to it then carry no `Authorization` header ([#180](https://github.com/Leadaxe/singbox-launcher/issues/180)).
- **Windows of a server fit a low screen:** the buttons at the bottom of the server settings and of Info no longer go below the edge, long text on the JSON tab and a long message of the provider on Preview scroll.

### Technical / Internal
- Contract 1.1.277: `handshake_detour_warmup` of a WARP server over MASQUE, for core 1.15.0-lx.1-rc.14 and newer. A switch under Handshake detour in the window of the server, the API and the AI assistant set it; an older core does not get it.

## RU
### Основное
- **WARP по MASQUE:** новый сервер получает имя сайта, привычного в вашей стране, её подсказывает часовой пояс компьютера: в России `2gis.com`, в Китае `www.baidu.com`; свои имена есть у Беларуси, Казахстана, Ирана и Турции, в других странах это `www.apple.com`. Раньше имя было случайным. Автоматическая настройка пробует до 15 серверов вместо 10: сначала известные имена, потом имена вашей страны. Его можно сменить в окне Get WARP; уже созданные серверы не меняются.
- **AI-чат, своя модель:** свой адрес можно подключить без ключа API, например модель на вашем компьютере. Запросы к нему идут без заголовка `Authorization` ([#180](https://github.com/Leadaxe/singbox-launcher/issues/180)).
- **Окна сервера помещаются на низкий экран:** кнопки внизу настроек сервера и окна Info больше не уходят за край, длинный текст на вкладке JSON и длинное объявление провайдера на вкладке «Превью» прокручиваются.

### Техническое / Внутреннее
- Контракт 1.1.277: `handshake_detour_warmup` у сервера WARP по MASQUE, для ядра 1.15.0-lx.1-rc.14 и новее. Ставится переключателем под Handshake detour в окне сервера, через API и помощницей; ядро старше этот ключ не получает.
