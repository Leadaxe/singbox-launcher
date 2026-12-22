package core

import (
	"errors"
	"time"

	"singbox-launcher/core/events"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/ctxutil"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
)

// SPEC 052 phase 8 — event-driven per-source auto-update.
//
// Старая модель (одна попытка на ВСЕ подписки + 2 retry × 20 сек) заменена на:
//
//   - **Heartbeat 1 час**: на каждом тике пробег по `state.Sources[]`.
//     Для каждой enabled subscription смотрим `meta.last_fetched_at`. Если
//     `now - last_fetched_at >= effective_reload` (per-source override или
//     `defaults.reload`) → fetch только этого source через
//     `RefreshSingleSubscription(id)`. Свежие источники пропускаются;
//     источник, чья последняя загрузка не удалась, свежим не считается.
//
//   - **Failure → 15-сек retry**: если загрузка не удалась (статус `err`
//     источника либо ошибка чтения/записи состояния), планируем
//     `time.AfterFunc(15s, retry)` — только после ПЕРВОГО сбоя подряд:
//     источник, который уже был в ошибке, опрашивается раз в обход. Один retry — не
//     рекурсивный; если retry тоже упал, ждём следующий heartbeat (1ч)
//     или VPN-event.
//
//   - **VPN-event trigger**: подписка на `events.VpnStateChanged` через
//     event bus. На событие — trigger fetch для source'ов с
//     `last_status="err"` (досрочный retry, не ждать heartbeat).
//
// Это устраняет паразитный апдейт-всех при старте (был bug — v4 поле
// parser.last_updated удалено в v5, всегда триггерило `shouldAutoUpdate=true`).
const (
	// autoUpdateHeartbeat — интервал между периодическими проверками
	// freshness всех source'ов. 1ч — достаточно частый, чтобы reagировать
	// на профильные `update.interval_hours` без burning сети.
	autoUpdateHeartbeat = 1 * time.Hour

	// autoUpdateRetryDelay — задержка перед единственным retry-ом для
	// одного source после failed fetch. 15s — пользователь успеет дождаться,
	// если ему важно; и не настолько долго, чтобы скрыть проблему.
	autoUpdateRetryDelay = 15 * time.Second

	// autoUpdateDefaultReload — fallback для source'ов без явного
	// `update.interval_hours` и без global `defaults.reload`.
	autoUpdateDefaultReload = 1 * time.Hour

	// autoUpdateEventCooldown — минимальный интервал между fetch-попытками
	// одного source через VPN-event handler (защита от storm'а при rapid
	// VPN on-off). Manual Refresh и heartbeat — без cooldown'а
	// (юзер явно кликнул / редкое событие).
	autoUpdateEventCooldown = 5 * time.Second
)

// startAutoUpdateLoop запускает периодический heartbeat + подписку на
// VPN-event'ы. Goroutine живёт пока ac.ctx не cancelled.
func (ac *AppController) startAutoUpdateLoop() {
	debuglog.InfoLog("Auto-update: Starting per-source heartbeat loop (heartbeat=%v, retry=%v)",
		autoUpdateHeartbeat, autoUpdateRetryDelay)

	if ac.autoUpdateRetryTimers == nil {
		ac.autoUpdateRetryTimers = make(map[string]*time.Timer)
	}
	if ac.autoUpdateEventLastFetch == nil {
		ac.autoUpdateEventLastFetch = make(map[string]time.Time)
	}

	// Subscribe to VPN events — trigger immediate retry for failed source'ов.
	if ac.EventBus != nil {
		ac.EventBus.Subscribe(events.VpnStateChanged, func(ev events.Event) {
			// VPN поднялся — обновлённые подписки и наборы уже в нём:
			// плашка «обновились» больше не нужна.
			if p, ok := ev.Payload.(events.VpnStateChangedPayload); ok && p.Running {
				ac.DismissSourceUpdateNotice()
			}
			ac.triggerRetryForFailedSources("vpn-state-changed")
			ac.retryFailedRuleSets("vpn-state-changed")
		})
	}

	// Первая проверка не моментально — даём UI стартануть и пользователю
	// увидеть текущие meta'ы; через короткую задержку запускаем initial sweep.
	if err := ctxutil.SleepWithContext(ac.ctx, 30*time.Second); err != nil {
		return
	}
	// Startup sweep respects the same user opt-out as the heartbeat below —
	// without this check a disabled auto-update still fetched every
	// subscription once per launch.
	if ac.StateService.IsAutoUpdateEnabled() {
		ac.runScheduledRefresh("startup")
		// SPEC 185: наборы правил (.srs) — тот же цикл, тот же гейт.
		ac.runScheduledSRSRefresh("startup", false)
		// SPEC 164: машины с флагом авто-деплоя — после локального обхода,
		// в той же горутине и с теми же гейтами.
		ac.runMachineSweep("startup")
	} else {
		debuglog.DebugLog("Auto-update: disabled by user, skipping startup sweep")
	}

	ticker := time.NewTicker(autoUpdateHeartbeat)
	defer ticker.Stop()

	for {
		select {
		case <-ac.ctx.Done():
			debuglog.InfoLog("Auto-update: Context cancelled, stopping loop")
			ac.cancelAllRetryTimers()
			cancelSRSRetry()
			return
		case <-ticker.C:
			if !ac.StateService.IsAutoUpdateEnabled() {
				debuglog.DebugLog("Auto-update: disabled by user, skipping heartbeat")
				continue
			}
			if platform.IsSleeping() {
				debuglog.DebugLog("Auto-update: system asleep, skipping heartbeat")
				continue
			}
			ac.runScheduledRefresh("heartbeat")
			ac.runScheduledSRSRefresh("heartbeat", false)
			ac.runMachineSweep("heartbeat")
		}
	}
}

