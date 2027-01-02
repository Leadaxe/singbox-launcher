package core

// machine_auto_deploy.go — SPEC 164: автообновление подписок удалённых машин
// и авто-деплой, когда изменились только узлы.
//
// Обход идёт из петли автообновления (auto_update.go) после локального
// обхода, последовательно по машинам с флагом AutoDeploySubscriptions. Сеть
// — только к ним: флаг и есть согласие на фоновые вызовы (правило heartbeat
// «без спроса к записям реестра не ходить»). Пересборка — тем же шагом, что
// Save Мастера машины (MachineConfigRebuildFunc), доставка — той же
// цепочкой, что кнопка Deploy (RemoteRegistry.Deploy).

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"singbox-launcher/core/events"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
)

const (
	// autoDeployHealthTimeout — срок health-опроса машины в обходе: фоновый
	// тик не имеет права висеть на зависшей машине до минуты.
	autoDeployHealthTimeout = 10 * time.Second
	// autoDeployRefreshRetryDelay — задержка одного повтора фетча после
	// провала (как у локального автообновления). Повтор только освежает
	// файл состояния — деплоит исключительно тик обхода.
	autoDeployRefreshRetryDelay = 15 * time.Second
)

// runMachineSweep — §4.2 SPEC 164: обход машин с флагом авто-деплоя.
// Блокирующий, сеть; зовётся из горутины петли автообновления.
func (ac *AppController) runMachineSweep(trigger string) {
	if ac.FileService == nil || ac.ConfigService == nil {
		return
	}
	registry := services.NewRemoteRegistry(ac.FileService.Layout.Data)
	list, err := registry.List()
	if err != nil {
		debuglog.WarnLog("auto-deploy[%s]: read registry: %v", trigger, err)
		return
	}
	considered, deployed, skipped, failed := 0, 0, 0, 0
	for _, d := range list {
		if !d.AutoDeploySubscriptions {
			continue
		}
		if ac.IsStorageSwitching() {
			debuglog.DebugLog("auto-deploy[%s]: data move in progress, stopping sweep", trigger)
			return
		}
		considered++
		out := ac.AutoDeployMachine(d, trigger, false)
		switch out.Result {
		case services.AutoDeployApplied:
			deployed++
		case services.AutoDeploySkipped, services.AutoDeployNotConfigured:
			skipped++
		default:
			failed++
		}
	}
	if considered == 0 {
		return
	}
	debuglog.InfoLog("auto-deploy[%s]: %d machine(s): %d deployed, %d skipped, %d failed",
		trigger, considered, deployed, skipped, failed)
}

// AutoDeployMachine — §4.2.2 SPEC 164 для одной машины. force — фетчить все
// подписки машины, не только устаревшие (ручной запуск из Debug API).
// Блокирующий, сеть. Итог ложится в журнал машины (LastAutoDeploy), в лог и
// — кроме skipped/not_configured — в событие MachineAutoDeploy.
func (ac *AppController) AutoDeployMachine(d services.RemoteDaemon, trigger string, force bool) services.MachineAutoDeployOutcome {
	registry := services.NewRemoteRegistry(ac.FileService.Layout.Data)
	out := ac.autoDeployMachine(registry, d, trigger, force)
	if err := registry.SetLastAutoDeploy(d.ID, out.Record(time.Now())); err != nil {
		debuglog.WarnLog("auto-deploy[%s]: %s: record outcome: %v", trigger, d.ID, err)
	}
	switch out.Result {
	case services.AutoDeployApplied:
		debuglog.InfoLog("auto-deploy[%s]: %s: applied %s (%s)", trigger, d.Name, sha12(out.SHAAfter), out.Note)
	case services.AutoDeploySkipped, services.AutoDeployNotConfigured:
		debuglog.InfoLog("auto-deploy[%s]: %s: %s — %s", trigger, d.Name, out.Result, out.Note)
	default:
		debuglog.WarnLog("auto-deploy[%s]: %s: %s — %s", trigger, d.Name, out.Result, out.Note)
	}
	// Несобравшийся конфиг пробуют на каждом тике; о той же причине второй раз
	// не уведомляют.
	repeated := repeatedBuildFailure(d.LastAutoDeploy, out)
	if ac.EventBus != nil && !repeated && out.Result != services.AutoDeploySkipped && out.Result != services.AutoDeployNotConfigured {
		ac.EventBus.Publish(events.Event{
			Kind: events.MachineAutoDeploy,
			Payload: events.MachineAutoDeployPayload{
				ID: d.ID, Name: d.Name, Result: out.Result, SHA: out.SHAAfter, Note: out.Note, Code: out.Code,
			},
		})
	}
	return out
}

