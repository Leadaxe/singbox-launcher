//go:build windows && !go1.26

package platform

import "fyne.io/fyne/v2"

// SendNotification of the Win7 build (go1.20, Fyne 2.7.3) sends the text
// through PlainNotificationText. It always returns true: the caller must not
// fall back to fyne.App.SendNotification with the raw text.
func SendNotification(title, content string) bool {
	if app := fyne.CurrentApp(); app != nil {
		app.SendNotification(&fyne.Notification{
			Title:   PlainNotificationText(title),
			Content: PlainNotificationText(content),
		})
	}
	return true
}
