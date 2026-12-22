#!/usr/bin/env bash
# Run from the repository root. Set OUT to a new directory to keep the project.
set -euo pipefail
repo=$PWD
out=${OUT:-$(mktemp -d)}
mkdir -p "$out"
out=$(cd "$out" && pwd)
echo "Project: $out/shop"
go build -o "$out/sf" ./cmd/sf
export PATH="$out:$PATH"
sf new "$out/shop" --template api-only --module example.com/shop
cd "$out/shop"

generate() {
  sf generate >"$out/generate.log" 2>&1 || { cat "$out/generate.log"; exit 1; }
  tail -1 "$out/generate.log"
}
snapshot() {
  find backend gen/go gen/openapi gen/arch gen/ir -type f -print0 | sort -z | xargs -0 sha256sum
}
reject() {
  if sf generate >"$out/error" 2>&1; then echo "unexpected success: $1"; exit 1; fi
  grep -m1 -F "$1" "$out/error"
  snapshot | diff - "$out/before"
}
generate
cp gen/arch/generated.c4 "$out/starter.c4"
echo '// application customization' >> backend/internal/biz/item/item.go
sha256sum backend/internal/biz/item/item.go backend/cmd/server/main.go > "$out/manual"
sf add service quote
generate
sf add module price
generate
sf add module tax
price=schema/proto/internal/modules/price/v1/price.proto
tax=schema/proto/internal/modules/tax/v1/tax.proto
quote=schema/proto/quote/v1/quote.proto
sed -i '/internal: true/a\    depends_on: "internal.modules.price.v1.PriceService"' "$tax"
sed -i '/internal: false/a\    depends_on: "internal.modules.tax.v1.TaxService"' "$quote"
sf lint
generate

# Only edit the three application callbacks. The types, graph and main are generated.
biz=backend/internal/biz
sed -i '/"errors"/d; /return nil, errors.New/c\ return \&pb.RunPriceResponse{Value: "price("+req.Value+")"}, nil' "$biz/price/run_price.go"
sed -i '/"errors"/c\ price "example.com/shop/backend/internal/modules/price/v1"
 /return nil, errors.New/c\ p, err := b.PriceService.RunPrice(ctx, \&price.RunPriceRequest{Value:req.Value}); if err!=nil{return nil,err}; return \&pb.RunTaxResponse{Value:"tax("+p.Value+")"},nil' "$biz/tax/run_tax.go"
sed -i '/"errors"/c\ tax "example.com/shop/backend/internal/modules/tax/v1"
 /return nil, errors.New/c\ t, err := b.TaxService.RunTax(ctx, \&tax.RunTaxRequest{Value:req.Value}); if err!=nil{return nil,err}; return \&pb.RunQuoteResponse{Value:"quote("+t.Value+")"},nil' "$biz/quote/run_quote.go"
gofmt -w "$biz"/*/run_*.go
sha256sum "$biz"/*/run_*.go >> "$out/manual"
snapshot > "$out/before"
sf scaffold
generate
snapshot | diff - "$out/before"
echo 'Repeat generation byte-identical (backend, gen/go, OpenAPI, arch, IR)'
diff -u "$out/starter.c4" gen/arch/generated.c4 || test $? = 1
mkdir "$out/model"
cp schema/arch/*.c4 gen/arch/generated.c4 "$out/model"
"$repo/node_modules/.bin/likec4" validate "$out/model"
"$repo/node_modules/.bin/likec4" gen dot "$out/model" -o "$out/dot"
dot -Tsvg "$out/dot/generated_topology.dot" -o "$out/modules.svg"

# Check non-destructive failures against the exact pre-error tree.
for dep in missing.v1.MissingService internal.modules.tax.v1.TaxService; do
  cp "$price" "$out/save"
  sed -i "/internal: true/a\\    depends_on: \"$dep\"" "$price"
  if [[ $dep == missing* ]]; then reject 'unknown dependency'; else reject 'dependency cycle'; fi
  cp "$out/save" "$price"
done
cp "$tax" "$out/save"
sed -i '/depends_on/p' "$tax"
reject 'duplicate dependency'
cp "$out/save" "$tax"

# Add a method to an existing module, then wire a second direct port.
sed -i '/^service PriceService {/a\  rpc Preview(PreviewRequest) returns (PreviewResponse);' "$price"
printf '\nmessage PreviewRequest {}\nmessage PreviewResponse {}\n' >> "$price"
echo 'package price' > "$biz/price/preview.go"
snapshot > "$out/before"
reject 'refusing to overwrite'
mv "$biz/price/preview.go" "$out/conflicting.go"
sed -i '/internal: false/a\    depends_on: "internal.modules.price.v1.PriceService"' "$quote"
generate
grep 'Preview(' "$biz/price/ports.sf.go"
grep 'PriceService' "$biz/quote/ports.sf.go"
grep 'quote.* -> .*price' gen/arch/generated.c4
sha256sum -c "$out/manual"
if grep -ER 'PriceService|TaxService|RunPrice|RunTax' gen/openapi || find backend/internal/modules -name '*connect*' | grep .; then exit 1; fi
go test ./backend/...
go build -buildvcs=false -o "$out/server" ./backend/cmd/server
addr=127.0.0.1:${PORT:-18763}
LISTEN_ADDR=$addr SQLITE_DSN=:memory: "$out/server" >"$out/server.log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
curl -fsS --retry 8 --retry-connrefused "http://$addr/v1/info"
echo
kill -0 "$pid"
reply=$(curl -fsS -H 'X-Demo-Role: admin' -H 'Content-Type: application/json' -d '{"value":"42"}' "http://$addr/v1/quote")
echo "POST /v1/quote -> $reply"
grep -F 'quote(tax(price(42)))' <<<"$reply"
for route in internal.modules.price.v1.PriceService/RunPrice internal.modules.tax.v1.TaxService/RunTax; do
  code=$(curl -sS -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -H 'X-Demo-Role: admin' -d '{}' "http://$addr/$route")
  echo "POST /$route -> $code"
  test "$code" = 404
done

# Optional second consumer: independent fullstack install, SDK and portal build.
if [[ ${1:-} == fullstack ]]; then
  sf new "$out/second" --template fullstack
  cd "$out/second"
  sf add service status
  sf add module check
  sed -i '/internal: false/a\    depends_on: "internal.modules.check.v1.CheckService"' schema/proto/status/v1/status.proto
  pnpm install
  sf verify
  grep -q 'StatusService' gen/ts/sf/proto_exports.ts
  if grep -ER 'CheckService|RunCheck' gen/ts gen/openapi apps/docs/public/openapi.yaml; then exit 1; fi
  node <<'JS'
const fs = require('node:fs')
const src = fs.readFileSync('gen/ts/proto/status/v1/status_pb.ts', 'utf8')
const desc = Buffer.from(src.match(/fileDesc\("([^"]+)"/)[1], 'base64').toString()
if (!desc.includes('StatusService') || desc.includes('CheckService')) throw Error('unexpected TS descriptor')
console.log('SDK and OpenAPI contain no CheckService, including the decoded StatusService descriptor')
JS
fi
