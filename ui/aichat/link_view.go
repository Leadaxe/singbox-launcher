package aichat

import (
	"math"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/locale"
)

// linkView — the lines of "Check connection": the chat server and, with an own
// model, the model, each with its time and way. changed — the lines or the state
// are other ones.
type linkView struct {
	w       *chatWindow
	content *fyne.Container
	changed func()
	running bool
	checked func(chatcore.LinkCheck) // may be nil: the check has moved on
	number  int                      // of the run: lines of the one before are not shown
}

func newLinkView(w *chatWindow, changed func()) *linkView {
	return &linkView{w: w, content: newColumn(0), changed: changed}
}

// clear drops a check on its way and its lines.
func (l *linkView) clear() {
	l.number++
	if l.running {
		l.running = false
		l.w.chat.CancelCheck()
	}
	l.content.Objects = nil
	l.content.Refresh()
	l.changed()
}

func (l *linkView) run(in *chatcore.OwnInput) {
	if l.running {
		return
	}
	l.clear()
	l.running = true
	number := l.number
	l.changed()
	show := func(c chatcore.LinkCheck) {
		fyne.Do(func() {
			if number != l.number || l.w.closed {
				return
			}
			l.content.Objects = linkLines(c)
			l.content.Refresh()
			l.running = c.Running
			if l.checked != nil {
				l.checked(c)
			}
			l.changed()
		})
	}
	go l.w.chat.CheckLink(in, show)
}

func linkLines(c chatcore.LinkCheck) []fyne.CanvasObject {
	if c.Server == nil {
		return []fyne.CanvasObject{linkLine(waitIcon(), locale.T("L×Box server: checking…"), "")}
	}
	s := c.Server
	text := locale.T("L×Box server: no connection")
	if s.OK {
		text = locale.T("L×Box server: connected")
		if s.Backup {
			text = locale.T("L×Box server: connected by the backup address")
		}
		text += " · " + seconds(s.Took)
	}
	model := locale.Tf("%s model", c.Provider)
	lines := []fyne.CanvasObject{linkLine(resultIcon(s.OK), text+" · "+pathVia(s.Path), "")}
	switch {
	case !c.WithModel:
	case !s.OK:
		lines = append(lines, linkLine(theme.NewDisabledResource(theme.ContentRemoveIcon()),
			locale.Tf("%s: not checked, no connection to the L×Box server", model), ""))
	case c.Running && (c.Model == nil || !c.Model.Tools): // another one may fit
		lines = append(lines, linkLine(waitIcon(), locale.Tf("%s: checking…", model), ""))
	case c.Model != nil:
		lines = append(lines, modelLine(model, *c.Model))
	}
	return lines
}

func modelLine(name string, m chatcore.ModelCheck) fyne.CanvasObject {
	parts := func(first string) string {
		all := []string{first}
		if m.Took > 0 {
			all = append(all, seconds(m.Took))
		}
		return strings.Join(append(all, pathVia(m.Path)), " · ")
	}
	switch m.State {
	case chatcore.ModelNoConnection:
		return linkLine(resultIcon(false), locale.Tf("%s: no connection", name)+" · "+pathVia(m.Path), noLinkAdvice(m.Path))
	case chatcore.ModelAnswers:
		note := m.Model // which one answered is seen only here
		if !m.Tools {
			note = strings.TrimSpace(note + "\n" + locale.T("It cannot perform actions."))
		}
		return linkLine(resultIcon(m.Tools), parts(locale.Tf("%s: answers", name)), note)
	case chatcore.ModelRefused:
		note := "" // of this model only: it is in its row
		if m.Stops {
			note = checkReason(m)
		}
		return linkLine(resultIcon(false), parts(locale.Tf("%s: refused", name)), note)
	default:
		return linkLine(resultIcon(false), locale.Tf("%s: could not be checked", name), checkReason(m))
	}
}

func checkReason(m chatcore.ModelCheck) string {
	if m.Offline {
		return locale.T("No connection to the chat server.")
	}
	reason := []string{m.Message}
	if m.Message == "" {
		reason[0] = locale.T("The model could not be checked. Try again later.")
	}
	if m.Detail != "" {
		reason = append(reason, m.Detail)
	}
	if m.RetryAt != nil {
		reason = append(reason, retryText(*m.RetryAt))
	}
	return strings.Join(reason, "\n")
}

func linkLine(icon fyne.Resource, text, note string) fyne.CanvasObject {
	texts := newColumn(-theme.InnerPadding(), wrapped(text))
	if note != "" {
		texts.Add(hint(note))
	}
	return container.NewBorder(nil, nil, iconBeside(icon, 7, 4), nil, texts)
}

