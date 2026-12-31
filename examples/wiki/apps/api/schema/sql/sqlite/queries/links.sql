-- name: RestrictedLinks :many
WITH affected AS (
  SELECT l.space_id,l.from_key,json_group_array(DISTINCT l.to_key) AS targets,max(l.kind='inline') AS prose
  FROM access_suspended_pages t
  CROSS JOIN page_links l INDEXED BY backlinks ON l.space_id=t.space_id AND l.to_key=t.page_key
  WHERE t.space_id=? AND (CAST(sqlc.arg(all_pages) AS BOOLEAN) OR l.from_key IN (SELECT value FROM json_each(CAST(sqlc.arg(page_keys) AS TEXT))))
  GROUP BY l.space_id,l.from_key
)
SELECT a.from_key,a.targets,CAST(CASE WHEN a.prose AND CAST(sqlc.arg(include_summaries) AS BOOLEAN) AND
   (length(w.summary)>=180 OR EXISTS (SELECT 1 FROM json_each(a.targets) WHERE instr(w.summary,value)>0))
  THEN coalesce((SELECT json_extract(e.value,'$.text') FROM json_each(w.entries) e
    WHERE instr(ltrim(json_extract(e.value,'$.text')),CAST(sqlc.arg(statement_fence) AS TEXT))<>1 LIMIT 1),'')
  ELSE '' END AS TEXT) AS excerpt
FROM affected a CROSS JOIN wiki_pages w ON w.space_id=a.space_id AND w.page_key=a.from_key AND w.status=1;

-- name: NewLink :exec
INSERT OR IGNORE INTO page_links(space_id,from_key,to_key,kind) VALUES(?,?,?,?);

-- name: GraphIncident :many
WITH frontier AS MATERIALIZED (SELECT CAST(value AS TEXT) AS page_key FROM json_each(CAST(sqlc.arg(frontier) AS TEXT))),
adjacent AS MATERIALIZED (
  SELECT l.space_id,l.from_key,l.to_key,l.kind FROM frontier f CROSS JOIN page_links l
    ON l.space_id=sqlc.arg('space_id') AND l.from_key=f.page_key
  UNION
  SELECT l.space_id,l.from_key,l.to_key,l.kind FROM frontier f CROSS JOIN page_links l
    ON l.space_id=sqlc.arg('space_id') AND l.to_key=f.page_key
),
nearby AS MATERIALIZED (
  SELECT l.from_key,l.to_key,l.kind FROM adjacent a CROSS JOIN visible_page_links l
    ON l.space_id=a.space_id AND l.from_key=a.from_key AND l.to_key=a.to_key AND l.kind=a.kind
),
live AS MATERIALIZED (
  SELECT page_key FROM deliverable_pages WHERE deliverable_pages.space_id=sqlc.arg('space_id') AND status=1 AND archived=0
    AND page_key IN (SELECT from_key FROM nearby UNION SELECT to_key FROM nearby)
)
SELECT from_key,to_key,kind FROM nearby
WHERE from_key IN (SELECT page_key FROM live) AND to_key IN (SELECT page_key FROM live)
ORDER BY kind DESC,from_key,to_key;
