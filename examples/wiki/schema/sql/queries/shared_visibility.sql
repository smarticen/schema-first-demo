-- name: VisibleSources :many
SELECT id FROM sources WHERE id NOT IN (SELECT source_id FROM access_suspended_documents WHERE access_suspended_documents.space_id=sqlc.arg('space_id'));

-- name: VisibleWikiPages :many
SELECT id FROM wiki_pages WHERE id NOT IN (SELECT id FROM access_suspended_pages WHERE access_suspended_pages.space_id=sqlc.arg('space_id'));

-- name: VisibleSpaces :many
SELECT id FROM spaces WHERE id IN (SELECT space_id FROM members WHERE email=sqlc.arg('email'));
