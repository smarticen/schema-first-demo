-- name: GetSourceByID :one
SELECT "id", "space_id", "name", "source_type", "tags", "config", "sync_cursor", "status", "created_at", "updated_at"
FROM "sources"
WHERE id = sqlc.arg('id') AND status = 1
LIMIT 1;

-- name: CreateSource :exec
INSERT INTO "sources" ("id", "space_id", "name", "source_type", "tags", "config", "sync_cursor", "status", "created_at", "updated_at")
VALUES (sqlc.arg('id'), sqlc.arg('space_id'), sqlc.arg('name'), sqlc.arg('source_type'), sqlc.arg('tags'), sqlc.arg('config'), sqlc.arg('sync_cursor'), sqlc.arg('status'), sqlc.arg('created_at'), sqlc.arg('updated_at'));

-- name: UpdateSource :execrows
UPDATE "sources"
SET "name" = sqlc.arg('name'),
    "source_type" = sqlc.arg('source_type'),
    "tags" = sqlc.arg('tags'),
    "config" = sqlc.arg('config'),
    "sync_cursor" = sqlc.arg('sync_cursor'),
    updated_at = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id') AND status = 1;

-- name: SoftDeleteSource :execrows
UPDATE "sources"
SET status = 2,
    updated_at = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id') AND status = 1;
