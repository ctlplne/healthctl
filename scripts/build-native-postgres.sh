#!/bin/bash
# Offline, isolated build for the Mac desktop preview. Fetch the named
# PostgreSQL source archive and review provenance before running this.
set -euo pipefail
cd "$(dirname "$0")/.."
root="$PWD/build/v1"
version=16.16
archive="postgresql-$version.tar.bz2"
digest=9d5cd8633043b75740d5d59749c6b7365e6aeb53c47098b1a5e80bb18f87881a
cd "$root/pg-source"
printf '%s  %s\n' "$digest" "$archive" | shasum -a 256 -c -
[[ "$(uname -s)" == Darwin && "$(uname -m)" == arm64 ]]
work="$(mktemp -d "$root/pg-source/verified-XXXXXXXX")"
tar -xjf "$archive" -C "$work"
cd "$work/postgresql-$version"
# Never write into a system prefix. Avoid compiled-in HOME paths and
# machine-specific libraries. The executables locate share/ relative to bin/.
export MACOSX_DEPLOYMENT_TARGET=13.0
export CFLAGS="-O2 -ffile-prefix-map=$work=."
./configure --prefix=/opt/healthctl/pgsql --without-icu --without-readline --disable-nls --without-llvm
make -j3
make install DESTDIR="$work/stage"
mv "$work/stage/opt/healthctl/pgsql" "$work/installed"
mkdir -p "$work/installed/notices"
cp COPYRIGHT "$work/installed/notices/PostgreSQL.txt"
bash "$root/../../scripts/stage-postgres.sh" "$work/installed" "$work/runtime"
printf 'Built %s\n' "$work/runtime"
