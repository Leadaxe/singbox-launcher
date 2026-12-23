package linkscheme

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// xdgSystem — Linux: свой .desktop с MimeType схемы и умолчание, которое
// ставит xdg-mime. Без тега сборки: логика проверяется тестом на любой ОС.
type xdgSystem struct {
	dataHome   string   // $XDG_DATA_HOME
	configHome string   // $XDG_CONFIG_HOME
	dataDirs   []string // $XDG_DATA_DIRS
	xdgMime    func(args ...string) (string, error)
}

const (
	desktopID  = "singbox-launcher-links.desktop"
	schemeMime = "x-scheme-handler/" + Scheme
)

// Зовёт только system_linux.go; на остальных ОС функция нужна тесту логики.
//
//nolint:unused
func newXDGSystem() *xdgSystem {
	home, _ := os.UserHomeDir()
	env := func(name, def string) string {
		if v := os.Getenv(name); filepath.IsAbs(v) {
			return v
		}
		return def
	}
	return &xdgSystem{
		dataHome:   env("XDG_DATA_HOME", filepath.Join(home, ".local", "share")),
		configHome: env("XDG_CONFIG_HOME", filepath.Join(home, ".config")),
		dataDirs:   filepath.SplitList(env("XDG_DATA_DIRS", "/usr/local/share:/usr/share")),
		xdgMime: func(args ...string) (string, error) {
			out, err := exec.Command("xdg-mime", args...).Output()
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				err = fmt.Errorf("xdg-mime %s: %w: %s", args[0], err, strings.TrimSpace(string(ee.Stderr)))
			}
			return strings.TrimSpace(string(out)), err
		},
	}
}

func (s *xdgSystem) desktopPath() string {
	return filepath.Join(s.dataHome, "applications", desktopID)
}

func (s *xdgSystem) Current() (*Handler, error) {
	id, err := s.xdgMime("query", "default", schemeMime)
	if errors.Is(err, exec.ErrNotFound) {
		return nil, nil // нет xdg-utils — система ссылок не открывает
	}
	if err != nil || id == "" {
		return nil, err
	}
	for _, dir := range append([]string{s.dataHome}, s.dataDirs...) {
		if h := readDesktop(filepath.Join(dir, "applications", id)); h != nil {
			if h.Name == "" {
				h.Name = id
			}
			return h, nil
		}
	}
	return nil, nil // умолчание указывает на удалённый файл
}

func (s *xdgSystem) Register(exe string) error {
	if _, err := s.xdgMime("--version"); errors.Is(err, exec.ErrNotFound) {
		return err
	}
	p := s.desktopPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	text := "[Desktop Entry]\nType=Application\nName=" + appTitle +
		"\nExec=" + quoteExec(exe) + " -" + FlagName + " %u\nNoDisplay=true\nTerminal=false\nMimeType=" + schemeMime + ";\n"
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		return err
	}
	_, err := s.xdgMime("default", desktopID, schemeMime)
	return err
}

func (s *xdgSystem) Unregister(exe string) error { return s.RemoveOwnRecord(exe) }

func (s *xdgSystem) OwnRecord(exe string) string {
	if h := readDesktop(s.desktopPath()); h != nil && samePath(h.Exe, exe) {
		return s.desktopPath()
	}
	return ""
}

func (s *xdgSystem) RemoveOwnRecord(exe string) error {
	if s.OwnRecord(exe) == "" {
		return nil
	}
	if err := os.Remove(s.desktopPath()); err != nil {
		return err
	}
	// xdg-mime умолчание только ставит. Строка с удалённым файлом мешала бы
	// системе выбрать другую программу.
	for _, list := range []string{
		filepath.Join(s.configHome, "mimeapps.list"),
		filepath.Join(s.dataHome, "applications", "mimeapps.list"),
	} {
		if err := dropDefault(list); err != nil {
			return err
		}
	}
	return nil
}

// dropDefault убирает desktopID из строк схемы в mimeapps.list; остальное
// содержимое — побайтно прежнее.
func dropDefault(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var out []string
	for _, line := range strings.SplitAfter(string(b), "\n") {
		key, val, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) != schemeMime {
			out = append(out, line)
			continue
		}
		var rest []string
		for _, id := range strings.Split(strings.TrimSpace(val), ";") {
			if id != "" && id != desktopID {
				rest = append(rest, id)
			}
		}
		if len(rest) > 0 {
			out = append(out, key+"="+strings.Join(rest, ";")+";\n")
		}
	}
	res := []byte(strings.Join(out, ""))
	if bytes.Equal(res, b) {
		return nil
	}
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path, res, fi.Mode().Perm())
}

// readDesktop — программа и имя из .desktop; nil — файла нет.
func readDesktop(path string) *Handler {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	h, main := &Handler{}, false
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			main = line == "[Desktop Entry]"
			continue
		}
		if !main {
			continue
		}
		if v := strings.TrimPrefix(line, "Exec="); v != line {
			h.Exe = firstExecArg(v)
		} else if v := strings.TrimPrefix(line, "Name="); v != line {
			h.Name = v
		}
	}
	return h
}

// quoteExec — путь в кавычках по правилам ключа Exec; обратная черта
// удваивается ещё раз правилами строковых значений .desktop.
func quoteExec(p string) string {
	p = strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`).Replace(p)
	return `"` + p + `"`
}

// firstExecArg — программа из ключа Exec, обратное к quoteExec.
func firstExecArg(v string) string {
	v = strings.ReplaceAll(strings.TrimSpace(v), `\\`, `\`)
	var b strings.Builder
	quoted := strings.HasPrefix(v, `"`)
	if quoted {
		v = v[1:]
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if quoted && c == '\\' && i+1 < len(v) {
			i++
			b.WriteByte(v[i])
			continue
		}
		if c == '"' && quoted || c == ' ' && !quoted {
			break
		}
		if c == '%' && i+1 < len(v) && v[i+1] == '%' {
			i++
		}
		b.WriteByte(c)
	}
	return b.String()
}