// runScheduledRefresh — пробег по source'ам, fetch только устаревших.
//
// Trigger source: "startup" / "heartbeat" / "vpn-state-changed" /
// "proxy-active-changed" — для логирования.
func (ac *AppController) runScheduledRefresh(trigger string) {
	if ac.IsStorageSwitching() {
		debuglog.DebugLog("Auto-update[%s]: data move in progress, skipping", trigger)
		return
	}
	statePath := platform.GetWizardStatePath(ac.FileService.Layout.Data)
	s, err := state.Load(statePath)
	if err != nil {
		debuglog.DebugLog("Auto-update[%s]: state.Load failed: %v", trigger, err)
		return
	}

	// Дефолт интервала — настройки приложения (SPEC 118 Т1); читаются один
	// раз на sweep.
	settings := locale.LoadSettings(ac.FileService.Layout.Data.Bin())

	now := time.Now().UTC()
	stale := 0
	skipped := 0
	for _, src := range s.Sources {
		if src.Kind != state.SourceKindSubscription || !src.Enabled || src.URL == "" {
			continue
		}
		if !sourceIsStale(&src, settings, now) {
			skipped++
			continue
		}
		stale++
		ac.refreshSourceWithRetry(src.ID, trigger)
	}
	debuglog.InfoLog("Auto-update[%s]: %d stale source(s) refreshed, %d skipped (fresh)",
		trigger, stale, skipped)
}

// sourceIsStale — true если с последней попытки fetch прошло >=
// effective_reload. Время попытки — канонический updateStatus.last_attempt_at.
// Source без единой попытки считается stale, как и источник, чья последняя
// загрузка не удалась: неудача ждёт следующего обхода, а не полного периода.
func sourceIsStale(src *state.Source, settings locale.Settings, now time.Time) bool {
	if subscriptionFetchFailed(src) {
		return true
	}
	lastAttempt := ""
	if src.UpdateStatus != nil {
		lastAttempt = src.UpdateStatus.LastAttemptAt
	}
	if lastAttempt == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, lastAttempt)
	if err != nil {
		return true
	}
	effective := effectiveReload(src, settings)
	return now.Sub(t.UTC()) >= effective
}

// effectiveReload — резолв интервала обновления (SPEC Т1, три ступени):
// настройка подписки `update.interval_hours` → заголовок провайдера
// `profile-update-interval` → дефолт настроек приложения; последним — свой
// встроенный fallback.
func effectiveReload(src *state.Source, settings locale.Settings) time.Duration {
	if src.Update != nil && src.Update.IntervalHours > 0 {
		return time.Duration(src.Update.IntervalHours) * time.Hour
	}
	if src.Meta != nil && src.Meta.ProfileUpdateIntervalHours > 0 {
		return time.Duration(src.Meta.ProfileUpdateIntervalHours) * time.Hour
	}
	if settings.DefaultSubscriptionReload != "" {
		if d, err := time.ParseDuration(settings.DefaultSubscriptionReload); err == nil && d > 0 {
			return d
		}
	}
	return autoUpdateDefaultReload
}

