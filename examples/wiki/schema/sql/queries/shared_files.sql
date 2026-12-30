-- name: ObjectBytes :one
SELECT content FROM document_objects WHERE space_id=sqlc.arg('space_id') AND digest=sqlc.arg('digest');

-- name: StoreFile :exec
INSERT INTO file_revisions(source_id,cursor,space_id,filename,mime_type,digest,parser) VALUES(sqlc.arg('source_id'),sqlc.arg('cursor'),sqlc.arg('space_id'),sqlc.arg('filename'),sqlc.arg('mime_type'),sqlc.arg('digest'),sqlc.arg('parser'));

-- name: CopyFile :exec
INSERT INTO file_revisions(source_id,cursor,space_id,filename,mime_type,digest,parser) SELECT source_id,sqlc.arg('cursor'),space_id,filename,mime_type,digest,parser FROM file_revisions WHERE file_revisions.space_id=sqlc.arg('space_id') AND file_revisions.source_id=sqlc.arg('source_id') AND file_revisions.cursor=sqlc.arg('previous_cursor');

-- name: FileDetails :one
SELECT f.filename,f.mime_type,f.digest,length(o.content) FROM file_revisions f JOIN document_objects o ON f.space_id=o.space_id AND f.digest=o.digest
WHERE f.space_id=sqlc.arg('space_id') AND f.source_id=sqlc.arg('source_id') AND f.cursor=sqlc.arg('cursor');

-- name: UpdateOriginal :exec
UPDATE sources SET config=sqlc.arg('config'),sync_cursor=sqlc.arg('sync_cursor'),updated_at=sqlc.arg('updated_at') WHERE id=sqlc.arg('id') AND space_id=sqlc.arg('space_id') AND status=1;

-- name: RoutePointers :many
SELECT p.source_id,p.route_key,p.page_id,p.cursor,p.page_version,p.schema_id,p.schema_version FROM publication_routes p JOIN sources s ON s.id=p.source_id WHERE s.status=1 AND s.space_id=sqlc.arg('space_id');

-- name: ClearRoutes :exec
DELETE FROM publication_routes WHERE source_id=sqlc.arg('source_id');

-- name: RetireRoutes :exec
DELETE FROM publication_routes WHERE page_id=sqlc.arg('page_id');

-- name: RefreshRoutes :exec
UPDATE publication_routes SET page_version=sqlc.arg('page_version') WHERE page_id=sqlc.arg('page_id');

-- name: NewVisual :exec
INSERT INTO chunk_visuals(chunk_id,asset_ref,visual) VALUES(sqlc.arg('chunk_id'),sqlc.arg('asset_ref'),sqlc.arg('visual'));

-- name: MoreVisuals :many
SELECT c.id,v.asset_ref,v.visual FROM chunk_visuals v JOIN search_chunks c ON c.id=v.chunk_id WHERE c.space_id=sqlc.arg('space_id');

-- name: LinksForHit :many
SELECT to_key FROM visible_page_links WHERE space_id=sqlc.arg('space_id') AND from_key=sqlc.arg('from_key')
ORDER BY to_key LIMIT 10;
