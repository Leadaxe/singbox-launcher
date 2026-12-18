package backup

// Писатель формата 1.0 (SPEC 127 §6.1 W2.1) — единственный писатель лаунчера
// с v1.6.0 (D-110).
//
// Export10 — ЧИСТАЯ ФУНКЦИЯ СОСТОЯНИЯ (П1): всё, что попадает в файл,
// прочитано из полей state, и ничего кроме. Два неотличимых состояния дают
// байт-идентичные файлы; состояние, приехавшее импортом, даёт тот же файл,
// что настроенное руками.
//
// Оговорка одна — тело ссылочного Направления. Состояние хранит от такой
// записи tag+ref+updates, а тело живёт в шаблоне или пресете; писатель берёт
// его из слитого вида, который считает вызывающий (ExportOptions.Directions).
// Свойство выше от этого не ломается: импорт привозит Направление прямой
// записью с тем же телом, и её экспорт даёт ту же запись файла.
//
// Раскладывать записи по чужой форме не нужно — записи состояния
// сериализуются своими типами, поэтому rules[] и dns — срезы состояния как
// есть. Остаётся ровно две обязанности: снять то, что в файл не едет (кэш
// подписки, рантайм), и перевести два поля в форму контракта (disabled,
// directions).
//
// Предупреждений два. backup_source_kind_unsupported — на корневую
// провайдерскую группу. backup_local_only_dropped — на опции Направления,
// которые не теги Направлений: `include` несёт только их (NODE_LINK.md §8).
// Имя группы свёртки едет явно (`replace.tag`), и потери имени у 1.0 нет.

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"singbox-launcher/core/state"
)

// Export10 переносит состояние v8 в файл контракта 1.0.
//
// Второй возврат — предупреждения экспорта: то, что состояние несёт, а файл
// выражает иначе. Молчаливое выпадение запрещено (П6).
func Export10(s *state.State, opts ExportOptions) (*Backup10, []Warning, error) {
	if s == nil {
		return nil, nil, fmt.Errorf("nil state")
	}
	s = stateWithRecordVars10(s, opts.RecordVars)
	var warnings []Warning
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}

	b := &Backup10{
		LxBackup: FormatVersion12,
		ExportedBy: ExportedBy{
			App:      AppLauncher,
			Version:  opts.AppVersion,
			Platform: opts.Platform,
		},
		ExportedAt: now.UTC().Format(time.RFC3339),
	}

	// Направления едут вместе с правилами (SPEC 104): правило, сославшееся на
	// `vpn-3`, без них приезжало бы в никуда.
	//
	// Состав и порядок — из состояния, тело — из слитого вида (opts): у
	// ссылочной записи отбор узлов, включения и двойник живут в шаблоне или
	// пресете, а в состоянии от неё остаются tag+ref+updates. Возьми тело из
	// состояния — и на другой машине proxy-out приехал бы без фильтра, собрав
	// в себя узлы, которые здесь отсечены.
	resolved := resolvedDirectionsByTag(opts.Directions)
	blockTag := opts.BlockTag
	if blockTag == "" {
		blockTag = defaultBlockTag
	}
	directionTags := make(map[string]bool, len(s.Directions))
	for _, d := range s.Directions {
		if tag := strings.TrimSpace(d.Tag); tag != "" {
			directionTags[tag] = true
		}
	}
	for _, d := range s.Directions {
		if d.Tag == "" {
			continue
		}
		body := d
		if r, ok := resolved[d.Tag]; ok {
			body = r
		}
		dir, localOnly := exportDirection(body, blockTag, directionTags)
		b.Directions = append(b.Directions, dir)
		if len(localOnly) > 0 {
			// Опции, которые не теги Направлений, в `include` не едут
			// (NODE_LINK.md §8): молча выронить их нельзя (П6).
			warnings = append(warnings, Warning{
				Code:   WarnBackupLocalOnlyDropped,
				Detail: d.Tag + ": " + strings.Join(localOnly, ", "),
			})
		}
	}

	// Тег свёртки формат 1.0 везёт ЯВНО (`replace.tag`, см. Source10): потери
	// имени группы, о которой говорил выведенный код формата 0.12, здесь нет.
	for _, src := range s.Sources {
		out, ok := export10Source(src)
		if !ok {
			// Вид, которого union `sources[]` не выражает. Молча выронить
			// запись нельзя (П6): корневая провайдерская группа — законная
			// форма состояния (state.NewAutoSource, normalizeSourceShape
			// принимает её наравне с server/chain), и пользователь обязан
			// узнать, что она в файл не поехала. Вид и объём идут отдельными
			// полями, потому что группа уезжает НЕ ОДНА, а со своим составом.
			warnings = append(warnings, Warning{
				Code:   WarnBackupSourceKindUnsupported,
				Detail: sourceExportName(src),
				Kind:   string(src.Kind),
				Nodes:  len(src.Nodes),
			})
			continue
		}
		b.Sources = append(b.Sources, out)
	}

	// Правила и DNS — срезы состояния; маппера нет, только копии (чтобы
	// правка состояния после экспорта не меняла уже собранный файл).
	b.Rules = export10Rules(s.Rules)
	b.DNS = export10DNS(s)

	if vars := exportVars(s.Vars); len(vars) > 0 {
		b.Vars = vars
	}
	if final := routeFinal(s); final != "" {
		b.Route = &Route{Final: final}
	}
	b.Warp = exportWarp(s)

	return b, warnings, nil
}

