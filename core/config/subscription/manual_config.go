// File manual_config.go — нода из ручного config_json (Source.ConfigJSON).
//
// Server-source может нести готовый sing-box outbound/endpoint объект вместо
// share-URI: для протоколов, у которых нет URI-схемы / парсера / конвертера,
// пользователь собирает JSON руками во вкладке JSON окна Source.
//
// SPEC 131 W2c: объект БОЛЬШЕ не уходит в тело дословно. «Осознанный ввод
// пользователя» оборачивался тем, что опечатка в имени ключа валила
// `sing-box check` на всём конфиге — и человек оставался вообще без VPN,
// не понимая, какой из узлов виноват. Теперь объект идёт тем же конвейером,
// что и ссылка (санитайзер реестра + эмиттер), и мусор снимается с кодом,
// который видно на узле. Тип вне реестра по-прежнему едет passthrough:
// правил для него нет, выдумывать их нельзя.
package subscription

import (
	"encoding/json"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/usererr"
)

// NodeFromManualConfigJSON строит ParsedNode из ручного sing-box объекта.
//
// Требования к вводу минимальны: валидный JSON-объект с непустым "type".
// Server/Port заполняются best-effort — они нужны только UI-спискам и
// skip-фильтрам, сборка их не пересобирает.
//
// Scheme: для известных sing-box типов — каноническая схема лаунчера (та же,
// что у URI-парсера: shadowsocks→ss, …), чтобы feature-гейты (naive probe,
// wireguard→endpoints) работали и для ручных нод. Неизвестный тип остаётся
// схемой как есть — такие ноды эмитятся passthrough и ни один per-scheme
// switch их не трогает.
func NodeFromManualConfigJSON(raw []byte) (*configtypes.ParsedNode, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, usererr.Userf("config_json is empty")
	}

	var ob map[string]interface{}
	if err := json.Unmarshal([]byte(trimmed), &ob); err != nil {
		return nil, usererr.Userf("config_json: %s", err)
	}

	entryType := strings.ToLower(strings.TrimSpace(mapString(ob, "type")))
	if entryType == "" {
		return nil, usererr.Userf("config_json: missing \"type\"")
	}

	scheme := entryType
	if s, ok := registry.MustGet().NodeSchemeForSingboxType(entryType); ok {
		scheme = s
	}

	// Пустой tag в config.json валит check; для server-source тег обычно
	// перештампует тег из модели, но при пустом теге нужен свой fallback.
	tag := mapString(ob, "tag")
	if tag == "" {
		tag = scheme
	}

	server, port := configtypes.BodyAddress(ob)
	node := &configtypes.ParsedNode{
		Tag:         tag,
		Scheme:      scheme,
		Server:      server,
		Port:        port,
		Label:       tag,
		Outbound:    ob,
		SourceIndex: configtypes.UnsetSourceIndex,
		EmitRaw:     true,
		// Ручной объект — тело своего сервера или члена папки: авторское
		// (контракт 1.1.87, PARSING_PRINCIPLES §10.1), вход `singbox`.
		Source:   configtypes.NodeSourceSingbox,
		Authored: true,
	}
	node.Flow = mapString(ob, "flow")
	return node, nil
}
