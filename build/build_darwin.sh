#!/bin/bash

# Build script for macOS (Darwin)
#
# With -i it also installs the build into /Applications: replaces the
# executable (or copies the whole .app on first install), re-signs it and
# re-seals the bundle, then restarts the launcher — a running instance is
# asked to quit and the new build is started. SB_NO_RESTART=1 skips the
# restart.

set -e

cd "$(dirname "$0")/.."

# Parse args first so --help exits without go mod tidy / full checks
#
# Default build type follows the host architecture: a developer building
# locally wants a binary that runs on this Mac, and a native build is much
# faster than lipo'ing two of them. Release builds ask for "universal"
# explicitly (see .github/workflows and docs/RELEASE_PROCESS.md).
case "$(uname -m)" in
    arm64)  HOST_BUILD_TYPE="arm64" ;;
    x86_64) HOST_BUILD_TYPE="intel" ;;
    *)      HOST_BUILD_TYPE="universal" ;;  # unknown host: widest target
esac

BUILD_TYPE="$HOST_BUILD_TYPE"
COPY_TO_APPLICATIONS=false
BUILD_TYPE_SET=false

print_usage() {
    echo "Usage: $0 [options] [universal|intel|arm64|legacy]"
    echo ""
    echo "Build types (default: this Mac's architecture — ${HOST_BUILD_TYPE}):"
    echo "  universal - Universal binary (arm64 + amd64), slower; use for releases"
    echo "  intel     - amd64 only (macOS 12.0+)"
    echo "  arm64     - Apple Silicon only (macOS 12.0+), fast on M-series Macs"
    echo "  legacy    - amd64 only, minimum macOS 10.13 (alias: catalina); needs the"
    echo "              patched Go from build/setup_go_for_macos1013.sh in GOROOT"
    echo ""
    echo "Options:"
    echo "  -i                                  Install/update in /Applications: if the app already"
    echo "                                      exists, only the executable is replaced (data lives in"
    echo "                                      ~/Library/Application Support/singbox-launcher; old bin/, logs/"
    echo "                                      inside the bundle, if any, are left untouched);"
    echo "                                      otherwise the full .app bundle is copied (first install)."
    echo "                                      The built .app in the repo directory is removed afterward."
    echo "                                      Then the launcher is restarted: a running instance is asked"
    echo "                                      to quit (SIGTERM if it is still there after 15 s, never"
    echo "                                      SIGKILL) and the new build is started. Set SB_NO_RESTART=1"
    echo "                                      to install without restarting."
    echo "  -h, --help                          Show this help"
}

for arg in "$@"; do
    case "$arg" in
        -h|--help)
            print_usage
            exit 0
            ;;
        -i)
            COPY_TO_APPLICATIONS=true
            ;;
        universal|intel|arm64|legacy|catalina)
            if [ "$BUILD_TYPE_SET" = true ]; then
                echo "ERROR: build type specified more than once (already: $BUILD_TYPE)"
                exit 1
            fi
            BUILD_TYPE="$arg"
            [ "$BUILD_TYPE" = "catalina" ] && BUILD_TYPE="legacy"
            BUILD_TYPE_SET=true
            ;;
        *)
            echo "ERROR: unknown argument: $arg"
            echo ""
            print_usage
            exit 1
            ;;
    esac
done

echo ""
echo "========================================"
echo "  Building Sing-Box Launcher (macOS)"
echo "========================================"
echo ""

echo "=== Checking build tools ==="
# Check for Xcode or Command Line Tools
if ! command -v xcrun &> /dev/null; then
    echo "ERROR: xcrun not found. Please install Xcode or Command Line Tools:"
    echo "  xcode-select --install"
    exit 1
fi

# Get SDK path and version
SDK_PATH=$(xcrun --show-sdk-path 2>/dev/null || echo "")
if [ -z "$SDK_PATH" ]; then
    echo "ERROR: Cannot find macOS SDK. Please install Xcode or Command Line Tools:"
    echo "  xcode-select --install"
    exit 1
fi

