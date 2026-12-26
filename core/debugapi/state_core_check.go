// File state_core_check.go — правка, из-за которой ядро отвергло бы весь конфиг,
// не записывается.
//
// Проверка стоит в самом доступе к настройкам этого компьютера (localStateAccess),
// а не в вызовах: любая новая команда, которая пишет через него, получает её сама.
// Без проверки — только удаление и строки coreCheckExempt.
package debugapi

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"os"

	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
)

// EditRefusal — чем правка негодна ядру.
type EditRefusal struct {
	// Node — сервер или цепочка, которых ядро не приняло; "" — не они.
	Node string
	// Reason — слова ядра.
	Reason string
}

// RejectedNode — узел, который ядро не приняло.
type RejectedNode struct {
	Link   state.NodeLink
	Reason string
}

// EditVerdict — ответ ядра о правке; нулевое значение — сохранять.
type EditVerdict struct {
	Refusal *EditRefusal
	// Own — отвергнутые узлы из тех, что правка приносит сама.
	Own []RejectedNode
}

// EditCheck — отвергло бы ядро этого компьютера конфиг из after, приняв конфиг из
// before. own — свои узлы правки, nil — таких нет. Работает без блокировки файла:
// собирает конфиг и ждёт ядро.
type EditCheck func(before func() (*state.State, error), after *state.State, own func(state.NodeLink) bool) EditVerdict

// ownNodes — узлы, которые правка добавляет или включает сразу многими: негодный
// из них не отменяет остальных.
type ownNodes struct {
	has func(l state.NodeLink) bool
	// rejected получает негодные до записи и вправе менять состояние.
	rejected func(st *state.State, list []RejectedNode) error
}

// EnableEditCheck подключает проверку: сборку и ядро этот пакет не знает.
func (s *Server) EnableEditCheck(check EditCheck) { s.editCheck = check }

// editRetries — сколько раз правка повторяется, если настройки за время проверки
// записал кто-то ещё.
const editRetries = 3

// coreCheckExempt — изменяющие вызовы без проверки ядром и почему. Удаления сюда не
// пишутся: они все без неё — удалить негодную запись можно всегда.
var coreCheckExempt = map[string]string{
	"POST /state/rules/move":         onlyOrder,
	"POST /state/dns/rules/move":     onlyOrder,
	"POST /state/folders/reorder":    onlyOrder,
	"POST /state/sources/reorder":    onlyOrder,
	"POST /state/directions/reorder": onlyOrder,
	"POST /state/mixins/reorder":     onlyOrder,

	"POST /state/saved/load": allReplaced,
	"POST /state/new":        allReplaced,
	"POST /state/copy-from":  allReplaced,
	"POST /backup/import":    allReplaced,

	"POST /state/saved":                 "writes a copy next to the settings, the settings stay",
	"POST /state/rules/import/preview":  "writes nothing",
	"POST /state/rules/update-sets":     "downloads files, the settings stay",
	"POST /state/dns/cache/clear":       "the cache of the running core, the settings stay",
	"POST /state/subscriptions/refresh": "the nodes come from the provider: the build switches off the ones the core rejects, the others work",
	"PATCH /state/log-level":            "one of a closed list of levels",
}

const (
	onlyOrder = "only the order changes"
	// allReplaced — решение: человек называет готовый набор целиком, и отказ не
	// пустил бы его к собственным настройкам, когда сменилось ядро. Негодные серверы
	// выключит сборка, об остальном скажет config_rebuild_error.
	allReplaced = "a whole ready set is brought in, not an edit: the answer tells about the build, and the previous settings can be saved with the same call"
)

// coreCheck — проверка ядром одной команды; поля ставит её обработчик до правки.
type coreCheck struct {
	// field — поле запроса для отказа; "" — не названо.
	field string
	own   ownNodes
}

// coreChecked называет поле запроса, к которому относится отказ ядра.
func (s *Server) coreChecked(acc stateAccess, field string) stateAccess {
	return s.coreCheckedNodes(acc, field, ownNodes{})
}

// coreCheckedNodes — coreChecked для правки, у которой есть свои узлы.
func (s *Server) coreCheckedNodes(acc stateAccess, field string, own ownNodes) stateAccess {
	if acc.check != nil {
		*acc.check = coreCheck{field: field, own: own}
	}
	return acc
}

// withoutCoreCheck — доступ для правки, которая сделать конфиг негодным не может;
// причина — у вызывающего.
func (s *Server) withoutCoreCheck(acc stateAccess) stateAccess {
	if acc.unchecked != nil {
		acc.update = acc.unchecked
	}
	return acc
}

// checkByCore включает проверку для команды r. Правка выполняется на прочитанной
// копии, а записывается ровно то, что проверено, — если файл с тех пор не менялся.
func (s *Server) checkByCore(acc stateAccess, r *http.Request) stateAccess {
	if s.editCheck == nil || r.Method == http.MethodGet || r.Method == http.MethodDelete || coreCheckExempt[r.Method+" "+r.URL.Path] != "" {
		return acc
	}
	check := &coreCheck{}
	load, update := acc.load, acc.update
	acc.check, acc.unchecked = check, update
	acc.update = func(create bool, mutate func(*state.State) error) error {
		for i := 0; i < editRetries; i++ {
			was := fileBytes(acc.path) // до чтения: запись между ними — повтор
			st, err := load()
			if create && errors.Is(err, state.ErrNotFound) {
				return update(create, mutate) // сверять не с чем: настроек ещё нет
			}
			if err != nil {
				return err
			}
			if err := mutate(st); err != nil {
				if errors.Is(err, state.ErrUnchanged) {
					return nil
				}
				return err
			}
			verdict := s.editCheck(load, st, check.own.has)
			if verdict.Refusal != nil {
				return verdict.Refusal.asFieldError(check.field)
			}
			if len(verdict.Own) > 0 && check.own.rejected != nil {
				if err := check.own.rejected(st, verdict.Own); err != nil {
					if errors.Is(err, state.ErrUnchanged) {
						return nil
					}
					return err
				}
			}
			moved := false
			err = update(create, func(cur *state.State) error {
				if moved = !bytes.Equal(was, fileBytes(acc.path)); moved {
					return state.ErrUnchanged
				}
				*cur = *st
				return nil
			})
			if err != nil || !moved {
				return err
			}
		}
		return &stateedit.ConflictError{Msg: "the settings are being changed by something else right now: repeat the request. Nothing was changed"}
	}
	return acc
}

// onlyField — единственное присланное поле; прислано несколько — "".
func onlyField(fields stateedit.Fields) string {
	if len(fields) != 1 {
		return ""
	}
	for name := range fields {
		return name
	}
	return ""
}

// fileBytes — содержимое файла; нет или не читается — nil.
func fileBytes(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return data
}

func (r *EditRefusal) asFieldError(field string) error {
	why := r.Reason
	if r.Node != "" {
		why = fmt.Sprintf("%q: %s", r.Node, why)
	}
	return &stateedit.FieldError{Field: field, Msg: "the core does not accept the config with this change: " + why + ". Nothing was changed"}
}
