#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

out_dir="${LITE_CLIP_OUT_DIR:-dist/windows-amd64}"
mkdir -p "$out_dir"

# Ensure multi-resolution Windows icon is present before packaging.
if [ ! -f assets/LiteClip.ico ]; then
  go run ./scripts/gen-icon
fi

task_dir="$(mktemp -d "$out_dir/.lite-clip-build.XXXXXX")"
trap 'rm -rf "$task_dir"' EXIT

GOFLAGS="-tags=mygo_nowebview -gcflags=all=-l" CGO_ENABLED=0 \
  go tool mygo build -platform windows/amd64 -skip-installer -o "$task_dir"

app_dir="$task_dir/windows-amd64"
while IFS= read -r entry; do
  [ -z "$entry" ] && continue
  [ "$entry" = "LiteClip.exe" ] && continue
  mkdir -p "$out_dir/$(dirname "$entry")"
  mv -f "$app_dir/$entry" "$out_dir/$entry"
done < "$app_dir/.mygo-files"
mv -f "$app_dir/.mygo-files" "$out_dir/.mygo-files"
mv -f "$app_dir/LiteClip.exe" "$out_dir/LiteClip.exe"

echo "Built $out_dir/LiteClip.exe"
ls -lh "$out_dir/LiteClip.exe"
