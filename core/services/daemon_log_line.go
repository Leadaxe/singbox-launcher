package services

import (
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protowire"

	daemonpb "singbox-launcher/internal/daemonpb"
)

// DaemonLogText returns the log line of a daemon message the way the launcher
// has always shown it: the string the core glued for a platform log writer,
// `INFO[0012] [42 150ms] router: text`, with the terminal colours.
//
// A core on the 1.15 line (lx.1-rc.7 and newer) sends every line as separate
// values (core SPEC 192): message is then the text alone. The string is put
// back together here by the rule of the core itself (log.PlatformEntry
// GluedMessage), so the log looks the same on every core. A core without those
// values (timeUnixMilli 0) already sent the glued string, it is taken as is.
//
// The vendored stubs do not know these fields (the stubs of the 1.15 line also
// rename the OpenConnect messages the launcher uses), so they are read from the
// unknown fields of the message; the field numbers are those of the core's
// started_service.proto, Log.Message 100–104.
func DaemonLogText(m *daemonpb.Log_Message) string {
	if m == nil {
		return ""
	}
	text := m.GetMessage()
	entry := readDaemonLogEntry(m)
	if entry.timeUnixMilli == 0 {
		return text
	}
	text = strings.TrimRight(text, "\r\n")
	tag := entry.tag
	connectionID := entry.connectionID
	connectionStart := entry.connectionStartUnixMilli
	hasConnection := connectionID != 0 || connectionStart != 0
	sinceStart := time.Duration(entry.sinceStartMilli) * time.Millisecond
	if sinceStart == 0 && tag == "" && !hasConnection {
		// The line did not come through the log of the core: a start error, a
		// line of the daemon. The core never glued anything to such a line.
		return text
	}

	var b strings.Builder
	b.Grow(len(tag) + len(text) + 64)
	b.WriteString(daemonLogLevelLabel(m.GetLevel()))
	b.WriteByte('[')
	seconds := strconv.FormatInt(int64(sinceStart/time.Second), 10)
	for pad := 4 - len(seconds); pad > 0; pad-- {
		b.WriteByte('0')
	}
	b.WriteString(seconds)
	b.WriteString("] ")
	if hasConnection {
		b.WriteByte('[')
		b.WriteString("\x1b[38;5;")
		b.WriteString(strconv.FormatUint(uint64(daemonLogColorForID(connectionID)), 10))
		b.WriteByte('m')
		b.WriteString(strconv.FormatUint(uint64(connectionID), 10))
		b.WriteString("\x1b[0m")
		b.WriteByte(' ')
		age := time.Duration(entry.timeUnixMilli-connectionStart) * time.Millisecond
		writeDaemonLogDuration(&b, age)
		b.WriteString("] ")
	}
	if tag != "" {
		b.WriteString(tag)
		b.WriteString(": ")
	}
	b.WriteString(text)
	return b.String()
}

// daemonLogEntry holds the separate values of a log line (core SPEC 192).
type daemonLogEntry struct {
	timeUnixMilli            int64  // 100; 0 — the core sent the glued string
	tag                      string // 101
	connectionID             uint32 // 102
	connectionStartUnixMilli int64  // 103
	sinceStartMilli          int64  // 104
}

// readDaemonLogEntry decodes fields 100–104 of Log.Message from the unknown
// fields of the message. A broken tail stops the reading: what was read stays.
func readDaemonLogEntry(m *daemonpb.Log_Message) daemonLogEntry {
	var e daemonLogEntry
	raw := m.ProtoReflect().GetUnknown()
	for len(raw) > 0 {
		num, typ, n := protowire.ConsumeTag(raw)
		if n < 0 {
			return e
		}
		raw = raw[n:]
		switch {
		case typ == protowire.VarintType && num >= 100 && num <= 104 && num != 101:
			v, n := protowire.ConsumeVarint(raw)
			if n < 0 {
				return e
			}
			raw = raw[n:]
			switch num {
			case 100:
				e.timeUnixMilli = int64(v)
			case 102:
				e.connectionID = uint32(v)
			case 103:
				e.connectionStartUnixMilli = int64(v)
			case 104:
				e.sinceStartMilli = int64(v)
			}
		case typ == protowire.BytesType && num == 101:
			v, n := protowire.ConsumeBytes(raw)
			if n < 0 {
				return e
			}
			raw = raw[n:]
			e.tag = string(v)
		default:
			n := protowire.ConsumeFieldValue(num, typ, raw)
			if n < 0 {
				return e
			}
			raw = raw[n:]
		}
	}
	return e
}

// daemonLogLevelLabel is the coloured level label of the core's log formatter.
func daemonLogLevelLabel(level daemonpb.LogLevel) string {
	switch level {
	case daemonpb.LogLevel_TRACE:
		return "\x1b[37mTRACE\x1b[0m"
	case daemonpb.LogLevel_DEBUG:
		return "\x1b[37mDEBUG\x1b[0m"
	case daemonpb.LogLevel_INFO:
		return "\x1b[36mINFO\x1b[0m"
	case daemonpb.LogLevel_WARN:
		return "\x1b[33mWARN\x1b[0m"
	case daemonpb.LogLevel_ERROR:
		return "\x1b[31mERROR\x1b[0m"
	case daemonpb.LogLevel_FATAL:
		return "\x1b[31mFATAL\x1b[0m"
	case daemonpb.LogLevel_PANIC:
		return "\x1b[31mPANIC\x1b[0m"
	default:
		return "UNKNOWN"
	}
}

// daemonLogColorForID is the 256-colour code the core gives a connection number.
func daemonLogColorForID(value uint32) uint8 {
	color := uint8(value) % 215
	row := uint(color / 36)
	column := uint(color % 36)
	r := float32(row * 51)
	g := float32(column / 6 * 51)
	bl := float32((column % 6) * 51)
	luma := 0.2126*r + 0.7152*g + 0.0722*bl
	if luma < 60 {
		row = 5 - row
		column = 35 - column
		color = uint8(row*36 + column)
	}
	return color + 16
}

// writeDaemonLogDuration writes the age of a connection as the core does.
func writeDaemonLogDuration(b *strings.Builder, d time.Duration) {
	switch {
	case d < time.Second:
		b.WriteString(strconv.FormatInt(d.Milliseconds(), 10))
		b.WriteString("ms")
	case d < time.Minute:
		b.WriteString(strconv.FormatInt(int64(d.Seconds()), 10))
		b.WriteByte('.')
		b.WriteString(strconv.FormatInt(int64(d.Seconds()*100)%100, 10))
		b.WriteByte('s')
	default:
		b.WriteString(strconv.FormatInt(int64(d.Minutes()), 10))
		b.WriteByte('m')
		b.WriteString(strconv.FormatInt(int64(d.Seconds())%60, 10))
		b.WriteByte('s')
	}
}
