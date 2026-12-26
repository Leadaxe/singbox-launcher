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
}

// PastedSingboxSkip — узел документа, который не ляжет, и причина.
type PastedSingboxSkip struct {
	Tag    string
	Reason string
	Err    error // та же причина: окно переводит её само
}

// MaterializePastedSingboxNodes — узлы верхнего уровня разбора и их цепочки →
// плоский список узлов вставки.
//
//   - Хоп, на который смотрят два владельца, ложится ОДИН раз (одно
//     устройство tailnet, а не два). Совпадение — по тегу, телу и остатку
//     цепочки: тот же тег с другим телом или другим продолжением (массив
//     конфигов) получает тег `X-2`.
//   - Fail-closed: хоп, который не материализовался, не ложится, и вместе с
//     ним все, кто дозванивается через него, — владелец не уходит напрямую
//     вместо хопа.
//
// Порядок: владелец, следом его новые хопы — как у релеев подписки.
func MaterializePastedSingboxNodes(nodes []*ParsedNode) ([]PastedSingboxNode, []PastedSingboxSkip) {
	type entry struct {
		tag    string
		mat    *ServerNodeMaterial
		err    error
		detour string // ключ следующего узла цепочки
	}
	byKey := make(map[string]*entry)
	idCounts := make(map[string]int)
	var order []string

	keyOf := func(n *ParsedNode) (string, json.RawMessage, error) {
		body := make(map[string]interface{}, len(n.Outbound))
		for k, v := range n.Outbound {
			if k == "tag" || k == buildDetourField {
				continue
			}
			body[k] = v
		}
		raw, err := json.Marshal(body)
		if err != nil {
			return "", nil, err
		}
		return strings.TrimSpace(n.Tag) + "\x00" + string(raw), raw, nil
	}
	add := func(n *ParsedNode, key string, raw json.RawMessage, err error) string {
		if _, seen := byKey[key]; seen {
			return key
		}
		e := &entry{tag: subscription.MakeIdentityUnique(strings.TrimSpace(n.Tag), idCounts)}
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
		out = append(out, pn)
	}
	return out, skipped
}

// PastedDetourLink — ссылка detour узла вставки после того, как контейнер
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
