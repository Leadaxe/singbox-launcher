package core

import (
	"testing"

	"singbox-launcher/internal/constants"
)

// The sums of both pinned cores are in the program for every system the launcher
// runs on or updates; a change of the version without them stops here.
func TestCorePinsCoverPinnedVersions(t *testing.T) {
	for _, version := range []string{constants.RequiredCoreVersion, constants.PreviewCoreVersion} {
		sums := pinnedCoreSums(version)
		for _, suffix := range []string{
			"darwin-amd64.tar.gz", "darwin-arm64.tar.gz", "darwin-amd64-legacy-macos-10.13.tar.gz",
			"windows-amd64.zip", "windows-arm64.zip", "windows-386-legacy-windows-7.zip",
			"linux-386.tar.gz", "linux-amd64.tar.gz", "linux-arm64.tar.gz", "linux-arm64.upx.tar.gz", "linux-armv7.tar.gz",
			"linux-mips-softfloat.tar.gz", "linux-mipsle-softfloat.tar.gz", "linux-mipsle-softfloat.upx.tar.gz", "linux-riscv64.tar.gz",
		} {
			if len(sums["sing-box-"+version+"-"+suffix]) != 64 {
				t.Errorf("no sum of %s %s: run scripts/update_core_pins.sh", version, suffix)
			}
		}
	}
	if pinnedCoreSums("1.0.0") != nil {
		t.Error("a version that is not pinned has sums")
	}
}