// stateWithRecordVars10 — копия состояния, приведённая к нормам значений
// переменных записи (SPEC 129): писатель — тоже писатель (Н4 п. 1), и в файл
// едут записи без умолчаний, без необъявленных имён и без корневых
// `dns_<tag>_<var>`. Копируются только срезы, которые нормализация меняет;
// само состояние экспорт не трогает (П1: экспорт — снимок, а не правка).
func stateWithRecordVars10(s *state.State, decls *state.RecordVarDecls) *state.State {
	if decls == nil {
		return s
	}
	cp := *s
	cp.Vars = append([]state.SettingVar(nil), s.Vars...)
	cp.DNS.Servers = nil
	for _, srv := range s.DNS.Servers {
		cp.DNS.Servers = append(cp.DNS.Servers, state.CloneDNSServer(srv))
	}
	cp.Rules = nil
	for _, r := range s.Rules {
		cp.Rules = append(cp.Rules, state.CloneRule(r))
	}
	state.ApplyRecordVars(&cp, decls)
	return &cp
}

// export10Source — запись sources[] из источника состояния.
//
// Второй возврат — едет ли запись вообще. Корневая провайдерская группа
// (kind=auto) в состоянии законна, но union `sources[]` её не выражает и
// слияние применить не умеет, поэтому она не едет — и вызывающий обязан
// сказать об этом предупреждением, а не промолчать (П6).
func export10Source(src state.Source) (Source10, bool) {
	switch src.Kind {
	case state.SourceKindServer, state.SourceKindChain,
		state.SourceKindFolder, state.SourceKindSubscription:
	case state.SourceKindAuto:
		// Корневая группа (SPEC 201, контракт 1.1.191) едет наравне с
		// цепочкой: состав — ссылки с видом, тела нет.
		if src.Group == nil {
			return Source10{}, false
		}
	default:
		return Source10{}, false
	}

	node := cloneNode(src.Node)
	out := Source10{
		Kind:    node.Kind,
		Tag:     node.Tag,
		Enabled: node.Enabled,
		Origin:  node.Origin,
		Body:    node.Body,
		Detour:  node.Detour,
		Hops:    node.Hops,
		Group:   node.Group,
		Service: node.Service,
		Reason:  node.Reason,

		NodeRecordFlags:    node.NodeRecordFlags,
		StateDirID:         node.StateDirID,
		TaildropDoubleCopy: node.TaildropDoubleCopy,
		Warnings:           node.Warnings,

		ID:        src.ID,
		Name:      src.Name,
		TagPolicy: cloneTagPolicy(src.TagPolicy),
		Nodes:     cloneNodes(src.Nodes),

		URL:                src.URL,
		Identity:           src.Identity.Clone(),
		RelaysInDirections: src.RelaysInDirections,
		Skip:               cloneSkip(src.Skip),
		MaxNodes:           src.MaxNodes,
		Update:             cloneUpdateSpec(src.Update),
		ImportRules:        src.ImportRules,
		ImportRulesEnabled: src.ImportRulesEnabled,

		// Свёртка — той же формой, что в состоянии (контракт 1.1.78);
		// прежние `fold` + `fold_tag` писатель не пишет.
		Replace: cloneFolderReplace(src.Replace),
	}

	if src.Kind != state.SourceKindSubscription {
		return out, true
	}

	// Подписка: кэш выдачи провайдера в файл не едет — он принадлежит машине
	// и наполнится первым же обновлением на приёмнике. Отметки выключенных
	// узлов, наоборот, едут: это решение пользователя, а не кэш.
	out.Nodes = nil
	out.Disabled = exportDisabledMap(src)
	return out, true
}

