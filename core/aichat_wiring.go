package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"singbox-launcher/core/aichat"
	"singbox-launcher/core/config"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/events"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

var (
	aiChatMu sync.Mutex
	aiChat   *aichat.Controller
)

// AIChat — the AI chat of the launcher (SPEC 223), one per process; made at the
// first call. It works whether the Debug API is switched on or not. For
// /aichat/* to be served, the first call goes before StartDebugAPI. nil only
// when the Debug API server could not be made.
func (ac *AppController) AIChat() *aichat.Controller {
	aiChatMu.Lock()
	defer aiChatMu.Unlock()
	if aiChat != nil {
		return aiChat
	}
	server, err := ac.DebugAPIServer()
	if err != nil {
		debuglog.ErrorLog("aichat: no local API: %v", err)
		return nil
	}
	var layout paths.Layout
	if ac.FileService != nil {
		layout = ac.FileService.Layout
	}
	var machines func() ([]aichat.Machine, error)
	if ac.FileService != nil {
		registry := services.NewRemoteRegistry(layout.Data)
		machines = func() ([]aichat.Machine, error) { return aiChatMachines(registry) }
	}
	aiChat = aichat.New(aichat.Options{
		API:    localAPI{server: server, handler: server.Handler()},
		Layout: layout,
		Host: aichat.Host{
			Version:  constants.AppVersion,
			Machines: machines,
			Locale:   locale.GetLang,
			VPNOn:    func() bool { return ac.RunningState != nil && ac.RunningState.IsRunning() },
			Device:   ac.aiChatDevice,
			Path:     ac.aiChatPath,
			News:     fetchChatNews,
		},
		Guard:          ac.newChatGuard(),
		Transport:      newAIChatRoundTripper(aiChatTransport(), ac.aiChatProxy, true).tellingWay(ac.aiChatWay),
		ModelTransport: newAIChatRoundTripper(aiChatTransport(), ac.aiChatProxy, false).tellingWay(ac.aiChatWay),
	})
	server.EnableAIChat(aiChat)
	// The same signal as of the auto-update of subscriptions: the VPN of this
	// computer, not of the machines.
	if ac.EventBus != nil {
		chat := aiChat
		ac.EventBus.Subscribe(events.VpnStateChanged, func(ev events.Event) {
			if p, ok := ev.Payload.(events.VpnStateChangedPayload); ok && p.Running {
				go chat.VPNConnected()
			}
		})
	}
	return aiChat
}

// fetchChatNews — the news of the L×Box chat, by the way of the check for a new
// version of the launcher: at every start, from GitHub, then from its mirror.
func fetchChatNews() ([]byte, error) {
	var last error
	for _, address := range []string{aichat.NewsURL, "https://ghfast.top/" + aichat.NewsURL} {
		data, status, err := GetURLBytes(context.Background(), address, NetworkRequestTimeout)
		switch {
		case err != nil:
			last = err
		case status != http.StatusOK || !json.Valid(data):
			last = fmt.Errorf("HTTP %d, not a feed", status)
		default:
			return data, nil
		}
	}
	return nil, last
}

// aiChatMachines — the list of the Remote tab from the disk.
func aiChatMachines(registry *services.RemoteRegistry) ([]aichat.Machine, error) {
	list, err := registry.List()
	if err != nil {
		return nil, err
	}
	out := make([]aichat.Machine, 0, len(list))
	for _, d := range list {
		out = append(out, aichat.Machine{ID: d.ID, Name: d.Name, OS: d.GOOS})
	}
	return out, nil
}

// aiChatDevice — what the `device` kind says besides the system and the
// launcher version.
func (ac *AppController) aiChatDevice() map[string]any {
	out := map[string]any{
		"os_version": platform.DeviceOSVersion(),
		// classic — a process of the launcher, daemon — a system service.
		"core_engine": string(ac.BackendMode()),
	}
	version, err := ac.GetInstalledCoreVersion()
	if err != nil {
		out["core_error"] = err.Error()
	} else {
		out["core_version"] = version
	}
	return out
}

// aiChatPath — by what way a request of the chat goes: through a proxy of the
// environment, else through the VPN when there is TUN or a local proxy of the
// core, see aiChatProxy.
func (ac *AppController) aiChatPath(address string) aichat.PathKind {
	if req, err := http.NewRequest(http.MethodGet, address, nil); err == nil {
		if proxy, err := http.ProxyFromEnvironment(req); err == nil && proxy != nil {
			return aichat.PathProxy
		}
	}
	if ac.RunningState == nil || !ac.RunningState.IsRunning() {
		return aichat.PathVPNOff
	}
	if ac.FileService == nil {
		return aichat.PathUnknown
	}
	tun, err := config.ConfigHasTun(platform.GetConfigPath(ac.FileService.Layout.Data))
	switch {
	case err != nil:
		debuglog.WarnLog("aichat: the way of a request: %v", err)
		return aichat.PathUnknown
	case tun && !isThisComputer(address):
		return aichat.PathVPN
	case ac.hasAIChatProxy(address):
		return aichat.PathVPN
	default:
		return aichat.PathOutside
	}
}

const aiChatDialTimeout = 15 * time.Second

// aiChatTransport — connections of the chat are not kept: a restart of the VPN
// leaves dead ones in the pool, and a cut decides which way the chat goes.
func aiChatTransport() *http.Transport {
	initDarwinTLSRoots()
	t := defaultSharedTransport.Clone()
	t.DisableKeepAlives = true
	t.DialContext = aiChatDialer((&net.Dialer{Timeout: aiChatDialTimeout}).DialContext)
	return t
}

// localAPI runs calls of the chat through the handlers of the Debug API inside
// the process.
type localAPI struct {
	server  *debugapi.Server
	handler http.Handler
}

func (a localAPI) Help() []aichat.Route {
	routes := a.server.HelpRoutes()
	out := make([]aichat.Route, 0, len(routes))
	for _, r := range routes {
		out = append(out, aichat.Route{
			Method: r.Method, Path: r.Path, Class: r.Class, Description: r.Description, Params: r.Params, Body: r.Body,
		})
	}
	return out
}

func (a localAPI) Call(ctx context.Context, method, path string, body []byte) (int, string, []byte) {
	req, err := http.NewRequestWithContext(ctx, method, "http://127.0.0.1"+path, bytes.NewReader(body))
	if err != nil {
		return http.StatusBadRequest, "application/json", []byte(`{"error":"bad path"}`)
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	req.RemoteAddr = "127.0.0.1:0"
	w := &memoryResponse{header: http.Header{}, status: http.StatusOK}
	a.handler.ServeHTTP(w, req)
	return w.status, w.header.Get("Content-Type"), w.body.Bytes()
}

// memoryResponse — an http.ResponseWriter that keeps the answer.
type memoryResponse struct {
	header  http.Header
	status  int
	written bool
	body    bytes.Buffer
}

func (w *memoryResponse) Header() http.Header { return w.header }

func (w *memoryResponse) WriteHeader(status int) {
	if !w.written {
		w.status, w.written = status, true
	}
}

func (w *memoryResponse) Write(p []byte) (int, error) {
	w.written = true
	return w.body.Write(p)
}
