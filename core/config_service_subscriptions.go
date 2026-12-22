package core

// config_service_subscriptions.go — SPEC 070 split из config_service.go (pure move).
// Subscription fetch / refresh пайплайн: per-source meta+raw-cache sweep,
// single-source refresh (in-place и через state.json), orphan GC, preview-node
// извлечение.
//
// **Lock boundaries сохранены ровно как были** в config_service.go:
//   - refreshSubscriptionsMetaAndCache НЕ берёт SubscriptionMu сам — его держит
//     caller (UpdateConfigFromSubscriptions, остался в config_service.go);
//   - RefreshSingleSubscription держит SubscriptionMu на весь load→mutate→save;
//   - RefreshSourceInPlace качает БЕЗ мьютекса (сеть на in-memory URL), а
//     закрепление результата на диске (persistFetchResultForSource, SPEC 116
//     W13) берёт тот же SubscriptionMu на свой короткий load→mutate→save.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// subscriptionsRefresh — итог загрузки подписок по их UpdateStatus.
type subscriptionsRefresh struct {
	OK        int
	Failed    int
	LastError string // причина последней неудачи
	HasNodes  bool   // у загружавшихся подписок есть узлы, новые или прежние
}

// Total — сколько подписок загружалось.
func (r subscriptionsRefresh) Total() int { return r.OK + r.Failed }

// NoneRefreshed — подписки есть, но не обновилась ни одна.
func (r subscriptionsRefresh) NoneRefreshed() bool { return r.OK == 0 && r.Failed > 0 }

// Err — ошибка для итога NoneRefreshed.
func (r subscriptionsRefresh) Err() error {
	return &SubscriptionsNotRefreshedError{Failed: r.Failed, Reason: r.LastError}
}

// subscriptionFetchFailed — последняя загрузка подписки не удалась. Ошибка
// загрузки живёт только в UpdateStatus: refresh-функции её не возвращают.
func subscriptionFetchFailed(src *state.Source) bool {
	return src != nil && src.UpdateStatus != nil && src.UpdateStatus.LastStatus == "err"
}

// refreshSubscriptionsMetaAndCache — SPEC 052 phase 5: per-source HTTP fetch
// → парсинг metadata (headers + inline #-comments) → запись raw body в
// `bin/subscriptions/<id>.raw`, заполнение `Source.Meta`.
//
// **Concurrency**: caller (`UpdateConfigFromSubscriptions`) держит
// `ac.SubscriptionMu` на весь load→mutate→save цикл, чтобы конкурентные
// per-source Refresh'и из UI не теряли изменения этой sweep'а. См. SPEC 052
// phase 8 race-fix.
//
// Поведение:
//   - Идём по `state.Sources` (только subscription, enabled, URL ≠ "");
//   - На success: материализованные nodes[] (merge по сырому тегу),
//     обновлённые заголовки провайдера в Meta и канонический updateStatus;
//   - На failure: nodes[] не тронуты (SPEC 113-A), ошибка — в updateStatus;
//   - Persist state.json через `state.Save` (atomic); ошибка записи
//     возвращается: сборка читает узлы с диска, и без записи загрузки не было.
func refreshSubscriptionsMetaAndCache(s *state.State, dataDir paths.DataDir) (subscriptionsRefresh, error) {
	var out subscriptionsRefresh
	if s == nil {
		return out, nil
	}

	dirty := false

	// Считаем enabled subscriptions для progress reporting.
	enabledCount := 0
	for _, src := range s.Sources {
		if src.Kind == state.SourceKindSubscription && src.Enabled && src.URL != "" {
			enabledCount++
		}
	}

	ac := GetController()
	progress := func(p float64, msg string) {
		if ac != nil && ac.UIService != nil && ac.UIService.UpdateParserProgressFunc != nil {
			ac.UIService.UpdateParserProgressFunc(p, msg)
		}
	}

	// Настройки приложения — дефолт капа max_nodes (SPEC 118 Т1); читаются
	// один раз на весь sweep, а не на каждую подписку.
	settings := locale.LoadSettings(dataDir.Bin())

	// Фан-аут по подпискам остаётся последовательным (memory:
	// subscription_scale_fanout) — параллельный fetch сотен подписок
	// стампедил бы сетевой стек.
	idx := 0
	for i := range s.Sources {
		src := &s.Sources[i]
		if src.Kind != state.SourceKindSubscription || !src.Enabled || src.URL == "" {
			continue
		}
		idx++
		// Progress: 0..70% — fetch phase (до старого parser-pipeline'а который покрывает 70..100).
		pct := float64(idx) / float64(enabledCount) * 70.0
		shortURL := src.URL
		if len(shortURL) > 60 {
			shortURL = shortURL[:60] + "…"
		}
		progress(pct, fmt.Sprintf("Fetching %d/%d: %s", idx, enabledCount, shortURL))

		if refreshOneSubscriptionSource(src, settings) {
			dirty = true
		}
		if subscriptionFetchFailed(src) {
			out.Failed++
			out.LastError = src.UpdateStatus.LastErrorMsg
		} else {
			out.OK++
		}
		if len(src.Nodes) > 0 {
			out.HasNodes = true
		}
	}

	if dirty {
		statePath := platform.GetWizardStatePath(dataDir)
		if err := s.Save(statePath); err != nil {
			return out, fmt.Errorf("save state after refresh: %w", err)
		}
	}
	return out, nil
}

