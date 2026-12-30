-- name: GetWikiPageByID :one
SELECT "id", "space_id", "page_key", "title", "summary", "markdown_body", "version", "source_refs", "schema_id", "attributes", "entries", "archived", "identity_key", "quality", "comparisons", "attribute_facts", "topic_id", "status", "created_at", "updated_at"
FROM "wiki_pages"
WHERE id = sqlc.arg('id') AND status = 1
LIMIT 1;

-- name: CreateWikiPage :exec
INSERT INTO "wiki_pages" ("id", "space_id", "page_key", "title", "summary", "markdown_body", "version", "source_refs", "schema_id", "attributes", "entries", "archived", "identity_key", "quality", "comparisons", "attribute_facts", "topic_id", "status", "created_at", "updated_at")
VALUES (sqlc.arg('id'), sqlc.arg('space_id'), sqlc.arg('page_key'), sqlc.arg('title'), sqlc.arg('summary'), sqlc.arg('markdown_body'), sqlc.arg('version'), sqlc.arg('source_refs'), sqlc.arg('schema_id'), sqlc.arg('attributes'), sqlc.arg('entries'), sqlc.arg('archived'), sqlc.arg('identity_key'), sqlc.arg('quality'), sqlc.arg('comparisons'), sqlc.arg('attribute_facts'), sqlc.arg('topic_id'), sqlc.arg('status'), sqlc.arg('created_at'), sqlc.arg('updated_at'));

-- name: UpdateWikiPage :execrows
UPDATE "wiki_pages"
SET "title" = sqlc.arg('title'),
    "summary" = sqlc.arg('summary'),
    "markdown_body" = sqlc.arg('markdown_body'),
    "source_refs" = sqlc.arg('source_refs'),
    "schema_id" = sqlc.arg('schema_id'),
    "attributes" = sqlc.arg('attributes'),
    "entries" = sqlc.arg('entries'),
    "archived" = sqlc.arg('archived'),
    "identity_key" = sqlc.arg('identity_key'),
    "quality" = sqlc.arg('quality'),
    "comparisons" = sqlc.arg('comparisons'),
    "attribute_facts" = sqlc.arg('attribute_facts'),
    "topic_id" = sqlc.arg('topic_id'),
    version = version + 1,
    updated_at = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id') AND status = 1 AND version = sqlc.arg('version');

-- name: SoftDeleteWikiPage :execrows
UPDATE "wiki_pages"
SET status = 2,
    updated_at = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id') AND status = 1;
