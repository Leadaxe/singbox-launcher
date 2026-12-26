// Package presentation содержит слой представления визарда конфигурации.
//
// Файл presenter_save.go реализует Save-pipeline в state-only форме (SPEC 045 фаза 5.B).
//
// SaveConfig выполняет:
//  1. Validate input (ParserConfig непуст, DNS-валидация).
//  2. SyncGUIToModel — слить UI-виджеты в WizardModel.
//  3. SaveCurrentState → state.json (атомарная запись через core/state.Save).
//  4. Поднять dirty-маркеры в StateService:
//     - CacheStale (источники изменились → жми Update)
//     - ConfigStale (шаблон изменился → жми Restart)
//  5. Опубликовать events.StateChanged через EventBus.
//  6. Показать success-диалог.
//
// Save **больше НЕ пишет config.json**. Реальная пересборка config'а
// делается отдельно:
//   - кнопка Update / auto-update → core/build.BuildConfig (фаза 5.A — реализовано)
//   - кнопка Restart / Run после Save → core/build.BuildConfig (фаза 5.C — TODO)
//
// Это ключевое архитектурное разделение SPEC 045: state — декларативное
// «что хочет пользователь», config — производное «что читает sing-box».
// Save мутирует только первое; build/restart — единственные writer'ы второго.
//
// Используется в:
//   - wizard.go — SaveConfig вызывается при нажатии «Save» в визарде.
package presentation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/config"
	"singbox-launcher/core/events"
	"singbox-launcher/core/services"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/uitheme"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	saveDialogSuccessMessageText = "State saved to %s\n\nConfiguration will be rebuilt on next Update or Restart."
	saveRemoteNeedsConnectText   = "Connect to this machine first: its config points at the machine's own resource store, and that path comes from the daemon when you connect."
	saveRemoteNeedsParseText     = "Could not read the subscriptions for this target, so the config would contain no proxy nodes. Check the sources on the Sources tab and try again."
)

// parseWaitTimeout — сколько Save ждёт уже идущий фоновый разбор подписок,
// прежде чем запустить свой. Разбор сотен нод занимает секунды.
const parseWaitTimeout = 60 * time.Second

// SaveConfig сохраняет конфигурацию асинхронно с прогресс-баром.
func (p *WizardPresenter) SaveConfig() {
	p.SyncGUIToModel()

	// Validate input before starting save operation
	if !p.validateSaveInput() {
		return
	}

	// Check if save operation is already in progress
	if !p.checkSaveOperationState() {
		return
	}

	debuglog.InfoLog("SaveConfig: starting save operation")

	// Устанавливаем флаг синхронно ДО запуска горутины, чтобы избежать race condition
	p.guiState.SaveInProgress = true
	p.SetSaveState("", 0.0)

	// Состояние собирается здесь, в UI-потоке; в фон уходит только запись.
	p.saving = p.prepareSave()
	go p.executeSaveOperation(p.saving)
}

// ValidateSaveInput — та же проверка, что делает Save перед записью
// (DNS-модель, хотя бы один источник), но без самого сохранения. Ошибка
// показывается пользователю здесь же. Нужна Save As с «сделать текущим»,
// чтобы не писать снимок, который SaveConfig затем откажется делать текущим.
func (p *WizardPresenter) ValidateSaveInput() bool {
	p.SyncGUIToModel()
	return p.validateSaveInput()
}

// validateSaveInput проверяет входные данные перед сохранением.
// Истина — canonical model.Sources (SPEC 117): «есть хоть один источник»
// проверяется без повторного парса строкового кэша.
func (p *WizardPresenter) validateSaveInput() bool {
	if err := wizardbusiness.ValidateDNSModel(p.model); err != nil {
		debuglog.WarnLog("SaveConfig: DNS validation failed: %v", err)
		dialog.ShowError(fmt.Errorf("%s: %w", locale.T("DNS settings are invalid"), locale.LocalErr(err)), p.guiState.Window)
		return false
	}
	if len(p.model.Sources) == 0 {
		debuglog.WarnLog("SaveConfig: no sources in model")
		dialog.ShowError(errors.New(locale.T("Add at least one source: use the Sources tab (Add) or add proxies in ParserConfig on the Outbounds tab.")), p.guiState.Window)
		return false
	}
	return true
}

