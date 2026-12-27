//go:build !darwin

package core

import "encoding/json"

// TunOffRefusal — ограничение только macOS; на других ОС TUN выключается всегда.
func (ac *AppController) TunOffRefusal(bool) string { return "" }

// RemoveTunLeftovers — только macOS; на других ОС ничего не делает.
func (ac *AppController) RemoveTunLeftovers(json.RawMessage) error { return nil }
