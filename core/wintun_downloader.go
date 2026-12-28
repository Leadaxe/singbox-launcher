package core

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// WinTunVersion is the version of wintun.dll to download
const WinTunVersion = "0.14.1"

// WinTunDownloadURL is the primary URL for downloading wintun.dll (wintun.net).
const WinTunDownloadURL = "https://www.wintun.net/builds/wintun-%s.zip"

// winTunGitHubFallbackURL returns the fallback URL for wintun zip from the repo assets (branch from GetMyBranch).
func winTunGitHubFallbackURL() string {
	return fmt.Sprintf("https://raw.githubusercontent.com/Leadaxe/singbox-launcher/%s/assets/wintun-%s.zip",
		constants.GetMyBranch(), WinTunVersion)
}

// ErrCoreDirReadOnly — каталог выбранного ядра не пишется (поставляемое ядро в
// read-only AppDir без спутника, SPEC 135 §3.3): wintun.dll туда не положить,
// выход — скачать ядро в каталог данных, спутник ляжет рядом с ним.
var ErrCoreDirReadOnly = errors.New("core folder is read-only")

// CheckWintunDLL checks for the presence of wintun.dll
func (ac *AppController) CheckWintunDLL() (bool, error) {
	if runtime.GOOS != "windows" {
		return true, nil // wintun is not needed on non-Windows systems
	}

	if _, err := os.Stat(ac.FileService.WintunPath); os.IsNotExist(err) {
		return false, nil
	}
	return true, nil
}