func (ac *AppController) autoDeployMachine(registry *services.RemoteRegistry, d services.RemoteDaemon,
	trigger string, force bool) services.MachineAutoDeployOutcome {
	// 1. Машина должна отвечать до того, как мы тратим сеть на подписки.
	h := registry.HealthWithin(d.ID, autoDeployHealthTimeout)
	if h.Err != "" {
		return services.MachineAutoDeployOutcome{Result: services.AutoDeployUnreachable, Note: h.Err}
	}
	return ac.autoDeployHealthyMachine(registry, d, h, trigger, force)
}

// autoDeployHealthyMachine — шаги 2–7: машина ответила, h — её состояние.
func (ac *AppController) autoDeployHealthyMachine(registry *services.RemoteRegistry, d services.RemoteDaemon,
	h services.RemoteHealth, trigger string, force bool) services.MachineAutoDeployOutcome {
	dataDir := ac.FileService.Layout.Data
	configPath := platform.GetRemoteConfigPathFor(dataDir, d.ID)

	// 2. Конфиг до обхода: его sha и есть «что пользователь оставил».
	shaBefore := fileSHA256(configPath)
	if shaBefore == "" {
		return services.MachineAutoDeployOutcome{Result: services.AutoDeployNotConfigured,
			Note: "no built config — run Configure first"}
	}

	// 3. Подписки профиля машины.
	statePath := platform.GetWizardStatePathFor(dataDir, constants.ConfigTargetRemote, d.ID)
	setProgress := func(p services.AutoDeployProgress) {
		if err := registry.SetAutoDeployProgress(d.ID, p); err != nil {
			debuglog.WarnLog("auto-deploy[%s]: %s: record progress: %v", trigger, d.Name, err)
		}
	}
	progress := services.AutoDeployProgress{}
	if d.AutoDeployProgress != nil {
		progress = *d.AutoDeployProgress
	} else if st, err := state.Load(statePath); err == nil {
		// Первый обход машины: точка отсчёта — узлы до загрузки. Пересборка без
		// новых узлов могла бы отправить изменения, к подпискам не относящиеся.
		progress.NodesSHA = subscriptionNodesDigest(st)
		setProgress(progress)
	}
	settings := locale.LoadSettings(dataDir.Bin())
	res, err := ac.ConfigService.refreshStaleSubscriptionsAt(statePath, settings, force, time.Now().UTC())
	if err != nil {
		return services.MachineAutoDeployOutcome{Result: services.AutoDeployFailed, SHABefore: shaBefore,
			Note: "refresh subscriptions: " + err.Error()}
	}
	if len(res.Changed) > 0 && ac.EventBus != nil {
		ac.EventBus.Publish(events.Event{
			Kind: events.StateChanged,
			Payload: events.StateChangedPayload{
				Changed: []string{"sources"}, Source: events.StateSourceAutoUpdate,
				Target: constants.ConfigTargetRemote, MachineID: d.ID,
			},
		})
	}
	failNote := ""
	if len(res.Failed) > 0 {
		ids := make([]string, 0, len(res.Failed))
		for id, msg := range res.Failed {
			ids = append(ids, id+": "+msg)
		}
		sort.Strings(ids)
		failNote = "subscription fetch failed (" + strings.Join(ids, "; ") + ")"
	}
	if res.FirstFailure {
		// Первый сбой подряд — этот тик ждёт повтора: он может принести
		// недостающее, и машину не придётся перезапускать дважды. Подписка,
		// которая уже была в ошибке, остальные не задерживает.
		ac.scheduleMachineRefreshRetry(d, trigger)
		return services.MachineAutoDeployOutcome{Result: services.AutoDeployFailed, SHABefore: shaBefore,
			Note: failNote + ", retry in " + autoDeployRefreshRetryDelay.String()}
	}

	// 4. Новее ли узлы того, что обход уже довёл до машины.
	st, err := state.Load(statePath)
	if err != nil {
		return services.MachineAutoDeployOutcome{Result: services.AutoDeployFailed, SHABefore: shaBefore,
			Note: "load state: " + err.Error()}
	}
	nodesSHA := subscriptionNodesDigest(st)
	settled := services.AutoDeployProgress{NodesSHA: nodesSHA}
	skip := func(shaAfter, note string) services.MachineAutoDeployOutcome {
		if failNote != "" {
			note += "; " + failNote
		}
		return services.MachineAutoDeployOutcome{Result: services.AutoDeploySkipped, SHABefore: shaBefore,
			SHAAfter: shaAfter, Note: note}
	}
	// Конфиг на диске собрал сам обход поверх того, что работает на машине:
	// для правила «не отправлять собранное пользователем» точка отсчёта —
	// работающий конфиг.
	base := shaBefore
	unsent := progress.BuiltSHA != "" && progress.BuiltSHA == shaBefore && progress.BaseSHA == h.ActiveSHA
	if unsent {
		base = h.ActiveSHA
	}
	// Собранное, но не отправленное прежней версией лаунчера собирается заново.
	nodesNewer := progress.NodesSHA != nodesSHA || unsent && registry.SavedConfigStale(d.ID)
	// Набор правил, не скачавшийся при Save, оставил машину без правила:
	// обход качает его снова, а скачался — собирает конфиг заново.
	ruleSetsNewer := ac.EnsureMachineRuleSets(d.ID) || ac.machineRuleSetsNewer(d.ID, configPath)
	if !nodesNewer && !ruleSetsNewer && !unsent {
		return skip(shaBefore, "subscriptions unchanged")
	}

	// 5. Пересборка тем же шагом, что Save Мастера машины. Неудача точку не
	// двигает: узлы ждут следующего тика.
	if nodesNewer || ruleSetsNewer {
		if ac.MachineConfigRebuildFunc == nil {
			return services.MachineAutoDeployOutcome{Result: services.AutoDeployBuildFailed, SHABefore: shaBefore,
				Note: "config builder is not available (headless)"}
		}
		restore := keepConfigFile(configPath)
		var leftOut services.MachineLeftOut // список прежнего файла
		if cur, ok, err := registry.Get(d.ID); err == nil && ok && cur.LeftOut != nil {
			leftOut = *cur.LeftOut
		}
		step, end := services.TrackDeploy(d.ID)
		step(services.DeployProgress{Stage: services.DeployBuilding})
		_, err := ac.MachineConfigRebuildFunc(d.ID)
		end()
		if err != nil {
			// Отвергнутый ядром конфиг сборка пишет на диск: ручному Deploy он
			// нужен, судья — ядро машины. Обход отправляет без человека, поэтому
			// возвращает прежний файл, и «собран обходом» не ставится.
			// Файл не вернулся — на диске новый, и список при нём уже новый.
			if restore() {
				if err := registry.SetLeftOut(d.ID, leftOut.ConfigSHA, leftOut.Rules); err != nil {
					debuglog.WarnLog("auto-deploy: %s: left-out rules not restored: %v", d.ID, err)
				}
			}
			code, note := machineBuildFailure(err)
			return services.MachineAutoDeployOutcome{Result: services.AutoDeployBuildFailed, SHABefore: shaBefore,
				Note: note, Code: code}
		}
	}

	// 6. Изменился ли конфиг и можно ли его отправить (§3.3–3.4).
	shaAfter := fileSHA256(configPath)
	if shaAfter == "" || shaAfter == base {
		setProgress(settled)
		return skip(shaAfter, "config unchanged")
	}
	if ok, reasons := autoDeployDecision(base, shaAfter, h, d.CoreWarnAck, constants.RequiredCoreVersion); !ok {
		if base == h.ActiveSHA {
			// Машина не готова: собранное ждёт следующего тика.
			setProgress(services.AutoDeployProgress{NodesSHA: nodesSHA, BuiltSHA: shaAfter, BaseSHA: h.ActiveSHA})
		} else {
			// Ждёт ручного Deploy; новые узлы уже в собранном конфиге.
			setProgress(settled)
		}
		return skip(shaAfter, strings.Join(reasons, "; "))
	}

	// 7. Доставка той же цепочкой, что кнопка Deploy.
	// Попытка одна: сорвавшуюся доставку повторяет кнопка Deploy или следующее
	// изменение узлов.
	setProgress(settled)
	dres, err := registry.Deploy(d.ID, nil)
	if err != nil {
		return services.MachineAutoDeployOutcome{Result: services.AutoDeployFailed, SHABefore: shaBefore,
			SHAAfter: shaAfter, Note: "deploy: " + err.Error()}
	}
	note := "nodes loaded earlier"
	if ruleSetsNewer {
		note = "rule-sets downloaded"
	}
	if len(res.Changed) > 0 {
		note = fmt.Sprintf("%d subscription(s) changed: %s", len(res.Changed), strings.Join(res.Titles, ", "))
	}
	if failNote != "" {
		note += "; " + failNote
	}
	if len(dres.ResourcesKept) > 0 {
		note += fmt.Sprintf("; %d rule-set(s) kept at the previous version (referenced by the machine's config): %s",
			len(dres.ResourcesKept), strings.Join(dres.ResourcesKept, ", "))
	}
	if len(dres.ResourcesRejected) > 0 {
		note += fmt.Sprintf("; %d rule-set(s) rejected by the machine, the previous files stay: %s",
			len(dres.ResourcesRejected), strings.Join(dres.ResourcesRejected, "; "))
	}
	for _, s := range dres.Refused {
		note += "; the service turned off " + s.Name
		if s.Node != "" {
			note += " of " + s.Node
		}
	}
	return services.MachineAutoDeployOutcome{Result: services.AutoDeployApplied, SHABefore: shaBefore,
		SHAAfter: dres.ConfigSHA, Deployed: true, Note: note}
}

