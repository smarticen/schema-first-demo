#!/usr/bin/env bash
# From a new generated SQLite project, with the upstream core otelcol in PATH.
set -euo pipefail
out=$(mktemp -d)
export OTLP_BIND=127.0.0.1:${OTLP_PORT:-14318}
export OTEL_EXPORTER_OTLP_ENDPOINT=http://$OTLP_BIND
export OTEL_SERVICE_NAME=sf-replay
export PROMETHEUS_ENABLED=true
export SERVER_LISTEN_ADDR=127.0.0.1:${PORT:-18797}
export DATABASE_DSN="$out/trace.db"
docker compose -f gen/deploy/docker-compose.yml -f ops/compose.otel.yaml config --quiet
go build -tags=otel -o "$out/server" ./backend/cmd/server
otelcol --version
otelcol validate --config=ops/collector.yaml
otelcol --config=ops/collector.yaml >"$out/collector.log" 2>&1 &
collector=$!
trap 'kill "$collector" ${api:-} 2>/dev/null || true' EXIT
"$out/server" >"$out/server.log" 2>&1 &
api=$!
trap 'if (( $? )); then tail -40 "$out/collector.log" "$out/server.log"; fi; kill "$collector" "$api" 2>/dev/null || true' EXIT
curl -fsS --retry 6 --retry-connrefused "http://$SERVER_LISTEN_ADDR/readyz"
curl -fsS "http://$SERVER_LISTEN_ADDR/v1/info"
echo
curl -fsS "http://$SERVER_LISTEN_ADDR/metrics" >"$out/metrics"
grep '^api_requests_total{code="200",method="get"} 1$' "$out/metrics"
for i in {1..25}; do
  if grep -q 'GetHealthInfo' "$out/collector.log"; then break; fi
  sleep 1
done
grep 'service.name.*sf-replay' "$out/collector.log"
grep -E 'Trace ID.*[0-9a-f]{32}' "$out/collector.log"
grep 'GetHealthInfo' "$out/collector.log"
