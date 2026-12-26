package icons

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// Theme — тема base, у которой стандартные значки Fyne заменены набором
// лаунчера. Цвета, размеры и шрифты — как в base; чего в наборе нет, отдаёт
// она же.
func Theme(base fyne.Theme) fyne.Theme { return setTheme{base} }

type setTheme struct{ fyne.Theme }

func (t setTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	if name == theme.IconNameArrowDropDown && t.dark() {
		return selectArrowDark
	}
	if icon, ok := standard[name]; ok {
		return icon
	}
	return t.Theme.Icon(name)
}

// selectArrowDark — та же стрелка списка другим объектом. При смене темы Fyne
// обходит только видимое, а потом widget.Icon с прежним объектом не
// перерисовывает: на скрытой вкладке стрелка осталась бы цвета прежней темы, то
// есть невидимой.
var selectArrowDark = themed("chevron-down")

// dark — текст светлее фона.
func (t setTheme) dark() bool {
	app := fyne.CurrentApp()
	if app == nil {
		return false
	}
	v := app.Settings().ThemeVariant()
	light := func(name fyne.ThemeColorName) uint32 {
		r, g, b, _ := t.Theme.Color(name, v).RGBA()
		return r + g + b
	}
	return light(theme.ColorNameForeground) > light(theme.ColorNameBackground)
}

// standard — чем набор отвечает на имена значков Fyne.
var standard = map[fyne.ThemeIconName]fyne.Resource{
	theme.IconNameCancel:        Close,
	theme.IconNameConfirm:       Check,
	theme.IconNameDelete:        Delete,
	theme.IconNameSearch:        Search,
	theme.IconNameSearchReplace: Search,
	theme.IconNameMenu:          themed("menu"),
	theme.IconNameMenuExpand:    ChevronRight,

	theme.IconNameCheckButton:        themed("box"),
	theme.IconNameCheckButtonChecked: themed("box-checked"),
	theme.IconNameCheckButtonFill:    themed("box-fill"),
	theme.IconNameCheckButtonPartial: themed("box-partial"),
	theme.IconNameRadioButton:        themed("radio"),
	theme.IconNameRadioButtonChecked: themed("radio-checked"),
	theme.IconNameRadioButtonFill:    themed("radio-fill"),

	theme.IconNameContentAdd:    Add,
	theme.IconNameContentClear:  Close,
	theme.IconNameContentRemove: themed("remove"),
	theme.IconNameContentCut:    themed("cut"),
	theme.IconNameContentCopy:   Copy,
	theme.IconNameContentPaste:  Paste,
	theme.IconNameContentRedo:   themed("redo"),
	theme.IconNameContentUndo:   themed("undo"),

	theme.IconNameDocument:       themed("file-text"),
	theme.IconNameDocumentCreate: Edit,
	theme.IconNameDocumentSave:   themed("save"),

	theme.IconNameMoreHorizontal: themed("more-h"),
	theme.IconNameMoreVertical:   themed("more"),

	theme.IconNameInfo:     Info,
	theme.IconNameQuestion: Help,
	theme.IconNameHelp:     Help,
	theme.IconNameWarning:  themed("warning"),
	theme.IconNameError:    themed("error"),

	theme.IconNameMailAttachment: Clip,
	theme.IconNameMailCompose:    themed("compose"),
	theme.IconNameMailSend:       Send,

	theme.IconNameMediaPause:  Pause,
	theme.IconNameMediaPlay:   Start,
	theme.IconNameMediaRecord: themed("record"),
	theme.IconNameMediaReplay: Restart,
	theme.IconNameMediaStop:   Stop,

	theme.IconNameNavigateBack:  themed("arrow-left"),
	theme.IconNameNavigateNext:  themed("arrow-right"),
	theme.IconNameMoveDown:      themed("arrow-down"),
	theme.IconNameMoveUp:        themed("arrow-up"),
	theme.IconNameArrowDropDown: ChevronDown,
	theme.IconNameArrowDropUp:   ChevronUp,

	theme.IconNameFile:            themed("file"),
	theme.IconNameFileApplication: themed("file"),
	theme.IconNameFileAudio:       themed("file"),
	theme.IconNameFileImage:       themed("file"),
	theme.IconNameFileText:        themed("file-text"),
	theme.IconNameFileVideo:       themed("file"),
	theme.IconNameFolder:          Folder,
	theme.IconNameFolderNew:       themed("folder-new"),
	theme.IconNameFolderOpen:      themed("folder-open"),
	theme.IconNameHistory:         Waiting,
	theme.IconNameHome:            themed("home"),
	theme.IconNameSettings:        Settings,

	theme.IconNameViewRefresh: Refresh,
	theme.IconNameViewRestore: themed("zoom-fit"),
	theme.IconNameViewZoomFit: themed("zoom-fit"),
	theme.IconNameViewZoomIn:  themed("zoom-in"),
	theme.IconNameViewZoomOut: themed("zoom-out"),

	theme.IconNameVisibility:    themed("eye"),
	theme.IconNameVisibilityOff: themed("eye-off"),

	theme.IconNameDownload: Download,
	theme.IconNameUpload:   themed("upload"),
	theme.IconNameComputer: Local,
	theme.IconNameDesktop:  Local,
	theme.IconNameStorage:  Storage,

	theme.IconNameAccount:  themed("account"),
	theme.IconNameCalendar: Calendar,
	theme.IconNameLogin:    themed("login"),
	theme.IconNameLogout:   Exit,

	theme.IconNameList: themed("list"),
	theme.IconNameGrid: themed("grid"),

	theme.IconNameWindowClose: Close,
}
