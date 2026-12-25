// File aichat_endpoints.go — /aichat/*: управление AI-чатом без окна (SPEC 223),
// для проверки на втором экземпляре. Группа отдаётся только слушателем: в
// Handler и HelpRoutes её нет, помощнице она не показывается и не исполняется.
// Токен устройства, промокод и ключ своей модели не возвращаются.
package debugapi

import (
	"net/http"

	"singbox-launcher/core/aichat"
)

// EnableAIChat turns the /aichat/* group on. Call before Start.
func (s *Server) EnableAIChat(chat *aichat.Controller) {
	h := aiChatHandlers{chat: chat}
	s.chatEndpoints = []apiEndpoint{
		{"GET", "/aichat/state", ClassRead, true, "AI chat: activation and the conversation on the screen: busy, status, entries with their ids and card states; chat — its number in /aichat/chats, read_only — why it cannot be continued: old (30 days), gone (the server does not know it), code (begun with another code), broken (its file cannot be read); state — open or finished; an entry of the kind message is of the L×Box team: from, at, text, button; letter — it was written into a conversation this computer has no more, started and about tell which", h.state},
		{"GET", "/aichat/chats", ClassRead, true, "The conversations of this computer, the newest first: id, title, last, on_screen, unseen, busy, waits (a card waits for a decision), read_only, state (open or finished), can_finish, compress_block (why it cannot be compressed now: read_only, busy, card, unsent, short; empty — it can), compressing, wrote (team or assistant: there is an unseen message of the L×Box team in this name)", h.chats},
		{"POST", "/aichat/chats", ClassDangerous, true, "{\"action\": open|compress|finish|delete, \"id\"}: open puts the conversation on the screen, the other actions of /aichat are about it; the previous one goes on in the background; compress — the assistant reads a summary in place of the earlier messages, the conversation here stays whole; it may take minutes, see compressing, /aichat/stop drops it; finish — the server counts it as finished, a new message opens it again; delete erases it here, a change that has begun is finished and checked", h.chats},
		{"POST", "/aichat/activate", ClassChange, true, "Activate a promo code: {\"code\"}", h.activate},
		{"GET", "/aichat/own-model", ClassRead, true, "The screen of the own model: the services, the service and address in the form, the models by level (default_models — they are those of the service), the last outcome of every model; has_key in place of the key", h.ownModel},
		{"POST", "/aichat/own-model", ClassDangerous, true, "The own model: {\"action\": connect|save|level|on|off|delete|list, \"service\"?: google|custom, \"address\"?, \"key\"?, \"level\"?, \"models\"?: {\"low\": [], \"medium\": [], \"high\": []}, \"default_models\"?, \"via_server\"?}; via_server — go through the L×Box server: it asks the service itself and gets the key, only where server_name is not empty; a key belongs to its service and the origin of its address: with another one the saved key of that place is used or none; list asks the service for its models; delete erases the key of the service and address, without them that of the connected model; the key is not returned", h.ownModel},
		{"POST", "/aichat/check", ClassChange, true, "Check connection: the chat server and, with {\"model\": true}, every model of the own service as saved; each takes a request of its key", h.check},
		{"POST", "/aichat/message", ClassChange, true, "Send a message: {\"text\"}; the answer appears in /aichat/state", h.message},
		{"POST", "/aichat/decision", ClassDangerous, true, "Decide on an entry: {\"id\", \"action\": approve|disable|decline|report|good|bad, \"note\"?}", h.decision},
		{"POST", "/aichat/stop", ClassChange, true, "Stop the assistant: the button Stop; the call that runs is finished, nothing is undone, the server learns of it with the next message", h.stop},
		{"POST", "/aichat/undo", ClassDangerous, true, "Undo the changes of the assistant: {\"what\": all|step}; the end is in /aichat/state (phase)", h.undo},
		{"POST", "/aichat/new", ClassChange, true, "Start a new conversation; the current one stays in /aichat/chats", h.newConversation},
		{"GET", "/aichat/lxbox", ClassRead, true, "The L×Box chat, there without the AI chat too: lines (news; user — of the person: sent, sending, can_retry, error, note — the server has rewritten it; message — people of L×Box: letter, started, about — which conversation it is about), agreed, closed (off — messages are not accepted now, muted — not from this computer), unseen", h.lxbox},
		{"POST", "/aichat/lxbox", ClassDangerous, true, "Writes to a person: {\"action\": open|check|agree|send|retry|stop|seen, \"text\"?}: check — may one write (200 or 409), agree — the consent, send — a message of up to 2000 characters, only after agree; its fate is in the lines; retry — send again what was not sent; stop — stop the correspondence; seen — everything is read", h.lxbox},
		{"POST", "/aichat/off", ClassDangerous, true, "Turn the chat off: the code is freed, all the conversations are erased here, the L×Box chat stays", h.off},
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

// chats — список разговоров; открыть, закончить и удалить один из них.
func (h aiChatHandlers) chats(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		h.chat.Load()
		writeJSON(w, http.StatusOK, map[string]any{"chats": h.chat.Chats()})
		return
	}
	var req struct {
		Action string `json:"action"`
		ID     string `json:"id"`
	}
	if !h.post(w, r, &req) {
		return
	}
	switch req.Action {
	case "open":
		h.done(w, h.chat.OpenChat(req.ID), "no such conversation, see /aichat/chats")
	case "compress":
		why := h.chat.CompressChat(req.ID)
		h.done(w, why == "", "it cannot be compressed now: "+string(why))
	case "finish":
		h.done(w, h.chat.FinishChat(req.ID), "no such conversation or it cannot be finished now, see can_finish in /aichat/chats")
	case "delete":
		h.done(w, h.chat.DeleteChat(req.ID), "no such conversation, see /aichat/chats")
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "action must be open, compress, finish or delete"})
	}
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
	h.activated(w, h.chat.Activate(req.Code))
}

