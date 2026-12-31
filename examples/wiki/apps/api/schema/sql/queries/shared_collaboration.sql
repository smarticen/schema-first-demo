-- name: CanEditDocument :one
SELECT EXISTS(SELECT 1 FROM library_items i WHERE i.id=sqlc.arg('id') AND i.space_id=sqlc.arg('space_id') AND i.kind='doc'
  AND NOT EXISTS(SELECT 1 FROM access_suspended_documents d WHERE d.space_id=i.space_id AND d.source_id=i.id));

-- name: AppendMutationIfAbsent :exec
INSERT INTO library_updates(item_id,mutation,payload) VALUES(sqlc.arg('item_id'),sqlc.arg('mutation'),sqlc.arg('payload')) ON CONFLICT DO NOTHING;

-- name: ListDocumentUpdates :many
SELECT seq,payload FROM library_updates WHERE item_id=sqlc.arg('item_id') AND seq>sqlc.arg('seq') ORDER BY seq LIMIT 250;

-- name: ExpirePresence :exec
DELETE FROM library_presence WHERE item_id=sqlc.arg('item_id') AND seen<unixepoch()-6;

-- name: ListPresence :many
SELECT client,author,focus FROM library_presence WHERE item_id=sqlc.arg('item_id') ORDER BY client;