// checkSaveOperationState проверяет состояние операции сохранения.
func (p *WizardPresenter) checkSaveOperationState() bool {
	if p.guiState.SaveInProgress {
		debuglog.WarnLog("SaveConfig: Save operation already in progress")
		dialog.ShowInformation(locale.T("Saving"), locale.T("Save operation already in progress... Please wait."), p.guiState.Window)
		return false
	}
	return true
}

// executeSaveOperation выполняет операцию сохранения в отдельной горутине.
//
// SPEC 045 фаза 5.2 — Save → state-only:
// больше НЕ пишет config.json. Старая последовательность
// (ensureOutboundsParsed → buildConfigForSave → saveConfigFile) удалена.
// Save теперь:
//  1. сохраняет state.json (декларативное состояние пользователя);
//  2. поднимает dirty-флаги (CacheStale / ConfigStale) в StateService —
//     UI рисует `*` маркеры, пользователь явно жмёт Update / Restart;
//  3. публикует StateChanged event для подписчиков;
//  4. показывает диалог успеха.
//
// Восстановление работающего sing-box config'а делается отдельным шагом:
// `Update` пересобирает config через `core/build.BuildConfig` (фаза 5.1),
// `Restart` пересобирает + kill+start процесса (фаза 5.3).
func (p *WizardPresenter) executeSaveOperation(save *pendingSave) {
	defer p.finalizeSaveOperation()

	// Save no longer needs outbounds parsing — state.json is purely declarative.
	// Старый `ensureOutboundsParsed` (60-сек poll!) удалён.

	p.UpdateSaveStatusText(locale.T("Saving state..."))
	p.UpdateSaveProgress(0.5)

	// Step 1: persist state.json.
	err := save.write()
	p.InUI(func() { p.saveWritten(save, err) })
	if err != nil {
		p.UpdateUI(func() { dialog.ShowError(err, p.guiState.Window) })
		return // finalize вернёт UI
	}

	// SPEC 097: для remote-таргета Save дополнительно материализует конфиг
	// в bin/remote-config.json и НЕ трогает локальные маркеры — локальное
	// ядро к этому состоянию отношения не имеет.
	if save.machine != nil {
		p.exportRemoteConfig(save)
		return
	}

	// Step 2: signal UI / dirty markers / event-bus.
	p.UpdateUI(func() {
		ac := core.GetController()
		if ac == nil {
			return
		}
		if ac.StateService != nil {
			// Save means: state может быть сильно изменён. До интеграции
			// state.Diff (фаза 4.1 завершена, но calling-side ещё не передаёт
			// previous-state) — поднимаем оба маркера, чтобы пользователь явно
			// решил, что нужно: только Update (источники) или Restart (шаблон).
			//
			// Превышение по точности — better-safe; пользователь увидит два
			// маркера и нажмёт оба. Регрессия мелкая и осознанная; чистая
			// per-domain logic появится в следующей итерации (Diff vs initial state).
			ac.StateService.MarkCacheStale()
			ac.StateService.MarkConfigStale()
		}
		// Old broadcast-callback — оставлен до фазы 6 (UI listens via events).
		// Update marker → updateConfigInfo, Restart marker → updateRunningStatus.
		if ac.UIService != nil {
			if ac.UIService.UpdateConfigStatusFunc != nil {
				ac.UIService.UpdateConfigStatusFunc()
			}
			if ac.UIService.UpdateCoreStatusFunc != nil {
				ac.UIService.UpdateCoreStatusFunc()
			}
		}
		// Event-bus: подписчики UI/diagnostics могут реагировать точечно.
		if ac.EventBus != nil {
			ac.EventBus.Publish(events.Event{
				Kind: events.StateChanged,
				Payload: events.StateChangedPayload{
					Changed: []string{"saved"},
				},
			})
		}

		// Auto-rebuild после Save — теперь безусловно (SPEC 045 фаза 9).
		// Старый AutoRebuildOnChange toggle был артефактом времён, когда
		// rebuild считался дорогой опциональной операцией. С SPEC 052 cache
		// + SPEC 045 build pipeline rebuild оффлайн и быстрый — нет смысла
		// требовать от пользователя ещё одного клика после Save.
		// Best-effort: fail rebuild'а не отменяет успех Save (state.json
		// уже на диске). Build error (например missing SRS) залогируется,
		// dirty маркеры на Update/Restart останутся горящими, пользователь
		// разрулит через UI.
		go func() {
			if err := ac.RebuildConfigIfDirty(); err != nil {
				debuglog.WarnLog("Save: auto-rebuild after Save failed: %v", err)
			}
			// SPEC 112-B часть B: сборка только что переписала реестр
			// исключений, а строка источника читает его при отрисовке — без
			// перерисовки пометка ⚠ появилась бы (или не исчезла) лишь при
			// следующем заходе на вкладку. Виджеты из горутины сборки трогаем
			// только через fyne.Do.
			fyne.Do(func() {
				if p.guiState != nil && p.guiState.RefreshSourcesList != nil {
					p.guiState.RefreshSourcesList()
				}
			})
		}()

		// Step 3: success dialog — только если визард-окно ещё живо. Если
		// пользователь закрыл окно во время Save (Close → CancelSaveOperation
		// сбросил SaveInProgress=false), диалог парентился бы к уже закрытому
		// окну (audit BUG3). Dirty-маркеры + auto-rebuild выше уже отработали —
		// это и есть результат Save, его отменять не нужно.
		if p.guiState.SaveInProgress && p.guiState.Window != nil {
			p.showSaveSuccessDialog(save.path)
		}
	})

	p.UpdateSaveStatusText(locale.T("Done"))
	p.UpdateSaveProgress(0.95)

	p.completeSaveOperation()
}

