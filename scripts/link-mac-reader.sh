#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
dest="${1:?supply the new Resources directory}"
src="${HEALTHCTL_NATIVE_READER:?supply the staged static reader directory}"
printf '7d4322bd2a7749724879683fc3912cb542f19906c83bcc1a52132556427170b2  %s\n' "$src/eng.traineddata" | shasum -a 256 -c -
mkdir -p "$dest/notices"
cp "$src/eng.traineddata" "$dest/"
cp "$src/notices/"{leptonica-license,tesseract}.txt "$dest/notices/"
clang++ -std=c++17 -fobjc-arc -O2 -target arm64-apple-macos13.0 -I"$src/include" \
  desktop/ReportReader.mm "$src/lib/libtesseract.a" "$src/lib/libleptonica.a" \
  -framework PDFKit -framework Foundation -framework ImageIO -framework CoreGraphics \
  -o "$dest/healthctl-reader"
otool -L "$dest/healthctl-reader" | awk 'NR>1 && $1 !~ "^/(System/Library|usr/lib)/" {exit 1}'
codesign --force --sign - "$dest/healthctl-reader"
