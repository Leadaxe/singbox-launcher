package core

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/uiservice"
	"singbox-launcher/internal/locale"
)

// TestSubscriptionUpdateResultFollowsFetch — итог обновления и повтор идут за
// исходом загрузки: первое обновление пустой подписки собирает конфиг, упавший
// сервер — ошибка, а не успех на прежних узлах, и после сбоя стоит повтор.
// Выключенное пользователем автообновление успешный Update не включает.
func TestSubscriptionUpdateResultFollowsFetch(t *testing.T) {
	l := newSpec129Launcher(t)
	ac := l.ac
	var results []bool
	ac.UIService = &uiservice.UIService{ShowSubsResultFunc: func(ok bool, msg string) {
		t.Logf("result ok=%v: %s", ok, msg)
		results = append(results, ok)
	}}
	svc := &ConfigService{ac: ac}
	ac.ConfigService = svc
	t.Cleanup(ac.cancelAllRetryTimers)

	stub := newStubSub(t, vlessLine(1, "NL-1"))
	src := newFetchTestSource(stub.srv.URL)
	s := state.New()
	s.Sources = []state.Source{*src}
	s.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
	if err := s.Save(l.statePath); err != nil {
		t.Fatal(err)
	}

	binDir := ac.FileService.Layout.Data.Bin()
	if err := locale.UpdateSettings(binDir, func(st *locale.Settings) { st.SubscriptionAutoUpdateDisabled = true }); err != nil {
		t.Fatal(err)
	}
	ac.StateService.SetAutoUpdateEnabled(false)

	// Первый запуск: узлов ещё нет, сборка сама идёт за подпиской.
	if err := ac.RebuildConfigIfDirty(); err != nil {
		t.Fatalf("first build with an empty subscription: %v", err)
	}
	if _, err := os.Stat(l.configPath); err != nil {
		t.Fatalf("config.json not built: %v", err)
	}
	if _, err := svc.UpdateConfigFromSubscriptions(); err != nil {
		t.Fatalf("update from a live server: %v", err)
	}
	if len(results) != 2 || !results[0] || !results[1] {
		t.Fatalf("results of live updates = %v, want two successes", results)
	}
	if ac.StateService.IsAutoUpdateEnabled() {
		t.Fatal("Update switched on the auto-update the user had switched off")
	}
	// Отказа пользователя нет — первый запуск без конфига включает.
	if err := locale.UpdateSettings(binDir, func(st *locale.Settings) { st.SubscriptionAutoUpdateDisabled = false }); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateConfigFromSubscriptions(); err != nil {
		t.Fatal(err)
	}
	if !ac.StateService.IsAutoUpdateEnabled() {
		t.Fatal("a successful Update did not switch auto-update on")
	}

	stub.set("down", http.StatusInternalServerError)
	results = nil
	_, err := svc.UpdateConfigFromSubscriptions()
	var notRefreshed *SubscriptionsNotRefreshedError
	if !errors.As(err, &notRefreshed) {
		t.Fatalf("update from a dead server: err = %v, want SubscriptionsNotRefreshedError", err)
	}
	if len(results) != 1 || results[0] {
		t.Fatalf("results of a failed update = %v, want one failure", results)
	}
	after, err := state.Load(l.statePath)
	if err != nil {
		t.Fatal(err)
	}
	if got := nodeTags(after.FindSource(src.ID)); got != "NL-1" {
		t.Fatalf("nodes after a failed update = %q, want them kept", got)
	}

	retries := func() int {
		ac.autoUpdateRetryMu.Lock()
		defer ac.autoUpdateRetryMu.Unlock()
		return len(ac.autoUpdateRetryTimers)
	}
	attempts := func() int {
		t.Helper()
		cur, err := state.Load(l.statePath)
		if err != nil {
			t.Fatal(err)
		}
		return cur.FindSource(src.ID).UpdateStatus.ErrorCount
	}
	// Обход берёт источник в ошибке, не дожидаясь его периода, но повтор не
	// ставит: он уже был в ошибке.
	before := attempts()
	ac.runScheduledRefresh("test")
	if got := attempts(); got != before+1 {
		t.Fatalf("failed attempts after a sweep = %d, want %d", got, before+1)
	}
	if retries() != 0 {
		t.Fatal("a source that was already failing got a retry")
	}
	// Первый сбой после удачи — один повтор; ручное обновление его снимает.
	stub.set(vlessLine(1, "NL-1"), http.StatusOK)
	if _, _, err := svc.refreshSingleSubscription(src.ID); err != nil {
		t.Fatal(err)
	}
	stub.set("down", http.StatusInternalServerError)
	ac.refreshSourceWithRetry(src.ID, "test")
	if retries() != 1 {
		t.Fatalf("retry timers after the first failure = %d, want 1", retries())
	}
	if _, err := svc.RefreshSingleSubscription(src.ID); err != nil {
		t.Fatal(err)
	}
	if retries() != 0 {
		t.Fatal("a manual refresh left the pending retry")
	}
	// Выключенная подписка не загружается.
	if err := state.Update(l.statePath, func(s *state.State) error {
		s.FindSource(src.ID).Enabled = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	before = attempts()
	if _, err := ac.fetchSourceForAutoUpdate(src.ID); err != nil {
		t.Fatal(err)
	}
	if got := attempts(); got != before {
		t.Fatal("a subscription that is switched off was loaded")
	}
}

// TestSubscriptionUpdateReportsBuildFailure — ядро отвергло конфиг после
// обновления: вызывающий (Debug API) получает ошибку с причиной, автообновление
// не включается. Мёртвая подписка без узлов рядом со своим сервером не помечает
// конфиг устаревшим: собирать нечего нового.
func TestSubscriptionUpdateReportsBuildFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the core is replaced with a shell script")
	}
	l := newSpec129Launcher(t)
	ac := l.ac
	svc := &ConfigService{ac: ac}
	ac.ConfigService = svc
	core := filepath.Join(t.TempDir(), "core")
	if err := os.WriteFile(core, []byte("#!/bin/sh\necho 'FATAL bad config' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ac.FileService.SingboxPath = core
	ac.StateService.SetAutoUpdateEnabled(false)

	stub := newStubSub(t, vlessLine(1, "NL-1"))
	src := newFetchTestSource(stub.srv.URL)
	s := state.New()
	s.Sources = []state.Source{*src, spec129ServerSource(`{"type":"socks","tag":"srv-1","server":"192.0.2.1","server_port":1080}`)}
	s.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
	if err := s.Save(l.statePath); err != nil {
		t.Fatal(err)
	}
	err := (&debugAPIFacade{ac: ac}).UpdateSubscriptions()
	if !IsConfigRejected(err) || !strings.Contains(err.Error(), "bad config") {
		t.Fatalf("update with a rejected config: err = %v, want the core's reason", err)
	}
	if ac.StateService.IsAutoUpdateEnabled() {
		t.Fatal("auto-update is switched on after a failed build")
	}

	stub.set("down", http.StatusInternalServerError)
	if err := s.Save(l.statePath); err != nil { // подписка снова без узлов
		t.Fatal(err)
	}
	ac.StateService.ClearConfigStale()
	if _, err := svc.UpdateConfigFromSubscriptions(); err == nil {
		t.Fatal("a dead subscription is reported as refreshed")
	}
	if ac.StateService.IsConfigStale() {
		t.Fatal("the config is marked outdated though there is nothing new to build")
	}
}
