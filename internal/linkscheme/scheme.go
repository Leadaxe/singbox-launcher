// Package linkscheme — схема `lxbox` в операционной системе: кто открывает
// такие ссылки, запись этого лаунчера и передача ссылки уже запущенному
// экземпляру (SPEC 220).
//
//   - Windows: запись в реестре (system_windows.go). Общую (HKLM) делает
//     установщик, запись пользователя (HKCU) — галка в Settings.
//   - Linux: файл .desktop и умолчание xdg-mime (system_xdg.go), по галке.
//   - macOS: схему объявляет Info.plist сборки, ссылку приносит Apple Event
//     (system_darwin.go); второго экземпляра нет.
//
// При старте лаунчер запись не создаёт и не чинит.
package linkscheme

import (
	"path/filepath"
	"runtime"
	"strings"
)

const (
	// Scheme — схема, которую открывает лаунчер.
	Scheme = "lxbox"
	// FlagName — флаг, с которым система запускает лаунчер: `-link <ссылка>`.
	FlagName = "link"

	// appTitle — имя программы в системных списках.
	appTitle = "Singbox Launcher"
)

// Handler — программа, которую система откроет по ссылке.
type Handler struct {
	Exe  string // исполняемый файл (macOS — бандл); "" — не узнать
	Name string // имя для человека; может быть пустым
	// SystemChoice — программу человек выбрал в самой Windows (Default apps):
	// такой выбор главнее записи реестра, и менять его может только он сам.
	SystemChoice bool
}

// Label — чем назвать программу человеку: путь, без него имя.
func (h Handler) Label() string {
	if h.Exe != "" {
		return h.Exe
	}
	return h.Name
}

// Holder — кто держит схему относительно этого лаунчера.
type Holder int

const (
	HolderNone  Holder = iota // никто
	HolderThis                // этот лаунчер
	HolderOther               // другая программа или другая копия лаунчера
)

// Status — кто сейчас открывает ссылки.
type Status struct {
	Holder  Holder
	Handler Handler // пустой у HolderNone
}

// System — запись схемы в операционной системе.
type System interface {
	// Current — кого откроет система; nil — никого.
	Current() (*Handler, error)
	// Register назначает exe вместо того, кто был.
	Register(exe string) error
	// Unregister снимает записи, которые указывают на exe; чужие не трогает.
	Unregister(exe string) error
	// OwnRecord — где лежит запись пользователя, если она указывает на exe;
	// "" — такой нет. Нужна очистке данных.
	OwnRecord(exe string) string
	// RemoveOwnRecord убирает запись пользователя, если она указывает на exe.
	// Общую запись Windows не трогает: её снимает деинсталлятор.
	RemoveOwnRecord(exe string) error
}

// CurrentStatus перечитывает состояние из системы. exe — этот лаунчер
// (на macOS путь внутри бандла).
func CurrentStatus(sys System, exe string) (Status, error) {
	h, err := sys.Current()
	if err != nil || h == nil {
		return Status{}, err
	}
	if h.Exe != "" && samePath(h.Exe, bundleOf(exe)) {
		return Status{Holder: HolderThis, Handler: *h}, nil
	}
	return Status{Holder: HolderOther, Handler: *h}, nil
}

// Set — галка настройки: назначить этот лаунчер или снять его запись. Ответ —
// состояние, перечитанное из системы, а не предполагаемое.
func Set(sys System, exe string, on bool) (Status, error) {
	var opErr error
	if on {
		opErr = sys.Register(exe)
	} else {
		opErr = sys.Unregister(exe)
	}
	st, err := CurrentStatus(sys, exe)
	if opErr != nil {
		err = opErr
	}
	return st, err
}

// bundleOf — бандл .app, в котором лежит exe; вне бандла — сам exe.
func bundleOf(exe string) string {
	if runtime.GOOS == "darwin" {
		if i := strings.LastIndex(exe, ".app/Contents/MacOS/"); i >= 0 {
			return exe[:i+len(".app")]
		}
	}
	return exe
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "linux" {
		return a == b
	}
	return strings.EqualFold(a, b)
}
