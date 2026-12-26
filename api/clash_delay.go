package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"singbox-launcher/internal/debuglog"
)

// PingTestEndpoint describes a single HTTP endpoint that Clash uses
// for delay measurement via /proxies/{name}/delay (url query param).
type PingTestEndpoint struct {
	Title string
	URL   string
}

// Default endpoints for ping delay measurement (Clash /proxies/{name}/delay url param).
// Titles are used in the UI; URLs are passed to Clash as-is.
var (
	PingTestEndpointGStatic = PingTestEndpoint{
		Title: "GStatic",
		URL:   "http://www.gstatic.com/generate_204",
	}
	PingTestEndpointGoogle = PingTestEndpoint{
		Title: "Google",
		URL:   "https://www.google.com/generate_204",
	}
	PingTestEndpointGosuslugi = PingTestEndpoint{
		Title: "Gosuslugi",
		URL:   "https://gosuslugi.ru/favicon.ico",
	}
	PingTestEndpointYaStaticICO = PingTestEndpoint{
		Title: "YaStatic",
		URL:   "https://yastatic.net/s3/home-misc/favicon.ico",
	}
)

// pingTestURL is the current endpoint used for delay checks.
// It is process-wide and can be overridden at runtime from the UI, while ping
// workers read it from their goroutines — hence the mutex.
var (
	pingTestMu             sync.RWMutex
	pingTestURL            = PingTestEndpointGoogle.URL
	pingTestAllConcurrency = 20
	pingTestTimeoutMs      = DefaultPingTestTimeoutMs
)

// Бюджет одиночного url-теста.
//
// Прежде 5000 мс были константой в трёх транспортах сразу. Настройкой это
// стало вместе с послойной пробой цепочки (SPEC 110): хоп, добавляющий
// секунды, на пятисекундном бюджете выпадает в «ошибка» — то есть ровно тот
// случай, ради которого пробу и смотрят, оказывался неизмеримым.
//
// Значение общее с обычным пингом намеренно: цифра слоя сравнивается с
// колонкой Delay в списке, и разные бюджеты сделали бы это сравнение
// ложным.
const (
	DefaultPingTestTimeoutMs = 5000
	MinPingTestTimeoutMs     = 1000
	MaxPingTestTimeoutMs     = 60000
)

// normalizePingTestTimeoutMs — 0 (нет настройки) и мусор дают дефолт,
// остальное зажимается в границы: таймаут в 50 мс превратил бы список в
// сплошные ошибки, а в час — подвесил бы ping-all до перезапуска.
func normalizePingTestTimeoutMs(ms int) int {
	if ms <= 0 {
		return DefaultPingTestTimeoutMs
	}
	if ms < MinPingTestTimeoutMs {
		return MinPingTestTimeoutMs
	}
	if ms > MaxPingTestTimeoutMs {
		return MaxPingTestTimeoutMs
	}
	return ms
}

// GetPingTestTimeoutMs returns the single url-test budget in milliseconds.
func GetPingTestTimeoutMs() int {
	pingTestMu.RLock()
	defer pingTestMu.RUnlock()
	return pingTestTimeoutMs
}

// SetPingTestTimeoutMs sets the single url-test budget; invalid values become the default.
func SetPingTestTimeoutMs(ms int) {
	pingTestMu.Lock()
	defer pingTestMu.Unlock()
	pingTestTimeoutMs = normalizePingTestTimeoutMs(ms)
}

func normalizePingTestAllConcurrency(n int) int {
	switch n {
	case 1, 5, 10, 20, 50, 100:
		return n
	default:
		return 20
	}
}

// GetPingTestAllConcurrency returns the number of parallel delay requests for ping-all.
func GetPingTestAllConcurrency() int {
	pingTestMu.RLock()
	defer pingTestMu.RUnlock()
	return pingTestAllConcurrency
}

// SetPingTestAllConcurrency sets parallel workers for ping-all; invalid values become 20.
func SetPingTestAllConcurrency(n int) {
	pingTestMu.Lock()
	defer pingTestMu.Unlock()
	pingTestAllConcurrency = normalizePingTestAllConcurrency(n)
}

// ValidPingTestAllConcurrency — is n one of the choices of the window.
func ValidPingTestAllConcurrency(n int) bool { return normalizePingTestAllConcurrency(n) == n }

// GetPingTestURL returns the current endpoint used for delay checks.
func GetPingTestURL() string {
	pingTestMu.RLock()
	defer pingTestMu.RUnlock()
	return pingTestURL
}