SDK_VERSION=$(xcrun --show-sdk-version 2>/dev/null || echo "unknown")
echo "SDK Path: $SDK_PATH"
echo "SDK Version: $SDK_VERSION"

echo ""
if [[ -n "${GITHUB_ACTIONS:-}" ]]; then
  echo "=== Skipping 'go mod tidy' in CI (GITHUB_ACTIONS=true) ==="
else
  echo "=== Tidying Go modules ==="
  go mod tidy
fi

echo ""
echo "=== Setting build environment ==="
export CGO_ENABLED=1
export GOOS=darwin

if [ "$BUILD_TYPE" = "universal" ]; then
    # Check for lipo (required for universal binary)
    if ! command -v lipo &> /dev/null; then
        echo "ERROR: lipo not found. Please install Xcode or Command Line Tools:"
        echo "  xcode-select --install"
        exit 1
    fi
    echo "Building universal binary for both architectures (arm64 + amd64)..."
    MIN_MACOS_VERSION="12.0"
elif [ "$BUILD_TYPE" = "intel" ]; then
    echo "Building Intel-only binary (amd64)..."
    MIN_MACOS_VERSION="12.0"
elif [ "$BUILD_TYPE" = "arm64" ]; then
    echo "Building Apple Silicon-only binary (arm64)..."
    MIN_MACOS_VERSION="12.0"
else
    echo "Building Intel-only legacy binary (amd64) targeting macOS 10.13..."
    MIN_MACOS_VERSION="10.13"
    # Stock Go 1.26 binds crypto/x509 to SecTrustCopyCertificateChain
    # (macOS 12+): such a binary dies at the first TLS check on older macOS.
    # The patched toolchain (build/setup_go_for_macos1013.sh, the recipe of
    # sing-box upstream) reverts that; refuse to build without it.
    if grep -q "macos.SecTrustCopyCertificateChain(" "$(go env GOROOT)/src/crypto/x509/root_darwin.go" 2>/dev/null; then
        echo "ERROR: the legacy build needs the Go toolchain patched for macOS 10.13."
        echo "  build/setup_go_for_macos1013.sh"
        echo "  GOROOT=\$HOME/go/go_osx PATH=\$HOME/go/go_osx/bin:\$PATH $0 legacy"
        exit 1
    fi
fi

# Check if full Xcode is required (Command Line Tools have incomplete SDK)
UTCORETYPES_H="$SDK_PATH/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Headers/UTCoreTypes.h"
CURRENT_DEVELOPER_DIR=$(xcode-select -p 2>/dev/null || echo "")

# Check if UTCoreTypes.h exists (only in full Xcode SDK)
if [ ! -f "$UTCORETYPES_H" ]; then
    echo ""
    echo "❌ ERROR: Full Xcode is required for building this project!"
    echo "   Command Line Tools have incomplete SDK headers (missing UTCoreTypes.h)."
    echo ""
    
    # Check if Xcode is installed but not selected
    if [ -d "/Applications/Xcode.app" ]; then
        if [[ "$CURRENT_DEVELOPER_DIR" != *"Xcode.app"* ]]; then
            echo "   💡 Full Xcode detected at /Applications/Xcode.app but not selected."
            echo "   Switch to Xcode with:"
            echo "   sudo xcode-select --switch /Applications/Xcode.app"
            echo ""
            echo "   Or accept the Xcode license first:"
            echo "   sudo xcodebuild -license accept"
            exit 1
        fi
    else
        echo "   Please install Xcode from the App Store:"
        echo "   https://apps.apple.com/app/xcode/id497799835"
        echo ""
        echo "   After installation, accept the license:"
        echo "   sudo xcodebuild -license accept"
        echo ""
        echo "   Then switch to Xcode:"
        echo "   sudo xcode-select --switch /Applications/Xcode.app"
        exit 1
    fi
fi

# Set SDK path for CGO compiler
export SDKROOT="$SDK_PATH"

# Set minimum macOS version for CGO compiler
export CGO_CFLAGS="-mmacosx-version-min=$MIN_MACOS_VERSION"
export CGO_LDFLAGS="-mmacosx-version-min=$MIN_MACOS_VERSION"

