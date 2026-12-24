// File logs_endpoint.go — GET /logs (SPEC 223): журналы лаунчера, ядра и
// вызовов Clash API одной формой записи, как у L×Box.
//
// Журнал отдаётся как есть, значения в нём не прячутся; на сервер чата он
// уходит таким же (SPEC 223, «Что уходит с компьютера»).
package debugapi

import (
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/constants"
)

const (
	logSourceLauncher = "launcher"
	logSourceCore     = "core"
	logSourceAPI      = "api"

	logsDefaultTail = 200
	logsMaxTail     = 1500
	// logsReadLines — сколько строк журнала разбирать: заведомо больше, чем
	// помещается в файл до ротации (2 МБ), чтобы отбор по уровню и по тексту
	// видел его целиком.
	logsReadLines = 100000
)

// logLevelNames — уровни ответа и отбора, от тихого к подробному.
var logLevelNames = []string{"error", "warning", "info", "debug", "trace"}

// logLevelOf — уровень строки журнала в имени ответа; "" — это не уровень.
func logLevelOf(word string) string {
	switch strings.ToLower(word) {
	case "error", "fatal", "panic":
		return "error"
	case "warn", "warning":
		return "warning"
	case "info":
		return "info"
	case "debug", "verbose":
		return "debug"
	case "trace":
		return "trace"
	}
	return ""
}

type logEntryView struct {
	// TS — RFC 3339 UTC; пусто, если строка без времени (ядро-служба пишет
	// секунды от своего старта, они остаются в message).
	TS      string `json:"ts"`
	Level   string `json:"level"`
	Source  string `json:"source"`
	Message string `json:"message"`
}

var (
	logANSI = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")
	// 2026/12/23 02:25:31 [DEBUG] text
	launcherLogLine = regexp.MustCompile(`^(\d{4}/\d\d/\d\d \d\d:\d\d:\d\d) (?:\[([A-Z]+)\] )?(.*)$`)
	// +0300 2026-10-15 12:00:00 INFO text  |  INFO[0012] text
	coreLogLine = regexp.MustCompile(`^(?:([+-]\d{4}) )?(?:(\d{4}-\d\d-\d\d \d\d:\d\d:\d\d) )?(TRACE|DEBUG|INFO|WARN|ERROR|FATAL|PANIC)(\[\d+\])? ?(.*)$`)
	// [2026-12-23 02:25:31] text
	apiLogLine = regexp.MustCompile(`^\[(\d{4}-\d\d-\d\d \d\d:\d\d:\d\d)\] (.*)$`)
)

