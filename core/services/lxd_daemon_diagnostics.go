// File lxd_daemon_diagnostics.go — новые поля паспорта и статуса демона
// (ядро lx.53): что демон выключил из-за непригодной папки
// (`/admin/info.path_problems`, SPEC 183 ядра) и выход прошлого процесса по
// сроку закрытия ядра (`/admin/status.core_close_timeout`, SPEC 182 ядра).
//
// Пока экраны для них не согласованы, лаунчер пишет их в свой журнал —
// одной строкой при появлении и при смене, а не на каждом опросе здоровья
// (раз в 5 секунд).
package services

import (
	"fmt"
	"strings"
	"sync"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/lxdclient"
)

// daemonDiagLast — последняя записанная строка по ключу «кто/что».
var daemonDiagLast sync.Map

// logDaemonDiagOnce пишет строку, если она отличается от прошлой по ключу;
// пустая строка сбрасывает ключ (следующее появление снова попадёт в журнал).
func logDaemonDiagOnce(key, line string) {
	if line == "" {
		daemonDiagLast.Delete(key)
		return
	}
	if prev, ok := daemonDiagLast.Load(key); ok && prev.(string) == line {
		return
	}
	daemonDiagLast.Store(key, line)
	debuglog.WarnLog("%s", line)
}

// LogDaemonPathProblems — path_problems демона who в журнал (см. файл).
func LogDaemonPathProblems(who string, problems []lxdclient.PathProblem) {
	logDaemonPathProblems(who, problems)
}

func logDaemonPathProblems(who string, problems []lxdclient.PathProblem) {
	if len(problems) == 0 {
		logDaemonDiagOnce(who+"/path_problems", "")
		return
	}
	parts := make([]string, 0, len(problems))
	for _, p := range problems {
		parts = append(parts, fmt.Sprintf("%s %s: %s; %s", p.Key, p.Path, p.Problem, p.Off))
	}
	logDaemonDiagOnce(who+"/path_problems", fmt.Sprintf("daemon (%s): turned off by a folder problem: %s", who, strings.Join(parts, " | ")))
}

// LogDaemonCloseTimeout — core_close_timeout демона who в журнал (см. файл).
func LogDaemonCloseTimeout(who string, t *lxdclient.CoreCloseTimeout) {
	logDaemonCloseTimeout(who, t)
}

func logDaemonCloseTimeout(who string, t *lxdclient.CoreCloseTimeout) {
	if t == nil {
		logDaemonDiagOnce(who+"/core_close_timeout", "")
		return
	}
	logDaemonDiagOnce(who+"/core_close_timeout", fmt.Sprintf("daemon (%s): the core did not close within %ds (%s) at %s; the daemon exited and its service started it again",
		who, t.WaitedSeconds, t.Operation, t.At))
}