// autoDeployDecision — чистое решение §3.3–3.4 SPEC 164: деплоить ли
// пересобранный конфиг машины без участия пользователя. Возвращает ok и
// причины отказа словами журнала (англ., не локализуются).
func autoDeployDecision(shaBefore, shaAfter string, h services.RemoteHealth,
	coreWarnAck, requiredCore string) (bool, []string) {
	var reasons []string
	if shaBefore == "" || shaAfter == "" || shaBefore == shaAfter {
		reasons = append(reasons, "config unchanged")
	}
	if shaBefore != h.ActiveSHA {
		reasons = append(reasons, "built config differed from active before refresh (manual Deploy expected)")
	}
	if h.CoreStatus != "started" {
		reasons = append(reasons, "core status "+emptyAs(h.CoreStatus, "unknown"))
	}
	if h.ActiveSHA != h.LastGoodSHA {
		reasons = append(reasons, "active config is not last-good")
	}
	if h.InterruptedApply {
		reasons = append(reasons, "previous apply was interrupted")
	}
	if CompareCoreVersion(h.Version, requiredCore) == CoreVersionOlder && coreWarnAck != h.Version {
		reasons = append(reasons, "core "+h.Version+" older than required "+requiredCore)
	}
	return len(reasons) == 0, reasons
}

