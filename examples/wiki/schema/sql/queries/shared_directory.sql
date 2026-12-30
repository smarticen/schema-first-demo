-- name: Listing :many
SELECT id,page_key,schema_id,CAST(title AS TEXT) AS title,CAST(summary AS TEXT) AS summary,CAST(attributes AS TEXT) AS attributes,CAST(quality AS TEXT) AS quality,updated_at,archived,topic_id,CAST(CASE WHEN CAST(sqlc.arg(include_entries) AS BOOLEAN) THEN entries ELSE '[]' END AS TEXT) AS entries
FROM deliverable_pages WHERE deliverable_pages.space_id=sqlc.arg('space_id') AND status=1 AND deliverable_pages.archived=sqlc.arg('archived') AND (CAST(sqlc.arg(filter_schema) AS TEXT)='' OR deliverable_pages.schema_id=sqlc.arg('schema_id'))
AND (CAST(sqlc.arg(linked_to) AS TEXT)='' OR page_key IN (SELECT from_key FROM visible_page_links WHERE visible_page_links.space_id=sqlc.arg('backlink_space') AND visible_page_links.to_key=sqlc.arg('to_key')))
AND (CAST(sqlc.arg(linked_from) AS TEXT)='' OR page_key IN (SELECT to_key FROM visible_page_links WHERE visible_page_links.space_id=sqlc.arg('outbound_space') AND visible_page_links.from_key=sqlc.arg('from_key')))
ORDER BY updated_at DESC,id DESC;

-- name: GroupStats :many
SELECT schema_id,count(*) FROM deliverable_pages WHERE space_id=sqlc.arg('space_id') AND status=1 AND archived=sqlc.arg('archived') GROUP BY schema_id;

-- name: GroupRecent :many
SELECT id,page_key,schema_id,CAST(title AS TEXT) AS title,CAST(summary AS TEXT) AS summary,CAST(attributes AS TEXT) AS attributes,CAST(quality AS TEXT) AS quality,updated_at,archived,topic_id,'[]' AS entries
FROM deliverable_pages WHERE space_id=sqlc.arg('space_id') AND status=1 AND archived=sqlc.arg('archived') AND schema_id=sqlc.arg('schema_id')
ORDER BY updated_at DESC,id DESC LIMIT 20;

-- name: LatestRaw :many
SELECT v.source_id,v.cursor,v.content,v.origin,v.asset,m.name,m.source_type,m.attributes
FROM sources s JOIN source_versions v ON v.source_id=s.id AND v.cursor=s.sync_cursor
JOIN source_metadata m ON m.source_id=v.source_id AND m.cursor=v.cursor
WHERE s.status=1 AND s.space_id=sqlc.arg('space_id') ORDER BY s.id;

-- name: DirectoryBoundary :one
SELECT updated_at FROM deliverable_pages WHERE space_id=sqlc.arg('space_id') AND status=1 AND archived=sqlc.arg('archived') AND id=sqlc.arg('id');

-- name: DirectoryCount :one
SELECT count(*) FROM deliverable_pages WHERE space_id=sqlc.arg('space_id') AND status=1 AND archived=sqlc.arg('archived');

-- name: DirectoryCountType :one
SELECT count(*) FROM deliverable_pages WHERE space_id=sqlc.arg('space_id') AND status=1 AND archived=sqlc.arg('archived') AND schema_id=sqlc.arg('schema_id');

-- name: DirectoryTopic :many
SELECT id,page_key,schema_id,CAST(title AS TEXT) AS title,CAST(summary AS TEXT) AS summary,CAST(attributes AS TEXT) AS attributes,CAST(quality AS TEXT) AS quality,updated_at,archived,topic_id,CAST(CASE WHEN CAST(sqlc.arg(include_entries) AS BOOLEAN) THEN entries ELSE '[]' END AS TEXT) AS entries
FROM deliverable_pages WHERE deliverable_pages.space_id=sqlc.arg('space_id') AND status=1 AND deliverable_pages.archived=sqlc.arg('archived') AND deliverable_pages.topic_id=sqlc.arg('topic_id') AND (CAST(sqlc.arg(filter_schema) AS TEXT)='' OR deliverable_pages.schema_id=sqlc.arg('schema_id'))
AND (CAST(sqlc.arg(linked_to) AS TEXT)='' OR page_key IN (SELECT from_key FROM visible_page_links WHERE visible_page_links.space_id=sqlc.arg('backlink_space') AND visible_page_links.to_key=sqlc.arg('to_key')))
AND (CAST(sqlc.arg(linked_from) AS TEXT)='' OR page_key IN (SELECT to_key FROM visible_page_links WHERE visible_page_links.space_id=sqlc.arg('outbound_space') AND visible_page_links.from_key=sqlc.arg('from_key')))
ORDER BY updated_at DESC,id DESC;

-- name: AuditJoint :one
SELECT v.content,v.origin,v.asset,m.name,m.source_type,m.attributes,
  EXISTS(SELECT 1 FROM case_documents c WHERE c.space_id=s.space_id AND c.item_id=s.id)
FROM sources s JOIN source_versions v ON v.source_id=s.id
JOIN source_metadata m ON m.source_id=v.source_id AND m.cursor=v.cursor
WHERE s.space_id=sqlc.arg('space_id') AND s.id=sqlc.arg('id') AND v.cursor=sqlc.arg('cursor');

-- name: RegisteredCase :one
SELECT EXISTS(SELECT 1 FROM case_documents WHERE space_id=sqlc.arg('space_id') AND item_id=sqlc.arg('item_id'));

-- name: DirectoryFacetValues :many
WITH facets AS (
  SELECT CAST(json_extract(attributes,CAST(sqlc.arg(attribute_path) AS TEXT)) AS TEXT) AS value
  FROM deliverable_pages
  WHERE space_id=sqlc.arg('space_id') AND archived=sqlc.arg('archived') AND status=1 AND schema_id=sqlc.arg('schema_id') AND quality<>'pending'
)
SELECT DISTINCT CAST(coalesce(value,'') AS TEXT) AS raw,value IS NOT NULL AS valid FROM facets LIMIT sqlc.arg('limit');
