// File diagnostics_endpoints.go — инструменты сети и ключей (POST /diagnostics/*):
// те же проверки, что на экране Diagnostics. Имена полей общие с L×Box, расчёт —
// в core/nettools. Все только читают: ни настройки, ни выбор сервера не меняются.
//
// Проваленная проверка — не ошибка запроса: ответ 200, причина в outcome и error.
package debugapi

import (
	"net/http"

	"singbox-launcher/core/nettools"
)

// keysPath — ответ этой команды в журнал не пишется, см. logMutations.
const keysPath = "/diagnostics/keys"

func (s *Server) diagnosticsEndpoints() []apiEndpoint {
	return []apiEndpoint{
		{"GET", "/diagnostics/time", ClassRead, true, "Is the clock of this computer right (?server=)", s.handleDiagTime},
		{"POST", keysPath, ClassRead, true, "Make a WireGuard key pair or a UUID: {\"kind\", \"private_key\"?}", s.handleDiagKeys},
	}
}

func (s *Server) handleDiagTime(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET required"})
		return
	}
	writeJSON(w, http.StatusOK, nettools.ClockCheck{Server: r.URL.Query().Get("server")}.Run(r.Context()))
}

// diagBody разбирает тело проверки; false — ответ уже написан.
func diagBody(w http.ResponseWriter, r *http.Request, req any) bool {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return false
	}
	if err := decodeJSONBody(r, req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return false
	}
	return true
}

// handleDiagKeys — ключи никуда не пишутся, в журнал тоже: и готовые, и присланный.
func (s *Server) handleDiagKeys(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind       string `json:"kind"`
		PrivateKey string `json:"private_key"`
	}
	if !diagBody(w, r, &req) {
		return
	}
	var keys nettools.Keys
	var err error
	switch {
	case req.Kind == nettools.KeyWireGuard && req.PrivateKey != "":
		keys.Kind = nettools.KeyWireGuard
		if keys.PublicKey, err = nettools.WireGuardPublicKey(req.PrivateKey); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
	case req.Kind == nettools.KeyWireGuard:
		keys, err = nettools.NewWireGuardKeys()
	case req.Kind == nettools.KeyUUID && req.PrivateKey == "":
		keys, err = nettools.NewUUID()
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "kind must be wireguard or uuid; private_key goes with wireguard"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, keys)
}
