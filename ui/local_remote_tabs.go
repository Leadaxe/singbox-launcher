package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"

	"singbox-launcher/core"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
)

// Вкладки Local и Remote (SPEC 098 §2.1).
//
// Обе устроены одинаково: СЛЕВА список прокси, СПРАВА управление. Разница
// только в том, чем управляем — своим ядром или списком чужих машин.
// Одинаковая геометрия не эстетика: список прокси на обеих вкладках это
// буквально один виджет с одним поведением, и переход между вкладками не
// требует переучиваться.
//
// До SPEC 098 это были вкладки Core и Servers, а управление удалёнными
// машинами жило в трёх местах сразу (шапка Servers, окно подключения, визард).
// Чтобы настроить одну машину, надо было обойти три экрана, и ни на одном не
// было видно её целиком.

// Ширины колонок подобраны по факту, а не по доле.
//
// leftColumnWidth — ширина списка прокси: имя узла вроде
// «AL:🇳🇱-Нидерланды-2» с подписью протокола, плюс колонка задержки и кнопка
// подключения. Уже этого имена начинают резаться многоточием.
//
// rightColumnWidth — панель управления: там короткие строки (версия ядра,
// имя и адрес машины), поэтому она заметно уже левой.
//
// Доля вместо абсолютных величин тут не работает: HSplit считает offset от
// MinSize дочерних элементов, а список прокси просит много ширины и
// продавливает разделитель вправо — правая колонка схлопывалась в ноль.
// Поэтому правой задаётся собственный минимум (minSizeBox), а offset
// вычисляется из фактических ширин.
const (
	leftColumnWidth  = 395
	rightColumnWidth = 165
)

// splitColumnRatio — доля окна под левую колонку при стартовом размере.
// Явный float: целочисленное деление констант дало бы 2, а не 0.7.
const splitColumnRatio = float64(leftColumnWidth) / float64(leftColumnWidth+rightColumnWidth)

// startWithMinimalLeft ставит разделитель так, чтобы при старте левая колонка
// была ровно leftColumnWidth, а всё лишнее место доставалось правой.
//
// Фиксированная доля этого не даёт: на окне шире минимума 0.705 отдают левой
// лишние пиксели, хотя список прокси в них не нуждается — растягивать надо
// панель управления. Реальную ширину сплита узнаём только после раскладки,
// поэтому доля пересчитывается в minSplitLayout при каждом Resize.
type minSplitLayout struct {
	split *container.Split
	// applied — стартовая доля уже выставлена по реальной ширине. Дальше не
	// вмешиваемся: иначе каждый ресайз окна отменял бы разделитель, который
	// пользователь передвинул руками.
	applied bool
}

func (l *minSplitLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objects {
		o.Resize(size)
		o.Move(fyne.NewPos(0, 0))
	}
	if l.applied || size.Width <= 0 {
		return
	}
	l.applied = true
	offset := float64(leftColumnWidth) / float64(size.Width)
	if offset > splitColumnRatio {
		// Окно уже стартового: доля больше базовой означала бы, что правая
		// колонка ужимается сильнее своего минимума.
		offset = splitColumnRatio
	}
	if l.split.Offset != offset {
		l.split.SetOffset(offset)
	}
}

func (l *minSplitLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var out fyne.Size
	for _, o := range objects {
		m := o.MinSize()
		if m.Width > out.Width {
			out.Width = m.Width
		}
		if m.Height > out.Height {
			out.Height = m.Height
		}
	}
	return out
}

// withMinimalLeftColumn оборачивает сплит так, чтобы стартовый offset считался
// от фактической ширины, а не от предполагаемой.
func withMinimalLeftColumn(split *container.Split) fyne.CanvasObject {
	split.SetOffset(splitColumnRatio)
	return container.New(&minSplitLayout{split: split}, split)
}

// CreateLocalTab — вкладка Local: слева прокси локального ядра, справа
// управление этим ядром (бывшая вкладка Core целиком).
//
// Возвращает и панель списка: у Local и Remote независимые состояния, и
// переключение вкладки обязано отдать разделяемые слоты UIService той панели,
// которую пользователь видит (ProxyListPanel.Activate).
//
// board — блок сообщений правой колонки; туда же уходит ошибка связи с ядром,
// которая на Remote стоит под списком.
func CreateLocalTab(ac *core.AppController, board *noticeBoard) (fyne.CanvasObject, *ProxyListPanel, *CoreDashboardTab) {
	panel := CreateProxyListPanel(ac, services.ScopeLocal)
	hidden := ""
	panel.errorLine.sink = func(topic, text string) {
		if text == "" || text == hidden { // скрыто до следующей ошибки
			board.Set(noticeCoreLink)
			return
		}
		board.Set(noticeCoreLink, boardNotice{
			Tone:   theme.ColorNameError,
			Title:  text,
			Action: locale.T("Show"),
			Run:    func() { openErrorJournalWindow(ac, topic) },
			Hide: func() {
				hidden = text
				board.Set(noticeCoreLink)
			},
		})
	}
	dashboard, right := newCoreDashboard(ac, board)
	panel.onServersChanged = dashboard.updateSummary
	split := container.NewHSplit(panel.Content, withColumnWidth(right, rightColumnWidth))
	return withMinimalLeftColumn(split), panel, dashboard
}

