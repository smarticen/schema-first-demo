-- name: ReadingListPages :many
SELECT p.id, p.page_key, CAST(p.title AS TEXT) AS title, i.is_read
FROM reading_list_pages i
JOIN reading_lists l ON l.id=i.list_id
JOIN deliverable_pages p ON p.id=i.page_id AND p.space_id=l.space_id
WHERE l.id=sqlc.arg(list_id) AND l.space_id=sqlc.arg(space_id) AND l.owner_email=sqlc.arg(owner_email)
    AND p.status=1 AND p.archived=0
ORDER BY i.added_at, i.page_id;

-- name: AddReadingListPage :execrows
INSERT INTO reading_list_pages (list_id, page_id, added_at)
SELECT l.id, p.id, CAST(sqlc.arg(added_at) AS TEXT)
FROM reading_lists l JOIN deliverable_pages p ON p.space_id=l.space_id
WHERE l.id=sqlc.arg(list_id) AND l.space_id=sqlc.arg(space_id) AND l.owner_email=sqlc.arg(owner_email)
    AND p.id=sqlc.arg(page_id) AND p.status=1 AND p.archived=0
ON CONFLICT (list_id, page_id) DO NOTHING;

-- name: SetReadingListPageRead :execrows
UPDATE reading_list_pages SET is_read=sqlc.arg(is_read)
WHERE list_id=sqlc.arg(list_id) AND page_id=sqlc.arg(page_id)
    AND list_id IN (SELECT id FROM reading_lists WHERE space_id=sqlc.arg(space_id) AND owner_email=sqlc.arg(owner_email));

-- name: RemoveReadingListPage :execrows
DELETE FROM reading_list_pages WHERE list_id=sqlc.arg(list_id) AND page_id=sqlc.arg(page_id)
    AND list_id IN (SELECT id FROM reading_lists WHERE space_id=sqlc.arg(space_id) AND owner_email=sqlc.arg(owner_email));