// refreshOneSubscriptionSource — атомарный fetch одного source: скачать →
// SubMeta из заголовков → ParseSubscriptionBody → MergeSubscriptionNodes →
// updateStatus (SPEC 118 W3, PLAN §3.1). Возвращает true если что-то
// изменилось (caller должен сохранить state).
//
// Пишет ТОЛЬКО новые slice/pointer'ы (src.Nodes, src.Meta, src.UpdateStatus
// заменяются, не мутируются): UI-пути RefreshSourceInPlace работают со
// value-snapshot'ом источника, и мутация разделяемых объектов утекала бы в
// модель мимо UI-thread.
//
// На failed fetch / недостоверный разбор: nodes[] НЕ трогаются (SPEC 113-A),
// ошибка — в updateStatus. На success: merge в nodes[], заголовки в Meta.
func refreshOneSubscriptionSource(src *state.Source, settings locale.Settings) bool {
	if src == nil || src.Kind != state.SourceKindSubscription || src.URL == "" {
		return false
	}
	now := time.Now().UTC().Format(time.RFC3339)

	// Идентификация источника (пустые поля → глобальные настройки):
	// провайдеры ветвят выдачу по User-Agent и привязывают подписку к
	// устройству по HWID.
	res, fetchErr := subscription.FetchSubscriptionWithMetaFor(src.URL, SourceIdentityOf(src))

	if fetchErr != nil {
		// Заголовки провайдера — новая копия, не мутация разделяемого
		// указателя: их читает UI со своего value-snapshot'а.
		meta := state.SubMeta{}
		if src.Meta != nil {
			meta = *src.Meta
		}
		// SPEC 061: структурированный announce нужен обеим формам ошибки —
		// UI рисует по нему диалог с текстом провайдера и кликабельным URL,
		// а не плоскую строку ошибки.
		meta.ProviderAnnounce = nil
		errURL := ""
		httpCode := 0
		if ae, ok := subscription.IsAnnounceError(fetchErr); ok {
			a := ae.Announce
			meta.ProviderAnnounce = &a
			errURL = a.URL
		}
		if httpErr, ok := subscription.IsHTTPError(fetchErr); ok {
			httpCode = httpErr.StatusCode
			if httpErr.Announce != nil && !httpErr.Announce.IsEmpty() {
				meta.ProviderAnnounce = httpErr.Announce
				errURL = httpErr.Announce.URL
			}
		} else if res != nil {
			httpCode = res.HTTPStatus
			if meta.ProviderAnnounce == nil {
				meta.ProviderAnnounce = res.Meta.ProviderAnnounce
			}
		}
		src.Meta = &meta
		if a := meta.ProviderAnnounce; a != nil && a.HWIDNotSupported {
			fetchErr = errors.New(subscription.HWIDNotSupportedNotice)
		}
		// Канонический статус: nodes[] не тронуты вообще (SPEC 113-A).
		src.UpdateStatus = failedSubStatus(src.UpdateStatus, src.URL, now, fetchErr, httpCode, errURL)
		debuglog.WarnLog("refreshOneSubscriptionSource: source %s fetch failed: %v", src.ID, fetchErr)
		return true
	}

	// Единственное место разбора тела подписки (SPEC Т3): кап резолвится
	// «настройка подписки → дефолт настроек приложения», аварийный потолок
	// 3000 клэмпится внутри парсера.
	capN := resolveSubscriptionMaxNodes(src.MaxNodes, settings)
	material, matErr := config.MaterializeSubscriptionBody(src.ID, res.Body, src.Skip, capN)

	// Панель не увидела HWID и вместо состава прислала заглушку: подписка —
	// узлы и заголовки прежнего ответа — не переписывается, человеку остаётся
	// заметка. Настоящие узлы вместе с этим заголовком обновляются как обычно.
	if a := res.Meta.ProviderAnnounce; a != nil && a.HWIDNotSupported && !material.HasRealNodes() {
		meta := state.SubMeta{}
		if src.Meta != nil {
			meta = *src.Meta
		}
		meta.ProviderAnnounce = a
		src.Meta = &meta
		src.UpdateStatus = failedSubStatus(src.UpdateStatus, src.URL, now,
			errors.New(subscription.HWIDNotSupportedNotice), res.HTTPStatus, a.URL)
		return true
	}

	// Достоверность (SPEC 113-A): обрыв разбора — недостоверен. Тело, из
	// которого не родилось НИ ОДНОЙ записи при наличии per-record деградаций,
	// тоже: так выглядит HTML-страница вместо подписки, и удалить по ней все
	// узлы значило бы потерять состояние из-за мусорного ответа. Ноль записей
	// БЕЗ деградаций — легально (пользователь skip'ом отсёк всё): merge
	// честно удалит исчезнувших. material == nil при nil-ошибке парсера —
	// дефект контракта ниже по стеку: тоже недостоверно (фикс ревью W3 —
	// прежняя форма выражения разыменовывала бы nil в ветке trusted).
	//
	// SPEC 116 W11: считается по СОБРАВШИМСЯ узлам (material.Supported), а не
	// по длине Nodes — в ней теперь живут и неразобранные записи
	// (kind=unsupported). HTML-страница вместо подписки даёт полный список
	// отбракованных строк, и посчитай мы их узлами, ответ объявился бы
	// достоверным и снёс бы весь состав.
	trusted := matErr == nil && material != nil && (material.Supported > 0 || len(material.Warnings) == 0)

	var mergeWarns []string
	if trusted {
		// SPEC 213: правила импорта — по свежим телам, до merge. Каждое
		// обновление начинает с чистого узла, замены не накапливаются.
		ruleMarks, ruleWarns := config.ApplyImportRules(material.Nodes, src.ActiveImportRules())
		_, mergeWarns = state.MergeSubscriptionNodes(src, &state.SubFetchMaterial{
			Nodes:        material.Nodes,
			Truncated:    material.Truncated,
			RuleDisabled: ruleMarks,
		}, true)
		mergeWarns = append(mergeWarns, ruleWarns...)
		src.UpdateStatus = successSubStatus(src.URL, now, res.HTTPStatus, res.RawBodyBytes, material, mergeWarns)
		src.UpdateStatus.ImportRulesApplied = src.ImportRulesFingerprint()
	} else {
		reason := matErr
		if reason == nil {
			if material == nil {
				reason = fmt.Errorf("subscription parser returned no material")
			} else {
				reason = fmt.Errorf("subscription body yielded no nodes (%d record(s) degraded)", len(material.Warnings))
			}
		}
		st := failedSubStatus(src.UpdateStatus, src.URL, now, reason, res.HTTPStatus, "")
		if material != nil {
			// Причины «почему не родилось» — пользователю в диагностику.
			st.Warnings = append(st.Warnings, parseFetchWarnings(material)...)
		}
		src.UpdateStatus = st
		debuglog.WarnLog("refreshOneSubscriptionSource: source %s body untrusted: %v — nodes kept", src.ID, reason)
	}

	// Заголовки провайдера успешного ответа: канонический дом SubMeta.
	// Диагностика (даты, коды, счёт узлов, truncated) живёт в updateStatus —
	// второго её экземпляра в состоянии нет.
	merged := res.Meta // value-copy
	src.Meta = &merged
	return true
}

