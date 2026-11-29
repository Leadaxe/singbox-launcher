# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- Rule match counts: the Traffic Profiler has a **By rule** tab — every route and DNS rule of the running core with its matches and traffic since the core started, the final of each list, and a "Show never matched" box that adds rules with no matches (hidden by default); clicking a route rule opens Live filtered by it. Daemon mode and remote machines with core 1.14.4-lx.39+; not in classic. The Traffic profiler button moved from Diagnostics to the Core Status block of the Local tab, as on Remote.
- WARP in one press: on an empty Sources list the wizard offers **Get free WARP servers**. It registers WireGuard and MASQUE accounts (saved registrations are reused), checks 10 candidates per transport one by one with a temporary core without TUN, and keeps the first working AmneziaWG and MASQUE nodes in a new `WARP` folder shown as an auto-select group. When something fails the window names the step; for registration it lists each host with the stage (DNS, TCP, TLS, HTTP, Response). If plain attempts get no answer, registration is retried with the first TLS message split into two records. The Get WARP window now has Auto and Manual tabs, both with the line "By using WARP you agree to the Cloudflare terms." The default AWG masquerade domain is `www.microsoft.com`.
- Node diagnostics: type any address or pick a ready check or a recent one; the reply shows status, redirect chain, response headers (collapsed under "Headers (N)") and the body (binary bodies are not drawn), plus the core's connection-test stage tree with the failing stage highlighted (daemon mode and remote machines).
- Fixed: an `awg://<base64 .conf>` link with a `#` comment under `[Peer]` (Proton server names) and a `vmess://` link with `#` in the server name produced no node. The `[Peer]` comment now becomes the node name when the link has no `#name`.
- Fixed: a MASQUE node whose `ip` or `ipv6` address has no prefix length got a false "wrong type" warning, and the address was dropped from non-hand-written nodes. A bare address is now read as /32 or /128, the way the core reads it.

### Technical / Internal
- Debug API: `POST /debug/notify` `{"title"?, "body"?}` shows a test system notification the way the launcher does — to check that notifications reach the notification center.

## RU
### Основное
- Счётчики срабатываний правил: в Traffic Profiler вкладка **By rule** — все route- и DNS-правила работающего ядра со срабатываниями и трафиком с момента его старта, финал каждого списка и галка «Show never matched», добавляющая несработавшие правила (по умолчанию скрыты); нажатие на route-правило открывает Live с фильтром по нему. Daemon-режим и удалённые машины с ядром 1.14.4-lx.39+; в classic нет. Кнопка Traffic profiler переехала из Diagnostics в блок Core Status вкладки Local — как на Remote.
- WARP одной кнопкой: на пустом списке Sources визард предлагает **Get free WARP servers**. Кнопка регистрирует аккаунты WireGuard и MASQUE (сохранённые регистрации переиспользуются), по очереди проверяет 10 кандидатов на транспорт временным ядром без TUN и оставляет первые рабочие узлы AmneziaWG и MASQUE в новой папке `WARP`, свёрнутой в группу автовыбора. При сбое окно называет шаг; у регистрации — строка на каждый хост со стадией (DNS, TCP, TLS, HTTP, Response). Если обычные попытки остались без ответа, регистрация повторяется с первым TLS-сообщением, разбитым на две записи. В окне Get WARP теперь вкладки Auto и Manual, на обеих строка «By using WARP you agree to the Cloudflare terms.». Домен маскировки AWG по умолчанию — `www.microsoft.com`.
- Диагностика узла: можно вписать свой адрес или выбрать готовую проверку либо недавний адрес; в ответе — статус, цепочка редиректов, заголовки (свёрнуты в «Headers (N)») и тело (двоичное не рисуется), а также дерево этапов проверки соединения ядром с выделенным этапом сбоя (daemon-режим и удалённые машины).
- Исправлено: ссылка `awg://<base64 .conf>` с комментарием `#` под `[Peer]` (имена серверов Proton) и ссылка `vmess://` с `#` в имени сервера не давали узла. Если в ссылке нет `#имя`, комментарий под `[Peer]` становится именем узла.
- Исправлено: у узла MASQUE адрес `ip` или `ipv6` без длины префикса получал ложное предупреждение «wrong type», а у узлов, написанных не вручную, адрес снимался. Теперь голый адрес читается как /32 или /128 — так же, как его читает ядро.

### Техническое / Внутреннее
- Debug API: `POST /debug/notify` `{"title"?, "body"?}` показывает тестовое системное уведомление тем же путём, что и лаунчер, — проверить, доходят ли уведомления до центра уведомлений.
