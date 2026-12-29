package ui

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/events"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/uitheme"
	"singbox-launcher/ui/components"
	"singbox-launcher/ui/configurator"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	machinesRemoveBodyText    = "Remove %s? Its config, wizard states and client keys are deleted from this launcher.\n\nAccess on the machine itself stays registered — revoke it there with `sing-box lxd client remove`."
	machinesUnbuiltTip        = "The settings of the machine are newer than its config. Press Deploy to build the config and send it."
	machinesDeployForCoreText = "The core on this machine was changed. Press Deploy: the config will be written for %s."
	machinesDriftTip          = "The machine runs a different config than the one saved here. Press Deploy to send it."
	machinesServiceTip        = "Service: restart, update the core, pairing, paths and logs"
	powerRestartBodyText      = "Restart the core on %s? Everyone routing through that machine loses VPN for a moment; if the start fails, the machine is left without a core."
)

// Правая колонка вкладки Remote — список удалённых машин (SPEC 098 §2.1).
//
// Заменяет собой три разбросанных места: дропдаун выбора машины в шапке
// Servers, блок питания там же и область Remote в окне подключения. Смысл
// сведения — не эстетика: пока выбор машины и таргет конфига были разными
// переключателями, можно было собрать конфиг для роутера и задеплоить его на
// VPS. Здесь у каждой строки свои Configure и Deploy, и промахнуться нечем.

// Повторы Connect: наблюдался отказ, когда connect() возвращал «no route to
// host» мгновенно, хотя curl к тому же адресу в ту же секунду отвечал —
// диагноз 2026-08-25: это флап политики macOS «Локальная сеть», nehelper не
// мог прочитать подпись бандла (см. platform.DiagnoseLanDenial). Плюс обычные
// короткие провалы сети (роутер перезагружается, точка роняет клиента). Пять
// попыток с паузой в 3 секунды перекрывают и то и другое; дальше это уже
// устойчивый отказ, и молотить сеть смысла нет — по нему запускается
// диагностика, и её вердикт дописывается к тексту ошибки.
const (
	connectAttempts   = 5
	connectRetryDelay = 3 * time.Second
)

// machineListPanel — состояние правой колонки.
type machineListPanel struct {
	ac       *core.AppController
	registry *services.RemoteRegistry
	list     *fyne.Container
	// rows — строки машин по id. Живут, пока машина в реестре: перерисовка
	// меняет их содержимое, а не пересоздаёт, и ничего под мышью не мигает.
	rows map[string]*machineRow
	// selected — строка, которую выделили нажатием.
	selected  *machineRow
	container *fyne.Container
	// proxies — панель списка узлов слева. Панель машин ею управляет: до
	// Connect она скрыта, после — показывается и перечитывается.
	proxies *ProxyListPanel
	// health — последний известный статус каждой машины, чтобы перерисовка
	// строки не ходила в сеть заново.
	health map[string]services.RemoteHealth
	// errLog — история сетевых отказов по машинам за текущую сессию.
	//
	// Строка показывает только последнюю ошибку, а разбирать «почему не
	// соединяется» приходится по картине: сбоит ли постоянно или гасится
	// повтором, менялся ли текст. Держать это в памяти процесса дешевле, чем
	// просить пользователя лезть в лог-файл, и честнее, чем показывать одну
	// последнюю строку как всю правду.
	errLog map[string][]connectFailure
	errMu  sync.Mutex
	// connectAttempt — номер текущей попытки соединения по машинам (0 = не
	// соединяемся).
	//
	// Нужно для индикации: с повторами Connect занимает до
	// connectAttempts*connectRetryDelay секунд, и без признака работы это
	// выглядит как зависшая кнопка.
	connectAttempt map[string]int
	// moreOpen — раскрыта ли панель дополнительных инструментов у машины.
	moreOpen map[string]bool
	// liveness — свежесть ответов машины: сколько опросов подряд не дошло.
	//
	// Отдельно от health намеренно: health — это то, что машина СКАЗАЛА о
	// себе, liveness — доходят ли ответы вообще. Смешать их значило бы
	// стирать последнее известное состояние ядра на первом же промахе.
	liveness map[string]machineLiveness
	// stopHeartbeat гасит фоновый опрос при закрытии.
	//
	// Сейчас не закрывается никем и по факту живёт весь запуск: панель
	// строится ровно один раз, из CreateRemoteTab (ui/app.go), и вкладки
	// Fyne не разрушаются. Канал держим точкой останова — она нужна тестам,
	// которые поднимают панель отдельно, и будущему teardown вкладки; без
	// него горутину heartbeat было бы нечем остановить вовсе.
	stopHeartbeat chan struct{}
	// builtSums — кэш sha256 локально собранного config.json машин: строка
	// перерисовывается на каждом изменении health, а файл меняется только на
	// Save в Конфигураторе. Пересчёт — при смене mtime/размера.
	builtSums map[string]builtConfigSum
	// builtForCore — собранный конфиг в форме другого ядра, чем на машине.
	builtForCore map[string]builtForCore
	// deployDrift — расходился ли собранный конфиг с работающим на машине при
	// последней отрисовке. Heartbeat сверяет с ним свежий ответ: Save не
	// меняет health, и без этого оранжевая точка ждала бы чужого повода.
	deployDrift map[string]bool
	// unbuilt — настройки машины новее её собранного конфига (refreshUnbuilt);
	// building — конфиг собирает кнопка Deploy. Только UI-поток.
	unbuilt, building map[string]bool
	// deploying — что сейчас идёт на машину, кто бы это ни начал. Только UI-поток.
	deploying map[string]services.DeployProgress
	// unbuiltSeen — по каким файлам посчитан ответ refreshUnbuilt.
	unbuiltMu   sync.Mutex
	unbuiltSeen map[string]unbuiltAnswer
	// commands — список команд демона машины (SPEC 162 §4.2): heartbeat
	// обновляет его, пока у машины открыто окно Service, окно читает без
	// сети. Только UI-поток.
	commands map[string]serviceCommandsCache
}

// connectFailure — одна неудачная попытка соединения.
type connectFailure struct {
	When    time.Time
	Attempt int
	Err     string
}

// maxConnectFailures — сколько отказов помним на машину.
//
// Ограничение нужно: при недоступной машине пользователь может жать Connect
// десятки раз, и без предела список рос бы всю сессию. Держим последние —
// именно они объясняют текущее состояние.
const maxConnectFailures = 50

