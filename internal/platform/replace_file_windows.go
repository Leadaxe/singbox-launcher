//go:build windows

package platform

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

const (
	replaceFileAttempts = 12
	replaceFilePause    = 25 * time.Millisecond
)

// ReplaceFile renames tmp over dst, the last step of an atomic file write.
//
// Windows refuses to replace a file somebody has open for reading (os.Open
// gives no delete sharing). Our readers hold it for milliseconds, so the rename
// is repeated for up to 0.3 s; any other error is returned at once.
func ReplaceFile(tmp, dst string) error {
	for attempt := 1; ; attempt++ {
		err := os.Rename(tmp, dst)
		busy := errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)
		if !busy || attempt == replaceFileAttempts {
			return err
		}
		time.Sleep(replaceFilePause)
	}
}
