# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **XHTTP servers with a session id of varying length, like `4-8`, are added.** Before, the launcher left them out, though they work in Xray: the core asks for longer ids. It now uses the longer part of the range, `6-8`; the server does not check the length.

### Technical / Internal
- Contract 1.1.305: `id_space.raised_code`, code `xhttp_session_length_raised`.

## RU
### Основное
- **Серверы XHTTP с идентификатором сессии переменной длины, например `4-8`, добавляются.** Раньше лаунчер их отбрасывал, хотя в Xray они работают: ядру нужен идентификатор подлиннее. Теперь берётся длинная часть диапазона, `6-8`; сервер длину не проверяет.

### Техническое / Внутреннее
- Контракт 1.1.305: `id_space.raised_code`, код `xhttp_session_length_raised`.
