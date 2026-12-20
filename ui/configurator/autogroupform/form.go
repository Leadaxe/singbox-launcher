// Package autogroupform — форма настроек автогруппы (SPEC 104/108).
//
// Одни и те же настройки нужны в двух местах: на вкладке «Автовыбор»
// Направления и на вкладке «Группа» свёрнутой подписки. Это одна и та же
// сущность (configtypes.DirectionAuto) на двух уровнях, и вторая
// реализация формы разъехалась бы с первой на первой же правке — поэтому
// виджеты, разметка и чтение/запись живут здесь.
//
// Пакет намеренно не знает ни о презентере, ни о модели визарда: значения
// переменных шаблона приезжают параметром (VarChoices).
package autogroupform

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/internal/locale"
)

// StickyHashKeys — компоненты sticky_hash в порядке отображения.
var StickyHashKeys = []string{"process", "domain", "source_ip", "dest_ip", "dest_port"}

// LabelWidth — ширина колонки подписей.
//
// Ряд «подпись — поле» строится на Border, а не на GridWithColumns(2):
// сетка делит ширину поровну, и узкие подписи («URL», «Interval») отжимают
// поля на половину окна.
const LabelWidth = 150

// VarChoices — варианты значения одного поля: подписи в порядке показа и
// отображение подпись → сырое значение (число либо "@urltest_tolerance").
type VarChoices struct {
	Labels       []string
	LabelToValue map[string]string
}

// defaultLabel — вариант для незаданного поля: первый в списке, то есть
// placeholder «@urltest_*» («наследовать из Settings»). Пусто только если
// список не собрался — тогда и подставлять нечего.
func (c VarChoices) defaultLabel() string {
	if len(c.Labels) == 0 {
		return ""
	}
	return c.Labels[0]
}

// Умолчания полей пула (SPEC 088). Числовые, а не ссылки на переменные:
// шаблон переменных для пула не объявляет, а нулевой пул — это не
// «наследовать», а группа, которая ничего не выбирает.
const (
	defaultPoolSize      = 3
	defaultPoolTolerance = 0
)

// Choices — списки значений для трёх полей, берущиеся из переменных
// шаблона (`@urltest_*`): пользователь должен иметь возможность выбрать
// «наследовать из Settings», а не только конкретное число.
type Choices struct {
	Interval  VarChoices
	Tolerance VarChoices
	URL       VarChoices
}

// Form — виджеты настроек автогруппы и их разметка.
type Form struct {
	ModeSelect         *widget.Select
	IntervalSelect     *widget.Select
	ToleranceSelect    *widget.Select
	URLEntry           *widget.SelectEntry
	PoolEntry          *widget.Entry
	PoolToleranceEntry *widget.Entry
	StickyChecks       map[string]*widget.Check

	balancerBlock *fyne.Container
	// modeHint — как работает выбранный режим (SPEC 195): короткая строка
	// под селектом, в колонке полей. Без неё «priority failover» не говорит,
	// что порядок узлов и есть настройка, а «hold» — что пробуется один.
	modeHint *widget.Label
	// toleranceRow — ряд «Tolerance (ms)»: допуск действует только в fastest;
	// в остальных режимах поле прячется (значение хранится), чтобы не обещать
	// то, чего режим не делает. Так же в L×Box.
	toleranceRow fyne.CanvasObject
	choices      Choices

	// keep — поля Auto, которых форма НЕ показывает
	// (interrupt_exist_connections, idle_timeout). Их задаёт шаблон, и
	// потерять их на Load/Collect значит выдать пустую правку за
	// пользовательскую: diff сравнивает форму с шаблонной базой, и
	// отсутствие поля читается как «пользователь его убрал».
	keep configtypes.DirectionAuto
	// stickyLoaded — sticky_hash, с которым форма открыта: элементы без
	// галки (компонент, которого форма не знает, цепочка «a|b») Collect
	// возвращает как есть, а не теряет.
	stickyLoaded []string
}

// Row — ряд «подпись — поле» с подписью фиксированной ширины.
func Row(label fyne.CanvasObject, field fyne.CanvasObject) fyne.CanvasObject {
	box := container.NewGridWrap(fyne.NewSize(LabelWidth, label.MinSize().Height), label)
	return container.NewBorder(nil, nil, box, nil, field)
}

