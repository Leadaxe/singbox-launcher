package ui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/core"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/components"
)

// Вкладки окна Service (SPEC 161 §5.2–§5.5): общие для локальной службы и
// машины. Команды — из core.BuildServiceRecipes; у локальной службы строки
// операций (install, bootstrap, restart, приглашение, Pair, секрет, адрес)
// приходят готовыми из localServiceRows и встают на место рецепта.

const (
	serviceAnswersText        = "The daemon answers — nothing to fix here."
	serviceAnswersUptimeText  = "The daemon answers, uptime %s — nothing to fix here."
	serviceUnknownStateText   = "The daemon has not been checked yet: connect to the machine to see whether it answers. The steps below use the last known paths."
	serviceLikelyDownText     = "Likely: the service is stopped or crash-looping."
	serviceLikelyPairingText  = "Likely: a pairing problem, not the service — the daemon answers but refuses this launcher."
	serviceRestartHintText    = "If the header turns green, you are done."
	serviceLogHintText        = "\"refusing to run\" → Core · \"bind: address in use\" → Reference"
	serviceNothingHelpsText   = "Nothing helps? Reinstall the core (Core section)."
	serviceUploadOpenWrtText  = "Upload it (streamed over ssh — scp does not work on OpenWrt)"
	serviceCheckHintText      = "Expect with_lxd among the build tags, the same sha256 as in step 1 and OK on the last line: check prints nothing when the config passes. No OK — do not swap; remove the upload to free the memory (about 74 MB, on OpenWrt /tmp is RAM): rm -f %s"
	serviceCheckLineHintText  = "Expect with_lxd among the build tags, the same sha256 as in step 1 and OK on the last line. The current config is not checked: it is written for the core that runs now, and the new one may not read it. No OK — do not swap; remove the upload to free the memory (about 74 MB, on OpenWrt /tmp is RAM): rm -f %s"
	serviceDeployAfterText    = "The header should now say %s. Press Deploy on the machine's row at once: until then the machine has no VPN, its config is still written for the previous core."
	serviceSwapHintText       = "The current core is kept as %s. The last lines show the new core's version and the service state: running (procd) or active (systemd)."
	serviceUploadCmdText      = "Run it in Command Prompt (cmd), not PowerShell: PowerShell does not support the < redirection."
	serviceHeaderAfterText    = "The header should now say %s · started."
	serviceRollbackDangerText = "Puts the last backed-up core back and restarts the service. After a move between core lines (1.15 back to 1.14) press Deploy: the config is written differently for each."
	serviceScratchHintText    = "Save this as %s on the machine, then enable and start it:"
	serviceSysupgradeText     = "Add %s to /etc/sysupgrade.conf, or a firmware upgrade will drop it."
	serviceRemoveDangerText   = "Stops the daemon and removes its service definition. The state (keys, clients, last-good) stays."
	serviceRemoveStateText    = "Also wipe the state — keys, clients and last-good are lost, and every client has to pair again:"
	serviceDesktopCoreText    = "On %s the service is installed on the machine itself: run the core's `lxd --service=install` there as administrator — it installs or updates the service in place."
	serviceNewerCoreText      = "This core stays: the launcher does not replace it with an older one."
	serviceKeptCoreText       = "The service core %s is newer than the launcher core %s: it stays, Install or update the service does not replace it."
	serviceLocalCoreText      = "Launcher core %s (required %s). The service runs its own copy of it; download a newer core on the Local tab, then install or update the service."
	serviceLocalUpdateText    = "The service updates itself: Update downloads the new core and restarts the service. Progress and the log are in the Daemon command row above."
	serviceLocalNoUpdateText  = "This service cannot update itself yet (its core is older than 1.14.8-lx.52 or it was installed without the update command): install or update it once below with a core of 1.14.8-lx.52 or newer, after that Update works from here."
	serviceRepairWhenText     = "Re-pair when the error says \"certificate changed\" or \"not paired\", the service was reinstalled or its state dir was wiped."
	serviceRevokeDangerText   = "The client loses access at once. Replace <name> with a name from the list above."
	serviceSecretHintText     = "Only for a daemon with tls:false in daemon.json: the Bearer secret is the whole authentication."
	serviceDaemonJSONText     = "daemon.json — edit it, then restart the service (never reinstall)"
	servicePathsLiveText      = "Paths — reported by the daemon just now"
	servicePathsAgoText       = "Paths — reported by the daemon %s ago"
	servicePathsDefaultText   = "Paths — defaults: the daemon has not reported its paths yet"
	serviceOpenRCText         = "No recipes for openrc yet — see the lxd guide"
	serviceSelfUpdateText     = "The daemon can update itself: choose update above and press Run. The steps below are the manual way."
	serviceNoServiceText      = "The daemon runs, but not as a service: install the service first."
	serviceSuggestedNoteText  = "Paste at the top level of daemon.json, not inside a section. The daemon validates names on start: a bad name keeps it from starting."
	serviceSuggestedLeadText  = "Named commands let this window run them on the daemon (the Daemon command row above). Add this to daemon.json:"
	serviceSuggestedExeText   = "The core binary path is the default — the daemon has not reported it yet."
)

