package tabs

// Правила ссылкой (SPEC 220, BACKUP.md §12): «Paste rules» — ссылка
// lxbox://rules/ или адрес файла правил → предпросмотр → импорт; «Copy as
// link» — выбранные свои правила → ссылка в буфер.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"net/url"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/backup"
	"singbox-launcher/core/lxboxlink"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

func ruleLinkWindow(p *wizardpresentation.WizardPresenter) fyne.Window {
	if w := p.DialogParent(); w != nil {
		return w
	}
	return p.GUIState().Window
}

// ruleLinkErrorText — текст ошибки ссылки для человека, через перевод.
func ruleLinkErrorText(err error) string {
	var le *backup.RuleLinkError
	if errors.As(err, &le) {
		if le.Arg != "" {
			return fmt.Sprintf(locale.T(le.Text), le.Arg)
		}
		return locale.T(le.Text)
	}
	return err.Error()
}

func showRuleLinkError(w fyne.Window, err error) {
	dialogs.ShowErrorText(w, locale.T("Rules from a link"), ruleLinkErrorText(err))
}

// looksLikeRuleLink — текст в буфере годится, чтобы сразу подставить его в поле.
func looksLikeRuleLink(s string) bool {
	if action, _, ok := lxboxlink.Split(s); ok {
		return action == lxboxlink.ActionRules
	}
	s = strings.ToLower(strings.TrimSpace(s))
	return (strings.HasPrefix(s, "https://") && !strings.ContainsAny(s, " \n"))
}

// ShowPasteRulesDialog — окно вставки ссылки на правила.
func ShowPasteRulesDialog(p *wizardpresentation.WizardPresenter, showAddRuleDialog ShowAddRuleDialogFunc) {
	w := ruleLinkWindow(p)
	if w == nil {
		return
	}
	entry := widget.NewMultiLineEntry()
	entry.Wrapping = fyne.TextWrapBreak
	entry.SetMinRowsVisible(4)
	entry.SetPlaceHolder("lxbox://rules/…  https://…") // l10n-exempt: link forms
	if app := fyne.CurrentApp(); app != nil && app.Clipboard() != nil {
		if clip := app.Clipboard().Content(); looksLikeRuleLink(clip) {
			entry.SetText(strings.TrimSpace(clip))
		}
	}
	hint := widget.NewLabel(locale.T("Paste a rules link from L×Box or the launcher, or the https address of a rules file. You will see the rules before anything changes."))
	hint.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustomConfirm(locale.T("Import rules from a link"), locale.T("Open"), locale.T("Cancel"),
		container.NewVBox(hint, entry), func(ok bool) {
			if ok {
				OpenRuleLink(p, entry.Text, showAddRuleDialog)
			}
		}, w)
	d.Resize(fyne.NewSize(560, 280))
	d.Show()
	w.Canvas().Focus(entry)
}

// OpenRuleLink показывает предпросмотр правил из ссылки или файла по адресу.
func OpenRuleLink(p *wizardpresentation.WizardPresenter, text string, showAddRuleDialog ShowAddRuleDialogFunc) {
	w := ruleLinkWindow(p)
	target, err := backup.ParseRuleLink(text)
	if err != nil {
		showRuleLinkError(w, err)
		return
	}
	if target.URL == "" {
		showRulesImportPreview(p, target.Data, "", showAddRuleDialog)
		return
	}
	host := target.URL
	if u, err := url.Parse(target.URL); err == nil && u.Host != "" {
		host = u.Host
	}
	ctx, cancel := context.WithCancel(context.Background())
	bar := widget.NewProgressBarInfinite()
	wait := dialog.NewCustom(locale.T("Downloading rules…"), locale.T("Cancel"),
		container.NewVBox(widget.NewLabel(host), bar), w)
	wait.SetOnClosed(cancel)
	wait.Show()
	go func() {
		data, err := core.FetchRulesFile(ctx, target.URL)
		fyne.Do(func() {
			if ctx.Err() != nil {
				return // отменено пользователем
			}
			wait.Hide() // закрытие отменяет уже законченный запрос — безвредно
			if err != nil {
				debuglog.WarnLog("rule link: download %s: %v", host, err)
				showRuleLinkError(w, err)
				return
			}
			showRulesImportPreview(p, data, host, showAddRuleDialog)
		})
	}()
}

