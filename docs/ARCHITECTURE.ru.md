# Архитектура — singbox-launcher

**🌐 Язык**: [English](ARCHITECTURE.md) | Русский

> Статус: модель слоёв и ADR актуальны на [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) (рефакторинг архитектуры и
> чистка); §11 описывает швы движка ядра и удалённых машин, добавленные SPEC
> 096–099. Ветка `develop`.
> Документ описывает **модель слоёв, правила зависимостей, систему событий,
> модель состояния, потоки данных и build-пайплайн** приложения, а также
> Architecture Decision Records (ADR), которые ими управляют.
>
> Смежные документы:
> - **[ARCHITECTURE_PACKAGES.ru.md](ARCHITECTURE_PACKAGES.ru.md)** — инвентарь по пакетам и файлам (раздел 8), сгруппированный по слоям.
> - **[DATA_FLOW.ru.md](DATA_FLOW.ru.md)** — потоки load / save / build / preset-toggle / edit-dialog (взгляд со стороны хранения).
> - **[WIZARD_STATE.ru.md](WIZARD_STATE.ru.md)** — схема `state.json` v6.
> - **[TEMPLATE_REFERENCE.ru.md](TEMPLATE_REFERENCE.ru.md)** — схема `wizard_template.json`, пресеты, vars, `#if`.
> - **[ParserConfig.ru.md](ParserConfig.ru.md)** — справочник парсера подписок и share-URI.
> - **[API.ru.md](API.ru.md)** — справочник Debug HTTP API.
> - **[DAEMON_AND_REMOTE.ru.md](DAEMON_AND_REMOTE.ru.md)** — daemon-движок ядра, сопряжение, удалённые машины (пользовательский взгляд на §11).

---

## 1. Обзор

