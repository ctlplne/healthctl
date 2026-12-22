#!/bin/bash
# Build from operator-staged sources only. No installation outside this tree.
set -euo pipefail
cd "$(dirname "$0")/.."
test "$(uname -s)/$(uname -m)" = Darwin/arm64
staged="${1:?supply the directory containing the approved OCR archives and English data}"
staged="$(cd "$staged" && pwd -P)"
(cd "$staged" && shasum -a 256 -c - <<'HASHES'
c73363397f96eb1295602bf44d708a994ad42046c791bf03ea0505d829bdb6a7  lept.tar.gz
9218e62793116d42a9f6d14cd9348518b27f382096eea3d0f2d1a24616bb5884  tess.tar.gz
7d4322bd2a7749724879683fc3912cb542f19906c83bcc1a52132556427170b2  eng.traineddata
HASHES
)
mkdir -p build/v1/reader
root=$(mktemp -d "$PWD/build/v1/reader/approved-XXXXXXXX")
echo "$root"
tar -xzf "$staged/lept.tar.gz" -C "$root"
tar -xzf "$staged/tess.tar.gz" -C "$root"
out="$root/static"
export CFLAGS="-ffile-prefix-map=$root=."
export CXXFLAGS="$CFLAGS -DTESSERACT_DISABLE_DEBUG_FONTS"
declare -a common=(-DCMAKE_INSTALL_PREFIX="$out" -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF -DCMAKE_OSX_DEPLOYMENT_TARGET=13.0)
# Image decoding and PNG rendering use macOS frameworks. No optional codecs,
# network clients, OCR training programs or unbundled runtime libraries.
cmake -S "$root/leptonica-1.87.0" -B "$root/lept" "${common[@]}" \
  -DENABLE_ZLIB=OFF -DENABLE_PNG=OFF -DENABLE_JPEG=OFF -DENABLE_GIF=OFF \
  -DENABLE_TIFF=OFF -DENABLE_WEBP=OFF -DENABLE_OPENJPEG=OFF -DBUILD_PROG=OFF
cmake --build "$root/lept" --target install -j 4
cmake -S "$root/tesseract-5.5.3" -B "$root/tess" "${common[@]}" \
  -DCMAKE_PREFIX_PATH="$out" -DDISABLE_ARCHIVE=ON -DDISABLE_CURL=ON -DDISABLE_TIFF=ON \
  -DGRAPHICS_DISABLED=ON -DDISABLED_LEGACY_ENGINE=ON -DENABLE_NATIVE=OFF \
  -DENABLE_CCACHE=OFF -DBUILD_TRAINING_TOOLS=OFF -DINSTALL_CONFIGS=OFF
cmake --build "$root/tess" --target install -j 4
mkdir -p "$out/notices"
cp "$staged/eng.traineddata" "$out/"
cp "$root/leptonica-1.87.0/leptonica-license.txt" "$out/notices/"
cp "$root/tesseract-5.5.3/LICENSE" "$out/notices/tesseract.txt"
echo "HEALTHCTL_NATIVE_READER=$out"