// refreshSourceWithRetry — fetch + meta + raw для одного source.
// На первый сбой подряд планирует один retry через 15 секунд.
func (ac *AppController) refreshSourceWithRetry(sourceID, trigger string) {
	if ac.IsStorageSwitching() {
		debuglog.DebugLog("Auto-update[%s]: data move in progress, skipping %s", trigger, sourceID)
		return
	}
	if ac.ConfigService == nil {
		return
	}
	debuglog.DebugLog("Auto-update[%s]: refreshing source %s", trigger, sourceID)
	firstFailure, err := ac.fetchSourceForAutoUpdate(sourceID)
	if err == nil {
		ac.cancelRetryTimer(sourceID) // на success отменяем pending retry
		return
	}
	if !firstFailure {
		debuglog.WarnLog("Auto-update[%s]: source %s still failing: %v (next attempt at next heartbeat or VPN event)",
			trigger, sourceID, err)
		return
	}
	debuglog.WarnLog("Auto-update[%s]: refresh failed for %s: %v — scheduling retry in %v",
		trigger, sourceID, err, autoUpdateRetryDelay)
	ac.scheduleSourceRetry(sourceID)
}

// fetchSourceForAutoUpdate — загрузка одного источника. Неудача загрузки
// возвращается ошибкой: refreshSingleSubscription оставляет её в UpdateStatus.
// firstFailure — предыдущая попытка источника была удачной. Загружать нечего
// (выключен, удалили на ходу) — не ошибка.
func (ac *AppController) fetchSourceForAutoUpdate(sourceID string) (firstFailure bool, err error) {
	src, changed, err := ac.ConfigService.refreshSingleSubscription(sourceID)
	if errors.Is(err, errSubscriptionSkipped) {
		debuglog.DebugLog("Auto-update: source %s: %v", sourceID, err)
		return false, nil
	}
	if changed {
		ac.noteSubscriptionsUpdated()
	}
	if err == nil && subscriptionFetchFailed(src) {
		return src.UpdateStatus.ErrorCount <= 1, errors.New(src.UpdateStatus.LastErrorMsg)
	}
	return err != nil, err
}

