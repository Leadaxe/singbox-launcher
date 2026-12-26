//go:build darwin

package core

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"singbox-launcher/internal/debuglog"
)

// Управление launchd-службой демона `sing-box lxd` (задача 057 форка,
// ревизия модели владения 2026-08-09): все привилегированные операции —
// ТОЛЬКО через терминал оператора. Лаунчер генерирует готовые sudo-команды
// (установка/удаление/пере-сопряжение/kickstart), открывает Terminal.app и
// принимает результат — приглашение сопряжения пользователь вставляет в поле
// из вывода команды. AuthorizationExecuteWithPrivileges для демона не
// используется вовсе (выпилен вместе с priv-exec-хелпером): свой sudo с
// полным выводом прозрачнее и не тянет euid-фокусы.
//
// Здесь — платформенная часть (общая — daemon_manager.go): метка и plist
// launchd, bootstrap/kickstart, рендер sudo-команды, Terminal.app.

const (
	// daemonLaunchdLabel — метка launchd; один источник с рецептами окна
	// Service (ServiceLaunchdLabel, core/service_recipes.go).
	daemonLaunchdLabel = ServiceLaunchdLabel

	// daemonFallbackRuntimeDir — каталог рантайм-файлов демона, используемый
	// ТОЛЬКО когда /admin/info недоступен (демон старой сборки). Обычный путь
	// — state_dir из паспорта демона (см. prepareConfigForDaemon caller).
	daemonFallbackRuntimeDir = "/Library/Application Support/sing-box-lxd"
)

// daemonClientName — имя клиента сопряжения на macOS — фиксированное
// (SPEC 141 §11: коллизия нескольких учётных записей — отдельная задача).
func daemonClientName() string { return "singbox-launcher" }

// daemonInstallArgs — аргументы «Install or update service».
func daemonInstallArgs() []string { return []string{"lxd", "--service=install"} }

// daemonFallbackStateDir — каталог рантайм-файлов демона без /admin/info.
func daemonFallbackStateDir() string { return daemonFallbackRuntimeDir }

// daemonEngineAvailable — на macOS daemon-движок доступен всегда: умеет ли
// его ядро лаунчера, решают CoreSupportsLxd и гейт версии.
func daemonEngineAvailable() error { return nil }

func daemonSystemPlistPath() string {
	return filepath.Join("/Library/LaunchDaemons", daemonLaunchdLabel+".plist")
}

// readPlistProgramPath достаёт ProgramArguments[0] из XML-plist launchd:
// первую <string> массива, идущего за <key>ProgramArguments</key>. Разбор
// минимальный — plist службы пишет сам `lxd --service=install`, бинарные
// plist там не встречаются.
func readPlistProgramPath(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	dec := xml.NewDecoder(f)
	var (
		inKey    bool
		afterKey bool
		inArray  bool
		keyText  strings.Builder
	)
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return "", errors.New("ProgramArguments not found")
		}
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch {
			case inArray:
				if t.Name.Local != "string" {
					return "", fmt.Errorf("ProgramArguments[0] is <%s>, want <string>", t.Name.Local)
				}
				var value string
				if err := dec.DecodeElement(&value, &t); err != nil {
					return "", err
				}
				return value, nil
			case afterKey:
				if t.Name.Local != "array" {
					return "", fmt.Errorf("ProgramArguments is <%s>, want <array>", t.Name.Local)
				}
				inArray = true
			case t.Name.Local == "key":
				inKey = true
				keyText.Reset()
			}
		case xml.CharData:
			if inKey {
				keyText.Write(t)
			}
		case xml.EndElement:
			switch {
			case inKey && t.Name.Local == "key":
				inKey = false
				afterKey = strings.TrimSpace(keyText.String()) == "ProgramArguments"
			case inArray && t.Name.Local == "array":
				return "", errors.New("ProgramArguments is empty")
			}
		}
	}
}

