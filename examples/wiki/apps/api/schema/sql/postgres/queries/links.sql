-- name: RestrictedLinks :many
WITH affected AS (
  SELECT l.space_id,l.from_key,json_agg(DISTINCT l.to_key)::text AS targets,bool_or(l.kind='inline') AS prose
  FROM access_suspended_pages t
  JOIN page_links l ON l.space_id=t.space_id AND l.to_key=t.page_key
  WHERE t.space_id=$1 AND (CAST($2 AS BOOLEAN) OR l.from_key IN (SELECT value FROM jsonb_array_elements_text($3::text::jsonb)))
  GROUP BY l.space_id,l.from_key
)
SELECT a.from_key,a.targets,CAST(CASE WHEN a.prose AND CAST($4 AS BOOLEAN) AND
   (length(w.summary)>=180 OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(a.targets::jsonb) WHERE strpos(w.summary,value)>0))
  THEN coalesce((SELECT json_extract(e.value,'$.text') FROM jsonb_array_elements_text(w.entries::jsonb) e
    WHERE strpos(ltrim(json_extract(e.value,'$.text')),CAST($5 AS TEXT))<>1 LIMIT 1),'')
  ELSE '' END AS TEXT) AS excerpt
FROM affected a JOIN wiki_pages w ON w.space_id=a.space_id AND w.page_key=a.from_key AND w.status=1;

-- name: NewLink :exec
INSERT INTO page_links(space_id,from_key,to_key,kind) VALUES($1,$2,$3,$4)
ON CONFLICT DO NOTHING;

-- name: GraphIncident :many
WITH frontier AS MATERIALIZED (SELECT CAST(value AS TEXT) AS page_key FROM jsonb_array_elements_text($1::text::jsonb)),
adjacent AS MATERIALIZED (
  SELECT l.space_id,l.from_key,l.to_key,l.kind FROM frontier f JOIN page_links l
    ON l.space_id=$2 AND l.from_key=f.page_key
  UNION
  SELECT l.space_id,l.from_key,l.to_key,l.kind FROM frontier f JOIN page_links l
    ON l.space_id=$2 AND l.to_key=f.page_key
),
nearby AS MATERIALIZED (
  SELECT l.from_key,l.to_key,l.kind FROM adjacent a JOIN visible_page_links l
    ON l.space_id=a.space_id AND l.from_key=a.from_key AND l.to_key=a.to_key AND l.kind=a.kind
),
live AS MATERIALIZED (
  SELECT page_key FROM deliverable_pages WHERE deliverable_pages.space_id=$2 AND status=1 AND archived=0
    AND page_key IN (SELECT from_key FROM nearby UNION SELECT to_key FROM nearby)
)
SELECT from_key,to_key,kind FROM nearby
WHERE from_key IN (SELECT page_key FROM live) AND to_key IN (SELECT page_key FROM live)
ORDER BY kind DESC,from_key,to_key;
