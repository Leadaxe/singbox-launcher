package tabs

// Ссылки lxbox://sub/ и lxbox://node/ (SPEC 220, BACKUP.md §13): окно с
// полным адресом подписки или списком серверов. Add ведёт прежним путём
// добавления; до него ничего не добавляется и не скачивается.

import (
	"errors"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/lxboxlink"
	"singbox-launcher/core/ownaccess"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
	"singbox-launcher/ui/accesstext"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizarddialogs "singbox-launcher/ui/configurator/dialogs"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// LinkErrorText — отказ прочесть ссылку для человека, через перевод.
func LinkErrorText(err error) string {
	var le *lxboxlink.Error
	if errors.As(err, &le) {
		return locale.T(le.Text)
	}
	return err.Error()
}

// OpenLink показывает, что несёт ссылка lxbox://, открытая снаружи: правила —
// их предпросмотр, подписка и сервер — окно подтверждения. Добавляется в
// корень списка.
func OpenLink(p *wizardpresentation.WizardPresenter, guiState *wizardpresentation.GUIState, link string) {
	openPastedLink(guiState, link, func(content string) {
		p.MergeGUIToModel()
		addRootSources(p, guiState, content, "")
	})
}

// openPastedLink — то же для ссылки в поле Add: куда добавить (корень или
// открытая папка), знает add.
func openPastedLink(guiState *wizardpresentation.GUIState, link string, add func(content string)) {
	if action, _, _ := lxboxlink.Split(link); action == lxboxlink.ActionRules && guiState.OpenRulesLink != nil {
		guiState.OpenRulesLink(link)
		return
	}
	confirmSourceLink(guiState.Window, link, add)
}

// askAccess — сервер, который открывает компьютер (own_only контракта),
// добавляется после вопроса, прочие — сразу.
func askAccess(w fyne.Window, text string, add func()) {
	about := accesstext.Of(ownaccess.Find(text))
	if about == "" {
		add()
		return
	}
	label := widget.NewLabel(about)
	label.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustomConfirm(locale.T("Add this server?"), locale.T("Add"), locale.T("Cancel"), label, func(ok bool) {
		if ok {
			add()
		}
	}, w)
	d.SetConfirmImportance(widget.DangerImportance)
	d.Resize(fyne.NewSize(460, 0))
	d.Show()
}

// askAccessOfForm — то же для итога формы «Add server»: заполненное в полях
// человек включил сам.
func askAccessOfForm(w fyne.Window, res wizarddialogs.AddServerResult, add func()) {
	if !res.Pasted {
		add()
		return
	}
	askAccess(w, res.Text+string(res.ConfigJSON), add)
}

// addRootSources добавляет текст в корень списка и отчитывается ВСЕГДА:
// ошибка — диалогом, итог — коротким сообщением. Раньше ошибка уезжала
// только в debug-лог, и нажатие на непонятный текст выглядело как «кнопка не
// работает». false — ничего не добавлено.
func addRootSources(p *wizardpresentation.WizardPresenter, guiState *wizardpresentation.GUIState, text, defaultTag string) bool {
	res, err := wizardbusiness.AppendNamedSources(p, strings.TrimSpace(text), defaultTag)
	if err != nil {
		debuglog.ErrorLog("source_tab: Add error: %v", err)
		dialog.ShowError(locale.LocalErr(err), guiState.Window)
		return false
	}
	reportAddSourcesResult(guiState.Window, res)
	if res.Added() == 0 {
		return false
	}
	p.SourcesChanged(wizardpresentation.SourcesChange{})
	return true
}

// confirmSourceLink — окно подтверждения; add получает содержимое ссылки
// только по кнопке Add.
func confirmSourceLink(w fyne.Window, link string, add func(content string)) {
	title := locale.T("lxbox:// link")
	l, err := lxboxlink.Parse(link)
	if err != nil {
		dialogs.ShowInfo(w, title, LinkErrorText(err))
		return
	}
	preview, err := wizardbusiness.PreviewSources(l.Text)
	if err != nil {
		dialogs.ShowInfo(w, title, locale.ErrText(err))
		return
	}
	access := accesstext.Of(ownaccess.Find(l.Text))
	d := dialog.NewCustomConfirm(title, locale.T("Add"), locale.T("Cancel"),
		sourceLinkContent(l, preview, access), func(ok bool) {
			if ok {
				add(l.Text)
			}
		}, w)
	if access != "" {
		d.SetConfirmImportance(widget.DangerImportance)
	}
	d.Resize(fyne.NewSize(520, 300))
	d.Show()
}

// sourceLinkContent — что добавится. Адрес подписки — целиком, с переносом:
// по нему человек решает, доверять ли ему.
func sourceLinkContent(l lxboxlink.Link, preview wizardbusiness.SourcePreview, access string) fyne.CanvasObject {
	box := container.NewVBox()
	if access != "" {
		warn := widget.NewLabel(access)
		warn.Wrapping = fyne.TextWrapWord
		warn.Importance = widget.DangerImportance
		box.Add(warn)
	}
	line := func(text string, style fyne.TextStyle) {
		lbl := widget.NewLabelWithStyle(text, fyne.TextAlignLeading, style)
		lbl.Wrapping = fyne.TextWrapBreak
		lbl.Selectable = true
		box.Add(lbl)
	}
	bold := uitheme.Heading
	if len(preview.Subscriptions) > 0 {
		line(locale.T("Subscription"), bold)
		if l.Name != "" {
			line(l.Name, fyne.TextStyle{})
		}
		for _, u := range preview.Subscriptions {
			if l.URL != "" {
				u = l.URL // без #имени: имя стоит строкой выше
			}
			line(u, fyne.TextStyle{})
		}
	}
	if len(preview.Nodes) > 0 {
		line(locale.T("Servers"), bold)
		for _, n := range preview.Nodes {
			line(n, fyne.TextStyle{})
		}
	}
	return container.NewVScroll(box)
}
