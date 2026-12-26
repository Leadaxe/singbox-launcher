package core

// config_service_subscriptions.go — SPEC 070 split из config_service.go (pure move).
// Subscription fetch / refresh пайплайн: per-source meta+raw-cache sweep,
// single-source refresh (in-place и через state.json), orphan GC, preview-node
// извлечение.
//
// Сеть и запись разведены: подписка качается по снимку источника без блокировки
// файла (fetchSubscriptionSource), а ответ сливается с ТЕКУЩЕЙ записью внутри
// state.Update (subscriptionFetch.applyTo). Правка, сохранённая за время
// загрузки, остаётся. Загрузки локального профиля идут по одной
// (AppController.subscriptionFetchMu).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"time"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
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
	Failures  []subscriptionFailure
}

// subscriptionFailure — подписка, которая не обновилась. Error — причина без
// секретной части адресов (fetchErrorText).
type subscriptionFailure struct {
	ID, Name, Error string
}

// Total — сколько подписок загружалось.
func (r subscriptionsRefresh) Total() int { return r.OK + r.Failed }

// NoneRefreshed — подписки есть, но не обновилась ни одна.
func (r subscriptionsRefresh) NoneRefreshed() bool { return r.OK == 0 && r.Failed > 0 }

// Err — ошибка для итога NoneRefreshed.
func (r subscriptionsRefresh) Err() error {
	reason := r.LastError
	if n := len(r.Failures); n > 0 {
		reason = r.Failures[n-1].Error
	}
	return &SubscriptionsNotRefreshedError{Failed: r.Failed, Reason: reason}
}

// subscriptionFetchFailed — последняя загрузка подписки не удалась. Ошибка
// загрузки живёт только в UpdateStatus: refresh-функции её не возвращают.
func subscriptionFetchFailed(src *state.Source) bool {
	return src != nil && src.UpdateStatus != nil && src.UpdateStatus.LastStatus == "err"
}

var addressInText = regexp.MustCompile(`(?i)[a-z][a-z0-9+.\-]*://[^\s"']+`)

// shortAddress — адрес без логина, пути и параметров: в них ключ подписки.
func shortAddress(address string) string {
	scheme, rest, _ := strings.Cut(address, "://")
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	host, tail := rest[:end], rest[end:]
	host = host[strings.LastIndex(host, "@")+1:]
	if len(tail) > 1 {
		tail = "/…"
	}
	return scheme + "://" + host + tail
}

// fetchErrorText — причина неудачной загрузки для ответа API: ошибка HTTP
// называет адрес целиком, а при редиректе — и адрес, куда он ведёт. Ссылки из
// сообщения провайдера (бот, сайт) остаются.
func fetchErrorText(src *state.Source, fetchErr error) string {
	text := strings.ReplaceAll(src.UpdateStatus.LastErrorMsg, src.URL, shortAddress(src.URL))
	_, answered := subscription.IsHTTPError(fetchErr)
	if _, announced := subscription.IsAnnounceError(fetchErr); answered || announced {
		return text
	}
	return addressInText.ReplaceAllStringFunc(text, shortAddress)
}

// refreshSubscriptionsMetaAndCache качает все включённые подписки снимка s и
// заносит ответы в state.json. Вызывающий держит subscriptionFetchMu.
//
//   - Успех: материализованные nodes[] (merge по сырому тегу), заголовки
//     провайдера в Meta и канонический updateStatus;
//   - Неудача: nodes[] не тронуты (SPEC 113-A), ошибка — в updateStatus;
//   - Ошибка записи возвращается: сборка читает узлы с диска, и без записи
//     загрузки не было.
func refreshSubscriptionsMetaAndCache(s *state.State, dataDir paths.DataDir) (subscriptionsRefresh, error) {
	var out subscriptionsRefresh
	if s == nil {
		return out, nil
	}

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
	fetched := map[string]*subscriptionFetch{}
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

		fetched[src.ID] = fetchSubscriptionSource(src, settings)
	}
	if len(fetched) == 0 {
		return out, nil
	}

	err := state.Update(platform.GetWizardStatePath(dataDir), func(cur *state.State) error {
		applied := applySubscriptionFetches(cur, fetched, nil)
		for _, src := range applied {
			if subscriptionFetchFailed(src) {
				out.Failed++
				out.LastError = src.UpdateStatus.LastErrorMsg
				out.Failures = append(out.Failures, subscriptionFailure{
					ID: src.ID, Name: stateedit.SubscriptionName(src), Error: fetchErrorText(src, fetched[src.ID].err),
				})
			} else {
				out.OK++
			}
			if len(src.Nodes) > 0 {
				out.HasNodes = true
			}
		}
		if len(applied) == 0 {
			return state.ErrUnchanged
		}
		return nil
	})
	if err != nil {
		return out, fmt.Errorf("subscriptions refresh: %w", err)
	}
	return out, nil
}