// resolveSubscriptionMaxNodes — резолв капа принятых узлов (SPEC Т1,
// двухступенчатый — провайдерского заголовка у max_nodes не существует):
// настройка подписки → дефолт настроек приложения → аварийный
// потолок-константа (клэмп 3000 внутри ParseSubscriptionBody).
func resolveSubscriptionMaxNodes(subMax int, settings locale.Settings) int {
	if subMax > 0 {
		return subMax
	}
	if settings.DefaultSubscriptionMaxNodes > 0 {
		return settings.DefaultSubscriptionMaxNodes
	}
	return 0 // → configtypes.MaxNodesPerSubscription в парсере
}

// failedSubStatus — канонический updateStatus неудачной попытки: ошибка и
// счётчики свежие, память о последнем успехе (даты, счёт узлов, warnings
// живых nodes[]) сохраняется — отчёт сборки и UI продолжают видеть
// диагностику материала, на котором подписка реально живёт.
func failedSubStatus(prev *state.SubUpdateStatus, url, now string, err error, httpCode int, errURL string) *state.SubUpdateStatus {
	st := &state.SubUpdateStatus{
		URLAtFetch:     url,
		LastAttemptAt:  now,
		LastStatus:     "err",
		ErrorCount:     1,
		LastErrorMsg:   err.Error(),
		LastErrorURL:   errURL,
		HTTPStatusCode: httpCode,
	}
	if prev != nil {
		st.ErrorCount = prev.ErrorCount + 1
		st.LastSuccessAt = prev.LastSuccessAt
		st.RawBodyBytes = prev.RawBodyBytes
		st.NodesCountFetched = prev.NodesCountFetched
		st.Truncated = prev.Truncated
		st.ImportRulesApplied = prev.ImportRulesApplied
		st.Warnings = append([]state.FetchWarning(nil), prev.Warnings...)
	}
	return st
}