// TextRow — то же самое с обычной текстовой подписью.
func TextRow(text string, field fyne.CanvasObject) fyne.CanvasObject {
	return Row(widget.NewLabel(text), field)
}

// New собирает форму. modeLabel передаётся вызывающим, чтобы к подписи
// режима можно было прицепить свою подсказку.
func New(choices Choices) *Form {
	f := &Form{choices: choices}

	// Подписи и подсказки — решение владельца 30.11.2026, одинаковые с
	// L×Box (SPEC 195).
	f.ModeSelect = widget.NewSelect([]string{
		locale.T("fastest node"),
		locale.T("load balance pool"),
		locale.T("hold until failure"),
		locale.T("priority failover"),
	}, nil)
	f.ModeSelect.SetSelected(locale.T("fastest node"))

	f.IntervalSelect = widget.NewSelect(choices.Interval.Labels, nil)
	f.ToleranceSelect = widget.NewSelect(choices.Tolerance.Labels, nil)
	f.URLEntry = widget.NewSelectEntry(choices.URL.Labels)
	f.URLEntry.SetPlaceHolder("https://cp.cloudflare.com/generate_204") // l10n-exempt: sample URL
	f.PoolEntry = widget.NewEntry()
	f.PoolEntry.SetPlaceHolder("3")
	f.PoolToleranceEntry = widget.NewEntry()
	f.PoolToleranceEntry.SetPlaceHolder("0")

	f.StickyChecks = make(map[string]*widget.Check, len(StickyHashKeys))
	// Два ряда, а не одна строка: пять чекбоксов в ширину окна не
	// помещаются, и последний уезжает за край.
	row1 := container.NewHBox()
	row2 := container.NewHBox()
	for i, k := range StickyHashKeys {
		ch := widget.NewCheck(k, nil)
		f.StickyChecks[k] = ch
		if i < 3 {
			row1.Add(ch)
		} else {
			row2.Add(ch)
		}
	}

	f.modeHint = widget.NewLabel("")
	f.modeHint.Wrapping = fyne.TextWrapWord
	f.modeHint.Importance = widget.LowImportance
	f.modeHint.TextStyle = fyne.TextStyle{Italic: true}

	f.balancerBlock = container.NewVBox(
		TextRow("Pool size", f.PoolEntry),
		TextRow("Pool tolerance (ms)", f.PoolToleranceEntry),
		widget.NewLabel(locale.T("Sticky hash")),
		container.NewVBox(row1, row2),
	)

	return f
}

// Content собирает разметку формы. hint — подсказка над полями (может быть
// nil), modeLabel — подпись поля режима.
func (f *Form) Content(hint fyne.CanvasObject, modeLabel fyne.CanvasObject) fyne.CanvasObject {
	form := container.NewVBox()
	if hint != nil {
		form.Add(hint)
	}
	form.Add(Row(modeLabel, f.ModeSelect))
	// Подсказка — в колонке полей, под селектом: читается как пояснение к
	// выбранному значению, а не как отдельная настройка.
	form.Add(Row(widget.NewLabel(""), f.modeHint))
	form.Add(TextRow("Interval", f.IntervalSelect))
	f.toleranceRow = TextRow("Tolerance (ms)", f.ToleranceSelect)
	form.Add(f.toleranceRow)
	form.Add(TextRow("URL", f.URLEntry))
	form.Add(f.balancerBlock)

	// Та же ширина и отступ под скроллбар, что у соседних вкладок.
	rightGap := canvas.NewRectangle(color.Transparent)
	rightGap.SetMinSize(fyne.NewSize(20, 0))
	widthSpacer := canvas.NewRectangle(color.Transparent)
	widthSpacer.SetMinSize(fyne.NewSize(400, 0))

	f.syncBalancerVisible()
	// Обработчик ПОСЛЕ SetSelected — иначе он сработает на программной
	// установке значения и уведёт форму в рекурсию перестроений.
	f.ModeSelect.OnChanged = func(string) { f.syncBalancerVisible() }

	return container.NewStack(
		widthSpacer,
		container.NewBorder(nil, nil, nil, rightGap, form),
	)
}

