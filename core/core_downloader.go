package core

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
)

// coreReleaseRepo returns the GitHub "owner/repo" the core is downloaded from.
// Since SPEC 072 (Variant A, live from fork v1.13.13-lx.5) the sing-box-lx fork
// builds every platform — including the Windows 7 (windows/386)
// `legacy-windows-7` asset — so there is no per-platform split anymore (no
// upstream/SourceForge legacy path).
func coreReleaseRepo() string {
	return coreReleaseRepoFor(runtime.GOOS, runtime.GOARCH)
}

// coreReleaseRepoFor is the pure form of coreReleaseRepo, kept as a seam so the
// repo selection stays unit-testable. All platforms resolve to the fork.
func coreReleaseRepoFor(_, _ string) string {
	return constants.SingboxCoreRepo
}

// ReleaseInfo contains information about GitHub release
type ReleaseInfo struct {
	TagName string  `json:"tag_name"`
	Assets  []Asset `json:"assets"`
}

// Asset contains information about release asset
type Asset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// DownloadProgress contains information about download progress
type DownloadProgress struct {
	Progress int // 0-100
	Message  string
	Status   string // "downloading", "extracting", "done", "error"
	Error    error
}

// DownloadCore downloads and installs sing-box.
// Per SPEC 046, the launcher pins constants.RequiredCoreVersion (the sing-box-lx
// fork tag) for every platform, including Windows 7 (windows/386).
//
// Callers always pass "" — the explicit-version path is kept only for tests
// and forced reinstall flows that target a specific tag.
func (ac *AppController) DownloadCore(ctx context.Context, version string, progressChan chan DownloadProgress) {
	defer close(progressChan)

	if version == "" {
		version = constants.RequiredCoreVersion
	}
	if CoreNeedsNewerMacOS() {
		err := errors.New(locale.T("On Apple Silicon the sing-box core needs macOS 13 (Ventura) or newer."))
		progressChan <- DownloadProgress{Progress: 0, Message: err.Error(), Status: "error", Error: err}
		return
	}

	// 1. Get release information
	progressChan <- DownloadProgress{Progress: 5, Message: "Getting release information...", Status: "downloading"}
	release, err := ac.getReleaseInfo(ctx, version)
	if err != nil {
		progressChan <- DownloadProgress{Progress: 0, Message: fmt.Sprintf("Failed to get release info: %v", err), Status: "error", Error: err}
		return
	}

	// 2. Find correct asset for platform
	progressChan <- DownloadProgress{Progress: 10, Message: "Finding platform asset...", Status: "downloading"}
	asset, err := ac.findPlatformAsset(release.Assets)
	if err != nil {
		progressChan <- DownloadProgress{Progress: 0, Message: fmt.Sprintf("Failed to find platform asset: %v", err), Status: "error", Error: fmt.Errorf("DownloadCore: %w", err)}
		return
	}

	// 3. Create temporary directory
	tempDir := platform.GetTempDir(ac.FileService.Layout.Data)
	if err := os.MkdirAll(tempDir, platform.DefaultDirMode); err != nil {
		progressChan <- DownloadProgress{Progress: 0, Message: fmt.Sprintf("Failed to create temp dir: %v", err), Status: "error", Error: fmt.Errorf("DownloadCore: failed to create temp dir: %w", err)}
		return
	}
	defer func() {
		if err := os.RemoveAll(tempDir); err != nil {
			debuglog.WarnLog("DownloadCore: failed to remove temp dir %s: %v", tempDir, err)
		}
	}()

	// 4. Download archive and check it against the checksums of the release
	progressChan <- DownloadProgress{Progress: 12, Message: "Getting release checksums...", Status: "downloading"}
	sums := ac.fetchReleaseSums(ctx, version, filepath.Join(tempDir, targetCoreSumsFile))
	archivePath := filepath.Join(tempDir, asset.Name)
	progressChan <- DownloadProgress{Progress: 15, Message: fmt.Sprintf("Downloading %s...", asset.Name), Status: "downloading"}
	if err := ac.downloadFile(ctx, asset.BrowserDownloadURL, archivePath, progressChan); err != nil {
		progressChan <- DownloadProgress{Progress: 0, Message: fmt.Sprintf("Download failed: %v", err), Status: "error", Error: fmt.Errorf("DownloadCore: %w", err)}
		return
	}

	if _, _, err := verifyCoreArchive(archivePath, asset.Name, sums); err != nil {
		progressChan <- DownloadProgress{Progress: 0, Message: err.Error(), Status: "error", Error: err}
		return
	}

	// 5. Extract archive
	progressChan <- DownloadProgress{Progress: 80, Message: "Extracting archive...", Status: "extracting"}
	binaryPath, companionPaths, err := ac.extractArchive(archivePath, tempDir)
	if err != nil {
		progressChan <- DownloadProgress{Progress: 0, Message: fmt.Sprintf("Extraction failed: %v", err), Status: "error", Error: fmt.Errorf("DownloadCore: %w", err)}
		return
	}

	// 6. Copy binary to target directory
	progressChan <- DownloadProgress{Progress: 90, Message: "Installing binary...", Status: "extracting"}
	if err := ac.installBinary(binaryPath, ac.FileService.SingboxBundledPath); err != nil {
		progressChan <- DownloadProgress{Progress: 0, Message: fmt.Sprintf("Installation failed: %v", err), Status: "error", Error: fmt.Errorf("DownloadCore: %w", err)}
		return
	}

	// 6.5. Install companion libraries (libcronet.*) next to the binary. The
	// naive outbound in purego core builds loads libcronet at runtime from the
	// executable's directory (SPEC 044) — without it every naive node fails
	// `sing-box check`. Non-fatal: the core itself works without the library,
	// only naive nodes need it.
	binDir := filepath.Dir(ac.FileService.SingboxBundledPath)
	for _, libPath := range companionPaths {
		destPath := filepath.Join(binDir, filepath.Base(libPath))
		if err := ac.installBinary(libPath, destPath); err != nil {
			debuglog.WarnLog("DownloadCore: failed to install companion library %s: %v — naive outbounds won't work", filepath.Base(libPath), err)
		}
	}

	// 6.6. Скачанное ядро лежит в Data/bin и по цепочке SPEC 135 §3.3
	// побеждает поставляемое и системное: пересчитать путь ядра и спутников.
	ac.FileService.ResolveCore()
	debuglog.InfoLog("core: %s (source=%s)", ac.FileService.SingboxPath, ac.FileService.CoreSource)

	// 6.7. Служба демона (macOS, Windows — SPEC 141 §10): launchd / SCM
	// запускает свою защищённую копию ядра (SPEC 136), новое ядро до неё
	// доходит только командой install.
	// Привилегированных вызовов у лаунчера нет — диалог с готовой
	// sudo-командой (терминальная модель); до её выполнения демон работает
	// на прежнем ядре.
	ac.notifyDaemonServiceAfterCoreUpdate()

	// 6.8. Classic TUN на macOS (SPEC 137) стартует ту же копию: без службы
	// она отстаёт от нового ядра до команды copy — WARN сейчас, диалог с
	// командой на ближайшем старте с TUN (гейт), не молча.
	ac.notifyPrivilegedCopyAfterCoreUpdate()

	// 7. Done! Invalidate the session version cache so the dashboard shows
	// the freshly installed core without a launcher restart.
	ac.InvalidateInstalledCoreVersionCache()

	// 7.5. SPEC 132: отметка версии ядра — СРАЗУ после сброса кэша, чтобы
	// событие «core updated X → Y» встало в лог сейчас, а не через
	// перезапуск. Кнопка — не единственный путь смены ядра (dev-сборки
	// кладут руками), поэтому та же сверка идёт и на старте.
	ac.CheckVersionMarks()
	progressChan <- DownloadProgress{Progress: 100, Message: fmt.Sprintf("sing-box v%s installed successfully!", version), Status: "done"}
}

