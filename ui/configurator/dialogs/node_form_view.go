// File node_form_view.go — виджет формы узла по реестру (SPEC 167 §2.3,
// обобщён SPEC 168 §2.2): вариант схемы в «Add server» и блок правки у
// готового узла.
//
// Раскладка и соответствие «поле ↔ путь тела» — из общей модели
// wizardbusiness.NodeFormModel (по reg.FormFields схемы); здесь только Fyne.
// Блок правки (tabs/source_form_edit.go) собирает ту же NodeForm, поэтому
// конструктор и правка не расходятся.
//
// Форма отдаёт ДОКУМЕНТ узла (outbounds[] или endpoints[]) в
// AddServerResult.ConfigJSON, как Tailscale: его разбирает тот же
// AppendManualConfigJSON.
package dialogs

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// nodeFormClassicNoteText — вторая строка подсказки под паролем в
// классическом режиме: канала челленджа у `sing-box run` нет.
const nodeFormClassicNoteText = "This launcher runs the core in classic mode: second-factor prompts are unavailable here"

// NodeForm — виджеты формы узла одной схемы.
type NodeForm struct {
	model *wizardbusiness.NodeFormModel
	// base — тело, поверх которого форма пишет свои пути (у нового узла
	// пустое, у готового — текущее тело узла).
	base map[string]interface{}

	// Контролы по ключу поля модели.
	entries map[string]*widget.Entry
	checks  map[string]*fynewidget.Switch
	selects map[string]*widget.Select
	// selectValues — подпись пункта выпадающего списка → значение.
	selectValues map[string]map[string]string
	// rows — строка поля: прячется по видимости модели и вместе с закрытым
	// разделом.
	rows map[string]*nodeFormRow
	// advisory — строка предупреждения advisory под полем.
	advisory map[string]*widget.Label

	// choices — выбор варианта (Security, Certificate check).
	choices map[string]*widget.Select
	// optionByLabel — группа → подпись варианта → вариант.
	optionByLabel map[string]map[string]wizardbusiness.NodeFormChoiceOption
	// optionRows — строка поля варианта (отпечаток): видна, когда вариант
	// выбран.
	optionRows map[string]*nodeFormRow
	sections   []*nodeFormSection
	// optionAdvisory — предупреждение выбранного варианта (Do not verify).
	optionAdvisory map[string]*widget.Label

	// scheme — схема формы: по ней ищутся действия полей (node_form_action.go).
	scheme string
	// wheel — колесо над полями отдаётся прокрутке, в которой стоит форма
	// (SetScroll).
	wheel *components.WheelThrough

	box      *fyne.Container
	onChange func()
	syncing  bool
}

// NewNodeForm собирает форму схемы. onChange зовётся на каждую правку
// пользователя (не на программную загрузку).
func NewNodeForm(scheme string, opts wizardbusiness.NodeFormOptions, onChange func()) (*NodeForm, error) {
	model, err := wizardbusiness.NewNodeFormModel(scheme, nil, opts)
	if err != nil {
		return nil, err
	}
	o := &NodeForm{
		model:          model,
		base:           map[string]interface{}{},
		entries:        map[string]*widget.Entry{},
		checks:         map[string]*fynewidget.Switch{},
		selects:        map[string]*widget.Select{},
		selectValues:   map[string]map[string]string{},
		rows:           map[string]*nodeFormRow{},
		advisory:       map[string]*widget.Label{},
		choices:        map[string]*widget.Select{},
		optionByLabel:  map[string]map[string]wizardbusiness.NodeFormChoiceOption{},
		optionRows:     map[string]*nodeFormRow{},
		optionAdvisory: map[string]*widget.Label{},
		onChange:       onChange,
		scheme:         scheme,
		wheel:          components.NewWheelThrough(),
	}
	classic := wizardbusiness.NodeFormClassicBackend()

	o.box = container.New(layout.NewCustomPaddedVBoxLayout(theme.InnerPadding()))
	for _, blk := range model.Blocks {
		sec := &nodeFormSection{open: true}
		if blk.Collapsible {
			sec.addHeader(locale.T(blk.Title), blk.Expanded)
		}
		for _, c := range blk.Choices {
			o.addChoice(sec, c)
		}
		for _, f := range blk.Fields {
			o.addField(sec, f, classic && f.ClassicNote)
		}
		sec.build()
		o.sections = append(o.sections, sec)
		o.box.Add(sec.block)
	}

	o.Load(nil)
	return o, nil
}

// Object — корневой объект формы.
func (o *NodeForm) Object() *fyne.Container { return o.box }