// withColumnWidth фиксирует минимальную ширину колонки, не трогая высоту:
// без этого HSplit отдаёт всё место тому, кто просит больше, и правая
// колонка исчезает.
func withColumnWidth(content fyne.CanvasObject, width float32) fyne.CanvasObject {
	return container.New(&minSizeBox{min: fyne.NewSize(width, 0)}, content)
}

// CreateRemoteTab — вкладка Remote: слева прокси ВЫБРАННОЙ машины, справа
// список машин с управлением.
//
// onSelectionChanged перезагружает левую колонку после смены активной машины.
// Без этого список остался бы с узлами предыдущей — то есть показывал бы
// чужие данные под именем новой машины (нарушение инварианта §5.3).
func CreateRemoteTab(ac *core.AppController) (fyne.CanvasObject, *ProxyListPanel) {
	proxyPanel := CreateProxyListPanel(ac, services.ScopeRemote)
	// Обновляем СВОЮ панель напрямую, а не через UIService.RefreshAPIFunc:
	// выбор машины касается списка Remote, и промахнуться мимо него в момент,
	// когда слоты принадлежат другой вкладке, нельзя.
	machines := CreateMachineListPanel(ac, proxyPanel)
	split := container.NewHSplit(proxyPanel.Content, withColumnWidth(machines, rightColumnWidth))
	return withMinimalLeftColumn(split), proxyPanel
}

// MinWindowSize — наименьший размер главного окна (§3.2), StartWindowSize —
// стартовый.
//
// Растянуть можно, сжать ниже — нет: обе колонки перестают помещаться, и
// вместо деградации получается каша из обрезанных подписей. Ширина — сумма
// наименьших ширин колонок; если строке вкладок нужно больше, окно шире
// (tabStripWidth). 560 по высоте: Full HD при масштабе 150 % — это 1280×720, без
// панели задач и заголовка около 640; что не поместилось справа, прокручивается.
//
// Адаптивная раскладка (одна колонка на узких экранах) вне scope SPEC 098.
var (
	MinWindowSize   = fyne.NewSize(leftColumnWidth+rightColumnWidth, 560)
	StartWindowSize = fyne.NewSize(MinWindowSize.Width, 700)
)

// minSizeBox — контейнер, навязывающий содержимому нижнюю границу размера.
//
// Fyne не даёт окну стать меньше MinSize его контента, поэтому нижняя граница
// окна задаётся именно так, а не через SetFixedSize (тот запретил бы и
// растягивание, а §3.2 требует «растянуть можно, сжать нельзя»).
type minSizeBox struct {
	min fyne.Size
}

func (b *minSizeBox) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objects {
		o.Resize(size)
		o.Move(fyne.NewPos(0, 0))
	}
}

func (b *minSizeBox) MinSize(objects []fyne.CanvasObject) fyne.Size {
	// Максимум из объявленного минимума и настоящего минимума контента:
	// занизить второй значило бы разрешить обрезание виджетов, которые сами
	// просят больше.
	out := b.min
	for _, o := range objects {
		m := o.MinSize()
		if m.Width > out.Width {
			out.Width = m.Width
		}
		if m.Height > out.Height {
			out.Height = m.Height
		}
	}
	return out
}

// tabStripWidth — ширина, при которой видны все вкладки: у́же AppTabs прячет
// последние в «…», а AI-чат должен быть на виду всегда. Считается как у кнопок
// вкладок Fyne; у подписи есть запас на точку «новое в чате».
func tabStripWidth(items []*container.TabItem) float32 {
	style := uitheme.Heading
	width := fyne.MeasureText(" ●", theme.TextSize(), style).Width + 2*theme.Padding()
	for _, item := range items {
		width += fyne.MeasureText(item.Text, theme.TextSize(), style).Width + 2*theme.InnerPadding() + theme.Padding()
		if item.Icon != nil {
			width += theme.IconInlineSize() + theme.Padding()
		}
	}
	return width
}

// WithMinWindowSize оборачивает контент главного окна, задавая ему нижнюю
// границу MinWindowSize.
func WithMinWindowSize(content fyne.CanvasObject) fyne.CanvasObject {
	return container.New(&minSizeBox{min: MinWindowSize}, content)
}
