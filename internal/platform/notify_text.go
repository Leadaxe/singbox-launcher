package platform

import "strings"

// notificationTextReplacer swaps the characters that PowerShell acts on inside
// a double-quoted string and that Fyne 2.7.3 leaves as they are.
//
//   - "$" starts a variable or a $(command); a backtick before it is no help,
//     Fyne doubles every backtick;
//   - PowerShell takes typographic double quotes for the plain one and ends the
//     string on them; the plain quote is escaped by Fyne itself;
//   - NUL cannot be part of a script.
var notificationTextReplacer = strings.NewReplacer(
	"$", "\uff04",
	"\u201c", `"`,
	"\u201d", `"`,
	"\u201e", `"`,
	"\x00", "",
)

// PlainNotificationText makes text safe for the notifications of Fyne before
// 2.8.5 on Windows, which put it into a PowerShell script
// (GHSA-558x-h934-5rwc). Only the Win7 build needs it: it stays on Fyne 2.7.3.
func PlainNotificationText(s string) string {
	return notificationTextReplacer.Replace(s)
}