// SetPingTestURL sets the endpoint used for delay checks.
// If url is empty or only whitespace, it falls back to PingTestEndpointGoogle.URL.
func SetPingTestURL(url string) {
	pingTestMu.Lock()
	defer pingTestMu.Unlock()
	if strings.TrimSpace(url) == "" {
		pingTestURL = PingTestEndpointGoogle.URL
		return
	}
	pingTestURL = url
}

// GetDelay asks Clash to measure latency for the specified proxy node (GetPingTestURL). Returns ErrPlatformInterrupt when the system is sleeping or context is cancelled.
func GetDelay(baseURL, token, proxyName string) (int64, error) {
	ctx, err := requestContext()
	if err != nil {
		return 0, err
	}
	logMessage := fmt.Sprintf("[%s] GET /proxies/%s/delay request started.\n", time.Now().Format("2006-01-02 15:04:05"), proxyName)
	writeLog(debuglog.LevelVerbose, "%s", logMessage)

	encName := url.PathEscape(proxyName)
	delayURL := fmt.Sprintf("%s/proxies/%s/delay?timeout=%d&url=%s", baseURL, encName, GetPingTestTimeoutMs(), url.QueryEscape(GetPingTestURL()))
	// Дедлайн HTTP-вызова не должен срабатывать раньше бюджета теста: иначе
	// при бюджете выше 20 секунд медленный узел возвращал бы транспортную
	// ошибку вместо честной цифры — ровно тот случай, ради которого бюджет
	// сделан настраиваемым.
	callTimeout := time.Duration(httpRequestTimeoutSeconds) * time.Second
	if budget := time.Duration(GetPingTestTimeoutMs())*time.Millisecond + 5*time.Second; budget > callTimeout {
		callTimeout = budget
	}
	reqCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, "GET", delayURL, nil)
	if err != nil {
		writeLog(debuglog.LevelInfo, "[%s] Error creating delay request for %s: %v\n", time.Now().Format("2006-01-02 15:04:05"), proxyName, err)
		return 0, fmt.Errorf("failed to create delay request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := getHTTPClient().Do(req)
	defer func() {
		if resp != nil {
			debuglog.RunAndLog("GetDelay: close response body", resp.Body.Close)
		}
	}()
	if err != nil {
		writeLog(debuglog.LevelInfo, "[%s] Error executing delay request for %s: %v\n", time.Now().Format("2006-01-02 15:04:05"), proxyName, err)
		return 0, classifyRequestError(err, "failed to execute delay request: %w")
	}

	writeLog(debuglog.LevelVerbose, "[%s] GET /proxies/%s/delay response status: %d\n", time.Now().Format("2006-01-02 15:04:05"), proxyName, resp.StatusCode)

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		writeLog(debuglog.LevelInfo, "[%s] Unexpected status code for delay %s: %d, body: %s\n", time.Now().Format("2006-01-02 15:04:05"), proxyName, resp.StatusCode, string(bodyBytes))
		return 0, fmt.Errorf("unexpected status code for delay: %d, body: %s", resp.StatusCode, string(bodyBytes))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		writeLog(debuglog.LevelInfo, "[%s] Error reading response body for delay %s: %v\n", time.Now().Format("2006-01-02 15:04:05"), proxyName, err)
		return 0, fmt.Errorf("failed to read response body for delay: %w", err)
	}

	writeLog(debuglog.LevelTrace, "[%s] GET /proxies/%s/delay response body: %s\n", time.Now().Format("2006-01-02 15:04:05"), proxyName, string(body))

	var data map[string]interface{}
	if err := json.Unmarshal(body, &data); err != nil {
		writeLog(debuglog.LevelInfo, "[%s] Error unmarshalling JSON for delay %s: %v\n", time.Now().Format("2006-01-02 15:04:05"), proxyName, err)
		return 0, fmt.Errorf("failed to unmarshal JSON for delay: %w", err)
	}

	delay, ok := data["delay"].(float64)
	if !ok {
		writeLog(debuglog.LevelInfo, "[%s] Unexpected response structure for delay %s, 'delay' field missing or wrong type\n", time.Now().Format("2006-01-02 15:04:05"), proxyName)
		return 0, fmt.Errorf("unexpected response structure, 'delay' field missing or wrong type")
	}

	writeLog(debuglog.LevelVerbose, "[%s] Successfully got delay for %s: %d ms.\n", time.Now().Format("2006-01-02 15:04:05"), proxyName, int64(delay))

	return int64(delay), nil
}
