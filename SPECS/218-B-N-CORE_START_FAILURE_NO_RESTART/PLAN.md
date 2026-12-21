# PLAN 218

1. `core/core_start_failure.go`, новый — отметка начала журнала перед запуском, чтение строк этого запуска, извлечение текста FATAL, признак «не запустилось».
2. `core/crash_handler.go` — действие `actionStartFailed`: без перезапуска, счётчик в 0.
3. `core/process_service.go` — `restartAttempts` = 1; отметка журнала и времени в обоих путях запуска (обычный и macOS с правами); в `Monitor` и `onPrivilegedScriptExited` — ошибка запуска показывается с причиной, всплывающее окно о перезапуске убрано, на исчерпании попыток — причина вместо «Check sing-box.log».
4. `bin/locale/ru.json` — новые строки.
5. Тест разбора журнала: строки прошлого запуска не берутся, FATAL этого запуска берётся без префикса.
6. `docs/release_notes/upcoming.md`.
