-- name: SaveMetadata :exec
INSERT OR IGNORE INTO source_metadata(source_id,cursor,name,source_type,attributes) VALUES(?,?,?,?,?);

-- name: SourceBacklinks :many
SELECT DISTINCT page_key FROM entry_evidence e WHERE e.space_id=? AND e.source_id=? AND e.cursor=?
  AND ((e.space_id,e.page_key) NOT IN (SELECT space_id,page_key FROM access_affected_pages)
    OR EXISTS (
      SELECT 1 FROM surviving_page_groups g JOIN wiki_pages w ON w.id=g.id, json_each(g.refs) r
      WHERE w.space_id=e.space_id AND w.page_key=e.page_key AND g.entry_id=e.entry_id
        AND r.value=e.source_id||'@'||e.cursor||'#'||e.anchor
    ))
ORDER BY page_key LIMIT 30;

-- name: MarkOutdated :exec
WITH RECURSIVE affected(space_id,k) AS (
  SELECT space_id,page_key FROM wiki_pages w WHERE w.status=1 AND w.space_id=sqlc.arg(space_id) AND EXISTS(
    SELECT 1 FROM json_each(w.source_refs) WHERE instr(value,CAST(sqlc.arg(source_id) AS TEXT)||'@')=1 AND instr(value,CAST(sqlc.arg(source_id) AS TEXT)||'@'||CAST(sqlc.arg(current_revision) AS TEXT)||'#')=0
  )
  UNION SELECT l.space_id,l.from_key FROM page_links l JOIN affected a ON a.space_id=l.space_id AND a.k=l.to_key
    WHERE l.kind='relation'
)
UPDATE wiki_pages SET quality='pending' WHERE status=1 AND (space_id,page_key) IN (SELECT space_id,k FROM affected);

-- name: DeleteIssues :exec
DELETE FROM governance_issues WHERE space_id=sqlc.arg(space_id) AND (source_id=sqlc.arg(source_id) OR EXISTS (SELECT 1 FROM json_each(evidence) WHERE instr(value,CAST(sqlc.arg(source_id) AS TEXT)||'@')=1));

-- name: CandidateCopies :many
SELECT source_id FROM library_case_heads WHERE space_id=? AND source_id IN (SELECT value FROM json_each(CAST(sqlc.arg(source_ids) AS TEXT)));
