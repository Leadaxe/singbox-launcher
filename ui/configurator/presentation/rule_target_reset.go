// File rule_target_reset.go — сброс правил, целящихся не в Направление
// (SPEC 108, S5).
//
// До SPEC 108 целью правила могла быть локальная группа подписки
// (`AL:select`): она попадала в список целей наравне с Направлениями. Такая
// цель живёт по чужим правилам жизненного цикла — исчезает вместе с
// подпиской, переименовывается вместе с её префиксом, — и правило молча
// указывает в никуда. С SPEC 108 группа подписки это группировка и сахар к
// Направлению, а не самостоятельная цель.
//
// Почему direct, а не выключение правила: выключенное правило пользователь
// не заметит и решит, что маршрутизация сломалась молча. Правило на direct
// работает предсказуемо и видно в списке.
//
// Почему при загрузке, а не на сборке: пользователь должен видеть новое
// состояние в списке правил сразу, а не гадать, почему конфиг ведёт себя
// иначе, чем показывает интерфейс.
//
// Почему ЗДЕСЬ, а не в core/state: множество допустимых целей — это не
// только `connections.direction_outbounds`. В него входят теги шаблона
// (`block-out`, `direct-out`) и теги активных пресетов, а о шаблоне
// состояние ничего не знает. Сброс на неполном множестве убил бы живые
// правила на `proxy-out` — ровно то, чего эта правка избегает.
package presentation

import (
	"singbox-launcher/internal/debuglog"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// LoadStateForBuild — LoadState для сборки без окна (конфиг машины после Save
// на вкладке Network). Цели правил не переписываются: показать замену некому и
// состояние она не меняет, поэтому правило на узел подписки снимает сборка, как
// в конфиге этого компьютера, а не отправляет трафик правила напрямую молча.
func (p *WizardPresenter) LoadStateForBuild(stateFile *wizardmodels.WizardStateFile) error {
	if err := p.LoadState(stateFile); err != nil {
		return err
	}
	// restoreCustomRules кладёт правила в том же порядке, что в файле.
	for i, rs := range p.model.CustomRules {
		if i >= len(stateFile.CustomRules) {
			break
		}
		if target := wizardmodels.PersistedCustomRuleToRuleState(&stateFile.CustomRules[i]).SelectedOutbound; target != "" {
			rs.SelectedOutbound = target
		}
	}
	p.model.RuleTargetResets = nil
	return nil
}

// resetForeignRuleTargets заменяет на direct цели правил, которых нет среди
// допустимых. Вызывается после восстановления правил и preset-ref'ов, когда
// множество целей уже полное.
func (p *WizardPresenter) resetForeignRuleTargets() {
	if p == nil || p.model == nil {
		return
	}
	// Без шаблона множество целей неполно: template-теги (proxy-out,
	// block-out) в него не попали бы, и живые правила на них были бы
	// необратимо сброшены. Прежний guard `len(known)==0` этот случай не
	// ловил — EnsureDefaultAvailableOutbounds гарантирует непустой список.
	if p.model.TemplateData == nil {
		return
	}
	// SPEC 118 W4 (§4.B.10): множество известных целей — ЕДИНЫЙ гард
	// занятости тегов, а не только Направления. В него входят replace-теги
	// свёрнутых папок, их `-auto`-двойники и верхние узлы. Без них первая же
	// загрузка мигрированного состояния приняла бы живое правило на
	// `[P]select` за осиротевшее и необратимо сбросила его на direct
	// (deps-К2) — правило блока: новый вид тега сначала в гард, потом в
	// модель.
	//
	// ВЫКЛЮЧЕННОЕ Направление тоже известно (KnownRuleTargetTags): это не
	// «чужая цель», а временно снятая своя — сброс тут необратим, а правило
	// на отсутствующий в конфиге тег и так чистится на сборке.
	known := wizardbusiness.KnownRuleTargetTags(p.model)
	for _, tag := range wizardbusiness.EnsureDefaultAvailableOutbounds(
		wizardbusiness.GetAvailableOutbounds(p.model)) {
		known[tag] = true
	}

	p.model.RuleTargetResets = nil
	p.model.FinalTargetReset = ""
	for _, rs := range p.model.CustomRules {
		if rs == nil {
			continue
		}
		// Сервер папки — цель правила, но не route.final (SPEC 205 §13):
		// выключенный тоже не «чужая» цель.
		target := rs.SelectedOutbound
		if target == "" || known[target] || wizardbusiness.FolderServerTag(p.model, target) {
			continue
		}
		debuglog.WarnLog("SPEC 108: rule %q targeted %q — no such target, reset to %q",
			rs.Rule.Label, target, wizardmodels.DefaultOutboundTag)
		rs.SelectedOutbound = wizardmodels.DefaultOutboundTag
		p.model.RuleTargetResets = append(p.model.RuleTargetResets, wizardmodels.RuleTargetReset{Rule: rs, Target: target})
	}

	// route.final: осиротевшая цель здесь увела бы ВЕСЬ трафик по умолчанию
	// в никуда — это хуже, чем одно правило.
	if f := p.model.SelectedFinalOutbound; f != "" && !known[f] {
		debuglog.WarnLog("SPEC 108: route.final targeted %q — no such target, reset to %q",
			f, wizardmodels.DefaultOutboundTag)
		p.model.SelectedFinalOutbound = wizardmodels.DefaultOutboundTag
		p.model.FinalTargetReset = f
		if p.model.SettingsVars != nil {
			p.model.SettingsVars["route_final"] = wizardmodels.DefaultOutboundTag
		}
	}
}
