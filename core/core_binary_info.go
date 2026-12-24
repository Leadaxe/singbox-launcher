package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
)

// Facts about the installed core come from one run of `sing-box version`:
// version, build tags, support of the chain outbound. GetInstalledCoreVersion,
// CoreBuildTags and CoreSupportsChain read them from here.

// coreVersionTimeout bounds `sing-box version`. The window does not wait for the
// answer (peek), so it is generous: the first run of a healthy core may take this
// long while an antivirus or Gatekeeper looks at it. A var for the test only.
var coreVersionTimeout = 30 * time.Second

// coreRecheckInterval — how long a failure is trusted. A core may start working
// without its content changing (quarantine lifted, `chmod +x`, an antivirus done
// with the first scan), so a failure is rechecked in the background and not more
// often than this. A var for the test only.
var coreRecheckInterval = time.Minute

// coreNoAnswerRetries — how many times in a row a core that did not answer is
// asked again without anyone needing it.
const coreNoAnswerRetries = 5

var errCoreNoAnswer = errors.New("no answer")

// coreBinaryStamp identifies the binary: the core gets replaced under a running
// launcher (an update by hand, the lxd service).
type coreBinaryStamp struct {
	path  string
	mtime int64
	ctime int64 // moves on chmod and on lifting the quarantine; 0 on Windows
	size  int64
}

// coreBinaryInfo — what one run of `sing-box version` told about the binary.
type coreBinaryInfo struct {
	stamp    coreBinaryStamp
	probedAt time.Time

	output  string // raw output; "" when the run failed
	version string
	err     error // the version is unknown: failed run or unknown output

	chainSupported bool
	chainReason    string

	noAnswers int // timeouts in a row, this one included
}

// coreBinary caches the facts for the current binary, failures included.
type coreBinary struct {
	mu         sync.Mutex // one probe at a time
	last       atomic.Pointer[coreBinaryInfo]
	rechecking atomic.Bool
	asking     atomic.Bool // a probe started by peek is running

	// onReady is called, from any goroutine, when an answer nobody waited for
	// has arrived (peek, a recheck that succeeded). Set once at creation.
	onReady func()

	// loggedIssue — the last reported missing companion library (CoreBuildTags).
	loggedIssue atomic.Pointer[string]
}

// info returns the facts about the core at path, running it only when the
// binary is new. nil — there is no such file.
//
// It may wait up to coreVersionTimeout: the UI thread uses peek.
func (c *coreBinary) info(path string) *coreBinaryInfo {
	stamp, ok := stampCoreBinary(path)
	if !ok {
		return nil
	}
	if info := c.cached(stamp); info != nil {
		return info
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if info := c.last.Load(); info != nil && info.stamp == stamp {
		return info // probed while this call waited
	}
	info := probeCoreBinary(stamp)
	c.last.Store(info)
	c.watchFailure(info)
	return info
}

// peek is info for the UI thread: it never waits. known=false — the binary is
// new, it is being asked in the background and onReady will follow.
func (c *coreBinary) peek(path string) (info *coreBinaryInfo, known bool) {
	stamp, ok := stampCoreBinary(path)
	if !ok {
		return nil, true
	}
	if info := c.cached(stamp); info != nil {
		return info, true
	}
	if c.asking.CompareAndSwap(false, true) {
		go func() {
			c.info(path)
			// Before onReady: if the file was replaced meanwhile, the update it
			// causes must be able to ask again.
			c.asking.Store(false)
			c.notifyReady()
		}()
	}
	return nil, false
}

func (c *coreBinary) notifyReady() {
	if c.onReady != nil {
		c.onReady()
	}
}

// stampCoreBinary identifies the core at path; false — there is no such file.
func stampCoreBinary(path string) (coreBinaryStamp, bool) {
	if resolved, err := exec.LookPath(path); err == nil {
		path = resolved
	}
	st, err := os.Stat(path)
	if err != nil {
		return coreBinaryStamp{}, false
	}
	return coreBinaryStamp{path: path, mtime: st.ModTime().UnixNano(), ctime: platform.FileChangeTime(st), size: st.Size()}, true
}

// cached returns the facts already known about this very binary, or nil.
func (c *coreBinary) cached(stamp coreBinaryStamp) *coreBinaryInfo {
	info := c.last.Load()
	if info == nil || info.stamp != stamp {
		return nil
	}
	c.recheckFailure(info)
	return info
}

// recheckFailure probes a failed core again in the background; callers keep the
// old verdict and never wait for it.
func (c *coreBinary) recheckFailure(info *coreBinaryInfo) {
	if info.err == nil || time.Since(info.probedAt) < coreRecheckInterval || !c.rechecking.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer c.rechecking.Store(false)
		again := probeCoreBinary(info.stamp)
		if again.noAnswers > 0 {
			again.noAnswers += info.noAnswers
		}
		if !c.last.CompareAndSwap(info, again) {
			return
		}
		if again.err == nil {
			c.notifyReady()
			return
		}
		c.watchFailure(again)
	}()
}

