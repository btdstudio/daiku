#!/usr/bin/env bash
# Builds an unsigned daiku.app for macOS from the Go desktop app (S-0060).
#
#   scripts/bundle-macos.sh [--measure]
#
# --measure adds the measure build tag. That bundle is for scripts/measure.sh
# and probe.sh only; never ship it.
#
# Output: apps/daiku-desktop/build/macos/daiku.app, with the app and the daiku
# sidecar in Contents/MacOS. No cgo, no signing: the Go linker's ad-hoc
# signature is enough to run it on arm64.
set -euo pipefail

tags=purego,production
case "${1:-}" in
  "") ;;
  --measure) tags=$tags,measure ;;
  *)
    echo "usage: bundle-macos.sh [--measure]" >&2
    exit 2
    ;;
esac
if [ $# -gt 1 ]; then
  echo "usage: bundle-macos.sh [--measure]" >&2
  exit 2
fi

# Build from this module only: a go.work above the repo must not change the build.
export GOWORK=off

root=$(cd "$(dirname "$0")/.." && pwd)
app="$root/apps/daiku-desktop"
bundle="$app/build/macos/daiku.app"
# Assemble in a temp folder, so a failed build leaves the last bundle in place.
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
out="$stage/daiku.app"

cd "$app"
[ -d node_modules ] || npm ci
npm run build

cd "$root"
mkdir -p "$out/Contents/MacOS" "$out/Contents/Resources"

CGO_ENABLED=0 go build -tags "$tags" -o "$out/Contents/MacOS/daiku-desktop" ./apps/daiku-desktop
CGO_ENABLED=0 go build -o "$out/Contents/MacOS/daiku" ./apps/daiku

cp "$app/src-tauri/icons/icon.icns" "$out/Contents/Resources/icon.icns"

cat >"$out/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>
  <string>daiku</string>
  <key>CFBundleDisplayName</key>
  <string>daiku</string>
  <key>CFBundleIdentifier</key>
  <string>com.btdstudio.daiku</string>
  <key>CFBundleExecutable</key>
  <string>daiku-desktop</string>
  <key>CFBundleIconFile</key>
  <string>icon.icns</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>0.1.0</string>
  <key>CFBundleVersion</key>
  <string>0.1.0</string>
  <key>LSMinimumSystemVersion</key>
  <string>13.3</string>
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
PLIST

plutil -lint "$out/Contents/Info.plist" >/dev/null
rm -rf "$bundle"
mkdir -p "$(dirname "$bundle")"
mv "$out" "$bundle"
echo "$bundle"
