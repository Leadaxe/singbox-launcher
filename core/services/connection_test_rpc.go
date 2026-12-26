// File connection_test_rpc.go — проверка соединения ядра (gRPC
// StartConnectionTest, SPEC 139 sing-box-lx) через один узел: дерево этапов
// (DNS, маршрут, соединение, TLS, HTTP) и выводы ядра. Вкладка Diagnostics
// окна узла рисует его рядом с ответом сервера (SPEC 192 лаунчера).
package services

import (
	"context"
	"errors"
	"io"
	"sort"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	daemonpb "singbox-launcher/internal/daemonpb"
)

// ConnectionTestTimeout — бюджет проверки; дедлайн вызова — с запасом.
const ConnectionTestTimeout = 15 * time.Second

// ErrConnectionTestUnsupported — ядро не знает StartConnectionTest.
var ErrConnectionTestUnsupported = errors.New("core does not support the connection test — update the core")

// Результат этапа — как ConnectionTestStageResult ядра.
const (
	StageRunning      = "running"
	StageOK           = "ok"
	StageFailed       = "failed"
	StageSkipped      = "skipped"
	StageReused       = "reused"
	StageNoAck        = "no_ack"
	StageNotEvaluated = "not_evaluated"
)

// Уровень вывода — как ConnectionTestFindingLevel ядра.
const (
	FindingInfo    = "info"
	FindingWarning = "warning"
	FindingProblem = "problem"
)

// ConnectionTestStage — один этап; повторное событие с тем же ID — его
// завершение.
type ConnectionTestStage struct {
	ID       uint32
	Parent   uint32
	Kind     string
	Subject  string
	StartMs  uint32
	Duration time.Duration
	Result   string
	Error    string
	// Attrs — атрибуты этапа (у group: type, mode, selected).
	Attrs map[string]string
	// Answers — записи ответа DNS у этапа app_dns: атрибут answer повторяется.
	Answers []string
}

// ConnectionTestFinding — вывод ядра по итогам проверки.
type ConnectionTestFinding struct {
	Code   string
	Level  string
	Stages []uint32
}

// ConnectionTestResult — итог проверки (последнее сообщение стрима).
type ConnectionTestResult struct {
	Error string
	// RootCause — ID этапа, на котором всё кончилось; 0 — такого нет. Уже без
	// ошибки ядра, см. realCause.
	RootCause uint32
	// NoAnswer — проверка до ответа сайта дошла до конца, а ответа нет.
	NoAnswer        bool
	Findings        []ConnectionTestFinding
	Status          int
	Elapsed         time.Duration
	StagesTruncated bool
	// Ответ сервера — только у проверки через маршрутизацию (tag ""): там
	// нет отдельного GetURLViaOutbound, и блок ответа строится отсюда.
	Body             []byte
	Truncated        bool
	ContentType      string
	Headers          []HTTPHeader
	HeadersTruncated bool
}

// ConnectionTestSource — транспорт, умеющий проверку соединения через узел
// работающего ядра (локальный демон или удалённая машина; у Clash API нет).
type ConnectionTestSource interface {
	ConnectionTest(ctx context.Context, tag, url string, headers []HTTPHeader, onStage func(ConnectionTestStage)) (ConnectionTestResult, error)
}

// Глубина проверки — как ConnectionTestDepth ядра.
const (
	DepthHTTP    = ""        // до ответа сайта
	DepthConnect = "connect" // до соединения с сайтом, без запроса
	DepthRoute   = "route"   // DNS и выбор пути, без соединения
	DepthDNS     = "dns"     // только запросы DNS программы
)

// ConnectionProbe — что и от чьего имени проверить.
type ConnectionProbe struct {
	URL string
	// Tag — узел или группа; "" — по правилам маршрутизации.
	Tag     string
	Headers []HTTPHeader
	Depth   string
	// AppDNS — сначала запросы DNS, которые сделала бы программа: без них
	// правила по IP не решаются.
	AppDNS bool
	UDP    bool
	// Fresh — мимо кэша DNS и с новыми соединениями.
	Fresh bool
	// Источник: путь программы и адрес устройства в сети.
	ProcessPath string
	SourceIP    string
	// Timeout — 0: ConnectionTestTimeout.
	Timeout time.Duration
}

// ConnectionProbeSource — транспорт, умеющий проверку с выбором глубины и
// источника. Выбор в группах проверка не меняет.
type ConnectionProbeSource interface {
	ConnectionProbe(ctx context.Context, probe ConnectionProbe, onStage func(ConnectionTestStage)) (ConnectionTestResult, error)
}

