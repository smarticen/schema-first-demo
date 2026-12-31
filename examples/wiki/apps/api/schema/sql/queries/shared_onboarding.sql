-- name: CreatePersonalSpace :exec
INSERT INTO spaces(id,slug,name,created_at,updated_at) VALUES(sqlc.arg('id'),sqlc.arg('slug'),sqlc.arg('name'),sqlc.arg('created_at'),sqlc.arg('created_at'));

-- name: InsertStarterSchema :exec
INSERT INTO meta_schemas(id,space_id,schema_key,title,properties,blocks,created_at,updated_at) VALUES(sqlc.arg('id'),sqlc.arg('space_id'),sqlc.arg('schema_key'),sqlc.arg('title'),sqlc.arg('properties'),sqlc.arg('blocks'),sqlc.arg('created_at'),sqlc.arg('created_at'));
