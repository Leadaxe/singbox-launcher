// File diagnostics_dns.go — страница «DNS and WHOIS» окна Diagnostics: ответы
// системы, ядра и выбранного сервера рядом, признаки подмены, владелец.
package ui

import (
	"context"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/nettools"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/components"
)

// dnsServers — готовые серверы поля; свой вписывается.
var dnsServers = []string{nettools.DefaultDNSServer, "https://dns.google/dns-query", "https://dns.quad9.net/dns-query", "https://common.dot.dns.yandex.net/dns-query", "8.8.8.8", "77.88.8.8"}

func newDNSPage(w *diagWindow) diagPage {
	wheel := components.NewWheelThrough()
	errL, dns, whois := diagErrorLabel(), newDiagSlot(), newDiagSlot()
	server := widget.NewSelectEntry(dnsServers)
	server.SetText(nettools.DefaultDNSServer)
	var entry *widget.Entry
	var run *widget.Button
	var stop context.CancelFunc
	closed := false
	fail := func(text string) {
		dns.show()
		whois.show()
		setDiagError(errL, text)
	}
	look := func() {
		if stop != nil {
			return
		}
		target, ok := diagTarget(entry.Text, errL)
		if !ok {
			dns.show()
			whois.show()
			return
		}
		text := strings.TrimSpace(server.Text)
		if text == "" {
			text = nettools.DefaultDNSServer
			server.SetText(text)
		}
		srv, err := nettools.ParseDNSServer(text)
		if err != nil {
			fail(locale.T("The DNS server is https://…, tls://name, an IP or IP:port"))
			return
		}
		check, err := w.dnsCheck(target, srv)
		if err != nil {
			fail(locale.T("A machine asks only DNS servers of the form https://…"))
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		stop = cancel
		run.SetText(locale.T("Asking…"))
		run.Disable()
		dns.show(diagVerdict(locale.T("Asking DNS…"), widget.MediumImportance))
		whois.show(fynewidget.NewSettingsBlock(locale.T("Who owns it"), fynewidget.NewSettingsRow(locale.T("Asking the registry…"), "", nil)))
		var both sync.WaitGroup
		both.Add(2)
		go func() {
			defer both.Done()
			defer srv.Close()
			r := check.Run(ctx)
			fyne.Do(func() {
				if !closed {
					dns.show(dnsResult(r, func() { dns.Refresh() })...)
				}
			})
		}()
		go func() {
			defer both.Done()
			r := nettools.Whois{}.Run(ctx, target)
			fyne.Do(func() {
				if !closed {
					whois.show(whoisResult(r)...)
				}
			})
		}()
		go func() {
			both.Wait()
			cancel()
			fyne.Do(func() {
				stop = nil
				if !closed {
					run.SetText(locale.T("Look up"))
					run.Enable()
				}
			})
		}()
	}
	run = diagMainButton(locale.T("Look up"), look)
	var sync func()
	entry, sync = w.newSiteEntry(look)
	server.OnSubmitted = func(string) { look() }
	note := diagnosticsCaption("")
	tell := func() { setDiagNote(note, w.dnsNote()) }
	tell()
	return diagPage{
		content: diagPageBody(wheel,
			fynewidget.NewSettingsBlock("",
				diagField(wheel, locale.T("Site or IP"), entry),
				diagField(wheel, locale.T("DNS server to compare with"), server)),
			diagLeft(run), errL, dns.Container, whois.Container, note),
		shown:      func() { sync(); tell() },
		vpnChanged: tell,
		stop: func() {
			closed = true
			if stop != nil {
				stop()
			}
		},
	}
}

// dnsNote — кто получит имя.
func (w *diagWindow) dnsNote() string {
	past := w.pastVPN()
	_, state := w.core()
	switch {
	case w.remote() && past.All:
		return locale.T("The name goes to the DNS of the machine's core, to the chosen server and, from this computer past the VPN, to the registry of its zone: your provider may see it.")
	case w.remote():
		return locale.T("The name goes to the DNS of the machine's core, to the chosen server and, from this computer, to the registry of its zone.")
	case past.SystemDNS && state == diagCoreReady:
		return locale.T("The name also goes past the VPN, to the DNS of your network: your provider will see it. The DNS of the VPN, the chosen server and the registry of its zone get it too.")
	case past.SystemDNS:
		return locale.T("The name goes past the VPN to the DNS of your network: your provider will see it. The chosen server and the registry of its zone get it too.")
	case state == diagCoreOff:
		return locale.T("The name goes to the DNS of your network, to the chosen server and to the registry of its zone.")
	}
	return locale.T("The name goes to the DNS of the VPN, to the chosen server and to the registry of its zone.")
}

// dnsCheck — кого спросить у этого ядра.
func (w *diagWindow) dnsCheck(target nettools.Target, srv *nettools.DNSServer) (nettools.DNSCheck, error) {
	check := nettools.DNSCheck{Target: target, Server: srv, ServerText: srv.Text, ServerPlain: srv.Plain}
	tr, state := w.core()
	src, ok := tr.(services.ConnectionProbeSource)
	switch {
	case state == diagCoreOff:
		check.CoreOutcome = nettools.OutcomeVPNOff
	case state == diagCoreGone:
		check.CoreOutcome, check.CoreError = nettools.OutcomeFailed, locale.T("The machine's core does not answer.")
	case !ok:
		check.CoreOutcome = nettools.OutcomeUnsupported
	default:
		check.Core = nettools.CoreDNS(src)
	}
	if w.remote() {
		check.NoSystem = locale.T("The system of another machine cannot be asked")
		if !ok || state != diagCoreReady {
			check.Server = nettools.NoDNS(check.CoreError)
			return check, nil
		}
		via, err := nettools.NewCoreDoH(src, srv)
		if err != nil {
			return check, err
		}
		check.Server = via
		return check, nil
	}
	past := w.pastVPN()
	check.VPNTakesDNS, check.SystemPast = state != diagCoreOff && !past.All, past.SystemDNS
	return check, nil
}

func dnsResult(r nettools.DNSReport, changed func()) []fyne.CanvasObject {
	var out []fyne.CanvasObject
	note := ""
	missing, empty := dnsNothingFound(r)
	switch {
	case missing:
		out = append(out, diagVerdict(locale.T("No server found this name"), widget.DangerImportance))
	case empty:
		out = append(out, diagVerdict(locale.T("No server has records of this name"), widget.MediumImportance))
	case r.Verdict == nettools.VerdictSame:
		out = append(out, diagVerdict(locale.T("The answers are the same"), widget.SuccessImportance))
	case r.Verdict == nettools.VerdictDifferent:
		out = append(out, diagVerdict(locale.T("The answers differ"), widget.MediumImportance))
		note = locale.T("Usual for big sites: their addresses change. This is not a sign of a replaced answer.")
	case r.Verdict == nettools.VerdictSuspicious:
		out = append(out, diagVerdict(locale.T("Looks like a replaced answer"), widget.DangerImportance))
	default:
		out = append(out, diagVerdict(locale.T("Nothing to compare"), widget.MediumImportance))
	}
	if note != "" {
		out = append(out, diagnosticsCaption(note))
	}
	for _, s := range r.Signs {
		l := widget.NewLabel(dnsSignText(s))
		l.Wrapping = fyne.TextWrapWord
		if s.Code != nettools.SignFakeIP {
			l.Importance = widget.DangerImportance
		}
		out = append(out, l)
	}
	var rows []fyne.CanvasObject
	for _, a := range r.Answers {
		rows = append(rows, dnsAnswerRows(a, changed)...)
	}
	return append(out, fynewidget.NewSettingsBlock("", rows...))
}

// dnsNothingFound — ни у кого из ответивших нет ни одной записи: missing — имени
// не существует, empty — имя есть, записей нет.
func dnsNothingFound(r nettools.DNSReport) (missing, empty bool) {
	for _, a := range r.Answers {
		switch {
		case len(a.Records) > 0:
			return false, false
		case diagErrorText(a.Error) == locale.T("name not found"):
			missing = true
		case a.Outcome == nettools.OutcomeOK:
			empty = true
		}
	}
	return missing, empty && !missing
}

func dnsSignText(s nettools.DNSSign) string {
	switch s.Code {
	case nettools.SignPrivate:
		return locale.Tf("%s is an address of a private network, a site cannot be there", s.Address)
	case nettools.SignStub:
		return locale.Tf("%s is a stub, a site cannot be there", s.Address)
	case nettools.SignCertificate:
		return locale.Tf("%s answers with a certificate of another site", s.Address)
	}
	return locale.Tf("%s is given to programs by the core (FakeIP), this is not a replaced answer", s.Address)
}

// dnsAnswerRows — источник строкой, под ней все записи; их сворачивает кнопка.
func dnsAnswerRows(a nettools.DNSAnswer, changed func()) []fyne.CanvasObject {
	name := locale.T("Chosen server")
	switch a.Source {
	case nettools.SourceSystem:
		name = locale.T("Network of the computer, without the VPN")
		if a.Intercepted {
			name = locale.T("What the system gets")
		}
	case nettools.SourceCore:
		name = locale.T("What programs get through the VPN")
	}
	if a.Outcome != nettools.OutcomeOK {
		return []fyne.CanvasObject{fynewidget.NewSettingsRow(name, dnsOutcomeText(a), nil)}
	}
	short := locale.T("No records")
	for _, r := range a.Records {
		if r.Type == "A" || r.Type == "AAAA" || r.Type == "PTR" {
			short = r.Value
			break
		}
		short = r.Type + " " + r.Value
	}
	if a.Server != nil {
		short += " · " + *a.Server
	}
	// Тип и срок — строкой над значениями: рядом со значением срок рвался бы
	// переносом посередине.
	var lines []string
	last := ""
	for _, r := range a.Records {
		head := r.Type
		if r.TTL != nil {
			head += "  " + locale.Tf("keep for %d s", *r.TTL)
		}
		if head != last {
			if last != "" {
				lines = append(lines, "")
			}
			lines, last = append(lines, head), head
		}
		lines = append(lines, r.Value)
	}
	if len(lines) > 0 && len(a.Empty)+len(a.Failed) > 0 {
		lines = append(lines, "")
	}
	if len(a.Empty) > 0 {
		lines = append(lines, locale.Tf("No records: %s", strings.Join(a.Empty, ", ")))
	}
	for _, f := range a.Failed {
		lines = append(lines, f.Type+"  "+diagErrorText(f.Error))
	}
	list := monoLabel(strings.Join(lines, "\n"))
	list.Wrapping = fyne.TextWrapWord
	records := fynewidget.SettingsContent(list)
	records.Hide()
	var toggle *widget.Button
	icon := func() fyne.Resource {
		if records.Visible() {
			return icons.ChevronUp
		}
		return icons.ChevronDown
	}
	toggle = widget.NewButtonWithIcon("", icon(), nil)
	toggle.Importance = widget.LowImportance
	flip := func() {
		if records.Visible() {
			records.Hide()
		} else {
			records.Show()
		}
		toggle.SetIcon(icon())
		changed()
	}
	toggle.OnTapped = flip
	row := fynewidget.NewSettingsRow(name, short, toggle)
	row.OnTapped = flip
	rows := []fyne.CanvasObject{row}
	if a.Intercepted {
		row.SetNote(short + "\n" + locale.T("With the VPN on, the core takes over requests to port 53: the answer may be its own."))
	}
	return append(rows, records)
}

func dnsOutcomeText(a nettools.DNSAnswer) string {
	switch a.Outcome {
	case nettools.OutcomeVPNOff:
		return locale.T("Start the VPN to see it")
	case nettools.OutcomeUnsupported:
		if a.Source == nettools.SourceCore && a.Error == "" {
			return locale.T("In the classic mode the core does not tell its answer")
		}
	case nettools.OutcomeBusy:
		return locale.T("Too many checks at once, try again")
	case nettools.OutcomeTimeout:
		return locale.T("No answer in time")
	}
	if a.Error == "" {
		return locale.T("No answer")
	}
	return diagErrorLine(a.Error)
}

func whoisResult(w nettools.WhoisReport) []fyne.CanvasObject {
	title := locale.T("Who owns it")
	if w.Outcome != nettools.OutcomeOK {
		return []fyne.CanvasObject{fynewidget.NewSettingsBlock(title, fynewidget.NewSettingsRow(locale.T("The registry did not answer"), diagErrorLine(w.Error), nil))}
	}
	var rows []fyne.CanvasObject
	add := func(name string, value *string) {
		if value != nil && *value != "" {
			l := widget.NewLabel(*value)
			l.Selectable = true
			rows = append(rows, fynewidget.NewSettingsRow(name, "", l))
		}
	}
	if d := w.WhoisDomain; d != nil {
		if d.Registered != nil && !*d.Registered {
			rows = append(rows, fynewidget.NewSettingsRow(w.Target, locale.T("Not registered: nobody owns it"), nil))
		} else {
			owner := w.Owner
			if owner == nil {
				hidden := locale.T("Hidden by the registry")
				owner = &hidden
			}
			add(locale.T("Domain"), &w.Target)
			add(locale.T("Owner"), owner)
			add(locale.T("Registrar"), d.Registrar)
			add(locale.T("Created on"), d.Created)
			add(locale.T("Updated on"), d.Updated)
			add(locale.T("Expires on"), d.Expires)
			if len(d.NameServers) > 0 {
				servers := strings.Join(d.NameServers, "\n")
				add(locale.T("Name servers"), &servers)
			}
		}
	}
	if n := w.WhoisNetwork; n != nil {
		add(locale.T("Owner"), w.Owner)
		add(locale.T("Network"), n.Network)
		add(locale.T("Range"), n.Range)
		add(locale.T("Country"), n.Country)
	}
	return []fyne.CanvasObject{fynewidget.NewSettingsBlock(title, rows...), diagnosticsCaption(locale.Tf("Answered by %s", w.Server))}
}