func (f *Form) syncBalancerVisible() {
	mode := f.selectedMode()
	f.modeHint.SetText(modeHintText(mode))
	if mode == configtypes.AutoModeBalancer {
		f.balancerBlock.Show()
	} else {
		f.balancerBlock.Hide()
	}
	if f.toleranceRow != nil {
		// Допуск ядро читает только в fastest без удержания (SPEC 195).
		if mode == "" {
			f.toleranceRow.Show()
		} else {
			f.toleranceRow.Hide()
		}
	}
}

// selectedMode — режим по выбранной подписи селекта; пусто = fastest
// (умолчание ядра, в состояние не пишется).
func (f *Form) selectedMode() string {
	switch f.ModeSelect.Selected {
	case locale.T("load balance pool"):
		return configtypes.AutoModeBalancer
	case locale.T("hold until failure"):
		return configtypes.AutoModeHold
	case locale.T("priority failover"):
		return configtypes.AutoModeFailover
	}
	return ""
}

// modeLabel — подпись селекта по режиму; незнакомый или пустой — fastest.
func modeLabel(mode string) string {
	switch configtypes.NormalizeAutoMode(mode) {
	case configtypes.AutoModeBalancer:
		return locale.T("load balance pool")
	case configtypes.AutoModeHold:
		return locale.T("hold until failure")
	case configtypes.AutoModeFailover:
		return locale.T("priority failover")
	}
	return locale.T("fastest node")
}

// modeHintText — как работает режим, одной-двумя фразами (EN, технично).
func modeHintText(mode string) string {
	switch mode {
	case configtypes.AutoModeBalancer:
		return locale.T("Connections spread over a pool of the N best nodes.")
	case configtypes.AutoModeHold:
		return locale.T("Keeps the selected node until its check fails, then takes the fastest.")
	case configtypes.AutoModeFailover:
		return locale.T("First alive node in list order. Returns to a higher node once it recovers. Last = reserve.")
	}
	return locale.T("Lowest URL-test delay. Switches when another node is faster by more than tolerance.")
}

// Load заполняет форму из Auto. nil очищает поля.
func (f *Form) Load(a *configtypes.DirectionAuto) {
	if a != nil {
		f.keep = configtypes.DirectionAuto{
			IdleTimeout:               a.IdleTimeout,
			InterruptExistConnections: a.InterruptExistConnections,
		}
		f.stickyLoaded = append([]string(nil), a.StickyHash...)
	} else {
		f.keep = configtypes.DirectionAuto{}
		f.stickyLoaded = nil
	}
	// Обработчик снимается на время programmatic SetSelected (ловушка
	// SetSelected→OnChanged) и ВОССТАНАВЛИВАЕТСЯ, а не заменяется своим:
	// вызывающий (вкладка «Группа») вешает на селект собственный onChange,
	// и прежний код молча стирал его при каждом открытии окна — правки
	// режима свёртки не помечали окно изменённым и терялись на Save.
	prevHandler := f.ModeSelect.OnChanged
	f.ModeSelect.OnChanged = nil
	if a != nil {
		f.ModeSelect.SetSelected(modeLabel(a.Mode))
	} else {
		f.ModeSelect.SetSelected(modeLabel(""))
	}
	f.ModeSelect.OnChanged = func(s string) {
		f.syncBalancerVisible()
		if prevHandler != nil {
			prevHandler(s)
		}
	}

	// Незаданное поле показывает НЕ пустоту, а первый вариант списка —
	// сам placeholder «@urltest_*», то есть «наследовать значение из
	// Settings». Пустой выбор здесь означал бы, что группа уедет в конфиг
	// вообще без интервала и tolerance, и пользователь об этом не узнал
	// бы: «(Select one)» читается как «ещё не выбрано», а не как «ничего».
	f.IntervalSelect.SetSelected(f.choices.Interval.defaultLabel())
	f.ToleranceSelect.SetSelected(f.choices.Tolerance.defaultLabel())
	f.URLEntry.SetText(f.choices.URL.defaultLabel())
	// У пула дефолты числовые: размер 0 — это не «наследовать», а
	// неработающая группа, поэтому подставляем то же, что стояло
	// подсказкой в пустом поле.
	f.PoolEntry.SetText(strconv.Itoa(defaultPoolSize))
	f.PoolToleranceEntry.SetText(strconv.Itoa(defaultPoolTolerance))
	for _, ch := range f.StickyChecks {
		ch.SetChecked(false)
	}

	if a != nil {
		// Значение вне списка вариантов шаблона (миграция SPEC 108 переносит
		// сырые interval/tolerance старой группы, импорт бэкапа привозит
		// чужие) добавляется отдельным пунктом, а не подменяется молча
		// плейсхолдером «наследовать»: селект, оставшийся на плейсхолдере,
		// при следующем Collect записал бы его вместо значения пользователя.
		if a.Interval != "" {
			lbl := labelForValue(f.choices.Interval.LabelToValue, a.Interval)
			if lbl == "" {
				lbl = a.Interval
				f.choices.Interval.LabelToValue[lbl] = a.Interval
				f.IntervalSelect.Options = append([]string{lbl}, f.IntervalSelect.Options...)
				f.IntervalSelect.Refresh()
			}
			f.IntervalSelect.SetSelected(lbl)
		}
		if v := a.Tolerance.Value(); v != nil {
			raw := fmt.Sprint(v)
			lbl := labelForValue(f.choices.Tolerance.LabelToValue, raw)
			if lbl == "" {
				lbl = raw
				f.choices.Tolerance.LabelToValue[lbl] = raw
				f.ToleranceSelect.Options = append([]string{lbl}, f.ToleranceSelect.Options...)
				f.ToleranceSelect.Refresh()
			}
			f.ToleranceSelect.SetSelected(lbl)
		}
		if a.URL != "" {
			f.URLEntry.SetText(a.URL)
		}
		if a.Pool > 0 {
			f.PoolEntry.SetText(strconv.Itoa(a.Pool))
		}
		if n, ok := a.PoolTolerance.Int(); ok {
			f.PoolToleranceEntry.SetText(strconv.Itoa(n))
		}
		for _, k := range a.StickyHash {
			if ch := f.StickyChecks[k]; ch != nil {
				ch.SetChecked(true)
			}
		}
	}
	f.syncBalancerVisible()
}

