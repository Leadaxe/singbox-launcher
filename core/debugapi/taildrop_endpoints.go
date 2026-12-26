// File taildrop_endpoints.go — Taildrop узла Tailscale: устройства tailnet,
// которым можно послать, и отправка файла или текста, как Send file… и Send
// text… окна узла. Ядро — своё (служба) или машины. Имена файлов и устройств,
// текст и ссылки в журнал не пишутся.
package debugapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"singbox-launcher/core/services"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/paths"
)

// taildropTextTimeout — срок отправки текста, как у окна Send text.
const taildropTextTimeout = 30 * time.Second

func (s *Server) taildropEndpoints() []apiEndpoint {
	return []apiEndpoint{
		{"GET", "/taildrop/devices", ClassRead, true, "Devices of the tailnet and which of them take files (?tag=)", s.onLocalCore(s.taildropDevices)},
		{"POST", "/taildrop/send", ClassDangerous, true, "Send a file of this computer, a text or a link to a device of the tailnet", s.onLocalCore(s.taildropSend)},
	}
}

func (s *Server) remoteTaildropEndpoints() []apiEndpoint {
	return []apiEndpoint{
		{"GET", remoteMachinePrefix + "/taildrop/devices", ClassRead, true, "Machine: devices of its tailnet and which of them take files (?tag=)", s.onMachineCore(s.taildropDevices)},
		{"POST", remoteMachinePrefix + "/taildrop/send", ClassDangerous, true, "Machine: send a file of this computer, a text or a link through its Tailscale", s.onMachineCore(s.taildropSend)},
	}
}

func (s *Server) onLocalCore(run func(http.ResponseWriter, *http.Request, coreClientOpener)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { run(w, r, s.localCoreClient) }
}

type taildropDevice struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	OS      string `json:"os,omitempty"`
	User    string `json:"user,omitempty"`
	Online  bool   `json:"online"`
	CanSend bool   `json:"can_send"`
}

// tailnetStatus — состояние узла tag у ядра; false — отказ уже написан.
func tailnetStatus(w http.ResponseWriter, ctx context.Context, open func() (services.TailscaleStatus, bool, error), tag string) (services.TailscaleStatus, bool) {
	if tag == "" {
		writeStateEditError(w, &stateedit.FieldError{Field: "tag", Msg: "tag is required: config_tag of a Tailscale server from GET /state/servers"})
		return services.TailscaleStatus{}, false
	}
	st, known, err := open()
	switch {
	case err != nil:
		status := http.StatusBadGateway
		if errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
			status = http.StatusGatewayTimeout
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
	case !known:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": fmt.Sprintf("no Tailscale server %q in the running core: check config_tag in GET /state/servers and that the core is started", tag), "field": "tag"})
	default:
		return st, true
	}
	return st, false
}