// SetScroll — прокрутка окна, в которой стоит форма: ей достаётся колесо над
// полями.
func (o *NodeForm) SetScroll(s *container.Scroll) { o.wheel.SetScroll(s) }

// wheelRow — строка поля под слоем колеса; многострочное поле забирает
// колесо, только когда текст в него не помещается.
func (o *NodeForm) wheelRow(ctl fyne.CanvasObject, e *widget.Entry) fyne.CanvasObject {
	if !e.MultiLine {
		return o.wheel.Wrap(ctl)
	}
	row, _ := o.wheel.WrapMultiline(ctl, e)
	return row
}

// Model — модель формы.
func (o *NodeForm) Model() *wizardbusiness.NodeFormModel { return o.model }

func (o *NodeForm) changed() {
	if o.syncing {
		return
	}
	o.refresh()
	if o.onChange != nil {
		o.onChange()
	}
}

// hintLabel — пояснение под строкой.
func hintLabel(text string) *fynewidget.Label {
	l := fynewidget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	l.Importance = widget.LowImportance
	return l
}

// warnLabel — предупреждение advisory под строкой; скрыто, пока пусто.
func warnLabel() *widget.Label {
	l := widget.NewLabel("")
	l.Wrapping = fyne.TextWrapWord
	l.Importance = widget.WarningImportance
	l.Hide()
	return l
}

// emptyOptionLabel — подпись пустого пункта выпадающего списка.
func emptyOptionLabel(f *wizardbusiness.NodeFormField) string {
	if f.EmptyLabel != "" {
		return locale.T(f.EmptyLabel)
	}
	if f.Default != "" {
		return locale.Tf("Default (%s)", f.ValueLabel(f.Default))
	}
	return locale.T("Default")
}

// newSelect — выпадающий список enum/дискриминатора: пустой пункт (если
// поле не обязательно) и значения реестра с подписями стороны.
func (o *NodeForm) newSelect(f *wizardbusiness.NodeFormField) *widget.Select {
	labels := make([]string, 0, len(f.Values)+1)
	byLabel := map[string]string{}
	if f.Optional {
		l := emptyOptionLabel(f)
		labels = append(labels, l)
		byLabel[l] = ""
	}
	for _, v := range f.Values {
		l := f.ValueLabel(v)
		labels = append(labels, l)
		byLabel[l] = v
	}
	sel := widget.NewSelect(labels, func(string) { o.changed() })
	o.selects[f.Key] = sel
	o.selectValues[f.Key] = byLabel
	return sel
}

// newEntry — поле ввода: секрет — с «глазом» (маскируется только показ, в
// теле узла он лежит открыто: «секреты в state — by design»).
func (o *NodeForm) newEntry(f *wizardbusiness.NodeFormField) *widget.Entry {
	var e *widget.Entry
	switch {
	case f.Kind == wizardbusiness.NodeFormKindLines || f.Kind == wizardbusiness.NodeFormKindRows:
		e = widget.NewMultiLineEntry()
		e.Wrapping = fyne.TextWrapOff
		e.TextStyle = fyne.TextStyle{Monospace: true}
		e.SetMinRowsVisible(3)
	case f.Secret:
		e = widget.NewPasswordEntry()
	default:
		e = widget.NewEntry()
	}
	if f.Placeholder != "" {
		// Образец значения или дефолт реестра — не текст интерфейса.
		e.SetPlaceHolder(f.Placeholder)
	}
	e.OnChanged = func(string) { o.changed() }
	o.entries[f.Key] = e
	return e
}

// addField добавляет строку поля в раздел.
func (o *NodeForm) addField(sec *nodeFormSection, f *wizardbusiness.NodeFormField, classicNote bool) {
	var notes []string
	if f.Hint != "" {
		notes = append(notes, locale.T(f.Hint))
	}
	if classicNote {
		notes = append(notes, locale.T(nodeFormClassicNoteText))
	}
	row := fynewidget.NewSettingsRow(locale.T(f.Label), strings.Join(notes, "\n"), nil)
	o.rows[f.Key] = sec.add(row)
	switch {
	case f.Kind == wizardbusiness.NodeFormKindBool:
		sw := fynewidget.NewSwitch(func(bool) { o.changed() })
		o.checks[f.Key] = sw
		row.SetControl(sw)
	case f.Kind == wizardbusiness.NodeFormKindEnum:
		row.SetControl(fynewidget.FixedWidth(nodeFormFieldWidth, o.newSelect(f)))
	default:
		o.addEntry(sec, row, f)
	}
	o.addAdvisory(sec, o.advisory, f.Key)
}

