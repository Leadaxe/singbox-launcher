// Package accesstext — one text about the settings that open this computer, for
// the card of the assistant and the windows of adding a server.
package accesstext

import (
	"strings"

	"singbox-launcher/core/ownaccess"
	"singbox-launcher/internal/locale"
)

// Of — a line for each kind; empty — there is nothing to say.
func Of(kinds []ownaccess.Kind) string {
	var lines []string
	for _, k := range []struct {
		kind ownaccess.Kind
		text string
	}{
		{ownaccess.RemoteSignIn, locale.T("This server lets others sign in to this computer remotely, over SSH.")},
		{ownaccess.RunsProgram, locale.T("This server runs a program on this computer when it connects.")},
		{ownaccess.OwnFolder, locale.T("This server writes files into a folder of its choice on this computer.")},
	} {
		for _, have := range kinds {
			if have == k.kind {
				lines = append(lines, k.text)
				break
			}
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n" + locale.T("Add it only if you trust where it came from.")
}
