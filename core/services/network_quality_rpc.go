// File network_quality_rpc.go — тест качества сети ядром (gRPC
// StartNetworkQualityTest, аналог networkQuality в macOS): конфиг теста,
// задержка в покое, затем загрузка и отдача параллельно с замером RPM под
// нагрузкой. Только через явный узел или группу: пустой тег ядро ведёт в
// route.final мимо правил (SPEC 198).
package services

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	daemonpb "singbox-launcher/internal/daemonpb"
)

// DefaultNetworkQualityConfigURL — конфиг теста по умолчанию: первая запись
// network_quality_configs ассета diagnostics_targets.json.
func DefaultNetworkQualityConfigURL() string { return NetworkQualityConfigs[0].Value }

// NetworkQualityMaxRuntime — бюджет замера загрузки и отдачи (без конфига и
// задержки в покое).
const NetworkQualityMaxRuntime = 20 * time.Second

// NetworkQualityTestTimeout — бюджет всего теста: конфиг, покой, замер и запас.
const NetworkQualityTestTimeout = NetworkQualityMaxRuntime + 40*time.Second

// Фазы теста ядра (common/networkquality Phase).
const (
	NetworkQualityPhaseIdle = iota
	NetworkQualityPhaseDownload
	NetworkQualityPhaseUpload
	NetworkQualityPhaseDone
)

// NetworkQualityAccuracyLow — низкая точность цифры (0 = и значение proto по
// умолчанию, поэтому точность читается только из итога).
const NetworkQualityAccuracyLow = 0

// NetworkQualityProgress — событие теста (промежуточное или итог). Capacity —
// бит/с; RPM — круговых обменов в минуту под нагрузкой.
type NetworkQualityProgress struct {
	Phase                    int
	DownloadCapacity         int64
	UploadCapacity           int64
	DownloadRPM              int32
	UploadRPM                int32
	IdleLatency              time.Duration
	Elapsed                  time.Duration
	Final                    bool
	Error                    string
	DownloadCapacityAccuracy int32
	UploadCapacityAccuracy   int32
	DownloadRPMAccuracy      int32
	UploadRPMAccuracy        int32
}

// NetworkQualityTestSource — транспорт, умеющий тест качества сети ядром.
type NetworkQualityTestSource interface {
	NetworkQualityTest(ctx context.Context, configURL, tag string, onProgress func(NetworkQualityProgress)) (NetworkQualityProgress, error)
}

// ErrNetworkQualityUnsupported — ядро не знает StartNetworkQualityTest.
var ErrNetworkQualityUnsupported = errors.New("core does not support the network quality test — update the core")

// NetworkQualityTestRPC — тест через исходящий tag (обязателен).
func NetworkQualityTestRPC(ctx context.Context, client daemonpb.StartedServiceClient, configURL, tag string, onProgress func(NetworkQualityProgress)) (NetworkQualityProgress, error) {
	if strings.TrimSpace(tag) == "" {
		return NetworkQualityProgress{}, errors.New("network quality test needs a node or a group")
	}
	if strings.TrimSpace(configURL) == "" {
		configURL = DefaultNetworkQualityConfigURL()
	}
	stream, err := client.StartNetworkQualityTest(ctx, &daemonpb.NetworkQualityTestRequest{
		ConfigURL:         configURL,
		OutboundTag:       tag,
		MaxRuntimeSeconds: int32(NetworkQualityMaxRuntime / time.Second),
	})
	if err != nil {
		return NetworkQualityProgress{}, networkQualityErr(err)
	}
	var last NetworkQualityProgress
	for {
		ev, rerr := stream.Recv()
		if rerr == io.EOF {
			if last.Final {
				return last, nil
			}
			return last, errors.New("network quality test ended without a result")
		}
		if rerr != nil {
			return last, networkQualityErr(rerr)
		}
		p := NetworkQualityProgress{
			Phase:                    int(ev.GetPhase()),
			DownloadCapacity:         ev.GetDownloadCapacity(),
			UploadCapacity:           ev.GetUploadCapacity(),
			DownloadRPM:              ev.GetDownloadRPM(),
			UploadRPM:                ev.GetUploadRPM(),
			IdleLatency:              time.Duration(ev.GetIdleLatencyMs()) * time.Millisecond,
			Elapsed:                  time.Duration(ev.GetElapsedMs()) * time.Millisecond,
			Final:                    ev.GetIsFinal(),
			Error:                    ev.GetError(),
			DownloadCapacityAccuracy: ev.GetDownloadCapacityAccuracy(),
			UploadCapacityAccuracy:   ev.GetUploadCapacityAccuracy(),
			DownloadRPMAccuracy:      ev.GetDownloadRPMAccuracy(),
			UploadRPMAccuracy:        ev.GetUploadRPMAccuracy(),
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

func networkQualityErr(err error) error {
	if e := connectionTestErr(err); e == ErrConnectionTestUnsupported {
		return ErrNetworkQualityUnsupported
	} else {
		return e
	}
}

// NetworkQualityTest — тест качества сети ядром УДАЛЁННОЙ машины.
func (t *LxdRemoteTransport) NetworkQualityTest(ctx context.Context, configURL, tag string, onProgress func(NetworkQualityProgress)) (NetworkQualityProgress, error) {
	client, _, cancel, err := t.rpc()
	if err != nil {
		return NetworkQualityProgress{}, err
	}
	cancel()
	cctx, longCancel := context.WithTimeout(ctx, NetworkQualityTestTimeout)
	defer longCancel()
	return NetworkQualityTestRPC(cctx, client, configURL, tag, onProgress)
}
