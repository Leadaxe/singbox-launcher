package ui

import (
	"errors"
	"reflect"
	"time"

	"fyne.io/fyne/v2"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/lxdclient"
)

// Фоновый опрос активной машины (heartbeat).
//
// Зачем: до него состояние машины перечитывалось ТОЛЬКО по действию
// пользователя — Connect, Start/Stop, Restart. В промежутке строка жила
// кешем: сервер за ней мог лечь, а маркер продолжал гореть зелёным и
// показывать «started», потому что таким его увидел последний опрос. То есть
// индикатор отвечал не на вопрос «как машина сейчас», а «как она была, когда
// я в последний раз нажимал кнопку».
//
// Опрашивается ровно одна машина — активная. Транспорт в APIService
// единственный, подключённой может быть только она; ходить по сети к
// остальным записям реестра без спроса нельзя (то же правило, что у Reload:
// показ списка — не повод стучаться к чужим хостам).

const (
	// heartbeatInterval — период опроса.
	//
	// 5 секунд: /admin/status — это один дешёвый GET, но он идёт по тому же
	// каналу, что и рабочие вызовы, и учащать смысла нет — падение сервера
	// не то событие, где важны миллисекунды. Реакция «до 10 секунд» (два
	// промаха до красного) для ручного управления машиной достаточна.
	heartbeatInterval = 5 * time.Second

	// heartbeatFailThreshold — сколько промахов подряд превращают жёлтый в
	// красный.
	//
	// Один пропущенный ответ ничего не доказывает: Wi-Fi моргнул, роутер
	// перестроил маршрут, демон занят применением конфига. Красить в красный
	// по первому промаху — значит мигать тревогой на ерунде, и тогда маркеру
	// перестают верить ровно так же, как залипшему зелёному.
	heartbeatFailThreshold = 2

	// heartbeatTimeout — сколько ждём ответа машины на один тик.
	//
	// Заведомо короче периода: опрос не имеет права переживать собственный
	// тик. С общим restTimeout (30 с) на КАЖДЫЙ из двух запросов Health
	// (/admin/status + /admin/info) один тик на зависшей машине держался до
	// минуты, и до красного маркера проходило под две минуты вместо
	// задуманных десяти секунд — то есть порог промахов не работал вовсе.
	//
	// 4 секунды: /admin/status — один дешёвый GET, и машина, которой не
	// хватило четырёх секунд, для строки списка и есть «не отвечает».
	// Ручные Reload/Connect ходят прежним путём, с полным сроком.
	heartbeatTimeout = 4 * time.Second
)

// machineLiveness — свежесть последнего ответа машины.
type machineLiveness struct {
	// FailStreak — сколько опросов подряд не дошло (0 — последний ответил).
	FailStreak int
	// LastErr — ошибка последнего неудачного опроса.
	LastErr string
	// LastOK — когда машина отвечала в последний раз.
	LastOK time.Time
	// FailSince — начало текущей серии промахов (нуль — серии нет): окно
	// Service пишет «не отвечает 12 мин». Ставится на переходе 0→1 и на
	// первой неудачной попытке Connect.
	FailSince time.Time
}

// startHeartbeat запускает фоновый опрос. Останавливается закрытием stop.
//
// Горутина одна на панель и живёт всё время её существования: она сама
// смотрит, есть ли активная машина, и в простое не делает ничего.
func (p *machineListPanel) startHeartbeat() {
	go func() {
		t := time.NewTicker(heartbeatInterval)
		defer t.Stop()
		for {
			select {
			case <-p.stopHeartbeat:
				return
			case <-t.C:
				p.pollActive()
			}
		}
	}()
}

