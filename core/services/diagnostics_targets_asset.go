// File diagnostics_targets_asset.go — готовые адреса окна Diagnostics: список
// адресов URL check и список серверов теста STUN.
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
)

//go:embed assets/diagnostics_targets.json
var diagnosticsTargetsJSON []byte

// DiagnosticsTarget — готовая запись выпадающего списка: подпись и значение,
// которое выбор подписи ставит в поле (URL или host:port).
type DiagnosticsTarget struct {
	Label string
	Value string
}

// diagnosticsTargetsAsset — форма ассета; лишние ключи («_comment») игнорируются.
type diagnosticsTargetsAsset struct {
	URLChecks []struct {
		Label string `json:"label"`
		URL   string `json:"url"`
	} `json:"url_checks"`
	STUNServers []struct {
		Label   string `json:"label"`
		Address string `json:"address"`
	} `json:"stun_servers"`
}

// DiagnosticsURLChecks — адреса URL check; первый открывается в поле сразу.
// STUNServers — серверы теста STUN.
var (
	DiagnosticsURLChecks []DiagnosticsTarget
	STUNServers          []DiagnosticsTarget
)

func init() {
	var a diagnosticsTargetsAsset
	if err := json.Unmarshal(diagnosticsTargetsJSON, &a); err != nil {
		panic(fmt.Sprintf("diagnostics_targets.json: %v", err))
	}
	for _, c := range a.URLChecks {
		DiagnosticsURLChecks = append(DiagnosticsURLChecks, DiagnosticsTarget{Label: c.Label, Value: c.URL})
	}
	for _, s := range a.STUNServers {
		STUNServers = append(STUNServers, DiagnosticsTarget{Label: s.Label, Value: s.Address})
	}
	// Fail loud: URL check берёт первый адрес списка — пустой список это
	// ошибка сборки ассета, а не runtime.
	if len(DiagnosticsURLChecks) == 0 || len(STUNServers) == 0 {
		panic(fmt.Sprintf("diagnostics_targets.json: empty list(s): url_checks=%d stun_servers=%d",
			len(DiagnosticsURLChecks), len(STUNServers)))
	}
	for _, t := range append(append([]DiagnosticsTarget{}, DiagnosticsURLChecks...), STUNServers...) {
		if t.Label == "" || t.Value == "" {
			panic(fmt.Sprintf("diagnostics_targets.json: entry without label or value: %+v", t))
		}
	}
}
