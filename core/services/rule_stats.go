// File rule_stats.go — счётчики срабатываний правил ядра (gRPC GetRules,
// SPEC 167 sing-box-lx, ядро ≥ 1.14.4-lx.39): у каждой записи route.rules и
// dns.rules — позиция, число срабатываний с момента старта ядра и трафик
// соединений правила; в конце каждого списка — запись финала (type "final").
//
// Канал есть у локального демона и у удалённой машины. У Clash API classic
// счётчиков нет: его GET /rules отдаёт только type/payload/proxy route-правил.
package services

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	daemonpb "singbox-launcher/internal/daemonpb"
)

// RuleFinalType — тип записи финала списка.
const RuleFinalType = "final"

// RuleStat — одна запись GetRules.
type RuleStat struct {
	IsDNS      bool
	Index      int
	Type       string // default | logical | final
	Payload    string // строка правила от ядра; у финала — тег outbound/DNS-сервера
	Action     string
	MatchCount uint64
	Upload     int64 // у DNS-записей 0
	Download   int64
}

// IsFinal — запись финала списка.
func (r RuleStat) IsFinal() bool { return r.Type == RuleFinalType }

// RuleStatsSnapshot — таблица правил со счётчиками и момент старта ядра
// (точка отсчёта счёта; нулевое время — ядро его не отдало).
type RuleStatsSnapshot struct {
	Rules     []RuleStat
	StartedAt time.Time
	// Legacy — ядро старее lx.39: записей финала нет, счётчики нулевые.
	// Финал есть в каждом списке нового ядра, так что его отсутствие —
	// признак версии, а не нулевого счёта.
	Legacy bool
}

// RuleStatsSource — транспорт, отдающий счётчики правил работающего ядра.
type RuleStatsSource interface {
	RuleStats() (RuleStatsSnapshot, error)
}

// ErrRuleStatsUnsupported — ядро не знает GetRules (сборка без lx-команд).
var ErrRuleStatsUnsupported = fmt.Errorf("core does not report rule matches — update the core")

// RuleStatsRPC читает таблицу правил со счётчиками и момент старта ядра.
func RuleStatsRPC(ctx context.Context, client daemonpb.StartedServiceClient) (RuleStatsSnapshot, error) {
	list, err := client.GetRules(ctx, &emptypb.Empty{})
	if err != nil {
		if st, ok := status.FromError(err); ok && st.Code() == codes.Unimplemented {
			return RuleStatsSnapshot{}, ErrRuleStatsUnsupported
		}
		return RuleStatsSnapshot{}, fmt.Errorf("GetRules: %w", err)
	}
	out := make([]RuleStat, 0, len(list.GetRules()))
	for _, r := range list.GetRules() {
		out = append(out, RuleStat{
			IsDNS:      r.GetIsDNS(),
			Index:      int(r.GetIndex()),
			Type:       r.GetType(),
			Payload:    r.GetPayload(),
			Action:     r.GetAction(),
			MatchCount: r.GetMatchCount(),
			Upload:     r.GetUpload(),
			Download:   r.GetDownload(),
		})
	}
	snap := RuleStatsSnapshot{Rules: out, Legacy: true}
	for _, r := range out {
		if r.IsFinal() {
			snap.Legacy = false
			break
		}
	}
	if sa, serr := client.GetStartedAt(ctx, &emptypb.Empty{}); serr == nil && sa.GetStartedAt() > 0 {
		snap.StartedAt = time.UnixMilli(sa.GetStartedAt())
	}
	return snap, nil
}

// RuleStats — счётчики правил ядра УДАЛЁННОЙ машины.
func (t *LxdRemoteTransport) RuleStats() (RuleStatsSnapshot, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return RuleStatsSnapshot{}, err
	}
	defer cancel()
	return RuleStatsRPC(ctx, client)
}
