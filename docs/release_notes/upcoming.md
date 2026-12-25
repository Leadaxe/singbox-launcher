# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **An HTTPS proxy pasted as `https://host:port` can be added in one click.** Such a link is still tried as a subscription first. If it has never loaded, its row offers "Add as HTTPS proxy". The dialog warns about a certificate that did not pass verification and leaves verification on unless you turn it off.
- **Subscriptions and lists with plain `http://` and `https://` proxies load.** A line is a proxy when it has a port or a username and neither a path nor parameters.

### Technical / Internal
-

## RU
### Основное
- **HTTPS-прокси, вставленный как `https://адрес:порт`, добавляется одним нажатием.** Сначала такая ссылка по-прежнему проверяется как подписка. Если она ни разу не загрузилась, в её строке появляется «Добавить как HTTPS-прокси». Окно предупреждает о сертификате, не прошедшем проверку, и не отключает проверку без вас.
- **Загружаются подписки и списки с обычными прокси `http://` и `https://`.** Строка считается прокси, если в ней есть порт или логин и нет ни пути, ни параметров.

### Техническое / Внутреннее
-
