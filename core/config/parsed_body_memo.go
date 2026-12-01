package config

// parsed_body_memo.go — тело разобранного узла строится один раз на разбор
// (SPEC 197, волна 2).
//
// Разбор подписки материализует тело каждого узла дважды. Первый раз —
// ради хэша дедупликации (LegacyNodeIdentityHash, до уникализации тегов),
// второй — при переводе записи в узел состояния (canonicalNodeFromEntry).
// На 6 тыс. узлов первый проход стоил ≈20% разбора.
//
// Между двумя вызовами вход может поменяться: вход узла (Source)
// проставляется после дедупа, тег уникализируется. Поэтому повтор берётся
// из памяти, только если ВСЕ входы materializeBody совпадают: схема, вход,
// авторство и полная карта узла. Карта сравнивается глубоко с её копией,
// снятой до первого вызова; reflect.DeepEqual различает и типы значений
// (float64 и int). Значение вне типов JSON-дерева (string, bool, числа, nil,
// вложенные map/[]interface{}) — без памяти: его не скопировать
// гарантированно. Любое расхождение — тело считается заново, так что
// результат тот же, что без памяти.
//
// Ключ — указатель узла. Память живёт в пределах одного
// MaterializeSubscriptionBody и очищается на выходе. Параллельный разбор
// другой подписки в худшем случае теряет свои записи, то есть просто
// считает заново.

import (
	"encoding/json"
	"reflect"
	"sync"

	"singbox-launcher/core/config/configtypes"
)

type parsedBodyMemoEntry struct {
	scheme, source string
	authored       bool
	input          map[string]interface{}
	body           json.RawMessage
	warns          []configtypes.Warning
	drop           *configtypes.Warning
}

const parsedBodyMemoMax = 20000

var parsedBodyMemo = struct {
	sync.Mutex
	m map[*configtypes.ParsedNode]*parsedBodyMemoEntry
}{m: map[*configtypes.ParsedNode]*parsedBodyMemoEntry{}}

func parsedBodyMemoGet(node *configtypes.ParsedNode, input map[string]interface{}) (*parsedBodyMemoEntry, bool) {
	parsedBodyMemo.Lock()
	e, ok := parsedBodyMemo.m[node]
	parsedBodyMemo.Unlock()
	if !ok || e.scheme != node.Scheme || e.source != node.Source || e.authored != node.Authored {
		return nil, false
	}
	if !reflect.DeepEqual(e.input, input) {
		return nil, false
	}
	return e, true
}

func parsedBodyMemoPut(node *configtypes.ParsedNode, e *parsedBodyMemoEntry) {
	parsedBodyMemo.Lock()
	if len(parsedBodyMemo.m) >= parsedBodyMemoMax {
		parsedBodyMemo.m = map[*configtypes.ParsedNode]*parsedBodyMemoEntry{}
	}
	parsedBodyMemo.m[node] = e
	parsedBodyMemo.Unlock()
}

func parsedBodyMemoReset() {
	parsedBodyMemo.Lock()
	parsedBodyMemo.m = map[*configtypes.ParsedNode]*parsedBodyMemoEntry{}
	parsedBodyMemo.Unlock()
}

// copyJSONTree — глубокая копия дерева значений JSON; ok=false, если
// встретился тип вне JSON-дерева.
func copyJSONTree(v interface{}) (interface{}, bool) {
	switch x := v.(type) {
	case nil, string, bool, float64, float32, int, int64, int32, uint, uint64, uint32, json.Number:
		return x, true
	case map[string]interface{}:
		out := make(map[string]interface{}, len(x))
		for k, child := range x {
			c, ok := copyJSONTree(child)
			if !ok {
				return nil, false
			}
			out[k] = c
		}
		return out, true
	case []interface{}:
		out := make([]interface{}, len(x))
		for i, child := range x {
			c, ok := copyJSONTree(child)
			if !ok {
				return nil, false
			}
			out[i] = c
		}
		return out, true
	}
	return nil, false
}
