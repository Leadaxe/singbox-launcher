package aichat

import (
	_ "embed"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"

	chatcore "singbox-launcher/core/aichat"
)

var (
	//go:embed icons/pawn.svg
	pawnSVG []byte
	//go:embed icons/knight.svg
	knightSVG []byte
	//go:embed icons/queen.svg
	queenSVG []byte
	//go:embed icons/pawn_own.svg
	pawnOwnSVG []byte
	//go:embed icons/knight_own.svg
	knightOwnSVG []byte
	//go:embed icons/queen_own.svg
	queenOwnSVG []byte
	//go:embed icons/pawn_globe.svg
	pawnGlobeSVG []byte
	//go:embed icons/knight_globe.svg
	knightGlobeSVG []byte
	//go:embed icons/queen_globe.svg
	queenGlobeSVG []byte
	//go:embed icons/lock.svg
	lockSVG []byte
	//go:embed icons/lock_open.svg
	lockOpenSVG []byte
	//go:embed icons/flag.svg
	flagSVG []byte
	//go:embed icons/quote.svg
	quoteSVG []byte
	//go:embed icons/chat.svg
	chatSVG []byte
	//go:embed icons/good.svg
	goodSVG []byte
	//go:embed icons/bad.svg
	badSVG []byte
)

var (
	iconLock     = themed("aichat-lock.svg", lockSVG)
	iconLockOpen = themed("aichat-lock-open.svg", lockOpenSVG)
	iconFlag     = themed("aichat-flag.svg", flagSVG)
	iconQuote    = themed("aichat-quote.svg", quoteSVG)
	iconChat     = themed("aichat-chat.svg", chatSVG)
	iconGood     = themed("aichat-good.svg", goodSVG)
	iconBad      = themed("aichat-bad.svg", badSVG)

	// The level is a chess piece: a pawn, a knight, a queen.
	levelIcons = map[chatcore.Level]fyne.Resource{
		chatcore.LevelLow:    themed("aichat-pawn.svg", pawnSVG),
		chatcore.LevelMedium: themed("aichat-knight.svg", knightSVG),
		chatcore.LevelHigh:   themed("aichat-queen.svg", queenSVG),
	}
	// The strength of an own model — the same figures with a small G in the
	// corner or, of a custom address, with a globe. The letter is an outline of Outfit Medium (OFL).
	ownLevelIcons = map[chatcore.Level]fyne.Resource{
		chatcore.LevelLow:    themed("aichat-pawn-own.svg", pawnOwnSVG),
		chatcore.LevelMedium: themed("aichat-knight-own.svg", knightOwnSVG),
		chatcore.LevelHigh:   themed("aichat-queen-own.svg", queenOwnSVG),
	}
	globeLevelIcons = map[chatcore.Level]fyne.Resource{
		chatcore.LevelLow:    themed("aichat-pawn-globe.svg", pawnGlobeSVG),
		chatcore.LevelMedium: themed("aichat-knight-globe.svg", knightGlobeSVG),
		chatcore.LevelHigh:   themed("aichat-queen-globe.svg", queenGlobeSVG),
	}
)

func ownLevelIcon(own *chatcore.OwnView) fyne.Resource {
	if own.Service == chatcore.ServiceGoogle {
		return ownLevelIcons[own.Level]
	}
	return globeLevelIcons[own.Level]
}

func themed(name string, svg []byte) fyne.Resource {
	return theme.NewThemedResource(&fyne.StaticResource{StaticName: name, StaticContent: svg})
}

func permissionsIcon(bypass bool) fyne.Resource {
	if bypass {
		return iconLockOpen
	}
	return iconLock
}
