package tabs

import (
	"encoding/json"
	"strings"
	"testing"

	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Галка «Accept routes» блока Tailscale: вкл пишет `accept_routes: true` в тело
// и в исходник JSON-узла, выкл снимает поле из обоих; прочие поля роли и
// незнакомые форме ключи тела переживают правку.
func TestApplyTailscaleRole_AcceptRoutes(t *testing.T) {
	raw, _ := json.Marshal(map[string]interface{}{
		"type": "tailscale", "auth_key": "tskey-auth-x", "hostname": "mac", "exit_node": "gw",
	})
	node := &wizardmodels.Node{
		Kind:   wizardmodels.SourceKindServer,
		Tag:    "ts",
		Body:   raw,
		Origin: &wizardmodels.Origin{Kind: wizardmodels.OriginKindSingbox, Raw: string(raw)},
	}

	role := readTailscaleRole(node)
	if role.AcceptRoutes {
		t.Fatal("в теле нет accept_routes — галка обязана быть снята")
	}
	role.AcceptRoutes = true
	if err := applyTailscaleRole(node, role); err != nil {
		t.Fatalf("вкл: %v", err)
	}
	ob := bodyOf(t, node)
	if ob["accept_routes"] != true {
		t.Errorf("вкл: accept_routes = %v, тело %s", ob["accept_routes"], node.Body)
	}
	if ob["exit_node"] != "gw" || ob["hostname"] != "mac" || ob["auth_key"] != "tskey-auth-x" {
		t.Errorf("вкл: прочие поля потеряны: %s", node.Body)
	}
	if node.Origin == nil || !strings.Contains(node.Origin.Raw, `"accept_routes":true`) {
		t.Errorf("вкл: исходник без accept_routes: %+v", node.Origin)
	}
	if !readTailscaleRole(node).AcceptRoutes {
		t.Error("вкл: форма не читает записанное")
	}

	role.AcceptRoutes = false
	if err := applyTailscaleRole(node, role); err != nil {
		t.Fatalf("выкл: %v", err)
	}
	if _, ok := bodyOf(t, node)["accept_routes"]; ok {
		t.Errorf("выкл: поле не снято: %s", node.Body)
	}
	if strings.Contains(node.Origin.Raw, "accept_routes") {
		t.Errorf("выкл: поле осталось в исходнике: %s", node.Origin.Raw)
	}
}
