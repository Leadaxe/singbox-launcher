// File taildrop_path_problem.go — Taildrop, выключенный демоном из-за папки
// (ядро lx.54+, `/admin/info.path_problems`, SPEC 181/183 ядра). Ядро
// выключенного Taildrop отвечает «файлы не принимает» так же, как при
// запрете в админке tailnet, и окно узла показывало бы ложную причину.
package core

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"singbox-launcher/core/config"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/lxdclient"
)

// Ключи path_problems, которые выключают Taildrop.
const (
	// taildropDirProblemKey — папка входящих демона: Taildrop выключен у
	// узлов без своего taildrop_directory.
	taildropDirProblemKey = "tailscale.taildrop_dir"
	// taildropOwnerProblemKey — владелец файлов непригоден: выключен у всех.
	taildropOwnerProblemKey = "tailscale.taildrop_owner"
)

// daemonInfoSource — бэкенд с паспортом своего демона (локальный lxd).
type daemonInfoSource interface {
	DaemonInfo(ctx context.Context) (lxdclient.InfoData, error)
}

// taildropInfoTimeout — срок запроса паспорта для окна узла.
const taildropInfoTimeout = 5 * time.Second

// TaildropPathProblems — path_problems демона цели. ok=false — у цели нет
// демона (classic) или он не ответил.
func (ac *AppController) TaildropPathProblems(t TailscaleTarget) ([]lxdclient.PathProblem, bool) {
	if ac == nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), taildropInfoTimeout)
	defer cancel()
	var (
		info lxdclient.InfoData
		err  error
	)
	if t.Scope == services.ScopeRemote {
		if t.MachineID == "" || ac.FileService == nil {
			return nil, false
		}
		info, err = services.NewRemoteRegistry(ac.FileService.Layout.Data).InfoCtx(ctx, t.MachineID)
	} else {
		src, ok := ac.Backend().(daemonInfoSource)
		if !ok {
			return nil, false
		}
		info, err = src.DaemonInfo(ctx)
	}
	if err != nil {
		return nil, false
	}
	return info.PathProblems, true
}

// TaildropOwnDirectory — у узла в собранном конфиге свой taildrop_directory,
// который уйдёт демону. Локально путь, поставленный сборкой под корнем
// лаунчера, демону не уходит (prepareConfigForDaemon, шаг 4) — это не свой.
func TaildropOwnDirectory(raw map[string]interface{}, remote bool) bool {
	dir, _ := raw["taildrop_directory"].(string)
	if dir = strings.TrimSpace(dir); dir == "" {
		return false
	}
	if remote {
		return true
	}
	root := config.TailscaleStateDirRoot()
	if root == "" {
		return true
	}
	rel, err := filepath.Rel(root, dir)
	return err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel)
}

// TaildropPathProblemText — строка о выключенном демоном Taildrop узла:
// «<off>: <path> — <problem>», тексты ядра как есть. "" — записи для узла
// нет. Владелец файлов выключает Taildrop у всех узлов, папка демона — у
// узлов без своего taildrop_directory (ownDir).
func TaildropPathProblemText(problems []lxdclient.PathProblem, ownDir bool) string {
	var dirLine string
	for _, p := range problems {
		line := p.Off + ": " + p.Path + " — " + p.Problem
		switch p.Key {
		case taildropOwnerProblemKey:
			return line
		case taildropDirProblemKey:
			if !ownDir && dirLine == "" {
				dirLine = line
			}
		}
	}
	return dirLine
}