// pollActive опрашивает активную машину и обновляет её состояние.
//
// Идёт по сети, поэтому зовётся только из горутины heartbeat. Результат
// применяется через fyne.Do — карты состояния читает UI-поток при отрисовке.
func (p *machineListPanel) pollActive() {
	id, _, ok := GetLxdRemoteOverride()
	if !ok || id == "" {
		return
	}
	// Соединение ещё устанавливается (идут повторы Connect) — там свой цикл
	// опроса со своей индикацией, и второй поверх него только путал бы
	// картину и удваивал нагрузку на канал. Карту попыток пишет UI-поток,
	// поэтому и читать её отсюда можно только через него — иначе
	// concurrent map read/write.
	connecting := false
	fyne.DoAndWait(func() { connecting = p.connectAttempt[id] > 0 })
	if connecting {
		return
	}
	h := p.registry.HealthWithin(id, heartbeatTimeout)
	// Команды демона (SPEC 162) — только для открытого окна Service этой
	// машины: строке списка они не нужны, лишний запрос каждые 5 с ни к чему.
	var (
		cmds     []lxdclient.Command
		cmdsErr  error
		cmdsRead bool
	)
	if h.Err == "" && serviceWindowOpen(id) {
		cmds, cmdsErr = p.registry.CommandsWithin(id, heartbeatTimeout)
		cmdsRead = true
	}
	unbuilt := p.refreshUnbuilt(id)
	fyne.Do(func() {
		// Пока ходили по сети, пользователь мог отключиться или переключиться
		// на другую машину. Ответ прежней машины к текущей строке отношения
		// не имеет — выбрасываем, иначе он оживил бы маркер уже отключённой.
		if nowID, _, stillOK := GetLxdRemoteOverride(); !stillOK || nowID != id {
			return
		}
		live := p.liveness[id]
		if h.Err != "" {
			if live.FailStreak == 0 {
				live.FailSince = time.Now()
			}
			live.FailStreak++
			live.LastErr = h.Err
			p.liveness[id] = live
			debuglog.WarnLog("machine heartbeat: %q no answer (%d in a row): %s",
				id, live.FailStreak, h.Err)
			// health НЕ перезаписываем ошибкой: строка обязана продолжать
			// показывать последнее ИЗВЕСТНОЕ состояние ядра, пока вердикт не
			// вынесен. Иначе один промах на жёлтом стирал бы версию, статус и
			// прятал кнопки — а машина, возможно, просто моргнула.
			//
			// Перерисовка — только на смене маркера (зелёный→жёлтый на первом
			// промахе, жёлтый→красный на пороге): redrawRows строит все строки
			// заново, и звать её на каждом тике значит дёргать панель без
			// видимой причины. Промахи дальше порога маркер не меняют.
			if live.FailStreak == 1 || live.FailStreak == heartbeatFailThreshold {
				p.redrawRows()
			}
			// Вердикт «не отвечает» вынесен — рвём сокет gRPC: висящие на нём
			// вызовы получают ошибку сразу, а не по 25-секундному дедлайну.
			if live.FailStreak == heartbeatFailThreshold {
				reconnectMachineTransport(id)
			}
			return
		}
		recovered := live.FailStreak > 0
		// Машина вернулась после вердикта «не отвечает». gRPC об этом не
		// знает: он может пережидать backoff переподключения. Будим его и
		// перечитываем узлы — иначе список и строка ошибки под ним
		// оставались бы прежними до ручного ↻.
		wasDown := live.FailStreak >= heartbeatFailThreshold
		live.FailStreak = 0
		live.LastErr = ""
		live.FailSince = time.Time{}
		live.LastOK = time.Now()
		p.liveness[id] = live
		if cmdsRead {
			p.storeCommands(id, cmds, cmdsErr)
		}
		prev, had := p.health[id]
		p.health[id] = h
		// То же правило на успехе: тик, не изменивший ни health, ни маркер, —
		// не повод пересобирать строки. Иначе панель вздрагивает каждые 5 с.
		// Собранный конфиг сверяется с работающим на каждом тике: Save в
		// Конфигураторе health не меняет, а точка на Deploy должна появиться.
		unbuiltChanged := p.unbuilt[id] != unbuilt
		p.unbuilt[id] = unbuilt
		if !had || healthChanged(prev, h) || recovered || unbuiltChanged || p.configDrift(id, h) != p.deployDrift[id] {
			p.redrawRows()
		}
		// Ядро сменило состояние без нашего участия (упало, или его подняли
		// с самой машины) — левая колонка обязана догнать: при остановленном
		// ядре узлов на той стороне физически нет.
		coreChanged := had && prev.CoreStatus != h.CoreStatus
		if wasDown {
			// Смена состояния ядра перечитывает узлы сама (ниже) — второй
			// запрос поверх неё не нужен.
			p.reconnectAfterRecovery(id, !coreChanged && h.CoreStatus == "started")
		}
		if coreChanged {
			debuglog.InfoLog("machine heartbeat: %q core %q → %q", id, prev.CoreStatus, h.CoreStatus)
			p.onCoreStatusChanged(h)
		}
	})
}

// reconnectReadyTimeout — сколько ждём готовности канала после возврата
// машины, прежде чем перечитать узлы. Машина только что ответила на
// heartbeat, так что набор занимает доли секунды; срок — страховка.
const reconnectReadyTimeout = 5 * time.Second

// reconnectMachineTransport рвёт сокет gRPC активной машины id (см.
// LxdRemoteTransport.Reconnect). Вне UI-потока: Reconnect ждёт, пока канал
// заметит обрыв.
func reconnectMachineTransport(id string) {
	if t, ok := lxdOverrideTransportForID(id); ok {
		go t.Reconnect(true)
	}
}