// DaemonShowSecretCommand — команда просмотра Bearer-секрета в daemon.json
// системной службы (для справки у поля секрета: секретом владеет демон,
// лаунчер его не хранит — подсмотреть можно только под sudo).
func (ac *AppController) DaemonShowSecretCommand() string {
	return "sudo grep '\"secret\"' " + shellQuote(daemonFallbackRuntimeDir+"/state/daemon.json")
}

// daemonServiceCommand — единственное место сборки sudo-команд службы
// (платформенный рендер; аргументы собирает общий код): бинарь в одинарных
// кавычках (пробелы и апострофы в пути), аргументы — как есть, если в них
// нет спецсимволов шелла, иначе в кавычках (имя клиента в client remove
// вводит пользователь).
func daemonServiceCommand(binary string, args ...string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = PosixQuote(a)
	}
	return "sudo " + shellQuote(binary) + " " + strings.Join(quoted, " ")
}

// daemonBootstrapCommand — sudo-команда загрузки установленной службы в
// launchd (NotRunning).
func daemonBootstrapCommand() string {
	return "sudo launchctl bootstrap system " + shellQuote(daemonSystemPlistPath())
}

// DaemonKickstartCommand — sudo-команда перезапуска установленной службы
// (после обновления бинаря ядра launchd держит старый образ в памяти).
func (ac *AppController) DaemonKickstartCommand() string {
	return "sudo launchctl kickstart -k system/" + daemonLaunchdLabel
}

// DaemonRestartCommand — перезапуск службы (окно Service): kickstart.
func (ac *AppController) DaemonRestartCommand() string { return ac.DaemonKickstartCommand() }

// daemonServicePathsPlatform — точная раскладка службы macOS: root-owned
// копия и её сайдкар (SPEC 136), plist, state-dir, который пишет install.
// Лог — дефолт демона (<state-dir>/../lxd.log), daemon.json может его
// переопределить, поэтому Default.
func daemonServicePathsPlatform() ServicePaths {
	p := DefaultServicePaths(ServicePlatform{GOOS: "darwin", Init: ServiceInitLaunchd})
	corePath := daemonServiceCorePath()
	p.Executable = ServicePath{Value: corePath}
	p.ServiceBinary = ServicePath{Value: corePath}
	p.InstallRecord = ServicePath{Value: daemonServiceSidecarPath(corePath)}
	p.ServiceFile = ServicePath{Value: daemonSystemPlistPath()}
	p.StateDir = ServicePath{Value: daemonFallbackRuntimeDir + "/state"}
	p.LogPath = ServicePath{Value: daemonFallbackRuntimeDir + "/lxd.log", Default: true}
	return p
}

// --- Терминальная модель (оператор выполняет все привилегированные шаги) ---
//
// Лаунчер открывает Terminal.app с готовой sudo-командой (или даёт её
// скопировать). Оператор видит весь вывод launchctl (включая напечатанное
// приглашение), вводит свой sudo-пароль, полностью контролирует процесс.
// Сопряжение после установки/пере-сопряжения: скопировать приглашение из
// вывода в поле сопряжения.

