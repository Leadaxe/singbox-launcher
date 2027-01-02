package core

import (
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"singbox-launcher/core/services"
)

// fakeTailnetCore — ядро со статусом tailnet и конфигом узла.
type fakeTailnetCore struct {
	CoreBackend
	status services.TailscaleStatus
	node   string
	asked  int32
}

func (f *fakeTailnetCore) TailscaleStatus(string) (services.TailscaleStatus, bool) {
	return f.status, true
}
func (f *fakeTailnetCore) TailscaleLive() bool { return true }
func (f *fakeTailnetCore) OutboundConfig(string) (services.OutboundConfig, error) {
	atomic.AddInt32(&f.asked, 1)
	if f.node == "" {
		return services.OutboundConfig{}, errors.New("not found")
	}
	return services.OutboundConfig{Effective: json.RawMessage(f.node)}, nil
}
func (f *fakeTailnetCore) EffectiveConfig() (string, error) { return "", nil }

// TestTailscaleDirectPathViaDetour — direct paths are marked by the config of the running
// core, relayed ones are not; the shared status stays, the core is not asked every time.
func TestTailscaleDirectPathViaDetour(t *testing.T) {
	peers := []services.TailscalePeer{
		{HostName: "a", Path: services.TailscalePathDirect, Endpoint: "192.0.2.1:41641"}, {HostName: "b", Path: services.TailscalePathDERP}}
	local := CoreIn(services.ScopeLocal)
	for _, c := range []struct {
		node string
		want bool
	}{
		{`{"type":"tailscale","detour":"x","wireguard_dialer":{"detour":"x"}}`, true},
		{`{"type":"tailscale","detour":"x"}`, false},
		{"", false},
	} {
		exit := peers[0]
		core := &fakeTailnetCore{node: c.node, status: services.TailscaleStatus{ExitNode: &exit, UserGroups: []services.TailscaleUserGroup{{Peers: peers}}}}
		ac := &AppController{backend: core}
		if via := ac.TailscaleDirectViaDetour(local, "ts"); via != c.want {
			t.Errorf("%s: %v", c.node, via)
		}
		for i := 0; i < 5; i++ {
			st, _ := ac.TailscaleStatus(local, "ts")
			if p := st.UserGroups[0].Peers; p[0].ViaDetour != c.want || p[1].ViaDetour || st.ExitNode.ViaDetour != c.want {
				t.Errorf("%s: %+v, exit %+v", c.node, p, st.ExitNode)
			}
		}
		if peers[0].ViaDetour || exit.ViaDetour {
			t.Fatal("the shared status is changed")
		}
		if n := atomic.LoadInt32(&core.asked); n != 1 {
			t.Errorf("the core is asked %d times", n)
		}
	}

	var cache directDetourCache
	now, key := time.Now(), directDetourKey{local, "ts"}
	if _, ask := cache.known(key, now); !ask {
		t.Error("nothing is known, and the core is not asked")
	}
	if _, ask := cache.known(key, now); ask {
		t.Error("the same question is asked twice")
	}
	cache.set(key, true, now)
	if via, ask := cache.known(key, now.Add(directDetourTTL)); !via || !ask {
		t.Errorf("an old answer: %v %v", via, ask)
	}
}
