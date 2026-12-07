package services

// Каталоги состояния tailscale под демоном (SPEC 207, SPEC 176 ядра lx.51).
//
// Под демоном каталоги `<state_dir>/tailscale/<имя>` создаёт и называет
// демон (root, SYSTEM), а незанятые дольше недели своей работы удаляет сам.
// Лаунчер говорит с ним только тегами узлов:
//
//   - удалённый узел — `DELETE /admin/tailscale-state?tag=` после apply
//     (Deploy), когда конфиг без узла уже применён;
//   - узлы, которые лаунчер хранит, в том числе выключенные, — `touch`
//     после apply (Deploy), при каждом подключении к демону и не реже раза
//     в сутки, пока лаунчер работает, чтобы автоуборка их не тронула.

import (
	"errors"
	"sync"
	"time"

	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/lxdclient"
	"singbox-launcher/internal/platform"
)

// TailscaleStateTouchEvery — как часто продлевать каталоги: с запасом
// меньше недельного срока автоуборки демона.
const TailscaleStateTouchEvery = 24 * time.Hour

// TailscaleStateAdmin — то, что нужно от admin-клиента демона.
type TailscaleStateAdmin interface {
	DeleteTailscaleStateByTag(tag string) error
	TouchTailscaleState(tags []string) (lxdclient.TailscaleStateTouch, error)
}

// SyncTailscaleState удаляет каталоги узлов из очереди цели machineID и
// продлевает каталоги узлов touchTags. Тег, чей каталог ещё занят (409),
// возвращается в очередь до следующего apply. where — для лога.
func SyncTailscaleState(admin TailscaleStateAdmin, machineID string, touchTags []string, where string) {
	if admin == nil {
		return
	}
	for _, tag := range config.TakeTailscaleStateDeletes(machineID) {
		err := admin.DeleteTailscaleStateByTag(tag)
		if err == nil {
			debuglog.InfoLog("tailscale state (%s): removed the directory of deleted node %q", where, tag)
			continue
		}
		var tsErr *lxdclient.TailscaleStateError
		switch {
		case errors.As(err, &tsErr) && tsErr.NotFound():
			// Узел ни разу не поднимался — удалять нечего.
		case errors.As(err, &tsErr) && tsErr.InUse():
			config.QueueTailscaleStateDelete(machineID, tag)
			debuglog.DebugLog("tailscale state (%s): %q is still in use — retry after the next apply", where, tag)
		default:
			// Прочие отказы (ядро старше lx.51 и т.п.) не повторяем:
			// каталог уберёт автоуборка демона.
			debuglog.WarnLog("tailscale state (%s): remove %q: %v", where, tag, err)
		}
	}
	// Отметка при любом исходе: пустой список и отказ демона не повторяются
	// каждые 10 минут — следующая попытка при новом подключении или через
	// сутки, с запасом до недельного срока автоуборки.
	markTailscaleTouched(machineID)
	if len(touchTags) == 0 {
		return
	}
	res, err := admin.TouchTailscaleState(touchTags)
	if err != nil {
		var tsErr *lxdclient.TailscaleStateError
		if errors.As(err, &tsErr) && tsErr.NotFound() {
			// Ядро старше lx.51: маршрута нет, автоуборки тоже.
			debuglog.DebugLog("tailscale state (%s): touch: the daemon has no route (core older than lx.51)", where)
			return
		}
		debuglog.WarnLog("tailscale state (%s): touch: %v", where, err)
		return
	}
	debuglog.DebugLog("tailscale state (%s): touched %d, missing %d", where, len(res.Touched), len(res.Missing))
}

var (
	tailscaleTouchedAt   = map[string]time.Time{}
	tailscaleTouchedAtMu sync.Mutex
)

func markTailscaleTouched(machineID string) {
	tailscaleTouchedAtMu.Lock()
	tailscaleTouchedAt[machineID] = time.Now()
	tailscaleTouchedAtMu.Unlock()
}

// forgetTailscaleTouched — цель перестала отвечать: при следующем ответе
// продлить сразу.
func forgetTailscaleTouched(machineID string) {
	tailscaleTouchedAtMu.Lock()
	delete(tailscaleTouchedAt, machineID)
	tailscaleTouchedAtMu.Unlock()
}

// TailscaleTouchDue — с последнего удачного touch цели прошло больше суток.
func TailscaleTouchDue(machineID string) bool {
	tailscaleTouchedAtMu.Lock()
	defer tailscaleTouchedAtMu.Unlock()
	at, ok := tailscaleTouchedAt[machineID]
	return !ok || time.Since(at) >= TailscaleStateTouchEvery
}

// remoteTailscaleTags — теги узлов tailnet профиля машины с диска.
func remoteTailscaleTags(r *RemoteRegistry, id string) []string {
	st, err := state.Load(platform.GetWizardStatePathFor(r.dataDir, constants.ConfigTargetRemote, id))
	if err != nil {
		debuglog.DebugLog("tailscale state (%s): profile not readable — touch skipped: %v", id, err)
		return nil
	}
	pc := config.ParserConfig(st.ParserConfig)
	tags, _ := config.CollectTailscaleNodeTags(&pc, nil)
	return tags
}

// syncRemoteTailscaleState — удаления из очереди машины и touch её узлов.
// Зовётся после Deploy и из проверки здоровья машины раз в сутки.
func (r *RemoteRegistry) syncRemoteTailscaleState(id string) {
	client, err := r.adminClient(id)
	if err != nil {
		debuglog.DebugLog("tailscale state (%s): %v", id, err)
		return
	}
	r.refreshRemoteTailscaleDirs(id, client)
	SyncTailscaleState(client, id, remoteTailscaleTags(r, id), id)
}

// refreshRemoteTailscaleDirs — список каталогов под корнем демона машины
// для сборки её профиля (SPEC 207 §4): путь пишется только узлам, чей
// каталог там уже есть. Ошибка — список остаётся прежним (или неизвестным,
// и путь пишется как раньше).
func (r *RemoteRegistry) refreshRemoteTailscaleDirs(id string, client *lxdclient.Client) {
	d, ok, err := r.Get(id)
	if err != nil || !ok {
		return
	}
	root := d.TailscaleStateDir()
	if root == "" {
		return
	}
	list, err := client.TailscaleStates()
	if err != nil {
		debuglog.DebugLog("tailscale state (%s): list: %v", id, err)
		return
	}
	names := make([]string, 0, len(list.Directories))
	for _, dir := range list.Directories {
		names = append(names, dir.Name)
	}
	config.SetTailscaleRemoteExistingDirs(root, id, names)
}
