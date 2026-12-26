// Package icons — единый набор значков лаунчера: одна линия толщиной 1.75 на
// сетке 24×24, круглые концы, без заливки. Один смысл — один значок.
//
// Рисунки лежат в svg/ и создаются скриптом tools/icons/make.py. Линии там уже
// переведены в залитые контуры: Fyne (и 2.8, и 2.7 для Windows 7) при
// перекраске под тему меняет только fill, а stroke оставляет как есть.
//
// Цвет у значка один — цвет темы. Свой цвет только у состояния: OK, Warning,
// Error, Dot*.
//
// Стандартные значки Fyne (theme.XxxIcon(), стрелки списков, галочки) заменяет
// на этот же набор тема, см. theme.go.
package icons

import (
	"embed"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// ColorDotWarning — цвет жёлтой точки. Точка — не текст, ей хватает контраста
// 3:1: в светлой теме она оранжевая, а не коричневая, как предупреждения словами.
const ColorDotWarning fyne.ThemeColorName = "launcherDotWarning"

//go:embed svg/*.svg
var files embed.FS

func source(name string) *fyne.StaticResource {
	data, err := files.ReadFile("svg/" + name + ".svg")
	if err != nil {
		panic("icons: " + err.Error()) // имя пишется только в этом пакете
	}
	return &fyne.StaticResource{StaticName: "lx-" + name + ".svg", StaticContent: data}
}

func themed(name string) fyne.Resource { return theme.NewThemedResource(source(name)) }

// themedDim — значок приглушённым цветом подписи.
func themedDim(name string) fyne.Resource {
	return theme.NewColoredResource(source(name), theme.ColorNamePlaceHolder)
}

// Вкладки.
var (
	Local       = themed("local")
	Remote      = themed("remote")
	Diagnostics = themed("diagnostics")
	Settings    = themed("settings")
	AIChat      = themed("ai-chat")
	Help        = themed("help")
)

// Действия.
var (
	Start         = themed("start")
	Stop          = themed("stop")
	Pause         = themed("pause")
	Restart       = themed("restart")
	Power         = themed("power")
	Exit          = themed("exit")
	Traffic       = themed("traffic")
	Configurator  = themed("configurator")
	Download      = themed("download")
	Upload        = themed("upload")
	Refresh       = themed("refresh")
	Saved         = themed("saved")
	Switch        = themed("switch")
	Order         = themed("order")
	SortName      = themed("sort-name")
	SortNameDesc  = themed("sort-name-desc")
	SortDelay     = themed("sort-ping")
	SortDelayDesc = themed("sort-ping-desc")
	Copy          = themed("copy")
	Paste         = themed("paste")
	Search        = themed("search")
	Test          = themed("ping")
	Add           = themed("add")
	Edit          = themed("edit")
	Delete        = themed("delete")
	Close         = themed("close")
	Check         = themed("check")
	Finish        = themed("ok")
	Rewritten     = themed("rewritten")
	Compress      = themed("compress")
	External      = themed("external")
	Terminal      = themed("terminal")
	Window        = themed("window")
	Library       = themed("library")
	Random        = themed("random")
	Send          = themed("send")
	Quote         = themed("quote")
	Flag          = themed("flag")
	Good          = themed("good")
	Bad           = themed("bad")
	ChevronUp     = themed("chevron-up")
	ChevronDown   = themed("chevron-down")
	ChevronRight  = themed("chevron-right")
)

// Предметы.
var (
	Link     = themed("link")
	Auto     = themed("auto")
	Nodes    = themed("nodes")
	Clip     = themed("clip")
	Lock     = themed("lock")
	LockOpen = themed("lock-open")
	Key      = themed("key")
	Chat     = themed("chat")
	Pin      = themed("mode-hold")
	Cloud    = themed("cloud")
	Globe    = themed("globe")
	Storage  = themed("storage")
	Calendar = themed("calendar")
	Announce = themed("announce")
	Folder   = themed("folder")
	Info     = themed("info")
	Waiting  = themed("waiting")
	Skipped  = themedDim("remove")
	Reused   = themedDim("restart")
)

// Состояния: зелёный — в порядке, жёлтый — внимание, красный — ошибка.
var (
	OK         = theme.NewSuccessThemedResource(source("ok"))
	Warning    = theme.NewWarningThemedResource(source("warning"))
	Error      = theme.NewErrorThemedResource(source("error"))
	Included   = theme.NewSuccessThemedResource(source("check"))
	Excluded   = theme.NewErrorThemedResource(source("close"))
	DotOK      = theme.NewSuccessThemedResource(source("dot"))
	DotWarning = Colored(source("dot"), ColorDotWarning)
	DotError   = theme.NewErrorThemedResource(source("dot"))
	Recording  = theme.NewErrorThemedResource(source("record"))
	DotOff     = themedDim("circle-small")
	DotIdle    = themedDim("dot")
)

// Colored — значок набора цветом темы name.
func Colored(icon fyne.Resource, name fyne.ThemeColorName) fyne.Resource {
	return theme.NewColoredResource(icon, name)
}