// parseFetchWarnings — деградации разбора в форме updateStatus: строка
// разбора плюс её машинный код, если он назначен.
func parseFetchWarnings(material *config.SubscriptionFetchMaterial) []state.FetchWarning {
	if material == nil || len(material.Warnings) == 0 {
		return nil
	}
	out := make([]state.FetchWarning, 0, len(material.Warnings))
	for _, w := range material.Warnings {
		out = append(out, state.FetchWarning{Kind: "parse", Message: w})
	}
	for _, c := range material.WarningCodes {
		if c.Index < 0 || c.Index >= len(out) {
			continue
		}
		out[c.Index].Code = c.Code
		out[c.Index].Params = c.Params
	}
	return out
}

// successSubStatus — канонический updateStatus успешного fetch+merge:
// per-record деградации парсера и merge персистятся здесь — отчёт сборки и
// UI читают их из состояния, ничего не перепарсивая (jsontab-К4).
func successSubStatus(url, now string, httpStatus int, rawBytes int64, material *config.SubscriptionFetchMaterial, mergeWarns []string) *state.SubUpdateStatus {
	st := &state.SubUpdateStatus{
		URLAtFetch:     url,
		LastAttemptAt:  now,
		LastSuccessAt:  now,
		LastStatus:     "ok",
		HTTPStatusCode: httpStatus,
		RawBodyBytes:   rawBytes,
	}
	if material != nil {
		// Счёт узлов — СОБРАВШИХСЯ: неразобранные записи (SPEC 116 W11) ездят
		// в том же Nodes, но узлами подписки не являются — их число UI
		// показывает отдельным слагаемым («38 + 5 unsupported»).
		st.NodesCountFetched = material.Supported
		st.Truncated = material.Truncated
		st.Warnings = append(st.Warnings, parseFetchWarnings(material)...)
	}
	for _, w := range mergeWarns {
		st.Warnings = append(st.Warnings, state.FetchWarning{Kind: "merge", Message: w})
	}
	return st
}