// applySubscriptionFetches заносит ответы в источники текущего состояния и
// возвращает обновлённые — в порядке состояния. Источник, который за время
// загрузки удалили или выключили, выпадает; сменили ему URL — ответ чужой и
// отбрасывается.
// onApplied (nil — не нужен) получает источник и признак «состав сменился».
func applySubscriptionFetches(cur *state.State, fetched map[string]*subscriptionFetch, onApplied func(src *state.Source, nodesChanged bool)) []*state.Source {
	var applied []*state.Source
	for i := range cur.Sources {
		src := &cur.Sources[i]
		f := fetched[src.ID]
		if f == nil || src.Kind != state.SourceKindSubscription {
			continue
		}
		if src.URL != f.url || !src.Enabled && !f.off {
			debuglog.InfoLog("subscription %s: switched off or the address changed while it was loading, the answer is dropped", src.ID)
			continue
		}
		before := ""
		if onApplied != nil {
			before = nodesDigest(src.Nodes)
		}
		f.applyTo(src)
		if onApplied != nil {
			onApplied(src, nodesDigest(src.Nodes) != before)
		}
		applied = append(applied, src)
	}
	return applied
}

// subscriptionFetch — ответ на загрузку одной подписки, ещё не занесённый в
// состояние.
type subscriptionFetch struct {
	url      string // адрес, с которого качали
	at       string // время попытки, RFC3339
	res      *subscription.FetchResult
	err      error
	settings locale.Settings // дефолт капа max_nodes
	parsed   *parsedSubscription
	off      bool // подписку просили загрузить выключенной
}

// parsedSubscription — разобранное тело и фильтр, с которым его разобрали.
type parsedSubscription struct {
	skip     []map[string]string
	maxNodes int
	material *config.SubscriptionFetchMaterial
	err      error
}

// fetchSubscriptionSource качает подписку и разбирает тело. Источник только
// читается, блокировок не берёт.
func fetchSubscriptionSource(src *state.Source, settings locale.Settings) *subscriptionFetch {
	f := &subscriptionFetch{url: src.URL, at: time.Now().UTC().Format(time.RFC3339), settings: settings}
	// Идентификация источника (пустые поля → глобальные настройки):
	// провайдеры ветвят выдачу по User-Agent и привязывают подписку к
	// устройству по HWID.
	f.res, f.err = subscription.FetchSubscriptionWithMetaFor(src.URL, SourceIdentityOf(src))
	if f.err != nil {
		return f
	}
	f.parsed = f.parse(src)
	return f
}

// parse — единственное место разбора тела подписки (SPEC Т3): кап резолвится
// «настройка подписки → дефолт настроек приложения», аварийный потолок 3000
// клэмпится внутри парсера.
func (f *subscriptionFetch) parse(src *state.Source) *parsedSubscription {
	p := &parsedSubscription{skip: src.Skip, maxNodes: src.MaxNodes}
	capN := resolveSubscriptionMaxNodes(src.MaxNodes, f.settings)
	p.material, p.err = config.MaterializeSubscriptionBody(src.ID, f.res.Body, src.Skip, capN)
	return p
}

// takeParsed отдаёт разбор тела с фильтром и капом источника src. Готовый
// разбор отдаётся один раз (правила импорта меняют его узлы на месте) и только
// если фильтр за время загрузки не сменили; иначе тело разбирается заново.
func (f *subscriptionFetch) takeParsed(src *state.Source) *parsedSubscription {
	p := f.parsed
	f.parsed = nil
	if p != nil && p.maxNodes == src.MaxNodes && (len(p.skip) == 0 && len(src.Skip) == 0 || reflect.DeepEqual(p.skip, src.Skip)) {
		return p
	}
	return f.parse(src)
}

