package core

import (
	"path/filepath"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/internal/lxdclient"
)

// Окно узла показывает причину демона вместо «запрещено в админке tailnet»:
// владелец файлов выключает Taildrop у всех узлов, папка демона — только у
// узлов без своего taildrop_directory; чужие записи path_problems не в счёт.
func TestTaildropPathProblemText(t *testing.T) {
	dir := lxdclient.PathProblem{Key: "tailscale.taildrop_dir", Path: "/tmp/sing-box-lxd",
		Problem: "/tmp/sing-box-lxd is a symlink to /home/alice/x; fix it and restart the service",
		Off:     "Taildrop is off on the nodes without taildrop_directory"}
	owner := lxdclient.PathProblem{Key: "tailscale.taildrop_owner", Path: "root",
		Problem: "the owner must not be root; fix it and restart the service",
		Off:     "Taildrop is off on all nodes"}
	other := lxdclient.PathProblem{Key: "core.dir", Path: "/srv/core", Problem: "x", Off: "the core does not start"}

	dirLine := "Taildrop is off on the nodes without taildrop_directory: /tmp/sing-box-lxd — /tmp/sing-box-lxd is a symlink to /home/alice/x; fix it and restart the service"
	ownerLine := "Taildrop is off on all nodes: root — the owner must not be root; fix it and restart the service"
	cases := []struct {
		name     string
		problems []lxdclient.PathProblem
		ownDir   bool
		want     string
	}{
		{"none", nil, false, ""},
		{"other key only", []lxdclient.PathProblem{other}, false, ""},
		{"dir, node without own folder", []lxdclient.PathProblem{other, dir}, false, dirLine},
		{"dir, node with own folder", []lxdclient.PathProblem{dir}, true, ""},
		{"owner, node with own folder", []lxdclient.PathProblem{owner}, true, ownerLine},
		{"owner wins over dir", []lxdclient.PathProblem{dir, owner}, false, ownerLine},
	}
	for _, c := range cases {
		if got := TaildropPathProblemText(c.problems, c.ownDir); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}

	// Свой ли taildrop_directory: путь сборки под корнем лаунчера демону не
	// уходит (не свой), путь пользователя вне корня — свой; удалённо свой любой.
	root := t.TempDir()
	prev := config.TailscaleStateDirRoot()
	config.SetTailscaleStateDirRoot(root)
	defer config.SetTailscaleStateDirRoot(prev)
	built := map[string]interface{}{"taildrop_directory": filepath.Join(root, "node", "taildrop")}
	user := map[string]interface{}{"taildrop_directory": "/srv/inbox"}
	if TaildropOwnDirectory(built, false) || !TaildropOwnDirectory(user, false) ||
		!TaildropOwnDirectory(built, true) || TaildropOwnDirectory(map[string]interface{}{}, true) {
		t.Errorf("TaildropOwnDirectory: built local %v, user local %v, built remote %v, none remote %v",
			TaildropOwnDirectory(built, false), TaildropOwnDirectory(user, false),
			TaildropOwnDirectory(built, true), TaildropOwnDirectory(map[string]interface{}{}, true))
	}
}
