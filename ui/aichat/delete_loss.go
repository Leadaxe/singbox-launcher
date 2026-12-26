package aichat

import (
	"strings"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/locale"
)

// lostText — what a deletion loses: the folders and subscriptions with the
// number of their servers, counted by the launcher, then the words of the model.
func lostText(e chatcore.Entry) string {
	var lines []string
	for _, l := range e.Loss {
		lines = append(lines, lossLine(l))
	}
	if e.Lost != "" {
		lines = append(lines, present(e, e.Lost))
	}
	return strings.Join(lines, "\n")
}

func lossLine(l chatcore.DeleteLoss) string {
	one := l.Servers == 1
	switch {
	case l.Subscription && one:
		return locale.Tf("Subscription “%s” and its 1 server", l.Name)
	case l.Subscription:
		return locale.Plural("Subscription “%[2]s” and its %[1]d servers", l.Servers, l.Name)
	case one:
		return locale.Tf("Folder “%s” and 1 server in it", l.Name)
	default:
		return locale.Plural("Folder “%[2]s” and %[1]d servers in it", l.Servers, l.Name)
	}
}
