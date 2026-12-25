package aichat

import (
	"context"
	"encoding/json"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
)

type shotAPI struct{}

func (shotAPI) Help() []chatcore.Route { return nil }
func (shotAPI) Call(context.Context, string, string, []byte) (int, string, []byte) {
	return 200, "application/json", []byte(`{}`)
}

type shotServer struct{}

func (shotServer) RoundTrip(r *http.Request) (*http.Response, error) {
	body, _ := io.ReadAll(r.Body)
	answer := `{"v":1,"ok":true,"accepts":true,"dialogs":[]}`
	if r.URL.Path == "/v1/chat" {
		answer = `{"v":1,"done":true,"items":[{"type":"text","text":"Правило для YouTube ведёт в выключенную подписку. Я включил её и собрал конфиг заново — проверьте, открывается ли."}]}`
	}
	if strings.Contains(string(body), "Ночью") {
		answer = `{"v":1,"done":true,"items":[{"type":"text","text":"Сервер перезагружается около трёх ночи."}]}`
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(answer)), Request: r}, nil
}

func TestShots(t *testing.T) {
	out := os.Getenv("SHOTS_DIR")
	if out == "" {
		t.Skip()
	}
	locale.LoadExternalLocales("../../bin/locale")
	locale.SetLang("ru")
	now := time.Now()
	ago := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	hour, day := time.Hour, 24*time.Hour
	newsState := func(unread bool) map[string]any {
		read := map[string]any{"001-welcome-guide": "9.9.9"}
		if !unread {
			read["002-telegram"] = "9.9.9"
		}
		return map[string]any{"baseline_version": "9.9.9", "read": read, "arrived": map[string]any{
			"001-welcome-guide": map[string]any{"v": "9.9.9", "at": ago(6 * day)}, "002-telegram": map[string]any{"v": "9.9.9", "at": ago(3 * day)}}}
	}
	mine := func(id, text string, at int64, more ...any) map[string]any {
		m := map[string]any{"t": "user", "id": id, "text": text, "at": at}
		for i := 0; i < len(more); i += 2 {
			m[more[i].(string)] = more[i+1]
		}
		return m
	}
	question := mine("a_1", "Можно сделать выбор сервера прямо из меню в трее?", ago(26*hour), "sent", true)
	answer := map[string]any{"t": "message", "id": "m_1", "text": "Спасибо, хорошая мысль. Записал.", "at": ago(25 * hour), "from": "team", "new": true}
	seenAnswer := map[string]any{"t": "message", "id": "m_1", "text": "Спасибо, хорошая мысль. Записал.", "at": ago(25 * hour), "from": "team"}
	rewritten := mine("a_2", "Здравствуйте! После обновления не открывается список. Посмотрите, пожалуйста.", ago(2*hour), "sent", true,
		"note", "Я не могу позволить вам так разговаривать, мне пришлось переписать ваше сообщение.")
	failed := mine("a_3", "И ещё вопрос", ago(time.Hour))
	letter := map[string]any{"t": "message", "id": "m_2", "text": "Нашли причину: список терял выключенные подписки. Исправлено в новой версии, обновите лаунчер.", "at": ago(10 * time.Minute), "from": "team", "new": true,
		"button": map[string]any{"label": "Обновить", "url": "https://github.com/Leadaxe/singbox-launcher/releases/latest"},
		"letter": map[string]any{"conversation": "c_x", "started": time.Date(2026, 12, 25, 12, 0, 0, 0, time.Local).UnixMilli(), "about": "После обновления не открывается список серверов"}}

	type shot struct {
		name          string
		ai, agreed    bool
		closed        string
		lines         []any
		unread, light bool
		width         float32
		open          bool
		blank         bool
		act           func(w *chatWindow)
	}
	wide, narrow := float32(900), float32(460)
	top := func(w *chatWindow) { w.lxBox.scroll.ScrollToTop() }
	shots := []shot{
		{name: "01-list-wide", ai: true, unread: true, width: wide},
		{name: "02-list-narrow", ai: true, unread: true, width: narrow, act: func(w *chatWindow) { w.openList() }},
		{name: "03-arrow-dot-narrow", ai: true, unread: true, width: narrow},
		{name: "04-news-wide", ai: true, unread: true, width: wide, open: true},
		{name: "05-news-narrow", ai: true, unread: true, width: narrow, open: true},
		{name: "06-news-top-narrow", ai: true, unread: true, width: narrow, open: true, act: top},
		{name: "07-consent-wide", ai: true, unread: true, width: wide, open: true, act: func(w *chatWindow) { w.lxBox.askConsent() }},
		{name: "08-consent-narrow", ai: true, unread: true, width: narrow, open: true, act: func(w *chatWindow) { w.lxBox.askConsent() }},
		{name: "09-field-wide", ai: true, agreed: true, width: wide, open: true},
		{name: "10-sent-wide", ai: true, agreed: true, lines: []any{question}, width: wide, open: true},
		{name: "11-answer-wide", ai: true, agreed: true, lines: []any{question, answer}, width: wide, open: true},
		{name: "12-rewritten-wide", ai: true, agreed: true, lines: []any{question, seenAnswer, rewritten}, width: wide, open: true},
		{name: "13-rewritten-narrow", ai: true, agreed: true, lines: []any{question, seenAnswer, rewritten}, width: narrow, open: true},
		{name: "14-not-sent-wide", ai: true, agreed: true, lines: []any{question, seenAnswer, rewritten, failed}, width: wide, open: true},
		{name: "15-not-sent-narrow", ai: true, agreed: true, lines: []any{question, seenAnswer, rewritten, failed}, width: narrow, open: true},
		{name: "16-closed-wide", ai: true, agreed: true, closed: "off", lines: []any{question, seenAnswer, rewritten, failed}, width: wide, open: true},
		{name: "17-muted-narrow", ai: true, agreed: true, closed: "muted", lines: []any{question, seenAnswer}, width: narrow, open: true},
		{name: "18-about-deleted-wide", ai: true, agreed: true, lines: []any{question, seenAnswer, rewritten, letter}, width: wide, open: true},
		{name: "19-about-deleted-narrow", ai: true, lines: []any{letter}, width: narrow, open: true},
		{name: "20-stop-wide", ai: true, agreed: true, lines: []any{question, seenAnswer}, width: wide, open: true, act: func(w *chatWindow) { w.askStopLetters() }},
		{name: "21-turn-off-wide", ai: true, agreed: true, lines: []any{question, seenAnswer}, width: wide, act: func(w *chatWindow) { w.open(pageSettings); w.setup.askTurnOff() }},
		{name: "22-no-ai-wide", unread: true, width: wide},
		{name: "23-no-ai-narrow", unread: true, width: narrow},
		{name: "24-no-ai-news-wide", unread: true, width: wide, open: true},
		{name: "25-no-ai-ask-narrow", unread: true, width: narrow, act: func(w *chatWindow) { w.newChat() }},
		{name: "26-too-long-wide", ai: true, agreed: true, lines: []any{question, seenAnswer}, width: wide, open: true, act: func(w *chatWindow) { w.lxBox.input.SetText(strings.Repeat("длинное сообщение ", 120)) }},
		{name: "27-light-news-wide", ai: true, agreed: true, light: true, lines: []any{question, answer}, width: wide, open: true},
	}
	shots = append(shots, shot{name: "28-nothing-yet-wide", blank: true, width: wide, open: true}, shot{name: "29-nothing-yet-narrow", blank: true, width: narrow})
	for _, s := range shots {
		a := test.NewApp()
		if s.light {
			a.Settings().SetTheme(icons.Theme(theme.LightTheme()))
		} else {
			a.Settings().SetTheme(icons.Theme(theme.DarkTheme()))
		}
		data := paths.DataDir(t.TempDir())
		dir := filepath.Join(data.Bin(), "ai_chat")
		write := func(name string, v any) {
			b, err := json.Marshal(v)
			if err == nil {
				err = os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700)
			}
			if err == nil {
				err = os.WriteFile(filepath.Join(dir, name), b, 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		if !s.blank {
			write("news.json", newsState(s.unread))
		}
		lines := s.lines
		if lines == nil {
			lines = []any{}
		}
		write("chats/author.json", map[string]any{"head": map[string]any{"kind": "author"}, "agreed": s.agreed, "wrote": s.agreed, "closed": s.closed, "checked": now.UnixMilli(), "entries": lines})
		c := chatcore.New(chatcore.Options{API: shotAPI{}, Transport: shotServer{}, Layout: paths.Layout{Data: data},
			Host: chatcore.Host{Version: "9.9.9", Locale: func() string { return "ru" }}})
		c.Load()
		if s.ai {
			if r := c.Activate("ABCD-EFGH-JKMN"); !r.OK {
				t.Fatal(r)
			}
			for _, text := range []string{"Ночью VPN отключается сам", "Не открывается YouTube"} {
				time.Sleep(150 * time.Millisecond)
				c.NewConversation()
				c.Send(text)
				time.Sleep(250 * time.Millisecond)
			}
			c.MarkSeen()
		}
		w := newWindow(a, c)
		w.win.Canvas().(test.WindowlessCanvas).SetScale(2)
		w.win.Resize(fyne.NewSize(s.width, 760))
		w.win.Show()
		time.Sleep(300 * time.Millisecond)
		if s.open {
			w.openLxBox()
			time.Sleep(200 * time.Millisecond)
		}
		if s.act != nil {
			s.act(w)
			time.Sleep(100 * time.Millisecond)
		}
		w.win.Canvas().Focus(nil)
		f, err := os.Create(filepath.Join(out, "ru-"+s.name+".png"))
		if err == nil {
			err = png.Encode(f, w.win.Canvas().Capture())
		}
		if err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
		w.win.Close()
		c.Close()
	}
	_ = widget.NewLabel
}
