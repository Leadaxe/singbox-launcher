// File group_left_out.go — серверы, которых сборка не взяла в группу, потому что
// они сами подключаются через неё. Состав здесь не меняется: это слова для отчёта
// сборки, строки Направления и Debug API.
package config

import (
	"fmt"
	"strconv"
	"strings"

	"singbox-launcher/internal/locale"
)

// Ключ локали — английский текст.
const (
	leftOutOfGroupText = "Not in the group %q: %s. They connect through this group themselves (Detour: %s). If this is what you want, nothing needs to be done. If you need them in the group, choose another Detour for them."
	leftOutMoreText    = "and %d more"
)

// leftOutShown — сколько серверов назвать поимённо.
const leftOutShown = 5

// GroupLeftOut — одна группа и серверы, которые в неё не вошли.
type GroupLeftOut struct {
	Group   string
	Members []string
	// Via — detour каждого из них (по тому же индексу): сама группа или то, что
	// ведёт через неё.
	Via []string
	// SourceID — чьей строке показать: группы или папки серверов; пусто — никому.
	SourceID string
}

// Add дописывает сервер, если его ещё нет, и его detour.
func (g *GroupLeftOut) Add(member, via string) {
	for _, m := range g.Members {
		if m == member {
			return
		}
	}
	g.Members = append(g.Members, member)
	g.Via = append(g.Via, via)
}

// Text — что случилось и что сделать: по-английски (Debug API) или на языке окна.
func (g GroupLeftOut) Text(localized bool) string {
	linkText := fmt.Sprintf
	if localized {
		linkText = locale.Tf
	}
	var via []string
	seen := map[string]bool{}
	for _, v := range g.Via {
		if !seen[v] {
			seen[v] = true
			via = append(via, v)
		}
	}
	return linkText(leftOutOfGroupText, g.Group, ShortNames(g.Members, localized), strings.Join(via, ", "))
}

// ShortNames — имена через запятую, не больше leftOutShown, остальные числом.
func ShortNames(names []string, localized bool) string {
	linkText := fmt.Sprintf
	if localized {
		linkText = locale.Tf
	}
	if rest := len(names) - leftOutShown; rest > 0 {
		names = append(append([]string(nil), names[:leftOutShown]...), linkText(leftOutMoreText, rest))
	}
	return strings.Join(names, ", ")
}

// ReportEntry — та же потеря записью отчёта сборки.
func (g GroupLeftOut) ReportEntry() BuildReportEntry {
	return BuildReportEntry{
		Kind: BuildReportEmitDegraded, SourceID: g.SourceID, Reason: g.Text(true),
		Params: map[string]string{"group": g.Group, "count": strconv.Itoa(len(g.Members))},
	}
}

// LeftOutOfDirection — сколько серверов не вошло в Направление tag (с его
// автовыбором) в последней сборке владельца owner и почему.
func LeftOutOfDirection(owner, tag string) (count int, texts []string) {
	entries, _ := BuildReportFor(owner)
	for _, e := range entries {
		if e.Kind != BuildReportEmitDegraded || (e.Code != "" && e.Code != codeNodeDetourThroughGroup) {
			continue
		}
		if g := e.Params["group"]; g == "" || (g != tag && g != (Direction{Tag: tag}).AutoTag()) {
			continue
		}
		n, _ := strconv.Atoi(e.Params["count"])
		count += n
		texts = append(texts, e.Reason)
	}
	return count, texts
}