// RefreshSourceInPlace — SPEC 052 phase 7 cold-start path: fetch+raw+meta для
// одного source, переданного по pointer'у из in-memory wizard model. Fetch
// идёт на in-memory URL — это и есть смысл пути, и он даёт корректный UX в
// трёх сценариях:
//
//  1. Cold start, state.json ещё нет (свежая инсталляция, шаблон с дефолтными
//     URL'ами в model). Refresh должен работать без принуждения к Save.
//  2. Существующий state, пользователь добавил новый URL и сразу кликнул
//     Refresh — fetch на in-memory URL, не на старый из state.json.
//  3. Пользователь редактирует URL существующего source и кликает Refresh —
//     то же самое, актуальный URL побеждает.
//
// SPEC 116 W13 (баг обкатки): результат ДОПОЛНИТЕЛЬНО закрепляется в
// state.json — для ЭТОГО источника и только для полей, которые родил fetch
// (persistFetchResultForSource). Прежде путь не писал на диск вовсе, и это
// был единственный вход fetch'а с таким свойством: у ↻ строки результат жил
// только в памяти визарда, а state.json тем временем переписывали ДРУГИЕ
// писатели (heartbeat, VPN-event retry, Update) — каждый со своей копии,
// загруженной с диска, и целым файлом. Разойтись двум копиям достаточно было
// одного клика: дальше любая полная запись — хоть Save визарда, хоть
// авто-обновление — молча выбрасывала результат другой стороны. На живой
// машине это выглядело так: ↻ отработал, лог показал разбор, а в state.json
// у подписки остались last_success_at и состав узлов часовой давности.
//
// Записываются ТОЛЬКО поля fetch'а (nodes/updateStatus/meta/pendingDisabled)
// — остальным в записи владеет визард, и переносить сюда его правки нельзя:
// снимок в горутине старше живой модели ровно настолько, сколько летел fetch.
//
// Concurrency: запись идёт под SubscriptionMu — тем же, которым сериализуются
// heartbeat и Update. UI button-state блокирует двойной клик по той же row.
//
// Возвращает (changed, err): changed=true если результат fetch'а изменил
// запись (caller должен пере-рендерить row); err — ошибки fetch'а. Неудача
// закрепления на диске не отменяет успех обновления в памяти: визард сохранит
// его своим Save.
func (svc *ConfigService) RefreshSourceInPlace(src *state.Source) (bool, error) {
	return svc.RefreshSourceInPlaceFor(src, constants.ConfigTargetLocal, "")
}

// RefreshSourceInPlaceFor — то же для Конфигуратора заданной цели (SPEC 165):
// результат фетча закрепляется в файле состояния ЭТОЙ цели — локальном при
// target=local, `remote/<machineID>/state.json` при target=remote. До
// SPEC 165 путь был локальным безусловно, и Refresh в Конфигураторе машины
// перезаписывал локальный источник с тем же ID (профили машин — копии).
func (svc *ConfigService) RefreshSourceInPlaceFor(src *state.Source, target, machineID string) (bool, error) {
	if src == nil {
		return false, fmt.Errorf("RefreshSourceInPlace: nil source")
	}
	if src.Kind != state.SourceKindSubscription {
		return false, fmt.Errorf("source %s is not a subscription (type=%q)", src.ID, src.Kind)
	}
	if src.URL == "" {
		return false, fmt.Errorf("source %s has empty URL", src.ID)
	}
	dataDir := svc.ac.FileService.Layout.Data

	// Дефолт капа — настройки приложения (SPEC Т1); их отсутствие на
	// cold-start нормально: парсер клэмпит своим потолком.
	settings := locale.LoadSettings(dataDir.Bin())

	before := nodesDigest(src.Nodes)
	changed := refreshOneSubscriptionSource(src, settings)
	if changed {
		svc.persistFetchResultForSource(src, dataDir, target, machineID, nodesDigest(src.Nodes) != before)
	}
	return changed, nil
}

