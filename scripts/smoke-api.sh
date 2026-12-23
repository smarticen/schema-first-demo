#!/usr/bin/env bash
# Run inside a generated SQLite project.
set -euo pipefail
out=$(mktemp -d)
go build -buildvcs=false -o "$out/server" ./backend/cmd/server
if SERVER_REQUEST_TIMEOUT_SECONDS=121 timeout 5 "$out/server" >"$out/bad" 2>&1; then exit 1; fi
grep 'invalid AppConfig' "$out/bad"
addr=127.0.0.1:${PORT:-18788}
SERVER_REQUEST_TIMEOUT_SECONDS=7 SERVER_LISTEN_ADDR=$addr DATABASE_DSN="$out/demo.db" PROMETHEUS_ENABLED=true "$out/server" >"$out/log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
curl -fsS --retry 6 --retry-connrefused "http://$addr/healthz"
echo
curl -fsS -w 'readyz %{http_code}\n' "http://$addr/readyz"
curl -fsS "http://$addr/v1/info"
echo
curl -fsS "http://$addr/metrics" >"$out/metrics"
grep '^go_goroutines ' "$out/metrics"
grep '"timeout_seconds":7' "$out/log"
grep '^api_requests_total{code="200",method="get"} 1
test -s "$out/demo.db"
kill "$pid"
wait "$pid" || true
if curl -fsS "http://$addr/healthz"; then exit 1; fi
echo 'Stopped server fails health probe'
 "$out/metrics"
test -s "$out/demo.db"
kill "$pid"
wait "$pid" || true
if curl -fsS "http://$addr/healthz"; then exit 1; fi
echo 'Stopped server fails health probe'
