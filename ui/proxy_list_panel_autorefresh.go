package ui

import (
	"sync"
	"time"

	"fyne.io/fyne/v2"

	"singbox-launcher/api"
	"singbox-launcher/core"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
)

// autoRefreshInterval — период тихого перечитывания GET /proxies/{group} на
// вкладке Remote.
//
// 5 секунд: список узлов удалённой машины меняется не сам по себе, а от
// действий на ней (переключение узла из другого клиента, рестарт ядра), и
// пятисекундная задержка такие правки показывает как «почти сразу». Чаще
// смысла нет — это сетевой round-trip до роутера на каждый тик.
const autoRefreshInterval = 5 * time.Second

// proxyAutoRefresh — тикер тихого обновления списка прокси одной панели.
//
// Только для Remote: локальное ядро своё, все изменения его состава проходят
// через сам лаунчер, и опрашивать себя по кругу незачем. У удалённой машины
// собеседник внешний — её узел могли переключить мимо нас.
//
// Тикер сознательно НЕ живёт всё время работы приложения. Он поднимается лишь
// когда одновременно верно: вкладка Remote активна, машина подключена, окно не
// свёрнуто и система не спит. Фоновые запросы к роутеру, которые никто не
// видит, — это разряд батареи и мусор в логах машины; при уходе на Local или в
// трей тикер останавливается, а не «пропускает такты».
type proxyAutoRefresh struct {
	mu      sync.Mutex
	stop    chan struct{}
	tick    func()
	enabled bool // вкладка активна
	visible bool // окно не свёрнуто
	// interval — период; 0 — autoRefreshInterval.
	interval time.Duration
	// atOnce — первый тик сразу при включении, а не через период.
	atOnce bool
}

// SetTabActive сообщает, смотрит ли пользователь на эту вкладку.
func (r *proxyAutoRefresh) SetTabActive(on bool) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.enabled = on
	r.mu.Unlock()
	r.reconcile()
}

// SetWindowVisible сообщает, видно ли окно (не свёрнуто ли в трей).
func (r *proxyAutoRefresh) SetWindowVisible(on bool) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.visible = on
	r.mu.Unlock()
	r.reconcile()
}

// reconcile приводит состояние тикера к условиям: должен идти или нет.
func (r *proxyAutoRefresh) reconcile() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	want := r.enabled && r.visible && r.tick != nil
	running := r.stop != nil

	switch {
	case want && !running:
		stop := make(chan struct{})
		r.stop = stop
		tick := r.tick
		interval := r.interval
		if interval <= 0 {
			interval = autoRefreshInterval
		}
		atOnce := r.atOnce
		go func() {
			if atOnce {
				tick()
			}
			t := time.NewTicker(interval)
			defer t.Stop()
			for {
				select {
				case <-stop:
					return
				case <-t.C:
					tick()
				}
			}
		}()
	case !want && running:
		close(r.stop)
		r.stop = nil
	}
}

// Stop глушит тикер насовсем (закрытие окна).
func (r *proxyAutoRefresh) Stop() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stop != nil {
		close(r.stop)
		r.stop = nil
	}
}

// startAutoRefresh привязывает к панели тихое обновление списка.
//
// silent — тот же запрос, что и по кнопке ↻, но без побочных эффектов ручного
// действия: не трогает скролл, статус-строку и выделение (см. комментарий в
// silentRefreshProxies). Пользователь не должен замечать тик иначе как по
// изменившимся данным.
func (p *ProxyListPanel) startAutoRefresh(ac *core.AppController) {
	if p == nil || p.scope != services.ScopeRemote {
		return
	}
	p.autoRefresh = &proxyAutoRefresh{}
	p.autoRefresh.tick = func() {
		// Машина могла отключиться между тиками: запрос ушёл бы с пустой
		// группой и вернул «group "" not found» — ошибку на ровном месте.
		if _, _, connected := GetLxdRemoteOverride(); !connected {
			return
		}
		if platform.IsSleeping() {
			return
		}
		// Самолечение: после Stop/Start ядра или Deploy config выбранная
		// группа области сброшена в "" — silentRefresh с пустой группой
		// вечный no-op, и список застревал на «Reading the machine's
		// selector groups…» до Disconnect/Connect. Замечаем состояние и
		// перечитываем группы; не вышло (ядро ещё поднимается) — молча
		// ждём следующего тика. Сеть здесь, в горутине тикера, а не в
		// fyne.Do: RPC с недоступной машиной подвесил бы UI на таймаут.
		if ac != nil && ac.APIService != nil && ac.APIService.SelectedClashGroupIn(p.scope) == "" {
			if groups, isRemote, err := RemoteDaemonGroups(); isRemote && err == nil && len(groups) > 0 {
				fyne.Do(func() {
					p.ReloadGroups()
					p.Refresh()
				})
			}
			return
		}
		if p.silentRefresh != nil {
			p.silentRefresh(ac)
		}
	}
}

// silentRefreshProxies перечитывает список узлов, не трогая то, чем пользователь
// сейчас управляет.
//
// Отличия от ручного Refresh принципиальны для тикера раз в 5 секунд:
//   - НЕТ ScrollToTop: иначе список прыгал бы в начало каждые пять секунд, и
//     пролистать его до конца стало бы невозможно.
//   - НЕТ «Загружаю…» в статус-строке: она мигала бы вечно, а осмысленный
//     текст («узлов: N») пользователь прочитать не успевал бы.
//   - НЕТ пересортировки под курсором: порядок берётся прежний, иначе строка
//     уезжает из-под клика между наведением и нажатием.
//
// Пинги сохраняются так же, как в ручном пути: они локальные, машина о них
// ничего не знает и в ответе их нет.
//
// place показывает свежий ответ (UI-поток): какая группа сейчас на экране, знает
// только панель. Писать она обязана в СВОЮ область и СВОЙ виджет: тик мог
// прийти, когда на экране уже другая вкладка, и «активные» аксессоры положили
// бы узлы машины в список своего ядра.
func silentRefreshProxies(
	ac *core.AppController,
	scope services.ProxyScope,
	group string,
	place func(group string, fresh []api.ProxyInfo, now string),
) {
	if ac == nil || ac.APIService == nil || group == "" {
		return
	}
	if _, _, enabled, _ := EffectiveClashAPIConfigIn(ac, scope); !enabled {
		return
	}
	gen := CurrentGeneration()
	transport := EffectiveProxyTransportIn(ac, scope)
	proxies, now, err := transport.GroupProxies(group)
	if err != nil {
		// Тихий путь — тихая ошибка: всплывать диалогом раз в пять секунд
		// из-за моргнувшей сети нельзя. Ручной Refresh покажет её честно.
		debuglog.WarnLog("proxy_list_panel: auto-refresh failed: %v", err)
		return
	}
	fyne.Do(func() {
		if gen != CurrentGeneration() {
			return
		}
		if _, _, connected := GetLxdRemoteOverride(); scope == services.ScopeRemote && !connected {
			return
		}
		if ac.APIService.SelectedClashGroupIn(scope) != group {
			// Группу сменили, пока ответ шёл; новую прочитает следующий тик.
			return
		}
		place(group, proxies, now)
	})
}