// addEntry — поле ввода строки. Многострочное и поле с кнопкой стоят под
// именем во всю ширину.
func (o *NodeForm) addEntry(sec *nodeFormSection, row *fynewidget.SettingsRow, f *wizardbusiness.NodeFormField) {
	e := o.newEntry(f)
	ctl, act := o.withFieldAction(f, e)
	if f.Kind == wizardbusiness.NodeFormKindLines {
		ctl = withFileButton(ctl, e)
	}
	if e.MultiLine || act != nil {
		row.SetWide(o.wheelRow(ctl, e))
	} else {
		row.SetControl(fynewidget.FixedWidth(nodeFormFieldWidth, o.wheelRow(ctl, e)))
	}
	if act != nil {
		act.section = sec
		sec.add(fynewidget.SettingsContent(act.errl)).shown = true
	}
}

// addAdvisory — строка предупреждения под полем; прячется сама по тексту.
func (o *NodeForm) addAdvisory(sec *nodeFormSection, to map[string]*widget.Label, key string) {
	adv := warnLabel()
	to[key] = adv
	sec.add(fynewidget.SettingsContent(adv)).shown = true
}

// addChoice добавляет группу выбора: список вариантов и поля вариантов под ним.
func (o *NodeForm) addChoice(sec *nodeFormSection, c *wizardbusiness.NodeFormChoice) {
	labels := make([]string, 0, len(c.Options))
	byLabel := map[string]wizardbusiness.NodeFormChoiceOption{}
	for _, opt := range c.Options {
		l := locale.T(opt.Label)
		labels = append(labels, l)
		byLabel[l] = opt
	}
	o.optionByLabel[c.ID] = byLabel
	pick := widget.NewSelect(labels, func(string) { o.changed() })
	o.choices[c.ID] = pick
	sec.add(fynewidget.NewSettingsRow(locale.T(c.Label), "", fynewidget.FixedWidth(nodeFormFieldWidth, pick))).shown = true

	for _, opt := range c.Options {
		f := o.model.ChoiceField(c.ID, opt.ID)
		if f == nil {
			continue
		}
		hint := ""
		if f.Hint != "" {
			hint = locale.T(f.Hint)
		}
		row := fynewidget.NewSettingsRow(locale.T(opt.Label), hint, nil)
		o.optionRows[c.ID+"/"+opt.ID] = sec.add(row)
		o.addEntry(sec, row, f)
		o.addAdvisory(sec, o.advisory, f.Key)
	}
	o.addAdvisory(sec, o.optionAdvisory, c.ID)
}

// Load заполняет форму телом узла; nil — новый узел.
func (o *NodeForm) Load(body map[string]interface{}) {
	if body == nil {
		body = map[string]interface{}{}
	}
	o.base = body
	vals := o.model.FormFromBody(body)

	o.syncing = true
	for key, e := range o.entries {
		e.SetText(vals.Fields[key])
	}
	for key, ch := range o.checks {
		ch.SetChecked(vals.Fields[key] == "true")
	}
	for key, sel := range o.selects {
		f := o.model.Field(key)
		v := vals.Fields[key]
		if v == "" && f != nil && !f.Optional {
			if len(body) == 0 && len(sel.Options) > 0 {
				// Новый узел, обязательный список: первое значение (макет
				// OpenConnect — FortiGate).
				sel.SetSelected(sel.Options[0])
				continue
			}
			// Готовый узел без ключа: ядро берёт дефолт поля (anyconnect) —
			// его форма и показывает.
			v = f.Default
		}
		label := o.selectLabelOf(key, v)
		if label != "" && !containsString(sel.Options, label) {
			// Значение вне enum (пришло из JSON) — пунктом списка, иначе
			// Select его не покажет, а форма сняла бы ключ с тела.
			sel.Options = append(sel.Options, label)
			o.selectValues[key][label] = v
		}
		sel.SetSelected(label)
	}
	for id, pick := range o.choices {
		pick.SetSelected(o.optionLabel(id, vals.Choices[id]))
	}
	o.syncing = false
	o.refresh()
}

func (o *NodeForm) selectLabelOf(key, value string) string {
	for l, v := range o.selectValues[key] {
		if v == value {
			return l
		}
	}
	if value == "" {
		return ""
	}
	// Значение вне enum (пришло из JSON) показывается как есть.
	if f := o.model.Field(key); f != nil {
		return f.ValueLabel(value)
	}
	return value
}

func (o *NodeForm) optionLabel(choiceID, optionID string) string {
	for l, opt := range o.optionByLabel[choiceID] {
		if opt.ID == optionID {
			return l
		}
	}
	return ""
}

