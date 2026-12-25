package aichat

import (
	"net/http"
	"runtime"

	"singbox-launcher/internal/debuglog"
)

const (
	// fullServers — up to this number servers leave in full, more — as a short
	// list.
	fullServers = 50
	// listedServers — the limit of the short list; the model finds the rest
	// through the API.
	listedServers = 200
)

// Host — what the launcher tells the chat about itself. Filled by the wiring.
type Host struct {
	// Version — of the launcher, as built.
	Version string
	// Device — facts for the `device` kind besides the system and the versions:
	// the core version, how the core is run.
	Device func() map[string]any
	// VPNOn — is the core running.
	VPNOn func() bool
	// Machines — the other machines from the list kept on the disk, no network.
	Machines func() ([]Machine, error)
	// Locale — the interface language.
	Locale func() string
	// Path — by what way a request of the launcher to this address goes now.
	Path func(address string) PathKind
}

// PathKind — the way of a request of the launcher itself.
type PathKind string

const (
	PathVPN     PathKind = "vpn"     // the VPN is on and takes the traffic of programs (TUN)
	PathProxy   PathKind = "proxy"   // through the proxy set for programs in the system environment
	PathOutside PathKind = "outside" // the VPN is on without TUN: past it
	PathDirect  PathKind = "direct"  // the VPN is on, a routing rule sends the request past it
	PathServer  PathKind = "server"  // the L×Box server asks the service
	PathVPNOff  PathKind = "vpn_off" // the VPN is off
	PathUnknown PathKind = "unknown" // the VPN is on, more is not known
)

func (h Host) path(address string) PathKind {
	if h.Path == nil {
		return PathUnknown
	}
	return h.Path(address)
}

// Machine — another machine of the Remote tab. Its address and keys are not
// here.
type Machine struct {
	ID   string
	Name string // given by the person
	OS   string // GOOS; "" — not known
}

// machineList — the machines for the envelope of a step; nil — unknown.
func machineList(host Host, labels *secretLabels) *[]any {
	if host.Machines == nil {
		return nil
	}
	list, err := host.Machines()
	if err != nil {
		debuglog.WarnLog("aichat: machines: %v", err)
		return nil
	}
	out := make([]any, 0, len(list))
	for _, m := range list {
		out = append(out, labels.mask(map[string]any{"id": m.ID, "name": m.Name, "os": systemName(m.OS)}))
	}
	return &out
}

// snapshotBuilder makes the `data` event: a field per kind. Keys are replaced
// by labels everywhere except the journals, which leave as they are.
type snapshotBuilder struct {
	labels  *secretLabels
	collect func()
	runner  *batchRunner
	host    Host
}

func (s *snapshotBuilder) build(kinds []DataKind) map[string]any {
	s.collect()
	out := map[string]any{}
	for _, k := range kinds {
		switch k {
		case KindLogs:
			out[string(k)] = s.logs()
		case KindConfig:
			out[string(k)] = s.labels.mask(s.config())
		case KindDevice:
			out[string(k)] = s.labels.mask(s.device())
		case KindNetwork:
			out[string(k)] = s.labels.mask(networkData(networkFacts(readInterfaces(), readSystemDNS(), s.host.VPNOn())))
		}
	}
	return out
}

// networkData brings the facts to the form of a decoded document: mask walks
// only []any and map[string]any.
func networkData(v map[string]any) any {
	doc, err := decodeJSON(marshalText(v))
	if err != nil {
		return nil
	}
	return doc
}

func (s *snapshotBuilder) logs() any {
	out := map[string]any{}
	for _, source := range []string{"launcher", "core"} {
		_, out[source] = s.runner.read("/logs?source=" + source + "&level=error,warning")
	}
	return out
}

func (s *snapshotBuilder) device() map[string]any {
	out := map[string]any{"os": platformName(), "arch": runtime.GOARCH, "launcher_version": s.host.Version}
	for k, v := range s.host.Device() {
		out[k] = v
	}
	return out
}

