-- name: UpdateLibraryItem :exec
UPDATE library_items SET title=$1,parent=$2,updated=to_char(statement_timestamp() AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI:SS') WHERE id=$3 AND space_id=$4;