// decimal — a number with the comma of the language.
func decimal(v float64, digits int) string {
	s := strconv.FormatFloat(v, 'f', digits, 64)
	if locale.GetLang() == "ru" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

// seconds — the number and its unit stay on one line.
func seconds(d time.Duration) string {
	return strings.ReplaceAll(locale.Tf("%s s", decimal(d.Seconds(), 1)), " ", "\u00a0")
}

// pathVia — the way of a request: "via VPN", "without VPN".
func pathVia(p chatcore.PathKind) string {
	switch p {
	case chatcore.PathVPN:
		return locale.Tf("via %s", "VPN")
	case chatcore.PathProxy:
		return locale.T("via the proxy of the environment")
	case chatcore.PathOutside:
		return locale.T("past the VPN")
	case chatcore.PathVPNOff:
		return locale.T("without VPN")
	default:
		return locale.T("path unknown")
	}
}

// providerName — of a notice; one of an older build does not say it.
func providerName(name string) string {
	if name == "" {
		return chatcore.OwnServiceOf(chatcore.ServiceGoogle).Name
	}
	return name
}

// noLinkText — the service was not reached: a whole sentence for the chat.
func noLinkText(name string, p chatcore.PathKind) string {
	switch p {
	case chatcore.PathVPN:
		return locale.Tf("No connection to %s through the VPN. Choose another server.", name)
	case chatcore.PathProxy:
		return locale.Tf("No connection to %s through the proxy of the environment. Check that proxy.", name)
	case chatcore.PathOutside:
		return locale.Tf(noLinkOutsideText, name)
	case chatcore.PathVPNOff:
		return locale.Tf("No connection to %s. Try turning on the VPN.", name)
	default:
		return locale.Tf("No connection to %s.", name)
	}
}

// noLinkAdvice — the same as an advice: the check has already said the rest.
func noLinkAdvice(p chatcore.PathKind) string {
	switch p {
	case chatcore.PathVPN:
		return locale.T("Choose another server.")
	case chatcore.PathProxy:
		return locale.T("Check the proxy of the environment.")
	case chatcore.PathOutside:
		return locale.T(outsideAdviceText)
	case chatcore.PathVPNOff:
		return locale.T("Try turning on the VPN.")
	}
	return ""
}

// retryText — by the time the provider named.
func retryText(at time.Time) string {
	left := int(time.Until(at).Seconds()) + 1
	switch {
	case left <= 1:
		return locale.T("You can try again now.")
	case left <= 120:
		return locale.Tf("You can try again in %d s.", left)
	}
	format := clockFormat
	if y, m, d := at.Local().Date(); !time.Date(y, m, d, 0, 0, 0, 0, time.Local).Equal(today()) {
		format = "02.01 " + clockFormat
	}
	return locale.Tf("You can try again at %s.", at.Local().Format(format))
}

func today() time.Time {
	y, m, d := time.Now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

// retryLine counts the seconds down while the window is open.
func (w *chatWindow) retryLine(at time.Time) fyne.CanvasObject {
	line := hint(retryText(at))
	var tick func()
	tick = func() {
		if w.closed {
			return
		}
		line.SetText(retryText(at))
		if time.Until(at) > -time.Second {
			time.AfterFunc(time.Second, func() { fyne.Do(tick) })
		}
	}
	time.AfterFunc(time.Second, func() { fyne.Do(tick) })
	return line
}

// ─── the usage ───

// usedText — "33 requests · 1M tokens".
func usedText(u chatcore.Used) string {
	text := locale.T("1 request")
	if u.Requests != 1 {
		text = locale.Plural("%d requests", u.Requests)
	}
	if u.Tokens > 0 {
		text += " · " + tokensText(u.Tokens)
	}
	return text
}

func tokensText(n int) string {
	if n < 1000 {
		return locale.Plural("%d tokens", n)
	}
	v, millions := float64(n)/1000, n >= 999500
	if millions {
		v /= 1000
	}
	s := decimal(math.Round(v*10)/10, -1)
	if v >= 10 {
		s = decimal(v, 0)
	}
	if millions {
		return locale.Tf("%sM tokens", s)
	}
	return locale.Tf("%sK tokens", s)
}

// showUsage — the details of the line under the conversation.
func (w *chatWindow) showUsage() {
	const width = 380
	own := w.chat.View().Own
	if own == nil {
		return
	}
	row := func(title string, u chatcore.Used) fyne.CanvasObject {
		return newColumn(-theme.InnerPadding(), wrapped(title), hint(usedText(u)))
	}
	box := newColumn(0, row(locale.T("This conversation"), own.Conversation), row(locale.T("Today"), own.Today))
	if len(own.TodayByModel) > 0 {
		box.Add(widget.NewSeparator())
		box.Add(bold(locale.T("Today by model")))
		for _, name := range sortedNames(own.TodayByModel) {
			box.Add(row(name, own.TodayByModel[name]))
		}
	}
	box.Add(hint(locale.Tf("Only this chat is counted here. The numbers in your %s account may differ.", own.Name)))
	if own.LimitsPage != "" {
		box.Add(container.NewHBox(limitsButton(own)))
	}
	dialog.NewCustom(locale.T("Model usage"), locale.T("Close"),
		container.NewGridWrap(fyne.NewSize(width, settle(box, width)), box), w.win).Show()
}

func limitsButton(own *chatcore.OwnView) *widget.Button {
	return widget.NewButton(locale.Tf("Your limits at %s", own.Name), func() { openURL(own.LimitsPage) })
}
