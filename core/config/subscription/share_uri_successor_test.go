package subscription

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Узел в новой форме (WARP MASQUE на ядре 1.15) даёт ссылку своей схемы, а не
// отказ «тип ссылкой не выражается». Поля, которых в новой форме нет
// (публичный ключ), в ссылку не попадают.
func TestShareURIFromSuccessorForm(t *testing.T) {
	var want struct {
		Endpoints []map[string]interface{} `json:"endpoints"`
	}
	raw, err := os.ReadFile("../../../contract/corpus/successor/standard.expected.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if len(want.Endpoints) == 0 {
		t.Fatal("corpus gave no node in the new form")
	}
	for _, ep := range want.Endpoints {
		tag, _ := ep["tag"].(string)
		uri, err := ShareURIFromOutbound(ep)
		if err != nil {
			t.Fatalf("%s: %v", tag, err)
		}
		server, _ := ep["server"].(string)
		if !strings.HasPrefix(uri, "masque://"+server+":") || !strings.HasSuffix(uri, "#"+tag) {
			t.Errorf("%s: %s", tag, uri)
		}
	}
}
