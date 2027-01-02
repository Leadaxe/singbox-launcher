// File machine_deploy.go — Deploy машины: отправка её конфига, итог, исход
// автоматического деплоя и расхождение собранного конфига с работающим.
package ui

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	coreconfig "singbox-launcher/core/config"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/events"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	machinesDeployMissingText = "No config built for %s yet. Press Configure on its row, set it up and press Save — that writes the config this button sends."
	powerDeployBodyText       = "Send the config to %s (%d bytes)? The daemon validates it before swapping the instance and rolls back to last-good if the new one fails to start."
	machinesDeployOldCoreText = "%s runs core %s; this launcher builds configs for %s. The old core may reject them — it will then roll back to the last working config."
)

// builtConfigSum — sha256 файла вместе с ключом, по которому он посчитан.
type builtConfigSum struct {
	modTime time.Time
	size    int64
	sum     string
}

// onAutoDeploy — исход авто-деплоя машины (SPEC 164 §4.3): уведомление
// системы без диалога (пользователь не смотрит на окно) и перерисовка
// строки; у активной машины после applied ядро перезапустилось — список
// узлов перечитывается, как после Deploy кнопкой.
func (p *machineListPanel) onAutoDeploy(payload events.MachineAutoDeployPayload) {
	title := locale.Tf("Auto-deploy: %s", payload.Name)
	var body string
	switch payload.Result {
	case services.AutoDeployApplied:
		body = locale.T("Config updated from subscriptions and applied.")
	case services.AutoDeployUnreachable:
		body = locale.Tf("Machine unreachable: %s", payload.Note)
	default:
		body = locale.Tf("Failed: %s", services.AutoDeployNoteText(payload.Code, subscription.ShortAddresses(payload.Note)))
	}
	if !platform.SendNotification(title, body) {
		if app := fyne.CurrentApp(); app != nil {
			app.SendNotification(&fyne.Notification{Title: title, Content: body})
		}
	}
	fyne.Do(func() {
		p.Reload()
		if payload.Result != services.AutoDeployApplied {
			return
		}
		if activeID, _, ok := GetLxdRemoteOverride(); ok && activeID == payload.ID {
			p.loadNodes()
		}
	})
}

// deployTo отправляет машине ЕЁ СОБСТВЕННЫЙ конфиг (§2.4).
//
// Путь считается от ID той же строки, из которой нажали, — поэтому промах
// «собрал для одной, задеплоил на другую» тут невозможен по конструкции, а не
// по проверке.
//
// Настройки новее собранного конфига — сначала сборка: без неё уехал бы прежний
// конфиг. Не собрался или своё ядро его отвергло — причина на экране, машине
// ничего не отправлено.
func (p *machineListPanel) deployTo(d services.RemoteDaemon) {
	if !p.unbuilt[d.ID] {
		p.deployBuilt(d)
		return
	}
	if p.building[d.ID] {
		return
	}
	p.building[d.ID] = true
	p.redrawRows()
	go func() {
		_, err := p.ac.RebuildMachineConfig(d.ID)
		unbuilt := p.refreshUnbuilt(d.ID)
		fyne.Do(func() {
			delete(p.building, d.ID)
			p.unbuilt[d.ID] = unbuilt
			p.redrawRows()
			if err != nil {
				debuglog.WarnLog("machine list: build before deploy %q: %v", d.ID, err)
				dialogs.ShowError(p.ac.UIService.MainWindow, err)
				return
			}
			p.deployBuilt(d)
		})
	}()
}

// onDeployProgress — этап Deploy из core; nil — всё закончилось.
func (p *machineListPanel) onDeployProgress(id string, progress *services.DeployProgress) {
	fyne.Do(func() {
		if progress == nil {
			delete(p.deploying, id)
		} else {
			p.deploying[id] = *progress
		}
		if row := p.rows[id]; row != nil {
			activeID, _, _ := GetLxdRemoteOverride()
			row.update(row.d, id == activeID)
		}
	})
}

// deployStageText — что сейчас делается с машиной; "" — ничего.
func (p *machineListPanel) deployStageText(id string) string {
	progress, ok := p.deploying[id]
	switch {
	case ok && progress.Stage == services.DeployRuleSets:
		return locale.T("Updating rule sets…")
	case ok && progress.Stage == services.DeploySending:
		return locale.Tf("Sending rule sets… %d of %d", progress.Done, progress.Total)
	case ok && progress.Stage == services.DeployApplying:
		return locale.T("Applying the config…")
	case ok || p.building[id]:
		return locale.T("Building the config…")
	}
	return ""
}

// unbuiltAnswer — ответ refreshUnbuilt и файлы, по которым он посчитан.
type unbuiltAnswer struct {
	files string
	stale bool
}

