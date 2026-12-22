// File rule_targets.go — ответ сборки «войдёт ли в конфиг правило с такой
// целью» без самой сборки: для пометки цели в Конфигураторе. Теги, группы и
// запреты считает тот же код, что снимает правила.
package build

// RuleTargets — цели правил одной сборки.
type RuleTargets struct {
	finalTags map[string]bool
	container map[string]bool
	opts      DanglingRuleOptions
}

// CollectRuleTargets проходит начало BuildConfig до секций: шаблон, узлы,
// последний рубеж графа. nil — нет шаблона.
func CollectRuleTargets(ctx BuildContext) *RuleTargets {
	if ctx.Template == nil {
		return nil
	}
	cfg, _ := prepareConfig(&ctx, &Result{})
	tags, dropped, _ := finalGraph(&ctx, cfg)
	rl := &routeLosses{droppedGroups: dropped}
	t := &RuleTargets{finalTags: tags, container: containerNodeTags(ctx.Cache),
		opts: DanglingRuleOptions{DroppedGroups: rl.droppedGroupSet()}}
	if route, err := MergeRouteSection(cfg["route"], ctx.Route); err == nil {
		t.opts.Final = extractRouteFinal(healRouteFinal(route, tags, nil))
	}
	return t
}

// Drops — сборка снимет правило с этой целью. parts — правило из нескольких
// частей: на route.final такое не уводится.
func (t *RuleTargets) Drops(target string, parts bool) bool {
	if t == nil || target == "" {
		return false
	}
	if t.container[target] {
		return true
	}
	if _, dangling := danglingRuleTarget(map[string]interface{}{"outbound": target}, t.finalTags); !dangling {
		return false
	}
	return parts || !t.opts.sendsToFinal(target, t.finalTags)
}
