#!/usr/bin/env bash
# Read-only preflight for existing projects. Never invoke sf generate here.
set -euo pipefail
cd "${1:-.}"
if [[ ! -f sf.yaml || ! -f backend/cmd/server/main.go || ! -f go.mod ]]; then
  echo "Unknown layout. Inspect the project manually." >&2
  exit 2
fi
if [[ -d backend/internal/biz ]]; then
  find backend/internal/biz -type f -name '*.go' -print0 | LC_ALL=C sort -z | xargs -0 -r sha256sum
fi
sha256sum backend/cmd/server/main.go
if grep -Eq 'NewConnectServer|BuildHTTPHandler|connectrpc.com/(connect|vanguard|otelconnect)' backend/cmd/server/main.go go.mod; then
  echo "Legacy Connect backend detected. Preserve this project and compare a clean export separately." >&2
  exit 1
fi
if ! grep -Fq 'github.com/go-kratos/kratos/v3' go.mod || ! grep -Fq 'kratos.Server(' backend/cmd/server/main.go; then
  echo "Unrecognized server. Inspect registration and transport policies manually." >&2
  exit 2
fi
echo "Kratos v3 markers found. Check client contracts and policies before regeneration." >&2
