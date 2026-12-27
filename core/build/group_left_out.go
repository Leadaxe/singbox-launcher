// File group_left_out.go — кого разрыв кольца вынул из групп: только запись
// потерь, состав решает outbound_graph_sanitize.go.
package build

import (
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

type ringLoss struct {
	member *graphEntry
	via    string
}

// ringLosses — потери по группам в порядке находок.
type ringLosses struct {
	byTag   map[string]*graphEntry
	order   []string
	members map[string][]ringLoss
}

// note запоминает член группы, снятый ребром cut кольца ring. Кольцо без detour
// (группа в группе, цепочка) — не об этом.
func (l *ringLosses) note(ring []graphRef, cut graphRef) {
	member := l.byTag[cut.ref]
	at := ringIndex(ring, cut)
	if cut.kind != "member" || member == nil || at < 0 {
		return
	}
	via := ""
	for i := 1; i < len(ring) && via == ""; i++ {
		if r := ring[(at+i)%len(ring)]; r.kind == "detour" || r.kind == handshakeDetourKey {
			via = r.ref
		}
	}
	if via == "" {
		return
	}
	// Автовыбор — часть своей группы: для человека это одна группа.
	group := cut.from.tag
	if owner := l.byTag[strings.TrimSuffix(group, "-auto")]; owner != nil && owner != cut.from &&
		owner.isGroup() && containsString(owner.members(), group) {
		group = owner.tag
	}
	list, seen := l.members[group]
	if !seen {
		l.order = append(l.order, group)
	}
	for _, have := range list {
		if have.member == member {
			return
		}
	}
	l.members[group] = append(list, ringLoss{member, via})
}

// groups — записи по группам; снятое из конфига целиком сюда не идёт, о нём
// отчёт говорит отдельно.
func (l *ringLosses) groups(origins map[string]NodeOrigin) []config.GroupLeftOut {
	var out []config.GroupLeftOut
	for _, group := range l.order {
		g := config.GroupLeftOut{Group: group}
		source, one := "", true
		for _, loss := range l.members[group] {
			if loss.member.dropped {
				continue
			}
			id := origins[loss.member.tag].SourceID
			one = one && (len(g.Members) == 0 || id == source)
			source = id
			g.Add(loss.member.tag, loss.via)
		}
		if len(g.Members) == 0 {
			continue
		}
		if own := origins[group].SourceID; own != "" {
			g.SourceID = own
		} else if one {
			g.SourceID = source
		}
		out = append(out, g)
	}
	return out
}

// leftOutOf — то же для пробы: и снятое генератором (detour прямо на группу), и
// последним рубежом. Одна запись на группу.
func leftOutOf(res *config.OutboundGenerationResult, systemTags []string) []config.GroupLeftOut {
	var order []string
	groups := map[string]*config.GroupLeftOut{}
	add := func(group, member, via string) {
		if groups[group] == nil {
			groups[group] = &config.GroupLeftOut{Group: group}
			order = append(order, group)
		}
		groups[group].Add(member, via)
	}
	addAll := func(g config.GroupLeftOut) {
		for i, m := range g.Members {
			add(g.Group, m, g.Via[i])
		}
	}
	for _, c := range res.DetourCycles {
		add(c.Group, c.Node, c.Group)
	}
	for _, w := range res.EmissionWarnings {
		if w.LeftOut != nil {
			addAll(*w.LeftOut)
		}
	}
	hasDetour := false
	for _, list := range [][]string{res.OutboundsJSON, res.EndpointsJSON} {
		for i := 0; i < len(list) && !hasDetour; i++ {
			hasDetour = strings.Contains(list[i], `detour"`)
		}
	}
	if hasDetour {
		_, losses := sanitizeGenerated(res.OutboundsJSON, res.EndpointsJSON, systemTags, noWarn)
		for _, g := range losses.leftOut {
			addAll(g)
		}
	}
	out := make([]config.GroupLeftOut, 0, len(order))
	for _, group := range order {
		out = append(out, *groups[group])
	}
	return out
}

// MemberOf — член авто-группы, оба по адресу в состоянии.
type MemberOf struct {
	Group, Member configtypes.NodeLink
}

// MembersLeftOut — члены авто-групп, которых сборка не возьмёт в группу, потому
// что они сами подключаются через неё, и через что. st не меняется.
func MembersLeftOut(st *state.State, td *template.TemplateData) map[MemberOf]string {
	if st == nil || td == nil || len(st.Sources) == 0 {
		return nil
	}
	pc, opts := probeInput(st, td)
	res, err := config.GenerateOutboundsFromParserConfig(pc, map[string]int{}, nil, opts)
	if err != nil || res == nil {
		return nil
	}
	out := map[MemberOf]string{}
	for _, g := range leftOutOf(res, opts.SystemTags) {
		group, known := res.NodeLinks[g.Group]
		if !known {
			continue
		}
		for i, m := range g.Members {
			if link, ok := res.NodeLinks[m]; ok {
				out[MemberOf{group, link}] = g.Via[i]
			}
		}
	}
	return out
}
