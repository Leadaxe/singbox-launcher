package services

// Уборка каталогов состояния tailscale под демоном (SPEC 207).
//
// Под демоном каталоги `<state_dir>/tailscale/<имя>` создаёт пользователь
// демона (root, SYSTEM), и лаунчер не может их удалить сам. После успешного
// apply лаунчер спрашивает у демона список (GET /admin/tailscale-state, ядро
// lx.50+) и удаляет по одному каталоги, которых нет в ожидаемом наборе:
// имена всех хранимых узлов tailnet профиля, включая выключенные. Занятые
// активным или last-good конфигом демон не отдаёт (in_use, 409) — такой
// каталог уходит на одном из следующих apply.

import (
	"errors"

	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/lxdclient"
	"singbox-launcher/internal/platform"
)

// TailscaleStateAdmin — то, что уборке нужно от admin-клиента демона.
type TailscaleStateAdmin interface {
	TailscaleStates() (lxdclient.TailscaleStateList, error)
	DeleteTailscaleState(name string) error
}

// RemoveTailscaleStateOrphans удаляет каталоги демона, которых нет в expected
// и которые демон не считает занятыми. Возвращает удалённые имена. where —
// для лога (машина или «local daemon»).
func RemoveTailscaleStateOrphans(admin TailscaleStateAdmin, expected map[string]bool, where string) []string {
	if admin == nil {
		return nil
	}
	list, err := admin.TailscaleStates()
	if err != nil {
		var tsErr *lxdclient.TailscaleStateError
		if errors.As(err, &tsErr) && tsErr.NotFound() {
			debuglog.DebugLog("tailscale state GC (%s): skipped — the daemon has no /admin/tailscale-state (core older than lx.50)", where)
			return nil
		}
		debuglog.WarnLog("tailscale state GC (%s): list: %v", where, err)
		return nil
	}
	var removed []string
	for _, d := range list.Directories {
		if d.Name == "" || expected[d.Name] || d.InUse {
			continue
		}
		if err := admin.DeleteTailscaleState(d.Name); err != nil {
			var tsErr *lxdclient.TailscaleStateError
			if errors.As(err, &tsErr) && (tsErr.InUse() || tsErr.NotFound()) {
				continue
			}
			debuglog.WarnLog("tailscale state GC (%s): remove %q: %v", where, d.Name, err)
			continue
		}
		removed = append(removed, d.Name)
		debuglog.InfoLog("tailscale state GC (%s): removed orphan %q under %s", where, d.Name, list.Root)
	}
	return removed
}

// remoteTailscaleExpected — ожидаемый набор по профилю машины с диска.
// ok=false — профиль не читается: уборка пропускается целиком.
//
// Финальных тегов эмиссии (суффикс уникализации `-2`) здесь нет: такие узлы
// дошли до конфига, и их каталоги демон и так держит как занятые.
func remoteTailscaleExpected(r *RemoteRegistry, id string) (map[string]bool, bool) {
	st, err := state.Load(platform.GetWizardStatePathFor(r.dataDir, constants.ConfigTargetRemote, id))
	if err != nil {
		debuglog.WarnLog("tailscale state GC (%s): profile not readable — skipped: %v", id, err)
		return nil, false
	}
	pc := config.ParserConfig(st.ParserConfig)
	return config.CollectTailscaleStateDirNames(&pc, nil)
}

// gcRemoteTailscaleState — уборка на машине после успешного Deploy.
func (r *RemoteRegistry) gcRemoteTailscaleState(id string) {
	expected, ok := remoteTailscaleExpected(r, id)
	if !ok {
		return
	}
	client, err := r.adminClient(id)
	if err != nil {
		debuglog.WarnLog("tailscale state GC (%s): %v", id, err)
		return
	}
	RemoveTailscaleStateOrphans(client, expected, id)
}
