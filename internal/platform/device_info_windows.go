//go:build windows
// +build windows

// Package platform — device_info_windows.go provides identifiers sent to
// HWID-binding subscription providers (SPEC 061-F-N §"Request headers").
//
// Values cached at first call (see device_info_darwin.go for rationale).
// Both values are read from the registry: `wmic` is no longer installed by
// default since Windows 11 24H2, and without it both headers went out as
// `unknown`. `wmic` stays as a fallback for systems where the registry keys
// are missing. Fallback `unknown` when neither gives a value.
package platform

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"sync"

	"golang.org/x/sys/windows/registry"
)

var (
	deviceInfoOnce       sync.Once
	cachedDeviceOSVer    string
	cachedDeviceModelStr string
)

// DeviceOS returns the OS family string sent in `X-Device-OS`.
func DeviceOS() string { return "windows" }

// DeviceOSVersion returns the Windows build version (e.g. `10.0.19045`).
// Same format as `wmic os get Version`: major.minor.build. Cached.
func DeviceOSVersion() string {
	deviceInfoOnce.Do(loadDeviceInfo)
	return cachedDeviceOSVer
}

// DeviceModel returns the system model string (e.g. `Surface Pro 9`).
// The SMBIOS product name, the same value `wmic computersystem get Model`
// reports. Cached.
func DeviceModel() string {
	deviceInfoOnce.Do(loadDeviceInfo)
	return cachedDeviceModelStr
}

func loadDeviceInfo() {
	cachedDeviceOSVer = registryOSVersion()
	if cachedDeviceOSVer == "" {
		cachedDeviceOSVer = wmicValue("os", "Version")
	}
	if cachedDeviceOSVer == "" {
		cachedDeviceOSVer = "unknown"
	}
	cachedDeviceModelStr = registryString(`HARDWARE\DESCRIPTION\System\BIOS`, "SystemProductName")
	if cachedDeviceModelStr == "" {
		cachedDeviceModelStr = wmicValue("computersystem", "Model")
	}
	if cachedDeviceModelStr == "" {
		cachedDeviceModelStr = "unknown"
	}
}

// registryOSVersion builds major.minor.build from
// HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion. Windows 10 and later
// keep the major and minor numbers as DWORDs; the older `CurrentVersion`
// string ("6.3") is used when they are absent. Empty string on any error.
func registryOSVersion() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer func() { _ = k.Close() }()
	build, _, err := k.GetStringValue("CurrentBuildNumber")
	if err != nil || strings.TrimSpace(build) == "" {
		return ""
	}
	build = strings.TrimSpace(build)
	major, _, errMajor := k.GetIntegerValue("CurrentMajorVersionNumber")
	minor, _, errMinor := k.GetIntegerValue("CurrentMinorVersionNumber")
	if errMajor == nil && errMinor == nil {
		return fmt.Sprintf("%d.%d.%s", major, minor, build)
	}
	ver, _, err := k.GetStringValue("CurrentVersion")
	if err != nil || strings.TrimSpace(ver) == "" {
		return ""
	}
	return strings.TrimSpace(ver) + "." + build
}

// registryString reads one string value under HKLM. Empty string on any
// error or when the value is blank.
func registryString(path, name string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer func() { _ = k.Close() }()
	v, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}

// wmicValue runs `wmic <alias> get <property> /value` and parses the
// `Property=Value` line. Empty string on any error (caller substitutes
// `unknown`).
func wmicValue(alias, property string) string {
	var stdout bytes.Buffer
	cmd := exec.Command("wmic", alias, "get", property, "/value")
	PrepareCommand(cmd)
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return ""
	}
	prefix := property + "="
	for _, line := range strings.Split(stdout.String(), "\n") {
		line = strings.TrimRight(line, "\r\t ")
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	return ""
}
