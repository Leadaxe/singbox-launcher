// File state_core_check.go — правка, из-за которой ядро отвергло бы весь конфиг,
// не записывается. Общая проверка вызовов, где приходит свободное тело — DNS-серверы
// и DNS-правила, правила маршрута, цепочки, миксины, содержимое сервера, новые
// серверы, правила ссылкой, — и включения записи: негодное тело могли сохранить
// выключенным.
package debugapi

import (
	"bytes"
	"errors"
	"fmt"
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

// coreChecked — тот же доступ, где правка до записи показана ядру. Правка
// выполняется на прочитанной копии, а записывается ровно то, что проверено, — если
// файл с тех пор не менялся. field — поле запроса для отказа. У машины ядра рядом
// нет, её правка идёт как обычно.
func (s *Server) coreChecked(acc stateAccess, field string) stateAccess {
	return s.coreCheckedNodes(acc, field, ownNodes{})
}

// coreCheckedNodes — coreChecked для правки, у которой есть свои узлы.
func (s *Server) coreCheckedNodes(acc stateAccess, field string, own ownNodes) stateAccess {
	if s.editCheck == nil || !acc.local {
		return acc
	}
	load, update := acc.load, acc.update
	acc.update = func(create bool, mutate func(*state.State) error) error {
		for i := 0; i < editRetries; i++ {
			was := fileBytes(acc.path) // до чтения: запись между ними — повтор
			st, err := load()
			if err != nil {
				return err
			}
			if err := mutate(st); err != nil {
				if errors.Is(err, state.ErrUnchanged) {
					return nil
				}
				return err
			}
			verdict := s.editCheck(load, st, own.has)
			if verdict.Refusal != nil {
				return verdict.Refusal.asFieldError(field)
			}
			if len(verdict.Own) > 0 && own.rejected != nil {
				if err := own.rejected(st, verdict.Own); err != nil {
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