// CreateMachineListPanel строит правую колонку вкладки Remote.
func CreateMachineListPanel(ac *core.AppController, proxies *ProxyListPanel) fyne.CanvasObject {
	p := &machineListPanel{
		ac:             ac,
		registry:       services.NewRemoteRegistry(ac.FileService.Layout.Data),
		proxies:        proxies,
		rows:           make(map[string]*machineRow),
		health:         make(map[string]services.RemoteHealth),
		errLog:         make(map[string][]connectFailure),
		connectAttempt: make(map[string]int),
		moreOpen:       make(map[string]bool),
		liveness:       make(map[string]machineLiveness),
		stopHeartbeat:  make(chan struct{}),
		builtSums:      make(map[string]builtConfigSum),
		builtForCore:   make(map[string]builtForCore),
		deployDrift:    make(map[string]bool),
		unbuilt:        make(map[string]bool),
		building:       make(map[string]bool),
		deploying:      make(map[string]services.DeployProgress),
		unbuiltSeen:    make(map[string]unbuiltAnswer),
		commands:       make(map[string]serviceCommandsCache),
	}
	p.list = container.NewVBox()

	addBtn := widget.NewButtonWithIcon(locale.T("Add"), icons.Add, func() {
		OpenAddMachineWindow(ac, func() {
			// Только что добавленная машина ещё не подключена — узлов у неё
			// для нас нет, и Refresh ушёл бы с пустой группой.
			p.Reload()
		})
	})
	addBtn.Importance = widget.MediumImportance

	// «Order» — окно ручного порядка машин (machine_order_window.go).
	// Пока окно открыто, под значком видна подложка.
	orderBtn := fynewidget.NewIconButton(icons.Order, locale.T("Order"), nil)
	orderBtn.Importance = widget.LowImportance
	mark := func(open bool) {
		orderBtn.Importance = widget.LowImportance
		if open {
			orderBtn.Importance = widget.MediumImportance
		}
		orderBtn.Refresh()
	}
	orderBtn.OnTapped = func() { p.showMachineOrderWindow(mark) }

	header := container.NewBorder(nil, nil,
		widget.NewLabelWithStyle(locale.T("MACHINES"), fyne.TextAlignLeading,
			uitheme.Heading),
		container.NewHBox(orderBtn, addBtn),
	)

	scroll := container.NewVScroll(container.NewBorder(nil, nil, nil, components.NewScrollGutter(), p.list))
	p.container = container.NewBorder(container.NewVBox(header, widget.NewSeparator()), nil, nil, nil, scroll)
	p.Reload()

	// Активная машина меняется и снаружи панели: переход на вкладку Local
	// снимает транспорт (SPEC 098 — Local всегда про своё ядро). Без этой
	// подписки маркер ● оставался бы висеть на машине, с которой разговор
	// уже не идёт.
	//
	// health-кеш здесь НЕ сбрасывается: соединение живёт, пока его не снял
	// явный Disconnect, и переключение вкладок его не рвёт. Сброс по этому
	// сигналу возвращал строку к «Connect» после каждого захода на Local —
	// связь была жива, а кнопка предлагала подключиться заново.
	//
	// Свой кеш чистит сам disconnectMachine, там же, где рвёт канал.
	OnOverrideChanged(func() {
		fyne.Do(p.redrawRows)
	})
	// Фоновый опрос активной машины: без него строка живёт кешем последнего
	// действия пользователя и показывает зелёный маркер над лежащим сервером
	// (см. ui/machine_heartbeat.go).
	p.startHeartbeat()
	// SPEC 164: сборка конфига машины живёт в презентере Мастера, обход
	// авто-деплоя в core зовёт её через хук. Ставится здесь, потому что
	// панель — единственный владелец цепочки «машина → Configure → Deploy».
	services.WatchDeploys(p.onDeployProgress)
	ac.MachineConfigRebuildFunc = configurator.RebuildMachineConfig
	if ac.EventBus != nil {
		ac.EventBus.Subscribe(events.MachineAutoDeploy, func(e events.Event) {
			payload, ok := e.Payload.(events.MachineAutoDeployPayload)
			if !ok {
				return
			}
			p.onAutoDeploy(payload)
		})
	}
	return p.container
}

// Reload перечитывает реестр и перерисовывает строки.
//
// Никаких сетевых опросов здесь: показ списка — не повод стучаться к чужим
// хостам. Состояние машины появляется только после явного Connect.
func (p *machineListPanel) Reload() {
	list, err := p.registry.List()
	if err != nil {
		debuglog.WarnLog("machine list: read registry: %v", err)
	}
	p.showMachines(list)
}

// showMachines приводит строки списка к записям реестра.
func (p *machineListPanel) showMachines(list []services.RemoteDaemon) {
	activeID, _, _ := GetLxdRemoteOverride()
	rows := make(map[string]*machineRow, len(list))
	objects := make([]fyne.CanvasObject, 0, len(list)+1)
	for _, d := range list {
		row := p.rows[d.ID]
		if row == nil {
			row = newMachineRow(p)
		}
		row.update(d, d.ID == activeID)
		rows[d.ID] = row
		objects = append(objects, row.block)
	}
	p.rows = rows
	if len(list) == 0 {
		// Пустой список — не ошибка: пользователь ещё не сопрягался ни с чем.
		// Говорим, что делать, вместо пустого места.
		hint := widget.NewLabel(locale.T("No remote machines yet. Press “+ Add” and paste the invite printed by `sing-box lxd` on the machine you want to manage."))
		hint.Wrapping = fyne.TextWrapWord
		objects = append(objects, hint)
	}
	p.list.Objects = objects
	p.list.Refresh()
}

// machineRow — блок одной машины: паспорт с кнопкой Connect, а у подключённой
// ещё ядро, действия с конфигом и дополнительные инструменты.
//
// Виджеты создаются один раз, update меняет их содержимое по картам панели.
// Обработчики берут запись и состояние в момент нажатия.
type machineRow struct {
	p         *machineListPanel
	d         services.RemoteDaemon
	connected bool
	running   bool

	block      *fynewidget.SettingsBlock
	head, core *fynewidget.ListRow
	actions    *fyne.Container
	tools      *revealBox

	connect            *widget.Button
	headGear, coreGear *dottedButton
	power              *widget.Button
	restart            *ttwidget.Button
	configure, deploy  *dottedButton
	resources          *ttwidget.Button
	more               *ttwidget.Button
}

