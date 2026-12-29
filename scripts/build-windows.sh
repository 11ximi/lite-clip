#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# Ensure multi-resolution Windows icon is present before packaging.
if [ ! -f assets/LiteClip.ico ]; then
  go run ./scripts/gen-icon
fi

go run ./tools/ci build windows/amd64

version="$(go run ./tools/ci version)"
echo "Built dist/windows-amd64/LiteClip.exe"
echo "Release artifacts in dist/release:"
ls -1 dist/release
echo "Installer: dist/release/lite-clip-setup-${version}-amd64.exe"
