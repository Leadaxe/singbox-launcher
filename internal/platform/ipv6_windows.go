//go:build windows

package platform

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// tcpip6ParamsKey — ключ, где Windows хранит DisabledComponents (SPEC 219).
const (
	tcpip6ParamsKey        = `SYSTEM\CurrentControlSet\Services\Tcpip6\Parameters`
	tcpip6ParamsKeyFull    = `HKLM\` + tcpip6ParamsKey
	disabledComponentsName = "DisabledComponents"
	// disabledNativeBit — IPv6 выключен на обычных (не туннельных)
	// интерфейсах; его несут 0x10, 0xff и 0xffffffff. 0x20 (предпочитать
	// IPv4) IPv6 не выключает.
	disabledNativeBit = 0x10

	enableIPv6WaitTimeout = 60 * time.Second
)

// IPv6DisabledInWindows — выключен ли IPv6 в реестре Windows
// (DisabledComponents). Параметра нет — IPv6 включён.
func IPv6DisabledInWindows() (bool, error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, tcpip6ParamsKey, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	defer func() { _ = k.Close() }()
	v, _, err := k.GetIntegerValue(disabledComponentsName)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return v&disabledNativeBit != 0, nil
}

// EnableIPv6InWindows удаляет DisabledComponents. С правами администратора —
// напрямую, без них — `%SystemRoot%\System32\reg.exe delete …` через окно
// UAC (отказ — ErrElevationCancelled). Действует после перезагрузки Windows.
func EnableIPv6InWindows() error {
	if IsElevated() {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, tcpip6ParamsKey, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer func() { _ = k.Close() }()
		if err := k.DeleteValue(disabledComponentsName); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	sys, err := windows.GetSystemDirectory()
	if err != nil || sys == "" {
		sys = `C:\Windows\System32`
	}
	p, err := RunElevated(filepath.Join(sys, "reg.exe"),
		[]string{"delete", tcpip6ParamsKeyFull, "/v", disabledComponentsName, "/f"},
		sys, ElevatedShowHidden)
	if err != nil {
		return err
	}
	defer func() { _ = p.Close() }()
	code, exited, err := p.Wait(enableIPv6WaitTimeout)
	if err != nil {
		return err
	}
	if !exited {
		return errors.New("reg.exe did not finish in time")
	}
	if disabled, rerr := IPv6DisabledInWindows(); rerr == nil && !disabled {
		// reg.exe выходит с 1, если параметра уже нет: цель достигнута.
		return nil
	}
	return fmt.Errorf("reg.exe exited with code %d", code)
}
