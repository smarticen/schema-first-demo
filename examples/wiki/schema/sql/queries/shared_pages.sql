-- name: ClearPointer :exec
DELETE FROM publications WHERE source_id=sqlc.arg('source_id');

-- name: Revision :one
SELECT v.source_id,v.cursor,v.content,v.origin,v.asset,m.name,m.source_type,m.attributes,
  CAST(CASE WHEN EXISTS(SELECT 1 FROM unsettled_documents u WHERE u.space_id=s.space_id AND u.source_id=s.id) THEN '' ELSE s.sync_cursor END AS TEXT) AS sync_cursor
FROM source_versions v JOIN sources s ON v.source_id=s.id JOIN spaces p ON p.id=s.space_id
JOIN source_metadata m ON m.source_id=v.source_id AND m.cursor=v.cursor
WHERE p.status=1 AND s.status=1 AND s.space_id=sqlc.arg('space_id') AND s.id=sqlc.arg('id') AND v.cursor=coalesce(nullif(CAST(sqlc.arg(revision) AS TEXT),''),s.sync_cursor);

-- name: AccessSuspended :one
SELECT EXISTS(SELECT 1 FROM access_suspended_documents WHERE space_id=sqlc.arg('space_id') AND source_id=sqlc.arg('source_id'));

-- name: SuspendedPages :many
SELECT id FROM access_suspended_pages WHERE space_id=sqlc.arg('space_id');

-- name: PreviousFileHash :one
SELECT CAST(coalesce(json_extract(m.attributes,'$."@file_hash"'),'') AS TEXT) AS metadata
FROM sources s JOIN source_metadata m ON m.source_id=s.id AND m.cursor=s.sync_cursor
WHERE s.space_id=sqlc.arg('space_id') AND s.status=1 AND s.id=sqlc.arg('id') AND s.sync_cursor=sqlc.arg('sync_cursor');

-- name: PublishFrozen :exec
INSERT INTO published_schemas(space_id,schema_id,definition) VALUES(sqlc.arg('space_id'),sqlc.arg('schema_id'),sqlc.arg('definition'));

-- name: SourcePointers :many
SELECT p.source_id,p.page_id,p.cursor,p.page_version,p.schema_id,p.schema_version FROM publications p JOIN sources s ON s.id=p.source_id WHERE s.status=1 AND s.space_id=sqlc.arg('space_id');

-- name: CurrentSources :many
SELECT id,sync_cursor FROM sources WHERE status=1 AND space_id=sqlc.arg('space_id');

-- name: ResolveTitle :many
SELECT id,title FROM wiki_pages WHERE space_id=sqlc.arg('space_id') AND status=1 AND schema_id=sqlc.arg('schema_id') ORDER BY page_key;

-- name: RemoveIssuePage :exec
DELETE FROM governance_issues WHERE space_id=sqlc.arg('space_id') AND page_key=sqlc.arg('page_key');

-- name: ClearRetiredPointers :exec
DELETE FROM publications WHERE page_id=sqlc.arg('page_id');

-- name: InitializePage :exec
UPDATE wiki_pages SET schema_id=sqlc.arg('schema_id'),identity_key=sqlc.arg('identity_key'),entries=sqlc.arg('entries'),topic_id=sqlc.arg('topic_id'),quality='current' WHERE id=sqlc.arg('id');

-- name: SourceChildren :many
SELECT source_id,external_id FROM connector_items WHERE parent_id=sqlc.arg('parent_id') AND state='active';

-- name: PublishedReferences :many
SELECT source_id,cursor,page_key,anchor FROM entry_evidence WHERE space_id=sqlc.arg('space_id');

-- name: SessionGrant :one
SELECT m.role FROM sessions s JOIN members m ON m.email=s.email WHERE s.digest=sqlc.arg('digest') AND s.expires>unixepoch() AND m.space_id=sqlc.arg('space_id');

-- name: HasCopies :one
SELECT EXISTS(SELECT 1 FROM library_case_heads WHERE space_id=sqlc.arg('space_id'));

-- name: InputObligations :one
SELECT EXISTS (SELECT 1 FROM source_obligations WHERE space_id=sqlc.arg('space_id') AND source_id=sqlc.arg('source_id') AND document_id=source_id AND attempt='input');

-- name: FinishInput :exec
DELETE FROM source_obligations WHERE space_id=sqlc.arg('space_id') AND source_id=sqlc.arg('source_id') AND document_id=source_id AND attempt='input';