// refreshUnbuilt — новее ли настройки машины её собранного конфига. Файлы не
// менялись — прежний ответ: опрос идёт каждые несколько секунд, а разбор
// состояния большой машины стоит дорого. Не для UI-потока.
func (p *machineListPanel) refreshUnbuilt(id string) bool {
	data := p.ac.FileService.Layout.Data
	files := ""
	for _, path := range []string{platform.GetWizardStatePathFor(data, constants.ConfigTargetRemote, id), platform.GetRemoteConfigPathFor(data, id)} {
		if fi, err := os.Stat(path); err == nil {
			files += fmt.Sprintf("%d:%d;", fi.ModTime().UnixNano(), fi.Size())
		}
	}
	if d, ok, err := p.registry.Get(id); err == nil && ok && d.Built != nil {
		files += d.Built.ConfigSHA + d.Built.StatePrint
	}
	p.unbuiltMu.Lock()
	defer p.unbuiltMu.Unlock()
	if seen, ok := p.unbuiltSeen[id]; ok && seen.files == files {
		return seen.stale
	}
	stale := p.registry.SavedConfigStale(id)
	p.unbuiltSeen[id] = unbuiltAnswer{files: files, stale: stale}
	return stale
}

// deployBuilt отправляет собранный конфиг: вопрос, затем доставка.
func (p *machineListPanel) deployBuilt(d services.RemoteDaemon) {
	path := platform.GetRemoteConfigPathFor(p.ac.FileService.Layout.Data, d.ID)
	config, err := os.ReadFile(path)
	if err != nil {
		// Конфиг ещё не собирали. Говорим, что делать, вместо сырой ошибки
		// чтения — и указываем на Configure ИМЕННО этой машины.
		dialog.ShowInformation(locale.TN(1, "Deploy config"),
			locale.Tf(machinesDeployMissingText, d.Name), p.ac.UIService.MainWindow)
		return
	}
	// Ядро машины старее требуемого — вместо обычного подтверждения
	// предупреждение с «Deploy anyway» (SPEC 161 §4.3): старое ядро может
	// отвергнуть конфиг и откатиться на last-good. Запрета нет.
	version := p.health[d.ID].Version
	if core.CompareCoreVersion(version, constants.RequiredCoreVersion) == core.CoreVersionOlder && d.CoreWarnAck != version {
		p.confirmDeployOldCore(d, version, config)
		return
	}
	dialog.ShowConfirm(
		locale.TN(1, "Deploy config"),
		locale.Tf(powerDeployBodyText, d.Name, len(config)),
		func(ok bool) {
			if ok {
				p.runDeploy(d, config)
			}
		}, p.ac.UIService.MainWindow)
}

// runDeploy отправляет конфиг машине в горутине и показывает итог.
func (p *machineListPanel) runDeploy(d services.RemoteDaemon, config []byte) {
	go func() {
		// Вся цепочка (ресурсы строго раньше конфига) — в
		// services.Deploy: её же зовёт Debug API, поэтому «через API
		// деплоится не так, как кнопкой» невозможно (SPEC 100).
		res, deployErr := p.registry.Deploy(d.ID, config)
		fyne.Do(func() {
			if deployErr != nil {
				debuglog.WarnLog("machine list: deploy %q: %v", d.ID, deployErr)
				dialog.ShowError(deployErr, p.ac.UIService.MainWindow)
				return
			}
			msg := locale.Tf("Config applied on %s.", d.Name)
			if len(res.ResourcesKept) > 0 {
				msg += "\n\n" + locale.Tf("%d rule-set(s) on the machine stay at the previous version because its config references them: %s.",
					len(res.ResourcesKept), keptResourceNames(res.ResourcesKept))
			}
			if len(res.ResourcesRejected) > 0 {
				msg += "\n\n" + locale.Tf("%d rule-set(s) were rejected by the machine and stay at the previous version there:", len(res.ResourcesRejected)) +
					"\n" + rejectedResourceLines(res.ResourcesRejected)
			}
			if len(res.Refused) > 0 {
				platform, _ := remoteServicePlatform(d)
				showRefusedSettings(p.ac.UIService.MainWindow, locale.TN(1, "Deploy config"), msg,
					res.Refused, core.AllowSettingsOnMachine(d, platform, res.Refused), false)
			} else {
				dialog.ShowInformation(locale.TN(1, "Deploy config"), msg, p.ac.UIService.MainWindow)
			}
			p.Reload()
		})
	}()
}

// keptResourceNames — имена оставленных наборов для сообщения: не больше
// пяти, остальное счётчиком.
func keptResourceNames(names []string) string {
	const shown = 5
	if len(names) <= shown {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:shown], ", ") + " " + locale.Tf("and %d more", len(names)-shown)
}

// rejectedResourceLines — отклонённые машиной наборы с причиной, по одному
// на строку: не больше пяти, остальное счётчиком.
func rejectedResourceLines(items []string) string {
	const shown = 5
	if len(items) <= shown {
		return strings.Join(items, "\n")
	}
	return strings.Join(items[:shown], "\n") + "\n" + locale.Tf("and %d more", len(items)-shown)
}

