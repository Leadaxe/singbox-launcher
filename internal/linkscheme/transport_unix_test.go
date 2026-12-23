//go:build !windows

package linkscheme

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestSendToRunningInstance — ссылка доходит до первого экземпляра; без него
// ErrNoInstance; сокет упавшего процесса не мешает; мусор не принимается.
func TestSendToRunningInstance(t *testing.T) {
	dir, err := os.MkdirTemp("", "lnk") // короткий путь: предел сокета 104 байта
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("XDG_RUNTIME_DIR", dir)

	const link = "lxbox://sub/https://example.com/s?a=1&b=%20x#Мой 🚀"
	if err := Send(link); !errors.Is(err, ErrNoInstance) {
		t.Fatalf("без экземпляра: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "singbox-launcher-link.sock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 4)
	if err := Listen(func(l string) { got <- l }); err != nil {
		t.Fatal(err)
	}
	if err := Listen(func(string) {}); err == nil {
		t.Fatal("второй экземпляр занял канал первого")
	}
	c, err := net.Dial("unix", filepath.Join(dir, "singbox-launcher-link.sock"))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = c.Write([]byte{0xff, 0xff, 0xff, 0xff}) // длина больше предела
	_ = c.Close()
	if err := Send(link); err != nil {
		t.Fatal(err)
	}
	select {
	case l := <-got:
		if l != link {
			t.Fatalf("получили %q", l)
		}
	case <-time.After(transportTimeout):
		t.Fatal("ссылка не дошла")
	}
	if len(got) != 0 {
		t.Fatalf("лишняя ссылка %q", <-got)
	}
}

// Каталог, открытый другим пользователям, не используется.
func TestSocketDirMustBePrivate(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_RUNTIME_DIR", dir)
	if _, err := socketPath(); err == nil {
		t.Fatal("каталог 0755 принят")
	}
}