func (s *Server) taildropDevices(w http.ResponseWriter, r *http.Request, open coreClientOpener) {
	if !methodAllowed(w, r, http.MethodGet) {
		return
	}
	client, closeConn, ok := open(w, r)
	if !ok {
		return
	}
	defer closeConn()
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	st, ok := tailnetStatus(w, r.Context(), func() (services.TailscaleStatus, bool, error) {
		return services.TailscaleStatusRPC(r.Context(), client, tag)
	}, tag)
	if !ok {
		return
	}
	devices := []taildropDevice{}
	for _, g := range st.UserGroups {
		for _, p := range services.SortDevices(g.Peers) {
			user := g.DisplayName
			if user == "" {
				user = g.LoginName
			}
			devices = append(devices, taildropDevice{ID: p.StableID, Name: p.HostName, OS: p.OS, User: user, Online: p.Online, CanSend: st.CanSendFiles(p)})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tag": tag, "can_share_files": st.CanShareFiles, "devices": devices})
}

// taildropTarget — устройство to (id или имя), которому узел может послать.
func taildropTarget(st services.TailscaleStatus, to string) (services.TailscalePeer, error) {
	refuse := func(text string) (services.TailscalePeer, error) {
		return services.TailscalePeer{}, &stateedit.FieldError{Field: "to", Msg: text + ". Nothing was sent"}
	}
	if to == "" {
		return refuse("to is required: id or name of a device from GET /taildrop/devices")
	}
	if !st.CanShareFiles {
		return services.TailscalePeer{}, &stateedit.FieldError{Field: "tag", Msg: "this Tailscale server cannot share files: Taildrop is off in its settings (disable_taildrop) or in the Tailscale admin console. Nothing was sent"}
	}
	var found []services.TailscalePeer
	for _, g := range st.UserGroups {
		for _, p := range g.Peers {
			if p.StableID == to {
				found = []services.TailscalePeer{p}
				break
			}
			if strings.EqualFold(p.HostName, to) || strings.EqualFold(strings.TrimSuffix(p.DNSName, "."), strings.TrimSuffix(to, ".")) {
				found = append(found, p)
			}
		}
		if len(found) == 1 && found[0].StableID == to {
			break
		}
	}
	switch {
	case len(found) == 0:
		return refuse(fmt.Sprintf("no device %q in the tailnet: see GET /taildrop/devices", to))
	case len(found) > 1:
		return services.TailscalePeer{}, &stateedit.AmbiguousError{Msg: fmt.Sprintf("several devices are named %q: repeat with the id from GET /taildrop/devices. Nothing was sent", to)}
	case !found[0].Online:
		return refuse(fmt.Sprintf("%s is offline", found[0].HostName))
	case !st.CanSendFiles(found[0]):
		return refuse(fmt.Sprintf("%s does not take files from this server", found[0].HostName))
	}
	return found[0], nil
}

func (s *Server) taildropSend(w http.ResponseWriter, r *http.Request, open coreClientOpener) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Tag  string  `json:"tag"`
		To   string  `json:"to"`
		Path *string `json:"path"`
		Text *string `json:"text"`
		URL  *string `json:"url"`
	}
	err := decodeJSONBody(r, &req)
	given := 0
	for _, v := range []*string{req.Path, req.Text, req.URL} {
		if v != nil {
			given++
		}
	}
	if err == nil && given != 1 {
		err = errors.New("send exactly one of path, text, url")
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body: " + err.Error()})
		return
	}

	// Что послать — до обращения к ядру.
	ctx := r.Context()
	var file services.TaildropOutgoing
	out := map[string]any{"ok": true}
	if req.Path != nil {
		f, err := openToSend(strings.TrimSpace(*req.Path))
		if err != nil {
			writeStateEditError(w, &stateedit.FieldError{Field: "path", Msg: err.Error() + ". Nothing was sent"})
			return
		}
		defer func() { _ = f.Close() }()
		size := int64(-1)
		if info, err := f.Stat(); err == nil {
			size = info.Size()
		}
		file = services.TaildropOutgoing{Name: filepath.Base(f.Name()), Size: size, Body: f}
		out["name"], out["size"] = file.Name, size
	} else {
		field, cmd := "text", services.TaildropServiceCommand{Kind: services.TaildropServiceClipboard}
		if req.URL != nil {
			field, cmd = "url", services.TaildropServiceCommand{Kind: services.TaildropServiceOpenURL, URL: strings.TrimSpace(*req.URL)}
		} else {
			cmd.Text = *req.Text
		}
		if file, err = services.TaildropServiceFile(cmd); err != nil {
			text := err.Error()
			if rules, rerr := services.TaildropServiceRulesFromRegistry(); rerr == nil && errors.Is(err, services.ErrTaildropServiceTooBig) {
				text += " (limit " + paths.FormatBytes(rules.MaxBytes) + ")"
			}
			writeStateEditError(w, &stateedit.FieldError{Field: field, Msg: text + ". Nothing was sent"})
			return
		}
		limited, cancel := context.WithTimeout(ctx, taildropTextTimeout)
		defer cancel()
		ctx = limited
	}

	client, closeConn, ok := open(w, r)
	if !ok {
		return
	}
	defer closeConn()
	tag := strings.TrimSpace(req.Tag)
	st, ok := tailnetStatus(w, ctx, func() (services.TailscaleStatus, bool, error) {
		return services.TailscaleStatusRPC(ctx, client, tag)
	}, tag)
	if !ok {
		return
	}
	peer, err := taildropTarget(st, strings.TrimSpace(req.To))
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	if err := services.TaildropSendRPC(ctx, client, tag, peer.StableID, []services.TaildropOutgoing{file}, nil); err != nil {
		debuglog.WarnLog("taildrop %s: not sent through the API", tag)
		status := http.StatusBadGateway
		if errors.Is(err, context.DeadlineExceeded) {
			status = http.StatusGatewayTimeout
		}
		writeJSON(w, status, map[string]any{"error": "not sent: " + err.Error()})
		return
	}
	debuglog.InfoLog("taildrop %s: sent through the API", tag)
	out["to"] = map[string]any{"id": peer.StableID, "name": peer.HostName}
	writeJSON(w, http.StatusOK, out)
}

// openToSend открывает файл этого компьютера по полному пути, как импорт машин
// из файла (/remote/machines/import). Папка и устройство — не файл.
func openToSend(path string) (*os.File, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("path must be the full path of a file on this computer")
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("path must lead to a file, not to a folder")
	}
	return os.Open(path)
}
