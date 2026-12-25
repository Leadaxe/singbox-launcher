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

func (s *Server) diagnosticsEndpoints() []apiEndpoint {
	return []apiEndpoint{
		{"GET", "/diagnostics/time", ClassRead, true, "Is the clock of this computer right (?server=)", s.handleDiagTime},
	}
}

func (s *Server) handleDiagTime(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET required"})
		return
	}
	writeJSON(w, http.StatusOK, nettools.ClockCheck{Server: r.URL.Query().Get("server")}.Run(r.Context()))
}
