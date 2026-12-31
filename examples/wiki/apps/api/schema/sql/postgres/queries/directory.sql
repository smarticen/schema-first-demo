-- name: DirectoryPageKeys :many
SELECT id,page_key,schema_id,CAST(title AS TEXT) AS title,'' AS summary,'{}' AS attributes,CAST(quality AS TEXT) AS quality,updated_at,archived,topic_id,'[]' AS entries
FROM deliverable_pages WHERE space_id=$1 AND status=1 AND archived=0
  AND page_key IN (SELECT value FROM jsonb_array_elements_text($2::text::jsonb))
ORDER BY updated_at DESC,id DESC;

-- name: DirectoryWindow :many
SELECT id,page_key,schema_id,CAST(title AS TEXT) AS title,CAST(summary AS TEXT) AS summary,CAST(attributes AS TEXT) AS attributes,CAST(quality AS TEXT) AS quality,updated_at,archived,topic_id,'[]' AS entries
FROM deliverable_pages WHERE space_id=$1 AND status=1 AND archived=$2
  AND ($3::text IS NULL OR (updated_at,id)<($3::text,$4::text))
ORDER BY updated_at DESC,id DESC LIMIT $5;

-- name: DirectoryWindowType :many
SELECT id,page_key,schema_id,CAST(title AS TEXT) AS title,CAST(summary AS TEXT) AS summary,CAST(attributes AS TEXT) AS attributes,CAST(quality AS TEXT) AS quality,updated_at,archived,topic_id,'[]' AS entries
FROM deliverable_pages WHERE space_id=$1 AND status=1 AND archived=$2 AND schema_id=$3
  AND ($4::text IS NULL OR (updated_at,id)<($4::text,$5::text))
ORDER BY updated_at DESC,id DESC LIMIT $6;

-- name: FrequentEntities :many
SELECT t.topic_id,CAST(t.title AS TEXT) AS title,count(DISTINCT l.from_key) AS n,t.page_key
FROM visible_page_links l
JOIN deliverable_pages p ON p.space_id=l.space_id AND p.page_key=l.from_key AND p.status=1
JOIN deliverable_pages t ON t.space_id=l.space_id AND t.page_key=l.to_key AND t.status=1
WHERE l.space_id=$1 AND l.from_key<>l.to_key AND p.archived=0 AND t.archived=0
  AND p.quality<>'pending' AND t.quality<>'pending' AND t.topic_id<>''
  AND t.schema_id IN (SELECT value FROM jsonb_array_elements_text($2::text::jsonb))
GROUP BY t.topic_id,t.title,t.page_key ORDER BY n DESC,t.topic_id LIMIT 5;

-- name: DirectoryFacetSelection :one
WITH matching AS MATERIALIZED (
  SELECT id,updated_at FROM deliverable_pages
  WHERE space_id=$1 AND archived=$2 AND status=1 AND schema_id=$3 AND quality<>'pending'
    AND json_extract(attributes,CAST($4 AS TEXT)) IN (SELECT value FROM jsonb_array_elements_text($5::text::jsonb))
)
SELECT count(*),(SELECT coalesce(json_agg(id)::text,'[]') FROM (
  SELECT id FROM matching WHERE ($6::text IS NULL OR (updated_at,id)<($6::text,$7::text))
  ORDER BY updated_at DESC,id DESC LIMIT $8
) AS window_ids) FROM matching;

-- name: DirectorySelection :many
SELECT id,page_key,schema_id,CAST(title AS TEXT) AS title,CAST(summary AS TEXT) AS summary,CAST(attributes AS TEXT) AS attributes,CAST(quality AS TEXT) AS quality,updated_at,archived,topic_id,'[]' AS entries
FROM deliverable_pages WHERE space_id=$1 AND status=1 AND archived=$2 AND id IN (SELECT value FROM jsonb_array_elements_text($3::text::jsonb))
ORDER BY updated_at DESC,id DESC;
