# singbox-launcher — оглавление документации

**🌐 Язык**: [English](README.md) | Русский

Все документы из `docs/`, по тому, кто их читает. У каждого есть английская
пара (`ИМЯ.md`).

## Для пользователей

| Документ | О чём |
|---|---|
| [TROUBLESHOOTING.ru.md](TROUBLESHOOTING.ru.md) | Известные проблемы по платформам: ядро не стартует, ошибки сертификатов, REALITY, detour, профили OpenVPN, загрузки, TUN и права в Linux |
| [DIRECTION_FILTERS.ru.md](DIRECTION_FILTERS.ru.md) | Как Направление выбирает узлы: синтаксис фильтра, инверсия, узел по умолчанию, что будет, если ничего не подошло |
| [TRAFFIC_PROFILER.ru.md](TRAFFIC_PROFILER.ru.md) | Профайлер трафика: что он записывает и как это читать |
| [MIXINS.ru.md](MIXINS.ru.md) | Миксины: свои правки готового конфига, язык пути, действия, ошибки |
| [AI_CHAT.ru.md](AI_CHAT.ru.md) | AI-чат: что может AI-помощь, что и куда уходит с компьютера, что хранит сервер |
| [AI_POLICY.ru.md](AI_POLICY.ru.md) | Политика работы с ИИ: кто готовит ответы, что может взять AI-помощь, кому уходят данные и сколько хранятся |
| [DAEMON_AND_REMOTE.ru.md](DAEMON_AND_REMOTE.ru.md) | Ядро в режиме демона, привязка и управление удалёнными машинами |
| [Protocols.ru.md](Protocols.ru.md) | Протоколы и форматы ссылок: build-теги, массивы Xray JSON, ссылки для обмена, формы ввода помимо ссылок |
| [RDP_OPENGL.ru.md](RDP_OPENGL.ru.md) | Windows Server или машина без GPU по RDP: окно не появляется |
| [WIN7_OPENGL.ru.md](WIN7_OPENGL.ru.md) | Windows 7, старая 32-битная сборка: проблемы OpenGL 2.1 |
| [SECURITY_MODEL.ru.md](SECURITY_MODEL.ru.md) | Что работает с повышенными правами и по каким правилам; как сообщить об уязвимости |
| [LICENSE_NOTICE.ru.md](LICENSE_NOTICE.ru.md) | Лицензии сторонних компонентов (`wintun.dll`) |

## Для VPN-провайдеров и авторов шаблонов

| Документ | О чём |
|---|---|
| [WIZARD_TEMPLATE.ru.md](WIZARD_TEMPLATE.ru.md) | Синтаксис `wizard_template.json` для провайдеров со своим шаблоном |
| [TEMPLATE_REFERENCE.ru.md](TEMPLATE_REFERENCE.ru.md) | Что лежит в шаблоне и куда каждая часть попадает в конфиге |
| [ParserConfig.ru.md](ParserConfig.ru.md) | Старый справочник парсера подписок. Устарел: отсылает к актуальным источникам |

## Для разработчиков

| Документ | О чём |
|---|---|
| [ARCHITECTURE.ru.md](ARCHITECTURE.ru.md) | Модель слоёв, архитектурные решения, карта проекта |
| [ARCHITECTURE_PACKAGES.ru.md](ARCHITECTURE_PACKAGES.ru.md) | По строке на Go-пакет: за что он отвечает |
| [DATA_FLOW.ru.md](DATA_FLOW.ru.md) | Схемы потоков Конфигуратора: загрузка, сохранение, сборка, переключение пресетов |
| [UI_STYLE.ru.md](UI_STYLE.ru.md) | Вид окон: тема, пояснения, синяя кнопка, блок настроек |
| [WIZARD_STATE.ru.md](WIZARD_STATE.ru.md) | `state.json`: версии схемы, поля, миграции |
| [API.ru.md](API.ru.md) | Локальный Debug API с примерами curl |
| [TEST_README.ru.md](TEST_README.ru.md) | Как устроены и запускаются тесты |
| [BUILD_WINDOWS.ru.md](BUILD_WINDOWS.ru.md) | Сборка под Windows |
| [BUILD_LINUX.ru.md](BUILD_LINUX.ru.md) | Сборка под Linux |
| [RELEASE_PROCESS.ru.md](RELEASE_PROCESS.ru.md) | Стабильные релизы и пре-релизы |
| [PRODUCT_ANALYSIS.ru.md](PRODUCT_ANALYSIS.ru.md) | Что продукт умеет по сравнению с другими клиентами: маршрутизация, наблюдаемость, удалённое управление |

## В остальном репозитории

- [release_notes/](release_notes/) — заметки к каждой версии; `upcoming.md` копит
  изменения следующей.
- [screenshots/](screenshots/) — картинки для README.
- [../SPECS/](../SPECS/) — спецификации фич и задач; архитектурные инварианты —
  в [CONSTITUTION.md](../SPECS/CONSTITUTION.md), текущее поведение источников,
  подписок, Направлений и состояния — в [SPECS/features/](../SPECS/features/README.md).
- [../contract/docs/generated/index.md](../contract/docs/generated/index.md) —
  справочник полей по схемам, общий с L×Box, сгенерирован из реестра.