// config — the settings as GET /backup/export gives them. The source text of a
// server becomes one label and tells the model nothing, so the servers go as a
// list of node bodies of their own.
func (s *snapshotBuilder) config() any {
	status, exported := s.runner.read("/backup/export")
	doc, ok := exported.(map[string]any)
	if status != http.StatusOK || !ok {
		return map[string]any{"status": status, "body": exported}
	}
	// The export leaves the servers of subscriptions out: they are in the state.
	_, full := s.runner.read("/state/full")
	state, _ := full.(map[string]any)
	sources, ok := state["sources"].([]any)
	if !ok {
		sources, _ = doc["sources"].([]any)
	}
	servers := serverList(sources)
	inFull := len(servers) <= fullServers
	listed := servers
	if !inFull && len(listed) > listedServers {
		listed = listed[:listedServers]
	}
	items := make([]any, 0, len(listed))
	for _, n := range listed {
		items = append(items, n.view(inFull))
	}
	out := make(map[string]any, len(doc)+1)
	for k, v := range doc {
		out[k] = v
	}
	if list, ok := doc["sources"].([]any); ok {
		views := make([]any, len(list))
		for i, r := range list {
			views[i] = sourceView(r, inFull)
		}
		out["sources"] = views
	}
	out["servers"] = map[string]any{
		"total": len(servers), "listed": len(items), "full": inFull, "items": items,
	}
	return out
}

type serverRecord struct {
	source, sourceID string
	node, body       map[string]any
}

func serverList(sources []any) []serverRecord {
	var out []serverRecord
	add := func(name, id string, v any) {
		node, _ := v.(map[string]any)
		if body, ok := node["body"].(map[string]any); ok && body["type"] != nil && node["kind"] == "server" {
			out = append(out, serverRecord{source: name, sourceID: id, node: node, body: body})
		}
	}
	for _, s := range sources {
		source, ok := s.(map[string]any)
		if !ok {
			continue
		}
		nodes, ok := source["nodes"].([]any)
		if !ok {
			add("", "", source)
			continue
		}
		name := firstText(source, "name", "tag")
		if name == "" {
			if meta, ok := source["meta"].(map[string]any); ok {
				name = firstText(meta, "profile_title")
			}
		}
		id, _ := source["id"].(string)
		for _, n := range nodes {
			add(name, id, n)
		}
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

func (r serverRecord) view(full bool) map[string]any {
	out := map[string]any{}
	if full {
		for k, v := range r.body {
			out[k] = v
		}
	} else {
		out["type"] = r.body["type"]
		if v := r.body["server"]; v != nil {
			out["server"] = v
		}
	}
	out["tag"] = r.node["tag"]
	if r.source != "" {
		out["source"], out["source_id"] = r.source, r.sourceID
	}
	return out
}

// sourceView — the record of a source without the text and the bodies of its
// nodes: they are in `servers`. A chain and a group have no server body.
func sourceView(record any, full bool) any {
	r, ok := record.(map[string]any)
	if !ok {
		return record
	}
	if kind := r["kind"]; kind != "server" && kind != "folder" && kind != "subscription" && kind != "unsupported" {
		return record
	}
	out := map[string]any{}
	for k, v := range r {
		switch k {
		case "origin":
			if o, ok := v.(map[string]any); ok {
				out[k] = map[string]any{"kind": o["kind"]}
			}
		case "body":
		case "nodes":
			nodes, _ := v.([]any)
			out["nodes_count"] = len(nodes)
			if full {
				list := make([]any, len(nodes))
				for i, n := range nodes {
					list[i] = sourceView(n, true)
				}
				out[k] = list
			}
		default:
			out[k] = v
		}
	}
	return out
}

// platformName — the system as the chat server calls it.
func platformName() string {
	return systemName(runtime.GOOS)
}

func systemName(goos string) string {
	if goos == "darwin" {
		return "macos"
	}
	return goos
}