// ruleImportEnv — что знает получатель (модель Конфигуратора).
func ruleImportEnv(m *wizardmodels.WizardModel) backup.RulesImportEnv {
	env := backup.RulesImportEnv{
		RuleIDs:       map[string]bool{},
		Targets:       map[string]bool{},
		DNSServerTags: map[string]bool{},
	}
	for _, r := range wizardmodels.RuleStatesToRecords(m.CustomRules) {
		env.RuleIDs[corestate.StableRuleID(r)] = true
	}
	for _, t := range wizardbusiness.EnsureDefaultAvailableOutbounds(wizardbusiness.GetRuleTargetOptions(m)) {
		env.Targets[t] = true
	}
	for i := range m.GlobalOutbounds {
		env.Targets[strings.TrimSpace(m.GlobalOutbounds[i].Tag)] = true
	}
	for name := range wizardbusiness.DeclaredRootNames(m) {
		env.Targets[name] = true
	}
	if main := wizardbusiness.MainDirectionTags(m); len(main) > 0 {
		env.Fallback = main[0]
	}
	for t := range wizardbusiness.ExtractTemplateDNSTags(m.TemplateData) {
		env.DNSServerTags[t] = true
	}
	for _, raw := range m.DNSServers {
		var o map[string]interface{}
		if json.Unmarshal(raw, &o) == nil {
			if t, _ := o["tag"].(string); t != "" {
				env.DNSServerTags[t] = true
			}
		}
	}
	for _, r := range m.DNSUserRules {
		env.DNSRules = append(env.DNSRules, corestate.DNSRule{Kind: corestate.DNSRuleKindUser, Name: r.Name, Enabled: r.Enabled, Body: r.Body})
	}
	return env
}

func ruleImportWarningText(w backup.RuleImportWarning) string {
	switch w.Kind {
	case backup.RuleWarnTargetMissing:
		if w.Fallback != "" {
			return fmt.Sprintf(locale.T("Direction %s does not exist here: set to %s, the rule comes disabled"), w.Tag, w.Fallback)
		}
		return fmt.Sprintf(locale.T("Direction %s does not exist here: the rule comes disabled"), w.Tag)
	case backup.RuleWarnTargetAbsent:
		if w.Fallback != "" {
			return fmt.Sprintf(locale.T("The rule has no direction: set to %s, the rule comes disabled"), w.Fallback)
		}
		return locale.T("The rule has no direction: the rule comes disabled")
	case backup.RuleWarnDNSServerMissing:
		return fmt.Sprintf(locale.T("DNS server %s does not exist here: DNS option turned off"), w.Tag)
	}
	return ""
}

func greyLine(text string) fyne.CanvasObject {
	l := fynewidget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	l.Importance = widget.LowImportance
	return l
}

// ruleLinkPreviewRow — строка предпросмотра: галка, имя и строки под ним.
func ruleLinkPreviewRow(label, skip string, notes []string, on *bool, changed func()) fyne.CanvasObject {
	if label == "" {
		label = locale.T("(unnamed)")
	}
	chk := widget.NewCheck(label, func(v bool) {
		*on = v
		changed()
	})
	chk.Checked = *on
	if skip != "" {
		chk.Disable()
		notes = append([]string{locale.T(skip)}, notes...)
	}
	box := container.NewVBox(chk)
	for _, n := range notes {
		box.Add(greyLine(n))
	}
	return box
}