// ErrGitHubRateLimited marks a release-info failure caused by GitHub's
// unauthenticated API quota (60 requests/hour per IP) rather than by a broken
// network or a missing release. Callers use it to tell the user "wait or switch
// exit node" instead of the useless "see the log".
var ErrGitHubRateLimited = errors.New("github api rate limit exceeded")

// getReleaseInfo gets release information for the pinned core version.
//
// The GitHub API is only an optimisation here: the launcher pins an exact tag
// (constants.RequiredCoreVersion) and the asset name is fully derived from
// GOOS/GOARCH, so the download URL is computable without asking the API at all.
// That matters because api.github.com allows just 60 unauthenticated requests
// per hour per IP — and a VPN exit node is a *shared* IP, so the quota is
// routinely exhausted by other users before the launcher ever asks. When that
// happens we skip the API and go straight to the release CDN, which has no such
// quota (SPEC 046 pins the version, so there is nothing to discover).
func (ac *AppController) getReleaseInfo(ctx context.Context, version string) (*ReleaseInfo, error) {
	release, err := ac.getReleaseInfoFromGitHub(ctx, version)
	if err == nil {
		return release, nil
	}

	synthetic, buildErr := buildDirectReleaseInfo(version)
	if buildErr != nil {
		// Unsupported platform — the API error is the more useful one.
		return nil, err
	}

	debuglog.WarnLog("getReleaseInfo: GitHub API unavailable (%v) — falling back to the direct release URL", err)
	return synthetic, nil
}

