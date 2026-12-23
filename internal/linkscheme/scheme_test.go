package linkscheme

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeSystem — подставная система: одна программа на схему; choice — выбор
// человека в самой Windows, который запись не перебивает.
type fakeSystem struct {
	holder *Handler
	choice *Handler
	deny   error
}

func (f *fakeSystem) Current() (*Handler, error) {
	if f.choice != nil {
		return f.choice, nil
	}
	return f.holder, nil
}

func (f *fakeSystem) Register(exe string) error {
	if f.deny != nil {
		return f.deny
	}
	f.holder = &Handler{Exe: bundleOf(exe)}
	return nil
}

func (f *fakeSystem) Unregister(string) error {
	if f.deny != nil {
		return f.deny
	}
	f.holder = nil
	return nil
}

func (f *fakeSystem) OwnRecord(string) string      { return "" }
func (f *fakeSystem) RemoveOwnRecord(string) error { return nil }

// TestSetReportsWhatTheSystemSays — ответ галки берётся из системы, а не из
// того, что нажали.
func TestSetReportsWhatTheSystemSays(t *testing.T) {
	const me, other = "/opt/me/launcher", "/opt/other/app"
	denied := errors.New("denied")
	for _, c := range []struct {
		name string
		sys  *fakeSystem
		on   bool
		want Holder
		err  error
	}{
		{"никто → назначить", &fakeSystem{}, true, HolderThis, nil},
		{"другая программа → забрать", &fakeSystem{holder: &Handler{Exe: other}}, true, HolderThis, nil},
		{"прежнее место этого лаунчера — другая копия", &fakeSystem{holder: &Handler{Exe: "/gone/launcher"}}, true, HolderThis, nil},
		{"держим мы → снять", &fakeSystem{holder: &Handler{Exe: me}}, false, HolderNone, nil},
		{"отказ в правах → по-прежнему мы", &fakeSystem{holder: &Handler{Exe: me}, deny: denied}, false, HolderThis, denied},
		{"выбор в Windows главнее", &fakeSystem{choice: &Handler{Name: "Other", SystemChoice: true}}, true, HolderOther, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := Set(c.sys, me, c.on)
			if st.Holder != c.want || !errors.Is(err, c.err) {
				t.Fatalf("получили %+v, %v", st, err)
			}
			if c.sys.choice != nil && !st.Handler.SystemChoice {
				t.Fatal("выбор в Windows не отмечен")
			}
		})
	}
}

// newTestXDG — xdg-mime поверх mimeapps.list во временном каталоге.
func newTestXDG(t *testing.T) *xdgSystem {
	root := t.TempDir()
	s := &xdgSystem{dataHome: filepath.Join(root, "data"), configHome: filepath.Join(root, "config")}
	list := filepath.Join(s.configHome, "mimeapps.list")
	if err := os.MkdirAll(s.configHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(list, []byte("[Default Applications]\ntext/html=browser.desktop;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.xdgMime = func(args ...string) (string, error) {
		b, err := os.ReadFile(list)
		if err != nil {
			return "", err
		}
		switch args[0] {
		case "query":
			for _, l := range strings.Split(string(b), "\n") {
				if v := strings.TrimPrefix(l, schemeMime+"="); v != l {
					return strings.TrimSuffix(v, ";"), nil
				}
			}
		case "default":
			if err := dropDefault(list); err != nil {
				return "", err
			}
			b, _ = os.ReadFile(list)
			return "", os.WriteFile(list, append(b, schemeMime+"="+args[1]+"\n"...), 0o644)
		}
		return "", nil
	}
	return s
}

// TestXDGRegisterAndRemove — запись и снятие на Linux: чужие строки списка
// остаются, чужая запись не удаляется, путь со спецсимволами читается назад.
func TestXDGRegisterAndRemove(t *testing.T) {
	s := newTestXDG(t)
	exe := `/home/me/my "apps" 100% $HOME\x/launcher`
	st, err := CurrentStatus(s, exe)
	if err != nil || st.Holder != HolderNone {
		t.Fatalf("до записи: %+v, %v", st, err)
	}
	if st, err = Set(s, exe, true); err != nil || (st.Holder == HolderNone || s.OwnRecord(exe) == "") {
		t.Fatalf("после записи: %+v, %v", st, err)
	}
	if st.Handler.Exe != exe {
		t.Fatalf("программа %q, ждали %q", st.Handler.Exe, exe)
	}
	if err := s.RemoveOwnRecord("/another/copy"); err != nil || s.OwnRecord(exe) == "" {
		t.Fatalf("запись снята чужой копией: %v", err)
	}
	if st, err = Set(s, exe, false); err != nil || st.Holder != HolderNone {
		t.Fatalf("после снятия: %+v, %v", st, err)
	}
	b, _ := os.ReadFile(filepath.Join(s.configHome, "mimeapps.list"))
	if string(b) != "[Default Applications]\ntext/html=browser.desktop;\n" {
		t.Fatalf("mimeapps.list: %q", b)
	}
	if _, err := os.Stat(s.desktopPath()); !os.IsNotExist(err) {
		t.Fatalf(".desktop остался: %v", err)
	}
}