func newMachineRow(p *machineListPanel) *machineRow {
	r := &machineRow{p: p, head: fynewidget.NewListRow(), core: fynewidget.NewListRow()}
	icon := func(res fyne.Resource, tip string, tapped func()) *ttwidget.Button {
		b := fynewidget.NewIconButton(res, tip, tapped)
		b.Importance = widget.LowImportance
		return b
	}

	// Паспорт. Правка и удаление — над записью, а не над ядром, поэтому
	// доступны и без соединения; Connect — про канал к адресу.
	r.connect = widget.NewButton("", func() {
		if r.connected {
			p.disconnectMachine()
			return
		}
		p.connectMachine(r.d)
	})
	// ⚙ — окно Service машины (SPEC 161 §4.1): до Connect стоит у паспорта и
	// без точки (рецепты есть и без связи, а состояние неизвестно), после —
	// у ядра.
	r.headGear = newDottedButton(icon(icons.Settings, "", r.openService))
	r.head.AddAction("", icons.Edit, locale.T("Edit name, address and platform"), func() { p.editMachine(r.d) })
	r.head.AddAction("", icons.Delete, locale.T("Remove this machine"), func() { p.removeMachine(r.d) })
	r.head.AddAlways(r.headGear.box, r.connect)

	// Ядро. ⓘ — всё, что демон сообщил о себе: в строку не влезает.
	info := icon(icons.Info, locale.T("What the daemon reports about itself"), func() {
		p.showHealthDetails(r.d, p.health[r.d.ID])
	})
	r.coreGear = newDottedButton(icon(icons.Settings, "", r.openService))
	r.power = widget.NewButtonWithIcon("", icons.Start, func() { p.togglePower(r.d, r.running) })
	// ↻ — Stop и Start одним действием, только на работающем ядре: перезапуск
	// остановленного — это просто Start.
	r.restart = ttwidget.NewButtonWithIcon("", icons.Restart, func() { p.restartCore(r.d) })
	r.restart.SetToolTip(locale.TN(1, "Restart the core"))
	r.core.AddAlways(info, r.coreGear.box, r.power, r.restart)

	for _, row := range []*fynewidget.ListRow{r.head, r.core} {
		row.OnTapped = func(fyne.KeyModifier) { r.pick() }
		row.OnSecondary = func(e *fyne.PointEvent) {
			r.pick()
			r.showMenu(e)
		}
	}

	r.configure = newDottedButton(ttwidget.NewButtonWithIcon(locale.T("Configure"), icons.Configurator, func() {
		configurator.ShowConfigWizardForMachine(p.ac.UIService.MainWindow, r.d)
	}))
	r.deploy = newDottedButton(ttwidget.NewButtonWithIcon(locale.T("Deploy"), icons.Upload, func() { p.deployTo(r.d) }))
	// RES — файлы, на которые ссылается конфиг машины (SPEC 063). Рядом с
	// Deploy: тот заливает недостающее молча, а здесь видно, что лежит там.
	// Со словом колонка машин стала бы шире, и окно раздвигалось бы при Connect.
	r.resources = fynewidget.NewIconButton(icons.Storage, locale.T("Resources"), func() { OpenMachineResourcesWindow(p.ac, r.d) })
	// Стрелка прижата к правому краю: она про раскрытие, а не продолжение
	// ряда действий.
	r.more = icon(icons.ChevronDown, locale.T("More tools"), r.toggleTools)
	r.actions = fynewidget.SettingsContent(container.NewBorder(nil, nil, nil, r.more,
		container.NewHBox(r.configure.box, r.deploy.box, r.resources)))

	// Инструменты раскрываются под строкой, а не всплывающим меню: блок не
	// перекрывает соседние машины и не исчезает при промахе мышью.
	r.tools = newRevealBox(fynewidget.SettingsContent(fynewidget.NewFlowBox(
		widget.NewButtonWithIcon(locale.T("Traffic profiler"), icons.Traffic, func() { OpenMachineProfiler(p.ac, r.d) }),
		widget.NewButtonWithIcon(locale.T("Diagnostics"), icons.Diagnostics, func() {
			openCoreDiagnosticsWindow(p.ac, core.CoreTarget{Scope: services.ScopeRemote, MachineID: r.d.ID}, r.d.Name)
		}),
		widget.NewButtonWithIcon(locale.T("Host telemetry"), icons.Remote, func() { OpenMachineHostWindow(p.ac, r.d) }),
	)))
	r.block = fynewidget.NewSettingsBlock("", r.head, r.core, r.actions, r.tools)
	return r
}

func (r *machineRow) openService() {
	OpenServiceWindow(r.p.ac, newRemoteServiceSource(r.p, r.d), serviceTabAuto)
}

func (r *machineRow) openWireLog() { OpenMachineWireLogWindow(r.p.ac, r.d, r.p) }

// pick выделяет строку: у выделенной карандаш и корзина видны без мыши.
func (r *machineRow) pick() {
	if old := r.p.selected; old != nil && old != r {
		old.head.Selected = false
		old.head.Refresh()
	}
	r.p.selected = r
	r.head.Selected = true
	r.head.Refresh()
}

func (r *machineRow) showMenu(e *fyne.PointEvent) {
	menu := fyne.NewMenu("",
		fyne.NewMenuItem(locale.T("Edit"), func() { r.p.editMachine(r.d) }),
		fyne.NewMenuItem(locale.T("Service"), r.openService),
		fyne.NewMenuItem(locale.T("Exchange log"), r.openWireLog),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem(locale.T("Delete"), func() { r.p.removeMachine(r.d) }),
	)
	widget.ShowPopUpMenuAtPosition(menu, r.p.ac.UIService.MainWindow.Canvas(), e.AbsolutePosition)
}

func (r *machineRow) toggleTools() {
	open := !r.p.moreOpen[r.d.ID]
	r.p.moreOpen[r.d.ID] = open
	r.showTools(open)
	r.block.Refresh()
	if open {
		r.tools.animate()
	}
}

func (r *machineRow) showTools(open bool) {
	r.tools.Hidden = !r.connected || !open
	icon := icons.ChevronDown
	if open {
		icon = icons.ChevronUp
	}
	r.more.SetIcon(icon)
}

// update приводит блок к состоянию машины.
func (r *machineRow) update(d services.RemoteDaemon, active bool) {
	p := r.p
	r.d = d
	// Соединения с машиной ещё не было — про её ядро мы не знаем ничего, и
	// узнать можем только сходив по сети, чего без спроса делать нельзя.
	//
	// active — обязательное условие: транспорт в APIService один, и
	// подключённой может быть ровно одна машина. Без него строка, чей канал
	// перехватила соседняя, показывала бы Deploy — а он отправил бы конфиг не
	// на ту машину, что написана в строке.
	health, hasHealth := p.health[d.ID]
	live := p.liveness[d.ID]
	r.connected = active && hasHealth
	level, verdict, verdictTip := machineServiceVerdict(health, live, r.connected)

	r.updateHead(active, health, live, level, verdict, verdictTip)

	// До Connect видно только паспорт. Configure тоже: конфиг ссылается на
	// `<state_dir>/resources/…`, а state_dir приезжает при соединении, и без
	// него ядро не поднялось бы после Deploy.
	r.core.Hidden, r.actions.Hidden = !r.connected, !r.connected
	r.showTools(p.moreOpen[d.ID])
	if r.connected {
		r.updateCore(health, level, verdict, verdictTip)
		r.updateActions(health)
	}
	r.block.Refresh()
}