// logTime переводит время строки в UTC; без зоны — местное время.
func logTime(layout, value string) string {
	t, err := time.ParseInLocation(layout, value, time.Local)
	if err != nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// parseLogLine — запись из строки; false — строка без своего начала,
// продолжение предыдущей записи (стек, многострочная ошибка).
func parseLogLine(source, line string) (logEntryView, bool) {
	e := logEntryView{Source: source, Level: "info"}
	switch source {
	case logSourceCore:
		m := coreLogLine.FindStringSubmatch(line)
		if m == nil {
			return e, false
		}
		switch {
		case m[2] == "":
		case m[1] == "":
			e.TS = logTime("2006-01-02 15:04:05", m[2])
		default:
			e.TS = logTime("-0700 2006-01-02 15:04:05", m[1]+" "+m[2])
		}
		e.Level = logLevelOf(m[3])
		e.Message = strings.TrimSpace(m[4] + " " + m[5])
	case logSourceAPI:
		m := apiLogLine.FindStringSubmatch(line)
		if m == nil {
			return e, false
		}
		e.TS = logTime("2006-01-02 15:04:05", m[1])
		e.Message = m[2]
		// Уровня в api.log нет: сбой узнаётся по слову, как в окне журналов.
		if strings.Contains(strings.ToLower(m[2]), "error") {
			e.Level = "error"
		}
	default:
		m := launcherLogLine.FindStringSubmatch(line)
		if m == nil {
			return e, false
		}
		e.TS = logTime("2006/01/02 15:04:05", m[1])
		e.Message = m[3]
		if level := logLevelOf(m[2]); level != "" {
			e.Level = level
		} else if m[2] != "" {
			e.Message = "[" + m[2] + "] " + m[3]
		}
	}
	return e, true
}

// parseLog — записи журнала в порядке файла.
func parseLog(source string, lines []string) []logEntryView {
	out := make([]logEntryView, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimRight(logANSI.ReplaceAllString(line, ""), "\r\n")
		// Служба отдаёт запись с переводами строк одним элементом.
		for _, part := range strings.Split(line, "\n") {
			if strings.TrimSpace(part) == "" {
				continue
			}
			e, ok := parseLogLine(source, part)
			switch {
			case ok:
				out = append(out, e)
			case len(out) > 0:
				out[len(out)-1].Message += "\n" + part
			default:
				e.Message = part
				out = append(out, e)
			}
		}
	}
	return out
}

// logFilter — отбор записей по уровню и тексту (?level=&q=).
type logFilter struct {
	levels map[string]bool
	needle string
}

func logFilterOf(q url.Values) (logFilter, error) {
	f := logFilter{levels: map[string]bool{}, needle: strings.ToLower(strings.TrimSpace(q.Get("q")))}
	for _, name := range strings.Split(q.Get("level"), ",") {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		level := logLevelOf(name)
		if level == "" {
			return f, errors.New("level must be one of " + strings.Join(logLevelNames, ", ") + ", got " + strconv.Quote(name))
		}
		f.levels[level] = true
	}
	return f, nil
}

// match — level в именах ответа (logLevelOf).
func (f logFilter) match(level, message string) bool {
	if len(f.levels) > 0 && !f.levels[level] {
		return false
	}
	return f.needle == "" || strings.Contains(strings.ToLower(message), f.needle)
}

func (s *Server) readLogSource(source string) ([]logEntryView, error) {
	var lines []string
	var err error
	logs := string(s.facade.GetLayout().Logs)
	switch source {
	case logSourceCore:
		lines, err = s.facade.CoreLogLines(logsReadLines)
	case logSourceAPI:
		lines, err = services.ReadLastLines(filepath.Join(logs, constants.APILogFileName), logsReadLines)
	default:
		lines, err = services.ReadLastLines(filepath.Join(logs, constants.MainLogFileName), logsReadLines)
	}
	if err != nil {
		return nil, err
	}
	return parseLog(source, lines), nil
}

// handleLogs — GET /logs?source=&level=&tail=&q=.
//
// Без source — журналы лаунчера и ядра подряд, каждый со своим tail: общего
// порядка по времени у них нет, у строк службы времени нет вовсе. source=app
// и limit — имена L×Box для source=launcher и tail.
func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET required"})
		return
	}
	q := r.URL.Query()
	bad := func(msg string) { writeJSON(w, http.StatusBadRequest, map[string]any{"error": msg}) }

	var sources []string
	switch src := q.Get("source"); src {
	case "":
		sources = []string{logSourceLauncher, logSourceCore}
	case logSourceLauncher, "app":
		sources = []string{logSourceLauncher}
	case logSourceCore, logSourceAPI:
		sources = []string{src}
	default:
		bad("source must be launcher, core or api, got " + strconv.Quote(src))
		return
	}

	tail := logsDefaultTail
	raw := q.Get("tail")
	if raw == "" {
		raw = q.Get("limit")
	}
	if raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			bad("tail must be a positive integer")
			return
		}
		tail = n
	}
	if tail > logsMaxTail {
		tail = logsMaxTail
	}

	filter, err := logFilterOf(q)
	if err != nil {
		bad(err.Error())
		return
	}

	out := []logEntryView{}
	for _, source := range sources {
		entries, err := s.readLogSource(source)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": source + " log: " + err.Error()})
			return
		}
		taken := 0
		for i := len(entries) - 1; i >= 0 && taken < tail; i-- {
			e := entries[i]
			if !filter.match(e.Level, e.Message) {
				continue
			}
			out = append(out, e)
			taken++
		}
	}
	writeJSON(w, http.StatusOK, out)
}
