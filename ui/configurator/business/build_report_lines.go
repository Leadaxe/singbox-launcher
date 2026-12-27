// File build_report_lines.go — отчёт сборки строками для показа. Одни тексты у
// вкладки «Итог» и у окна после Save удалённой машины.
package business

import (
	"fmt"
	"sort"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/locale"
)

// BuildReportLine — одна строка отчёта: текст плюс источник, к которому она
// относится (пусто — переходить некуда).
//
// Entry — сама запись: по её коду реестра строится карточка «что / почему /
// что делать» (finalReportDetail вкладки «Итог»), текст строки для неё — не замена, а
// сводка.
type BuildReportLine struct {
	Text     string
	SourceID string
	Entry    config.BuildReportEntry
}

// BuildReportLines разворачивает отчёт в строки для показа.
//
// Порядок — по видам, от «источник потерян целиком» к «часть узлов снята»:
// сначала то, что стоило пользователю всего источника, потом частичные
// потери. Внутри вида сохраняется порядок записей (он детерминирован в
// сборке), поэтому список не прыгает между заходами на вкладку.
func BuildReportLines(entries []config.BuildReportEntry) []BuildReportLine {
	// Деградация шаблона идёт ПЕРВОЙ (SPEC 143): мусор в переменной или
	// директива новее приложения — причина в шаблоне или настройках, и она
	// объясняет всё, что ниже. Затем источник, не давший ни одного узла: он
	// объясняет остальные записи (у пропавшей подписки следом рвутся ссылки
	// на её узлы), и читать список сверху вниз надо начиная с корня.
	// Текст template_degraded — общий рендер «субъект: текст кода реестра».
	order := map[config.BuildReportKind]int{
		config.BuildReportFailed:            -1,
		config.BuildReportTemplateDegraded:  0,
		config.BuildReportSourceParseFailed: 1,
		config.BuildReportSourceExcluded:    2,
		config.BuildReportNodesDropped:      4,
		config.BuildReportChainFailed:       5,
		// Деградации обновления и эмиссии — частичные потери у источника,
		// который работает: после всего, что стоило источника целиком.
		config.BuildReportFetchDegraded:   6,
		config.BuildReportEmitDegraded:    7,
		config.BuildReportCoreUnsupported: 8,
	}
	idx := make([]int, len(entries))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		return order[entries[idx[a]].Kind] < order[entries[idx[b]].Kind]
	})

	out := make([]BuildReportLine, 0, len(entries))
	for _, i := range idx {
		e := entries[i]
		out = append(out, BuildReportLine{
			Text:     buildReportEntryText(e),
			SourceID: e.SourceID,
			Entry:    e,
		})
	}
	return out
}

// LeftOutRules — правила, снятые сборкой из-за цели: узел подписки или цель,
// которой нет.
func LeftOutRules(entries []config.BuildReportEntry) []services.LeftOutRule {
	var out []services.LeftOutRule
	for _, e := range entries {
		switch e.Code {
		case "rule_target_not_root", "rule_target_missing":
			out = append(out, services.LeftOutRule{Code: e.Code, Rule: e.Params["rule"], Target: e.Params["target"]})
		}
	}
	return out
}

// LeftOutRulesText — те же правила строками «Итога», по одной на строку.
func LeftOutRulesText(rules []services.LeftOutRule) string {
	entries := make([]config.BuildReportEntry, 0, len(rules))
	for _, r := range rules {
		entries = append(entries, config.BuildReportEntry{Kind: config.BuildReportEmitDegraded, Code: r.Code, Reason: r.Rule + " → " + r.Target,
			Params: map[string]string{"rule": r.Rule, "target": r.Target}})
	}
	var lines []string
	for _, l := range BuildReportLines(entries) {
		lines = append(lines, l.Text)
	}
	return strings.Join(lines, "\n")
}

// buildReportEntryText — человекочитаемая строка одной записи.
//
// Субъект впереди, причина после тире: список читают глазами по левому краю,
// и там должно стоять имя того, что сломалось, а не общая для десятка записей
// формулировка причины.
func buildReportEntryText(e config.BuildReportEntry) string {
	subject := strings.TrimSpace(e.Subject)
	if subject == "" {
		subject = strings.TrimSpace(e.SourceLabel)
	}
	// Запись с кодом реестра читается текстом кода на языке UI: причину
	// сборка знает кодом, а Reason — её запасная английская формулировка.
	// У core_unsupported код даёт заголовок (ниже), причину — Reason.
	if e.Kind != config.BuildReportCoreUnsupported {
		if text := registryCodeText(e.Code, e.Params); text != "" {
			e.Reason = text
		}
	}
	switch e.Kind {
	case config.BuildReportSourceParseFailed:
		return locale.Tf("Source %q produced no nodes: %s", subject, e.Reason)
	case config.BuildReportSourceExcluded:
		return locale.Tf("Source %q excluded from the config: %s", subject, e.Reason)
	case config.BuildReportNodesDropped:
		return locale.Tf("Source %q: %d node(s) dropped — %s", subject, e.NodeCount, e.Reason)
	case config.BuildReportChainFailed:
		return locale.Tf("Chain %q did not build: %s", subject, e.Reason)
	case config.BuildReportCoreUnsupported:
		// Заголовок — из реестра по коду, на языке UI: он называет, ЧТО
		// ядру не по силам (протокол или его расширение), а схема этого не
		// скажет (узел AmneziaWG 3.x — это wireguard).
		if title := coreUnsupportedTitle(e.Code); title != "" {
			subject = title
		}
		return locale.Tf("%s — %d node(s) skipped: %s", subject, e.NodeCount, e.Reason)
	case config.BuildReportTemplateDegraded:
		// Текст реестра у кодов template_* уже называет переменную или
		// директиву через {name}/{key}; субъект перед ним дал бы «tun_mtu:
		// переменная tun_mtu…» (SPEC 143 Т19).
		return e.Reason
	case config.BuildReportEmitDegraded, config.BuildReportFetchDegraded:
		// Причина уже сформулирована целиком (она называет и узел, и что с
		// ним) — субъект добавляется ТОЛЬКО как адрес, где чинить. Без
		// источника фраза остаётся сама собой, а не «: причина» без левого
		// края (SPEC 116 W12, фикс 3).
		if subject == "" {
			return e.Reason
		}
		// Склейка, а не фраза: обе половины уже переведены, переводить
		// пунктуацию между ними не за чем.
		return fmt.Sprintf("%s — %s", subject, e.Reason)
	}
	return fmt.Sprintf("%s: %s", subject, e.Reason)
}

// coreUnsupportedTitle — заголовок кода реестра на языке UI; "" — кода нет
// или реестр не прочитался (строка отчёта тогда держится на схеме).
func coreUnsupportedTitle(code string) string {
	if code == "" {
		return ""
	}
	reg, err := registry.Get()
	if err != nil {
		return ""
	}
	title, _, ok := reg.WarningText(code, locale.GetLang(), nil)
	if !ok {
		return ""
	}
	return title
}

// registryCodeText — текст кода реестра с подстановками на языке UI; "" —
// кода нет или реестр не прочитался (строка отчёта держится на Reason).
func registryCodeText(code string, params map[string]string) string {
	if code == "" {
		return ""
	}
	reg, err := registry.Get()
	if err != nil {
		return ""
	}
	_, text, ok := reg.WarningText(code, locale.GetLang(), config.LocalReason(params))
	if !ok {
		return ""
	}
	return strings.TrimSpace(text)
}
