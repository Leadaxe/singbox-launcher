# SPEC 203 — удаление Направления с одной целью замены

Решение владельца (02.12.2026): удаление Направления в лаунчере — как в L×Box.

## Было

Кнопка Del на вкладке Directions удаляла Направление сразу, без подтверждения.
Правила, route_final и DNS-серверы на удалённый тег оставались висеть, их
снимал санитайзер при сборке. Окно «Links to the deleted Direction» после
удаления называло только группы, потерявшие члена.

## Стало

Перед удалением — окно «Delete Direction?»:

- строка «Direction X will be deleted.»;
- если на Направление ссылаются правила, route_final или DNS — выбор «Switch to»
  с одной целью замены. По умолчанию vpn-1 (если её нет — первая цель); пункта
  «без цели» нет. Цели — всё, что предлагается целью правила, кроме удаляемого
  Направления, его `-auto` и действий reject/drop;
- перечень задетого:
  - «These will switch to the chosen target:» — правила и пресеты (их
    outbound-переменные), «Default route», DNS-серверы (detour и
    outbound-переменные шаблонных серверов);
  - «These lose the link:» — detour и позиции цепочек, группы (члены и
    default), опции других Направлений (addOutbounds, в теле и USER-патче);
- если ссылок нет — «Nothing refers to it.», выбора нет.

На «Delete» Направление уходит, одиночные цели разом переходят на выбранную
цель (ссылки на `<tag>-auto` — туда же), остальные ссылки снимаются. Окно после
удаления не показывается — всё перечислено в подтверждении.

Не меняется: download_detour наборов правил, options.default и литеральное
умолчание отбора других Направлений (их по-прежнему снимает сборка).

## Тексты (общие с L×Box)

| EN | RU |
|---|---|
| Delete Direction? | Удалить Направление? |
| Direction %s will be deleted. | Направление %s будет удалено. |
| Nothing refers to it. | На него ничего не ссылается. |
| Switch to | Перевести на |
| These will switch to the chosen target: | Перейдут на выбранную цель: |
| Rules: %s | Правила: %s |
| Default route | Маршрут по умолчанию |
| DNS servers: %s | DNS-серверы: %s |
| These lose the link: | Потеряют ссылку: |
| Detour and chains: %s | Detour и цепочки: %s |
| Groups: %s | Группы: %s |
| Direction options: %s | Опции Направлений: %s |

Удалены ключи «Links to the deleted Direction» и «Direction %q was deleted.
Groups that linked to it lost that member: %s».
