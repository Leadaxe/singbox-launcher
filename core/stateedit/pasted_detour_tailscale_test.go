package stateedit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
)

// SPEC 206 (паритет с LxBox #242): документ tailscale-endpoint + http с
// detour на него. До фикса вставка теряла endpoint молча, и http уходил
// напрямую. Один прогон: вставка в корень → сборка → ключ устройства в
// выпущенном state_directory → пересборка; отдельный endpoint; вставка в
// папку с занятым тегом; удаление источника убирает только его каталог.
func TestPastedDetourTargetKeepsTailscaleState(t *testing.T) {
	root := filepath.Join(t.TempDir(), "tailscale")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	prev := config.TailscaleStateDirRoot()
	config.SetTailscaleStateDirRoot(root)
	t.Cleanup(func() { config.SetTailscaleStateDirRoot(prev) })

	const issueDoc = `{"endpoints":[{"type":"tailscale","tag":"State-Record-Probe","control_url":"https://headscale.example.com","auth_key":"tskey-one-time","hostname":"test-phone"}],
	"outbounds":[{"type":"http","tag":"State-Proxy-Probe","server":"100.64.0.10","server_port":3128,"detour":"State-Record-Probe"}]}`

	type built struct {
		outbounds map[string]map[string]interface{}
		endpoints map[string]map[string]interface{}
	}
	build := func(st *state.State) built {
		t.Helper()
		pc := &config.ParserConfig{}
		pc.ParserConfig.Version = config.ParserConfigVersion
		for i := range st.Sources {
			pc.ParserConfig.Proxies = append(pc.ParserConfig.Proxies, st.Sources[i].ToProxySourceV4())
		}
		res, err := config.GenerateOutboundsFromParserConfig(pc, map[string]int{}, nil, config.DirectionBuildOptions{})
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		b := built{outbounds: map[string]map[string]interface{}{}, endpoints: map[string]map[string]interface{}{}}
		decode := func(s string, into map[string]map[string]interface{}) {
			if i := strings.Index(s, "{"); i > 0 {
				s = s[i:] // строка-комментарий над объектом
			}
			s = strings.TrimSuffix(strings.TrimSpace(s), ",")
			var m map[string]interface{}
			if err := json.Unmarshal([]byte(s), &m); err != nil {
				return // селекторы и прочее — не узлы
			}
			if tag, _ := m["tag"].(string); tag != "" {
				into[tag] = m
			}
		}
		for _, s := range res.OutboundsJSON {
			decode(s, b.outbounds)
		}
		for _, s := range res.EndpointsJSON {
			decode(s, b.endpoints)
		}
		return b
	}
	stateDir := func(b built, tag string) string {
		t.Helper()
		ep, ok := b.endpoints[tag]
		if !ok {
			t.Fatalf("endpoint %q не выпущен; endpoints: %v", tag, keys(b.endpoints))
		}
		dir, _ := ep["state_directory"].(string)
		if dir == "" || filepath.Dir(dir) != root {
			t.Fatalf("endpoint %q: state_directory %q вне корня %q", tag, dir, root)
		}
		return dir
	}
	enroll := func(dir, key string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "tailscaled.state"), []byte(key), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	enrolled := func(dir string) string {
		b, err := os.ReadFile(filepath.Join(dir, "tailscaled.state"))
		if err != nil {
			return ""
		}
		return string(b)
	}

	st := &state.State{}

	// --- 1. Документ issue в корень ---
	res, err := AddServers(st, nil, AddServersRequest{Input: issueDoc})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if len(res.Added) != 2 || len(res.Skipped) != 0 {
		t.Fatalf("вставка: ждали 2 узла, легло %+v, пропущено %+v", res.Added, res.Skipped)
	}
	var proxy, ts *state.Source
	for i := range st.Sources {
		switch st.Sources[i].Tag {
		case "State-Proxy-Probe":
			proxy = &st.Sources[i]
		case "State-Record-Probe":
			ts = &st.Sources[i]
		}
	}
	if proxy == nil || ts == nil {
		t.Fatalf("в корне нет пары узлов: %+v", st.Sources)
	}
	if proxy.Detour == nil || proxy.Detour.Tag != "State-Record-Probe" || proxy.Detour.FolderID != "" {
		t.Fatalf("http потерял detour на endpoint: %+v", proxy.Detour)
	}
	if ts.StateDirID == "" {
		t.Fatalf("endpoint без state_dir_id: каталог зависел бы от тега")
	}

	b := build(st)
	if got, _ := b.outbounds["State-Proxy-Probe"]["detour"].(string); got != "State-Record-Probe" {
		t.Fatalf("в конфиге http идёт не через endpoint: detour=%q", got)
	}
	issueDir := stateDir(b, "State-Record-Probe")
	enroll(issueDir, "device-key-issue")

	// Остановленная пересборка (GC каталогов) — ключ устройства на месте.
	b = build(st)
	if dir := stateDir(b, "State-Record-Probe"); dir != issueDir || enrolled(dir) != "device-key-issue" {
		t.Fatalf("пересборка потеряла регистрацию: каталог %q → %q, ключ %q", issueDir, dir, enrolled(dir))
	}

	// --- 2. Отдельный endpoint — свой каталог ---
	const standalone = `{"type":"tailscale","tag":"Standalone-TS","auth_key":"tskey-2"}`
	if _, err := AddServers(st, nil, AddServersRequest{Input: standalone}); err != nil {
		t.Fatalf("add standalone: %v", err)
	}
	b = build(st)
	soloDir := stateDir(b, "Standalone-TS")
	if soloDir == issueDir {
		t.Fatalf("два устройства в одном каталоге %q", soloDir)
	}
	enroll(soloDir, "device-key-solo")

	// --- 3. Тот же документ в папку, где тег endpoint уже занят ---
	folder := state.Source{ID: "01FOLDER", Node: state.Node{Kind: state.SourceKindFolder, Enabled: true}, Name: "F",
		Nodes: []state.Node{{Kind: state.SourceKindServer, Enabled: true, Tag: "State-Record-Probe",
			Body: json.RawMessage(`{"type":"socks","server":"10.0.0.1","server_port":1080}`)}}}
	st.Sources = append(st.Sources, folder)
	if _, err := AddServers(st, nil, AddServersRequest{Input: issueDoc, Folder: "01FOLDER"}); err != nil {
		t.Fatalf("add to folder: %v", err)
	}
	f := &st.Sources[len(st.Sources)-1]
	// Имя прокси занято корневым: одно имя на все свои серверы (NODE_LINK.md §3).
	var fProxy *state.Node
	for i := range f.Nodes {
		if f.Nodes[i].Tag == "State-Proxy-Probe #2" {
			fProxy = &f.Nodes[i]
		}
	}
	if fProxy == nil || fProxy.Detour == nil || fProxy.Detour.FolderID != "01FOLDER" || fProxy.Detour.Tag != "State-Record-Probe #2" {
		t.Fatalf("в папке detour не пошёл за уникализированным тегом: %+v", fProxy)
	}

	// --- 4. Удаление источника issue: уходит только его каталог ---
	kept := st.Sources[:0]
	for _, s := range st.Sources {
		if s.Kind == state.SourceKindServer && (s.Tag == "State-Proxy-Probe" || s.Tag == "State-Record-Probe") {
			continue
		}
		kept = append(kept, s)
	}
	st.Sources = kept
	build(st)
	if _, err := os.Stat(issueDir); !os.IsNotExist(err) {
		t.Fatalf("каталог удалённого endpoint остался: %v", err)
	}
	if enrolled(soloDir) != "device-key-solo" {
		t.Fatalf("удаление чужого источника задело отдельный endpoint")
	}
}

func keys(m map[string]map[string]interface{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
