// File node_form_files.go — файлы в форме узла (SPEC 222): кнопка «From
// file…» у многострочного поля и загрузка профиля OpenVPN в форму нового
// узла.
package dialogs

import (
	"encoding/json"
	"os"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config/linkmap"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// profileFormScheme — схема, чью форму заполняет файл профиля.
const profileFormScheme = "openvpn-client"

// keyFileExtensions — файлы сертификатов и ключей; profileFileExtensions —
// файл профиля.
var (
	keyFileExtensions     = []string{"crt", "pem", "cer", "key", "txt"}
	profileFileExtensions = []string{"ovpn", "conf", "txt"}
)

// windowOf — окно, в котором лежит объект; nil — объект не на экране.
func windowOf(obj fyne.CanvasObject) fyne.Window {
	app := fyne.CurrentApp()
	if app == nil {
		return nil
	}
	c := app.Driver().CanvasForObject(obj)
	if c == nil {
		return nil
	}
	for _, w := range app.Driver().AllWindows() {
		if w.Canvas() == c {
			return w
		}
	}
	return nil
}

// pickTextFile — выбор файла системным диалогом (где его нет — диалогом
// Fyne) и его текст. then зовётся в UI-потоке, только если файл прочитан.
func pickTextFile(win fyne.Window, title string, exts []string, then func(text, path string)) {
	if win == nil {
		return
	}
	fail := func(err error) { dialog.ShowError(err, win) }
	fynewidget.PickNative(win, func() (string, bool, error) {
		return platform.PickOpenFile(title, exts)
	}, func(path string, ok bool, err error) {
		if err == platform.ErrNativeDialogUnavailable {
			pickTextFileFyne(win, exts, then)
			return
		}
		if err != nil {
			fail(err)
			return
		}
		if !ok {
			return // отменено
		}
		f, oerr := os.Open(path)
		if oerr != nil {
			fail(oerr)
			return
		}
		text, rerr := wizardbusiness.ReadSourceFileText(f)
		_ = f.Close()
		if rerr != nil {
			fail(rerr)
			return
		}
		then(text, path)
	})
}

func pickTextFileFyne(win fyne.Window, exts []string, then func(text, path string)) {
	fd := dialog.NewFileOpen(func(rc fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, win)
			return
		}
		if rc == nil {
			return // отменено
		}
		defer func() { _ = rc.Close() }()
		text, rerr := wizardbusiness.ReadSourceFileText(rc)
		if rerr != nil {
			dialog.ShowError(rerr, win)
			return
		}
		then(text, rc.URI().Name())
	}, win)
	dotted := make([]string, 0, len(exts))
	for _, e := range exts {
		dotted = append(dotted, "."+e)
	}
	fd.SetFilter(storage.NewExtensionFileFilter(dotted))
	fd.Show()
}

// withFileButton — многострочное поле с кнопкой «From file…» справа: текст
// файла заменяет содержимое поля.
func withFileButton(ctl fyne.CanvasObject, e *widget.Entry) fyne.CanvasObject {
	var btn *widget.Button
	btn = widget.NewButton(locale.T("From file…"), func() {
		pickTextFile(windowOf(btn), locale.T("Select a certificate or key file"), keyFileExtensions, func(text, _ string) {
			e.SetText(text)
		})
	})
	return container.NewBorder(nil, nil, nil, container.NewVBox(btn), ctl)
}

// profileLoader — строка «Load .ovpn file…» над формой нового узла и то, что
// о загруженном профиле сказать.
type profileLoader struct {
	box    *fyne.Container
	status *widget.Label
	load   func(body map[string]interface{}, tag string)
	// relayout — разложить форму заново: предупреждение показано или сменило
	// высоту.
	relayout func()
}

// newProfileLoader собирает строку загрузки. load получает узел профиля.
func newProfileLoader(load func(body map[string]interface{}, tag string)) *profileLoader {
	l := &profileLoader{status: warnLabel(), load: load}
	var btn *widget.Button
	btn = widget.NewButtonWithIcon(locale.T("Load .ovpn file…"), theme.FolderOpenIcon(), func() {
		win := windowOf(btn)
		pickTextFile(win, locale.T("Select an OpenVPN profile"), profileFileExtensions, func(text, path string) {
			l.apply(win, text, path)
		})
	})
	note := hintLabel(locale.T("Fills the fields below from a profile"))
	l.box = container.NewVBox(container.NewBorder(nil, nil, btn, nil, note), l.status)
	return l
}

func (l *profileLoader) apply(win fyne.Window, text, path string) {
	node, err := subscription.ParseProfile(text, wizardbusiness.TagFromFileName(path), nil)
	if err != nil {
		l.setStatus("")
		showProfileError(win, err)
		return
	}
	body := map[string]interface{}{}
	for k, v := range node.Outbound {
		if k != "tag" {
			body[k] = v
		}
	}
	l.load(jsonShape(body), node.Tag)

	// Узел из формы хранится телом, и предупреждения разбора к нему не
	// перейдут: сказать о них можно только здесь.
	var lines []string
	reg, regErr := registry.Get()
	for _, w := range node.Warnings {
		if w.Code == subscription.WarnOvpnCredentialsMissing {
			lines = append([]string{locale.T("The profile asks for a username and password. Enter them below.")}, lines...)
			continue
		}
		if regErr != nil {
			continue
		}
		if e, ok := reg.Warning(w.Code); !ok || e.Severity == "info" {
			continue // сведения без последствий человеку здесь не нужны
		}
		if title, _, ok := reg.WarningText(w.Code, locale.GetLang(), reg.TextParams(w.Code, w.Path, w.Value, w.Params)); ok && title != "" {
			lines = append(lines, title)
		}
	}
	l.setStatus(strings.Join(lines, "\n"))
}

// setStatus показывает предупреждение и сразу раскладывает форму: спрятанной
// метке места не отведено, и без раскладки текст рисуется поверх кнопки.
func (l *profileLoader) setStatus(text string) {
	setWarn(l.status, text)
	if l.relayout != nil {
		l.relayout()
	}
}

// showProfileError — почему профиль не загружен: словами кода отказа.
func showProfileError(win fyne.Window, err error) {
	if win == nil {
		return
	}
	title := locale.T("The profile was not loaded")
	msg := widget.NewLabel(subscription.RejectText(err, locale.GetLang()))
	if linkmap.RejectCode(err) == linkmap.CodeFormUnrecognized {
		msg.SetText(locale.T("This file is not an OpenVPN profile."))
	}
	msg.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustom(title, locale.T("OK"), msg, win)
	d.Resize(fyne.NewSize(480, 240))
	d.Show()
}

// jsonShape — тело разбора в форме JSON (числа — float64, списки —
// []interface{}): форма читает тела узлов в этом виде.
func jsonShape(body map[string]interface{}) map[string]interface{} {
	raw, err := json.Marshal(body)
	if err != nil {
		return body
	}
	out := map[string]interface{}{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return body
	}
	return out
}
