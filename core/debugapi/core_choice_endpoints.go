package debugapi

import "net/http"

// CoreChoiceAPI — выбор ядра этого компьютера (строка Core вкладки Local): core
// отдаёт его замыканиями, этот пакет core не импортирует.
type CoreChoiceAPI struct {
	State func() CoreChoice
	// Install ставит закреплённое ядро линии и возвращается сразу. busy — ядро
	// уже скачивается, иначе ошибка значит «такой линии нет».
	Install func(version string) (busy bool, err error)
}

// CoreChoice — ответ GET /settings/core.
type CoreChoice struct {
	Version         string            `json:"version"`   // выбранная линия: 1.14 | 1.15
	Installed       *string           `json:"installed"` // null — ядра нет
	Available       map[string]string `json:"available"` // линия → версия, которую ставит лаунчер
	Default         string            `json:"default"`
	Preview         string            `json:"preview"`
	UpdateAvailable bool              `json:"update_available"`
	Install         CoreInstall       `json:"install"`
}

// CoreInstall — ход установки ядра; error — почему сорвалась последняя.
type CoreInstall struct {
	Running  bool    `json:"running"`
	Version  string  `json:"version,omitempty"`
	Progress int     `json:"progress"`
	Error    *string `json:"error"`
}

// EnableCoreChoice подключает GET и PATCH /settings/core.
func (s *Server) EnableCoreChoice(api CoreChoiceAPI) { s.coreChoice = &api }

func (s *Server) handleSettingsCore(w http.ResponseWriter, r *http.Request) {
	if s.coreChoice == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "the core cannot be chosen in this launcher"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.coreChoice.State())
	case http.MethodPatch:
		var req struct {
			Version *string `json:"version"`
		}
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
			return
		}
		if req.Version == nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing 'version' field"})
			return
		}
		busy, err := s.coreChoice.Install(*req.Version)
		switch {
		case busy:
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		case err != nil:
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		default:
			writeJSON(w, http.StatusAccepted, s.coreChoice.State())
		}
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET or PATCH required"})
	}
}
