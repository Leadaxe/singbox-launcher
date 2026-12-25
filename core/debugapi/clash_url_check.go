// File clash_url_check.go — POST /assistant/check-url в классическом режиме
// (SPEC 223): ядро — процесс лаунчера и отвечает только по Clash API, поэтому
// вместо проверки по этапам — замер задержки до заданного адреса через выход
// (GET /proxies/{тег}/delay), тот же, что у кнопки пинга.
//
// Что этот путь говорит честно: ответил ли сервер по HTTPS через выход и за
// сколько. Правила маршрутизации он не применяет, а кода ответа, этапа сбоя и
// страны не знает — таких полей в ответе нет.
package debugapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
)

// Способ проверки адреса — поле method ответа.
const (
	// checkMethodCore — проверка ядра по этапам, как в окне Diagnostics.
	checkMethodCore = "connection_test"
	// checkMethodDelay — замер через Clash API.
	checkMethodDelay = "clash_delay"
)

// clashCheckTimeout — бюджет замера; у Clash API это миллисекунды в int16.
const clashCheckTimeout = 15 * time.Second

var (
	errClashOutboundUnknown = errors.New("no such outbound in the running core")
	errClashCheckTimeout    = errors.New("no answer in " + strconv.Itoa(int(clashCheckTimeout/time.Second)) + " s")
)

type delayReportView struct {
	Method  string `json:"method"`
	Outcome string `json:"outcome"`
	Error   string `json:"error"`
	// ElapsedMs — только у открывшегося адреса.
	ElapsedMs int64 `json:"elapsed_ms,omitempty"`
	Route     struct {
		Direction string `json:"direction"`
		Exit      string `json:"exit"`
	} `json:"route"`
	// RulesApplied всегда false: по правилам этот адрес мог бы пойти иначе.
	RulesApplied bool `json:"rules_applied"`
	// ExitWorks — отвечает ли через тот же выход адрес пинга из настроек.
	ExitWorks bool   `json:"exit_works"`
	Advice    string `json:"advice"`
}

// checkURLByDelay отвечает на check-url замером через Clash API.
func (s *Server) checkURLByDelay(w http.ResponseWriter, r *http.Request, t services.ClashTransport, link, outbound string) {
	// Адрес http:// Clash API ядра молча заменяет своим проверочным: ответ был
	// бы про другой сайт.
	if !strings.HasPrefix(strings.ToLower(link), "https://") {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"error": "in the classic engine the core can check only https addresses; for http run the core as a service (daemon engine)"})
		return
	}
	if t.BaseURL == "" {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "the Clash API of the core is off, there is nothing to measure through"})
		return
	}
	if outbound == "" {
		outbound = configRouteFinal(s.facade.GetConfigPath())
		if outbound == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "outbound is required: config.json names no default Direction"})
			return
		}
	}

	rep := delayReportView{Method: checkMethodDelay, Outcome: outcomeOK}
	rep.Route.Direction = outbound
	_, rep.Route.Exit, _ = exitOf(services.GroupLookup(t), outbound)

	// По одной: две проверки одного узла сразу оставили бы ему задержку чужого
	// адреса или стёрли бы её (см. ниже).
	s.clashCheckMu.Lock()
	defer s.clashCheckMu.Unlock()
	ms, err := clashURLDelay(r.Context(), t, outbound, link)
	if errors.Is(err, errClashOutboundUnknown) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error() + ": " + strconv.Quote(outbound)})
		return
	}
	// Замер чужого адреса ядро записывает узлу как его задержку, а неудачный её
	// стирает, и автовыбор мог бы уйти с исправного узла. Обычный пинг следом
	// возвращает узлу его задержку и заодно отличает мёртвый выход от сайта.
	node := rep.Route.Exit
	if node == "" {
		node = outbound
	}
	_, pingErr := t.Delay(node)
	rep.ExitWorks = err == nil || pingErr == nil

	switch {
	case err == nil:
		rep.ElapsedMs = ms
		rep.Advice = "The address answers through this exit. The routing rules were not applied: ordinary traffic to it may take another exit, see GET /state/rules."
	case rep.ExitWorks:
		rep.Outcome, rep.Error = outcomeFailed, err.Error()
		rep.Advice = "The exit itself works, but this address does not answer through it. Try another exit or a direct route."
	default:
		rep.Outcome, rep.Error = outcomeFailed, err.Error()
		rep.Advice = "The exit does not respond at all. Switch to another exit."
	}
	if errors.Is(err, errClashCheckTimeout) {
		rep.Outcome = outcomeTimeout
	}
	debuglog.DebugLog("debugapi: check-url %s via %q (clash delay): %s %s", link, outbound, rep.Outcome, rep.Error)
	writeJSON(w, http.StatusOK, rep)
}

// clashURLDelay — GET /proxies/{tag}/delay со своим адресом: api.GetDelay
// меряет только адрес пинга из настроек.
func clashURLDelay(ctx context.Context, t services.ClashTransport, tag, link string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, clashCheckTimeout+5*time.Second)
	defer cancel()
	q := url.Values{}
	q.Set("url", link)
	q.Set("timeout", strconv.Itoa(int(clashCheckTimeout/time.Millisecond)))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.BaseURL+"/proxies/"+url.PathEscape(tag)+"/delay?"+q.Encode(), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+t.Token)
	// Своё ядро на loopback: системный прокси тут ни при чём.
	client := &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		Delay   int64  `json:"delay"`
		Message string `json:"message"`
	}
	decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out)
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return 0, errClashOutboundUnknown
	case resp.StatusCode == http.StatusGatewayTimeout:
		return 0, errClashCheckTimeout
	case resp.StatusCode != http.StatusOK:
		if out.Message == "" {
			out.Message = "the core answered HTTP " + strconv.Itoa(resp.StatusCode)
		}
		return 0, errors.New(out.Message)
	case decodeErr != nil:
		return 0, decodeErr
	}
	return out.Delay, nil
}

// configRouteFinal — route.final собранного config.json; "" — не прочитался.
func configRouteFinal(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var cfg struct {
		Route struct {
			Final string `json:"final"`
		} `json:"route"`
	}
	if json.Unmarshal(jsonc.ToJSON(raw), &cfg) != nil {
		return ""
	}
	return cfg.Route.Final
}