// SetBase меняет тело-основу, не трогая набранное: правки ложатся поверх
// текущего тела узла (поля других редакторов, сквозные ключи).
func (o *NodeForm) SetBase(body map[string]interface{}) {
	if body == nil {
		body = map[string]interface{}{}
	}
	o.base = body
}

// Values — что набрано в форме.
func (o *NodeForm) Values() wizardbusiness.NodeFormValues {
	v := wizardbusiness.NodeFormValues{Fields: map[string]string{}, Choices: map[string]string{}}
	for key, e := range o.entries {
		v.Fields[key] = e.Text
	}
	for key, ch := range o.checks {
		if ch.Checked {
			v.Fields[key] = "true"
		}
	}
	for key, sel := range o.selects {
		if val, ok := o.selectValues[key][sel.Selected]; ok {
			v.Fields[key] = val
			continue
		}
		v.Fields[key] = sel.Selected
	}
	for id, pick := range o.choices {
		if opt, ok := o.optionByLabel[id][pick.Selected]; ok {
			v.Choices[id] = opt.ID
		}
	}
	return v
}

// Body — тело узла: base с путями формы по набранному. Ошибка — набранное
// не разбирается (MTU не число).
func (o *NodeForm) Body() (map[string]interface{}, error) {
	return o.model.BodyFromForm(o.base, o.Values())
}

// Verdict — проверка тела перед сохранением (обязательные поля, диапазоны,
// санитайзер реестра).
func (o *NodeForm) Verdict(body map[string]interface{}) error {
	return o.model.Verdict(body)
}

// refresh пересчитывает видимость строк и предупреждения advisory: при
// смене списка, радиокнопки и галок.
func (o *NodeForm) refresh() {
	body, _ := o.Body()
	visible := o.model.Visible(body)
	for key, row := range o.rows {
		row.shown = visible[key]
	}
	vals := o.Values()
	for key, adv := range o.advisory {
		text := ""
		if f := o.model.Field(key); f != nil && (f.ChoiceID == "" && visible[key] || f.ChoiceID != "" && vals.Choices[f.ChoiceID] == f.OptionID) {
			text = o.model.AdvisoryText(key, vals.Fields[key])
		}
		setWarn(adv, text)
	}
	for id, byLabel := range o.optionByLabel {
		sel := vals.Choices[id]
		for _, opt := range byLabel {
			key := id + "/" + opt.ID
			if row := o.optionRows[key]; row != nil {
				row.shown = opt.ID == sel
			}
			if opt.ID == sel {
				setWarn(o.optionAdvisory[id], o.model.OptionAdvisoryText(opt))
			}
		}
		if sel == "" {
			setWarn(o.optionAdvisory[id], "")
		}
	}
	for _, sec := range o.sections {
		sec.sync()
	}
	o.box.Refresh()
}

func setWarn(l *widget.Label, text string) {
	if l == nil {
		return
	}
	l.SetText(text)
	if text == "" {
		l.Hide()
		return
	}
	l.Show()
}

// nodeFormDocument собирает документ узла формы.
func nodeFormDocument(tag string, o *NodeForm) ([]byte, string, error) {
	body, err := o.Body()
	if err != nil {
		return nil, "", err
	}
	return o.model.Document(tag, body)
}

// previewNodeFormDocument — превью документа узла через тот же разбор, что
// применит запись (WYSIWYG вкладки JSON).
func (f *addServerForm) previewNodeFormDocument() (string, string) {
	form := f.currentNodeForm()
	if form == nil {
		return "", ""
	}
	raw, _, err := nodeFormDocument(f.tag.Text, form)
	if err != nil {
		return "", locale.ErrText(err)
	}
	body, _, perr := config.ParseNodeDocument(raw)
	if perr != nil {
		return "", locale.ErrText(perr)
	}
	text, rerr := config.RenderNodeDocument(body, config.NodeBodyGoesToEndpoints(body))
	if rerr != nil {
		return "", locale.ErrText(rerr)
	}
	return text, locale.Tf("Unpacked nodes: %d", 1)
}

// nodeFormResult — результат кнопки Add для варианта формы схемы.
func (f *addServerForm) nodeFormResult() (AddServerResult, error) {
	form := f.currentNodeForm()
	if form == nil {
		return AddServerResult{}, fmt.Errorf("%s", locale.T("The form for this server type is unavailable"))
	}
	doc, tag, err := nodeFormDocument(f.tag.Text, form)
	if err != nil {
		return AddServerResult{}, err
	}
	return AddServerResult{ConfigJSON: doc, Label: tag}, nil
}

func containsString(list []string, s string) bool {
	for _, it := range list {
		if it == s {
			return true
		}
	}
	return false
}
