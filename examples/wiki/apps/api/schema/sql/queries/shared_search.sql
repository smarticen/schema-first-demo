-- name: ClearWikiSearch :exec
DELETE FROM search_chunks WHERE space_id=sqlc.arg('space_id') AND channel='wiki' AND subject=sqlc.arg('subject');

-- name: ClearRawSearch :exec
DELETE FROM search_chunks WHERE space_id=sqlc.arg('space_id') AND channel='raw' AND subject=sqlc.arg('subject');

-- name: NewFragment :one
INSERT INTO search_chunks(space_id,channel,subject,item,cursor,payload,visual) VALUES(sqlc.arg('space_id'),sqlc.arg('channel'),sqlc.arg('subject'),sqlc.arg('item'),sqlc.arg('cursor'),sqlc.arg('payload'),sqlc.arg('visual')) RETURNING id;

-- name: NewTerms :exec
INSERT INTO search_lex(rowid,title,fragment) VALUES(sqlc.arg('rowid'),sqlc.arg('title'),sqlc.arg('fragment'));

-- name: MatchMediaEmbeddings :many
SELECT e.chunk_id,e.asset_ref,e.embedding FROM media_embeddings e
JOIN indexable_chunks c ON c.id=e.chunk_id AND c.space_id=e.space_id
WHERE e.space_id=sqlc.arg('space_id') AND e.model=sqlc.arg('model');

-- name: MatchImages :many
SELECT id,visual FROM search_chunks WHERE space_id=sqlc.arg('space_id') AND visual IS NOT NULL;

-- name: MatchEmbeddings :many
SELECT c.id,e.embedding FROM search_embeddings e JOIN search_chunks c ON e.chunk_id=c.id WHERE c.space_id=sqlc.arg('space_id') AND e.model=sqlc.arg('model');

-- name: IndexEpoch :one
SELECT CAST(coalesce((SELECT token FROM search_epochs WHERE space_id=sqlc.arg('space_id')),'') AS TEXT) AS token;

-- name: IndexSpaces :many
SELECT space_id,token FROM search_epochs ORDER BY space_id;

-- name: EmbeddingDimension :one
SELECT CAST(coalesce((SELECT length(e.embedding)/4 FROM search_embeddings e
JOIN search_chunks c ON c.id=e.chunk_id WHERE c.space_id=sqlc.arg('space_id') AND e.model=sqlc.arg('model') LIMIT 1),0) AS BIGINT) AS dimension;

-- name: PendingEmbeddings :many
SELECT c.id,c.payload FROM indexable_chunks c LEFT JOIN search_embeddings e ON c.id=e.chunk_id AND e.model=sqlc.arg('model')
WHERE c.space_id=sqlc.arg('space_id') AND e.chunk_id IS NULL ORDER BY c.id LIMIT sqlc.arg('limit');

-- name: SearchEntities :many
SELECT page_key,schema_id,CAST(title AS TEXT) AS title,topic_id FROM deliverable_pages WHERE space_id=sqlc.arg('space_id') AND status=1 AND archived=0 AND schema_id<>'';

-- name: SearchSources :many
SELECT c.source_id FROM connector_items c
JOIN sources p ON p.id=c.parent_id AND p.status=1 AND p.space_id=sqlc.arg('space_id')
JOIN sources s ON s.id=c.source_id AND s.status=1 AND s.space_id=p.space_id
WHERE c.parent_id=sqlc.arg('parent_id') AND c.state='active' AND c.source_id NOT IN (SELECT source_id FROM unsettled_documents);
