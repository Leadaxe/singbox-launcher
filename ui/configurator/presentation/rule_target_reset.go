// File rule_target_reset.go — route.final, ведущий не на Направление.
//
// Цель правила окно не меняет: правило на узел подписки или на пропавшую цель
// остаётся в списке с прежней целью, а в конфиг его не берёт сборка — одинаково
// с окном и без окна (контракт 1.1.199). Замена на direct уводила бы трафик
// правила мимо VPN.
//
// Почему ЗДЕСЬ, а не в core/state: множество допустимых целей — это не
// только `connections.direction_outbounds`. В него входят теги шаблона
// (`block-out`, `direct-out`) и теги активных пресетов, а о шаблоне
// состояние ничего не знает.
package presentation

import (
	"singbox-launcher/internal/debuglog"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// resetForeignFinal заменяет на direct route.final, которого нет среди
// допустимых целей. Вызывается после восстановления правил и preset-ref'ов,
// когда множество целей уже полное.
func (p *WizardPresenter) resetForeignFinal() {
	if p == nil || p.model == nil {
		return
	}
	// Без шаблона множество целей неполно: template-теги (proxy-out,
	// block-out) в него не попали бы, и живая цель была бы сброшена.
	if p.model.TemplateData == nil {
		return
	}
	// ВЫКЛЮЧЕННОЕ Направление тоже известно (KnownRuleTargetTags): это не
	// «чужая цель», а временно снятая своя.
	known := wizardbusiness.KnownRuleTargetTags(p.model)
	for _, tag := range wizardbusiness.EnsureDefaultAvailableOutbounds(
		wizardbusiness.GetAvailableOutbounds(p.model)) {
		known[tag] = true
	}

	p.model.FinalTargetReset = ""
	f := p.model.SelectedFinalOutbound
	if f == "" || known[f] {
		return
	}
	debuglog.WarnLog("SPEC 108: route.final targeted %q — no such target, reset to %q",
		f, wizardmodels.DefaultOutboundTag)
	p.model.SelectedFinalOutbound = wizardmodels.DefaultOutboundTag
	p.model.FinalTargetReset = f
	if p.model.SettingsVars != nil {
		p.model.SettingsVars["route_final"] = wizardmodels.DefaultOutboundTag
	}
}
