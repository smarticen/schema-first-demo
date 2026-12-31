-- name: InsertLibrarySource :exec
INSERT INTO sources(id,space_id,name,source_type,config,sync_cursor,created_at,updated_at) VALUES(sqlc.arg('id'),sqlc.arg('space_id'),sqlc.arg('name'),sqlc.arg('source_type'),sqlc.arg('config'),sqlc.arg('sync_cursor'),sqlc.arg('created_at'),sqlc.arg('created_at'));

-- name: InsertLibraryPage :exec
INSERT INTO wiki_pages(id,space_id,page_key,title,summary,markdown_body,source_refs,created_at,updated_at) VALUES(sqlc.arg('id'),sqlc.arg('space_id'),sqlc.arg('page_key'),sqlc.arg('title'),sqlc.arg('summary'),sqlc.arg('markdown_body'),sqlc.arg('source_refs'),sqlc.arg('created_at'),sqlc.arg('created_at'));

-- name: ListLibraryItems :many
SELECT i.id,i.parent,i.title,i.kind,i.author,i.updated,coalesce(s.sync_cursor,''),coalesce(f.mime_type,''),
       CAST(i.creator_principal<>'' AND i.creator_principal=sqlc.arg('creator_principal') AS BOOLEAN) AS is_mine
FROM library_items i LEFT JOIN sources s ON s.id=i.id AND s.space_id=i.space_id AND s.status=1
LEFT JOIN file_revisions f ON f.source_id=s.id AND f.cursor=s.sync_cursor
WHERE i.space_id=sqlc.arg('space_id') ORDER BY i.updated DESC,i.rowid DESC;

-- name: DeleteLibraryItem :exec
DELETE FROM library_items WHERE id=sqlc.arg('id') AND space_id=sqlc.arg('space_id');

-- name: InsertLibraryItem :exec
INSERT INTO library_items(id,space_id,parent,title,kind,author,creator_principal) VALUES(sqlc.arg('id'),sqlc.arg('space_id'),sqlc.arg('parent'),sqlc.arg('title'),sqlc.arg('kind'),sqlc.arg('author'),sqlc.arg('creator_principal'));

-- name: InsertInitialMutation :exec
INSERT INTO library_updates(item_id,mutation,payload) VALUES(sqlc.arg('item_id'),sqlc.arg('mutation'),sqlc.arg('payload'));

-- name: SuspendedLibraryItems :many
SELECT source_id FROM access_suspended_documents WHERE space_id=sqlc.arg('space_id');
