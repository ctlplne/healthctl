#!/bin/bash
# Use only the outputs named by these two successful local builds. Older
# incomplete directories may coexist with good runtimes under build/v1.
set -euo pipefail
cd "$(dirname "$0")/.."
work="$(mktemp -d "$PWD/build/v1/mac-inputs-XXXXXXXX")"
bash scripts/build-native-postgres.sh | tee "$work/postgres.log"
pg="$(tail -n 1 "$work/postgres.log")"
case "$pg" in
  "Built $PWD/build/v1/pg-source/verified-"*/runtime) ;;
  *) echo "PostgreSQL did not report a completed runtime. Check $work/postgres.log" >&2; exit 1 ;;
esac
HEALTHCTL_NATIVE_PG="${pg#Built }"
test -x "$HEALTHCTL_NATIVE_PG/bin/postgres"
bash scripts/stage-mac-reader.sh build/v1/reader | tee "$work/reader.log"
reader="$(tail -n 1 "$work/reader.log")"
case "$reader" in
  "HEALTHCTL_NATIVE_READER=$PWD/build/v1/reader/approved-"*/static) ;;
  *) echo "The reader did not report a completed build. Check $work/reader.log" >&2; exit 1 ;;
esac
HEALTHCTL_NATIVE_READER="${reader#HEALTHCTL_NATIVE_READER=}"
test -f "$HEALTHCTL_NATIVE_READER/lib/libtesseract.a"
test -f "$HEALTHCTL_NATIVE_READER/lib/libleptonica.a"
export HEALTHCTL_NATIVE_READER HEALTHCTL_NATIVE_PG
exec bash scripts/build-native-mac.sh
