// File build_report_feed.go — перевод итогов конвейера в записи отчёта
// сборки (SPEC 115 §2).
//
// Живёт в `core`, а не в `core/build` или `core/config`, потому что сшивает
// оба: санитайзер отдаёт свои потери типом core/build, отчёт живёт в
// core/config, и зависимость между ними намеренно односторонняя (core/build
// про core/config не знает). Общий потребитель у них ровно один — этот пакет,
// и он же единственный, кого зовут и боевая сборка (rebuild.go), и сборка в
// памяти на вкладке «Итог».
//
// Одна функция на всех: разъехавшись, боевой отчёт и отчёт «Итога» дали бы
// пользователю два разных ответа про одну конфигурацию — тот самый класс
// расхождения превью и боевой сборки, который у проекта уже был.
package core

import (
	"errors"
	"strconv"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111). Тексты
// отчёта видит пользователь, и зашитый русский показывался поверх английского
// интерфейса (обкатка заход 3).
const (
	// reportNeverFetchedText — подписку ещё ни разу не обновляли.
	reportNeverFetchedText = "subscription has never been updated — no nodes yet; press Update"
	// reportReasonNotStoredText — провал был, но текст ошибки не сохранился.
	reportReasonNotStoredText = "reason was not stored"
	// reportFetchFailedText — что сломалось на последнем обновлении.
	reportFetchFailedText = "last update failed: %s"
	// reportBuiltFromNodesAtText — чем собран конфиг, раз свежих узлов нет.
	reportBuiltFromNodesAtText = "; config built from nodes fetched at %s"
)

// StartBuildReportFromNodes открывает попытку отчёта и кладёт в неё всё, что
// известно до сборки: итог эмиссии узлов и деградации последнего обновления
// подписок (из состояния: тел сборка не читает). machineID — чья сборка, ""
// — этого компьютера.
//
// Пустой итог тоже пишется: чистая сборка обязана снять прежние ⚠.
func StartBuildReportFromNodes(machineID string, res *config.OutboundGenerationResult, sources []state.Source) config.BuildGeneration {
	gen := config.StartBuildReportFor(machineID)
	FeedBuildReportFromParser(gen, res)
	FeedBuildReportFromFetchStatus(gen, sources)
	return gen
}

// BuildConfigReported — сборка конфига из входов с записью её потерь в попытку
// gen. Один вход у сборки этого компьютера, вкладки Final и конфига машины.
// Конфиг не собрался — в отчёт здесь не пишется ничего.
func BuildConfigReported(gen config.BuildGeneration, in build.Inputs) (build.Result, error) {
	res, err := build.Build(in)
	if err != nil {
		return build.Result{}, err
	}
	FeedBuildReportFromBuild(gen, res)
	return res, nil
}

