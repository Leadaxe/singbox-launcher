// Package business — приём вставленного sing-box JSON как источника.
//
// Файл sources_json.go: ветка Add для JSON-документа. Поле Add исторически
// принимало только ссылки (подписка либо share-URI); человек с готовым
// outbound'ом на руках вставить его не мог — построчный классификатор молча
// выбрасывал весь документ. Здесь JSON выкусывается до цикла по строкам и
// превращается в Source(server) с ConfigJSON, минуя URI целиком.
package business

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"singbox-launcher/internal/locale"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/subscription"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/usererr"
)

// carveSingboxJSON выкусывает вставленный sing-box JSON перед построчным
// разбором. Причина та же, что у WG-conf блоков выше: JSON — многострочный
// документ, и цикл по строкам его уничтожит (ни одна строка не является ни
// подпиской, ни share-URI, поэтому весь блок молча пропадал).
//
// Возвращает ноды и признак того, что вход был JSON'ом. Признак нужен, чтобы
// отличить «это не JSON» от «JSON, но пустой/битый»: в первом случае вход
// уходит дальше по обычному пути, во втором — пользователь должен увидеть
// ошибку, а не «no valid URLs to add».
func carveSingboxJSON(input string) (nodes []singboxJSONNode, isJSON bool, err error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" || (trimmed[0] != '{' && trimmed[0] != '[') {
		return nil, false, nil
	}

	kind := subscription.ClassifySubscriptionBody(trimmed)
	switch kind {
	case subscription.BodyKindSingboxOutbound:
		// Одиночный outbound идёт через NodeFromManualConfigJSON: он, в отличие
		// от импорта тела, сохраняет неизвестные типы passthrough и кладёт
		// объект целиком в ConfigJSON — ровно то, что нужно ручной вставке.
		node, perr := subscription.NodeFromManualConfigJSON([]byte(trimmed))
		if perr != nil {
			return nil, true, perr
		}
		compact, cerr := compactJSON(trimmed)
		if cerr != nil {
			return nil, true, cerr
		}
		compact, _ = config.PasteSingleNode(compact)
		out := singboxJSONNode{Label: node.Tag, ConfigJSON: compact}
		return []singboxJSONNode{out}, true, nil

	case subscription.BodyKindSingboxOutboundArray,
		subscription.BodyKindSingboxConfig,
		subscription.BodyKindSingboxConfigArray:
		return carveSingboxJSONMulti(trimmed, kind)
	}

	// '{'/'[' без sing-box признаков — не наш JSON (Xray-массив, wg-quick
	// INI и прочее). Отдаём обычному пути, он разберётся.
	return nil, false, nil
}

// carveSingboxJSONMulti разбирает многоузловые формы (массив outbound'ов,
// целый конфиг, массив конфигов). Каждый узел становится отдельным Source —
// так же, как каждый share-URI из вставленного списка.
func carveSingboxJSONMulti(body string, kind subscription.BodyKind) ([]singboxJSONNode, bool, error) {
	res, err := config.PasteSingboxDocument(body, kind)
	if err != nil {
		return nil, true, err
	}
	if len(res.Nodes) == 0 && len(res.Skipped) == 0 {
		if len(res.Unsupported) > 0 {
			return nil, true, usererr.Userf("no supported outbounds: %s",
				strings.Join(res.Unsupported, ", "))
		}
		return nil, true, usererr.Userf("no outbounds found")
	}

	// SPEC 206: цель detour — хоп цепочки владельца, а не узел верхнего
	// уровня. Каждый хоп ложится своим узлом, владелец звонит через него.
	for _, l := range res.Dropped {
		debuglog.InfoLog("Parser: pasted server %q: %s to %q removed, the text has no such server", l.Tag, l.Field, l.Target)
	}
	var refused []singboxJSONNode
	for _, s := range res.Skipped {
		debuglog.WarnLog("Parser: skipping pasted outbound %q: %s", s.Tag, s.Reason)
		refused = append(refused, singboxJSONNode{Label: s.Tag, Err: s.Err})
	}
	for _, t := range res.Unsupported {
		refused = append(refused, singboxJSONNode{Err: usererr.Userf("unsupported outbound type %q", t)})
	}
	nodes := make([]singboxJSONNode, 0, len(res.Nodes))
	for _, p := range res.Nodes {
		nodes = append(nodes, singboxJSONNode{Label: p.Tag, Mat: p.Material, Detour: p.Detour, Handshake: p.Handshake})
	}
	return append(nodes, refused...), true, nil
}

// singboxJSONNode — узел, вынутый из вставленного JSON: подпись для списка
// источников и компактное тело, которое ляжет в Source.ConfigJSON.
type singboxJSONNode struct {
	Label      string
	ConfigJSON []byte
	// Mat — уже материализованное тело (многоузловой документ, SPEC 206);
	// nil — материализует вызывающий из ConfigJSON.
	Mat *config.ServerNodeMaterial
	// Detour — Label другого узла этой же вставки, через который узел
	// звонит; "" — напрямую.
	Detour string
	// Handshake — то же для handshake_detour.
	Handshake string
	// Err — запись документа, которая не ложится, и почему; остального нет.
	Err error
}