// finalizeSaveOperation завершает операцию сохранения и восстанавливает UI.
func (p *WizardPresenter) finalizeSaveOperation() {
	debuglog.InfoLog("SaveConfig: save operation completed (or failed)")
	p.UpdateSaveStatusText("")
	// Всегда восстанавливаем кнопку Save, даже при ошибке
	p.SetSaveState("Save", -1)
	// Сбрасываем флаг парсинга на случай, если он завис
	p.UpdateUI(func() { p.model.AutoParseInProgress = false })
}

// showSaveSuccessDialog показывает диалог успешного сохранения state.json.
//
// SPEC 045 фаза 5.B — Save теперь только пишет state.json; реальный config.json
// будет пересобран при ближайшем Update / Restart. Сообщение указывает путь
// к **config.json** (для совместимости i18n-ключей `wizard.save.dialog_*`),
// но фактическая запись config'а отложена.
func (p *WizardPresenter) showSaveSuccessDialog(configPath string) {
	message := locale.Tf(saveDialogSuccessMessageText, configPath)
	title := locale.T("State Saved")

	// Create dialog with OK button that closes both dialog and wizard
	var d dialog.Dialog
	okButton := widget.NewButton(locale.T("OK"), func() {
		// Close dialog first
		if d != nil {
			d.Hide()
		}
		// Close wizard window only (not the main application)
		p.closeAfterSave()
	})
	okButton.Importance = widget.HighImportance

	buttonsRow := container.NewHBox(
		layout.NewSpacer(),
		okButton,
	)

	messageLabel := widget.NewLabel(message)

	d = dialogs.NewCustom(title, messageLabel, buttonsRow, "", p.guiState.Window)
	d.Show()
}

// CloseWhenSaved — окно закрывают, пока Save пишет файл. Новых правок с начала
// Save нет — спрашивать не о чем: окно закроется само, когда запись кончится, а
// при её ошибке останется открытым. Запись не кончилась за closeWaitTimeout —
// закрытие идёт обычным путём, с вопросом. false — записи нет, она уже не
// уложилась в срок либо правки есть. Только UI-поток.
func (p *WizardPresenter) CloseWhenSaved() bool {
	return p.closeWhenSavedWithin(closeWaitTimeout)
}

// closeWaitTimeout — сколько закрытие окна ждёт запись файла.
const closeWaitTimeout = 10 * time.Second

func (p *WizardPresenter) closeWhenSavedWithin(timeout time.Duration) bool {
	save := p.saving
	if save == nil || save.overdue || p.edits != save.edits {
		p.closeWhenSaved = false // вопрос задаст это закрытие, второй не нужен
		return false
	}
	if p.closeWhenSaved {
		return true // срок уже идёт
	}
	p.closeWhenSaved = true
	time.AfterFunc(timeout, func() {
		p.InUI(func() {
			if p.saving != save || !p.closeWhenSaved {
				return
			}
			debuglog.WarnLog("close: state.json is still being written after %s, asking about unsaved changes", timeout)
			save.overdue = true
			p.closeWhenSaved = false
			if p.guiState.RequestClose != nil {
				p.guiState.RequestClose()
			}
		})
	})
	return true
}

