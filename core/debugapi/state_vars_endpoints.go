// File state_vars_endpoints.go — переменные шаблона: поля вкладок Settings,
// Target и DNS Конфигуратора. Смысл правки и чтения — core/stateedit/vars.go.
package debugapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/template"
)

// varsTarget — цель состояния, как её видит окно: у машины id и платформа — из
// записи о ней, а платформа, выбранная в её профиле, важнее.
func (s *Server) varsTarget(acc stateAccess, st *state.State) template.TargetSpec {
	target := build.TargetSpecFromState(st)
	if acc.owner == "" {
		return target
	}
	chosen := target.IsRemote()
	if s.remote != nil {
		if d, ok, err := s.remote.Registry.Get(acc.owner); err == nil && ok {
			machine := d.Target()
			if !chosen || strings.TrimSpace(st.TargetPlatform) == "" {
				target.GOOS = machine.GOOS
			}
			if !chosen || strings.TrimSpace(st.TargetArch) == "" {
				target.GOARCH = machine.GOARCH
			}
		}
	}
	target.Target, target.MachineID = template.TargetRemote, acc.owner
	return target
}

func (s *Server) varsEditor(acc stateAccess, st *state.State, td *template.TemplateData) *stateedit.VarsEditor {
	return stateedit.NewVarsEditor(st, td, s.recordVarDeclsFor(st), s.varsTarget(acc, st))
}

// varsTemplate — шаблон, без которого полей нет; nil — отказ уже написан.
func (s *Server) varsTemplate(w http.ResponseWriter) *template.TemplateData {
	td, err := s.facade.LoadTemplate()
	if err == nil && td == nil {
		err = errors.New("no template")
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "the template with the settings cannot be read: " + err.Error()})
		return nil
	}
	return td
}

func (s *Server) varsGet(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	st, ok := readState(w, r, acc)
	if !ok {
		return
	}
	td := s.varsTemplate(w)
	if td == nil {
		return
	}
	editor := s.varsEditor(acc, st, td)
	if name := r.URL.Query().Get("name"); name != "" {
		view, err := editor.Get(name)
		if err != nil {
			writeStateEditError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"var": view})
		return
	}
	list, warning := editor.List()
	out := map[string]any{"vars": list}
	if warning != "" {
		out["warning"] = warning
	}
	writeJSON(w, http.StatusOK, out)
}

// readVarsBody — тело PATCH /state/vars: имя → строка или null. false — ответ 400
// уже написан.
func readVarsBody(w http.ResponseWriter, r *http.Request) (map[string]*string, bool) {
	var req struct {
		Vars map[string]json.RawMessage `json:"vars"`
	}
	err := decodeJSONBody(r, &req)
	if err == nil && len(req.Vars) == 0 {
		err = errors.New(`send {"vars": {"<name>": "<value>"}}, null for the default`)
	}
	out := make(map[string]*string, len(req.Vars))
	for name, raw := range req.Vars {
		var value *string
		if e := json.Unmarshal(raw, &value); e != nil && err == nil {
			err = fmt.Errorf(`vars.%s: values are strings, numbers and switches too: "9000", "true"; a list is one string with a line per item`, name)
		}
		out[name] = value
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return nil, false
	}
	return out, true
}

func (s *Server) varsPatch(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	patch, ok := readVarsBody(w, r)
	if !ok {
		return
	}
	td := s.varsTemplate(w)
	if td == nil {
		return
	}
	field := stateedit.VarsField
	if len(patch) == 1 {
		for name := range patch {
			field += "." + name
		}
	}
	s.changeItem(w, s.coreChecked(acc, field), func(st *state.State) (change, error) {
		res, err := s.varsEditor(acc, st, td).Patch(patch)
		if err != nil {
			return change{}, err
		}
		out, saved := map[string]any{"vars": res.Vars}, func() {}
		// Ядро этого компьютера: у чужой машины свои процесс и файлы.
		if res.TunOff && acc.local {
			if why := s.facade.TunOffRefusal(); why != "" {
				return change{}, &stateedit.FieldError{Field: stateedit.VarsField + ".tun", Msg: why}
			}
			saved = func() {
				if err := s.facade.RemoveTunLeftovers(res.Experimental); err != nil {
					out["cleanup_error"] = err.Error()
				}
			}
		}
		if len(res.AlsoChanged) > 0 {
			out["also_changed"] = res.AlsoChanged
		}
		if len(res.NowEnabled) > 0 {
			out["now_enabled"] = res.NowEnabled
		}
		if len(res.NowDisabled) > 0 {
			out["now_disabled"] = res.NowDisabled
		}
		if res.Warning != "" {
			out["warning"] = res.Warning
		}
		return change{out: out, summary: "vars: " + strings.Join(res.Names, ", ") + " changed", changed: res.Changed, saved: saved}, nil
	})
}
