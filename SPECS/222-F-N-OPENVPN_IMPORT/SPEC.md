# SPEC 222 — OpenVPN: импорт `.ovpn`, форма нового узла, правка готового

**Тип:** F. **Статус:** N — ждёт согласования вида и текстов владельцем (§8).
**Основа:** общая спецификация L×Box [«Импорт профилей OpenVPN»](https://github.com/Leadaxe/LxBox/blob/develop/docs/spec/tasks/584F-openvpn-import/spec.md) от 28.09.2026. Лексика файла (её п. 5) и таблица директив (п. 6) действуют как написаны, кроме отличий §4. Здесь — то, что она не описывала, и то, что с сентября изменилось.
**Команда владельца** 22.12.2026: «научится понимать .ovpn и там сделай визард на новый узел и вкладку у текущего узла с настройками базовыми всеми».

## 1. Проблема

Ядро умеет OpenVPN (`openvpn-client`), контракт знает тип, но узел принимается только готовым JSON sing-box. Файл `.ovpn` даёт ноль узлов. Правил у полей нет: негодное значение валит весь конфиг. Формы нет.

## 2. Поведение

### 2.1 Импорт

| Вход | Что происходит |
|---|---|
| Файл `.ovpn` в «Add from file» | один узел; тег — `setenv FRIENDLY_NAME`, иначе имя файла, иначе адрес сервера |
| Несколько файлов в папку | по узлу на файл; негодные названы с причиной, остальные добавлены |
| Текст профиля в поле добавления и в Source | как файл (§8, вопрос 3); признак — директива `remote` вместе с `client`, `tls-client`, `<ca>` или `<secret>` |
| Подписка, чьё тело — профиль | один узел, обновляется штатно |
| Профиль, которому не хватает логина или внешнего файла | одиночный импорт открывает форму нового узла заполненной (§8, вопрос 2); папка и подписка — отказ с причиной |
| Профиль с тем, чего ядро не умеет | отказ с причиной, узла нет |

Скрипты профиля не исполняются никогда. Исходник (`origin.raw`) — текст файла байт в байт, вид `ovpn`; «Regen from raw» пересобирает узел из него. После правки формой исходником становится тело, как у остальных схем.

### 2.2 Форма

Тип «OpenVPN» в «Add server» — после «OpenConnect (SSL VPN)». Та же форма — в окне узла, вкладка Settings, под блоками Tunnel routes и Tunnel ingress. Обе строятся по реестру.

| Блок | Поля | Раскрыт |
|---|---|---|
| без заголовка | Server\*, Port\*, Protocol (UDP / TCP), Username, Password | всегда |
| Certificates and keys | CA certificate\*, Client certificate, Client private key — многострочные, с кнопкой From file… | да |
| Control channel protection | Protection (None / tls-auth / tls-crypt / tls-crypt-v2), Key, Key direction (только tls-auth) | да |
| Encryption | Data ciphers, Fallback cipher, Packet authentication | нет |
| Advanced | Backup servers, Server certificate name, Compression (compress), Compression (comp-lzo), MTU, MSS fix, Ignore routes from the server | нет |

- `*` — обязательно. CA certificate не требуется, если в теле есть `tls.peer_fingerprint`.
- Сверху формы нового узла — кнопка «Load .ovpn file…»: заполняет поля разбором того же профиля.
- Остальные ключи (таймеры, маршруты, `pull_filters`, ограничения TLS, режим `static_key`) форма не рисует и не трогает; правятся на вкладке JSON.
- Узел в режиме `static_key`: блоки TLS скрыты.
- Маршруты и DNS от сервера — уже существующий переключатель «Only its own networks» и пресет Tunnel routes; второго переключателя нет.

### 2.3 Несколько серверов

Один сервер — `server`, `server_port`, `network`. Два и больше — `servers[]` в порядке файла, без `server`/`server_port` (ядро отвергает обе формы вместе). В форме первый сервер — Server/Port/Protocol, остальные — Backup servers, строка `адрес порт протокол`.

## 3. Тексты

Отказы — коды `warnings.json`; ниже заголовок и суть, в реестре полная форма (причина, что делать).

| Код | EN | RU |
|---|---|---|
| `ovpn_credentials_missing` | The profile asks for a username and password | Профиль требует логин и пароль |
| `ovpn_external_file` | The profile refers to a separate file: {value} | Профиль ссылается на отдельный файл: {value} |
| `ovpn_tap_unsupported` | TAP profiles are not supported, only TUN | Профили TAP не поддерживаются, только TUN |
| `ovpn_key_encrypted` | The private key is protected by a passphrase. Remove the passphrase and import again | Закрытый ключ защищён паролем. Снимите пароль и импортируйте снова |
| `ovpn_pkcs12_unsupported` | PKCS#12 keys are not supported. Use separate certificate and key blocks | Ключи PKCS#12 не поддерживаются. Нужны отдельные блоки сертификата и ключа |
| `ovpn_obfuscation_unsupported` | The profile uses XOR obfuscation (scramble), which the core does not support | Профиль использует XOR-обфускацию (scramble), ядро её не умеет |
| `ovpn_interactive_auth_unsupported` | The profile asks for a one-time code, which is not supported yet | Профиль требует одноразовый код, это пока не поддерживается |
| `ovpn_mode_unsupported` | This is a server profile, a client one is needed | Это профиль сервера, нужен клиентский |
| `ovpn_control_wrap_conflict` | The profile has more than one of tls-auth, tls-crypt and tls-crypt-v2 | В профиле сразу несколько из tls-auth, tls-crypt и tls-crypt-v2 |
| `ovpn_syntax_invalid` | The profile is damaged: line {line} | Профиль повреждён: строка {line} |

Строки формы нового узла: «Load .ovpn file…» / «Загрузить файл .ovpn…», «Fills the fields below from a profile» / «Заполняет поля ниже из профиля», «The profile asks for a username and password. Enter them to add the server.» / «Профиль требует логин и пароль. Введите их, чтобы добавить сервер.», «The profile refers to separate files: {files}. Choose them below.» / «Профиль ссылается на отдельные файлы: {files}. Выберите их ниже.».

Предупреждения, с которыми узел живёт, — коды общей спецификации п. 12 (`ovpn_cipher_unknown`, `ovpn_fragment_with_tcp`, `ovpn_proxy_ignored`, `ovpn_script_ignored`, `ovpn_dns_ignored`, `ovpn_connection_option_ignored`, `ovpn_directive_ignored`, `ovpn_directive_unknown`).

## 4. Отличия от общей спецификации

Сверено 22.12.2026 с `sing-box-lx` (`protocol/openvpn/client.go`) и `sing-openvpn` (`options_validation.go`).

| Что | Там | Здесь | Почему |
|---|---|---|---|
| Нет `remote-cert-tls` | не упомянуто | `tls.remote_certificate_tls: "none"` | без ключа ядро само проверяет назначение сертификата (`server`); профиль этого не просил, и старый сервер без такой пометки не подключился бы |
| `remote-cert-eku` | поле | поле, без `remote_certificate_tls` | вместе — отказ ядра |
| Пустой `auth-user-pass`, внешний файл | отказ | форма с заполненными полями | появилась форма |
| Опознание | только имя файла | имя файла или содержимое | §8, вопрос 3 |
| DNS и маршруты | новый пресет | существующий Tunnel routes | пресет уже знает `openvpn-client` |
| Схема реестра | новый `openvpn.json`, все поля | `openvpn-client.json`: поля формы и поля, которые ядро проверяет; прочее через `*` | как у OpenConnect |
| `fragment`, длительности | — | `fragment` ≥ 68; длительности ≥ 1 с, для ping — целые секунды | иначе отказ ядра |
| `static_key` | поля чужого режима снимаются | плюс `cipher` и `address` обязательны | иначе отказ ядра |

## 5. Контракт

Минорный бамп: `openvpn-client.json` (поля, `form`, `mappers.ovpn`), вид источника `openvpn_profile`, пространство `ovpn` в `MAPPER_ENGINE.md` и схеме, `origin.kind: "ovpn"`, коды §3, словари шифров и дайджестов, корпус `corpus/body/ovpn/` по списку общей спецификации п. 13.1, `corpus/form/openvpn-client_form.json`, раздел в `TASKS_LXBOX.md`. Многострочное поле — признак в `form` реестра, чтобы L×Box рисовал так же.

## 6. Вне объёма

`dev tap`, PKCS#12, ключ под паролем, XOR (ядро не умеет); одноразовый код; zip-архивы; прокси из профиля; ссылка для передачи узла; `openvpn-server`. Контейнер `amnezia-openvpn` в `vpn://` — только если его текст проходит тем же разбором без своего кода.

## 7. Критерии приёмки

1. `.ovpn` с встроенными блоками даёт узел, который принимает `sing-box check` и который подключается (публичный профиль AntiZapret).
2. Каждый отказ §3 показывает свой текст; узла нет, остальной конфиг собирается.
3. Узел создаётся формой без файла.
4. Правка во вкладке переживает сохранение, бэкап и пересборку; ключи вне формы на месте.
5. Корпус зелёный; все тела корпуса проходят `sing-box check`.
6. Прежние узлы `openvpn-client` из JSON не меняются, если ядро их принимало.

## 8. Вопросы владельцу

1. Вид формы нового узла и вкладки (§2.2), тексты (§3).
2. Профиль без логина или с отдельными файлами открывает заполненную форму, а не отклоняется. Меняет решение 28.09.2026.
3. Вставленный текст профиля принимается по содержимому. Меняет решение 28.09.2026.
