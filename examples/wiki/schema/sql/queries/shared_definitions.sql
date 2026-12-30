-- name: SaveSourceVersion :exec
INSERT INTO source_versions(source_id,cursor,content,origin,asset) VALUES(sqlc.arg('source_id'),sqlc.arg('cursor'),sqlc.arg('content'),sqlc.arg('origin'),sqlc.arg('asset')) ON CONFLICT DO NOTHING;

-- name: GetSourceVersion :one
SELECT v.* FROM source_versions v JOIN sources s ON v.source_id=s.id JOIN spaces p ON p.id=s.space_id WHERE p.status=1 AND s.status=1 AND s.space_id=sqlc.arg('space_id') AND s.id=sqlc.arg('id') AND v.cursor=coalesce(nullif(CAST(sqlc.arg(revision) AS TEXT),''),s.sync_cursor);

-- name: GetPublication :one
SELECT page_id,cursor,page_version,schema_id,schema_version FROM publications WHERE source_id=sqlc.arg('source_id');

-- name: ListPagesUsingSchema :many
SELECT page_key FROM wiki_pages w JOIN publications p ON w.id=p.page_id WHERE w.status=1 AND p.schema_id=sqlc.arg('schema_id');

-- name: PublishedDefinitions :many
SELECT definition FROM published_schemas WHERE space_id=sqlc.arg('space_id') ORDER BY schema_id;

-- name: ClearDefinitions :exec
DELETE FROM published_schemas WHERE space_id=sqlc.arg('space_id');

-- name: Retirements :many
SELECT r.schema_id,r.strategy,r.target_id,m.version FROM schema_retirements r JOIN meta_schemas m ON m.id=r.schema_id WHERE r.space_id=sqlc.arg('space_id');

-- name: Retire :exec
INSERT INTO schema_retirements(space_id,schema_id,strategy,target_id) VALUES(sqlc.arg('space_id'),sqlc.arg('schema_id'),sqlc.arg('strategy'),sqlc.arg('target_id'));

-- name: UndoRetire :exec
DELETE FROM schema_retirements WHERE space_id=sqlc.arg('space_id') AND schema_id=sqlc.arg('schema_id');

-- name: RestoreType :execresult
UPDATE meta_schemas SET status=1,version=version+1,coverage_review='' WHERE space_id=sqlc.arg('space_id') AND id=sqlc.arg('id') AND status=2 AND version=sqlc.arg('version');

-- name: TypeKeys :many
SELECT schema_id,CAST(CASE WHEN id IN (SELECT id FROM access_suspended_pages) THEN '' ELSE page_key END AS TEXT) AS page_key
FROM wiki_pages WHERE wiki_pages.space_id=sqlc.arg('space_id') AND status=1 AND archived=0 ORDER BY schema_id,page_key;

-- name: Redirects :many
SELECT old_key,new_key FROM page_redirects WHERE space_id=sqlc.arg('space_id');

-- name: Redirect :exec
INSERT INTO page_redirects(space_id,old_key,new_key) VALUES(sqlc.arg('space_id'),sqlc.arg('old_key'),sqlc.arg('new_key')) ON CONFLICT(space_id,old_key) DO UPDATE SET new_key=excluded.new_key;

-- name: ResolveKey :one
SELECT id FROM wiki_pages WHERE space_id=sqlc.arg('space_id') AND page_key=sqlc.arg('page_key') AND status=1;

-- name: PropertyNames :many
SELECT schema_id,label,property_key FROM property_names WHERE space_id=sqlc.arg('space_id');

-- name: SectionNames :many
SELECT schema_id,label,block_key FROM section_names WHERE space_id=sqlc.arg('space_id');

-- name: RetiredKeys :many
SELECT schema_id,kind,item_key FROM retired_keys WHERE space_id=sqlc.arg('space_id');

-- name: RetiredEntries :many
SELECT page_key,entry_id FROM retired_entries WHERE space_id=sqlc.arg('space_id');

-- name: ArchivedDefinitions :many
SELECT definition FROM retired_types WHERE space_id=sqlc.arg('space_id');
