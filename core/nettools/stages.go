// File stages.go — чтение этапов проверки соединения ядра (SPEC 139
// sing-box-lx): на каком шаге сломалось и куда пошло.
package nettools

import (
	"strings"

	"singbox-launcher/core/services"
)

// NoSiteAnswer — путь не оборвался, а ответа сайта нет.
const NoSiteAnswer = "the site sent no answer"

// stageClassOf — вид этапа ядра (SPEC 139 sing-box-lx) → класс. tls, quic и
// reality ядро пишет для соединения с сервером узла, TLS сайта — target_tls.
func stageClassOf(kind string) string {
	switch kind {
	case "app_dns", "lookup", "dns", "dns_member", "dns_rules":
		return StageDNS
	case "route", "group":
		return StageRoute
	case "detour", "chain", "node", "wake", "wg_handshake", "auth", "quic", "masque",
		"transport", "transport_response", "xhttp", "reality", "tls", "proxy_header":
		return StageTunnel
	case "target_tls":
		return StageTLS
	case "first_byte", "http":
		return StageHTTP
	}
	return StageConnect
}

// FailedStage — класс этапа-первопричины. Сбой внутри DNS-этапа (соединение
// с DNS-сервером) — это DNS, а не выход: тогда второй ответ — тег сервера.
func FailedStage(stages map[uint32]services.ConnectionTestStage, root uint32) (class, dnsServer string) {
	st, ok := stages[root]
	if !ok {
		return StageConnect, ""
	}
	seen := map[uint32]bool{}
	for cur, ok := st, true; ok && !seen[cur.ID]; cur, ok = stages[cur.Parent] {
		seen[cur.ID] = true
		if stageClassOf(cur.Kind) == StageDNS {
			if cur.Kind == "dns" {
				dnsServer = cur.Subject
			}
			return StageDNS, dnsServer
		}
	}
	return stageClassOf(st.Kind), ""
}

// RouteOf — куда пошло соединение: решение правил (корневой этап route) или
// заданный outbound, дальше — выбор вложенных групп.
func RouteOf(stages []services.ConnectionTestStage, outbound string) RouteView {
	direction := outbound
	if direction == "" {
		route := decidingRoute(stages)
		if route == nil {
			return RouteView{}
		}
		direction = routeOutbound(*route)
		blocked := strings.HasPrefix(route.Attrs["action"], "reject") || route.Attrs["outbound_type"] == "block"
		direct := !blocked && (route.Attrs["outbound_type"] == "direct" || direction == "direct-out")
		if blocked || direct || direction == "" {
			return RouteView{Direct: direct, Blocked: blocked}
		}
	}
	exit := direction
	seen := map[string]bool{}
	for !seen[exit] {
		seen[exit] = true
		for _, st := range stages {
			if st.Kind == "group" && st.Subject == exit && st.Attrs["selected"] != "" {
				exit = st.Attrs["selected"]
				break
			}
		}
	}
	if exit == direction {
		// Групп по пути нет: выход называет первый этап dial.
		for _, st := range stages {
			if st.Kind == "dial" && st.Subject != "" {
				exit = st.Subject
				break
			}
		}
	}
	if exit == direction {
		exit = ""
	}
	return RouteView{Direction: direction, Exit: exit}
}

// routeOutbound — куда ведёт решение. У UDP ядро называет его только в действии:
// route(node-b).
func routeOutbound(route services.ConnectionTestStage) string {
	if tag := route.Attrs["outbound"]; tag != "" {
		return tag
	}
	action := route.Attrs["action"]
	if strings.HasPrefix(action, "route(") && strings.HasSuffix(action, ")") {
		tag := action[len("route(") : len(action)-1]
		if i := strings.IndexByte(tag, ','); i >= 0 { // route(tag,option)
			tag = tag[:i]
		}
		return tag
	}
	return ""
}

// decidingRoute — этап с решением правил. Вложенные route — соединения detour и
// DNS по пути, не итог.
func decidingRoute(stages []services.ConnectionTestStage) *services.ConnectionTestStage {
	var route *services.ConnectionTestStage
	for i := range stages {
		if stages[i].Kind != "route" {
			continue
		}
		if stages[i].Parent == 0 || stages[i].Parent == stages[i].ID {
			return &stages[i]
		}
		if route == nil {
			route = &stages[i]
		}
	}
	return route
}
