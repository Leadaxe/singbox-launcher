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
	r := localState{shape: theme.ColorNameForeground, light: theme.ColorNamePlaceHolder}
	if selected {
		r.shape = theme.ColorNamePrimary
	}
	if running {
		r.light = theme.ColorNameSuccess
	}
	return r
}

type localState struct{ shape, light fyne.ThemeColorName }

var localStateSVG = source("local-state").StaticContent

// Name — вместе с цветами: по имени Fyne хранит готовую картинку, и после
// смены темы прежняя не годится.
func (r localState) Name() string {
	return "lx-local-" + hexColor(r.shape) + "-" + hexColor(r.light) + ".svg"
}

func (r localState) Content() []byte {
	out := bytes.Replace(localStateSVG, []byte("SHAPE"), []byte("#"+hexColor(r.shape)), 1)
	return bytes.Replace(out, []byte("LIGHT"), []byte("#"+hexColor(r.light)), 1)
}

func hexColor(name fyne.ThemeColorName) string {
	r, g, b, _ := theme.Color(name).RGBA()
	return fmt.Sprintf("%02x%02x%02x", r>>8, g>>8, b>>8)
}
