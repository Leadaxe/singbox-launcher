package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRemoteBuildKeepsLocalTailscaleState — SPEC 207: сборка профиля
// удалённой машины не убирает каталоги состояния ЛОКАЛЬНЫХ узлов tailnet.
//
// Уборка берёт локальный корень, а набор — из сборки. У сборки для машины
// набор — узлы её профиля, и раньше каталоги локальных узлов, которых в
// профиле машины нет, удалялись (устройство перерегистрировалось). Та же
// сборка без машины-цели по-прежнему убирает сироту — уборка не выключена.
func TestRemoteBuildKeepsLocalTailscaleState(t *testing.T) {
	root := tsStateRoot(t)
	mkStateDir(t, root, "ts-local", "key-local")

	remoteProfile := func() *ParserConfig {
		pc := naiveDegradeParserConfig()
		pc.TailscaleRemoteStateDirRoot = "/var/lib/sing-box-lxd/state/tailscale"
		pc.BuildTarget = &BuildTarget{GOOS: "linux"}
		return pc
	}
	nodes := func() []*ParsedNode {
		return []*ParsedNode{testTailscaleNode(t, "ts-remote", map[string]interface{}{"auth_key": "tskey-auth-example"})}
	}

	RememberTailscaleNodeTags(nil, false)
	if _, err := generateWithCanonicalNodes(t, remoteProfile(), nodes(), DirectionBuildOptions{}); err != nil {
		t.Fatalf("remote build: %v", err)
	}
	if _, ok := LastTailscaleNodeTags(); ok {
		t.Fatalf("сборка для машины записала теги локального демона")
	}
	if got := stateDirMarker(t, root, "ts-local"); got != "key-local" {
		t.Fatalf("сборка для машины удалила каталог локального узла (маркер %q)", got)
	}

	// Только BuildTarget, без корня машины: признак удалённой сборки тот же.
	pc := remoteProfile()
	pc.TailscaleRemoteStateDirRoot = ""
	if _, err := generateWithCanonicalNodes(t, pc, nodes(), DirectionBuildOptions{}); err != nil {
		t.Fatalf("remote build without root: %v", err)
	}
	if got := stateDirMarker(t, root, "ts-local"); got != "key-local" {
		t.Fatalf("сборка с BuildTarget удалила каталог локального узла (маркер %q)", got)
	}

	// Локальная сборка того же набора: ts-local — сирота и уходит.
	if _, err := generateWithCanonicalNodes(t, naiveDegradeParserConfig(), nodes(), DirectionBuildOptions{}); err != nil {
		t.Fatalf("local build: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "ts-local")); !os.IsNotExist(err) {
		t.Fatalf("локальная сборка не убрала сироту (%v)", err)
	}
	if tags, ok := LastTailscaleNodeTags(); !ok || len(tags) != 1 || tags[0] != "ts-remote" {
		t.Fatalf("теги последней локальной сборки: ok=%v %v", ok, tags)
	}
}
