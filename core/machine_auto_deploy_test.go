package core

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// TestAutoDeployDecision — таблица решений SPEC 164 §3.3–3.4: деплоим только
// изменение, вызванное подпиской, и только на спокойную машину.
func TestAutoDeployDecision(t *testing.T) {
	const req = "1.14.3-lx.17"
	healthy := services.RemoteHealth{
		Reachable: true, CoreStatus: "started", Version: req,
		ActiveSHA: "aaa", LastGoodSHA: "aaa",
	}
	cases := []struct {
		name       string
		before     string
		after      string
		health     func(services.RemoteHealth) services.RemoteHealth
		warnAck    string
		wantOK     bool
		wantReason string
	}{
		{"all quiet", "aaa", "bbb", nil, "", true, ""},
		{"config unchanged", "aaa", "aaa", nil, "", false, "config unchanged"},
		{"manual edits pending", "ccc", "bbb", nil, "", false, "differed from active before refresh"},
		{"core not started", "aaa", "bbb", func(h services.RemoteHealth) services.RemoteHealth {
			h.CoreStatus = "fatal"
			return h
		}, "", false, "core status fatal"},
		{"active is not last-good", "aaa", "bbb", func(h services.RemoteHealth) services.RemoteHealth {
			h.LastGoodSHA = "zzz"
			return h
		}, "", false, "not last-good"},
		{"interrupted apply", "aaa", "bbb", func(h services.RemoteHealth) services.RemoteHealth {
			h.InterruptedApply = true
			return h
		}, "", false, "interrupted"},
		{"old core", "aaa", "bbb", func(h services.RemoteHealth) services.RemoteHealth {
			h.Version = "1.14.3-lx.15"
			return h
		}, "", false, "older than required"},
		{"old core acknowledged", "aaa", "bbb", func(h services.RemoteHealth) services.RemoteHealth {
			h.Version = "1.14.3-lx.15"
			return h
		}, "1.14.3-lx.15", true, ""},
		{"unparsable core version is not older", "aaa", "bbb", func(h services.RemoteHealth) services.RemoteHealth {
			h.Version = "1.14.3-lx.15-test128"
			return h
		}, "", true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := healthy
			if c.health != nil {
				h = c.health(h)
			}
			ok, reasons := autoDeployDecision(c.before, c.after, h, c.warnAck, req)
			if ok != c.wantOK {
				t.Fatalf("ok = %v, want %v (reasons: %v)", ok, c.wantOK, reasons)
			}
			if c.wantReason != "" && !strings.Contains(strings.Join(reasons, "; "), c.wantReason) {
				t.Fatalf("reasons %v do not mention %q", reasons, c.wantReason)
			}
			if c.wantOK && len(reasons) != 0 {
				t.Fatalf("ok with reasons %v", reasons)
			}
		})
	}
}

