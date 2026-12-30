# Протокол выпуска релизов и пререлизов

**🌐 Язык**: [English](RELEASE_PROCESS.md) | Русский

Документ описывает, как выпустить **stable-релиз** (`vX.Y.Z`) и **пререлиз** (`vX.Y.Z-N-gSHA-prerelease`). Canonical-source для процедуры: если что-то в других документах противоречит — править здесь, остальное приводить в соответствие.

Смежные документы:
- **`.github/workflows/README.md`** — механика CI: run-modes, генерация версий, job'ы, команды `gh workflow run`.
- **`AGENTS.md`** — общий scope агента, обязанности при закрытии задачи.
- **`docs/release_notes/`** — per-version release notes, источник тела релиза для CI.

---

## 0. Что меняет CI, что делаете вы

CI (`ci.yml`, job `release`) собирает страницу релиза скриптом `scripts/release_body.py`:

1. **Таблица файлов** — ссылки на все файлы релиза, как установить, контрольные суммы. Её делает скрипт, не ваша забота.
2. **English** — весь `## EN`, открытый. Ничего не сокращается.
3. **Technical / Internal** и **На русском** — свёрнуты; русский текст тоже полный.

Главное ставьте первым и каждый пункт начинайте жирной фразой от 12 до 160 знаков: из них бот поддержки собирает пост в чате — первый пункт каждого раздела `###`, потом остальные по порядку.

Посмотреть страницу до релиза: `python3 scripts/release_body.py vX.Y.Z docs/release_notes/X-Y-Z.md`.

Заметки читаются из **`docs/release_notes/<slug>.md`** (шаг `Read release notes`). Где `<slug>` = `VERSION` без ведущего `v`, с `-` вместо `.`.

| VERSION                               | SLUG                                  | файл                                                         |
|---------------------------------------|---------------------------------------|--------------------------------------------------------------|
| `v0.8.7`                              | `0-8-7`                               | `docs/release_notes/0-8-7.md`                                |
| `v0.8.7-1-g50c7352-prerelease`        | `0-8-7-1-g50c7352-prerelease`         | `docs/release_notes/0-8-7-1-g50c7352-prerelease.md`          |

Вторая строка — пример имени: своего файла у пререлиза обычно нет (§2.2).

**Файл обязателен.** Если его нет — CI падает на шаге `Read release notes` ещё до создания релиза, с инструкцией в логе. Это by design: per-version файл — единственный источник тела релиза, чтобы исключить протечку контента из агрегированных index-файлов.

Для пререлизов CI дополнительно префиксит тело баннером `> ⚠️ **Pre-release build** off \`$VERSION\` — for testing only, ...` — руками писать не надо.

---

## 1. Stable-релиз — `vX.Y.Z`

### 1.1. Pre-flight

1. На `develop` всё зелёное — **по CI, не по локальному прогону**. Полный прогон тестов, `go vet`, линтер и сборки всех платформ (включая Win7-джобу на go1.20) перед релизом выполняются ТОЛЬКО в CI; локально `go test ./...`, `go vet ./...` по всему репозиторию и Win7-сборка не запускаются — даже «один раз перед релизом» (машина разработчика перегружена, полный локальный прогон идёт десятки минут и не покрывает ни чужие ОС, ни go1.20). Локально достаточно `go build ./...`.
   ```bash
   # ci.yml на push в develop сам НЕ стартует (только main / PR / dispatch) — запускаем руками:
   gh workflow run ci.yml --ref develop -f run_mode=tests
   gh run list --workflow=ci.yml --branch develop -L 1          # взять ID
   gh run watch <ID> --exit-status                               # дождаться
   gh run view <ID> --log-failed                                 # если красное — смотреть упавшие шаги
   # Затем сборки всех платформ (Win7 в их числе), без публикации релиза:
   gh workflow run ci.yml --ref develop -f run_mode=build
   ```
   Красное — чинится отдельным заходом (правка → push → повторный dispatch), пока оба прогона не зелёные. Линтер (`golangci-lint`) и проверка контракта идут в CI на PR в `main`; линтер обрезает повторы одного правила (`max-same-issues`) — полный список брать из лога, а не чинить по три находки за круг. Workflow `Contract` на `develop` идёт сам на каждый push — он тоже должен быть зелёным.
