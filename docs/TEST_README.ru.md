# Тесты singbox-launcher

**🌐 Язык**: [English](TEST_README.md) | Русский

Как устроен тестовый набор и что запускать. Посчитать его:

```sh
find . -name '*_test.go' | wc -l          # файлов с тестами
grep -rho '^func Test[A-Za-z0-9_]*' --include='*_test.go' . | wc -l   # тест-функций
```

## Как запускать

### Локально: сборка и свой тест

```bash
go build ./...
go test ./core/config/subscription -run 'TestParseNode_VLESS' -count=1
```

Новый или изменённый тест запускается по имени; при правке реестра или корпуса — раннер
корпуса по имени. Весь набор, пакеты целиком и `go vet ./...` локально не гоняются
([CONSTITUTION](../SPECS/CONSTITUTION.md) §8.1).

### Полный прогон: CI

```bash
gh workflow run ci.yml --ref develop -f run_mode=tests
```

На push в `develop` `ci.yml` не стартует: прогон запускают руками, когда волна работ
закончена. Упавшее — `gh run view <ID> --log-failed`. Режимы запуска описаны в
[.github/workflows/README.md](../.github/workflows/README.md).

### Скрипты, которые зовёт CI

`build/test_linux.sh`, `build/test_darwin.sh` и `build/test_windows.bat` гоняют набор на
трёх платформах. Они исключают пакеты, которым на headless-раннере нужен OpenGL
(`/ui/`, `fyne.io`), настраивают окружение (CGO, PATH, GCC на Windows), пишут полный лог в
`temp/<platform>/` и печатают список пакетов перед запуском.

Тесты под `/ui/`, которые не открывают окон, гоняются по имени: список —
`build/ui_tests.txt`. Новый такой тест добавьте туда, иначе CI его не исполнит.

| Параметр | Действие |
|---|---|
| `nopause` / `silent` | не ждать нажатия клавиши в конце |
| `short` | только короткие тесты |
| `run TestName` | конкретный тест по имени |
| последний аргумент | путь к пакету (по умолчанию `./...`) |

## Где что лежит

| Область | Что покрывает |
|---|---|
| `core/config/subscription` | парсеры URI по протоколам, share-URI round-trip, классификация тела подписки, Xray JSON, sing-box JSON-импорт, дедупликация |
| `core/config` (весь, включая `subscription`) | плюс генерация outbound'ов, идентичность узлов, контракт групп, эмиссия по схемам |
| `core/build` | сборка конфига: резолверы DNS/route, раскрытие пресетов, sync outbound'ов, имена SRS |
| `core/state` | схема состояния, загрузка v2–v10 и миграции, атомарное сохранение, легаси-проекция канона на Load |
| `core/services` | реестр удалённых машин, ресурсы для Deploy, транспорт прокси-операций, SRS-загрузчик |
| `core` (корень) | движки ядра (`CoreBackend`), даунлоадеры, rebuild из узлов, сохранённых в состоянии, refresh метаданных, интеграционные тесты |
| `core/template` | чтение и проверка шаблона, условия, подстановка, обход узлов |
| `core/backup` | экспорт и импорт LX Backup, ссылки на правила |
| `core/debugapi` | маршруты Debug API, гейты схемы, журнал мутаций |
| `internal` | листовые утилиты: локали, профайлер трафика, платформенные хелперы, `wizardsync` |
| `ui` | **исключены из скриптов**, кроме тестов из списка `build/ui_tests.txt` — бизнес-логика визарда, модели, форматирование строк машин |
| `api` | клиент Clash API |

## Контрактный корпус (общий с LxBox)

В `contract/corpus/` лежат golden-фикстуры, которые гоняют **оба** приложения —
десктопный лаунчер (Go) и LxBox (Dart). Расхождение там означает ошибку движка, а
не разницу платформ: одна и та же подписка обязана давать одинаковые узлы с обеих
сторон. Состав ([contract/corpus/README.md](../contract/corpus/README.md)):