func (r *machineRow) updateHead(active bool, health services.RemoteHealth, live machineLiveness, level serviceLevel, verdict, verdictTip string) {
	p, d := r.p, r.d
	// Кружок канала: зелёный — соединены, жёлтый — ответы перестали доходить,
	// идут повторы, красный — не отвечает, серый — не подключались. Нажатие
	// открывает журнал обмена, подсказка называет состояние словами.
	state := markerFor(r.connected, health, live)
	marker := icons.DotIdle
	switch state {
	case markerLive:
		marker = icons.DotOK
	case markerFlaky:
		marker = icons.DotWarning
	case markerDown:
		marker = icons.DotError
	}
	r.head.SetName(marker, d.Name, "")
	r.head.SetLead(markerTooltip(state), r.openWireLog)
	r.head.Used = active

	tgt := d.Target()
	platformText := fmt.Sprintf("%s/%s", tgt.GOOS, tgt.GOARCH)
	var parts []fynewidget.RowPart
	if level == serviceLevelDown {
		parts = append(parts, fynewidget.RowPart{
			Text: strings.Join(strings.Fields(verdict), " "), Color: theme.ColorNameError,
			Tapped: r.openService, ToolTip: verdict + "\n\n" + verdictTip,
		})
	}
	// Ядра неподключённой машины в списке нет — ход авто-деплоя виден у паспорта.
	stage := ""
	if !r.connected {
		stage = p.deployStageText(d.ID)
	}
	r.head.SetBusy(stage != "")
	if stage != "" {
		parts = append(parts, fynewidget.RowPart{Text: stage, Color: theme.ColorNameForeground})
	}
	r.head.SetDetails(append(parts, fynewidget.RowPart{Text: platformText}, fynewidget.RowPart{Text: d.Addr})...)
	r.head.ToolTip = d.Name + "\n" + platformText + " · " + d.Addr

	r.headGear.box.Hidden = r.connected
	r.headGear.set("", locale.T(machinesServiceTip), true)

	// Номер попытки прямо в кнопке: с повторами ожидание доходит до 15 секунд,
	// и «вторая из пяти» отвечает на вопрос «оно ещё живо или зависло».
	// Кнопка на это время неактивна: второе нажатие запустило бы второй цикл
	// повторов поверх первого.
	attempt := p.connectAttempt[d.ID]
	text := locale.T("Connect")
	switch {
	case r.connected:
		text = locale.T("Disconnect")
	case attempt > 0:
		text = locale.Tf("Connecting… %d/%d", attempt, connectAttempts)
	}
	r.connect.SetText(text)
	setEnabled(r.connect, r.connected || attempt == 0)
}

func (r *machineRow) updateCore(health services.RemoteHealth, level serviceLevel, verdict, verdictTip string) {
	r.running = health.CoreStatus == "started"
	// Текст ошибки связи — в строке машины: две копии одной ошибки шумят.
	stage := r.p.deployStageText(r.d.ID)
	title := machineCoreTitle(health)
	if stage != "" {
		title = stage
	}
	r.core.SetBusy(stage != "")
	r.core.SetName(nil, title, "")
	var parts []fynewidget.RowPart
	if level != serviceLevelDown && verdict != "" {
		parts = append(parts, fynewidget.RowPart{
			Text: locale.T("older than required"), Color: theme.ColorNameWarning,
			Tapped: r.openService, ToolTip: verdict + "\n" + locale.T(serviceCoreOlderTip),
		})
	}
	if !r.running && r.p.needsDeployForCore(r.d.ID, health) {
		parts = append(parts, fynewidget.RowPart{
			Text: locale.T("press Deploy"), Color: theme.ColorNameError,
			Tapped: func() { r.p.deployTo(r.d) }, ToolTip: locale.Tf(machinesDeployForCoreText, health.Version),
		})
	}
	// Версия — первый вопрос при разборе сбоя: умеет ли та сторона то, что мы
	// отправляем.
	r.core.SetDetails(append(parts, fynewidget.RowPart{Text: health.Version})...)
	r.core.ToolTip = strings.Trim(health.Version+" · "+health.CoreStatus, " ·")

	// Точка на ⚙: жёлтая — ядро старее требуемого, красная — демон не отвечает
	// или выключил функцию из-за папки; подсказка говорит, что чинить.
	dot := fyne.ThemeColorName("")
	switch level {
	case serviceLevelDown, serviceLevelPaths:
		dot = theme.ColorNameError
	case serviceLevelCore:
		dot = theme.ColorNameWarning
	}
	if verdictTip == "" {
		verdictTip = locale.T(machinesServiceTip)
	}
	r.coreGear.set(dot, verdictTip, true)

	// Машина не отвечает — управлять её ядром нечем.
	text, icon := locale.T("Start"), icons.Start
	if r.running {
		text, icon = locale.T("Stop"), icons.Stop
	}
	r.power.SetIcon(icon)
	r.power.SetText(text)
	// Остановка посреди Deploy сорвала бы его.
	setEnabled(r.power, health.Err == "" && stage == "")
	setEnabled(r.restart, health.Err == "" && r.running && stage == "")
}

func (r *machineRow) updateActions(health services.RemoteHealth) {
	p, id := r.p, r.d.ID
	// Красная точка на Configure — последний Deploy не завёлся, и ядро
	// откатилось на last-good. Лечится там: конфиг надо поправить, а не
	// отправить ещё раз.
	if health.InterruptedApply {
		r.configure.set(theme.ColorNameError, interruptedApplyTip(health.CoreCloseTimeout), true)
	} else {
		r.configure.set("", "", true)
	}

	// Жёлтая точка на Deploy — на машине работает не тот конфиг, что собран
	// здесь (sha256 файла ≠ active_sha демона), или настройки новее конфига.
	drift := p.configDrift(id, health)
	p.deployDrift[id] = drift
	dot, tip := fyne.ThemeColorName(""), ""
	stage := p.deployStageText(id)
	// Слово прежнее: с длинным колонка машин стала бы шире, и окно раздвинулось бы.
	r.deploy.setBusy(stage != "", icons.Upload)
	switch {
	case stage != "":
		tip = stage
	case p.unbuilt[id]:
		dot, tip = theme.ColorNameWarning, locale.T(machinesUnbuiltTip)
	case p.needsDeployForCore(id, health):
		dot, tip = theme.ColorNameWarning, locale.Tf(machinesDeployForCoreText, health.Version)
		if !r.running {
			dot = theme.ColorNameError
		}
	case drift:
		dot, tip = theme.ColorNameWarning, locale.T(machinesDriftTip)
	case p.builtConfigSHA(id) != "":
		tip = locale.T("The machine runs the config saved here.")
	}
	r.deploy.set(dot, tip, health.Err == "" && stage == "")
	setEnabled(r.resources, health.Err == "")
}

