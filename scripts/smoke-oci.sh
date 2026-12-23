#!/usr/bin/env bash
set -euo pipefail
docker compose -f gen/deploy/docker-compose.yml config --quiet
kubectl kustomize gen/deploy/k8s/base >/dev/null
file=gen/deploy/docker/Dockerfile.backend
if [[ ${OFFLINE_BUILDER:-0} == 1 ]]; then
  # Use the same generated final stage when the build daemon has no Go proxy.
  out=$(mktemp -d)
  mkdir -p "$out/out"
  CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -ldflags="-s -w" -o "$out/out/server" ./backend/cmd/server
  sed -n '/^FROM alpine:/,$p' "$file" >"$out/runtime"
  docker build --build-context builder="$out" -f "$out/runtime" -t sf-smoke .
else
  docker build -f "$file" -t sf-smoke .
fi
id=$(docker run -d -p 127.0.0.1::8080 sf-smoke)
trap 'docker rm -f "$id" >/dev/null || true' EXIT
addr=$(docker port "$id" 8080/tcp) || { docker logs "$id"; exit 1; }
curl -fsS --retry 6 --retry-all-errors "http://$addr/healthz"
curl -fsS "http://$addr/v1/info"
