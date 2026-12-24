//go:build windows

package linkscheme

import (
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"singbox-launcher/internal/debuglog"
)

// pipeName — канал этого пользователя в этом сеансе входа. SID в имени:
// каналы двух пользователей не пересекаются.
func pipeName() (name, sid string, err error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", "", err
	}
	sid = u.User.Sid.String()
	var session uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil {
		return "", "", err
	}
	return fmt.Sprintf(`\\.\pipe\SingboxLauncher.Link.%d.%s`, session, sid), sid, nil
}

// pipeSecurity — владелец и единственный допущенный — пользователь. Метка
// Medium нужна, когда лаунчер работает от администратора: нажатие приходит
// от обычного процесса, и без метки запись вверх по уровню запрещена.
func pipeSecurity(sid string) (*windows.SecurityAttributes, error) {
	sd, err := windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;;GA;;;" + sid + ")S:(ML;;NW;;;ME)")
	if err != nil {
		return nil, err
	}
	return &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}, nil
}

// pipeConn — конец канала с пределом ожидания: по его истечении
// незавершённые чтение и запись отменяются.
type pipeConn struct {
	h     windows.Handle
	timer *time.Timer
	once  sync.Once
}

func newPipeConn(h windows.Handle) *pipeConn {
	c := &pipeConn{h: h}
	c.timer = time.AfterFunc(transportTimeout, func() { _ = windows.CancelIoEx(h, nil) })
	return c
}

func (c *pipeConn) Read(b []byte) (int, error) {
	var n uint32
	err := windows.ReadFile(c.h, b, &n, nil)
	if err == nil && n == 0 && len(b) > 0 {
		return 0, io.EOF
	}
	return int(n), err
}

func (c *pipeConn) Write(b []byte) (int, error) {
	var n uint32
	err := windows.WriteFile(c.h, b, &n, nil)
	return int(n), err
}

func (c *pipeConn) Close() {
	c.once.Do(func() {
		// Таймер останавливается до закрытия: дескриптор могут выдать снова.
		c.timer.Stop()
		_ = windows.CloseHandle(c.h)
	})
}

// Send отдаёт ссылку запущенному экземпляру. ErrNoInstance — его нет.
func Send(link string) error {
	name, sid, err := pipeName()
	if err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	var h windows.Handle
	for deadline := time.Now().Add(transportTimeout); ; time.Sleep(50 * time.Millisecond) {
		// SECURITY_IDENTIFICATION: принимающая сторона не может действовать от
		// имени этого процесса.
		h, err = windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil,
			windows.OPEN_EXISTING, windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_PIPE_BUSY) || time.Now().After(deadline) {
			return fmt.Errorf("%w: %v", ErrNoInstance, err)
		}
	}
	c := newPipeConn(h)
	defer c.Close()
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	if owner, _, err := sd.Owner(); err != nil || owner == nil || owner.String() != sid {
		return errors.New("the pipe belongs to another user")
	}
	allowForeground(h)
	return writeLink(c, link)
}

var (
	modkernel32                  = windows.NewLazySystemDLL("kernel32.dll")
	moduser32                    = windows.NewLazySystemDLL("user32.dll")
	procGetNamedPipeServerPID    = modkernel32.NewProc("GetNamedPipeServerProcessId")
	procAllowSetForegroundWindow = moduser32.NewProc("AllowSetForegroundWindow")
)

// allowForeground отдаёт запущенному лаунчеру право поднять окно: право есть
// у процесса, который только что запустил пользователь, то есть у этого.
func allowForeground(h windows.Handle) {
	var pid uint32
	if r, _, _ := procGetNamedPipeServerPID.Call(uintptr(h), uintptr(unsafe.Pointer(&pid))); r != 0 {
		_, _, _ = procAllowSetForegroundWindow.Call(uintptr(pid))
	}
}

// Listen принимает ссылки от следующих запусков, пока процесс жив. onLink
// зовётся из горутины. Экземпляр, который уже слушает, не вытесняется.
func Listen(onLink func(string)) error {
	name, sid, err := pipeName()
	if err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	sa, err := pipeSecurity(sid)
	if err != nil {
		return err
	}
	create := func(first bool) (windows.Handle, error) {
		mode := uint32(windows.PIPE_ACCESS_DUPLEX)
		if first {
			mode |= windows.FILE_FLAG_FIRST_PIPE_INSTANCE
		}
		return windows.CreateNamedPipe(p, mode,
			windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS,
			windows.PIPE_UNLIMITED_INSTANCES, 4096, 4096, 0, sa)
	}
	h, err := create(true)
	if err != nil {
		return err
	}
	go func() {
		for {
			if err := windows.ConnectNamedPipe(h, nil); err != nil && !errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
				debuglog.WarnLog("links: waiting for a connection: %v", err)
				_ = windows.CloseHandle(h)
				return
			}
			// Следующий конец — до обслуживания этого: канал не исчезает.
			next, err := create(false)
			go func(h windows.Handle) {
				c := newPipeConn(h)
				defer c.Close()
				readLink(c, onLink)
				// Дождаться, пока другая сторона прочтёт ответ и закроет канал.
				_, _ = c.Read(make([]byte, 1))
			}(h)
			if err != nil {
				debuglog.WarnLog("links: create the next pipe end: %v", err)
				return
			}
			h = next
		}
	}()
	return nil
}
