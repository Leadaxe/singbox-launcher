package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"singbox-launcher/core/aichat"
	"singbox-launcher/core/config"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/events"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
)

// Снимки настроек этого компьютера: `bin/snapshots/<имя>.json`. В снимке —
// state.json байт в байт, User-Agent подписок (он в settings.json), выбранные
// узлы групп и включён ли VPN. config.json и наборы правил не хранятся:
// возврат пересобирает их тем же путём, что и обычная правка.
//
// Снимок живёт сутки, потом его убирает сам лаунчер: по таймеру, а если был
// закрыт — при следующем запуске.

const (
	snapshotsDirName = "snapshots"
	snapshotExt      = ".json"
	// snapshotVPNLimit — сколько возврат ждёт ядро.
	snapshotVPNLimit = 60 * time.Second
	// snapshotPicksTries — ядро отдаёт группы не сразу после подъёма.
	snapshotPicksTries = 6
	snapshotPicksPause = 500 * time.Millisecond
)

// settingsSnapshot — файл снимка.
type settingsSnapshot struct {
	V       int       `json:"v"`
	Name    string    `json:"name"`
	SavedAt time.Time `json:"saved_at"`
	VPNUp   bool      `json:"vpn_up"`
	// Core — подъём ядра, при котором снимок снят (coreRunID).
	Core string `json:"core,omitempty"`
	// Picks — группа → выбранный узел; пусто при выключенном VPN.
	Picks     map[string]string `json:"picks,omitempty"`
	UserAgent string            `json:"subscription_user_agent,omitempty"`
	// State — байты state.json; nil — файла не было.
	State []byte `json:"state"`
}

func (ac *AppController) snapshotsDir() string {
	return filepath.Join(ac.FileService.Layout.Data.Bin(), snapshotsDirName)
}

func (ac *AppController) snapshotPath(name string) (string, error) {
	if ac == nil || ac.FileService == nil {
		return "", errors.New("file service not initialized")
	}
	if err := state.ValidateStateID(name); err != nil {
		return "", err
	}
	return filepath.Join(ac.snapshotsDir(), name+snapshotExt), nil
}

func (ac *AppController) readSnapshot(name string) (settingsSnapshot, int64, error) {
	var s settingsSnapshot
	path, err := ac.snapshotPath(name)
	if err != nil {
		return s, 0, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, 0, debugapi.ErrSnapshotNotFound
	}
	if err != nil {
		return s, 0, err
	}
	if err := json.Unmarshal(data, &s); err != nil || s.V != 1 {
		return s, 0, fmt.Errorf("snapshot %q cannot be read", name)
	}
	return s, int64(len(data)), nil
}