// saveWritten — запись Save кончилась, err — её ошибка. Только UI-поток.
func (p *WizardPresenter) saveWritten(save *pendingSave, err error) {
	p.saving = nil
	closing := p.closeWhenSaved
	p.closeWhenSaved = false
	if err != nil {
		return
	}
	p.finishSave(save)
	// Правку, успевшую за это время, закрытие спросит само.
	if closing && p.guiState.RequestClose != nil {
		p.guiState.RequestClose()
	}
}

// closeAfterSave — OK в сообщении об успешном Save. Закрывает тем же путём, что
// крестик: правки, сделанные за время Save, он спросит, а не потеряет.
func (p *WizardPresenter) closeAfterSave() {
	p.guiState.SaveInProgress = false
	if p.guiState.RequestClose != nil {
		p.guiState.RequestClose()
	}
}

// completeSaveOperation завершает операцию сохранения с небольшой задержкой.
// Конфиг пересобирается из state (core/build) — отдельный прогон парсера не
// нужен; подписки обновятся в цикле автообновления.
func (p *WizardPresenter) completeSaveOperation() {
	debuglog.InfoLog("SaveConfig: save complete, config.json contains populated outbounds")
	<-time.After(100 * time.Millisecond)
	p.UpdateSaveProgress(1.0)
	<-time.After(200 * time.Millisecond)
}

// exportRemoteConfig собирает config для remote-таргета и пишет его в
// директорию ЭТОЙ машины: bin/wizard_states/remote/<id>/config.json
// (SPEC 097, machine-scoped в SPEC 098 §2.4).
//
// Почему не bin/config.json: последний принадлежит ЛОКАЛЬНОМУ ядру — его
// перезаписывает Update/Rebuild и с него стартует sing-box на этой машине.
// Конфиг, собранный для linux-роутера, там был бы либо затёрт, либо (хуже)
// запущен локально.
//
// Почему не общий bin/remote-config.json (как было до SPEC 098): файл был
// один на все машины, поэтому вторая настроенная машина молча затирала конфиг
// первой, а Deploy отправлял то, что оказалось записано последним. Теперь у
// каждой машины свой файл, и Deploy из её строки физически не может взять
// чужой.
//
// Локальные dirty-маркеры (MarkCacheStale / MarkConfigStale) намеренно НЕ
// поднимаются: они означают «локальный config.json устарел», а remote-Save
// его не касается.
func (p *WizardPresenter) exportRemoteConfig(save *pendingSave) {
	p.machineBuildMu.Lock()
	defer p.machineBuildMu.Unlock()
	builder := p.machineBuilder(save)
	p.UpdateSaveStatusText(locale.T("Parsing subscriptions..."))
	outPath, err := builder.writeRemoteConfig(false)
	if err != nil {
		p.UpdateUI(func() {
			dialog.ShowError(core.UserError(err), p.guiState.Window)
		})
		return
	}
	lines := builder.remoteBuildLosses()
	p.UpdateUI(func() {
		// Окно закрыли, пока шла сборка, — показывать негде.
		if p.guiState.SaveInProgress {
			p.showRemoteExportDialog(outPath, lines)
		}
	})
}

// remoteBuildLosses — потери только что собранного конфига машины, теми же
// строками, что на «Итоге». Читаются записи своей попытки: общий отчёт за время
// проверки ядром могла занять чужая сборка.
func (p *WizardPresenter) remoteBuildLosses() []wizardbusiness.BuildReportLine {
	return wizardbusiness.BuildReportLines(config.BuildReportOf(p.BuildReportGen()))
}