// DownloadWintunDLL downloads and installs wintun.dll
func (ac *AppController) DownloadWintunDLL(ctx context.Context, progressChan chan DownloadProgress) {
	defer close(progressChan)

	if runtime.GOOS != "windows" {
		progressChan <- DownloadProgress{
			Progress: 0,
			Message:  "wintun.dll is only needed on Windows",
			Status:   "error",
			Error:    fmt.Errorf("wintun.dll is only needed on Windows"),
		}
		return
	}

	// 0. wintun.dll ложится рядом с выбранным ядром (SPEC 135 §3.3). Каталог
	// не пишется — сказать причину сразу, до скачивания.
	if coreDir := filepath.Dir(ac.FileService.WintunPath); dirExists(coreDir) && !paths.ProbeWritable(coreDir) {
		msg := locale.T("The core folder is read-only; download the core into the data folder first")
		debuglog.WarnLog("DownloadWintunDLL: %s is not writable", coreDir)
		progressChan <- DownloadProgress{
			Progress: 0,
			Message:  msg,
			Status:   "error",
			Error:    fmt.Errorf("DownloadWintunDLL: %s: %w", coreDir, ErrCoreDirReadOnly),
		}
		return
	}

	// 1. Create temporary directory
	tempDir := platform.GetTempDir(ac.FileService.Layout.Data)
	if err := os.MkdirAll(tempDir, platform.DefaultDirMode); err != nil {
		progressChan <- DownloadProgress{
			Progress: 0,
			Message:  fmt.Sprintf("Failed to create temp dir: %v", err),
			Status:   "error",
			Error:    err,
		}
		return
	}
	defer func() {
		if err := os.RemoveAll(tempDir); err != nil {
			debuglog.WarnLog("DownloadWintunDLL: failed to remove temp dir %s: %v", tempDir, err)
		}
	}()

	// 2. Download ZIP archive (primary: GitHub assets, 30s timeout; fallback: wintun.net)
	zipPath := filepath.Join(tempDir, fmt.Sprintf("wintun-%s.zip", WinTunVersion))

	progressChan <- DownloadProgress{Progress: 10, Message: "Downloading wintun.dll...", Status: "downloading"}
	ctxFirst, cancelFirst := context.WithTimeout(ctx, 30*time.Second)
	defer cancelFirst()
	err := ac.downloadFileFromURL(ctxFirst, winTunGitHubFallbackURL(), zipPath, progressChan)
	if err != nil {
		debuglog.InfoLog("DownloadWintunDLL: GitHub URL failed, trying wintun.net fallback: %v", err)
		progressChan <- DownloadProgress{Progress: 10, Message: "Downloading wintun.dll (fallback)...", Status: "downloading"}
		zipURL := fmt.Sprintf(WinTunDownloadURL, WinTunVersion)
		err = ac.downloadFileFromURL(ctx, zipURL, zipPath, progressChan)
	}
	if err != nil {
		progressChan <- DownloadProgress{
			Progress: 0,
			Message:  fmt.Sprintf("Download failed: %v", err),
			Status:   "error",
			Error:    err,
		}
		return
	}

	// 3. Extract ZIP and extract wintun.dll
	progressChan <- DownloadProgress{Progress: 80, Message: "Extracting wintun.dll...", Status: "extracting"}

	// Determine architecture
	var archDir string
	if runtime.GOARCH == "amd64" {
		archDir = "amd64"
	} else if runtime.GOARCH == "arm64" {
		archDir = "arm64"
	} else if runtime.GOARCH == "386" {
		archDir = "x86"
	} else {
		progressChan <- DownloadProgress{
			Progress: 0,
			Message:  fmt.Sprintf("Unsupported architecture: %s", runtime.GOARCH),
			Status:   "error",
			Error:    fmt.Errorf("DownloadWintunDLL: unsupported architecture: %s", runtime.GOARCH),
		}
		return
	}

	// Open ZIP
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		progressChan <- DownloadProgress{
			Progress: 0,
			Message:  fmt.Sprintf("Failed to open zip: %v", err),
			Status:   "error",
			Error:    fmt.Errorf("DownloadWintunDLL: failed to open zip: %w", err),
		}
		return
	}
	defer debuglog.RunAndLog("DownloadWintunDLL: close zip reader", r.Close)

	// Search for wintun.dll in the correct directory
	var dllPath string
	targetPath := fmt.Sprintf("bin/%s/wintun.dll", archDir)

	for _, f := range r.File {
		if strings.HasSuffix(f.Name, targetPath) || strings.Contains(f.Name, fmt.Sprintf("/%s/wintun.dll", archDir)) {
			rc, err := f.Open()
			if err != nil {
				continue
			}

			// Extract the file. dllPath is assigned only after a fully
			// successful copy — a partial write must not pass the
			// "dllPath != \"\"" success check below and install a
			// truncated DLL.
			outPath := filepath.Join(tempDir, "wintun.dll")
			outFile, err := os.Create(outPath)
			if err != nil {
				debuglog.RunAndLog(fmt.Sprintf("DownloadWintunDLL: close zip entry %s after create error", f.Name), rc.Close)
				continue
			}

			_, err = io.Copy(outFile, rc)
			debuglog.RunAndLog(fmt.Sprintf("DownloadWintunDLL: close output file %s", outPath), outFile.Close)
			debuglog.RunAndLog("DownloadWintunDLL: close zip entry", rc.Close)

			if err != nil {
				_ = os.Remove(outPath)
				continue
			}

			dllPath = outPath
			break
		}
	}

	if dllPath == "" {
		progressChan <- DownloadProgress{
			Progress: 0,
			Message:  "wintun.dll not found in archive",
			Status:   "error",
			Error:    fmt.Errorf("DownloadWintunDLL: wintun.dll not found in archive"),
		}
		return
	}

	// 4. Copy wintun.dll to target directory
	progressChan <- DownloadProgress{Progress: 90, Message: "Installing wintun.dll...", Status: "extracting"}

	// Create bin directory if it doesn't exist
	binDir := filepath.Dir(ac.FileService.WintunPath)
	if err := os.MkdirAll(binDir, platform.DefaultDirMode); err != nil {
		progressChan <- DownloadProgress{
			Progress: 0,
			Message:  fmt.Sprintf("Failed to create bin directory: %v", err),
			Status:   "error",
			Error:    fmt.Errorf("DownloadWintunDLL: failed to create bin directory: %w", err),
		}
		return
	}

	// Copy the file
	sourceFile, err := os.Open(dllPath)
	if err != nil {
		progressChan <- DownloadProgress{
			Progress: 0,
			Message:  fmt.Sprintf("Failed to open source file: %v", err),
			Status:   "error",
			Error:    fmt.Errorf("DownloadWintunDLL: failed to open source file: %w", err),
		}
		return
	}
	defer debuglog.RunAndLog(fmt.Sprintf("DownloadWintunDLL: close source file %s", dllPath), sourceFile.Close)

	destFile, err := os.Create(ac.FileService.WintunPath)
	if err != nil {
		progressChan <- DownloadProgress{
			Progress: 0,
			Message:  fmt.Sprintf("Failed to create destination file: %v", err),
			Status:   "error",
			Error:    fmt.Errorf("DownloadWintunDLL: failed to create destination file: %w", err),
		}
		return
	}
	defer debuglog.RunAndLog(fmt.Sprintf("DownloadWintunDLL: close destination file %s", ac.FileService.WintunPath), destFile.Close)

	_, err = io.Copy(destFile, sourceFile)
	if err != nil {
		progressChan <- DownloadProgress{
			Progress: 0,
			Message:  fmt.Sprintf("Failed to copy file: %v", err),
			Status:   "error",
			Error:    fmt.Errorf("DownloadWintunDLL: failed to copy file: %w", err),
		}
		return
	}

	// 5. Done!
	progressChan <- DownloadProgress{
		Progress: 100,
		Message:  fmt.Sprintf("wintun.dll v%s installed successfully!", WinTunVersion),
		Status:   "done",
	}
}

// dirExists — путь существует и это каталог.
func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}
