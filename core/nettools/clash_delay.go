// File clash_delay.go — замер своего адреса через узел в классическом движке:
// ядро отвечает там только по Clash API.
package nettools

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"singbox-launcher/core/services"
)

// clashDelayTimeout — бюджет замера; у Clash API это миллисекунды в int16.
const clashDelayTimeout = 15 * time.Second

var (
	// ErrClashOutbound — такого узла в ядре нет.
	ErrClashOutbound = errors.New("no such outbound in the running core")
	// ErrClashTimeout — сайт не ответил за отведённое время.
	ErrClashTimeout = errors.New("no answer in " + strconv.Itoa(int(clashDelayTimeout/time.Second)) + " s")
)

// ClashDelayMu — замеры по одному: ядро пишет чужой адрес узлу как его задержку,
// и обычный пинг, который её возвращает, должен идти сразу следом.
var ClashDelayMu sync.Mutex

// ClashDelay — GET /proxies/{tag}/delay со своим адресом: api.GetDelay
// меряет только адрес пинга из настроек.
func ClashDelay(ctx context.Context, t services.ClashTransport, tag, link string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, clashDelayTimeout+5*time.Second)
	defer cancel()
	q := url.Values{}
	q.Set("url", link)
	q.Set("timeout", strconv.Itoa(int(clashDelayTimeout/time.Millisecond)))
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
		return 0, ErrClashOutbound
	case resp.StatusCode == http.StatusGatewayTimeout:
		return 0, ErrClashTimeout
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