2. `develop` — прямой потомок последнего stable-тега. Проверка:
   ```bash
   git fetch --tags
   git describe --tags --exclude='*-prerelease'
   # Должно быть что-то вроде v0.8.7-N-gSHA; если далеко отошло — подумайте, нужен ли промежуточный пререлиз
   ```
3. `docs/release_notes/upcoming.md` накопил пункты по всем фичам/багам, вошедшим в релиз. Формат — как в существующих файлах: `EN` с разделами `Highlights` и `Technical / Internal`, `RU` с разделами `Основное` и `Техническое / Внутреннее`. Пункты `Highlights` / `Основное` — для пользователя: без номеров спек и ссылок на них. В техническом разделе ссылка на спеку допустима, и её текст говорит, о чём спека, а не называет номер.
4. **Pinned dependencies** (см. §5):
   - **`internal/constants.RequiredCoreVersion`** — соответствует версии форка `sing-box-lx`, на которой проводилось финальное QA релиза (fork-тег вида `X.Y.Z-lx.N`). Если вышел новый форк-релиз (или в upstream SagerNet появился критичный CVE/breaking-fix, который форк ребейзит) и решили бампнуть — отдельный коммит `chore(core): pin sing-box-lx X.Y.Z-lx.N` **до** тега, в нём же `scripts/update_core_pins.sh` (суммы архивов ядра, `core/core_pins.txt`), плюс пометка в release-notes. Win7 (`windows/386`) теперь тоже на форке (ассет `windows-386-legacy-windows-7`, с lx-сборки) — отдельной константы нет. Подробности — §5.1.
   - **`internal/constants.RequiredTemplateRef`** — source-default. Вручную не редактировать; CI-сборки инжектят SHA через `-ldflags`. Source-default бампится в §1.5 (post-flight).
   - **`bin/wizard_template.json`** на `develop` отражает финальное состояние шаблона. Никаких полузатёртых правок от чужого PR.

### 1.2. Перенос upcoming.md → per-version

1. `git mv docs/release_notes/upcoming.md docs/release_notes/X-Y-Z.md` (для v0.8.8 → `0-8-8.md`).
2. Причесать: убрать черновые TODO, добить недостающее, структурировать по подсекциям (`Resilience & observability`, `Security`, `Fixed`, `Template defaults`, `Migration notes` и т.п. — см. `0-8-7.md` как образец).
3. **Создать новый пустой `upcoming.md`** из шаблона:
   ```markdown
   # Upcoming release — черновик

   Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

   ## EN
   ### Highlights
   -

   ### Technical / Internal
   -

   ## RU
   ### Основное
   -

   ### Техническое / Внутреннее
   -
   ```
4. Обновить `RELEASE_NOTES.md` (index репо): добавить строку в таблицу «Последний релиз / Latest release» и, опционально, короткую «Выжимку (RU) / Highlights (EN)» вверху.
5. Один коммит в `develop`: `docs(release): v0.8.8 notes`.

### 1.3. Мердж в main и тег

CI запускается **только на push тега**, и тег нужен **отдельной командой** (см. `.github/workflows/README.md` §⚠️):

```bash
git checkout main
git pull --ff-only
git merge --no-ff develop -m "Merge branch 'develop' into main"
git push origin main

# Теперь отдельно — тег
git tag -a vX.Y.Z -m "Release vX.Y.Z"
git push origin vX.Y.Z
```

**Не** делать `git push origin main --tags` — GitHub в этом случае отправит только событие по ветке, и запустятся одни тесты, без build/release.

> ⚠️ После этого шага тег сидит на merge-коммите в `main`, который **не** является предком `develop`. Пока не выполнен §1.5 (merge `main` → `develop` обратно) — `develop` отстаёт от тега, `git describe` на develop возвращает старый тег, следующий пререлиз получит кривое имя. **§1.5 — обязательный, не забыть.**

### 1.4. Проверка CI

```bash
gh run list --workflow=ci.yml --limit 3
gh run watch <RUN_ID> --exit-status
```

