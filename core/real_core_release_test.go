package core

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	fynetest "fyne.io/fyne/v2/test"

	"singbox-launcher/api"
	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// The pinned core the way a user gets it: downloaded, checked, started and
// stopped by the code of the launcher. These tests download and start cores, so
// they run in CI only: REAL_CORE_TEST=1. REAL_CORE_PREVIOUS is the version of the
// previous core: the update goes over it and the answers of the two are compared.

func requireRealCoreTest(t *testing.T) {
	t.Helper()
	if os.Getenv("REAL_CORE_TEST") == "" {
		t.Skip("REAL_CORE_TEST is not set")
	}
}

func previousRealCore(t *testing.T) string {
	t.Helper()
	v := os.Getenv("REAL_CORE_PREVIOUS")
	if v == "" {
		t.Skip("REAL_CORE_PREVIOUS is not set")
	}
	return v
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// captureLauncherLog collects the log of the launcher and prints it on failure.
func captureLauncherLog(t *testing.T) *lockedBuffer {
	t.Helper()
	out := &lockedBuffer{}
	prevLevel, prevOut := debuglog.GlobalLevel, log.Writer()
	debuglog.GlobalLevel = debuglog.LevelInfo
	log.SetOutput(out)
	t.Cleanup(func() {
		debuglog.GlobalLevel = prevLevel
		log.SetOutput(prevOut)
		if t.Failed() {
			t.Logf("launcher log:\n%s", out.String())
		}
	})
	return out
}

// newRealCoreLauncher — a launcher without windows on its own data directory,
// wired to its core like NewAppController does it.
func newRealCoreLauncher(t *testing.T) *spec129Launcher {
	t.Helper()
	l := newSpec129Launcher(t)
	ac := l.ac
	fs := ac.FileService
	fs.Layout.Logs = paths.LogDir(t.TempDir())
	fs.SingboxBundledPath = filepath.Join(fs.Layout.Data.Bin(), platform.GetExecutableNames())
	fs.SingboxPath = fs.SingboxBundledPath
	fs.ChildLogPath = filepath.Join(string(fs.Layout.Logs), constants.ChildLogFileName)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ac.ctx = ctx
	ac.RunningState = &RunningState{controller: ac}
	ac.ProcessService = NewProcessService(ac)
	ac.backend = NewLegacyBackend(ac)

	version, tags, chain, target := config.CoreVersionProbe, config.CoreBuildTagsProbe, config.ChainSupportProbe, build.CoreVersionForTarget
	config.CoreVersionProbe, config.CoreBuildTagsProbe = ac.coreVersionForBuildGate, ac.CoreBuildTags
	config.ChainSupportProbe, build.CoreVersionForTarget = ac.CoreSupportsChain, ac.coreVersionForTarget
	t.Cleanup(func() {
		config.CoreVersionProbe, config.CoreBuildTagsProbe = version, tags
		config.ChainSupportProbe, build.CoreVersionForTarget = chain, target
	})
	return l
}

// installRealCore presses Download: version "" is the pinned one.
func installRealCore(t *testing.T, ac *AppController, version string) {
	t.Helper()
	want := version
	if want == "" {
		want = constants.RequiredCoreVersion
	}
	progress := make(chan DownloadProgress, 100)
	go ac.DownloadCore(context.Background(), version, progress)
	var last DownloadProgress
	for p := range progress {
		last = p
	}
	if last.Status != "done" {
		t.Fatalf("download of %s: %+v", want, last)
	}
	got, err := ac.GetInstalledCoreVersion()
	if err != nil || got != want {
		t.Fatalf("installed core answers %q, %v; want %s", got, err, want)
	}
	if ac.FileService.SingboxPath != ac.FileService.SingboxBundledPath {
		t.Fatalf("the launcher uses %s, not the downloaded core", ac.FileService.SingboxPath)
	}
}

// TestRealCoreDownload — Download over the previous core.
func TestRealCoreDownload(t *testing.T) {
	requireRealCoreTest(t)
	logs := captureLauncherLog(t)
	ac := newRealCoreLauncher(t).ac
	if v := os.Getenv("REAL_CORE_PREVIOUS"); v != "" {
		installRealCore(t, ac, v)
	}
	installRealCore(t, ac, "")
	asset, err := directAssetName(constants.RequiredCoreVersion)
	if err != nil {
		t.Fatal(err)
	}
	if want := asset + " matches " + targetCoreSumsFile; !strings.Contains(logs.String(), want) {
		t.Errorf("no %q in the launcher log", want)
	}
	files, _ := filepath.Glob(filepath.Join(ac.FileService.Layout.Data.Bin(), "*"))
	for _, f := range files {
		if strings.HasSuffix(f, ".old") || strings.HasSuffix(f, ".new") {
			t.Errorf("left behind: %s", f)
		}
	}
	tags, _ := ac.CoreBuildTags()
	t.Logf("%s/%s: %s; tags %s; files %v", runtime.GOOS, runtime.GOARCH, asset, strings.Join(tags, ","), files)
}

// TestRealCoreAssets — the release has the core for every platform the launcher
// asks for, and each archive matches its checksum. Nothing is started.
func TestRealCoreAssets(t *testing.T) {
	requireRealCoreTest(t)
	captureLauncherLog(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	ac := newRealCoreLauncher(t).ac
	version := constants.RequiredCoreVersion
	for _, c := range []struct{ goos, goarch, platform, note string }{
		{"windows", "386", "", "Windows 7"},
		{"windows", "amd64", "", ""},
		{"windows", "arm64", "", ""},
		{"darwin", "amd64", "", ""},
		{"darwin", "arm64", "", ""},
		// The suffix comes from the table of old macOS, the download is the same.
		{"darwin", "amd64", strings.TrimSuffix(localAssetSuffix("darwin", "amd64", "12.7.6"), ".tar.gz"), "macOS 12 and older"},
		{"linux", "amd64", "", ""},
		{"linux", "arm64", "", ""},
		{"linux", "arm", "", ""},
		{"linux", "386", "", ""},
		{"linux", "riscv64", "", ""},
		{"linux", "mips", "", ""},
		{"linux", "mipsle", "", ""},
		{"linux", "arm64", "linux-arm64", "packed"},
		{"linux", "mipsle", "linux-mipsle-softfloat", "packed"},
	} {
		progress := make(chan DownloadProgress, 100)
		go func() {
			for range progress {
			}
		}()
		got, err := ac.DownloadCoreForTarget(context.Background(), version, c.goos, c.goarch, c.platform, c.note == "packed", progress)
		if err != nil || !got.SumsVerified || got.PackedFallback {
			t.Errorf("%s/%s %s: %+v, %v", c.goos, c.goarch, c.note, got, err)
			continue
		}
		t.Logf("%s/%s %s: %s, checksum matches", c.goos, c.goarch, c.note, got.Asset)
		_ = os.Remove(got.Path)
	}
}

type corpusNode struct {
	name string
	body json.RawMessage
}

// corpusSources — every subscription body and link of the contract corpus as a
// subscription; the keys in the corpus are invented.
func corpusSources(t *testing.T) ([]state.Source, []corpusNode) {
	t.Helper()
	root := filepath.Join("..", "contract", "corpus")
	var files []string
	for _, dir := range []string{"uri", "body"} {
		if err := filepath.Walk(filepath.Join(root, dir), func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() && (strings.HasSuffix(p, ".uri") || strings.HasSuffix(p, ".body")) {
				files = append(files, p)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	sort.Strings(files)
	var sources []state.Source
	var nodes []corpusNode
	for i, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		for strings.HasPrefix(strings.TrimSpace(text), "#") {
			_, text, _ = strings.Cut(strings.TrimSpace(text), "\n")
		}
		body := []byte(text)
		if decoded, err := subscription.DecodeSubscriptionContent(body); err == nil && len(decoded) > 0 {
			body = decoded
		}
		id := fmt.Sprintf("01REALCORE%016d", i)
		mat, err := config.MaterializeSubscriptionBody(id, body, nil, 0)
		if err != nil || mat == nil || mat.Supported == 0 {
			continue // the corpus keeps broken bodies too
		}
		name, _ := filepath.Rel(root, path)
		src := state.NewSubscriptionSource(filepath.ToSlash(name), "https://corpus.invalid/"+fmt.Sprint(i))
		src.ID = id
		state.MergeSubscriptionNodes(&src, &state.SubFetchMaterial{Nodes: mat.Nodes}, true)
		sources = append(sources, src)
		for _, n := range mat.Nodes {
			if n.Kind == state.SourceKindServer && len(n.Body) > 0 {
				nodes = append(nodes, corpusNode{src.Name + " " + n.Tag, n.Body})
			}
		}
	}
	// Bodies as people wrote them, past the parser: the core alone decides.
	for _, dir := range []string{"body/singbox", "authored"} {
		list, _ := filepath.Glob(filepath.Join(root, dir, "*.body"))
		for _, path := range list {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var lines []string
			for _, line := range strings.Split(string(raw), "\n") {
				if !strings.HasPrefix(strings.TrimSpace(line), "#") {
					lines = append(lines, line)
				}
			}
			var doc any
			if json.Unmarshal([]byte(strings.Join(lines, "\n")), &doc) != nil {
				continue
			}
			for i, obj := range typedObjects(doc) {
				one, _ := json.Marshal(obj)
				nodes = append(nodes, corpusNode{fmt.Sprintf("raw %s/%s #%d", dir, filepath.Base(path), i), one})
			}
		}
	}
	return sources, nodes
}

func slicesWithout(sources []state.Source, name string) []state.Source {
	var out []state.Source
	for _, s := range sources {
		if !strings.Contains(s.Name, name) {
			out = append(out, s)
		}
	}
	return out
}

func typedObjects(doc any) []map[string]any {
	var out []map[string]any
	switch v := doc.(type) {
	case []any:
		for _, x := range v {
			out = append(out, typedObjects(x)...)
		}
	case map[string]any:
		if kind, _ := v["type"].(string); kind != "" {
			return []map[string]any{v}
		}
		for _, key := range []string{"outbounds", "endpoints"} {
			if v[key] != nil {
				out = append(out, typedObjects(v[key])...)
			}
		}
	}
	return out
}

var checkNoise = regexp.MustCompile(`(?m)^.*?(FATAL|ERROR|WARN)\[\d+\] `)

// checkNodeAlone — the answer of the core to a config of one node, "" — accepted.
func checkNodeAlone(t *testing.T, binary, version string, body json.RawMessage) string {
	var node map[string]any
	if err := json.Unmarshal(body, &node); err != nil {
		return "not an object"
	}
	kind, _ := node["type"].(string)
	if kind == "selector" || kind == "urltest" || kind == "chain" {
		return "" // a group has no members here
	}
	node["tag"] = "node"
	cfg := map[string]any{"log": map[string]any{"level": "error"}, "outbounds": []any{map[string]any{"type": "direct", "tag": "direct-out"}}}
	if config.IsEndpointScheme(kind) {
		cfg["endpoints"] = []any{node}
	} else {
		cfg["outbounds"] = append(cfg["outbounds"].([]any), node)
	}
	dir, err := os.MkdirTemp("", "real-core-check-")
	if err != nil {
		t.Error(err)
		return err.Error()
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "config.json")
	raw, _ := json.Marshal(cfg)
	raw = config.GateConfigJSONForCore(raw, version) // the form of this core
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Error(err)
	}
	err = validateConfigViaSingBox(binary, path)
	if err == nil {
		return ""
	}
	msg := strings.ReplaceAll(err.Error(), path, "config.json")
	return strings.TrimSpace(checkNoise.ReplaceAllString(msg, ""))
}

// TestRealCoreChecksSameAsPrevious — what the previous core accepted the pinned
// one accepts too: node by node, and in the config the launcher builds of all of
// them with every rule preset of the template.
// The same for the core a person may choose, against the pinned one.
func TestRealCoreChecksSameAsPrevious(t *testing.T) {
	requireRealCoreTest(t)
	for _, pair := range [][2]string{{previousRealCore(t), constants.RequiredCoreVersion}, {constants.RequiredCoreVersion, constants.PreviewCoreVersion}} {
		t.Run(pair[1], func(t *testing.T) { checksSame(t, pair[0], pair[1]) })
	}
}

func checksSame(t *testing.T, previous, next string) {
	captureLauncherLog(t)
	sources, nodes := corpusSources(t)
	if _, isNew := parseNewLine(next); isNew {
		// Broken servers of a type that only the newer core has.
		sources = slicesWithout(sources, "masque_client_invalid")
	}
	// As in the launcher: cores since 1.15.0-lx.1-rc.16 refuse two Tailscale servers
	// with one state folder.
	root := config.TailscaleStateDirRoot()
	config.SetTailscaleStateDirRoot(t.TempDir())
	t.Cleanup(func() { config.SetTailscaleStateDirRoot(root) })
	launchers := []*spec129Launcher{newRealCoreLauncher(t), newRealCoreLauncher(t)}
	installRealCore(t, launchers[0].ac, previous)
	installRealCore(t, launchers[1].ac, next)

	versions := []string{previous, next}
	_, wasNew := parseNewLine(previous)
	_, isNew := parseNewLine(next)
	otherLine := wasNew != isNew
	// 1.14.11-lx.62 checks the keys of AmneziaWG in check and knows the tag <c>.
	otherAWG := !wasNew && !nodeflow.CoreAtLeast(previous, "1.14.11-lx.62")
	// Broken nodes 1.14 before lx.62 found out only at the start, 1.15 names them in check: the
	// build switches such a node off by the answer of the core. A jump server is not
	// in the config of one node. The dialers of Tailscale are not sent to 1.14 at all.
	strict := regexp.MustCompile(`invalid key length|hex string does not fit the slice|headers must not overlap|h1 and h2 must not overlap|handshake[._]detour: unknown outbound|.(derp|wireguard)_dialer\.detour. (requires|conflicts)`)
	// The older line has no such type: the gate leaves the node out and the core has
	// nothing to judge. A broken body is then refused only by the newer one.
	onlyNew := regexp.MustCompile(`"type":\s*"masque-client"|"handshake_detour_warmup":\s*"`)
	answers := make([][2]string, len(nodes))
	queue := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < runtime.NumCPU(); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range queue {
				for k, l := range launchers {
					answers[i][k] = checkNodeAlone(t, l.ac.FileService.SingboxPath, versions[k], nodes[i].body)
				}
			}
		}()
	}
	for i := range nodes {
		queue <- i
	}
	close(queue)
	wg.Wait()
	accepted, kinds := 0, map[string]int{}
	for i, a := range answers {
		if a[1] == "" {
			accepted++
			var node struct {
				Type string `json:"type"`
			}
			_ = json.Unmarshal(nodes[i].body, &node)
			kinds[node.Type]++
		}
		switch {
		case a[0] == a[1]:
		case a[0] == "" && otherLine && onlyNew.Match(nodes[i].body):
			t.Logf("the older core does not get it, %s: %s", nodes[i].name, a[1])
		case a[0] == "" && (otherLine || otherAWG) && strict.MatchString(a[1]):
			t.Logf("the new core names it earlier, %s: %s", nodes[i].name, a[1])
		case a[0] == "":
			t.Errorf("only the new core rejects %s: %s\n%s", nodes[i].name, a[1], nodes[i].body)
		case a[1] == "":
			t.Logf("only the previous core rejects %s: %s", nodes[i].name, a[0])
		default:
			t.Logf("another reason for %s:\n  was: %s\n  now: %s", nodes[i].name, a[0], a[1])
		}
	}
	t.Logf("nodes one by one: %d, accepted %d: %v", len(nodes), accepted, kinds)
	for _, kind := range []string{"openvpn-client", "openconnect", "masque", "hysteria2", "wireguard"} {
		if kinds[kind] == 0 {
			t.Errorf("no accepted node of the type %s: nothing was checked", kind)
		}
	}

	// All nodes in one config, TUN on as by default, groups of every mode.
	var configs, rejected [2]string
	for k, l := range launchers {
		config.CoreVersionProbe, config.CoreBuildTagsProbe = l.ac.coreVersionForBuildGate, l.ac.CoreBuildTags
		config.ChainSupportProbe, build.CoreVersionForTarget = l.ac.CoreSupportsChain, l.ac.coreVersionForTarget
		s := state.New()
		s.Sources = sources
		s.Directions = realCoreDirections()
		s.Vars = []state.SettingVar{{Name: "clash_secret", Value: "s"}, {Name: "proxy_in_password", Value: "p"}, {Name: "enable_proxy_in", Value: "true"}}
		for _, p := range l.td.Presets {
			r := state.NewPresetRule(p.ID, nil)
			r.Enabled = true
			s.Rules = append(s.Rules, r)
		}
		if err := s.Save(l.statePath); err != nil {
			t.Fatal(err)
		}
		l.ac.SetCoreRejectDecider(func(int, <-chan struct{}) bool { return true })
		if err := l.ac.RebuildConfigIfDirty(true); err != nil {
			t.Fatalf("build for core %d: %v", k, err)
		}
		raw, err := os.ReadFile(l.configPath)
		if err != nil {
			t.Fatal(err)
		}
		dataDir, _ := json.Marshal(string(l.ac.FileService.Layout.Data))
		configs[k] = strings.ReplaceAll(string(raw), strings.Trim(string(dataDir), `"`), "DATA")
		saved, err := state.Load(l.statePath)
		if err != nil {
			t.Fatal(err)
		}
		var off []string
		for _, src := range saved.Sources {
			for _, n := range src.Nodes {
				if !n.Enabled {
					off = append(off, src.Name+" "+n.Tag)
				}
			}
		}
		rejected[k] = strings.Join(off, "\n")
		t.Logf("core %d: config of %d bytes accepted, nodes switched off by its answer: %d\n%s", k, len(raw), len(off), rejected[k])
	}
	if rejected[0] != rejected[1] {
		t.Error("the cores reject different nodes")
	}
	if !otherLine && !otherAWG && configs[0] != configs[1] {
		t.Error("the configs for the two cores differ")
	}
}

// realCoreDirections — the group of the template and an urltest of every mode.
func realCoreDirections() []configtypes.Direction {
	dirs := []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
	for _, mode := range []string{"", "balancer", "hold", "failover"} {
		dirs = append(dirs, configtypes.Direction{
			Tag: strings.TrimSuffix("dir-"+mode, "-"), Type: "selector", AddOutbounds: []string{"direct-out"},
			Options: map[string]interface{}{"interrupt_exist_connections": true},
			Auto:    &configtypes.DirectionAuto{Mode: mode, URL: "@urltest_url", Interval: "@urltest_interval"},
		})
	}
	return dirs
}

func freeRealCorePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port
}

