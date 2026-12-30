-- name: SaveMetadata :exec
INSERT INTO source_metadata(source_id,cursor,name,source_type,attributes) VALUES($1,$2,$3,$4,$5)
ON CONFLICT DO NOTHING;

-- name: SourceBacklinks :many
SELECT DISTINCT page_key FROM entry_evidence e WHERE e.space_id=$1 AND e.source_id=$2 AND e.cursor=$3
  AND ((e.space_id,e.page_key) NOT IN (SELECT space_id,page_key FROM access_affected_pages)
    OR EXISTS (
      SELECT 1 FROM surviving_page_groups g JOIN wiki_pages w ON w.id=g.id, jsonb_array_elements_text(g.refs::jsonb) r
      WHERE w.space_id=e.space_id AND w.page_key=e.page_key AND g.entry_id=e.entry_id
        AND r.value=e.source_id||'@'||e.cursor||'#'||e.anchor
    ))
ORDER BY page_key LIMIT 30;

-- name: MarkOutdated :exec
WITH RECURSIVE affected(space_id,k) AS (
  SELECT space_id,page_key FROM wiki_pages w WHERE w.status=1 AND w.space_id=$1 AND EXISTS(
    SELECT 1 FROM jsonb_array_elements_text(w.source_refs::jsonb) WHERE strpos(value,$2||'@')=1 AND strpos(value,$3||'@'||$4||'#')=0
  )
  UNION SELECT l.space_id,l.from_key FROM page_links l JOIN affected a ON a.space_id=l.space_id AND a.k=l.to_key
    WHERE l.kind='relation'
)
UPDATE wiki_pages SET quality='pending' WHERE status=1 AND (space_id,page_key) IN (SELECT space_id,k FROM affected);

-- name: DeleteIssues :exec
DELETE FROM governance_issues WHERE space_id=$1 AND (source_id=$2 OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(evidence::jsonb) WHERE strpos(value,$3||'@')=1));

-- name: CandidateCopies :many
SELECT source_id FROM library_case_heads WHERE space_id=$1 AND source_id IN (SELECT value FROM jsonb_array_elements_text($2::text::jsonb));