// applyTo заносит ответ в источник: SubMeta из заголовков →
// MergeSubscriptionNodes → updateStatus (SPEC 118 W3, PLAN §3.1).
//
// Пишет ТОЛЬКО новые slice/pointer'ы (src.Nodes, src.Meta, src.UpdateStatus
// заменяются, не мутируются): UI-пути RefreshSourceInPlace работают со
// value-snapshot'ом источника, и мутация разделяемых объектов утекала бы в
// модель мимо UI-thread.
//
// На failed fetch / недостоверный разбор: nodes[] НЕ трогаются (SPEC 113-A),
// ошибка — в updateStatus. На success: merge в nodes[], заголовки в Meta.
func (f *subscriptionFetch) applyTo(src *state.Source) {
	now, res, fetchErr := f.at, f.res, f.err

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
		debuglog.WarnLog("subscription fetch: source %s fetch failed: %v", src.ID, fetchErr)
		return
	}

	parsed := f.takeParsed(src)
	material, matErr := parsed.material, parsed.err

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
		return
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
			st.Warnings = mergeFetchWarnings(st.Warnings, parseFetchWarnings(material))
		}
		src.UpdateStatus = st
		debuglog.WarnLog("subscription fetch: source %s body untrusted: %v — nodes kept", src.ID, reason)
	}

	// Заголовки провайдера успешного ответа: канонический дом SubMeta.
	// Диагностика (даты, коды, счёт узлов, truncated) живёт в updateStatus —
	// второго её экземпляра в состоянии нет.
	merged := res.Meta // value-copy
	src.Meta = &merged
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

// mergeFetchWarnings дополняет предупреждения прежних попыток свежими: то же
// предупреждение (вид, тег, текст) остаётся одно, свежее. Без этого каждая
// неудачная попытка добавляла бы ещё одну копию, а записанное раньше без кода
// показывалось бы рядом с тем же, но с кодом.
func mergeFetchWarnings(prev, fresh []state.FetchWarning) []state.FetchWarning {
	type key struct{ kind, tag, message string }
	keyOf := func(w state.FetchWarning) key { return key{w.Kind, w.Tag, w.Message} }
	renewed := make(map[key]bool, len(fresh))
	for _, w := range fresh {
		renewed[keyOf(w)] = true
	}
	out := make([]state.FetchWarning, 0, len(prev)+len(fresh))
	for _, w := range prev {
		if !renewed[keyOf(w)] {
			out = append(out, w)
		}
	}
	return append(out, fresh...)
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
// (persistFetch). Прежде путь не писал на диск вовсе, и это
// был единственный вход fetch'а с таким свойством: у ↻ строки результат жил
// только в памяти визарда, а state.json тем временем переписывали ДРУГИЕ
// писатели (heartbeat, VPN-event retry, Update) — каждый со своей копии,
// загруженной с диска, и целым файлом. Разойтись двум копиям достаточно было
// одного клика: дальше любая полная запись — хоть Save визарда, хоть
// авто-обновление — молча выбрасывала результат другой стороны. На живой
// машине это выглядело так: ↻ отработал, лог показал разбор, а в state.json
// у подписки остались last_success_at и состав узлов часовой давности.
//
// На диск ответ сливается с ТЕМ, ЧТО ТАМ ЛЕЖИТ (persistFetch), а не снимком
// окна: несохранённые правки окна туда не попадают.
//
// Concurrency: запись идёт через state.Update. UI button-state блокирует
// двойной клик по той же row.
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

	if target != constants.ConfigTargetRemote {
		// Ручное обновление заменяет ждущий повтор автообновления.
		svc.ac.autoUpdate.sources.cancel(src.ID)
	}

	fetched := fetchSubscriptionSource(src, settings)
	svc.persistFetch(src.ID, fetched, dataDir, target, machineID)
	fetched.applyTo(src)
	return true, nil
}

// persistFetch закрепляет ответ на загрузку ОДНОГО источника в файле состояния
// цели (SPEC 116 W13, SPEC 165) — тем же слиянием с текущей записью, что у
// остальных загрузок. Пишет только при совпадении адреса: адрес, сменённый в
// окне и не сохранённый, даёт узлы, которых сохранённая подписка не знает, —
// они остаются в модели окна до Save.
//
// Источника на диске нет (визард ещё не сохранял его) — не создаётся:
// state.json пишет визард, и родить там половину записи значило бы подсунуть
// ему источник без url и подписи.
//
// Признак «локальный конфиг устарел» поднимается только для Local:
// устаревание машины выражает sha-сравнение её строки.
func (svc *ConfigService) persistFetch(sourceID string, f *subscriptionFetch, dataDir paths.DataDir, target, machineID string) {
	if sourceID == "" {
		return
	}
	if !strings.EqualFold(strings.TrimSpace(target), constants.ConfigTargetRemote) {
		machineID = ""
	}
	_, err := svc.storeFetch(sourceID, f, dataDir, machineID)
	switch {
	case errors.Is(err, state.ErrNotFound):
		// Cold start (state.json ещё нет) — не ошибка пути: результат живёт в
		// модели, визард сохранит его своим Save.
		debuglog.DebugLog("persistFetch: %v — result stays in memory", err)
	case errors.Is(err, errSubscriptionSkipped):
	case err != nil:
		debuglog.WarnLog("persistFetch: %v", err)
	}
}

