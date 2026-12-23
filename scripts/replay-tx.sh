#!/usr/bin/env bash
set -euo pipefail
repo=$PWD
out=${OUT:-$(mktemp -d)}
mkdir -p "$out"
out=$(cd "$out" && pwd)
go build -o "$out/sf" ./cmd/sf
export PATH="$out:$PATH"
engine=${DB_ENGINE:-sqlite}
sf new "$out/shop" --db "$engine" --template api-only --module example.com/shop
cd "$out/shop"
sf add service checkout
sf add module ledger
sf add module stock
cat >>schema/db/schema.sql <<'SQL'
CREATE TABLE ledger (id TEXT PRIMARY KEY NOT NULL);
CREATE TABLE stock (id TEXT PRIMARY KEY NOT NULL);
SQL
cat >schema/db/queries/write.sql <<'SQL'
-- name: AddLedger :exec
INSERT INTO ledger (id) VALUES (?);
-- name: AddStock :exec
INSERT INTO stock (id) VALUES (?);
SQL
if [[ $engine == postgres ]]; then
  sed -i 's/(?)/($1)/g' schema/db/queries/write.sql
  docker exec -i "${PG_CONTAINER:?run replay-postgres.sh}" psql -U postgres -d shop -v ON_ERROR_STOP=1 <schema/db/schema.sql
fi
sed -i '/internal: false/a\    depends_on: ["internal.modules.ledger.v1.LedgerService", "internal.modules.stock.v1.StockService"]
 s/{auth:/{transaction: TRANSACTION_REQUIRED auth:/' schema/proto/checkout/v1/checkout.proto
for mod in ledger stock; do
 mode=REQUIRED
 if [[ $mod == stock ]]; then mode=MANDATORY; fi
 sed -i "/  rpc Run/a\\    option (meta.v1.method) = {transaction: TRANSACTION_$mode};" "schema/proto/internal/modules/$mod/v1/$mod.proto"
done
sf generate
biz=backend/internal/biz
for mod in ledger stock; do
 sed -i '/"errors"/d; /return nil, errors.New/c\ return \&pb.Run'${mod^}'Response{Value:req.Value},b.Queries.Add'${mod^}'(ctx,req.Value)' "$biz/$mod/run_$mod.go"
done
cp "$repo/scripts/testdata/checkout.go" "$biz/checkout/run_checkout.go"
cp "$repo/scripts/testdata/checkout_test.go" "$biz/checkout/"
cp "$repo/scripts/testdata/${engine}_test.go" "$biz/checkout/"
gofmt -w "$biz"/*/run_*.go
sha256sum "$biz"/*/run_*.go >"$out/manual"
sf verify
sha256sum -c "$out/manual"
go test -count=1 -v ./backend/internal/biz/checkout