// FeedBuildReportFromParser кладёт в отчёт всё, что знает ПАРСЕРНАЯ стадия:
// исключённые источники, несобравшиеся цепочки, деградацию naive.
//
// Зовётся сразу после генерации узлов, до последнего рубежа: причины парсера
// ближе к корню, и попасть в отчёт они должны первыми.
// gen — номер СВОЕЙ попытки (из config.StartBuildReport). Чужая, обогнанная
// попытка не вправе дописывать в текущий отчёт: её причины относятся к другой
// конфигурации.
func FeedBuildReportFromParser(gen config.BuildGeneration, res *config.OutboundGenerationResult) {
	if res == nil {
		return
	}
	// Исключения источников идут прежним фасадом: он и переписывает записи
	// своего вида, и чистая сборка обязана снять пометки предыдущей.
	config.SetExcludedSources(gen, res.ExcludedSources)
	config.AddDroppedNodes(gen, res.DroppedNodes)

	entries := make([]config.BuildReportEntry, 0,
		len(res.BrokenChains)+len(res.ParseFailedSources)+1)

	// SPEC 115: источник, не давший ни одного узла. До этого вида записи такой
	// источник сообщал о себе одним WARN в логе («source returned zero nodes
	// (counted as failed)»), а в UI — ничем: строка Sources показывала галку и
	// прежний счётчик узлов. Ровно тот же парадокс, что был у исключённых
	// источников, только причина другая — чинить надо саму подписку.
	//
	// Субъект — подпись источника, как у source_excluded: список отчёта читают
	// по левому краю, и там должно стоять имя того, что сломалось.
	for _, s := range res.ParseFailedSources {
		entries = append(entries, config.BuildReportEntry{
			Kind:        config.BuildReportSourceParseFailed,
			Subject:     s.SourceLabel,
			SourceID:    s.SourceID,
			SourceLabel: s.SourceLabel,
			Reason:      s.Reason,
		})
	}

	// Цепочка, не ставшая узлом (SPEC 110): причина уже сформулирована
	// chain_nodes.go, здесь она только меняет адресата — из лога в отчёт.
	for _, c := range res.BrokenChains {
		entries = append(entries, config.BuildReportEntry{
			Kind:    config.BuildReportChainFailed,
			Subject: c.Name,
			Reason:  c.Reason,
			Code:    c.Code,
			Params:  c.Params,
		})
	}

	// SPEC 118 W4: деградации ЭМИССИИ из материализованных nodes[]
	// (нерезолвнутая позиция цепочки, выпавший член Auto, снятое умолчание,
	// столкновение тегов в гарде). Раньше их место занимали причины разбора;
	// разбор теперь живёт только в fetch, а сборка отчитывается за то, что
	// не смогла собрать из уже принятого.
	//
	// SPEC 116 W12 (фикс 3): у записи есть АДРЕСАТ. Раньше субъектом стояла
	// строка "emission", и пользователь, прочитав «узел X исключён», шёл
	// искать глазами, у какого из сорока источников этот узел живёт — притом
	// что в момент рождения предупреждения источник был известен точно.
	// Теперь ULID едет в SourceID, и строка Sources встаёт с ⚠ у виновника —
	// ровно как у деградаций подписки (fetch_degraded).
	leftOut := map[*config.GroupLeftOut]bool{}
	for _, w := range res.EmissionWarnings {
		if w.LeftOut != nil {
			// Одна строка на группу, а не на сервер.
			if !leftOut[w.LeftOut] {
				leftOut[w.LeftOut] = true
				entries = append(entries, w.LeftOut.ReportEntry())
			}
			continue
		}
		subject := strings.TrimSpace(w.SourceLabel)
		if subject == "" {
			subject = strings.TrimSpace(w.DirectionTag)
		}
		entries = append(entries, config.BuildReportEntry{
			Kind:        config.BuildReportEmitDegraded,
			Subject:     subject,
			SourceID:    w.SourceID,
			SourceLabel: w.SourceLabel,
			Reason:      w.Text,
			Code:        w.Code,
			Params:      w.Params,
		})
	}

	// Узлы, которые ядру не по силам: сняты, конфиг собран. Молчание тут
	// читалось бы как баг парсера — «узлы были, узлов нет».
	for _, skip := range res.CoreSkips {
		if skip.Tag != "" {
			entries = append(entries, config.BuildReportEntry{
				Kind:        config.BuildReportEmitDegraded,
				Subject:     skip.SourceLabel,
				SourceID:    skip.SourceID,
				SourceLabel: skip.SourceLabel,
				Reason:      skip.Reason,
				Code:        skip.Code,
				Params:      skip.Params(),
			})
			continue
		}
		entries = append(entries, config.BuildReportEntry{
			Kind:      config.BuildReportCoreUnsupported,
			Subject:   skip.Scheme,
			Reason:    skip.Reason,
			NodeCount: skip.Nodes,
			Code:      skip.Code,
		})
	}

	config.AddBuildReportEntries(gen, entries)
}

