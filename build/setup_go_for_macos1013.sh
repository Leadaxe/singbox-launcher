#!/usr/bin/env bash
# setup_go_for_macos1013.sh — Go toolchain for the Intel legacy build of the
# launcher (minimum macOS 10.13), the same recipe sing-box upstream uses for
# its darwin-amd64-legacy-macos-10.13 core (.github/setup_go_for_macos1013.sh
# of the fork).
#
# Stock Go 1.26 needs macOS 12: crypto/x509 binds SecTrustCopyCertificateChain
# (macOS 12+) and the linker stamps macOS 12 as the minimum. SagerNet's Go
# fork reverts the three commits that did it:
#   33d3f603c1 cmd/link/internal/ld: use 12.0.0 OS/SDK versions for macOS linking
#   937368f84e crypto/x509: change how we retrieve chains on darwin
#   d90a57ffe8 cmd/link/internal/ld: unify OS/SDK versions for macOS linking
# The patches only apply to Go 1.26.x — bump VERSION and PATCH_COMMITS
# together with the fork (https://github.com/SagerNet/go/commits/release-branch.go1.26/).
#
# No rebuild of the toolchain is needed: the launcher builds with
# CGO_ENABLED=1, the external linker stamps the minimum from
# -mmacosx-version-min, and the stdlib is compiled from the patched sources.
#
# Usage: build/setup_go_for_macos1013.sh [dest]   (default: $HOME/go/go_osx)
# Then: GOROOT=<dest> PATH=<dest>/bin:$PATH ./build/build_darwin.sh legacy

set -euo pipefail

VERSION="1.26.11"
PATCH_COMMITS=(
  "f080b0c6346eb690c0dc82497b35925f385b35ac"
  "2d9c12887c342fb9051d231aa5388743cb7e9cb6"
  "367663849c656612fc3c8875ef6e7f6b0c93dbd0"
)
DEST="${1:-$HOME/go/go_osx}"

case "$(uname -m)" in
  arm64)  HOST_ARCH=arm64 ;;
  x86_64) HOST_ARCH=amd64 ;;
  *) echo "setup_go_for_macos1013: unsupported host $(uname -m)" >&2; exit 1 ;;
esac

CURL_ARGS=(-fL --silent --show-error)
if [[ -n "${GITHUB_TOKEN:-}" ]]; then
  CURL_ARGS+=(-H "Authorization: Bearer ${GITHUB_TOKEN}")
fi

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
curl -fL --silent --show-error -o "$work/go.tar.gz" "https://dl.google.com/go/go${VERSION}.darwin-${HOST_ARCH}.tar.gz"
tar -xzf "$work/go.tar.gz" -C "$work"
for c in "${PATCH_COMMITS[@]}"; do
  curl "${CURL_ARGS[@]}" "https://github.com/SagerNet/go/commit/${c}.diff" | (cd "$work/go" && patch --silent -p 1)
done

rm -rf "$DEST"
mkdir -p "$(dirname "$DEST")"
mv "$work/go" "$DEST"
echo "Patched Go ${VERSION} for macOS 10.13 in $DEST"
