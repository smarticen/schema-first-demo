#!/usr/bin/env bash
# Run inside the shop emitted by replay-tx.sh.
set -euo pipefail
out=$(mktemp -d)
go build -buildvcs=false -o "$out/server" ./backend/cmd/server
addr=127.0.0.1:${PORT:-18791}
SERVER_LISTEN_ADDR=$addr DATABASE_DSN="$out/store.db" "$out/server" >"$out/log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
curl -fsS --retry 6 --retry-connrefused "http://$addr/readyz"
for id in fail ok; do
  code=$(curl -sS -w '%{http_code}' -o "$out/result" -H 'X-Demo-Role: admin' -H 'Content-Type: application/json' -d "{\"value\":\"$id\"}" "http://$addr/v1/checkout")
  echo "POST /v1/checkout $id -> $code $(cat "$out/result")"
  if [[ $id == fail ]]; then test "$code" = 500; else test "$code" = 200; fi
  python3 - "$out/store.db" "$id" <<'PY'
import sqlite3, sys
with sqlite3.connect(sys.argv[1]) as db:
    counts = db.execute('SELECT (SELECT count(*) FROM ledger), (SELECT count(*) FROM stock)').fetchone()
    print('ledger=%d stock=%d' % counts)
    assert counts == ((0, 0) if sys.argv[2] == 'fail' else (1, 1))
PY
done