// directAssetName returns the release asset filename for the current platform,
// e.g. "sing-box-1.14.0-lx.27-rc.6-darwin-arm64.tar.gz".
//
// Note the asymmetry, which is easy to get wrong: the git tag carries a leading
// "v" ("v1.14.0-lx.27-rc.6") but the filename does not.
func directAssetName(version string) (string, error) {
	suffix := SingboxAssetSuffix()
	if suffix == "" {
		return "", fmt.Errorf("directAssetName: unsupported platform: %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	return fmt.Sprintf("sing-box-%s-%s", version, suffix), nil
}

// directAssetNameFor — directAssetName for an arbitrary platform: the core of
// a remote machine is downloaded for the machine, not for this computer
// (SPEC 161).
func directAssetNameFor(version, goos, goarch string) (string, error) {
	suffix := SingboxAssetSuffixFor(goos, goarch)
	if suffix == "" {
		return "", fmt.Errorf("directAssetName: unsupported platform: %s/%s", goos, goarch)
	}
	return fmt.Sprintf("sing-box-%s-%s", version, suffix), nil
}

// DirectAssetURL returns the CDN download URL for the pinned core version on
// this platform, bypassing api.github.com entirely.
func DirectAssetURL(version string) (string, error) {
	name, err := directAssetName(version)
	if err != nil {
		return "", err
	}
	return releaseDownloadURL(version, name), nil
}

// DirectAssetURLFor — DirectAssetURL for an arbitrary platform.
func DirectAssetURLFor(version, goos, goarch string) (string, error) {
	name, err := directAssetNameFor(version, goos, goarch)
	if err != nil {
		return "", err
	}
	return releaseDownloadURL(version, name), nil
}

// releaseDownloadURL — URL of a file attached to the core release v<version>
// (an asset or SHA256SUMS).
func releaseDownloadURL(version, file string) string {
	return fmt.Sprintf("https://github.com/%s/releases/download/v%s/%s", coreReleaseRepo(), version, file)
}

// buildDirectReleaseInfo synthesises the ReleaseInfo the API would have
// returned, containing exactly the one asset this platform needs. Size stays 0
// — it is only used for progress display, which falls back to Content-Length.
func buildDirectReleaseInfo(version string) (*ReleaseInfo, error) {
	name, err := directAssetName(version)
	if err != nil {
		return nil, err
	}
	url, err := DirectAssetURL(version)
	if err != nil {
		return nil, err
	}
	return &ReleaseInfo{
		TagName: "v" + version,
		Assets:  []Asset{{Name: name, BrowserDownloadURL: url}},
	}, nil
}

// getReleaseInfoFromGitHub gets release information from GitHub. `version`
// must be non-empty (DownloadCore guarantees this since SPEC 046 — there is
// no longer a /releases/latest path).
func (ac *AppController) getReleaseInfoFromGitHub(ctx context.Context, version string) (*ReleaseInfo, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/releases/tags/v%s", coreReleaseRepo(), version)
	return ac.fetchReleaseInfo(ctx, url)
}

// fetchReleaseInfo is the network half of getReleaseInfoFromGitHub, split out so
// the status handling (notably rate-limit detection) is testable against a stub.
func (ac *AppController) fetchReleaseInfo(ctx context.Context, url string) (*ReleaseInfo, error) {
	// Используем универсальный HTTP клиент
	client := CreateHTTPClient(NetworkRequestTimeout)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("getReleaseInfoFromGitHub: failed to create request: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github.v3+json")
	req.Header.Set("User-Agent", "LxBox/1.0")

	resp, err := client.Do(req)
	defer func() {
		if resp != nil {
			debuglog.RunAndLog("getReleaseInfoFromGitHub: close response body", resp.Body.Close)
		}
	}()
	if err != nil {
		// Check error type
		if IsNetworkError(err) {
			return nil, fmt.Errorf("getReleaseInfoFromGitHub: network error: %s", GetNetworkErrorMessage(err))
		}
		return nil, fmt.Errorf("getReleaseInfoFromGitHub: request failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		// 403/429 with a zero remaining-quota header is GitHub's rate limit,
		// not an auth problem: the endpoint is public.
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
			if resp.Header.Get("X-RateLimit-Remaining") == "0" {
				return nil, fmt.Errorf("getReleaseInfoFromGitHub: HTTP %d: %w", resp.StatusCode, ErrGitHubRateLimited)
			}
		}
		return nil, fmt.Errorf("getReleaseInfoFromGitHub: HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("getReleaseInfoFromGitHub: failed to read response: %w", err)
	}

	var release ReleaseInfo
	if err := json.Unmarshal(body, &release); err != nil {
		return nil, fmt.Errorf("getReleaseInfoFromGitHub: failed to parse response: %w", err)
	}

	return &release, nil
}

// SingboxAssetSuffix returns the asset filename suffix for this computer
// (e.g. "windows-amd64.zip"): the core the launcher itself runs. On macOS
// older than 13 it is the legacy build (see LegacyMacOSCore).
func SingboxAssetSuffix() string {
	return localAssetSuffix(runtime.GOOS, runtime.GOARCH, platform.DeviceOSVersion())
}

// legacyMacOSCoreBelow — major macOS, ниже которой обычная darwin-сборка
// ядра не грузится (libcronet, minos 13.0 с lx.45). Intel ниже неё получает
// legacy-сборку форка (как апстрим: minos 10.13, без naive), Apple Silicon —
// отказ: legacy для arm64 форк не выпускает.
const legacyMacOSCoreBelow = 13

// legacyMacOSCoreSuffix — ассет legacy-сборки ядра (только amd64).
const legacyMacOSCoreSuffix = "darwin-amd64-legacy-macos-10.13.tar.gz"

// LegacyMacOSCore — ядро этого компьютера ставится legacy-сборкой (Intel,
// macOS ниже 13): протокола naive в нём нет, узлы naive снимает узловой
// гейт сборки по тегу with_naive_outbound.
func LegacyMacOSCore() bool {
	return localAssetSuffix(runtime.GOOS, runtime.GOARCH, platform.DeviceOSVersion()) == legacyMacOSCoreSuffix
}

// CoreNeedsNewerMacOS — Apple Silicon на macOS ниже 13: подходящего ядра
// нет, загрузка отказывает с понятным текстом.
func CoreNeedsNewerMacOS() bool {
	return coreNeedsNewerMacOS(runtime.GOOS, runtime.GOARCH, platform.DeviceOSVersion())
}

func coreNeedsNewerMacOS(goos, goarch, osVersion string) bool {
	return goos == "darwin" && goarch == "arm64" && macOSOlderThan(osVersion, legacyMacOSCoreBelow)
}

// localAssetSuffix — чистая часть SingboxAssetSuffix: osVersion —
// productVersion macOS ("12.7.6"); на других ОС не читается.
func localAssetSuffix(goos, goarch, osVersion string) string {
	if goos == "darwin" && goarch == "amd64" && macOSOlderThan(osVersion, legacyMacOSCoreBelow) {
		return legacyMacOSCoreSuffix
	}
	return SingboxAssetSuffixFor(goos, goarch)
}

// SingboxAssetSuffixFor — the release asset suffix for goos/goarch; "" when
// the fork publishes no build for that platform. Routers on MIPS get the
// softfloat builds: their SoCs have no FPU. UPX-packed copies
// (linux-*.upx.tar.gz) are never chosen here: a daemon reports its exact
// asset in the passport, and the table only covers machines without one.
func SingboxAssetSuffixFor(goos, goarch string) string {
	switch goos + "/" + goarch {
	case "windows/amd64":
		return "windows-amd64.zip"
	case "windows/arm64":
		return "windows-arm64.zip"
	case "windows/386":
		return "windows-386-legacy-windows-7.zip"
	case "linux/amd64":
		return "linux-amd64.tar.gz"
	case "linux/arm64":
		return "linux-arm64.tar.gz"
	case "linux/arm":
		return "linux-armv7.tar.gz"
	case "linux/386":
		return "linux-386.tar.gz"
	case "linux/riscv64":
		return "linux-riscv64.tar.gz"
	case "linux/mips":
		return "linux-mips-softfloat.tar.gz"
	case "linux/mipsle":
		return "linux-mipsle-softfloat.tar.gz"
	case "darwin/amd64":
		return "darwin-amd64.tar.gz"
	case "darwin/arm64":
		return "darwin-arm64.tar.gz"
	}
	return ""
}

// assetSuffixFor — суффикс релизного ассета ядра под машину: platform из
// паспорта демона (SPEC 127/162: демон сам называет свой ассет, включая
// mips softfloat) + ".tar.gz" (".zip" для windows); без паспорта — таблица
// SingboxAssetSuffixFor: строки в неё добавляются только вместе с новой
// сборкой в релизах форка (linux-386 и linux-riscv64 — issue #146).
func assetSuffixFor(goos, goarch, platform string) string {
	if platform = strings.TrimSpace(platform); platform != "" {
		if goos == "windows" {
			return platform + ".zip"
		}
		return platform + ".tar.gz"
	}
	return SingboxAssetSuffixFor(goos, goarch)
}

// findPlatformAsset finds the correct asset for current platform
func (ac *AppController) findPlatformAsset(assets []Asset) (*Asset, error) {
	platformPattern := SingboxAssetSuffix()
	if platformPattern == "" {
		return nil, fmt.Errorf("findPlatformAsset: unsupported platform: %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	for i := range assets {
		if strings.Contains(assets[i].Name, platformPattern) {
			return &assets[i], nil
		}
	}

	return nil, fmt.Errorf("findPlatformAsset: asset not found for platform %s/%s", runtime.GOOS, runtime.GOARCH)
}

// GitHubDownloadMirrors is the shared mirror list. It lives in constants so
// internal/platform (the Mesa downloader) can use it too without importing
// core, which would be an import cycle.
var GitHubDownloadMirrors = constants.GitHubDownloadMirrors

// isHTMLContentType reports whether a Content-Type marks an HTML page. Release
// archives are served as application/octet-stream or application/gzip, so HTML
// always means we reached an error/landing page rather than the asset.
func isHTMLContentType(contentType string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "text/html")
}

// isHTMLPayload is the belt-and-braces companion to isHTMLContentType for
// mirrors that serve HTML without labelling it. Real archives start with a
// gzip (1f 8b) or zip ("PK") magic number, never with markup.
func isHTMLPayload(head []byte) bool {
	trimmed := strings.TrimSpace(string(head))
	lower := strings.ToLower(trimmed)
	return strings.HasPrefix(lower, "<!doctype") || strings.HasPrefix(lower, "<html")
}

// downloadFile downloads a file with progress tracking (with a GitHub mirror fallback)
func (ac *AppController) downloadFile(ctx context.Context, url, destPath string, progressChan chan DownloadProgress) error {
	// Try to download from original URL
	err := ac.downloadFileFromURL(ctx, url, destPath, progressChan)
	if err == nil {
		return nil
	}

	debuglog.InfoLog("downloadFile: failed to download from original URL (%v), trying mirrors...", err)

	// If that didn't work, try GitHub mirrors.
	//
	// ghproxy.com is deliberately NOT in this list: it now answers every
	// request with HTTP 200 and its own ~1.8 KB HTML landing page instead of
	// the file, which looks like a successful download and only fails later,
	// during extraction, with a misleading "archive corrupted" error.
	mirrors := make([]string, 0, len(GitHubDownloadMirrors))
	for _, prefix := range GitHubDownloadMirrors {
		mirrors = append(mirrors, prefix+url)
	}

	for _, mirrorURL := range mirrors {
		debuglog.DebugLog("downloadFile: trying mirror: %s", mirrorURL)
		err := ac.downloadFileFromURL(ctx, mirrorURL, destPath, progressChan)
		if err == nil {
			return nil
		}
		debuglog.DebugLog("downloadFile: mirror failed: %v", err)
	}

	return fmt.Errorf("downloadFile: all download sources failed, last error: %w", err)
}

// downloadFileFromURL downloads a file from a specific URL
func (ac *AppController) downloadFileFromURL(ctx context.Context, url, destPath string, progressChan chan DownloadProgress) error {
	// Use parent context timeout or create one with default timeout
	downloadTimeout := 5 * time.Minute
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, downloadTimeout)
		defer cancel()
	}

	// Use client with large timeout for download
	client := CreateHTTPClient(downloadTimeout)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return fmt.Errorf("downloadFileFromURL: failed to create request: %w", err)
	}

	req.Header.Set("User-Agent", "LxBox/1.0")

	resp, err := client.Do(req)
	defer func() {
		if resp != nil {
			debuglog.RunAndLog(fmt.Sprintf("downloadFileFromURL: close response body %s", url), resp.Body.Close)
		}
	}()
	if err != nil {
		// Check error type
		if IsNetworkError(err) {
			return fmt.Errorf("downloadFileFromURL: network error: %s", GetNetworkErrorMessage(err))
		}
		return fmt.Errorf("downloadFileFromURL: request failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("downloadFileFromURL: HTTP %d", resp.StatusCode)
	}

	// Guard against proxies that answer 200 with their own HTML page instead of
	// the file (ghproxy.com does exactly this). Without this the HTML is saved
	// as "the archive" and the failure only surfaces later as a confusing
	// extraction error.
	if ct := resp.Header.Get("Content-Type"); isHTMLContentType(ct) {
		return fmt.Errorf("downloadFileFromURL: expected an archive but got %q — the mirror served a web page, not the file", ct)
	}

	// Hard upper bound on the downloaded archive. Legitimate sing-box
	// release archives are < 30 MB (binary plus the libcronet companion
	// library for naive); capping at 100 MB protects us from a compromised
	// or misconfigured mirror feeding gigabytes onto disk and filling the
	// user's drive before failing.
	const maxDownloadSize = 100 * 1024 * 1024
	if resp.ContentLength > maxDownloadSize {
		return fmt.Errorf("downloadFileFromURL: advertised size %d bytes exceeds %d-byte cap", resp.ContentLength, maxDownloadSize)
	}

	file, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("downloadFileFromURL: failed to create file: %w", err)
	}
	defer debuglog.RunAndLog(fmt.Sprintf("downloadFileFromURL: close file %s", destPath), file.Close)

	totalSize := resp.ContentLength
	var downloaded int64

	// Idle timeout: if no data received for 1 minute, abort (avoids hanging on stalled connections).
	const idleTimeout = 1 * time.Minute
	lastRead := time.Now()
	var lastReadMu sync.Mutex
	var stallAbort bool
	var stallMu sync.Mutex
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				lastReadMu.Lock()
				t := lastRead
				lastReadMu.Unlock()
				if time.Since(t) > idleTimeout {
					stallMu.Lock()
					stallAbort = true
					stallMu.Unlock()
					_ = resp.Body.Close()
					return
				}
			}
		}
	}()

	// Download with progress tracking
	buf := make([]byte, 32*1024) // 32KB buffer
	for {
		// Check if context is cancelled
		select {
		case <-ctx.Done():
			return fmt.Errorf("downloadFileFromURL: download cancelled: %w", ctx.Err())
		default:
		}

		n, err := resp.Body.Read(buf)
		if n > 0 {
			// Sniff the first chunk: some mirrors serve an HTML interstitial
			// without an HTML Content-Type, so the header check above misses it.
			if downloaded == 0 && isHTMLPayload(buf[:n]) {
				return fmt.Errorf("downloadFileFromURL: response body is an HTML page, not an archive — the mirror served a web page, not the file")
			}
			lastReadMu.Lock()
			lastRead = time.Now()
			lastReadMu.Unlock()
			written, writeErr := file.Write(buf[:n])
			if writeErr != nil {
				return fmt.Errorf("downloadFileFromURL: write failed: %w", writeErr)
			}
			downloaded += int64(written)
			// Runtime cap for servers that lie about Content-Length (chunked /
			// absent). Matches the pre-flight check above.
			if downloaded > maxDownloadSize {
				return fmt.Errorf("downloadFileFromURL: download exceeded %d-byte cap after %d bytes", maxDownloadSize, downloaded)
			}

			// Update progress (15-80%)
			if totalSize > 0 {
				progress := 15 + int(float64(downloaded)/float64(totalSize)*65)
				progressChan <- DownloadProgress{
					Progress: progress,
					Message:  "Downloading...", // l10n-key
					Status:   "downloading",
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			stallMu.Lock()
			aborted := stallAbort
			stallMu.Unlock()
			if aborted {
				return fmt.Errorf("downloadFileFromURL: no data received for 1 minute (connection stalled)")
			}
			return fmt.Errorf("downloadFileFromURL: read failed: %w", err)
		}
	}

	return nil
}

// isCompanionLib reports whether an archive entry is a runtime companion
// library shipped next to the sing-box binary. Today that's libcronet
// (libcronet.dll / .dylib / .so) — the naive outbound in purego core builds
// loads it from the executable's directory at runtime (SPEC 044).
func isCompanionLib(name string) bool {
	return strings.HasPrefix(path.Base(name), "libcronet.")
}

// extractArchive extracts archive and returns path to binary plus paths to
// any companion libraries (libcronet.*) found in the archive.
func (ac *AppController) extractArchive(archivePath, destDir string) (string, []string, error) {
	return ac.extractArchiveNamed(archivePath, destDir, platform.GetExecutableNames())
}

// extractArchiveNamed — extractArchive with the binary name given explicitly:
// a core for another platform (a remote machine) is "sing-box" or
// "sing-box.exe" regardless of the OS the launcher runs on.
func (ac *AppController) extractArchiveNamed(archivePath, destDir, binName string) (string, []string, error) {
	if strings.HasSuffix(archivePath, ".zip") {
		return ac.extractZipNamed(archivePath, destDir, binName)
	} else if strings.HasSuffix(archivePath, ".tar.gz") {
		return ac.extractTarGzNamed(archivePath, destDir, binName)
	}
	return "", nil, fmt.Errorf("extractArchive: unsupported archive format")
}

// extractZip extracts ZIP archive (Windows)
func (ac *AppController) extractZip(archivePath, destDir string) (string, []string, error) {
	return ac.extractZipNamed(archivePath, destDir, platform.GetExecutableNames())
}

// extractZipNamed — extractZip looking for the binary singboxName.
func (ac *AppController) extractZipNamed(archivePath, destDir, singboxName string) (string, []string, error) {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return "", nil, fmt.Errorf("extractZip: failed to open zip: %w", err)
	}
	defer debuglog.RunAndLog(fmt.Sprintf("extractZip: close zip reader %s", archivePath), r.Close)

	var binaryPath string
	var companions []string

	for _, f := range r.File {
		isBinary := binaryPath == "" && strings.HasSuffix(f.Name, singboxName)
		if !isBinary && !isCompanionLib(f.Name) {
			continue
		}

		rc, err := f.Open()
		if err != nil {
			return "", nil, fmt.Errorf("extractZip: failed to open file in zip: %w", err)
		}

		outPath := filepath.Join(destDir, path.Base(f.Name))
		outFile, err := os.Create(outPath)
		if err != nil {
			debuglog.RunAndLog(fmt.Sprintf("extractZip: close zip entry %s after create error", f.Name), rc.Close)
			return "", nil, fmt.Errorf("extractZip: failed to create output file: %w", err)
		}

		_, err = io.Copy(outFile, rc)
		debuglog.RunAndLog(fmt.Sprintf("extractZip: close output file %s", outPath), outFile.Close)
		debuglog.RunAndLog(fmt.Sprintf("extractZip: close zip entry %s", f.Name), rc.Close)

		if err != nil {
			return "", nil, fmt.Errorf("extractZip: failed to copy file: %w", err)
		}

		if isBinary {
			if err := platform.ChmodExecutable(outPath); err != nil {
				debuglog.WarnLog("extractZip: failed to chmod %s: %v", outPath, err)
			}
			binaryPath = outPath
		} else {
			companions = append(companions, outPath)
		}
	}

	if binaryPath == "" {
		return "", nil, fmt.Errorf("extractZip: sing-box binary not found in archive")
	}
	return binaryPath, companions, nil
}

