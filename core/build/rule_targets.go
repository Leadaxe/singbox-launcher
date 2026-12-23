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
// последний рубеж графа. Конфиг при этом не собирается, поэтому в журнал не
// пишет. nil — нет шаблона.
func CollectRuleTargets(in Inputs) *RuleTargets {
	ctx := in.graphContext()
	if ctx.Template == nil {
		return nil
	}
	cfg, _ := prepareConfig(&ctx, &Result{}, noWarn)
	tags, dropped, _ := finalGraph(&ctx, cfg, noWarn)
	rl := &routeLosses{droppedGroups: dropped}
	t := &RuleTargets{finalTags: tags, container: containerNodeTags(ctx.Cache),
		opts: DanglingRuleOptions{DroppedGroups: rl.droppedGroupSet()}}
	if route, err := MergeRouteSection(cfg["route"], ctx.Route); err == nil {
		// Ошибка — конфига не будет вовсе; уводить правило некуда.
		t.opts.Final, _, _ = resolveRouteFinal(&ctx, extractRouteFinal(route), tags, t.container)
	}
	return t
}

// FinalLost — сборка не примет target конечным направлением.
func (t *RuleTargets) FinalLost(target string) bool {
	return t != nil && FinalTargetLost(target, t.finalTags, t.container)
}

// RuleTargetLiteral — цель без outbound: reject, drop, direct и подобные.
func RuleTargetLiteral(target string) bool { return outboundSentinelLiterals[target] }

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