// confirmDeployOldCore — Deploy на машину со старым ядром (SPEC 161 §4.3):
// предупреждение, «How to update» (окно Service на вкладке Core), «Deploy
// anyway» и галка «не спрашивать для этой версии» — она запоминает версию
// в записи машины, и смена ядра возвращает предупреждение.
func (p *machineListPanel) confirmDeployOldCore(d services.RemoteDaemon, version string, config []byte) {
	win := p.ac.UIService.MainWindow
	text := fynewidget.NewLevelLabel(locale.Tf(machinesDeployOldCoreText, d.Name, version, constants.RequiredCoreVersion), widget.WarningImportance)
	ack := widget.NewCheck(locale.Tf("Don't ask again for %s on this machine", core.CoreBuildShort(version)), nil)

	var dlg dialog.Dialog
	howBtn := widget.NewButton(locale.T("How to update"), func() {
		dlg.Hide()
		OpenServiceWindow(p.ac, newRemoteServiceSource(p, d), serviceTabCore)
	})
	deployBtn := widget.NewButton(locale.T("Deploy anyway"), func() {
		dlg.Hide()
		if ack.Checked {
			if err := p.registry.SetCoreWarnAck(d.ID, version); err != nil {
				debuglog.WarnLog("machine list: save core warning ack %q: %v", d.ID, err)
			}
		}
		p.runDeploy(d, config)
	})
	deployBtn.Importance = widget.HighImportance
	dlg = dialogs.NewCustom(locale.Tf("Deploy to %s?", d.Name), container.NewVBox(text, ack),
		container.NewHBox(howBtn, deployBtn), locale.T("Cancel"), win)
	dlg.Resize(fyne.NewSize(520, 240))
	dlg.Show()
}

// builtConfigSHA — sha256 локально собранного config.json машины ("" — его
// ещё не собирали). Пересчитывает только при смене mtime/размера файла.
func (p *machineListPanel) builtConfigSHA(id string) string {
	path := platform.GetRemoteConfigPathFor(p.ac.FileService.Layout.Data, id)
	fi, err := os.Stat(path)
	if err != nil {
		delete(p.builtSums, id)
		return ""
	}
	if c, ok := p.builtSums[id]; ok && c.modTime.Equal(fi.ModTime()) && c.size == fi.Size() {
		return c.sum
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		debuglog.DebugLog("machine list: read built config %q: %v", id, err)
		delete(p.builtSums, id)
		return ""
	}
	sum := sha256.Sum256(raw)
	c := builtConfigSum{modTime: fi.ModTime(), size: fi.Size(), sum: hex.EncodeToString(sum[:])}
	p.builtSums[id] = c
	return c.sum
}

// configDrift — собранный здесь конфиг не тот, что работает на машине.
// Пустой active_sha (ядро без конфига) при собранном файле — тоже расхождение:
// сохранённое до машины не доехало.
func (p *machineListPanel) configDrift(id string, h services.RemoteHealth) bool {
	sum := p.builtConfigSHA(id)
	return sum != "" && sum != h.ActiveSHA
}

// builtForCore — ответ needsDeployForCore и то, по чему он посчитан.
type builtForCore struct {
	sum, version string
	other        bool
}

// needsDeployForCore — ядро на машине сменили, и собранный конфиг написан в форме
// другого: Deploy запишет его под ядро, которое отвечает. После него файл здесь —
// тот, что отправлен, и ответ снова «нет». Считается раз на файл и версию.
func (p *machineListPanel) needsDeployForCore(id string, h services.RemoteHealth) bool {
	sum := p.builtConfigSHA(id)
	if sum == "" || h.Err != "" || h.Version == "" {
		return false
	}
	if c, ok := p.builtForCore[id]; ok && c.sum == sum && c.version == h.Version {
		return c.other
	}
	raw, err := os.ReadFile(platform.GetRemoteConfigPathFor(p.ac.FileService.Layout.Data, id))
	if err != nil {
		return false
	}
	c := builtForCore{sum: sum, version: h.Version, other: !bytes.Equal(raw, coreconfig.GateConfigJSONForCore(raw, h.Version))}
	p.builtForCore[id] = c
	return c.other
}

// autoDeployRecordText — строка журнала авто-деплоя для окна ⓘ:
// «applied · 2h ago · 1 subscription(s) changed: …».
func autoDeployRecordText(rec services.AutoDeployRecord, now time.Time) string {
	parts := []string{rec.Result}
	if at, err := time.Parse(time.RFC3339, rec.At); err == nil {
		parts = append(parts, agoText(now.Sub(at)))
	}
	if rec.Note != "" {
		parts = append(parts, services.AutoDeployNoteText(rec.Code, subscription.ShortAddresses(rec.Note)))
	}
	return strings.Join(parts, " · ")
}
