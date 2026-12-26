//go:build cgo

package presentation

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"singbox-launcher/core"
	"singbox-launcher/core/config"
	"singbox-launcher/core/services"
	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// TestMachineSaveBuildsFromWhatWasSaved — Конфигуратор машины открыт, узлы уже
// разобраны, а на диск мимо окна пришёл новый узел подписки. Save забирает его
// в окно, и конфиг машины собирается с ним, а не по старому разбору. Правка в
// окне посреди сборки её не сбивает, чужая сборка не отнимает список потерь.
func TestMachineSaveBuildsFromWhatWasSaved(t *testing.T) {
	t.Cleanup(config.ResetBuildReport)
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	layout := paths.Layout{App: paths.AppDir(root), Data: paths.DataDir(root)}
	if err := os.MkdirAll(layout.Data.Bin(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layout.Data.Bin(), "wizard_template.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	fs := &services.FileService{Layout: layout, ConfigPath: filepath.Join(layout.Data.Bin(), "config.json")}
	ac := &core.AppController{FileService: fs, StateService: services.NewStateService()}
	gen := &wizardbusiness.ConfigServiceAdapter{CoreConfigService: core.NewConfigService(ac)}
	store := wizardbusiness.NewStateStoreFor(&wizardbusiness.FileServiceAdapter{FileService: fs}, "remote", "m1")

	node := func(tag, host string) corestate.Node {
		return corestate.Node{Kind: corestate.SourceKindServer, Tag: tag, Enabled: true,
			Body: json.RawMessage(`{"type":"vless","server":"` + host + `","server_port":443,"uuid":"11111111-2222-4333-8444-555555555555"}`)}
	}
	status := func(at string) *corestate.SubUpdateStatus {
		return &corestate.SubUpdateStatus{LastAttemptAt: at, LastSuccessAt: at, LastStatus: "ok"}
	}
	m := wizardmodels.NewWizardModel()
	m.DataDir = layout.Data
	m.Target = wizardtemplate.TargetSpec{GOOS: "linux", GOARCH: "arm64", Target: wizardtemplate.TargetRemote, MachineID: "m1"}
	if m.TemplateData, err = wizardtemplate.LoadTemplateData(layout); err != nil {
		t.Fatal(err)
	}
	m.SyncTemplateToTarget()
	never := corestate.Source{ID: "never", URL: "https://example.com/never", Name: "never",
		Node: corestate.Node{Kind: corestate.SourceKindSubscription, Enabled: true}}
	m.Sources = []corestate.Source{{ID: "sub", URL: "https://example.com/sub", Nodes: []corestate.Node{node("OLD", "old.example")},
		UpdateStatus: status("2026-12-22T01:00:00Z"),
		Node:         corestate.Node{Kind: corestate.SourceKindSubscription, Enabled: true}}, never}
	m.GlobalOutbounds = []config.Direction{{Tag: "proxy-out", Ref: config.RefTemplate}}
	// Settings машины — не Settings этого компьютера.
	m.SettingsVars["urltest_interval"], m.SettingsVars["urltest_tolerance"] = "7m", "33"
	local := corestate.New()
	local.Vars = []corestate.SettingVar{{Name: "urltest_interval", Value: "1m"}, {Name: "urltest_tolerance", Value: "55"}}
	localPath := platform.GetWizardStatePath(layout.Data)
	if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := local.Save(localPath); err != nil {
		t.Fatal(err)
	}
	p := NewWizardPresenter(m, &GUIState{}, nil)
	p.InitializeTemplateState()
	if err := store.SaveCurrentState(p.CreateStateFromModel("", "")); err != nil {
		t.Fatal(err)
	}
	p.savedSources = corestate.NewSourcesBase(m.Sources)
	if err := wizardbusiness.ParseAndPreview(p, gen); err != nil {
		t.Fatal(err)
	}
	if !p.nodesParsed() {
		t.Fatal("узлы окна не разобраны")
	}

	// Мимо окна: часовой обход загрузил новый узел.
	disk, err := store.LoadCurrentState()
	if err != nil {
		t.Fatal(err)
	}
	disk.Sources[0].Nodes = []corestate.Node{node("OLD", "old.example"), node("NEW", "new.example")}
	disk.Sources[0].UpdateStatus = status("2026-12-22T02:00:00Z")
	if err := store.SaveCurrentState(disk); err != nil {
		t.Fatal(err)
	}

	state := p.CreateStateFromModel("", "")
	save := &pendingSave{state: state, base: p.savedSources, store: store, edits: p.edits,
		sent: state.Sources, machine: wizardbusiness.SnapshotForBuild(m)}
	if err := save.write(); err != nil {
		t.Fatal(err)
	}
	// Пока шла запись, в окне сняли галку узла и сменили настройку.
	m.Sources[0].Nodes[0].SetNodeEnabled(false)
	m.SettingsVars["log_level"] = "edited-later"
	p.SourcesChanged(SourcesChange{})
	p.finishSave(save)
	if m.Sources[0].Nodes[0].Enabled || !p.HasUnsavedChanges() {
		t.Error("правка, сделанная во время записи, пропала из окна")
	}
	if len(m.Sources[0].Nodes) != 2 {
		t.Fatalf("новый узел не дошёл до окна: %+v", m.Sources[0].Nodes)
	}

	b := p.machineBuilder(save)
	if b.model.SettingsVars["log_level"] == "edited-later" || !b.model.Sources[0].Nodes[0].Enabled {
		t.Error("в сборку конфига машины попала несохранённая правка")
	}
	if b.nodesParsed() {
		t.Fatal("конфиг машины собрался бы по разбору до загрузки")
	}
	edit := &editDuringParse{ConfigService: gen, edit: func() {
		m.Sources[0].Nodes[0].Enabled = false
		p.SourcesChanged(SourcesChange{})
	}}
	if err := wizardbusiness.ParseAndPreview(b, edit); err != nil {
		t.Fatal(err)
	}
	if !b.nodesParsed() {
		t.Fatal("правка в окне выбросила разбор сохранённого")
	}
	config.StartBuildReport() // чужая сборка заняла общий отчёт
	text, err := wizardbusiness.BuildRemoteConfig(b.buildSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	config.StartBuildReport()
	if got := urltestInterval(t, []byte(text), "proxy-out-auto"); got != "7m" || !strings.Contains(text, `"tolerance":33`) {
		t.Errorf("автогруппа машины собрана не по её Settings: interval %q\n%s", got, text)
	}
	for _, want := range []string{"old.example", "new.example"} {
		if !strings.Contains(text, want) {
			t.Errorf("в конфиге машины нет %s", want)
		}
	}
	lost := false
	for _, l := range b.remoteBuildLosses() {
		lost = lost || strings.Contains(l.Text, "never")
	}
	if !lost {
		t.Errorf("потери сборки пропали: %+v", b.remoteBuildLosses())
	}

	// Запись о сборке переживает перезапуск: каждая сверка — новым реестром.
	if err := os.WriteFile(filepath.Join(layout.Data.Bin(), "remote-daemons.json"), []byte(`[{"id":"m1","name":"M","addr":"127.0.0.1:1"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	configPath := platform.GetRemoteConfigPathFor(layout.Data, "m1")
	if err := os.WriteFile(configPath, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	unbuilt := func(what string, want bool) {
		t.Helper()
		if got := services.NewRemoteRegistry(layout.Data).SavedConfigStale("m1"); got != want {
			t.Errorf("%s: настройки машины новее конфига: %v, ожидалось %v", what, got, want)
		}
	}
	b.recordMachineBuild(services.NewRemoteRegistry(layout.Data), "m1", configPath, nil, nil)
	unbuilt("собран из сохранённого", false)

	// Вердикт ядра возвращается в окно; узлу с другим телом он не достаётся.
	m.Sources[0].Nodes[0] = node("OLD", "moved.example")
	d := b.draftDisabler()
	d.statePath = filepath.Join(layout.Data.Bin(), "wizard_states", "remote", "m1", "state.json")
	d.Disable(corestate.NodeLink{FolderID: "sub", Tag: "NEW"}, "bad uuid")
	d.Disable(corestate.NodeLink{FolderID: "sub", Tag: "OLD"}, "bad uuid")
	// За время проверки OLD на диске тоже сменили.
	if err := corestate.Update(d.statePath, func(s *corestate.State) error {
		s.Sources[0].Nodes[0].Body = node("OLD", "moved.example").Body
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.Commit(); err != nil {
		t.Fatal(err)
	}
	if m.Sources[0].Nodes[1].CoreRejectedReason() != "bad uuid" || m.Sources[0].Nodes[0].CoreRejectedReason() != "" {
		t.Errorf("вердикт ядра в окне: NEW %q, OLD %q", m.Sources[0].Nodes[1].CoreRejectedReason(), m.Sources[0].Nodes[0].CoreRejectedReason())
	}
	b.recordMachineBuild(services.NewRemoteRegistry(layout.Data), "m1", configPath, nil, d.rejected)
	unbuilt("узел сменили за время проверки", true)
	if err := corestate.Update(d.statePath, func(s *corestate.State) error {
		old := node("OLD", "old.example")
		old.SetCoreRejected("bad uuid")
		s.Sources[0].Nodes[0] = old
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	b.builtFrom = save.written // тело узла прежнее, оба узла выключены и там, и там
	core.ApplyCoreRejections(b.builtFrom, []core.CoreRejection{{Link: corestate.NodeLink{FolderID: "sub", Tag: "OLD"}, Reason: "bad uuid", Body: node("OLD", "old.example").Body}})
	b.recordMachineBuild(services.NewRemoteRegistry(layout.Data), "m1", configPath, nil, nil)
	unbuilt("узлы выключило ядро", false)
	if err := corestate.Update(d.statePath, func(s *corestate.State) error {
		s.Sources[0].Nodes[0] = node("OLD", "moved.example")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	saved := func() []corestate.Node {
		t.Helper()
		s, err := corestate.Load(d.statePath)
		if err != nil {
			t.Fatal(err)
		}
		return s.Sources[0].Nodes
	}
	if n := saved(); n[1].Enabled || n[1].CoreRejectedReason() != "bad uuid" || n[0].CoreRejectedReason() != "" {
		t.Errorf("вердикт ядра в state.json машины: %+v", n)
	}

	// Узел включают в окне рукой — следующий Save вердикт с диска не возвращает.
	m.Sources[0].Nodes[1].SetNodeEnabled(true)
	state = p.CreateStateFromModel("", "")
	if err := (&pendingSave{state: state, base: p.savedSources, store: store}).write(); err != nil {
		t.Fatal(err)
	}
	if n := saved(); !n[1].Enabled || n[1].CoreRejectedReason() != "" {
		t.Errorf("включённый рукой узел снова выключен: %+v", n[1])
	}
}

// TestParseRestartsAfterEdit — модель правят посреди разбора: он идёт заново и
// заканчивается узлами, а не ждёт смены вкладки.
func TestParseRestartsAfterEdit(t *testing.T) {
	t.Cleanup(config.ResetBuildReport)
	m := newCanonicalCRUDModel()
	p := NewWizardPresenter(m, &GUIState{}, nil)
	left := 2
	gen := &editDuringParse{ConfigService: &readAllGenerator{}, edit: func() {
		if left > 0 {
			left--
			m.BumpRevision()
		}
	}}
	if err := p.parseNodesWith(gen); err != nil {
		t.Fatal(err)
	}
	if !p.nodesParsed() || left != 0 {
		t.Fatalf("узлы не разобраны (правок осталось %d)", left)
	}
}

// TestParseWaitsForQuiet — модель правят быстрее разбора: попытки кончаются
// ошибкой, а после паузы в правках разбор идёт снова.
func TestParseWaitsForQuiet(t *testing.T) {
	t.Cleanup(config.ResetBuildReport)
	m := newCanonicalCRUDModel()
	p := NewWizardPresenter(m, &GUIState{}, nil)
	busy := &editDuringParse{ConfigService: &readAllGenerator{}, edit: m.BumpRevision}
	if err := p.parseNodesWith(busy); !errors.Is(err, wizardbusiness.ErrParseOutdated) {
		t.Fatalf("исчерпанные попытки: %v", err)
	}
	parsed := make(chan error, 1)
	p.parseWhenQuiet(time.Millisecond, func() { parsed <- p.parseNodesWith(&readAllGenerator{}) })
	select {
	case err := <-parsed:
		if err != nil || !p.nodesParsed() {
			t.Fatalf("разбор после паузы: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("разбор после паузы не начался")
	}
}

// TestCloseDuringSaveWrite — крестик, пока Save пишет файл: без новых правок
// окно закрывается само после записи, при её ошибке остаётся; с новой правкой
// вопрос задают сразу.
func TestCloseDuringSaveWrite(t *testing.T) {
	for _, c := range []struct {
		name       string
		edit       bool
		err        error
		wait       bool
		closeCalls int
		unsaved    bool
	}{
		{"no new edits", false, nil, true, 1, false},
		{"write failed", false, errors.New("disk full"), true, 0, true},
		{"new edit", true, nil, false, 0, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			closed := 0
			p := NewWizardPresenter(newCanonicalCRUDModel(), &GUIState{RequestClose: func() { closed++ }}, nil)
			p.MarkAsChanged()
			state := p.CreateStateFromModel("", "")
			p.saving = &pendingSave{state: state, edits: p.edits, sent: state.Sources}
			if c.edit {
				p.MarkAsChanged()
			}
			if got := p.CloseWhenSaved(); got != c.wait {
				t.Fatalf("CloseWhenSaved = %v", got)
			}
			p.saveWritten(p.saving, c.err)
			if closed != c.closeCalls || p.HasUnsavedChanges() != c.unsaved || p.CloseWhenSaved() {
				t.Errorf("закрытий %d, несохранённое %v", closed, p.HasUnsavedChanges())
			}
		})
	}
}

// TestCloseDoesNotWaitForStuckWrite — запись зависла: по истечении срока крестик
// идёт обычным путём, а поздний её конец окно второй раз не закрывает.
func TestCloseDoesNotWaitForStuckWrite(t *testing.T) {
	asked := make(chan struct{}, 2)
	p := NewWizardPresenter(newCanonicalCRUDModel(), &GUIState{RequestClose: func() { asked <- struct{}{} }}, nil)
	p.MarkAsChanged()
	state := p.CreateStateFromModel("", "")
	save := &pendingSave{state: state, edits: p.edits, sent: state.Sources}
	p.saving = save
	if !p.closeWhenSavedWithin(time.Millisecond) {
		t.Fatal("закрытие не стало ждать запись")
	}
	select {
	case <-asked:
	case <-time.After(10 * time.Second):
		t.Fatal("срок вышел, а закрытие не продолжилось")
	}
	if p.CloseWhenSaved() || !p.HasUnsavedChanges() {
		t.Error("после срока закрытие снова ждёт или вопрос не задаётся")
	}
	p.saveWritten(save, nil)
	if len(asked) != 0 {
		t.Error("поздний конец записи закрывает окно")
	}
}

// editDuringParse правит модель окна, пока идёт разбор.
type editDuringParse struct {
	wizardbusiness.ConfigService
	edit func()
}

func (e *editDuringParse) GenerateOutboundsFromParserConfig(pc *config.ParserConfig, tags map[string]int, progress func(float64, string), opts config.DirectionBuildOptions) (*config.OutboundGenerationResult, error) {
	e.edit()
	return e.ConfigService.GenerateOutboundsFromParserConfig(pc, tags, progress, opts)
}