// Snapshots — снимки, новые первыми; просроченные убираются.
func (ac *AppController) Snapshots() ([]debugapi.SnapshotInfo, error) {
	if ac == nil || ac.FileService == nil {
		return nil, errors.New("file service not initialized")
	}
	files, err := os.ReadDir(ac.snapshotsDir())
	if errors.Is(err, os.ErrNotExist) {
		return []debugapi.SnapshotInfo{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []debugapi.SnapshotInfo{}
	for _, f := range files {
		name := strings.TrimSuffix(f.Name(), snapshotExt)
		if f.IsDir() || name == f.Name() {
			continue
		}
		s, size, err := ac.readSnapshot(name)
		if err != nil {
			debuglog.WarnLog("snapshots: %s: %v", name, err)
			// Нечитаемый файл отживает своё по времени записи.
			info, statErr := f.Info()
			if statErr != nil {
				continue
			}
			s = settingsSnapshot{SavedAt: info.ModTime()}
		}
		if time.Since(s.SavedAt) >= aichat.SnapshotKeep {
			if rmErr := os.Remove(filepath.Join(ac.snapshotsDir(), f.Name())); rmErr != nil {
				debuglog.WarnLog("snapshots: %s is over a day old and was not removed: %v", name, rmErr)
			} else {
				debuglog.InfoLog("snapshots: %s is over a day old, removed", name)
			}
			continue
		}
		if err == nil {
			out = append(out, debugapi.SnapshotInfo{
				Name: s.Name, SavedAt: s.SavedAt, ExpiresAt: s.SavedAt.Add(aichat.SnapshotKeep), VPNUp: s.VPNUp, SizeBytes: size,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SavedAt.After(out[j].SavedAt) })
	return out, nil
}

// sweepSnapshots убирает просроченные снимки сейчас и дальше раз в час.
func (ac *AppController) sweepSnapshots() {
	if ac.ctx != nil && ac.ctx.Err() != nil {
		return
	}
	if !ac.IsStorageSwitching() {
		if _, err := ac.Snapshots(); err != nil {
			debuglog.WarnLog("snapshots: %v", err)
		}
	}
	time.AfterFunc(time.Hour, ac.sweepSnapshots)
}

// TakeSnapshot снимает настройки под именем name; прежний снимок с этим именем
// заменяется.
func (ac *AppController) TakeSnapshot(name string) error {
	path, err := ac.snapshotPath(name)
	if err != nil {
		return err
	}
	ac.snapshotMu.Lock()
	defer ac.snapshotMu.Unlock()
	s := settingsSnapshot{
		V: 1, Name: name, SavedAt: time.Now().UTC(), VPNUp: ac.CoreRunningOrStarting(), Core: ac.coreRunID(),
		Picks:     ac.currentPicks(),
		UserAgent: locale.LoadSettings(ac.FileService.Layout.Data.Bin()).SubscriptionUserAgent,
	}
	s.State, err = os.ReadFile(platform.GetWizardStatePath(ac.FileService.Layout.Data))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read the current state: %w", err)
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := state.WriteFile(path, data); err != nil {
		return err
	}
	debuglog.InfoLog("snapshots: %q taken (vpn=%s, picks=%d, state=%d bytes)", name, yesOrNo(s.VPNUp), len(s.Picks), len(s.State))
	return nil
}

func yesOrNo(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// DeleteSnapshot удаляет снимок; его нет — ErrSnapshotNotFound.
func (ac *AppController) DeleteSnapshot(name string) error {
	path, err := ac.snapshotPath(name)
	if err != nil {
		return err
	}
	ac.snapshotMu.Lock()
	defer ac.snapshotMu.Unlock()
	if err := os.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return debugapi.ErrSnapshotNotFound
		}
		return err
	}
	debuglog.InfoLog("snapshots: %q removed", name)
	return nil
}

// RestoreSnapshot возвращает настройки к снимку и пересобирает config.json.
// err — настройки не вернулись, снимок цел. note — вернулись, но не всё: слова
// для человека (aichat.Note…) или причина.
func (ac *AppController) RestoreSnapshot(name string) (vpnUp bool, note string, err error) {
	ac.snapshotMu.Lock()
	defer ac.snapshotMu.Unlock()
	s, _, err := ac.readSnapshot(name)
	if err != nil {
		return false, "", err
	}
	debuglog.InfoLog("snapshots: restoring %q taken at %s", name, s.SavedAt.Format(time.RFC3339))
	now, err := os.ReadFile(platform.GetWizardStatePath(ac.FileService.Layout.Data))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, "", fmt.Errorf("read the current state: %w", err)
	}
	if (now == nil) != (s.State == nil) || !bytes.Equal(now, s.State) {
		if err := ac.replaceState(s.State, events.StateSourceSnapshot); err != nil {
			return false, "", fmt.Errorf("write the state: %w", err)
		}
	}
	binDir := ac.FileService.Layout.Data.Bin()
	if locale.LoadSettings(binDir).SubscriptionUserAgent != s.UserAgent {
		if err := locale.UpdateSettings(binDir, func(st *locale.Settings) { st.SubscriptionUserAgent = s.UserAgent }); err != nil {
			return false, "", fmt.Errorf("write settings.json: %w", err)
		}
	}
	var notes []string
	if s.State != nil {
		if err := ac.RebuildConfigIfDirty(); err != nil {
			debuglog.ErrorLog("snapshots: %q: config.json not rebuilt: %v", name, err)
			notes = append(notes, "config.json: "+err.Error())
		}
	}
	if vpn := ac.bringVPN(s); vpn != "" {
		notes = append(notes, vpn)
	}
	if err := ac.restorePicks(s.Picks); err != nil {
		notes = append(notes, err.Error())
	}
	note = strings.Join(notes, " ")
	debuglog.InfoLog("snapshots: %q restored%s", name, strings.TrimSuffix(": "+note, ": "))
	return s.VPNUp, note, nil
}

// bringVPN приводит VPN к тому, каким он был в снимке. В классическом режиме
// запуск и остановка ядра могут открыть системный запрос пароля, поэтому там
// решает человек.
func (ac *AppController) bringVPN(s settingsSnapshot) (note string) {
	running := ac.CoreRunningOrStarting()
	untouched := s.Core != "" && s.Core == ac.coreRunID() || ac.coreOnSavedConfig()
	switch {
	case !s.VPNUp && !running, s.VPNUp && running && untouched:
		return ""
	case ac.BackendMode() != BackendDaemon && !s.VPNUp:
		return aichat.NoteStopVPN
	case ac.BackendMode() != BackendDaemon && running:
		return aichat.NoteRestartVPN
	case ac.BackendMode() != BackendDaemon:
		return aichat.NoteStartVPN
	}
	var err error
	switch {
	case !s.VPNUp:
		_, err = ac.StopCore(CoreStopLimit)
	default:
		err = ac.ReconnectCore(snapshotVPNLimit)
	}
	if err != nil {
		return "VPN: " + err.Error()
	}
	return ""
}

// coreRunID — какой подъём ядра идёт сейчас; "" — ядро не работает.
func (ac *AppController) coreRunID() string {
	if ac.RunningState == nil || !ac.RunningState.IsRunning() {
		return ""
	}
	return fmt.Sprintf("%x-%d", processStarted.UnixNano(), ac.coreStarts())
}

var processStarted = time.Now()

// currentPicks — что выбрано в группах работающего ядра.
func (ac *AppController) currentPicks() map[string]string {
	if ac.RunningState == nil || !ac.RunningState.IsRunning() {
		return nil
	}
	groups, _, err := config.GetSelectorGroupsFromConfig(ac.FileService.ConfigPath)
	if err != nil {
		debuglog.WarnLog("snapshots: groups: %v", err)
		return nil
	}
	lookup := services.GroupLookup(ac.LocalProxyTransport())
	picks := map[string]string{}
	for _, g := range groups {
		if _, now, err := lookup(g); err == nil && now != "" {
			picks[g] = now
		}
	}
	return picks
}

// restorePicks возвращает выбранные узлы. Ядро выключено — возвращать некуда.
func (ac *AppController) restorePicks(picks map[string]string) error {
	if len(picks) == 0 || ac.RunningState == nil || !ac.RunningState.IsRunning() {
		return nil
	}
	var failed []string
	for i := 0; i < snapshotPicksTries; i++ {
		if i > 0 {
			time.Sleep(snapshotPicksPause)
		}
		failed = nil
		t := ac.LocalProxyTransport()
		lookup := services.GroupLookup(t)
		for group, node := range picks {
			_, now, err := lookup(group)
			if err == nil && now == node {
				continue
			}
			if err == nil {
				err = ac.pickNode(t, group, node)
			}
			if err != nil {
				failed = append(failed, group+" → "+node)
			}
		}
		if len(failed) == 0 {
			return nil
		}
	}
	sort.Strings(failed)
	return fmt.Errorf("not chosen again: %s", strings.Join(failed, ", "))
}

func (ac *AppController) pickNode(t services.ProxyTransport, group, node string) error {
	if ac.APIService != nil && ac.APIService.SelectedClashGroupIn(services.ScopeLocal) == group {
		return ac.APIService.SwitchProxyVia(t, services.ScopeLocal, group, node)
	}
	return t.SwitchProxy(group, node)
}

// ─── отпечаток настроек ───

// ownStateFields — что лаунчер пишет в state.json сам: время записи, обновление
// подписок. Забытое здесь поле стоит лишнего вопроса, а не потерянной правки.
var ownStateFields = map[string]bool{"meta": true, "update_status": true, "warnings": true}

// settingsPrint — отпечаток settings и state.json; считается заново, только
// когда файл сменился.
type settingsPrint struct {
	mu   sync.Mutex
	size int64
	mod  time.Time
	sum  string
}

func (p *settingsPrint) of(path string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if p.sum != "" && p.size == info.Size() && p.mod.Equal(info.ModTime()) {
		return p.sum, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var v any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return "", err
	}
	clean, err := json.Marshal(withoutOwnFields(v))
	if err != nil {
		return "", err
	}
	p.sum, p.size, p.mod = shortSum(clean), info.Size(), info.ModTime()
	return p.sum, nil
}

func withoutOwnFields(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if ownStateFields[k] {
				delete(x, k)
			} else {
				x[k] = withoutOwnFields(e)
			}
		}
	case []any:
		for i := range x {
			x[i] = withoutOwnFields(x[i])
		}
	}
	return v
}

