//go:build !darwin && (!windows || go1.26)

package platform

// SendNotification has no platform-specific path outside macOS and the
// Win7 build (notify_win7.go): the caller sends through fyne.App.SendNotification.
func SendNotification(title, content string) bool { return false }
