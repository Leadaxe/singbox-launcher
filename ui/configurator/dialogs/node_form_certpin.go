// File node_form_certpin.go — «Fetch from server» под вариантом «Pinned
// fingerprint» формы OpenConnect (SPEC 194 §2, LxBox 763). Рукопожатие —
// из процесса лаунчера и в remote-режиме (§1). Адрес и SNI — из полей формы;
// перед вставкой — диалог с CN, издателем и сроком: пользователь видит, что
// закрепляет. В журнал адрес и отпечаток не пишутся.
package dialogs

import (
	"context"
	"errors"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/certpin"
	"singbox-launcher/internal/locale"
)

func init() {
	registerNodeFormFieldAction("openconnect", "tls.peer_fingerprint", NodeFormFieldAction{
		Label:     func() string { return locale.T("Fetch from server") },
		BusyLabel: func() string { return locale.T("Fetching…") },
		Run:       runCertPinFetch,
	})
}

func runCertPinFetch(h *NodeFormActionHost) {
	server := h.FieldText("server")
	sni := h.FieldText("tls.server_name")
	h.SetError("")
	if _, ok := certpin.ParseTarget(server); !ok {
		h.SetError(locale.T("Enter the server address first."))
		return
	}
	h.SetBusy(true)
	go func() {
		info, err := certpin.Fetch(context.Background(), server, sni)
		fyne.Do(func() {
			h.SetBusy(false)
			if err != nil {
				h.SetError(certPinErrorText(err))
				return
			}
			confirmCertPin(h, info)
		})
	}()
}

func certPinErrorText(err error) string {
	switch certpin.KindOf(err) {
	case certpin.KindNoAddress:
		return locale.T("Enter the server address first.")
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

func confirmCertPin(h *NodeFormActionHost, info certpin.Info) {
	win := h.Window()
	if win == nil {
		return
	}
	fp := wrapped(info.Pin)
	fp.Selectable = true // отпечаток можно выделить и скопировать
	grid := container.New(layout.NewFormLayout(),
		widget.NewLabel(locale.T("Issued to")), wrapped(info.Subject),
		widget.NewLabel(locale.T("Issued by")), wrapped(info.Issuer),
		widget.NewLabel(locale.T("Valid until")), widget.NewLabel(info.NotAfter.Local().Format("2006-01-02")),
		widget.NewLabel(locale.T("Fingerprint")), fp,
	)
	d := dialog.NewCustomConfirm(locale.T("Pin this certificate?"), locale.T("Use"), locale.T("Cancel"), grid, func(ok bool) {
		if ok {
			h.SetValue(info.Pin)
		}
	}, win)
	d.Resize(fyne.NewSize(520, d.MinSize().Height))
	d.Show()
}

func wrapped(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	return l
}