// startNamedExit — an HTTP proxy that answers every request itself with its name.
func startNamedExit(t *testing.T, name string) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				r := bufio.NewReader(conn)
				req, err := http.ReadRequest(r)
				if err != nil || req.Method != http.MethodConnect {
					return
				}
				_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\n\r\n")
				if _, err := http.ReadRequest(r); err != nil {
					return
				}
				_, _ = fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(name), name)
			}()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

// offlineNodes — nodes of the protocols that keep a tunnel, with the invented keys
// of the corpus. Their servers are closed ports of this machine.
func offlineNodes(t *testing.T) []map[string]any {
	t.Helper()
	sources, _ := corpusSources(t)
	var out []map[string]any
	for _, want := range []string{
		"body/ovpn/tls_basic.body", "body/singbox/openconnect_endpoint.body",
		"body/singbox/endpoints_wireguard.body", "body/wgconf/ini_awg_full.body",
		"uri/masque/default_vhttp_h3.uri", "uri/wireguard/warp_masquerade_ip_id_ib.uri",
		"obfs=salamander",
	} {
		found := false
		for _, src := range sources {
			if src.Name != want && !(want == "obfs=salamander" && strings.HasPrefix(src.Name, "uri/hysteria2/")) {
				continue
			}
			for _, n := range src.Nodes {
				if n.Kind != state.SourceKindServer || (want == "obfs=salamander" && !bytes.Contains(n.Body, []byte("salamander"))) {
					continue
				}
				var node map[string]any
				if err := json.Unmarshal(n.Body, &node); err != nil {
					t.Fatal(err)
				}
				toLoopback(node)
				delete(node, "x_future_key") // the corpus checks here that unknown keys are kept
				if node["i3"] == "<c>" {
					delete(node, "i3") // check accepts it, a start does not
				}
				node["tag"] = fmt.Sprintf("offline-%d-%v", len(out), node["type"])
				out = append(out, node)
				found = true
				break
			}
			if found {
				break
			}
		}
		if !found {
			t.Errorf("the corpus has no node for %s", want)
		}
	}
	return out
}