// FeedBuildReportFromFetchStatus кладёт в отчёт деградации ПОСЛЕДНЕГО
// ОБНОВЛЕНИЯ подписок, прочитанные ИЗ СОСТОЯНИЯ (SPEC 118 W4, Т3/Р8).
//
// # Почему из состояния, а не из разбора
//
// В модели v7 тело подписки разбирается один раз — при fetch, — и его
// per-record деградации (битая запись, потерянный член группы, обрезка
// капом, недостоверный ответ) персистятся в `update_status.warnings`.
// Сборка тел не читает вовсе, поэтому заново узнать эти причины ей неоткуда:
// единственный честный источник — состояние.
//
// Это и закрывает риск Р8 (двухфазность отчёта «Итога»): строки появляются
// сразу после fetch, а не после следующей пересборки, потому что читатель
// синхронно смотрит в state, а не ждёт своей стадии конвейера.
//
// Подписка, ни разу не сфетченная (nodes[] пуст, успехов не было), — тоже
// строка отчёта, а не отказ сборки (SPEC Т3).
func FeedBuildReportFromFetchStatus(gen config.BuildGeneration, sources []state.Source) {
	var entries []config.BuildReportEntry
	for i := range sources {
		src := &sources[i]
		if src.Kind != state.SourceKindSubscription || !src.Enabled {
			continue
		}
		label := src.DisplayName()
		st := src.UpdateStatus

		// «Никогда не фетчилось» — предупреждение, не отказ: конфиг идёт из
		// того, что есть у остальных источников.
		if len(src.Nodes) == 0 && (st == nil || st.LastSuccessAt == "") {
			entries = append(entries, config.BuildReportEntry{
				Kind:        config.BuildReportFetchDegraded,
				Subject:     label,
				SourceID:    src.ID,
				SourceLabel: label,
				Reason:      locale.T(reportNeverFetchedText),
			})
			continue
		}
		if st == nil {
			continue
		}

		// Последнее обновление ПРОВАЛИЛОСЬ, а узлы в конфиг всё-таки едут —
		// от прошлого успеха. Молчать тут нельзя: пользователь видит полный
		// список узлов и считает подписку свежей, хотя провайдер мог давно
		// сменить или отозвать половину. Отказом это не является — сборка
		// честно идёт из последнего известного успеха, поэтому вид записи
		// тот же fetch_degraded, что у остальных деградаций обновления.
		if st.LastStatus == subUpdateStatusErr {
			entries = append(entries, config.BuildReportEntry{
				Kind:        config.BuildReportFetchDegraded,
				Subject:     label,
				SourceID:    src.ID,
				SourceLabel: label,
				Reason:      lastFetchFailedReason(st),
				NodeCount:   len(src.Nodes),
			})
		}

		for _, w := range st.Warnings {
			reason := w.Message
			if reason == "" {
				reason = w.Kind
			}
			subject := label
			if w.Tag != "" {
				// Адресация (folderId, tag): субъект — конкретный узел, а
				// пометка строки Sources остаётся за SourceID.
				subject = label + " → " + w.Tag
			}
			entries = append(entries, config.BuildReportEntry{
				Kind:        config.BuildReportFetchDegraded,
				Subject:     subject,
				SourceID:    src.ID,
				SourceLabel: label,
				Reason:      reason,
				NodeCount:   w.Count,
				Code:        w.Code,
				Params:      w.Params,
			})
		}
	}
	if len(entries) == 0 {
		return
	}
	config.AddBuildReportEntries(gen, entries)
}

// subUpdateStatusErr — значение SubUpdateStatus.LastStatus для провала.
const subUpdateStatusErr = "err"

// lastFetchFailedReason — формулировка провалившегося обновления: что
// сломалось и ЧЕМ при этом собран конфиг.
//
// Дата последнего успеха — половина смысла записи: «обновление провалилось»
// без неё читается как «узлов нет», а узлы есть, просто старые. Когда успеха
// не было вовсе, вторая половина опускается — врать про несуществующую дату
// хуже, чем не сказать.
func lastFetchFailedReason(st *state.SubUpdateStatus) string {
	msg := subscription.FetchReasonText(st.LastErrorMsg, st.URLAtFetch)
	if msg == "" {
		msg = locale.T(reportReasonNotStoredText)
	}
	reason := locale.Tf(reportFetchFailedText, msg)
	if at := strings.TrimSpace(st.LastSuccessAt); at != "" {
		reason += locale.Tf(reportBuiltFromNodesAtText, at)
	}
	return reason
}

// feedParserDiagnosticsOnFailure открывает попытку и кладёт в неё причины
// разбора, когда сборка ПРОВАЛИЛАСЬ.
//
// Обычный путь отчёта проходит через успешную сборку, и до SPEC 115 это
// казалось достаточным: нет конфига — не о чем и отчитываться. На деле
// наоборот. Когда единственный источник отвечает отказом («подписка
// неактивна»), узлов не набирается ни одного, генератор возвращает ошибку —
// и раньше вместе с ней на пол летели уже собранные причины. Пользователь
// видел в списке источник без единой пометки: Preview причину показывал, а
// строку красит отчёт, до которого управление не доходило.
//
// Отдельная функция, а не голая пара вызовов на каждой развилке: выходов из
// сборки много, и забыть один из них — значит вернуть ровно тот же немой
// источник.
func feedParserDiagnosticsOnFailure(res *config.OutboundGenerationResult) {
	if res == nil {
		return
	}
	FeedBuildReportFromParser(config.StartBuildReport(), res)
}

