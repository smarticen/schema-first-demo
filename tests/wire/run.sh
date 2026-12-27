#!/bin/sh
# One generated project, two independently constructed packets and two wire roundtrips.
set -eu
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
root=$(CDPATH='' cd -- "$here/../.." && pwd -P)
sf=${SF_BIN:-sf}
tmp=$(mktemp -d "${TMPDIR:-/tmp}/sf-wire.XXXXXXXX")
tmp=$(CDPATH='' cd -- "$tmp" && pwd -P)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
unset LEAN_PATH LEAN_SRC_PATH LEAN_SYSROOT LEAN_OPTS ELAN_TOOLCHAIN

src="$tmp/interop"
app="$tmp/app"
lean="$tmp/lean"
"$sf" new "$src" --schema-only --target fullstack --module example.com/interop
mkdir -p "$src/proto/api/wire/v1"
cp "$root/proto/testdata/wire/v1/wire.proto" "$src/proto/api/wire/v1/"
"$sf" generate --dir "$src" --out "$app"
mkdir -p "$lean/SfCore"
"$sf" prove --dir "$src" --generated "$app" --out "$lean/Application.lean"
mkdir -p "$app/cmd/peer"
cp "$here/peer.go.tmpl" "$app/cmd/peer/main.go"
cp "$here/peer.mjs" "$app/web/"
(cd "$app" && go build -o "$tmp/peer" ./cmd/peer)
cd "$tmp"
./peer seed
node "$app/web/peer.mjs" exchange
./peer exchange
node "$app/web/peer.mjs" check

# Only the fixed names and numeric observations enter the Lean program.
export LC_ALL=C
printf 'import Application\nopen SfCore Application\nnamespace Observed\n' > "$lean/Observed.lean"
for name in esRead goEcho goRead esEcho goExpanded esExpanded; do
  row=$(cat "$name")
  case "$row" in ''|*[!0-9,-]*) echo "Invalid observation $name" >&2; exit 1 ;; esac
  printf 'def %s : List Int := [%s]\n' "$name" "$row"
done >> "$lean/Observed.lean"
cat "$here/observed.lean.tmpl" >> "$lean/Observed.lean"

# Compile exactly this run's certificate against fresh sources and the pinned toolchain.
(cd "$root/formal/lean" && cp lakefile.lean lake-manifest.json lean-toolchain SfCore.lean "$lean/" &&
  cp SfCore/*.lean "$lean/SfCore/")
cd "$lean"
lake build
lake env lean -o .lake/build/lib/lean/Application.olean Application.lean
lake env lean Observed.lean
echo "Go ↔ Protobuf-ES passed roundtrips, expanded samples and malformed wire checks. Lean checked Exchange, field contracts and six observations."
