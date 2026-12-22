# Инструкция по сборке на Windows

**🌐 Язык**: [English](BUILD_WINDOWS.md) | Русский

## 📋 Требования

1. **Go 1.26 или новее**
   - Скачайте с [https://go.dev/dl/](https://go.dev/dl/)
   - Установите в стандартную папку `C:\Program Files\Go`
   - Проверьте установку: `go version`

2. **Компилятор C (GCC) - ОБЯЗАТЕЛЬНО**
   - Fyne требует CGO, а CGO требует GCC
   - **Установите один из вариантов:**
     - [TDM-GCC](https://jmeubank.github.io/tdm-gcc/) - самый простой вариант
     - [MinGW-w64](https://www.mingw-w64.org/) - через MSYS2 или WinLibs
   - После установки добавьте `bin` папку GCC в PATH
   - **Важно:** Перезапустите командную строку после установки!
   - Проверьте: `gcc --version`

3. **CGO** (включен по умолчанию)
   - Fyne требует CGO для работы
   - Убедитесь, что CGO_ENABLED=1

4. **Опционально: rsrc** (для встраивания иконки)
   ```bash
   go install github.com/akavel/rsrc@latest
   ```
   После установки `rsrc.exe` будет в `%USERPROFILE%\go\bin\`

## 🔨 Сборка

### Вариант 1: Использование скрипта (рекомендуется)

1. Откройте командную строку (CMD) или PowerShell в папке проекта
2. Запустите скрипт сборки:

```batch
build\build_windows.bat
```

Или из корня проекта:

```batch
.\build\build_windows.bat
```

Скрипт автоматически:
- Обновит зависимости (`go mod tidy`)
- Встроит иконку (если установлен rsrc)
- Соберет проект
- Создаст `singbox-launcher.exe` в корне проекта

### Вариант 2: Ручная сборка

1. Откройте командную строку в папке проекта

2. Обновите зависимости:
```batch
go mod tidy
```

3. (Опционально) Встройте иконку и манифест:
```batch
rsrc -ico assets/app.ico -manifest app.manifest -o rsrc.syso
```
`app.manifest` запрашивает `asInvoker`: лаунчер стартует без прав администратора и
просит их только для TUN ([SPEC 139](../SPECS/139-F-C-WINDOWS_ASINVOKER_ELEVATION/SPEC.md)). Манифест всё равно встраивайте — 32-битная
сборка без `requestedExecutionLevel` попадает под UAC-виртуализацию файлов, и запись в
Program Files молча уходит в `VirtualStore`.
Сборка для Windows 7 (win7-32, CI) вшивает вместо него `app.win7.manifest`:
`requireAdministrator`, запрос UAC при каждом запуске, только portable-раскладка.

4. Соберите проект:
```batch
go build -ldflags="-H windowsgui -s -w" -o singbox-launcher.exe
```

Флаги сборки:
- `-H windowsgui` - скрывает консольное окно (GUI приложение)
- `-s` - убирает таблицу символов
- `-w` - убирает отладочную информацию

Скрипт ставит ещё версию и коммит шаблона (`-X …constants.AppVersion`, `-X …constants.RequiredTemplateRef`). Без них получается сборка для разработки: после обновления лаунчера она не обновляет шаблон, а скачивает его из ветки `develop`.

## ⚠️ Решение проблем

### Ошибка: "go: command not found"
- Убедитесь, что Go установлен
- Проверьте PATH: `echo %PATH%` должен содержать `C:\Program Files\Go\bin`
- Перезапустите командную строку после установки Go

### Ошибка: "build constraints exclude all Go files"
- Это нормально для некоторых зависимостей Fyne на Windows
- Убедитесь, что CGO_ENABLED=1
- Попробуйте: `set CGO_ENABLED=1` перед сборкой

### Ошибка: "rsrc: command not found"
- Это не критично, иконка просто не будет встроена
- Установите: `go install github.com/akavel/rsrc@latest`
- Убедитесь, что `%USERPROFILE%\go\bin` в PATH

### Ошибка: "gcc: executable file not found in %PATH%"

**Проблема:** CGO требует компилятор C (GCC), который не входит в стандартную установку Go на Windows.

**Решение - установите один из вариантов:**

#### Вариант 1: TDM-GCC (рекомендуется для начинающих)

1. Скачайте установщик с [https://jmeubank.github.io/tdm-gcc/](https://jmeubank.github.io/tdm-gcc/)
2. Запустите установщик и выберите:
   - **Architecture**: x86_64 (64-bit)
   - **Installation directory**: `C:\TDM-GCC-64` (по умолчанию)
   - **Add to PATH**: ✅ Отметьте галочку
3. Перезапустите командную строку
4. Проверьте установку:
   ```batch
   gcc --version
   ```

#### Вариант 2: MinGW-w64 (через MSYS2)

1. Скачайте MSYS2 с [https://www.msys2.org/](https://www.msys2.org/)
2. Установите MSYS2
3. Откройте **MSYS2 MSYS** (не MinGW64!)
4. Обновите пакеты:
   ```bash
   pacman -Syu
   ```
5. Установите MinGW-w64:
   ```bash
   pacman -S mingw-w64-x86_64-gcc
   ```
6. Добавьте в PATH: `C:\msys64\mingw64\bin`
7. Перезапустите командную строку

#### Вариант 3: MinGW-w64 (прямая установка)

1. Скачайте установщик с [https://www.mingw-w64.org/downloads/](https://www.mingw-w64.org/downloads/)
2. Или используйте [WinLibs](https://winlibs.com/) - готовые сборки
3. Распакуйте в `C:\mingw64`
4. Добавьте `C:\mingw64\bin` в PATH
5. Перезапустите командную строку

**После установки:**
- Перезапустите командную строку (важно!)
- Проверьте: `gcc --version`
- Попробуйте сборку снова: `build\build_windows.bat`

## 📦 Результат

После успешной сборки в корне проекта появится:
- `singbox-launcher.exe` - исполняемый файл приложения

Размер файла обычно составляет 15-25 МБ (зависит от версии Go и флагов сборки).

## 🚀 Запуск

Просто запустите `singbox-launcher.exe` двойным кликом или из командной строки:

```batch
.\singbox-launcher.exe
```

## 📦 Установщик (Inno Setup)

Релизы несут и `singbox-launcher-<версия>-win64-setup.exe` ([SPEC 140](../SPECS/140-F-C-WINDOWS_INSTALLER/SPEC.md)): установка на машину в `C:\Program Files\singbox-launcher`, данные в `%LOCALAPPDATA%\singbox-launcher`. В CI его собирает job `build-windows-installer`; локально:

1. Поставить [Inno Setup 6.4+](https://jrsoftware.org/isdl.php) (`ISCC.exe` — в `C:\Program Files (x86)\Inno Setup 6`) или `choco install innosetup`.
2. Собрать `singbox-launcher.exe` (см. выше).
3. Подготовить набор win64-full без `portable.txt` из Git Bash — скрипт скачает закреплённые ядро и Mesa3D, wintun и шаблон возьмёт из репозитория:
   ```bash
   bash build/installer/stage_win64_full.sh singbox-launcher.exe v-local-test installer-stage
   ```
4. Скомпилировать. `AppVersion` — любая строка; `AppVersionNumeric` — строго `X.Y.Z.N` (CI берёт его из `git describe --tags --long --match "v[0-9]*" --exclude "*-prerelease"`: `v2.1.0-20-g…` → `2.1.0.20`). `StageDir` и каталог результата лучше давать абсолютными путями:
   ```batch
   "C:\Program Files (x86)\Inno Setup 6\ISCC.exe" /DAppVersion=v-local-test /DAppVersionNumeric=2.1.0.20 /DStageDir=%CD%\installer-stage /O%CD%\dist build\installer\singbox-launcher.iss
   ```
   Результат — `dist\singbox-launcher-v-local-test-win64-setup.exe`. `/DDaemonService` добавляет задачу, которая ставит службу sing-box-lxd. В релизном установщике её нет: CI только проверяет, что такой вариант компилируется. Службу ставит сам лаунчер ([DAEMON_AND_REMOTE.ru.md](DAEMON_AND_REMOTE.ru.md), §2.4).

Логи: установка и удаление пишут `Setup Log *.txt` / `Uninstall Log *.txt` в `%TEMP%` (`SetupLogging`, `UninstallLogging`); туда же попадает вывод `-purge-data`.

## 📝 Примечания

- Первая сборка может занять несколько минут (скачивание зависимостей)
- Последующие сборки будут быстрее
- Для отладки можно убрать флаг `-H windowsgui` чтобы видеть консольные логи

