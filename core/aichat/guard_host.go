package aichat

import (
	"strings"
	"time"
)

// Snapshots of the settings the chat keeps by itself.
const (
	// SnapshotStep — before the last changes that are not proved to work.
	SnapshotStep = "ai_step"
	// SnapshotStart — before the first change of the conversation, for "Undo
	// all".
	SnapshotStart = "ai_start"
	// SnapshotKeep — how long any snapshot lives.
	SnapshotKeep = 24 * time.Hour
)

// What was not put back, in words for the person; the window translates them.
const (
	NoteRestartVPN = "Restart the VPN yourself for it to work on these settings: the system may ask for a password."       // l10n-key
	NoteStartVPN   = "The VPN is off, turn it on yourself: the system may ask for a password."                             // l10n-key
	NoteStopVPN    = "The VPN is still on, turn it off yourself if you do not need it: the system may ask for a password." // l10n-key
	// NotePassword — why the launcher did not turn the VPN back on.
	NotePassword = "the system may ask for a password, turn it on yourself" // l10n-key
)

// Guard — what the chat needs from the launcher to put the settings back when a
// change cut it off from the server, and for "Undo all".
type Guard interface {
	// Take makes a snapshot in place of the one with the same name.
	Take(name string) error
	// Restore puts the settings back. note — they are back, but not everything
	// else is, and why.
	Restore(name string) (note string, err error)
	// Has — there is such a snapshot, not too old.
	Has(name string) bool
	// Delete — no such snapshot is not an error.
	Delete(name string) error
	// Print — the fingerprint of what a person could change.
	Print() (SettingsPrint, error)
	VPN() VPNMark
	// Applied — the VPN works on the settings saved now. Until it does, a good
	// link says nothing about the changes: they may break it later.
	Applied() bool
	// MayAskPassword — starting the VPN may open the password prompt of the
	// system: the launcher does not do it by itself.
	MayAskPassword() bool
}

// SettingsPrint — the settings, the chosen nodes and the VPN at one moment.
type SettingsPrint struct {
	Settings string `json:"settings"`
	// Picks — empty when the VPN is off: not known.
	Picks string `json:"picks,omitempty"`
	VPNOn bool   `json:"vpn_on,omitempty"`
}

// edited — has the person changed what a restore would erase. vpn — does the
// VPN turned on or off count: right after the changes it may have gone down
// because of them.
func (p SettingsPrint) edited(later SettingsPrint, vpn bool) bool {
	return p.Settings != later.Settings ||
		p.Picks != "" && later.Picks != "" && p.Picks != later.Picks ||
		vpn && p.VPNOn != later.VPNOn
}

// VPNMark — the VPN at one moment.
type VPNMark struct {
	On bool
	// Busy — a start or a restart is on its way.
	Busy bool
	// Starts — how many times the VPN came up; a restart counts too.
	Starts int
}

// GuardPhase — what the launcher is busy with around the changes.
type GuardPhase string

const (
	PhaseIdle           GuardPhase = ""
	PhaseChecking       GuardPhase = "checking"
	PhaseWaitingNetwork GuardPhase = "waiting_network"
	PhaseRestoring      GuardPhase = "restoring"
	// PhaseInLine — the changes wait until those of another conversation are done.
	PhaseInLine GuardPhase = "in_line"
)

// guardTimes — terms of the check of the link after changes.
type guardTimes struct {
	pingEvery, pingFor       time.Duration
	networkEvery, networkFor time.Duration
	// lateEvery — how often to look whether the network is back.
	lateEvery time.Duration
	// vpnGrace — until a VPN command begins to work the check would still go
	// the old way.
	vpnGrace time.Duration
	vpnFor   time.Duration
	// undoFor — how long "Undo all" stays after the window was closed.
	undoFor time.Duration
}

var defaultGuardTimes = guardTimes{
	pingEvery: 3 * time.Second, pingFor: 30 * time.Second,
	networkEvery: time.Second, networkFor: 30 * time.Second,
	lateEvery: 10 * time.Second, vpnGrace: 3 * time.Second, vpnFor: 60 * time.Second,
	undoFor: 10 * time.Minute,
}

// hasNetwork — some network of the computer besides the tunnel leads out.
func hasNetwork() bool {
	list := readInterfaces()
	if len(list) == 0 {
		return false
	}
	for _, n := range list {
		// PPPoE is marked as a tunnel too, and it is the way out itself.
		if (!n.VPN || strings.HasPrefix(n.Name, "ppp")) && (reaches(n, "ipv4") || reaches(n, "ipv6")) {
			return true
		}
	}
	return false
}
