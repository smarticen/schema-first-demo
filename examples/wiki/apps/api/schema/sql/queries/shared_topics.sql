-- name: TopicRegistry :many
SELECT topic_id,schema_id,identity_key,page_key,retired FROM topic_registry WHERE space_id=sqlc.arg('space_id') ORDER BY topic_id;

-- name: RenameTopic :exec
UPDATE topic_registry SET schema_id=sqlc.arg('schema_id'),identity_key=sqlc.arg('identity_key'),page_key=sqlc.arg('page_key') WHERE space_id=sqlc.arg('space_id') AND topic_id=sqlc.arg('topic_id') AND retired=0;

-- name: NewTopic :exec
INSERT INTO topic_registry(space_id,topic_id,schema_id,identity_key,page_key) VALUES(sqlc.arg('space_id'),sqlc.arg('topic_id'),sqlc.arg('schema_id'),sqlc.arg('identity_key'),sqlc.arg('page_key'));

-- name: RetireTopic :exec
UPDATE topic_registry SET retired=1 WHERE space_id=sqlc.arg('space_id') AND topic_id=sqlc.arg('topic_id') AND retired=0;

-- name: ServingTopics :many
SELECT topic_id,schema_id,page_key,
  CAST(CASE WHEN id IN (SELECT id FROM access_affected_pages) THEN '' ELSE title END AS TEXT) AS title,
  attributes,attribute_facts FROM wiki_pages WHERE wiki_pages.space_id=sqlc.arg('space_id') AND status=1 AND archived=0 AND topic_id<>''
  AND id NOT IN (SELECT id FROM denied_page_links);
