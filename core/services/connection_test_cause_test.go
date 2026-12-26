package services

import (
	"context"
	"io"
	"testing"

	"google.golang.org/grpc"

	daemonpb "singbox-launcher/internal/daemonpb"
)

type checkStream struct {
	grpc.ClientStream
	events []*daemonpb.ConnectionTestProgress
}

func (s *checkStream) Recv() (*daemonpb.ConnectionTestProgress, error) {
	if len(s.events) == 0 {
		return nil, io.EOF
	}
	ev := s.events[0]
	s.events = s.events[1:]
	return ev, nil
}

type checkClient struct {
	daemonpb.StartedServiceClient
	events []*daemonpb.ConnectionTestProgress
}

func (c checkClient) StartConnectionTest(context.Context, *daemonpb.ConnectionTestRequest, ...grpc.CallOption) (grpc.ServerStreamingClient[daemonpb.ConnectionTestProgress], error) {
	return &checkStream{events: c.events}, nil
}

// TestNoAnswerOnlyWhenAsked — an answer of the site is expected only by the full
// check: the others end before it, and that is not a failure.
func TestNoAnswerOnlyWhenAsked(t *testing.T) {
	for depth, want := range map[string]bool{DepthHTTP: true, DepthConnect: false, DepthRoute: false, DepthDNS: false} {
		events := []*daemonpb.ConnectionTestProgress{{Event: &daemonpb.ConnectionTestProgress_Result{Result: &daemonpb.ConnectionTestResult{}}}}
		got, err := ConnectionProbeRPC(context.Background(), checkClient{events: events}, ConnectionProbe{URL: "https://site.example", Depth: depth}, nil)
		if err != nil || got.NoAnswer != want {
			t.Errorf("depth %q: no answer %v, %v", depth, got.NoAnswer, err)
		}
	}
}

// TestCauseIsNotTheSecondQuery — the core names the HTTPS query of DNS the cause,
// while the address came by A and the server is what fell.
func TestCauseIsNotTheSecondQuery(t *testing.T) {
	const ok, failed = daemonpb.ConnectionTestStageResult_STAGE_OK, daemonpb.ConnectionTestStageResult_STAGE_FAILED
	stage := func(id, parent uint32, kind string, result daemonpb.ConnectionTestStageResult, answers ...string) *daemonpb.ConnectionTestStage {
		st := &daemonpb.ConnectionTestStage{Id: id, Parent: parent, Kind: kind, Result: result}
		for _, a := range answers {
			st.Attrs = append(st.Attrs, &daemonpb.ConnectionTestAttr{Key: "answer", Value: a})
		}
		return st
	}
	address := stage(1, 0, "app_dns", ok, "A 120 192.0.2.7")
	https, httpsDial := stage(2, 0, "app_dns", failed), stage(3, 2, "dial", failed)
	for _, c := range []struct {
		name     string
		stages   []*daemonpb.ConnectionTestStage
		root     uint32
		status   uint32
		want     uint32
		noAnswer bool
	}{
		{"the server fell", []*daemonpb.ConnectionTestStage{address, https, httpsDial, stage(4, 0, "route", ok), stage(5, 4, "node", failed), stage(6, 5, "tls", failed)}, 3, 0, 6, false},
		{"only IPv6 has come", []*daemonpb.ConnectionTestStage{stage(1, 0, "app_dns", ok, "AAAA 60 2001:db8::7"), stage(2, 0, "app_dns", failed), stage(5, 0, "dial", failed)}, 2, 0, 5, false},
		{"nothing else fell", []*daemonpb.ConnectionTestStage{address, https, httpsDial, stage(4, 0, "route", ok)}, 2, 0, 0, true},
		{"the site has opened", []*daemonpb.ConnectionTestStage{address, https, stage(4, 0, "route", ok)}, 0, 200, 0, false},
		{"there is no address", []*daemonpb.ConnectionTestStage{stage(1, 0, "app_dns", ok), https, stage(5, 0, "dial", failed)}, 2, 0, 2, false},
		{"another cause", []*daemonpb.ConnectionTestStage{address, https, stage(5, 0, "dial", failed)}, 5, 0, 5, false},
	} {
		var events []*daemonpb.ConnectionTestProgress
		for _, st := range c.stages {
			events = append(events, &daemonpb.ConnectionTestProgress{Event: &daemonpb.ConnectionTestProgress_Stage{Stage: st}})
		}
		events = append(events, &daemonpb.ConnectionTestProgress{Event: &daemonpb.ConnectionTestProgress_Result{Result: &daemonpb.ConnectionTestResult{RootCause: c.root, HttpStatus: c.status}}})
		got, err := ConnectionProbeRPC(context.Background(), checkClient{events: events}, ConnectionProbe{URL: "https://site.example"}, nil)
		if err != nil || got.RootCause != c.want || got.NoAnswer != c.noAnswer {
			t.Errorf("%s: cause %d, no answer %v, %v; want %d, %v", c.name, got.RootCause, got.NoAnswer, err, c.want, c.noAnswer)
		}
	}
}
