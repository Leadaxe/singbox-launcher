// Package uitheme — вид всех окон лаунчера: цвета, скругления, начертания.
//
// Тема одна на приложение и ставится в core/uiservice. Значки она берёт у
// internal/icons, всё неназванное здесь — у стандартной темы Fyne.
//
// Правила палитры описаны в docs/UI_STYLE.ru.md.
//
// go1.20-совместимо (Win7-джоба).
package uitheme

import (
	_ "embed"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"

	"singbox-launcher/internal/icons"
)

// Имена цветов, которых нет у Fyne.
const (
	// ColorCard — фон блока настроек; он чуть светлее окна.
	ColorCard fyne.ThemeColorName = "launcherCard"
	// ColorMuted — пояснение: приглушённый, но читаемый текст (не ниже
	// 4,5:1). Тем же цветом Fyne рисует подсказку внутри поля.
	//
	// ColorNameDisabled для пояснений не годится: это цвет выключенного.
	ColorMuted = theme.ColorNamePlaceHolder
	// ColorSlow — медленный сервер: между предупреждением и ошибкой.
	ColorSlow fyne.ThemeColorName = "launcherSlow"
)

// regular — Noto Sans из Fyne со стрелками ← ↑ → ↓ (font/add_arrows.py): без них
// Fyne берёт стрелку и пробел после неё из запасного шрифта.
//
//go:embed font/NotoSans-Regular.ttf
var regularFont []byte

var regular = fyne.NewStaticResource("NotoSans-Regular-Arrows.ttf", regularFont)

//go:embed font/NotoSans-Medium.ttf
var mediumFont []byte

// medium стоит на месте жирного. Fyne рисует жирным каждую кнопку и вкладку,
// и на экране, где жирное всё, заголовок ничем не выделен.
var medium = fyne.NewStaticResource("NotoSans-Medium.ttf", mediumFont)

// Heading — начертание заголовка: настоящее жирное. Обычный Bold — это кнопки,
// вкладки и имена в строках, он рисуется как Medium. Курсив здесь — только
// признак: жирного курсива в лаунчере нет, и тема отдаёт вместо него жирное.
var Heading = fyne.TextStyle{Bold: true, Italic: true}

// New — тема лаунчера. mode: "dark", "light", иначе как в системе.
func New(mode string) fyne.Theme {
	t := &launcherTheme{Theme: icons.Theme(theme.DefaultTheme())}
	switch mode {
	case "dark":
		t.forced, t.variant = true, theme.VariantDark
	case "light":
		t.forced, t.variant = true, theme.VariantLight
	}
	return t
}

type launcherTheme struct {
	fyne.Theme
	forced  bool
	variant fyne.ThemeVariant
}

func (t *launcherTheme) Color(name fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	if t.forced {
		v = t.variant
	}
	palette := dark
	if v == theme.VariantLight {
		palette = light
	}
	if c, ok := palette[name]; ok {
		return c
	}
	return t.Theme.Color(name, v)
}

func (t *launcherTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	if name == theme.IconNameArrowDropDown && t.isLight() {
		return icons.SelectArrowLight
	}
	return t.Theme.Icon(name)
}

func (t *launcherTheme) isLight() bool {
	if t.forced {
		return t.variant == theme.VariantLight
	}
	app := fyne.CurrentApp()
	return app != nil && app.Settings().ThemeVariant() == theme.VariantLight
}

func (t *launcherTheme) Font(style fyne.TextStyle) fyne.Resource {
	if style.Bold && !style.Monospace {
		if style.Italic {
			return t.Theme.Font(fyne.TextStyle{Bold: true})
		}
		return medium
	}
	if !style.Italic && !style.Monospace && !style.Symbol {
		return regular
	}
	return t.Theme.Font(style)
}

func (t *launcherTheme) Size(name fyne.ThemeSizeName) float32 {
	if s, ok := sizes[name]; ok {
		return s
	}
	return t.Theme.Size(name)
}

// sizes — что отличается от Fyne. Скругления, которых нет в Fyne 2.7
// (сборка для Windows 7), записаны строками.
var sizes = map[fyne.ThemeSizeName]float32{
	theme.SizeNameCaptionText:     12,
	theme.SizeNameInputRadius:     8,
	theme.SizeNameSelectionRadius: 6,

	"buttonRadius": 8,
	"cardRadius":   10,
	"dialogRadius": 12,
	"popupRadius":  8,
	"menuRadius":   8,
}

func rgb(v uint32) color.Color {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}

var dark = map[fyne.ThemeColorName]color.Color{
	theme.ColorNameBackground:          rgb(0x161618),
	ColorCard:                          rgb(0x1e1e22),
	theme.ColorNameForeground:          rgb(0xececf0),
	ColorMuted:                         rgb(0xa3a5b0),
	theme.ColorNameDisabled:            rgb(0x5a5c66),
	theme.ColorNameButton:              rgb(0x2a2a30),
	theme.ColorNameDisabledButton:      rgb(0x232328),
	theme.ColorNameInputBackground:     rgb(0x28282d),
	theme.ColorNameInputBorder:         rgb(0x45464f),
	theme.ColorNameSeparator:           rgb(0x2a2a30),
	theme.ColorNameHeaderBackground:    rgb(0x1e1e22),
	theme.ColorNameMenuBackground:      rgb(0x28282d),
	theme.ColorNameOverlayBackground:   rgb(0x1e1e22),
	theme.ColorNameScrollBarBackground: rgb(0x1e1e22),
	theme.ColorNameSuccess:             rgb(0x45d16f),
	theme.ColorNameWarning:             rgb(0xf5a524),
	ColorSlow:                          rgb(0xf0803c),
	icons.ColorDotWarning:              rgb(0xf5a524),
}

var light = map[fyne.ThemeColorName]color.Color{
	theme.ColorNameBackground:          rgb(0xf5f5f7),
	ColorCard:                          rgb(0xffffff),
	theme.ColorNameForeground:          rgb(0x1d1d22),
	ColorMuted:                         rgb(0x5f616c),
	theme.ColorNameDisabled:            rgb(0xa9abb5),
	theme.ColorNameButton:              rgb(0xe2e2e8),
	theme.ColorNameDisabledButton:      rgb(0xededf1),
	theme.ColorNameInputBackground:     rgb(0xededf1),
	theme.ColorNameInputBorder:         rgb(0xc4c5ce),
	theme.ColorNameSeparator:           rgb(0xe1e1e7),
	theme.ColorNameHeaderBackground:    rgb(0xececf0),
	theme.ColorNameMenuBackground:      rgb(0xffffff),
	theme.ColorNameOverlayBackground:   rgb(0xffffff),
	theme.ColorNameScrollBarBackground: rgb(0xe6e6eb),
	theme.ColorNameSuccess:             rgb(0x1a7f37),
	theme.ColorNameWarning:             rgb(0x965f00),
	ColorSlow:                          rgb(0xb04a00),
	icons.ColorDotWarning:              rgb(0xdc6c00),
}
