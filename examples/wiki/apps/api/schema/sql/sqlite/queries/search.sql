-- name: MatchTerms :many
SELECT c.id,search_lex.title,search_lex.fragment FROM search_lex JOIN search_chunks c ON c.id=search_lex.rowid
WHERE search_lex MATCH ? AND c.space_id=? ORDER BY c.id;

-- name: NewMediaEmbedding :exec
INSERT OR IGNORE INTO media_embeddings(space_id,model,chunk_id,asset_ref,embedding)
SELECT c.space_id,?,c.id,?,? FROM search_chunks c WHERE c.id=? AND c.space_id=?
  AND json_array_length(c.payload,'$.Entry.media_refs')>1
  AND CAST(sqlc.arg(asset_ref_filter) AS TEXT) IN (SELECT value FROM json_each(c.payload,'$.Entry.media_refs'));

-- name: MatchIdentifier :many
SELECT c.id,search_lex.title,search_lex.fragment FROM search_lex JOIN search_chunks c ON c.id=search_lex.rowid
WHERE search_lex MATCH sqlc.arg(search_lex) AND c.space_id=sqlc.arg(space_id)
  AND (instr(search_lex.title,CAST(sqlc.arg(code) AS TEXT))>0 OR instr(search_lex.fragment,CAST(sqlc.arg(code) AS TEXT))>0);

-- name: NewEmbedding :exec
INSERT OR IGNORE INTO search_embeddings(chunk_id,model,embedding) SELECT id,?,? FROM search_chunks WHERE id=? AND space_id=?;

-- name: SearchRows :many
SELECT c.id,c.channel,c.subject,c.item,c.cursor,c.payload,coalesce(w.id,'') AS page_id,coalesce(w.schema_id,'') AS schema_id,
  CAST(coalesce(w.attributes,'{}') AS TEXT) AS page_attributes,CAST(coalesce(w.quality,'') AS TEXT) AS quality,
  coalesce(m.source_type,'') AS source_type,coalesce(m.attributes,'{}') AS source_attributes,CAST(coalesce(w.title,'') AS TEXT) AS page_title,
  CAST((c.channel='raw' AND NOT EXISTS(SELECT 1 FROM publications pub WHERE pub.source_id=c.subject AND pub.cursor=c.cursor) AND NOT EXISTS(SELECT 1 FROM publication_routes pr WHERE pr.source_id=c.subject AND pr.cursor=c.cursor)) AS BOOLEAN) AS unpublished
FROM search_chunks c
LEFT JOIN deliverable_pages w ON c.channel='wiki' AND w.space_id=c.space_id AND w.page_key=c.subject AND w.status=1 AND w.archived=0
LEFT JOIN sources s ON c.channel='raw' AND c.space_id=s.space_id AND s.id=c.subject AND s.status=1 AND s.sync_cursor=c.cursor
LEFT JOIN source_metadata m ON s.id=m.source_id AND c.cursor=m.cursor
WHERE c.space_id=? AND c.id IN (SELECT value FROM json_each(CAST(sqlc.arg(chunk_ids) AS TEXT))) AND (s.id IS NOT NULL OR w.id IS NOT NULL)
ORDER BY c.id;

-- name: LiftWiki :many
SELECT r.id,c.id FROM (SELECT CAST(sqlc.arg(space_id) AS TEXT) AS space,CAST(sqlc.arg(chunk_ids) AS TEXT) AS ids) a CROSS JOIN json_each(a.ids) h
CROSS JOIN search_chunks r ON r.id=h.value AND r.space_id=a.space AND r.channel='raw'
CROSS JOIN entry_evidence e INDEXED BY evidence_by_source ON e.space_id=r.space_id AND e.source_id=r.subject AND e.cursor=r.cursor AND e.anchor=r.item
CROSS JOIN search_chunks c ON c.space_id=e.space_id AND c.channel='wiki' AND c.subject=e.page_key AND c.item=e.entry_id;

-- name: SearchSubjects :many
SELECT page_key,CAST(comparisons AS TEXT) AS comparisons,CAST(attributes AS TEXT) AS attributes,attribute_facts FROM deliverable_pages
WHERE space_id=? AND status=1 AND archived=0 AND schema_id IN (SELECT value FROM json_each(CAST(sqlc.arg(page_keys) AS TEXT)));

-- name: ReadEvidence :many
SELECT m.source_id,m.cursor,m.name,m.source_type,v.origin,CAST(CASE WHEN EXISTS(SELECT 1 FROM unsettled_documents u WHERE u.space_id=s.space_id AND u.source_id=s.id) THEN '' ELSE s.sync_cursor END AS TEXT) AS sync_cursor
FROM source_metadata m JOIN sources s ON s.id=m.source_id JOIN source_versions v ON m.source_id=v.source_id AND m.cursor=v.cursor
WHERE s.space_id=? AND s.status=1 AND (m.source_id,m.cursor) IN
  (SELECT json_extract(value,'$[0]'),json_extract(value,'$[1]') FROM json_each(CAST(sqlc.arg(evidence) AS TEXT)));