// storedFetch — ответ, занесённый в файл состояния: запись после слияния и что
// сменилось в её составе.
type storedFetch struct {
	src            *state.Source
	nodesChanged   bool
	added, removed []string // теги узлов
}

// storeFetch заносит ответ на загрузку одной подписки в файл состояния —
// общая запись кнопки Refresh окна, автообновления и Debug API. machineID "" —
// этот компьютер. Ответ не подошёл (подписку удалили, выключили или сменили ей
// адрес, пока она грузилась) — errSubscriptionSkipped, файл прежний.
//
// Признак «локальный конфиг устарел» (SPEC Т4) поднимается только для Local
// (SPEC 165) и только при сменившемся составе узлов: провал загрузки и тот же
// ответ обновляют лишь статус подписки, и «restart to apply» был бы ложным.
// Сборку отсюда не запускаем.
func (svc *ConfigService) storeFetch(sourceID string, f *subscriptionFetch, dataDir paths.DataDir, machineID string) (storedFetch, error) {
	machineID = strings.TrimSpace(machineID)
	var out storedFetch
	err := state.Update(profileStatePath(dataDir, machineID), func(cur *state.State) error {
		var before []state.Node
		if src := cur.FindSource(sourceID); src != nil {
			before = src.Nodes
		}
		applied := applySubscriptionFetches(cur, map[string]*subscriptionFetch{sourceID: f},
			func(_ *state.Source, changed bool) { out.nodesChanged = changed })
		if len(applied) == 0 {
			return errSubscriptionSkipped
		}
		out.src = applied[0]
		out.added, out.removed = missingTags(before, out.src.Nodes), missingTags(out.src.Nodes, before)
		return nil
	})
	if err != nil {
		return storedFetch{}, err
	}
	if machineID == "" && out.nodesChanged && svc.ac.StateService != nil {
		svc.ac.StateService.MarkConfigStale()
	}
	return out, nil
}

// missingTags — теги узлов in, которых нет среди узлов of.
func missingTags(of, in []state.Node) []string {
	have := make(map[string]bool, len(of))
	for i := range of {
		have[of[i].Tag] = true
	}
	var out []string
	for i := range in {
		if !have[in[i].Tag] {
			out = append(out, in[i].Tag)
		}
	}
	return out
}

// profileStatePath — файл состояния профиля; machineID "" — этот компьютер.
func profileStatePath(dataDir paths.DataDir, machineID string) string {
	if machineID == "" {
		return platform.GetWizardStatePath(dataDir)
	}
	return platform.GetWizardStatePathFor(dataDir, constants.ConfigTargetRemote, machineID)
}

// refreshSubscriptionNow — загрузка одной сохранённой подписки по команде через
// Debug API: этот компьютер (machineID "") или профиль машины. Выключенная
// тоже грузится, как кнопкой Refresh её строки. Неудачная загрузка — не ошибка:
// она в UpdateStatus записи, а причина для ответа — в reason.
func (svc *ConfigService) refreshSubscriptionNow(machineID, sourceID string) (out storedFetch, reason string, err error) {
	dataDir := svc.ac.FileService.Layout.Data
	if machineID == "" {
		svc.ac.autoUpdate.sources.cancel(sourceID)
		svc.ac.subscriptionFetchMu.Lock()
		defer svc.ac.subscriptionFetchMu.Unlock()
	}
	s, err := state.Load(profileStatePath(dataDir, machineID))
	if err != nil {
		return out, "", fmt.Errorf("load state: %w", err)
	}
	src := s.FindSource(sourceID)
	if src == nil || src.Kind != state.SourceKindSubscription || src.URL == "" {
		return out, "", errSubscriptionSkipped
	}
	f := fetchSubscriptionSource(src, locale.LoadSettings(dataDir.Bin()))
	f.off = !src.Enabled
	if out, err = svc.storeFetch(sourceID, f, dataDir, machineID); err != nil {
		return out, "", err
	}
	if subscriptionFetchFailed(out.src) {
		reason = fetchErrorText(out.src, f.err)
	}
	return out, reason, nil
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
	svc.ac.autoUpdate.sources.cancel(sourceID)
	src, _, err := svc.refreshSingleSubscription(sourceID)
	return src, err
}

