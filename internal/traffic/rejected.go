package traffic

import (
	"net"
	"sort"
	"strconv"
	"sync"
	"time"

	daemonpb "singbox-launcher/internal/daemonpb"
)

// Отказы правил reject (SPEC 216; ядро — SPEC 189 форка).
//
// Отказ — состояние, а не событие: ядро сворачивает одинаковые отказы в запись
// со счётчиком, обновляет её и может вытеснить. Поэтому отказы живут отдельным
// набором, а не идут через dispatch: там кольцо на 60 секунд и канал, который
// при переполнении отбрасывает, а первый кадр несёт до 1000 записей.

// RejectedSupport — отдаёт ли ядро отказы.
type RejectedSupport int

const (
	// RejectedUnknown — поток ещё не ответил или оборван.
	RejectedUnknown RejectedSupport = iota
	// RejectedSupported — ядро отдаёт отказы.
	RejectedSupported
	// RejectedOldCore — ядро старее SPEC 189.
	RejectedOldCore
	// RejectedNoStream — потока нет вовсе: classic, Clash API.
	RejectedNoStream
)

// NetworkDNS — сеть записи, которой отказало правило dns.rules.
const NetworkDNS = "dns"

// RejectedInfo — поля отказа, которых нет у обычного события.
type RejectedInfo struct {
	// ID — ключ записи: id ядра и время первого отказа. Одного id мало: после
	// перезапуска ядра нумерация начинается заново.
	ID string
	// RuleIndex — позиция в route.rules, а при IsDNS — в dns.rules.
	RuleIndex int
	IsDNS     bool
	Dropped   bool // без ответа; иначе приложение получило отказ
	Count     int64
	FirstAt   time.Time
	LastAt    time.Time
	QueryType uint32 // только DNS
}

// RejectedSnapshot — набор отказов, старые последние отказы первыми. Version
// меняется вместе с содержимым: читателю не нужно сравнивать записи.
type RejectedSnapshot struct {
	Support RejectedSupport
	Version uint64
	Events  []TrafficEvent
}

// RejectedFunc — источник набора отказов для профайлера.
type RejectedFunc func() RejectedSnapshot

// rejectedStore держит записи отказов одного потока. Ключ — id ядра.
type rejectedStore struct {
	mu      sync.Mutex
	support RejectedSupport
	version uint64
	entries map[string]TrafficEvent
}

// begin — кадр reset: ядро сейчас пришлёт все записи заново.
func (s *rejectedStore) begin(included bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.support = RejectedOldCore
	if included {
		s.support = RejectedSupported
	}
	s.entries = nil
	s.version++
}

// detach — поток оборван. Записи остаются до следующего reset: при выключенном
// VPN ещё можно посмотреть, что отклонялось.
func (s *rejectedStore) detach() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.support = RejectedUnknown
	s.version++
}

func (s *rejectedStore) put(id string, c *daemonpb.Connection) {
	if c.GetRefused() == nil {
		return
	}
	e := rejectedEvent(id, c, time.Now())
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entries == nil {
		s.entries = make(map[string]TrafficEvent)
	}
	s.entries[id] = e
	s.version++
}

func (s *rejectedStore) remove(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[id]; ok {
		delete(s.entries, id)
		s.version++
	}
}

func (s *rejectedStore) snapshot() RejectedSnapshot {
	s.mu.Lock()
	out := RejectedSnapshot{Support: s.support, Version: s.version, Events: make([]TrafficEvent, 0, len(s.entries))}
	for _, e := range s.entries {
		out.Events = append(out.Events, e)
	}
	s.mu.Unlock()
	SortRejected(out.Events)
	return out
}

// rejectedEvent переводит запись ядра в событие ленты.
func rejectedEvent(id string, c *daemonpb.Connection, now time.Time) TrafficEvent {
	conn := ProtoConnToClash(c)
	r := c.GetRefused()
	last := time.UnixMilli(r.GetLastAt())
	ts := last
	if ts.After(now) {
		ts = now // часы машины спешат: строка из будущего прилипла бы к верху
	}
	// Назначение бывает и именем: поле IP тогда пусто, имя уходит в Domain.
	port := 0
	if _, p, err := net.SplitHostPort(c.GetDestination()); err == nil {
		port, _ = strconv.Atoi(p)
	}
	e := TrafficEvent{
		TS:          ts,
		Kind:        EventRejected,
		ProcessPath: conn.Metadata.ProcessPath,
		ProcessName: conn.Metadata.Process,
		SourceAddr:  conn.Metadata.SourceAddr,
		Confidence:  ConfUnattributed,
		Domain:      conn.Metadata.Host,
		IP:          conn.Metadata.DestinationIP,
		Port:        port,
		Network:     c.GetNetwork(),
		Rule:        c.GetRule(),
		Rejected: &RejectedInfo{
			ID:        id + "@" + strconv.FormatInt(r.GetFirstAt(), 10),
			RuleIndex: int(r.GetRuleIndex()),
			IsDNS:     c.GetNetwork() == NetworkDNS,
			Dropped:   r.GetMethod() == "drop",
			Count:     r.GetCount(),
			FirstAt:   time.UnixMilli(r.GetFirstAt()),
			LastAt:    last,
			QueryType: r.GetQueryType(),
		},
	}
	if e.ProcessPath != "" {
		e.Confidence = ConfVerified
	}
	return e
}

// SortRejected ставит старые последние отказы первыми. Второй ключ — id: без
// него записи одной миллисекунды менялись бы местами при каждой перерисовке.
func SortRejected(events []TrafficEvent) {
	sort.Slice(events, func(i, j int) bool {
		if !events[i].TS.Equal(events[j].TS) {
			return events[i].TS.Before(events[j].TS)
		}
		return events[i].Rejected.ID < events[j].Rejected.ID
	})
}

// MergeRejected вставляет отказы в ленту по времени. Порядок самих событий
// ленты не меняется; rejected должны быть отсортированы SortRejected.
func MergeRejected(events, rejected []TrafficEvent) []TrafficEvent {
	out := make([]TrafficEvent, 0, len(events)+len(rejected))
	r := 0
	for _, e := range events {
		for r < len(rejected) && rejected[r].TS.Before(e.TS) {
			out = append(out, rejected[r])
			r++
		}
		out = append(out, e)
	}
	return append(out, rejected[r:]...)
}
