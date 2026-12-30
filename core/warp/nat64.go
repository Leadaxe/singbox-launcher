package warp

// nat64.go — публичные шлюзы NAT64: сервер WARP за шлюзом виден по IPv6-адресу
// «префикс шлюза + IPv4 сервера», а Cloudflare видит адрес шлюза, поэтому страна
// выхода становится страной шлюза. Данные — секция nat64 файла
// assets/warp_endpoints.json.

import (
	"net"
	"strings"
)

// Nat64Gateway — один шлюз.
type Nat64Gateway struct {
	Name    string `json:"name"`    // город
	Country string `json:"country"` // ISO 3166-1
	// Prefix — начало адреса; IPv4 сервера дописывается к нему как есть.
	Prefix string `json:"prefix"`
	Slow   bool   `json:"slow"`
}

// Shown — адрес сервера ipv4 за шлюзом, как его пишут люди (…::1:162.159.192.1).
func (g Nat64Gateway) Shown(ipv4 string) string { return g.Prefix + ipv4 }

// Address — он же в обычной записи IPv6, она идёт в узел; "" — битые данные.
func (g Nat64Gateway) Address(ipv4 string) string {
	ip := net.ParseIP(g.Shown(ipv4))
	if ip == nil || ip.To4() != nil {
		return ""
	}
	return ip.String()
}

// holds — стоит ли адрес ip за этим шлюзом.
func (g Nat64Gateway) holds(ip net.IP) bool {
	base := net.ParseIP(g.Shown("0.0.0.0"))
	return base != nil && string(base[:12]) == string(ip[:12])
}

// nat64Pool — шлюзы по порядку поиска, адреса серверов WARP за ними и порты,
// проверенные через шлюзы.
type nat64Pool struct {
	Gateways  []Nat64Gateway `json:"gateways"`
	WireGuard nat64Server    `json:"wireguard"`
	Masque    nat64Server    `json:"masque"`
}

type nat64Server struct {
	Server string `json:"server"`
	Ports  []int  `json:"ports"`
}

func (p nat64Pool) server(masque bool) nat64Server {
	if masque {
		return p.Masque
	}
	return p.WireGuard
}

// Nat64Of — шлюз, за которым стоит адрес host; nil — адрес прямой.
func Nat64Of(host string) *Nat64Gateway {
	ip := net.ParseIP(host)
	if ip == nil || ip.To4() != nil {
		return nil
	}
	for i := range nat64.Gateways {
		if nat64.Gateways[i].holds(ip) {
			g := nat64.Gateways[i]
			return &g
		}
	}
	return nil
}

// CountryFlag — флаг страны по коду ISO 3166-1; "" — код не из двух букв.
func CountryFlag(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) != 2 {
		return ""
	}
	var flag []rune
	for _, c := range code {
		if c < 'A' || c > 'Z' {
			return ""
		}
		flag = append(flag, 0x1F1E6+c-'A')
	}
	return string(flag)
}
