//go:build windows

package linkscheme

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"singbox-launcher/internal/platform"
)

// registrySystem — Windows. Общую запись HKLM\Software\Classes\lxbox делает
// установщик, запись пользователя в HKCU главнее её. Выбор человека в Default
// apps (UserChoice) главнее обеих, и изменить его программа не может.
type registrySystem struct {
	scheme string // в тесте — своё имя, чтобы не задеть настоящую схему
}

// Native — запись схемы в этой системе.
func Native() System { return registrySystem{scheme: Scheme} }

const (
	commandSubkey = `\shell\open\command`
	// elevatedRegTimeout — сколько ждать reg.exe после согласия в окне UAC.
	elevatedRegTimeout = 30 * time.Second
)

func (s registrySystem) classKey() string { return `Software\Classes\` + s.scheme }

func (s registrySystem) command(exe string) string {
	return `"` + exe + `" -` + FlagName + ` "%1"`
}

func (s registrySystem) Current() (*Handler, error) {
	if progID := s.userChoice(); progID != "" && !strings.EqualFold(progID, s.scheme) {
		h := &Handler{Name: progID, SystemChoice: true}
		if cmd, err := readString(registry.CLASSES_ROOT, progID+commandSubkey, ""); err == nil {
			h.Exe = commandExe(cmd)
		}
		if name, err := readString(registry.CLASSES_ROOT, progID+`\Application`, "ApplicationName"); err == nil && !strings.HasPrefix(name, "@") {
			h.Name = name
		}
		return h, nil
	}
	cmd, err := readString(registry.CLASSES_ROOT, s.scheme+commandSubkey, "")
	if errors.Is(err, registry.ErrNotExist) || err == nil && cmd == "" {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read HKCR\\%s: %w", s.scheme, err)
	}
	return &Handler{Exe: commandExe(cmd)}, nil
}

// userChoice — ProgId, выбранный человеком в Windows; "" — не выбирал.
func (s registrySystem) userChoice() string {
	base := `Software\Microsoft\Windows\Shell\Associations\UrlAssociations\` + s.scheme
	for _, sub := range []string{`\UserChoiceLatest\ProgId`, `\UserChoice`} {
		if v, err := readString(registry.CURRENT_USER, base+sub, "ProgId"); err == nil && v != "" {
			return v
		}
	}
	return ""
}

func (s registrySystem) Register(exe string) error {
	// Чужая запись убирается целиком: её DelegateExecute или ddeexec перебили
	// бы нашу команду.
	if err := deleteTree(registry.CURRENT_USER, s.classKey()); err != nil {
		return err
	}
	for _, v := range []struct{ key, name, value string }{
		{"", "", "URL:" + s.scheme},
		{"", "URL Protocol", ""},
		{`\DefaultIcon`, "", `"` + exe + `",0`},
		{commandSubkey, "", s.command(exe)},
	} {
		if err := writeString(registry.CURRENT_USER, s.classKey()+v.key, v.name, v.value); err != nil {
			return fmt.Errorf("write HKCU\\%s%s: %w", s.classKey(), v.key, err)
		}
	}
	notifyAssocChanged()
	return nil
}

func (s registrySystem) Unregister(exe string) error {
	if err := s.RemoveOwnRecord(exe); err != nil {
		return err
	}
	if !s.recordIs(registry.LOCAL_MACHINE, exe) {
		return nil
	}
	// Общая запись установщика: нужны права администратора.
	if platform.IsElevated() {
		if err := deleteTree(registry.LOCAL_MACHINE, s.classKey()); err != nil {
			return err
		}
	} else if err := s.deleteMachineElevated(); err != nil {
		return err
	}
	notifyAssocChanged()
	return nil
}

// deleteMachineElevated удаляет общую запись системной reg.exe через одно
// окно UAC: с правами администратора исполняется только защищённый файл
// (docs/SECURITY_MODEL.md §3).
func (s registrySystem) deleteMachineElevated() error {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	p, err := platform.RunElevated(filepath.Join(sys, "reg.exe"),
		[]string{"delete", `HKLM\` + s.classKey(), "/f"}, sys, platform.ElevatedShowHidden)
	if err != nil {
		return err
	}
	defer func() { _ = p.Close() }()
	code, exited, err := p.Wait(elevatedRegTimeout)
	switch {
	case err != nil:
		return err
	case !exited:
		return errors.New("reg.exe did not finish in time")
	case code != 0:
		return fmt.Errorf("reg.exe failed with code %d", code)
	}
	return nil
}

func (s registrySystem) recordIs(root registry.Key, exe string) bool {
	cmd, err := readString(root, s.classKey()+commandSubkey, "")
	return err == nil && cmd != "" && samePath(commandExe(cmd), exe)
}

func (s registrySystem) OwnRecord(exe string) string {
	if s.recordIs(registry.CURRENT_USER, exe) {
		return `HKCU\` + s.classKey()
	}
	return ""
}

func (s registrySystem) RemoveOwnRecord(exe string) error {
	if s.OwnRecord(exe) == "" {
		return nil
	}
	if err := deleteTree(registry.CURRENT_USER, s.classKey()); err != nil {
		return err
	}
	notifyAssocChanged()
	return nil
}

// commandExe — программа из строки команды: в кавычках, иначе до «.exe» или
// первого пробела.
func commandExe(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if exp, err := registry.ExpandString(cmd); err == nil {
		cmd = exp
	}
	if strings.HasPrefix(cmd, `"`) {
		exe, _, _ := strings.Cut(cmd[1:], `"`)
		return exe
	}
	if i := strings.Index(strings.ToLower(cmd), ".exe"); i >= 0 {
		return cmd[:i+len(".exe")]
	}
	exe, _, _ := strings.Cut(cmd, " ")
	return exe
}

func readString(root registry.Key, path, name string) (string, error) {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer func() { _ = k.Close() }()
	v, _, err := k.GetStringValue(name)
	return v, err
}

func writeString(root registry.Key, path, name, value string) error {
	k, _, err := registry.CreateKey(root, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer func() { _ = k.Close() }()
	return k.SetStringValue(name, value)
}

var (
	modadvapi32        = windows.NewLazySystemDLL("advapi32.dll")
	modshell32         = windows.NewLazySystemDLL("shell32.dll")
	procRegDeleteTree  = modadvapi32.NewProc("RegDeleteTreeW")
	procSHChangeNotify = modshell32.NewProc("SHChangeNotify")
)

// deleteTree удаляет ключ со всем содержимым; ключа нет — не ошибка.
func deleteTree(root registry.Key, path string) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	r, _, _ := procRegDeleteTree.Call(uintptr(root), uintptr(unsafe.Pointer(p)))
	if e := windows.Errno(r); e != 0 && e != windows.ERROR_FILE_NOT_FOUND {
		return fmt.Errorf("delete %s: %w", path, e)
	}
	return nil
}

// notifyAssocChanged сообщает оболочке о смене ассоциаций: иначе она держит
// прежние до следующего входа.
func notifyAssocChanged() {
	const shcneAssocChanged = 0x08000000
	_, _, _ = procSHChangeNotify.Call(shcneAssocChanged, 0, 0, 0)
}
