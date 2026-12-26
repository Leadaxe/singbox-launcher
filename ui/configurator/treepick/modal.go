package treepick

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	fynetooltip "github.com/dweymouth/fyne-tooltip"

	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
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
	// OnHide — после закрытия окна любым путём (крестик, Esc, выбор).
	OnHide func()
}

// Hide закрывает окно.
func (m *Modal) Hide() {
	if m != nil && m.pop != nil {
		m.pop.Hide()
		fynetooltip.DestroyPopUpToolTipLayer(m.pop)
		m.pop = nil
		if m.OnHide != nil {
			m.OnHide()
		}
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

// ShowModal — окно выбора на холсте cnv: шапка (заголовок и крестик),
// поиск, список. onFilter зовётся на каждую правку поиска со строкой в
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
	body := container.NewBorder(search, nil, nil, nil, list)
	m.show(cnv, title, body, fyne.NewSize(modalWidth, modalHeight))
	cnv.Focus(search)
	return m
}

// ShowPanel — то же модальное окно с шапкой, но с произвольным
// содержимым (окошко имени папки). Высота — по содержимому, если h = 0.
func ShowPanel(cnv fyne.Canvas, title string, content fyne.CanvasObject, w, h float32) *Modal {
	m := &Modal{}
	m.show(cnv, title, content, fyne.NewSize(w, h))
	return m
}

// Header — шапка окна: заголовок слева, крестик справа (решение владельца
// 12.12.2026: у всплывающих окон закрытие — крестиком в шапке, а не
// кнопкой Cancel внизу).
func Header(title string, onClose func()) fyne.CanvasObject {
	head := widget.NewLabel(title)
	head.TextStyle = uitheme.Heading
	head.Truncation = fyne.TextTruncateEllipsis
	closeBtn := fynewidget.NewIconButton(theme.CancelIcon(), locale.T("Close"), onClose)
	closeBtn.Importance = widget.LowImportance
	return container.NewBorder(nil, nil, nil, closeBtn, head)
}

func (m *Modal) show(cnv fyne.Canvas, title string, content fyne.CanvasObject, size fyne.Size) {
	body := container.NewBorder(Header(title, m.Hide), nil, nil, nil, content)
	m.pop = widget.NewModalPopUp(body, cnv)
	w, h := size.Width, size.Height
	if h <= 0 {
		h = body.MinSize().Height
	}
	cs := cnv.Size()
	if lim := cs.Width - 2*modalMargin; lim > 0 && w > lim {
		w = lim
	}
	if lim := cs.Height - 2*modalMargin; lim > 0 && h > lim {
		h = lim
	}
	m.pop.Resize(fyne.NewSize(w, h))
	fynewidget.AddPopUpToolTipLayer(m.pop)
	m.pop.Show()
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
