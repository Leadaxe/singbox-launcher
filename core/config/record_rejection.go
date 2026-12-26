// File record_rejection.go — почему запись подписки отклонена: код реестра с
// параметрами для показа человеку.
//
// Состояние хранит причину текстом парсера (`Node.Reason`), код и параметры в
// него не едут. Для показа они восстанавливаются из исходника той же записи,
// который лежит рядом (`Origin.Raw`): разбор тот же, значит и отказ тот же.
package config

import (
	"errors"
	"strings"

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
	var rej *linkmap.RejectError
	if !errors.As(RecordError(originKind, originRaw, reason), &rej) {
		return nil
	}
	return rej
}

// RecordError — тот же отказ разбора ошибкой, которую окно переводит само
// (locale.ErrText); nil — причина не от парсера.
func RecordError(originKind, originRaw, reason string) error {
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
	case state.OriginKindXray:
		_, sourceKind := subscription.ClassifyOriginText(originRaw)
		_, err = subscription.NodeFromXrayJSON([]byte(originRaw), sourceKind)
	}
	if err != nil && strings.Contains(reason, oldEngineMark) {
		return err
	}
	return reasonIn(err, reason)
}

// oldEngineMark — так до 2.5.2 начинались причины движка разбора, по-русски: такую
// запись состояния до следующего обновления подписки объясняет новый отказ.
const oldEngineMark = "linkmap: "

// reasonIn — звено цепочки err с текстом reason; nil — такого нет.
func reasonIn(err error, reason string) error {
	if err == nil || err.Error() == reason {
		return err
	}
	switch e := err.(type) {
	case interface{ Unwrap() []error }:
		for _, inner := range e.Unwrap() {
			if found := reasonIn(inner, reason); found != nil {
				return found
			}
		}
	case interface{ Unwrap() error }:
		return reasonIn(e.Unwrap(), reason)
	}
	return nil
}