func toLoopback(node map[string]any) {
	if s, ok := node["server"].(string); ok {
		if strings.HasPrefix(s, "https://") {
			node["server"] = "https://127.0.0.1:9"
		} else {
			node["server"] = "127.0.0.1"
		}
	}
	for _, key := range []string{"servers", "peers"} {
		list, _ := node[key].([]any)
		for _, x := range list {
			m, _ := x.(map[string]any)
			if m["server"] != nil {
				m["server"] = "127.0.0.1"
			}
			if m["address"] != nil {
				m["address"] = "127.0.0.1"
			}
		}
	}
}

type realCoreRun struct {
	mixed, api int
	offline    []string // tags
}

// realCoreRunState — two nodes that answer with their names, the offline ones and
// a config without TUN.
func realCoreRunState(t *testing.T, mixed, clash int) (*state.State, realCoreRun) {
	t.Helper()
	run := realCoreRun{mixed: mixed, api: clash}
	list := []map[string]any{
		{"type": "http", "tag": "node-a", "server": "127.0.0.1", "server_port": startNamedExit(t, "exit-a")},
		{"type": "http", "tag": "node-b", "server": "127.0.0.1", "server_port": startNamedExit(t, "exit-b")},
	}
	for _, n := range offlineNodes(t) {
		run.offline = append(run.offline, n["tag"].(string))
		list = append(list, n)
	}
	s := state.New()
	for _, n := range list {
		tag := n["tag"].(string)
		delete(n, "tag")
		body, _ := json.Marshal(n)
		src := state.NewServerSource(tag, body)
		src.ID, src.Label = state.MakeULID(), tag
		s.Sources = append(s.Sources, src)
	}
	s.Directions = realCoreDirections()
	s.Vars = []state.SettingVar{
		{Name: "tun", Value: "false"}, {Name: "enable_proxy_in", Value: "true"},
		{Name: "proxy_in_listen_port", Value: fmt.Sprint(mixed)}, {Name: "proxy_in_auth_enabled", Value: "false"},
		{Name: "clash_api", Value: fmt.Sprintf("127.0.0.1:%d", clash)}, {Name: "clash_secret", Value: "test-secret"},
		{Name: "route_final", Value: "proxy-out"},
	}
	return s, run
}

