package platform

import "os"

// FileChangeTime — see the unix versions. Windows has no such time in
// os.FileInfo: 0, unknown.
func FileChangeTime(os.FileInfo) int64 { return 0 }