func stageResultName(r daemonpb.ConnectionTestStageResult) string {
	switch r {
	case daemonpb.ConnectionTestStageResult_STAGE_OK:
		return StageOK
	case daemonpb.ConnectionTestStageResult_STAGE_FAILED:
		return StageFailed
	case daemonpb.ConnectionTestStageResult_STAGE_SKIPPED:
		return StageSkipped
	case daemonpb.ConnectionTestStageResult_STAGE_REUSED:
		return StageReused
	case daemonpb.ConnectionTestStageResult_STAGE_NO_ACK:
		return StageNoAck
	case daemonpb.ConnectionTestStageResult_STAGE_NOT_EVALUATED:
		return StageNotEvaluated
	}
	return StageRunning
}

func findingLevelName(l daemonpb.ConnectionTestFindingLevel) string {
	switch l {
	case daemonpb.ConnectionTestFindingLevel_FINDING_WARNING:
		return FindingWarning
	case daemonpb.ConnectionTestFindingLevel_FINDING_PROBLEM:
		return FindingProblem
	}
	return FindingInfo
}

// connectionTestMaxBytes — тело нужно только проверке через маршрутизацию:
// через узел его отдаёт GetURLViaOutbound.
func connectionTestMaxBytes(tag string) uint32 {
	if tag == "" {
		return URLViaOutboundMaxBytes
	}
	return 1
}

// ConnectionTestRPC — проверка соединения к url через узел tag или, при
// пустом tag, через маршрутизацию ядра по правилам
// (глубина — до HTTP-ответа). onStage зовётся из горутины вызова на каждое
// событие этапа. Тело ответа не запрашивается сверх минимума: его показывает
// отдельный GetURLViaOutbound.
func ConnectionTestRPC(ctx context.Context, client daemonpb.StartedServiceClient, tag, url string, headers []HTTPHeader, onStage func(ConnectionTestStage)) (ConnectionTestResult, error) {
	return ConnectionProbeRPC(ctx, client, ConnectionProbe{URL: url, Tag: tag, Headers: headers}, onStage)
}

// ConnectionProbeRPC — ConnectionTestRPC с глубиной и источником.
func ConnectionProbeRPC(ctx context.Context, client daemonpb.StartedServiceClient, probe ConnectionProbe, onStage func(ConnectionTestStage)) (ConnectionTestResult, error) {
	tag, timeout := probe.Tag, probe.Timeout
	if timeout <= 0 {
		timeout = ConnectionTestTimeout
	}
	request := &daemonpb.ConnectionTestRequest{
		Link:        probe.URL,
		OutboundTag: tag,
		AppDNS:      probe.AppDNS,
		Fresh:       probe.Fresh,
		Depth:       daemonpb.ConnectionTestDepth_DEPTH_HTTP,
		Timeout:     uint32(timeout / time.Millisecond),
		MaxBytes:    connectionTestMaxBytes(tag),
		Headers:     requestHeaderPairs(probe.Headers),
	}
	switch probe.Depth {
	case DepthDNS:
		request.Depth = daemonpb.ConnectionTestDepth_DEPTH_DNS
	case DepthConnect:
		request.Depth = daemonpb.ConnectionTestDepth_DEPTH_CONNECT
	case DepthRoute:
		request.Depth = daemonpb.ConnectionTestDepth_DEPTH_ROUTE
	}
	if probe.UDP {
		request.Network = "udp"
	}
	if probe.ProcessPath != "" || probe.SourceIP != "" {
		request.Source = &daemonpb.ConnectionTestSource{ProcessPath: probe.ProcessPath, SourceIP: probe.SourceIP}
	}
	stream, err := client.StartConnectionTest(ctx, request)
	if err != nil {
		return ConnectionTestResult{}, connectionTestErr(err)
	}
	stages := map[uint32]ConnectionTestStage{}
	for {
		ev, rerr := stream.Recv()
		if rerr == io.EOF {
			return ConnectionTestResult{}, errors.New("connection test ended without a result")
		}
		if rerr != nil {
			return ConnectionTestResult{}, connectionTestErr(rerr)
		}
		if st := ev.GetStage(); st != nil {
			stage := stageFromPB(st)
			stages[stage.ID] = stage
			if onStage != nil {
				onStage(stage)
			}
			continue
		}
		if r := ev.GetResult(); r != nil {
			out := ConnectionTestResult{
				Error:           r.GetError(),
				RootCause:       realCause(stages, r.GetRootCause()),
				Status:          int(r.GetHttpStatus()),
				Elapsed:         time.Duration(r.GetElapsedMs()) * time.Millisecond,
				StagesTruncated: r.GetStagesTruncated(),
			}
			out.NoAnswer = probe.Depth == DepthHTTP && out.Error == "" && out.RootCause == 0 && out.Status == 0
			if tag == "" {
				out.Body = r.GetBody()
				out.Truncated = r.GetTruncated()
				out.ContentType = r.GetContentType()
				out.HeadersTruncated = r.GetHeadersTruncated()
				for _, h := range r.GetResponseHeaders() {
					out.Headers = append(out.Headers, HTTPHeader{Name: h.GetKey(), Value: h.GetValue()})
				}
			}
			for _, f := range r.GetFindings() {
				out.Findings = append(out.Findings, ConnectionTestFinding{
					Code:   f.GetCode(),
					Level:  findingLevelName(f.GetLevel()),
					Stages: f.GetStages(),
				})
			}
			return out, nil
		}
	}
}