// OpenTerminalWithCommand открывает Terminal.app и выполняет команду в новом
// окне — оператор видит весь вывод и вводит свой sudo-пароль. macOS-only.
func (ac *AppController) OpenTerminalWithCommand(command string) error {
	// AppleScript: Terminal.app do script запускает команду. Экранируем
	// двойные кавычки и обратные слэши для строкового литерала AppleScript.
	//
	// Порядок важен: `do script` СНАЧАЛА (создаёт/переиспользует окно и
	// возвращает вкладку), `activate` ПОТОМ (выводит Terminal на передний
	// план). Если делать наоборот — activate поднимает уже открытое окно, а
	// do script без цели создаёт ЕЩЁ одно → два окна (баг, замеченный при
	// первой установке). Здесь do script сам решает, куда писать, и лишнего
	// окна не появляется.
	script := fmt.Sprintf(`tell application "Terminal"
	do script %s
	activate
end tell`, appleScriptString(command))
	cmd := exec.Command("osascript", "-e", script)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("could not open Terminal: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	debuglog.InfoLog("OpenTerminalWithCommand: opened Terminal for: %s", command)
	return nil
}

// appleScriptString — строковый литерал AppleScript в кавычках: экранируются
// обратный слэш и двойная кавычка (порядок важен — слэш первым).
func appleScriptString(s string) string {
	escaped := strings.ReplaceAll(s, "\\", "\\\\")
	escaped = strings.ReplaceAll(escaped, "\"", "\\\"")
	return "\"" + escaped + "\""
}

// shellQuote заключает строку в одинарные кавычки для безопасной вставки в
// shell-команду (одинарная кавычка внутри → '\”). Пути к бинарю/секрету и
// адрес проходят через это перед показом/вставкой в терминал.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// --- Операции службы (SPEC 141 §5; общая часть — daemon_manager.go) ---

// DaemonOpsElevated — на macOS операции службы не исполняются лаунчером:
// команда открывается в Terminal (sudo), итог и приглашение — в выводе
// терминала (DaemonRunResult.InTerminal). Кнопка — «Run in Terminal».
const DaemonOpsElevated = false

// DaemonInstallOrUpdate — «Install or update the service» в Terminal.
func (ac *AppController) DaemonInstallOrUpdate() DaemonRunResult {
	command, err := ac.DaemonInstallCommand()
	return ac.runDaemonOpInTerminal(DaemonOpInstall, command, err)
}

// DaemonRestartService — перезапуск службы (kickstart -k) в Terminal.
func (ac *AppController) DaemonRestartService() DaemonRunResult {
	return ac.runDaemonOpInTerminal(DaemonOpRestart, ac.DaemonKickstartCommand(), nil)
}

// DaemonStartService — загрузка службы в launchd (NotRunning) в Terminal.
func (ac *AppController) DaemonStartService() DaemonRunResult {
	return ac.runDaemonOpInTerminal(DaemonOpStart, daemonBootstrapCommand(), nil)
}

// DaemonFreshInvite — `lxd client add` в Terminal; приглашение из вывода
// пользователь вставляет в поле сопряжения.
func (ac *AppController) DaemonFreshInvite() DaemonRunResult {
	return ac.runDaemonOpInTerminal(DaemonOpFreshInvite, ac.DaemonRepairCommand(), nil)
}

// DaemonUninstallService — удаление службы в Terminal; keepCopy=false —
// полное удаление («Remove all data…»).
func (ac *AppController) DaemonUninstallService(keepCopy, purge bool) DaemonRunResult {
	binary := daemonServiceBinaryFor(systemDaemonServiceLayout(), ac.FileService.SingboxPath)
	return ac.runDaemonOpInTerminal(DaemonOpUninstall, daemonUninstallCommandFor(binary, purge, keepCopy), nil)
}

// DaemonCopyOnly — `lxd --service=copy` (копия для старта с TUN, службы
// нет) в Terminal.
func (ac *AppController) DaemonCopyOnly() DaemonRunResult {
	source, version := ac.serviceInstallSource()
	err := serviceCoreGate(version)
	return ac.runDaemonOpInTerminal(DaemonOpCopy, daemonServiceCommand(source, "lxd", "--service=copy"), err)
}

// runDaemonOpInTerminal — общий путь операций macOS: гейт версии ядра →
// подсказка без команды, иначе Terminal с командой.
func (ac *AppController) runDaemonOpInTerminal(op DaemonServiceOp, command string, gateErr error) DaemonRunResult {
	r := DaemonRunResult{Op: op}
	if gateErr != nil {
		r.CoreHint = DaemonServiceCoreHint(ac.launcherCoreVersion())
		return r
	}
	r.InTerminal = true
	r.Err = ac.OpenTerminalWithCommand(command)
	return r
}
