package core

import (
	"errors"
	"strings"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/locale"
)

// Сборка config.json удалённой машины без окна Мастера: отказ ядра и то, что
// из него видит вызывающий.

const machineConfigRejectedText = "The core rejected this config. The file was written, but the machine will refuse it on Deploy. Fix the problem below and save again."

// MachineConfigRejectedError — конфиг машины записан, но своё ядро его не
// приняло. Это не провал записи: путь файла при этой ошибке верен.
type MachineConfigRejectedError struct {
	Cause error
	// StoppedByHuman — проверку остановил человек в диалоге предела: об отказе
	// он уже знает.
	StoppedByHuman bool
}

func (e *MachineConfigRejectedError) Error() string {
	return locale.T(machineConfigRejectedText) + "\n\n" + strings.TrimSpace(e.Cause.Error())
}

func (e *MachineConfigRejectedError) Unwrap() error { return e.Cause }

// KeyedError — ошибка, чей текст — ключ перевода: человек видит перевод, а в
// журнал и в сравнение идёт сам ключ, он от языка интерфейса не зависит.
type KeyedError string

func (e KeyedError) Error() string { return locale.T(string(e)) }

// ErrMachineConfigBuilder — сборщик ставит UI при старте; без UI его нет.
var ErrMachineConfigBuilder = errors.New("config builder is not available")

// RebuildMachineConfig — сборка конфига машины по команде человека: Save
// choice, Debug API, правка сертификата. Остановленная человеком проверка — не
// ошибка: о ней он знает, а файл записан, как после Save Мастера. Авто-деплой
// зовёт MachineConfigRebuildFunc сам: ему нужен любой отказ.
func (ac *AppController) RebuildMachineConfig(machineID string) (string, error) {
	if ac.MachineConfigRebuildFunc == nil {
		return "", ErrMachineConfigBuilder
	}
	path, err := ac.MachineConfigRebuildFunc(machineID)
	var rejected *MachineConfigRejectedError
	if errors.As(err, &rejected) && rejected.StoppedByHuman {
		return path, nil
	}
	return path, UserError(err)
}

// machineBuildFailure — исход обхода при несобравшемся конфиге: код причины и
// строка журнала, обе не зависят от языка интерфейса. Прежний файл обход уже
// вернул, поэтому текст самой ошибки («файл записан») здесь был бы неверен.
func machineBuildFailure(err error) (code, note string) {
	var rejected *MachineConfigRejectedError
	if errors.As(err, &rejected) {
		return services.AutoDeployCodeCoreRejected,
			services.AutoDeployCoreRejectedNote + " " + strings.TrimSpace(rejected.Cause.Error())
	}
	var keyed KeyedError
	if errors.As(err, &keyed) {
		return "", string(keyed)
	}
	return "", "build: " + err.Error()
}

// repeatedBuildFailure — та же причина, что в прошлой записи журнала. С кодом
// сравнивается код: в тексте отказа ядра стоит имя временного файла.
func repeatedBuildFailure(prev *services.AutoDeployRecord, out services.MachineAutoDeployOutcome) bool {
	if prev == nil || out.Result != services.AutoDeployBuildFailed || prev.Result != out.Result || prev.Code != out.Code {
		return false
	}
	return out.Code != "" || prev.Note == out.Note
}
