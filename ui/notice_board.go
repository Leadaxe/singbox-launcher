// File notice_board.go — блок сообщений вкладки Local: что требует внимания
// прямо сейчас, с действием и «Скрыть» у каждой записи. Нет записей — нет блока.
//
// Когда запись появляется и до чего скрыта, решает её хозяин; блок только
// показывает и перерисовывается лишь на перемену.
//
// go1.20-совместимо (Win7-джоба).
package ui

import (
	"image/color"
	"sort"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
)

// noticeBoardLimit — сколько записей видно сразу; остальные открывает «Ещё N»:
// длинный блок увёл бы строки настроек под край окна.
const noticeBoardLimit = 3

// noticeTopic — хозяин записей; порядок констант — порядок на экране среди
// записей одного тона (ошибки, предупреждения, обычные).
type noticeTopic int

const (
	noticeService noticeTopic = iota // служба не отвечает
	noticeCoreLink
	noticeRejected
	noticeChains
	noticeRestart
	noticeCoreOld
	noticeRefused
	noticeSources
	noticeTopics
)

// boardNotice — одна запись.
type boardNotice struct {
	// Tone — ошибка, предупреждение или обычное сообщение ("").
	Tone        fyne.ThemeColorName
	Title, Body string
	// Action — подпись действия; "" — действия нет.
	Action string
	Run    func()
	// Hide — «Скрыть»; nil — скрывать нечего.
	Hide func()
}

type noticeBoard struct {
	box    *fyne.Container
	topics [noticeTopics][]boardNotice
	all    bool // раскрыто «Ещё N»
}

func newNoticeBoard() *noticeBoard {
	b := &noticeBoard{box: container.NewVBox()}
	b.box.Hide()
	return b
}

// Set заменяет записи хозяина; без записей убирает их. Только UI-поток.
func (b *noticeBoard) Set(topic noticeTopic, list ...boardNotice) {
	if b == nil {
		return
	}
	old := b.topics[topic]
	b.topics[topic] = list
	same := len(old) == len(list)
	for i := 0; same && i < len(list); i++ {
		o, n := old[i], list[i]
		same = o.Tone == n.Tone && o.Title == n.Title && o.Body == n.Body && o.Action == n.Action
	}
	if same {
		return
	}
	b.rebuild()
}

// rebuild раскладывает записи: ошибки, предупреждения, обычные.
func (b *noticeBoard) rebuild() {
	type place struct {
		topic noticeTopic
		i     int
	}
	var places []place
	for t := range b.topics {
		for i := range b.topics[t] {
			places = append(places, place{noticeTopic(t), i})
		}
	}
	rank := func(p place) int {
		switch b.topics[p.topic][p.i].Tone {
		case theme.ColorNameError:
			return 0
		case theme.ColorNameWarning:
			return 1
		}
		return 2
	}
	sort.SliceStable(places, func(i, j int) bool { return rank(places[i]) < rank(places[j]) })

	b.box.RemoveAll()
	rest := len(places) - noticeBoardLimit
	if rest <= 0 {
		b.all = false
	} else if !b.all {
		places = places[:noticeBoardLimit]
	}
	for _, p := range places {
		b.box.Add(b.card(p.topic, p.i))
	}
	if rest > 0 {
		text := locale.Tf("%d more", rest)
		if b.all {
			text = locale.T("Show less")
		}
		more := widget.NewButton(text, func() {
			b.all = !b.all
			b.rebuild()
		})
		more.Importance = widget.LowImportance
		b.box.Add(container.NewHBox(more))
	}
	if len(b.box.Objects) == 0 {
		b.box.Hide()
	} else {
		b.box.Add(gap(theme.Padding())) // от блока настроек под записями
		b.box.Show()
	}
	b.box.Refresh()
}

// card — запись i хозяина topic. Кнопки берут действие в момент нажатия: у
// записи с прежним текстом оно могло смениться без перерисовки.
func (b *noticeBoard) card(topic noticeTopic, i int) fyne.CanvasObject {
	n := b.topics[topic][i]
	press := func(pick func(boardNotice) func()) func() {
		return func() {
			if list := b.topics[topic]; i < len(list) {
				if run := pick(list[i]); run != nil {
					run()
				}
			}
		}
	}
	buttons := container.NewHBox()
	if n.Hide != nil {
		hide := widget.NewButton(locale.T("Hide"), press(func(n boardNotice) func() { return n.Hide }))
		hide.Importance = widget.LowImportance
		buttons.Add(hide)
	}
	if n.Action != "" {
		buttons.Add(widget.NewButton(n.Action, press(func(n boardNotice) func() { return n.Run })))
	}
	var control fyne.CanvasObject
	if len(buttons.Objects) > 0 {
		control = buttons
	}
	row := fynewidget.NewSettingsRow(n.Title, n.Body, control)
	row.Compact = true
	switch n.Tone {
	case theme.ColorNameError:
		row.Name.Importance = widget.DangerImportance
	case theme.ColorNameWarning:
		row.Name.Importance = widget.WarningImportance
	}
	row.Name.TextStyle.Bold = true
	c := &noticeCard{tone: n.Tone, row: row}
	c.ExtendBaseWidget(c)
	return c
}

// noticeCard — фон записи: приглушённый цвет её тона.
type noticeCard struct {
	widget.BaseWidget
	tone fyne.ThemeColorName
	row  *fynewidget.SettingsRow
}

// CreateRenderer implements fyne.Widget.
func (c *noticeCard) CreateRenderer() fyne.WidgetRenderer {
	r := &noticeCardRenderer{c: c, back: canvas.NewRectangle(nil)}
	r.paint()
	return r
}

type noticeCardRenderer struct {
	c    *noticeCard
	back *canvas.Rectangle
}

func (r *noticeCardRenderer) paint() {
	th, v := r.c.Theme(), fyne.CurrentApp().Settings().ThemeVariant()
	tone := r.c.tone
	if tone == "" {
		tone = theme.ColorNamePrimary
	}
	base := th.Color(tone, v)
	r.back.FillColor = withAlpha(base, 0x18)
	r.back.StrokeColor = withAlpha(base, 0x60)
	r.back.StrokeWidth = 1
	r.back.CornerRadius = th.Size("cardRadius")
}

func (r *noticeCardRenderer) Layout(size fyne.Size) {
	r.back.Resize(size)
	r.c.row.Resize(size)
}
func (r *noticeCardRenderer) MinSize() fyne.Size { return r.c.row.MinSize() }
func (r *noticeCardRenderer) Refresh() {
	r.paint()
	r.back.Refresh()
	r.c.row.Refresh()
}
func (r *noticeCardRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.back, r.c.row}
}
func (r *noticeCardRenderer) Destroy() {}

// withAlpha — цвет темы с прозрачностью.
func withAlpha(c color.Color, alpha uint8) color.Color {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	n.A = alpha
	return n
}