func (h aiChatHandlers) activated(w http.ResponseWriter, res aichat.ActivateResult) {
	status := http.StatusOK
	switch {
	case res.Offline:
		status = http.StatusBadGateway
	case !res.OK:
		status = http.StatusConflict
	}
	writeJSON(w, status, res)
}

// ownModel — экран «Своя модель» и выбор, кто отвечает.
func (h aiChatHandlers) ownModel(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		h.chat.Load()
		writeJSON(w, http.StatusOK, h.ownForm(h.chat.OwnForm()))
		return
	}
	var req struct {
		Action   string                    `json:"action"`
		Service  string                    `json:"service"`
		Address  string                    `json:"address"`
		Key      string                    `json:"key"`
		Level    string                    `json:"level"`
		Models   map[aichat.Level][]string `json:"models"`
		Defaults bool                      `json:"default_models"`
		Via      *bool                     `json:"via_server"`
	}
	if !h.post(w, r, &req) {
		return
	}
	in, connected := h.chat.OwnForm()
	if req.Service != "" && req.Service != aichat.OwnServiceOf(req.Service).ID {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "service must be google or custom"})
		return
	}
	// Ключ берётся сохранённый для этого сервиса и адреса, а не прежний.
	if req.Service != "" || req.Address != "" {
		service := req.Service
		if service == "" {
			service = in.Service
		}
		in, connected = h.chat.OwnFormOf(service, req.Address)
		if req.Address != "" {
			in.Address = req.Address
		}
	}
	if aichat.OwnServiceOf(in.Service).Custom && in.Address != "" && aichat.CleanAddress(in.Address) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad address, an example: https://example.com/v1"})
		return
	}
	if req.Key != "" {
		in.Key = req.Key
	}
	if req.Level != "" {
		in.Level = aichat.Level(req.Level)
	}
	for _, names := range req.Models {
		for _, name := range names {
			if !aichat.GoodModelName(name) {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad name of a model: " + name})
				return
			}
		}
	}
	if req.Defaults {
		in.Models = nil
	} else if req.Models != nil {
		in.Models = req.Models
	}
	if req.Via != nil {
		in.ViaServer = *req.Via
	}
	ok, failure := true, "no own model is connected"
	switch req.Action {
	case "connect":
		h.activated(w, h.chat.ConnectOwn(in))
		return
	case "save":
		h.chat.KeepOwn(in)
	case "list":
		writeJSON(w, http.StatusOK, h.chat.ListModels(r.Context(), in))
		return
	case "level":
		if ok = connected; ok {
			h.chat.SetOwnLevel(in.Level)
		}
	case "on", "off":
		ok, failure = h.chat.SetOwnOn(req.Action == "on"), "the chosen way is not set up"
	case "delete":
		if req.Service != "" || req.Address != "" {
			ok, failure = h.chat.DeleteOwn(in), "no key is saved for this service and address, or no connection to the chat server"
		} else {
			ok, failure = h.chat.RemoveOwn(), "no connection to the chat server, nothing has changed"
		}
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "action must be connect, save, level, on, off, delete or list"})
		return
	}
	h.done(w, ok, failure)
}