// reconnectAfterRecovery будит канал к вернувшейся машине (готовый не
// трогает) и, если refresh, перечитывает её узлы, когда канал готов. Порядок важен: запрос,
// ушедший раньше набора, попал бы в backoff прежнего соединения и вернул бы
// ту самую ошибку, которую возврат машины должен снять.
func (p *machineListPanel) reconnectAfterRecovery(id string, refresh bool) {
	t, ok := lxdOverrideTransportForID(id)
	if !ok {
		return
	}
	go func() {
		t.Reconnect(false)
		if !refresh {
			return
		}
		t.WaitReady(reconnectReadyTimeout)
		fyne.Do(func() {
			// Пока набирали, машину могли отключить или сменить.
			if nowID, _, stillOK := GetLxdRemoteOverride(); !stillOK || nowID != id {
				return
			}
			p.proxies.Refresh()
		})
	}()
}

// healthChanged — ответ машины изменился так, что строку надо перерисовать.
// Без uptime (он растёт каждый тик) и с TLS по значению (указатель свежий в
// каждом ответе): прямое `prev != h` перерисовывало бы панель каждые 5 с.
func healthChanged(a, b services.RemoteHealth) bool {
	if !sameBoolPtr(a.TLS, b.TLS) || !sameBoolPtr(a.Service, b.Service) {
		return true
	}
	a.UptimeSeconds, b.UptimeSeconds = 0, 0
	a.TLS, b.TLS = nil, nil
	a.Service, b.Service = nil, nil
	// PathProblems — срез, `!=` по структуре со срезом не компилируется.
	return !reflect.DeepEqual(a, b)
}

// storeCommands кладёт ответ GET /admin/commands в кэш машины (UI-поток):
// список → Ready, 404 → Unsupported; ошибка транспорта кэш не меняет —
// за неё отвечает строка состояния демона.
func (p *machineListPanel) storeCommands(id string, list []lxdclient.Command, err error) {
	switch {
	case err == nil:
		p.commands[id] = serviceCommandsCache{State: serviceCommandsReady, List: list}
	case errors.Is(err, lxdclient.ErrCommandsUnsupported):
		p.commands[id] = serviceCommandsCache{State: serviceCommandsUnsupported}
	default:
		debuglog.DebugLog("machine heartbeat: %q commands: %v", id, err)
	}
}

// onCoreStatusChanged синхронизирует левую колонку с новым состоянием ядра.
func (p *machineListPanel) onCoreStatusChanged(h services.RemoteHealth) {
	if h.CoreStatus == "started" {
		p.proxies.SetEnabled(true)
		p.loadNodes()
		return
	}
	if p.ac.APIService != nil {
		p.ac.APIService.ResetScope(services.ScopeRemote)
	}
	p.proxies.SetEnabled(false)
	p.proxies.Clear()
}

// markerState — что показывает кружок слева от имени машины.
type markerState int

const (
	// markerIdle — не подключались: про машину не знаем ничего.
	markerIdle markerState = iota
	// markerLive — последний опрос ответил, ядро в порядке.
	markerLive
	// markerFlaky — ответы перестали доходить, но вердикт не вынесен: идут
	// повторы. Отдельное состояние, потому что «моргнуло» и «легло» — разные
	// новости, и врать любой из них нельзя.
	markerFlaky
	// markerDown — не отвечает устойчиво, либо ответила, но с бедой в ядре.
	markerDown
)

// markerFor вычисляет состояние маркера машины.
func markerFor(connected bool, h services.RemoteHealth, live machineLiveness) markerState {
	if !connected {
		return markerIdle
	}
	switch {
	case live.FailStreak >= heartbeatFailThreshold:
		return markerDown
	case live.FailStreak > 0:
		return markerFlaky
	}
	// Машина отвечает — но ответ может быть плохой новостью: ядро упало
	// (fatal) или последнее применение конфига провалилось. Зелёный тут
	// значил бы «всё хорошо» ровно там, где всё плохо.
	if h.Err != "" || h.CoreStatus == "fatal" {
		return markerDown
	}
	return markerLive
}

// livenessOf / healthOf — доступ к состоянию для окна журнала (livenessSource).
func (p *machineListPanel) livenessOf(id string) machineLiveness { return p.liveness[id] }

func (p *machineListPanel) healthOf(id string) (services.RemoteHealth, bool) {
	activeID, _, ok := GetLxdRemoteOverride()
	h, has := p.health[id]
	// «Подключены» — это активность И наличие ответа, тот же инвариант, что
	// в строке: транспорт один, и health чужой машины к текущей не относится.
	return h, ok && activeID == id && has
}
