-- name: TouchLibraryItem :exec
UPDATE library_items SET updated=CURRENT_TIMESTAMP WHERE id=?;

-- name: UpsertPresence :exec
INSERT OR REPLACE INTO library_presence(item_id,client,author,focus,seen) VALUES(?,?,?,?,unixepoch());
