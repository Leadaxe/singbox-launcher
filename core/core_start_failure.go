// File core_start_failure.go — ядро не запустилось: причина из журнала ядра
// вместо перезапусков (SPEC 218).
//
// Классическое ядро пишет вывод в файл (sing-box.log, classic.log или журнал
// root на macOS), и при отказе запуска лаунчер видел только выход процесса.
// Перед запуском запоминается размер файла журнала; после выхода читаются
// только строки этого запуска, и из них берётся последняя строка FATAL.
//
// go1.20-совместимо (Win7-джоба): без slices/maps/min/max/clear.
package core

import (
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/core/corereject"
	"singbox-launcher/internal/locale"
)

const (
	// coreStartFailWindow — выход ядра раньше этого срока считается
	// ошибкой запуска: тот же конфиг даст ту же ошибку, перезапуск бесполезен.
	coreStartFailWindow = 15 * time.Second

	// coreLogTailMax — сколько байт с конца строк этого запуска читать.
	coreLogTailMax = 64 * 1024
)

// coreRunMark — где начинается вывод текущего запуска ядра.
type coreRunMark struct {
	path      string
	offset    int64
	startedAt time.Time
}

// markCoreRun запоминает размер журнала перед запуском ядра.
func (svc *ProcessService) markCoreRun(logPath string) {
	m := coreRunMark{path: logPath, startedAt: time.Now()}
	if logPath != "" {
		if fi, err := os.Stat(logPath); err == nil {
			m.offset = fi.Size()
		}
	}
	svc.runMu.Lock()
	svc.run = m
	svc.runMu.Unlock()
}

// coreRunStarted ставит время запуска заново — когда процесс ядра появился
// не сразу (macOS: ввод пароля администратора идёт между отметкой и стартом).
func (svc *ProcessService) coreRunStarted() {
	svc.runMu.Lock()
	svc.run.startedAt = time.Now()
	svc.runMu.Unlock()
}

// coreRunOutcome — что известно о только что завершившемся запуске.
type coreRunOutcome struct {
	// fatal — текст последней строки FATAL этого запуска без префикса; "" — нет.
	fatal string
	// detail — то же с хвостом: текст ядра бывает многострочным, и причина
	// стоит в последней строке.
	detail string
	// startFailed — ядро не запустилось: вышло в первые секунды или с FATAL.
	startFailed bool
}

// coreRunExited разбирает завершившийся запуск.
func (svc *ProcessService) coreRunExited() coreRunOutcome {
	svc.runMu.Lock()
	m := svc.run
	svc.runMu.Unlock()
	out := readCoreLogSince(m.path, m.offset)
	fatal, detail := lastCoreFatal(out), ""
	if at := strings.LastIndex(out, "FATAL"); at >= 0 {
		detail = stripANSI(strings.ReplaceAll(out[at:], "\r", ""))
	}
	early := !m.startedAt.IsZero() && time.Since(m.startedAt) < coreStartFailWindow
	return coreRunOutcome{fatal: fatal, detail: detail, startFailed: early || fatal != ""}
}

// readCoreLogSince читает журнал с отметки (не больше coreLogTailMax байт с
// конца). Файл короче отметки — его обрезала ротация, читается с начала.
func readCoreLogSince(path string, offset int64) string {
	if path == "" {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return ""
	}
	size := fi.Size()
	if offset > size || offset < 0 {
		offset = 0
	}
	if size-offset > coreLogTailMax {
		offset = size - coreLogTailMax
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(f, size-offset))
	if err != nil {
		return ""
	}
	return string(b)
}

// lastCoreFatal — текст последней строки FATAL без префикса уровня.
//
// Ядро пишет `FATAL[0000] start service: …`, иногда с меткой времени и зоны
// впереди и с ANSI-цветом.
func lastCoreFatal(out string) string {
	lines := strings.Split(out, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(stripANSI(strings.TrimRight(lines[i], "\r")))
		at := strings.Index(line, "FATAL")
		if at < 0 {
			continue
		}
		rest := line[at+len("FATAL"):]
		if strings.HasPrefix(rest, "[") {
			if end := strings.Index(rest, "]"); end >= 0 {
				rest = rest[end+1:]
			}
		}
		rest = strings.TrimSpace(rest)
		if rest != "" {
			return rest
		}
	}
	return ""
}

// Тексты окна, когда ядро остановилось, а строки FATAL в журнале нет.
const (
	coreStoppedAtStartText      = "The core stopped right after start. Details are in the core log."
	coreStoppedAfterRestartText = "The core stopped again after a restart. Details are in the core log."
)

// showCoreStopped показывает, почему ядро не работает: текст FATAL этого
// запуска, а без него — что ядро остановилось и где подробности.
// afterRestart — ядро упало и после единственной попытки перезапуска.
func (ac *AppController) showCoreStopped(o coreRunOutcome, afterRestart bool) {
	if o.fatal != "" && ac.showIPv6UnavailableIfMatches(o.fatal) {
		return
	}
	cause := o.fatal
	if named := ac.startFailureOfNode(o.detail, nil); named != "" {
		cause = named
	}
	if cause == "" {
		if afterRestart {
			cause = locale.T(coreStoppedAfterRestartText)
		} else {
			cause = locale.T(coreStoppedAtStartText)
		}
	}
	ac.ShowStartupError(errors.New(cause))
}

const (
	// startFailedNodeText — ядро приняло конфиг, но не запустилось из-за узла.
	startFailedNodeText = "The core could not start because of the server \"%s\": %s\n\nTurn this server off or take its settings from the provider again, then start the VPN."
	// startRolledBackText — служба вернула прежний конфиг.
	startRolledBackText = "The previous config is running again."
)

// startFailureOfNode — отказ запуска понятными словами, если ядро назвало узел;
// "" — не назвало. sent — отправленный конфиг, nil — config.json.
func (ac *AppController) startFailureOfNode(text string, sent []byte) string {
	if len(sent) == 0 && ac.FileService != nil {
		sent, _ = os.ReadFile(ac.FileService.ConfigPath)
	}
	config := corereject.SentConfigFromJSON(jsonc.ToJSON(sent))
	tags := map[string]bool{}
	for _, tag := range append(config.Outbounds, config.Endpoints...) {
		tags[tag] = tag != ""
	}
	rej, ok := corereject.ParseStart(text, corereject.TagsOf(tags))
	if !ok {
		return ""
	}
	return locale.Tf(startFailedNodeText, rej.Tag, rej.Text)
}
