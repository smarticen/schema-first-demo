#!/bin/sh
# Replay local theorems plus one generated application using the checkers
# bundled with the pinned Lean toolchain. Run from the repository root.
set -eu
work=$(mktemp -d "${TMPDIR:-/tmp}/sf-replay.XXXXXXXX")
work=$(cd "$work" && pwd -P)
trap 'rm -rf "$work"' EXIT
sf=${SF_BIN:-./bin/sf.exe}
# Resolve the generated module from this run and the library built by Lake.
unset LEAN_PATH LEAN_SRC_PATH LEAN_SYSROOT LEAN_OPTS ELAN_TOOLCHAIN
buf build --config tests/buf.architecture.yaml --as-file-descriptor-set \
  --path proto/testdata/pipeline/v1/pipeline.proto --path proto/testdata/behavior/v1/behavior.proto \
  -o "$work/pipeline.binpb"
"$sf" prove --descriptor-set "$work/pipeline.binpb" --file-to-generate pipeline/v1/pipeline.proto \
  --file-to-generate behavior/v1/behavior.proto --require-pipeline \
  --refinement formal/lean/tests/Job.lean --traces formal/lean/tests/job-traces.json \
  --evidence-out "$work/evidence"
cd formal/lean
lake build
lake env lean tests/Behavior.lean
lake env lean tests/BehaviorTrace.lean
lake env lean tests/ProtoCodec.lean
lake env lean tests/Partition.lean
lake env lean tests/ReadHTTP.lean
lake env lean tests/ReadWire.lean
lake env leanchecker -v SfCore
sh ../check-export.sh "$work/evidence" --job