# Determine output filename
BASE_NAME="singbox-launcher"
EXTENSION=""
OUTPUT_FILENAME="${BASE_NAME}${EXTENSION}"
COUNTER=0

while [ -f "$OUTPUT_FILENAME" ]; do
    COUNTER=$((COUNTER + 1))
    OUTPUT_FILENAME="${BASE_NAME}-${COUNTER}${EXTENSION}"
done

echo "Using output file: $OUTPUT_FILENAME"

echo ""
echo "=== Getting version ==="
if [ -n "${APP_VERSION:-}" ]; then
    VERSION="$APP_VERSION"
    echo "Version (from APP_VERSION): $VERSION"
else
    VERSION=$(git describe --tags --always --dirty --exclude='*-prerelease' 2>/dev/null || echo "")
    if [ -n "$VERSION" ]; then
        echo "Version (from git describe): $VERSION"
    else
        VERSION="unnamed-dev"
        echo "Version (default): $VERSION"
    fi
fi
echo "Minimum macOS version: $MIN_MACOS_VERSION"

# RequiredTemplateRef is pinned to the exact commit being built. Each release
# binary thus fetches wizard_template.json from that frozen commit, never the
# branch HEAD — see SPEC 046.
TEMPLATE_REF=$(git rev-parse HEAD 2>/dev/null || echo "")
if [ -z "$TEMPLATE_REF" ]; then
    echo "!!! Could not resolve git HEAD for RequiredTemplateRef; aborting !!!"
    exit 1
fi
echo "Template ref: $TEMPLATE_REF"

LDFLAGS="-s -w -X singbox-launcher/internal/constants.AppVersion=$VERSION -X singbox-launcher/internal/constants.RequiredTemplateRef=$TEMPLATE_REF"

# Stock Go 1.26 needs macOS 12 (crypto/x509 calls SecTrustCopyCertificateChain,
# macOS 12+), so regular builds target 12.0; older Intel Macs get the 'legacy'
# build with the patched toolchain. History of the flags below (SPEC 081):
# macOS 11 (Big Sur) compatibility: force the external (Xcode) linker and pass
# the deployment target through to it. Go's internal linker hardcodes the
# minimum macOS version to the SDK's (12.0 on a modern SDK) and ignores
# CGO_LDFLAGS' -mmacosx-version-min, so the binary ends up requiring macOS 12+
# even with MIN_MACOS_VERSION=11.0. That makes crypto/x509's system verifier
# symbol (_SecTrustCopyCertificateChain, macOS 12+) bind eagerly and the app
# aborts before main() on Big Sur. The external linker honors the flag and
# stamps the correct minos, restoring lazy binding. See SPEC 081.
EXTLDFLAGS="-mmacosx-version-min=$MIN_MACOS_VERSION"
if [ "$BUILD_TYPE" = "legacy" ]; then
    # Fyne links UserNotifications (macOS 10.14+). Weak linking lets the app
    # load on 10.13: the classes resolve to nil there and Fyne's notification
    # calls become no-ops; the launcher's own notifications go through
    # NSUserNotificationCenter (internal/platform/notify_darwin.go).
    EXTLDFLAGS="$EXTLDFLAGS -Wl,-weak_framework,UserNotifications"
fi
LDFLAGS="$LDFLAGS -linkmode=external '-extldflags=$EXTLDFLAGS'"

