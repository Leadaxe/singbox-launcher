// File state_body_endpoints.go — содержимое сервера: PATCH /state/servers с полем
// body или raw. Сама правка — stateedit.PatchServerBody, тем же кодом, что у окна.
package debugapi

import (
	"encoding/json"
	"fmt"
	"net/http"

	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
)

func (s *Server) serverBodyPatch(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	own := []string{stateedit.BodyField, "replace_body", stateedit.RawField, "force"}
	others := append([]string{"tag", "detour", "handshake_detour"}, stateedit.ServerSettingFields...)
	fields, ok := readFields(w, r, http.MethodPatch, append(own, others...)...)
	if !ok {
		return
	}
	refuse := func(text string) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": text + ". Nothing was changed"})
	}
	if name := fieldNames(fields, others); name != "" {
		refuse("body and raw are sent without other settings: change " + name + " with another request")
		return
	}
	flag := func(name string) bool {
		if _, sent := fields[name]; !sent {
			return false
		}
		on, err := fields.Flag(name)
		if err != nil {
			refuse(name + " must be true or false")
			ok = false
		}
		return on != nil && *on
	}
	patch := stateedit.BodyPatch{Force: flag("force")}
	if !ok {
		return
	}
	if patch.Replace = flag("replace_body"); !ok {
		return
	}
	field := stateedit.BodyField
	body, hasBody := fields[stateedit.BodyField]
	raw, hasRaw := fields[stateedit.RawField]
	switch {
	case hasBody && hasRaw:
		refuse("send one of body and raw")
		return
	case hasRaw && patch.Replace:
		refuse("replace_body goes with body: raw always replaces the whole server")
		return
	case hasRaw:
		if field = stateedit.RawField; string(raw) == "null" || json.Unmarshal(raw, &patch.Raw) != nil {
			refuse("raw must be a string: a share link, the text of a .conf or .ovpn, or JSON of the server")
			return
		}
	default:
		patch.Body = body
	}
	q := r.URL.Query()
	s.changeItemField(w, s.coreChecked(acc, field), field, func(st *state.State) (change, error) {
		res, err := stateedit.PatchServerBody(st, q.Get("tag"), q.Get("folder"), patch)
		if err != nil {
			return change{}, err
		}
		out := map[string]any{"server": res.Server}
		if len(res.Warnings) > 0 {
			out["warnings"] = res.Warnings
		}
		if len(res.Removed) > 0 {
			out["removed"] = res.Removed
		}
		if res.ExtrasDropped {
			out["raw_extras_dropped"] = true
		}
		return change{out: out, summary: fmt.Sprintf("servers: %q changed: %s", res.Server.Tag, field), changed: res.Changed}, nil
	})
}
