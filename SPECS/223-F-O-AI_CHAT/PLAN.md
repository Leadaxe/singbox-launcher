# 223 — план

Три волны. Первые две идут одновременно и не делят файлов; третья — после второй.

## Граница между волнами

Чат не импортирует `core/debugapi`. Он работает через интерфейс, объявленный в `core/aichat`:

```go
// LocalAPI — локальный API лаунчера, как его видит чат.
type LocalAPI interface {
    // Call исполняет вызов теми же обработчиками, что и Debug API, без сети и токена.
    Call(ctx context.Context, method, path string, body []byte) (status int, contentType string, resp []byte)
    // Help — справка этой сборки: по записи на метод, с классом.
    Help() []Route
}

type Route struct {
    Method, Path, Class, Description string
    Params, Body json.RawMessage
}
```

Волна 1 даёт в `core/debugapi` методы `Server.Handler() http.Handler` (без авторизации и журнала мутаций слушателя) и `Server.HelpRoutes()`. Связку (`LocalAPI` поверх `Server`) пишет волна 2 в `core/aichat_wiring.go` после того, как волна 1 зафиксирована.

## Волна 1 — Debug API (`core/debugapi/**`, `docs/API.md`)

- `apiEndpoint` получает класс и полное описание; запись — один метод. Общий обработчик на несколько методов остаётся, регистрируется по пути один раз.
- `GET /help?format=json`; `class` в `/help` и в манифесте.
- Классы по таблице SPEC; совет сессии сервера: замеры `POST /proxies/delay`, `/chains/{tag}/probe`, `/action/ping-all` — read.
- Новые команды: `/logs`, `/proxies/switch`, `/assistant/check-url`, `/assistant/check-exit`, `/assistant/overview`. Форму запросов и ответов взять из L×Box (`app/lib/services/debug/`), логику — из существующих сервисов лаунчера (URL check вкладки Diagnostics, `SwitchProxy`, журналы `internal/debuglog`), нового сетевого кода не писать.
- `Server.Handler()`, `Server.HelpRoutes()`; сервер создаётся всегда, слушатель — по галке (`core/debugapi_wiring.go` — файл волны 1).
- Тест `TestEveryEndpointHasClass`: класс есть, метод один, не-GET без явного класса нет.
- `docs/API.md`: раздел о классах, `format=json`, новые команды.

## Волна 2 — ядро чата (`core/aichat/**`, `core/aichat_wiring.go`, `core/debugapi/aichat_endpoints.go`)

Без Fyne. Образец — `LxBox/app/lib/services/ai_chat/` файл в файл:

| Файл | Что |
|---|---|
| `protocol.go` | конверт, события, элементы ответа, ошибки |
| `client.go` | активация, шаг, отключение; прямой путь и ретранслятор; адрес из встроенного файла и с GitHub |
| `labels.go`, `secret_sources.go` | метки и сбор секретов |
| `classes.go`, `runner.go` | решение «сам / карточка / красная карточка», исполнение пачки, остановка на первой ошибке, одна пересборка |
| `snapshot.go`, `facts.go` | виды данных `config`, `logs`, `device`, `network` |
| `store.go` | папка `ai_chat/` каталога данных |
| `controller.go` | разговор: очередь событий, `status`/`continue`, `later`, оценка, непрочитанное; подписка для окна |

Плюс `/aichat/*` в Debug API (скрыты от помощницы) и исключение папки `ai_chat/` из экспорта и снимка. Тест волны: секреты не утекают, чтение с меткой отклонено, одобренное изменение идёт с настоящим значением.

## Волна 3 — окно (`ui/aichat/**`, вход в `main.go` и `ui/help_tab.go`)

Окно по макету SPEC поверх `controller`: экран кода, лента, карточки данных и изменений, настройки, отметка «●». Строки через `locale.T` с переводом в `bin/locale/ru.json` (помощница по-русски — «AI-помощь»). Тестов на UI нет. `docs/AI_CHAT.md` (что уходит и куда, как у L×Box), `docs/ARCHITECTURE.md`, `docs/release_notes/upcoming.md`.

## Проверка

Сборка `go build ./...`; тест волны по имени. Полный прогон и Win7 — CI после третьей волны. Живой прогон — второй экземпляр на копии данных, через `/aichat/*`.
