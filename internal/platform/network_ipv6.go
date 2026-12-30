package platform

import "net"

// NetworkHasIPv6 — есть ли IPv6 в сети этого компьютера без нашего VPN: у интерфейса
// есть глобальный адрес (2000::/3) и маршрут до интернета. Туннель под это не
// подходит — адреса у него частные (fd00::/8). Пакетов не шлёт.
func NetworkHasIPv6() bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil || !hasGlobalIPv6(addrs) {
		return false
	}
	c, err := net.Dial("udp6", "[2606:4700:4700::1111]:443")
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func hasGlobalIPv6(addrs []net.Addr) bool {
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.To4() != nil || len(n.IP) != net.IPv6len || n.IP[0]&0xe0 != 0x20 {
			continue
		}
		if string(n.IP[:4]) != "\x20\x01\x00\x00" { // Teredo: туннель Windows, не сеть
			return true
		}
	}
	return false
}
