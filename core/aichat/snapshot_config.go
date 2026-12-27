package aichat

import (
	"bytes"
	"net/http"
	"sort"
	"strings"
)

// configSnapshot — the settings with labels instead of keys, not yet fitted into
// the step. The order is the owner's: servers, Directions, folders, chains and
// groups, subscriptions; in each the ones switched on come first. The names of the
// fields are the same as in L×Box.
type configSnapshot struct {
	doc map[string]any
	// stale — the settings are newer than the config in_config is about.
	stale   any
	servers []serverRow
	// full — the server asked for the bodies; without it they stay here.
	full bool
}

type serverRow struct {
	view map[string]any
	// open — of a subscription with a link open to everybody: the bodies are read
	// there.
	open bool
	off  bool
	// unlisted — of a big subscription and not in work: it never has a row.
	unlisted bool
	// byID — the name of its source does not tell which one it is.
	byID bool
}

// orderedDoc — an object whose fields go in a given order, the rest after them
// by name.
type orderedDoc struct {
	first []string
	doc   map[string]any
}

func (o orderedDoc) MarshalJSON() ([]byte, error) {
	names, seen := []string{}, map[string]bool{}
	for _, k := range o.first {
		if _, ok := o.doc[k]; ok {
			names, seen[k] = append(names, k), true
		}
	}
	rest := []string{}
	for k := range o.doc {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range append(names, rest...) {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(marshalText(k))
		b.WriteByte(':')
		b.Write(marshalText(o.doc[k]))
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

const (
	nodeServer       = "server"
	kindSubscription = "subscription"
	kindFolder       = "folder"

	noteStale  = "config_stale: in_config and the exits of Directions are about the last build, the settings were changed after it"
	noteLinked = "servers of a subscription with bodies false have no body here: read them at its url, the file may be newer than what the launcher downloaded"
	noteBig    = "a subscription of more than 500 servers has rows only for its servers that are on or in the config, the rest are counted in not_listed: read them at its url"
	noteShort  = "a row has no body here: read a server through the API"
	noteSize   = "the settings did not fit into one message, the servers that are switched off were cut first: "
	noteBodies = noteSize + "some have no body, read them through the API"
	noteRows   = noteSize + "some have no row at all, they are counted in not_listed, read them through the API"
)

// config — the settings as GET /backup/export gives them, with the servers as a
// list of their own: the source text of a server becomes one label and tells the
// model nothing.
func (s *snapshotBuilder) config(full bool) any {
	status, exported := s.runner.read("/backup/export")
	doc, ok := exported.(map[string]any)
	if status != http.StatusOK || !ok {
		return s.labels.mask(map[string]any{"status": status, "body": exported})
	}
	// The export leaves the servers of subscriptions out: they are in the state.
	_, state := s.runner.read("/state/full")
	stateDoc, _ := state.(map[string]any)
	sources, ok := stateDoc["sources"].([]any)
	if !ok {
		sources, _ = doc["sources"].([]any)
	}
	_, listed := s.runner.read("/state/servers?all=1")
	states, stale := nodeStates(listed)

	servers := serverRows(sources, states)
	views := make([]any, len(servers))
	for i := range servers {
		views[i] = servers[i].view
	}
	out := make(map[string]any, len(doc)+3)
	for k, v := range doc {
		out[k] = v
	}
	if list, ok := doc["sources"].([]any); ok {
		out["sources"] = s.withRuleTargets(sourceViews(list, sources, states))
	}
	_, rows := s.runner.read("/state/directions")
	if list := directionViews(doc["directions"], rows); list != nil {
		out["directions"] = list
	}
	out["servers"] = views

	s.labels.openBigLinks(sources) // the export does not tell which are big
	masked, _ := s.labels.mask(out).(map[string]any)
	views, _ = masked["servers"].([]any)
	delete(masked, "servers")
	for i := range servers {
		servers[i].view, _ = views[i].(map[string]any)
	}
	return &configSnapshot{doc: masked, stale: stale, servers: servers, full: full}
}

// withRuleTargets — a folder and a subscription say what to put into the outbound of
// a rule, or the call that makes them one target: a name looked for elsewhere is not
// found, and the assistant goes around through a Direction.
func (s *snapshotBuilder) withRuleTargets(list []any) []any {
	targets := map[string]map[string]any{}
	for path, key := range map[string]string{foldersPath: "folders", subscriptionsPath: "subscriptions"} {
		_, body := s.runner.read(path)
		doc, _ := body.(map[string]any)
		rows, _ := doc[key].([]any)
		for _, v := range rows {
			if row, _ := v.(map[string]any); firstText(row, "id") != "" {
				targets[firstText(row, "id")] = row
			}
		}
	}
	for _, v := range list {
		source, _ := v.(map[string]any)
		row := targets[firstText(source, "id")]
		for _, k := range []string{"rule_target", "make_group"} {
			if value, ok := row[k]; ok {
				source[k] = value
			}
		}
	}
	return list
}

// fit — the fullest form that is not longer than room. Nothing is dropped
// silently: what is left out is named and counted.
func (c *configSnapshot) fit(room int) (any, int) {
	var v any
	size := 0
	for _, form := range c.forms() {
		v = form()
		if size = len(marshalText(v)); size <= room {
			break
		}
	}
	return v, size
}

func (c *configSnapshot) forms() []func() any {
	form := func(f snapshotForm) func() any { return func() any { return c.render(f) } }
	var out []func() any
	if c.full {
		out = append(out,
			form(snapshotForm{bodies: true, offBodies: true, offRows: true, rows: len(c.servers)}),
			form(snapshotForm{bodies: true, offRows: true, rows: len(c.servers), note: noteBodies}),
			form(snapshotForm{bodies: true, rows: len(c.servers), note: noteRows}),
			form(snapshotForm{offRows: true, rows: len(c.servers), note: noteBodies}))
	} else {
		out = append(out, form(snapshotForm{offRows: true, rows: len(c.servers), note: noteShort}))
	}
	for n := len(c.servers); n > 0; n /= 2 {
		out = append(out, form(snapshotForm{rows: n, note: noteRows}))
	}
	return out
}

// snapshotForm — what of the servers goes: bodies — with the bodies, offBodies and
// offRows — of the switched off ones too, rows — not more than so many.
type snapshotForm struct {
	bodies, offBodies, offRows bool
	rows                       int
	note                       string
}

func (c *configSnapshot) render(f snapshotForm) any {
	items, notListed, notes := []any{}, []any{}, []string{}
	without, unlisted, sources := 0, false, map[any]map[string]any{}
	for _, r := range c.servers {
		if r.unlisted || r.off && !f.offRows || len(items) >= f.rows {
			unlisted = unlisted || r.unlisted
			id := r.view["source_id"]
			s := sources[id]
			if s == nil {
				s = map[string]any{"source": r.view["source"], "source_id": id, "count": 0, "enabled": 0}
				sources[id], notListed = s, append(notListed, s)
			}
			s["count"] = s["count"].(int) + 1
			if !r.off {
				s["enabled"] = s["enabled"].(int) + 1
			}
			continue
		}
		if f.bodies && !r.open && (f.offBodies || !r.off) {
			items = append(items, r.view)
			continue
		}
		if !r.open {
			without++
		}
		row := r.view
		if row["body"] != nil {
			row = withoutKeys(row, "body", "record")
		}
		if !c.full && !r.byID {
			row = withoutKeys(row, "source_id")
		}
		items = append(items, row)
	}
	servers := map[string]any{
		"total": len(c.servers), "listed": len(items), "full": c.full && f.note == "", "config_stale": c.stale, "items": items,
	}
	if without > 0 {
		servers["without_body"] = without
	}
	if c.stale == true {
		notes = append(notes, noteStale)
	}
	if len(notListed) > 0 {
		servers["not_listed"] = notListed
	}
	if f.note != "" {
		notes = append(notes, f.note)
	}
	list, _ := c.doc["sources"].([]any)
	for _, v := range list {
		if r, _ := v.(map[string]any); r["bodies"] == false {
			notes = append(notes, noteLinked)
			break
		}
	}
	if unlisted {
		notes = append(notes, noteBig)
	}
	if len(notes) > 0 {
		servers["note"] = strings.Join(notes, "; ")
	}
	doc := withoutKeys(c.doc)
	doc["servers"] = orderedDoc{[]string{"total", "listed", "full", "config_stale", "without_body", "note", "not_listed", "items"}, servers}
	return orderedDoc{[]string{"servers", "directions", "sources"}, doc}
}

// rowState — the state of a server, the same words as in the API.
var rowState = []string{"enabled", "off_by", "in_config", "off_reason", "config_tag", "not_in_config_because"}

type nodeKey struct{ source, kind, tag string }

// nodeStates — the rows of GET /state/servers?all=1; namesakes go in the order of
// the list.
func nodeStates(listed any) (map[nodeKey][]map[string]any, any) {
	doc, _ := listed.(map[string]any)
	list, _ := doc["servers"].([]any)
	out := make(map[nodeKey][]map[string]any, len(list))
	for _, v := range list {
		row, _ := v.(map[string]any)
		k := nodeKey{firstText(row, "folder_id"), firstText(row, "kind"), firstText(row, "tag")}
		out[k] = append(out[k], row)
	}
	return out, doc["config_stale"]
}

// stateOf writes the state of a node into out; it is told by the source itself
// when the list has no such node.
func stateOf(out map[string]any, node, source map[string]any, states map[nodeKey][]map[string]any) {
	id := ""
	if source != nil {
		id = firstText(source, "id")
	}
	if rows := states[nodeKey{id, firstText(node, "kind"), firstText(node, "tag")}]; len(rows) > 0 {
		for _, k := range rowState {
			if v, ok := rows[0][k]; ok {
				out[k] = v
			}
		}
		if len(rows) > 1 {
			states[nodeKey{id, firstText(node, "kind"), firstText(node, "tag")}] = rows[1:]
		}
		return
	}
	out["enabled"] = node["enabled"] != false && (source == nil || source["enabled"] != false)
	out["in_config"] = nil
}

func sourceName(source map[string]any) string {
	name := firstText(source, "name", "tag")
	if meta, ok := source["meta"].(map[string]any); ok && name == "" {
		name = firstText(meta, "profile_title")
	}
	return name
}

// serverRows — the ones switched on, then the others; in each part root servers,
// members of folders, servers of subscriptions.
func serverRows(sources []any, states map[nodeKey][]map[string]any) []serverRow {
	var out []serverRow
	var ranks []int
	names := map[string]int{}
	for _, v := range sources {
		if source, _ := v.(map[string]any); source["nodes"] != nil {
			names[sourceName(source)]++
		}
	}
	add := func(rank int, source map[string]any, v any, open, big bool) {
		if !isServerNode(v) {
			return
		}
		node := v.(map[string]any)
		body := node["body"].(map[string]any)
		name := sourceName(source)
		view := map[string]any{"tag": node["tag"], "type": body["type"], "source": name}
		r := serverRow{view: view, open: open}
		if source != nil {
			view["source_id"] = firstText(source, "id")
			r.byID = name == "" || names[name] > 1
		}
		stateOf(view, node, source, states)
		if r.off = view["enabled"] == false; r.off {
			rank += 3
		}
		r.unlisted = big && r.off && view["in_config"] != true
		if !open && !r.unlisted {
			view["body"] = body
			if more := withoutKeys(node, "kind", "tag", "enabled", "body", "origin"); len(more) > 0 {
				view["record"] = more
			}
		}
		out, ranks = append(out, r), append(ranks, rank)
	}
	for _, v := range sources {
		source, ok := v.(map[string]any)
		if !ok {
			continue
		}
		nodes, ok := source["nodes"].([]any)
		if !ok {
			add(0, nil, source, false, false)
			continue
		}
		rank := 1
		if source["kind"] == kindSubscription {
			rank = 2
		}
		open := isOpenSubscription(source)
		big := !open && isBigSubscription(source)
		for _, n := range nodes {
			add(rank, source, n, open, big)
		}
	}
	sorted := make([]serverRow, 0, len(out))
	for rank := 0; rank < 6; rank++ {
		for i := range out {
			if ranks[i] == rank {
				sorted = append(sorted, out[i])
			}
		}
	}
	return sorted
}

// isOpenSubscription — a subscription of a site from publicHosts with nothing to
// hide in its link: the chat server reads the file by itself.
func isOpenSubscription(source map[string]any) bool {
	link := strings.TrimSpace(firstText(source, "url"))
	return source["kind"] == kindSubscription && isPublic(link) && !hasLogin(link) && len(publicLinkKeys(link)) == 0
}

// bigSubscription — a subscription with more servers than this is a public file
// whatever its site is: its link is open, and only the servers in work go
// (decision of the owner, 25.12.2026).
const bigSubscription = 500

func isServerNode(v any) bool {
	node, _ := v.(map[string]any)
	body, _ := node["body"].(map[string]any)
	return body["type"] != nil && node["kind"] == nodeServer
}

func serverCount(nodes []any) (n int) {
	for _, v := range nodes {
		if isServerNode(v) {
			n++
		}
	}
	return n
}

func isBigSubscription(source map[string]any) bool {
	nodes, _ := source["nodes"].([]any)
	return source["kind"] == kindSubscription && len(nodes) > bigSubscription && serverCount(nodes) > bigSubscription
}

func withoutKeys(m map[string]any, keys ...string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	for _, k := range keys {
		delete(out, k)
	}
	return out
}

func firstText(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, _ := m[k].(string); s != "" {
			return s
		}
	}
	return ""
}

// sourceViews — folders, chains and groups, subscriptions, then what is none of
// them; in each the ones switched on come first. The servers are not here. full —
// the same from the state: it knows the servers of subscriptions and when they
// were downloaded.
func sourceViews(list, full []any, states map[nodeKey][]map[string]any) []any {
	byID := map[string]map[string]any{}
	for _, v := range full {
		if m, _ := v.(map[string]any); firstText(m, "id") != "" {
			byID[firstText(m, "id")] = m
		}
	}
	ranks := map[any]int{kindFolder: 0, "chain": 2, "auto": 2, kindSubscription: 4}
	sorted := make([][]any, 8)
	for _, v := range list {
		r, ok := v.(map[string]any)
		if !ok || isServerNode(v) {
			continue
		}
		rank, ok := ranks[r["kind"]]
		if !ok {
			rank = 6
		}
		r = sourceView(r, nil, states)
		if r["kind"] == kindSubscription {
			known := byID[firstText(r, "id")]
			if known == nil {
				known = v.(map[string]any)
			}
			nodes, _ := known["nodes"].([]any)
			r["servers"] = serverCount(nodes)
			if isOpenSubscription(known) {
				r["bodies"] = false
			}
			if up, ok := known["update_status"].(map[string]any); ok && up["last_success_at"] != nil {
				r["updated_at"] = up["last_success_at"]
			}
		}
		if r["enabled"] == false {
			rank++
		}
		sorted[rank] = append(sorted[rank], r)
	}
	out := make([]any, 0, len(list))
	for _, part := range sorted {
		out = append(out, part...)
	}
	return out
}

// sourceView — a record without the texts it was made from. Of the nodes of a
// folder only its chains, groups and what was not parsed are here.
func sourceView(record, folder map[string]any, states map[nodeKey][]map[string]any) map[string]any {
	out := withoutKeys(record, "nodes")
	if o, ok := record["origin"].(map[string]any); ok {
		out["origin"] = map[string]any{"kind": o["kind"]}
	}
	switch record["kind"] {
	case kindFolder:
		nodes, _ := record["nodes"].([]any)
		out["servers"] = serverCount(nodes)
		rest := []any{}
		for _, n := range nodes {
			if m, ok := n.(map[string]any); ok && !isServerNode(n) {
				rest = append(rest, sourceView(m, record, states))
			}
		}
		if len(rest) > 0 {
			out["nodes"] = rest
		}
	case "chain", "auto", "unsupported", nodeServer:
		stateOf(out, record, folder, states)
	}
	return out
}

// directionViews — the Directions of the export with what GET /state/directions
// knows of them: the exits, where they are from, is it on. nil — there are none.
func directionViews(records, listed any) []any {
	doc, _ := listed.(map[string]any)
	rows, _ := doc["directions"].([]any)
	saved, _ := records.([]any)
	if len(rows) == 0 {
		return saved
	}
	byTag := map[string]map[string]any{}
	for _, v := range saved {
		if m, _ := v.(map[string]any); m != nil {
			byTag[firstText(m, "tag")] = m
		}
	}
	var on, off []any
	for _, v := range rows {
		row, _ := v.(map[string]any)
		out := withoutKeys(row)
		for k, v := range byTag[firstText(row, "tag")] {
			if _, known := out[k]; !known {
				out[k] = v
			}
		}
		if out["enabled"] == false {
			off = append(off, out)
		} else {
			on = append(on, out)
		}
	}
	return append(on, off...)
}
