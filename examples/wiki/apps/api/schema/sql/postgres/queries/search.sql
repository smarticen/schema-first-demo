-- name: MatchTerms :many
SELECT c.id,search_lex.title,search_lex.fragment FROM search_lex JOIN search_chunks c ON c.id=search_lex.rowid
WHERE to_tsvector('simple',search_lex.title || ' ' || search_lex.fragment) @@ wiki_lex_query($1) AND c.space_id=$2 ORDER BY c.id;

-- name: NewMediaEmbedding :exec
INSERT INTO media_embeddings(space_id,model,chunk_id,asset_ref,embedding)
SELECT c.space_id,$1,c.id,$2,$3 FROM search_chunks c WHERE c.id=$4 AND c.space_id=$5
  AND jsonb_array_length(c.payload::jsonb #> '{Entry,media_refs}')>1
  AND CAST($6 AS TEXT) IN (SELECT value FROM jsonb_array_elements_text(c.payload::jsonb #> '{Entry,media_refs}'))
ON CONFLICT DO NOTHING;

-- name: MatchIdentifier :many
SELECT c.id,search_lex.title,search_lex.fragment FROM search_lex JOIN search_chunks c ON c.id=search_lex.rowid
WHERE to_tsvector('simple',search_lex.title || ' ' || search_lex.fragment) @@ wiki_lex_query($1) AND c.space_id=$2
  AND (strpos(search_lex.title,CAST($3 AS TEXT))>0 OR strpos(search_lex.fragment,CAST($3 AS TEXT))>0);

-- name: NewEmbedding :exec
INSERT INTO search_embeddings(chunk_id,model,embedding) SELECT id,$1,$2 FROM search_chunks WHERE id=$3 AND space_id=$4
ON CONFLICT DO NOTHING;

-- name: SearchRows :many
SELECT c.id,c.channel,c.subject,c.item,c.cursor,c.payload,coalesce(w.id,'') AS page_id,coalesce(w.schema_id,'') AS schema_id,
  CAST(coalesce(w.attributes,'{}') AS TEXT) AS page_attributes,CAST(coalesce(w.quality,'') AS TEXT) AS quality,
  coalesce(m.source_type,'') AS source_type,coalesce(m.attributes,'{}') AS source_attributes,CAST(coalesce(w.title,'') AS TEXT) AS page_title,
  CAST((c.channel='raw' AND NOT EXISTS(SELECT 1 FROM publications pub WHERE pub.source_id=c.subject AND pub.cursor=c.cursor) AND NOT EXISTS(SELECT 1 FROM publication_routes pr WHERE pr.source_id=c.subject AND pr.cursor=c.cursor)) AS BOOLEAN) AS unpublished
FROM search_chunks c
LEFT JOIN deliverable_pages w ON c.channel='wiki' AND w.space_id=c.space_id AND w.page_key=c.subject AND w.status=1 AND w.archived=0
LEFT JOIN sources s ON c.channel='raw' AND c.space_id=s.space_id AND s.id=c.subject AND s.status=1 AND s.sync_cursor=c.cursor
LEFT JOIN source_metadata m ON s.id=m.source_id AND c.cursor=m.cursor
WHERE c.space_id=$1 AND c.id IN (SELECT value::bigint FROM jsonb_array_elements_text($2::text::jsonb)) AND (s.id IS NOT NULL OR w.id IS NOT NULL)
ORDER BY c.id;

-- name: LiftWiki :many
SELECT r.id,c.id FROM (SELECT CAST($1 AS TEXT) AS space,CAST($2 AS TEXT) AS ids) a CROSS JOIN jsonb_array_elements_text(a.ids::jsonb) h
JOIN search_chunks r ON r.id=h.value::bigint AND r.space_id=a.space AND r.channel='raw'
JOIN entry_evidence e ON e.space_id=r.space_id AND e.source_id=r.subject AND e.cursor=r.cursor AND e.anchor=r.item
JOIN search_chunks c ON c.space_id=e.space_id AND c.channel='wiki' AND c.subject=e.page_key AND c.item=e.entry_id;

-- name: SearchSubjects :many
SELECT page_key,CAST(comparisons AS TEXT) AS comparisons,CAST(attributes AS TEXT) AS attributes,attribute_facts FROM deliverable_pages
WHERE space_id=$1 AND status=1 AND archived=0 AND schema_id IN (SELECT value FROM jsonb_array_elements_text($2::text::jsonb));

-- name: ReadEvidence :many
SELECT m.source_id,m.cursor,m.name,m.source_type,v.origin,CAST(CASE WHEN EXISTS(SELECT 1 FROM unsettled_documents u WHERE u.space_id=s.space_id AND u.source_id=s.id) THEN '' ELSE s.sync_cursor END AS TEXT) AS sync_cursor
FROM source_metadata m JOIN sources s ON s.id=m.source_id JOIN source_versions v ON m.source_id=v.source_id AND m.cursor=v.cursor
WHERE s.space_id=$1 AND s.status=1 AND (m.source_id,m.cursor) IN
  (SELECT json_extract(value,'$[0]'),json_extract(value,'$[1]') FROM jsonb_array_elements_text($2::text::jsonb));