// serviceTabCtx — всё, из чего строится вкладка на один рендер.
type serviceTabCtx struct {
	v   *serviceView
	s   serviceSnapshot
	rec core.ServiceRecipes
	run *serviceRunner
}

// step — строка шага рецепта id; n > 0 — номер перед заголовком. nil —
// шага нет у этой init-системы.
func (c *serviceTabCtx) step(n int, title, hint, id string, danger bool) fyne.CanvasObject {
	st, ok := c.rec.Steps[id]
	if !ok {
		return nil
	}
	return serviceStepRow(c.run, serviceNumbered(n, title), hint, st, danger)
}

// serviceNumbered — «1  Заголовок».
func serviceNumbered(n int, title string) string {
	if n <= 0 {
		return title
	}
	return fmt.Sprintf("%d  %s", n, title)
}

// serviceVBox — VBox без nil-объектов (шага может не быть у init-системы).
func serviceVBox(objs ...fyne.CanvasObject) *fyne.Container {
	box := container.NewVBox()
	serviceAdd(box, objs...)
	return box
}

// serviceAdd — добавить в box объекты, пропуская nil.
func serviceAdd(box *fyne.Container, objs ...fyne.CanvasObject) {
	for _, o := range objs {
		if o != nil {
			box.Add(o)
		}
	}
}

// serviceTitled — заголовок над готовой строкой (строки localServiceRows).
func serviceTitled(title string, obj fyne.CanvasObject) fyne.CanvasObject {
	if obj == nil {
		return nil
	}
	return container.NewVBox(serviceStepTitle(title), obj)
}

// serviceGoTo — кнопка перехода на другую секцию окна (раскрывает её).
func (c *serviceTabCtx) goTo(label string, t serviceTab) fyne.CanvasObject {
	btn := widget.NewButton(label, func() { c.v.selectTab(t) })
	btn.Importance = widget.LowImportance
	return container.NewHBox(btn)
}

// ---------------------------------------------------------------- Not running

