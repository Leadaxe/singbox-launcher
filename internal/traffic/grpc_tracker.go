package traffic

import (
	"context"
	"net"
	"path/filepath"
	"sync"
	"time"

	daemonpb "singbox-launcher/internal/daemonpb"
)

// Трекер соединений поверх gRPC-стрима SubscribeConnections.
//
// Живёт здесь, а не в core/backend_daemon_*: тот файл darwin-only, потому что
// СВОЙ демон бывает только на macOS. Наблюдать за УДАЛЁННОЙ машиной можно с
// любой платформы — лаунчер на Windows управляет linux-роутером, — и трекер
// обязан собираться везде.

// ConnTracker держит текущее множество открытых соединений, наполняемое
// стримом: NEW/UPDATE добавляют и обновляют, CLOSED удаляет.
type ConnTracker struct {
	mu    sync.Mutex
	conns map[string]ClashConn
	// live — стрим хоть раз доставил данные. До этого Snapshot отдаёт
	// ok=false: пустой снимок до первого события профайлер принял бы за
	// «все соединения закрылись» и обнулил бы график.
	live bool
	// rejected — отказы правил reject из того же стрима. В conns они не
	// попадают: соединения не было.
	rejected rejectedStore
}

// NewConnTracker создаёт пустой трекер.
func NewConnTracker() *ConnTracker {
	return &ConnTracker{conns: make(map[string]ClashConn)}
}

// ApplyBatch применяет один кадр стрима.
func (t *ConnTracker) ApplyBatch(batch *daemonpb.ConnectionEvents) {
	// Reset = ядро перезапустилось либо это первый кадр подписки: прежние
	// соединения и отказы больше не описывают ядро.
	if batch.GetReset_() {
		t.resetConns()
		t.rejected.begin(batch.GetRefusedIncluded())
	}
	// Кадр без событий тоже значит «источник жив»: пустой снимок после reset —
	// это «соединений нет», а не «данных нет».
	t.MarkLive()
	for _, ev := range batch.GetEvents() {
		t.ApplyEvent(ev)
	}
}

// Rejected отдаёт набор отказов (RejectedFunc профайлера).
func (t *ConnTracker) Rejected() RejectedSnapshot {
	return t.rejected.snapshot()
}

// ApplyEvent применяет одно событие стрима.
//
// Это ДЕЛЬТА-протокол, а не повторяющийся снимок. Каждый тип события несёт
// своё, и путать их нельзя:
//
//   - NEW — полный объект соединения; при подписке так же приходят недавно
//     закрытые соединения, с заполненным closedAt;
//   - UPDATE — ТОЛЬКО id и приращения трафика, connection всегда nil;
//   - CLOSED — id и closedAt; сам объект может отсутствовать;
//   - REFUSED — запись отказа целиком, REFUSED_REMOVED — только её id.
//
// Отсюда два правила, на которых легко ошибиться. Пропускать событие с
// пустым connection нельзя: тогда счётчики трафика не растут вовсе, и все
// соединения выглядят молчащими. Удаление ключуется по id, а не по вложенному
// объекту, которого может не быть.
func (t *ConnTracker) ApplyEvent(ev *daemonpb.ConnectionEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.live = true

	switch ev.GetType() {
	case daemonpb.ConnectionEventType_CONNECTION_EVENT_REFUSED:
		t.rejected.put(ev.GetId(), ev.GetConnection())

	case daemonpb.ConnectionEventType_CONNECTION_EVENT_REFUSED_REMOVED:
		t.rejected.remove(ev.GetId())

	case daemonpb.ConnectionEventType_CONNECTION_EVENT_CLOSED:
		delete(t.conns, ev.GetId())

	case daemonpb.ConnectionEventType_CONNECTION_EVENT_UPDATE:
		// Итоги ведём сами: сервер прислал только приращение с прошлого тика.
		// Нулевая дельта осмысленна — она означает «соединение передавало, а
		// сейчас нет», и по ней скорость в UI падает до нуля вместо того,
		// чтобы навсегда застыть на последнем ненулевом значении.
		cur, ok := t.conns[ev.GetId()]
		if !ok {
			return // UPDATE по неизвестному id — ждём NEW/reset
		}
		cur.Upload += ev.GetUplinkDelta()
		cur.Download += ev.GetDownlinkDelta()
		t.conns[ev.GetId()] = cur

	default: // NEW
		// Запись заменяется целиком, суммы берутся из неё. Ядро может прислать
		// NEW повторно по тому же id (у соединения стал известен фактический
		// узел) и положить в это же событие приращение тика — оно уже учтено
		// в uplinkTotal/downlinkTotal записи, прибавлять его второй раз нельзя.
		c := ev.GetConnection()
		if c == nil {
			return
		}
		// При подписке ядро присылает и недавно закрытые соединения — тоже как
		// NEW, но с closedAt. В снимок они не идут: он, как Clash /connections,
		// перечисляет только открытые, а CLOSED по ним уже не придёт — запись
		// висела бы «живой» до ближайшего reset.
		if c.GetClosedAt() != 0 {
			delete(t.conns, c.GetId())
			return
		}
		t.conns[c.GetId()] = ProtoConnToClash(c)
	}
}

