package build

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestBuildOutboundsSection_SaveIsPlainJSON — Save (forPreview=false): секция
// — обычный JSON-массив без комментариев (маркеры старого визарда убраны):
// сначала сгенерированные элементы, затем статика шаблона.
func TestBuildOutboundsSection_SaveIsPlainJSON(t *testing.T) {
	got, err := BuildOutboundsSection(json.RawMessage(`[]`), nil, false, PreviewStats{})
	if err != nil {
		t.Fatalf("BuildOutboundsSection: %v", err)
	}
	if got != "[\n  ]" {
		t.Fatalf("empty section = %q", got)
	}

	tmpl := json.RawMessage(`[{"type":"direct","tag":"direct"}]`)
	gens := []string{`{"type":"vless","tag":"node-1"},`, `{"type":"trojan","tag":"node-2"}`}
	got, err = BuildOutboundsSection(tmpl, gens, false, PreviewStats{NodesCount: 2})
	if err != nil {
		t.Fatalf("BuildOutboundsSection: %v", err)
	}
	if strings.Contains(got, "/*") || strings.Contains(got, "//") {
		t.Fatalf("comments in a saved section: %s", got)
	}
	var arr []map[string]interface{}
	if err := json.Unmarshal([]byte(got), &arr); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, got)
	}
	if len(arr) != 3 || arr[0]["tag"] != "node-1" || arr[1]["tag"] != "node-2" || arr[2]["tag"] != "direct" {
		t.Fatalf("order = %v", arr)
	}

	ep, err := BuildEndpointsSection(json.RawMessage(`[]`), []string{"{\n  \"type\": \"wireguard\",\n  \"tag\": \"wg\"\n}"}, false, PreviewStats{})
	if err != nil {
		t.Fatalf("BuildEndpointsSection: %v", err)
	}
	if err := json.Unmarshal([]byte(ep), &arr); err != nil || len(arr) != 1 {
		t.Fatalf("endpoints not JSON: %v\n%s", err, ep)
	}
}

// TestBuildOutboundsSection_PreviewWithGenerated — preview=true и небольшое
// число нод → они вставляются между маркерами.
func TestBuildOutboundsSection_PreviewWithGenerated(t *testing.T) {
	gens := []string{
		`{"type":"vless","tag":"node-1"}`,
		`{"type":"trojan","tag":"node-2"}`,
	}
	got, err := BuildOutboundsSection(json.RawMessage(`[]`), gens, true, PreviewStats{NodesCount: 2})
	if err != nil {
		t.Fatalf("BuildOutboundsSection: %v", err)
	}
	for _, g := range gens {
		if !strings.Contains(got, g) {
			t.Errorf("generated entry missing: %q\nfull: %s", g, got)
		}
	}
}

// TestBuildOutboundsSection_PreviewLargeIsTruncated — preview > порога
// заменяется на сводный комментарий (без поэлементного вывода).
func TestBuildOutboundsSection_PreviewLargeIsTruncated(t *testing.T) {
	gens := make([]string, 100)
	for i := range gens {
		gens[i] = `{"type":"vless"}`
	}
	stats := PreviewStats{NodesCount: 4000, LocalSelectorsCount: 5, GlobalSelectorsCount: 10}
	got, err := BuildOutboundsSection(json.RawMessage(`[]`), gens, true, stats)
	if err != nil {
		t.Fatalf("BuildOutboundsSection: %v", err)
	}
	// должна быть text-сводка, а не поэлементные ноды
	if !strings.Contains(got, "Generated: 4000 nodes") {
		t.Errorf("preview truncation summary missing: %s", got)
	}
	if !strings.Contains(got, "Total outbounds: 100") {
		t.Errorf("total-outbounds line missing: %s", got)
	}
	// и не должно быть поэлементного вывода
	if strings.Count(got, `"type":"vless"`) > 0 {
		t.Errorf("preview should NOT inline nodes when over threshold: %s", got)
	}
}

// TestBuildOutboundsSection_PreviewWithStatic — preview с одновременно
// generated + static; запятая между ними.
func TestBuildOutboundsSection_PreviewWithStatic(t *testing.T) {
	gens := []string{`{"type":"vless","tag":"v1"}`}
	tmpl := json.RawMessage(`[{"type":"direct","tag":"direct"}]`)
	got, err := BuildOutboundsSection(tmpl, gens, true, PreviewStats{NodesCount: 1})
	if err != nil {
		t.Fatalf("BuildOutboundsSection: %v", err)
	}
	if !strings.Contains(got, `"v1"`) || !strings.Contains(got, `"direct"`) {
		t.Errorf("expected both v1 and direct: %s", got)
	}
}

// TestBuildEndpointsSection_PreviewLargeIsTruncated — endpoints превышают порог.
func TestBuildEndpointsSection_PreviewLargeIsTruncated(t *testing.T) {
	gens := make([]string, 50)
	for i := range gens {
		gens[i] = `{"type":"wireguard"}`
	}
	got, err := BuildEndpointsSection(json.RawMessage(`[]`), gens, true,
		PreviewStats{EndpointsCount: 200})
	if err != nil {
		t.Fatalf("BuildEndpointsSection: %v", err)
	}
	if !strings.Contains(got, "Generated: 200 endpoints") {
		t.Errorf("truncation summary missing: %s", got)
	}
}

// TestBuildEndpointsSection_PreviewWithGenerated — preview с одним endpoint.
func TestBuildEndpointsSection_PreviewWithGenerated(t *testing.T) {
	gens := []string{`{"type":"wireguard","tag":"wg-home"}`}
	got, err := BuildEndpointsSection(json.RawMessage(`[]`), gens, true,
		PreviewStats{EndpointsCount: 1})
	if err != nil {
		t.Fatalf("BuildEndpointsSection: %v", err)
	}
	if !strings.Contains(got, `"wg-home"`) {
		t.Errorf("generated endpoint missing: %s", got)
	}
}

// TestBuildOutboundsSection_TrailingCommaWhenStaticFollows — динамическая
// нода имеет запятую если за ней static; не имеет если ничего нет.
func TestBuildOutboundsSection_TrailingCommaWhenStaticFollows(t *testing.T) {
	gens := []string{`{"type":"vless","tag":"v1"}`}
	// Без static: запятой после v1 быть не должно.
	got1, _ := BuildOutboundsSection(json.RawMessage(`[]`), gens, true, PreviewStats{NodesCount: 1})
	// Найдём строку c v1 и убедимся что она без trailing-запятой.
	for _, line := range strings.Split(got1, "\n") {
		if strings.Contains(line, `"v1"`) {
			if strings.HasSuffix(strings.TrimRight(line, " "), ",") {
				t.Errorf("no static → no trailing comma; got line: %q", line)
			}
		}
	}
	// Со static: запятая должна быть.
	tmpl := json.RawMessage(`[{"type":"direct"}]`)
	got2, _ := BuildOutboundsSection(tmpl, gens, true, PreviewStats{NodesCount: 1})
	for _, line := range strings.Split(got2, "\n") {
		if strings.Contains(line, `"v1"`) {
			if !strings.HasSuffix(strings.TrimRight(line, " "), ",") {
				t.Errorf("static follows → expect trailing comma; got line: %q", line)
			}
		}
	}
}
