-- name: GetMetaSchemaByID :one
SELECT "id", "space_id", "schema_key", "title", "version", "properties", "blocks", "kind", "instance_policy", "instance_list", "hint", "backfill", "questions", "ordered_sets", "coverage_review", "status", "created_at", "updated_at"
FROM "meta_schemas"
WHERE id = sqlc.arg('id') AND status = 1
LIMIT 1;

-- name: CreateMetaSchema :exec
INSERT INTO "meta_schemas" ("id", "space_id", "schema_key", "title", "version", "properties", "blocks", "kind", "instance_policy", "instance_list", "hint", "backfill", "questions", "ordered_sets", "coverage_review", "status", "created_at", "updated_at")
VALUES (sqlc.arg('id'), sqlc.arg('space_id'), sqlc.arg('schema_key'), sqlc.arg('title'), sqlc.arg('version'), sqlc.arg('properties'), sqlc.arg('blocks'), sqlc.arg('kind'), sqlc.arg('instance_policy'), sqlc.arg('instance_list'), sqlc.arg('hint'), sqlc.arg('backfill'), sqlc.arg('questions'), sqlc.arg('ordered_sets'), sqlc.arg('coverage_review'), sqlc.arg('status'), sqlc.arg('created_at'), sqlc.arg('updated_at'));

-- name: UpdateMetaSchema :execrows
UPDATE "meta_schemas"
SET "title" = sqlc.arg('title'),
    "properties" = sqlc.arg('properties'),
    "blocks" = sqlc.arg('blocks'),
    "kind" = sqlc.arg('kind'),
    "instance_policy" = sqlc.arg('instance_policy'),
    "instance_list" = sqlc.arg('instance_list'),
    "hint" = sqlc.arg('hint'),
    "backfill" = sqlc.arg('backfill'),
    "questions" = sqlc.arg('questions'),
    "ordered_sets" = sqlc.arg('ordered_sets'),
    "coverage_review" = sqlc.arg('coverage_review'),
    version = version + 1,
    updated_at = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id') AND status = 1 AND version = sqlc.arg('version');

-- name: SoftDeleteMetaSchema :execrows
UPDATE "meta_schemas"
SET status = 2,
    updated_at = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id') AND status = 1;