func buildNotRunningTab(c *serviceTabCtx) fyne.CanvasObject {
	s := c.s
	rows := c.v.rows
	needsBootstrap := s.Local != nil && s.Local.NeedsBootstrap
	restart := func(n int, title, hint string) fyne.CanvasObject {
		if rows.Restart != nil {
			return serviceTitled(serviceNumbered(n, title), rows.Restart)
		}
		return c.step(n, title, hint, core.ServiceStepRestart, true)
	}
	guides := serviceGuidesRow(c.v.win, locale.T("Guide:"), guideTroubleshooting, guideLxdDiagnose)
	if c.rec.Unsupported {
		return serviceVBox(serviceNoteLabel(locale.T(serviceOpenRCText), widget.MediumImportance), guides)
	}

	if s.Loaded && s.Connected && s.Reachable && !needsBootstrap {
		text := locale.T(serviceAnswersText)
		if up := serviceAgeLabel(s.Uptime); up != "" {
			text = locale.Tf(serviceAnswersUptimeText, up)
		}
		return serviceVBox(
			fynewidget.NewLevelLabel(text, widget.SuccessImportance),
			restart(0, locale.T("Restart it"), ""),
			c.step(0, locale.T("Read the log"), "", core.ServiceStepLogTail, false),
			guides,
		)
	}

	var lead fyne.CanvasObject
	switch {
	case !s.Connected && s.Local == nil:
		lead = serviceNoteLabel(locale.T(serviceUnknownStateText), widget.MediumImportance)
	case s.Connected && !s.Reachable && servicePairingBroken(s.Reach):
		lead = serviceVBox(serviceNoteLabel(locale.T(serviceLikelyPairingText), widget.WarningImportance),
			c.goTo(locale.T("Open Pairing"), serviceTabPairing))
	case s.Connected && !s.Reachable:
		lead = serviceNoteLabel(locale.T(serviceLikelyDownText), widget.MediumImportance)
	}

	n := 1
	next := func() int { n++; return n - 1 }
	box := serviceVBox(lead)
	if s.Platform.ServiceKnown && !s.Platform.Service && c.rec.ScratchScript != "" {
		// Паспорт: демон запущен руками, службы нет (SPEC 162 §4.1) —
		// рестартить нечего, первым шагом — установка службы.
		serviceAdd(box,
			serviceNoteLabel(locale.T(serviceNoServiceText), widget.WarningImportance),
			serviceStepTitle(serviceNumbered(next(), locale.T("Install the service"))),
			buildScratchContent(c))
	}
	serviceAdd(box, c.step(next(), locale.T("Is it running?"), "", core.ServiceStepStatus, false))
	if needsBootstrap && rows.Bootstrap != nil {
		serviceAdd(box, serviceTitled(serviceNumbered(next(), locale.T("Load the service")), rows.Bootstrap))
	}
	serviceAdd(box, restart(next(), locale.T("Restart it"), locale.T(serviceRestartHintText)))
	serviceAdd(box, c.step(next(), locale.T("Still down? Read why"), locale.T(serviceLogHintText), core.ServiceStepLogTail, false))
	serviceAdd(box, c.step(next(), locale.T("The last config broke it? Boot the last working one once"), "", core.ServiceStepLastGood, true))
	serviceAdd(box, serviceStepTitle(serviceNumbered(next(), locale.T(serviceNothingHelpsText))))
	serviceAdd(box, c.goTo(locale.T("Open Core"), serviceTabCore))
	serviceAdd(box, guides)
	return box
}

// ----------------------------------------------------------------------- Core

func buildCoreTab(c *serviceTabCtx) fyne.CanvasObject {
	s := c.s
	req := serviceRequiredCore(s)
	verdict := serviceCoreVerdict(s)
	var lead fyne.CanvasObject
	switch {
	case verdict == core.CoreVersionOlder:
		lead = fynewidget.NewLevelLabel(locale.Tf("Running %s, required %s", s.Running, req), widget.WarningImportance)
	case verdict == core.CoreVersionCurrent:
		lead = fynewidget.NewLevelLabel(locale.Tf("Core %s is current", s.Running), widget.SuccessImportance)
	case verdict == core.CoreVersionNewer:
		lead = fynewidget.NewLevelLabel(locale.Tf("Core %s is newer than required (%s)", s.Running, req), widget.SuccessImportance)
	case s.Running == "":
		lead = serviceNoteLabel(locale.Tf("The daemon has not reported its core version yet (required %s).", req), widget.MediumImportance)
	default:
		lead = serviceNoteLabel(locale.Tf("Core %s cannot be compared with the required %s.", s.Running, req), widget.MediumImportance)
	}
	box := serviceVBox(lead)
	selfUpdate := serviceHasCommand(s, serviceCommandUpdate)
	if selfUpdate && s.Local == nil {
		serviceAdd(box, serviceNoteLabel(locale.T(serviceSelfUpdateText), widget.MediumImportance))
	}
	switch {
	case c.rec.Unsupported:
		serviceAdd(box, serviceNoteLabel(locale.T(serviceOpenRCText), widget.MediumImportance))
	case s.Local != nil:
		buildLocalCore(c, box, selfUpdate && localCoreSelfUpdates(s.Running) && core.SelfUpdateReachesRequired())
	case s.Platform.GOOS == "linux":
		buildLinuxCore(c, box, verdict)
	default:
		serviceAdd(box, serviceNoteLabel(locale.Tf(serviceDesktopCoreText, serviceOSLabel(s.Platform)), widget.MediumImportance))
	}
	serviceAdd(box, serviceGuidesRow(c.v.win, locale.T("Guide:"), serviceCoreGuides(s.Platform)...))
	return box
}

