package icons

import (
	"bytes"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// LocalState — значок вкладки Local с точкой локального ядра: зелёная —
// работает, серая — остановлено.
//
// Красится сам: у значка два цвета, а перекраска Fyne даёт всему рисунку один.
// Поэтому и цвет выбранной вкладки он получает через selected.
func LocalState(running, selected bool) fyne.Resource {
	r := twoColors{name: "local", svg: localStateSVG, shape: theme.ColorNameForeground, light: theme.ColorNamePlaceHolder}
	if selected {
		r.shape = theme.ColorNamePrimary
	}
	if running {
		r.light = theme.ColorNameSuccess
	}
	return r
}

// AIChatNew — значок вкладки «Чаты» с точкой: есть ответ, которого не видели.
func AIChatNew(selected bool) fyne.Resource {
	r := twoColors{name: "ai-chat", svg: aiChatNewSVG, shape: theme.ColorNameForeground, light: theme.ColorNameWarning}
	if selected {
		r.shape = theme.ColorNamePrimary
	}
	return r
}

type twoColors struct {
	name         string
	svg          []byte
	shape, light fyne.ThemeColorName
}

var (
	localStateSVG = source("local-state").StaticContent
	aiChatNewSVG  = source("ai-chat-new").StaticContent
)

// Name — вместе с цветами: по имени Fyne хранит готовую картинку, и после
// смены темы прежняя не годится.
func (r twoColors) Name() string {
	return "lx-" + r.name + "-" + hexColor(r.shape) + "-" + hexColor(r.light) + ".svg"
}

func (r twoColors) Content() []byte {
	out := bytes.Replace(r.svg, []byte("SHAPE"), []byte("#"+hexColor(r.shape)), 1)
	return bytes.Replace(out, []byte("LIGHT"), []byte("#"+hexColor(r.light)), 1)
}

func hexColor(name fyne.ThemeColorName) string {
	r, g, b, _ := theme.Color(name).RGBA()
	return fmt.Sprintf("%02x%02x%02x", r>>8, g>>8, b>>8)
}
