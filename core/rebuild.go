package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/events"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// coreCheckTimeout — сколько ждать `sing-box check`.
const coreCheckTimeout = 10 * time.Second

// CoreCheckTimeoutError — `sing-box check` не уложился во время: конфиг не
// проверен, но и не отвергнут.
type CoreCheckTimeoutError struct {
	After time.Duration
}

func (e *CoreCheckTimeoutError) Error() string {
	return fmt.Sprintf("sing-box check did not finish within %d s", int(e.After/time.Second))
}

// ConfigRejectedError — config.json НЕ заменён: ядро отвергло собранный конфиг
// или не успело его проверить, либо сборку остановило Default direction
// (stoppedByDefaultDirection). На диске остался прежний файл, если он был. Диалог с причиной RebuildConfigIfDirty уже показала, поэтому
// вызывающий свой не показывает (IsConfigRejected).
type ConfigRejectedError struct {
	Err error // последний ответ `sing-box check` или отказ сборки (stoppedByBuild)
	// NoPrevious — прежнего config.json нет. Ставит stoppedByDefaultDirection.
	NoPrevious bool
}

func (e *ConfigRejectedError) Error() string {
	if !e.byCore() && e.NoPrevious {
		return fmt.Sprintf("there is no config.json yet, the VPN will not start: %v", e.Err)
	}
	if !e.byCore() {
		return fmt.Sprintf("config.json was not replaced: %v", e.Err)
	}
	return "config.json was not replaced, the core did not accept the new config: " + coreRefusalText(e.Err)
}

func (e *ConfigRejectedError) Unwrap() error { return e.Err }

// byCore — отказало ядро, а не сама сборка.
func (e *ConfigRejectedError) byCore() bool {
	return !stoppedByBuild(e.Err)
}

// IsConfigRejected — err означает «config.json остался прежним, диалог уже
// показан».
func IsConfigRejected(err error) bool {
	var rejected *ConfigRejectedError
	return errors.As(err, &rejected)
}

// ignoreConfigRejected — для входов, которым прежнего config.json достаточно:
// отказ ядра уже показан диалогом, работа продолжается (SPEC 132 §5А).
func ignoreConfigRejected(err error) error {
	if IsConfigRejected(err) {
		return nil
	}
	return err
}

// validateConfigViaSingBox runs `sing-box check -c <configPath>` with a short
// timeout and returns nil if config is valid, error with sing-box stderr
// otherwise. If sing-box binary не существует / нечитаем → nil (graceful skip,
// чтобы старые установки без bundled binary не падали).
func validateConfigViaSingBox(singboxPath, configPath string) error {
	if singboxPath == "" {
		return nil
	}
	if _, err := os.Stat(singboxPath); err != nil {
		return nil // graceful skip
	}
	ctx, cancel := context.WithTimeout(context.Background(), coreCheckTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, singboxPath, "check", "-c", configPath)
	platform.PrepareCommand(cmd)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	// SPEC 197 (волна 2): процесс убит по таймауту — это не отказ ядра. Без
	// различия пользователь видел «ядро отвергло конфиг» с текстом
	// «signal: killed».
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return &CoreCheckTimeoutError{After: coreCheckTimeout}
	}
	// Strip ANSI color codes from sing-box output.
	msg := stripANSI(string(out))
	msg = reasonFirst(strings.TrimSpace(msg))
	if msg == "" {
		msg = err.Error()
	}
	// Cap output length для popup display.
	if len(msg) > 1500 {
		msg = msg[:1500] + "\n... (truncated, see sing-box.log)"
	}
	return fmt.Errorf("%s", msg)
}

// reasonFirst — вывод ядра, где причина отказа (от последней строки FATAL и дальше)
// стоит перед предупреждениями: ядро 1.15 печатает их много, и причина терялась в
// конце или за пределом длины.
func reasonFirst(out string) string {
	at := strings.LastIndex(out, "FATAL")
	if at < 0 {
		return out
	}
	at = strings.LastIndex(out[:at], "\n") + 1
	before := strings.TrimSpace(out[:at])
	if before == "" {
		return out
	}
	return strings.TrimSpace(out[at:]) + "\n" + before
}

