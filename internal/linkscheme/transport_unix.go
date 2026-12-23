//go:build !windows

package linkscheme

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"singbox-launcher/internal/debuglog"
)

// socketPath — сокет в каталоге, доступном только этому пользователю:
// $XDG_RUNTIME_DIR, без него — свой каталог 0700 во временном.
func socketPath() (string, error) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = filepath.Join(os.TempDir(), fmt.Sprintf("singbox-launcher-%d", os.Getuid()))
		if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || !fi.IsDir() || int(st.Uid) != os.Getuid() || fi.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("%s is not a private directory of this user", dir)
	}
	return filepath.Join(dir, "singbox-launcher-link.sock"), nil
}

// Send отдаёт ссылку запущенному экземпляру. ErrNoInstance — его нет.
func Send(link string) error {
	path, err := socketPath()
	if err != nil {
		return err
	}
	c, err := net.DialTimeout("unix", path, transportTimeout)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNoInstance, err)
	}
	defer func() { _ = c.Close() }()
	if !peerIsSameUser(c.(*net.UnixConn)) {
		return errors.New("the socket belongs to another user")
	}
	_ = c.SetDeadline(time.Now().Add(transportTimeout))
	return writeLink(c, link)
}

// Listen принимает ссылки от следующих запусков, пока процесс жив. onLink
// зовётся из горутины. Экземпляр, который уже слушает, не вытесняется.
func Listen(onLink func(string)) error {
	path, err := socketPath()
	if err != nil {
		return err
	}
	if c, err := net.DialTimeout("unix", path, transportTimeout); err == nil {
		_ = c.Close()
		return errors.New("another instance already accepts links")
	}
	// Сокет упавшего процесса остаётся файлом и мешает bind.
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = l.Close()
		return err
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				debuglog.WarnLog("links: accept: %v", err)
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				if !peerIsSameUser(c.(*net.UnixConn)) {
					debuglog.WarnLog("links: a connection of another user refused")
					return
				}
				_ = c.SetDeadline(time.Now().Add(transportTimeout))
				readLink(c, onLink)
			}()
		}
	}()
	return nil
}
