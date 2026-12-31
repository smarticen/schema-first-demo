-- name: GetSpaceByID :one
SELECT "id", "slug", "name", "description", "refresh_schedule", "version", "status", "created_at", "updated_at"
FROM "spaces"
WHERE id = sqlc.arg('id') AND status = 1
LIMIT 1;

-- name: CreateSpace :exec
INSERT INTO "spaces" ("id", "slug", "name", "description", "refresh_schedule", "version", "status", "created_at", "updated_at")
VALUES (sqlc.arg('id'), sqlc.arg('slug'), sqlc.arg('name'), sqlc.arg('description'), sqlc.arg('refresh_schedule'), sqlc.arg('version'), sqlc.arg('status'), sqlc.arg('created_at'), sqlc.arg('updated_at'));

-- name: UpdateSpace :execrows
UPDATE "spaces"
SET "name" = sqlc.arg('name'),
    "description" = sqlc.arg('description'),
    "refresh_schedule" = sqlc.arg('refresh_schedule'),
    version = version + 1,
    updated_at = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id') AND status = 1 AND version = sqlc.arg('version');

-- name: SoftDeleteSpace :execrows
UPDATE "spaces"
SET status = 2,
    updated_at = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id') AND status = 1;
