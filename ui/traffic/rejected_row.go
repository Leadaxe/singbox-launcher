package traffic

import (
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/locale"
	tprof "singbox-launcher/internal/traffic"
)

// Строка и карточка отказа правила reject (SPEC 216).

// rejectedRule — правило, чьи отказы показывает лента. Опознаётся по номеру:
// текст правила маршрута и правила DNS бывает дословно одинаков.
type rejectedRule struct {
	Set   bool
	IsDNS bool
	Index int
}

func (r rejectedRule) matches(e tprof.TrafficEvent) bool {
	return e.Rejected != nil && e.Rejected.IsDNS == r.IsDNS && e.Rejected.RuleIndex == r.Index
}

// isRejectRule — действие правила «reject» или «reject(drop)».
func isRejectRule(r services.RuleStat) bool {
	return !r.IsFinal() && strings.HasPrefix(r.Action, "reject")
}

// formatRejectedRow — «19:24:31  Rejected TCP  doubleclick.net:443  ×36».
func formatRejectedRow(e tprof.TrafficEvent) string {
	line := rejectedTime(e.TS, "01-02") + "  " + rejectedKind(e) + "  " + rejectedTarget(e)
	if e.Rejected.Count > 1 {
		line += fmt.Sprintf("  ×%d", e.Rejected.Count)
	}
	return line
}

// rejectedTime — время, а у прошлых дней и дата: ядро держит отказы с
// запуска, и среди них бывают вчерашние.
func rejectedTime(t time.Time, dateFormat string) string {
	now := time.Now()
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04:05")
	}
	return t.Format(dateFormat + " 15:04:05")
}

func rejectedKind(e tprof.TrafficEvent) string {
	switch e.Network {
	case "tcp":
		return locale.T("Rejected TCP")
	case "udp":
		return locale.T("Rejected UDP")
	case "icmp":
		return locale.T("Rejected ICMP")
	case tprof.NetworkDNS:
		return locale.T("Rejected DNS")
	}
	return locale.T("Rejected") + " " + strings.ToUpper(e.Network)
}

// rejectedTarget — «имя:порт», у DNS «имя тип». Порта у ping нет.
func rejectedTarget(e tprof.TrafficEvent) string {
	host := e.Domain
	if host == "" {
		host = e.IP
	}
	if e.Rejected.IsDNS {
		return host + " " + dnsTypeName(e.Rejected.QueryType)
	}
	if e.Port == 0 {
		return host
	}
	return fmt.Sprintf("%s:%d", host, e.Port)
}

// dnsTypeName — имена типов, которые запрашивают приложения; прочие по
// RFC 3597.
func dnsTypeName(t uint32) string {
	names := map[uint32]string{
		1: "A", 2: "NS", 5: "CNAME", 6: "SOA", 12: "PTR", 15: "MX", 16: "TXT",
		28: "AAAA", 33: "SRV", 64: "SVCB", 65: "HTTPS", 255: "ANY",
	}
	if n, ok := names[t]; ok {
		return n
	}
	return fmt.Sprintf("TYPE%d", t)
}

// formatRejectedDetail — карточка отказа.
func formatRejectedDetail(e tprof.TrafficEvent) string {
	var b strings.Builder
	r := e.Rejected
	fmt.Fprintf(&b, "Kind:        %s (%s)\n", locale.T("Rejected"), strings.ToUpper(e.Network))
	fmt.Fprintf(&b, "Count:       %d\n", r.Count)
	fmt.Fprintf(&b, "First:       %s\n", rejectedTime(r.FirstAt, "2006-01-02"))
	fmt.Fprintf(&b, "Last:        %s\n\n", rejectedTime(r.LastAt, "2006-01-02"))

	if e.ProcessPath != "" {
		fmt.Fprintf(&b, "Process:     %s\n             %s\n", e.ProcessName, e.ProcessPath)
	}
	if e.Domain != "" && e.Domain != e.IP {
		fmt.Fprintf(&b, "Domain:      %s\n", e.Domain)
	}
	if e.IP != "" {
		fmt.Fprintf(&b, "IP:          %s\n", e.IP)
	}
	if e.Port != 0 {
		fmt.Fprintf(&b, "Port:        %d\n", e.Port)
	}
	if r.IsDNS {
		fmt.Fprintf(&b, "Query:       %s\n", dnsTypeName(r.QueryType))
	}
	if e.SourceAddr != "" {
		fmt.Fprintf(&b, "Client:      %s\n", e.SourceAddr)
	}
	fmt.Fprintf(&b, "Rule:        #%d  %s\n", r.RuleIndex, e.Rule)
	result := locale.T("connection rejected")
	if r.Dropped {
		result = locale.T("dropped without an answer")
	}
	fmt.Fprintf(&b, "Result:      %s\n", result)
	return b.String()
}

// setLiveRow заполняет строку newLiveRow: текст события, выход и байты, а у
// отказа вместо них — правило.
func setLiveRow(row *liveRow, line string, e tprof.TrafficEvent) {
	row.text.SetMarked(line)
	if e.Kind == tprof.EventRejected {
		row.rule.SetText(locale.Tf("rule: %s", e.Rule))
		row.outbound.SetText("")
		row.up.SetText("")
		row.down.SetText("")
		return
	}
	row.rule.SetText("")
	row.outbound.SetText(eventOutbound(e))
	// Байты есть только у событий закрытия: у открытия их ещё нет, и
	// «0 B» там читалось бы как «ничего не передано».
	if e.UpBytes > 0 || e.DownBytes > 0 {
		row.up.SetText(formatBytes(e.UpBytes))
		row.down.SetText(formatBytes(e.DownBytes))
	} else {
		row.up.SetText("")
		row.down.SetText("")
	}
}

// clear — пустая строка: список короче, чем его видел Fyne.
func (r *liveRow) clear() {
	r.text.Set(nil, "")
	for _, l := range []*widget.Label{r.outbound, r.up, r.down, r.rule} {
		l.SetText("")
	}
}