// extractTarGz extracts tar.gz archive (Linux/macOS)
func (ac *AppController) extractTarGz(archivePath, destDir string) (string, []string, error) {
	return ac.extractTarGzNamed(archivePath, destDir, platform.GetExecutableNames())
}

// extractTarGzNamed — extractTarGz looking for the binary singboxName.
func (ac *AppController) extractTarGzNamed(archivePath, destDir, singboxName string) (string, []string, error) {
	file, err := os.Open(archivePath)
	if err != nil {
		return "", nil, fmt.Errorf("extractTarGz: failed to open archive: %w", err)
	}
	defer debuglog.RunAndLog(fmt.Sprintf("extractTarGz: close archive %s", archivePath), file.Close)

	gzr, err := gzip.NewReader(file)
	if err != nil {
		return "", nil, fmt.Errorf("extractTarGz: failed to create gzip reader: %w", err)
	}
	defer debuglog.RunAndLog(fmt.Sprintf("extractTarGz: close gzip reader %s", archivePath), gzr.Close)

	tr := tar.NewReader(gzr)
	var binaryPath string
	var companions []string

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", nil, fmt.Errorf("extractTarGz: failed to read tar: %w", err)
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}

		isBinary := binaryPath == "" &&
			(strings.HasSuffix(header.Name, singboxName) || strings.HasSuffix(header.Name, "sing-box"))
		if !isBinary && !isCompanionLib(header.Name) {
			continue
		}

		outPath := filepath.Join(destDir, path.Base(header.Name))
		outFile, err := os.Create(outPath)
		if err != nil {
			return "", nil, fmt.Errorf("extractTarGz: failed to create output file: %w", err)
		}

		_, err = io.Copy(outFile, tr)
		debuglog.RunAndLog(fmt.Sprintf("extractTarGz: close output file %s", outPath), outFile.Close)

		if err != nil {
			return "", nil, fmt.Errorf("extractTarGz: failed to copy file: %w", err)
		}

		if isBinary {
			if err := platform.ChmodExecutable(outPath); err != nil {
				debuglog.WarnLog("extractTarGz: failed to chmod %s: %v", outPath, err)
			}
			binaryPath = outPath
		} else {
			companions = append(companions, outPath)
		}
	}

	if binaryPath == "" {
		return "", nil, fmt.Errorf("extractTarGz: sing-box binary not found in archive")
	}
	return binaryPath, companions, nil
}