На финише ожидаем:
- 6 артефактов: `macos.zip`, `macos-catalina.zip`, `win64-setup.exe` (установщик Inno Setup, [SPEC 140](../SPECS/140-F-C-WINDOWS_INSTALLER/SPEC.md): тот же набор, что `win64-full`, без `portable.txt`; собирает job `build-windows-installer`), `win64.zip`, `win64-full.zip` (exe + запиненное ядро + wintun + шаблон + Mesa3D в `mesa3d/`; набор готовит `build/installer/stage_win64_full.sh` из констант кода), `win7-32.zip` + `checksums.txt` (со строкой установщика).
- Release опубликован (`isDraft=false`, `isPrerelease=false`).
- Страница начинается с таблицы файлов, каждая ссылка в ней открывается, список изменений полный, `На русском` раскрывается.

### 1.5. Post-flight: вернуть main в develop

После релиза merge-коммит в `main`, на котором сидит тег, **не** является предком `develop`. Если это не починить, следующая работа на develop будет идти «не от тега», `git describe` на develop будет возвращать старый тег, и имя следующего пререлиза станет кривым.

```bash
git checkout develop
git fetch origin
git merge --no-ff origin/main -m "chore: merge main (vX.Y.Z tag) back into develop"
git push origin develop
# Проверка: git describe на develop теперь показывает vX.Y.Z-N-gSHA
```

**Затем — бампнуть source-default `RequiredTemplateRef`** в `internal/constants/constants.go` на свежий `origin/main` HEAD. Это нужно для `go run .` и нестандартных билдов без CI-инжекции; CI-сборкам безразлично.

```bash
NEW_REF="$(git rev-parse origin/main)"
# Открыть internal/constants/constants.go и заменить значение RequiredTemplateRef на $NEW_REF.
git commit -m "chore(constants): bump RequiredTemplateRef source-default" -- internal/constants/constants.go
git push origin develop
```

См. §5 «Pinned dependencies» — почему source-default нужен и как он отличается от ldflags-инжекции.

### 1.6. Verify