const stageAppDNS = "app_dns"

// realCause поправляет причину отказа: ядро иногда называет ею запрос DNS
// (обычно HTTPS), хотя адрес программа получила по другому запросу, а упало
// соединение. Тогда причина — первый неудачный этап вне DNS программы, самый
// глубокий в своей ветке; такого нет — причины нет.
func realCause(stages map[uint32]ConnectionTestStage, root uint32) uint32 {
	query := appDNSOf(stages, root)
	if query == 0 {
		return root
	}
	resolved := false
	ids := make([]uint32, 0, len(stages))
	for id, st := range stages {
		ids = append(ids, id)
		if st.Kind == stageAppDNS && id != query && st.Result != StageFailed {
			resolved = resolved || hasAddress(st.Answers)
		}
	}
	if !resolved {
		return root
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	next := func(parent uint32) uint32 { // 0 — откуда угодно
		for _, id := range ids {
			st := stages[id]
			if st.Result == StageFailed && id != parent && (parent == 0 || st.Parent == parent) && appDNSOf(stages, id) == 0 {
				return id
			}
		}
		return 0
	}
	cause := next(0)
	for i := 0; i < len(ids); i++ {
		deeper := next(cause)
		if cause == 0 || deeper == 0 {
			break
		}
		cause = deeper
	}
	return cause
}

// appDNSOf — запрос DNS программы, внутри которого этап id; 0 — он не там.
func appDNSOf(stages map[uint32]ConnectionTestStage, id uint32) uint32 {
	for i := 0; i <= len(stages); i++ {
		st, ok := stages[id]
		if !ok {
			return 0
		}
		if st.Kind == stageAppDNS {
			return id
		}
		id = st.Parent
	}
	return 0
}

// hasAddress — есть ли среди записей «A 120 192.0.2.1» адрес.
func hasAddress(answers []string) bool {
	for _, a := range answers {
		if f := strings.Fields(a); len(f) > 0 && (f[0] == "A" || f[0] == "AAAA") {
			return true
		}
	}
	return false
}

// stageFromPB — этап проверки в форме лаунчера.
func stageFromPB(st *daemonpb.ConnectionTestStage) ConnectionTestStage {
	return ConnectionTestStage{
		ID:       st.GetId(),
		Parent:   st.GetParent(),
		Kind:     st.GetKind(),
		Subject:  st.GetSubject(),
		StartMs:  st.GetStartMs(),
		Duration: time.Duration(st.GetDurationMs()) * time.Millisecond,
		Result:   stageResultName(st.GetResult()),
		Error:    st.GetError(),
		Attrs:    stageAttrs(st.GetAttrs()),
		Answers:  stageAnswers(st.GetAttrs()),
	}
}

func stageAnswers(attrs []*daemonpb.ConnectionTestAttr) []string {
	var out []string
	for _, a := range attrs {
		if a.GetKey() == "answer" {
			out = append(out, a.GetValue())
		}
	}
	return out
}

func stageAttrs(attrs []*daemonpb.ConnectionTestAttr) map[string]string {
	if len(attrs) == 0 {
		return nil
	}
	out := make(map[string]string, len(attrs))
	for _, a := range attrs {
		out[a.GetKey()] = a.GetValue()
	}
	return out
}

func connectionTestErr(err error) error {
	if st, ok := status.FromError(err); ok {
		if st.Code() == codes.Unimplemented {
			return ErrConnectionTestUnsupported
		}
		return errors.New(st.Message())
	}
	return err
}

// ConnectionTest — проверка соединения через узел УДАЛЁННОГО ядра.
func (t *LxdRemoteTransport) ConnectionTest(ctx context.Context, tag, url string, headers []HTTPHeader, onStage func(ConnectionTestStage)) (ConnectionTestResult, error) {
	client, _, cancel, err := t.rpc()
	if err != nil {
		return ConnectionTestResult{}, err
	}
	cancel()
	cctx, longCancel := context.WithTimeout(ctx, ConnectionTestTimeout+5*time.Second)
	defer longCancel()
	return ConnectionTestRPC(cctx, client, tag, url, headers, onStage)
}

// ConnectionProbe implements ConnectionProbeSource.
func (t *LxdRemoteTransport) ConnectionProbe(ctx context.Context, probe ConnectionProbe, onStage func(ConnectionTestStage)) (ConnectionTestResult, error) {
	client, _, cancel, err := t.rpc()
	if err != nil {
		return ConnectionTestResult{}, err
	}
	cancel()
	cctx, longCancel := context.WithTimeout(ctx, ConnectionTestTimeout+5*time.Second)
	defer longCancel()
	return ConnectionProbeRPC(cctx, client, probe, onStage)
}