// showRulesImportPreview — предпросмотр файла правил; до «Import» модель не
// меняется.
func showRulesImportPreview(p *wizardpresentation.WizardPresenter, data []byte, host string, showAddRuleDialog ShowAddRuleDialogFunc) {
	w := ruleLinkWindow(p)
	f, err := backup.ParseRulesFile(data)
	if err != nil {
		showRuleLinkError(w, err)
		return
	}
	model := p.Model()
	env := ruleImportEnv(model)
	plan := backup.PlanRulesImport(f, env)

	ruleOn := make([]bool, len(plan.Rules))
	srvOn := make([]bool, len(plan.DNSServers))
	dnsOn := make([]bool, len(plan.DNSRules))
	importBtn := widget.NewButton("", nil)
	importBtn.Importance = widget.HighImportance
	count := func() int {
		n := 0
		for _, set := range [][]bool{ruleOn, srvOn, dnsOn} {
			for _, v := range set {
				if v {
					n++
				}
			}
		}
		return n
	}
	changed := func() {
		n := count()
		importBtn.SetText(fmt.Sprintf(locale.T("Import (%d)"), n))
		if n == 0 {
			importBtn.Disable()
		} else {
			importBtn.Enable()
		}
	}

	list := container.NewVBox()
	if host != "" {
		list.Add(widget.NewLabel(fmt.Sprintf(locale.T("Downloaded from %s"), host)))
	}
	list.Add(widget.NewLabelWithStyle(locale.T("Rules"), fyne.TextAlignLeading, uitheme.Heading))
	for i, it := range plan.Rules {
		ruleOn[i] = it.OK
		var notes []string
		if it.NewName != "" {
			notes = append(notes, fmt.Sprintf(locale.T("will be added as %s"), it.NewName))
		}
		for _, wn := range it.Warnings {
			notes = append(notes, ruleImportWarningText(wn))
		}
		list.Add(ruleLinkPreviewRow(it.Label, it.Skip, notes, &ruleOn[i], changed))
	}
	if len(plan.DNSServers) > 0 {
		list.Add(widget.NewLabelWithStyle(locale.T("DNS servers"), fyne.TextAlignLeading, uitheme.Heading))
		for i, it := range plan.DNSServers {
			srvOn[i] = it.OK
			list.Add(ruleLinkPreviewRow(it.Label, it.Skip, nil, &srvOn[i], changed))
		}
	}
	if len(plan.DNSRules) > 0 {
		list.Add(widget.NewLabelWithStyle(locale.T("DNS rules"), fyne.TextAlignLeading, uitheme.Heading))
		for i, it := range plan.DNSRules {
			dnsOn[i] = it.OK
			list.Add(ruleLinkPreviewRow(it.Label, it.Skip, nil, &dnsOn[i], changed))
		}
	}
	changed()

	scroll := container.NewVScroll(list)
	minH := canvas.NewRectangle(color.Transparent)
	minH.SetMinSize(fyne.NewSize(520, 320))
	var d dialog.Dialog
	cancelBtn := widget.NewButton(locale.T("Cancel"), func() { d.Hide() })
	importBtn.OnTapped = func() {
		var rules []corestate.Rule
		for i, it := range plan.Rules {
			if ruleOn[i] && it.OK {
				rules = append(rules, it.Rule)
			}
		}
		var servers []corestate.DNSServer
		for i, it := range plan.DNSServers {
			if srvOn[i] && it.OK {
				servers = append(servers, it.Server)
			}
		}
		// Сервер файла, с которого сняли галку, не приедет: DNS-зеркало
		// правила на него выключается, как на сервер, которого нет (§12 п. 6).
		dnsTags := map[string]bool{}
		for t := range env.DNSServerTags {
			dnsTags[t] = true
		}
		for _, srv := range servers {
			dnsTags[srv.Tag] = true
		}
		for i := range rules {
			if d := rules[i].DNS; d != nil && d.ServerTag != "" && !dnsTags[d.ServerTag] {
				off := *d
				off.Enabled, off.ServerTag = false, ""
				rules[i].DNS = &off
			}
		}
		var dnsRules []corestate.DNSRule
		for i, it := range plan.DNSRules {
			if dnsOn[i] && it.OK {
				dnsRules = append(dnsRules, it.Rule)
			}
		}
		d.Hide()
		added := wizardmodels.AppendImportedRules(model, rules)
		wizardmodels.AppendImportedDNS(model, servers, dnsRules)
		if len(dnsRules) > 0 {
			syncDNSRulesTextToHiddenEntry(p)
		}
		debuglog.InfoLog("rule link: imported %d rules, %d DNS servers, %d DNS rules", added, len(servers), len(dnsRules))
		p.MarkAsChanged()
		refreshRulesTabFromPresenter(p, showAddRuleDialog)
		p.RefreshOutboundOptions()
	}
	buttons := container.NewHBox(layout.NewSpacer(), cancelBtn, importBtn)
	content := container.NewBorder(nil, buttons, nil, nil, container.NewStack(minH, scroll))
	d = dialog.NewCustomWithoutButtons(locale.T("Rules from a link"), content, w)
	d.Resize(fyne.NewSize(600, 480))
	d.Show()
}