// ownForm — экран «Своя модель» без ключа.
func (h aiChatHandlers) ownForm(in aichat.OwnInput, connected bool) map[string]any {
	services := []map[string]any{}
	for _, s := range aichat.OwnServices() {
		services = append(services, map[string]any{"id": s.ID, "name": s.Name, "address": s.Address, "custom": s.Custom})
	}
	models := map[aichat.Level][]string{}
	for _, l := range []aichat.Level{aichat.LevelLow, aichat.LevelMedium, aichat.LevelHigh} {
		models[l] = append([]string{}, in.Queue(l)...)
	}
	return map[string]any{
		"services": services, "service": in.Service, "name": in.Name(), "address": in.Address, "has_key": in.Key != "",
		"connected": connected, "level": in.Level, "models": models, "default_models": !in.Changed(), "checks": h.chat.OwnChecks(in),
		"via_server": in.ViaServer, "server_name": in.ServerName(),
	}
}

func (h aiChatHandlers) check(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Model bool `json:"model"`
	}
	if !h.post(w, r, &req) {
		return
	}
	var in *aichat.OwnInput
	if req.Model {
		form, _ := h.chat.OwnForm()
		if !form.Ready() {
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": "no address, key or model of the level low is saved, see /aichat/own-model"})
			return
		}
		in = &form
	}
	writeJSON(w, http.StatusOK, h.chat.CheckLink(in, func(aichat.LinkCheck) {}))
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
		ok = h.chat.Rate(req.ID, req.Action == "good")
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "action must be approve, disable, decline, report, good or bad"})
		return
	}
	h.done(w, ok, "not done: no such entry in this state, the chat is busy or the server did not answer")
}

func (h aiChatHandlers) stop(w http.ResponseWriter, r *http.Request) {
	if h.post(w, r, nil) {
		h.done(w, h.chat.Stop(), "nothing to stop, see can_stop in /aichat/state")
	}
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

// lxbox — чат «L×Box»: новости и переписка с человеком.
func (h aiChatHandlers) lxbox(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		h.chat.Load()
		writeJSON(w, http.StatusOK, h.chat.LxBox())
		return
	}
	var req struct {
		Action string `json:"action"`
		Text   string `json:"text"`
	}
	if !h.post(w, r, &req) {
		return
	}
	ok, failure := true, ""
	switch req.Action {
	case "open":
		h.chat.OpenLxBox()
	case "check":
		ok, failure = h.chat.MayWrite(), "messages are not accepted, see closed in GET /aichat/lxbox"
	case "agree":
		h.chat.AgreeToWrite()
	case "send":
		ok, failure = h.chat.WriteLetter(req.Text), "not taken: no consent, writing is closed, the text is empty or too long"
	case "retry":
		ok, failure = h.chat.RetryLetters(), "there is nothing to send again"
	case "stop":
		ok, failure = h.chat.StopLetters(), "no connection to the server or a message is on its way, nothing has changed"
	case "seen":
		h.chat.SeeLxBox()
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "action must be open, check, agree, send, retry, stop or seen"})
		return
	}
	h.done(w, ok, failure)
}

func (h aiChatHandlers) off(w http.ResponseWriter, r *http.Request) {
	if h.post(w, r, nil) {
		h.done(w, h.chat.TurnOff(), "no connection to the chat server, nothing has changed")
	}
}