func shortSum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16])
}

// ─── то же для AI-чата ───

// chatGuard — что чату нужно от лаунчера, чтобы вернуть настройки.
type chatGuard struct {
	ac    *AppController
	print settingsPrint
}

// newChatGuard — nil без каталога данных: снимать негде.
func (ac *AppController) newChatGuard() aichat.Guard {
	if ac.FileService == nil {
		return nil
	}
	go ac.sweepSnapshots()
	return &chatGuard{ac: ac}
}

func (g *chatGuard) Take(name string) error { return g.ac.TakeSnapshot(name) }

func (g *chatGuard) Restore(name string) (string, error) {
	_, note, err := g.ac.RestoreSnapshot(name)
	return note, err
}

func (g *chatGuard) Has(name string) bool {
	s, _, err := g.ac.readSnapshot(name)
	return err == nil && time.Since(s.SavedAt) < aichat.SnapshotKeep
}

func (g *chatGuard) Delete(name string) error {
	if err := g.ac.DeleteSnapshot(name); err != nil && !errors.Is(err, debugapi.ErrSnapshotNotFound) {
		return err
	}
	return nil
}

func (g *chatGuard) Print() (aichat.SettingsPrint, error) {
	data := g.ac.FileService.Layout.Data
	sum, err := g.print.of(platform.GetWizardStatePath(data))
	if err != nil {
		return aichat.SettingsPrint{}, err
	}
	out := aichat.SettingsPrint{
		Settings: shortSum([]byte(sum + "\n" + locale.LoadSettings(data.Bin()).SubscriptionUserAgent)),
		VPNOn:    g.ac.RunningState.IsRunning(),
	}
	if picks := g.ac.currentPicks(); len(picks) > 0 {
		raw, err := json.Marshal(picks)
		if err != nil {
			return aichat.SettingsPrint{}, err
		}
		out.Picks = shortSum(raw)
	}
	return out, nil
}

func (g *chatGuard) VPN() aichat.VPNMark {
	return aichat.VPNMark{On: g.ac.RunningState.IsRunning(), Busy: g.ac.StartPhase() != StartIdle, Starts: g.ac.coreStarts()}
}

func (g *chatGuard) Applied() bool {
	return (g.ac.StateService == nil || !g.ac.StateService.IsConfigStale()) && g.ac.coreOnSavedConfig()
}

func (g *chatGuard) MayAskPassword() bool { return g.ac.BackendMode() != BackendDaemon }
