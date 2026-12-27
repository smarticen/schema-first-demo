#!/bin/sh
# Verify the pipeline, two typed mailboxes and one standalone operator in both generated apps.
set -eu
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
root=$(CDPATH='' cd -- "$here/../../.." && pwd -P)
sf=${SF_BIN:-sf}
tmp=$(mktemp -d "${TMPDIR:-/tmp}/sf-semantics.XXXXXXXX")
tmp=$(CDPATH='' cd -- "$tmp" && pwd -P)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
unset LEAN_PATH LEAN_SRC_PATH LEAN_SYSROOT LEAN_OPTS ELAN_TOOLCHAIN

for target in go typescript; do
  src="$tmp/$target/invoice"
  out="$tmp/$target/app"
  proof="$tmp/$target/Application.lean"
  mkdir -p "$tmp/$target"
  if [ "$target" = go ]; then
    "$sf" new "$src" --schema-only --target go --module example.com/trace
  else
    "$sf" new "$src" --schema-only --target typescript
    mkdir -p "$src/web/server"
    cp -R "$here/node/." "$src/web/server/"
  fi
  mkdir -p "$src/proto/api/invoice/v1"
  cp "$here/invoice.proto.tmpl" "$src/proto/api/invoice/v1/invoice.proto"
  "$sf" generate --dir "$src" --out "$out"
  "$sf" prove --dir "$src" --generated "$out" --require-pipeline --out "$proof"
  # Only provenance (target language and descriptor digest) may differ.
  case "$target" in
    go) language=1 ;;
    typescript) language=4 ;;
  esac
  grep -Fxq "def language : Nat := $language" "$proof"
  # Compare all semantic terms. Each original byte string was checked by Lean.
  sed -n '/^import SfCore/,$p' "$proof" | awk '
    /^def rawInput :/ { skip = 1 }
    /^def roots :/ { skip = 0 }
    !skip' | sed "/^def language : Nat := $language\$/d" > "$tmp/$target/terms"
  test -s "$tmp/$target/terms"

  export SF_TRACE_FILE="$tmp/$target.json"
  if [ "$target" = go ]; then
    cp "$here/trace_test.go.tmpl" "$out/internal/biz/trace_test.go"
    (cd "$out" && go test -count=1 -timeout=30s -run '^TestInvoice(Trace|Mailboxes|Operator)$' -v ./internal/biz)
  else
    cp "$here/trace.test.mjs" "$out/web/"
    (cd "$out/web" && node --test trace.test.mjs)
  fi
  test -s "$SF_TRACE_FILE"
done
cmp "$tmp/go/terms" "$tmp/typescript/terms"

# The paired command also covers a Go-only backend and a model with no RPCs.
# Its server list is empty, so the pipeline and workers supply the evidence.
"$sf" prove --dir "$tmp/go/invoice" --generated "$tmp/go/app" --peer "$tmp/typescript/app" \
  --require-pipeline --out "$tmp/Paired.lean"

# Rebuild from source, never loading cached local project artifacts. Instantiate
# the general trace theorems using the certificate emitted by sf prove.
lean="$tmp/lean"
mkdir -p "$lean/SfCore"
(cd "$root/formal/lean" && cp lakefile.lean lake-manifest.json lean-toolchain SfCore.lean "$lean/" &&
  cp SfCore/*.lean "$lean/SfCore/")
cp "$tmp/go/Application.lean" "$lean/"
node "$here/observations.mjs" "$tmp/go.json" "$tmp/typescript.json" > "$lean/Observed.lean"
cat "$here/obligations.lean.tmpl" >> "$lean/Observed.lean"
(
  cd "$lean"
  lake build
  sh "$root/formal/check-export.sh" "$lean" --observed
)
echo "Go and Node passed the operator and actor tests. Lean checked their bindings and the per-request pipeline agreement."