// ShowCopyRulesLinkDialog — выбор своих правил и ссылка на них в буфер.
func ShowCopyRulesLinkDialog(p *wizardpresentation.WizardPresenter) {
	w := ruleLinkWindow(p)
	if w == nil {
		return
	}
	model := p.Model()
	var rules []*wizardmodels.RuleState
	for _, s := range model.RuleOrder {
		if s.Kind == wizardmodels.SlotKindCustom && s.Index >= 0 && s.Index < len(model.CustomRules) {
			rules = append(rules, model.CustomRules[s.Index])
		}
	}
	if len(rules) == 0 {
		dialogs.ShowInfo(w, locale.T("Copy rules as link"), locale.T("There are no rules of your own to copy. Presets from the library are not put in links."))
		return
	}
	// По умолчанию ни одно правило не отмечено: человек сам выбирает, что
	// отдать (владелец 21.12.2026: «по умолчанию все выключены галки»).
	picked := make([]bool, len(rules))
	templateTags := wizardbusiness.ExtractTemplateDNSTags(model.TemplateData)
	note := widget.NewLabel("")
	note.Wrapping = fyne.TextWrapWord
	copyBtn := widget.NewButton(locale.T("Copy link"), nil)
	copyBtn.Importance = widget.HighImportance
	var link string
	recompute := func() {
		var sel []*wizardmodels.RuleState
		for i, on := range picked {
			if on {
				sel = append(sel, rules[i])
			}
		}
		link = ""
		if len(sel) == 0 {
			note.SetText(locale.T("Pick the rules to put in the link."))
			copyBtn.Disable()
			return
		}
		records := wizardmodels.RuleStatesToRecords(sel)
		tags := map[string]bool{}
		for _, r := range records {
			if r.DNS != nil && r.DNS.ServerTag != "" {
				tags[r.DNS.ServerTag] = true
			}
		}
		servers := wizardmodels.UserDNSServerRecords(model, tags, templateTags)
		f, err := backup.RulesFileFor(records, servers, constants.AppVersion)
		if err == nil {
			link, err = backup.EncodeRuleLink(f)
		}
		if err != nil {
			debuglog.WarnLog("rule link: encode: %v", err)
			note.SetText(err.Error())
			copyBtn.Disable()
			return
		}
		if n := len(link); n > backup.RuleLinkMaxLen {
			note.SetText(fmt.Sprintf(locale.T("Too long for a link (%d of %d characters) — pick fewer rules"), n, backup.RuleLinkMaxLen))
			copyBtn.Disable()
			link = ""
			return
		}
		text := fmt.Sprintf(locale.T("%d of %d characters. Opens in L×Box and the launcher with the rules to review."), len(link), backup.RuleLinkMaxLen)
		if len(servers) > 0 {
			names := make([]string, 0, len(servers))
			for _, srv := range servers {
				names = append(names, srv.Tag)
			}
			text += "\n" + fmt.Sprintf(locale.T("DNS servers in the link, with their addresses: %s"), strings.Join(names, ", "))
		}
		note.SetText(text)
		copyBtn.Enable()
	}
	list := container.NewVBox()
	for i, rs := range rules {
		i := i
		label := rs.Rule.Label
		if label == "" {
			label = locale.T("(unnamed)")
		}
		chk := widget.NewCheck(label, func(on bool) {
			picked[i] = on
			recompute()
		})
		list.Add(chk)
	}
	recompute()

	scroll := container.NewVScroll(list)
	minH := canvas.NewRectangle(color.Transparent)
	minH.SetMinSize(fyne.NewSize(480, 260))
	var d dialog.Dialog
	cancelBtn := widget.NewButton(locale.T("Cancel"), func() { d.Hide() })
	copyBtn.OnTapped = func() {
		if link == "" {
			return
		}
		if app := fyne.CurrentApp(); app != nil && app.Clipboard() != nil {
			app.Clipboard().SetContent(link)
		}
		d.Hide()
		dialogs.ShowInfo(w, locale.T("Copy rules as link"), locale.T("Link copied"))
	}
	buttons := container.NewHBox(layout.NewSpacer(), cancelBtn, copyBtn)
	content := container.NewBorder(nil, container.NewVBox(note, buttons), nil, nil, container.NewStack(minH, scroll))
	d = dialog.NewCustomWithoutButtons(locale.T("Copy rules as link"), content, w)
	d.Resize(fyne.NewSize(540, 440))
	d.Show()
}
