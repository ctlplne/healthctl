#!/bin/bash
# Relocate the PostgreSQL tools and retain only their runtime files.
set -euo pipefail
src="${1:?supply the verified installation folder}"
dest="${2:?supply a new runtime directory}"
mkdir "$dest"
mkdir -p "$dest"/{bin,lib,notices}
cp "$src"/notices/PostgreSQL.txt "$dest/notices/"
cp -R "$src/share" "$dest/"
# PostgreSQL flattens lib/postgresql when the configured prefix already
# contains "pgsql". Preserve the resulting relative layout for relocation.
modules=lib
if [[ -d "$src/lib/postgresql" ]]; then
  modules=lib/postgresql
  mkdir "$dest/$modules"
fi
test -f "$src/$modules/plpgsql.dylib"
for module in "$src/$modules"/*.dylib; do
  case "${module##*/}" in libpq.*|libpgtypes.*|libecpg*.*) continue;; esac
  cp "$module" "$dest/$modules/"
done
cp "$src"/lib/libpq.5.dylib "$dest/lib/"
cp "$src"/bin/{initdb,postgres,pg_ctl,psql,pg_dump,pg_restore,createdb} "$dest/bin/"
cd "$dest"
install_name_tool -id @loader_path/libpq.5.dylib lib/libpq.5.dylib
paths=("$modules"/*.dylib bin/*)
if [[ "$modules" != lib ]]; then paths+=(lib/libpq.5.dylib); fi
for path in "${paths[@]}"; do
  relative=@loader_path/../lib/libpq.5.dylib
  if [[ "$path" == lib/postgresql/* ]]; then relative=@loader_path/../libpq.5.dylib; fi
  linked=$(otool -L "$path" | awk '/^[[:space:]]+\/.*\/libpq.5.dylib / {print $1}')
  if [[ -n "$linked" ]]; then
    install_name_tool -change "$linked" "$relative" "$path"
  fi
  if otool -L "$path" | grep -E '[[:space:]]/(opt|Users|private|usr/local)/'; then
    echo "Non-system linkage in $path" >&2
    exit 1
  fi
  codesign --force --sign - "$path"
done
for p in bin/*;do "$p" --version;done