// localSelfUpdateMinCore — первое ядро, у которого `lxd update` работает на
// macOS (lx.52, SPEC 129 ядра). Ядро старше отвечает на update ошибкой
// «linux only», даже если команда записана в daemon.json.
const localSelfUpdateMinCore = "1.14.8-lx.52"

// localCoreSelfUpdates — ядро локальной службы умеет обновлять себя само.
func localCoreSelfUpdates(running string) bool {
	switch core.CompareCoreVersion(running, localSelfUpdateMinCore) {
	case core.CoreVersionCurrent, core.CoreVersionNewer:
		return true
	}
	return false
}

// buildLocalCore — локальная служба. Демон с командой update (macOS) —
// кнопка Update: тот же путь, что update в строке команд (статус, лог,
// ожидание рестарта). Без неё — ядро лаунчера и «Install or update service»
// (копия ставится тем же install, отката нет); на macOS — как разовая
// переустановка, после которой появится Update.
func buildLocalCore(c *serviceTabCtx, box *fyne.Container, selfUpdate bool) {
	l := c.s.Local
	if selfUpdate {
		upd := widget.NewButton(locale.T("Update"), c.v.cmdBar.runUpdate)
		upd.Importance = widget.HighImportance
		serviceAdd(box, serviceNoteLabel(locale.T(serviceLocalUpdateText), widget.MediumImportance),
			container.NewHBox(upd))
		if c.v.rows.Uninstall != nil {
			serviceAdd(box, c.goTo(locale.T("Open Uninstall"), serviceTabUninstall))
		}
		return
	}
	serviceAdd(box, serviceNoteLabel(locale.Tf(serviceLocalCoreText, l.LauncherVersion, constants.RequiredCoreVersion), widget.MediumImportance))
	if c.v.cmdBar.cm() != nil && !localCoreSelfUpdates(c.s.Running) {
		serviceAdd(box, serviceNoteLabel(locale.T(serviceLocalNoUpdateText), widget.MediumImportance))
	}
	if l.KeptVersion != "" {
		serviceAdd(box, serviceNoteLabel(locale.Tf(serviceKeptCoreText, l.KeptVersion, l.LauncherVersion), widget.MediumImportance))
	}
	if l.CoreHint != "" {
		serviceAdd(box, serviceNoteLabel(l.CoreHint, widget.WarningImportance))
	}
	// Ядро лаунчера без root-owned копии: команды install нет — вместо неё
	// подсказка CoreHint выше (install записал бы в службу файл пользователя).
	if c.v.rows.Install != nil && l.InstallSupported {
		serviceAdd(box, serviceTitled(locale.T("Install or update the service"), c.v.rows.Install))
	}
	if c.v.rows.Uninstall != nil {
		serviceAdd(box, c.goTo(locale.T("Open Uninstall"), serviceTabUninstall))
	}
}

