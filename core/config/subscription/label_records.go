package subscription

import (
	"fmt"

	"singbox-launcher/core/config/linkmap"
)

// Документ из записей «Метка: значение» (вид источника с распаковщиком
// `label_records`, контракт 1.1.211): каждая запись печатается ссылкой, и
// дальше узел живёт как обычная строка списка — его происхождение эта
// ссылка, а не текст записи.

// labelRecordLinks — записи документа, если его вид таков.
func labelRecordLinks(text string) ([]linkmap.RecordLink, bool) {
	plans, err := linkmap.Planes()
	if err != nil {
		return nil, false
	}
	return linkmap.LabelRecordLinks(plans.Mappers(), text)
}

// LabelRecordInput — вставленный текст-документ: исход каждой записи по
// порядку (ссылка узла с предупреждениями либо отказ). ok == false — текст
// не такой документ.
func LabelRecordInput(text string) ([]linkmap.RecordLink, bool) {
	return labelRecordLinks(text)
}

// LabelRecordRefusal — текст отказа записи для лога и строки пропуска.
func LabelRecordRefusal(r linkmap.RecordLink) string {
	if r.Field != "" {
		return fmt.Sprintf("%s: %s", r.Code, r.Field)
	}
	return r.Code
}

// acceptLabelRecords — ветка тела: узел на запись с предупреждениями записи,
// отказ — на своей позиции с исходником из прочитанных строк.
func (st *bodyParseState) acceptLabelRecords(recs []linkmap.RecordLink, skip []map[string]string) {
	for _, r := range recs {
		if r.Refused() {
			reason := "record rejected: " + LabelRecordRefusal(r)
			st.warn(reason)
			st.rejectCoded(reason, r.Code, OriginKindURI, r.Excerpt)
			continue
		}
		if st.capReached() {
			continue
		}
		node, err := ParseNode(r.Link, skip)
		if err != nil {
			st.warn(fmt.Sprintf("record rejected: %v", err))
			st.rejectCoded(err.Error(), rejectCodeOf(err), OriginKindURI, r.Link)
			continue
		}
		if node == nil {
			continue // отсечено skip-фильтром
		}
		for _, w := range r.Warnings {
			node.AddWarningWithParams(w.Code, w.Params)
		}
		st.accept(node, OriginKindURI, r.Link)
	}
}