// watchFailure notices that a failed core got fixed while the window is idle and
// nobody asks. Looking at the file is enough for that and does not run the core:
// macOS may show a warning on every run of a quarantined one. Only a core that
// did not answer is run again, a few times.
func (c *coreBinary) watchFailure(info *coreBinaryInfo) {
	if info.err == nil || c.onReady == nil {
		return
	}
	time.AfterFunc(coreRecheckInterval, func() {
		if c.last.Load() != info {
			return // somebody has already got a newer answer
		}
		stamp, ok := stampCoreBinary(info.stamp.path)
		switch {
		case !ok || stamp != info.stamp:
			// Fixed, replaced or removed: the window asks again by itself.
			c.notifyReady()
		case info.noAnswers > 0 && info.noAnswers < coreNoAnswerRetries:
			c.recheckFailure(info)
		default:
			c.watchFailure(info)
		}
	})
}

func probeCoreBinary(stamp coreBinaryStamp) *coreBinaryInfo {
	info := &coreBinaryInfo{stamp: stamp, chainSupported: true}
	info.output, info.err = runCoreVersion(stamp.path)
	info.probedAt = time.Now()
	// macOS may mark the file on its first run; that is not a new core.
	if after, ok := stampCoreBinary(stamp.path); ok && after.mtime == stamp.mtime && after.size == stamp.size {
		info.stamp = after
	}
	if info.err != nil {
		if errors.Is(info.err, errCoreNoAnswer) {
			info.noAnswers = 1
		}
		return info
	}
	info.version, info.err = parseCoreVersion(info.output)
	info.chainSupported, info.chainReason = chainVerdictFromVersionOutput(info.output)
	if !info.chainSupported {
		debuglog.WarnLog("CoreSupportsChain: %s", info.chainReason)
	}
	return info
}

// runCoreVersion runs `<path> version` and returns its output.
func runCoreVersion(path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), coreVersionTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "version")
	// A child of the core may keep the output open after the core is killed.
	cmd.WaitDelay = time.Second
	platform.PrepareCommand(cmd)
	output, err := cmd.CombinedOutput()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		err = fmt.Errorf("%w in %s", errCoreNoAnswer, coreVersionTimeout)
	}
	if err != nil {
		debuglog.WarnLog("core version: %s version failed: %v, output: %q", path, err, string(output))
		return "", fmt.Errorf("failed to get version: %w", err)
	}
	return string(output), nil
}

// parseCoreVersion reads the version from the output of `sing-box version`.
func parseCoreVersion(output string) (string, error) {
	if v := coreVersionFromVersionOutput(output); v != "" {
		return v, nil
	}
	output = strings.TrimSpace(output)
	debuglog.WarnLog("core version: unable to parse version from output: %q", output)
	return "", fmt.Errorf("unable to parse version from output: %s", output)
}