| Корпус | Что фиксирует |
|---|---|
| `uri/` | share-URI → канонический узел, по протоколам |
| `template/` | язык шаблонов: `#if` / `#enable`, подстановка, `#on_change` |
| `direction/` | материализация Направлений ([SPEC 104](../SPECS/104-F-C-LAUNCHER_CHANNELS_MODEL/SPEC.md)) |
| `dns/` | материализация DNS-сервера ([SPEC 109](../SPECS/109-F-C-DNS_FULL_CONFIGURATOR/SPEC.md)) |
| `body/` | классификация тела подписки |
| `backup/` | roundtrip LX Backup |
| `authored/` | тело узла, написанное пользователем: о чём реестр только сообщает, а что правит |
| `form/` | тело узла → поля его формы |
| `node_edit/` | правка JSON узла → его источник |
| `rule_tree/` | правило-дерево условий → наборы, теги, `route.rules` |
| `rule_dns/` | DNS-опции правила → DNS-правила |
| `rule_link/` | правила, переданные ссылкой |
| `lxbox_link/` | ссылки на подписку и сервер |
| `successor/` | узлы конфига → новая форма под ядро цели и обратно |

Раннеры: `core/config/contract_test.go`, `core/config/contract_body_test.go`,
`core/config/contract_direction_test.go`, `core/config/contract_authored_test.go`,
`core/config/contract_form_test.go`, `core/template/contract_template_test.go`,
`core/build/contract_dns_test.go`, `core/build/contract_rule_dns_test.go`,
`core/build/contract_rule_tree_test.go`, `core/build/contract_node_loop_test.go`,
`core/build/successor_test.go`, `core/backup/corpus_test.go`,
`core/backup/rule_link_corpus_test.go`, `core/lxboxlink/link_corpus_test.go`,
`ui/configurator/tabs/contract_node_edit_test.go`.

> **`-update` — это ревью диффа, а не рутина.** У каждого раннера есть флаг
> `-update`, перегенерирующий `expected` из текущего поведения. Перегенерация
> превращает изменение поведения в «тесты проходят» — поэтому артефакт ревью
> именно дифф: он показывает, что теперь обещает контракт. Не перегенерируйте,
> чтобы позеленить красный тест, не прочитав, что сдвинулось.

## Тесты-стражи

Три теста существуют, чтобы известный класс дрейфа не копился молча:

- `core/config/subscription/registry_sync_test.go` — каждый Go-код деградации
  обязан быть объявлен в `contract/registry/warnings.json`, а код, который нигде
  не ставится на узел, обязан быть `severity: error` (то есть узел отбрасывается,
  и помечать нечего).
- `core/template/walker_parity_test.go` — гоняет корпус шаблонов тем же путём, каким
  собирается `config.json`; расхождений с эталоном быть не должно.
- `core/build/outbound_graph_sanitize_test.go` — финальный проход по графу
  зависимостей. Новый вид ребра между outbound'ами добавляется в этот общий
  проход, а не четвёртой частной проверкой.

Ключевые инварианты, за которыми следят тесты:

- **Эмиттер и парсер ходят парой.** Новая схема без ветки эмиссии молча урезает
  узел до `{tag,type,server,server_port}` — на каждую схему есть эмиссионный тест.
- **Round-trip share-URI.** Узел → `config.json` → share-URI → узел не должен
  терять поля; `ErrShareURINotSupported` для того, что в один URI не кодируется
  (селекторы, WireGuard с несколькими peer'ами, цепочки через `detour`).
- **Конфиг проходит `sing-box check`.** Там, где ядро доступно, сгенерированный
  конфиг валидируется настоящим ядром, а не только сравнением с эталоном.
- **Полнота локалей.** Не тест: в CI `tools/l10n/l10n_check --strict` падает, если у
  ключа нет перевода.
- **Один битый элемент деградирует в одиночку.** Висячая ссылка или кольцо
  зависимостей заставляют ядро отвергнуть *весь* конфиг, поэтому санитайзер сборки
  выбрасывает один элемент с warning — за этим следит
  `outbound_graph_sanitize_test.go`.

## Требования

- **Go 1.26** или новее (`go.mod`). Legacy-сборка под Win7 отдельно пинит Go 1.20
  через `go.win7.mod` — её зависимости резолвятся иначе, см. `docs/BUILD_WINDOWS.ru.md`.
- Зависимости загружены (`go mod download`).
- Для GUI-пакетов — `CGO_ENABLED=1` и GCC (MinGW-w64 / TDM-GCC на Windows). Скрипт
  для Windows сам ищет GCC в стандартных местах (`C:\msys64\mingw64\bin`) и
  добавляет его в PATH.

## Примечания

- Тесты изолированы: временные файлы и каталоги создаются под `t.TempDir()`, общий
  временный каталог прогонов — `temp/<platform>/`, он чистится в начале запуска.
- Флаг `-count=1` в скриптах гарантирует запуск без кеша результатов.
- Сеть не нужна: интеграционные тесты (`core/integration_test.go`) работают на
  встроенных в код образцах подписок, а не на живых URL.
