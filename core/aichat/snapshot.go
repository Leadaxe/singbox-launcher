package aichat

import (
	"runtime"

	"singbox-launcher/internal/debuglog"
)

// Host — what the launcher tells the chat about itself. Filled by the wiring.
type Host struct {
	// Version — of the launcher, as built.
	Version string
	// Device — facts for the `device` kind besides the system and the versions:
	// the core version, how the core is run.
	Device func() map[string]any
	// VPNOn — is the core running.
	VPNOn func() bool
	// Machines — the other machines from the list kept on the disk, no network.
	Machines func() ([]Machine, error)
	// Locale — the interface language.
	Locale func() string
	// Path — by what way a request of the launcher to this address goes now.
	Path func(address string) PathKind
	// News — the feed of news, see NewsURL; nil — only the copy of the build is
	// shown.
	News func() ([]byte, error)
}

// PathKind — the way of a request of the launcher itself.
type PathKind string

const (
	PathVPN     PathKind = "vpn"     // the VPN is on and takes the traffic of programs (TUN)
	PathProxy   PathKind = "proxy"   // through the proxy set for programs in the system environment
	PathOutside PathKind = "outside" // the VPN is on without TUN: past it
	PathDirect  PathKind = "direct"  // the VPN is on, a routing rule sends the request past it
	PathServer  PathKind = "server"  // the L×Box server asks the service
	PathVPNOff  PathKind = "vpn_off" // the VPN is off
	PathUnknown PathKind = "unknown" // the VPN is on, more is not known
)

func (h Host) path(address string) PathKind {
	if h.Path == nil {
		return PathUnknown
	}
	return h.Path(address)
}

// Machine — another machine of the Remote tab. Its address and keys are not
// here.
type Machine struct {
	ID   string
	Name string // given by the person
	OS   string // GOOS; "" — not known
}

// machineList — the machines for the envelope of a step; nil — unknown.
func machineList(host Host, labels *secretLabels) *[]any {
	if host.Machines == nil {
		return nil
	}
	list, err := host.Machines()
	if err != nil {
		debuglog.WarnLog("aichat: machines: %v", err)
		return nil
	}
	out := make([]any, 0, len(list))
	for _, m := range list {
		out = append(out, labels.mask(map[string]any{"id": m.ID, "name": m.Name, "os": systemName(m.OS)}))
	}
	return &out
}

// snapshotBuilder makes the `data` event: a field per kind. Keys are replaced
// by labels everywhere except the journals, which leave as they are.
type snapshotBuilder struct {
	labels  *secretLabels
	collect func()
	runner  *batchRunner
	host    Host
}

// The settings are fitted later, see configSnapshot.
func (s *snapshotBuilder) build(kinds []DataKind, full bool) map[string]any {
	s.collect()
	out := map[string]any{}
	for _, k := range kinds {
		switch k {
		case KindLogs:
			out[string(k)] = s.logs()
		case KindConfig:
			out[string(k)] = s.config(full)
		case KindDevice:
			out[string(k)] = s.labels.mask(s.device())
		case KindNetwork:
			out[string(k)] = s.labels.mask(networkData(networkFacts(readInterfaces(), readSystemDNS(), s.host.VPNOn())))
		}
	}
	return out
}

// networkData brings the facts to the form of a decoded document: mask walks
// only []any and map[string]any.
func networkData(v map[string]any) any {
	doc, err := decodeJSON(marshalText(v))
	if err != nil {
		return nil
	}
	return doc
}

func (s *snapshotBuilder) logs() any {
	out := map[string]any{}
	for _, source := range []string{"launcher", "core"} {
		_, out[source] = s.runner.read("/logs?source=" + source + "&level=error,warning")
	}
	return out
}

func (s *snapshotBuilder) device() map[string]any {
	out := map[string]any{"os": platformName(), "arch": runtime.GOARCH, "launcher_version": s.host.Version}
	for k, v := range s.host.Device() {
		out[k] = v
	}
	return out
}

// platformName — the system as the chat server calls it.
func platformName() string {
	return systemName(runtime.GOOS)
}

func systemName(goos string) string {
	if goos == "darwin" {
		return "macos"
	}
	return goos
}
