#!/bin/bash
# Writes core/core_pins.txt: SHA-256 of the archives of the two pinned cores.
# Run after a change of RequiredCoreVersion or PreviewCoreVersion.
# With --check it writes nothing and fails if the file is behind.
set -euo pipefail
cd "$(dirname "$0")/.."
out=$(mktemp)
trap 'rm -f "$out"' EXIT
for name in RequiredCoreVersion PreviewCoreVersion; do
  version=$(sed -n "s/^const $name = \"\(.*\)\"/\1/p" internal/constants/constants.go)
  [ -n "$version" ] || { echo "no $name" >&2; exit 1; }
  curl -fsSL --retry 3 "https://github.com/Leadaxe/sing-box-lx/releases/download/v$version/SHA256SUMS" | grep '  sing-box-' >> "$out"
done
if [ "${1:-}" = --check ]; then
  diff core/core_pins.txt "$out" && echo "core_pins.txt matches the releases"
else
  cp "$out" core/core_pins.txt
fi