// scheduleMachineRefreshRetry — один повтор фетча подписок машины через 15 с
// после первого провала подряд. Качаются устаревшие, а значит и упавшие
// (sourceIsStale). Повтор только освежает файл состояния (деплой — дело
// следующего тика), поэтому исход не публикуется.
func (ac *AppController) scheduleMachineRefreshRetry(d services.RemoteDaemon, trigger string) {
	time.AfterFunc(autoDeployRefreshRetryDelay, func() {
		if ac.ConfigService == nil || ac.FileService == nil || ac.IsStorageSwitching() {
			return
		}
		dataDir := ac.FileService.Layout.Data
		statePath := platform.GetWizardStatePathFor(dataDir, constants.ConfigTargetRemote, d.ID)
		settings := locale.LoadSettings(dataDir.Bin())
		res, err := ac.ConfigService.refreshStaleSubscriptionsAt(statePath, settings, false, time.Now().UTC())
		if err != nil || len(res.Failed) > 0 {
			debuglog.WarnLog("auto-deploy[%s-retry]: %s: subscriptions still failing (next attempt at next heartbeat)", trigger, d.Name)
			return
		}
		debuglog.InfoLog("auto-deploy[%s-retry]: %s: subscriptions refreshed, %d changed (deploy at next heartbeat)", trigger, d.Name, len(res.Changed))
	})
}

// keepConfigFile запоминает файл и отдаёт функцию, которая возвращает его, если
// он сменился. Время изменения прежнее: по нему видно, что набор правил скачан
// позже сборки (machineRuleSetsNewer). false — прежнего файла на диске нет: его
// не было или он не записался.
func keepConfigFile(path string) func() bool {
	raw, err := os.ReadFile(path)
	info, statErr := os.Stat(path)
	return func() bool {
		if err != nil || statErr != nil {
			return false
		}
		if now, rerr := os.ReadFile(path); rerr == nil && bytes.Equal(now, raw) {
			return true
		}
		tmp := path + ".restore"
		werr := os.WriteFile(tmp, raw, platform.DefaultFileMode)
		if werr == nil {
			_ = os.Chtimes(tmp, info.ModTime(), info.ModTime())
			werr = platform.ReplaceFile(tmp, path)
		}
		if werr != nil {
			_ = os.Remove(tmp)
			debuglog.WarnLog("auto-deploy: restore %s: %v", path, werr)
		}
		return werr == nil
	}
}

// fileSHA256 — sha256 файла ("" — нет файла или не читается).
func fileSHA256(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// sha12 — первые 12 hex-символов sha256 для лога (свой, потому что
// shortSHA живёт в darwin-файле демона).
func sha12(sum string) string {
	if len(sum) > 12 {
		return sum[:12]
	}
	return sum
}

func emptyAs(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
