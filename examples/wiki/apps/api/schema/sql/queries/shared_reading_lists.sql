-- name: CreateReadingList :one
INSERT INTO reading_lists (id, space_id, owner_email, title, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(space_id), sqlc.arg(owner_email), sqlc.arg(title), sqlc.arg(created_at), sqlc.arg(updated_at))
ON CONFLICT (space_id, owner_email, title) DO NOTHING
RETURNING *;

-- name: GetReadingList :one
SELECT * FROM reading_lists
WHERE id=sqlc.arg(id) AND space_id=sqlc.arg(space_id) AND owner_email=sqlc.arg(owner_email);

-- name: ListReadingLists :many
SELECT * FROM reading_lists WHERE space_id=sqlc.arg(space_id) AND owner_email=sqlc.arg(owner_email)
ORDER BY created_at DESC, id DESC LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: UpdateReadingList :one
UPDATE reading_lists SET title=sqlc.arg(title), version=version+1, updated_at=sqlc.arg(updated_at)
WHERE id=sqlc.arg(id) AND space_id=sqlc.arg(space_id) AND owner_email=sqlc.arg(owner_email) AND version=sqlc.arg(version)
RETURNING *;

-- name: DeleteReadingList :execrows
DELETE FROM reading_lists WHERE id=sqlc.arg(id) AND space_id=sqlc.arg(space_id)
    AND owner_email=sqlc.arg(owner_email) AND version=sqlc.arg(version);
