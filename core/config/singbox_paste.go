// File singbox_paste.go — вставленный sing-box документ → узлы состояния с
// detour-цепочками (SPEC 206).
//
// Разбор документа (subscription.ParseSingboxBody) цель detour узлом верхнего
// уровня не делает: она хоп в ParsedNode.Chain владельца. Тело узла detour не
// несёт (materializeBody его снимает), поэтому вставка, бравшая только
// Outbound узлов верхнего уровня, теряла хоп молча, а владелец уходил
// напрямую (issue LxBox #242 на документе tailscale-endpoint + http).
//
// Здесь каждый хоп становится своим узлом, а владелец ссылается на него
// detour'ом — та же модель, что у релеев подписки (relay_materialize.go), но
// хоп сохраняет СВОЙ тег из документа: его написал пользователь.
package config

import (
	"encoding/json"
	"fmt"
	"strings"

	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/usererr"
)

// PastedSingboxNode — узел вставленного документа, готовый лечь в состояние.
type PastedSingboxNode struct {
	// Tag — тег из документа, уникальный в пределах вставки. Контейнер его
	// ещё может уникализировать — тогда Detour переписывает PastedDetourLink.
	Tag      string
	Material *ServerNodeMaterial
	// Detour — Tag другого узла ЭТОЙ ЖЕ вставки, через который узел
	// дозванивается; "" — напрямую.
	Detour string
	// Handshake — Tag узла этой же вставки, через который открывается туннель
	// (handshake_detour); "" — своей ссылки нет.
	Handshake string
}

// PastedSingbox — вставленный документ, разложенный на узлы.
type PastedSingbox struct {
	Nodes       []PastedSingboxNode
	Skipped     []PastedSingboxSkip
	Unsupported []string
	// Dropped — ссылки на серверы, которых в тексте нет: убраны, серверы легли.
	Dropped []subscription.DroppedLink
}

// PasteSingboxDocument — разбор вставленного документа, один для окна и Debug API.
// Подписки сюда не ходят: у них узел с недоступной ссылкой не ложится.
func PasteSingboxDocument(body string, kind subscription.BodyKind) (*PastedSingbox, error) {
	res, dropped, err := subscription.ParsePastedSingboxBody(body, kind)
	if err != nil {
		return nil, err
	}
	out := &PastedSingbox{Unsupported: res.UnsupportedTypes, Dropped: dropped}
	var more []subscription.DroppedLink
	out.Nodes, out.Skipped, more = materializePastedSingboxNodes(res.Nodes)
	out.Dropped = append(out.Dropped, more...)
	for _, r := range res.DetourRejects() {
		out.Skipped = append(out.Skipped, PastedSingboxSkip{Tag: subscription.NameFromOriginJSON(r.OriginRaw), Reason: r.Reason, Err: r.Err})
	}
	return out, nil
}

// PasteSingleNode — текст одного вставленного сервера без detour и
// handshake_detour: других серверов в нём нет. Порядок ключей сохраняется; второй
// результат — что убрано. Правка сохранённого узла сюда не ходит.
func PasteSingleNode(raw json.RawMessage) (json.RawMessage, []subscription.DroppedLink) {
	obj, err := decodeOrderedJSONObject(raw)
	if err != nil {
		return raw, nil
	}
	text := func(key string) string {
		var s string
		_ = json.Unmarshal(obj.values[key], &s)
		return strings.TrimSpace(s)
	}
	var dropped []subscription.DroppedLink
	for _, field := range []string{buildDetourField, buildHandshakeDetourField} {
		if target := text(field); target != "" {
			dropped = append(dropped, subscription.DroppedLink{Tag: text("tag"), Field: field, Target: target})
			obj.delete(field)
		}
	}
	if len(dropped) == 0 {
		return raw, nil
	}
	return obj.encode(), dropped
}

func linkText(body map[string]interface{}, field string) string {
	s, _ := body[field].(string)
	return strings.TrimSpace(s)
}

// takesHandshakeDetour — знает ли протокол тела ссылку handshake_detour.
func takesHandshakeDetour(body map[string]interface{}) bool {
	reg, err := registry.Get()
	if err != nil {
		return false
	}
	typ, _ := body["type"].(string)
	scheme, ok := reg.NodeSchemeForSingboxType(typ)
	if !ok {
		return false
	}
	_, ok = reg.Field(scheme, buildHandshakeDetourField)
	return ok
}

// PastedSingboxSkip — узел документа, который не ляжет, и причина.
type PastedSingboxSkip struct {
	Tag    string
	Reason string
	Err    error // та же причина: окно переводит её само
}

