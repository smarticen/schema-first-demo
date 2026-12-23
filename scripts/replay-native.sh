#!/usr/bin/env bash
set -euo pipefail
out=$(mktemp -d)
go build -o "$out/sf" ./cmd/sf
"$out/sf" new "$out/review" --template go-review --module example.com/audit
cd "$out/review"
sha256sum business.go review_test.go >"$out/manual"
probe(){
  "$out/sf" verify | tee "$out/output"
  grep -F "$1" "$out/output"
  if [[ -n ${TEMPORAL_ADDRESS:-} ]]; then grep 'Temporal service run=' "$out/output"; fi
  sha256sum -c "$out/manual"
  if [[ -f "$out/previous" ]]; then ! cmp -s workloads.gen.go "$out/previous" || exit 1; fi
  cp workloads.gen.go "$out/previous"
  sha256sum workloads.gen.go
}
schema=schema/review/v1/review.proto
probe 'state=approved harness=X-ok actor(A,A,B)=[1 2 1]'
sed -i 's/target: "approved"/target: "rejected"/' "$schema"
probe 'state=rejected harness=X-ok actor(A,A,B)=[1 2 1]'
sed -i 's/"normalize", "stamp"/"stamp", "normalize"/' "$schema"
probe 'state=rejected harness=X-OK actor(A,A,B)=[1 2 1]'
sed -i 's/callback: "double"/callback: "clear"/' "$schema"
probe 'state=rejected harness=X-OK actor(A,A,B)=[1 0 1]'