// Collect читает форму в DirectionAuto.
func (f *Form) Collect() *configtypes.DirectionAuto {
	auto := &configtypes.DirectionAuto{
		IdleTimeout:               f.keep.IdleTimeout,
		InterruptExistConnections: f.keep.InterruptExistConnections,
	}
	auto.Mode = f.selectedMode()
	if lbl := f.IntervalSelect.Selected; lbl != "" {
		auto.Interval = f.choices.Interval.LabelToValue[lbl]
	}
	if lbl := f.ToleranceSelect.Selected; lbl != "" {
		auto.Tolerance = parseTemplateInt(f.choices.Tolerance.LabelToValue[lbl])
	}
	auto.URL = strings.TrimSpace(f.URLEntry.Text)
	if auto.Mode == configtypes.AutoModeBalancer {
		if n, err := strconv.Atoi(strings.TrimSpace(f.PoolEntry.Text)); err == nil {
			auto.Pool = n
		}
		if n, err := strconv.Atoi(strings.TrimSpace(f.PoolToleranceEntry.Text)); err == nil {
			auto.PoolTolerance = configtypes.NewTemplateInt(n)
		}
		auto.StickyHash = configtypes.MergeStickyHash(f.stickyLoaded, StickyHashKeys, func(k string) bool {
			ch := f.StickyChecks[k]
			return ch != nil && ch.Checked
		})
	}
	return auto
}

// parseTemplateInt — значение может быть числом или ссылкой на переменную
// («@urltest_tolerance»). Ссылку сохраняем как есть: подстановка идёт на
// сборке, и разворачивать её здесь значило бы зашить в состояние текущее
// значение настройки навсегда.
func parseTemplateInt(v string) *configtypes.TemplateInt {
	if v == "" {
		return nil
	}
	if strings.HasPrefix(v, "@") {
		return configtypes.NewTemplateVar(strings.TrimPrefix(v, "@"))
	}
	if n, err := strconv.Atoi(v); err == nil {
		return configtypes.NewTemplateInt(n)
	}
	return nil
}

func labelForValue(m map[string]string, value string) string {
	for lbl, v := range m {
		if v == value {
			return lbl
		}
	}
	return ""
}
