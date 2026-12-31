-- name: DeliveryChanges :many
SELECT a.id,a.page_key,CAST(a.id NOT IN (SELECT id FROM surviving_page_groups) AS BOOLEAN) AS suspended,
  CAST(a.id IN (SELECT i.id FROM access_suspended_documents d
    JOIN page_observation_index i ON i.space_id=d.space_id AND i.source_id=d.source_id) AS BOOLEAN) AS affected
FROM access_affected_pages a WHERE a.space_id=sqlc.arg('space_id');

-- name: UnavailableReferences :many
SELECT DISTINCT CAST(b.version AS TEXT) AS version FROM unavailable_page_observations b JOIN wiki_pages w ON w.id=b.id
WHERE w.space_id=sqlc.arg('space_id') AND w.status=1;

-- name: ClearLinks :exec
DELETE FROM page_links WHERE space_id=sqlc.arg('space_id') AND from_key=sqlc.arg('from_key');

-- name: Edges :many
SELECT from_key,to_key,kind FROM visible_page_links WHERE space_id=sqlc.arg('space_id')
ORDER BY kind DESC,from_key,to_key;

-- name: GraphCenter :one
SELECT page_key FROM deliverable_pages WHERE space_id=sqlc.arg('space_id') AND id=sqlc.arg('id') AND status=1 AND archived=0;

-- name: GraphVertices :many
SELECT id,page_key,schema_id,CAST(title AS TEXT) AS title,CAST(quality AS TEXT) AS quality FROM deliverable_pages
WHERE space_id=sqlc.arg('space_id') AND status=1 AND archived=0 ORDER BY updated_at DESC,id DESC;
