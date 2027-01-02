package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	daemonpb "singbox-launcher/internal/daemonpb"
)

// Состояния туннеля WARP MASQUE (GetMasqueStatus, SPEC 203 ядра).
const (
	MasqueStateConnecting = "connecting"
	MasqueStateUp         = "up"
	MasqueStateDown       = "down"
	MasqueStateAsleep     = "asleep"
)

// MasqueStatus — туннель одного узла WARP MASQUE в работающем ядре.
type MasqueStatus struct {
	State string
	// Transport — h3, h2 или h1; ConnectedSince — когда открыт. Только при up.
	Transport      string
	ConnectedSince time.Time
	// LastError остаётся и после удачного подъёма: судить по времени.
	LastError   string
	LastErrorAt time.Time
	// HTTP3Error — почему HTTP/3 уступил HTTP/2.
	HTTP3Error   string
	HTTP3ErrorAt time.Time
	// HandshakeDetour — через кого открыт; только при up и с заданным ключом.
	HandshakeDetour string
	// Opening — как прошло последнее открытие через тот сервер; пока state connecting —
	// то, что идёт. Ядро до 1.15.0-lx.1-rc.19 его не отдаёт: пусто.
	Opening MasqueOpening
}

// MasqueOpening — открытие туннеля через jump-сервер (поля handshakeDetour* ядра,
// docs-lx/lxd-grpc-api.ru.md).
type MasqueOpening struct {
	UDP     string // по его UDP: "" — не пробовали, ok, failed
	Tunnel  string // через временный туннель HTTP/2: "" — не открывали, failed, open, ok
	Moved   bool   // соединение перешло на прямую линию
	Failure string // почему не удалось: MasqueFailure*
	Stage   string // шаг, который идёт: MasqueStage*
}

const (
	MasquePathOK     = "ok"
	MasquePathFailed = "failed"

	MasqueStageUDP    = "udp"
	MasqueStageTunnel = "tunnel"
	MasqueStageMoving = "moving"

	MasqueFailureHelper        = "helper"
	MasqueFailureNoUDP         = "no_udp"
	MasqueFailureServerNoHTTP2 = "server_no_http2"
	MasqueFailureServerNoHTTP3 = "server_no_http3"
	MasqueFailureHandshake     = "handshake"
	MasqueFailureDirectLine    = "direct_line"
)

// MasqueSource — транспорт, отдающий состояние туннеля WARP (gRPC: служба или
// машина; у Clash API этого нет).
type MasqueSource interface {
	// MasqueStatus — ok=false: тега нет, это не WARP MASQUE или ядро старше
	// 1.15.0-lx.1-rc.10.
	MasqueStatus(tag string) (MasqueStatus, bool, error)
}

// MasqueStatusRPC — GetMasqueStatus. Туннель вызов не открывает и не будит.
func MasqueStatusRPC(ctx context.Context, client daemonpb.StartedServiceClient, tag string) (MasqueStatus, bool, error) {
	resp, err := client.GetMasqueStatus(ctx, &daemonpb.MasqueStatusRequest{Tag: tag})
	if err != nil {
		if st, ok := status.FromError(err); ok {
			switch st.Code() {
			case codes.Unimplemented, codes.NotFound, codes.InvalidArgument:
				return MasqueStatus{}, false, nil
			}
			return MasqueStatus{}, false, errors.New(st.Message())
		}
		return MasqueStatus{}, false, fmt.Errorf("GetMasqueStatus: %w", err)
	}
	at := func(unix int64) time.Time {
		if unix <= 0 {
			return time.Time{}
		}
		return time.Unix(unix, 0)
	}
	return MasqueStatus{
		State: resp.GetState(), Transport: resp.GetTransport(), ConnectedSince: at(resp.GetConnectedSinceUnix()),
		LastError: resp.GetLastError(), LastErrorAt: at(resp.GetLastErrorUnix()),
		HTTP3Error: resp.GetHttp3Error(), HTTP3ErrorAt: at(resp.GetHttp3ErrorUnix()),
		HandshakeDetour: resp.GetHandshakeDetour(),
		Opening: MasqueOpening{
			UDP: resp.GetHandshakeDetourUDP(), Tunnel: resp.GetHandshakeDetourTunnel(), Moved: resp.GetHandshakeDetourMoved(),
			Failure: resp.GetHandshakeDetourFailure(), Stage: resp.GetHandshakeDetourStage(),
		},
	}, true, nil
}

// MasqueStatus — туннель WARP на УДАЛЁННОМ ядре.
func (t *LxdRemoteTransport) MasqueStatus(tag string) (MasqueStatus, bool, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return MasqueStatus{}, false, err
	}
	defer cancel()
	return MasqueStatusRPC(ctx, client, tag)
}
