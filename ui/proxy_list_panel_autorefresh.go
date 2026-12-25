package ui

import (
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"

	"singbox-launcher/api"
	"singbox-launcher/core"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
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

// autoRefreshSteps — сколько шагов отсчёта тикер сообщает индикатору за цикл.
//
// Шаг — секунда, и на каждом значок ↻ становится чуть тусклее; на нуле идёт
// запрос и яркость возвращается разом (см. refreshPulse).
const autoRefreshSteps = int(autoRefreshInterval / time.Second)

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
	// steps — период в секундах; 0 — autoRefreshSteps.
	steps int

	// onCountdown — индикатор обратного отсчёта: сколько шагов осталось до
	// запроса (autoRefreshSteps..0). Вызывается раз в секунду, всегда с
	// UI-потока. nil — индикатора нет.
	//
	// Отсчёт ведёт сам тикер, а не отдельная анимация в UI: два независимых
	// таймера неизбежно разъезжаются, и значок гас бы не в такт запросам.
	onCountdown func(left int)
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

// SetCountdownFunc вешает индикатор обратного отсчёта.
//
// Ставится до первого запуска тикера: колбэк захватывается горутиной на старте,
// и смена его на ходу до неё бы не доехала.
func (r *proxyAutoRefresh) SetCountdownFunc(f func(left int)) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.onCountdown = f
	r.mu.Unlock()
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
		countdown := r.onCountdown
		steps := r.steps
		if steps <= 0 {
			steps = autoRefreshSteps
		}
		go func() {
			// Шаг — секунда, а не весь интервал: тот же таймер и запускает
			// запрос, и гасит значок. Отдельный таймер на анимацию
			// разъезжался бы с запросами, и пульс шёл бы не в такт.
			t := time.NewTicker(time.Second)
			defer t.Stop()
			left := steps
			if countdown != nil {
				countdown(left)
			}
			for {
				select {
				case <-stop:
					return
				case <-t.C:
					left--
					if countdown != nil {
						countdown(left)
					}
					if left > 0 {
						continue
					}
					tick()
					left = steps
					if countdown != nil {
						countdown(left)
					}
				}
			}
		}()
	case !want && running:
		close(r.stop)
		r.stop = nil
		// Гасим индикатор: иначе значок замер бы полупотухшим, обещая
		// обновление, которого уже не будет (ушли на Local, свернули окно).
		if r.onCountdown != nil {
			r.onCountdown(-1)
		}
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

// refreshPulse — кнопка ↻, которая своим цветом показывает авто-обновление.
//
// Один элемент вместо двух: это и есть кнопка перечитывания (тот же клик, та
// же подсказка), и одновременно индикатор. Отдельный счётчик рядом со строкой
// мельтешил бы и сообщал то, чем пользователь всё равно не пользуется, —
// сколько секунд осталось. Здесь значок просто «дышит»: плавно тускнеет к
// моменту запроса и разом возвращается в полную яркость, когда данные
// перечитаны. Такое движение читается боковым зрением и не тянет на себя
// внимание.
//
// Картинка, а не Button с иконкой: у картинки есть прозрачность, у кнопки
// нет.
type refreshPulse struct {
	image   *canvas.Image
	fading  chan struct{} // не nil — значок тускнеет; закрыть — остановить
	content fyne.CanvasObject
}

// refreshPulseFaded — прозрачность значка на самом тусклом шаге: он ещё виден
// и в светлой теме, и в тёмной.
const refreshPulseFaded = 0.7

// refreshPulseFrames — сколько раз в секунду значок меняет яркость. Каждая
// перемена перерисовывает всё окно: анимация Fyne с её 60 кадрами в секунду
// держала занятой треть ядра процессора, пока открыта вкладка.
const refreshPulseFrames = 4

func newRefreshPulse(tapped func(), tooltip string) *refreshPulse {
	img := canvas.NewImageFromResource(icons.Refresh)
	img.FillMode = canvas.ImageFillContain
	img.SetMinSize(fyne.NewSquareSize(theme.IconInlineSize()))

	p := &refreshPulse{image: img}

	// Ширина под кнопку: голый значок занял бы ровно свои несколько пикселей, и
	// попасть по нему мышью было бы трудно. Заодно место в строке остаётся
	// постоянным, как было у прежней кнопки.
	size := fyne.NewSize(theme.IconInlineSize()*2, theme.IconInlineSize()*2)
	boxed := container.New(layout.NewGridWrapLayout(size), container.NewCenter(img))

	// TapWrap сам ставит курсор-указатель, так что кликабельность видна и без
	// подсказки; тултипа у него нет — оборачивать ради этого в кнопку значило
	// бы вернуть рамку, от которой мы и уходим.
	_ = tooltip
	p.content = fynewidget.NewTapWrap(boxed, tapped)
	return p
}

// Object — готовый к вставке в строку виджет.
func (p *refreshPulse) Object() fyne.CanvasObject {
	if p == nil {
		return nil
	}
	return p.content
}

// SetCountdown принимает шаги тикера: autoRefreshSteps — запрос только что
// прошёл, 0 — идёт сейчас, отрицательное — тикер остановлен.
//
// Между секундными шагами яркость меняется refreshPulseFrames раз: шагов всего
// пять, и без промежуточных «дыхание» выглядело бы ступенчатым.
func (p *refreshPulse) SetCountdown(left int) {
	if p == nil || p.image == nil {
		return
	}
	fyne.Do(func() {
		if p.fading != nil {
			close(p.fading)
			p.fading = nil
		}
		// Тикер остановлен — значок обычного цвета: он остаётся рабочей
		// кнопкой, даже когда авто-обновления нет.
		if left < 0 {
			p.fade(0)
			return
		}

		// Запрос прошёл (полный отсчёт впереди) — возвращаем яркость разом:
		// это и есть тот момент, ради которого индикатор существует.
		if left >= autoRefreshSteps {
			p.fade(0)
			return
		}

		// Между шагами — плавное угасание на одну секунду вперёд.
		from, to := stepFade(left+1), stepFade(left)
		stop := make(chan struct{})
		p.fading = stop
		go func() {
			ticker := time.NewTicker(time.Second / refreshPulseFrames)
			defer ticker.Stop()
			for frame := 1; frame <= refreshPulseFrames; frame++ {
				select {
				case <-stop:
					return
				case <-ticker.C:
				}
				now := from + (to-from)*float64(frame)/refreshPulseFrames
				fyne.Do(func() {
					if p.fading == stop {
						p.fade(now)
					}
				})
			}
		}()
	})
}

func (p *refreshPulse) fade(translucency float64) {
	p.image.Translucency = translucency
	p.image.Refresh()
}

// stepFade — прозрачность значка на шаге left: при полном отсчёте — яркий, на
// нуле — самый тусклый.
func stepFade(left int) float64 {
	if autoRefreshSteps <= 0 || left >= autoRefreshSteps {
		return 0
	}
	if left < 0 {
		left = 0
	}
	return refreshPulseFaded * (1 - float64(left)/float64(autoRefreshSteps))
}
