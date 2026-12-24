package platform

import (
	"os"
	"syscall"
)

// FileChangeTime — time of the last change of the file or of its attributes
// (ctime), ns: unlike the modification time it moves on chmod and when the
// quarantine attribute is removed. 0 — unknown.
func FileChangeTime(fi os.FileInfo) int64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return st.Ctimespec.Nano()
	}
	return 0
}
