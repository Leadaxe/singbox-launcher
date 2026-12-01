// File stun_test_rpc.go — проверка STUN ядром (gRPC StartSTUNTest): внешний
// адрес, задержка и тип NAT (mapping, filtering) через исходящий ядра.
// Пустой тег: ядро с 1.14.6-lx.42-rc.1 ведёт тест по правилам маршрутизации
// (как обычное UDP-соединение) и стримит этапы route/group/dial; старое ядро
// шло в исходящий по умолчанию (route.final) мимо правил.
package services

import (
	"context"
	"errors"
	"io"
	"time"

	daemonpb "singbox-launcher/internal/daemonpb"
)

// STUNTestTimeout — бюджет проверки: три фазы (binding, mapping, filtering).
const STUNTestTimeout = 30 * time.Second

// STUN-фазы ядра (common/stun Phase).
const (
	STUNPhaseBinding = iota
	STUNPhaseMapping
	STUNPhaseFiltering
	STUNPhaseDone
)

// Значения NAT mapping/filtering ядра (common/stun): 0 — неизвестно,
// mapping 2..4 и filtering 1..3 — endpoint-independent, address-dependent,
// address-and-port-dependent.
const (
	NATMappingEndpointIndependent       = 2
	NATMappingAddressDependent          = 3
	NATMappingAddressAndPortDependent   = 4
	NATFilteringEndpointIndependent     = 1
	NATFilteringAddressDependent        = 2
	NATFilteringAddressAndPortDependent = 3
)

// STUNProgress — событие проверки (промежуточное или итог).
type STUNProgress struct {
	Phase            int
	ExternalAddr     string
	Latency          time.Duration
	NATMapping       int
	NATFiltering     int
	NATTypeSupported bool
	Final            bool
	Error            string
	// Этап проверки по правилам (пустой тег, ядро с lx.42-rc.1); остальные
	// поля такого события повторяют прошлый прогресс.
	Stage *ConnectionTestStage
	// Routed — тест шёл через router; RootCause (в итоге) — ID этапа отказа,
	// 0 — путь пройден; StagesTruncated — упёрлись в потолок этапов.
	Routed          bool
	RootCause       uint32
	StagesTruncated bool
}

// STUNTestSource — транспорт, умеющий STUN-проверку ядром.
type STUNTestSource interface {
	STUNTest(ctx context.Context, server, tag string, onProgress func(STUNProgress)) (STUNProgress, error)
}

// ErrSTUNTestUnsupported — ядро не знает StartSTUNTest.
var ErrSTUNTestUnsupported = errors.New("core does not support the STUN test — update the core")

// STUNTestRPC — STUN-проверка через исходящий tag ("" — по умолчанию).
func STUNTestRPC(ctx context.Context, client daemonpb.StartedServiceClient, server, tag string, onProgress func(STUNProgress)) (STUNProgress, error) {
	stream, err := client.StartSTUNTest(ctx, &daemonpb.STUNTestRequest{Server: server, OutboundTag: tag})
	if err != nil {
		return STUNProgress{}, stunErr(err)
	}
	var last STUNProgress
	for {
		ev, rerr := stream.Recv()
		if rerr == io.EOF {
			if last.Final {
				return last, nil
			}
			return last, errors.New("STUN test ended without a result")
		}
		if rerr != nil {
			return last, stunErr(rerr)
		}
		p := STUNProgress{
			Phase:            int(ev.GetPhase()),
			ExternalAddr:     ev.GetExternalAddr(),
			Latency:          time.Duration(ev.GetLatencyMs()) * time.Millisecond,
			NATMapping:       int(ev.GetNatMapping()),
			NATFiltering:     int(ev.GetNatFiltering()),
			NATTypeSupported: ev.GetNatTypeSupported(),
			Final:            ev.GetIsFinal(),
			Error:            ev.GetError(),
			Routed:           ev.GetRouted(),
			RootCause:        ev.GetRootCause(),
			StagesTruncated:  ev.GetStagesTruncated(),
		}
		if st := ev.GetStage(); st != nil {
			s := stageFromPB(st)
			p.Stage = &s
		}
		last = p
		if onProgress != nil {
			onProgress(p)
		}
		if p.Final {
			return p, nil
		}
	}
}

func stunErr(err error) error {
	if e := connectionTestErr(err); e == ErrConnectionTestUnsupported {
		return ErrSTUNTestUnsupported
	} else {
		return e
	}
}

// STUNTest — STUN-проверка ядром УДАЛЁННОЙ машины.
func (t *LxdRemoteTransport) STUNTest(ctx context.Context, server, tag string, onProgress func(STUNProgress)) (STUNProgress, error) {
	client, _, cancel, err := t.rpc()
	if err != nil {
		return STUNProgress{}, err
	}
	cancel()
	cctx, longCancel := context.WithTimeout(ctx, STUNTestTimeout)
	defer longCancel()
	return STUNTestRPC(cctx, client, server, tag, onProgress)
}
