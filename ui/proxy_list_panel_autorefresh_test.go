package ui

import (
	"testing"
	"time"

	"singbox-launcher/api"
)

// Происхождение задержки переживает обновление списка: свой пинг остаётся
// своим, хотя машина в свежем ответе снова отдаёт задержку группы; цифра ядра
// остаётся помеченной и обновляется свежей.
func TestMergeKeepsDelayOrigin(t *testing.T) {
	current := []api.ProxyInfo{
		{Name: "own", Delay: 120},
		{Name: "core", Delay: 90, DelayFromCore: true},
		{Name: "failed", Delay: -1},
	}
	fresh := []api.ProxyInfo{
		{Name: "own", Delay: 300, DelayFromCore: true, CoreDelay: 300},
		{Name: "core", Delay: 95, DelayFromCore: true},
		{Name: "failed", Delay: 40, DelayFromCore: true},
		{Name: "new", Delay: 55, DelayFromCore: true},
	}

	got := mergePreservingOrder(current, fresh)

	want := []api.ProxyInfo{
		{Name: "own", Delay: 120, CoreDelay: 300},
		{Name: "core", Delay: 95, DelayFromCore: true},
		{Name: "failed", Delay: -1},
		{Name: "new", Delay: 55, DelayFromCore: true},
	}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Name != w.Name || got[i].Delay != w.Delay || got[i].DelayFromCore != w.DelayFromCore || got[i].CoreDelay != w.CoreDelay {
			t.Errorf("[%d] = {%s %d fromCore=%v}, want {%s %d fromCore=%v}",
				i, got[i].Name, got[i].Delay, got[i].DelayFromCore, w.Name, w.Delay, w.DelayFromCore)
		}
	}
}

// Авто-обновление обязано сохранять порядок строк и локальные пинги: иначе
// список прыгает под курсором раз в 5 секунд, а измеренные задержки стираются
// нулями из ответа машины (она про них не знает).
func TestMergePreservingOrder(t *testing.T) {
	current := []api.ProxyInfo{
		{Name: "direct-out", Delay: 79},
		{Name: "DE-1", Delay: 123},
		{Name: "NL-1", Delay: 161},
	}
	// Машина отдала тот же состав, но в другом порядке, без пингов, и
	// сменила выбранный узел в группе.
	fresh := []api.ProxyInfo{
		{Name: "NL-1", Now: "x"},
		{Name: "direct-out"},
		{Name: "DE-1"},
	}

	got := mergePreservingOrder(current, fresh)

	wantOrder := []string{"direct-out", "DE-1", "NL-1"}
	if len(got) != len(wantOrder) {
		t.Fatalf("len = %d, want %d", len(got), len(wantOrder))
	}
	for i, name := range wantOrder {
		if got[i].Name != name {
			t.Errorf("порядок сбит: [%d] = %q, want %q", i, got[i].Name, name)
		}
	}
	for _, p := range got {
		for _, old := range current {
			if old.Name == p.Name && p.Delay != old.Delay {
				t.Errorf("%s: пинг затёрт: %d, want %d", p.Name, p.Delay, old.Delay)
			}
		}
	}
	// Поля с машины применяются.
	if got[2].Now != "x" {
		t.Errorf("Now с машины не применился: %q", got[2].Now)
	}
}

// Состав всё-таки меняется: ушедшие узлы выпадают, новые дописываются в конец,
// чтобы не сдвигать уже видимые строки.
func TestMergePreservingOrderMembership(t *testing.T) {
	current := []api.ProxyInfo{
		{Name: "A", Delay: 10},
		{Name: "B", Delay: 20},
	}
	fresh := []api.ProxyInfo{
		{Name: "A"},
		{Name: "C"},
	}

	got := mergePreservingOrder(current, fresh)

	want := []string{"A", "C"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d (%v)", len(got), len(want), got)
	}
	for i, name := range want {
		if got[i].Name != name {
			t.Errorf("[%d] = %q, want %q", i, got[i].Name, name)
		}
	}
	if got[0].Delay != 10 {
		t.Errorf("пинг выжившего узла затёрт: %d", got[0].Delay)
	}
}

// Первое заполнение: показывать нечего, берём ответ машины как есть.
func TestMergePreservingOrderEmptyCurrent(t *testing.T) {
	fresh := []api.ProxyInfo{{Name: "A"}, {Name: "B"}}
	got := mergePreservingOrder(nil, fresh)
	if len(got) != 2 || got[0].Name != "A" || got[1].Name != "B" {
		t.Errorf("got %v, want порядок ответа машины", got)
	}
}

// Градиент пульса: на полном отсчёте значок яркий, к нулю уходит в тусклый,
// и промежуточные шаги лежат между краями. Иначе «дыхание» либо не заметно,
// либо значок пропадает совсем.
func TestStepFade(t *testing.T) {
	if got := stepFade(autoRefreshSteps); got != 0 {
		t.Errorf("на полном отсчёте значок не яркий: %v", got)
	}
	if got := stepFade(0); got != refreshPulseFaded {
		t.Errorf("на нуле значок не тусклый: %v", got)
	}
	// Монотонность: каждый следующий шаг не ярче предыдущего.
	for left := 1; left <= autoRefreshSteps; left++ {
		if stepFade(left) > stepFade(left-1) {
			t.Errorf("шаг %d тусклее шага %d", left, left-1)
		}
	}
	// Выход за границы не уводит за края.
	if stepFade(999) != 0 || stepFade(-1) != refreshPulseFaded {
		t.Errorf("за границами отсчёта: %v, %v", stepFade(999), stepFade(-1))
	}
}

// Полный набор точек обязан совпадать с интервалом опроса: иначе индикатор
// досчитает до нуля раньше или позже самого запроса.
func TestAutoRefreshStepsMatchInterval(t *testing.T) {
	if got := time.Duration(autoRefreshSteps) * time.Second; got != autoRefreshInterval {
		t.Errorf("шагов на %v, а интервал %v", got, autoRefreshInterval)
	}
}
