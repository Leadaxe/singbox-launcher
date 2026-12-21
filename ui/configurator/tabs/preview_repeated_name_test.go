package tabs

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/config"
	corestate "singbox-launcher/core/state"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Два узла «QX» у провайдера (контракт 1.1.244, IDENTITY.md §1): разбор
// нумерует повтор ещё до модели, и в состав подписки второй ложится сырым
// тегом «QX #2». Отсюда окно узла, галка и Duplicate адресуют его тегом без
// особых случаев. Сквозной путь — разбор тела, merge, строки превью.
const repeatedNameBody = "vless://b831381d-6324-4d53-ad4f-8cda48b30811@1.1.1.1:443?security=tls&sni=a.com#QX\n" +
	"vless://b831381d-6324-4d53-ad4f-8cda48b30811@2.2.2.2:443?security=tls&sni=a.com#QX\n"

func fetchRepeatedNameSub(t *testing.T, sub *corestate.Source) {
	t.Helper()
	mat, err := config.MaterializeSubscriptionBody(sub.ID, []byte(repeatedNameBody), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	corestate.MergeSubscriptionNodes(sub, &corestate.SubFetchMaterial{Nodes: mat.Nodes}, true)
}

func nodeServer(t *testing.T, n *corestate.Node) string {
	t.Helper()
	if n == nil {
		t.Fatal("node not found")
	}
	var body struct {
		Server string `json:"server"`
	}
	if err := json.Unmarshal(n.Body, &body); err != nil {
		t.Fatal(err)
	}
	return body.Server
}

func TestRepeatedSubscriptionNameAddressedByOwnTag(t *testing.T) {
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{{
		Node: corestate.Node{Kind: corestate.SourceKindSubscription, Enabled: true},
		ID:   "SUB",
		URL:  "https://example.com/sub",
	}}}
	fetchRepeatedNameSub(t, &m.Sources[0])
	sub := &m.Sources[0]
	if len(sub.Nodes) != 2 || sub.Nodes[0].Tag != "QX" || sub.Nodes[1].Tag != "QX #2" {
		t.Fatalf("raw tags: %+v", sub.Nodes)
	}

	// Строка второго узла несёт свой сырой тег и свой финальный.
	emitted := config.EmitCanonicalSource(sub.ToProxySourceV4(), 0, map[string]int{})
	rows := buildPreviewRows(sub.Nodes, emitted.Nodes)
	if len(rows) != 2 || rows[1].RawTag != "QX #2" || rows[1].Node == nil || rows[1].Node.Tag != "QX #2" {
		t.Fatalf("rows: %+v", rows)
	}

	// Node info / клик по строке: окно адресует узел парой (подписка, тег).
	link := corestate.NodeLink{FolderID: sub.ID, Tag: rows[1].RawTag}
	if got := nodeServer(t, wizardmodels.FindNodeByLink(m, link)); got != "2.2.2.2" {
		t.Fatalf("node info of the second QX opens %s", got)
	}

	// Галка второго не задевает первый и переживает повторную заливку.
	setNodeEnabled(sub, rows[1].RawTag, false)
	if !sub.Nodes[0].Enabled || sub.Nodes[1].Enabled {
		t.Fatalf("toggle: first=%v second=%v", sub.Nodes[0].Enabled, sub.Nodes[1].Enabled)
	}
	fetchRepeatedNameSub(t, sub)
	if !sub.Nodes[0].Enabled || sub.Nodes[1].Enabled || sub.Nodes[1].Tag != "QX #2" {
		t.Fatalf("after refetch: %+v", sub.Nodes)
	}

	// Duplicate второго — копия 2.2.2.2 с именем «QX #3».
	name, err := wizardbusiness.DuplicateNode(m, 0, rows[1].RawTag)
	if err != nil || name != "QX #3" {
		t.Fatalf("duplicate: %q, %v", name, err)
	}
	if len(m.Sources) != 2 {
		t.Fatalf("sources: %d", len(m.Sources))
	}
	if got := nodeServer(t, &m.Sources[1].Node); got != "2.2.2.2" {
		t.Fatalf("copy body server %s", got)
	}
}
