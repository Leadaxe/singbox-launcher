package tabs

import "singbox-launcher/ui/configurator/treepick"

// Пикер с ветками живёт в пакете treepick (им пользуется и окно правила в
// dialogs, SPEC 205); здесь — прежние имена для вкладок.
type detourTreePicker = treepick.Picker

var (
	newDetourTreePicker = treepick.New
	detourSmallIcon     = treepick.SmallIcon
	detourSpacer        = treepick.Spacer
	detourChevronRight  = treepick.ChevronRight
	detourChevronDown   = treepick.ChevronDown
	detourCheck         = treepick.Check
)

const (
	detourIconSize    = treepick.IconSize
	detourTreeMaxRows = treepick.MaxRows
)
