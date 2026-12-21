//go:build !windows

package platform

// IPv6DisabledInWindows — только Windows (SPEC 219).
func IPv6DisabledInWindows() (bool, error) { return false, nil }

// EnableIPv6InWindows — только Windows.
func EnableIPv6InWindows() error { return ErrElevationNotSupported }