// materializePastedSingboxNodes — узлы верхнего уровня разбора и их цепочки →
// плоский список узлов вставки.
//
//   - Хоп, на который смотрят два владельца, ложится ОДИН раз (одно
//     устройство tailnet, а не два). Совпадение — по тегу, телу и остатку
//     цепочки: тот же тег с другим телом или другим продолжением (массив
//     конфигов) получает тег `X-2`.
//   - Fail-closed: хоп, который не материализовался, не ложится, и вместе с
//     ним все, кто дозванивается через него, — владелец не уходит напрямую
//     вместо хопа. То же с handshake_detour на узел этой вставки.
//   - handshake_detour у протокола, который его не знает, убирается и называется в
//     третьем результате.
//
// Порядок: владелец, следом его новые хопы — как у релеев подписки.
func materializePastedSingboxNodes(nodes []*ParsedNode) ([]PastedSingboxNode, []PastedSingboxSkip, []subscription.DroppedLink) {
	type docTag struct {
		config int
		tag    string
	}
	type entry struct {
		tag       string
		mat       *ServerNodeMaterial
		err       error
		detour    string // ключ следующего узла цепочки
		want      docTag // чей handshake_detour написан в тексте
		handshake string // его ключ
	}
	byKey := make(map[string]*entry)
	byTag := make(map[docTag]string)
	idCounts := make(map[string]int)
	var order []string

	keyOf := func(n *ParsedNode) (string, json.RawMessage, error) {
		body := make(map[string]interface{}, len(n.Outbound))
		for k, v := range n.Outbound {
			if k == "tag" || k == buildDetourField || k == buildHandshakeDetourField {
				continue
			}
			body[k] = v
		}
		raw, err := json.Marshal(body)
		if err != nil {
			return "", nil, err
		}
		key := strings.TrimSpace(n.Tag) + "\x00" + string(raw)
		if hs := linkText(n.Outbound, buildHandshakeDetourField); hs != "" {
			key += fmt.Sprintf("\x00h%d:%s", n.ImportConfig, hs)
		}
		return key, raw, nil
	}
	add := func(n *ParsedNode, key string, raw json.RawMessage, err error) string {
		if at := (docTag{n.ImportConfig, strings.TrimSpace(n.Tag)}); byTag[at] == "" {
			byTag[at] = key
		}
		if _, seen := byKey[key]; seen {
			return key
		}
		e := &entry{want: docTag{n.ImportConfig, linkText(n.Outbound, buildHandshakeDetourField)}, tag: subscription.MakeIdentityUnique(strings.TrimSpace(n.Tag), idCounts)}
		if err != nil {
			e.err = err
		} else {
			e.mat, e.err = MaterializeServerNode("", raw)
		}
		byKey[key] = e
		order = append(order, key)
		return key
	}

	for _, n := range nodes {
		if n == nil || len(n.Outbound) == 0 {
			continue
		}
		path := []*ParsedNode{n}
		for _, hop := range n.Chain {
			if hop != nil && len(hop.Outbound) > 0 {
				path = append(path, hop)
			}
		}
		// Ключ звена включает ключ следующего: одинаковый хоп с другим
		// продолжением цепочки (массив конфигов) — другой узел, иначе detour
		// первого молча переписал бы второй.
		keys := make([]string, len(path))
		raws := make([]json.RawMessage, len(path))
		errs := make([]error, len(path))
		for i := len(path) - 1; i >= 0; i-- {
			key, raw, err := keyOf(path[i])
			if err != nil {
				key = fmt.Sprintf("\x01%p", path[i])
			}
			if i+1 < len(path) {
				key += "\x00>" + keys[i+1]
			}
			keys[i], raws[i], errs[i] = key, raw, err
		}
		for i, p := range path {
			add(p, keys[i], raws[i], errs[i])
		}
		for i := 0; i+1 < len(keys); i++ {
			byKey[keys[i]].detour = keys[i+1]
		}
	}

	var dropped []subscription.DroppedLink
	for _, key := range order {
		e := byKey[key]
		if e.want.tag == "" {
			continue
		}
		var body map[string]interface{}
		if e.mat != nil {
			_ = json.Unmarshal(e.mat.Body, &body)
		}
		target := byTag[e.want]
		if e.err == nil && (target == "" || target == key || !takesHandshakeDetour(body)) {
			dropped = append(dropped, subscription.DroppedLink{Tag: e.tag, Field: buildHandshakeDetourField, Target: e.want.tag})
			continue
		}
		e.handshake = target
	}

	// Годность: узел ложится, если материализовался сам и ложится тот, через
	// кого он звонит. Цепочки конечны (парсер режет кольца), глубина ≤ 8.
	var usable func(key string, depth int) error
	usable = func(key string, depth int) error {
		e := byKey[key]
		if e.err != nil {
			return e.err
		}
		if e.detour == "" {
			return nil
		}
		if depth > 16 {
			return usererr.Userf("detour chain too deep")
		}
		if why := usable(e.detour, depth+1); why != nil {
			return usererr.Userf("detour %q not added: %s", byKey[e.detour].tag, why)
		}
		return nil
	}

	// Узел, чей помощник не лёг, не ложится тоже, и так по цепочке таких ссылок;
	// кольцо из них разберёт сборка, поэтому обход не рекурсивный.
	for changed := true; changed; {
		changed = false
		for _, key := range order {
			e := byKey[key]
			if e.err != nil || e.handshake == "" {
				continue
			}
			if why := usable(e.handshake, 0); why != nil {
				e.err = usererr.Userf("handshake_detour %q not added: %s", byKey[e.handshake].tag, why)
				changed = true
			}
		}
	}

	var out []PastedSingboxNode
	var skipped []PastedSingboxSkip
	for _, key := range order {
		e := byKey[key]
		if why := usable(key, 0); why != nil {
			skipped = append(skipped, PastedSingboxSkip{Tag: e.tag, Reason: why.Error(), Err: why})
			continue
		}
		pn := PastedSingboxNode{Tag: e.tag, Material: e.mat}
		if e.detour != "" {
			pn.Detour = byKey[e.detour].tag
		}
		if e.handshake != "" {
			pn.Handshake = byKey[e.handshake].tag
		}
		out = append(out, pn)
	}
	return out, skipped, dropped
}

// PastedDetourLink — ссылка (detour или handshake_detour) узла вставки после того, как контейнер
// уникализировал теги: `finalTag` — тег вставки → тег, под которым узел лёг.
// folderID — id папки, куда легла вставка ("" — корень).
func PastedDetourLink(detour string, finalTag map[string]string, folderID string) *state.NodeLink {
	if detour == "" {
		return nil
	}
	tag, ok := finalTag[detour]
	if !ok || tag == "" {
		tag = detour
	}
	return &state.NodeLink{FolderID: folderID, Tag: tag}
}