// MarkLive отмечает, что стрим доставил кадр, пусть и без событий: с этого
// момента пустой Snapshot означает «соединений нет», а не «данных нет».
func (t *ConnTracker) MarkLive() {
	t.mu.Lock()
	t.live = true
	t.mu.Unlock()
}

// Reset — стрим оборван: соединения больше не подтверждены.
func (t *ConnTracker) Reset() {
	t.resetConns()
	t.rejected.detach()
}

func (t *ConnTracker) resetConns() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.conns = make(map[string]ClashConn)
	t.live = false
}

// Snapshot отдаёт копию текущего множества соединений.
func (t *ConnTracker) Snapshot(_ context.Context) (map[string]ClashConn, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.live {
		return nil, false
	}
	out := make(map[string]ClashConn, len(t.conns))
	for k, v := range t.conns {
		out[k] = v
	}
	return out, true
}

// ProtoConnToClash переводит соединение из gRPC в форму, которую понимает
// профайлер (та же, что приходит из Clash /connections).
func ProtoConnToClash(c *daemonpb.Connection) ClashConn {
	sourceIP, sourcePort, _ := net.SplitHostPort(c.GetSource())
	host, portStr := c.GetDomain(), ""
	dst := c.GetDestination() // "ip:port" либо "host:port"
	if h, p, err := net.SplitHostPort(dst); err == nil {
		if host == "" {
			host = h
		}
		portStr = p
	}
	destIP := ""
	if ip := net.ParseIP(hostOnlyPart(dst)); ip != nil {
		destIP = ip.String()
	}
	var start time.Time
	if ms := c.GetCreatedAt(); ms > 0 {
		start = time.UnixMilli(ms)
	}
	proc := ""
	if pi := c.GetProcessInfo(); pi != nil {
		proc = pi.GetProcessPath()
	}
	return ClashConn{
		ID:       c.GetId(),
		Upload:   c.GetUplinkTotal(),
		Download: c.GetDownlinkTotal(),
		Start:    start,
		// chainList и detourList едут РАЗДЕЛЬНО (gRPC-контракт ядра, SPEC 017
		// форка): первый — цепочка выбора (лист→корень), второй — транспортный
		// хвост в порядке следования пакета. Склейка в один массив теряла
		// структуру: UI разворачивал всё целиком и печатал бессмыслицу.
		Chains: c.GetChainList(),
		Detour: c.GetDetourList(),
		Rule:   c.GetRule(),
		Metadata: ClashConnMeta{
			SourceAddr:      c.GetSource(),
			SourceIP:        sourceIP,
			SourcePort:      sourcePort,
			Network:         c.GetNetwork(),
			Host:            host,
			DestinationIP:   destIP,
			DestinationPort: portStr,
			ProcessPath:     proc,
			Process:         ProcessBase(proc),
		},
	}
}

func hostOnlyPart(hostport string) string {
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		return h
	}
	return hostport
}

// ProcessBase — имя исполняемого файла из полного пути.
//
// На удалённой машине путь всегда в unix-форме, даже если лаунчер работает на
// Windows, поэтому filepath.Base местного разделителя тут мало: сначала
// пробуем срез по «/», а уже потом платформенный Base.
func ProcessBase(path string) string {
	if path == "" {
		return ""
	}
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[i+1:]
		}
	}
	return filepath.Base(path)
}
