#!/usr/bin/env bash
# Compare the same emitted API profile, including the CLI's embedded options.
set -euo pipefail
base=${1:?base revision}
out=$(mktemp -d)
mkdir "$out/source"
git archive "$base" | tar x -C "$out/source"
for version in base current; do
  src=$PWD
  if [[ $version == base ]]; then src="$out/source"; fi
  (cd "$src" && go build -buildvcs=false -o "$out/$version-sf" ./cmd/sf)
  for preset in api-only review-worker; do
    "$out/$version-sf" new "$out/$version/$preset" --template "$preset" --module example.org/compat
    dir="$out/$version/$preset"
    if [[ $preset == api-only ]]; then
      dir="$dir/schema"
      if [[ ! -e $dir/buf.lock ]]; then cp templates/modules/base/schema/buf.lock "$dir/"; fi
    fi
    if [[ $version == base ]]; then
      (cd "$dir" && buf build -o "$out/$preset.binpb")
    else
      (cd "$dir" && buf lint && buf build -o "$out/current.binpb" && buf breaking "$out/current.binpb" --exclude-imports --against "$out/$preset.binpb")
    fi
  done
done
