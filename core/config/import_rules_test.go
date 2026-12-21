package config

import (
	"encoding/json"
	"strings"
	"testing"

	"singbox-launcher/core/config/importrules"
	"singbox-launcher/core/state"
)

// TestImportRules_SubscriptionToBuiltOutbound — весь путь данных SPEC 213:
// тело подписки → разбор → правила → merge → запись состояния → узел сборки.
// Сценарий issue #169 (порт 52006 без имени сервера), повторное обновление,
// переименование, выключение правилом и снятие правил.
func TestImportRules_SubscriptionToBuiltOutbound(t *testing.T) {
	const uuid = "11111111-1111-1111-1111-111111111111"
	body := strings.Join([]string{
		"vless://" + uuid + "@192.0.2.1:52006?encryption=none&security=tls&type=tcp#NL-1",
		"vless://" + uuid + "@192.0.2.2:443?encryption=none&security=tls&sni=own.example&type=tcp#DE-1",
		"vless://" + uuid + "@192.0.2.3:443?encryption=none&security=tls&sni=own.example&type=tcp#RU-trial",
	}, "\n")

	var rules []importrules.Rule
	if err := json.Unmarshal([]byte(`[
		{"conditions":[{"path":"server_port","op":"equals","pattern":"52006"}],
		 "action":"replace","target_path":"tls.server_name","replacement":"host.example"},
		{"conditions":[{"path":"server_port","op":"equals","pattern":"52006"}],
		 "action":"replace","target_path":"tls.insecure","replacement":"true"},
		{"conditions":[{"path":"tag","op":"matches","pattern":"^(NL)-(\\d)$"}],
		 "action":"replace","target_path":"tag","replacement":"Holland $2"},
		{"conditions":[{"path":"tag","op":"contains","pattern":"trial"}],"action":"disable"}
	]`), &rules); err != nil {
		t.Fatal(err)
	}

	src := state.NewSubscriptionSource("P", "https://example/sub")
	src.ID = "SUB1"
	src.ImportRules = rules

	update := func() {
		t.Helper()
		mat, err := MaterializeSubscriptionBody(src.ID, []byte(body), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		marks, warns := ApplyImportRules(mat.Nodes, src.ActiveImportRules())
		if len(warns) != 0 {
			t.Fatalf("предупреждения правил: %v", warns)
		}
		state.MergeSubscriptionNodes(&src, &state.SubFetchMaterial{Nodes: mat.Nodes, RuleDisabled: marks}, true)
		src.UpdateStatus = &state.SubUpdateStatus{ImportRulesApplied: src.ImportRulesFingerprint()}
		// Через запись и загрузку состояния: правила и их след обязаны
		// пережить перезапуск.
		raw, err := (&state.State{Sources: []state.Source{src}}).MarshalV8()
		if err != nil {
			t.Fatal(err)
		}
		back, err := state.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		src = back.Sources[0]
		if len(src.ImportRules) != len(rules) || src.ImportRulesStale() {
			t.Fatalf("после перезапуска: правил %d из %d, stale=%v", len(src.ImportRules), len(rules), src.ImportRulesStale())
		}
	}
	// built — узлы сборки: финальный тег → JSON узла.
	built := func() map[string]map[string]interface{} {
		t.Helper()
		out := map[string]map[string]interface{}{}
		for _, n := range EmitCanonicalSource(src.ToProxySourceV4(), 0, map[string]int{}).Nodes {
			js, err := GenerateNodeJSON(n)
			if err != nil {
				t.Fatal(err)
			}
			js = js[strings.Index(js, "{") : strings.LastIndex(js, "}")+1]
			var m map[string]interface{}
			if err := json.Unmarshal([]byte(js), &m); err != nil {
				t.Fatalf("%v: %s", err, js)
			}
			out[n.Tag] = m
			// Переименование правилом ссылок не рвёт: узел адресуется сырым
			// тегом.
			if n.Tag == "Holland 1" && NodeIdentity(n) != "NL-1" {
				t.Errorf("идентичность узла %q, ожидалась NL-1", NodeIdentity(n))
			}
		}
		return out
	}

	for pass := 1; pass <= 2; pass++ {
		update()
		nodes := built()
		if len(nodes) != 2 {
			t.Fatalf("проход %d: узлы сборки %v, ожидались два", pass, nodes)
		}
		nl := nodes["Holland 1"]
		if nl == nil {
			t.Fatalf("проход %d: нет переименованного узла: %v", pass, nodes)
		}
		tls, _ := nl["tls"].(map[string]interface{})
		if tls["server_name"] != "host.example" || tls["insecure"] != true {
			t.Errorf("проход %d: tls = %v", pass, tls)
		}
		if de, _ := nodes["DE-1"]["tls"].(map[string]interface{}); de["server_name"] != "own.example" {
			t.Errorf("проход %d: узел мимо правила изменён: %v", pass, de)
		}
		if src.Nodes[0].Tag != "NL-1" {
			t.Errorf("проход %d: сырой тег %q — идентичность узла правило менять не вправе", pass, src.Nodes[0].Tag)
		}
		if n := len(src.Nodes[0].RuleChanges); n != 3 {
			t.Errorf("проход %d: следов %d, ожидалось 3: %v", pass, n, src.Nodes[0].RuleChanges)
		}
		if n := src.Nodes[2]; n.Enabled || !n.DisabledByRule {
			t.Errorf("проход %d: узел trial не выключен правилом", pass)
		}
	}

	// Правила сняты: тела провайдера, выключенный правилом узел включён,
	// выключенный человеком — нет.
	src.Nodes[1].SetNodeEnabled(false)
	src.SetImportRulesOn(false)
	update()
	if src.Nodes[1].Enabled || !src.Nodes[2].Enabled || src.Nodes[2].DisabledByRule {
		t.Errorf("после снятия правил: DE enabled=%v, RU enabled=%v", src.Nodes[1].Enabled, src.Nodes[2].Enabled)
	}
	if n := src.Nodes[0]; n.RuleTag != "" || len(n.RuleChanges) != 0 || strings.Contains(string(n.Body), "host.example") {
		t.Errorf("после снятия правил остался их след: %+v", n.NodeRuleMarks)
	}
}
