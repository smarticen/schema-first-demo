-- name: UpdateLibraryItem :exec
UPDATE library_items SET title=?,parent=?,updated=CURRENT_TIMESTAMP WHERE id=? AND space_id=?;