func askThroughProxy(port int, timeout time.Duration) (string, error) {
	client := &http.Client{Timeout: timeout, Transport: &http.Transport{
		DisableKeepAlives: true, Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", port)}),
	}}
	resp, err := client.Get("http://203.0.113.7/")
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err == nil && resp.StatusCode != http.StatusOK {
		err = fmt.Errorf("the core answered %s", resp.Status)
	}
	return strings.TrimSpace(string(body)), err
}

func waitRealCore(t *testing.T, what string, limit time.Duration, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(limit); !cond(); time.Sleep(200 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("not in %v: %s", limit, what)
		}
	}
}

// TestRealCoreRun — Start, the list of nodes, a switch, Restart and Stop.
func TestRealCoreRun(t *testing.T) {
	requireRealCoreTest(t)
	versions := []string{constants.RequiredCoreVersion, constants.PreviewCoreVersion}
	if v := os.Getenv("REAL_CORE_PREVIOUS"); v != "" {
		versions = append(versions, v)
	}
	for _, version := range versions {
		t.Run(version, func(t *testing.T) { runRealCore(t, version) })
	}
}

func runRealCore(t *testing.T, version string) {
	logs := captureLauncherLog(t)
	app := fynetest.NewApp() // AutoLoadProxies hands the list over on its thread
	t.Cleanup(app.Quit)
	l := newRealCoreLauncher(t)
	ac := l.ac
	stageBegan := time.Now()
	stage := func(name string) {
		t.Logf("%s: %.1f s", name, time.Since(stageBegan).Seconds())
		stageBegan = time.Now()
	}
	installRealCore(t, ac, version)
	stage("downloaded")
	corePath := ac.FileService.SingboxPath
	run := func(name string, args ...string) {
		if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
	}
	switch runtime.GOOS {
	case "linux": // the command of the capabilities dialog
		run("sh", "-c", platform.GetSetCapCommand(corePath))
	case "windows": // the runner is elevated: the core starts from the protected copy
		if classicElevatedUsesCopy() {
			// Twice: under the built-in Administrator of the runner the first copy
			// leaves the logs folder to him, the second one hands it to Administrators.
			run(corePath, "lxd", "--service=copy")
			run(corePath, "lxd", "--service=copy")
		}
	}

	s, info := realCoreRunState(t, freeRealCorePort(t), freeRealCorePort(t))
	if err := s.Save(l.statePath); err != nil {
		t.Fatal(err)
	}
	logFile, err := os.Create(ac.FileService.ChildLogPath)
	if err != nil {
		t.Fatal(err)
	}
	ac.FileService.ChildLogFile = logFile
	t.Cleanup(func() { _ = logFile.Close() })
	// The elevated core of Windows adds to one log: the lines of the versions run
	// before are not of this one.
	before, _ := os.ReadFile(ac.CoreLogPath())
	coreLog := func() string {
		raw, _ := os.ReadFile(ac.CoreLogPath())
		return string(bytes.TrimPrefix(raw, before))
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("core log:\n%s", coreLog())
		}
	})
	if ac.APIService, err = services.NewAPIService(l.configPath, ac.RunningState.IsRunning, nil, nil); err != nil {
		t.Fatal(err)
	}
	ac.StateService.MarkConfigStale()

	stage("prepared")
	if err := ac.ProcessService.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(ac.ProcessService.Stop)
	stage("config built, checked, core started")
	apiAnswers := func() bool {
		conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", info.api))
		if err == nil {
			_ = conn.Close()
		}
		return err == nil
	}
	waitRealCore(t, "the launcher has the list of nodes", 30*time.Second, func() bool { return len(ac.APIService.GetProxiesList()) > 0 })
	stage("list of nodes")
	group := ac.APIService.GetSelectedClashGroup()
	names := map[string]bool{}
	for _, p := range ac.APIService.GetProxiesList() {
		names[p.Name] = true
	}
	for _, tag := range append([]string{"node-a", "node-b"}, info.offline...) {
		if !names[tag] {
			t.Errorf("%s has no %s: %v", group, tag, names)
		}
	}
	use := func(tag string) {
		t.Helper()
		if err := ac.APIService.SwitchProxy(group, tag); err != nil {
			t.Fatalf("switch %s to %s: %v", group, tag, err)
		}
		base, token, _ := ac.APIService.GetClashAPIConfig()
		if _, now, err := api.GetProxiesInGroup(base, token, group); err != nil || now != tag {
			t.Fatalf("%s is on %q, %v; want %s", group, now, err, tag)
		}
	}
	for _, name := range []string{"a", "b"} {
		use("node-" + name)
		if got, err := askThroughProxy(info.mixed, 15*time.Second); err != nil || got != "exit-"+name {
			t.Fatalf("on node-%s the request went to %q, %v", name, got, err)
		}
	}

	stage("two switches with a request each")
	firstPID := ac.ProcessService.getTrackedPID()
	ac.Backend().RestartVPN()
	waitRealCore(t, "the core is up again after Restart", 30*time.Second, func() bool {
		return ac.RunningState.IsRunning() && ac.ProcessService.getTrackedPID() != firstPID && apiAnswers()
	})

	// Seconds after a start the launcher puts the last chosen node back.
	waitRealCore(t, "the list of nodes after Restart", 30*time.Second, func() bool {
		return strings.Count(logs.String(), "AutoLoadProxies: Successfully loaded") >= 2
	})
	stage("restarted")

	// Requests to a tunnel that never comes up must not hold Stop.
	for _, tag := range info.offline {
		if !strings.Contains(tag, "openvpn") && !strings.Contains(tag, "openconnect") {
			continue
		}
		use(tag)
		began := time.Now()
		_, err := askThroughProxy(info.mixed, 40*time.Second)
		t.Logf("%s: a request through the unreachable server failed in %.1f s: %v", tag, time.Since(began).Seconds(), err)
		if err == nil {
			t.Errorf("%s: a request through the unreachable server succeeded", tag)
		}
	}
	use("node-a")
	cmd := ac.SingboxCmd
	began := time.Now()
	ac.Backend().StopVPN()
	waitRealCore(t, "stopped", 20*time.Second, func() bool { return !ac.RunningState.IsRunning() })
	t.Logf("stopped in %.1f s, %s", time.Since(began).Seconds(), cmd.ProcessState)
	if runtime.GOOS != "windows" && !cmd.ProcessState.Success() { // Windows ends the process
		t.Errorf("the core did not exit by itself: %s", cmd.ProcessState)
	}
	if apiAnswers() {
		t.Error("the port of the Clash API is still open")
	}
	if found, pid := ac.ProcessService.isSingBoxProcessRunning(); found {
		t.Errorf("a core is still running, PID %d", pid)
	}
	for _, line := range strings.Split(coreLog(), "\n") {
		// The one warning known on 1.15: partial allowed_ips are written until 1.17.
		known := strings.HasPrefix(version, "1.15.") && strings.Contains(line, "`allowed_ips` in WireGuard peers is deprecated")
		if strings.Contains(line, "panic") || strings.Contains(line, "FATAL") || strings.Contains(line, "deprecated") && !known {
			t.Errorf("core log: %s", line)
		}
	}
}

