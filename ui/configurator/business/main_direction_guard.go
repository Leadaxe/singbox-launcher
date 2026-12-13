// Package business — главное Направление как цель detour (контракт 1.1.221,
// решение владельца 13.12.2026; у L×Box — задача «главное направление как
// detour»).
//
// Главное Направление — обязательное Направление шаблона (`required: true`,
// у лаунчера `proxy-out`): его нельзя удалить. Целью detour оно было и
// раньше — пикер предлагает любое включённое Направление. Новое здесь одно:
// сохранение detour, после которого КАЖДЫЙ сервер, отобранный фильтром
// главного Направления, ходил бы через него самого, отклоняется. Сборка
// вынула бы их всех из состава (кольцо detour→группа), и в Направлении
// остались бы одни заглушки: у `proxy-out` шаблона — `direct-out`, то есть
// весь трафик его правил ушёл бы напрямую, мимо VPN.
//
// Судит та же генерация состава, что у сборки (generatorParserConfig →
// config.GenerateOutboundsFromParserConfig), а не отдельная модель графа:
// отказ обязан совпадать с тем, что реально собралось бы.
package business

import (
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/locale"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// mainDirectionDetourRefusalText — текст отказа, дословно как у L×Box.
const mainDirectionDetourRefusalText = "This would leave %s without servers: every server in it would go through it. Keep at least one server in %s that does not use it as detour."

// MainDirectionTags — главные Направления модели: обязательные по шаблону и
// включённые.
func MainDirectionTags(model *wizardmodels.WizardModel) []string {
	if model == nil || model.TemplateData == nil {
		return nil
	}
	required := model.TemplateData.RequiredOutboundTags()
	var out []string
	for i := range model.GlobalOutbounds {
		d := &model.GlobalOutbounds[i]
		if !d.Disabled && required[d.Tag] {
			out = append(out, d.Tag)
		}
	}
	return out
}

// SourceLinksTo — ведёт ли запись (её detour, позиции цепочки, detour её
// узлов) на корневое имя tag.
func SourceLinksTo(s *corestate.Source, tag string) bool {
	if s == nil || tag == "" {
		return false
	}
	hit := func(l *corestate.NodeLink) bool {
		return l != nil && l.FolderID == "" && strings.TrimSpace(l.Tag) == tag
	}
	node := func(n *corestate.Node) bool {
		if hit(n.Detour) {
			return true
		}
		for i := range n.Hops {
			if hit(&n.Hops[i]) {
				return true
			}
		}
		return false
	}
	if hit(s.Detour) || node(&s.Node) {
		return true
	}
	for i := range s.Nodes {
		if node(&s.Nodes[i]) {
			return true
		}
	}
	return false
}

// MainDirectionDetourRefusal — текст отказа, если сохранение edited оставит
// главное Направление без серверов; пусто — сохранять можно.
//
// before — модель до сохранения, after — она же с применённой правкой;
// edited — сохраняемая запись (отказ рассматривается, только если она ведёт
// на главное Направление). Уже пустое до сохранения Направление отказа не
// даёт: хуже не становится.
func MainDirectionDetourRefusal(before, after *wizardmodels.WizardModel, edited *corestate.Source) string {
	for _, tag := range MainDirectionTags(after) {
		if !SourceLinksTo(edited, tag) {
			continue
		}
		if n, ok := mainDirectionServerCount(after, tag); !ok || n > 0 {
			continue
		}
		if n, ok := mainDirectionServerCount(before, tag); !ok || n == 0 {
			continue
		}
		return locale.Tf(mainDirectionDetourRefusalText, tag, tag)
	}
	return ""
}

// mainDirectionServerCount — сколько серверов собралось бы в Направлении
// tag: члены группы после финального рубежа сборки без опций Направления
// (addOutbounds), двойника `-auto` и служебных заглушек. ok=false — генерация не удалась,
// судить не по чему (отказ тогда не ставится: сохранение не блокируется
// чужой ошибкой).
func mainDirectionServerCount(model *wizardmodels.WizardModel, tag string) (int, bool) {
	if model == nil || model.TemplateData == nil || len(model.Sources) == 0 {
		return 0, false
	}
	pc, err := generatorParserConfig(model)
	if err != nil {
		return 0, false
	}
	td := model.TemplateData
	opts := config.DirectionBuildOptions{
		TwinOptions: td.DirectionTwinOptions(),
		BlockTag:    td.DirectionMagicTag("block", ""),
		DirectTag:   td.DirectionMagicTag("direct", ""),
		SystemTags:  td.SystemOutboundTags(),
		DryRun:      true,
	}
	res, err := config.GenerateOutboundsFromParserConfig(&pc, map[string]int{}, nil, opts)
	if err != nil || res == nil {
		return 0, false
	}
	var dir *config.Direction
	for i := range model.GlobalOutbounds {
		if model.GlobalOutbounds[i].Tag == tag {
			dir = &model.GlobalOutbounds[i]
			break
		}
	}
	if dir == nil {
		return 0, false
	}
	notServer := map[string]bool{dir.AutoTag(): true, opts.BlockTag: true, opts.DirectTag: true}
	for _, t := range dir.AddOutbounds {
		notServer[strings.TrimSpace(t)] = true
	}
	for _, t := range opts.SystemTags {
		notServer[t] = true
	}
	members, ok := build.GroupMembersAfterSanitize(res.OutboundsJSON, res.EndpointsJSON, opts.SystemTags, tag)
	if !ok {
		// Группы в итоге нет — в Направлении нет ничего.
		return 0, true
	}
	n := 0
	for _, m := range members {
		if m != "" && !notServer[m] {
			n++
		}
	}
	return n, true
}

// ModelWithSourceEdit — копия модели для проверки до сохранения: запись idx
// заменена на edited. Исходная модель не меняется (срез записей свой).
func ModelWithSourceEdit(m *wizardmodels.WizardModel, idx int, edited corestate.Source) *wizardmodels.WizardModel {
	if m == nil || idx < 0 || idx >= len(m.Sources) {
		return nil
	}
	after := *m
	after.Sources = append([]corestate.Source(nil), m.Sources...)
	after.Sources[idx] = edited
	return &after
}

// ModelWithNodeEdit — то же для узла по ссылке link (узел контейнера или
// верхний узел). nil — узла нет.
func ModelWithNodeEdit(m *wizardmodels.WizardModel, link corestate.NodeLink, node corestate.Node) *wizardmodels.WizardModel {
	if m == nil {
		return nil
	}
	after := *m
	after.Sources = append([]corestate.Source(nil), m.Sources...)
	for i := range after.Sources {
		s := &after.Sources[i]
		s.Nodes = append([]corestate.Node(nil), s.Nodes...)
	}
	live := NodeByLink(&after, link)
	if live == nil {
		return nil
	}
	*live = node
	return &after
}
