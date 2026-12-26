package business

import (
	"errors"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/nodewarn"
)

// BodyRefusalText — отказ записать тело узла (stateedit.BodyRefusal) на языке
// окна; прочие ошибки — как есть. label — подпись поля формы по пути тела; nil —
// поля называются путём.
func BodyRefusalText(err error, label func(path string) string) error {
	var r *stateedit.BodyRefusal
	if !errors.As(err, &r) {
		return err
	}
	if label == nil {
		label = func(path string) string { return path }
	}
	switch {
	case len(r.Missing) > 0:
		names := make([]string, len(r.Missing))
		for i, p := range r.Missing {
			names[i] = label(p)
		}
		return errors.New(locale.Tf("Required: %s", strings.Join(names, ", ")))
	case r.Range != nil:
		return errors.New(locale.Tf("%s must be within %s…%s", label(r.Range.Path), stateedit.RangeEdge(r.Range.Min), stateedit.RangeEdge(r.Range.Max)))
	case r.Warning != nil:
		if text := nodewarn.Summary([]state.NodeWarning{*r.Warning}); text != "" {
			return errors.New(text)
		}
		return errors.New(r.Warning.Code)
	}
	return errors.New(locale.Tf("%s is invalid", label(r.Path)))
}