// machineCoreTitle — состояние ядра машины словами. Статусы демона: idle |
// started | fatal; незнакомый показывается как есть.
func machineCoreTitle(h services.RemoteHealth) string {
	if h.Err != "" {
		return locale.T("Unreachable")
	}
	switch h.CoreStatus {
	case "started":
		return locale.T("Running")
	case "idle":
		return locale.T("Stopped")
	case "fatal":
		return locale.T("Did not start")
	case "":
		return locale.T("Machine answers")
	}
	return h.CoreStatus
}

// selectMachine делает машину активной: список прокси слева начинает
// показывать её узлы.
//
// Выбор эфемерный (SPEC 097 §4.3) — не переживает перезапуск, чтобы лаунчер
// всегда стартовал со своим ядром.
func (p *machineListPanel) connectMachine(d services.RemoteDaemon) {
	// Соединение ровно одно: транспорт в APIService единственный, и
	// SetLxdRemoteOverride закрывает предыдущий. Прежняя машина обязана
	// отключиться и в UI — иначе её строка остаётся с Disconnect, статусом и
	// Deploy, а кнопки эти уже ходят по каналу ДРУГОЙ машины: Deploy отправил
	// бы конфиг не туда, куда показывает строка.
	//
	// Гасим до переключения, пока прежний транспорт ещё жив: его окна
	// (профайлер, телеметрия) должны закрыться по своей машине, а не по новой.
	if prevID, _, ok := GetLxdRemoteOverride(); ok && prevID != d.ID {
		CloseMachineProfiler(prevID)
		CloseMachineHostWindow(prevID)
		delete(p.health, prevID)
		delete(p.connectAttempt, prevID)
		delete(p.liveness, prevID)
		CloseMachineWireLogWindow(prevID)
		CloseMachineCoreLogWindow(prevID)
		debuglog.InfoLog("machine list: %q disconnected — connecting to %q", prevID, d.ID)
	}
	if err := SetLxdRemoteOverride(p.ac, d.ID); err != nil {
		debuglog.WarnLog("machine list: connect %q: %v", d.ID, err)
		dialog.ShowError(err, p.ac.UIService.MainWindow)
		return
	}
	// Спрашиваем состояние ядра — сетевой поход по явной команде
	// пользователя. Блокирующий вызов, поэтому в горутине: недоступная машина
	// отвечает по таймауту REST-клиента.
	//
	// Повторяем до connectAttempts раз с паузой: наблюдался отказ, при котором
	// connect() возвращал «no route to host» мгновенно, хотя curl к тому же
	// адресу в ту же секунду отвечал 200. Диагноз 2026-08-25 — не провал
	// L2/ARP, а флап политики macOS «Локальная сеть» (nehelper не читает
	// подпись бандла, см. platform.DiagnoseLanDenial); повтор через несколько
	// секунд нередко попадает в окно, когда политика перепроверилась.
	p.connectAttempt[d.ID] = 1
	p.redrawRows()
	go func() {
		var h services.RemoteHealth
		// firstFail — начало серии отказов для окна Service («не отвечает
		// N мин»): первая неудачная попытка, а не последняя.
		var firstFail time.Time
		for attempt := 1; attempt <= connectAttempts; attempt++ {
			// Пользователь переключился на другую машину или отключился —
			// повторять дальше незачем: результат всё равно будет выброшен.
			if nowID, _, ok := GetLxdRemoteOverride(); !ok || nowID != d.ID {
				break
			}
			if attempt > 1 {
				fyne.Do(func() {
					// Не воскрешать счётчик, стёртый переключением на другую
					// машину: иначе строка навсегда застревает на неактивной
					// «Connecting… 5/5» и повторить Connect нельзя.
					if nowID, _, ok := GetLxdRemoteOverride(); ok && nowID == d.ID {
						p.connectAttempt[d.ID] = attempt
						p.redrawRows()
					}
				})
			}
			h = p.registry.Health(d.ID)
			if h.Err == "" {
				break
			}
			if firstFail.IsZero() {
				firstFail = time.Now()
			}
			debuglog.WarnLog("machine list: %q unreachable (attempt %d/%d): %s",
				d.ID, attempt, connectAttempts, h.Err)
			p.recordFailure(d.ID, attempt, h.Err)
			if attempt < connectAttempts {
				time.Sleep(connectRetryDelay)
			}
		}
		// Мгновенный «no route to host» на macOS — сигнатура блокировки
		// «Локальной сети» (NECP при сломанной подписи бандла), а не сетевой
		// отказ; контрольный dial отличает её и от настоящей недоступности,
		// и от уже прошедшего флапа. Сетевой вызов — потому здесь, до fyne.Do.
		if h.Err != "" && strings.Contains(h.Err, "no route to host") {
			verdict := platform.DiagnoseLanDenial(d.Addr)
			if hint := lanDenialHint(verdict); hint != "" {
				debuglog.WarnLog("machine list: %q lan diagnosis: %s", d.ID, verdict)
				h.Err += "\n\n" + hint
			}
		}
		unbuilt := p.refreshUnbuilt(d.ID)
		fyne.Do(func() {
			p.unbuilt[d.ID] = unbuilt
			// Пока шли повторы, пользователь мог нажать Connect у другой
			// машины: connectMachine уже переключил транспорт и стёр наши
			// карты. Результат прежней машины к текущей строке отношения не
			// имеет — выбрасываем, как это делает heartbeat. Иначе исход
			// чужой попытки (unreachable → SetEnabled(false)+Clear) гасил бы
			// шапку и список уже подключённой машины, а health воскрешал бы
			// удалённую запись.
			if nowID, _, stillOK := GetLxdRemoteOverride(); !stillOK || nowID != d.ID {
				debuglog.InfoLog("machine list: %q connect result discarded — active machine is now %q", d.ID, nowID)
				// Попытка закончилась — строка обязана вернуть кнопку Connect.
				delete(p.connectAttempt, d.ID)
				p.redrawRows()
				return
			}
			p.connectAttempt[d.ID] = 0
			p.health[d.ID] = h
			// Connect — точка отсчёта для heartbeat: его вердикт заменяет
			// всё, что накопилось до него.
			live := machineLiveness{}
			if h.Err != "" {
				// Соединиться не удалось за все попытки — это уже устойчивый
				// отказ, а не «моргнуло»: маркер обязан быть красным сразу,
				// а не жёлтым до следующих двух промахов heartbeat.
				live.FailStreak = heartbeatFailThreshold
				live.LastErr = h.Err
				live.FailSince = firstFail
			} else {
				live.LastOK = time.Now()
			}
			p.liveness[d.ID] = live
			p.redrawRows()

			if h.Err != "" {
				// Без попапа: маркер строки краснеет, а полный текст последней
				// ошибки лежит в ⓘ. Модальное окно на каждую неудачу мешает
				// повторить попытку и ничего не добавляет к тому, что уже
				// видно в строке.
				debuglog.WarnLog("machine list: %q unreachable after %d attempts: %s",
					d.ID, connectAttempts, h.Err)
				// Слева могли остаться узлы машины, с которой мы разорвали
				// связь ради этой попытки. Показывать их под недоступной
				// машиной значит показывать данные не той машины — очищаем.
				p.proxies.SetEnabled(false)
				p.proxies.Clear()
				return
			}
			// Узлы читаем ТОЛЬКО если ядро на машине запущено. При idle их
			// физически нет: демон ответит «service is not started», и
			// пользователь получил бы ошибку там, где достаточно нажать Start.
			if h.CoreStatus != "started" {
				debuglog.InfoLog("machine list: %q connected, core is %q — press Start to load nodes",
					d.ID, h.CoreStatus)
				return
			}
			p.proxies.SetEnabled(true)
			p.loadNodes()
		})
	}()
}