// NodeInputDroppedText — сообщение (ключ locale.T) о несохранённом остатке
// ввода узла: документ с `dns`/`route`/`sections` (контракт 1.1.85) или
// массив тел больше чем из одного элемента (контракт 1.1.88). Документ и
// массив — формы ввода, не хранения (PARSING_PRINCIPLES §11 п.1): в источник
// уходит только тело узла, и сообщение одно на сохранение, одинаковое для
// всех входов — вкладки JSON окна источника и формы «Add server».
const NodeInputDroppedText = "Only the node is saved. The rest of the input is not kept."

// NodeInputDroppedMessage — переведённое сообщение о несохранённом остатке
// ввода. Перевод здесь, рядом с константой: проверка каталога (SPEC 111)
// резолвит locale.T(const) только в пределах файла константы.
func NodeInputDroppedMessage() string {
	return locale.T(NodeInputDroppedText)
}

// compactJSON сжимает документ, сохраняя порядок полей автора (json.Compact
// не пересобирает объект, в отличие от Unmarshal→Marshal).
func compactJSON(s string) ([]byte, error) {
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(s)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// AppendManualConfigJSON добавляет один вручную отредактированный outbound как
// Source(server). Отдельный вход, а не AppendURLsToSources: там тело проходит
// повторный разбор, а здесь важно сохранить объект ровно таким, каким его
// набрал человек — включая поля, которых наш парсер не знает.
//
// SPEC 121 §5.1: принимается и ДОКУМЕНТ узла — тем же разбором, что на
// вкладке JSON окна источника. Из документа берётся только узел: `dns`,
// `route` и `sections` отбрасываются (секции узла упразднены, контракт
// 1.1.85); сообщает об этом вызывающий (ManualDocDroppedKeys).
func AppendManualConfigJSON(ctx UIUpdater, body []byte, label string) error {
	var (
		compact []byte
		nodeTag string
	)
	if config.IsNodeDocument(body) {
		parsedBody, dropped, err := config.ParseNodeDocument(body)
		if err != nil {
			return err
		}
		if len(dropped) > 0 {
			debuglog.InfoLog("AppendManualConfigJSON: node document: %s not saved (a node carries no config sections)",
				strings.Join(dropped, ", "))
		}
		compact = parsedBody
		if n, nerr := subscription.NodeFromManualConfigJSON(parsedBody); nerr == nil {
			nodeTag = n.Tag
		}
	} else {
		node, err := subscription.NodeFromManualConfigJSON(body)
		if err != nil {
			return err
		}
		nodeTag = node.Tag
		c, cerr := compactJSON(string(body))
		if cerr != nil {
			return cerr
		}
		compact = c
	}

	model := ctx.Model()
	if strings.TrimSpace(label) == "" {
		label = nodeTag
	}
	if strings.TrimSpace(label) == "" {
		label = fmt.Sprintf("server-%d", len(model.Sources)+1)
	}

	// SPEC 118 Т2: тело узла материализуется сразу — тем же путём, что у
	// миграции и fetch (config.MaterializeServerNode).
	compact, _ = config.PasteSingleNode(compact)
	mat, matErr := config.MaterializeServerNode("", compact)
	if matErr != nil {
		return usererr.Userf("outbound JSON: %s", matErr)
	}
	model.Sources = append(model.Sources, corestate.Source{
		Node: corestate.Node{
			Kind:     corestate.SourceKindServer,
			Enabled:  true,
			Tag:      label,
			Body:     mat.Body,
			Origin:   &corestate.Origin{Kind: mat.OriginKind, Raw: mat.OriginRaw},
			Warnings: mat.Warnings,
		},
		ID:    corestate.MakeULID(),
		Label: label,
	})
	reseedTailscaleStateDir(&model.Sources[len(model.Sources)-1].Node)

	model.BumpRevision()
	model.PreviewNeedsParse = true
	InvalidateNodePool(model)
	ctx.RefreshOutboundsConfiguratorList()
	return nil
}

// RelabelLastSources переименовывает источники, добавленные последним вызовом
// Append*: форма даёт один тег на всё добавленное, а общий путь Add берёт
// метку из фрагмента ссылки. Применяется только когда добавился ровно один
// источник — на список ссылок один тег не натянешь, там метки уже свои.
func RelabelLastSources(ctx UIUpdater, before int, label string) {
	label = strings.TrimSpace(label)
	model := ctx.Model()
	if label == "" || before < 0 || len(model.Sources)-before != 1 {
		return
	}
	model.Sources[len(model.Sources)-1].Label = label
	model.BumpRevision()
	ctx.RefreshOutboundsConfiguratorList()
}