// writeRemoteConfig — тело exportRemoteConfig без UI: разбор нод при
// необходимости, проверки, сборка и запись config.json машины. Возвращает
// путь записанного файла. Выделено, чтобы тот же шаг звался и из Save при
// закрытии окна, где диалоги на уже закрытом окне визарда показывать некому.
//
// Блокирующая (разбор подписок, сборка) — звать из горутины.
//
// windowless — собирают без окна Мастера: отказ ядра возвращается и после Stop,
// иначе авто-деплой отправил бы отвергнутый конфиг. Командам человека эту
// ошибку снимает core.RebuildMachineConfig.
func (p *WizardPresenter) writeRemoteConfig(windowless bool) (string, error) {
	ac := core.GetController()
	if ac == nil || ac.FileService == nil {
		debuglog.WarnLog("exportRemoteConfig: controller/FileService unavailable")
		return "", errors.New(locale.T("controller not available"))
	}
	// Ноды разбирает парсер подписок; после смены таргета (или до первого
	// разбора) их ещё нет, и конфиг ушёл бы с ПУСТЫМИ секциями между
	// парсер-маркерами — валидный по check, но без единой прокси-ноды.
	// Раньше тут был отказ с советом «открой Preview» — вкладки Preview
	// больше нет, а разбор запускается только заходом на Rules, поэтому
	// remote-Save упирался в тупик. Save и так идёт в своей горутине —
	// разбираем прямо здесь.
	//
	// Разбор нужен и тогда, когда его попытку отчёта обогнали: без неё потери
	// сборки показать нечем.
	var parsed, needsConnect bool
	var machineID string
	p.InUI(func() {
		parsed = p.nodesParsed() && config.BuildReportGenerationLive(p.model.BuildReportGen)
		needsConnect = p.model.ResourceDir == "" && p.modelHasRuleSetFiles()
		machineID = p.ConfigMachineID()
	})
	if !parsed {
		debuglog.InfoLog("exportRemoteConfig: nodes not parsed for this report — parsing now")
		if !p.parseOutboundsForSave() {
			return "", core.KeyedError(saveRemoteNeedsParseText)
		}
	}
	// Страховка на случай, если визард для машины открыли в обход строки
	// списка: без state_dir пути .srs указывали бы в файловую систему
	// лаунчера, и ядро на той стороне не нашло бы наборы. Молча собрать такой
	// конфиг хуже, чем отказаться: сбой всплыл бы только после Deploy.
	if needsConnect {
		debuglog.WarnLog("exportRemoteConfig: no resource dir for machine %q — connect first", machineID)
		return "", core.KeyedError(saveRemoteNeedsConnectText)
	}
	ac.EnsureMachineRuleSets(machineID)
	snap := p.buildSnapshot()
	configText, err := wizardbusiness.BuildRemoteConfig(snap)
	p.noteMixinChanged(snap)
	if err != nil {
		debuglog.ErrorLog("exportRemoteConfig: build failed: %v", err)
		return "", err
	}
	// Отчёт — той сборки, чей текст пойдёт в файл: к концу проверки ядром
	// модель могли разобрать заново.
	leftOut := wizardbusiness.LeftOutRules(config.BuildReportOf(snap.BuildReportGen))
	outPath := platform.GetRemoteConfigPathFor(ac.FileService.Layout.Data, machineID)
	// Директория машины могла ещё не существовать: состояние сохраняется
	// StateStore'ом, который создаёт её сам, но порядок вызовов тут не
	// гарантирован, а WriteFile каталоги не создаёт.
	if err := os.MkdirAll(filepath.Dir(outPath), platform.DefaultDirMode); err != nil {
		debuglog.ErrorLog("exportRemoteConfig: mkdir %s: %v", filepath.Dir(outPath), err)
		return "", err
	}
	// Кандидат → check → атомарная замена (SPEC 132 волна 6А). Выключения
	// пишутся в черновик тем же адаптером, что на Final. Локальные
	// dirty-маркеры не поднимаются — этот путь их и не трогает.
	res, loopErr := p.runDraftRejectLoop(configText, outPath, false, nil)
	if loopErr != nil {
		debuglog.ErrorLog("exportRemoteConfig: reject loop: %v", loopErr)
		return "", loopErr
	}
	if res.Accepted != "" {
		configText = res.Accepted
	}
	if res.Rebuilt {
		leftOut = res.LeftOut
	}
	registry := services.NewRemoteRegistry(ac.FileService.Layout.Data)
	if res.Promoted {
		debuglog.InfoLog("exportRemoteConfig: wrote %s (%d bytes, disabled=%d)", outPath, len(configText), len(res.Disabled))
		p.recordMachineBuild(registry, machineID, outPath, leftOut, res.Rejected)
		return outPath, nil
	}
	// Цикл не заменил файл (Stop / отказ не про узел). Последний кандидат всё
	// же пишем: state.json уже сохранён, Deploy иначе унесёт прошлую сборку.
	// Признак — Promoted, а не наличие файла: от прошлого Save он лежит на
	// месте всегда, и проверка по os.Stat делала эту ветку мёртвой.
	if res.CheckErr != nil {
		debuglog.WarnLog("exportRemoteConfig: the core rejected the config, writing it anyway: %v", res.CheckErr)
	}
	// Через временный файл: Deploy не должен прочитать недописанный конфиг.
	tmpPath := outPath + ".tmp"
	err = os.WriteFile(tmpPath, []byte(configText), platform.DefaultFileMode)
	if err == nil {
		err = platform.ReplaceFile(tmpPath, outPath)
	}
	if err != nil {
		_ = os.Remove(tmpPath)
		debuglog.ErrorLog("exportRemoteConfig: write %s: %v", outPath, err)
		return "", err
	}
	debuglog.InfoLog("exportRemoteConfig: wrote %s (%d bytes, disabled=%d)", outPath, len(configText), len(res.Disabled))
	p.recordMachineBuild(registry, machineID, outPath, leftOut, res.Rejected)
	// Отказ ядра — не тихий: файл записан, но машина на Deploy его не примет.
	// После Stop человек отказ уже видел в диалоге предела.
	if res.CheckErr != nil && (windowless || !res.StoppedByHuman) {
		return outPath, &core.MachineConfigRejectedError{Cause: res.CheckErr, StoppedByHuman: res.StoppedByHuman}
	}
	return outPath, nil
}