// buildLinuxCore — замена ядра на Linux-машине: скачать здесь → залить по
// ssh → проверить новым бинарём → бэкап, замена, рестарт; откат, установка с
// нуля и удаление — свёрнуты. Версия та же — рецепт целиком уходит в свёрнутую
// «Reinstall the same version»; новее закреплённой — рецепта нет: он понизил бы ядро.
func buildLinuxCore(c *serviceTabCtx, box *fyne.Container, verdict core.CoreVersionVerdict) {
	s := c.s
	target := core.MachineCoreTarget(s.Running)
	procd := s.Platform.Init == core.ServiceInitProcd
	upload := locale.T("Upload it (streamed over ssh)")
	if procd {
		upload = locale.T(serviceUploadOpenWrtText)
	}
	uploadHint := ""
	if c.rec.Steps[core.ServiceStepCoreUpload].ForCmd {
		uploadHint = locale.T(serviceUploadCmdText)
	}
	checkTitle, checkHint := locale.T("Check before swapping: build tags and the current config"), locale.Tf(serviceCheckHintText, core.CoreUploadPath)
	last := serviceStepTitle(serviceNumbered(5, locale.Tf(serviceHeaderAfterText, target)))
	if c.rec.OtherLine {
		checkTitle, checkHint = locale.T("Check before swapping: build tags"), locale.Tf(serviceCheckLineHintText, core.CoreUploadPath)
		last = serviceStepTitle(serviceNumbered(5, locale.Tf(serviceDeployAfterText, target)))
	}
	recipe := serviceVBox(
		serviceStepTitle(serviceNumbered(1, locale.Tf("Get the core for %s/%s", s.Platform.GOOS, s.Platform.GOARCH))),
		c.v.coreDownload(s.Platform, target).object(),
		c.step(2, upload, uploadHint, core.ServiceStepCoreUpload, false),
		c.step(3, checkTitle, checkHint, core.ServiceStepCoreCheck, false),
		c.step(4, locale.T("Back up, swap, restart"), locale.Tf(serviceSwapHintText, c.rec.BackupPath), core.ServiceStepCoreSwap, true),
		last,
	)
	switch verdict {
	case core.CoreVersionNewer:
		serviceAdd(box, serviceNoteLabel(locale.T(serviceNewerCoreText), widget.MediumImportance))
	case core.CoreVersionCurrent:
		if core.CompareCoreVersion(s.Running, target) == core.CoreVersionOlder {
			serviceAdd(box, c.v.section("core_move", locale.Tf("Move to core %s", target), recipe))
			break
		}
		serviceAdd(box, c.v.section("core_reinstall", locale.T("Reinstall the same version"), recipe))
	default:
		serviceAdd(box, recipe)
	}

	serviceAdd(box, c.v.section("core_rollback", locale.T("Roll back if the new core misbehaves"), serviceVBox(
		serviceNoteLabel(locale.T(serviceRollbackDangerText), widget.DangerImportance),
		c.step(0, "", "", core.ServiceStepCoreRollback, true),
	)))

	serviceAdd(box, c.v.section("core_scratch", locale.T("Install from scratch (no service yet)"), buildScratchContent(c)))

	serviceAdd(box, c.v.section("core_remove", locale.T("Remove the service"), serviceVBox(
		serviceNoteLabel(locale.T(serviceRemoveDangerText), widget.DangerImportance),
		c.step(0, "", "", core.ServiceStepRemoveService, true),
		serviceNoteLabel(locale.T(serviceRemoveStateText), widget.DangerImportance),
		c.step(0, "", "", core.ServiceStepRemoveState, true),
	)))
}

// buildScratchContent — установка службы с нуля: init-скрипт / unit,
// enable и start (свёртка Core; при service:false — первый шаг Not running).
func buildScratchContent(c *serviceTabCtx) fyne.CanvasObject {
	script := serviceCodeBlock(c.rec.ScratchScript)
	scriptCopy := NewCopyButton("Copy the command", func() (string, bool) { return script.Text, script.Text != "" })
	scratch := serviceVBox(
		serviceNoteLabel(locale.Tf(serviceScratchHintText, c.rec.ScratchPath), widget.MediumImportance),
		serviceMultilineRow(c.v.wheel, scriptCopy, script),
		c.step(0, locale.T("Enable and start it"), "", core.ServiceStepScratchEnable, false),
	)
	if c.s.Platform.Init == core.ServiceInitProcd {
		scratch.Add(serviceNoteLabel(locale.Tf(serviceSysupgradeText, c.rec.ScratchPath), widget.WarningImportance))
	}
	return scratch
}

// serviceCodeBlock — многострочный текст без переноса, высотой в число строк
// (скрипт, фрагмент JSON).
func serviceCodeBlock(text string) *widget.Entry {
	e := widget.NewMultiLineEntry()
	e.Wrapping = fyne.TextWrapOff
	e.TextStyle = fyne.TextStyle{Monospace: true}
	e.SetText(text)
	e.SetMinRowsVisible(strings.Count(text, "\n") + 1)
	return e
}

// serviceMultilineRow — многострочное поле с кнопками справа: колесо над ним
// двигает окно, пока текст помещается.
func serviceMultilineRow(wheel *components.WheelThrough, buttons fyne.CanvasObject, e *widget.Entry) fyne.CanvasObject {
	row, _ := wheel.WrapMultiline(container.NewBorder(nil, nil, nil, container.NewVBox(buttons), e), e)
	return row
}