// export10Rules — копии записей правил.
//
// Копии, а не срез состояния: тело — json.RawMessage, и общий массив байт
// означал бы, что правка правила в UI после экспорта меняет уже собранный
// файл. Сама форма записи не трогается — это и есть смысл 1.0; копия лишь
// приводится к норме 1.1 (`refs` в теле, SPEC 188), если состояние пришло в
// память в обход загрузки.
func export10Rules(rules []state.Rule) []state.Rule {
	if len(rules) == 0 {
		return nil
	}
	out := make([]state.Rule, 0, len(rules))
	for _, r := range rules {
		c := state.CloneRule(r)
		state.NormalizeRuleRecord(&c)
		out = append(out, c)
	}
	return out
}

// export10DNS — секция dns состояния копией.
//
// Пустая секция в файл не пишется: значение по умолчанию, записанное явно, —
// шум, из-за которого «одно и то же состояние» перестаёт давать один файл.
//
// `template_catalog` (SPEC 173, контракт 1.1.135) — каталог шаблона на
// момент экспорта, в порядке шаблона: по нему приёмник отличит удалённый
// здесь сервер от сервера, о котором этот шаблон не знает. Это поле
// состояния как есть: stateWithRecordVars10 засевает копию каталогом
// шаблона (SeedDNSTemplateCatalog), и `servers` — полный список, у каждого
// сервера каталога, который есть в списке, есть запись.
func export10DNS(s *state.State) *state.DNSOptions {
	if s.DNS.IsEmpty() {
		return nil
	}
	out := &state.DNSOptions{
		Strategy:              s.DNS.Strategy,
		Final:                 s.DNS.Final,
		DefaultDomainResolver: s.DNS.DefaultDomainResolver,
	}
	if s.DNS.TemplateCatalog != nil {
		out.TemplateCatalog = append([]string{}, s.DNS.TemplateCatalog...)
	}
	for _, srv := range s.DNS.Servers {
		out.Servers = append(out.Servers, state.CloneDNSServer(srv))
	}
	for _, r := range s.DNS.Rules {
		out.Rules = append(out.Rules, state.CloneDNSRule(r))
	}
	return out
}

// ── копии полей источника ──────────────────────────────────────────
//
// Общих указателей у файла и у состояния быть не должно: экспорт — снимок
// момента, а не окно в живые данные. Каждая функция мелкая намеренно: список
// полей, требующих копии, читается глазами и не прячется внутри одной
// большой.

func cloneTagPolicy(in *state.TagPolicy) *state.TagPolicy {
	if in == nil {
		return nil
	}
	out := *in
	return &out
}

func cloneUpdateSpec(in *state.UpdateSpec) *state.UpdateSpec {
	if in == nil {
		return nil
	}
	out := *in
	if in.AutoRefresh != nil {
		v := *in.AutoRefresh
		out.AutoRefresh = &v
	}
	return &out
}

func cloneSkip(in []map[string]string) []map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make([]map[string]string, 0, len(in))
	for _, m := range in {
		c := make(map[string]string, len(m))
		for k, v := range m {
			c[k] = v
		}
		out = append(out, c)
	}
	return out
}

func cloneNodes(in []state.Node) []state.Node {
	if len(in) == 0 {
		return nil
	}
	out := make([]state.Node, 0, len(in))
	for _, n := range in {
		out = append(out, cloneNode(n))
	}
	return out
}

// cloneNode — копия узла вместе с телом, ссылками и секциями.
func cloneNode(n state.Node) state.Node {
	out := n
	if len(n.Body) > 0 {
		out.Body = append(json.RawMessage(nil), n.Body...)
	}
	if n.Origin != nil {
		o := *n.Origin
		out.Origin = &o
	}
	if n.Detour != nil {
		d := *n.Detour
		out.Detour = &d
	}
	if len(n.Hops) > 0 {
		out.Hops = append([]state.NodeLink(nil), n.Hops...)
	}
	// Записи деградаций копируются вместе с картой params: иначе клон делил
	// бы с оригиналом изменяемую карту.
	if len(n.Warnings) > 0 {
		out.Warnings = cloneNodeWarnings(n.Warnings)
	}
	if n.Group != nil {
		g := *n.Group
		g.Members = append([]state.NodeLink(nil), n.Group.Members...)
		if n.Group.Default != nil {
			d := *n.Group.Default
			g.Default = &d
		}
		out.Group = &g
	}
	return out
}

// cloneNodeWarnings — копия записей деградаций узла вместе с params.
func cloneNodeWarnings(in []state.NodeWarning) []state.NodeWarning {
	if len(in) == 0 {
		return nil
	}
	out := make([]state.NodeWarning, 0, len(in))
	for _, w := range in {
		c := w
		if len(w.Params) > 0 {
			c.Params = make(map[string]string, len(w.Params))
			for k, v := range w.Params {
				c.Params[k] = v
			}
		}
		out = append(out, c)
	}
	return out
}
