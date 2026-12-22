package config

import (
	"strings"
	"testing"

	"singbox-launcher/core/config/configtypes"
)

// Профиль с несколькими remote: адрес узла — первый сервер (фильтр `host`,
// переменные тега), а в тело рядом со списком он не дописывается — такую
// пару ядро отвергает.
func TestSeveralServersAddress(t *testing.T) {
	mat, _, _, err := MaterializeProfileNode("client\ndev tun\nremote a.example.com 1194\nremote b.example.com 443 tcp\n<ca>\nX\n</ca>\n")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(mat.Body), `"server":"a.example.com","server_port":1194,"tls"`) || !strings.Contains(string(mat.Body), `"servers":[{"server":"a.example.com"`) {
		t.Fatalf("тело: %s", mat.Body)
	}
	cs := &configtypes.CanonicalSource{}
	node, err := buildCanonicalServer(cs, &configtypes.CanonicalNode{Tag: "v", Body: mat.Body}, 1, tagSlots{counts: map[string]int{}})
	if err != nil {
		t.Fatal(err)
	}
	if node.Server != "a.example.com" || node.Port != 1194 {
		t.Errorf("адрес узла %s:%d", node.Server, node.Port)
	}
	if got := replaceCanonicalTagVariables("{$server}:{$port}", node, 1); got != "a.example.com:1194" {
		t.Errorf("переменные тега: %s", got)
	}
	if out := outboundMapOf(node); out["server"] != nil || out["server_port"] != nil {
		t.Errorf("адрес дописан рядом со списком: %v", out)
	}
}