// recordMachineBuild — запись о сборке в запись машины: снятые правила (окно ⓘ
// показывает их и тогда, когда конфиг собрал авто-деплой) и настройки, из
// которых он собран: по ним и после перезапуска видно, что настройки новее.
// Зовётся после каждой записи файла, в том числе отвергнутого ядром.
func (p *WizardPresenter) recordMachineBuild(registry *services.RemoteRegistry, machineID, configPath string,
	rules []services.LeftOutRule, rejected []core.CoreRejection) {
	raw, err := os.ReadFile(configPath)
	if err == nil {
		sum := sha256.Sum256(raw)
		sha := hex.EncodeToString(sum[:])
		if err = registry.SetLeftOut(machineID, sha, rules); err == nil {
			if p.builtFrom != nil {
				core.ApplyCoreRejections(p.builtFrom, rejected) // эти узлы выключены и в конфиге, и в файле
			}
			err = registry.SetBuilt(machineID, services.MachineBuild{ConfigSHA: sha, StatePrint: corestate.SettingsPrint(p.builtFrom)})
		}
	}
	if err != nil {
		debuglog.WarnLog("exportRemoteConfig: machine %q: the build is not recorded: %v", machineID, err)
	}
}

// WriteRemoteConfig — writeRemoteConfig для сборки без окна Мастера
// (configurator.RebuildMachineConfig, Save choice вкладки Network у Remote).
// builtFrom — состояние машины, загруженное в модель; отдаётся сборке насовсем.
func (p *WizardPresenter) WriteRemoteConfig(builtFrom *corestate.State) (string, error) {
	p.builtFrom = builtFrom
	return p.writeRemoteConfig(true)
}

// SaveForClose сохраняет состояние и в фоне доводит его до конфига — Save в
// вопросе при закрытии окна. Только UI-поток.
func (p *WizardPresenter) SaveForClose() error {
	save := p.prepareSave()
	if err := save.write(); err != nil {
		return err
	}
	p.finishSave(save)
	go p.materializeAfterClose(save)
	return nil
}

// materializeAfterClose — материализация только что сохранённого state
// после закрытия окна визарда: та же развилка по цели, что у Save внутри
// визарда (executeSaveOperation), но без диалогов на закрытом окне.
//
// Удалённая машина → её config.json (иначе Deploy отправил бы предыдущую
// сборку: state.json свежий, а config.json — от прошлого Save). Локальные
// маркеры и bin/config.json при этом не трогаются — локальное ядро к чужой
// машине отношения не имеет. Локальная цель → пересборка bin/config.json,
// как и раньше.
//
// Блокирующая — звать из горутины. Ошибка экспорта — на главном окне: окна
// визарда уже нет, а молчать нельзя, иначе Deploy унесёт старую сборку.
func (p *WizardPresenter) materializeAfterClose(save *pendingSave) {
	ac := core.GetController()
	if ac == nil {
		return
	}
	if save.machine != nil {
		// Сборка прошлого Save ещё идёт — эта пишет конфиг после неё.
		p.machineBuildMu.Lock()
		defer p.machineBuildMu.Unlock()
		builder := p.machineBuilder(save)
		if _, err := builder.writeRemoteConfig(false); err != nil {
			debuglog.WarnLog("Close→Save: remote config for machine %q not written: %v", builder.ConfigMachineID(), err)
			if ac.UIService != nil && ac.UIService.MainWindow != nil {
				shown := fmt.Errorf("%s: %w", locale.T("Failed to build the machine's config"), core.UserError(err))
				// Отказ ядра — не провал сборки: файл записан, текст у ошибки свой.
				var rejected *core.MachineConfigRejectedError
				if errors.As(err, &rejected) {
					shown = err
				}
				p.UpdateUI(func() {
					dialog.ShowError(shown, ac.UIService.MainWindow)
				})
			}
		}
		return
	}
	if err := ac.RebuildConfigIfDirty(); err != nil {
		debuglog.WarnLog("Close→Save: auto-rebuild failed: %v", err)
	}
}

