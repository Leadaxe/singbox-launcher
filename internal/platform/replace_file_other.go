//go:build !windows

package platform

import "os"

// ReplaceFile renames tmp over dst, the last step of an atomic file write.
func ReplaceFile(tmp, dst string) error {
	return os.Rename(tmp, dst)
}