if [ "$BUILD_TYPE" = "universal" ]; then
    echo ""
    echo "=== Building for arm64 (Apple Silicon) ==="
    TEMP_ARM64="${BASE_NAME}_arm64"
    GOARCH=arm64 go build -buildvcs=false -ldflags="$LDFLAGS" -o "$TEMP_ARM64"

    if [ $? -ne 0 ]; then
        echo "!!! Build failed for arm64 !!!"
        exit 1
    fi

    echo ""
    echo "=== Building for amd64 (Intel) ==="
    TEMP_AMD64="${BASE_NAME}_amd64"
    GOARCH=amd64 go build -buildvcs=false -ldflags="$LDFLAGS" -o "$TEMP_AMD64"

    if [ $? -ne 0 ]; then
        echo "!!! Build failed for amd64 !!!"
        rm -f "$TEMP_ARM64"
        exit 1
    fi

    echo ""
    echo "=== Creating universal binary ==="
    lipo -create -output "$OUTPUT_FILENAME" "$TEMP_ARM64" "$TEMP_AMD64"
    LIPO_STATUS=$?

    # Clean up temporary binaries
    rm -f "$TEMP_ARM64" "$TEMP_AMD64"

    if [ $LIPO_STATUS -ne 0 ]; then
        echo "!!! Failed to create universal binary !!!"
        exit 1
    fi

    echo "Universal binary created: $OUTPUT_FILENAME"
    # Verify the binary contains both architectures
    echo "Binary architectures:"
    lipo -info "$OUTPUT_FILENAME"
elif [ "$BUILD_TYPE" = "arm64" ]; then
    echo ""
    echo "=== Building for arm64 (Apple Silicon) ==="
    GOARCH=arm64 go build -buildvcs=false -ldflags="$LDFLAGS" -o "$OUTPUT_FILENAME"

    if [ $? -ne 0 ]; then
        echo "!!! Build failed for arm64 !!!"
        exit 1
    fi

    echo "Apple Silicon binary created: $OUTPUT_FILENAME"
    echo "Binary architecture:"
    file "$OUTPUT_FILENAME"
else
    echo ""
    echo "=== Building for amd64 (Intel) ==="
    GOARCH=amd64 go build -buildvcs=false -ldflags="$LDFLAGS" -o "$OUTPUT_FILENAME"

    if [ $? -ne 0 ]; then
        echo "!!! Build failed for amd64 !!!"
        exit 1
    fi

    echo "Intel binary created: $OUTPUT_FILENAME"
    echo "Binary architecture:"
    file "$OUTPUT_FILENAME"
fi

# Note: the 'legacy' build type runs the same amd64 build with the minimum
# macOS set to 10.13 earlier (binary minos and LSMinimumSystemVersion), the
# patched Go toolchain and UserNotifications linked weakly.

echo ""
echo "=== Creating .app bundle ==="

# Create .app bundle structure
APP_NAME="${BASE_NAME}.app"
APP_CONTENTS="$APP_NAME/Contents"
APP_MACOS="$APP_CONTENTS/MacOS"
APP_RESOURCES="$APP_CONTENTS/Resources"

# Remove old bundle if exists
rm -rf "$APP_NAME"

# Create directory structure
mkdir -p "$APP_MACOS"
mkdir -p "$APP_RESOURCES"

# Move binary to MacOS directory
mv "$OUTPUT_FILENAME" "$APP_MACOS/$BASE_NAME"
chmod +x "$APP_MACOS/$BASE_NAME"

# Handle application icon
ICON_FILE="assets/app.icns"
ICON_NAME="app"
HAS_ICON=false

if [ -f "$ICON_FILE" ]; then
    echo "=== Copying application icon ==="
    cp "$ICON_FILE" "$APP_RESOURCES/${ICON_NAME}.icns"
    HAS_ICON=true
    echo "Icon copied: $ICON_FILE -> $APP_RESOURCES/${ICON_NAME}.icns"
else
    echo "=== Icon not found: $ICON_FILE (skipping icon setup) ==="
fi