// FeedBuildReportFromBuild кладёт в отчёт всё, что знает о потерях сама
// сборка (build.Result). Новый вид потери добавляется здесь.
func FeedBuildReportFromBuild(gen config.BuildGeneration, res build.Result) {
	FeedBuildReportFromSanitizer(gen, res.ExcludedSources)
	config.AddDroppedNodes(gen, res.DroppedNodes)
	FeedBuildReportFromDetourStripped(gen, res.DetourStripped)
	FeedBuildReportFromGraphWarnings(gen, res.GraphWarnings)
	for _, g := range res.LeftOut {
		config.AddBuildReportEntries(gen, []config.BuildReportEntry{g.ReportEntry()})
	}
	FeedBuildReportFromRouteLosses(gen, res)
	FeedBuildReportFromTemplate(gen, res.TemplateWarnings)
}

// FeedBuildReportFromSanitizer кладёт в отчёт потери ПОСЛЕДНЕГО РУБЕЖА:
// узлы, выброшенные граф-санитайзером за кольцо через detour, — одна запись
// nodes_dropped на источник («Источник X: снято N узлов»), по ней
// раскрашивается строка Sources.
func FeedBuildReportFromSanitizer(gen config.BuildGeneration, list []build.SourceExclusion) {
	if len(list) == 0 {
		return
	}
	entries := make([]config.BuildReportEntry, 0, len(list)*2)
	for _, e := range list {
		debuglog.WarnLog("build report: source %q had %d node(s) removed: %s",
			e.SourceLabel, e.DroppedNodes, e.Reason)
		entries = append(entries, config.BuildReportEntry{
			Kind:        config.BuildReportNodesDropped,
			Subject:     e.SourceLabel,
			SourceID:    e.SourceID,
			SourceLabel: e.SourceLabel,
			Reason:      e.Reason,
			NodeCount:   e.DroppedNodes,
		})
	}
	config.AddBuildReportEntries(gen, entries)
}

// FeedBuildReportFromDetourStripped кладёт в отчёт узлы, у которых последний
// рубеж снял detour на недоступную цель (контракт 1.1.171): одна запись
// emit_degraded с кодом detour_unavailable на пару источник × цель — та же
// форма, что у записи резолва NodeLink, поэтому строка Sources встаёт с ⚠ у
// источника одинаково, где бы хоп ни сняли. Текст UI берёт из реестра по
// коду; Reason — запасная строка.
func FeedBuildReportFromDetourStripped(gen config.BuildGeneration, list []build.DetourStripped) {
	if len(list) == 0 {
		return
	}
	entries := make([]config.BuildReportEntry, 0, len(list))
	for _, e := range list {
		tags := strings.Join(e.Nodes, ", ")
		if len(e.Nodes) > 5 {
			tags = strings.Join(e.Nodes[:5], ", ") + ", …"
		}
		debuglog.WarnLog("build report: source %q: detour target %q unavailable, hop removed from %d node(s): %s",
			e.SourceLabel, e.Target, len(e.Nodes), tags)
		entries = append(entries, config.BuildReportEntry{
			Kind:        config.BuildReportEmitDegraded,
			Subject:     e.SourceLabel,
			SourceID:    e.SourceID,
			SourceLabel: e.SourceLabel,
			Reason:      locale.Tf("%d node(s) now connect directly: detour target %q is unavailable", len(e.Nodes), e.Target) + " (" + tags + ")",
			Code:        "detour_unavailable",
			Params: map[string]string{
				"target": e.Target,
				"count":  strconv.Itoa(len(e.Nodes)),
				"tags":   tags,
			},
		})
	}
	config.AddBuildReportEntries(gen, entries)
}

