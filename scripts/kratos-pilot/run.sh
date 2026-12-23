#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/../.." && pwd)"
src="$root/scripts/kratos-pilot"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
cd "$work"
export GOBIN="$work/bin" PATH="$work/bin:$PATH" GOWORK=off
mkdir -p bin schema/item/v1 internal/server
cp "$root/templates/snippets/kratos-server.go.tmpl" internal/server/server.go
cp "$src"/{go.mod,go.sum,buf.gen.yaml,transport_test.go} .
cp -R "$root"/proto/{common,meta} schema/
cp "$root/templates/modules/base/schema/proto/item/v1/item.proto.tmpl" schema/item/v1/item.proto
cp "$root/templates/modules/base/schema/buf.lock" schema/
cat >schema/buf.yaml <<'EOF'
version: v2
deps:
  - buf.build/bufbuild/protovalidate
  - buf.build/googleapis/googleapis
EOF
if [[ "$(buf --version)" != 1.76.0 ]]; then
  echo 'Install Buf 1.76.0 (see mise.toml)' >&2
  exit 1
fi
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.0
go install github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v3@v3.0.0-20261123032133-56cfd65deee9
if [[ "${1:-}" == "--sdk" ]]; then
  cp "$src"/{package.json,package-lock.json,smoke.ts} .
  npm ci --ignore-scripts --no-audit --no-fund
  go install github.com/google/gnostic/cmd/protoc-gen-openapi@v0.7.1
  cat >>buf.gen.yaml <<'YAML'
  - local: protoc-gen-openapi
    out: .
    strategy: all
    opt: [naming=json, enum_type=string, fq_schema_naming=true, default_response=false]
YAML
fi
buf generate schema
if [[ "${1:-}" == "--sdk" ]]; then
  node_modules/.bin/openapi-typescript openapi.yaml -o schema.d.ts
  node_modules/.bin/tsc --strict --esModuleInterop --target ES2022 --module commonjs --moduleResolution node smoke.ts
  export SF_PILOT_SDK=1
fi
go test -mod=readonly -count=1 -v .