// showRemoteExportDialog — диалог успешного экспорта remote-конфига.
//
// Своя реализация вместо dialog.ShowInformation по той же причине, что и у
// local-пути (showSaveSuccessDialog): OK должен закрывать И диалог, И окно
// визарда. У ShowInformation кнопка только прячет сам диалог, поэтому после
// Save окно оставалось открытым — поведение расходилось с local-сохранением.
func (p *WizardPresenter) showRemoteExportDialog(outPath string, losses []wizardbusiness.BuildReportLine) {
	var d dialog.Dialog
	okButton := widget.NewButton(locale.T("OK"), func() {
		if d != nil {
			d.Hide()
		}
		p.closeAfterSave()
	})
	okButton.Importance = widget.HighImportance
	buttonsRow := container.NewHBox(layout.NewSpacer(), okButton)

	// Пояснение переносится по словам, а вот путь — отдельным полем без
	// переноса: Label с TextWrapWord ломает длинный путь по СИМВОЛАМ
	// («/Applications/singbox-lau / ncher.app/...»), что нечитаемо и
	// невозможно скопировать. Entry ещё и выделяется мышью.
	messageLabel := widget.NewLabel(locale.T("The config for the remote machine was written to a separate file. The local bin/config.json was not touched."))
	messageLabel.Wrapping = fyne.TextWrapWord

	pathField := widget.NewEntry()
	pathField.SetText(outPath)
	pathField.Wrapping = fyne.TextWrapOff

	body := container.NewVBox(messageLabel, pathField)
	height := float32(260)
	if len(losses) > 0 {
		list := container.NewVBox()
		for i, l := range losses {
			if i > 0 {
				list.Add(widget.NewSeparator())
			}
			text := widget.NewLabel(l.Text)
			text.Wrapping = fyne.TextWrapWord
			list.Add(text)
		}
		scroll := container.NewVScroll(list)
		scroll.SetMinSize(fyne.NewSize(0, 180))
		title := widget.NewLabel(locale.T("Build warnings:"))
		title.TextStyle = uitheme.Heading
		body.Add(title)
		body.Add(scroll)
		height = 480
	}

	d = dialogs.NewCustom(locale.T("Remote config exported"),
		body, buttonsRow, "", p.guiState.Window)
	// Ширину задаём явно: Fyne считает её от min-size контента, а у
	// wrapping-Label он равен одной строке — диалог схлопывался в узкую
	// колонку (та же ловушка, что с длинными Label в других окнах проекта).
	d.Resize(fyne.NewSize(720, height))
	d.Show()
}

// modelHasRuleSetFiles — есть ли в правилах наборы, которые лежат ФАЙЛОМ
// (скачанный .srs), а не inline-списком.
//
// Только они требуют ресурс-стора на удалённой машине: inline уезжает внутри
// самого конфига и никаких путей не просит.
func (p *WizardPresenter) modelHasRuleSetFiles() bool {
	if p.model == nil {
		return false
	}
	for _, rs := range p.model.CustomRules {
		if rs == nil || !rs.Enabled {
			continue
		}
		// SPEC 188: правило, открытое телом (ссылки `refs` внутри, Custom
		// JSON), держит наборы в теле, а не в RuleSets.
		if len(corestate.BodyRefs(rs.Rule.Rule)) > 0 {
			return true
		}
		for _, raw := range rs.Rule.RuleSets {
			var m map[string]interface{}
			if err := json.Unmarshal(raw, &m); err != nil {
				continue
			}
			if typ, _ := m["type"].(string); typ == "remote" || typ == "local" {
				return true
			}
		}
	}
	return false
}

// parseOutboundsForSave выполняет разбор подписок синхронно (вызывается из
// горутины Save). Ждёт уже идущий фоновый разбор, иначе запускает свой.
// Возвращает false, если нод так и не появилось.
func (p *WizardPresenter) parseOutboundsForSave() bool {
	if !p.EnsureOutboundsParsed() {
		return false
	}
	if !config.BuildReportGenerationLive(p.BuildReportGen()) {
		// Неудача стоит только списка потерь: узлы прошлого разбора верны.
		p.PrepareFinalBuild()
	}
	parsed := false
	p.InUI(func() { parsed = p.nodesParsed() })
	return parsed
}