// FeedBuildReportFromGraphWarnings кладёт в отчёт записи последнего рубежа с
// кодом реестра (правило 7 граф-санитайзера, SPEC 189): одна запись
// emit_degraded на запись, адресат — источник элемента. Текст UI берёт из
// реестра по коду; Reason — запасная строка.
func FeedBuildReportFromGraphWarnings(gen config.BuildGeneration, list []build.GraphWarning) {
	if len(list) == 0 {
		return
	}
	entries := make([]config.BuildReportEntry, 0, len(list))
	for _, w := range list {
		debuglog.WarnLog("build report: %s: %s (%s)", w.Subject, w.Code, w.Reason)
		subject := w.SourceLabel
		if subject == "" {
			subject = w.Subject
		}
		entries = append(entries, config.BuildReportEntry{
			Kind:        config.BuildReportEmitDegraded,
			Subject:     subject,
			SourceID:    w.SourceID,
			SourceLabel: w.SourceLabel,
			Reason:      w.Reason,
			Code:        w.Code,
			Params:      w.Params,
		})
	}
	config.AddBuildReportEntries(gen, entries)
}

// FeedBuildReportFromTemplate кладёт в отчёт предупреждения подстановки
// шаблона (SPEC 143, Т18): одна запись на предупреждение.
//
// Субъект — имя переменной (template_var_undeclared, template_int_*),
// директивы (template_unknown_directive) или владельца выпавшего фрагмента
// (template_fragment_dropped): по нему пользователь находит, что
// чинить в настройках или в шаблоне. Текст — из реестра по коду на языке UI,
// поэтому Code и Params уходят как есть, а Reason — сам код: запасная строка
// на случай, когда реестр не прочитался.
func FeedBuildReportFromTemplate(gen config.BuildGeneration, warnings []template.TemplateWarning) {
	if len(warnings) == 0 {
		return
	}
	entries := make([]config.BuildReportEntry, 0, len(warnings))
	for _, w := range warnings {
		subject := w.Params["name"]
		if subject == "" {
			subject = w.Params["key"]
		}
		if subject == "" {
			// template_fragment_dropped: пресет или шаблонный DNS-сервер,
			// чей фрагмент выпал.
			subject = w.Params["owner"]
		}
		debuglog.WarnLog("build report: template %s %v", w.Code, w.Params)
		entries = append(entries, config.BuildReportEntry{
			Kind:    config.BuildReportTemplateDegraded,
			Subject: subject,
			Reason:  w.Code,
			Code:    w.Code,
			Params:  w.Params,
		})
	}
	config.AddBuildReportEntries(gen, entries)
}

// feedBuildReportFromFailure кладёт в отчёт, почему попытка не дала config.json:
// любая ошибка после её начала. Готовым отчёт не становится — это признак
// состоявшейся сборки (FinishBuildReport). Отменённый запуск причиной не считается.
func feedBuildReportFromFailure(gen config.BuildGeneration, err error) {
	if err == nil || errors.Is(err, errStartCancelled) {
		return
	}
	var rejected *ConfigRejectedError
	if errors.As(err, &rejected) {
		err = rejected.Err
	}
	config.AddBuildReportEntries(gen, []config.BuildReportEntry{{
		Kind:   config.BuildReportFailed,
		Reason: locale.Tf("The new config was not applied: %v", UserError(err)),
	}})
}

