# SPEC 196 — OpenConnect: понятная ошибка сертификата и кнопки решения

Повод — полевой случай 30.11.2026: узел `🇮🇱 Forti Israel` (fortinet, машина
`home`, detour `Jump server`) стоит в `error` с текстом ядра
`send Fortinet authentication request: Get "https://…": tls: failed to verify
certificate: x509: certificate signed by unknown authority`. Причина — сервер
не прислал промежуточный сертификат (браузеры докачивают его по AIA, Go —
нет). Строка узла обрезала текст до «send Fortinet authentication…»,
вкладка Network показывала его сырым, решения лаунчер не предлагал.

Решение владельца 30.11.2026: вариант A — сертификат для разбора лаунчер
снимает сам (тем же рукопожатием, что Fetch from server, SPEC 194 §1), без
изменений ядра. Узел и роутер руками не чинятся: случай — стенд.

## 1. Классы ошибки

Сначала по тексту ошибки ядра (`OpenConnectStatus.Error`), без сети:

| Признак в тексте | Класс |
|---|---|
| `does not match any configured fingerprint` | pin mismatch |
| `certificate has expired or is not yet valid` | expired |
| `certificate is valid for`, `not valid for any names` | name mismatch |
| `signed by unknown authority` | unknown authority → проба (ниже) |
| `failed to verify certificate`, `x509:` | прочая ошибка сертификата |

Нет признаков — это не ошибка сертификата, вкладка ведёт себя как раньше.

Unknown authority уточняется пробой: рукопожатие из процесса лаунчера с
адресом и SNI узла, цепочка не проверяется, берётся вся присланная цепочка.

| Что видно в цепочке | Класс |
|---|---|
| лист подписан сам собой | self-signed |
| цепочка проверяется системным хранилищем этого компьютера | missing root on the core's machine |
| издателя листа в цепочке нет, у листа есть AIA, докачанный издатель подписал лист и сам проверяется системным хранилищем | incomplete chain |
| верх цепочки — самоподписанный CA не из системы | private CA |
| иначе / проба не удалась | unknown authority (общий) |

## 2. Что видит пользователь

- **Строка узла** в списке: вместо обрезанного текста — короткий класс
  (`Certificate chain incomplete`, `Certificate expired`, …). Для прочих
  ошибок — как раньше.
- **Вкладка Network** окна узла: `State: Error`, затем блок:
  заголовок класса, одна-две фразы причины, сведения о сертификате
  (кому выдан, кем, до какого числа), кнопки решения, ниже — исходный текст
  ядра (выделяемый) с Copy. Проба запускается сама при открытии вкладки
  с ошибкой unknown authority; пока идёт — строка `Checking the server
  certificate…`. Если проба не удалась — `Could not get the certificate
  from this computer: <причина>` и общие кнопки.

## 3. Кнопки и что они меняют в узле

| Класс | Кнопки (первая — основная) |
|---|---|
| incomplete chain | **Trust intermediate certificate**, Pin server certificate, Skip verification |
| missing root | **Trust root certificate**, Pin, Skip |
| self-signed | **Pin server certificate**, Skip |
| private CA | **Trust <CN>**, Pin, Skip |
| expired | Pin server certificate, Skip |
| name mismatch | **Use name <имя из сертификата>** (одно на каждое имя, до 3), Pin, Skip |
| pin mismatch | **Pin new certificate** |
| общий unknown authority / прочее | Pin, Skip |

Pin требует снятого листа: если проба не делалась (expired, name, pin
mismatch) — она делается по нажатию.

Каждая кнопка открывает подтверждение с тем, что будет записано:

- **Trust …** — сведения о сертификате; для промежуточного — откуда скачан
  (AIA URL) и «Signed the server certificate · Chains to a trusted root».
  Пишет PEM сертификата строками в `tls.certificate_authority` (добавляет к
  имеющимся, повтор не дублирует). Ядро добавляет его к системному пулу,
  проверка остаётся строгой и переживает перевыпуск листа. Если у узла
  задан `tls.certificate_authority_path` — кнопка не пишет, а говорит
  править узел в Конфигураторе (ядро не принимает путь и PEM вместе).
- **Pin …** — тот же диалог, что `Pin this certificate?` (SPEC 194) плюс
  предупреждение «пин перестанет совпадать, когда сервер перевыпустит
  сертификат». Пишет `tls.peer_fingerprint = [pin-sha256:…]`, снимает
  `tls.insecure`.
- **Skip verification** — подтверждение с предупреждением о перехвате.
  Пишет `tls.insecure = true`.
- **Use name X** — пишет `tls.server_name = X`.

AIA качается только по `http`/`https`, не больше 64 КиБ, 10 с; DER или PEM.
Непроверенный сертификат не предлагается.

## 4. Запись и применение

Узел ищется в состоянии цели по тегу: свой сервер в корне или член папки с
тем же сырым тегом. Узел подписки не правится (подписка перезапишет) —
вместо кнопок строка `The node comes from a subscription: ask the provider
to fix the server certificate.`; не найден — `Edit the node in the
Configurator.`

- Тело узла меняется в `tls`; у узла с источником `singbox` источник
  переписывается тем же телом (как форма, SPEC 167); вердикт ядра снимается
  (`RevalidateCoreVerdictAfterBodyChange`).
- **Этот компьютер:** запись `state.json`, dirty-маркеры, событие
  `StateChanged` (открытый Конфигуратор предложит перечитать); ядро
  работает — перезапуск с пересборкой (как Rebuild & restart).
- **Удалённая машина:** под `MachineStateLock`, пересборка
  `MachineConfigRebuildFunc`, доставка `RemoteRegistry.Deploy` — та же
  цепочка, что авто-деплой (SPEC 164).

Итог — строка под кнопками: `Applied. Waiting for the core…` или текст
ошибки.

## 5. Не входит

- Изменения ядра (код ошибки, цепочка в статусе) — вариант B, не заказан.
- Классический режим своего ядра: стрима статуса нет, ошибку лаунчер не
  видит (как и раньше).
- Проба через detour или с машины.