// TestAutoDeployDeliversNodesLoadedEarlier — узлы, записанные в файл машины при
// частичном сбое, доезжают до сборки на следующем тике; упавшая подписка их не
// задерживает и опрашивается каждый тик. Собранное обходом, но не отправленное
// (машина не готова) отправляется потом; собранное пользователем — никогда.
func TestAutoDeployDeliversNodesLoadedEarlier(t *testing.T) {
	dataDir := paths.DataDir(t.TempDir())
	ac := &AppController{FileService: &services.FileService{Layout: paths.Layout{Data: dataDir}}, ctx: context.Background()}
	ac.ConfigService = &ConfigService{ac: ac}
	if err := os.MkdirAll(dataDir.Bin(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir.Bin(), "remote-daemons.json"),
		[]byte(`[{"id":"m1","name":"m1","addr":"127.0.0.1:1","auto_deploy_subscriptions":true}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	registry := services.NewRemoteRegistry(dataDir)
	machine := func() services.RemoteDaemon {
		t.Helper()
		d, ok, err := registry.Get("m1")
		if err != nil || !ok {
			t.Fatalf("machine: ok=%v err=%v", ok, err)
		}
		return d
	}

	good, bad := newStubSub(t, vlessLine(1, "A")), newStubSub(t, vlessLine(2, "B"))
	first, second := newFetchTestSource(good.srv.URL), newFetchTestSource(bad.srv.URL)
	second.ID = "01FETCHSUB0000000000000001"
	fetchOnce(t, first, locale.Settings{})
	fetchOnce(t, second, locale.Settings{})
	statePath := platform.GetWizardStatePathFor(dataDir, constants.ConfigTargetRemote, "m1")
	if err := (&state.State{Sources: []state.Source{*first, *second}}).Save(statePath); err != nil {
		t.Fatal(err)
	}
	configPath := platform.GetRemoteConfigPathFor(dataDir, "m1")
	builds := 0
	build := func(string) (string, error) {
		s, err := state.Load(statePath)
		if err != nil {
			return "", err
		}
		builds++
		if err := os.WriteFile(configPath, []byte(nodeTags(&s.Sources[0])+"|"+nodeTags(&s.Sources[1])), 0o644); err != nil {
			return "", err
		}
		return configPath, registry.SetBuilt("m1", services.MachineBuild{ConfigSHA: fileSHA256(configPath), StatePrint: state.SettingsPrint(s)})
	}
	ac.MachineConfigRebuildFunc = build
	if _, err := build(""); err != nil {
		t.Fatal(err)
	}
	builds = 0
	active := fileSHA256(configPath)
	health := services.RemoteHealth{Reachable: true, CoreStatus: "stopped", Version: constants.RequiredCoreVersion,
		ActiveSHA: active, LastGoodSHA: active}
	tick := func(force bool) services.MachineAutoDeployOutcome {
		return ac.autoDeployHealthyMachine(registry, machine(), health, "test", force)
	}

	// Тик 1: у первой новый узел, вторая упала — ждём повтора.
	good.set(vlessLine(1, "A")+"\n"+vlessLine(3, "NEW"), http.StatusOK)
	bad.set("down", http.StatusInternalServerError)
	if out := tick(true); out.Result != services.AutoDeployFailed || builds != 0 {
		t.Fatalf("tick 1: %+v, builds %d", out, builds)
	}
	// Тик 2: вторая всё ещё лежит, но узлы первой доезжают до сборки. Ядро на
	// машине не запущено — отправка ждёт.
	if out := tick(false); out.Result != services.AutoDeploySkipped || builds != 1 {
		t.Fatalf("tick 2: %+v, builds %d", out, builds)
	}
	if got, _ := os.ReadFile(configPath); string(got) != "A,NEW|B" {
		t.Fatalf("built config = %s", got)
	}
	s, err := state.Load(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if n := s.Sources[1].UpdateStatus.ErrorCount; n != 2 {
		t.Fatalf("attempts of the failed subscription = %d, want one per tick", n)
	}
	// Тик 3: ядро работает — собранное отправляется без новой сборки (адреса у
	// машины нет, поэтому сама доставка срывается), и попытка одна.
	health.CoreStatus = "started"
	if out := tick(false); out.Result != services.AutoDeployFailed || !strings.HasPrefix(out.Note, "deploy: ") || builds != 1 {
		t.Fatalf("tick 3: %+v, builds %d", out, builds)
	}
	if out := tick(false); out.Result != services.AutoDeploySkipped || builds != 1 {
		t.Fatalf("tick 4: %+v, builds %d", out, builds)
	}

	// Сборку новых узлов ядро отвергло, к следующему тику состав вернулся:
	// обход вернул прежний файл и ничего не отправляет.
	if _, err := build(""); err != nil {
		t.Fatal(err)
	}
	active = fileSHA256(configPath)
	health.ActiveSHA, health.LastGoodSHA = active, active
	leftOut := func(sha, rule string) {
		if err := registry.SetLeftOut("m1", sha, []services.LeftOutRule{{Code: "rule_target_missing", Rule: rule, Target: "GONE"}}); err != nil {
			t.Fatal(err)
		}
	}
	leftOut(active, "kept")
	ac.MachineConfigRebuildFunc = func(string) (string, error) {
		if err := os.WriteFile(configPath, []byte("rejected"), 0o644); err != nil {
			t.Fatal(err)
		}
		leftOut(fileSHA256(configPath), "rejected build")
		return configPath, &MachineConfigRejectedError{Cause: errors.New("bad node in config.json.candidate-1"), StoppedByHuman: true}
	}
	good.set(vlessLine(1, "A")+"\n"+vlessLine(5, "BROKEN"), http.StatusOK)
	out := tick(true)
	if out.Result != services.AutoDeployBuildFailed || out.Code != services.AutoDeployCodeCoreRejected ||
		!strings.HasPrefix(out.Note, services.AutoDeployCoreRejectedNote) || !strings.Contains(out.Note, "bad node") {
		t.Fatalf("rejected build: %+v", out)
	}
	// Та же причина на следующем тике — без второго уведомления, хотя имя
	// временного файла в словах ядра другое.
	prev := out.Record(time.Now())
	out.Note = strings.ReplaceAll(out.Note, "candidate-1", "candidate-2")
	if !repeatedBuildFailure(&prev, out) {
		t.Fatal("the same rejection is reported again")
	}
	if out.Code = ""; repeatedBuildFailure(&prev, out) {
		t.Fatal("another failure is not reported")
	}
	if fileSHA256(configPath) != active {
		t.Fatal("the rejected config stayed on disk")
	}
	if keepConfigFile(configPath + ".none")() {
		t.Fatal("a file that never existed is reported as put back")
	}
	if l := machine().LeftOut; l == nil || l.ConfigSHA != active || l.Rules[0].Rule != "kept" {
		t.Fatalf("left-out rules after the rejected build: %+v", l)
	}
	good.set(vlessLine(1, "A")+"\n"+vlessLine(3, "NEW"), http.StatusOK)
	if out := tick(true); out.Result != services.AutoDeploySkipped {
		t.Fatalf("after the rejected build: %+v", out)
	}
	// Команде человека остановленная им проверка — не ошибка, отказ — ошибка.
	if path, err := ac.RebuildMachineConfig("m1"); err != nil || path != configPath {
		t.Fatalf("stopped by the user: %q, %v", path, err)
	}
	ac.MachineConfigRebuildFunc = func(string) (string, error) {
		return configPath, &MachineConfigRejectedError{Cause: errors.New("bad node")}
	}
	if _, err := ac.RebuildMachineConfig("m1"); err == nil {
		t.Fatal("the rejection is lost")
	}
	ac.MachineConfigRebuildFunc = build

	// Набор правил не скачался при сборке: обход пробует его каждый тик, а
	// скачался — собирает конфиг заново, хотя узлы прежние.
	var setReady atomic.Bool
	sets := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if !setReady.Load() {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte("SRS\x01data"))
	}))
	defer sets.Close()
	tpl, err := os.ReadFile(filepath.Join("..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir.Bin(), "wizard_template.json"), tpl, 0o644); err != nil {
		t.Fatal(err)
	}
	rule := state.NewSrsRule("Set", []string{sets.URL + "/x.srs"}, "direct-out")
	rule.Enabled = true
	if err := state.Update(statePath, func(st *state.State) error {
		st.Rules = append(st.Rules, rule)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := build(""); err != nil {
		t.Fatal(err)
	}
	active = fileSHA256(configPath)
	health.ActiveSHA, health.LastGoodSHA = active, active
	builds = 0
	if out := tick(false); out.Result != services.AutoDeploySkipped || builds != 0 {
		t.Fatalf("rule set is down: %+v, builds %d", out, builds)
	}
	setReady.Store(true)
	if out := tick(false); out.Result != services.AutoDeploySkipped || builds != 1 {
		t.Fatalf("rule set is back: %+v, builds %d", out, builds)
	}
	if out := tick(false); out.Result != services.AutoDeploySkipped || builds != 1 {
		t.Fatalf("rule set is in place: %+v, builds %d", out, builds)
	}

	// Пользователь собрал свой конфиг и не отправил: обход его не отправляет.
	if err := os.WriteFile(configPath, []byte("made by the user"), 0o644); err != nil {
		t.Fatal(err)
	}
	good.set(vlessLine(1, "A")+"\n"+vlessLine(4, "NEWER"), http.StatusOK)
	if out := tick(true); out.Result != services.AutoDeploySkipped || !strings.Contains(out.Note, "manual Deploy expected") {
		t.Fatalf("user's build: %+v", out)
	}
	if out := tick(false); out.Result != services.AutoDeploySkipped {
		t.Fatalf("after the user's build: %+v", out)
	}
}
