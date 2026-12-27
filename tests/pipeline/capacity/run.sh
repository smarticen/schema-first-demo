#!/bin/sh
# Check the same CLI-created, Lean-verified model against both generated runtimes.
set -eu
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
sf=${SF_BIN:-sf}
tmp=$(mktemp -d "${TMPDIR:-/tmp}/sf-capacity.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
src="$tmp/flow"
"$sf" new "$src" --target go --module example.com/flow --schema-only
"$sf" add pipeline frames --dir "$src" --stages decode:2,gray:4,collect:1 --capacity 32

for target in go typescript; do
  if [ "$target" = typescript ]; then
    printf 'name: flow\ntarget: typescript\ndb: none\n' > "$src/sf.yaml"
    mkdir -p "$src/web/server/cells"
    cp "$here/frames.v1.FramesCollectService.ts" "$src/web/server/cells/"
  fi
  proof="$tmp/$target.lean"
  out="$tmp/app-$target"
  "$sf" generate --dir "$src" --out "$out"
  "$sf" prove --dir "$src" --generated "$out" --require-pipeline --out "$proof"
  grep -F 'theorem chain0Budget : FlatPipeline.budget chain0.stages = 103 :=' "$proof"
  if [ "$target" = go ]; then
    cp "$here/capacity_test.go.tmpl" "$out/internal/biz/capacity_test.go"
    (cd "$out" && go test -count=10 -v -run '^TestCertifiedCapacity$' ./internal/biz)
  else
    cp "$here/capacity.mjs" "$out/web"
    (cd "$out/web" && node capacity.mjs)
  fi
done
# Target and descriptor provenance differ. The proved graph, chain and
# obligations must match byte-for-byte across languages.
for target in go typescript; do
  case "$target" in
    go) language=1 ;;
    typescript) language=4 ;;
  esac
  grep -Fxq "def language : Nat := $language" "$tmp/$target.lean"
  # Compare all semantic terms. Each original byte string was checked by Lean.
  sed -n '/^import SfCore/,$p' "$tmp/$target.lean" | awk '
    /^def rawInput :/ { skip = 1 }
    /^def roots :/ { skip = 0 }
    !skip' | sed "/^def language : Nat := $language\$/d" > "$tmp/$target.terms"
done
cmp "$tmp/go.terms" "$tmp/typescript.terms"
