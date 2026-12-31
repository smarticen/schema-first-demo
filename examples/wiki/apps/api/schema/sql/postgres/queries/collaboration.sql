-- name: TouchLibraryItem :exec
UPDATE library_items SET updated=to_char(statement_timestamp() AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI:SS') WHERE id=$1;

-- name: UpsertPresence :exec
INSERT INTO library_presence(item_id,client,author,focus,seen) VALUES($1,$2,$3,$4,unixepoch())
ON CONFLICT (item_id,client) DO UPDATE SET author=excluded.author, focus=excluded.focus, seen=excluded.seen;