// serviceHasCommand — у демона есть команда name и список прочитан.
func serviceHasCommand(s serviceSnapshot, name string) bool {
	if s.CommandsState != serviceCommandsReady {
		return false
	}
	for _, c := range s.Commands {
		if c.Name == name {
			return true
		}
	}
	return false
}

// ------------------------------------------------------- Suggested commands

// buildSuggestedCommandsTab — готовый фрагмент "commands" для daemon.json под
// init машины (SPEC 162 §4.5): ⧉, правка daemon.json и рестарт службы.
// daemon.json по сети не правится — фрагмент вставляет пользователь.
func buildSuggestedCommandsTab(c *serviceTabCtx) fyne.CanvasObject {
	s := c.s
	recipe, ok := core.CommandsRecipe(s.Platform, s.Paths)
	guides := serviceGuidesRow(c.v.win, locale.T("Guide:"), guideLxdConfig)
	if !ok {
		return serviceVBox(serviceNoteLabel(locale.T("no recipe for this init"), widget.MediumImportance), guides)
	}
	code := serviceCodeBlock(recipe)
	codeCopy := NewCopyButton("Copy the command", func() (string, bool) { return code.Text, code.Text != "" })
	box := serviceVBox(
		serviceNoteLabel(locale.T(serviceSuggestedLeadText), widget.MediumImportance),
		serviceMultilineRow(c.v.wheel, codeCopy, code),
		serviceNoteLabel(locale.T(serviceSuggestedNoteText), widget.MediumImportance),
	)
	if s.Paths.Executable.Default && s.Platform.GOOS == "linux" {
		serviceAdd(box, serviceNoteLabel(locale.T(serviceSuggestedExeText), widget.LowImportance))
	}
	serviceAdd(box, c.step(1, locale.T("Edit daemon.json"), "", core.ServiceStepEditDaemonJSON, false))
	if c.v.rows.Restart != nil {
		// Строка рестарта локальной службы — один объект, и он уже стоит в
		// Not running: второй родитель сломал бы раскладку, поэтому переход.
		serviceAdd(box, serviceStepTitle(serviceNumbered(2, locale.T("Restart the service"))),
			c.goTo(locale.T("Open Not running"), serviceTabNotRunning))
	} else {
		serviceAdd(box, c.step(2, locale.T("Restart the service"), "", core.ServiceStepRestart, true))
	}
	serviceAdd(box, guides)
	return box
}

// -------------------------------------------------------------------- Pairing

func buildPairingTab(c *serviceTabCtx) fyne.CanvasObject {
	s := c.s
	rows := c.v.rows
	box := serviceVBox(servicePairingStatus(s), serviceNoteLabel(locale.T(serviceRepairWhenText), widget.MediumImportance))

	if rows.FreshInvite != nil {
		serviceAdd(box, serviceTitled(serviceNumbered(1, locale.T("Mint an invite")), rows.FreshInvite))
	} else if st := c.step(1, locale.T("Mint an invite on the machine"), "", core.ServiceStepClientAdd, false); st != nil {
		serviceAdd(box, st)
	}
	if rows.Pair != nil {
		serviceAdd(box, serviceTitled(serviceNumbered(2, locale.T("Paste what it printed")), rows.Pair))
	} else {
		f := c.v.pairFormFor()
		serviceAdd(box, serviceVBox(
			serviceStepTitle(serviceNumbered(2, locale.T("Paste what it printed"))),
			c.v.wheel.Wrap(container.NewBorder(nil, nil, nil, f.btn, f.invite)),
			f.advanced.Block,
			f.status,
		))
	}
	if rows.Address != nil {
		serviceAdd(box, serviceTitled(locale.T("Daemon address"), rows.Address))
	}

	serviceAdd(box, c.v.section("pair_list", locale.T("Who is trusted"), serviceVBox(
		c.step(0, "", "", core.ServiceStepClientList, false),
	)))
	serviceAdd(box, c.v.section("pair_revoke", locale.T("Revoke a client"), serviceVBox(
		serviceNoteLabel(locale.T(serviceRevokeDangerText), widget.DangerImportance),
		c.step(0, "", "", core.ServiceStepClientRemove, true),
	)))

	var secret fyne.CanvasObject = rows.Secret
	if secret == nil {
		entry := c.v.secretEntryFor()
		save := widget.NewButton(locale.T("Save"), func() {
			if err := c.v.src.SetSecret(entry.Text); err != nil {
				dialogs.ShowError(c.v.win, err)
				return
			}
			entry.SetText("")
			dialogs.ShowInfo(c.v.win, locale.T("Bearer secret"), locale.T("Saved. It is used on the next connect."))
		})
		secret = c.v.wheel.Wrap(container.NewBorder(nil, nil, nil, save, entry))
	}
	serviceAdd(box, c.v.section("pair_plain", locale.T("Plain mode (tls:false): Bearer secret"), serviceVBox(
		serviceNoteLabel(locale.T(serviceSecretHintText), widget.MediumImportance),
		secret,
	)))
	serviceAdd(box, serviceGuidesRow(c.v.win, locale.T("Guide:"), guideLxdPairing))
	return box
}

