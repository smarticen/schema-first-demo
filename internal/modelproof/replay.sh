#!/bin/sh
# Run only on a trusted export. No application build or existing .olean is used.
set -eu
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
unset LEAN_PATH LEAN_SRC_PATH LEAN_SYSROOT LEAN_OPTS ELAN_TOOLCHAIN
tmp=$(mktemp -d "${TMPDIR:-/tmp}/sf-evidence.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
cd "$here"
mkdir "$tmp/SfCore"
cp lean-toolchain lakefile.lean lake-manifest.json SfCore.lean Application.lean Obligations.lean descriptor.binpb reference.binpb entries.json "$tmp/"
cp SfCore/*.lean "$tmp/SfCore/"
if @SF_REFINEMENT@; then
  cp Implementation.lean RefinementCheck.lean "$tmp/"
fi
if @SF_DECISIONS@; then
  cp Rules.lean RuleCheck.lean Code.lean Decisions.lean DecisionCheck.lean business-source.json "$tmp/"
fi
if @SF_TRACES@; then
  cp behavior-traces.json "$tmp/"
fi
for file in go.json go-runtime.txt client.json node.json client-wire.json node-wire.json; do
  if [ -f "$file" ]; then cp "$file" "$tmp/"; fi
done
cd "$tmp"
lake build
check() {
  if ! lake env lean "$@" >audit.log 2>&1; then
    cat audit.log >&2
    exit 1
  fi
  cat audit.log
  grep -q '^SfCore checked ' audit.log || {
    echo "Missing axiom audit" >&2
    exit 1
  }
}
check -o .lake/build/lib/lean/Application.olean Application.lean
check --run Obligations.lean
grep -Fxq '@SF_AUDIT@' audit.log || {
  echo "Missing input and probe audit" >&2
  exit 1
}
if @SF_REFINEMENT@; then
  lake env lean -o .lake/build/lib/lean/Implementation.olean Implementation.lean
  check RefinementCheck.lean
  echo "Verified all declared behavior refinements."
fi
if @SF_DECISIONS@; then
  lake env lean -o .lake/build/lib/lean/Rules.olean Rules.lean
  check -o .lake/build/lib/lean/RuleCheck.olean RuleCheck.lean
  check -o .lake/build/lib/lean/Code.olean Code.lean
  lake env lean -o .lake/build/lib/lean/Decisions.olean Decisions.lean
  check --run DecisionCheck.lean
  grep -Fxq 'Checked business source snapshot.' audit.log || exit 1
  echo "Verified all declared decision functions."
fi
