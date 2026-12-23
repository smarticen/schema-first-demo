#!/usr/bin/env bash
# Fresh disposable database, no external credentials or existing data.
set -euo pipefail
out=${OUT:-$(mktemp -d)}
mkdir -p "$out"
out=$(cd "$out" && pwd)
export POSTGRES_PASSWORD=$(openssl rand -hex 20)
PG_CONTAINER=$(docker run --rm -d --tmpfs /var/lib/postgresql/data -p 127.0.0.1::5432 -e POSTGRES_PASSWORD -e POSTGRES_DB=shop postgres:16-alpine)
export PG_CONTAINER
trap 'if [[ -n ${pid:-} ]]; then kill "$pid" 2>/dev/null || true; fi; docker rm -f "$PG_CONTAINER" >/dev/null' EXIT
psql_shop(){ docker exec "$PG_CONTAINER" psql -v ON_ERROR_STOP=1 -U postgres -d shop -Atc "$1"; }
for i in {1..60}; do
  if docker exec "$PG_CONTAINER" pg_isready -h 127.0.0.1 -U postgres -d shop >/dev/null 2>&1; then break; fi
  sleep 1
done
psql_shop 'SELECT version()'
export DATABASE_DSN="postgres://postgres:$POSTGRES_PASSWORD@$(docker port "$PG_CONTAINER" 5432/tcp)/shop?sslmode=disable"
export TEST_DATABASE_DSN=$DATABASE_DSN
DB_ENGINE=postgres OUT="$out" bash scripts/replay-tx.sh
cd "$out/shop"
go build -o "$out/server" ./backend/cmd/server
addr=127.0.0.1:${PORT:-18792}
SERVER_LISTEN_ADDR=$addr "$out/server" >"$out/server.log" 2>&1 &
pid=$!
curl -fsS --retry 6 --retry-connrefused "http://$addr/readyz"
curl -fsS "http://$addr/v1/info"
echo
for id in fail ok; do
  code=$(curl -sS -w '%{http_code}' -o "$out/result" -H 'X-Demo-Role: admin' -H 'Content-Type: application/json' -d "{\"value\":\"$id\"}" "http://$addr/v1/checkout")
  counts=$(psql_shop 'SELECT (SELECT count(*) FROM ledger),(SELECT count(*) FROM stock)')
  echo "POST /v1/checkout $id -> $code $(cat "$out/result") ledger|stock=$counts"
  if [[ $id == fail ]]; then [[ $code == 500 && $counts == '0|0' ]]; else [[ $code == 200 && $counts == '1|1' ]]; fi
done
# Hold the second write inside PostgreSQL until the client disconnects.
docker exec -i "$PG_CONTAINER" psql -U postgres -d shop -v ON_ERROR_STOP=1 <<'SQL'
CREATE FUNCTION pause_stock() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.id='cancel' THEN PERFORM pg_sleep(20); END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER pause_stock AFTER INSERT ON stock FOR EACH ROW EXECUTE FUNCTION pause_stock();
SQL
post(){
  curl -fsS -H 'X-Demo-Role: admin' -H 'Content-Type: application/json' -d "{\"value\":\"$1\"}" "http://$addr/v1/checkout"
}
curl -fsS --max-time 25 -H 'X-Demo-Role: admin' -H 'Content-Type: application/json' -d '{"value":"cancel"}' "http://$addr/v1/checkout" &
client=$!
sleeping(){ psql_shop "SELECT count(*) FROM pg_stat_activity WHERE datname='shop' AND wait_event='PgSleep'"; }
for i in {1..15}; do if [[ $(sleeping) == 1 ]];then break;fi; sleep .2;done
[[ $(sleeping) == 1 ]]
kill "$client"
wait "$client" || true
for i in {1..15}; do if [[ $(sleeping) == 0 ]];then break;fi; sleep .2;done
[[ $(sleeping) == 0 ]]
counts=$(psql_shop 'SELECT (SELECT count(*) FROM ledger),(SELECT count(*) FROM stock)')
echo "HTTP cancel during stock INSERT, PgSleep 1 -> 0, ledger|stock=$counts"
[[ $counts == '1|1' ]]
pids=()
for i in {1..6}; do post "worker-$i" >"$out/worker-$i" & pids+=("$!"); done
for p in "${pids[@]}"; do wait "$p"; done
counts=$(psql_shop 'SELECT (SELECT count(*) FROM ledger),(SELECT count(*) FROM stock),(SELECT count(*) FROM ledger JOIN stock USING(id))')
echo "6 concurrent POSTs ledger|stock|matching=$counts"
[[ $counts == '7|7|7' ]]
docker compose -f gen/deploy/docker-compose.yml config --quiet
kubectl kustomize gen/deploy/k8s/base >/dev/null
