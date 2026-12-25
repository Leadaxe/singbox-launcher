// File servers_openconnect_certfix.go — блок ошибки сертификата во вкладке
// Network узла OpenConnect (SPEC 196 §2–§3): класс ошибки, причина,
// сертификат и кнопки решения. Сертификат снимается рукопожатием из
// процесса лаунчера (certpin.FetchChain, как Fetch from server SPEC 194).
// Адрес сервера и сертификаты в журнал не пишутся.
package ui

import (
	"context"
	"crypto/x509"
	"errors"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/certpin"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// certFixMaxNames — сколько кнопок «Use name …» показывать.
const certFixMaxNames = 3

// openConnectCertErrorTitle — короткий класс ошибки (строка узла и
// заголовок блока); "" — текст не про сертификат.
func openConnectCertErrorTitle(c certpin.Class) string {
	switch c {
	case certpin.ClassIncompleteChain:
		return locale.T("Certificate chain incomplete")
	case certpin.ClassMissingRoot:
		return locale.T("Root certificate missing on the core's machine")
	case certpin.ClassSelfSigned:
		return locale.T("Self-signed certificate")
	case certpin.ClassPrivateCA:
		return locale.T("Certificate from a private authority")
	case certpin.ClassExpired:
		return locale.T("Certificate expired")
	case certpin.ClassNameMismatch:
		return locale.T("Certificate name mismatch")
	case certpin.ClassPinMismatch:
		return locale.T("Server certificate changed")
	case certpin.ClassUnknownAuthority:
		return locale.T("Untrusted server certificate")
	case certpin.ClassOther:
		return locale.T("Certificate check failed")
	}
	return ""
}

func certName(c *x509.Certificate, issuer bool) string {
	if c == nil {
		return ""
	}
	if issuer {
		if c.Issuer.CommonName != "" {
			return c.Issuer.CommonName
		}
		return c.Issuer.String()
	}
	if c.Subject.CommonName != "" {
		return c.Subject.CommonName
	}
	return c.Subject.String()
}

func openConnectCertErrorCause(d certpin.Diagnosis) string {
	switch d.Class {
	case certpin.ClassIncompleteChain:
		return locale.Tf("The server did not send the intermediate certificate (%s). Browsers fetch it themselves; the VPN core does not. The proper fix is on the server; on this side the node can trust the intermediate certificate explicitly.", certName(d.Trust, false))
	case certpin.ClassMissingRoot:
		return locale.Tf("The server sends a complete chain and this computer trusts it, but the core's machine does not have the root certificate (%s).", certName(d.Trust, false))
	case certpin.ClassSelfSigned:
		return locale.T("The server certificate is signed by itself, not by a certificate authority.")
	case certpin.ClassPrivateCA:
		return locale.Tf("The certificate is issued by %s, which is not a public certificate authority.", certName(d.Trust, false))
	case certpin.ClassExpired:
		return locale.T("The server certificate is outside its validity period. This has to be fixed on the server.")
	case certpin.ClassNameMismatch:
		return locale.T("The certificate is issued for other names than the server address.")
	case certpin.ClassPinMismatch:
		return locale.T("The pinned fingerprint no longer matches: the server has a new certificate.")
	case certpin.ClassUnknownAuthority:
		return locale.T("The core does not trust the authority that issued the server certificate.")
	}
	return locale.T("The core rejected the server certificate.")
}

// ocCertFix — блок одной ошибки. Живёт, пока ядро отдаёт тот же текст
// ошибки: вкладка перерисовывается раз в секунду и переиспользует блок.
type ocCertFix struct {
	ac      *core.AppController
	win     fyne.Window
	target  core.CoreTarget
	scope   services.ProxyScope
	tag     string
	errText string
	class   certpin.Class

	content *fyne.Container
	busy    bool
}

func newOCCertFix(ac *core.AppController, win fyne.Window, target core.CoreTarget, scope services.ProxyScope, tag, errText string) *ocCertFix {
	f := &ocCertFix{
		ac: ac, win: win, target: target, scope: scope, tag: tag, errText: errText,
		class:   certpin.ClassifyText(errText),
		content: container.NewVBox(),
	}
	f.render(certpin.Diagnosis{Class: f.class}, locale.T("Checking the server certificate…"), nil, false)
	go f.probe()
	return f
}

// probe — снять цепочку, разобрать, проверить, правится ли узел.
func (f *ocCertFix) probe() {
	editErr := f.ac.OpenConnectCertFixCheck(f.target, f.tag)
	server, sni := f.nodeAddress()
	chain, err := certpin.FetchChain(context.Background(), server, sni)
	if err != nil {
		note := locale.Tf("Could not get the certificate from this computer: %s", certPinProbeError(err))
		fyne.Do(func() { f.render(certpin.Diagnosis{Class: f.class}, note, editErr, true) })
		return
	}
	d := certpin.Diagnose(context.Background(), f.class, chain)
	note := ""
	switch {
	case d.IssuerMissing && d.IssuerErr != nil:
		note = locale.Tf("The server did not send the issuer certificate, and it could not be fetched: %s", d.IssuerErr.Error())
	case d.IssuerMissing:
		note = locale.T("The server did not send the issuer certificate, and its certificate does not say where to get it.")
	}
	fyne.Do(func() { f.render(d, note, editErr, true) })
}

func certPinProbeError(err error) string {
	switch certpin.KindOf(err) {
	case certpin.KindNoAddress:
		return locale.T("The node has no server address.")
	case certpin.KindNotFound:
		return locale.T("Server not found.")
	case certpin.KindTimeout:
		return locale.T("Timed out.")
	case certpin.KindNotTLS:
		return locale.T("The server did not answer with TLS.")
	}
	var e *certpin.Error
	if errors.As(err, &e) && e.Err != nil {
		return e.Err.Error()
	}
	return err.Error()
}

// nodeAddress — server и tls.server_name узла из собранного конфига цели.
func (f *ocCertFix) nodeAddress() (string, string) {
	node := wizardbusiness.LoadConfigNodes(effectiveNodeConfigPath(f.ac, f.scope)).Lookup(f.tag)
	if node == nil || node.Raw == nil {
		return "", ""
	}
	server, _ := node.Raw["server"].(string)
	var sni string
	if tls, ok := node.Raw["tls"].(map[string]interface{}); ok {
		sni, _ = tls["server_name"].(string)
	}
	return server, sni
}

// render перерисовывает блок. probed=false — проба ещё идёт, кнопок нет.
func (f *ocCertFix) render(d certpin.Diagnosis, note string, editErr error, probed bool) {
	f.content.RemoveAll()
	title := widget.NewLabel(openConnectCertErrorTitle(d.Class))
	title.TextStyle = uitheme.Heading
	title.Wrapping = fyne.TextWrapWord
	f.content.Add(title)
	f.content.Add(wrapText(openConnectCertErrorCause(d)))
	if d.Leaf != nil {
		f.content.Add(certInfoGrid(d.Leaf, ""))
	}
	if strings.TrimSpace(note) != "" {
		l := wrapText(note)
		l.Importance = widget.LowImportance
		f.content.Add(l)
	}
	if probed {
		switch {
		case errors.Is(editErr, core.ErrCertFixNodeSubscription):
			f.content.Add(wrapText(locale.T("The node comes from a subscription: ask the provider to fix the server certificate.")))
		case errors.Is(editErr, core.ErrCertFixCAPath):
			f.content.Add(wrapText(locale.T("The node uses a CA file path: edit it in the Configurator.")))
		case editErr != nil:
			f.content.Add(wrapText(locale.T("Edit the node in the Configurator.")))
		default:
			f.addButtons(d)
		}
	}
	raw := fynewidget.NewLabel(f.errText)
	raw.Wrapping = fyne.TextWrapWord
	raw.Selectable = true
	raw.Importance = widget.LowImportance
	errText := f.errText
	f.content.Add(container.NewBorder(nil, nil, nil, NewCopyButton("Copy", func() (string, bool) { return errText, true }), raw))
	f.content.Refresh()
}

func wrapText(text string) *fynewidget.Label {
	l := fynewidget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	return l
}

// addButtons — кнопки класса (SPEC 196 §3) и строка итога под ними.
func (f *ocCertFix) addButtons(d certpin.Diagnosis) {
	status := wrapText("")
	status.Hide()
	var buttons []*widget.Button
	add := func(label string, primary, danger bool, run func(done func(core.OpenConnectTLSFix))) {
		var b *widget.Button
		b = widget.NewButton(label, func() {
			if f.busy {
				return
			}
			run(func(fix core.OpenConnectTLSFix) { f.apply(fix, buttons, status) })
		})
		switch {
		case primary:
			b.Importance = widget.HighImportance
		case danger:
			b.Importance = widget.DangerImportance
		}
		buttons = append(buttons, b)
	}
	trust := func(label string) {
		add(label, true, false, func(done func(core.OpenConnectTLSFix)) { f.confirmTrust(d, done) })
	}
	pin := func(label string, primary bool) {
		if d.Leaf == nil {
			return
		}
		add(label, primary, false, func(done func(core.OpenConnectTLSFix)) { f.confirmPin(d.Leaf, done) })
	}
	skip := func() {
		add(locale.T("Skip verification"), false, true, func(done func(core.OpenConnectTLSFix)) { f.confirmSkip(done) })
	}
	switch d.Class {
	case certpin.ClassIncompleteChain:
		trust(locale.T("Trust intermediate certificate"))
		pin(locale.T("Pin server certificate"), false)
		skip()
	case certpin.ClassMissingRoot:
		trust(locale.T("Trust root certificate"))
		pin(locale.T("Pin server certificate"), false)
		skip()
	case certpin.ClassPrivateCA:
		trust(locale.Tf("Trust %s", certName(d.Trust, false)))
		pin(locale.T("Pin server certificate"), false)
		skip()
	case certpin.ClassSelfSigned:
		pin(locale.T("Pin server certificate"), true)
		skip()
	case certpin.ClassNameMismatch:
		names := certpin.Names(d.Leaf)
		if len(names) > certFixMaxNames {
			names = names[:certFixMaxNames]
		}
		for _, n := range names {
			name := n
			if strings.HasPrefix(name, "*.") {
				continue // шаблонное имя SNI-ом не поставить
			}
			add(locale.Tf("Use name %s", name), true, false, func(done func(core.OpenConnectTLSFix)) {
				f.confirmName(name, done)
			})
		}
		pin(locale.T("Pin server certificate"), false)
		skip()
	case certpin.ClassPinMismatch:
		pin(locale.T("Pin new certificate"), true)
	default:
		pin(locale.T("Pin server certificate"), false)
		skip()
	}
	if len(buttons) == 0 {
		return
	}
	objs := make([]fyne.CanvasObject, 0, len(buttons))
	for _, b := range buttons {
		objs = append(objs, b)
	}
	f.content.Add(container.NewHBox(objs...))
	f.content.Add(status)
}

// apply пишет правку и применяет (сеть у удалённой машины — в горутине).
func (f *ocCertFix) apply(fix core.OpenConnectTLSFix, buttons []*widget.Button, status *fynewidget.Label) {
	f.busy = true
	for _, b := range buttons {
		b.Disable()
	}
	status.Importance = widget.MediumImportance
	status.SetText(locale.T("Applying…"))
	status.Show()
	go func() {
		err := f.ac.ApplyOpenConnectTLSFix(f.target, f.tag, fix)
		fyne.Do(func() {
			f.busy = false
			if err != nil {
				for _, b := range buttons {
					b.Enable()
				}
				status.Importance = widget.DangerImportance
				status.SetText(err.Error())
				return
			}
			status.Importance = widget.SuccessImportance
			status.SetText(locale.T("Applied. Waiting for the core…"))
		})
	}()
}

// certInfoGrid — кому выдан, кем, срок; source — откуда скачан ("" — нет).
func certInfoGrid(c *x509.Certificate, source string) *fyne.Container {
	grid := container.New(layout.NewFormLayout(),
		widget.NewLabel(locale.T("Issued to")), wrapText(certName(c, false)),
		widget.NewLabel(locale.T("Issued by")), wrapText(certName(c, true)),
		widget.NewLabel(locale.T("Valid until")), widget.NewLabel(c.NotAfter.Local().Format("2006-01-02")),
	)
	if source != "" {
		grid.Add(widget.NewLabel(locale.T("Source")))
		grid.Add(wrapText(source))
	}
	return grid
}

func (f *ocCertFix) confirmTrust(d certpin.Diagnosis, done func(core.OpenConnectTLSFix)) {
	if d.Trust == nil {
		return
	}
	box := container.NewVBox(certInfoGrid(d.Trust, d.TrustURL))
	if d.Class == certpin.ClassIncompleteChain {
		box.Add(wrapText(locale.T("Checked: it signed the server certificate and leads to a trusted root.")))
	}
	box.Add(wrapText(locale.T("It is added to the node's trusted certificates. Certificate checks stay on and survive the server's certificate renewal.")))
	pemLines := certpin.PEMLines(d.Trust)
	f.confirm(locale.T("Trust this certificate?"), locale.T("Trust"), box, func() {
		done(core.OpenConnectTLSFix{TrustPEM: pemLines})
	})
}

func (f *ocCertFix) confirmPin(leaf *x509.Certificate, done func(core.OpenConnectTLSFix)) {
	pinText := certpin.PinOf(leaf)
	fp := wrapText(pinText)
	fp.Selectable = true
	grid := certInfoGrid(leaf, "")
	grid.Add(widget.NewLabel(locale.T("Fingerprint")))
	grid.Add(fp)
	warn := wrapText(locale.T("The pin stops matching when the server gets a new certificate; then pin it again."))
	warn.Importance = widget.WarningImportance
	f.confirm(locale.T("Pin this certificate?"), locale.T("Use"), container.NewVBox(grid, warn), func() {
		done(core.OpenConnectTLSFix{Pin: pinText})
	})
}

func (f *ocCertFix) confirmSkip(done func(core.OpenConnectTLSFix)) {
	warn := wrapText(locale.T("The node will connect to whatever answers at this address, including an interceptor. Use only if you trust the network path."))
	warn.Importance = widget.DangerImportance
	f.confirm(locale.T("Skip certificate verification?"), locale.T("Skip verification"), container.NewVBox(warn), func() {
		done(core.OpenConnectTLSFix{Insecure: true})
	})
}

func (f *ocCertFix) confirmName(name string, done func(core.OpenConnectTLSFix)) {
	text := wrapText(locale.Tf("The node will check the certificate against %s and send it as SNI.", name))
	f.confirm(locale.Tf("Use name %s?", name), locale.T("Use"), container.NewVBox(text), func() {
		done(core.OpenConnectTLSFix{ServerName: name})
	})
}

func (f *ocCertFix) confirm(title, ok string, content fyne.CanvasObject, onOK func()) {
	d := dialog.NewCustomConfirm(title, ok, locale.T("Cancel"), content, func(yes bool) {
		if yes {
			onOK()
		}
	}, f.win)
	d.Resize(fyne.NewSize(520, d.MinSize().Height))
	d.Show()
}