`singbox-launcher` — кросс-платформенный (Windows / macOS / Linux) десктопный GUI,
управляющий VPN-ядром sing-box. Написан на Go с [Fyne](https://fyne.io) для UI.
Лаунчер скачивает и пиннит бинарь sing-box — а именно форк
[`sing-box-lx`](https://github.com/Leadaxe/sing-box-lx) (`constants.RequiredCoreVersion`,
актуальный пин — в `internal/constants/constants.go`; собран с build-тегами `with_xhttp` + `with_awg` и взят
из GitHub Releases форка; форк собирает все платформы, включая ассет
`legacy-windows-7` для Windows 7 (`windows/386`), так что XHTTP/AWG работают и
там — отдельного upstream/legacy-разделения больше нет). Он забирает и разбирает
подписки на прокси (VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC / SSH /
SOCKS / Naive / WireGuard, плюс формат JSON-массива Xray, профили Amnezia `vpn://`
и вставленный текст `[Interface]/[Peer]` из WG/AWG-конфигов) — включая транспорт
**XHTTP** (`type=xhttp` для VLESS/VMess/Trojan: разбирается, генерируется в
`config.json` и round-trip'ится обратно в share-URI) и **AmneziaWG 2.0** на
WireGuard-эндпоинтах (параметры обфускации `jc`/`jmin`/`jmax`, `s1`–`s4`, `h1`–`h4` —
одиночные значения или диапазоны рандомизации `lo-hi`, CPS-пакеты `i1`–`i5`; MTU
AWG-эндпоинта остаётся как написан, без него 1360) — и собирает рабочий `config.json` из
редактируемого пользователем **состояния** плюс версионированного **шаблона**.
Мастер конфигурации («конфигуратор») позволяет править источники подписок,
глобальные outbound'ы, правила маршрутизации и DNS — всё с предпросмотром через
тот же резолвер-пайплайн, что используется в финальной сборке.

Рантайм-сторона запускает и супервизит процесс sing-box (машина состояний
crash/restart, обработка sleep/resume, чистка фантомных WinTun-адаптеров на
Windows), говорит с работающим ядром через Clash API (список прокси,
переключение, тесты задержки), поднимает опциональный входящий Debug HTTP API для
интроспекции и автоматизации и ведёт Traffic Profiler.

Начиная со [SPEC 096](../SPECS/096-F-C-DAEMON_CORE_ENGINE/SPEC.md)–099 «работающее ядро» — не обязательно дочерний процесс на
этой машине. Шов `CoreBackend` делает два движка взаимозаменяемыми — *classic*
(спавн `sing-box run`, Clash HTTP) и *daemon* (macOS: ядро живёт внутри
долгоживущей службы `sing-box lxd`, управление по gRPC + admin REST), — а тот же
gRPC-клиент управляет **удалёнными машинами** (роутер, VPS, другой Mac), у каждой
из которых свой профиль визарда, собранный конфиг, деплой, профайлер трафика и
окно телеметрии хоста. См. §11.

Кодовая база организована в слои со строго нисходящими зависимостями (L0–L7);
[SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) кодифицировал эти слои, удалил мёртвый код, дедуплицировал листовые
хелперы и разбил большинство файлов-монолитов — сознательно отложив
высокорисковые декомпозиции жизненного цикла и UI-контроллера, которым нужна
проверка на живом GUI.

---

## 2. Модель слоёв (L0 → L7)

Кодовая база организована в **восемь слоёв**. Кардинальное правило:

> **Импорты идут только вниз.** Пакет слоя L*n* может импортировать пакеты из
> L*n* или любого нижележащего слоя, но никогда — вышележащего. Там, где нижнему
> слою нужно дотянуться «вверх» (например, доменному коду — уведомить UI), это
> делается через **интерфейс** (`UIUpdater`, `ControllerFacade`, `PresetLite`) или
> **колбэк / EventBus**, но никогда конкретным импортом.

| Слой | Название | Пакеты | Ответственность |
|-------|------|----------|----------------|
| **L0** | platform | `internal/platform`, `internal/paths` | Абстракция ОС за единым интерфейсом: sleep/wake, HWID-информация об устройстве, перечисление процессов, чистка призрачных WinTun-адаптеров, канонические геттеры путей. `internal/paths` ([SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md)) разрешает раскладку AppDir/DataDir/LogDir — пакет-лист ниже `platform`, который его импортирует. Зависит только от stdlib + `debuglog`/`constants`. Никаких импортов вверх. |
| **L1** | shared-internal (листовые утилиты) | `internal/locale`, `internal/srstag`, `internal/outboundutil`, `internal/urlsafe`, `internal/debuglog`, `internal/constants`, `internal/traffic`, `internal/textnorm`, `internal/urlredact`, `internal/ctxutil`, `internal/process`, `internal/wizardsync`, `internal/lxdclient` | Самодостаточные, ни от чего не зависящие хелперы, переиспользуемые всеми слоями: каталог i18n, контент-адресуемое хеширование SRS-тегов, маппинг reject/drop outbound → rule (единый источник истины для core и UI), allowlist URL-схем, уровневое логирование, профайлер трафика (развязанный, только stdlib), нормализация отображения тегов, редакция URL и mTLS-клиент демона `sing-box lxd` (пиннинг, разбор приглашений, идентичность на машину — без состояния приложения). |
| **L2** | core-domain (состояние + сборка + конфиг + шаблон) | `core/state`, `core/snapshot`, `core/build`, `core/config`, `core/config/subscription`, `core/config/configtypes`, `core/config/parser`, `core/template` | Чистый домен: схема состояния, загрузка/сохранение/миграции, JSON-пайплайн сборки и чистые резолверы, загрузка/разбор/кодирование подписок и генерация outbound'ов, загрузка шаблона и извлечение пресетов, снятие снапшота. Чистые функции где возможно; **никакого Fyne, никакого `AppController`**. |
| **L3** | сервисы + жизненный цикл | `core/services`, `core/uiservice`, `core/events`, `core` (`controller.go`, `process_service.go`, `config_service.go`, `rebuild.go`, `auto_update.go`, `backend*.go`, `daemon_manager*.go`, `main.go`, загрузчики) | Реализации сервисов с состоянием (`FileService`/`APIService`/`StateService`/`SRSDownloader`, реестр удалённых машин, транспорт, сборщик ресурсов для Deploy), контейнер UI-колбэков (без зависимости от Fyne), типизированный `EventBus`, оркестрация жизненного цикла приложения и процесса и шов движков `CoreBackend` (`LegacyBackend` / `DaemonBackend`). **Владеет EventBus и всей DI-разводкой.** |
| **L4** | api / удалённое управление | `api`, `core/debugapi` | Исходящий клиент Clash API (`api/`) и входящий Debug HTTP API (`core/debugapi`), который интроспектирует и управляет приложением через интерфейс `ControllerFacade`. Оба стоят выше домена, но достижимы из сервисов; `debugapi` говорит с контроллером только через интерфейс. |
| **L5** | ui-presentation (MVP конфигуратора) | `ui/configurator/presentation`, `ui/configurator/business`, `ui/configurator/models`, `ui/configurator/configurator.go`, `ui/configurator/utils` | MVP-слои визарда: **presentation** (оркестрация + диспетчеризация `fyne.Do`), **business** (чистая логика за интерфейсом `UIUpdater` — никогда не импортирует Fyne), **models** (чистая `WizardModel` + контейнеры слотов и порядка). `business → models → core-domain`; `presentation → business`; **business никогда не импортирует presentation**. |
| **L6** | ui-views (вкладки / диалоги / корень) | `ui` (`app.go` + `*_tab.go`), `ui/configurator/tabs`, `ui/configurator/dialogs`, `ui/configurator/outbounds_configurator`, `ui/traffic` | Представления Fyne: корневая полоса вкладок, главные вкладки (Локально / Удалённые, затем Настройки / Диагностика / Справка), вкладки и диалоги конфигуратора, конфигуратор outbound'ов, окно профайлера трафика и окна на машину (добавление машины, настройки подключения, телеметрия хоста, ресурсы, профайлер машины, окно Service, живой лог ядра машины). Окно Service (`ui/service_*.go`, [SPEC 161](../SPECS/161-F-C-MACHINE_SERVICE_WINDOW/SPEC.md)) — один вид для локального демона и для каждой машины, см. §11.8. Подписывается на EventBus / колбэки UIService; читает домен для отрисовки. |
| **L7** | ui-виджеты / ассеты | `internal/fynewidget`, `ui/icons`, `ui/components` | Переиспользуемые самодостаточные строительные блоки Fyne и ассеты: hover-строки, check-with-content, проброс hover, тултипы, скролл-жёлоб, встроенные SVG-иконки. Чистая композиция Fyne, без зависимости от `core` (прежнее исключение `click_redirect.go` устранено — см. §3, V1). |

### Диаграмма зависимостей

```mermaid
graph TD
    L7["L7 ui-widgets / assets<br/>fynewidget · icons · components"]
    L6["L6 ui-views<br/>ui/*_tab · configurator/tabs · dialogs · traffic"]
    L5["L5 ui-presentation (MVP)<br/>presentation · business · models"]
    L4["L4 api / remote-control<br/>api · core/debugapi"]
    L3["L3 services + lifecycle<br/>controller · process · config · rebuild · services · uiservice · events"]
    L2["L2 core-domain<br/>state · build · config · subscription · template · snapshot"]
    L1["L1 shared-internal<br/>locale · constants · debuglog · traffic · outboundutil · …"]
    L0["L0 platform<br/>internal/platform"]

    L6 --> L5
    L6 --> L4
    L6 --> L3
    L6 --> L2
    L6 --> L7
    L5 --> L4
    L5 --> L3
    L5 --> L2
    L5 --> L7
    L4 --> L3
    L4 --> L2
    L3 --> L2
    L3 --> L1
    L3 --> L0
    L2 --> L1
    L2 --> L0
    L1 --> L0

    classDef ui fill:#e8f0ff,stroke:#3366cc;
    classDef core fill:#eaffea,stroke:#339933;
    classDef base fill:#fff4e0,stroke:#cc8800;
    class L7,L6,L5 ui;
    class L4,L3,L2 core;
    class L1,L0 base;
```

Резервный ASCII-вариант (стрелки = разрешённое направление импорта, всегда вниз):

```
L7  ui-виджеты / ассеты ─────────────────────────────────┐ (до них дотягиваются L6/L5)
L6  ui-views ────────────────► L5, L4, L3, L2, L7
L5  ui-presentation (MVP) ────► L4, L3, L2, L7
L4  api / удалённое управление ► L3, L2
L3  сервисы + жизненный цикл ─► L2, L1, L0          (владеет EventBus + DI)
L2  core-domain ──────────────► L1, L0              (чистый; без Fyne и контроллера)
L1  shared-internal ──────────► L0
L0  platform ─────────────────► (только stdlib)
```

> **Обходные пути наверх (по замыслу, не нарушения):**
> - `core/debugapi` (L4) → `AppController` через интерфейс `ControllerFacade`.
> - `ui/configurator/business` (L5) → presentation через интерфейс `UIUpdater`.
> - Интерфейс `PresetLite` из `core/template` живёт в `core/state`, чтобы разорвать цикл.
> - Уведомления L3 → L6/L5 идут через EventBus и колбэки UIService.

---

## 3. Правила слоёв и известные нарушения

Единственное правило (импорты идут вниз; вверх — только через интерфейс или
колбэк) по большей части соблюдается: у `internal/platform`, `internal/traffic`,
`internal/lxdclient` и `api` нет импортов вверх; `business` никогда не импортирует
Fyne; `debugapi` использует фасад. [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) кодифицировал слои именно для того,
чтобы немногочисленные реальные нарушения стали видимыми и отслеживаемыми;
чистка [SPEC 094](../SPECS/094-F-C-SUBSCRIPTION_PARSER_PARITY/SPEC.md)–099 затем закрыла V1 и V3.

| # | Нарушение | Где | Статус | Задуманное исправление |
|---|-----------|----------|--------|--------------|
| V1 | Виджетный пакет L7 импортирует `singbox-launcher/core`, чтобы добраться до `UIService.WizardWindow` ради подъёма фокуса. | `ui/components/click_redirect.go` → `core` | **Исправлено** (чистка [SPEC 094](../SPECS/094-F-C-SUBSCRIPTION_PARSER_PARITY/SPEC.md)–099, `ce8048e`) | Сделано: `ClickRedirect` теперь принимает `*uiservice.UIService` — листовой пакет — вместо целого `*core.AppController`. `ui/components` больше не импортирует `core` вовсе, и это заодно сократило транзитивные внутренние зависимости `ui/traffic` с 20 до 8, сделав задокументированную изоляцию от `AppController` фактической. |
| V2 | Корневая главная вкладка (L6) тянется вбок и вниз, в пакет конфигуратора и его модели. | `ui/core_dashboard_tab.go` → `ui/configurator` + `ui/configurator/models` | **Открыто** (намеренный «запуск визарда с дашборда»; слишком широко). Проверка ID и смена сохранённого состояния уже в `core/state` и `core/saved_states.go`. | Сузить до точки входа-лаунчера. ([SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) P6) |
| V3 | Фоллбэк `GetController()` собирает полусобранный `AppController`, расходящийся с `NewAppController`, создавая два пути конструирования. | `core/controller.go` `GetController()` | **Исправлено** (фоллбэка больше нет) | Сделано: `GetController()` теперь просто возвращает синглтон (nil до конструирования), `NewAppController` в `main()` — единственный путь конструирования, а `GetControllerOrPanic()` закрывает вызовы, которые без него не могут продолжаться. Вторая половина ADR-070-7 — *извлечение полей и блокировок* — остаётся отложенной (§10.2). |
| V4 | Легаси `State.CustomRules`/`DNSOptions` и канонические `State.Rules`/`DNS` держатся как **параллельные источники истины** внутри доменного слоя (нарушение слоистости истины, а не границы пакета). | хелперы load/sync в `core/state` | **Открыто** (отложено; см. ADR-070-2) | Сделать канонические `Rules`/`DNS` единственной хранимой истиной; легаси-представления выводить по требованию в слое UI/business. |
| V5 | `StateChanged` и `ConfigBuilt` публикуются из L3/L5, но у них **ноль подписчиков на EventBus**, тогда как `VpnStateChanged` использует **и** EventBus, **и** легаси-колбэк UIService (`UpdateCoreStatusFunc`) — двойная разводка на границе L3/L6. | `core/services/state_service.go`, `core/rebuild.go`, `presenter_save.go` (издатели); подписчиков нет | **Открыто** (отложено; см. ADR-070-3, [SPEC 047](../SPECS/047-F-C-TYPED_EVENT_BUS/SPEC.md) фаза 6) | Подписать `ConfigBuilt`/`StateChanged` в дашборде и вывести из обращения параллельные колбэки. |

> CI-проверка графа импортов, обеспечивающая правило L*n* → L*≤n*, **запланирована**
> (ADR-070-1), но пока не реализована.

---

## 4. Система событий

### 4.1 EventBus (`core/events`)

В лаунчере есть небольшая типизированная **синхронная** шина событий, введённая в [SPEC 047](../SPECS/047-F-C-TYPED_EVENT_BUS/SPEC.md).

- **Типизированная.** Каждое событие — `events.Event{Kind EventKind, Payload any}`.
  Тип payload фиксирован для каждого kind (`StateChangedPayload`,
  `ConfigBuiltPayload`, `VpnStateChangedPayload` в `payloads.go`).
- **Синхронная.** `Publish` вызывает `Handler` каждого подписчика **в вызывающей
  горутине**, по порядку. Обработчики обязаны быть дешёвыми и не блокировать
  (никакой сети и I/O).
- **Изолированная от паник.** Паникующий обработчик восстанавливается и не может
  уронить издателя или соседние обработчики.
- **`Subscribe` возвращает замыкание `Cancel`** (идемпотентное) и потокобезопасен;
  карта обработчиков защищена `RWMutex`.
- Конкретная реализация — `MemoryBus` (`memory_bus.go`); единственным экземпляром
  владеет `AppController` (`ac.EventBus`).

```go
// использование
cancel := bus.Subscribe(events.VpnStateChanged, func(ev events.Event) {
    p := ev.Payload.(events.VpnStateChangedPayload)
    // дешёвая отправка обновления UI …
})
defer cancel()

bus.Publish(events.Event{Kind: events.ConfigBuilt, Payload: events.ConfigBuiltPayload{OK: true}})
```

> **Чистка стадии A ([SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md), сделано).** Поверхность шины урезана до тех kind'ов,
> у которых есть реальный производитель или потребитель. Удалены: мёртвые
> `EventKind` `SubscriptionUpdated`, `AutoUpdateStatus`, `PowerResume` и подписчик
> `ProxyActiveChanged` (у него не было издателя); плюс неиспользуемый метод
> интерфейса `Bus.SubscribeAll` и его срез «всех» подписчиков в `MemoryBus`.
> `events.go` теперь определяет **ровно три** kind'а.

### 4.2 Живой каталог событий

| Событие | Payload | Издатель(и) | Подписчик(и) | Статус |
|-------|---------|--------------|---------------|--------|
| **VpnStateChanged** | `VpnStateChangedPayload` | `core/controller.go` (на переходе running-флага в `RunningState.Set`) | `core/auto_update.go` (повтор для упавших источников), `ui/app.go` (обновление иконки вкладки через `fyne.Do`) | **Подключено** — но доставляется дважды: ещё и через легаси-колбэк `UpdateCoreStatusFunc`. |
| **ConfigBuilt** | `ConfigBuiltPayload{OK bool}` | `core/rebuild.go` (OK=false при провале проверки; OK=true при успешной записи и валидации) | **нет** | **Мёртвая подписка** — публикуется, но через шину не потребляется. UI статуса конфига пока управляется колбэком `UpdateConfigStatusFunc`. |
| **StateChanged** | `StateChangedPayload` | `core/services/state_service.go` (мутации dirty-маркеров), `ui/configurator/presentation/presenter_save.go` (на Save в конфигураторе) | **нет** | **Мёртвая подписка** — публикуется, но через шину не потребляется. |

### 4.3 Легаси-колбэки UIService (всё ещё в ходу)

Параллельно с шиной `core/uiservice` держит набор полей-колбэков, на которые UI
вешает обработчики. Они старше EventBus и остаются основным механизмом для
нескольких сигналов:

| Колбэк | Роль | Направление миграции |
|----------|------|---------------------|
| `UpdateCoreStatusFunc` | Обновление UI по состоянию VPN (состояния кнопок Start/Stop/Restart) | Параллелен `VpnStateChanged`. Вывести из обращения в пользу подписки на шину. |
| `UpdateConfigStatusFunc` | Метка статуса конфига / гейтинг кнопки Update / dirty-маркеры | Заменить подпиской на `ConfigBuilt` в дашборде ядра. |
| `UpdateParserProgressFunc` / `ShowSubsResultFunc` | Многошаговый прогресс подписок + финальный тост | **Оставить** — многошаговый прогресс; позже может стать типизированным событием прогресса (низкий приоритет). |
| `RefreshAPIFunc` / `ResetAPIStateFunc` / `AutoPingAfterConnectFunc` | Разводка refresh/reset/auto-ping для Clash API | **Оставить** — вне scope чистки событий [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md). |

> **Направление миграции (ADR-070-3).** Цель: `VpnStateChanged`, `ConfigBuilt` и
> `StateChanged` доставляются **исключительно** через EventBus, а
> `UpdateCoreStatusFunc`/`UpdateConfigStatusFunc` удалены. Эта консолидация —
> **[SPEC 047](../SPECS/047-F-C-TYPED_EVENT_BUS/SPEC.md) фаза 6 / [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) P5** — **ещё не сделана**; описанная выше двойная
> разводка и есть текущая реальность. Вызовы публикации `ConfigBuilt`/`StateChanged`
> сохранены (а не удалены) именно для того, чтобы подписчиков можно было подключить
> без перекладки издателей.

### 4.4 Реестр окон Configurator ([SPEC 178](../SPECS/178-F-C-PARALLEL_TARGET_WINDOWS/SPEC.md))

`UIService` держит открытые окна Configurator в реестре с ключом по таргету
(`TargetSpec.WizardWindowKey()`: `local` или `machine:<id>`), одно окно на таргет,
вместо единственного поля `WizardWindow`. `ShowConfigWizard` / `ShowConfigWizardForMachine`
выводят на передний план окно *своего* таргета или открывают новое рядом с остальными;
в заголовке окна — таргет (`Config Wizard — Local` / `Config Wizard — <имя машины>`),
а закрытие окна снимает только его собственный ключ. У каждой записи свои
`FocusChildWindows` (View / Outbound Edit / диалоги правил принадлежат этому Configurator).
Потребители задают конкретный вопрос: оверлей кликов главного окна показывается, пока
`WizardWindowCount() > 0`, и поднимает `AnyWizardWindow()` (сначала локальное); диалог
прав TUN блокирует «Switch to proxy mode», только пока `LocalWizardOpen()`. Любой доступ
к реестру — только из UI-потока.

Корень состояния tailnet для машины (`TargetSpec.TailscaleStateDir`) больше не глобальная
переменная пакета, выставляемая при открытии окна: `ParseAndPreview` копирует его из
`model.Target` окна в поле только для сборки `ParserConfig.TailscaleRemoteStateDirRoot`
(`json:"-"`), а `GenerateOutboundsFromParserConfig` передаёт его в
`EmitNodeJSONsFor`. Локальные сборки (локальное окно, пересборка вне Configurator) его
никогда не ставят, так что путь машины не может попасть в локальный `config.json`.
Превью в окне (вкладка JSON источника, копия папки, Add server) берут тот же корень через
`wizardbusiness.TailscaleRemoteRootOf(model)`.

То же правило распространяется на остальные входы сборки, принадлежащие машине ([SPEC 186](../SPECS/186-B-C-REMOTE_BUILD_TARGET_INPUTS/SPEC.md));
они едут в поле только для сборки `ParserConfig.BuildTarget`
(`wizardbusiness.BuildTargetOf(model)`, nil для Local): гейт узлов берёт ОС машины и
версию ядра из паспорта её демона вместо проб лаунчера (build-теги машины неизвестны,
поэтому гейт по тегам и проба цепочек к ней не применяются), а `@vars` в опциях
направлений разрешаются из Settings машины (`config.BuildVarSubstituterFor`). Пресеты
шаблона фильтруются по ОС таргета: `TemplateData.Presets` хранит выборку под ОС лаунчера,
`TemplateData.ForTarget(target)` выбирает заново из `AllPresets`, и модель вызывает его
после каждой смены `Target` (`WizardModel.SyncTemplateToTarget`).

Окна профайлера трафика (локальный синглтон + по одному на машину) так же ставят таргет
в заголовок (`WindowDeps.Subject` → `FormatRecordingTitle(subject, session)`), в том
числе во время записи.

---

## 5. Модель состояния

### 5.1 Текущая модель состояния: канон v10 + легаси-представление только на Load

`core/state.State` (`state.go`) несёт канонические данные и набор легаси-полей.

- **Канонические поля:** `Sources[]` (юнион по `kind`: server / chain / auto /
  folder / subscription, с материализованными `nodes[]`; типы — в `sources_v7.go`),
  `Directions[]`, `Rules[]` (kind = preset / inline / srs), `Vars`, `DNS`
  (`servers[]` / `rules[]` с дискриминатором kind), `WarpAccounts` и поля meta.
  Это единственный источник истины.
- **Save** (`save.go`) сериализует только канонические поля через `marshalDisk`:
  `meta.version = 10`, `meta.schema.name = sources_v10`. Save не читает ни одного
  легаси-поля; обратного синка из легаси-представления в канонические поля нет.
  Любая мутация идёт в канонические поля.
- **Load** (`load_router.go`) один раз читает версию схемы (`sniffSchema`) и
  направляет файл. v8 и новее — в `parseV8` (`disk_v8.go`;
  `disk_v8_flat_identity.go` поднимает плоские ключи идентичности подписки в
  источник). v7 — через `migrateV7DocToV8`, затем `parseV8`. v2–v6 — через
  легаси-парсеры (`load_v6.go`, `load_v5.go`, `load_v2_v3_v4.go`) и миграции к
  текущей форме. Перед миграцией файла v2–v6 или v7 Load пишет рядом его копию
  (`<path>.v6.bak`, `<path>.v7.bak`). Каждый парсер заканчивается
  `syncLegacyFromCanonical` (`sync_to_legacy.go`) и `normalizeNilSlices`
  (`load_normalize.go`).
- **`ParserConfig`** — read-only проекция, которая строится один раз на Load:
  `syncLegacyFromCanonical` переводит `Sources[i]` в `ParserConfig.Proxies[i]` один
  к одному и копирует `Directions` в `ParserConfig.Outbounds`. Её читают
  build-пути, которые перечитывают состояние с диска (`loadParserConfigForUpdate` в
  `core/config_service.go`, `core/rebuild_snapshot.go`). После мутации `Sources` в
  памяти проекция того же экземпляра устаревает, поэтому мутирующий код её не
  читает.
- **Легаси-поля правил и DNS.** `CustomRules` выводится из `Rules` на Load
  (`legacyCustomRulesFromV6`, `RebuildLegacyRuleView` в `load_v6.go`); вне
  `core/state` его читают только счётчики (`main.go`, `ui/core_dashboard_tab.go`).
  `DNSOptions`, `SelectableRuleStates` и `RulesLibraryMerged` заполняются только при
  разборе файла v2–v5. Для такого файла `deriveV6FromLegacy` (`load_v5.go`)
  заполняет пустые `Rules`/`DNS` из `CustomRules`/`DNSOptions`, и следующий Save
  сохраняет правила и DNS пользователя.
- **Гейт схемы** (`schema_gate.go`). `SchemaVersionOfFile` / `SchemaVersionOfBytes`
  читают мажор схемы без Load. Пути Debug API, которые копируют состояние между
  машинами или частично правят правила и DNS удалённой машины, отказывают файлу с
  мажором новее `SchemaMajor` (`SchemaMismatchError`); файл с мажором ниже
  проходит миграцию.

### 5.2 Оставшиеся легаси-поля (ADR-070-2)

Путь записи один. Двойное состояние осталось только в памяти: `State` всё ещё несёт
`ParserConfig`, `CustomRules`, `DNSOptions`, `SelectableRuleStates` и
`RulesLibraryMerged` (нарушение слоистости **V4** выше).

Цель ADR-070-2:

- легаси-представления становятся проекциями, которые вычисляют их читатели, а не
  полями `State`;
- перевод из легаси-полей остаётся только шагом миграции для файлов v2–v5;
- `deriveV6FromLegacy`, `legacyCustomRulesFromV6` и легаси-поля удаляются.

Работа отложена в [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) P6 (см. §10): нужна проверка save и load вкладок Rules,
DNS и источников на живом GUI.

### 5.3 Миграция схемы на диске

`Load` разбирает любую дисковую форму v2..v10 и нормализует вперёд к каноническому
`State` в памяти; `Save` всегда пишет v10. Определение схемы направляет в парсеры
по версиям (`load_router.go` → `parseV8` в `disk_v8.go` для v8+, `migrateV7DocToV8`,
`load_v6.go` / `load_v5.go` / `load_v2_v3_v4.go`), каждый из которых заканчивается
`syncLegacyFromCanonical` и `normalizeNilSlices` (`load_normalize.go`). Полная
схема — в [WIZARD_STATE.ru.md](WIZARD_STATE.ru.md).

---

## 6. Потоки данных

У лаунчера два ведущих потока: **приём** (подписка → узлы → состояние → конфиг) и
**правка в UI** (визард → состояние → пересборка). Оба сходятся на едином писателе
конфига. Взгляд со стороны хранения, с диаграммами, — в
[DATA_FLOW.ru.md](DATA_FLOW.ru.md).

### 6.0 Поток узла: три стадии от текста к телу ([SPEC 131](../SPECS/131-F-C-UNIFIED_NODE_PIPELINE/SPEC.md))

В каком бы виде узел ни пришёл — ссылка, написанный руками JSON-объект, тело
подписки, `.conf` WireGuard, запись бэкапа или правка в форме, — его **тело**
получается ровно одной последовательностью:

```
text ──▶ 1. mapper ──▶ 2. sanitizer ──▶ 3. emitter ──▶ state.Node{Body, Warnings[]}
         (dialect)     (registry rules)   (table)                    │
                                                                     ▼  build
                                                      core/platform gate ──▶ config.json
```

1. **Маппер** (`core/config/linkmap`, работает по таблицам
   `contract/registry/**/mappers.*`) переводит диалект в каноническую форму sing-box:
   `sni`→`tls.server_name`, `?ed=N`→`max_early_data`, Xray
   `streamSettings.*`→`transport.*`. **Какое** значение идёт **куда**, объявляет
   реестр, а не код на Go: в движке нет ни одного имени схемы или протокола, потому что
   каждое такое имя было бы второй копией правила, которое уже есть в данных. О
   *значениях* он ничего не решает; отказывает он только в двух случаях: «форма не
   распознана» и «синтаксис не разбирается». Архитектура —
   `contract/docs/MAPPER_ENGINE.md`.
2. **Санитайзер** (`core/config/nodeflow.Sanitize`) применяет правила
   `contract/registry/**` — тип, enum, формат, запреты по схемам, конфликты,
   неизвестные ключи. Всё удалённое или приведённое даёт предупреждение `{code, path}`.
   Код не знает ни одного протокола по имени; любое различие схем — это данные.
3. **Эмиттер** (`core/config/nodeflow.Emit`) идёт по порядку полей реестра и
   пишет то, что оставил санитайзер. Ни ветвления по схемам, ни type assert'ов —
   значения уже приведены.

`core/config.materializeBody` — единственный вход в эту последовательность, и
`state.Node.Body` записывается только из её результата.

Отсюда следуют два свойства, и оба несущие:

- **Значение, на котором ядро падает, не может попасть в тело.** sing-box отвергает
  `config.json` *целиком* из-за одного плохого поля, так что один плохой узел из
  подписки на 500 узлов иначе оставил бы пользователя вовсе без VPN.
  `TestCorpusBodiesPassSingboxCheck` это проверяет: собирает все случаи корпуса
  в один конфиг и прогоняет `check` закреплённого ядра.
- **Тело заморожено, ядро — нет.** Тело несёт поля того ядра, под которое было
  записано, поэтому гейт по версии и платформе (`nodeflow.GateForCore`, по
  `min_core`/`platform` в реестре) работает во время *сборки* и опускает ключи,
  которых целевое ядро не знает. Узел остаётся; сужается только рантайм, поэтому
  ⚠ не ставится. Гейт уровня узла — другой класс: он выбрасывает весь узел до
  эмиссии. Он тоже табличный (`nodeflow.NodeCoreRefusal`): тело протокола, поле или
  форма диапазона (`range_form`), объявившие `on_core_unsupported: drop_node`,
  называют своё требование (`build_tag`/`min_core`) и код; прикладной слой лишь
  поставляет build-теги ядра (`config.CoreBuildTagsProbe`, из `sing-box version`) и
  версию. Выброшенные узлы уходят как `OutboundGenerationResult.CoreSkips` в отчёт
  сборки (`core_unsupported`). У цепочек свой гейт (`ChainSupportProbe`).

[SPEC 142](../SPECS/142-F-C-REGISTRY_LOCAL_RULES_PURGE) убрала из Go последние написанные руками правила по схемам о полях узла;
каждое такое правило теперь — данные реестра, которые читает тот же трёхстадийный
движок, а `TestRegistryCodeRefsResolve` (`core/config/registry_refs_test.go`)
следит, чтобы собственные указатели реестра на код (`refs.go`, `impl`/`go`/`note`)
не устаревали: на любой правке `.go` он роняет задачу Contract CI, если упомянутого
файла или идентификатора больше нет. Из этой работы вышли два атрибута и два примитива,
работающие после обхода:

- **Роль поля** (`role: credential | private_key`, только поля верхнего уровня
  тела) — `registry.FieldWithRole` находит секрет учётной записи узла
  (слот UUID/password/username) и поле приватного ключа по роли, а не по таблице
  на схему, так что вход ссылкой и вход JSON сходятся в том, что кладётся в слот
  userinfo и какие ссылки требуют подтверждения «содержит приватный ключ».
- **Поле допустимо в теле** — `registry.Registry.FieldAllowedOn` отвечает на вопрос
  «оставил бы санитайзер это поле в этом готовом теле» (гейт схемы плюс каждое
  отношение `conflicts` с его `when`/`unless_set`). Код, пишущий поля после
  санитайзера, — глобальные анти-DPI преобразования TLS при сборке
  (`core/build/tls_transforms.go`), — спрашивает его для каждого узла, поэтому MASQUE на
  `vhttp: h3` не получает фрагментацию TLS (контракт 1.1.64).
- **Поля, уступающие полю, которое пишет сборка** — `registry.Registry.YieldsTo`
  отвечает на тот же вопрос с другой стороны: какие поля готового тела санитайзер
  выбросил бы по отношению `conflicts {with}`, если бы управляемый сосед `with`
  был на месте во время обхода. `detour` пишет сборка после санитайзера
  (`ApplyCanonicalNodeLinks` → `resolveCanonicalDetour`), поэтому сразу после его
  установки `yieldToBuildDetour` выбрасывает уступающие поля с кодом отношения в
  отчёт сборки — `listen_port` у WireGuard уступает `detour`
  (`detour_with_listen_port`), `tls.fragment` тоже (`detour_with_tls_fragment`,
  контракт 1.1.84); сам detour остаётся (fail-closed). Имён схем в коде
  нет (контракт 1.1.65). Материализованный узел эмитится из своего замороженного
  `EmitBody`, так что само удаление происходит там, где `detour` встречается с телом, —
  `stampTagAndDetour` → `yieldBodyToDetour`, — одинаково для Направлений и владельцев
  цепочек (цепочки пишут это в лог через `yieldChainDetour`).
  Во время обхода санитайзера управляемое поле для отношений считается отсутствующим:
  `detour`, пришедший во входе, до ядра не доходит и не должен выбрасывать соседа.
- **`requires[].set`** — недостающий обязательный сосед *материализуется* (с
  кодом предупреждения), а не выбрасывается само поле, и **`coerce_when`** —
  уже валидное значение поля заменяется при условии (тоже с кодом).
  Оба оцениваются на готовом теле после обычного обхода санитайзера
  (`deferred`, режим `final`); так REALITY↔uTLS стало одним правилом реестра, а не
  заплаткой во время сборки (родственник `nodeflow.NodeCoreRefusal` для
  значений). Тела, которые сборка не прогоняет через санитайзер, — замороженные тела
  состояния, ручной `config_json`, — всё равно получают эти два как починки через
  `nodeflow.Repairs`, а код уходит в лог вместо сохранённого предупреждения.

Контракт 1.1.123 ([SPEC 168](../SPECS/168-F-C-NODE_FORMS/SPEC.md)) делает `form` единственным источником любой формы
узла. Схема подключает общую секцию, ставя `form` на своё поле-ссылку
(`server`/`server_port` → `dialer.common`, `tls`, `transport`); поля
`tls.json` и вариантов `transports.json` несут свой `form`, за вычетом
`forbidden_for` схемы и `exclude_fields` / `exclude_variants` поля-ссылки.
Дискриминатор транспорта становится селектором, поля варианта видны только для своего
варианта, массив объектов правится как его элемент `[0]` (`peers.0.address`),
значения `form.fixed` пишутся всегда и никогда не рисуются (`tls.enabled` у Hysteria2,
Trojan, naive, masque), а `form.implies` дописывает сопутствующие ключи
(`tls.utls.enabled` вместе с отпечатком). `registry.FormFields` перечисляет рисуемые
поля; со стороны UI — одна модель (`ui/configurator/business/node_form_model.go`,
подписи по пути в теле — в `node_form_labels.go`) и одно представление
(`ui/configurator/dialogs/node_form_view.go`), общие для Add server и окна узла
(`tabs/source_form_edit.go`). Форма отдаёт тело, уже прошедшее санитайзер и
эмиттер, поэтому значения реестра по умолчанию (`allowed_ips` WireGuard, MTU
AmneziaWG) лежат в сохранённом теле.

Контракт 1.1.122 ([SPEC 167](../SPECS/167-F-C-OPENCONNECT_FORM/SPEC.md)) добавил три примитива реестра для протоколов, у которых
конфиг ядра большой и в основном проходит насквозь (OpenConnect). **Wildcard
`*`** — запись `"*"` в `fields` объекта (указанная в `order`) пропускает через этот
объект ключи, которых реестр не описывает, нетронутыми и без `unknown_key`, а
описанные сохраняют свои правила. Он не наследуется: `*` в корне тела оставляет
описанный объект `tls` строгим, и нестрогому `tls` нужен свой `*` в `tls.fields`.
Позиция `*` в `order` — место эмиссии сквозных ключей (по алфавиту). Он
заменил `fields_unchecked`, который был ровно `order: ["*"]`; санитайзер
и эмиттер лишились веток `FieldsUnchecked`. **Атрибут `form`**
(`form { block, visible_when, required, required_unless, min, max }` на поле,
`form { blocks[], choices[] }` на теле, грузится
`core/config/registry/form.go`) читают только формы узлов; санитайзер,
эмиттер, гейт и маппер его не видят, и поле, скрытое формой, из тела не удаляется.
**Роль `variant`** называет единственное поле, значение которого становится второй
частью метки узла после `transport` и `vhttp` (`openconnect·fortinet`).
`server`/`server_port` материализуются в тело (`core/config/node_materialize.go`),
только если схема их описывает.

Предупреждения — производные данные, их можно пересчитать из `origin.raw`, — и хранятся
они только затем, чтобы UI рисовал ⚠ без повторного разбора. `nil` значит «не
считали», пустой список — «посчитали, чисто»; одноразовый проход при загрузке
переводит первое во второе у узлов, сохранённых до появления конвейера.

### 6.1 Приём → состояние → сборка → config.json → запуск

Кратко: UI или авто-обновление запускает
`config_service.UpdateConfigFromSubscriptions` → загрузка тела подписки (HTTP GET с
HWID/UA-заголовками, максимум 10 МБ) → декодирование base64 →
`ClassifySubscriptionBody` выбирает одну из трёх ветвей: список URI, JSON-массив
Xray или тело sing-box JSON ([SPEC 094](../SPECS/094-F-C-SUBSCRIPTION_PARSER_PARITY/SPEC.md)). Затем префикс/постфикс/маска тегов,
skip-фильтр и дедупликация → `[]ParsedNode`.

Импортированные `selector`/`urltest` становятся **узлами** схемы `group`
(`configtypes.SchemeGroup`) в том же списке, что и обычные узлы. Привилегий у них
нет: они не попадают во вкладку Направлений визарда, правила маршрутизации на них не
ссылаются, состав не редактируется пользователем — эта вкладка остаётся за
собственными **каналами** лаунчера, которые и управляют маршрутизацией.

Внутри одного источника узлы дедуплицируются по подписи содержимого ([SPEC 094](../SPECS/094-F-C-SUBSCRIPTION_PARSER_PARITY/SPEC.md) D3)
**до** назначения тегов, иначе `MakeTagUnique` выдал бы дубликату тег с `…-2`
первым. Ключ — `config.LegacyNodeIdentityHash`: sha256 по эмитированному JSON
outbound'а с удалёнными `tag` и `detour` и отсортированными ключами. Эмиттер живёт
в `config`, а парсер — в `subscription`, поэтому зависимость инжектится сверху вниз
через `subscription.LegacyNodeIdentityHashFunc` (разводка в `core/controller.go`):
прямой вызов замкнул бы цикл импортов. Хеш — только ключ дедупа в одном разборе;
идентичность узла — его тег.

Дальше: `state.MergeSubscriptionNodes` вливает узлы в `nodes[]` источника (неудачный
fetch их не трогает; тел подписок на диске нет — кэш это и есть материализованные
узлы), `state.Save`, проверочная генерация JSON outbound'ов для отчёта сборки, затем
**сборка** — `rebuild.RebuildConfigIfDirty` (единственный писатель `config.json`)
эмитит outbound'ы из `nodes[]` без сети (`buildSnapshotFromState`), собирает
`BuildContext` и вызывает чистую `build.BuildConfig`, после чего конфиг атомарно
пишется на диск. При запуске
(`ProcessService.Start`) сначала отрабатывает пред-стартовый хук пересборки, потом
поднимается sing-box с горутиной `Monitor`, публикуется `VpnStateChanged`.

### 6.2 Правка в UI → состояние → пересборка

Пользователь правит `WizardModel` (Sources / GlobalOutbounds / Rules / DNS) во
вкладках конфигуратора → на Save презентер синхронизирует GUI → модель
(`ReconcileRuleOrder`, `EmitStateRulesInAxisOrder`, `SyncDNSByOrderToState`) →
`presenter_save` валидирует → `state.Save` (v10) → публикация `StateChanged` и
авто-`RebuildConfigIfDirty` → диалог успеха. Следующий Start переприменяет всё
через пред-стартовый хук пересборки.

### 6.2.1 config.json → детали узла в UI ([SPEC 095](../SPECS/095-F-C-NODE_SUBTITLE_AND_INFO/SPEC.md))

Список серверов питается `api.ProxyInfo` из Clash API, который несёт только `Name`,
`ClashType`, `Delay` и `Traffic` — ни транспорта, ни TLS, ни принадлежности к
группе. Поэтому всё, что UI показывает сверх тега и задержки, приходит из
сгенерированного `config.json`, прочитанного обратно через
`ui/configurator/business.LoadConfigNodes` → `ConfigNodes.Lookup(tag)`.

Это обратное чтение питает подзаголовок строки (`vless·tcp·Reality+Vision`), значок
режима группы (`⚖️ [37]` для `mode: round_robin`, иначе `🎯 [11]`) и окно Info. Тег,
отсутствующий в конфиге, — не ошибка: Clash API может сообщить об узле из конфига,
который с тех пор пересобрали, и UI просто опускает деталь.

Вкладке Preview у источника те же детали нужны **до** того, как конфиг вообще
появится: подписка только что разобрана и ещё не сохранена. Поэтому она читает
напрямую из `ParsedNode` через параллельную пару файлов
(`ui/configurator/tabs/preview_node_subtitle.go`, `preview_node_info.go`).

### 6.3 Инвариант единственного писателя (ADR-070-4)

> **У `config.json` ровно один писатель: `rebuild.RebuildConfigIfDirty`.**
> Проверено в коде: `RebuildConfigIfDirty` — единственная функция, вызывающая
> `atomicWriteConfig(ac.FileService.ConfigPath, …)`. `Start()` пересобирает перед
> запуском sing-box (пред-стартовый хук); `Update()` авто-пересобирает при успешном
> обновлении кеша; `RebuildConfigIfDirty` пропускает работу, когда всё чисто и
> пересборка не форсирована. Ни `Start`, ни `Update` не пишут `config.json` напрямую.
> Инвариант предотвращает регрессии «старый конфиг на старте» и является якорем
> машины состояний Start/Build/Save.

---

## 7. Build-пайплайн конфига

Пайплайн сборки — **чистый резолвер-пайплайн** (ADR-070-5): нечистые заботы
(сетевые запросы, I/O состояния, сигналы в UI) живут в `config_service`/`services`,
а собственно сборка JSON — чистая функция над явным `BuildContext`.

```
state.json (материализованные nodes[])  +  wizard_template.json
            │
            ▼
config_service.buildContextFromState
            │   собирает BuildContext{Template, Vars, Cache, DNS, Route, Preset}
            ▼
build.BuildConfig  (чистая)
            │
            ├─► sanitizeOutboundGraph  (финальный проход по графу зависимостей)
            │      один обход ВСЕХ видов рёбер (member группы / detour / позиция
            │      цепочки): висячие ссылки, кольца через рёбра разных видов,
            │      инварианты цепочек («вложенная цепочка только позицией 0») —
            │      деградировать один элемент с warning, а не отдать ядру конфиг,
            │      который оно отвергнет целиком
            │
            ├─► BuildOutboundsSection / BuildEndpointsSection
            │      (потребляют BuildContext.Cache = вывод GenerateOutboundsFromParserConfig)
            │
            ├─► MergeDNSSection → MergePresetsIntoDNS → ResolveDNS (чистая)
            │      обход state.DNS по kind (template / preset / user),
            │      навешивание метаданных (Source / Required / Locked / Active / Enabled);
            │      шаблонные серверы — из каталога (SPEC 173, ниже): сервер каталога
            │      эмитится, только если в state.DNS.Servers есть его запись kind=template
            │      (required — всегда)
            │
            └─► MergeRouteSection → MergePresetsIntoRoute → ResolveRoute (чистая)
                   обход state.Rules по kind (preset / inline / srs),
                   ExpandPreset на каждую preset-ссылку (подстановка @vars, вычисление
                   if/if_or, префиксы тегов, чистка висячих ссылок rule_set)
            │
            ▼
конкатенация финального JSON → atomicWriteConfig(config.json)
```

**Шаблонные DNS-серверы — каталог → список → сборка ([SPEC 173](../SPECS/173-F-C-DNS_TEMPLATE_CATALOG/SPEC.md), контракт
1.1.135, D-139).** `dns_options.servers` шаблона — **каталог**, а не список.
`state.SeedDNSTemplateCatalog` (первый шаг `state.ApplyRecordVars`, то есть во всех
точках встречи состояния с шаблоном: загрузка и сохранение Конфигуратора, сборка
из файла, экспорт, импорт, Debug API) засевает список один раз: каждый тег
каталога, которого `state.DNS.TemplateCatalog` ещё не видел, получает запись
`{kind: template, tag, enabled: умолчание шаблона}` (первый посев — это же миграция
состояний до 173), `required`-сервер получает запись обратно всякий раз, когда её
нет, и `TemplateCatalog` выставляется в каталог. Дальше тег каталога без записи
значит «удалён пользователем»: сборка (`ResolveDNS`) его пропускает, reconcile
Конфигуратора (`reconcileDNSServers`, `model.DNSTemplateListed`) строку не
восстанавливает, `syncDNSServersOnly` пишет ровно строки модели. Вкладка DNS
удаляет шаблонные серверы, кроме `required` и удерживаемых ссылкой, и возвращает
их кнопками «Добавить из шаблона» / «Вернуть все шаблонные». **Удерживающие
ссылки** — одна чистая функция `state.DNSServerHolders` (тег → `used_by` словаря
контракта: final, резолвер по умолчанию, DNS-правило списка, `rules[].dns`,
группа, `domain_resolver`, включённый пресет, `required`); её зовут вкладка DNS
(замок Del, «Used by …») и импорт бэкапа. Галка включения на вкладке спрашивает
`state.DNSServerDisableHolders` — тот же перечень без членства в группе: сборка
убирает выключенных из состава группы и опустевшую группу не выпускает, поэтому
участника можно выключить. Бэкап несёт `dns.template_catalog` =
`state.DNS.TemplateCatalog` (то же поле); импорт (`importDNS`, BACKUP.md §9 п. 5)
снимает шаблонную запись приёмника, если её тег есть в каталоге файла, записи в
файле нет и ссылки её не держат (иначе `backup_dns_entry_kept`), сбрасывает висячий
`final` / резолвер по умолчанию (`backup_dns_resolver_reset`) и выключает
ввезённую группу без членов из списка (`backup_dns_group_empty`); файл без
каталога только сливается.

Ключевые свойства:

- **`BuildContext` — это шов.** Всё, что нужно `BuildConfig`, захвачено в структуре
  контекста; сама функция не делает I/O. Инвариант `Preset.ExecDir` (устанавливается
  сборщиком контекста) необходим для разрешения локальных путей SRS.
- **Одно разрешённое представление для UI и сборки.** `ResolveDNS` / `ResolveRoute`
  (и резолвер outbound'ов по записи) — единственный источник истины, потребляемый
  **и** предпросмотром визарда, **и** финальной эмиссией, поэтому предпросмотр
  никогда не расходится с записанным конфигом.
- **`ExpandPreset` единственный в своём роде.** И `ResolveRoute`, и `ResolveDNS`
  вызывают его один раз и потребляют результат; `evalIf` и фильтрация по if живут в
  одном месте (`preset_expand.go`).
- **Генерация JSON outbound'ов** вынесена из монолита в `outbound_validity.go`
  (трёхпроходный алгоритм), `outbound_jsonbuilder.go` (`JSONBuilder`, добавляющий
  поля в порядке вставки вместо хрупкой связки `fmt.Sprintf` + `strings.Join`) и
  `outbound_filter.go`. `JSONBuilder` внедрён **частично** — полный перевод всех
  генераторов протоколов на него отложен (см. §10).
- **Корневые секции без обработчика проходят насквозь.** Секция `config` шаблона без
  своего сборщика (`log`, `certificate`, `experimental`, корневой блок форка `lx`)
  уходит в конфиг как есть, после подстановки `@var` / `#if`. Это единственный канал
  для `lx.masque.idle_timeout` (ядро ≥ lx.13; блок `lx` в шаблоне допустим только
  вместе с таким пином, lx.12 отвергает неизвестный ключ корня). UI для него нет.
  С ядра lx.36 тот же блок несёт `lx.wg.buffers.*` и `lx.wg.connected_socket`
  (Settings → WireGuard, переменные `wg_read_datagram_count`, `wg_send_by_mtu`,
  `wg_connected_socket`; ключ пишется только при значении, отличном от дефолта ядра;
  `wg_read_datagram_count` у удалённой Linux-машины по умолчанию 8,
  контракт 1.1.183; закреплено `TestBundledTemplate_WGBlock`).
  Ключи сна WireGuard лаунчер не пишет ни в какой форме (`route.lx_idle_*`, плоские
  `lx.wg.idle_*` ядер до lx.36, `lx.wg.idle.*`): десктопные сборки ядра собраны без `with_lx_idle_suspend` и отвергают их
  на старте ([SPEC 138](../SPECS/138-F-C-LX_WG_IDLE_KEYS/SPEC.md); закреплено `TestBuildConfigPassesRootLXBlock`).

---

## 7a. Раскладка каталогов данных ([SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md))

До [SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md) каждый путь выводился из одного корня, `FileService.ExecDir =
filepath.Dir(os.Executable())`: на инсталляции только для чтения (NixOS, Guix,
Flatpak, `/opt`) `EnsureDirectories` падал на первом же `MkdirAll`, а на macOS все
данные жили **внутри бандла `.app`**, поэтому замена бандла стирала
пользовательские данные. [SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md) заменяет единый корень тремя ролями,
вычисляемыми один раз и передаваемыми по значению — никогда не пакетной
глобальной переменной и не ленивым перевычислением:

| Роль | Тип | Права | Хранит |
|---|---|---|---|
| **AppDir** | `paths.AppDir` | только чтение | исполняемый файл, поставляемые шаблон и локали (`bin/wizard_template.json`, `bin/wizard_template.version`, `bin/locale/`), поставляемое ядро и компаньоны при бандлинге, `mesa3d/`, маркер `portable.txt` |
| **DataDir** | `paths.DataDir` | чтение-запись | всё состояние и кеши в прежней внутренней раскладке `bin/…` (состояние, снапшоты, профили удалённых машин, `config.json`, скачанные шаблон/локали/ядро, `.srs`, подписки, `settings.json`, `gl-state.json`, `wintun.dll`, `tailscale/`, `daemon/`, `remote-daemons/`) |
| **LogDir** | `paths.LogDir` | чтение-запись | четыре ротируемых лога, `crash.log`, `native-stderr.log` |

Единственная санкционированная запись в AppDir — переключатель Mesa3D на Windows
(`internal/platform/glstate.go` `DisableMesa`/`EnableMesa`): `opengl32.dll` должен
лежать рядом с exe, чтобы его нашёл загрузчик ОС. Кнопки Mesa в Диагностике
скрываются, когда AppDir не проходит проверку записи.

### 7a.1 Пути на каждой платформе

| Платформа | AppDir | DataDir | LogDir |
|---|---|---|---|
| Linux | каталог исполняемого файла | `$XDG_DATA_HOME/singbox-launcher` (по умолчанию `~/.local/share/singbox-launcher`) | `$XDG_STATE_HOME/singbox-launcher/logs` (по умолчанию `~/.local/state/…`) |
| macOS, запуск из `.app` | `…app/Contents/MacOS` | `~/Library/Application Support/singbox-launcher` | `~/Library/Logs/singbox-launcher` |
| macOS, голый бинарь | каталог исполняемого файла | = AppDir (portable) | `AppDir/logs` |
| Windows | каталог exe | `%LOCALAPPDATA%\singbox-launcher` | `%LOCALAPPDATA%\singbox-launcher\logs` |
| Любая платформа, portable | каталог исполняемого файла | = AppDir | `AppDir/logs` |

Каталог исполняемого файла берётся **после** `filepath.EvalSymlinks` (символьные
ссылки инсталляций Homebrew и `/nix/store`); пустой `%LOCALAPPDATA%` откатывается
на `%USERPROFILE%\AppData\Local`, а если пуст и он — лаунчер уходит в portable,
если AppDir доступен для записи, иначе отказывается стартовать с сообщением,
указывающим на `SINGBOX_LAUNCHER_DATA_DIR`.

### 7a.2 `paths.Resolve` — как выбирается раскладка

`internal/paths` (пакет-лист: только stdlib + `internal/constants`, поэтому его
можно импортировать из `main`, `internal/platform` и любого теста без циклов)
экспортирует:

```go
type AppDir string   // только чтение
type DataDir string  // чтение-запись
type LogDir string    // чтение-запись
type Mode string      // "env" | "portable" | "legacy" | "system"

type Layout struct {
    App, Data, Logs AppDir/DataDir/LogDir
    Mode            Mode
    EnvSource       []string // какие env-переменные сработали, при Mode == "env"
    MarkerIgnored   bool     // portable.txt есть, AppDir не пишется пользователем (SPEC 139)
}

func Resolve(exe string, env func(string) string, goos string, probe func(dir string) bool) (Layout, error)
func AppDirUserWritable(app string, env func(string) string, goos string, probe func(string) bool) bool
func ParseHandoff(value, exe string) (Layout, int, error) // -handoff, SPEC 139
```

`Resolve` выполняется **один раз**, сразу после `flag.Parse()` в `main()`, до открытия
`crash.log` и до `RunGLProbeChild`, а результат передаётся по значению в
`services.NewFileService(layout)` → `AppController`. Побеждает первое сработавшее
правило:

1. **Переменные окружения** `SINGBOX_LAUNCHER_DATA_DIR` / `SINGBOX_LAUNCHER_LOG_DIR`
   (независимо друг от друга) → `ModeEnv`.
2. **`portable.txt`** рядом с исполняемым файлом (содержимое не важно, важно
   наличие) **и AppDir пишется пользователем** → `ModePortable`. Поставляется
   Windows zip-дистрибутивами или создаётся переключателем Portable в приложении
   (§7a.4). Маркер в папке, куда пользователь писать не может, игнорируется
   (`Layout.MarkerIgnored`, WARN при старте, `portable.txt ignored` в строке лога
   и в строке Mode), решают правила 3–4 — на всех ОС: до [SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md) маркер в
   папке только для чтения на Linux ронял старт, как #85.
3. **Обнаружена legacy-раскладка**: `bin/wizard_states/state.json` существует
   рядом с бинарём и AppDir пишется пользователем → `ModeLegacy`, данные
   остаются на месте, ничего не копируется, маркер не пишется.
4. **Платформенный дефолт** из таблицы выше → `ModeSystem`.

**«AppDir пишется пользователем»** (`paths.AppDirUserWritable`, [SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md) §7) —
проба записи **и**, на Windows, AppDir не лежит под `%ProgramFiles%`,
`%ProgramFiles(x86)%`, `%ProgramW6432%` или `%SystemRoot%` (без учёта регистра,
по границе каталога; переменные приходят через `env` резолвера). Одной пробы
мало, раз лаунчер работает с `asInvoker`: в Program Files повышенный экземпляр её
проходит, а обычный — нет, и они выбрали бы разные DataDir. Предикатом
пользуется всё, что выбирает раскладку: правила 2–3, Windows-фоллбэк без
`LOCALAPPDATA`, `SystemDefault` (план очистки, цель переключателя Portable) и
блокировка переключателя Portable.

**`-handoff`.** Экземпляр, перезапущенный с правами администратора, раскладку не
вычисляет: получает родительскую флагом `-handoff=<pid>|<mode>|<data>|<logs>`
(`Layout.Handoff` / `paths.ParseHandoff`; App — каталог своего exe). На окружение
сессии под `runas` не рассчитываем — повышение может пойти под другой учётной
записью, у которой свой `%LOCALAPPDATA%`. PID разбирается первым; DataDir и
LogDir должны быть существующими каталогами. Невалидное значение — строка в
stderr и обычный `Resolve`, но родителя с валидным PID всё равно ждём.

Правила 2 и 3 **отключены при запуске из бандла `.app` на macOS**
(`paths.IsAppBundle`): маркер некому положить рядом с бандлом, да и карантин
Gatekeeper всё равно его перемещает. Голый бинарь на macOS следует тем же
правилам, что и Linux. Проверка записи (`paths.ProbeWritable`) создаёт и удаляет
`AppDir/.write-probe-<pid>` — биты прав и ACL Windows оба лгут, доверять можно
только реальной записи.

Выбранная раскладка логируется первой строкой каждого запуска
(`Layout.LogLine()`): `layout: mode=<mode> app=<path> data=<path> logs=<path>`
(и `, portable.txt ignored`, если маркер игнорирован); в той же строке WARN —
`elevated=yes|no`.

### 7a.3 Двухуровневое чтение поставляемого и скачанного

Шаблон, локали и ядро **читаются** по цепочке `DataDir → AppDir`; **записи**
(скачивания) всегда идут в DataDir. `EnsureDirectories(Layout)` создаёт только
доступную для записи сторону (`Data/bin`, `Data/bin/rule-sets`, `Logs`) — AppDir
никогда не трогается.

- **Шаблон.** `core/template.ResolveTemplate(Layout)` — единственное правило,
  используемое во всех местах чтения. У порядка «по расположению» есть одно
  намеренное исключение: если `wizard_template.json` в AppDir несёт маркер версии
  (`wizard_template.version`), равный `constants.AppVersion`, **и** штамп DataDir
  (`LastTemplateLauncherVersion` в `settings.json`) пуст или старее, побеждает
  AppDir — свежий поставляемый шаблон обходит устаревший скачанный после
  обновления, без сетевого запроса. Иначе порядок — DataDir → AppDir. Когда
  побеждает поставляемый шаблон, устаревшая скачанная копия в DataDir
  **удаляется**; пропуск этого шага замкнул бы правило обратно на устаревший
  файл при следующем чтении штампа (см. §11, пункт b). `template.ReadTemplateMarker`
  читает маркер только из AppDir.
- **Ядро.** `internal/platform.ResolveSingboxExecPath` обходит
  `SINGBOX_LAUNCHER_CORE` (явное переопределение) → `<DataDir>/bin/sing-box` →
  `<AppDir>/bin/sing-box` → `PATH`, в этом порядке, **на любой платформе** —
  DataDir всегда побеждает более новое поставляемое ядро, потому что именно там
  живут вручную положенные dev-сборки. Когда найдены оба, проигравший
  логируется как `shadowed`. `PATH` теперь ищется **последним** (раньше —
  первым на Linux, `internal/platform/singbox_exec_path_linux.go`, теперь
  удалено — резолвер унифицирован между платформами): лаунчеру нужен форк
  `sing-box-lx` (XHTTP, AWG), а пакетный `sing-box` из дистрибутива почти
  никогда им не является.
- **Компаньоны** (`wintun.dll`, `libcronet.*`) разрешаются из каталога
  **выбранного** ядра (`FileService.WintunPath = Dir(SingboxPath)/wintun.dll`),
  а не напрямую из AppDir/DataDir — загрузчик ОС ищет их рядом с бинарём,
  который их подгружает.
- **Локали.** `LoadExternalLocales` выполняется дважды при старте: сначала
  `AppDir/bin/locale`, затем `DataDir/bin/locale`; более поздний вызов
  переопределяет язык целиком.

### 7a.4 Миграция, переключатель Portable и очистка

- **Миграция** (`internal/paths.MigrateLegacyData`, вызывается из
  `services.NewFileService` до `EnsureDirectories` и до любого чтения
  settings/state) копирует `AppDir/bin` → `DataDir/bin`, когда режим раскладки —
  `system` или `env`, в DataDir ещё нет `state.json`, а в AppDir он есть.
  Основной случай — macOS, запуск из `.app` (правило 3 там отключено); прочие —
  инсталляция на Windows/Linux, у которой AppDir перестал быть доступен для
  записи, или свежий `SINGBOX_LAUNCHER_DATA_DIR` поверх существующей
  инсталляции. Копирование идёт через общий копировщик
  (`internal/paths.CopyTree`) во временный `DataDir/bin.migrating`, который
  переименовывается на место только по завершении; маркер
  `DataDir/.migrated_from` (путь источника) пишется **последним**. Прерывание
  до переименования оставляет DataDir без `state.json`, поэтому следующий
  запуск повторяет миграцию с нуля; источник рядом с бинарём никогда не
  трогается (откат на предыдущую версию продолжает работать).
- **Переключатель Portable** (`internal/paths.SwitchToPortable` /
  `SwitchToSystem`, подключён через `core/storage_switch.go` и чекбокс
  Settings → Storage) использует тот же копировщик в обе стороны, затем удаляет
  старую копию (огрызки, если удаление не удалось, всплывают в очистке) и
  перезапускает процесс через `platform.RestartSelf()` — раскладка разрешается
  один раз на процесс, поэтому переключение вступает в силу только в новом
  процессе. `RestartSelf` теперь настоящая реализация на всех платформах (ранее
  — фича только для Windows; путь не-Windows использует `Setsid`, чтобы
  отсоединить дочерний процесс от сессии родителя).
- **Штамп `config_data_root`** (§3.5 SPEC): `settings.json` хранит DataDir, под
  который был собран сохранённый `config.json`, потому что в нём встроены
  **абсолютные** пути к файлам `.srs` и каталогу состояния Tailscale. Любая
  смена DataDir (миграция, переключатель Portable, переопределение через env,
  ручной перенос `bin/`) отлавливается при старте сравнением штампа с текущим
  DataDir и вызовом `MarkConfigStale`, если они различаются — не только после
  миграции на macOS.
- **Очистка** (`internal/paths.BuildPurgePlan` / `ExecutePurge`, подключена
  через `core/purge.go`) никогда не удаляет AppDir или `portable.txt`; она
  удаляет DataDir, LogDir и любые обнаруженные огрызки (`bin.moved-*` после
  неудачного переключения, неиспользуемый системный DataDir при активном
  portable, устаревший `AppDir/logs`, оставшийся источник до миграции).
  Доступна как диалог Settings → Storage «Remove all data…» и как флаг
  `-purge-data [-yes]` (без `-yes` — сухой прогон). Остатки под AppDir, куда
  процесс писать не может (Program Files без прав), — `PurgeItem.NeedsAdmin`:
  сняты и пропущены, а не провалены (код выхода 0); тогда
  `DataDir/.migrated_from` сохраняется, и та же команда из консоли
  администратора найдёт и удалит их. На Windows удаляется значение автозапуска,
  если оно указывает на этот exe, а сетевая очистка (адаптеры, NLA, правила
  брандмауэра) без прав пропускается с подсказкой (§11.7).
- **Страховка.** `tools/paths_guard` запланирован как AST-скан (по образцу
  `tools/l10n/l10n_check/scan.go`) по вызовам пишущих хелперов с аргументом
  `AppDir`, с функциями Mesa как единственным исключением — это основная защита
  на ~190 точках вызова, которые затронул [SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md), поверх того, что компилятор
  ловит простое несовпадение типов `AppDir` в параметр `DataDir`. Пока не
  реализовано ([SPEC 135](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md) TASKS.md, этап 4).

### 7a.5 Пользовательская поверхность

Settings → Storage (`ui/settings_storage.go`) показывает Mode / Program (AppDir)
/ Data (DataDir) / Logs (LogDir) / Core (путь, версия, источник) / Template
(уровень, версия маркера) с кнопками **Open** на каждой строке и кнопкой
**Copy paths** (тот же паттерн, что «Copy API info»). Тот же блок — первая
строка каждого лога, отдаётся по `GET /debug/paths` (`core/debugapi`) и
печатается флагом `-paths` до инициализации GUI (единственный способ увидеть
пути на машине, где окно не может подняться — headless CI, NixOS без GL).

См. [SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md](../SPECS/135-F-C-DATA_DIR_LAYOUT/SPEC.md)
для полного дизайна (включая отвергнутые альтернативы и решения владельца) и его
§11 — где реализация в мелочах расходится с исходным дизайном.

### 7a.6 Установщик Windows ([SPEC 140](../SPECS/140-F-C-WINDOWS_INSTALLER/SPEC.md))

`build/installer/singbox-launcher.iss` (Inno Setup 6) ставит программу на машину
в `{autopf}\singbox-launcher`: это AppDir **без** `portable.txt`, закрытый для
записи неповышенному лаунчеру, поэтому раскладка — **System** (данные в
`%LOCALAPPDATA%\singbox-launcher`). Содержимое — набор win64-full, который готовит
`build/installer/stage_win64_full.sh`; тот же скрипт зовёт job release для
`win64-full.zip` и сам докладывает `portable.txt`. Mesa3D попадает рядом с exe
только задачей установщика (GL-гейт писать туда не может и подсказывает задачу).

Работающий лаунчер установщик закрывает руками самого лаунчера:
`internal/platform/instance_windows.go` создаёт мьютексы `Local\` и
`Global\SingboxLauncher.Instance` (обнаружение) и событие с ручным сбросом
`Local\SingboxLauncher.Quit`; `main.go` регистрирует их только в GUI-режиме, а
событие вызывает `GracefulExit` на UI-потоке (ядро останавливается штатно,
системный прокси снимается). Удаление спрашивает, удалять ли данные текущего
пользователя; при «Да» сначала удаляет `{app}\bin\wizard_states` (иначе
повышенная очистка выбрала бы Legacy) и запускает `-purge-data -yes`. Автозапуск
пишет и снимает сам лаунчер флагом `-autostart=on|off` ([SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md)), а не
установщик.

---

## 8. Инвентарь по пакетам

Полный инвентарь по пакетам и файлам (одна строка ответственности на пакет,
ключевые файлы с однострочным назначением), сгруппированный по слоям L0–L7, вынесен
в отдельный файл, чтобы этот документ оставался читаемым:

➡ **[ARCHITECTURE_PACKAGES.ru.md](ARCHITECTURE_PACKAGES.ru.md)**

---

## 9. Architecture Decision Records (ADR)

Семь ADR, принятых [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md). Легенда статусов: **Реализовано** · **Частично
реализовано** · **Запланировано (отложено)**.

### ADR-070-1 — Семислойная модель пакетов со строго нисходящими зависимостями
- **Решение:** принять слои L0 platform → L1 shared-internal → L2 core-domain →
  L3 services+lifecycle → L4 api → L5 ui-presentation (MVP) → L6 ui-views →
  L7 ui-widgets/assets. Импорты идут только вниз; доступ снизу вверх — через
  интерфейсы (`UIUpdater`, `ControllerFacade`) или колбэки. Добавить CI-проверку
  графа импортов.
- **Обоснование:** код уже примерно так и устроен; закрепление делает два
  настоящих нарушения на рёбрах пакетов (V1, V2) видимыми и исправимыми и не даёт
  регрессий при разрезании монолитов.
- **Статус:** **Частично реализовано.** Слои задокументированы и в основном
  соблюдаются; CI-проверка графа импортов **запланирована**; нарушение V2 открыто (V1 исправлено, см. §3).

### ADR-070-2 — Каноническое состояние — единственный источник истины; легаси-представления — производные проекции
- **Решение:** `State` хранит только канонические `Sources`/`Directions`/`Rules`/`DNS`. Легаси
  `CustomRules`/`DNSOptions`/`ParserConfig` вычисляются по требованию в слое UI или
  бизнес-логики, а не хранятся и не добиваются в рантайме. Адаптер остаётся только
  прослойкой миграции при чтении дисковых файлов v2–v5.
- **Обоснование:** убирает проблему двойного состояния BUG1, когда headless-пути
  `Load → mutate → Save` расходятся с UI.
- **Статус:** **Запланировано (отложено).** Путь записи уже единственно-канонический
  (v10), но легаси-поля в памяти и добивание `deriveV6FromLegacy`/`legacyCustomRulesFromV6`
  на месте ([SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) P6).

### ADR-070-3 — Типизированный EventBus — единственный механизм межслойных уведомлений об изменении состояния
- **Решение:** `VpnStateChanged`, `ConfigBuilt` и `StateChanged` доставляются
  только через EventBus; легаси-колбэки `UpdateCoreStatusFunc`/`UpdateConfigStatusFunc`
  убираются ([SPEC 047](../SPECS/047-F-C-TYPED_EVENT_BUS/SPEC.md) фаза 6). События без производителя или потребителя удаляются,
  а не держатся заглушками.
- **Обоснование:** двойная разводка одного сигнала путает и порождает ошибки; мёртвые
  артефакты событий раздувают поверхность шины.
- **Статус:** **Частично реализовано.** Мёртвые kind'ы и `SubscribeAll` уже удалены
  (Stage A). `VpnStateChanged` на шине, но всё ещё разведён дважды; `ConfigBuilt`/
  `StateChanged` публикуются, но подписчиков пока нет. Отказ от колбэков отложен
  ([SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) P5).

### ADR-070-4 — У config.json ровно один писатель (`rebuild.RebuildConfigIfDirty`)
- **Решение:** `config.json` пишет только `RebuildConfigIfDirty`. `Start()` пересобирает
  конфиг до запуска sing-box (pre-start хук, dirty-маркеры [SPEC 068](../SPECS/068-Q-C-CODE_THREAT_MODEL/SPEC.md)); `Update()`
  пересобирает сам при успехе кэша; `RebuildConfigIfDirty` ничего не делает, если
  конфиг чист и сборка не принудительная.
- **Обоснование:** делает явным неявный инвариант Start/Build/Save; не даёт регрессий
  со старым конфигом при старте.
- **Статус:** **Реализовано.** Проверено: `atomicWriteConfig(ConfigPath, …)` вызывается
  только из `RebuildConfigIfDirty`. (Отдельный интеграционный тест, что тройка
  остаётся согласованной, всё ещё желателен.)

### ADR-070-5 — Чистый резолвер-пайплайн (state → BuildContext → BuildConfig)
- **Решение:** `BuildConfig` и резолверы `ResolveDNS`/`ResolveRoute`/`ExpandPreset`
  остаются чистыми функциями над явным `BuildContext`; нечистое живёт в
  `config_service`/`services`. Генерация JSON outbound'ов переходит со склейки строк
  на `JSONBuilder` с покрытием golden-тестами.
- **Обоснование:** чистота — главный рычаг тестируемости кода, она позволяет безопасно
  разбирать генератор outbound'ов и пайплайн сборки.
- **Статус:** **Частично реализовано.** Резолвер-пайплайн чист и покрыт golden-тестами;
  `outbound_jsonbuilder.go` существует и используется, но полный перевод генераторов
  всех полей протоколов на билдер отложен (§10).

### ADR-070-6 — Двунаправленная логика протоколов единственна — через spec-билдеры
- **Решение:** разбор транспорта и TLS сводится к общим билдерам `TransportSpec`/
  `TLSSpec`, которые принимают query subscription-URI или Xray-JSON и выдают одну
  форму sing-box; хелперы UTF-8 и base64 — единственные утилиты; логика разбора и
  кодирования share-URI по протоколу лежит в одном файле на протокол.
- **Обоснование:** парсер и кодировщик, пути URI и Xray расходятся при смене схемы
  sing-box (например, новое поле REALITY обновили только в одном пути). Единый
  источник преобразования спеки не даёт тихо ломаться круговому преобразованию.
- **Статус:** **Снято [SPEC 133](../SPECS/133-F-C-REGISTRY_DRIVEN_LINK_MAPPER/SPEC.md)** (запись выше — решение 2025 года, оставлена историей).
  Единственность достигнута, но не билдерами в Go: оба направления и оба входа читают
  **одну таблицу реестра** на схему (`contract/registry/**/mappers.*`) одним движком,
  `core/config/linkmap`. Файлы по протоколам, которых требовал ADR (`node_parser_*`,
  `shareuri_*`), ушли вместе с самой рукописной логикой; общие `utf8_utils.go` /
  `encoding_utils.go` остались. Отложенное объединение `TransportSpec`/`TLSSpec`
  поэтому **уже не отложено, а не нужно** — двух билдеров транспорта и TLS, которые
  надо было бы сливать, больше нет.

### ADR-070-7 — Единственный путь конструирования AppController с сфокусированными суб-менеджерами
- **Решение:** `NewAppController` — единственный конструктор (удалить фоллбэк
  `GetController`; добавить `GetControllerOrPanic`). Контроллер на ~113 полей
  раскладывается на `ProcessLifecycleManager` и `CacheManager`, у каждого своя
  блокировка без перекрёстных захватов; `AppController` становится тонким
  оркестратором над сервисами + EventBus + колбэками.
- **Обоснование:** наполовину подключённый фоллбэк расходится с настоящим конструктором, а
  четыре независимых мьютекса открывают окна для дедлоков и гонок при одновременных
  Update+Start.
- **Статус:** **Частично реализовано.** Единственный путь конструирования **сделан**:
  `GetControllerOrPanic` есть, а наполовину подключённый фоллбэк `GetController` удалён, так что
  `NewAppController` — единственный конструктор. Извлечение полей и блокировок всё ещё
  **не сделано** (высокий риск гонок; [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) P5).

---

## 10. Дорожная карта рефакторинга ([SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md))

### 10.1 Что сделано

[SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) выполнялся последовательностью стадий, каждая — с сохранением поведения и
(где применимо) под golden-тестами: чистка событий (стадия A), дедупликация
листовых и протокольных хелперов (B/C), разбиение доменных монолитов (D:
`core/state/load.go`, `adapter.go`, `node_parser.go`, `share_uri_encode.go`,
`api/clash.go`, чистка WinTun), декомпозиция build-пайплайна (E) и разбиение
presentation/business (F). Подробный список файлов — в английской версии, §10.1.

> **Две позиции стадии D — история, а не текущая раскладка.** Разбиение
> `node_parser.go` и `share_uri_encode.go` по протоколам сделало копии правил
> видимыми, но оставило их: одно и то же правило жило в парсере ссылки, в
> конвертере Xray и в эмиттере, и они разъезжались. [SPEC 133](../SPECS/133-F-C-REGISTRY_DRIVEN_LINK_MAPPER/SPEC.md) удалил оба семейства
> файлов — источник узла разбирает один движок `core/config/linkmap` по таблицам
> реестра, в обе стороны.

### 10.2 Что осталось (задумано, но отложено)

Эти цели **описаны ADR, но намеренно не реализованы в [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md)**. Общая причина:
они затрагивают живой GUI-рантайм и/или высококонкурентный жизненный цикл, поэтому
требуют интерактивной проверки, которой механические разбиения выше не требовали.

| Цель | ADR | Почему отложено |
|--------|-----|--------------|
| **Извлечение полей и блокировок контроллера** — разбить `controller.go` на `ProcessLifecycleManager` + `CacheManager` + тонкий `AppController`; объединить `Monitor` и `onPrivilegedScriptExited` в один `CrashHandler`. (Вторая половина ADR — удаление фоллбэка `GetController` — **сделана**.) | ADR-070-7 | **Высокий риск гонок.** Перераспределение четырёх независимых мьютексов при одновременных Update+Start может внести дедлоки и гонки, которые юнит-тесты не поймают. |
| **Устранение dual-state** — сделать канонические `Sources`/`Directions`/`Rules`/`DNS` единственной хранимой истиной; удалить `deriveV6FromLegacy`, `legacyCustomRulesFromV6` и легаси-поля. | ADR-070-2 | **Нужна проверка на живом GUI.** Каждый headless-вызов `Load → мутация → Save` и каждая вкладка, читающая легаси-представление, должны быть перенесены и перепроверены на реальных файлах состояния. |
| **Полный переход с колбэков на события** — подписать `ConfigBuilt`/`StateChanged` в дашборде; вывести из обращения `UpdateCoreStatusFunc`/`UpdateConfigStatusFunc`. | ADR-070-3 | **Нужна проверка на живом GUI.** Обновление статуса в UI чувствительно к таймингам (`fyne.Do`, стилизация dirty-маркеров); смену механизма доставки надо наблюдать вживую. |
| **Полное внедрение `JSONBuilder`** — перевести все генераторы полей протоколов в `GenerateNodeJSON` и генерацию селекторов на `JSONBuilder`, под golden-тестами. | ADR-070-5 | **Частично сделано.** Билдер существует и используется; завершение — инкрементальная работа, не блокирующая. |
| ~~**Объединение транспорта и TLS** — слить `uriTransportFromQuery` и `xrayTransportFromStreamSettings` в один билдер `TransportSpec`, а три TLS-билдера — в один `TLSSpec`.~~ | ADR-070-6 | **Больше не отложено — снято [SPEC 133](../SPECS/133-F-C-REGISTRY_DRIVEN_LINK_MAPPER/SPEC.md).** Оба рукописных пути удалены: вход ссылки и вход Xray ведёт одна таблица реестра через `core/config/linkmap`, сливать нечего. Риск round-trip, о котором говорит строка, теперь закрыт двумя раннерами — снимком ссылки байт в байт и кругом `parse(emit(body)) == body` по всему корпусу. |
| **Декомпозиция UI-представлений** — `clash_api_tab.go` (1701 строка, крупнейший даже после вынесения `_helpers`/`_render`/`_autorefresh`), `add_rule_dialog.go` (1154), `outbounds_configurator/edit_dialog.go` (1095). | (поддерживает ADR-070-1) | **Нужна проверка на живом GUI и очередь после dual-state.** Эти замыкания захватывают много изменяемого состояния UI. |
| **Декомпозиция `config_service.go`** — разбиение файла **сделано** (1066 → ~538 строк); осталось поднять отпочковавшиеся файлы до настоящих швов `SubscriptionFetcher` / `ConfigContextBuilder` и разделить `UpdateConfigFromSubscriptions`. | (поддерживает ADR-070-5) | **Высокий риск гонок.** Нужно сохранить границы `subscriptionFetchMu` через новые швы сервисов. |
| **CI-проверка графа импортов**, обеспечивающая L*n* → L*≤n*. | ADR-070-1 | **Запланированный инструмент**, ещё не собран. |

> **Итог:** [SPEC 070](../SPECS/070-Q-C-ARCHITECTURE_REFACTOR/SPEC.md) завершил *механическую работу с сохранением поведения*
> (чистка событий и мёртвого кода, дедупликация, разбиение монолитов в домене, api,
> platform и subscription, а также менее рискованных файлов UI/business) и
> *задокументировал* модель слоёв и ADR. *Поведенческие* изменения (устранение
> dual-state, переход с колбэков на события) и *высококонкурентные* декомпозиции
> жизненного цикла (`AppController`, `config_service`) отложены в последующие фазы
> (P5/P6), требующие проверки на живом GUI.

---

## 11. Швы движка ядра и удалённых машин ([SPEC 096](../SPECS/096-F-C-DAEMON_CORE_ENGINE/SPEC.md)–099)

Пользовательский взгляд на этот раздел — команды установки, сопряжение, раскладка
на диске — живёт в **[DAEMON_AND_REMOTE.ru.md](DAEMON_AND_REMOTE.ru.md)**. Здесь —
сами швы и почему они устроены именно так.

### 11.1 `CoreBackend` — шов движка

> **Ничто выше шва не знает, какой движок работает.** UI, трей, горячие клавиши и
> Debug API добираются до ядра только через активный `CoreBackend`; ни
> `ProcessService`, ни Clash-клиент больше не вызываются из этих слоёв напрямую.

| Реализация | Движок | Управляющая плоскость | Платформы |
|---|---|---|---|
| `LegacyBackend` | classic — спавн и супервизия `sing-box run` | Clash HTTP API | все |
| `DaemonBackend` | daemon — ядро внутри системной службы `sing-box lxd` | gRPC (`daemon.StartedService`) + admin REST | только macOS |

Classic остаётся дефолтом и не меняется. Код daemon-движка общий для
*daemon-платформ* — `//go:build darwin || (windows && !386)` ([SPEC 141](../SPECS/141-F-C-DAEMON_MODE_WINDOWS/SPEC.md) §4):
`backend_daemon.go` (+ `_dns`, `_traffic`, `_tailscale`), `chain_probe.go`,
`daemon_manager.go`, `daemon_service_state.go`, `classic_privileged.go`,
`debugapi_wiring_daemon.go`, `purge_daemon.go`. Платформенное — в `*_darwin.go`
(launchd, plist, цепочка владения по uid через `Stat_t`, ключ кэша хэшей по
dev/inode, рендер sudo, Terminal, тексты диалогов) и `*_windows.go` (заглушки
точек расширения; на Windows движок закрыт `daemonEngineAvailable`, пока нет
слоя службы и ядра v1.14.2-lx.2). Linux и Win7 (`windows/386`, `go.win7.mod`)
собирают заглушки с тегом `!darwin && (!windows || 386)`; gRPC-клиент и код
удалённых машин тегов не несут. Protobuf-стабы демона вендорятся из форка через
`scripts/sync_daemonpb.sh`.

### 11.2 `ProxyTransport` — шов операций с прокси

Операции с группами прокси (список групп, выбор узла, тест задержки, пул
балансировщика) идут через отдельный шов `ProxyTransport`: Clash HTTP для classic,
gRPC для демона или выбранной удалённой машины. Именно поэтому список серверов —
один виджет с одним поведением на обеих вкладках, Локально и Удалённые.

**Область, а не режим.** Транспорт резолвится по *области* (эта машина против
выбранной удалённой), а не по глобальному флагу «режим бэкенда». Именно глобальный
override уводил вкладку Local на пустой baseURL (исправлено в `fe575b6`): резолверы
обязаны спрашивать транспорт своей области, а гейт gRPC — смотреть на
remote-override, а не на режим бэкенда.

**Состояние списка — тоже по области.** `APIService` держит состояние списка на
каждую область (список, активный узел, выделение, ошибки пинга, последний выбор
в группе). Аксессоры без суффикса читают активную область (вкладку на экране),
варианты `…In(scope)` — заданную. `ProxyListPanel` ходит только через `In` и в
свои виджеты (`panel.proxiesList`, `listStatusLabel`, `apiStatusLabel`), не в
слоты `UIService`: ответ на её сетевой запрос приходит, когда вкладка могла уже
смениться. `AutoLoadProxies` берёт транспорт и область под одной блокировкой
(`wireTransportAndScope`) и пишет ответ в эту область.
`machineListPanel.loadNodes` сбрасывает свою панель (`ProxyListPanel.ResetState`).
`UIService.ResetAPIStateFunc` закреплён за Local: его зовут только события
своего ядра.

### 11.3 Таргет и роль — независимые оси ([SPEC 097](../SPECS/097-F-C-REMOTE_CONFIG_TARGET/SPEC.md))

Генерация конфига раньше неявно предполагала «машину, на которой запущен лаунчер»:
`runtime.GOOS` был зашит в пайплайн, а локальные допущения (`clash_api`,
`find_process`, `set_system_proxy`) сидели в шаблоне литералами.

| Ось | Значения | Что определяет |
|---|---|---|
| **таргет** | `local` \| `remote` | где машина: какой файл состояния, какой канал управления, куда идёт результат |
| **роль** | `gateway_mode` (bool) | форвардит ли машина чужой трафик |
| **платформа** | GOOS / GOARCH | для remote задаётся явно; подменяет `runtime.GOOS` во всей генерации |

Роль **не** выводится из таргета: local-gateway легален (Mac + Internet Sharing), а
remote-сервер обычно не gateway. Таргет живёт в `state.meta.target` и доезжает до
шаблона как `@runtime.target`; платформа живёт в записи реестра машины, поэтому
список, визард и `TargetSpec` не могут разойтись.

### 11.4 Профиль на машину ([SPEC 098](../SPECS/098-F-C-LOCAL_REMOTE_TABS/SPEC.md))

У каждой машины своя директория — `bin/wizard_states/remote/<machine-id>/` — с её
`state.json`, собранным `config.json`, `srs/` и `subscriptions/`. До этого единый
общий профиль означал, что настройка второй машины молча затирала первую. Миграция
автоматическая, если сопряжена ровно одна машина; если их несколько, легаси-файлы
остаются нетронутыми с предупреждением в логе, потому что владельца определить
невозможно.

Выбор машины и выбор «для кого собираем» — **один и тот же** выбор: «Настроить» в
строке машины делает визард корневым на её профиле, а Deploy в той же строке
отправляет её собственный конфиг. Промах невозможен по конструкции, а не ловится
проверкой.

### 11.5 Наблюдаемость на машину ([SPEC 099](../SPECS/099-F-C-REMOTE_TRAFFIC_PROFILER/SPEC.md))

Локальный `TrafficProfiler` — синглтон (`GetInstance`); профайлер машины — **
отдельный экземпляр** со своим окном, стримами и кольцевым буфером. Один общий
профайлер воспроизвёл бы ту болезнь, которую [SPEC 098](../SPECS/098-F-C-LOCAL_REMOTE_TABS/SPEC.md) вылечил в списке узлов:
открыл профайлер роутера — потерял локальный, а две машины нельзя было бы смотреть
рядом. Экземпляры гаснут вместе со своим каналом (при Disconnect и при удалении
машины).

Источники — только gRPC: у конфига машины нет Clash API by design, а её
`sing-box.log` лежит на её собственной файловой системе. Разбивки по процессам для
машины нет: `find_process` в конфиге роутера выключен, потому что трафик идёт от
устройств сети, а не от процессов этого компьютера, поэтому ось процессов заменена
осью клиентов. Телеметрия хоста (CPU / память / хранилище / сеть самой машины) —
отдельное окно поверх admin REST: профайлер описывает *ядро*, телеметрия описывает
*машину*.

### 11.6 Привилегированный старт classic на macOS ([SPEC 136](../SPECS/136-F-C-DAEMON_SERVICE_ROOT_OWNED_CORE/SPEC.md)–137)

Classic-движок поднимает конфиг с TUN от root через
`AuthorizationExecuteWithPrivileges`, службу демона от root запускает launchd.
Правило у обоих одно: **root исполняет только root-owned файлы** — копию ядра службы
(`/Library/PrivilegedHelperTools/sing-box-lxd`, её пишет само
ядро на `lxd --service=install|copy`) и системные утилиты по абсолютным путям.
Лаунчер ядро не копирует и sudo сам не запускает.

`ProcessService.startSingBoxPrivileged` сначала спрашивает гейт
(`core/classic_privileged.go`, тексты диалога — в `_darwin.go`): копия есть, проходит цепочку владения и
совпадает с ядром лаунчера по sha256 — проверка цепочки и кэш хэшей взяты у
классификатора [SPEC 136](../SPECS/136-F-C-DAEMON_SERVICE_ROOT_OWNED_CORE/SPEC.md). Только затем `platform.StartPrivilegedCore` запускает
`/usr/bin/env -i PATH=… /bin/bash -p -c <постоянное тело> <пути>`: ни файла-скрипта, ни
окружения лаунчера в root-шелле. Отказ гейта показывает диалог с командой
(`internal/dialogs.ShowCommandRetry`) вместо ошибки старта, Retry идёт через
`StartSingBoxProcess`. Авторизация живёт сессию лаунчера; `privilegedAuthReuse` в
`internal/platform/privileged_darwin.go` сужает её до одного действия.

И root не пишет по путям пользователя (137.1): вывод ядра идёт в
`/Library/Logs/sing-box-lxd/classic.log` (каталог root, файл пользователя лаунчера
`0600`), который готовит и ротирует то же
постоянное тело, а `AppController.CoreLogPath()` говорит читателям, какой лог писал
последний старт, — Core-вкладке окна логов и тейлеру профайлера трафика
(`TrafficProfiler.StartFollowing`, путь пересчитывается на каждом тике). Чистка при
снятии TUN удаляет root-owned остатки uid'ом лаунчера; AEWP там нет.

### 11.7 Права по требованию на Windows ([SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md))

Windows-бинари несут манифест `asInvoker` (он остаётся вшитым: 32-битный процесс
без `requestedExecutionLevel` попадает под UAC-виртуализацию файлов). Proxy-only
не повышается никогда, TUN — только по явному действию.

- **`platform.IsElevated()`** (`internal/platform/elevation_windows.go`, один раз
  на процесс): `TokenElevation` или действующее членство в
  `BUILTIN\Administrators` (второе — машины с выключенным UAC).
  `ElevationAsksOtherAccount()` — `TokenElevationTypeDefault` без повышения
  (обычный пользователь: UAC спросит учётную запись администратора). Вне Windows
  `IsElevated` — `euid == 0`, гейты его не используют.
- **Гейт TUN** — `ProcessService.Start` после пересборки перед стартом, до ветки
  darwin и `exec` (`core/elevation.go`): Windows, без прав, `config.ConfigHasTun`.
  Через него идут все входы (кнопка, трей, `-start`, Debug API, авто-рестарт).
  Вместо ядра — диалог (`internal/dialogs.ShowActions`): **Restart as
  administrator**, **Switch to proxy mode** (недоступна при открытом
  конфигураторе), Cancel; [SPEC 141](../SPECS/141-F-C-DAEMON_MODE_WINDOWS/SPEC.md) ставит **Install service** первой в тот же
  список действий.
- **Restart as administrator** — сначала новый экземпляр, старый выходит после
  успеха: `platform.RunElevated(exe, args, AppDir, show)` (`ShellExecuteExW`
  `runas`, `SEE_MASK_NOCLOSEPROCESS|SEE_MASK_NOASYNC`, владелец — окно на переднем
  плане, на закреплённом потоке с инициализированным COM) возвращает
  `*ElevatedProcess` (pid, `Wait(timeout)`, `Close`) — этот примитив берёт [SPEC 141](../SPECS/141-F-C-DAEMON_MODE_WINDOWS/SPEC.md)
  для команд службы. Аргументы — из `flag.Visit` (без `-tray` и прежнего
  `-handoff`) плюс `-start` и `-handoff`. Отмена UAC (`ErrElevationCancelled`)
  оставляет диалог открытым со строкой статуса; успех → `GracefulExit`, как Quit в
  трее.
- **Новый экземпляр** — раскладка из `-handoff` (§7a.2), затем до `crash.log`,
  GL-пробы, контроллера и трея — `platform.WaitForProcessExit(parent, exe, 25 с)`:
  `OpenProcess` + сверка имени файла образа без учёта регистра (занятый чужим
  процессом PID не ждём; полный путь расходится на subst, junction, сетевом диске
  и `\\?\`) + `WaitForSingleObject`; без доступа к родителю (другая учётная
  запись) — опрос списка процессов раз в 250 мс с той же сверкой имени.
- **Switch to proxy mode** — `tun=false`, `enable_proxy_in=true`,
  `proxy_in_set_system_proxy=true` в state локального профиля → Save →
  принудительная пересборка → `StartSingBoxProcess` (тот же хелпер записи state,
  что у переключения уровня лога).
- **Гейты без прав** (пропуск и одна строка INFO при старте вместо WARN на каждое
  место): очистка NLA/адаптеров/правил брандмауэра при старте, очистка
  призрачных адаптеров после Stop, сетевая очистка в Remove all data /
  `-purge-data` (CLI печатает команду для консоли администратора), Kill ядра,
  поднятого повышенным экземпляром (сообщение с Restart as administrator;
  `RunningState` не сбрасывается), переключатель Portable (предикат §7a.2;
  недоступен в экземпляре, повышенном через UAC).
- **Автозапуск** — `HKCU\…\Run\singbox-launcher` = `"<exe>" -tray [-start]`
  (`internal/platform/autostart*.go`, `core/autostart.go`): Settings → Connection
  (недоступно в экземпляре, повышенном через UAC, — `platform.ElevatedViaUAC`,
  `TokenElevationTypeFull`; без UAC и у встроенного Administrator обычного
  запуска нет, и настройка доступна), `-autostart=on|off` для установщика
  ([SPEC 140](../SPECS/140-F-C-WINDOWS_INSTALLER/SPEC.md)), удаление в Remove all data и `-purge-data` — только если значение
  указывает на этот exe.
- Заголовок окна повышенного экземпляра заканчивается на `(Administrator)`.

Остаётся открытым ([SPEC 137](../SPECS/137-F-C-CLASSIC_TUN_ROOT_OWNED_CORE/SPEC.md) §8 п. 5): classic + TUN под правами исполняет
`<Data>\bin\sing-box.exe`; защищённая копия — со [SPEC 141](../SPECS/141-F-C-DAEMON_MODE_WINDOWS/SPEC.md).

### 11.8 Окно Service — один раннбук для локального и удалённого ([SPEC 161](../SPECS/161-F-C-MACHINE_SERVICE_WINDOW/SPEC.md))

Окно обслуживания демона (пользовательский вид — DAEMON_AND_REMOTE §2.3 и §4.6)
разрезано так, что всё проверяемое таблицей живёт в `core` без тегов и без Fyne, а UI
только раскладывает готовые шаги. Локальный и удалённый случаи различаются
**источником**, а не окном.

| Слой | Файл | Что в нём |
|---|---|---|
| core, без тегов | `core/core_build.go` | версии сборок форка: `parseCoreBuild`/`compareCoreBuilds` (вынесены из тегированного `daemon_service_state.go` — удалённые машины обслуживаются со всех платформ), `CompareCoreVersion(running, required)` (`Unknown` не предупреждает), `CoreBuildShort`, `CoreVersionPairLabels` |
| core, без тегов | `core/service_recipes.go` | `ServicePlatform`/`ServiceInit` (`procd`/`systemd`/`launchd`/`scm`), пути по умолчанию, `MergeServicePaths` (паспорт поверх дефолтов, флаг `Default` у каждого пути), `BuildServiceRecipes` → `ServiceStep{ID, Command, RunsLocally, ForCmd, NeedsRoot, UsesDefault, Interactive, Placeholder}` (`ServiceRecipeInput.LocalGOOS` = "windows" → шаг загрузки для cmd.exe, `ForCmd`), `WrapSSH`/`PosixQuote`, `ClassifyDaemonReachError` (по тем же подстрокам ветвится `diagnoseReachError`) |
| core, без тегов | `core/services/ssh_target.go` | `SSHTarget`, `ParseSSHTarget`, `DefaultSSHTarget(addr)` — здесь, потому что `SetSSH` реестра валидирует, а `core/services` не может импортировать `core` |
| core, без тегов | `core/core_download_target.go` | `DownloadCoreForTarget` — ядро под GOOS/GOARCH **машины** в `~/Downloads`, сверка с `SHA256SUMS` релиза, сайдкар `.sha256` как отметка «уже скачано»; ядро лаунчера не трогает |
| данные core | `core/services/lxd_remote_registry.go` | `RemoteDaemon.SSH/InitSystem/CoreWarnAck/Passport` (`omitempty`, без миграции; реестр не входит ни в LX Backup, ни в контракт); `SetPassport` пишет файл только при изменении или раз в 10 мин; `RemoteHealth` несёт весь паспорт |
| core, платформы демона | `core/daemon_manager*.go` | `DaemonUIStatus.ReachErr/Passport/PassportCached` с кэшем паспорта в памяти; `DaemonServicePaths()` (точные пути launchd/SCM), `DaemonRestartCommand`/`DaemonRestartService`, `DaemonClientList/RemoveCommand` |
| ui, без тегов | `ui/service_model.go`, `service_window.go`, `service_tabs.go`, `service_step_row.go`, `service_guides.go` | интерфейс `serviceSource` и снапшот, диагноз (глифы вкладок и стартовая вкладка — та же функция ставит точку на ⚙ строки машины), окно/встраиваемый вид, четыре вкладки, строка шага (⧉ копирует голую команду, ▶ оборачивает в ssh), ссылки на гайды по локали |
| ui, без тегов | `ui/service_source_remote.go`, `service_core_download.go`, `machine_core_log_window.go` | источник «машина»: читает кэш heartbeat панели тикером раз в 1 с, сеть не трогает; шаг 1 вкладки Core; живой лог ядра машины (`SubscribeLogLines`) |
| ui, `darwin \|\| (windows && !386)` | `ui/service_source_local.go` | источник «локальный демон»: опрос `DaemonStatusSnapshot` раз в 5 с и `LocalRows` — прежние строки `daemonOps` (install, bootstrap, restart, pair, секрет, Uninstall), чтобы тегированные символы не утекали в нетегированный UI |

Правила, которые держит этот разрез:

- **Рецепты не пересобирают командную строку службы.** В init-скрипте роутера могут
  быть `-c min.json` или `GOMEMLIMIT`; рецепты берут только имя службы и
  `restart/stop/start` плюс пути, сообщённые демоном (или дефолты с пометкой).
- **Окно не ходит в сеть.** Удалённая шапка следует за heartbeat строки; локальный
  источник опрашивает в своей горутине. Перерисовка сравнивает снапшоты без uptime (по
  той же причине `healthChanged` в heartbeat) и сохраняет виджеты ввода.
- **Паритет с Debug API.** Поля, которые читает окно, есть в API (паспорт и
  `reach_error` в `/daemon/status`, `restart`/`client_list` в `/daemon/commands`,
  `ssh`/`init_system`/`core_warn_ack`/`passport` в записи машины,
  `core_required`/`core_outdated` в `…/health`); рецепты — чистая функция от них,
  поэтому эндпоинта рецептов нет. `core_outdated` считает замыкание
  `RemoteAPI.CoreOutdated`, проведённое в `core`, — `debugapi` не может импортировать
  `core`.

### 11.9 Подписки машин: автообновление и автодеплой ([SPEC 164](../SPECS/164-F-C-MACHINE_SUBSCRIPTION_AUTO_DEPLOY/SPEC.md))

Ежечасный цикл автообновления (`core/auto_update.go`) обходит только локальный
`state.json`. Профиль машины (`wizard_states/remote/<id>/state.json`)
раньше менялся только через её Configurator, а её `config.json` попадал на
машину только кнопкой Deploy. [SPEC 164](../SPECS/164-F-C-MACHINE_SUBSCRIPTION_AUTO_DEPLOY/SPEC.md) закрывает этот разрыв без второго пути
сборки или доставки:

- **Согласие — на машину.** `RemoteDaemon.AutoDeploySubscriptions`
  (реестр, по умолчанию выключено, галка в окне Edit машины) — единственная
  причина, по которой цикл обращается к машине в фоне; правило heartbeat
  «не ходить в сеть к записям реестра без просьбы» по-прежнему действует.
- **Обход** (`core/machine_auto_deploy.go`, `runMachineSweep`) идёт после
  локального обхода при старте и на каждом тике heartbeat, под теми же гейтами
  (автообновление включено, не сон, нет переноса данных), по очереди по каждой
  отмеченной машине: `HealthWithin` → sha256 собранного конфига (`sha_before`) →
  `refreshStaleSubscriptionsAt` на файле состояния машины (тот же
  `fetchSubscriptionSource`, что везде; ответы заносит в текущий файл
  `state.Update` — единственный вход записи состояния, сеть под блокировкой
  файла не идёт) →
  пересборка через `MachineConfigRebuildFunc` (хук, который `ui` ставит в
  `configurator.RebuildMachineConfig`, то есть собственный Save Configurator) →
  `sha_after` → решение → `RemoteRegistry.Deploy`, цепочка кнопки.
- **Что считается новым** — не загрузка этого тика, а отпечаток узлов всех
  подписок против `RemoteDaemon.AutoDeployProgress`: узлы, записанные повтором
  через 15 секунд или рядом с упавшей подпиской, собираются на следующем тике.
  Первый сбой подряд задерживает тик до повтора; подписка, которая уже была в
  ошибке, остальные не держит. Конфиг, собранный обходом, пока машина была не
  готова, тоже помнится там и отправляется позже.
- **Решение** (`autoDeployDecision`, чистая функция, покрыта табличными тестами):
  деплой только если `sha_before == active_sha` (ничего ручного не осталось
  незадеплоенным) и `sha_after != sha_before`, а машина в покое — ядро `started`,
  `active == last_good`, нет прерванного применения, ядро не старше требуемого,
  если это не подтверждено. Всё остальное — `skipped` с причинами в журнале
  машины; оранжевая точка на Deploy продолжает просить ручной деплой.
- **Журнал и сигналы.** Каждое рассмотрение пишет `LastAutoDeploy`
  (`{at, result, sha?, note?}`) в запись реестра; окно ⓘ его показывает.
  `applied` / `failed` / `build_failed` / `unreachable` публикуют
  `events.MachineAutoDeploy`; панель машины превращает его в системное
  уведомление (без диалога — никто не смотрит) и перечитывает строку, а также
  список узлов вкладки Remote, если передеплоена активная машина. Перезапись
  файла состояния также публикует `StateChanged{Source: auto-update, MachineID}`;
  открытый Configurator об этом не спрашивает: его Save переносит свежие узлы сам
  (`state.SaveOver`).
- **Ручной запуск:** `POST /remote/machines/{id}/auto-deploy/run[?force_refresh=1]`
  выполняет одно рассмотрение сейчас и возвращает итог.
- **Пересборка через Debug API** (issue #152): `POST /remote/machines/{id}/config/rebuild[?deploy=1]`
  безусловно вызывает тот же `MachineConfigRebuildFunc` — шаг Save для правок
  профиля, сделанных через зеркала API `/remote/machines/{id}/state/*`, которые сами
  никогда не пересобирают, — и по желанию доставляет через
  `RemoteRegistry.Deploy`. Хук читается в момент вызова (`RemoteAPI.RebuildConfig`
  в `core/debugapi_wiring.go`): в headless-режиме сборщика нет, и ответ — `503`.
- **Ограничения:** работает, пока запущен лаунчер и машина с него достижима;
  одна попытка на тик на машину, неудачная загрузка получает один повтор
  обновления через 15 секунд, который сам никогда не деплоит.

### 11.10 OpenConnect: запрос второго фактора и SSO ([SPEC 167](../SPECS/167-F-C-OPENCONNECT_FORM/SPEC.md))

Endpoint `openconnect` может остановиться в `auth-pending`, пока шлюз ждёт
код или вход через браузер. Ядро отдаёт это по той же управляющей gRPC-плоскости,
что и Tailscale; у движка classic канала нет (в конфиг classic служба `api` не
добавляется — лишних портов нет), поэтому там узел лишь показывает подсказку, что
запросам кода нужен daemon-режим.

```
core: SubscribeOpenConnectStatus (stream)
   │  first frame = current state, so a pending challenge shows on launch
   ▼
services.OpenConnectStatusCache.Apply   (core/services/openconnect_status.go)
   │  notify(newChallenges, changed) — fires on a new challenge.id
   ▼
core.dispatchOpenConnect → SetOnOpenConnectChallenge / SetOnOpenConnectChange
   │  (core/openconnect_status.go, AppController facade over a per-target source)
   ▼
ui.openConnectOnChallenge → form or browser dialog   (ui/servers_openconnect_auth.go)
   ▼
OpenConnectSubmitForm / OpenConnectSubmitBrowser / OpenConnectCancel
   → SubmitOpenConnectAuthResponse / CancelOpenConnectAuthChallenge
```

- **Два источника, один интерфейс.** `openConnectSource` (в
  `core/openconnect_status.go`) реализуют локальный `DaemonBackend`
  (`core/backend_daemon_openconnect.go`: `superviseOpenConnect` держит
  подписку с backoff по образцу `superviseTailscale`, backoff сбрасывается
  только после полученного кадра) и удалённый `LxdRemoteTransport`
  (`core/services/lxd_remote_openconnect.go`: `ensureOpenConnectStream` лениво
  запускает поток при первом чтении, `stopOpenConnectStream` вызывается из `Close`).
  UI обращается к ним через `core.OpenConnectTarget` (= `CoreTarget`), так что
  Local и машина идут одним путём; кэш — общий код.
- **Вкладка Network ([SPEC 194](../SPECS/194-F-C-OPENCONNECT_CERT_PIN_AND_NETWORK/SPEC.md)).** Тот же кэш несёт `TunnelInfo` endpoint'а
  (`services.OpenConnectTunnel`: сервер, flavor, транспорт, адреса, DNS, MTU,
  время подключения). `ui/servers_node_openconnect_tab.go` перечитывает его раз в
  секунду, пока открыто окно Info узла; в сигнал `changed` он не входит, поэтому
  список Servers из-за него не перерисовывается.
- **Закрепление сертификата шлюза ([SPEC 194](../SPECS/194-F-C-OPENCONNECT_CERT_PIN_AND_NETWORK/SPEC.md)).** `core/certpin` подключается к
  `server` узла из процесса лаунчера (и для удалённых машин — у ядра нет RPC для
  произвольного TLS-подключения) и возвращает
  `pin-sha256:<base64 SHA-256 от SPKI листового сертификата>`. Форма узла показывает его
  как действие поля (`ui/configurator/dialogs/node_form_action.go`: таблица по
  схеме и ключу поля, заполняется из `node_form_certpin.go`), так что форма,
  управляемая реестром, остаётся без имён схем.
- **Исправление ошибки сертификата ([SPEC 196](../SPECS/196-F-C-OPENCONNECT_CERT_ERROR_FIX/SPEC.md)).** `certpin.ClassifyText` читает
  текст `error` ядра (неизвестный издатель, истёк, имя, несовпадение pin);
  при неизвестном издателе `certpin.FetchChain` + `certpin.Diagnose` смотрят на
  цепочку, которую сервер отдаёт лаунчеру (нет промежуточного → догружается по AIA
  и принимается, только если он подписал листовой и листовой после этого проходит
  проверку; полная цепочка доверена здесь → на машине ядра нет корня; самоподписанный;
  частный CA). Блок на вкладке Network (`ui/servers_openconnect_certfix.go`)
  предлагает исправления; `core/openconnect_certfix.go` правит `tls` узла в
  состоянии таргета (свой сервер или член папки; узлы подписок не правятся)
  и применяет: локально — dirty-маркеры и перезапуск; на машине —
  `MachineConfigRebuildFunc` + `RemoteRegistry.Deploy`, путь автодеплоя.
- **Unimplemented останавливает поток.** Ядро, собранное без `with_openconnect`
  (или старый демон), отвечает `Unimplemented`; ставится `MarkUnsupported`, и
  подписка для этого бэкенда/транспорта заканчивается, а не переподписывается
  каждые несколько секунд. Новое ядро приходит с новым бэкендом, и супервизор
  стартует заново.
- **Правила диалога.** Диалог открывается один раз на новый `challenge.id` и снова
  по клику на статус узла; на каждом тике он не переоткрывается. Запрос-форма
  рисует `Form.Fields` шлюза как есть; *Not now* закрывает диалог и ничего не
  отправляет (ядро держит запрос без таймаута); *Request a new code* — явный
  Cancel: ядро входит заново примерно через секунду с backoff до 60 с, и
  шлюз присылает новый код.
- **Браузер (SAML) в режиме callback.** Когда все `callbackURLPrefixes` запроса
  указывают на loopback (FortiGate),
  `core.StartSSOCallbackListener` (`core/openconnect_sso_callback.go`) поднимает
  временный слушатель на `127.0.0.1:<port>` на время жизни диалога;
  порт берётся из префикса, иначе `DefaultSSOCallbackPort` (8020, как у
  FortiClient), ключ узла не участвует. Пойманный URL редиректа уходит обратно как
  `BrowserResult.finalURL`. Для удалённой машины браузер и слушатель — на этом
  компьютере, а ядро машины получает только строку URL. SSO через cookie/заголовки
  (AnyConnect) не поддерживается: диалог так и говорит и ничего не отправляет.

### 11.11 Обновление наборов правил (.srs) ([SPEC 185](../SPECS/185-F-C-SRS_AUTO_UPDATE/SPEC.md))

Набор правил в **локальном** режиме — обновляемый ресурс, как подписка:
файл держит лаунчер, ядро читает его как `type: local`.

- **Кому что нужно** — `build.PresetMergeContext.RuleSetFetches()`
  (`core/build/rule_set_policy.go`): наборы в локальном режиме у включённых правил
  (ссылки `kind: srs`, записи `rule_set` пресетов после того же
  `ExpandPresetForNodes`, что и в сборке), у каждого — свой интервал. Настройки
  разрешаются по цепочке правило → переменная шаблона (`srs_mode`, `srs_update_interval_hours`,
  `srs_download_detour`) → встроенное значение по умолчанию (`ResolveRuleSetPolicy`).
- **Цикл** — `runScheduledSRSRefresh` (`core/srs_refresh.go`) идёт в ежечасном
  цикле автообновления рядом с обходом подписок: файл старше своего интервала
  (mtime — единственная отметка свежести) загружается условным GET,
  проверяется (магия `SRS` или JSON) и переименовывается на место. Не больше двух
  загрузок одновременно; при сбое старый файл остаётся, повтор — один раз через 15 с
  и на следующем событии состояния VPN, затем не раньше чем через час. Работающее ядро
  само перечитывает заменённый локальный набор (fswatch), поэтому конфиг не
  пересобирается — он помечается устаревшим, только когда появился файл, которого
  **не было**.
- **Сборка и старт** — `RebuildConfigIfDirty` перед сборкой загружает только
  отсутствующие файлы (бюджет 20 с); правило `kind: srs`, чей файл всё ещё отсутствует,
  выпадает (`DropUncachedSrsPaths`), как правило пресета. `rebuildConfigBeforeStart`
  принудительно собирает конфиг, если `config.json` ссылается на локальный набор,
  которого нет на диске.
- **Удалённые машины** — фоновой отправки нет. `services.PreDeployFunc`
  (`RefreshMachineRuleSets`) обновляет каталог `srs/` машины прямо
  перед `Deploy`, который затем загружает файлы с изменившимся SHA-256.
- **Удалённый режим** — сборка выдаёт `type: remote` с `url`,
  `update_interval` и `download_detour` вместо локального пути
  (`remoteRuleSetBody`); файла у лаунчера нет. `download_detour` — ребро графа:
  цель, которой нет среди итоговых тегов outbound'ов, выбрасывает набор и
  его правило (`ResolveRouteChecked`), а переименование Направления его переписывает
  (`editRootNameRefs`, kind 8).
- **Наборы из файлов и JSON ([SPEC 187](../SPECS/187-F-C-RULE_SET_FILE_AND_JSON/SPEC.md))** — ссылка `kind: srs` — это `http(s)://` или
  `file://`; источник — свойство ссылки, а не вид правила. У `fetchSRS`
  есть транспорт `file://` (`copyFileRef`): исходный файл копируется в каталог
  наборов правил через тот же хвост tmp → проверка → rename, копия получает mtime
  источника, а «не изменился» значит равные размер и mtime. Такой набор сравнивается
  на каждом обходе (интервал не действует; `0` по-прежнему выключает
  автообновление), и его правило всегда локальное (`build.RulePolicy`). Формат
  следует расширению пути ссылки: `.json` → `source`, иначе
  `binary`. Единственное место для этого — `internal/srstag`: ссылка `.json` получает
  тег `<name>-<hash8>.json`, так что `FileName(tag)` / `Format(tag)` /
  `TagFromFileName(name)` выводят имя копии и формат из одного тега
  в загрузчике, цикле, сборке, ресурсах Deploy и сборщике сирот.

### 11.12 Дерево условий правила ([SPEC 188](../SPECS/188-F-C-RULE_CONDITIONS_TREE/SPEC.md))

`body` пользовательского правила — правило маршрута sing-box в виде дерева условий:
простое правило (условия) или `type: logical` с `mode: and | or`, `rules[]`,
`invert`, вложенное без ограничений; цель стоит только в корне. Ссылки на наборы
правил `refs` живут внутри любого простого правила дерева (state v9, `lx_backup: 3`,
контракт 1.1.179–1.1.181). Таблица «ключ → условие, вид поля, идёт в DNS,
идёт в набор» — `contract/registry/rule_conditions.json`
(`core/config/registry/rule_conditions.go`); ни форма, ни сборка не
называют ключи условий.

**Поток: дерево тела → теги → наборы → правило маршрута → зеркало DNS.**

1. **Загрузка** — `parseV8` вызывает `NormalizeRuleRecords` (`core/state/rule_tree.go`):
   `refs` записи (старая форма) поднимаются в корень тела (корень `logical`
   оборачивается в `and`), `kind` выводится (`refs` в дереве → `srs`).
   `MigrateRuleSetTagRefsV9` (`rule_identity.go`) переписывает рукописные
   ссылки `rule_set` на старые теги `user:<id>` и на промежуточные теги
   1.1.179–1.1.181 внутри тел правил и DNS-правил `user`. `RuleRefs` — единственный
   читатель ссылок правила.
2. **Теги** — `ResolveRouteTagged` (`core/build/resolve_route.go`) резервирует
   теги `route.rule_set` шаблона и теги каждого пресета
   (`ReservedRuleSetTags`), затем `AllocateRuleTags` (`core/state/rule_tags.go`)
   выдаёт по одной основе на каждую запись inline/srs вдоль оси — включена она или нет,
   эмитится или нет, — так что тег зависит только от имён и порядка и совпадает с
   LxBox: `B`, `B (2)`, …; ссылки `B:<stem>` (`RefStem`: имя файла пути ссылки
   без `.srs` / `.json`; один stem дважды — у обеих `B:<stem>-<h8>`,
   нет имени файла — `B:<h8>`), inline-наборы `B` (корень) / `B:inline:<path>`
   (контракт 1.1.182).
3. **Наборы и правило маршрута** — `emitUserRule` (`core/build/rule_tree_emit.go`)
   обходит дерево: каждая ссылка становится записью `rule_set` (локальной или удалённой
   по `RulePolicy`, имя файла из ссылки — `internal/srstag`), ключи наборов
   простого правила со ссылками (`domain*`, `ip_cidr`) уходят в его inline-набор,
   `invert` и всё остальное остаются на правиле, а правило получает
   `rule_set: [рукописные…, ссылки…, inline]`. Всё или ничего: недоступный набор
   дерева выбрасывает правило целиком (`Skipped` + лог).
   `dropDanglingHandwrittenRuleSets` выбрасывает правило, чей рукописный `rule_set`
   называет неэмитированный набор, вместо того чтобы дать ядру упасть.
4. **Зеркало DNS** — `ruleTreeMirror` повторяет дерево только с ключами
   `rule_dns_mirror_match`: inline-набор без доменных ключей выбрасывается из
   `rule_set`, пустые дети `and`/`or` выбрасываются, единственный ребёнок теряет
   обёртку (её `invert` переходит на ребёнка), `invert` переносится всегда.
   Пустой корень значит «зеркала нет»; `RuleDNSMirrorEmpty` — это ⚠ «DNS options
   have no effect» на вкладке DNS и в строке правила. `collectRuleDNSMirrors`
   (`rule_dns_mirror.go`) оборачивает действия Block HTTPS / Force IPv4 / Fixed IP над
   зеркалом `logical` (или простым с `invert`) в `and`, потому что ядро
   не принимает `query_type` / `ip_version` на корне `logical`.

**Устройство формы** (`ui/configurator`):

| Файл | Роль |
|---|---|
| `models/rule_conditions.go` | Модель стека: `StackFromBody` / `Body`; неизменённый стек сохраняет исходную map тела |
| `dialogs/add_rule_dialog.go` | Окно: имя, outbound, вкладки Form / JSON / DNS / Preview, сохранение; JSON ↔ форма через модель |
| `dialogs/rule_cond_stack.go` | Стек рамок условий, «AND» между ними, меню «+ Condition», «Rule group» под разделителем |
| `dialogs/rule_cond_frame.go` | Одно условие: поля по виду из реестра, «any of», одно из Process, пометка о Wi-Fi по платформе таргета |
| `dialogs/rule_cond_group.go` | Группа правил: all of / any of, Not, вложенные правила, «+ Rule» (рекурсивно) |
| `dialogs/rule_cond_refs.go` | Поле набора правил (URL или файл, «Add file…»), галка private-IP заблокирована, пока заданы ссылки |
| `dialogs/rule_dialog_dns.go`, `rule_dialog_preview.go`, `rule_process_picker.go`, `rule_set_options.go` | Вкладка DNS с ⚠, Preview по всей оси, выбор процесса, настройки набора правил |
| `tabs/rules_tab.go`, `tabs/dns_unified_rules.go` | ⚠ в строке правила и в строке зеркала DNS |

Тело с ключом вне таблицы (или с двумя способами Process в одном простом правиле,
целью ниже корня, `logical` с лишними ключами) открывается на вкладке JSON.

**Копия до v9.** Сборки до v9 отказываются читать файл v9 (`meta.schema` —
объект). Первый `Save`, переводящий более старый файл в v9, оставляет оригинал
рядом как `<state>.v8.bak` (`.v7.bak` / `.v6.bak` для более старых файлов) —
`keepPreV9File` в `core/state/save.go`, один раз, атомарно, для локального
состояния и состояния каждой удалённой машины.

### 11.13 Быстрый старт WARP и диагностика ядра по gRPC ([SPEC 191](../SPECS/191-F-C-WARP_QUICK_START/SPEC.md)–193)

**Быстрый старт WARP** (`core/warp`, `core/warp_probe.go`,
`ui/configurator/dialogs/warp_quickstart.go`). Регистрация идёт через
`warp.RegisterViaHosts`: сначала каждый хост API как есть, затем второй круг с
ClientHello, разбитым на две TLS-записи, для хостов, отказавших на стадии TLS;
каждая попытка классифицируется как `DNS / TCP / TLS / HTTP / Response` собственным
HTTP-транспортом (`diagTransport`). Кандидаты (по 10 на транспорт) проверяются по
одному короткоживущим пользовательским ядром: `ProbeWARPCandidate` пишет конфиг только
с узлом-кандидатом, `direct` и Clash API на loopback, запускает
`sing-box -c … -D … run` (глобальные флаги до подкоманды, чтобы детектор macOS
`pgrep -f` его не видел; на Windows/Linux PID пробы исключается
из `isSingBoxProcessRunning`), запрашивает `/proxies/{tag}/delay` и останавливает его.
Победители ложатся в новую папку `WARP` с `replace = auto`
(`business.AddWarpQuickStartNodes`).

**Диагностика и счётчики правил** читают работающее ядро только по gRPC
`StartedService` — локальный демон (`daemonProxyTransport`) и удалённые
машины (`LxdRemoteTransport`); у Clash API движка classic нет ни того, ни другого:
`GetURLViaOutbound` (ответ, заголовки, редиректы), `StartConnectionTest` (дерево
стадий, `core/services/connection_test_rpc.go`), `GetRules` со счётчиками совпадений
(`core/services/rule_stats.go`, ядро ≥ 1.14.4-lx.39) — вкладка By rule
Traffic Profiler (`ui/traffic/by_rule_view.go`; `WindowDeps.RuleStats` равен nil в
classic, поэтому там вкладки нет). Локальный профайлер открывается из блока Core
Status вкладки Local, как у машины на Remote. Заглушки вендорятся
`scripts/sync_daemonpb.sh`; `internal/daemonpb/SYNC_REV` — ревизия форка.
