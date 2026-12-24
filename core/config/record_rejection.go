// File record_rejection.go — почему запись подписки отклонена: код реестра с
// параметрами для показа человеку.
//
// Состояние хранит причину текстом парсера (`Node.Reason`), код и параметры в
// него не едут. Для показа они восстанавливаются из исходника той же записи,
// который лежит рядом (`Origin.Raw`): разбор тот же, значит и отказ тот же.
package config

import (
	"errors"

	"singbox-launcher/core/config/linkmap"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/state"
)

// RecordRejection — отказ разбора записи с исходником originRaw; nil — код
// неизвестен, и показывать остаётся reason.
//
// Ответ даётся, только если повторный разбор отказал ТЕМИ ЖЕ словами: у
// записи, отклонённой не парсером (объявление провайдера, служебная строка),
// причина своя, и подменять её отказом разбора нельзя.
func RecordRejection(originKind, originRaw, reason string) *linkmap.RejectError {
	if reason == "" || originRaw == "" {
		return nil
	}
	var err error
	switch originKind {
	case state.OriginKindOvpn:
		_, err = subscription.ParseProfile(originRaw, "", nil)
	case state.OriginKindWGIni:
		_, err, _ = subscription.ParseWGConfByEngine(originRaw, nil)
	case state.OriginKindURI:
		_, err = subscription.ParseNode(originRaw, nil)
	}
	var rej *linkmap.RejectError
	if err == nil || err.Error() != reason || !errors.As(err, &rej) {
		return nil
	}
	return rej
}
