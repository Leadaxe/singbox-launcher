// File aichat_endpoints.go — /aichat/*: управление AI-чатом без окна (SPEC 223),
// для проверки на втором экземпляре. Группа отдаётся только слушателем: в
// Handler и HelpRoutes её нет, помощнице она не показывается и не исполняется.
// Токен устройства и промокод не возвращаются.
package debugapi

import (
	"net/http"

	"singbox-launcher/core/aichat"
)

// EnableAIChat turns the /aichat/* group on. Call before Start.
func (s *Server) EnableAIChat(chat *aichat.Controller) {
	h := aiChatHandlers{chat: chat}
	s.chatEndpoints = []apiEndpoint{
		{"GET", "/aichat/state", ClassRead, true, "AI chat: activation, busy, status, entries with their ids and card states", h.state},
		{"POST", "/aichat/activate", ClassChange, true, "Activate a promo code: {\"code\"}", h.activate},
		{"POST", "/aichat/message", ClassChange, true, "Send a message: {\"text\"}; the answer appears in /aichat/state", h.message},
		{"POST", "/aichat/decision", ClassDangerous, true, "Decide on an entry: {\"id\", \"action\": approve|disable|decline|report|good|bad, \"note\"?}", h.decision},
		{"POST", "/aichat/undo", ClassDangerous, true, "Undo the changes of the assistant: {\"what\": all|step}; the end is in /aichat/state (phase)", h.undo},
		{"POST", "/aichat/new", ClassDangerous, true, "Start a new conversation; the current one is erased here", h.newConversation},
		{"POST", "/aichat/off", ClassDangerous, true, "Turn the chat off: the code is freed, the conversation is erased here", h.off},
	}
}

type aiChatHandlers struct{ chat *aichat.Controller }

func (h aiChatHandlers) state(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET required"})
		return
	}
	h.chat.Load()
	writeJSON(w, http.StatusOK, h.chat.View())
}

// post reads the body of a POST into req; false — the answer is written.
func (h aiChatHandlers) post(w http.ResponseWriter, r *http.Request, req any) bool {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return false
	}
	if req != nil {
		if err := decodeJSONBody(r, req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
			return false
		}
	}
	// Что делает открытие окна: разговор с диска и свежий адрес сервера.
	h.chat.Open()
	return true
}

func (h aiChatHandlers) done(w http.ResponseWriter, ok bool, failure string) {
	if !ok {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": failure})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h aiChatHandlers) activate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if !h.post(w, r, &req) {
		return
	}
	res := h.chat.Activate(req.Code)
	status := http.StatusOK
	switch {
	case res.Offline:
		status = http.StatusBadGateway
	case !res.OK:
		status = http.StatusConflict
	}
	writeJSON(w, status, res)
}

func (h aiChatHandlers) message(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if !h.post(w, r, &req) {
		return
	}
	h.done(w, h.chat.Send(req.Text), "the chat does not take a message now, see can_write in /aichat/state")
}

func (h aiChatHandlers) decision(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID     int64  `json:"id"`
		Action string `json:"action"`
		Note   string `json:"note"`
	}
	if !h.post(w, r, &req) {
		return
	}
	ok := false
	switch req.Action {
	case "approve":
		ok = h.chat.Approve(req.ID)
	case "disable":
		ok = h.chat.Disable(req.ID)
	case "decline":
		ok = h.chat.Decline(req.ID)
	case "report":
		ok = h.chat.Report(req.ID)
	case "good", "bad":
		ok = h.chat.Rate(req.ID, req.Action == "good", req.Note)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "action must be approve, disable, decline, report, good or bad"})
		return
	}
	h.done(w, ok, "not done: no such entry in this state, the chat is busy or the server did not answer")
}

// undo — кнопки Undo all и Undo changes.
func (h aiChatHandlers) undo(w http.ResponseWriter, r *http.Request) {
	var req struct {
		What string `json:"what"`
	}
	if !h.post(w, r, &req) {
		return
	}
	ok := false
	switch req.What {
	case "all":
		ok = h.chat.UndoAll()
	case "step":
		ok = h.chat.UndoStep()
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "what must be all or step"})
		return
	}
	h.done(w, ok, "nothing to undo or the chat is busy, see can_undo in /aichat/state")
}

func (h aiChatHandlers) newConversation(w http.ResponseWriter, r *http.Request) {
	if h.post(w, r, nil) {
		h.done(w, h.chat.NewConversation(), "calls are running")
	}
}

func (h aiChatHandlers) off(w http.ResponseWriter, r *http.Request) {
	if h.post(w, r, nil) {
		h.done(w, h.chat.TurnOff(), "no connection to the chat server, nothing has changed")
	}
}
