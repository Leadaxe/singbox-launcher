// File direction_delete.go — удаление Направления с одной целью замены
// (SPEC 203, как в L×Box).
//
// Тег удаляемого Направления (и его `-auto`) называют два рода ссылок:
//
//   - одиночные цели по имени — цели правил и outbound-переменные пресетов,
//     route.final, detour DNS-серверов и outbound-переменные шаблонных
//     DNS-серверов. Они разом переходят на одну цель, которую пользователь
//     выбрал в подтверждении (по умолчанию vpn-1): правило без цели молча
//     уехало бы на умолчание, а DNS-сервер — на маршрут, о котором его не
//     спрашивали;
//   - ссылки, у которых своей цели замены нет, — detour и позиции цепочек,
//     члены и default групп, опции других Направлений. Они снимаются, как
//     при удалении верхнего узла.
//
// Перечень задетого (DirectionDeleteImpactOf) считается БЕЗ правки модели —
// он нужен окну подтверждения до удаления.
package business

import (
	"strconv"
	"strings"

	"singbox-launcher/core/config/configtypes"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// DirectionDeleteImpact — что заденет удаление Направления.
type DirectionDeleteImpact struct {
	// Переходят на цель замены.
	Rules      []string // правила и пресеты
	RouteFinal bool
	DNS        []string // DNS-серверы
	// Теряют ссылку.
	Detours    []string // источники, чей detour или позиция цепочки смотрели на Направление
	Groups     []string // источники-группы, чей член или default смотрели на Направление
	Directions []string // Направления, у которых оно было опцией
}

// NeedsTarget — есть ли что переводить на цель замены.
func (i DirectionDeleteImpact) NeedsTarget() bool {
	return len(i.Rules) > 0 || i.RouteFinal || len(i.DNS) > 0
}

// Empty — на Направление ничего не ссылается.
func (i DirectionDeleteImpact) Empty() bool {
	return !i.NeedsTarget() && len(i.Detours) == 0 && len(i.Groups) == 0 && len(i.Directions) == 0
}

// directionNames — имена, которые уходят вместе с Направлением.
func directionNames(tag string) map[string]bool {
	return map[string]bool{tag: true, tag + "-auto": true}
}

// DirectionReplacementTargets — цели, на которые можно перевести ссылки
// удаляемого Направления: включённые Направления, кроме него самого и его
// `-auto`, и direct-out. Блокирующих целей (reject, drop, block-out) нет: на
// ту же цель уходят DNS-серверы, а DNS-сервер с блокировкой перестаёт
// резолвить. Список тот же, что в L×Box.
func DirectionReplacementTargets(model *wizardmodels.WizardModel, tag string) []string {
	return replacementTargets(model, directionNames(strings.TrimSpace(tag)))
}

// RootNodeReplacementTargets — то же для удаляемого верхнего узла (группы).
func RootNodeReplacementTargets(model *wizardmodels.WizardModel, tag string) []string {
	return replacementTargets(model, map[string]bool{strings.TrimSpace(tag): true})
}

func replacementTargets(model *wizardmodels.WizardModel, gone map[string]bool) []string {
	var out []string
	if model != nil {
		for i := range model.GlobalOutbounds {
			d := &model.GlobalOutbounds[i]
			if t := strings.TrimSpace(d.Tag); t != "" && !d.Disabled && !gone[t] {
				out = appendUnique(out, t)
			}
		}
	}
	if !gone[wizardmodels.DefaultOutboundTag] {
		out = appendUnique(out, wizardmodels.DefaultOutboundTag)
	}
	return out
}

// RootNodeSingleTargets — одиночные цели по имени tag верхнего узла
// (группы): правила и пресеты, route.final, DNS-серверы. Модель не меняется.
// Решение 02.12.2026: удаление группы, на которую они смотрят, переводит их на
// одну цель, как удаление Направления (SPEC 203).
func RootNodeSingleTargets(model *wizardmodels.WizardModel, tag string) (rules []string, final bool, dns []string) {
	tag = strings.TrimSpace(tag)
	if model == nil || tag == "" {
		return nil, false, nil
	}
	return editDirectionTargets(model, rootNameIs(tag, rootRefName))
}

// SwitchRootNodeSingleTargets переводит одиночные цели по имени tag на
// target. Зовётся ДО ClearRootNodeRefs: тот одиночные цели только называет.
func SwitchRootNodeSingleTargets(model *wizardmodels.WizardModel, tag, target string) {
	tag = strings.TrimSpace(tag)
	target = strings.TrimSpace(target)
	if model == nil || tag == "" || target == "" || tag == target {
		return
	}
	editDirectionTargets(model, func(name string) (string, rootRefAction) {
		if name == tag {
			return target, rootRefRename
		}
		return name, rootRefMiss
	})
}

// DefaultReplacementTarget — цель по умолчанию: основное Направление шаблона,
// если оно есть среди целей, иначе первая.
func DefaultReplacementTarget(model *wizardmodels.WizardModel, targets []string) string {
	if model != nil {
		if main := model.TemplateData.MainDirectionTag(); main != "" && containsString(targets, main) {
			return main
		}
	}
	if len(targets) > 0 {
		return targets[0]
	}
	return ""
}

// DirectionDeleteImpactOf — перечень задетого удалением Направления tag.
// Модель не меняется.
func DirectionDeleteImpactOf(model *wizardmodels.WizardModel, tag string) DirectionDeleteImpact {
	var imp DirectionDeleteImpact
	tag = strings.TrimSpace(tag)
	if model == nil || tag == "" {
		return imp
	}
	names := directionNames(tag)
	decide := func(name string) (string, rootRefAction) {
		if names[name] {
			return name, rootRefName
		}
		return name, rootRefMiss
	}
	imp.Rules, imp.RouteFinal, imp.DNS = editDirectionTargets(model, decide)
	imp.Detours, imp.Groups = directionNodeLinkHolders(model, names)
	for i := range model.GlobalOutbounds {
		d := &model.GlobalOutbounds[i]
		if names[d.Tag] {
			continue
		}
		if _, n := corestate.EditNameList(append([]string(nil), d.AddOutbounds...), decide); n > 0 {
			imp.Directions = appendUnique(imp.Directions, d.Tag)
		}
	}
	return imp
}

// DeleteDirection удаляет Направление tag из модели, переводит одиночные
// цели на target и снимает остальные ссылки. Пустой target — одиночные цели
// не трогаются (вызывающий зовёт так, только когда переводить нечего).
func DeleteDirection(model *wizardmodels.WizardModel, tag, target string) {
	tag = strings.TrimSpace(tag)
	target = strings.TrimSpace(target)
	if model == nil || tag == "" {
		return
	}
	names := directionNames(tag)
	if names[target] {
		target = ""
	}
	kept := model.GlobalOutbounds[:0:0]
	for _, d := range model.GlobalOutbounds {
		if d.Tag != tag {
			kept = append(kept, d)
		}
	}
	model.GlobalOutbounds = kept

	if target != "" {
		editDirectionTargets(model, func(name string) (string, rootRefAction) {
			if names[name] {
				return target, rootRefRename
			}
			return name, rootRefMiss
		})
	}

	// Опции других Направлений: элемент уходит.
	drop := func(name string) (string, rootRefAction) {
		if names[name] {
			return name, rootRefClear
		}
		return name, rootRefMiss
	}
	for i := range model.GlobalOutbounds {
		d := &model.GlobalOutbounds[i]
		if d.Ref == "" {
			d.AddOutbounds, _ = corestate.EditNameList(d.AddOutbounds, drop)
		}
		for u := range d.Updates {
			if up := &d.Updates[u]; up.Ref == configtypes.RefUser && up.Patch != nil {
				corestate.EditUserPatchNames(up, drop)
			}
		}
	}

	// detour, позиции цепочек, члены и default групп в корневом пространстве.
	_, hits := editNodeLinks(model, func(link corestate.NodeLink, space string) (corestate.NodeLink, corestate.LinkAction) {
		if rootLinkTo(link, space, names) {
			return link, corestate.LinkDrop
		}
		return link, corestate.LinkKeep
	})
	if hits > 0 {
		InvalidateNodePool(model)
	}
}

// editDirectionTargets — одиночные цели по имени, которые удаление
// переводит на цель замены: правила, пресеты, route.final, DNS. Возвращает
// имена задетых правил и пресетов, задет ли route.final, имена задетых
// DNS-серверов.
func editDirectionTargets(model *wizardmodels.WizardModel, decide rootRefDecide) (rules []string, final bool, dns []string) {
	rules, dns = editRuleAndDNSTargets(model, decide)
	apply := applyRootRef(decide)
	if apply(&model.SelectedFinalOutbound) {
		final = true
	}
	if model.SettingsVars != nil {
		if v, ok := model.SettingsVars["route_final"]; ok && apply(&v) {
			model.SettingsVars["route_final"] = v
			final = true
		}
	}
	return rules, final, dns
}

// applyRootRef — решение операции над одним значением: переписать его при
// rename; true — значение задето.
func applyRootRef(decide rootRefDecide) func(v *string) bool {
	return func(v *string) bool {
		next, act := decide(*v)
		if act == rootRefMiss {
			return false
		}
		if act == rootRefRename {
			*v = next
		}
		return true
	}
}

// editRuleAndDNSTargets — цели, которыми бывает и сервер папки: правила,
// пресеты, DNS-серверы. route.final сюда не входит.
func editRuleAndDNSTargets(model *wizardmodels.WizardModel, decide rootRefDecide) (rules, dns []string) {
	apply := applyRootRef(decide)
	for i, rs := range model.CustomRules {
		// Правило без имени называется номером в списке Rules.
		if wizardmodels.IsMultiPartRule(rs) {
			// Правило из частей: называется, если задета любая часть.
			hit := wizardmodels.EditPartOutbounds(rs, apply)
			// Направление частей с `@outbound` — выбор правила (1.1.216).
			if wizardmodels.RulePartsUseOut(rs) && apply(&rs.SelectedOutbound) {
				hit = true
			}
			if hit {
				rules = appendUnique(rules, firstNonEmptyRefName(rs.Rule.Label, rs.Rule.Description, "#"+strconv.Itoa(i+1)))
			}
			continue
		}
		if rs != nil && apply(&rs.SelectedOutbound) {
			rules = appendUnique(rules, firstNonEmptyRefName(rs.Rule.Label, rs.Rule.Description, "#"+strconv.Itoa(i+1)))
		}
	}
	for _, ref := range model.PresetRefs {
		if ref == nil {
			continue
		}
		for varName, val := range ref.Vars {
			v := val
			if apply(&v) {
				ref.Vars[varName] = v
				rules = appendUnique(rules, firstNonEmptyRefName(ref.Ref, "preset"))
			}
		}
	}
	note := func(name string) { dns = appendUnique(dns, name) }
	editDNSDetours(model, decide, note)
	editDNSTemplateVarRefs(model, decide, note)
	return rules, dns
}

// directionNodeLinkHolders — источники, чьи ссылки корневого пространства
// смотрят на имена: detour и позиции цепочек отдельно от групп.
func directionNodeLinkHolders(model *wizardmodels.WizardModel, names map[string]bool) (detours, groups []string) {
	for i := range model.Sources {
		s := &model.Sources[i]
		name := SourceDisplayName(*s)
		space := strings.TrimSpace(s.ID)
		check := func(n *corestate.Node, groupSpace string) {
			for _, l := range []*corestate.NodeLink{n.Detour, n.HandshakeDetour} {
				if l != nil && rootLinkTo(*l, "", names) {
					detours = appendUnique(detours, name)
				}
			}
			for _, h := range n.Hops {
				if rootLinkTo(h, "", names) {
					detours = appendUnique(detours, name)
				}
			}
			if n.Group != nil {
				for _, m := range n.Group.Members {
					if rootLinkTo(m, groupSpace, names) {
						groups = appendUnique(groups, name)
					}
				}
				if n.Group.Default != nil && rootLinkTo(*n.Group.Default, groupSpace, names) {
					groups = appendUnique(groups, name)
				}
			}
		}
		check(&s.Node, "")
		for k := range s.Nodes {
			check(&s.Nodes[k], space)
		}
	}
	return detours, groups
}

// rootLinkTo — ссылка корневого пространства на одно из имён. Член группы
// внутри контейнера без folder_id адресует свой контейнер, а не корень.
func rootLinkTo(link corestate.NodeLink, space string, names map[string]bool) bool {
	return strings.TrimSpace(link.FolderID) == "" && space == "" && names[link.Tag]
}

func appendUnique(list []string, v string) []string {
	if v == "" {
		return list
	}
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

func appendUniqueAll(list, more []string) []string {
	for _, v := range more {
		list = appendUnique(list, v)
	}
	return list
}
