package treepick

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/locale"
)

// Окно выбора — модальное, по центру холста, а не попап под кнопкой.
//
// Попап под кнопкой обрезался краем окна: поле Detour стоит внизу вкладки
// Settings, и под ним оставалось место на три строки с микропрокруткой
// (жалоба владельца 11.12.2026). Модальное окно от места кнопки не зависит,
// а поиск сверху — как в окне выбора L×Box (Detour server).
const (
	modalWidth  = 560
	modalHeight = 520
	// modalMargin — отступ окна от краёв холста, когда холст меньше окна.
	modalMargin = 24
)

// Modal — открытое окно выбора.
type Modal struct {
	pop *widget.PopUp
}

// Hide закрывает окно.
func (m *Modal) Hide() {
	if m != nil && m.pop != nil {
		m.pop.Hide()
		m.pop = nil
	}
}

// searchEntry — поле поиска: Esc закрывает окно, Enter берёт единственное
// совпадение (onEnter решает сам).
type searchEntry struct {
	widget.Entry
	onEsc   func()
	onEnter func()
}

func newSearchEntry() *searchEntry {
	e := &searchEntry{}
	e.ExtendBaseWidget(e)
	return e
}

func (e *searchEntry) TypedKey(k *fyne.KeyEvent) {
	switch k.Name {
	case fyne.KeyEscape:
		if e.onEsc != nil {
			e.onEsc()
		}
		return
	case fyne.KeyReturn, fyne.KeyEnter:
		if e.onEnter != nil {
			e.onEnter()
		}
		return
	}
	e.Entry.TypedKey(k)
}

// ShowModal — окно выбора на холсте cnv: заголовок (если задан), поиск,
// список, Cancel. onFilter зовётся на каждую правку поиска со строкой в
// нижнем регистре — вызывающий перестраивает строки и обновляет list сам.
// onEnter — Enter в поиске (обычно: взять единственное совпадение).
func ShowModal(cnv fyne.Canvas, title string, list *widget.List, onFilter func(q string), onEnter func()) *Modal {
	m := &Modal{}
	search := newSearchEntry()
	search.SetPlaceHolder(locale.T("Search"))
	search.onEsc = m.Hide
	search.onEnter = onEnter
	search.OnChanged = func(s string) {
		if onFilter != nil {
			onFilter(strings.ToLower(strings.TrimSpace(s)))
		}
	}

	cancel := widget.NewButton(locale.T("Cancel"), m.Hide)
	footer := container.NewHBox(layout.NewSpacer(), cancel)

	var header fyne.CanvasObject = search
	if title != "" {
		head := widget.NewLabel(title)
		head.TextStyle = fyne.TextStyle{Bold: true}
		header = container.NewVBox(head, search)
	}
	body := container.NewBorder(header, footer, nil, nil, list)

	m.pop = widget.NewModalPopUp(body, cnv)
	w, h := float32(modalWidth), float32(modalHeight)
	cs := cnv.Size()
	if lim := cs.Width - 2*modalMargin; lim > 0 && w > lim {
		w = lim
	}
	if lim := cs.Height - 2*modalMargin; lim > 0 && h > lim {
		h = lim
	}
	m.pop.Resize(fyne.NewSize(w, h))
	m.pop.Show()
	cnv.Focus(search)
	return m
}

// matches — совпадает ли текст с запросом (запрос уже в нижнем регистре).
func matches(q string, texts ...string) bool {
	if q == "" {
		return true
	}
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), q) {
			return true
		}
	}
	return false
}

// Matches — то же для вызывающих из других пакетов.
func Matches(q string, texts ...string) bool { return matches(q, texts...) }
