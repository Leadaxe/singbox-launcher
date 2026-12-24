// File presenter_mixins.go — конфиг до миксинов для вкладки Mixins.
package presentation

import (
	"errors"

	"singbox-launcher/core"
	"singbox-launcher/core/mixin"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// BuildBeforeMixins собирает в памяти конфиг окна без миксинов: по нему
// вкладка считает совпадения и предпросмотр. Только из фоновой горутины.
func (p *WizardPresenter) BuildBeforeMixins() (*mixin.Config, error) {
	if !p.EnsureOutboundsParsed() {
		return nil, errors.New(locale.T("no servers yet"))
	}
	base, err := wizardbusiness.BuildBeforeMixins(p.buildSnapshot())
	return base, core.UserError(err)
}