// servicePairingStatus — состояние сопряжения по классу ошибки связи.
func servicePairingStatus(s serviceSnapshot) fyne.CanvasObject {
	switch {
	case !s.Loaded:
		return nil
	case !s.Paired:
		return fynewidget.NewLevelLabel(locale.T("Not paired yet"), widget.DangerImportance)
	case s.Connected && s.Reachable:
		return fynewidget.NewLevelLabel(locale.T("Paired · certificate ok"), widget.SuccessImportance)
	case !s.Connected:
		return serviceNoteLabel(locale.T("Paired — connect to check the certificate."), widget.MediumImportance)
	}
	switch s.Reach {
	case core.ReachCertChanged:
		return fynewidget.NewLevelLabel(locale.Tf("The daemon's certificate changed: %s", s.Err), widget.DangerImportance)
	case core.ReachNotTrusted:
		return fynewidget.NewLevelLabel(locale.Tf("The daemon does not trust this launcher: %s", s.Err), widget.DangerImportance)
	case core.ReachChannelMismatch:
		return fynewidget.NewLevelLabel(locale.Tf("The TLS mode does not match the daemon's: %s", s.Err), widget.DangerImportance)
	}
	return serviceNoteLabel(locale.T("Paired — the daemon does not answer, so the certificate cannot be checked now."), widget.MediumImportance)
}

// ------------------------------------------------------------------ Reference

