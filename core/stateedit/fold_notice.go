package stateedit

// Папка или подписка, показанная одной группой, чьи серверы подключаются через
// Направление или группу, куда эта группа входит. Правка сохраняется, круг
// разбирает сборка: либо в группе не остаётся серверов, и в конфиг она не идёт, либо
// её вынимают из Направления. Здесь — слова об этом для окна и Debug API.

import (
	"fmt"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/locale"
)

// Ключ локали — английский текст.
const (
	foldGoneText   = "The servers of %[1]s connect through %[2]s, so the group itself is not part of it and is left out of the config."
	foldNotInText  = "The servers of %[1]s connect through %[3]s, so the group itself is not part of %[2]s."
	foldRulesText  = "Rules with the target %s will go another way."
	foldStayText   = "The servers stay in the config and connect through %s."
	foldDirectText = "Nothing is left in the group these servers connect through, so they will connect directly: %s."
	foldAsIsText   = "If this is what you want, nothing needs to be done."
)

// FoldWatch помнит состояние до правки, чтобы назвать только то, что изменила она.
type FoldWatch struct {
	st *state.State
	td *template.TemplateData
}

// WatchFolds запоминает st; саму st правка потом может менять.
func WatchFolds(st *state.State, td *template.TemplateData) *FoldWatch {
	return &FoldWatch{st: linkSnapshot(st), td: td}
}

// Notices — что станет с группами папок и подписок после правки: по-английски (Debug
// API) или на языке окна. О том, что было и до неё, не говорит.
func (w *FoldWatch) Notices(st *state.State, localized bool) []string {
	if w.td == nil {
		return nil
	}
	now := foldNotices(st, w.td, localized)
	if len(now) == 0 {
		return nil
	}
	had := foldNotices(w.st, w.td, localized)
	var out []string
	for _, n := range now {
		known := false
		for _, old := range had {
			// Включённая этой правкой — новость и при прежних словах.
			known = known || (old.source == n.source && old.text == n.text && (n.off || !old.off))
		}
		if !known {
			out = append(out, n.text)
		}
	}
	return out
}

type foldNotice struct {
	source string // id папки или подписки
	off    bool   // она выключена
	text   string
}

func foldNotices(st *state.State, td *template.TemplateData, localized bool) []foldNotice {
	var out []foldNotice
	seen := map[int]bool{}
	rings := foldRings(st, td)
	for _, f := range rings {
		if seen[f.Source] {
			continue
		}
		seen[f.Source] = true
		src := &st.Sources[f.Source]
		tag := strings.TrimSpace(src.Replace.Tag)
		var via []string
		for _, same := range rings {
			if same.Source != f.Source {
				continue
			}
			for _, ring := range same.Rings {
				// Прямо через саму группу — отказ, а не предупреждение (throughItself).
				if to := ring[0].To; to != tag && to != tag+"-auto" && !containsName(via, to) {
					via = append(via, ring[0].To)
				}
			}
		}
		if len(via) == 0 {
			continue
		}
		fate, ok := build.FoldFateOf(withSourceOn(st, f.Source), td, tag, tag+"-auto")
		if !ok || (fate.Servers > 0 && len(fate.NotIn) == 0) {
			continue
		}
		out = append(out, foldNotice{source: src.ID, off: !src.Enabled, text: foldFateText(tag, via, fate, localized)})
	}
	return out
}

func foldFateText(tag string, via []string, fate build.FoldFate, localized bool) string {
	linkText := fmt.Sprintf
	if localized {
		linkText = locale.Tf
	}
	quoted := func(names []string) string {
		out := make([]string, len(names))
		for i, n := range names {
			out[i] = `"` + n + `"`
		}
		return strings.Join(out, ", ")
	}
	group, through := quoted([]string{tag}), quoted(via)
	var parts []string
	if fate.Servers == 0 {
		parts = append(parts, linkText(foldGoneText, group, through), linkText(foldRulesText, group))
	} else {
		parts = append(parts, linkText(foldNotInText, group, quoted(fate.NotIn), through))
	}
	if len(fate.Direct) > 0 {
		return strings.Join(append(parts, linkText(foldDirectText, config.ShortNames(fate.Direct, localized))), " ")
	}
	return strings.Join(append(parts, linkText(foldStayText, through), linkText(foldAsIsText)), " ")
}

func containsName(list []string, name string) bool {
	for _, have := range list {
		if have == name {
			return true
		}
	}
	return false
}
