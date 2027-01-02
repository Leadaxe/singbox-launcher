// File state_server_endpoints.go — настройки одного сервера: флаги записи, выход
// Tailscale, сертификат OpenConnect.
package debugapi

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"strings"

	"singbox-launcher/core/certpin"
	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
)

func isDetourField(name string) bool { return name == "detour" || name == "handshake_detour" }

// onlyDetour — в теле только detour или handshake_detour: их ставит прежний ход
// PATCH /state/servers. Тело остаётся непрочитанным для обработчика.
func onlyDetour(r *http.Request) bool {
	if r.Body == nil {
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if err != nil {
		return false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) == 0 {
		return false
	}
	for name := range fields {
		if !isDetourField(name) {
			return false
		}
	}
	return true
}

// serverGet — GET /state/servers?tag=&folder=: один сервер, его место в конфиге
// и запись.
func (s *Server) serverGet(w http.ResponseWriter, r *http.Request, st *state.State, rows []stateedit.NodeState, stale any) {
	q := r.URL.Query()
	view, record, err := stateedit.GetNode(st, state.SourceKindServer, q.Get("tag"), q.Get("folder"))
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	out := map[string]any{"server": placedNode{view, takePlace(rows, view.ServerView)}, "record": record, "config_stale": stale}
	if editable := stateedit.NodeEditable(st, q.Get("tag"), q.Get("folder")); editable != nil {
		out["editable"] = editable
	}
	writeJSON(w, http.StatusOK, out)
}

func stringsOf(v any) []string {
	list, _ := v.([]string)
	return list
}

func fieldNames(fields stateedit.Fields, allowed []string) string {
	names := make([]string, 0, len(fields))
	for _, name := range allowed {
		if _, ok := fields[name]; ok {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

func (s *Server) serverSettingsPatch(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	allowed := append([]string{"tag", "detour", "handshake_detour"}, stateedit.ServerSettingFields...)
	fields, ok := readFields(w, r, http.MethodPatch, allowed...)
	if !ok {
		return
	}
	for name := range fields {
		if isDetourField(name) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": name + " is sent alone: change the other settings with another request. Nothing was changed"})
			return
		}
	}
	q := r.URL.Query()
	s.changeItem(w, s.coreChecked(acc, onlyField(fields)), func(st *state.State) (change, error) {
		server, changed, err := stateedit.PatchServerSettings(st, q.Get("tag"), q.Get("folder"), fields)
		if err != nil {
			return change{}, err
		}
		out := map[string]any{"server": server}
		if _, sent := fields["warp_profile"]; sent {
			if why := stateedit.WarpProfileWarning(st, q.Get("tag"), q.Get("folder")); why != "" {
				out["warnings"] = []string{why}
			}
		}
		if _, sent := fields[config.HandshakeModeField]; sent {
			if why := stateedit.HandshakeModeWarning(st, q.Get("tag"), q.Get("folder")); why != "" {
				out["warnings"] = append(stringsOf(out["warnings"]), why)
			}
		}
		if _, sent := fields["direct_via_detour"]; sent {
			if why := stateedit.DirectDetourWarning(st, q.Get("tag"), q.Get("folder")); why != "" {
				out["warnings"] = append(stringsOf(out["warnings"]), why)
			}
		}
		return change{out: out, summary: fmt.Sprintf("servers: %q changed: %s", server.Tag, fieldNames(fields, allowed)), changed: changed}, nil
	})
}

// certificatePatch — PATCH /state/servers/certificate: одно из исправлений окна
// узла OpenConnect.
func (s *Server) certificatePatch(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	fields, ok := readFields(w, r, http.MethodPatch, "trust_pem", "pin", "server_name", "insecure")
	if !ok {
		return
	}
	fix, err := certificateFix(fields)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	q := r.URL.Query()
	s.changeItem(w, s.coreChecked(acc, onlyField(fields)), func(st *state.State) (change, error) {
		server, changed, err := stateedit.FixCertificate(st, q.Get("tag"), q.Get("folder"), fix)
		if err != nil {
			return change{}, err
		}
		return change{out: map[string]any{"server": server}, summary: fmt.Sprintf("servers: %q certificate: %s", server.Tag, fieldNames(fields, []string{"trust_pem", "pin", "server_name", "insecure"})), changed: changed}, nil
	})
}

func certificateFix(fields stateedit.Fields) (stateedit.TLSFix, error) {
	var fix stateedit.TLSFix
	if len(fields) != 1 {
		return fix, fmt.Errorf("send exactly one of trust_pem, pin, server_name, insecure")
	}
	if raw, ok := fields["insecure"]; ok {
		if string(bytes.TrimSpace(raw)) != "true" {
			return fix, fmt.Errorf("insecure takes only true; the checks come back with pin or a changed server record")
		}
		fix.Insecure = true
		return fix, nil
	}
	for name := range fields {
		value, err := fields.Text(name)
		if err != nil {
			return fix, err
		}
		if value == "" {
			return fix, fmt.Errorf("%s must not be empty", name)
		}
		switch name {
		case "server_name":
			fix.ServerName = value
		case "pin":
			if sum, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, "pin-sha256:")); err != nil || len(sum) != 32 {
				return fix, fmt.Errorf("pin must be pin-sha256:<base64 of the SHA-256 of the public key of the certificate>")
			}
			fix.Pin = "pin-sha256:" + strings.TrimPrefix(value, "pin-sha256:")
		case "trust_pem":
			block, _ := pem.Decode([]byte(value))
			if block == nil {
				return fix, fmt.Errorf("trust_pem must be one certificate in PEM: -----BEGIN CERTIFICATE-----…")
			}
			cert, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				return fix, fmt.Errorf("trust_pem is not a certificate: %w", err)
			}
			fix.TrustPEM = certpin.PEMLines(cert)
		}
	}
	return fix, nil
}