// showHealthDetails показывает всё, что демон сообщил о себе.
//
// Отдельное окно, а не диалог: строк много и они длинные (хеши по 64 символа,
// путь к state-dir), а высокий модальный попап Fyne раздувает на весь экран.
//
// Значения показываются как есть, без «причёсывания»: это диагностика, и
// подмена пустого поля прочерком или домысленным текстом здесь стоила бы
// дороже, чем пустая строка.
func (p *machineListPanel) showHealthDetails(d services.RemoteDaemon, h services.RemoteHealth) {
	rows := [][2]string{
		{locale.T("Machine"), d.Name},
		{locale.T("Address"), d.Addr},
		{locale.T("Platform"), fmt.Sprintf("%s/%s", d.Target().GOOS, d.Target().GOARCH)},
		{locale.T("Daemon version"), h.Version},
		{locale.T("Core status"), h.CoreStatus},
		{locale.T("State dir"), h.StateDir},
		{locale.T("Active config sha256"), h.ActiveSHA},
		{locale.T("Last-good config sha256"), h.LastGoodSHA},
		{locale.T("Built config sha256 (local)"), p.builtConfigSHA(d.ID)},
	}
	// SPEC 164: флаг и журнал авто-деплоя.
	autoDeploy := locale.T("off")
	if d.AutoDeploySubscriptions {
		autoDeploy = locale.T("on")
	}
	rows = append(rows, [2]string{locale.T("Auto-deploy"), autoDeploy})
	if rec := d.LastAutoDeploy; rec != nil {
		rows = append(rows, [2]string{locale.T("Last auto-deploy"), autoDeployRecordText(*rec, time.Now())})
	}
	// Запись машины читается заново: сборка пишет её и без перерисовки строки.
	leftOutTitle := locale.T("Left out of the config")
	if cur, ok, err := p.registry.Get(d.ID); err == nil && ok && cur.LeftOut != nil && cur.LeftOut.ConfigSHA == p.builtConfigSHA(d.ID) {
		rows = append(rows, [2]string{leftOutTitle, wizardbusiness.LeftOutRulesText(cur.LeftOut.Rules)})
	}
	if h.InterruptedApply {
		rows = append(rows, [2]string{locale.T("Interrupted apply"), locale.T("yes — the core runs the last-good config")})
	}
	if h.LastError != "" {
		rows = append(rows, [2]string{locale.T("Last error"), h.LastError})
	}
	if h.Err != "" {
		rows = append(rows, [2]string{locale.T("Unreachable"), h.Err})
	}
	// Сводка ядра, если открыт профайлер машины: связи, скорости, память.
	// Стрим статуса живёт вместе с его окном, поэтому до открытия строк нет —
	// и выдумывать нули вместо «не знаем» нельзя.
	if st, ok := MachineStatus(d.ID); ok {
		rows = append(rows,
			[2]string{locale.T("Connections"),
				locale.Tf("%d in / %d out", st.ConnectionsIn, st.ConnectionsOut)},
			[2]string{locale.T("Traffic"),
				locale.Tf("↑%s/s  ↓%s/s   (total ↑%s ↓%s)",
					sizeOrDash(st.Uplink, true), sizeOrDash(st.Downlink, true),
					sizeOrDash(st.UplinkTotal, true), sizeOrDash(st.DownlinkTotal, true))},
			[2]string{locale.T("Core runtime"),
				locale.Tf("%s, goroutines %d", sizeOrDash(int64(st.Memory), true), st.Goroutines)},
		)
	}

	// История отказов за сессию: одна последняя ошибка не отвечает на вопрос
	// «это разово или постоянно». Здесь видно, гасится ли сбой повтором
	// (attempt 2/5 и дальше тишина) или машина не отвечает вовсе.
	if fails := p.failures(d.ID); len(fails) > 0 {
		var b strings.Builder
		for i := len(fails) - 1; i >= 0; i-- { // свежие сверху
			f := fails[i]
			fmt.Fprintf(&b, "%s  [%d/%d]  %s\n",
				f.When.Format("15:04:05"), f.Attempt, connectAttempts, f.Err)
		}
		rows = append(rows, [2]string{
			locale.Tf("Connection failures this session (%d)", len(fails)),
			strings.TrimRight(b.String(), "\n"),
		})
	}

	// Признак «поле длинное» несёт сама строка таблицы, а не наличие \n в
	// значении: история из ОДНОГО отказа переносов не содержит, но всё равно
	// длиннее строки, и однострочный Entry показывал бы её началом с
	// обрезанием.
	multiline := map[string]bool{locale.Tf("Connection failures this session (%d)", len(p.failures(d.ID))): true, leftOutTitle: true}

	wheel := components.NewWheelThrough()
	items := make([]*widget.FormItem, 0, len(rows))
	var plain strings.Builder
	for _, r := range rows {
		// Значение — не Label, а поле только для чтения: хеш и путь нужно
		// уметь выделить и скопировать, иначе диагностику не перенести в тикет.
		// Многострочное значение (история отказов) — в MultiLineEntry:
		// однострочный Entry показал бы только первую строку, а именно
		// последовательность попыток и объясняет картину.
		if multiline[r[0]] || strings.Contains(r[1], "\n") {
			m := widget.NewMultiLineEntry()
			m.SetText(r[1])
			// Перенос по словам: строка отказа длиннее окна, и без него
			// пришлось бы возить поле горизонтально, чтобы прочитать причину.
			m.Wrapping = fyne.TextWrapWord
			m.SetMinRowsVisible(6)
			field, _ := wheel.WrapMultiline(m, m)
			items = append(items, widget.NewFormItem(r[0], field))
			fmt.Fprintf(&plain, "%s:\n%s\n", r[0], r[1])
			continue
		}
		v := widget.NewEntry()
		v.SetText(r[1])
		v.Wrapping = fyne.TextWrapOff
		items = append(items, widget.NewFormItem(r[0], wheel.Wrap(v)))
		fmt.Fprintf(&plain, "%s: %s\n", r[0], r[1])
	}

	win := p.ac.UIService.Application.NewWindow(locale.Tf("%s — daemon status", d.Name))
	copyBtn := widget.NewButton(locale.T("Copy"), func() {
		setClipboard(plain.String())
	})
	closeBtn := widget.NewButton(locale.T("Close"), func() { win.Close() })

	body := container.NewVBox(
		widget.NewForm(items...),
		container.NewBorder(nil, nil, copyBtn, closeBtn),
	)
	// Gutter резервирует место под полосу прокрутки, иначе она ложится на
	// правый край полей — здесь это ровно те поля, из которых копируют хеши.
	scroll := components.WrapInScrollWithGutter(body)
	wheel.SetScroll(scroll)
	win.SetContent(container.NewPadded(scroll))
	win.Resize(fyne.NewSize(600, 460))
	fynewidget.CenterOnScreen(win)
	win.Show()
}