// persistFetchResultForSource закрепляет в state.json результат fetch'а ОДНОГО
// источника (SPEC 116 W13).
//
// Почему не Save целой модели: модель принадлежит визарду, и её запись — его
// Save. Здесь на руках только снимок одного источника, снятый до fetch'а;
// всё, что в нём НЕ результат сети (url, skip, тег-политика, замена, подпись,
// enabled), к моменту приземления могло устареть на любую правку пользователя.
// Поэтому в дисковую запись переносятся ровно те же поля, что переносит
// business.applyFetchResultFields в модель — список обязан совпадать с ним.
//
// Источник, которого на диске нет (визард ещё не сохранял его — сценарий 1
// cold-start), НЕ создаётся: state.json пишет визард, и родить там половину
// записи значило бы подсунуть ему источник без url и подписи.
//
// Цель (SPEC 165): файл и мьютекс выбираются по target/machineID —
// SubscriptionMu и локальный state.json для Local, MachineStateLock(id) и
// файл машины для remote. Признак «локальный конфиг устарел» поднимается
// только для Local: устаревание машины выражает sha-сравнение её строки.
//
// nodesChanged — сменился ли состав nodes[]: провал загрузки и тот же состав
// конфиг не старят (обновлён только статус подписки).
func (svc *ConfigService) persistFetchResultForSource(src *state.Source, dataDir paths.DataDir, target, machineID string, nodesChanged bool) {
	if src == nil || src.ID == "" || svc == nil || svc.ac == nil {
		return
	}
	remote := strings.EqualFold(strings.TrimSpace(target), constants.ConfigTargetRemote) && strings.TrimSpace(machineID) != ""
	statePath := platform.GetWizardStatePath(dataDir)
	var mu sync.Locker = &svc.ac.SubscriptionMu
	if remote {
		statePath = platform.GetWizardStatePathFor(dataDir, constants.ConfigTargetRemote, machineID)
		mu = svc.ac.MachineStateLock(machineID)
	}
	mu.Lock()
	defer mu.Unlock()

	s, err := state.Load(statePath)
	if err != nil {
		// Cold start (state.json ещё нет) — не ошибка пути: результат живёт в
		// модели, визард сохранит его своим Save.
		debuglog.DebugLog("persistFetchResultForSource: state.Load: %v — result stays in memory", err)
		return
	}
	disk := s.FindSource(src.ID)
	if disk == nil || disk.Kind != state.SourceKindSubscription {
		debuglog.DebugLog("persistFetchResultForSource: source %s not saved by the wizard yet — skipped", src.ID)
		return
	}
	disk.Nodes = src.Nodes
	disk.UpdateStatus = src.UpdateStatus
	disk.Meta = src.Meta
	disk.PendingDisabled = src.PendingDisabled

	if err := s.Save(statePath); err != nil {
		debuglog.WarnLog("persistFetchResultForSource: state.Save: %v", err)
		return
	}
	// «Конфиг устарел» (SPEC Т4): состав узлов на диске сменился, но сборку
	// отсюда не запускаем — это решение пользователя, как и у
	// RefreshSingleSubscription. Только для Local (SPEC 165) и только при
	// сменившемся составе: провал и тот же ответ не дают ложного «restart».
	if !remote && nodesChanged && svc.ac.StateService != nil {
		svc.ac.StateService.MarkConfigStale()
	}
}

// RefreshSingleSubscription — SPEC 052 phase 7: per-source manual refresh,
// триггеренный из UI (кнопка Refresh per row). Делает fetch+meta+raw для
// одного source, обновляет state.json (atomic).
//
// Не запускает Rebuild — это решение пользователя (Rebuild button рядом
// либо AutoRebuildOnChange). Не трогает другие source'ы.
//
// Возвращает обновлённый Source (его Meta) для отображения в UI без
// повторного Load.
func (svc *ConfigService) RefreshSingleSubscription(sourceID string) (*state.Source, error) {
	src, _, err := svc.refreshSingleSubscription(sourceID)
	return src, err
}

// refreshSingleSubscription — RefreshSingleSubscription с признаком
// «состав узлов сменился» (для плашки автообновления).
func (svc *ConfigService) refreshSingleSubscription(sourceID string) (*state.Source, bool, error) {
	if sourceID == "" {
		return nil, false, fmt.Errorf("RefreshSingleSubscription: empty source id")
	}
	dataDir := svc.ac.FileService.Layout.Data
	statePath := platform.GetWizardStatePath(dataDir)

	// SPEC 052 phase 8 race-fix: load+mutate+save сериализуем через
	// SubscriptionMu — параллельный heartbeat/manual Update обновляющий
	// другие source'ы не должен потеряться от этой single-source save'ы.
	svc.ac.SubscriptionMu.Lock()
	defer svc.ac.SubscriptionMu.Unlock()

	s, err := state.Load(statePath)
	if err != nil {
		return nil, false, fmt.Errorf("load state: %w", err)
	}

	src := s.FindSource(sourceID)
	if src == nil {
		return nil, false, fmt.Errorf("source not found: %s", sourceID)
	}
	if src.Kind != state.SourceKindSubscription {
		return nil, false, fmt.Errorf("source %s is not a subscription (type=%q)", sourceID, src.Kind)
	}

	settings := locale.LoadSettings(dataDir.Bin())
	before := nodesDigest(src.Nodes)
	dirty := refreshOneSubscriptionSource(src, settings)
	nodesChanged := false
	if dirty {
		if err := s.Save(statePath); err != nil {
			return src, false, fmt.Errorf("save state after refresh: %w", err)
		}
		// «Конфиг устарел» (SPEC Т4): fetch-merge поднимает признак, но
		// НИКОГДА не запускает пересборку сам — это решение пользователя
		// (Rebuild рядом либо AutoRebuildOnChange). Только при сменившемся
		// составе узлов: провал загрузки и тот же ответ обновляют лишь статус
		// подписки, и синяя 🔄 «restart to apply» была бы ложной.
		nodesChanged = nodesDigest(src.Nodes) != before
		if nodesChanged && svc.ac.StateService != nil {
			svc.ac.StateService.MarkConfigStale()
		}
	}
	return src, nodesChanged, nil
}

