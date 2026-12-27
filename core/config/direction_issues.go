// File direction_issues.go — настройки Направления, которые сборка молча не
// выполняет: выражение, которое не читается, и сервер свёрнутой папки, названный
// отбором или сервером по умолчанию.
//
// Состав и маршруты здесь не меняются: выражение, которое не читается, сборка
// пропускает (convertFilterToStringMap), а серверы свёрнутой папки в отбор не
// идут (FilterDirectionCandidatePool). Одна функция на отчёт сборки, строку
// Направления в Конфигураторе и Debug API.
package config

import (
	"fmt"
	"sort"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/internal/locale"
)

// Ключ локали — английский текст.
const (
	issueBadFilterText        = "Direction %q: node filter %q is not a valid regular expression, so servers are taken without it. Correct it"
	issueBadDefaultText       = "Direction %q: default node %q is not a valid regular expression, so the first server is the default. Correct it"
	issueFoldedFilterText     = "Direction %q takes no servers: %q is in %q, which is shown as one group. Choose the group %q in the node filter."
	issueFoldedBlockedText    = "Now the traffic of this Direction is blocked."
	issueFoldedLeftText       = "Now it offers only: %s."
	issueNoServersDirectText  = "Direction %q has no servers left: its traffic goes directly, past the VPN. Check the node selection and the servers."
	issueNoServersBlockedText = "Direction %q has no servers left: its traffic is blocked. Check the node selection and the servers."
	issueNoServersGoneText    = "Direction %q has no servers left, so it is not in the config. Check the node selection and the servers."
	issueFoldedDefaultText    = "Direction %q has no default node: %q is in %q, which is shown as one group %q. Choose a server that is offered separately."
)

// DirectionIssueKind — что не выполняется.
type DirectionIssueKind int

const (
	// DirectionBadFilter, DirectionBadDefault — выражение не читается.
	DirectionBadFilter DirectionIssueKind = iota
	DirectionBadDefault
	// DirectionFoldedFilter — отбор не взял ничего, а подошёл бы серверу
	// свёрнутой папки.
	DirectionFoldedFilter
	// DirectionFoldedDefault — то же с сервером по умолчанию.
	DirectionFoldedDefault
	// DirectionLeftOut — часть серверов в него не вошла: они сами подключаются
	// через него. Ставит build.DirectionIssues, в отчёте своя запись.
	DirectionLeftOut
	// DirectionNoServers — Направлением пользуются, а серверов в нём нет. Ставит
	// stateedit.EmptyDirectionIssues; отчёт сборки не меняется.
	DirectionNoServers
)

// Куда идёт трафик Направления без серверов.
const (
	DirectionTrafficBlocked = directionStateBlocked
	DirectionTrafficDirect  = directionStateDirect
	// DirectionTrafficGone — самого Направления в конфиге нет.
	DirectionTrafficGone = "gone"
)

// DirectionIssue — одна невыполненная настройка.
type DirectionIssue struct {
	Tag     string
	Kind    DirectionIssueKind
	Pattern string   // выражение, как его набирают в форме
	Server  string   // сервер свёрнутой папки
	Folder  string   // имя папки или подписки
	Group   string   // чем она стоит в конфиге
	Left    []string // что осталось в Направлении без серверов
	LeftOut GroupLeftOut
	Traffic string // DirectionNoServers: DirectionTrafficBlocked, …Direct, …Gone
}

// Text — причина словами: по-английски (Debug API) или на языке окна.
func (i DirectionIssue) Text(localized bool) string {
	linkText := fmt.Sprintf
	if localized {
		linkText = locale.Tf
	}
	switch i.Kind {
	case DirectionBadFilter:
		return linkText(issueBadFilterText, i.Tag, i.Pattern)
	case DirectionBadDefault:
		return linkText(issueBadDefaultText, i.Tag, i.Pattern)
	case DirectionNoServers:
		switch i.Traffic {
		case DirectionTrafficDirect:
			return linkText(issueNoServersDirectText, i.Tag)
		case DirectionTrafficBlocked:
			return linkText(issueNoServersBlockedText, i.Tag)
		}
		return linkText(issueNoServersGoneText, i.Tag)
	case DirectionLeftOut:
		return i.LeftOut.Text(localized)
	case DirectionFoldedDefault:
		return linkText(issueFoldedDefaultText, i.Tag, i.Server, i.Folder, i.Group)
	}
	now := linkText(issueFoldedBlockedText)
	if len(i.Left) > 0 {
		now = linkText(issueFoldedLeftText, strings.Join(i.Left, ", "))
	}
	return linkText(issueFoldedFilterText, i.Tag, i.Server, i.Folder, i.Group) + " " + now
}