// scheduleSourceRetry — таймер на 15s; повторно не рекурсирует
// (success/fail после single retry — оба ведут к ожиданию следующего
// heartbeat'а или VPN-event'а).
func (ac *AppController) scheduleSourceRetry(sourceID string) {
	ac.autoUpdateRetryMu.Lock()
	defer ac.autoUpdateRetryMu.Unlock()

	if ac.autoUpdateRetryTimers == nil {
		ac.autoUpdateRetryTimers = make(map[string]*time.Timer)
	}
	// Cancel existing timer for this source if any.
	if existing, ok := ac.autoUpdateRetryTimers[sourceID]; ok {
		existing.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(autoUpdateRetryDelay, func() {
		// В карте не этот таймер — его отменили или сменили новым, когда он
		// уже сработал (Stop такой не останавливает): загружать не нужно, а
		// чужую запись трогать нельзя.
		ac.autoUpdateRetryMu.Lock()
		current := ac.autoUpdateRetryTimers[sourceID] == timer
		if current {
			delete(ac.autoUpdateRetryTimers, sourceID)
		}
		ac.autoUpdateRetryMu.Unlock()
		if !current {
			return
		}

		// За 15 секунд автообновление могли выключить, а данные — начать
		// переносить в другую папку.
		if ac.ConfigService == nil || ac.IsStorageSwitching() ||
			(ac.StateService != nil && !ac.StateService.IsAutoUpdateEnabled()) {
			debuglog.DebugLog("Auto-update[retry-15s]: skipped for source %s", sourceID)
			return
		}
		debuglog.InfoLog("Auto-update[retry-15s]: refreshing source %s", sourceID)
		// Второй retry не планируется.
		if _, err := ac.fetchSourceForAutoUpdate(sourceID); err != nil {
			debuglog.WarnLog("Auto-update[retry-15s]: source %s still failing: %v "+
				"(next attempt at next heartbeat or VPN event)", sourceID, err)
		}
	})
	ac.autoUpdateRetryTimers[sourceID] = timer
}

// cancelRetryTimer — отменяет pending retry для source: на success и перед
// ручным обновлением.
func (ac *AppController) cancelRetryTimer(sourceID string) {
	ac.autoUpdateRetryMu.Lock()
	defer ac.autoUpdateRetryMu.Unlock()
	if timer, ok := ac.autoUpdateRetryTimers[sourceID]; ok {
		timer.Stop()
		delete(ac.autoUpdateRetryTimers, sourceID)
	}
}

// cancelAllRetryTimers — на shutdown останавливаем всё, чтобы не было
// goroutine leak'а после ctx.Done().
func (ac *AppController) cancelAllRetryTimers() {
	ac.autoUpdateRetryMu.Lock()
	defer ac.autoUpdateRetryMu.Unlock()
	for id, timer := range ac.autoUpdateRetryTimers {
		timer.Stop()
		delete(ac.autoUpdateRetryTimers, id)
	}
}

// triggerRetryForFailedSources — на VPN-event пробегаемся по source'ам с
// `last_status="err"` и инициируем досрочный refresh.
//
// **Cooldown 5s per source**: rapid VPN switches / power events не должны
// генерировать N×fetches одной и той же подписки. Если последний event-
// triggered fetch < 5 сек назад — skip; остальные пути (manual Refresh,
// heartbeat) cooldown не затрагивает.
//
// Лёгкая операция (один state.Load + map look-ups + per-source goroutine
// внутри refreshSourceWithRetry); event handler в bus синхронный, так
// что мы не блокируем publisher'а — RefreshSingleSubscription идёт в
// фоне через AfterFunc'ы.
func (ac *AppController) triggerRetryForFailedSources(trigger string) {
	if ac.ConfigService == nil || ac.StateService == nil {
		return
	}
	if !ac.StateService.IsAutoUpdateEnabled() {
		return
	}
	statePath := platform.GetWizardStatePath(ac.FileService.Layout.Data)
	s, err := state.Load(statePath)
	if err != nil {
		return
	}
	now := time.Now()
	for _, src := range s.Sources {
		if src.Kind != state.SourceKindSubscription || !src.Enabled || src.URL == "" {
			continue
		}
		if src.UpdateStatus == nil || src.UpdateStatus.LastStatus != "err" {
			continue
		}
		if !ac.eventCooldownAllow(src.ID, now) {
			debuglog.DebugLog("Auto-update[%s]: cooldown skip for source %s (<5s since last event-fetch)",
				trigger, src.ID)
			continue
		}
		// Запускаем в отдельной goroutine — event-bus handler не должен ждать сети.
		go ac.refreshSourceWithRetry(src.ID, trigger)
	}
}

// eventCooldownAllow возвращает true и обновляет timestamp если с
// последнего event-triggered fetch'а данного source прошло >= 5 сек;
// иначе false (skip).
//
// Использует ту же mutex что и retry timers — операции дешёвые,
// дополнительный mutex ради них ставить избыточно.
func (ac *AppController) eventCooldownAllow(sourceID string, now time.Time) bool {
	ac.autoUpdateRetryMu.Lock()
	defer ac.autoUpdateRetryMu.Unlock()
	if ac.autoUpdateEventLastFetch == nil {
		ac.autoUpdateEventLastFetch = make(map[string]time.Time)
	}
	last, ok := ac.autoUpdateEventLastFetch[sourceID]
	if ok && now.Sub(last) < autoUpdateEventCooldown {
		return false
	}
	ac.autoUpdateEventLastFetch[sourceID] = now
	return true
}

// resumeAutoUpdate — вызывается после успешного manual Update'а: включает
// автообновление, выключенное на старте без config.json.
// Выключенное пользователем в настройках остаётся выключенным.
func (ac *AppController) resumeAutoUpdate() {
	if ac.StateService == nil || ac.StateService.IsAutoUpdateEnabled() {
		return
	}
	if locale.LoadSettings(ac.FileService.Layout.Data.Bin()).SubscriptionAutoUpdateDisabled {
		return
	}
	ac.StateService.SetAutoUpdateEnabled(true)
	debuglog.InfoLog("Auto-update: enabled after a successful manual update")
}
