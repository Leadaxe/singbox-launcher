// File node_form_action.go — кнопка действия под полем формы узла (SPEC 194
// §2). Форма строится от реестра и имён схем не знает: действие
// регистрирует отдельный файл (node_form_certpin.go) по схеме и ключу поля,
// а форма лишь рисует кнопку и строку ошибки под полем.
package dialogs

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// NodeFormFieldAction — действие под полем формы.
type NodeFormFieldAction struct {
	// Label — подпись кнопки; функция, а не ключ: регистрация идёт из init,
	// до загрузки языка, и проверка каталога видит вызов locale.T.
	Label func() string
	// BusyLabel — подпись на время работы.
	BusyLabel func() string
	// Run зовётся из UI-потока по нажатию. Методы host — тоже только из
	// UI-потока (из горутины — через fyne.Do).
	Run func(host *NodeFormActionHost)
}

// NodeFormActionHost — что действию доступно из формы.
type NodeFormActionHost struct {
	form   *NodeForm
	key    string
	btn    *widget.Button
	errl   *widget.Label
	action NodeFormFieldAction
}

// nodeFormFieldActions — схема → ключ поля → действие. Заполняется из init.
var nodeFormFieldActions = map[string]map[string]NodeFormFieldAction{}

// registerNodeFormFieldAction — действие под полем key формы схемы scheme.
func registerNodeFormFieldAction(scheme, key string, a NodeFormFieldAction) {
	if nodeFormFieldActions[scheme] == nil {
		nodeFormFieldActions[scheme] = map[string]NodeFormFieldAction{}
	}
	nodeFormFieldActions[scheme][key] = a
}

// addFieldAction добавляет под полем строки кнопки и ошибки, если у поля
// есть действие; возвращает ячейки (видимость — вместе с полем).
func (o *NodeForm) addFieldAction(grid *fyne.Container, f *wizardbusiness.NodeFormField) []fyne.CanvasObject {
	a, ok := nodeFormFieldActions[o.scheme][f.Key]
	if !ok {
		return nil
	}
	h := &NodeFormActionHost{form: o, key: f.Key, action: a}
	h.btn = widget.NewButtonWithIcon(a.Label(), theme.DownloadIcon(), func() { a.Run(h) })
	h.errl = widget.NewLabel("")
	h.errl.Wrapping = fyne.TextWrapWord
	h.errl.Importance = widget.DangerImportance
	h.errl.Hide()
	l1, l2 := widget.NewLabel(""), widget.NewLabel("")
	l2.Hide()                       // как у строк advisory: левая ячейка пустая и скрытая
	row := container.NewHBox(h.btn) // кнопка по ширине подписи, не во всю колонку
	grid.Add(l1)
	grid.Add(row)
	grid.Add(l2)
	grid.Add(h.errl)
	// Строка ошибки прячется сама по тексту; в ячейки поля идёт только
	// кнопка, иначе refresh показал бы пустую строку.
	return []fyne.CanvasObject{l1, row}
}

// FieldText — текст поля формы по ключу (путь тела).
func (h *NodeFormActionHost) FieldText(key string) string {
	if e, ok := h.form.entries[key]; ok {
		return e.Text
	}
	return ""
}

// SetValue — значение своего поля, как правка пользователя (onChange формы).
func (h *NodeFormActionHost) SetValue(text string) {
	if e, ok := h.form.entries[h.key]; ok {
		e.SetText(text)
	}
}

// SetBusy — кнопка неактивна с подписью BusyLabel.
func (h *NodeFormActionHost) SetBusy(busy bool) {
	if busy {
		h.btn.SetText(h.action.BusyLabel())
		h.btn.Disable()
		return
	}
	h.btn.SetText(h.action.Label())
	h.btn.Enable()
}

// SetError — строка под кнопкой; "" — спрятать.
func (h *NodeFormActionHost) SetError(text string) {
	setWarn(h.errl, text)
}

// Window — окно формы (для диалога); nil — форма не на экране.
func (h *NodeFormActionHost) Window() fyne.Window {
	app := fyne.CurrentApp()
	if app == nil {
		return nil
	}
	c := app.Driver().CanvasForObject(h.btn)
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