- `gh release view vX.Y.Z --json isPrerelease,isDraft` → `{isPrerelease:false, isDraft:false}`; `gh api repos/Leadaxe/singbox-launcher/releases/latest --jq .tag_name` → `vX.Y.Z`.
- Один из артефактов действительно запускается локально.
- Скрипт установки macOS работает: `curl ... install-macos.sh | bash -s -- vX.Y.Z`.
- Homebrew: cask в [Leadaxe/homebrew-tap](https://github.com/Leadaxe/homebrew-tap) несёт `vX.Y.Z`. Tap обновляет себя по расписанию за несколько часов после релиза; сразу — `gh workflow run update-homebrew-cask.yml --repo Leadaxe/homebrew-tap`.

---

## 2. Пререлиз — `vX.Y.Z-N-gSHA-prerelease`

Используется, когда хочется собрать билды поверх `develop` для ручного тестирования новой фичи, но ещё не готовы к stable.

### 2.1. Pre-flight

1. На `develop` всё зелёное.
2. `develop` — потомок последнего stable-тега (иначе CI сгенерит кривой describe).
3. **Если решили бампнуть `RequiredCoreVersion`** для пре-релиза (например, тестируете обновление под новый sing-box) — отдельный коммит **до** запуска workflow, чтобы CI собрал бинарник с новой константой. `RequiredTemplateRef` руками не трогаем — CI инжектит SHA текущего HEAD автоматически.
4. Вычислить SLUG **локально**, ровно как это сделает CI:
   ```bash
   git fetch --tags
   VER="$(git describe --tags --always --exclude='*-prerelease')-prerelease"
   SLUG="${VER#v}"; SLUG="${SLUG//./-}"
   echo "docs/release_notes/${SLUG}.md"
   # Например: docs/release_notes/0-8-7-1-g50c7352-prerelease.md
   ```

### 2.2. Release notes — два пути

CI сначала ищет `docs/release_notes/<SLUG>.md` (путь из 2.1). Если файла нет — для пререлизов CI **автоматически фоллбэкается на `docs/release_notes/upcoming.md`** (для stable-тегов фоллбэка нет, файл обязателен).

**Почему есть fallback.** Slug пререлиза содержит short-SHA текущего HEAD. Любой commit (в том числе с release-notes файлом) меняет HEAD, и slug становится новым — файл, который вы только что закоммитили под старый slug, оказывается «не той версии» и CI его не находит. Структурный chicken-and-egg, решается fallback'ом.

**Путь А — ничего не делать (типичный случай).** На `develop` уже есть актуальный `upcoming.md` с пунктами по всем фичам/багам после последнего stable. Достаточно убедиться что он отражает то, что хочется в пререлиз, и сразу переходить к 2.3 — CI возьмёт его.

**Путь Б — отдельный per-prerelease файл (опционально).** Если хочется чтобы в release-теле было что-то отличное от текущего черновика (например, узкий QA-build под конкретную фичу) — создайте `docs/release_notes/<SLUG>.md`:

1. Содержимое: 1–3 пункта что нового в этом пререлизе поверх последнего stable. Формат:
   ```markdown
   ## Highlights (EN)

   - **<feature>** — one-line summary for the user.

   Everything from **vX.Y.Z** is included — see the [vX.Y.Z release notes](https://github.com/Leadaxe/singbox-launcher/releases/tag/vX.Y.Z).

   ## Основное (RU)

   - **<фича>** — одно предложение для пользователя.

   Всё из **vX.Y.Z** уже внутри — см. [release notes vX.Y.Z](https://github.com/Leadaxe/singbox-launcher/releases/tag/vX.Y.Z).
   ```
2. Коммит на `develop`: `docs(release): notes for <SLUG>`. Запушить.
3. **Важно:** после commit slug сместится (HEAD изменился). Точное попадание под новый slug — это redo рутина с rename + amend; на практике проще положиться на fallback из Пути А либо принять что точный файл может не сматчиться → CI всё равно возьмёт `upcoming.md`.

> Баннер `⚠️ Pre-release build` добавляет **CI** автоматически — в файл его писать не надо.

### 2.3. Запустить workflow

```bash
gh workflow run ci.yml --ref develop -f run_mode=prerelease -f skip_tests=false
# Если уверены в тестах и хочется быстрее:
gh workflow run ci.yml --ref develop -f run_mode=prerelease -f skip_tests=true
# Только определённые платформы:
gh workflow run ci.yml --ref develop -f run_mode=prerelease -f skip_tests=true -f "target=macOS Win64"
```

### 2.4. Дождаться сборки

```bash
# ID последнего запущенного run:
RUN_ID="$(gh run list --workflow=ci.yml --limit 1 --json databaseId -q '.[0].databaseId')"
gh run watch "$RUN_ID" --exit-status
```

При успехе CI сам:
- создаст аннотированный тег `vX.Y.Z-N-gSHA-prerelease`;
- создаст GitHub Release с `prerelease=true`;
- соберёт страницу: баннер `⚠️ Pre-release build`, таблица файлов, ваш `<SLUG>.md` в свёрнутом виде;
- приложит артефакты + `checksums.txt`.

> Раньше релиз создавался в **draft** и нужно было вручную снимать draft + править body. С новым CI это не требуется: `isDraft=false` из коробки, body уже чистый.

### 2.5. Verify

```bash
gh release view "<TAG>" --json isDraft,isPrerelease,name,url
# Ожидаем: {"isDraft":false, "isPrerelease":true, ...}
```

---

## 3. Траблшутинг

### CI падает на «Release notes file not found»

Это ровно то, что мы документируем — файл `docs/release_notes/<slug>.md` обязателен. Создайте его (см. §1.2 или §2.2), запушьте в `develop`, перезапустите workflow / перепушьте тег.

### `git describe` на develop возвращает старый тег

Значит после прошлого релиза `main` не был слит обратно в `develop`. Либо делайте §1.5, либо `git merge --no-ff origin/main` прямо сейчас одним коммитом. Пока не починено, пререлиз сгенерирует имя от старого тега.

### Выпустили релиз, а в теле посторонние блоки чужих версий

Такого не должно быть: CI читает только `docs/release_notes/<slug>.md`. Если увидели — проверить:
1. В логах шага `Read release notes` есть строка `✓ Using release notes from: ...` с ожидаемым путём.
2. Сам файл `docs/release_notes/<slug>.md` не содержит посторонних блоков.
3. Горячий фикс для уже опубликованного релиза: `gh release edit <tag> --notes-file <clean-body>.md`.

### Запушили `main` и тег одной командой, build не стартовал

См. `.github/workflows/README.md` §⚠️ — GitHub в этом случае шлёт только событие по ветке. Перепушьте тег отдельно:
```bash
git push origin vX.Y.Z
```
Workflow стартует заново.

### Тег уже существует, нужно перевыпустить

Удалять тег и релиз — последняя мера. Если действительно нужно:
```bash
gh release delete vX.Y.Z --yes
git push --delete origin vX.Y.Z
git tag -d vX.Y.Z
# Потом повторить §1.3
```
Людей, которые уже скачали предыдущий артефакт, это не затронет, но crc/checksums другим пользователям не совпадут.

---

## 4. Чеклист для агента (копируй в ответ пользователю)

### Stable vX.Y.Z
- [ ] `develop` зелёная **в CI** (`run_mode=tests` и `run_mode=build` через `gh workflow run ci.yml --ref develop`, плюс `Contract`); локальный полный прогон не запускался и не нужен. Descendant от прошлого stable-тега.
- [ ] `RequiredCoreVersion` соответствует протестированной sing-box версии (см. §1.1, §5).
- [ ] `bin/wizard_template.json` в `develop` отражает финальное состояние шаблона.
- [ ] `upcoming.md` → `docs/release_notes/X-Y-Z.md`, причёсан.
- [ ] Новый пустой `upcoming.md` создан.
- [ ] `RELEASE_NOTES.md` index обновлён.
- [ ] Коммит `docs(release): vX.Y.Z notes` запушен.
- [ ] `main` ← merge `develop`, запушен; тег `vX.Y.Z` запушен **отдельной командой**.
- [ ] `gh run watch` зелёный, в релизе 5 архивов + `win64-setup.exe` + `checksums.txt` (со строкой установщика).
- [ ] **`main` слит обратно в `develop`** (§1.5) — без этого шага develop «не от тега».
- [ ] **Source-default `RequiredTemplateRef` забампен** на новый `origin/main` HEAD (§1.5, §5).
- [ ] `git describe` на develop показывает `vX.Y.Z-0-...` или `vX.Y.Z`.
- [ ] `releases/latest` указывает на `vX.Y.Z` (§1.6).
- [ ] Cask Homebrew обновлён до `vX.Y.Z` (§1.6).

### Prerelease
- [ ] `develop` зелёная **в CI** (`run_mode=tests` и `run_mode=build` через `gh workflow run ci.yml --ref develop`, плюс `Contract`); локальный полный прогон не запускался и не нужен. Descendant от прошлого stable-тега.
- [ ] Если бампали `RequiredCoreVersion` — коммит запушен **до** workflow (§2.1, §5).
- [ ] SLUG посчитан локально (`git describe ... + '-prerelease'`).
- [ ] `docs/release_notes/<SLUG>.md` создан, содержит 1–3 пункта о новом в этом пререлизе.
- [ ] Коммит запушен в `develop`.
- [ ] `gh workflow run ci.yml --ref develop -f run_mode=prerelease` запущен.
- [ ] `gh run watch` зелёный.
- [ ] `gh release view <TAG>` → `isDraft:false, isPrerelease:true`.

---

## 5. Pinned dependencies (`RequiredCoreVersion`, `RequiredTemplateRef`)

Каждая версия лаунчера тестируется на конкретной паре (ядро sing-box, шаблон wizard'а). Чтобы пользователь получал именно эту пару — а не «свежак с GitHub», который мог разойтись по формату — обе зависимости pin'ятся в коде. См. [SPEC 046](../SPECS/046-F-C-PINNED_CORE_AND_TEMPLATE/SPEC.md).

### 5.1 `RequiredCoreVersion` (manual)

- **Где:** константа в `internal/constants/constants.go`.
- **Источник ядра ([SPEC 072](../SPECS/072-F-C-CORE_SWITCH_SINGBOX_LX/SPEC.md)):** теперь форк **`Leadaxe/sing-box-lx`** (`constants.SingboxCoreRepo`) — он собирает XHTTP (`with_xhttp`) и AmneziaWG (`with_awg`). Версия — fork-тег вида `X.Y.Z-lx.N` (форк-бинарь печатает полный тег в `sing-box version`, поэтому строгое сравнение в Core Dashboard работает). **Windows 7 (`windows/386`)** форк теперь собирает (ассет `windows-386-legacy-windows-7`, с `v1.14.0-lx.1-rc.17`) → тоже на форке, без отдельного upstream-пути (SourceForge/legacy-машинерия удалена). Ядро качается из GitHub-релиза по HTTPS и сверяется с `SHA256SUMS` этого релиза: несовпадение отменяет установку, недоступный `SHA256SUMS` только отмечается в журнале. Поэтому `SHA256SUMS` обязан быть в каждом релизе форка.
- **Что значит:** версия sing-box, которую `DownloadCore` поставит из строки **Core** вкладки Local (Download, Update или Reinstall). UI больше не предлагает «Update to latest».
- **Кто меняет:** maintainer релиза. Бамп — отдельным коммитом перед тегом stable, или перед `gh workflow run` для пререлиза.
- **Когда менять:** при выходе нового форк-релиза `vX.Y.Z-lx.N` (новые фичи/фиксы XHTTP/AWG, ребейз на upstream-тег) — авто-дискавери нет (by design [SPEC 046](../SPECS/046-F-C-PINNED_CORE_AND_TEMPLATE/SPEC.md)), поднимать константу вручную. Win7 (`windows/386`) — на той же `RequiredCoreVersion` (отдельной Win7-константы больше нет).
- **Как менять:**
  ```bash
  # editor: internal/constants/constants.go → RequiredCoreVersion = "X.Y.Z-lx.N"
  git commit -m "chore(core): pin sing-box-lx X.Y.Z-lx.N" -- internal/constants/constants.go
  git push origin develop
  ```
  Релизные ноты должны содержать пункт про бамп (если он есть).
- **`PreviewCoreVersion`** рядом — ядро следующей линии, которое человек может выбрать в строке Core вкладки Local. В сборки оно не входит, машинам не предлагается. `REAL_CORE_PREVIOUS` в `ci.yml` — прежний пин; меняется вместе с пином.

### 5.2 `RequiredTemplateRef` (CI-injected, source-default)

- **Где:** `internal/constants/constants.go`, переменная (не константа) с дефолтным значением.
- **Что значит:** SHA коммита, из которого `wizard_template.json` тянется через `https://raw.githubusercontent.com/Leadaxe/singbox-launcher/<SHA>/bin/wizard_template.json`. Привязывает шаблон к точному состоянию репо на момент сборки бинарника.
- **CI-сборки:** `build/build_*.sh|bat` инжектят актуальный SHA через `-ldflags="-X singbox-launcher/internal/constants.RequiredTemplateRef=$(git rev-parse HEAD)"`. Source-default здесь не используется.
- **`go run .` и нестандартные билды без ldflags:** используется source-default. Чтобы он не «протухал», бампится в §1.5 после каждого релиза:
  ```bash
  NEW_REF="$(git rev-parse origin/main)"
  # editor: internal/constants/constants.go → RequiredTemplateRef = "<NEW_REF>"
  git commit -m "chore(constants): bump RequiredTemplateRef source-default" -- internal/constants/constants.go
  git push origin develop
  ```
- **Когда **не** менять:** до релиза, по ходу разработки фичи — source-default оставляем нетронутым. `go run .` всё это время тянет шаблон последнего релиза, а не HEAD develop'а — это by design (так локальные сборки соответствуют тому, что собирали пользователи).

### 5.3 Обновление шаблона на стороне пользователя

При апгрейде лаунчера `core.RefreshTemplateIfStale` (запускается в фоне из `main.go` через `StartTemplateRefresh`) сравнивает `Settings.LastTemplateLauncherVersion` (записан после последнего успешного скачивания шаблона) с `constants.AppVersion`. Если меньше — скачивается шаблон, закреплённый за этим релизом, и атомарно встаёт на место; старый `bin/wizard_template.json` лежит до этого момента, а при неудачном скачивании остаётся (следующий запуск пробует снова). Сборка конфига ждёт обновление, поэтому первый старт ядра после апгрейда пересобирается из нового шаблона; если пересборка падает, старт отменяется с диалогом ошибки, а не запускает прежний `config.json`.

Dev-сборки (AppVersion = `v-local-test`, `unnamed-dev`, `*-dirty`) проверку пропускают — иначе локальная разработка ломается на каждом запуске.

Подробности и тесты — [`core/template_migration.go`](../core/template_migration.go).