// FeedBuildReportFromRouteLosses кладёт в отчёт ссылки маршрута и DNS на тег,
// которого нет в собранном конфиге (SPEC 204; как в L×Box, задача 784):
//
//   - снятое правило — запись с кодом `rule_target_missing` {rule, target}
//     (контракт 1.1.194), текст UI из реестра по коду;
//   - route.final, переведённый на замену, — строка с причиной:
//     тега нет, Направление выключено, литерал цели правила, узел подписки;
//   - DNS-сервер, выпавший из-за detour, — строка как в L×Box.
//
// Источника у записей нет (правило и DNS-сервер — не узлы источника), Subject
// пуст: строка причины уже называет и правило, и цель.
func FeedBuildReportFromRouteLosses(gen config.BuildGeneration, res build.Result) {
	var entries []config.BuildReportEntry
	for _, d := range res.RuleTargetsMissing {
		debuglog.WarnLog("build report: rule %q dropped: target %q does not exist (rule_target_missing)", d.Rule, d.Target)
		entries = append(entries, config.BuildReportEntry{
			Kind:   config.BuildReportEmitDegraded,
			Reason: locale.Tf("Rule \"%s\" was left out: its target \"%s\" does not exist.", d.Rule, d.Target),
			Code:   "rule_target_missing",
			Params: map[string]string{"rule": d.Rule, "target": d.Target},
		})
	}
	if l := res.RouteFinalLost; l != nil {
		reason := locale.Tf("Default route \"%s\" does not exist — traffic goes to %s.", l.Final, l.Fallback)
		switch l.Reason {
		case build.RouteFinalSwitchedOff:
			reason = locale.Tf("Default route \"%s\" is switched off — traffic goes to %s.", l.Final, l.Fallback)
		case build.RouteFinalBlocks:
			reason = locale.Tf("Default route \"%s\" is a rule action, not an outbound — traffic is blocked via %s.", l.Final, l.Fallback)
		case build.RouteFinalDirect:
			reason = locale.Tf("Default route \"%s\" is a short name, not an outbound — traffic goes directly via %s.", l.Final, l.Fallback)
		case build.RouteFinalNotOutbound:
			reason = locale.Tf("Default route \"%s\" is not an outbound the core accepts as default — traffic goes to %s.", l.Final, l.Fallback)
		case build.RouteFinalNotRoot:
			reason = locale.Tf("Default route \"%s\" is a subscription node or two of your servers — traffic goes to %s.", l.Final, l.Fallback)
		}
		debuglog.WarnLog("build report: route.final %q %s, switched to %s", l.Final, l.Reason, l.Fallback)
		entries = append(entries, config.BuildReportEntry{
			Kind:   config.BuildReportEmitDegraded,
			Reason: reason,
		})
	}
	for _, d := range res.DNSDetoursMissing {
		debuglog.WarnLog("build report: DNS server %q dropped: detour %q does not exist", d.Server, d.Detour)
		entries = append(entries, config.BuildReportEntry{
			Kind:   config.BuildReportEmitDegraded,
			Reason: locale.Tf("DNS server \"%s\" was left out: its detour \"%s\" does not exist.", d.Server, d.Detour),
		})
	}
	// DNS-правила под ядро 1.15: они работают по доменам (nodeflow.DNSRulesByDomains).
	for _, d := range res.DNSRuleChanges {
		reason := locale.Tf("DNS rule \"%s\": IP addresses do not suit DNS, the rule works by its domains.", d.Rule)
		switch d.What {
		case nodeflow.DNSRuleOnlyIP:
			reason = locale.Tf("DNS rule \"%s\" was left out: this list has only IP addresses; they do not suit DNS. Add it to the routing rules.", d.Rule)
		case nodeflow.DNSRuleUnknownSet:
			reason = locale.Tf("DNS rule \"%s\" was left out: could not check whether its list has domains.", d.Rule)
		case nodeflow.DNSRuleStrategyGone:
			reason = locale.Tf("DNS rule \"%s\": core 1.15 does not take strategy in a DNS rule, the general DNS setting is used.", d.Rule)
		}
		entries = append(entries, config.BuildReportEntry{Kind: config.BuildReportEmitDegraded, Reason: reason})
	}
	// SPEC 205: цель — узел подписки или сервер папки с тёзкой («узлы
	// подписки под запретом»): правило и сервер сняты из конфига.
	for _, d := range res.TargetsNotRoot {
		reason := locale.Tf("Rule \"%s\" was left out: its target \"%s\" is a subscription node or two of your servers.", d.Rule, d.Target)
		code, params := "rule_target_not_root", map[string]string{"rule": d.Rule, "target": d.Target}
		if d.DNS {
			// Свой код: заголовок rule_target_not_root называет правило
			// (контракт 1.1.200).
			reason = locale.Tf("DNS server \"%s\" was left out: its detour \"%s\" is a subscription node or two of your servers.", d.Rule, d.Target)
			code, params = "dns_detour_not_root", map[string]string{"server": d.Rule, "target": d.Target}
		}
		debuglog.WarnLog("build report: %q left out: target %q is a subscription node or an ambiguous folder node (%s)", d.Rule, d.Target, code)
		entries = append(entries, config.BuildReportEntry{
			Kind:   config.BuildReportEmitDegraded,
			Reason: reason,
			Code:   code,
			Params: params,
		})
	}
	config.AddBuildReportEntries(gen, entries)
}
