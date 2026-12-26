package core

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
)

// reopened — лаунчер закрыли и открыли: тот же каталог, новая память.
func reopened(t *testing.T, old *AppController) *AppController {
	t.Helper()
	ac := &AppController{
		FileService: &services.FileService{Layout: old.FileService.Layout, ConfigPath: old.FileService.ConfigPath,
			SingboxPath: old.FileService.SingboxPath},
		StateService: services.NewStateService(),
	}
	ac.RunningState = &RunningState{controller: ac}
	ac.StartTemplateRefresh()
	return ac
}

func statePathOf(ac *AppController) string {
	return platform.GetWizardStatePath(ac.FileService.Layout.Data)
}

func editLogLevel(t *testing.T, ac *AppController, level string) {
	t.Helper()
	if err := state.Update(statePathOf(ac), func(s *state.State) error {
		s.Vars = []state.SettingVar{{Name: "log_level", Value: level}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func builtConfigText(t *testing.T, ac *AppController) string {
	t.Helper()
	raw, err := os.ReadFile(ac.FileService.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestSavedSettingsSurviveLauncherRestart — настройки сохранили и закрыли
// лаунчер до сборки: после открытия первый же запуск ядра идёт на новом конфиге.
func TestSavedSettingsSurviveLauncherRestart(t *testing.T) {
	ac := newStartLauncher(t, 2, "exit 0\n")
	editLogLevel(t, ac, "info")
	if err := ac.rebuildConfigBeforeStart(true, nil); err != nil {
		t.Fatal(err)
	}
	if text := builtConfigText(t, ac); !strings.Contains(text, `"level": "info"`) {
		t.Fatalf("config.json: %.300s", text)
	}
	editLogLevel(t, ac, "error")
	ac.StateService.MarkConfigStale()

	ac = reopened(t, ac)
	if err := ac.rebuildConfigBeforeStart(false, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(builtConfigText(t, ac), `"level": "error"`) {
		t.Error("ядро запустилось бы на старом конфиге")
	}
}

// TestConfigStaleAfterRestart — когда отметка «устарел» возвращается после
// перезапуска, а когда нет: лишней сборки быть не должно.
func TestConfigStaleAfterRestart(t *testing.T) {
	// Ядро не принимает srv-1, пока рядом не лежит файл ok.
	ac := newStartLauncher(t, 3, `[ -f "$0.ok" ] && exit 0
[ -f "$0.slow" ] && sleep 1
if grep -q '"srv-1"' "$3"; then echo "initialize outbound[1] vless[srv-1]: bad"; exit 1; fi
`)
	bin := ac.FileService.Layout.Data.Bin()
	statePath := statePathOf(ac)
	stub := newStubSub(t, vlessLine(1, "A"))
	sub := newFetchTestSource(stub.srv.URL)
	fetchOnce(t, sub, locale.Settings{})
	update := func(mutate func(s *state.State)) {
		t.Helper()
		if err := state.Update(statePath, func(s *state.State) error { mutate(s); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	update(func(s *state.State) { s.Sources = append(s.Sources, *sub) })

	// restart — открыть заново и сверить отметку; затем запуск: собрал ли он
	// конфиг.
	restart := func(what string, stale bool) {
		t.Helper()
		ac = reopened(t, ac)
		ac.awaitTemplateRefresh()
		if got := ac.StateService.IsConfigStale(); got != stale {
			t.Errorf("%s: отметка %v, ожидалась %v", what, got, stale)
		}
		if ac.StateService.IsCacheStale() {
			t.Errorf("%s: перезапуск просит скачать подписки", what)
		}
		old := time.Now().Add(-time.Hour)
		if err := os.Chtimes(ac.FileService.ConfigPath, old, old); err != nil {
			t.Fatal(err)
		}
		if err := ac.rebuildConfigBeforeStart(false, nil); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		fi, err := os.Stat(ac.FileService.ConfigPath)
		if err != nil {
			t.Fatal(err)
		}
		if built := time.Since(fi.ModTime()) < 30*time.Minute; built != stale {
			t.Errorf("%s: сборка перед запуском %v, ожидалась %v", what, built, stale)
		}
		if ac.StateService.IsConfigStale() {
			t.Errorf("%s: после запуска отметка осталась", what)
		}
	}

	if err := ac.rebuildConfigBeforeStart(true, nil); err != nil {
		t.Fatal(err)
	}
	if s, err := state.Load(statePath); err != nil || s.Sources[1].Enabled {
		t.Fatalf("ядро должно было выключить srv-1: %v", err)
	}
	restart("узел выключило ядро", false)
	restart("без правки", false)

	svc := &ConfigService{ac: ac}
	refresh := func() {
		t.Helper()
		svc.ac = ac
		if _, _, err := svc.refreshSingleSubscription(sub.ID); err != nil {
			t.Fatal(err)
		}
	}
	refresh()
	restart("подписка обновилась, серверы те же", false)
	stub.set("down", http.StatusInternalServerError)
	refresh()
	restart("подписка не загрузилась", false)
	stub.set(vlessLine(1, "A")+"\n"+vlessLine(2, "B"), http.StatusOK)
	refresh()
	restart("в подписке новый сервер", true)

	update(func(s *state.State) { s.Comment = "note" })
	restart("запись без правки настроек", false)
	saved, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	editLogLevel(t, ac, "error")
	restart("правка файла снаружи", true)
	if err := state.WriteFile(statePath, saved); err != nil {
		t.Fatal(err)
	}
	restart("переключили сохранённое состояние", true)

	for what, record := range map[string]string{"записи нет": "", "запись испорчена": "\x00мусор"} {
		if err := locale.UpdateSettings(bin, func(s *locale.Settings) { s.ConfigStatePrint = record }); err != nil {
			t.Fatal(err)
		}
		restart(what, true)
	}
	ac.markConfigOutdated() // сменился шаблон, лаунчер закрыли до запуска
	restart("конфиг устарел не из-за настроек", true)

	// Правка во время сборки: в этот config.json она не попала.
	if err := os.WriteFile(ac.FileService.SingboxPath+".slow", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	built := make(chan error, 1)
	go func() { built <- ac.RebuildConfigIfDirty(true) }()
	time.Sleep(500 * time.Millisecond)
	editLogLevel(t, ac, "debug")
	if err := <-built; err != nil {
		t.Fatal(err)
	}
	restart("правка во время сборки", true)
	if !strings.Contains(builtConfigText(t, ac), `"level": "debug"`) {
		t.Error("правка во время сборки не дошла до конфига")
	}
}

// TestUnbuildableSettingsStopTheStart — настройки сохранены, лаунчер открыт
// заново, а собрать конфиг нельзя: запуск отменяется с причиной, а не идёт на
// старом. Конфиг, который отвергло ядро, — прежнее исключение, но отметка
// остаётся.
func TestUnbuildableSettingsStopTheStart(t *testing.T) {
	ac := newStartLauncher(t, 1, `[ -f "$0.bad" ] && { echo "bad config"; exit 1; }
exit 0
`)
	if err := ac.rebuildConfigBeforeStart(true, nil); err != nil {
		t.Fatal(err)
	}
	editLogLevel(t, ac, "error")
	bad := ac.FileService.SingboxPath + ".bad"
	if err := os.WriteFile(bad, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ac = reopened(t, ac)
	if err := ac.RebuildConfigIfDirty(); !IsConfigRejected(err) {
		t.Fatalf("отказ ядра: %v", err)
	}
	if err := ac.rebuildConfigBeforeStart(false, nil); err != nil {
		t.Fatalf("отказ ядра остановил запуск: %v", err)
	}
	ac = reopened(t, ac)
	ac.awaitTemplateRefresh()
	if !ac.StateService.IsConfigStale() {
		t.Error("после отказа ядра и перезапуска отметки нет")
	}
	if err := os.WriteFile(statePathOf(ac), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	ac = reopened(t, ac)
	done := ac.ProcessService
	if done == nil {
		done = NewProcessService(ac)
	}
	if err := done.Start(true); err == nil || errors.Is(err, errStartCancelled) {
		t.Fatalf("запуск на старом конфиге: %v", err)
	}
	if ac.startProblem() == nil {
		t.Error("причина не названа")
	}
}
