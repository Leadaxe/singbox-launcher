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
	"net"
)

//go:embed assets/warp_endpoints.json
var warpEndpointsJSON []byte

// warpPools — форма ассета. Лишние ключи (напр. "_comment") json.Unmarshal
// молча игнорирует.
type warpPools struct {
	Blocks        []string `json:"wireguard_blocks"`
	Ports         []int    `json:"ports"`
	SNIPool       []string `json:"sni_pool"`
	MasqueSNIPool []string `json:"masque_sni_pool"`

	MasqueByCountry map[string]countrySNI `json:"masque_sni_by_country"`

	QuickStart       quickStartDefaults `json:"quick_start"`
	MasqueH3Hosts    []string           `json:"masque_h3_hosts"`
	MasqueH2Prefixes []string           `json:"masque_h2_prefixes"`
	MasquePorts      []int              `json:"masque_ports"`

	MasqueReliablePorts []int `json:"masque_reliable_ports"`

	WireguardHosts          []string            `json:"wireguard_hosts"`
	WireguardHostsByCountry map[string][]string `json:"wireguard_hosts_by_country"`
	WireguardPorts          []int               `json:"wireguard_ports"`
	MasqueV6Hosts           []string            `json:"masque_v6_hosts"`
	ZeroTrust               struct {
		Wireguard    string   `json:"wireguard"`
		MasqueHosts  []string `json:"masque_hosts"`
		MasqueH3Only []string `json:"masque_h3_only_hosts"`
		MasqueBlock  string   `json:"masque_h2_block"`
		MasqueFrom   int      `json:"masque_h2_from"`
		MasqueV6     string   `json:"masque_v6_network"`
	} `json:"zero_trust"`
	MasqueH3OnlyHosts []string  `json:"masque_h3_only_hosts"`
	Nat64             nat64Pool `json:"nat64"`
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
	// wireguardBlocks — блоки списка Server; endpointPrefixes — /24 блоков IPv4 без
	// последнего числа, из них берёт кубик.
	wireguardBlocks  []*net.IPNet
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
	// masqueReliablePorts — из masquePorts, надёжнее остальных; самый надёжный первым.
	masqueReliablePorts []int

	// Списки Server и Port (server.go): прямые адреса WireGuard, рекомендуемый
	// первым, свой порядок у страны, основные порты (остальные из endpointPorts —
	// запасные); адреса MASQUE, где отвечает только HTTP/3.
	wireguardHosts          []string
	wireguardHostsByCountry map[string][]string
	wireguardPorts          []int
	// zeroTrustWG, zeroTrustMasque — /24 клиента Zero Trust, без последнего числа;
	// zeroTrustMasqueV6 — его сеть IPv6. zeroTrustMasqueHosts — адреса MASQUE строками
	// списка, остальные в /24 — только HTTP/2, с последнего числа zeroTrustMasqueFrom.
	zeroTrustWG, zeroTrustMasque string
	zeroTrustMasqueV6            *net.IPNet
	zeroTrustMasqueHosts         []string
	zeroTrustMasqueFrom          int
	masqueV6Hosts                []string
	// masqueH3OnlyHosts — и обычные, и Zero Trust.
	masqueH3OnlyHosts []string
	nat64             nat64Pool
)

func init() {
	p := mustParseWarpPools(warpEndpointsJSON)
	wireguardBlocks, endpointPrefixes = mustParseBlocks(p.Blocks)
	endpointPorts = p.Ports
	SNIPool = p.SNIPool
	masqueSNIPool = p.MasqueSNIPool
	masqueByCountry = p.MasqueByCountry
	quickStart = p.QuickStart
	masqueH3Hosts = p.MasqueH3Hosts
	masqueH2Prefixes = p.MasqueH2Prefixes
	masquePorts, masqueReliablePorts = p.MasquePorts, p.MasqueReliablePorts
	wireguardHosts, wireguardHostsByCountry, wireguardPorts = p.WireguardHosts, p.WireguardHostsByCountry, p.WireguardPorts
	masqueV6Hosts = p.MasqueV6Hosts
	_, wg := mustParseBlocks([]string{p.ZeroTrust.Wireguard})
	_, mq := mustParseBlocks([]string{p.ZeroTrust.MasqueBlock})
	zeroTrustWG, zeroTrustMasque = wg[0], mq[0]
	zeroTrustMasqueHosts, zeroTrustMasqueFrom = p.ZeroTrust.MasqueHosts, p.ZeroTrust.MasqueFrom
	_, v6, err := net.ParseCIDR(p.ZeroTrust.MasqueV6)
	if err != nil || len(zeroTrustMasqueHosts) == 0 || zeroTrustMasqueFrom < 1 || zeroTrustMasqueFrom > 254 {
		panic("warp: warp_endpoints.json: zero_trust")
	}
	zeroTrustMasqueV6 = v6
	masqueH3OnlyHosts, nat64 = append(p.MasqueH3OnlyHosts, p.ZeroTrust.MasqueH3Only...), p.Nat64

	// Fail loud: пустой пул → RandomEndpoint/RandomSNI паникнут на Intn(0) при
	// первом 🎲. Битый/урезанный embedded ассет — ошибка сборки, а не runtime;
	// лучше упасть на старте, чем в середине подключения.
	if len(endpointPrefixes) == 0 || len(endpointPorts) == 0 || len(SNIPool) == 0 || len(masqueSNIPool) == 0 {
		panic(fmt.Sprintf("warp: warp_endpoints.json has empty pool(s): prefixes=%d ports=%d sni=%d masque_sni=%d",
			len(endpointPrefixes), len(endpointPorts), len(SNIPool), len(masqueSNIPool)))
	}
	if quickStart.WireGuard.Endpoint == "" || quickStart.Masque.Host == "" || len(quickStart.Masque.SNIFirst) == 0 || len(masquePorts) == 0 || len(masqueReliablePorts) == 0 ||
		len(masqueH3Hosts)+len(masqueH2Prefixes) == 0 {
		panic("warp: warp_endpoints.json has no quick_start / masque pools")
	}
	if len(wireguardHosts) == 0 || len(wireguardPorts) == 0 {
		panic("warp: warp_endpoints.json has no wireguard_hosts / wireguard_ports")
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

// mustParseBlocks — блоки списка: IPv4 от /16 до /24 и IPv6 /64; префиксы — /24 всех
// блоков IPv4.
func mustParseBlocks(list []string) (blocks []*net.IPNet, prefixes []string) {
	for _, s := range list {
		_, block, err := net.ParseCIDR(s)
		if err != nil {
			panic(fmt.Sprintf("warp: wireguard_blocks: %v", err))
		}
		ones, bits := block.Mask.Size()
		v6 := bits == 128 && ones == 64
		if !v6 && (bits != 32 || ones < 16 || ones > 24) {
			panic(fmt.Sprintf("warp: wireguard_blocks: %s is neither an IPv4 block from /16 to /24 nor an IPv6 /64", s))
		}
		blocks = append(blocks, block)
		if v6 {
			continue
		}
		for i := 0; i < 1<<uint(24-ones); i++ {
			prefixes = append(prefixes, fmt.Sprintf("%d.%d.%d.", block.IP[0], block.IP[1], int(block.IP[2])+i))
		}
	}
	return blocks, prefixes
}