# Create Info.plist with optional icon
{
    echo '<?xml version="1.0" encoding="UTF-8"?>'
    echo '<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">'
    echo '<plist version="1.0">'
    echo '<dict>'
    echo '    <key>CFBundleExecutable</key>'
    echo "    <string>$BASE_NAME</string>"
    echo '    <key>CFBundleIdentifier</key>'
    echo '    <string>com.leadaxe.singbox-launcher</string>'
    echo '    <key>CFBundleName</key>'
    echo '    <string>Sing-Box Launcher</string>'
    echo '    <key>CFBundlePackageType</key>'
    echo '    <string>APPL</string>'
    if [ "$HAS_ICON" = true ]; then
        echo '    <key>CFBundleIconFile</key>'
        echo "    <string>$ICON_NAME</string>"
    fi
    echo '    <key>CFBundleShortVersionString</key>'
    echo "    <string>$VERSION</string>"
    echo '    <key>CFBundleVersion</key>'
    echo "    <string>$VERSION</string>"
    # lxbox:// links (SPEC 220): the system registers the scheme from here.
    echo '    <key>CFBundleURLTypes</key>'
    echo '    <array>'
    echo '        <dict>'
    echo '            <key>CFBundleURLName</key>'
    echo '            <string>com.leadaxe.singbox-launcher.links</string>'
    echo '            <key>CFBundleURLSchemes</key>'
    echo '            <array>'
    echo '                <string>lxbox</string>'
    echo '            </array>'
    echo '        </dict>'
    echo '    </array>'
    # macOS 15+ shows this text when it asks for access to the local network. The
    # core started by the launcher counts as the launcher.
    echo '    <key>NSLocalNetworkUsageDescription</key>'
    echo '    <string>To connect to servers, routers and other devices in your local network.</string>'
    echo '    <key>LSMinimumSystemVersion</key>'
    echo "    <string>$MIN_MACOS_VERSION</string>"
    if [ "$BUILD_TYPE" = "universal" ]; then
        echo '    <key>LSArchitecturePriority</key>'
        echo '    <array>'
        echo '        <string>arm64</string>'
        echo '        <string>x86_64</string>'
        echo '    </array>'
    elif [ "$BUILD_TYPE" = "arm64" ]; then
        echo '    <key>LSArchitecturePriority</key>'
        echo '    <array>'
        echo '        <string>arm64</string>'
        echo '    </array>'
    fi
    echo '    <key>NSHighResolutionCapable</key>'
    echo '    <true/>'
    echo '    <key>LSUIElement</key>'
    echo '    <false/>'
    echo '</dict>'
    echo '</plist>'
} > "$APP_CONTENTS/Info.plist"

# Ad-hoc seal of the whole bundle. Without it the executable keeps the signature
# of the linker: the identifier is "a.out" and Info.plist is not bound, so macOS
# does not connect the process with the app and its permissions (local network).
echo "=== Signing the bundle (ad-hoc) ==="
codesign --force --sign - --identifier com.leadaxe.singbox-launcher "$APP_NAME" || exit 1
codesign --verify --strict "$APP_NAME" || exit 1

echo "Created .app bundle: $APP_NAME"
echo ""
echo "========================================"
echo "  Build completed successfully!"
if [ "$BUILD_TYPE" = "universal" ]; then
    echo "  Output: $APP_NAME (universal binary: arm64 + amd64)"
    echo "  Minimum macOS: $MIN_MACOS_VERSION (Monterey+)"
    echo "  Supports: Apple Silicon and Intel Macs"
elif [ "$BUILD_TYPE" = "arm64" ]; then
    echo "  Output: $APP_NAME (Apple Silicon-only: arm64)"
    echo "  Minimum macOS: $MIN_MACOS_VERSION (Monterey+)"
    echo "  Supports: Apple Silicon Macs only"
else
    echo "  Output: $APP_NAME (Intel-only binary: amd64)"
    if [ "$BUILD_TYPE" = "legacy" ]; then
        echo "  Minimum macOS: $MIN_MACOS_VERSION (High Sierra+)"
    else
        echo "  Minimum macOS: $MIN_MACOS_VERSION (Monterey+)"
    fi
    echo "  Supports: Intel Macs only"
fi
if [ "$COPY_TO_APPLICATIONS" = true ]; then
    echo "  Run with: open /Applications/$APP_NAME"
else
    echo "  Run with: open $APP_NAME"
fi
echo ""

