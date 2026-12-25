package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/paths"
)

// newStartLauncher — каталог лаунчера с n узлами и подставным ядром: script —
// тело sh, которое исполняется вместо `sing-box check`.
func newStartLauncher(t *testing.T, n int, script string) *AppController {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("подставное ядро — sh-скрипт")
	}
	l := newSpec129Launcher(t)
	s := state.New()
	s.Directions = []config.Direction{{Tag: "proxy-out", Ref: config.RefTemplate}}
	for i := 0; i < n; i++ {
		src := spec129ServerSource(`{"type":"vless","server":"a.example","server_port":443,"uuid":"11111111-1111-1111-1111-111111111111"}`)
		src.Tag = fmt.Sprintf("srv-%d", i)
		src.Label = src.Tag
		s.Sources = append(s.Sources, src)
	}
	if err := s.Save(l.statePath); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "core")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	ac := l.ac
	ac.FileService.SingboxPath = bin
	ac.RunningState = &RunningState{controller: ac}
	ac.ProcessService = NewProcessService(ac)
	ac.backend = NewLegacyBackend(ac)
	return ac
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !cond(); {
		if time.Now().After(deadline) {
			t.Fatalf("не дождались: %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestPendingRejectQuestionDoesNotBlockBuilds — запуск стоит на вопросе
// страховки без ответа. Чужая сборка получает отказ, а не ждёт; правка,
// сохранённая за это время, остаётся в очереди; Stop снимает вопрос и запуск.
func TestPendingRejectQuestionDoesNotBlockBuilds(t *testing.T) {
	// Каждый вызов отвергает следующий узел.
	ac := newStartLauncher(t, coreRejectAskAfter+3, `n=$(cat "$0.n" 2>/dev/null || echo 0); echo $((n+1)) >"$0.n"
echo "initialize outbound[$n] vless[srv-$n]: bad"; exit 1
`)
	ac.SetCoreRejectDecider(func(_ int, cancelled <-chan struct{}) bool {
		<-cancelled // человек не отвечает
		return true
	})
	ac.StateService.MarkConfigStale()
	ac.Backend().StartVPN(true)
	waitUntil(t, "вопрос страховки", ac.rebuildGate.awaitingAnswer)

	began := time.Now()
	if err := ac.RebuildConfigIfDirty(true); !errors.Is(err, ErrRebuildAwaitingAnswer) {
		t.Fatalf("чужая сборка: %v, ожидался отказ ErrRebuildAwaitingAnswer", err)
	}
	if d := time.Since(began); d > time.Second {
		t.Errorf("чужая сборка ждала %v", d)
	}
	if got := ac.StartPhase(); got != StartPending {
		t.Errorf("StartPhase = %v, ожидался StartPending", got)
	}

	ac.Backend().StopVPN()
	waitUntil(t, "конец отменённого запуска", func() bool { return ac.StartPhase() == StartIdle })
	if ac.rebuildGate.awaitingAnswer() || ac.RunningState.IsRunning() {
		t.Error("после Stop остался вопрос или работает ядро")
	}
}

// TestStopBeforeRejectQuestionAbandonsBuild — Stop, нажатый на первых кругах
// проверки, до вопроса: круги прекращаются, вопрос не появляется.
func TestStopBeforeRejectQuestionAbandonsBuild(t *testing.T) {
	ac := newStartLauncher(t, coreRejectAskAfter+3, `n=$(cat "$0.n" 2>/dev/null || echo 0); echo $((n+1)) >"$0.n"
sleep 0.1; echo "initialize outbound[$n] vless[srv-$n]: bad"; exit 1
`)
	var asked, rounds atomic.Int32
	ac.SetCoreRejectDecider(func(int, <-chan struct{}) bool { asked.Add(1); return false })
	ac.SetCoreRejectProgress(func(n int) { rounds.Store(int32(n)) })
	ac.StateService.MarkConfigStale()
	ac.Backend().StartVPN(true)
	waitUntil(t, "третий круг проверки", func() bool { return rounds.Load() >= 3 })
	ac.Backend().StopVPN()
	waitUntil(t, "конец отменённого запуска", func() bool { return ac.StartPhase() == StartIdle })
	if n := rounds.Load(); n >= coreRejectAskAfter || asked.Load() != 0 {
		t.Errorf("после Stop сборка дошла до %d кругов, вопросов %d", n, asked.Load())
	}
	if !ac.StateService.IsConfigStale() {
		t.Error("брошенная сборка сняла признак «конфиг устарел»")
	}
}

// TestDataRemovalWaitsForPendingStart — очистка данных отказывает, пока запуск
// ещё готовится: RunningState в это время false. И настройка, сохранённая во
// время чужой сборки, не теряет признак «конфиг устарел».
func TestDataRemovalWaitsForPendingStart(t *testing.T) {
	ac := newStartLauncher(t, 1, "sleep 1\nexit 0\n")
	ac.Backend().StartVPN(true)
	if err := ac.ExecutePurgeAndExit(paths.PurgePlan{}, false, false, false); err == nil {
		t.Fatal("очистка началась при готовящемся запуске")
	}
	if ac.IsStorageSwitching() {
		t.Error("отказ оставил флаг переезда: ядро больше не запустить")
	}
	ac.ProcessService.Stop()
	waitUntil(t, "конец отменённого запуска", func() bool { return ac.StartPhase() == StartIdle })

	built := make(chan error, 1)
	go func() { built <- ac.RebuildConfigIfDirty(true) }()
	time.Sleep(700 * time.Millisecond) // сборка внутри проверки ядром
	ac.StateService.MarkConfigStale()
	if err := <-built; err != nil {
		t.Fatal(err)
	}
	if !ac.StateService.IsConfigStale() {
		t.Error("правка во время сборки потеряла признак «конфиг устарел»")
	}
}

// TestRejectedNodesLeaveConfigInOneBuild — узлы, которые ядро отвергает,
// выключаются и выходят из config.json за одну сборку, остальные остаются.
func TestRejectedNodesLeaveConfigInOneBuild(t *testing.T) {
	ac := newStartLauncher(t, 4, `for n in 1 2; do
if grep -q "\"srv-$n\"" "$3"; then echo "initialize outbound[$n] vless[srv-$n]: bad"; exit 1; fi
done
`)
	if err := ac.RebuildConfigIfDirty(true); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(ac.FileService.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, false, false, true} {
		if got := strings.Contains(string(raw), fmt.Sprintf(`"srv-%d"`, i)); got != want {
			t.Errorf("srv-%d в config.json: %v, ожидалось %v", i, got, want)
		}
	}
}
