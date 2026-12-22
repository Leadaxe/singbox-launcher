package core

import (
	"net/http"
	"strings"
	"testing"

	"singbox-launcher/core/state"
	"singbox-launcher/internal/locale"
)

// TestWindowSaveKeepsWhatCameMeanwhile — Конфигуратор открыт, обновление
// добавило узел, страховка выключила другой, в окне поправили правило и узел:
// Save сохраняет и то и другое, и второй Save ничего не откатывает.
func TestWindowSaveKeepsWhatCameMeanwhile(t *testing.T) {
	l := newSpec129Launcher(t)
	svc := &ConfigService{ac: l.ac}
	l.ac.ConfigService = svc
	stub := newStubSub(t, vlessLine(1, "A")+"\n"+vlessLine(2, "B")+"\n"+vlessLine(3, "C"))
	src := newFetchTestSource(stub.srv.URL)
	s := state.New()
	s.Sources = []state.Source{*src, spec129ServerSource(`{"type":"socks","tag":"srv-1","server":"192.0.2.1","server_port":1080}`)}
	if err := s.Save(l.statePath); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.refreshSingleSubscription(src.ID); err != nil {
		t.Fatal(err)
	}
	load := func() *state.State {
		t.Helper()
		cur, err := state.Load(l.statePath)
		if err != nil {
			t.Fatal(err)
		}
		return cur
	}

	window := load()
	base := state.NewSourcesBase(window.Sources)

	// Мимо окна: узел D пришёл, A ушёл; ядро отвергло B и свой сервер.
	stub.set(vlessLine(2, "B")+"\n"+vlessLine(3, "C")+"\n"+vlessLine(4, "D"), http.StatusOK)
	if _, _, err := svc.refreshSingleSubscription(src.ID); err != nil {
		t.Fatal(err)
	}
	d := &savedStateDisabler{s: load(), path: l.statePath}
	d.Disable(state.NodeLink{FolderID: src.ID, Tag: "B"}, "bad uuid")
	d.Disable(state.NodeLink{Tag: "srv-1"}, "bad server")
	if err := d.Commit(); err != nil {
		t.Fatal(err)
	}

	// В окне: правило, выключенный C, имя и фильтр подписки.
	rule := state.NewInlineRule("mine", map[string]interface{}{"domain_suffix": []interface{}{"example.com"}}, "direct-out")
	rule.Enabled = true
	window.Rules = append(window.Rules, rule)
	window.Sources[0].Nodes[2].SetNodeEnabled(false)
	window.Sources[0].Name = "renamed"
	window.Sources[0].Skip = []map[string]string{{"tag": "/zzz/"}}

	check := func(stage string, got *state.State) {
		t.Helper()
		sub := got.Sources[0]
		if tags := nodeTags(&sub); tags != "B,C,D" {
			t.Fatalf("%s: nodes = %s, want B,C,D", stage, tags)
		}
		if sub.Nodes[0].Enabled || sub.Nodes[0].CoreRejectedReason() != "bad uuid" {
			t.Fatalf("%s: the core's verdict is lost: %+v", stage, sub.Nodes[0])
		}
		if sub.Nodes[1].Enabled || !sub.Nodes[2].Enabled {
			t.Fatalf("%s: C must be off (switched in the window), D on", stage)
		}
		if sub.Name != "renamed" || len(sub.Skip) != 1 {
			t.Fatalf("%s: subscription settings of the window are lost", stage)
		}
		if got.Sources[1].CoreRejectedReason() != "bad server" {
			t.Fatalf("%s: the verdict on an own server is lost", stage)
		}
		found := false
		for _, r := range got.Rules {
			found = found || r.Name == "mine"
		}
		if !found {
			t.Fatalf("%s: the rule is lost", stage)
		}
	}
	if err := state.SaveOver(l.statePath, window, base); err != nil {
		t.Fatal(err)
	}
	check("window after Save", window)
	check("disk after Save", load())

	// Отметку ядра снимают в окне рукой — диск её не возвращает.
	base = state.NewSourcesBase(window.Sources)
	window.Sources[0].Nodes[0].SetNodeEnabled(true)
	if err := state.SaveOver(l.statePath, window, base); err != nil {
		t.Fatal(err)
	}
	if got := load().Sources[0].Nodes[0]; !got.Enabled || got.CoreRejectedReason() != "" {
		t.Fatalf("a server switched back on in the window is off again: %+v", got)
	}

	// Узла подписки в составе окна нет (удалить его там нельзя: состав задаёт
	// провайдер), а на диске подписка обновилась. Узел возвращается с её
	// составом, но выключенный пользователем остаётся выключенным.
	window = load()
	window.Sources[0].UpdateStatus.LastAttemptAt = "2026-01-01T00:00:00Z" // прошлая загрузка — не в эту же секунду
	if err := window.Save(l.statePath); err != nil {
		t.Fatal(err)
	}
	if window.Sources[0].Nodes[1].Tag != "C" || window.Sources[0].Nodes[1].Enabled {
		t.Fatalf("C must still be off: %+v", window.Sources[0].Nodes[1])
	}
	base = state.NewSourcesBase(window.Sources)
	window.Sources[0].Nodes = append([]state.Node(nil), window.Sources[0].Nodes[0], window.Sources[0].Nodes[2])
	stub.set(vlessLine(2, "B")+"\n"+vlessLine(3, "C")+"\n"+vlessLine(4, "D")+"\n"+vlessLine(5, "E"), http.StatusOK)
	if _, _, err := svc.refreshSingleSubscription(src.ID); err != nil {
		t.Fatal(err)
	}
	if err := state.SaveOver(l.statePath, window, base); err != nil {
		t.Fatal(err)
	}
	saved := load().Sources[0]
	if tags := nodeTags(&saved); tags != "B,C,D,E" || saved.Nodes[1].Enabled {
		t.Fatalf("after an update nodes = %s, C on = %v; want B,C,D,E with C off", tags, saved.Nodes[1].Enabled)
	}

	// Обновление, начатое до сохранения фильтра, применяет новый фильтр;
	// выключенной за это время подписке ответ не пишется.
	fetched := map[string]*subscriptionFetch{src.ID: fetchSubscriptionSource(src, locale.Settings{})}
	cur := load()
	cur.Sources[0].Skip = []map[string]string{{"tag": "/^D$/"}}
	applySubscriptionFetches(cur, fetched, nil)
	if tags := nodeTags(&cur.Sources[0]); strings.Contains(tags, "D") {
		t.Fatalf("the filter saved while loading is not applied: %s", tags)
	}
	cur.Sources[0].Enabled = false
	if applied := applySubscriptionFetches(cur, fetched, nil); len(applied) != 0 {
		t.Fatal("an answer is written to a subscription that was switched off")
	}
}
