package warp

// endpoints_asset.go — единый источник истины для WARP/MASQUE пулов. Данные
// живут в embedded assets/warp_endpoints.json (копия LxBox app/assets/
// warp_endpoints.json), а не в Go-литералах — чтобы обновление пула было правкой
// одного JSON, синхронной с LxBox, а не хардкода. Паттерн повторяет
// internal/locale/locale.go: embed → parse в init() → fail loud на ошибке.

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed assets/warp_endpoints.json
var warpEndpointsJSON []byte

// warpPools — форма ассета. Лишние ключи (напр. "_comment") json.Unmarshal
// молча игнорирует.
type warpPools struct {
	Prefixes      []string `json:"prefixes"`
	Ports         []int    `json:"ports"`
	SNIPool       []string `json:"sni_pool"`
	MasqueSNIPool []string `json:"masque_sni_pool"`

	MasqueByCountry map[string]countrySNI `json:"masque_sni_by_country"`

	QuickStart       quickStartDefaults `json:"quick_start"`
	MasqueH3Hosts    []string           `json:"masque_h3_hosts"`
	MasqueH2Prefixes []string           `json:"masque_h2_prefixes"`
	MasquePorts      []int              `json:"masque_ports"`
}

// quickStartDefaults — кандидат №1 быстрого старта (SPEC 191).
type quickStartDefaults struct {
	WireGuard struct {
		Endpoint string `json:"endpoint"`
		Domain   string `json:"domain"`
	} `json:"wireguard"`
	Masque struct {
		Host string `json:"host"`
		Port int    `json:"port"`
		// Имена по порядку: SNIFirst, SNIOfCountry первых имён страны, SNINext.
		SNIFirst     []string `json:"sni_first"`
		SNIOfCountry int      `json:"sni_of_country"`
		SNINext      string   `json:"sni_next"`
	} `json:"masque"`
}

// Пулы, заполняемые из ассета в init(). endpointPrefixes/endpointPorts —
// unexported (инкапсулированы RandomEndpoint). SNIPool exported: UI кормит им
// комбобокс (SelectEntry) напрямую.
var (
	endpointPrefixes []string
	endpointPorts    []int
	// SNIPool — masquerade SNI кандидаты (RU + international) для AWG id/ip=quic
	// masquerade-домена. Комбобокс WG-секции WARP-конфигуратора.
	SNIPool []string
	// masqueSNIPool — международные имена MASQUE по порядку (реальный TLS SNI
	// QUIC/HTTP2-сессии к CF), masqueByCountry — местные, которые идут перед ними.
	// Готовый список — MasqueSNINames.
	masqueSNIPool   []string
	masqueByCountry map[string]countrySNI

	quickStart       quickStartDefaults
	masqueH3Hosts    []string
	masqueH2Prefixes []string
	masquePorts      []int
)

func init() {
	p := mustParseWarpPools(warpEndpointsJSON)
	endpointPrefixes = p.Prefixes
	endpointPorts = p.Ports
	SNIPool = p.SNIPool
	masqueSNIPool = p.MasqueSNIPool
	masqueByCountry = p.MasqueByCountry
	quickStart = p.QuickStart
	masqueH3Hosts = p.MasqueH3Hosts
	masqueH2Prefixes = p.MasqueH2Prefixes
	masquePorts = p.MasquePorts

	// Fail loud: пустой пул → RandomEndpoint/RandomSNI паникнут на Intn(0) при
	// первом 🎲. Битый/урезанный embedded ассет — ошибка сборки, а не runtime;
	// лучше упасть на старте, чем в середине подключения.
	if len(endpointPrefixes) == 0 || len(endpointPorts) == 0 || len(SNIPool) == 0 || len(masqueSNIPool) == 0 {
		panic(fmt.Sprintf("warp: warp_endpoints.json has empty pool(s): prefixes=%d ports=%d sni=%d masque_sni=%d",
			len(endpointPrefixes), len(endpointPorts), len(SNIPool), len(masqueSNIPool)))
	}
	if quickStart.WireGuard.Endpoint == "" || quickStart.Masque.Host == "" || len(quickStart.Masque.SNIFirst) == 0 || len(masquePorts) == 0 ||
		len(masqueH3Hosts)+len(masqueH2Prefixes) == 0 {
		panic("warp: warp_endpoints.json has no quick_start / masque pools")
	}
}

// mustParseWarpPools парсит ассет или паникует (authoring-ошибка, не runtime).
func mustParseWarpPools(data []byte) warpPools {
	var p warpPools
	if err := json.Unmarshal(data, &p); err != nil {
		panic(fmt.Sprintf("warp: parse warp_endpoints.json: %v", err))
	}
	return p
}
