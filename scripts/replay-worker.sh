#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
echo "Source $(git rev-parse HEAD)"
git status --short
go version
node --version
npm --version
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
sf="$tmp/sf"
go build -o "$sf" ./cmd/sf
"$sf" new "$tmp/review" --template review-worker --module example.org/audit
cd "$tmp/review"
npm ci --ignore-scripts --no-fund --no-audit
"$sf" verify
git init -q
git add .
git -c user.name=Replay -c user.email=replay@example.invalid commit -qm baseline
"$sf" verify --check-drift

expect_failure() {
  local pattern=$1
  shift
  if "$@" >"$tmp/output" 2>&1 || ! grep -m1 -F "$pattern" "$tmp/output"; then
    cat "$tmp/output"
    exit 1
  fi
}

# A new untracked output and a staged one both escaped the old git diff.
touch gen/extra.md
expect_failure '?? gen/extra.md' "$sf" verify --check-drift
git add gen/extra.md
expect_failure 'A  gen/extra.md' "$sf" verify --check-drift
git restore --staged --worktree gen/extra.md

schema=schema/review/v1/review.proto
sed 's/review_id = 1/review_id = 10/' "$schema" >"$tmp/changed"
cp "$tmp/changed" "$schema"
expect_failure 'review_id' "$sf" lint --breaking
git restore "$schema"


# Each variant starts at the same commit. Keep business callbacks, probe inputs
# and generator unchanged. Compare native XState behavior, not source text alone.
variant() {
  local label=$1 edit=$2 expected=$3
  echo "=== $label ==="
  git show "HEAD:$schema" | sed "$edit" >"$schema"
  git diff -U0 -- "$schema"
  "$sf" lint --breaking
  "$sf" generate
  git diff --exit-code -- . ':!gen' ":!$schema"
  git diff -U0 -- gen/ts/workloads.ts gen/workloads.md
  if git diff --quiet -- gen/workloads.md; then echo "missing workload docs change"; exit 1; fi
  npm run probe | tee "$tmp/probe"
  grep -Fxq "$expected" "$tmp/probe"
  git restore "$schema"
}

variant transition 's/event: "approve" target: "approved"/event: "approve" target: "rejected"/' 'machine rejected'
variant steps 's/"normalize", "stamp"/"stamp", "normalize"/' 'workflow CHECKED: DEMO'
variant binding 's/callback: "double"/callback: "clear"/' 'actors A=1,0,1 B=1'

# Buf wire checks alone cannot catch invalid workload references.
for bad in 'target: "missing"' 'event: "missing"' 'key_field: "missing"' 'callback: "bad.name"'; do
  field=${bad%%:*}
  git show "HEAD:$schema" | sed "s/$field: \"[a-z_]*\"/$bad/" >"$schema"
  expect_failure 'invalid ' "$sf" generate
done
git restore "$schema"
"$sf" verify --check-drift
echo "PASS: schema-only transition, steps and binding; restored clean baseline"

# Only the contract changes here. Check what both plugins and docs produced.
sed '/string review_id = 1;/a\  string trace_id = 5;
' "$schema" >"$tmp/changed"
cp "$tmp/changed" "$schema"
"$sf" lint --breaking
"$sf" generate
grep -F TraceId gen/go/review/v1/review.pb.go
grep -F traceId gen/ts/review/v1/review_pb.ts
grep -F 'trace_id | 5' gen/events.md
expect_failure 'generated files drifted' "$sf" verify --check-drift

# Exercise the new field on the wire. Leave generated code untouched.
sed '/event.ReviewId =/a\        event.TraceId = "trace-42"
' cmd/emit/main.go >"$tmp/emit"
gofmt "$tmp/emit" >cmd/emit/main.go
sed '/assert.equal(msg.reviewId/a\  assert.equal(msg.traceId, "trace-42");
' replay.ts >"$tmp/replay"
cp "$tmp/replay" replay.ts
git add .
git -c user.name=Replay -c user.email=replay@example.invalid commit -qm trace
"$sf" verify --check-drift
echo "PASS: trace_id=trace-42, Go -> TS, clean regeneration"
