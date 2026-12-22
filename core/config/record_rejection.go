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

// recordRejectedPrefix — так разбор тела начинает предупреждение об
// отклонённой записи (subscription/parse_body.go).
const recordRejectedPrefix = "record rejected: "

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

// FetchWarningRejections — отказы отклонённых записей подписки по тексту
// предупреждения, которым разбор о них сообщил.
func FetchWarningRejections(nodes []state.Node) map[string]*linkmap.RejectError {
	var out map[string]*linkmap.RejectError
	for i := range nodes {
		n := &nodes[i]
		if !n.IsUnsupported() || n.Origin == nil {
			continue
		}
		msg := recordRejectedPrefix + n.Reason
		if out[msg] != nil {
			continue
		}
		if rej := RecordRejection(n.Origin.Kind, n.Origin.Raw, n.Reason); rej != nil {
			if out == nil {
				out = map[string]*linkmap.RejectError{}
			}
			out[msg] = rej
		}
	}
	return out
}
