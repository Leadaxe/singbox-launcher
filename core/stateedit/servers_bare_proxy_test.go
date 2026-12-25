package stateedit

import (
	"testing"

	"singbox-launcher/core/state"
)

// Обычные адреса HTTP(S)-прокси добавляются так же, как в поле добавления:
// список — серверы, одиночный адрес в корне — подписка, в папке — сервер.
func TestAddServersBareProxies(t *testing.T) {
	const one, two = "https://alice:secret@proxy.example.com:8443#Office", "http://192.0.2.7:3128"
	for _, x := range []struct {
		name, folder, input string
		types               []string
		skipped             int
	}{
		{"a list in the root", "", one + "\n" + two, []string{"http", "http"}, 0},
		{"one in the root", "", one, nil, 1},
		{"one in a folder", "F", one, []string{"http"}, 0},
		{"by the scheme of a proxy", "", "proxy-" + one, []string{"http"}, 0},
		{"with a path", "F", "https://sub.example.com:8443/list", nil, 1},
	} {
		st := &state.State{Sources: []state.Source{{ID: "F", Node: state.Node{Kind: state.SourceKindFolder, Enabled: true}, Name: "F"}}}
		res, err := AddServers(st, nil, AddServersRequest{Input: x.input, Folder: x.folder})
		if err != nil {
			t.Errorf("%s: %v", x.name, err)
			continue
		}
		var types []string
		for _, a := range res.Added {
			types = append(types, a.Type)
		}
		if len(types) != len(x.types) || len(res.Skipped) != x.skipped || len(types) > 0 && types[0] != x.types[0] {
			t.Errorf("%s: added %v, skipped %+v", x.name, types, res.Skipped)
		}
	}
}