// machineSubscriptionsRefresh — итог обхода подписок одного файла состояния
// (SPEC 164 §4.2): сколько источников сменили состав узлов, какие упали.
type machineSubscriptionsRefresh struct {
	// Changed — ID подписок, у которых изменился состав nodes[].
	Changed []string
	// Failed — ошибки фетча по ID (nodes[] у них не тронуты, SPEC 113-A).
	Failed map[string]string
	// Titles — подписи изменившихся подписок для журнала (profile-title или
	// имя, иначе хвост URL).
	Titles []string
}

// refreshStaleSubscriptionsAt — обход подписок ОДНОГО файла состояния
// (SPEC 164): enabled + URL + устаревшие по effectiveReload (все — при
// force). Используется только обходом машин: локальный путь остаётся
// per-source с retry-таймерами (runScheduledRefresh) и здесь не трогается.
//
// mu — мьютекс этого файла: держится на весь load→mutate→save, как
// SubscriptionMu у локального. Фетч идёт под ним же — обход машины
// последовательный, а PATCH Debug API к тому же файлу обязан ждать, иначе
// вторая запись перетирает первую.
//
// «Изменился состав» считается по сериализации nodes[] до и после merge, а не
// по возврату refreshOneSubscriptionSource: тот отвечает true и на провал
// (обновлён updateStatus), а деплоить по провалу нечего.
func (svc *ConfigService) refreshStaleSubscriptionsAt(statePath string, mu sync.Locker,
	settings locale.Settings, force bool, now time.Time) (machineSubscriptionsRefresh, error) {
	out := machineSubscriptionsRefresh{Failed: map[string]string{}}
	if mu != nil {
		mu.Lock()
		defer mu.Unlock()
	}
	s, err := state.Load(statePath)
	if err != nil {
		return out, fmt.Errorf("load state: %w", err)
	}
	dirty := false
	for i := range s.Sources {
		src := &s.Sources[i]
		if src.Kind != state.SourceKindSubscription || !src.Enabled || src.URL == "" {
			continue
		}
		if !force && !sourceIsStale(src, settings, now) {
			continue
		}
		before := nodesDigest(src.Nodes)
		if !refreshOneSubscriptionSource(src, settings) {
			continue
		}
		dirty = true
		if subscriptionFetchFailed(src) {
			out.Failed[src.ID] = src.UpdateStatus.LastErrorMsg
			continue
		}
		if nodesDigest(src.Nodes) != before {
			out.Changed = append(out.Changed, src.ID)
			out.Titles = append(out.Titles, subscriptionTitle(src))
		}
	}
	if dirty {
		if err := s.Save(statePath); err != nil {
			return out, fmt.Errorf("save state after refresh: %w", err)
		}
	}
	return out, nil
}

// nodesDigest — sha256 сериализации nodes[]; "" у пустого списка.
func nodesDigest(nodes []state.Node) string {
	if len(nodes) == 0 {
		return ""
	}
	raw, err := json.Marshal(nodes)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// subscriptionTitle — подпись подписки для журнала: profile-title провайдера,
// иначе имя, иначе хост URL.
func subscriptionTitle(src *state.Source) string {
	if src.Meta != nil && src.Meta.ProfileTitle != "" {
		return src.Meta.ProfileTitle
	}
	if src.Name != "" {
		return src.Name
	}
	if u, err := url.Parse(src.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return src.ID
}