// chooseCore — a line picked in the Core row, waited to the end.
func chooseCore(t *testing.T, ac *AppController, line CoreLine) {
	t.Helper()
	if err := ac.InstallCore(line); err != nil {
		t.Fatal(err)
	}
	waitRealCore(t, "the core "+string(line)+" is installed", 5*time.Minute, func() bool { return !ac.CoreInstallState().Running })
	if st := ac.CoreInstallState(); st.Err != nil {
		t.Fatalf("install %s: %v", line, st.Err)
	}
	if got, err := ac.GetInstalledCoreVersion(); err != nil || got != CoreVersionOf(line) || ac.CoreChoice() != line {
		t.Fatalf("after the choice of %s the core is %q, %v, chosen %s", line, got, err, ac.CoreChoice())
	}
}

// addHandshakeServer — a WARP server that is opened through node-a: core 1.14 cannot
// do it, so there the server must be left out and never go out on its own.
func addHandshakeServer(t *testing.T, s *state.State) {
	t.Helper()
	for _, src := range s.Sources {
		if strings.Contains(string(src.Body), `"masque"`) {
			src.ID, src.Tag, src.Label = state.MakeULID(), "warp-through-a", "warp-through-a"
			src.HandshakeDetour = &state.NodeLink{Tag: "node-a"}
			s.Sources = append(s.Sources, src)
			return
		}
	}
	t.Fatal("no WARP server in the state")
}