// nodesParsed — узлы разобраны по нынешней модели. Только UI-поток.
func (p *WizardPresenter) nodesParsed() bool {
	return !p.model.PreviewNeedsParse && len(p.model.GeneratedOutbounds) > 0
}

// EnsureOutboundsParsed — общий механизм «дождись/прогони разбор подписок»,
// синхронный, для вызова ИЗ ГОРУТИНЫ (диск и сеть; на UI-потоке звать нельзя).
//
// Один механизм на всех потребителей осознанно: у разбора два входа (Save и
// сборка «Итога»), а поля модели (PreviewNeedsParse, GeneratedOutbounds,
// AutoParseInProgress) у них общие. Второй, самостоятельно написанный вариант
// ожидания разошёлся бы с этим на первой же правке — а платой была бы гонка
// двух разборов по одной модели.
//
// Ожидание идущего фонового разбора — не оптимизация: параллельный второй
// проход по тем же подпискам писал бы в те же поля модели, и победил бы тот,
// кто закончил позже, а не тот, чей результат нужен.
//
// Возвращает false, если нод так и не появилось: сборка на пустом кэше даёт
// валидный конфиг БЕЗ единой прокси-ноды — успех, который врёт.
func (p *WizardPresenter) EnsureOutboundsParsed() bool {
	// Фоновый разбор (переключение на Rules) мог уже идти — дожидаемся его,
	// вместо параллельного второго прохода по тем же подпискам.
	// Проверка и отметка «разбор мой» — одним заходом в UI-поток.
	deadline := time.Now().Add(parseWaitTimeout)
	for {
		var busy, parsed bool
		p.InUI(func() {
			busy = p.model.AutoParseInProgress && time.Now().Before(deadline)
			parsed = p.nodesParsed()
			if !busy && !parsed {
				p.model.AutoParseInProgress = true
			}
		})
		if !busy {
			if parsed {
				return true
			}
			break
		}
		<-time.After(100 * time.Millisecond)
	}
	return p.runOwnParse("EnsureOutboundsParsed")
}

// runOwnParse — свой разбор узлов; отметку AutoParseInProgress вызывающий уже
// поставил, снимает её разбор.
func (p *WizardPresenter) runOwnParse(who string) bool {
	ac := core.GetController()
	if ac == nil {
		p.InUI(func() { p.model.AutoParseInProgress = false })
		return false
	}
	if err := p.parseNodes(ac); err != nil {
		debuglog.ErrorLog("%s: ParseAndPreview failed: %v", who, err)
		return false
	}
	parsed := false
	p.InUI(func() { parsed = p.nodesParsed() })
	return parsed
}

// PrepareFinalBuild доводит модель до состояния, в котором сборка «Итога»
// имеет право начаться: узлы разобраны И их разбор ПРИНАДЛЕЖИТ живой попытке
// отчёта. Синхронный, звать только из горутины.
//
// Второе условие — не придирка. Записи парсерной стадии (source_excluded,
// chain_failed, naive_degraded) кладутся в попытку, а попытку сбрасывает любая
// правка модели (MarkAsChanged → ResetBuildReport) и перехватывает любой другой
// писатель реестра — например, фоновое авто-обновление подписок. Кэш узлов при
// этом остаётся целым, поэтому «узлы есть» ещё не значит «их причины лежат в
// отчёте»: без перепроверки «Итог» показал бы отчёт из одних санитайзерных
// записей и объявил его полным.
//
// Ноль вместо номера попытки — то же самое состояние («парсерной стадии в
// текущей попытке не было»), поэтому обрабатывается тем же путём.
func (p *WizardPresenter) PrepareFinalBuild() bool {
	if !p.EnsureOutboundsParsed() {
		return false
	}
	if config.BuildReportGenerationLive(p.BuildReportGen()) {
		return true
	}
	// Попытка мертва: разбор гоняем заново — он и откроет новую, положив в неё
	// свои причины. PreviewNeedsParse тут поднимать нельзя (кэш узлов цел и
	// верен), поэтому ParseAndPreview зовётся напрямую.
	debuglog.InfoLog("PrepareFinalBuild: parser-stage attempt is stale — re-running the parse to refill the report")
	p.InUI(func() { p.model.AutoParseInProgress = true })
	return p.runOwnParse("PrepareFinalBuild") && config.BuildReportGenerationLive(p.BuildReportGen())
}