// DirectionTraffic — куда идёт трафик Направления, записанного в конфиг строкой
// raw, если серверов в нём нет; "" — серверы или другие группы есть.
func DirectionTraffic(raw string, opts DirectionBuildOptions) string {
	sel, ok := parseEmittedSelector(raw)
	if !ok {
		return ""
	}
	return selectorEmptyState(sel, opts)
}

// Refusal — та же причина до сохранения, по-английски: без слов о том, что стало
// с трафиком.
func (i DirectionIssue) Refusal() string {
	if i.Kind == DirectionFoldedFilter {
		return fmt.Sprintf(issueFoldedFilterText, i.Tag, i.Server, i.Folder, i.Group)
	}
	return i.Text(false)
}

// Folded — названа свёрнутая папка.
func (i DirectionIssue) Folded() bool {
	return i.Kind == DirectionFoldedFilter || i.Kind == DirectionFoldedDefault
}

// DirectionIssues — что сборка не выполнит у Направления d (телом после слияния
// с шаблоном). nodes — узлы под финальными тегами; nil — ещё не собраны, судятся
// только выражения.
func DirectionIssues(d Direction, nodes []*ParsedNode, proxies []ProxySource) []DirectionIssue {
	var out []DirectionIssue
	bad := func(kind DirectionIssueKind, patterns map[string]interface{}) {
		keys := make([]string, 0, len(patterns))
		for key := range patterns {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if pattern, ok := patterns[key].(string); ok && !configtypes.PatternCompiles(pattern) {
				body, _, _ := configtypes.DirectionFilterBody(pattern)
				out = append(out, DirectionIssue{Tag: d.Tag, Kind: kind, Pattern: body})
			}
		}
	}
	bad(DirectionBadFilter, d.Filters)
	hasDefault := !foreignGroupOption(d.Type, "default") && len(d.PreferredDefault) > 0
	if hasDefault {
		bad(DirectionBadDefault, d.PreferredDefault)
	}
	if len(nodes) == 0 {
		return out
	}

	pool := filterNodesForSelector(FilterDirectionCandidatePool(nodes, proxies), d.Filters)
	taken := len(pool) > 0
	var folded []DirectionPoolUnit
	for _, u := range DirectionPoolUnits(nodes, proxies) {
		if u.Group {
			folded = append(folded, u)
			taken = taken || SelectorFiltersAcceptNode(d.Filters, u.Node)
		}
	}
	// inside — первый сервер свёрнутой папки, подошедший под все отборы.
	inside := func(kind DirectionIssueKind, filters ...map[string]interface{}) (DirectionIssue, bool) {
		for _, u := range folded {
			members := FilterDirectionCandidatePool(u.Members, nil)
			for _, f := range filters {
				members = filterNodesForSelector(members, f)
			}
			if len(members) > 0 {
				at := u.Node.SourceIndex
				return DirectionIssue{Tag: d.Tag, Kind: kind, Server: members[0].Tag,
					Folder: sourceDisplayName(proxies[at], at), Group: u.Node.Tag}, true
			}
		}
		return DirectionIssue{}, false
	}
	if !taken && len(d.Filters) > 0 {
		if issue, ok := inside(DirectionFoldedFilter, d.Filters); ok {
			for _, o := range d.AddOutbounds {
				if o != d.TwinTag && o != d.AutoTag() {
					issue.Left = append(issue.Left, o)
				}
			}
			out = append(out, issue)
		}
		return out // без серверов и умолчанию быть не из чего
	}
	if want := convertFilterToStringMap(d.PreferredDefault); hasDefault && len(want) > 0 {
		for _, n := range pool {
			if matchesFilter(n, want) {
				return out
			}
		}
		if issue, ok := inside(DirectionFoldedDefault, d.PreferredDefault); ok {
			out = append(out, issue)
		}
	}
	return out
}

// directionIssues — по всем Направлениям сборки; двойник автовыбора — производная
// своего Направления.
func directionIssues(directions []Direction, nodes []*ParsedNode, proxies []ProxySource) (issues []DirectionIssue, warnings []EmissionWarning) {
	for i := range directions {
		if directions[i].TwinOf != "" {
			continue
		}
		for _, issue := range DirectionIssues(directions[i], nodes, proxies) {
			issues = append(issues, issue)
			warnings = append(warnings, EmissionWarning{Text: issue.Text(true), DirectionTag: issue.Tag})
		}
	}
	return issues, warnings
}
