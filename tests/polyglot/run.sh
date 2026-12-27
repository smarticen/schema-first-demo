#!/bin/sh
# Both projects use identical input files, including sf.yaml. Only the CLI target differs.
set -eu
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
root=$(CDPATH='' cd -- "$here/../.." && pwd -P)
sf=${SF_BIN:-sf}
tmp=$(mktemp -d "${TMPDIR:-/tmp}/sf-polyglot.XXXXXXXX")
tmp=$(CDPATH='' cd -- "$tmp" && pwd -P)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
unset LEAN_PATH LEAN_SRC_PATH LEAN_SYSROOT LEAN_OPTS ELAN_TOOLCHAIN

src="$tmp/inventory"
"$sf" new "$src" --schema-only --target fullstack --module example.com/inventory \
  --resource stock_item --fields "label:string,available:bool,count:int64,release_date:timestamp"
"$sf" add pipeline frames --dir "$src" --stages decode:2,gray:4,collect:1 --capacity 32
# Add real AIP-required and scalar validation rules to the generated starter.
stock="$src/proto/api/stock_item/v1/stock_item.proto"
sed -e 's/string label = 2 \[/string label = 2 [(google.api.field_behavior) = REQUIRED, /' \
    -e 's/int64 count = 4 \[/int64 count = 4 [(buf.validate.field).int64.gte = 0, /' \
    "$stock" > "$tmp/stock.proto"
grep -Fq 'label = 2 [(google.api.field_behavior) = REQUIRED' "$tmp/stock.proto"
grep -Fq 'count = 4 [(buf.validate.field).int64.gte = 0' "$tmp/stock.proto"
mv "$tmp/stock.proto" "$stock"

lean="$tmp/lean"
mkdir -p "$lean/SfCore"
(cd "$root/formal/lean" && cp lakefile.lean lake-manifest.json lean-toolchain SfCore.lean "$lean/" &&
  cp SfCore/*.lean "$lean/SfCore/")
(cd "$lean" && lake build)

# Both modules normally declare the Application namespace. Rename only that
# namespace, retaining every literal, proof, provenance line and axiom audit.
observe() {
  project=$1
  module=$2
  target=$3
  app="$tmp/$project"
  cert="$tmp/$project.lean"
  "$sf" generate --dir "$src" --target "$target" --out "$app"
  "$sf" prove --dir "$src" --target "$target" --generated "$app" --require-pipeline --out "$cert"
  sed -e "s/^namespace Application$/namespace $module/" -e "s/^end Application$/end $module/" \
    "$cert" > "$lean/$module.lean"
  (cd "$lean" && lake env lean -o ".lake/build/lib/lean/$module.olean" "$module.lean")
}

cp "$src/sf.yaml" "$tmp/initial.yaml"
observe fullstack GoApp fullstack
observe typescript NodeApp typescript
cmp "$src/sf.yaml" "$tmp/initial.yaml"
grep -qx 'target: fullstack' "$tmp/fullstack/sf.yaml"
grep -qx 'target: typescript' "$tmp/typescript/sf.yaml"
(cd "$lean" && lake env lean "$here/Compare.lean")
echo 'Go, TypeScript SDK and Node agree on the inventory schema, RPCs, errors and pipeline.'

# The portable CLI takes one source snapshot for both applications. The
# earlier comparison used two independent compilations of that snapshot.
pair="$tmp/pair"
mkdir "$pair"
"$sf" prove --dir "$src" --target typescript --generated "$tmp/typescript" --peer "$tmp/fullstack" \
  --require-bindings --require-pipeline --out "$pair/Application.lean" --evidence-out "$tmp/evidence"
cmp "$pair/Application.lean" "$tmp/evidence/Application.lean"
(
  # Start with the exported sources alone. Reuse this build only for the
  # raw-input cases, independently of the kernel replays below.
  cd "$tmp/evidence"
  if [ -e .lake ]; then echo 'Evidence export contains Lake build state' >&2; exit 1; fi
  lake build
  lake env lean -o .lake/build/lib/lean/Application.olean Application.lean
  lake env lean -o .lake/build/lib/lean/Obligations.olean --run Obligations.lean > "$tmp/replay.log" ||
    { cat "$tmp/replay.log" >&2; exit 1; }
  grep -Fx 'Checked original Protobuf bytes and 3 raw probe report(s).' "$tmp/replay.log" ||
    { cat "$tmp/replay.log" >&2; exit 1; }
  node "$here/evidence.mjs"
  lake env lean "$here/Rejections.lean"
)
(cd "$lean" && sh "$root/formal/check-export.sh" "$pair" --paired)
"$sf" prove --dir "$src" --target typescript --generated "$tmp/typescript" --peer "$tmp/fullstack" \
  --require-bindings --require-pipeline --check "$pair/Application.lean"

# Exercise both real servers and both generated browser SDKs, then use the
# linked Go message types to replay each SDK's binary write independently.
(cd "$tmp/fullstack" && go build -mod=readonly -o "$tmp/server" ./cmd/server &&
  go build -mod=readonly -o "$tmp/client" "$here/testdata/client.go")
node "$here/cross.mjs" "$tmp"

# Negative control: a legitimate application with the same wire schema,
# routes, method names and types but a different error contract. Both local
# proofs must still check, and the cross-target response theorem must fail.
errors="$src/proto/api/stock_item/v1/error_reason.proto"
sed 's/err\.stock_item\.not_found/err.stock_item.missing/' "$errors" > "$tmp/changed.proto"
grep -q 'err\.stock_item\.missing' "$tmp/changed.proto"
mv "$tmp/changed.proto" "$errors"
observe changed NodeApp typescript
if (cd "$lean" && lake env lean "$here/Compare.lean") >"$tmp/drift.log" 2>&1; then
  echo "Cross-target proof accepted a changed error contract" >&2
  exit 1
fi
for row in GoApp.backendResponses NodeApp.backendResponses; do
  grep -Fq "$row" "$tmp/drift.log" || { cat "$tmp/drift.log" >&2; exit 1; }
done
echo 'Lean rejected two individually valid applications with different Connect responses.'
if "$sf" prove --dir "$src" --target typescript --generated "$tmp/changed" --peer "$tmp/fullstack" \
    --require-bindings --require-pipeline --check "$pair/Application.lean" >"$tmp/peer.log" 2>&1; then
  echo "Paired proof accepted a generated project with a different source" >&2
  exit 1
fi
grep -Fq -- '--peer: materialized model:' "$tmp/peer.log" || { cat "$tmp/peer.log" >&2; exit 1; }
echo 'The paired CLI rejected a peer built with the previous error contract.'