// loadNodes перечитывает группы и список узлов активной машины.
//
// Сброс идёт первым: он перечитывает группы У ЭТОЙ машины и чистит прежний
// список. Без него запрос уходил бы с группой предыдущего источника —
// отсюда «Daemon: group "" not found».
func (p *machineListPanel) loadNodes() {
	// Сброс — СВОЕЙ панели, а не слота UIService: слоты принадлежат вкладке
	// на экране, а loadNodes зовёт и heartbeat (ядро машины перезапустилось
	// после Deploy), пока пользователь смотрит на Local. Через слот сбрасывался
	// список своего ядра, а узлы машины ложились в него следом.
	p.proxies.ResetState()
	// Чьи узлы грузим — фиксируем сейчас: ретраи ниже длятся до 15 с, и за
	// это время активная машина может смениться.
	loadID, _, _ := GetLxdRemoteOverride()
	// Порядок обязателен: сначала узнать группы ЭТОЙ машины, потом грузить
	// узлы. Иначе запрос уходит с пустой группой, и ядро отвечает
	// «group "" not found» на штатное подключение.
	//
	// Группы спрашиваем с ретраями в горутине: сразу после Start демон уже
	// отвечает «started», но ядро внутри ещё поднимается и групп не отдаёт.
	// Единственная синхронная попытка промахивалась, список оставался пустым
	// («Reading the machine's selector groups…») до случайного тика
	// health-опроса. Заодно сетевой Groups() уходит с UI-потока.
	go func() {
		// ok — группы машины получены. Отдельный признак, потому что выход из
		// цикла бывает двух видов: успех и исчерпание попыток, и вести себя
		// они обязаны по-разному.
		ok := false
		for attempt := 0; attempt < 15; attempt++ {
			groups, isRemote, err := RemoteDaemonGroups()
			if !isRemote || (err == nil && len(groups) > 0) {
				ok = true
				break
			}
			time.Sleep(time.Second)
		}
		fyne.Do(func() {
			// Машина сменилась, пока ждали группы: и очистка, и заполнение
			// относились бы уже к другой машине.
			if nowID, _, stillOK := GetLxdRemoteOverride(); !stillOK || nowID != loadID {
				return
			}
			// Машина не ответила за отведённое время — список ОСТАЁТСЯ ПУСТЫМ
			// и говорит об этом.
			//
			// Раньше здесь безусловно шёл Refresh: он уходил в сеть с пустой
			// группой, возвращался с ошибкой и молча оставлял на экране
			// ПРЕДЫДУЩИЙ список — узлы локальной машины под шапкой удалённой.
			// Человек видел рабочий на вид список, который на самом деле не
			// про ту машину, к которой он подключён.
			if !ok {
				p.proxies.Clear()
				p.proxies.SetListStatus(locale.T("The machine did not return its groups — press Refresh to retry"))
				return
			}
			// Список заполняется — шапка обязана быть включена той же
			// рукой: любая ветка, которая кладёт узлы, открывает и органы
			// управления. Иначе «список есть, кнопки серые» возможно по
			// конструкции (так и случилось после гонки Connect).
			p.proxies.SetEnabled(true)
			p.proxies.ReloadGroups()
			p.proxies.Refresh()
		})
	}()
}

// disconnectMachine рвёт связь с машиной: строка сворачивается обратно к
// паспорту с кнопкой Connect, список слева пустеет.
//
// Список именно ОЧИЩАЕТСЯ, а не перезагружается: Refresh пошёл бы за узлами,
// когда транспорта уже нет и группа пуста, — и пользователь получал бы
// «Daemon: group "" not found» в ответ на штатное отключение.
func (p *machineListPanel) disconnectMachine() {
	// Профайлер живёт на стриме этой машины — рвём вместе с каналом, иначе
	// окно продолжало бы показывать поток, которого уже нет.
	if id, _, ok := GetLxdRemoteOverride(); ok {
		CloseMachineProfiler(id)
		// Телеметрия хоста ходит по тому же каналу: без остановки её опрос
		// продолжал бы стучаться к машине, с которой разговор уже окончен.
		CloseMachineHostWindow(id)
		// Живой лог ядра — стрим по тому же каналу.
		CloseMachineCoreLogWindow(id)
	}
	p.proxies.SetEnabled(false)
	ClearLxdRemoteOverride(p.ac)
	p.health = make(map[string]services.RemoteHealth)
	// Свежесть ответов забывается вместе с состоянием: иначе следующий
	// Connect начинался бы с накопленным FailStreak и красил маркер красным
	// ещё до первого опроса.
	p.liveness = make(map[string]machineLiveness)
	p.Reload()
	p.proxies.Clear()
}