// errSubscriptionSkipped — подписка не загружена и статус её прежний:
// выключена, без адреса либо её удалили или сменили адрес, пока она грузилась.
var errSubscriptionSkipped = errors.New("subscription is off, has no address or was changed while loading")

// refreshSingleSubscription — RefreshSingleSubscription с признаком
// «состав узлов сменился» (для плашки автообновления). Загружать нечего —
// errSubscriptionSkipped.
func (svc *ConfigService) refreshSingleSubscription(sourceID string) (*state.Source, bool, error) {
	if sourceID == "" {
		return nil, false, fmt.Errorf("RefreshSingleSubscription: empty source id")
	}
	dataDir := svc.ac.FileService.Layout.Data
	statePath := platform.GetWizardStatePath(dataDir)

	svc.ac.subscriptionFetchMu.Lock()
	defer svc.ac.subscriptionFetchMu.Unlock()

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
	if src.URL == "" || !src.Enabled {
		return src, false, errSubscriptionSkipped
	}
	stored, err := svc.storeFetch(sourceID, fetchSubscriptionSource(src, locale.LoadSettings(dataDir.Bin())), dataDir, "")
	if err != nil {
		return src, false, err
	}
	return stored.src, stored.nodesChanged, nil
}

// machineSubscriptionsRefresh — итог обхода подписок одного файла состояния
// (SPEC 164 §4.2): сколько источников сменили состав узлов, какие упали.
type machineSubscriptionsRefresh struct {
	// Changed — ID подписок, у которых изменился состав nodes[].
	Changed []string
	// Failed — ошибки фетча по ID (nodes[] у них не тронуты, SPEC 113-A).
	Failed map[string]string
	// FirstFailure — среди Failed есть подписка, чья прошлая загрузка удалась.
	FirstFailure bool
	// Titles — подписи изменившихся подписок для журнала (profile-title или
	// имя, иначе хвост URL).
	Titles []string
}

// refreshStaleSubscriptionsAt — обход подписок ОДНОГО файла состояния
// (SPEC 164): enabled + URL + устаревшие по effectiveReload (все — при
// force). Используется только обходом машин: локальный путь остаётся
// per-source с retry-таймерами (runScheduledRefresh) и здесь не трогается.
//
// Качается по снимку, ответы заносятся одним заходом state.Update.
//
// «Изменился состав» считается по сериализации nodes[] до и после merge: провал
// меняет только updateStatus, а деплоить по нему нечего.
func (svc *ConfigService) refreshStaleSubscriptionsAt(statePath string,
	settings locale.Settings, force bool, now time.Time) (machineSubscriptionsRefresh, error) {
	out := machineSubscriptionsRefresh{Failed: map[string]string{}}
	s, err := state.Load(statePath)
	if err != nil {
		return out, fmt.Errorf("load state: %w", err)
	}
	fetched := map[string]*subscriptionFetch{}
	for i := range s.Sources {
		src := &s.Sources[i]
		if src.Kind != state.SourceKindSubscription || !src.Enabled || src.URL == "" {
			continue
		}
		if !force && !sourceIsStale(src, settings, now) {
			continue
		}
		fetched[src.ID] = fetchSubscriptionSource(src, settings)
	}
	if len(fetched) == 0 {
		return out, nil
	}
	err = state.Update(statePath, func(cur *state.State) error {
		applied := applySubscriptionFetches(cur, fetched, func(src *state.Source, changed bool) {
			switch {
			case subscriptionFetchFailed(src):
				out.Failed[src.ID] = src.UpdateStatus.LastErrorMsg
				out.FirstFailure = out.FirstFailure || src.UpdateStatus.ErrorCount <= 1
			case changed:
				out.Changed = append(out.Changed, src.ID)
				out.Titles = append(out.Titles, subscriptionTitle(src))
			}
		})
		if len(applied) == 0 {
			return state.ErrUnchanged
		}
		return nil
	})
	return out, err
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

// subscriptionNodesDigest — отпечаток узлов всех подписок состояния.
func subscriptionNodesDigest(s *state.State) string {
	h := sha256.New()
	for i := range s.Sources {
		if s.Sources[i].Kind == state.SourceKindSubscription {
			_, _ = fmt.Fprintf(h, "%s=%s\n", s.Sources[i].ID, nodesDigest(s.Sources[i].Nodes))
		}
	}
	return hex.EncodeToString(h.Sum(nil))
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
