package aichat

import "strings"

// DataKind — a kind of data the person agrees to send.
type DataKind string

const (
	KindConfig  DataKind = "config"
	KindLogs    DataKind = "logs"
	KindDevice  DataKind = "device"
	KindNetwork DataKind = "network"

	// kindApps exists on a phone only; here a request for it is declined.
	kindApps DataKind = "apps"
)

var allKinds = []DataKind{KindConfig, KindLogs, KindDevice, KindNetwork}

type kindSet map[DataKind]bool

func (s kindSet) containsAll(kinds []DataKind) bool {
	for _, k := range kinds {
		if !s[k] {
			return false
		}
	}
	return true
}

func parseKind(v any) (DataKind, bool) {
	s, _ := v.(string)
	for _, k := range allKinds {
		if string(k) == s {
			return k, true
		}
	}
	return "", false
}

// kindsOf — which kinds of data the answer of a call carries. path — without
// the query. Whatever is not named here is the settings of the launcher.
func kindsOf(path string) []DataKind {
	s := segments(path)
	at := func(i int) string {
		if i < len(s) {
			return s[i]
		}
		return ""
	}
	switch at(0) {
	case "help", "ping":
		return nil
	case "logs", "traffic":
		return []DataKind{KindLogs}
	case "version":
		return []DataKind{KindDevice}
	case "debug":
		switch at(1) {
		case "goroutines":
			return []DataKind{KindLogs}
		case "paths":
			return []DataKind{KindDevice}
		}
	case "remote":
		if at(1) == "machines" {
			switch at(3) {
			case "logs":
				return []DataKind{KindLogs}
			case "host":
				if at(4) == "interfaces" {
					return []DataKind{KindNetwork}
				}
				return []DataKind{KindDevice}
			case "clients":
				return []DataKind{KindNetwork}
			}
		}
	}
	return []DataKind{KindConfig}
}

// isLogPath — journals of the launcher and of the cores: they leave as they
// are, without labels (the owner's decision, L×Box 802).
func isLogPath(path string) bool {
	s := segments(path)
	return len(s) > 0 && s[0] == "logs" ||
		len(s) == 4 && s[0] == "remote" && s[1] == "machines" && s[3] == "logs" ||
		strings.TrimSuffix(path, "/") == "/logs"
}
