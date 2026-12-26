package lxdclient

import (
	"net/http"
	"sync"
	"time"
)

// Общие соединения REST-плоскости. Клиента к одному и тому же демону создают на
// каждый вызов — пульс машины раз в 5 секунд, окно Service, команды; со своим
// http.Transport у каждого соединения копились бы, пока их не закроет демон.

// restIdleTimeout — сколько живёт соединение REST без запросов: дольше периода
// пульса, чтобы он шёл по одному соединению.
const restIdleTimeout = 10 * time.Second

// restTransportKey — чем соединения разных Config отличаются друг от друга.
// Secret едет заголовком запроса, а не свойством соединения.
type restTransportKey struct{ addr, server, client string }

var (
	restTransportsMu sync.Mutex
	restTransports   = map[restTransportKey]*http.Transport{}
)

func restTransport(cfg Config) *http.Transport {
	key := restTransportKey{addr: cfg.Addr, server: cfg.ServerFingerprint}
	if cfg.Identity != nil {
		key.client = cfg.Identity.Fingerprint
	}
	restTransportsMu.Lock()
	defer restTransportsMu.Unlock()
	if t := restTransports[key]; t != nil {
		return t
	}
	t := &http.Transport{IdleConnTimeout: restIdleTimeout}
	if cfg.TLSEnabled() {
		t.TLSClientConfig = cfg.tlsConfig()
	}
	restTransports[key] = t
	return t
}

// CloseIdleConnections закрывает соединения REST без идущих запросов.
func (c *Client) CloseIdleConnections() { c.httpc.CloseIdleConnections() }
