#!/bin/bash
# Developer preview only. Uses already staged assets, no models, registry,
# desktop engine, package manager or developer keys at runtime.
set -euo pipefail
cd "$(dirname "$0")/.."
test "$(uname -m)" = arm64
test "$(uname)" = Darwin
pg="${HEALTHCTL_NATIVE_PG:?point to the staged native PostgreSQL 16.16 runtime}"
[[ "$("$pg/bin/postgres" --version)" = 'postgres (PostgreSQL) 16.16' ]]
root="$PWD/build/v1/native"
mkdir -p "$root"
tmp="$(mktemp -d "$root/preview-XXXXXXXX")"
app="$tmp/disk/healthctl.app"
res="$app/Contents/Resources"
bin="$app/Contents/MacOS"
mkdir -p "$res/notices" "$bin"
cp desktop/Info.plist "$app/Contents/"
/usr/libexec/PlistBuddy -c 'Set :CFBundleIdentifier org.ctlplne.healthctl.nativepreview' "$app/Contents/Info.plist"
cp LICENSE THIRD_PARTY_NOTICES.md docs/use-notice.md internal/clinical/preview.txt "$res/"
printf '%s\n' "Model-free native development build" > "$res/model-free"
git diff --quiet HEAD -- && [[ -z "$(git ls-files --others --exclude-standard -- cmd internal evaluation web desktop scripts)" ]] || { echo "Build a clean tracked revision." >&2; exit 1; }
revision=$(git rev-parse HEAD)
printf '%s\n' "$revision" > "$res/revision"
cp -R "$pg" "$res/pgsql"
bash scripts/link-mac-reader.sh "$res"
(cd web && npm run build)
cp -R web/dist "$res/ui"
for package in @fontsource/geist @fontsource/instrument-serif lucide-react react react-dom scheduler; do
  cp "web/node_modules/$package/LICENSE" "$res/notices/${package##*/}.txt"
done
for name in healthctl healthctl-local; do
  CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-s -w -X github.com/ctlplne/healthctl/internal/buildinfo.revision=$revision -X github.com/ctlplne/healthctl/internal/documents.bundledReader=mac" -o "$res/$name" "./cmd/$name"
  sh scripts/go-notices.sh "$res/notices/$name-go" "$res/$name"
  codesign --force --sign - "$res/$name"
done
swiftc -O -target arm64-apple-macos13.0 -module-cache-path "$root/swift-cache" desktop/Launcher.swift -o "$bin/healthctl"
python3 scripts/native_inventory.py "$res"
codesign --force --sign - "$app"
codesign --verify --strict --deep "$app"
ln -s /Applications "$tmp/disk/Applications"
for delay in 1 2 4 8; do
  if hdiutil create -fs HFS+ -volname healthctl -srcfolder "$tmp/disk" -format UDZO "$tmp/package.dmg";then break;fi
  sleep "$delay"
done
hdiutil verify "$tmp/package.dmg"
cp "$tmp/package.dmg" "$root/healthctl-arm64-native-preview.dmg"
shasum -a 256 "$root/healthctl-arm64-native-preview.dmg"
