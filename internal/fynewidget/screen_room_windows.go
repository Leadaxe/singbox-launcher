package fynewidget

import (
	"math"
	"unsafe"

	"fyne.io/fyne/v2"
	"golang.org/x/sys/windows"
)

var (
	screenUser32         = windows.NewLazySystemDLL("user32.dll")
	screenGdi32          = windows.NewLazySystemDLL("gdi32.dll")
	procSystemParameters = screenUser32.NewProc("SystemParametersInfoW")
	procSystemMetrics    = screenUser32.NewProc("GetSystemMetrics")
	procGetDC            = screenUser32.NewProc("GetDC")
	procReleaseDC        = screenUser32.NewProc("ReleaseDC")
	procGetDeviceCaps    = screenGdi32.NewProc("GetDeviceCaps")
)

// screenRoom — сколько места на основном экране под содержимое окна: рабочая
// область без панели задач, заголовка и рамки, в единицах Fyne.
func screenRoom() (fyne.Size, bool) {
	const (
		spiGetWorkArea = 0x30
		logPixelsX     = 88
		smScreenHeight = 1
		smCaption      = 4
		smSizeFrame    = 33
		smPaddedBorder = 92
	)
	var area struct{ left, top, right, bottom int32 }
	if ok, _, _ := procSystemParameters.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&area)), 0); ok == 0 {
		return fyne.Size{}, false
	}
	metric := func(index uintptr) float32 {
		v, _, _ := procSystemMetrics.Call(index)
		return float32(int32(v))
	}
	frame := 2 * (metric(smSizeFrame) + metric(smPaddedBorder))

	dpi := uintptr(96)
	if dc, _, _ := procGetDC.Call(0); dc != 0 {
		if v, _, _ := procGetDeviceCaps.Call(dc, logPixelsX); v != 0 {
			dpi = v
		}
		_, _, _ = procReleaseDC.Call(0, dc)
	}
	user := float32(1)
	if app := fyne.CurrentApp(); app != nil && app.Settings().Scale() > 0 {
		user = app.Settings().Scale()
	}
	// Fyne округляет масштаб до десятых.
	scale := float32(math.Round(float64(float32(dpi)/96*user*10)) / 10)

	// Fyne центрирует содержимое по всему экрану, а не по рабочей области:
	// половина высоты не должна доставать ни до панели задач, ни заголовком до
	// верхнего края.
	middle := metric(smScreenHeight) / 2
	above := middle - float32(area.top) - metric(smCaption) - frame/2
	below := float32(area.bottom) - middle
	height := 2 * fyne.Min(above, below)

	return fyne.NewSize(
		(float32(area.right-area.left)-frame)/scale,
		height/scale,
	), true
}