func buildReferenceTab(c *serviceTabCtx) fyne.CanvasObject {
	s := c.s
	p := s.Paths
	sep := "/"
	if s.Platform.Init == core.ServiceInitSCM {
		sep = `\`
	}
	stateFile := func(name string) core.ServicePath {
		return core.ServicePath{Value: strings.TrimRight(p.StateDir.Value, sep) + sep + name, Default: p.StateDir.Default}
	}

	pathsTitle := locale.T(servicePathsDefaultText)
	switch {
	case s.PassportLive:
		pathsTitle = locale.T(servicePathsLiveText)
	case !s.PassportAt.IsZero():
		pathsTitle = locale.Tf(servicePathsAgoText, serviceSinceLabel(s.PassportAt))
	}
	paths := fynewidget.NewInfoList()
	paths.AddObject(locale.T("Core binary"), serviceRefPathValue(p.Executable))
	paths.AddObject(locale.T("Service"), serviceRefPathValue(p.ServiceFile))
	paths.AddObject(locale.T("State dir"), serviceRefPathValue(p.StateDir))
	paths.AddObject(locale.T("Settings"), serviceRefPathValue(stateFile("daemon.json")))
	paths.AddObject(locale.T("Last-good"), serviceRefPathValue(stateFile("last_good.json")))
	paths.AddObject(locale.T("Log"), serviceRefPathValue(p.LogPath))
	if p.ServiceBinary.Value != "" {
		paths.AddObject(locale.T("Service binary"), serviceRefPathValue(p.ServiceBinary))
	}
	if p.InstallRecord.Value != "" {
		paths.AddObject(locale.T("Install record"), serviceRefPathValue(p.InstallRecord))
	}
	// Каталоги демона (lx.53+): строка — только когда демон их сообщил.
	for _, d := range []struct {
		name string
		path core.ServicePath
	}{
		{locale.T("Core dir"), p.CoreDir},
		{locale.T("Resources"), p.ResourcesDir},
		{locale.T("Tailscale"), p.TailscaleDir},
		{locale.T("Taildrop inbox"), p.TaildropDir},
	} {
		if d.path.Value != "" {
			paths.AddObject(d.name, serviceRefPathValue(d.path))
		}
	}

	tls := locale.T("not reported")
	if p.TLS != nil {
		tls = fmt.Sprintf("%t", *p.TLS)
	}
	keys := serviceDaemonJSONKeys(s.Running)
	daemonJSON := fynewidget.NewInfoList()
	serviceRefValue(daemonJSON, keys.listen, locale.T("where it answers"), p.Listen.Value)
	serviceRefValue(daemonJSON, keys.tls, locale.T("mTLS on/off"), tls)
	serviceRefValue(daemonJSON, keys.secret, locale.T("Bearer for tls:false"), locale.T("shown on the machine only"))
	serviceRefValue(daemonJSON, keys.logFile, locale.T("log path"), p.LogPath.Value)
	serviceRefValue(daemonJSON, keys.logMax, locale.T("rotation: size MB / backups / age h"), "1 / 1 / 24")

	liveLog := ttwidget.NewButton(locale.T("Live log window"), func() { c.v.src.OpenLiveLog(c.v.win) })
	if !s.LiveLog {
		liveLog.Disable()
		liveLog.SetToolTip(locale.T("Connect first: the log streams over the machine's channel."))
	} else {
		liveLog.SetToolTip(locale.T("The core's log, live, while the daemon answers"))
	}

	return serviceVBox(
		serviceStepTitle(pathsTitle),
		paths.Object(),
		widget.NewSeparator(),
		serviceStepTitle(locale.T(serviceDaemonJSONText)),
		daemonJSON.Object(),
		c.step(0, locale.T("Show it"), "", core.ServiceStepShowConfig, false),
		widget.NewSeparator(),
		serviceStepTitle(locale.T("Logs")),
		container.NewHBox(liveLog),
		c.step(0, locale.T("Follow the log"), "", core.ServiceStepLogFollow, false),
		c.step(0, locale.T("Who holds the port"), "", core.ServiceStepPortOwner, false),
		serviceGuidesRow(c.v.win, locale.T("Guide:"), guideDaemonRemote, guideLxdConfig),
	)
}

// serviceDaemonJSONSections — первое ядро, у которого daemon.json по секциям
// (SPEC 180 ядра): старый плоский файл оно читает и переписывает само.
const serviceDaemonJSONSections = "1.14.8-lx.53"

// daemonJSONKeys — имена ключей daemon.json для справки окна.
type daemonJSONKeys struct {
	listen, tls, secret, logFile, logMax string
}

// serviceDaemonJSONKeys — ключи под версию ядра демона: у ядра старше lx.53
// плоские, иначе (и когда версия не известна) — по секциям.
func serviceDaemonJSONKeys(running string) daemonJSONKeys {
	if core.CompareCoreVersion(running, serviceDaemonJSONSections) == core.CoreVersionOlder {
		return daemonJSONKeys{listen: "listen", tls: "tls", secret: "secret", logFile: "log_file", logMax: "log_max_*"} // l10n-exempt: daemon.json keys
	}
	return daemonJSONKeys{listen: "api.listen", tls: "api.tls", secret: "api.secret", logFile: "daemon.log.file", logMax: "daemon.log.max_*"} // l10n-exempt: daemon.json keys
}

// serviceRefPath — строка пути: значение, пометка default и ⧉.
func serviceRefPathValue(p core.ServicePath) fyne.CanvasObject {
	value := widget.NewLabel(p.Value)
	value.Wrapping = fyne.TextWrapBreak
	right := container.NewHBox()
	if p.Default {
		mark := fynewidget.NewLabel(locale.T("default"))
		mark.Importance = widget.LowImportance
		right.Add(mark)
	}
	copyBtn := NewCopyButton("Copy the path", func() (string, bool) { return p.Value, p.Value != "" })
	copyBtn.Importance = widget.LowImportance
	right.Add(copyBtn)
	return container.NewBorder(nil, nil, nil, right, value)
}

// serviceRefValue — ключ daemon.json: что он значит и значение у машины.
func serviceRefValue(list *fynewidget.InfoList, key, meaning, value string) {
	text := meaning
	if value != "" {
		text += ":  " + value
	}
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	list.AddObject(key, l)
}
