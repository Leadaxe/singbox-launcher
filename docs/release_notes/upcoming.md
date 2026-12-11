# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **Target pickers open as a window with search.** Detour server, the outbound of a rule, the DNS server detour and «Add member» of an auto group used to drop down a list that the window edge cut to a few rows when the field sat low (the folder Detour showed three rows with a tiny scrollbar). Now they open a centered window with a search field: typing filters every branch at once, Enter takes the only match; the × in the header or Esc closes. Branches, check mark and counters are as before.
- **A new folder asks for its name.** «Add folder» opens a small «New folder» window with the suggested name selected — type over it or press Enter; × or Esc creates nothing. Folders also get **Rename…** in the right-click menu (before, the name changed only through Edit → Settings → Save).
- **Duplicate a folder with its servers.** «Duplicate…» in a folder's right-click menu asks for a name («<name> copy») and puts the copy right under the original, turned off — turned on, its servers would at once join every Direction and group next to the original's. Servers and auto nodes, tag prefix/postfix and the folder detour are copied; links inside the folder (a server's detour to a sibling, an auto node's members) point into the copy, links from outside keep pointing at the original. Not copied: Replace with a group, hop chains in the folder, Tailscale state directories (a Tailscale node of the copy signs in as a new machine). Same as L×Box.
- **Order of remote machines.** «Order» next to «+ Add» in MACHINES opens a «Machine order» window: drag a machine by its ⠿ grip, the list behind it follows at once and the order is kept; «A–Z» sorts by name once. The list is now in the order machines were added (it was alphabetical), and a new machine always goes to the end.
- Folder settings: the tag variables hint is readable in the dark theme, and the Detour hint is one line.
- **Comments in a node's JSON.** «Apply JSON» in a server's window accepts lines commented out with `#`, `//` or `/* */`, the same as the rest of the launcher. Before, it refused with «Invalid JSON: invalid character '#'». A commented-out line does not reach the config. The JSON tab then shows the node as you wrote it, comments included («The node as you wrote it. Commented-out lines do not reach the config.»).
- A node written in JSON keeps the obfuscation you set in Settings after «Regen from raw». Before, Regen rebuilt the node from the old JSON and quietly brought back the old values.

### Technical / Internal
-

## RU
### Основное
- **Выбор цели — окном с поиском.** Detour server, outbound правила, detour DNS-сервера и «Add member» авто-группы раньше открывали выпадающий список, который край окна обрезал до нескольких строк, если поле стояло низко (Detour папки — три строки с микропрокруткой). Теперь открывается окно по центру с поиском: ввод фильтрует все ветки сразу, Enter берёт единственное совпадение; закрывает крестик в шапке или Esc. Ветки, галка и счётчики — как были.
- **Новая папка спрашивает имя.** «Add folder» открывает окошко «New folder» с выделенным предложенным именем — печатайте поверх или Enter; крестик или Esc — папка не создаётся. У папки в меню правого клика появился **Rename…** (раньше имя менялось только через Edit → Settings → Save).
- **Копия папки с серверами.** «Duplicate…» в меню правого клика по папке спрашивает имя («<имя> copy») и ставит копию сразу под оригиналом, выключенной — включённая сразу встала бы во все Направления и группы рядом с оригиналом. Копируются серверы и авто-узлы, префикс/постфикс тега и detour папки; ссылки внутри папки (detour сервера на соседа, состав авто-узла) ведут в копию, ссылки снаружи — по-прежнему в оригинал. Не копируются: свёртка в группу, цепочки в папке, каталоги Tailscale (узел Tailscale копии входит как новая машина). Как в L×Box.
- **Порядок удалённых машин.** «Order» рядом с «+ Add» в панели MACHINES открывает окно «Machine order»: машина перетаскивается за ручку ⠿, список за окном переставляется сразу, порядок сохраняется; «A–Z» — разово расставить по имени. Список теперь в порядке добавления (раньше был по алфавиту), новая машина всегда встаёт в конец.
- Настройки папки: подсказка про переменные тега читается в тёмной теме, подсказка под Detour — одна строка.
- **Комментарии в JSON узла.** «Apply JSON» в окне сервера принимает строки, закомментированные `#`, `//` или `/* */`, как и остальной лаунчер. Раньше отвечал «Invalid JSON: invalid character '#'». Закомментированная строка в конфиг не попадает, а вкладка JSON после этого показывает узел так, как вы его написали, с комментариями.
- У узла, написанного в JSON, обфускация из Settings переживает «Regen from raw». Раньше Regen пересобирал узел из прежнего JSON и молча возвращал старые значения.

### Техническое / Внутреннее
-