// stripANSI removes ANSI escape sequences (ESC [ ... m) from output.
func stripANSI(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			// Skip until terminator letter.
			i += 2
			for i < len(s) && (s[i] < 0x40 || s[i] > 0x7e) {
				i++
			}
			if i < len(s) {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// RebuildConfigIfDirty — **единственный writer `config.json`** (SPEC 045 invariant).
//
// Pipeline (SPEC 052):
//
//	state.json + bin/subscriptions/<id>.raw (per-source) + template
//	  → in-memory parse → outboundscache.Snapshot
//	  → core/build.BuildConfig
//	  → atomic write config.json
//	  → отпечаток настроек в settings.json (config_stale.go)
//	  → ClearConfigStale + ConfigBuilt event
//
// Auto-Update fallback: если хоть одна enabled subscription без `.raw` —
// сначала зовёт `ConfigService.UpdateConfigFromSubscriptions` (network),
// затем продолжает.
//
// No-op условие: оба dirty-маркера чисты, настройки на диске — те, из которых
// собран config.json (config_stale.go), И полный raw cache на диске
// (skipped when forced=true — UI кнопка Rebuild всегда полностью пересобирает).
//
// Возвращает:
//   - nil — config.json заменён (или nothing-to-do);
//   - *ConfigRejectedError — собранный конфиг ядро не приняло либо сборку
//     остановило Default direction, на диске прежний config.json, диалог уже
//     показан;
//   - ErrRebuildAwaitingAnswer — идущая сборка ждёт ответа человека;
//   - другая ошибка — fatal на этапе сборки/записи.
//
// Сборки идут по одной (rebuildGate). Из UI-потока не звать: сборка ждёт сеть
// и ядро, а на пределе страховки — ответа человека в диалоге.
func (ac *AppController) RebuildConfigIfDirty(forced ...bool) error {
	return ac.rebuildConfig(len(forced) > 0 && forced[0], nil)
}

// rebuildConfig — тело RebuildConfigIfDirty. abandoned != nil — сборка идёт
// ради запуска ядра и бросается, когда он отменён: перед каждым кругом
// проверки и перед вопросом страховки.
func (ac *AppController) rebuildConfig(isForced bool, abandoned func() bool) (failure error) {
	if ac == nil || ac.StateService == nil {
		return nil
	}
	if ac.FileService == nil {
		return fmt.Errorf("FileService not initialized")
	}
	layout := ac.FileService.Layout

	// Шаблон после апгрейда докачивается в фоне (StartTemplateRefresh). Сборка
	// из старого шаблона, пока новый в пути, дала бы ровно тот config.json,
	// ради замены которого шаблон и качается, — ждём.
	ac.awaitTemplateRefresh()

	// Вложенный updateConfigFromSubscriptions(false) сюда не возвращается.
	if err := ac.rebuildGate.enter(abandoned); err != nil {
		return err
	}
	defer ac.rebuildGate.leave()

	// One-time legacy cleanup: bin/outbounds.cache.json больше не используется.
	cleanupLegacyOutboundsCache(layout.Data)

	// Step 1: load state.
	statePath := platform.GetWizardStatePath(layout.Data)
	staleGen := ac.StateService.ConfigStaleGen()
	s, err := state.Load(statePath)
	if err != nil {
		return fmt.Errorf("load state: %w", err)
	}

	// Step 1.5: load template — нужен раньше (SPEC 056) для preset.outbounds
	// pre-patch внутри buildSnapshotFromState. Это лёгкая операция (file
	// read + JSON parse), переиспользуется в Step 4 для BuildConfig.
	// Отсутствующий файл сначала скачивается (loadTemplateForBuild).
	td, templateFetched, err := ac.loadTemplateForBuild(layout)
	if err != nil {
		return fmt.Errorf("load template: %w", err)
	}

	// Step 2: попытаться построить snapshot из материализованных узлов.
	cacheSnap, parserRes, snapErr := buildSnapshotFromState(s, layout, nil, td)
	cacheMissing := errors.Is(snapErr, ErrNoMaterializedNodes)
	if snapErr != nil && !cacheMissing {
		// Сборка не состоялась — но если разбор успел объяснить, почему
		// (все источники пусты, провайдер ответил отказом), это объяснение
		// обязано доехать до списка источников. Молчаливый выход оставлял бы
		// сломанную подписку с виду здоровой.
		feedParserDiagnosticsOnFailure(parserRes)
		return fmt.Errorf("build snapshot from materialized nodes: %w", snapErr)
	}

	if cacheMissing {
		debuglog.InfoLog("RebuildConfigIfDirty: subscriptions have no materialized nodes — run Update first")
		if ac.ConfigService == nil {
			return fmt.Errorf("no materialized nodes and ConfigService not initialized")
		}
		// triggerRebuild=false: мы УЖЕ внутри Rebuild — хвостовой rebuild
		// из Update замыкал бы взаимную рекурсию (см. updateConfigFromSubscriptions).
		if _, updErr := ac.ConfigService.updateConfigFromSubscriptions(false); updErr != nil {
			return fmt.Errorf("auto-update for empty node set failed: %w", updErr)
		}
		// Перечитываем state (Update сохраняет meta) и снова строим snapshot.
		staleGen = ac.StateService.ConfigStaleGen()
		s, err = state.Load(statePath)
		if err != nil {
			return fmt.Errorf("reload state after auto-update: %w", err)
		}
		cacheSnap, parserRes, snapErr = buildSnapshotFromState(s, layout, nil, td)
		if snapErr != nil {
			feedParserDiagnosticsOnFailure(parserRes)
			return fmt.Errorf("rebuild snapshot after auto-update: %w", snapErr)
		}
	}

	// Step 3: noop fast-path (skipped when forced=true — user explicitly
	// pressed Rebuild button и ожидает полный rebuild + sing-box check
	// даже если dirty markers чистые). Только что скачанный шаблон — тоже
	// повод собрать: config.json на диске собран без него. Нет самого файла —
	// тоже.
	_, statErr := os.Stat(ac.FileService.ConfigPath)
	configMissing := errors.Is(statErr, os.ErrNotExist)
	// Отпечаток — до сборки: из этих настроек она и идёт.
	builtFrom := state.SettingsPrint(s)
	stateNewer := state.BuiltFromOther(builtFrom, locale.LoadSettings(layout.Data.Bin()).ConfigStatePrint)
	if !isForced && !configMissing && !cacheMissing && !templateFetched && !stateNewer && !ac.StateService.IsCacheStale() && !ac.StateService.IsConfigStale() {
		return nil
	}

	debuglog.InfoLog("RebuildConfigIfDirty: rebuilding config.json (forced=%v update_dirty=%v restart_dirty=%v state_newer=%v cache_missing_initially=%v)",
		isForced, ac.StateService.IsCacheStale(), ac.StateService.IsConfigStale(), stateNewer, cacheMissing)

	// SPEC 112-B часть B / SPEC 115: попытка сборки открывается ЗДЕСЬ, за
	// noop-развилкой, а не в эмиссии выше. Разбор идёт до развилки, и
	// открытая там попытка на холостом вызове (dirty-маркеры чисты, кэш на
	// месте) осталась бы без санитайзерных записей и без Finish: холостой
	// Rebuild стирал бы пометки «снято N» прошлой полной сборки, не дав взамен
	// ничего. Начиная попытку тут, мы начинаем её ровно тогда, когда сборка
	// действительно идёт.
	//
	// Записи парсерной стадии кладутся сразу, включая ПУСТОЙ итог: чистая
	// сборка обязана снять прежние ⚠, иначе пометка переживёт свою причину.
	// SPEC 185 §2.2: отсутствующие файлы наборов докачиваются до сборки —
	// иначе правило молча выпало бы из конфига, хотя сеть есть.
	ac.ensureMissingRuleSets(s, td)

	for _, w := range build.ValidateTemplateDNSServers(build.TemplateDNSLibrary(td)) {
		debuglog.WarnLog("template validation: %s", w)
	}

	gen := StartBuildReportFromNodes("", parserRes, s.Sources)
	defer func() { feedBuildReportFromFailure(gen, failure) }()

	// Step 4: build. Последний рубеж мог снять detour на недоступную цель (исчез
	// селектор шаблона — выключили мульти-VPN; контракт 1.1.171) или выбросить
	// узлы кольца через detour (SPEC 113-B). Парсер про это не знал, поэтому
	// записи доливаются в отчёт поверх его собственных.
	res, err := BuildConfigReported(gen, stateBuildInputs(s, cacheSnap, td, layout.Data))
	if stopped := ac.stoppedByDefaultDirection(err); stopped != nil {
		return stopped
	}
	if err != nil {
		return fmt.Errorf("build: %w", err)
	}

	// Parser-stage warnings (e.g. naive nodes degraded on a core without
	// naive support, SPEC 044 feature-probe) ride along with the build
	// validation warnings into the ConfigBuilt event.
	if cacheSnap != nil && len(cacheSnap.Warnings) > 0 {
		for _, w := range cacheSnap.Warnings {
			debuglog.WarnLog("RebuildConfigIfDirty: %s", w)
		}
		res.Validation.Warnings = append(res.Validation.Warnings, cacheSnap.Warnings...)
	}

	// Step 5: кандидат → check → замена (SPEC 132 §5А).
	//
	// Инвариант: в config.json попадает ТОЛЬКО конфиг, принятый ядром.
	// Раньше файл писался первым, а проверялся после, и битый конфиг
	// оставался на диске — ядро могло стартовать на заведомо отвергнутом.
	//
	// Круг отказа, назвавшего НАШ узел, выключает этот узел в состоянии и
	// пересобирает конфиг — и так до чистого прохода либо до стоп-условия
	// (PARSING_PRINCIPLES §9.5). Всё это живёт в ОБЩЕЙ функции сборки, поэтому цикл
	// достаётся всем входам сразу: pre-start обоих движков, кнопка Rebuild,
	// автообновление подписок, API /action/rebuild-config.
	disabler := &savedStateDisabler{s: s, path: statePath}
	decide, questionCancelled := ac.rebuildDecider()
	asked := ac.verdicts.once(coreRejectCheck)
	check := asked
	if abandoned != nil {
		// Текст отмены узла не называет, поэтому цикл на нём останавливается.
		check = func(singboxPath, configPath string) error {
			if abandoned() {
				return errStartCancelled
			}
			return asked(singboxPath, configPath)
		}
	}
	loop := &coreRejectLoop{
		check:      check,
		singbox:    ac.FileService.SingboxPath,
		configPath: ac.FileService.ConfigPath,
		disabler:   disabler,
		decide:     decide,
		progress:   ac.coreRejectProgress(),
		forCheck:   ac.LocalCheckView(),
	}
	first := buildRound{ConfigJSON: res.ConfigJSON, NodeLinks: build.WithoutMixinChanged(stateNodeLinks(parserRes), res.MixinChangedTags)}
	// Круг цикла: конфиг пересобирается из ТОГО ЖЕ состояния в памяти, в
	// котором страховка уже выключила узел. Отчёт сборки не переоткрывается —
	// записи круга те же, меняется только состав.
	rebuildRound := func() (buildRound, error) {
		s.RefreshParserConfig() // без этого выключенный узел остался бы в сборке
		snap, pres, rerr := buildSnapshotFromState(s, layout, nil, td)
		if rerr != nil {
			return buildRound{}, fmt.Errorf("rebuild after disabling a node: %w", rerr)
		}
		rres, rerr := build.Build(stateBuildInputs(s, snap, td, layout.Data))
		if rerr != nil {
			return buildRound{}, fmt.Errorf("rebuild after disabling a node: %w", rerr)
		}
		res = rres // итог последней сборки — он и уедет на диск
		return buildRound{ConfigJSON: rres.ConfigJSON, NodeLinks: build.WithoutMixinChanged(stateNodeLinks(pres), rres.MixinChangedTags)}, nil
	}
	outcome, loopErr := loop.run(first, rebuildRound)
	if stopped := ac.stoppedByDefaultDirection(loopErr); stopped != nil {
		return stopped
	}
	if loopErr != nil {
		return fmt.Errorf("write config: %w", loopErr)
	}
	// Выключения закрепляются на диске ОДИН раз, независимо от исхода:
	// нажатый Stop и оборвавшийся цикл выключенные узлы не возвращают
	// (решение владельца, §6.2 SPEC 132).
	if err := disabler.Commit(); err != nil {
		debuglog.ErrorLog("RebuildConfigIfDirty: disabled nodes not saved to state.json: %v", err)
	}
	// Проекции состояния (индекс предупреждений узлов, разбор состава)
	// кэшируются по mtime/размеру state.json — Commit выше их и снял.

	configValid := outcome.Promoted
	if !configValid {
		checkErr := outcome.CheckErr
		debuglog.ErrorLog("RebuildConfigIfDirty: sing-box check failed: %v", checkErr)
		// Запуск отменил Stop: человек уже всё решил, диалог ни к чему.
		stopped := questionCancelled() || errors.Is(checkErr, errStartCancelled)
		if ac.UIService != nil && ac.UIService.MainWindow != nil && !stopped {
			var timeoutErr *CoreCheckTimeoutError
			if errors.As(checkErr, &timeoutErr) {
				dialogs.ShowErrorText(ac.UIService.MainWindow,
					locale.T("Config check timed out"),
					locale.Tf("sing-box did not finish checking the newly built config within %d s.\n\nconfig.json was NOT replaced — the previous working config is still on disk. Try Rebuild again; if it keeps timing out, see logs.", int(timeoutErr.After/time.Second)))
			} else {
				dialogs.ShowErrorText(ac.UIService.MainWindow,
					locale.T("Config validation failed"),
					// Текст переписан вместе с §5А: «Connect won't work until
					// this is fixed» стало бы прямой неправдой — config.json НЕ
					// заменён, на диске лежит предыдущий рабочий конфиг, и
					// Connect как раз будет работать, на нём.
					locale.Tf("sing-box rejected the newly built config:\n\n%v\n\nconfig.json was NOT replaced — the previous working config is still on disk. See logs for details.", checkErr)+coreOSTooOldHint(checkErr))
			}
		}
		if ac.EventBus != nil {
			ac.EventBus.Publish(events.Event{
				Kind: events.ConfigBuilt,
				Payload: events.ConfigBuiltPayload{
					OK:            false,
					Warnings:      []string{fmt.Sprintf("sing-box check: %v", checkErr)},
					DisabledNodes: coreRejectedPayload(outcome.Disabled),
				},
			})
		}
		// config.json не заменён: ConfigStale остаётся, чтобы следующий
		// rebuild перепроверил. Вызывающий узнаёт об этом из
		// *ConfigRejectedError в конце функции.
	} else {
		// Имя собственного TUN могло смениться этой пересборкой. Реестр
		// netiface обязан догнать её сразу: по нему пикер аплинков прячет наш
		// TUN, а всё прочее туннельное — теперь законный выбор (SPEC 113-F).
		//
		// СТРОГО после реальной замены (SPEC 132 §5Б): по конфигу, который
		// ядро ещё не приняло, реестр начал бы прятать из пикера имя, которого
		// не существует.
		ac.refreshOwnTunNames()

		// SPEC 135 §3.5: config.json на диске теперь собран от этого DataDir
		// (абсолютные пути .srs и tailscale). Единственная точка успешной
		// записи локального config.json — здесь.
		stampConfigDataRoot(layout)
		if err := locale.MarkConfigCoreVersion(layout.Data.Bin(), ac.coreVersionForBuildGate()); err != nil {
			debuglog.WarnLog("config: core version mark not saved: %v", err)
		}
		if len(disabler.disabled) > 0 {
			builtFrom = state.SettingsPrint(s) // узлы выключены и в собранном конфиге, и в файле
		}
		ac.stampConfigStatePrint(layout, builtFrom, staleGen)
	}

	// Step 5.5: orphan GC для bin/rule-sets/. Параллельно тому что
	// refreshSubscriptionsMetaAndCache делает для bin/subscriptions/.
	// Live tags = union из всех stages ЛОКАЛЬНОЙ машины (multi-stage safety).
	// Удаляем .srs файлы которые уже не упоминаются ни одним её stage'ом.
	//
	// SPEC 098: этот путь — только про локальную машину. Каталоги .srs
	// удалённых машин лежат в их директориях и чистятся своим GC; трогать их
	// отсюда значило бы удалить файл, живой для другой машины.
	//
	// СТРОГО после реальной замены (SPEC 132 §5Б): GC по кандидату удалил бы
	// `.srs`, на которые ссылается ещё живой ПРЕДЫДУЩИЙ config.json, и откат
	// на него оставил бы битые ссылки.
	if configValid {
		knownTags := collectAllStageRuleSetTags(layout.Data, constants.ConfigTargetLocal, "", td)
		if deleted, gcErr := services.DeleteOrphanRuleSets(layout.Data, knownTags); gcErr != nil {
			debuglog.WarnLog("RebuildConfigIfDirty: DeleteOrphanRuleSets: %v", gcErr)
		} else if len(deleted) > 0 {
			debuglog.InfoLog("RebuildConfigIfDirty: GC removed %d orphan rule-set file(s): %v", len(deleted), deleted)
		}
	}

	// Step 6: clear ConfigStale ТОЛЬКО если sing-box принял config (свеж И
	// валиден). Если rejected — ConfigStale остаётся, чтобы следующий rebuild
	// перепроверил. CacheStale НЕ трогаем: rebuild не делал network fetch (при
	// cacheMissing Update уже его сбросил; иначе CacheStale остаётся как был).
	if configValid {
		// SPEC 115 (фикс-раунд): «отчёт готов» ставится ТОЛЬКО здесь — после
		// того как конфиг записан и принят sing-box'ом. Раньше признак стоял
		// сразу за BuildConfig, и сборка, отвергнутая валидацией, объявляла свой
		// отчёт готовым: гейт Save открывался на конфиге, который ядро не
		// возьмёт. Упавшая сборка Finish не зовёт вовсе, и попытка остаётся
		// незавершённой — записи в отчёте есть (их видно), но готовым он не
		// считается.
		config.FinishBuildReport(gen)
		ac.StateService.ClearConfigStaleSince(staleGen)
		if ac.EventBus != nil {
			ac.EventBus.Publish(events.Event{
				Kind: events.ConfigBuilt,
				Payload: events.ConfigBuiltPayload{
					OK:       true,
					Warnings: res.Validation.Warnings,
					// SPEC 132: список выключенных страховкой едет в событии,
					// чтобы плашка главного экрана (волна UI) показала его
					// после успешного старта.
					DisabledNodes: coreRejectedPayload(outcome.Disabled),
				},
			})
		}
	}

	// Step 7: refresh UI markers.
	// SPEC 047 phase 6 (SPEC 070): config-status refresh теперь приходит через
	// events.ConfigBuilt (опубликован в Step 5.4 OK:false / Step 6 OK:true) —
	// dashboard-подписчик зовёт updateConfigInfo. Поэтому прямой вызов
	// UpdateConfigStatusFunc здесь убран. UpdateCoreStatusFunc оставлен
	// (VpnState-канал, вне scope этого шага).
	if ac.UIService != nil {
		if ac.UIService.UpdateCoreStatusFunc != nil {
			ac.UIService.UpdateCoreStatusFunc()
		}
	}

	// SPEC 115 §3: тоста об исключённых источниках здесь больше НЕТ (решение
	// пользователя). Тост исчезает через несколько секунд, а список
	// исключений на конфиге с десятком зависимых подписок в одну строку не
	// помещался — то есть ровно тот случай, ради которого сообщение и
	// показывали, пользователь дочитать не успевал. Роль забрали отчёт
	// вкладки «Итог» (полный, со скроллом и копированием) и стойкие пометки в
	// строках Wizard → Sources, которые живут, пока живёт причина.

	if !configValid {
		return &ConfigRejectedError{Err: outcome.CheckErr}
	}
	debuglog.InfoLog("RebuildConfigIfDirty: config.json written (%d bytes)", len(res.ConfigJSON))
	return nil
}

// loadTemplateForBuild reads the template for a build. A MISSING file is
// downloaded first — the same template.EnsureTemplate the wizard uses: after a
// startup refresh that failed (launched offline, network up by now) a start
// would otherwise stop at "no such file" although one request fixes it.
//
// A file that exists but does not parse is NOT replaced: it may be the user's
// own edit, and the returned error names the problem.
//
// fetched=true means the template was just downloaded, so config.json on disk
// was built without it.
func (ac *AppController) loadTemplateForBuild(l paths.Layout) (td *template.TemplateData, fetched bool, err error) {
	td, err = template.LoadTemplateData(l)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return td, false, err
	}
	debuglog.WarnLog("RebuildConfigIfDirty: %s is missing — downloading it before the build", template.GetTemplateFileName())
	ctx, cancel := context.WithTimeout(context.Background(), template.DownloadTimeout)
	defer cancel()
	td, _, err = template.EnsureTemplate(ctx, l, ac.GetURLBytes)
	if err != nil {
		return nil, false, err
	}
	// Вкладка Local прячет Configurator и показывает Download, пока файла
	// нет, — после докачки ей надо перечитать.
	if ac.UIService != nil && ac.UIService.UpdateConfigStatusFunc != nil {
		ac.UIService.UpdateConfigStatusFunc()
	}
	return td, true, nil
}

// configBuiltForOtherCore — config.json собран под другую версию ядра.
// Отметки нет (конфиг собран лаунчером, который её не ставил) — собирается
// заново один раз: прежние правила сборки новое ядро могло не принять. Версия
// ядра не прочиталась — нет.
func (ac *AppController) configBuiltForOtherCore() bool {
	if ac.FileService == nil {
		return false
	}
	built := locale.LoadSettings(ac.FileService.Layout.Data.Bin()).ConfigCoreVersion
	current := ac.coreVersionForBuildGate()
	if current == "" || built == current {
		return false
	}
	debuglog.WarnLog("config: built for core %q, the core is now %s — rebuilding config.json", built, current)
	return true
}

// rebuildConfigBeforeStart — pre-start hook of both engines (classic
// ProcessService.Start, daemon applyCurrentConfig). A non-nil error means the
// core must NOT be started, and the caller shows it (ShowRebuildError).
//
// Before, the error went to the log and the core came up on whatever
// config.json an earlier build had left — settings silently not applied, the
// way a launcher upgrade that lost its template went unnoticed.
//
// No state.json is not an error: config.json is then managed by hand and there
// is nothing to rebuild it from. A config the core rejected is not an error
// either: the previous config.json is still on disk and the start goes on with
// it (SPEC 132 §5А), the dialog has already said so.
//
// abandoned — отменён ли запуск (rebuildConfig); вызывающий сверяет его и сам,
// до разбора ошибки.
func (ac *AppController) rebuildConfigBeforeStart(forced bool, abandoned func() bool) error {
	// SPEC 185 §2.2: config.json ссылается на набор, которого нет на диске, —
	// ядро упало бы на старте. Сборка докачает файл либо снимет правило.
	if !forced && ac.configReferencesMissingRuleSet() {
		forced = true
	}
	if !forced && ac.configBuiltForOtherCore() {
		forced = true
	}
	err := ac.rebuildConfig(forced, abandoned)
	if errors.Is(err, state.ErrNotFound) {
		debuglog.InfoLog("pre-start rebuild: no state.json — config.json is used as is")
		return nil
	}
	if IsConfigRejected(err) {
		debuglog.WarnLog("pre-start rebuild: the start goes on without a new config: %v", err)
		if abandoned == nil || !abandoned() {
			ac.raiseMainWindow() // причина показана диалогом, а окно может быть в трее
		}
	}
	return ignoreConfigRejected(err)
}

// CleanOrphanRuleSets removes bin/rule-sets/*.srs files not referenced by any
// saved LOCAL wizard state — the same multi-stage live-set the rebuild GC
// (Step 5.5) uses. Returns the removed filenames.
//
// SPEC 098: local-scoped. Remote machines keep their .srs under their own
// directory and garbage-collect within it, so this call can neither delete
// nor retain their files.
//
// Used by the manual "clean unused rule-sets" action and the state-delete path
// (deleting a saved state frees the .srs only that state referenced). Multi-stage
// semantics are intentional: an .srs stays while ANY saved state still uses it.
//
// Conservative on template-load failure: returns the error WITHOUT deleting, so a
// transient template read can never wipe still-referenced preset .srs files.
func (ac *AppController) CleanOrphanRuleSets() ([]string, error) {
	if ac == nil || ac.FileService == nil {
		return nil, fmt.Errorf("CleanOrphanRuleSets: controller not initialized")
	}
	layout := ac.FileService.Layout
	td, err := template.LoadTemplateData(layout)
	if err != nil {
		return nil, fmt.Errorf("CleanOrphanRuleSets: load template: %w", err)
	}
	known := collectAllStageRuleSetTags(layout.Data, constants.ConfigTargetLocal, "", td)
	return services.DeleteOrphanRuleSets(layout.Data, known)
}

// cleanupLegacyOutboundsCache удаляет `bin/outbounds.cache.json`, если он
// существует (legacy SPEC 045 cache, выпиленный в SPEC 052). One-shot:
// файл не пересоздаётся новым кодом, поэтому достаточно удалить однажды
// и забыть. Best-effort — ошибки не критичны.
func cleanupLegacyOutboundsCache(d paths.DataDir) {
	path := platform.GetOutboundsCachePath(d)
	if _, err := os.Stat(path); err == nil {
		if remErr := os.Remove(path); remErr == nil {
			debuglog.InfoLog("cleanupLegacyOutboundsCache: removed legacy %s", path)
		} else {
			debuglog.WarnLog("cleanupLegacyOutboundsCache: failed to remove %s: %v", path, remErr)
		}
	}
}

// coreOSTooOldHint — пояснение к отказу ядра на macOS старше 13 (issue #162):
// ядро sing-box-lx для macOS собрано под 13.0 (libcronet), и на старой
// системе dyld падает до проверки конфига (нет фреймворка или символа). ""
// — не тот случай.
func coreOSTooOldHint(err error) string {
	if err == nil || runtime.GOOS != "darwin" || !macOSOlderThan(platform.DeviceOSVersion(), 13) {
		return ""
	}
	msg := err.Error()
	if !strings.Contains(msg, "dyld") && !strings.Contains(msg, "Library not loaded") && !strings.Contains(msg, "Symbol not found") {
		return ""
	}
	if runtime.GOARCH == "arm64" {
		return "\n\n" + locale.T("On Apple Silicon the sing-box core needs macOS 13 (Ventura) or newer.")
	}
	// Intel: обычная сборка ядра (minos 13) не грузится, но у форка есть
	// legacy-сборка без naive — её ставит повторная загрузка ядра.
	return "\n\n" + locale.T("This core build needs macOS 13 or newer. Download the core again: on an Intel Mac with an older macOS the launcher installs the legacy build, without the naive protocol.")
}

// macOSOlderThan — major версии productVersion ("12.7.6") меньше major;
// неразобранная версия — false (без ложной тревоги).
func macOSOlderThan(version string, major int) bool {
	head := version
	if i := strings.IndexByte(head, '.'); i >= 0 {
		head = head[:i]
	}
	n, err := strconv.Atoi(strings.TrimSpace(head))
	return err == nil && n < major
}
