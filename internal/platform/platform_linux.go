//go:build linux
// +build linux

package platform

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"

	"singbox-launcher/internal/debuglog"
)

// GetExecutableNames returns platform-specific executable names
func GetExecutableNames() string {
	return "sing-box"
}

// GetWintunPathFor — wintun.dll рядом с выбранным ядром (SPEC 135 §3.3):
// загрузчик ОС ищет её рядом с sing-box.exe. Только Windows, иначе "".
func GetWintunPathFor(coreDir string) string {
	return ""
}

// OpenFolder opens a folder in the default file manager
func OpenFolder(path string) error {
	return exec.Command("xdg-open", path).Start()
}

// openURL opens a URL in the default browser; callers go through OpenURL.
func openURL(url string) error {
	return exec.Command("xdg-open", url).Start()
}

// KillProcess kills a process by name
func KillProcess(processName string) error {
	return exec.Command("killall", processName).Run()
}

// KillProcessByPID kills a process by PID
func KillProcessByPID(pid int) error {
	return exec.Command("kill", "-9", strconv.Itoa(pid)).Run()
}

// SendCtrlBreak is not applicable on Linux; provided for interface parity.
func SendCtrlBreak(pid int) error {
	// CTRL_BREAK_EVENT is Windows-specific; callers should use SIGINT directly on Linux.
	return fmt.Errorf("SendCtrlBreak not supported on linux for pid %d", pid)
}

// PrepareCommand prepares a command with platform-specific attributes
func PrepareCommand(cmd *exec.Cmd) {
	// No special attributes needed for Linux
	// Capabilities should be set on the sing-box binary itself
}

// GetProcessNameForCheck returns the process name to check for running instances
func GetProcessNameForCheck() string {
	return "sing-box"
}

// GetBuildFlags returns platform-specific build flags
func GetBuildFlags() string {
	return ""
}

// Bits of the capabilities in linux/capability.h; both are in the first word.
const (
	capNetBindService = 10
	capNetAdmin       = 12
)

// CheckSingBoxCapabilities reports whether the file of the core has the capabilities
// TUN needs. They are read from the file itself: getcap is not in PATH of a usual user
// on Debian, and without it a core with the capabilities looked like one without them.
func CheckSingBoxCapabilities(singboxPath string) bool {
	// struct vfs_cap_data, little-endian: magic, then permitted and inheritable words.
	data := make([]byte, 64)
	n, err := syscall.Getxattr(singboxPath, "security.capability", data)
	if err != nil || n < 8 {
		if err != nil && err != syscall.ENODATA {
			debuglog.WarnLog("capabilities of %s: %v", singboxPath, err)
		}
		return false
	}
	permitted := binary.LittleEndian.Uint32(data[4:8])
	const want = 1<<capNetBindService | 1<<capNetAdmin
	return permitted&want == want
}

// GetSetCapCommand returns the command to set capabilities on sing-box
func GetSetCapCommand(singboxPath string) string {
	return fmt.Sprintf("sudo setcap 'cap_net_admin,cap_net_bind_service=+ep' %s", singboxPath)
}

// SuggestCapabilities shows a dialog suggesting to set capabilities
// This should be called from the UI layer
func SuggestCapabilities(singboxPath string) string {
	command := GetSetCapCommand(singboxPath)
	return fmt.Sprintf(
		"⚠️ Sing-box requires elevated privileges to create TUN interface.\n\n"+
			"To avoid entering password every time, set capabilities once:\n\n"+
			"%s\n\n"+
			"This will allow sing-box to run without sudo/pkexec.",
		command,
	)
}

// CheckAndSuggestCapabilities checks capabilities and returns a suggestion if needed
// Returns empty string if capabilities are OK, otherwise returns suggestion message
func CheckAndSuggestCapabilities(singboxPath string) string {
	// Check if file exists
	if _, err := os.Stat(singboxPath); os.IsNotExist(err) {
		return "" // File doesn't exist yet, skip check
	}

	if !CheckSingBoxCapabilities(singboxPath) {
		return SuggestCapabilities(singboxPath)
	}

	return "" // Capabilities are OK
}

// GetSystemSOCKSProxy returns system SOCKS proxy settings if enabled
// On Linux, this is not currently implemented
func GetSystemSOCKSProxy() (host string, port int, enabled bool, err error) {
	debuglog.DebugLog("platform: GetSystemSOCKSProxy is not implemented on Linux")
	return "", 0, false, fmt.Errorf("GetSystemSOCKSProxy is not implemented on Linux")
}

// SetupDockReopenHandler is a no-op on Linux (Dock is macOS-specific)
func SetupDockReopenHandler(showWindowCallback func()) {
	debuglog.DebugLog("platform: SetupDockReopenHandler is not implemented on Linux (Dock is macOS-specific)")
}

// CleanupDockReopenHandler is a no-op on Linux (Dock is macOS-specific)
func CleanupDockReopenHandler() {
	debuglog.DebugLog("platform: CleanupDockReopenHandler is not implemented on Linux (Dock is macOS-specific)")
}