// editMachine — паспорт записи плюс действия над самой записью: пере-сопряжение
// и перенос настроек с другой машины. Платформа правится там же: это свойство
// машины, и менять его из визарда нельзя (§2.4).
//
// Отдельное окно вместо прежнего модального диалога: к четырём полям добавились
// два действия со своими полями ввода и статусами, а высокий модальный попап в
// Fyne раздувается на весь экран.
func (p *machineListPanel) editMachine(d services.RemoteDaemon) {
	OpenEditMachineWindow(p.ac, p.registry, d, func() {
		// После re-pair прежний канал разговаривает по отозванному мандату:
		// строка обязана вернуться к Connect, а не показывать «connected».
		if id, _, ok := GetLxdRemoteOverride(); ok && id == d.ID {
			p.disconnectMachine()
			return
		}
		p.Reload()
	})
}

// removeMachine удаляет машину со всем её имуществом (§3.1.9).
//
// Предупреждение про отзыв доступа обязательно: мы забываем ключ у себя, но
// регистрация на СТОРОНЕ демона остаётся, и снять её может только он сам.
// Промолчать здесь значило бы дать пользователю ложное чувство, что доступ
// отозван.
func (p *machineListPanel) removeMachine(d services.RemoteDaemon) {
	dialog.ShowConfirm(
		locale.T("Remove machine"),
		locale.Tf(machinesRemoveBodyText, d.Name),
		func(ok bool) {
			if !ok {
				return
			}
			// Машины не станет — её профайлер и телеметрия тоже должны уйти.
			CloseMachineProfiler(d.ID)
			CloseMachineHostWindow(d.ID)
			// Журнал обмена — про машину, которой больше не будет в реестре.
			CloseMachineWireLogWindow(d.ID)
			CloseMachineCoreLogWindow(d.ID)
			CloseServiceWindow(d.ID)
			activeID, _, _ := GetLxdRemoteOverride()
			if activeID == d.ID {
				// Снимаем выбор до удаления: иначе левая колонка осталась бы
				// с транспортом на машину, которой уже нет.
				ClearLxdRemoteOverride(p.ac)
			}
			if err := p.registry.Remove(d.ID); err != nil {
				dialog.ShowError(err, p.ac.UIService.MainWindow)
				return
			}
			p.Reload()
			if activeID == d.ID {
				p.proxies.SetEnabled(false)
				p.proxies.Clear()
			}
		}, p.ac.UIService.MainWindow)
}

// togglePower запускает или останавливает ядро на машине.
//
// Останов подтверждается, старт — нет: остановка рвёт VPN у всех, кто ходит
// через эту машину, а запуск безобиден.
func (p *machineListPanel) togglePower(d services.RemoteDaemon, running bool) {
	run := func() {
		go func() {
			var err error
			if running {
				err = p.registry.StopCore(d.ID)
			} else {
				err = p.registry.StartCore(d.ID)
			}
			p.finishCoreCommand(d.ID, "power", err)
		}()
	}
	if running {
		dialog.ShowConfirm(
			locale.T("Stop the core"),
			locale.Tf("Stop the core on %s? Everyone routing through that machine loses VPN until it is started again.", d.Name),
			func(ok bool) {
				if ok {
					run()
				}
			}, p.ac.UIService.MainWindow)
		return
	}
	run()
}

// finishCoreCommand — общий хвост команд ядру машины: перечитать состояние и
// привести к нему строку и список узлов. op — имя команды для журнала. Ходит в
// сеть: звать из горутины.
func (p *machineListPanel) finishCoreCommand(id, op string, err error) {
	// Перечитываем состояние: оно только что изменилось, и рисовать
	// строку по домыслу («нажали Start — значит started») нельзя —
	// ядро могло не подняться.
	h := p.registry.Health(id)
	fyne.Do(func() {
		if err != nil {
			debuglog.WarnLog("machine list: %s %q: %v", op, id, err)
			dialog.ShowError(err, p.ac.UIService.MainWindow)
		}
		p.health[id] = h
		p.redrawRows()

		if h.CoreStatus == "started" {
			// Ядро поднялось — вот теперь у машины есть группы и узлы.
			p.loadNodes()
			return
		}
		// Ядро остановлено: список слева должен опустеть, а не
		// показывать узлы, которых на машине уже нет.
		if p.ac.APIService != nil {
			p.ac.APIService.ResetScope(services.ScopeRemote)
		}
		p.proxies.Clear()
	})
}

// restartCore перезапускает ядро машины: Stop, затем Start, одним действием.
//
// С подтверждением, как у Stop: между остановкой и стартом VPN у всех, кто
// ходит через машину, моргнёт, а неудачный Start оставит её без ядра вовсе.
func (p *machineListPanel) restartCore(d services.RemoteDaemon) {
	dialog.ShowConfirm(
		locale.T("Restart the core"),
		locale.Tf(powerRestartBodyText, d.Name),
		func(ok bool) {
			if !ok {
				return
			}
			go func() {
				err := p.registry.StopCore(d.ID)
				if err == nil {
					err = p.registry.StartCore(d.ID)
				}
				p.finishCoreCommand(d.ID, "restart", err)
			}()
		}, p.ac.UIService.MainWindow)
}

// redrawRows перерисовывает строки из кеша health. Не прочёлся реестр —
// строки остаются как были.
func (p *machineListPanel) redrawRows() {
	list, err := p.registry.List()
	if err != nil {
		return
	}
	p.showMachines(list)
}

// recordFailure запоминает неудачную попытку соединения.
//
// Зовётся из горутины Connect, поэтому под мьютексом: карту читает UI-поток
// при отрисовке ⓘ.
func (p *machineListPanel) recordFailure(id string, attempt int, msg string) {
	p.errMu.Lock()
	defer p.errMu.Unlock()
	list := append(p.errLog[id], connectFailure{
		When:    time.Now(),
		Attempt: attempt,
		Err:     msg,
	})
	if len(list) > maxConnectFailures {
		list = list[len(list)-maxConnectFailures:]
	}
	p.errLog[id] = list
}

// failures возвращает копию истории отказов машины.
func (p *machineListPanel) failures(id string) []connectFailure {
	p.errMu.Lock()
	defer p.errMu.Unlock()
	out := make([]connectFailure, len(p.errLog[id]))
	copy(out, p.errLog[id])
	return out
}

// agoText — «just now» / «5m ago» / «2h ago» / «3d ago».
func agoText(d time.Duration) string {
	switch {
	case d < time.Minute:
		return locale.T("just now")
	case d < time.Hour:
		return locale.Tf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return locale.Tf("%dh ago", int(d.Hours()))
	default:
		return locale.Tf("%dd ago", int(d.Hours()/24))
	}
}
