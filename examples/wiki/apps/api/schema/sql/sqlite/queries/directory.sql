-- name: DirectoryPageKeys :many
SELECT id,page_key,schema_id,CAST(title AS TEXT) AS title,'' AS summary,'{}' AS attributes,CAST(quality AS TEXT) AS quality,updated_at,archived,topic_id,'[]' AS entries
FROM deliverable_pages WHERE space_id=? AND status=1 AND archived=0
  AND page_key IN (SELECT value FROM json_each(CAST(sqlc.arg(page_keys) AS TEXT)))
ORDER BY updated_at DESC,id DESC;

-- name: DirectoryWindow :many
SELECT id,page_key,schema_id,CAST(title AS TEXT) AS title,CAST(summary AS TEXT) AS summary,CAST(attributes AS TEXT) AS attributes,CAST(quality AS TEXT) AS quality,updated_at,archived,topic_id,'[]' AS entries
FROM deliverable_pages WHERE space_id=? AND status=1 AND archived=?
  AND (updated_at,id)<(coalesce(sqlc.narg(before_time),X''),sqlc.arg(before_id))
ORDER BY updated_at DESC,id DESC LIMIT ?;

-- name: DirectoryWindowType :many
SELECT id,page_key,schema_id,CAST(title AS TEXT) AS title,CAST(summary AS TEXT) AS summary,CAST(attributes AS TEXT) AS attributes,CAST(quality AS TEXT) AS quality,updated_at,archived,topic_id,'[]' AS entries
FROM deliverable_pages WHERE space_id=? AND status=1 AND archived=? AND schema_id=?
  AND (updated_at,id)<(coalesce(sqlc.narg(before_time),X''),sqlc.arg(before_id))
ORDER BY updated_at DESC,id DESC LIMIT ?;

-- name: FrequentEntities :many
SELECT t.topic_id,CAST(t.title AS TEXT) AS title,count(DISTINCT l.from_key) AS n,t.page_key
FROM visible_page_links l
JOIN deliverable_pages p ON p.space_id=l.space_id AND p.page_key=l.from_key AND p.status=1
JOIN deliverable_pages t ON t.space_id=l.space_id AND t.page_key=l.to_key AND t.status=1
WHERE l.space_id=? AND l.from_key<>l.to_key AND p.archived=0 AND t.archived=0
  AND p.quality<>'pending' AND t.quality<>'pending' AND t.topic_id<>''
  AND t.schema_id IN (SELECT value FROM json_each(CAST(sqlc.arg(eligible_schemas) AS TEXT)))
GROUP BY t.topic_id,t.title,t.page_key ORDER BY n DESC,t.topic_id LIMIT 5;

-- name: DirectoryFacetSelection :one
WITH matching AS MATERIALIZED (
  SELECT id,updated_at FROM deliverable_pages
  WHERE space_id=? AND archived=? AND status=1 AND schema_id=? AND quality<>'pending'
    AND json_extract(attributes,CAST(sqlc.arg(attribute_path) AS TEXT)) IN (SELECT value FROM json_each(CAST(sqlc.arg(selected_values) AS TEXT)))
)
SELECT count(*),(SELECT json_group_array(id) FROM (
  SELECT id FROM matching WHERE (updated_at,id)<(coalesce(sqlc.narg(before_time),X''),sqlc.arg(before_id))
  ORDER BY updated_at DESC,id DESC LIMIT ?
)) FROM matching;

-- name: DirectorySelection :many
SELECT id,page_key,schema_id,CAST(title AS TEXT) AS title,CAST(summary AS TEXT) AS summary,CAST(attributes AS TEXT) AS attributes,CAST(quality AS TEXT) AS quality,updated_at,archived,topic_id,'[]' AS entries
FROM deliverable_pages WHERE space_id=? AND status=1 AND archived=? AND id IN (SELECT value FROM json_each(CAST(sqlc.arg(page_ids) AS TEXT)))
ORDER BY updated_at DESC,id DESC;