if [ "$COPY_TO_APPLICATIONS" = true ]; then
    echo "=== Installing to /Applications ==="
    DEST_APP="/Applications/$APP_NAME"
    DEST_BIN="$DEST_APP/Contents/MacOS/$BASE_NAME"
    SRC_BIN="$(pwd)/$APP_NAME/Contents/MacOS/$BASE_NAME"

    # Data layout (SPEC 135): the launcher keeps its data in
    # ~/Library/Application Support/singbox-launcher and its logs in
    # ~/Library/Logs/singbox-launcher, not inside the bundle. Versions before
    # SPEC 135 kept bin/ and logs/ in Contents/MacOS; on the first run the new
    # launcher copies that bin/ to ~/Library itself (migration, SPEC 135 §3.4)
    # and leaves the original in place for rollback. This script copies no
    # data in either direction.
    if [ -d "$DEST_APP" ]; then
        echo "Existing $APP_NAME found — updating executable only."
        echo "  Data lives in ~/Library/Application Support/singbox-launcher; old bin/ and logs/"
        echo "  inside the bundle (pre-migration versions), if any, are left untouched."
        cp "$SRC_BIN" "$DEST_BIN"
        chmod +x "$DEST_BIN"
        echo "Updated: $DEST_BIN"
        # Info.plist carries the bundle id (was com.singbox.launcher up to v2.4.3)
        # and the version; an install that kept the old one would keep the
        # old id. Contents/Helpers held Notifier.app in 2.4.2–2.4.3 builds,
        # which the launcher never used.
        cp "$(pwd)/$APP_NAME/Contents/Info.plist" "$DEST_APP/Contents/Info.plist"
        rm -rf "$DEST_APP/Contents/Helpers"
        echo "Updated: $DEST_APP/Contents/Info.plist"
    else
        echo "No $APP_NAME in /Applications — copying full bundle (first install)."
        cp -R "$APP_NAME" /Applications/
        echo "Installed: $DEST_APP"
    fi
    rm -rf "$APP_NAME"
    echo "Removed local bundle: $(pwd)/$APP_NAME"

    # Legacy data inside the bundle: an installation updated from a version
    # before SPEC 135 still has bin/ and logs/ in Contents/MacOS. They are the
    # migration source (and the rollback copy), so they stay where they are;
    # the seal steps below only move them aside temporarily. A clean bundle
    # (fresh install, or the user removed the old data) has neither.
    LEGACY_DATA=""
    for item in bin logs; do
        [ -e "$DEST_APP/Contents/MacOS/$item" ] && LEGACY_DATA="$LEGACY_DATA $item"
    done

    # macOS Sonoma+ kills binaries with invalid code signatures (SIGKILL
    # "Code Signature Invalid"). After replacing the executable in-place,
    # we ad-hoc resign it so launches work without manual intervention.
    #
    # The executable is signed standalone (copied out, signed with an explicit
    # identifier, copied back). Historically this was required: direct
    # codesign on a path inside .app treats the bundle as context and tries to
    # sign every Contents/MacOS/* file — including root-owned
    # `bin/logs/sing-box.log` and `.raw` files of pre-SPEC-135 installations.
    # For a clean bundle it is merely redundant (the bundle seal below signs
    # the executable again); one code path for both cases is kept on purpose.
    echo "=== Re-signing executable (ad-hoc) ==="
    SIGN_TMP="/tmp/${BASE_NAME}_sign_$$"
    if cp "$DEST_BIN" "$SIGN_TMP" && \
       codesign --remove-signature "$SIGN_TMP" 2>/dev/null ; \
       codesign --force --sign - --identifier com.leadaxe.singbox-launcher "$SIGN_TMP" 2>&1 ; \
    then
        cp "$SIGN_TMP" "$DEST_BIN" && chmod +x "$DEST_BIN"
        rm -f "$SIGN_TMP"
        echo "Re-signed: $DEST_BIN"
    else
        rm -f "$SIGN_TMP"
        echo "WARNING: ad-hoc resign failed; macOS may refuse to launch the app"
        echo "  Try manually: sudo codesign --force --deep --sign - $DEST_APP"
    fi
    # Strip quarantine attribute (just in case it got added by some flow).
    xattr -dr com.apple.quarantine "$DEST_APP" 2>/dev/null || true

    # Check that the bundle seal MATCHES the bundle, and re-seal if not.
    #
    # What breaks the launch is a seal that does not match the bundle: macOS
    # refuses the app with a useless "cannot be opened" dialog and
    # `Launchd job spawn failed` (POSIX 162) in the log. Two distinct states
    # produce it, and both must be detected:
    #
    #   1. _CodeSignature missing entirely.
    #   2. _CodeSignature present but stale — e.g. "code has no resources but
    #      signature indicates they must be present". Signing the executable
    #      standalone (above) does NOT refresh the bundle seal, so it drifts
    #      out of sync as Contents/ changes across installs.
    #
    # Case 2 was once missed (the check was `! -d _CodeSignature`), and the app
    # started failing to launch after a few incremental installs.
    #
    # Two paths:
    #
    #   - Clean bundle (no bin/, logs/ in Contents/MacOS): nothing but the
    #     shipped files lives there, so `codesign --verify` tells the truth
    #     directly and re-sealing runs in place.
    #   - Bundle with pre-SPEC-135 data: those files were added after signing,
    #     so --verify always reports them as "a sealed resource is missing or
    #     invalid", and they may be root-owned after the core ran with
    #     administrator rights, which makes codesign fail. They are moved
    #     aside for the check and the re-seal, then put back untouched. (This
    #     is historical: it is why --verify used to be useless here, and
    #     `codesign --force` over a bundle with working data inside is what
    #     broke launches before.)
    SEAL_HOLD=""
    if [ -n "$LEGACY_DATA" ]; then
        echo "Old data inside the bundle (${LEGACY_DATA# }) — moving it aside for the seal check."
        SEAL_HOLD="/tmp/${BASE_NAME}_seal_$$"
        mkdir -p "$SEAL_HOLD"
        for item in $LEGACY_DATA; do
            mv "$DEST_APP/Contents/MacOS/$item" "$SEAL_HOLD/$item"
        done
    fi

    if [ -d "$DEST_APP/Contents/_CodeSignature" ] && \
       codesign --verify "$DEST_APP" 2>/dev/null; then
        SEAL_OK=1
    else
        SEAL_OK=0
    fi

    if [ "$SEAL_OK" -eq 0 ]; then
        echo "=== Bundle seal missing or stale — re-sealing ==="
        rm -rf "$DEST_APP/Contents/_CodeSignature"
        codesign --force --sign - --identifier com.leadaxe.singbox-launcher "$DEST_APP" 2>&1 | tail -1
        if codesign --verify "$DEST_APP" 2>/dev/null; then
            echo "Bundle re-sealed: $DEST_APP"
        else
            echo "WARNING: bundle seal still invalid; macOS may refuse to launch the app"
            if [ -n "$SEAL_HOLD" ]; then
                echo "  Fix manually with bin/ and logs/ moved out of Contents/MacOS:"
            else
                echo "  Fix manually:"
            fi
            echo "    codesign --force --sign - --identifier com.leadaxe.singbox-launcher $DEST_APP"
        fi
    else
        echo "Bundle seal OK: $DEST_APP"
    fi

    if [ -n "$SEAL_HOLD" ]; then
        for item in $LEGACY_DATA; do
            [ -e "$SEAL_HOLD/$item" ] && \
                mv "$SEAL_HOLD/$item" "$DEST_APP/Contents/MacOS/$item"
        done
        rmdir "$SEAL_HOLD" 2>/dev/null || true
    fi

    # Restart the launcher, so that the build just installed is what runs.
    # This comes after the re-sign and re-seal on purpose: macOS refuses or
    # kills a process started from a bundle whose signature does not match.
    #
    # The running instance is found by the exact executable path and this
    # user's UID, never by name: sing-box processes (the core, a live VPN)
    # and a root-owned process must not be touched. Quit goes through the
    # regular macOS request (Apple Event quit -> applicationShouldTerminate:,
    # the launcher stops the core via GracefulExit); SIGTERM, which the
    # launcher also handles gracefully, is the fallback. There is no SIGKILL:
    # a launcher killed that way leaves a classic core running with its TUN
    # routes. If the instance does not exit, the new build is not started.
    if [ "${SB_NO_RESTART:-}" = "1" ]; then
        echo "=== Launcher restart skipped (SB_NO_RESTART=1) ==="
    else
        echo "=== Restarting the launcher ==="
        LAUNCHER_UID=$(id -u)
        DEST_BIN_RE=$(printf '%s' "$DEST_BIN" | sed 's/\./\\./g')

        # PIDs of this user's instances of the installed launcher, space-separated.
        launcher_pids() {
            pgrep -d ' ' -U "$LAUNCHER_UID" -f "^${DEST_BIN_RE}( |\$)" 2>/dev/null || true
        }

        # Polls every 0.5 s for up to $1 seconds; succeeds once no instance is left.
        wait_launcher_exit() {
            local tries=$(( $1 * 2 ))
            while [ -n "$(launcher_pids)" ]; do
                [ "$tries" -gt 0 ] || return 1
                sleep 0.5
                tries=$((tries - 1))
            done
            return 0
        }

        START_LAUNCHER=true
        RUNNING_PIDS=$(launcher_pids)
        if [ -n "$RUNNING_PIDS" ]; then
            echo "Launcher is running (PID $RUNNING_PIDS) — asking it to quit..."
            # The app is addressed by its path: a copy with the same name or
            # bundle id elsewhere (a build in the repo) must not get the quit.
            QUIT_START=$SECONDS
            osascript -e 'with timeout of 15 seconds' \
                      -e "tell application \"$DEST_APP\" to quit" \
                      -e 'end timeout' >/dev/null 2>&1 || true
            QUIT_LEFT=$(( 15 - (SECONDS - QUIT_START) ))
            [ "$QUIT_LEFT" -ge 1 ] || QUIT_LEFT=1
            if wait_launcher_exit "$QUIT_LEFT"; then
                echo "Launcher quit."
            else
                STILL_PIDS=$(launcher_pids)
                echo "Still running after 15 s — sending SIGTERM to PID $STILL_PIDS"
                for pid in $STILL_PIDS; do
                    kill -TERM "$pid" 2>/dev/null || true
                done
                if wait_launcher_exit 5; then
                    echo "Launcher exited on SIGTERM."
                else
                    echo "WARNING: the launcher (PID $(launcher_pids)) did not exit; the new build is NOT started."
                    echo "  Quit it yourself, then run: open $DEST_APP"
                    START_LAUNCHER=false
                fi
            fi
            if [ "$START_LAUNCHER" = true ]; then
                # Right after the exit LaunchServices may still hold the old
                # instance and answer open with error -600.
                sleep 2
            fi
        else
            echo "Launcher is not running — starting it."
        fi

        if [ "$START_LAUNCHER" = true ]; then
            if open "$DEST_APP" 2>/dev/null; then
                echo "Started: $DEST_APP"
            else
                echo "open failed (the old instance may still be shutting down) — retrying in 3 s..."
                sleep 3
                if open "$DEST_APP"; then
                    echo "Started: $DEST_APP"
                else
                    echo "WARNING: could not start the launcher. Start it yourself: open $DEST_APP"
                fi
            fi
        fi
    fi
    echo "========================================"
else
    echo "To install or update in /Applications:"
    echo "  $0 -i $BUILD_TYPE   # updates binary only if the app is already there; else full .app;"
    echo "  #                     then restarts the launcher (SB_NO_RESTART=1 to skip)"
    echo ""
    echo "Manual full copy (replaces the entire app). Safe once this version has run at least once:"
    echo "  data then lives in ~/Library/Application Support/singbox-launcher. Before that, it wipes"
    echo "  not-yet-migrated data of an older version inside the bundle (Contents/MacOS/bin/):"
    echo "  cp -R \"$(pwd)/$APP_NAME\" /Applications/"
    echo "========================================"
fi

