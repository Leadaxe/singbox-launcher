//go:build windows

package linkscheme

import (
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestRegistryRegisterAndRemove — настоящий HKCU, но со своим именем схемы.
func TestRegistryRegisterAndRemove(t *testing.T) {
	s := registrySystem{scheme: fmt.Sprintf("lxbox-test-%d", os.Getpid())}
	me, other := `C:\My Apps\singbox-launcher.exe`, `C:\Other\app.exe`
	t.Cleanup(func() { _ = s.RemoveOwnRecord(me); _ = s.RemoveOwnRecord(other) })
	if st, err := CurrentStatus(s, me); err != nil || st.Holder != HolderNone {
		t.Fatalf("до записи: %+v, %v", st, err)
	}
	if err := s.Register(other); err != nil {
		t.Fatal(err)
	}
	if st, err := CurrentStatus(s, me); err != nil || st.Holder != HolderOther || st.Handler.Exe != other {
		t.Fatalf("чужая запись: %+v, %v", st, err)
	}
	if err := s.RemoveOwnRecord(me); err != nil || s.OwnRecord(other) == "" {
		t.Fatalf("чужая запись снята: %v", err)
	}
	if st, err := Set(s, me, true); err != nil || st.Holder != HolderThis {
		t.Fatalf("после записи: %+v, %v", st, err)
	}
	if st, err := Set(s, me, false); err != nil || st.Holder != HolderNone {
		t.Fatalf("после снятия: %+v, %v", st, err)
	}
}

func TestSendToRunningInstance(t *testing.T) {
	const link = "lxbox://sub/https://example.com/s?a=1&b=%20x#Мой"
	got := make(chan string, 1)
	if err := Listen(func(l string) { got <- l }); err != nil {
		t.Fatal(err)
	}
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
}

// Ссылка в командной строке повышенного процесса (platform.RunElevated)
// остаётся одним аргументом, что бы в ней ни было.
func TestLinkStaysOneArgument(t *testing.T) {
	want := []string{"exe", "-handoff=h", `-link=lxbox://sub/x" -purge-data -yes \" & calc \\`}
	got, err := windows.DecomposeCommandLine(windows.ComposeCommandLine(want))
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("получили %q, %v", got, err)
	}
}
