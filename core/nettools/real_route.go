package nettools

import (
	"sort"

	"singbox-launcher/core/services"
)

// RealRoute corrects the way the core named before the connection by the stages of
// the connection itself. differs — another rule or another Direction: then the
// answer is that of the connection. Another server of the same group is not a
// difference, a balancer does so: only the path becomes the real one. No route in
// the stages — said stays as it is.
func RealRoute(said RouteReport, stages map[uint32]services.ConnectionTestStage, core services.ProxyTransport, types map[string]string) (way RouteReport, differs bool) {
	list := make([]services.ConnectionTestStage, 0, len(stages))
	for _, st := range stages {
		list = append(list, st)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	if decidingRoute(list) == nil {
		return said, false
	}
	got := routeOfStages(emptyRoute(), list, "", services.GroupLookup(core), core)
	if view := RouteOf(list, ""); view.Exit != "" && len(got.Path) > 0 {
		// The group could have chosen another server since.
		got.Route.Exit = view.Exit
		if last := &got.Path[len(got.Path)-1]; last.Tag != view.Exit && !contains(tagsOf(got.Path), view.Exit) {
			*last = PathStep{Tag: view.Exit}
		}
	}
	nameTypes(got.Path, types)
	if said.Route != nil && said.Rule != nil && sameRule(*said.Rule, *got.Rule) && said.Route.Direction == got.Route.Direction &&
		said.Route.Direct == got.Route.Direct && said.Route.Blocked == got.Route.Blocked {
		way = said
		way.Route, way.Path = got.Route, got.Path
		return way, false
	}
	if got.DNS = DNSOfStages(stages); len(got.DNS.Addresses) == 0 {
		got.DNS = said.DNS
	}
	return got, said.Route != nil
}

// DNSOfStages — what the DNS queries of the program in the stages gave.
func DNSOfStages(stages map[uint32]services.ConnectionTestStage) RouteDNS {
	list := make([]services.ConnectionTestStage, 0, len(stages))
	for _, st := range stages {
		list = append(list, st)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return routeDNS(list)
}

func sameRule(a, b RouteRule) bool {
	if a.Final || b.Final {
		return a.Final == b.Final
	}
	if a.Index != nil && b.Index != nil {
		return *a.Index == *b.Index
	}
	return a.Text != nil && b.Text != nil && *a.Text == *b.Text
}

func tagsOf(path []PathStep) []string {
	out := make([]string, 0, len(path))
	for _, s := range path {
		out = append(out, s.Tag)
	}
	return out
}

func nameTypes(path []PathStep, types map[string]string) {
	for i := range path {
		if path[i].Type == "" {
			path[i].Type = types[path[i].Tag]
		}
	}
}
