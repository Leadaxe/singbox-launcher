package linkscheme

import (
	"net"
	"os"

	"golang.org/x/sys/unix"
)

// peerIsSameUser — на другом конце сокета процесс того же пользователя.
func peerIsSameUser(c *net.UnixConn) bool {
	raw, err := c.SyscallConn()
	if err != nil {
		return false
	}
	same := false
	if err := raw.Control(func(fd uintptr) {
		cred, err := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		same = err == nil && int(cred.Uid) == os.Getuid()
	}); err != nil {
		return false
	}
	return same
}
