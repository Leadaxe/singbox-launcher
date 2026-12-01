// File diagnostics_targets_asset.go — готовые адреса окна Diagnostics: список
// адресов URL check, список серверов теста STUN и конфиги теста качества сети.
//
// Данные живут в embedded assets/diagnostics_targets.json, а не в
// Go-литералах: списки правятся одним JSON, как пулы WARP
// (core/warp/endpoints_asset.go) и пресеты User-Agent. Паттерн тот же:
// embed → parse в init() → fail loud.
package services

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
)

//go:embed assets/diagnostics_targets.json
var diagnosticsTargetsJSON []byte

// DiagnosticsTarget — готовая запись выпадающего списка: подпись и значение,
// которое выбор подписи ставит в поле (URL или host:port).
type DiagnosticsTarget struct {
	Label string
	Value string
	// Headers — заголовки запроса записи URL check (необязательное поле
	// "headers" ассета): сервис, который без них отвечает заглушкой
	// (Яндекс без Origin отдаёт 127.0.0.1). Порядок — по имени.
	Headers []HTTPHeader
}

// diagnosticsTargetsAsset — форма ассета; лишние ключи («_comment») игнорируются.
type diagnosticsTargetsAsset struct {
	URLChecks []struct {
		Label   string            `json:"label"`
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers"`
	} `json:"url_checks"`
	STUNServers []struct {
		Label   string `json:"label"`
		Address string `json:"address"`
	} `json:"stun_servers"`
	NetworkQualityConfigs []struct {
		Label string `json:"label"`
		URL   string `json:"url"`
	} `json:"network_quality_configs"`
}

// DiagnosticsURLChecks — адреса URL check; первый открывается в поле сразу.
// STUNServers — серверы теста STUN. NetworkQualityConfigs — конфиги теста
// качества сети; первый — по умолчанию.
var (
	DiagnosticsURLChecks  []DiagnosticsTarget
	STUNServers           []DiagnosticsTarget
	NetworkQualityConfigs []DiagnosticsTarget
)

func init() {
	var a diagnosticsTargetsAsset
	if err := json.Unmarshal(diagnosticsTargetsJSON, &a); err != nil {
		panic(fmt.Sprintf("diagnostics_targets.json: %v", err))
	}
	for _, c := range a.URLChecks {
		DiagnosticsURLChecks = append(DiagnosticsURLChecks, DiagnosticsTarget{Label: c.Label, Value: c.URL, Headers: sortedHeaders(c.Headers)})
	}
	for _, s := range a.STUNServers {
		STUNServers = append(STUNServers, DiagnosticsTarget{Label: s.Label, Value: s.Address})
	}
	for _, c := range a.NetworkQualityConfigs {
		NetworkQualityConfigs = append(NetworkQualityConfigs, DiagnosticsTarget{Label: c.Label, Value: c.URL})
	}
	// Fail loud: URL check и тест качества сети берут первую запись списка —
	// пустой список это ошибка сборки ассета, а не runtime.
	if len(DiagnosticsURLChecks) == 0 || len(STUNServers) == 0 || len(NetworkQualityConfigs) == 0 {
		panic(fmt.Sprintf("diagnostics_targets.json: empty list(s): url_checks=%d stun_servers=%d network_quality_configs=%d",
			len(DiagnosticsURLChecks), len(STUNServers), len(NetworkQualityConfigs)))
	}
	all := append(append([]DiagnosticsTarget{}, DiagnosticsURLChecks...), STUNServers...)
	for _, t := range append(all, NetworkQualityConfigs...) {
		if t.Label == "" || t.Value == "" {
			panic(fmt.Sprintf("diagnostics_targets.json: entry without label or value: %+v", t))
		}
	}
}

func sortedHeaders(m map[string]string) []HTTPHeader {
	if len(m) == 0 {
		return nil
	}
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	out := make([]HTTPHeader, 0, len(names))
	for _, k := range names {
		out = append(out, HTTPHeader{Name: k, Value: m[k]})
	}
	return out
}