// checkCoreForm — config.json is written for the core version.
func checkCoreForm(t *testing.T, path, version string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, fresh := parseNewLine(version)
	if strings.Contains(string(raw), `"masque-client"`) != fresh {
		t.Errorf("core %s: the config has the form of another core", version)
	}
	jump := regexp.MustCompile(`"handshake_detour":`)
	if config.HandshakeOverUDP(version, config.HandshakeAuto) { // since rc.19: the block handshake
		if jump.Match(raw) {
			t.Errorf("core %s: the old key of the jump server is in the config", version)
		}
		jump = regexp.MustCompile(`"handshake":\s*\{[^{}]*"detour":`)
	}
	if has := strings.Contains(string(raw), "warp-through-a"); has != fresh || jump.Match(raw) != fresh {
		t.Errorf("core %s: the server with a jump server is in the config: %v", version, has)
	}
}

// TestRealCoreMove — with the VPN on, a person picks core 1.15 in the Core row and
// later goes back to 1.14: the VPN goes on until Restart, and the config of each
// start is written for the core that is there.
func TestRealCoreMove(t *testing.T) {
	requireRealCoreTest(t)
	captureLauncherLog(t)
	app := fynetest.NewApp()
	t.Cleanup(app.Quit)
	t.Cleanup(func() { returnedToBase.Store(false) })
	l := newRealCoreLauncher(t)
	ac := l.ac
	s, info := realCoreRunState(t, freeRealCorePort(t), freeRealCorePort(t))
	addHandshakeServer(t, s)
	if err := s.Save(l.statePath); err != nil {
		t.Fatal(err)
	}
	logFile, err := os.Create(ac.FileService.ChildLogPath)
	if err != nil {
		t.Fatal(err)
	}
	ac.FileService.ChildLogFile = logFile
	t.Cleanup(func() { _ = logFile.Close() })
	if ac.APIService, err = services.NewAPIService(l.configPath, ac.RunningState.IsRunning, nil, nil); err != nil {
		t.Fatal(err)
	}
	ac.StateService.MarkConfigStale()
	t.Cleanup(ac.ProcessService.Stop)
	traffic := func(when string) {
		t.Helper()
		var err error
		waitRealCore(t, when+": traffic", 40*time.Second, func() bool {
			var got string
			got, err = askThroughProxy(info.mixed, 5*time.Second)
			return err == nil && strings.HasPrefix(got, "exit-")
		})
	}
	rights := func() { // what the launcher asks the person to run after a new core
		t.Helper()
		switch {
		case runtime.GOOS == "linux":
			if out, err := exec.Command("sh", "-c", platform.GetSetCapCommand(ac.FileService.SingboxPath)).CombinedOutput(); err != nil {
				t.Fatalf("setcap: %v\n%s", err, out)
			}
		case classicElevatedUsesCopy():
			for i := 0; i < 2; i++ {
				if out, err := exec.Command(ac.FileService.SingboxPath, "lxd", "--service=copy").CombinedOutput(); err != nil {
					t.Fatalf("copy: %v\n%s", err, out)
				}
			}
		}
	}
	for i, line := range []CoreLine{CoreLineBase, CoreLinePreview, CoreLineBase} {
		chooseCore(t, ac, line)
		if i > 0 {
			traffic("after the choice of " + string(line) + ", before Restart")
		}
		rights()
		if v := ac.coreVersionForBuildGate(); v != CoreVersionOf(line) {
			t.Fatalf("chosen %s, the config would be built for %s", line, v)
		}
		if i == 0 {
			err = ac.ProcessService.Start()
		} else {
			pid := ac.ProcessService.getTrackedPID()
			ac.Backend().RestartVPN()
			waitRealCore(t, "restarted on "+string(line), 40*time.Second, func() bool {
				return ac.RunningState.IsRunning() && ac.ProcessService.getTrackedPID() != pid
			})
		}
		if err != nil {
			t.Fatalf("start on %s: %v", line, err)
		}
		traffic("on " + string(line))
		checkCoreForm(t, l.configPath, CoreVersionOf(line))
		t.Logf("%s chosen, restarted, traffic goes", line)
	}
}

func parseNewLine(version string) (coreBuild, bool) {
	b, ok := parseCoreBuild(version)
	return b, ok && (b.base[0] > 1 || b.base[1] >= 15)
}
