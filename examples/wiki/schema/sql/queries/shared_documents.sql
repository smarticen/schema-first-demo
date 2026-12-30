-- name: BaseDocument :one
SELECT seq,payload FROM library_checkpoints WHERE item_id=sqlc.arg('item_id');

-- name: SaveDocument :exec
INSERT INTO library_checkpoints(item_id,seq,payload) VALUES(sqlc.arg('item_id'),sqlc.arg('seq'),sqlc.arg('payload')) ON CONFLICT(item_id) DO UPDATE SET seq=excluded.seq,payload=excluded.payload;

-- name: SavedMutation :one
SELECT seq,payload FROM library_updates WHERE item_id=sqlc.arg('item_id') AND mutation=sqlc.arg('mutation');

-- name: ActiveDocument :one
SELECT sync_cursor,config FROM sources WHERE id=sqlc.arg('id') AND space_id=sqlc.arg('space_id') AND status=1 AND source_type='library';

-- name: SaveDocumentCursor :exec
UPDATE sources SET name=sqlc.arg('name'),sync_cursor=sqlc.arg('sync_cursor'),updated_at=sqlc.arg('updated_at') WHERE id=sqlc.arg('id') AND space_id=sqlc.arg('space_id') AND status=1;

-- name: DocumentSnapshot :one
SELECT content FROM source_versions WHERE source_id=sqlc.arg('source_id') AND cursor=sqlc.arg('cursor');

-- name: RefreshPointers :exec
UPDATE publications SET page_version=sqlc.arg('page_version') WHERE page_id=sqlc.arg('page_id');

-- name: SetSourceMetadata :exec
UPDATE sources SET config=sqlc.arg('config'),sync_cursor=sqlc.arg('sync_cursor'),updated_at=sqlc.arg('updated_at'),name=sqlc.arg('name') WHERE space_id=sqlc.arg('space_id') AND id=sqlc.arg('id') AND status=1;

-- name: DocumentDetails :one
SELECT parent,title,kind FROM library_items WHERE space_id=sqlc.arg('space_id') AND id=sqlc.arg('id');

-- name: ClearOldRoute :exec
DELETE FROM publication_routes WHERE source_id=sqlc.arg('source_id') AND route_key=sqlc.arg('route_key');

-- name: OriginalCount :one
SELECT count(*) FROM sources WHERE space_id=sqlc.arg('space_id') AND status=1;

-- name: PageCount :one
SELECT count(*) FROM wiki_pages WHERE space_id=sqlc.arg('space_id') AND status=1;

-- name: LiveAccess :one
SELECT m.role,g.id FROM sessions a JOIN members m ON m.email=a.email
JOIN library_member_grants g ON g.space_id=m.space_id AND g.email=m.email
JOIN spaces p ON p.id=m.space_id AND p.status=1
JOIN library_items i ON i.space_id=m.space_id AND i.kind='doc'
WHERE a.digest=sqlc.arg('digest') AND a.expires>unixepoch() AND p.id=sqlc.arg('id') AND i.id=sqlc.arg('item_id')
  AND NOT EXISTS(SELECT 1 FROM access_suspended_documents d WHERE d.space_id=i.space_id AND d.source_id=i.id);

-- name: DocumentRevision :one
SELECT l.title,l.completed_body,coalesce(s.sync_cursor,'') FROM library_items l
  LEFT JOIN sources s ON s.id=l.id AND s.space_id=l.space_id AND s.status=1
WHERE l.id=sqlc.arg('id') AND l.space_id=sqlc.arg('space_id') AND l.kind='doc'
  AND NOT EXISTS(SELECT 1 FROM access_suspended_documents d WHERE d.space_id=l.space_id AND d.source_id=l.id);

-- name: CompleteBody :exec
UPDATE library_items SET completed_body=sqlc.arg('completed_body') WHERE id=sqlc.arg('id') AND space_id=sqlc.arg('space_id') AND kind='doc';
