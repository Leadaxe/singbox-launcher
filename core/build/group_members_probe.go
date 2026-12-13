package build

import (
	"encoding/json"
	"strings"
)

// GroupMembersAfterSanitize — состав группы tag, каким он уйдёт в
// config.json: сгенерированные outbounds/endpoints проходят финальный рубеж
// (sanitizeOutboundGraph — призраки, пустые группы, кольца), как в
// BuildConfig. systemTags — теги шаблона и активных пресетов (direct-out,
// block-out…): законные цели ссылок. ok=false — группы в итоге нет.
//
// Нужна проверке сохранения detour на главное Направление (контракт
// 1.1.221): судить «останется ли в нём сервер» надо по итоговому составу, а
// не по выходу генератора — кольцо через двойник `-auto` рвёт именно рубеж.
// Перезапись detour цепочкой (правило 7) не учитывается: она зависит от
// версии ядра цели и состав Направлений не меняет.
func GroupMembersAfterSanitize(outbounds, endpoints, systemTags []string, tag string) ([]string, bool) {
	cache := &ParsedCache{}
	for _, list := range []struct {
		in  []string
		out *[]json.RawMessage
	}{{outbounds, &cache.Outbounds}, {endpoints, &cache.Endpoints}} {
		for _, s := range list.in {
			cleaned := strings.TrimSpace(strings.TrimRight(s, ",\n\r\t "))
			if cleaned != "" {
				*list.out = append(*list.out, json.RawMessage(cleaned))
			}
		}
	}
	finalTags := collectAllFinalOutboundTags(BuildContext{Cache: cache}, nil)
	for _, t := range systemTags {
		finalTags[t] = true
	}
	sanitized, _ := sanitizeOutboundGraph(cache, finalTags, false)
	if sanitized == nil {
		return nil, false
	}
	for _, raw := range sanitized.Outbounds {
		_, jsonPart := splitEntryComment(string(raw))
		var ob struct {
			Tag       string   `json:"tag"`
			Outbounds []string `json:"outbounds"`
		}
		if json.Unmarshal([]byte(strings.TrimRight(strings.TrimSpace(jsonPart), ",")), &ob) != nil || ob.Tag != tag {
			continue
		}
		return ob.Outbounds, true
	}
	return nil, false
}
