#!/bin/sh
set -eu

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
sf=${SF_BIN:-sf}
case "$sf" in
  /*) ;;
  */*) sf="$PWD/$sf" ;;
esac
if ! command -v "$sf" >/dev/null 2>&1; then
  echo "找不到 sf，请将 SF_BIN 指向已构建的 sf 可执行文件。" >&2
  exit 1
fi
case "${1:-both}" in
  both) targets="go typescript"; expected=6 ;;
  go|typescript) targets=$1; expected=3 ;;
  *) echo "用法: $0 [go|typescript]" >&2; exit 2 ;;
esac
export PIPELINE_PASSES="${PIPELINE_PASSES:-6}"
export PIPELINE_ROUNDS="${PIPELINE_ROUNDS:-8}"
for n in "$PIPELINE_PASSES" "$PIPELINE_ROUNDS"; do
  case "$n" in *[!0-9]*) echo "PIPELINE_PASSES、PIPELINE_ROUNDS 须为非负整数。" >&2; exit 2 ;; esac
done
if [ "$PIPELINE_ROUNDS" -lt 1 ]; then echo "至少需要一轮测试。" >&2; exit 2; fi
echo "Convolution passes=$PIPELINE_PASSES, measured rounds=$PIPELINE_ROUNDS"

tmp=$(mktemp -d "${TMPDIR:-/tmp}/sf-pipeline.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

for target in $targets; do
  src="$tmp/source-$target"
  out="$tmp/app-$target"
  log="$tmp/$target.log"
  mkdir -p "$src/proto/api/pipeline/v1"
  cp "$here/../../proto/sf/arch/v2/examples/pipeline.proto" "$src/proto/api/pipeline/v1/"
  printf 'name: resident\ntarget: %s\ndb: none\n' "$target" >"$src/sf.yaml"
  if [ "$target" = go ]; then
    echo "go_module: example.com/resident" >>"$src/sf.yaml"
  else
    mkdir -p "$src/web"
    cp -R "$here/node/server" "$src/web/"
  fi

  "$sf" generate --dir "$src" --out "$out"
  if [ "$target" = go ]; then
    mkdir -p "$out/internal/resident"
    cp "$here/go/resident_test.go.tmpl" "$out/internal/resident/resident_test.go"
    (cd "$out" && go test -p 1 -count=1 -timeout=6m -v ./internal/biz ./internal/resident) >"$log" 2>&1 ||
      { cat "$log" >&2; exit 1; }
  else
    (cd "$out/web" && node --test .build/server/gen/cell_contract.test.js && node .build/server/resident.js) >"$log" 2>&1 ||
      { cat "$log" >&2; exit 1; }
  fi
  cat "$log"
done

# Compare workload and output, never gate on relative speed.
awk -v expected="$expected" '
  /^resident / {
    key = $4 " " $5 " " $6 " " $7
    if (count++ == 0) reference = key
    if (key != reference) failed = 1
  }
  END {
    if (failed || count != expected) {
      print "unexpected result count or mismatched workload/checksum" > "/dev/stderr"
      exit 1
    }
  }' "$tmp"/*.log