// installBinary puts sourcePath in place of destPath. The working file is only
// moved aside once the new one is completely on disk next to it, and it comes
// back if the swap fails: a failed update must not leave the user without a
// core. The way through .old is for Windows, where a running exe can be renamed
// but not overwritten.
func (ac *AppController) installBinary(sourcePath, destPath string) error {
	// Create bin directory if it doesn't exist
	binDir := filepath.Dir(destPath)
	if err := os.MkdirAll(binDir, platform.DefaultDirMode); err != nil {
		return fmt.Errorf("installBinary: failed to create bin directory: %w", err)
	}

	newPath := destPath + ".new"
	if err := copyFileAtomic(sourcePath, newPath, 0o755); err != nil {
		return fmt.Errorf("installBinary: failed to copy file: %w", err)
	}

	oldPath := destPath + ".old"
	movedAside := false
	if _, err := os.Stat(destPath); err == nil {
		if err := os.Remove(oldPath); err != nil && !os.IsNotExist(err) {
			debuglog.WarnLog("installBinary: failed to remove old backup %s: %v", oldPath, err)
		}
		if err := os.Rename(destPath, oldPath); err != nil {
			debuglog.WarnLog("installBinary: failed to rename old binary: %v", err)
		} else {
			movedAside = true
		}
	}

	if err := os.Rename(newPath, destPath); err != nil {
		if movedAside {
			if rerr := os.Rename(oldPath, destPath); rerr != nil {
				debuglog.ErrorLog("installBinary: rollback of %s failed: %v", oldPath, rerr)
			}
		}
		_ = os.Remove(newPath) // best effort: the rename error is what matters
		return fmt.Errorf("installBinary: failed to put the new file in place: %w", err)
	}

	// Remove old backup
	if err := os.Remove(oldPath); err != nil && !os.IsNotExist(err) {
		debuglog.WarnLog("installBinary: failed to remove backup %s: %v", oldPath, err)
	}

	debuglog.InfoLog("installBinary: binary installed successfully to %s", destPath)
	return nil
}
