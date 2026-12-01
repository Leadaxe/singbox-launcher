# SPEC 194 — OpenConnect: отпечаток сертификата с сервера и вкладка Network

Перенос из L×Box: задача 763 (кнопка «Fetch from server» под вариантом
«Pinned fingerprint») и 764 (вкладка Network узла OpenConnect «как у
Tailscale»). Повод — владелец 30.11.2026 не нашёл этого в лаунчере.

## 1. Отпечаток сертификата: где снимать

| Режим | Откуда идёт TLS-рукопожатие |
|---|---|
| local (classic и daemon) | процесс лаунчера |
| удалённая машина | **тоже процесс лаунчера** |

Почему не с машины: в `StartedService` ядра нет RPC, который делает
произвольное TLS-подключение (есть только `GetTailscaleCertificate`), а свой
RPC на машину — задача ядру/lxd без пользы для типового случая: сертификат
шлюза один и тот же, откуда ни смотри. Оговорка (в подсказке не пишется,
только здесь): шлюз за SNI-маршрутизатором или с разными сертификатами по
путям может отдать машине другой лист; `detour` узла не учитывается. Если
это станет проблемой — отдельная задача ядру.

Маршрут: обычный сокет лаунчера. При включённом VPN — через туннель по
правилам, без VPN — напрямую (как в L×Box).

## 2. Кнопка в форме

Форма узла строится от реестра (`ui/configurator/dialogs/node_form_view.go`)
и имён схем не знает. Поэтому:

- Движок формы ищет действие поля по схеме и ключу поля в таблице
  `nodeFormFieldActions` (`ui/configurator/dialogs/node_form_action.go`) и
  рисует справа от поля кнопку, под полем строку ошибки; про само действие он ничего не
  знает.
- Действие для OpenConnect (`tls.peer_fingerprint`) регистрирует
  `node_form_certpin.go` из `init`. Кнопка видна везде, где рисуется форма:
  окно `Source — <узел>` (вкладка Settings) и диалог добавления сервера.
  Атрибута в `contract/registry` не заводится (в L×Box тоже прошито в
  форме): контракт не меняется.

Поведение (как 763):

1. Справа от поля варианта `Pinned fingerprint`, в одной строке с ним, — кнопка `Fetch from server` (владелец 30.11.2026).
   Видна вместе с полем (только при выбранном варианте).
2. Адрес — из поля `server` формы: `host`, `host:port`,
   `https://host[:port][/path]`, `[v6]:port`, голый IPv6; порт по умолчанию
   443. SNI — `tls.server_name` формы, иначе хост.
3. TCP 10 с, рукопожатие 10 с, цепочка не проверяется, берётся лист.
   Во время запроса кнопка неактивна, подпись `Fetching…`.
4. Ошибка — строка под кнопкой цветом ошибки: `Enter the server address
   first.`, `Server not found.`, `Timed out.`, `The server did not answer
   with TLS.`, иначе текст ошибки.
5. Успех — диалог `Pin this certificate?`: Issued to (CN, иначе DN
   целиком), Issued by, Valid until (`2006-01-02`), Fingerprint (выделяемый
   текст); кнопки `Cancel` / `Use`.
6. `Use` — в поле одно значение `pin-sha256:<base64 SHA-256 от DER SPKI>`,
   прежние заменяются; дальше как ручная правка поля (onChange формы).

Код без Fyne — `core/certpin` (`ParseTarget`, `Fetch`, `Info`).

## 3. Вкладка Network

Где: окно Info узла (список Servers → Info), как вкладка Network у
Tailscale: после Details, перед Diagnostics. В окне `Source — <узел>`
вкладок состояния нет ни у одного протокола (это окно правки источника,
ядро там не при чём) — не добавляется.

Когда есть: узел `openconnect` и `ac.OpenConnectAvailable(цель окна)` —
daemon-режим своего ядра или удалённая машина. В classic канала нет —
вкладки нет (как у Tailscale).

Данные: кеш стрима `SubscribeOpenConnectStatus`, уже поднятого для входа
(SPEC 167 §2.5). В `services.OpenConnectStatus` добавляется
`Tunnel *OpenConnectTunnel{Server, Flavor, Transport, MTU, ConnectedSince,
IPv4, IPv6, DNS}` из `OpenConnectTunnelInfo` (nil — ядро старее или
туннеля нет). Признак перемены для строки списка (`changed` в `Apply`)
не меняется. Вкладка перечитывает кеш раз в секунду и перерисовывается
только при смене показываемого.

| Условие | Вид |
|---|---|
| ядро цели не работает | `Start VPN to see the network.` |
| стрим ещё не дал кадра | индикатор загрузки |
| узла нет в снимке | `The node is not in the running config.` |
| `connected` | строки ниже |
| `auth-pending` или висит челлендж | `State: Waiting for sign-in`, текст ядра, кнопка `Sign in` (тот же диалог входа на главном окне, окно поднимается) |
| `connecting` | `State: Connecting…` |
| `error` | `State: Error`, строка `Error` — текст ядра |
| иное слово ядра | `State:` — `StateText`, иначе слово |

Строки при `connected` (пустое значение — строки нет):

```
State      Connected · since 14:20
Gateway    fw2.example.com:42319 · fortinet
Transport  DTLS
Address    10.212.134.5 · fd00::5
DNS        10.0.0.1, 10.0.0.2
MTU        1350
```

- `since`: тот же день — `15:04`, иначе `2006-01-02 15:04`, местное время;
  `ConnectedSince == 0` — просто `Connected`.
- Address: у префикса хоста (`/32`, `/128`) длина отброшена.
- Строки адресов — только при `connected`.
- Каждая строка — выделяемое значение и кнопка копирования справа (согласовано с владельцем 30.11.2026).

Приватность: шлюз, адреса и DNS не пишутся в журнал и Debug API.

## 4. Не делается

- Сети split-include/exclude — ядро не отдаёт.
- Снятие отпечатка с машины (§1).

## 5. Проверка

- Тест `core/certpin`: локальный TLS-сервер → pin = SHA-256 от
  `RawSubjectPublicKeyInfo`, проходит `pattern` реестра; разбор адреса.
- Вживую — шлюз OpenConnect владельца, с его разрешения на пересборку.
