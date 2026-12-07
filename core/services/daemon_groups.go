package services

// Список групп и одна группа (SPEC 168 §6.1 ядра, lx.51).
//
// GetGroups и кадры SubscribeGroups несут не больше 10 узлов на группу и
// `items_total` — сколько их всего. Полный состав и динамика группы (штрафы,
// состояние проверки, настройки) — только в GetGroup(tag). Всё, что берёт
// узлы группы, дочитывает урезанную группу через GetGroup: ни одно место не
// должно молча видеть первые 10.

import (
	"context"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	daemonpb "singbox-launcher/internal/daemonpb"
)

// GroupDetailSource — транспорт, который отдаёт одну группу целиком
// (GetGroup): все узлы, штрафы, состояние проверки, настройки. Есть у обоих
// gRPC-транспортов; у Clash-транспорта нет.
type GroupDetailSource interface {
	GroupDetail(tag string) (*daemonpb.Group, error)
}

// GroupFetcher — дочитать группу по тегу (GetGroup).
type GroupFetcher func(tag string) (*daemonpb.Group, error)

// groupTruncated — список отдал не все узлы группы.
func groupTruncated(g *daemonpb.Group) bool {
	return g != nil && int(g.GetItemsTotal()) > len(g.GetItems())
}

// FetchGroup — одна группа целиком. Ядро старше lx.51 не знает GetGroup
// (Unimplemented), зато его GetGroups ещё не урезан: группа берётся оттуда.
func FetchGroup(ctx context.Context, client daemonpb.StartedServiceClient, tag string) (*daemonpb.Group, error) {
	g, err := client.GetGroup(ctx, &daemonpb.GetGroupRequest{Tag: tag})
	if err == nil {
		return g, nil
	}
	if status.Code(err) != codes.Unimplemented {
		return nil, fmt.Errorf("GetGroup %q: %w", tag, err)
	}
	groups, lerr := client.GetGroups(ctx, &emptypb.Empty{})
	if lerr != nil {
		return nil, fmt.Errorf("GetGroups for %q: %w", tag, lerr)
	}
	for _, g := range groups.GetGroup() {
		if g.GetTag() == tag {
			return g, nil
		}
	}
	return nil, fmt.Errorf("group %q not found", tag)
}
